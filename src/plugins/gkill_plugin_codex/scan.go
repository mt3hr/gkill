package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// sessionIndexFileName は セッションuuid -> スレッド名 の対応表。
// ロールアウトとは別の無効化単位にする(名前が付くたび書き換わるので、
// 同じ扱いにすると毎回すべてのスレッドを読み直すことになる)。
const sessionIndexFileName = "session_index.jsonl"

// rolloutFileNamePattern は rollout-<日付>T<時刻>-<uuid>.jsonl。
// 末尾のuuidがスレッドID。全体を通して一意で、実データ数十ファイルで重複が無いことを確認済み。
var rolloutFileNamePattern = regexp.MustCompile(`^rollout-.*-([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})\.jsonl$`)

// scannedFile はスキャンで見つけた1ファイル。
type scannedFile struct {
	Path      string
	MtimeUnix int64
	Size      int64
	Kind      string
	Meta      rolloutMeta // kindRollout のときだけ意味がある

	// 「追記のみ」の前提が崩れていないかを見るための記録。file_cache から読んだときだけ入る。
	userCount     int64
	firstUserUnix int64
}

// expandPatterns は設定のパターンを実在するパスへ展開する。
func expandPatterns(patterns []string) sdk.ExpandedSource {
	return sdk.ExpandSourcePatterns(patterns)
}

// defaultSourcePatterns は source_dirs が空のときに見る場所。
func defaultSourcePatterns() []string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{
		filepath.Join(home, ".codex", "sessions"),
		filepath.Join(home, ".codex", sessionIndexFileName),
	}
}

// classifyFileName はファイル名だけで種別を決める。
//
// 中身を読んで判定しないのは、ロールアウトが数十MBに達することがあり、
// 変わっていないファイルまで開くとスキャンだけで時間を使い切るため。
// ロールアウトの実体判定(session_meta があるか)は取り込み時に行う。
//
// ~/.codex には session_index.jsonl・transcription-history.jsonl・
// .codex-global-state.json が同居しているので、明示的に弾く必要がある。
func classifyFileName(filePath string) string {
	base := lastPathElement(filePath)
	if strings.EqualFold(base, sessionIndexFileName) {
		return kindIndex
	}
	if rolloutFileNamePattern.MatchString(base) {
		return kindRollout
	}
	return kindOther
}

// threadIDFromFileName はロールアウトのファイル名からスレッドIDを取り出す。
//
// これがKyouIDの元になる。session_meta.session_id は使えない ――
// 実データでは半数近くのファイルに存在せず、存在してもサブエージェントでは
// 親のIDが入っているため、親子のKyouIDが衝突する。
// session_meta.id とファイル名のuuidは52/52で一致することを確認済み。
func threadIDFromFileName(filePath string) string {
	matched := rolloutFileNamePattern.FindStringSubmatch(lastPathElement(filePath))
	if matched == nil {
		return ""
	}
	return strings.ToLower(matched[1])
}

// scanSources は取り込み対象のファイルを集める。
//
// ここでは stat しかしない。中身を読むのは差分があったファイルだけ。
func scanSources(src sdk.ExpandedSource) ([]scannedFile, error) {
	found := map[string]scannedFile{}
	var walkErrs []error

	add := func(filePath string, info fs.FileInfo) {
		kind := classifyFileName(filePath)
		if kind == kindOther {
			return
		}
		absolute, err := filepath.Abs(filePath)
		if err != nil {
			absolute = filePath
		}
		found[absolute] = scannedFile{
			Path:      absolute,
			MtimeUnix: info.ModTime().Unix(),
			Size:      info.Size(),
			Kind:      kind,
		}
	}

	for _, dir := range src.Dirs {
		err := filepath.WalkDir(dir, func(walkPath string, entry fs.DirEntry, err error) error {
			if err != nil {
				// 途中の1フォルダが読めなくてもスキャンは続ける。中のファイルは「消えた」とみなさない（ADR-0325）
				src.MarkUnreadable(walkPath)
				return nil
			}
			if entry.IsDir() {
				// ログの保管先は辿らない（コピーは元が消えたものだけを src.Files で受け取る。ADR-0324）
				if src.ShouldSkipDir(walkPath) {
					return filepath.SkipDir
				}
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				src.MarkUnreadable(walkPath)
				return nil
			}
			add(walkPath, info)
			return nil
		})
		if err != nil {
			walkErrs = append(walkErrs, err)
		}
	}

	for _, filePath := range src.Files {
		info, err := os.Stat(filePath)
		if err != nil {
			src.MarkUnreadable(filePath)
			continue
		}
		add(filePath, info)
	}

	files := make([]scannedFile, 0, len(found))
	for _, file := range found {
		files = append(files, file)
	}
	// 新しい順(パス降順 ≒ 日付降順)。直近のデータが数秒で見えるようにするため
	sort.Slice(files, func(i, j int) bool { return files[i].Path > files[j].Path })

	return files, errors.Join(walkErrs...)
}

