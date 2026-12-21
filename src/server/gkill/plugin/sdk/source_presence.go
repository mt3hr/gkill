package sdk

// 前回あって今回見つからなかった取り込み元が、「本当に消えた」のか「今は確かめられない」のかを見分ける。
//
// 差分キャッシュを持つプラグインは、スキャンで見つからなくなったファイルの行を cache.db から消す。
// 外付けのドライブを外している・NAS に届かない・フォルダを読めないときも「見つからない」ので、
// 見分けないと、記録がまだ残っている取り込み元の行まで消してしまう（つなぎ直すまで一覧に出ない）。
//
// 決まり:
//   - 設定（source_dirs）から外した場所の行は、つながっていなくても消す
//   - 「消えた」とみなすのは、残っている一番近い親フォルダの一覧を読めて、そこに名前が無いときだけ
//   - それ以外（ドライブが無い・読めない・名前はあるのに開けない）は行を残す
//
// 猶予の日数は付けない。本当に消えたものは、次の構築で今までどおり消える。
//
// 設計と却下案: documents/adr/0325-plugins-keep-rows-of-unreachable-sources.md

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mattn/go-zglob"
)

// StaleMtimeUnix は「次に読めたときに必ず読み直す」ことを表す更新時刻（file_cache の mtime_unix に入れる）。
//
// 実在するファイルの更新時刻とは一致しないので、差分の判定で「変わった」になる。
// 言語を変えたときの作り直しで、行を先に全部消さずにこの値を入れておくと、
// 今は読めない取り込み元の行を残したまま、読めるものだけが作り直される。
const StaleMtimeUnix int64 = -1

// sourcePresence は1回のスキャンで分かったことの記録。ExpandedSource の値コピーどうしで共有する。
type sourcePresence struct {
	mu sync.Mutex
	// unreadable はスキャンの途中で読めなかったフォルダとファイル（絶対パス）。
	unreadable []string
	// folders はフォルダの状態の記録。消えたファイルが多くても、同じフォルダを何度も調べない。
	folders map[string]folderState
	// matchers は設定の指定のうちワイルドカードを含むもの（取り込み元の指定 → 判定。使えない指定は nil）。
	matchers map[string]globMatcher
}

type globMatcher interface{ Match(name string) bool }

// folderState はフォルダが今どう見えるか。
type folderState int

const (
	folderPresent folderState = iota + 1 // ある
	folderGone                           // 無いと確かめられた
	folderUnknown                        // 確かめられない
)

func newSourcePresence() *sourcePresence {
	return &sourcePresence{folders: map[string]folderState{}, matchers: map[string]globMatcher{}}
}

// MarkUnreadable はスキャンで読めなかったフォルダ・ファイルを記録する。
// スキャンは止めずに続けてよいが、**エラーを捨てる前に必ず呼ぶこと**。
// 呼ばないと、読めなかったフォルダの中のファイルが「消えた」とみなされて行が消える。
func (s ExpandedSource) MarkUnreadable(unreadablePath string) {
	if s.presence == nil {
		return
	}
	s.presence.mu.Lock()
	defer s.presence.mu.Unlock()
	s.presence.unreadable = append(s.presence.unreadable, absolutePath(unreadablePath))
}

// SplitMissing は、前回あって今回見つからなかったパスを、行を消してよいもの（gone）と、
// 今は確かめられないので行を残すもの（unconfirmed）に分ける。スキャンが終わってから呼ぶこと。
//
// ZIP のエントリ（"<ZIP>!/<エントリ>"）は ZIP のパスで判定する。ZIP を開けていれば、
// 中に無いエントリは「消えた」になる。
//
// 残すファイルは「前回から変わっていないファイル」として、読めたファイルと一緒に重複の判定に掛けること。
// 別に扱うと、同じ会話のコピーを別の場所や保管先から読んだときに二重になる。
func (s ExpandedSource) SplitMissing(missing []string) (gone []string, unconfirmed []string) {
	for _, missingPath := range missing {
		if s.isUnconfirmed(sourceFileOf(missingPath)) {
			unconfirmed = append(unconfirmed, missingPath)
			continue
		}
		gone = append(gone, missingPath)
	}
	if len(unconfirmed) != 0 {
		LogDebug("source: %d files are missing, %d of them could not be confirmed as deleted and are kept", len(missing), len(unconfirmed))
	}
	return gone, unconfirmed
}

// SplitMissing は ExpandedSource.SplitMissing の ZIP 版。
func (s *SourceSet) SplitMissing(missing []string) (gone []string, unconfirmed []string) {
	return s.source.SplitMissing(missing)
}

