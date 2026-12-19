package sdk

// 取り込み元のログを、プラグインのフォルダへコピーして残す（source_archive）。
//
// Claude Code・Codex・Antigravity・VRChat は、自分のログを期間で消す（または利用者が消す）。
// プラグインは元のログを読んで記録にしているので、元が消えると記録も一覧から消える。
// そこで構築のたびに、取り込み元のファイルを <プラグインのフォルダ>/source_archive/ へコピーしておき、
// 元が消えたファイルだけ、コピーを代わりに読ませる。
//
// コピーを「元と並べて読ませる」のではなく「元が無いものだけ読ませる」のは、同じログを2つ読ませないため。
// ただし書き換えられる索引（Codex のスレッド名の表・Antigravity の会話タイトルの DB）は、元から消えた行を
// コピーに残す（ArchiveMerge）ので、元があってもコピーを読ませる。プラグインはコピーを先に、元を後に読む（元を優先する）。
// 並べると、同じ会話・同じスレッドがプラグインごとの重複の扱い（大きいほうを採る・後から入れたほうで上書きする）に
// 委ねられ、片方を消したときに記録ごと消える作りのプラグインもある。元が消えた周回では、プラグインからは
// 「元のパスが消え、コピーのパスが現れた」ように見えるので、どのプラグインも既存の削除と取り込みの処理で入れ替わる。
//
// 設計と却下案: documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const (
	// ConfigKeyArchiveSources は config.json の「取り込み元のログを保管する」のキー（真偽値）。
	// キーが無い config.json は保管しない（利用者が気づかないうちにディスクを使い始めないため）。デフォルトの雛形には true で書く。
	ConfigKeyArchiveSources = "archive_sources"

	// SourceArchiveDirName は保管先のフォルダ名（プラグインのフォルダの直下）。
	// gkill_server の plugin uninstall / setup はプラグインを外してもこのフォルダを消さない（plugin_install.go）。
	SourceArchiveDirName = "source_archive"

	// archiveTempMarker は書きかけのコピーの名前に付ける文字列。読ませない。
	archiveTempMarker = ".gkill-archive-tmp-"
	// archiveTempMaxAge を過ぎた書きかけは、強制終了されたプロセスの残りとみなして消す。
	archiveTempMaxAge = 6 * time.Hour
	// archiveMaxReportedErrors は報告に載せる失敗の数（残りは件数だけ）。
	archiveMaxReportedErrors = 5
)

// ArchiveMode はファイルのコピーの仕方。
type ArchiveMode int

const (
	// ArchiveSkip はコピーしない。
	ArchiveSkip ArchiveMode = iota
	// ArchiveAppendOnly は追記だけされるログ。元が大きくなったときだけコピーし、コピーを縮めない
	// （元が切り詰められても、長いほうを残す）。
	ArchiveAppendOnly
	// ArchiveReplace は書き換えられる小さなファイル（サブエージェントの .meta.json）。
	// 元の更新時刻か大きさがコピーと違えばコピーし直す。
	ArchiveReplace
	// ArchiveMerge は行が消えることのある索引（スレッド名の表・会話タイトルの DB）。毎回 Merge を呼び、
	// 元の行をコピーへ統合する（元から消えた行もコピーに残す）。コピーは元があっても読ませる（PrepareSources）。
	ArchiveMerge
)

// ArchiveRule は1ファイルのコピーの仕方。
type ArchiveRule struct {
	Mode ArchiveMode
	// Merge は ArchiveMerge の統合。archived はコピーのパス（無ければ作る）。コピーを変えたら true。
	// 構築のたびに呼ぶので、変わった行だけを書くこと。2つのプロセス（常駐ビルダと generate_plugin_cache）から
	// 同時に呼ばれても内容が破損しない書き方にすること（SQLite のトランザクション・1行ずつの追記）。
	Merge func(src string, archived string) (bool, error)
}

// ArchiveReport は PrepareSources の結果（設定画面とログに出す）。
type ArchiveReport struct {
	// Enabled は保管がオンだったか。
	Enabled bool
	// Copied は今回コピーしたファイルの数。
	Copied int
	// Archived は保管先にあるコピーの数。
	Archived int
	// Substituted は元が消えていて、コピーを代わりに読ませたファイルの数（ArchiveMerge のコピーは数えない）。
	Substituted int
	// Err はコピーできなかった・保管先を読めなかった理由（先頭の数件）。失敗しても構築は続ける。
	Err error
}