// sessionIndexEntry は session_index.jsonl の1行。
type sessionIndexEntry struct {
	ID         string `json:"id"`
	ThreadName string `json:"thread_name"`
}

// mergeSessionIndex は session_index.jsonl を保管先のコピーへ反映する（sdk.ArchiveMerge）。
//
// スレッドごとに、元の最後の行がコピーの最後の行と違えば、その行をコピーの末尾へ足す。
// readSessionIndex は後の行を優先するので、コピーを読めば元と同じ名前になり、元から消えたスレッドの名前も残る。
// 追記だけなので、2つのプロセスが同時に足しても同じ行が2回入るだけで、ファイルは破損しない。
func mergeSessionIndex(src string, archived string) (bool, error) {
	data, err := os.ReadFile(src)
	if err != nil {
		return false, err
	}
	previous, err := os.ReadFile(archived)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	have, _ := lastIndexLines(previous)
	latest, order := lastIndexLines(data)

	var add strings.Builder
	if len(previous) != 0 && previous[len(previous)-1] != '\n' {
		// 途中で止まった書き込みの残り。足す行がつながらないように改行を挟む
		add.WriteByte('\n')
	}
	added := false
	for _, threadID := range order {
		if line := latest[threadID]; have[threadID] != line {
			add.WriteString(line)
			add.WriteByte('\n')
			added = true
		}
	}
	if !added {
		return false, nil
	}
	file, err := os.OpenFile(archived, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return false, err
	}
	if _, err := file.WriteString(add.String()); err != nil {
		_ = file.Close()
		return false, err
	}
	return true, file.Close()
}

// lastIndexLines はスレッドID（小文字）ごとの最後の行と、最後の行が現れた順のスレッドIDを返す。
func lastIndexLines(data []byte) (map[string]string, []string) {
	last := map[string]string{}
	position := map[string]int{}
	for index, line := range strings.Split(string(data), "\n") {
		line = strings.TrimRight(line, "\r")
		var entry sessionIndexEntry
		if line == "" || json.Unmarshal([]byte(line), &entry) != nil || entry.ID == "" || entry.ThreadName == "" {
			continue
		}
		threadID := strings.ToLower(entry.ID)
		last[threadID] = line
		position[threadID] = index
	}
	order := make([]string, 0, len(last))
	for threadID := range last {
		order = append(order, threadID)
	}
	slices.SortFunc(order, func(a, b string) int { return cmp.Compare(position[a], position[b]) })
	return last, order
}

// readSessionIndex は スレッドID -> スレッド名 を読む。
//
// 実データでは6割ほどのセッションしか載っていないので、あくまで補助。
// 読めなくても取り込みは続ける。
func readSessionIndex(filePath string) (map[string]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()

	titles := map[string]string{}
	reader := newLineReader(file)
	for {
		_, data, _, readErr := reader.next(nil)
		if readErr != nil {
			if errors.Is(readErr, io.EOF) {
				break
			}
			return titles, readErr
		}
		if len(data) == 0 {
			continue
		}
		var entry sessionIndexEntry
		if json.Unmarshal(data, &entry) != nil {
			continue
		}
		if entry.ID == "" || entry.ThreadName == "" {
			continue
		}
		titles[strings.ToLower(entry.ID)] = entry.ThreadName
	}
	return titles, nil
}