// sourceFileOf は差分キャッシュのパスから、ディスクの上にあるファイルのパスを取り出す。
// エントリ名に "!/" が含まれることがあるので、後ろからではなく、.zip の直後の区切りを前から探す。
func sourceFileOf(cachedPath string) string {
	from := 0
	for {
		index := strings.Index(cachedPath[from:], zipEntrySeparator)
		if index < 0 {
			return cachedPath
		}
		index += from
		if strings.EqualFold(filepath.Ext(cachedPath[:index]), ".zip") {
			return cachedPath[:index]
		}
		from = index + len(zipEntrySeparator)
	}
}

func (s ExpandedSource) isUnconfirmed(missingPath string) bool {
	if s.presence == nil {
		return false
	}
	if s.InArchive(missingPath) {
		return s.isArchivedCopyUnconfirmed(missingPath)
	}
	// 設定から外した場所の行は、つながっているかに関わらず消す
	if !s.covers(missingPath) {
		return false
	}
	if s.presence.isMarked(missingPath) {
		return true
	}
	switch s.presence.fileState(missingPath) {
	case folderGone:
		return false
	case folderPresent:
		// 今はある。スキャンした場所の中なら、プラグインがわざと読まなかったもの（同じ会話の小さいほうなど）。
		// スキャンしていない場所なら、パターンを展開したときには見えなかった（つなぎ直した直後など）。
		return !s.scanned(missingPath)
	}
	return true
}

// isArchivedCopyUnconfirmed は保管先のコピー（ADR-0324）を判定する。
// コピーは元が戻ると読ませなくなるので、元があれば行を消す（元のほうを読む）。
func (s ExpandedSource) isArchivedCopyUnconfirmed(copyPath string) bool {
	if slices.ContainsFunc(s.Files, func(file string) bool { return samePath(file, copyPath) }) {
		return false // 読ませたうえで、プラグインが採らなかった
	}
	for _, archiveDir := range s.Exclude {
		original, ok := sourcePathOf(archiveDir, copyPath)
		if !ok {
			continue
		}
		if _, err := os.Stat(original); err == nil {
			return false
		}
	}
	// 元は見えない。コピーが残っているか、残っているか分からないなら、行を残す
	return s.presence.fileState(copyPath) != folderGone
}

// scanned は path が今回スキャンした場所の中かを返す。
func (s ExpandedSource) scanned(target string) bool {
	return slices.ContainsFunc(s.Dirs, func(dir string) bool { return isInside(target, dir) }) ||
		slices.ContainsFunc(s.Files, func(file string) bool { return samePath(file, target) })
}