// cache_meta に残すキー（MetaValues）。設定画面は構築を待たずにこの値を出す（configview.ArchiveRows）。
const (
	ArchiveMetaFiles       = "archive_files"
	ArchiveMetaSubstituted = "archive_substituted"
	ArchiveMetaError       = "archive_error"
)

// MetaValues は構築の結果として cache_meta に残す値。
func (r ArchiveReport) MetaValues() map[string]string {
	errText := ""
	if r.Err != nil {
		errText = r.Err.Error()
	}
	return map[string]string{
		ArchiveMetaFiles:       strconv.Itoa(r.Archived),
		ArchiveMetaSubstituted: strconv.Itoa(r.Substituted),
		ArchiveMetaError:       errText,
	}
}

// SourceArchiveDir は保管先のフォルダ。pluginDir が空（--gkill-plugin-dir 無しの手起動）なら空。
func SourceArchiveDir(pluginDir string) string {
	if pluginDir == "" {
		return ""
	}
	return filepath.Join(pluginDir, SourceArchiveDirName)
}

// ArchiveSourcesEnabled は config.json の archive_sources を読む。true・"1"・"true"・"on" だけをオンとみなす。
func ArchiveSourcesEnabled(cfg Config) bool {
	if cfg == nil {
		return false
	}
	switch value := cfg[ConfigKeyArchiveSources].(type) {
	case bool:
		return value
	case string:
		value = strings.TrimSpace(value)
		return value == "1" || strings.EqualFold(value, "true") || strings.EqualFold(value, "on")
	case float64:
		return value != 0
	}
	return false
}

// ArchiveSourcesFromForm は設定画面のチェックボックス（オンは "1"、オフは空文字）を読む。欄が無ければ ok=false。
func ArchiveSourcesFromForm(form map[string]string) (enabled bool, ok bool) {
	value, exists := form[ConfigKeyArchiveSources]
	if !exists {
		return false, false
	}
	return value == "1", true
}

// PrepareSources は構築の先頭で呼ぶ。
//
//   - enabled なら、src の中で rule が受け取るファイルを保管先へコピーする
//   - 保管先のコピーのうち、元のファイルがもう無いものと ArchiveMerge のコピーを src.Files に足して返す。
//     **保管がオフでも読む**（オフにしても、すでに保管した記録は一覧から消えない。要らなければ保管先を消す）。
//     ArchiveMerge のコピーは元と両方が返るので、プラグインは InArchive で見分けてコピーを先に読む
//   - 返す src の Exclude に保管先を入れる。プラグインのスキャンは ShouldSkipDir で保管先をたどらないこと
//     （取り込み元の指定が保管先を含むほど広いと、コピーを元と一緒に読んでしまう）
//
// 失敗（コピーできない・保管先が読めない）は report.Err に入れて返すだけで、構築は止めない。
func PrepareSources(pluginDir string, src ExpandedSource, enabled bool, rule func(path string) ArchiveRule) (ExpandedSource, ArchiveReport) {
	report := ArchiveReport{Enabled: enabled}
	archiveDir := SourceArchiveDir(pluginDir)
	if archiveDir == "" {
		return src, report
	}
	src.Exclude = append(append([]string(nil), src.Exclude...), archiveDir)

	var errs []error
	if enabled && rule != nil {
		copied, err := archiveSources(archiveDir, src, rule)
		report.Copied = copied
		if err != nil {
			errs = append(errs, err)
		}
	}

	substitutes, merged, archived, err := archivedSubstitutes(archiveDir, rule)
	report.Archived = archived
	report.Substituted = len(substitutes)
	if err != nil {
		errs = append(errs, err)
	}
	if len(substitutes) != 0 || len(merged) != 0 {
		src.Files = append(append(append([]string(nil), src.Files...), substitutes...), merged...)
	}
	report.Err = errors.Join(errs...)
	return src, report
}

// ShouldSkipDir はスキャンがこのフォルダをたどらないべきかを返す（PrepareSources が入れた保管先）。
func (s ExpandedSource) ShouldSkipDir(dir string) bool {
	for _, excluded := range s.Exclude {
		if samePath(dir, excluded) {
			return true
		}
	}
	return false
}

// InArchive は path が保管先のコピーかを返す（ArchiveMerge のコピーを元より先に読ませる並べ替えに使う）。
func (s ExpandedSource) InArchive(path string) bool {
	for _, excluded := range s.Exclude {
		if isInside(path, excluded) {
			return true
		}
	}
	return false
}