// covers は path が今の設定の指定に入るかを返す。
func (s ExpandedSource) covers(target string) bool {
	for _, pattern := range s.patterns {
		// * を含まない指定は、書いたとおりの名前のフォルダ・ファイルとしても使う（ExpandSourcePatterns と同じ）
		if !strings.Contains(pattern, "*") && isInside(target, pattern) {
			return true
		}
		if !HasGlobMeta(pattern) {
			continue
		}
		matcher := s.presence.matcherOf(pattern)
		if matcher == nil {
			continue
		}
		// ワイルドカードに合ったフォルダは中を再帰的に読むので、親のどれかが合えば対象
		for current := target; ; {
			if matcher.Match(current) {
				return true
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
	}
	return false
}

func (p *sourcePresence) matcherOf(pattern string) globMatcher {
	p.mu.Lock()
	defer p.mu.Unlock()
	if matcher, ok := p.matchers[pattern]; ok {
		return matcher
	}
	var matcher globMatcher
	if compiled, err := zglob.New(pattern); err == nil {
		matcher = compiled
	}
	p.matchers[pattern] = matcher
	return matcher
}

func (p *sourcePresence) isMarked(target string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.ContainsFunc(p.unreadable, func(unreadable string) bool { return isInside(target, unreadable) })
}

// fileState はファイルが今どう見えるかを返す。
func (p *sourcePresence) fileState(target string) folderState {
	p.mu.Lock()
	defer p.mu.Unlock()

	// 届かない共有は1回の確認に何秒も掛かるので、ドライブや共有の先頭を先に見る
	if root := filepath.VolumeName(target) + string(filepath.Separator); p.stateOf(root) == folderUnknown {
		return folderUnknown
	}
	if parent := p.stateOf(filepath.Dir(target)); parent != folderPresent {
		return parent
	}
	return stateIn(target, filepath.Dir(target))
}

// stateOf はフォルダの状態を返す（1回のスキャンの間は記録を使い回す）。
func (p *sourcePresence) stateOf(dir string) folderState {
	if state, ok := p.folders[dir]; ok {
		return state
	}
	state := folderUnknown
	if _, err := os.Stat(dir); err == nil {
		state = folderPresent
	} else if errors.Is(err, fs.ErrNotExist) {
		// ドライブや共有の先頭が無ければ、外れているだけかもしれない
		if parent := filepath.Dir(dir); parent != dir {
			if state = p.stateOf(parent); state == folderPresent {
				state = stateIn(dir, parent)
			}
		}
	}
	p.folders[dir] = state
	return state
}

// stateIn は、ある親フォルダ parent の中の target の状態を返す。
func stateIn(target string, parent string) folderState {
	if _, err := os.Lstat(target); err == nil {
		if _, err := os.Stat(target); err == nil {
			return folderPresent
		}
		return folderUnknown // リンク先が無い。リンク先のドライブが外れているかもしれない
	} else if !errors.Is(err, fs.ErrNotExist) {
		return folderUnknown
	}
	entries, err := readDirForPresence(parent)
	if err != nil {
		return folderUnknown
	}
	name := filepath.Base(target)
	for _, entry := range entries {
		if entry.Name() == name || (runtime.GOOS != "linux" && strings.EqualFold(entry.Name(), name)) {
			return folderUnknown // 名前はあるのに開けない
		}
	}
	if isMountParent(parent) || (len(entries) == 0 && isMountParent(filepath.Dir(parent))) {
		return folderUnknown // 外付けのドライブや NAS が外れると、フォルダごと消えるか空になる場所
	}
	return folderGone
}

// readDirForPresence はフォルダの一覧を読む処理（テストで失敗させるために差し替える）。
var readDirForPresence = os.ReadDir

// isMountParent は、外付けのドライブや NAS をつなぐフォルダが並ぶ場所かを返す（テストで差し替える）。
var isMountParent = defaultIsMountParent

// defaultIsMountParent は Linux・macOS・Android でドライブをつなぐ決まった場所を見分ける。
// ここでは、外した後も親フォルダの一覧を読めてしまうので、名前が無くても消えたとは言えない。
// Windows はドライブ文字ごと無くなるので要らない。
func defaultIsMountParent(dir string) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	return isMountParentPath(filepath.ToSlash(dir))
}

func isMountParentPath(dir string) bool {
	switch dir {
	case "/Volumes", "/media", "/mnt", "/run/media", "/storage":
		return true
	}
	// Linux のデスクトップは /media/<ユーザー>/<ドライブ> か /run/media/<ユーザー>/<ドライブ> につなぐ
	parent := path.Dir(dir)
	return parent == "/media" || parent == "/run/media"
}

// SetMountParentForTesting は dir を「外付けのドライブをつなぐ場所」とみなし、元に戻す関数を返す。テスト専用。
// dir の中のフォルダの名前を変えると、ドライブを外したのと同じ見え方になる。
func SetMountParentForTesting(dir string) (restore func()) {
	previous := isMountParent
	isMountParent = func(candidate string) bool { return samePath(candidate, dir) || previous(candidate) }
	return func() { isMountParent = previous }
}

func absolutePath(target string) string {
	absolute, err := filepath.Abs(target)
	if err != nil {
		return target
	}
	return absolute
}

// ---- ZIP の読み取りの失敗 ----

// archiveReader は開いた ZIP。読み取りに失敗したかを覚えておく。
//
// エントリを読む側は、途中のエラーを「正しくない行」として飛ばしたり「位置情報ではない」とみなしたりするので、
// 返ってきたエラーだけでは、ドライブが外れたのか中身が正しくないのかを見分けられない。
type archiveReader struct {
	inner io.ReaderAt
	// opened は目次（中央ディレクトリ）を読み終えたか。テストで「開いた後に外れた」を作るのに使う。
	opened atomic.Bool
	failed atomic.Bool
}

func (r *archiveReader) ReadAt(p []byte, off int64) (int, error) {
	if archiveReadError != nil && r.opened.Load() {
		r.failed.Store(true)
		return 0, archiveReadError
	}
	n, err := r.inner.ReadAt(p, off)
	if err != nil && !errors.Is(err, io.EOF) {
		r.failed.Store(true)
	}
	return n, err
}

// archiveReadError は開いた後の読み取りを失敗させるエラー（テスト専用。デフォルトは nil）。
var archiveReadError error

// SetArchiveReadErrorForTesting は、開いた後の ZIP の読み取りを err で失敗させ、元に戻す関数を返す。テスト専用。
// 読んでいる途中でドライブが外れたのと同じになる。
func SetArchiveReadErrorForTesting(err error) (restore func()) {
	previous := archiveReadError
	archiveReadError = err
	return func() { archiveReadError = previous }
}

// ArchiveReadFailed は、このエントリの ZIP の読み取りに失敗したか（途中でドライブが外れたなど）を返す。
// エントリを読んだ後に呼び、true なら結果を使わず、前回の行を残すこと。差分キャッシュにも記録しない（次の構築で読み直す）。
func (e SourceEntry) ArchiveReadFailed() bool {
	return e.archive != nil && e.archive.failed.Load()
}