// archiveSources は src の中で rule が受け取るファイルを archiveDir へコピーする。コピーした数を返す。
func archiveSources(archiveDir string, src ExpandedSource, rule func(path string) ArchiveRule) (int, error) {
	copied := 0
	var errs []error
	failed := 0
	record := func(err error) {
		failed++
		if len(errs) < archiveMaxReportedErrors {
			errs = append(errs, err)
		}
	}
	archiveFile := func(filePath string, info fs.FileInfo) {
		absolute, err := filepath.Abs(filePath)
		if err != nil {
			absolute = filePath
		}
		if isInside(absolute, archiveDir) {
			return
		}
		fileRule := rule(absolute)
		if fileRule.Mode == ArchiveSkip {
			return
		}
		dst, ok := archivePathOf(archiveDir, absolute)
		if !ok {
			return
		}
		done, err := archiveOne(absolute, info, dst, fileRule)
		if err != nil {
			record(fmt.Errorf("error at archive %s: %w", absolute, err))
			return
		}
		if done {
			copied++
		}
	}

	for _, dir := range src.Dirs {
		if isInside(dir, archiveDir) {
			continue
		}
		_ = filepath.WalkDir(dir, func(walkPath string, entry fs.DirEntry, err error) error {
			if err != nil {
				// 途中の1フォルダが読めなくても続ける（取り込み側のスキャンと同じ扱い）
				return nil
			}
			if entry.IsDir() {
				if samePath(walkPath, archiveDir) {
					return filepath.SkipDir
				}
				return nil
			}
			if !entry.Type().IsRegular() {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return nil
			}
			archiveFile(walkPath, info)
			return nil
		})
	}
	for _, filePath := range src.Files {
		info, err := os.Stat(filePath)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		archiveFile(filePath, info)
	}

	if failed > len(errs) {
		errs = append(errs, fmt.Errorf("and %d more files could not be archived", failed-len(errs)))
	}
	return copied, errors.Join(errs...)
}

// archiveOne は1ファイルをコピーする。コピーしたら true。
//
// 一時ファイル（プロセスごとの名前）へ書いてから置き換えるので、常駐ビルダと generate_plugin_cache が
// 同時にコピーしても、読む側が書きかけのコピーを読むことはない。置き換えに失敗したら（Windows で相手が開いている）、
// 次の構築でコピーし直す。
func archiveOne(src string, info fs.FileInfo, dst string, rule ArchiveRule) (bool, error) {
	dstInfo, err := os.Stat(dst)
	exists := err == nil
	switch rule.Mode {
	case ArchiveAppendOnly:
		if exists && info.Size() <= dstInfo.Size() {
			return false, nil
		}
	case ArchiveReplace:
		if exists && dstInfo.ModTime().Unix() == info.ModTime().Unix() && dstInfo.Size() == info.Size() {
			return false, nil
		}
	case ArchiveMerge:
		if rule.Merge == nil {
			return false, nil
		}
		if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
			return false, err
		}
		return rule.Merge(src, dst)
	default:
		return false, nil
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return false, err
	}
	tmp := dst + archiveTempMarker + strconv.Itoa(os.Getpid())
	_ = os.Remove(tmp)
	if err := copyArchiveFile(src, tmp); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	// コピーの更新時刻を元に揃える（ArchiveReplace の比較と、コピーを読ませたときの差分判定のため）
	if err := os.Chtimes(tmp, info.ModTime(), info.ModTime()); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Remove(tmp)
		return false, err
	}
	return true, nil
}

// copyArchiveFile はコピーする処理（テストで失敗させるために差し替える）。
var copyArchiveFile = copyFileBytes

// copyFileBytes は src をそのまま dst へコピーする。
func copyFileBytes(src string, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}

// archivedSubstitutes は保管先のコピーのうち、元のファイルがもう無いもの（substitutes）と、
// ArchiveMerge のコピーで元がまだあるもの（merged）を返す。保管先のコピーの数も返す。
// 書きかけのコピーは読ませず、古いものは消す。ArchiveMerge の SQLite が作る付随ファイル（-journal など）も読ませない。
func archivedSubstitutes(archiveDir string, rule func(path string) ArchiveRule) (substitutes []string, merged []string, archived int, err error) {
	if _, err := os.Stat(archiveDir); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, 0, nil
		}
		return nil, nil, 0, err
	}
	err = filepath.WalkDir(archiveDir, func(walkPath string, entry fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if entry.IsDir() || !entry.Type().IsRegular() {
			return nil
		}
		if strings.Contains(entry.Name(), archiveTempMarker) {
			if info, err := entry.Info(); err == nil && time.Since(info.ModTime()) > archiveTempMaxAge {
				_ = os.Remove(walkPath)
			}
			return nil
		}
		if isSQLiteSidecar(entry.Name()) {
			return nil
		}
		original, ok := sourcePathOf(archiveDir, walkPath)
		if !ok {
			return nil
		}
		archived++
		if _, err := os.Stat(original); errors.Is(err, os.ErrNotExist) {
			substitutes = append(substitutes, walkPath)
		} else if rule != nil && rule(original).Mode == ArchiveMerge {
			merged = append(merged, walkPath)
		}
		return nil
	})
	return substitutes, merged, archived, err
}

// isSQLiteSidecar は SQLite がデータベースの隣に作るファイルか（コピーの DB を開いた跡）。
func isSQLiteSidecar(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, "-journal") || strings.HasSuffix(lower, "-wal") || strings.HasSuffix(lower, "-shm")
}

// archivePathOf は元のファイルの絶対パスを、保管先の中のパスにする。
// 元の絶対パスをそのまま階層にコピーする（C:\a\b.txt → source_archive\C\a\b.txt、\\srv\share\a → source_archive\UNC\srv\share\a、
// /a/b → source_archive/root/a/b）。祖先のフォルダ名から ID を採るプラグイン（Antigravity の会話 ID）が、
// コピーからも同じ ID を取り出せるようにするため。
func archivePathOf(archiveDir string, sourcePath string) (string, bool) {
	cleaned := filepath.Clean(sourcePath)
	if !filepath.IsAbs(cleaned) {
		return "", false
	}
	volume := filepath.VolumeName(cleaned)
	rest := strings.TrimLeft(cleaned[len(volume):], `\/`)
	var head string
	switch {
	case volume == "":
		head = "root"
	case len(volume) == 2 && volume[1] == ':':
		head = strings.ToUpper(volume[:1])
	case strings.HasPrefix(volume, `\\`) || strings.HasPrefix(volume, `//`):
		parts := strings.FieldsFunc(volume, func(r rune) bool { return r == '\\' || r == '/' })
		if len(parts) != 2 {
			return "", false
		}
		head = filepath.Join("UNC", parts[0], parts[1])
	default:
		return "", false
	}
	if rest == "" {
		return "", false
	}
	return filepath.Join(archiveDir, head, rest), true
}

// sourcePathOf は保管先の中のパスを、元のファイルの絶対パスに戻す（archivePathOf の逆）。
func sourcePathOf(archiveDir string, archivedPath string) (string, bool) {
	rel, err := filepath.Rel(archiveDir, archivedPath)
	if err != nil || rel == "." || strings.HasPrefix(rel, "..") {
		return "", false
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if runtime.GOOS == "windows" {
		switch {
		case len(parts) >= 2 && len(parts[0]) == 1 && isASCIILetter(parts[0][0]):
			return parts[0] + `:\` + filepath.Join(parts[1:]...), true
		case len(parts) >= 4 && parts[0] == "UNC":
			return `\\` + parts[1] + `\` + parts[2] + `\` + filepath.Join(parts[3:]...), true
		}
		return "", false
	}
	if len(parts) >= 2 && parts[0] == "root" {
		return "/" + filepath.Join(parts[1:]...), true
	}
	return "", false
}

func isASCIILetter(b byte) bool {
	return ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// samePath は2つのパスが同じ場所かを返す（Windows は大文字小文字を区別しない）。
func samePath(a string, b string) bool {
	a, b = filepath.Clean(a), filepath.Clean(b)
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// isInside は path が dir の中（dir 自身を含む）かを返す。
func isInside(path string, dir string) bool {
	if dir == "" {
		return false
	}
	if samePath(path, dir) {
		return true
	}
	cleanPath, cleanDir := filepath.Clean(path), filepath.Clean(dir)
	if runtime.GOOS == "windows" {
		cleanPath, cleanDir = strings.ToLower(cleanPath), strings.ToLower(cleanDir)
	}
	rel, err := filepath.Rel(cleanDir, cleanPath)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
