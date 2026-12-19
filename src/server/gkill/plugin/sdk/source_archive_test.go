package sdk

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// 取り込み元のログの保管（source_archive.go。ADR-0324）。

func appendOnlyRule(string) ArchiveRule { return ArchiveRule{Mode: ArchiveAppendOnly} }

func writeFileAt(t *testing.T, path string, content string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

func readFileString(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func archivedPathFor(t *testing.T, pluginDir string, sourcePath string) string {
	t.Helper()
	archived, ok := archivePathOf(SourceArchiveDir(pluginDir), sourcePath)
	if !ok {
		t.Fatalf("archivePathOf(%s) がコピー先を返さない", sourcePath)
	}
	return archived
}

// 追記だけのログは、新しいファイルと大きくなったファイルだけをコピーし、元が縮んでもコピーを縮めない
func TestPrepareSources_AppendOnlyCopiesNewAndGrownFilesOnly(t *testing.T) {
	sourceDir := t.TempDir()
	pluginDir := t.TempDir()
	logPath := filepath.Join(sourceDir, "sessions", "a.jsonl")
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFileAt(t, logPath, "line1\n", base)
	src := ExpandSourcePatterns([]string{sourceDir})

	_, report := PrepareSources(pluginDir, src, true, appendOnlyRule)
	if report.Err != nil || report.Copied != 1 || report.Archived != 1 || report.Substituted != 0 {
		t.Fatalf("1回目の report = %+v, want コピーした1・保管1・代わり0", report)
	}
	archived := archivedPathFor(t, pluginDir, logPath)
	if got := readFileString(t, archived); got != "line1\n" {
		t.Fatalf("コピーの中身 = %q", got)
	}
	if info, err := os.Stat(archived); err != nil || !info.ModTime().Equal(base) {
		t.Fatalf("コピーの更新時刻が元に揃っていない: %v %v", info.ModTime(), err)
	}

	// 変わっていなければコピーしない
	if _, report := PrepareSources(pluginDir, src, true, appendOnlyRule); report.Copied != 0 {
		t.Fatalf("2回目に %d 件コピーした, want 0", report.Copied)
	}

	// 追記されたらコピーし直す
	writeFileAt(t, logPath, "line1\nline2\n", base.Add(time.Minute))
	if _, report := PrepareSources(pluginDir, src, true, appendOnlyRule); report.Copied != 1 {
		t.Fatalf("追記の後に %d 件コピーした, want 1", report.Copied)
	}
	if got := readFileString(t, archived); got != "line1\nline2\n" {
		t.Fatalf("追記の後のコピー = %q", got)
	}

	// 元が切り詰められても、コピーは長いほうを残す
	writeFileAt(t, logPath, "x\n", base.Add(2*time.Minute))
	if _, report := PrepareSources(pluginDir, src, true, appendOnlyRule); report.Copied != 0 {
		t.Fatalf("元が縮んだのに %d 件コピーした, want 0", report.Copied)
	}
	if got := readFileString(t, archived); got != "line1\nline2\n" {
		t.Fatalf("元が縮んだ後のコピー = %q, want 長いほうを残す", got)
	}
}

// 書き換えられるファイル（スレッド名の表など）は、更新時刻か大きさが違えばコピーし直す（縮んでもコピーする）
func TestPrepareSources_ReplaceFollowsRewrites(t *testing.T) {
	sourceDir := t.TempDir()
	pluginDir := t.TempDir()
	indexPath := filepath.Join(sourceDir, "session_index.jsonl")
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFileAt(t, indexPath, "long long content\n", base)
	src := ExpandSourcePatterns([]string{indexPath})
	rule := func(string) ArchiveRule { return ArchiveRule{Mode: ArchiveReplace} }

	if _, report := PrepareSources(pluginDir, src, true, rule); report.Copied != 1 {
		t.Fatalf("1回目に %d 件コピーした, want 1", report.Copied)
	}
	writeFileAt(t, indexPath, "short\n", base.Add(time.Minute))
	if _, report := PrepareSources(pluginDir, src, true, rule); report.Copied != 1 {
		t.Fatalf("書き換えの後に %d 件コピーした, want 1", report.Copied)
	}
	if got := readFileString(t, archivedPathFor(t, pluginDir, indexPath)); got != "short\n" {
		t.Fatalf("書き換えの後のコピー = %q", got)
	}
	if _, report := PrepareSources(pluginDir, src, true, rule); report.Copied != 0 {
		t.Fatalf("変わっていないのに %d 件コピーした, want 0", report.Copied)
	}
}

// コピーは元が消えたものだけを読ませる。保管がオフでも、保管済みのコピーは読ませる
func TestPrepareSources_SubstitutesOnlyMissingOriginals(t *testing.T) {
	sourceDir := t.TempDir()
	pluginDir := t.TempDir()
	keptPath := filepath.Join(sourceDir, "kept.jsonl")
	deletedPath := filepath.Join(sourceDir, "deleted.jsonl")
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFileAt(t, keptPath, "a\n", base)
	writeFileAt(t, deletedPath, "b\n", base)
	src := ExpandSourcePatterns([]string{sourceDir})

	prepared, report := PrepareSources(pluginDir, src, true, appendOnlyRule)
	if report.Substituted != 0 || len(prepared.Files) != len(src.Files) {
		t.Fatalf("元が全部あるのにコピーを読ませた: report=%+v files=%v", report, prepared.Files)
	}

	if err := os.Remove(deletedPath); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{true, false} {
		prepared, report = PrepareSources(pluginDir, ExpandSourcePatterns([]string{sourceDir}), enabled, appendOnlyRule)
		want := archivedPathFor(t, pluginDir, deletedPath)
		if report.Substituted != 1 || !slices.Contains(prepared.Files, want) {
			t.Fatalf("enabled=%v: 消えた元のコピーを読ませていない: report=%+v files=%v", enabled, report, prepared.Files)
		}
		if slices.Contains(prepared.Files, archivedPathFor(t, pluginDir, keptPath)) {
			t.Fatalf("enabled=%v: 元があるコピーまで読ませた: %v", enabled, prepared.Files)
		}
	}
}

// 取り込み元の指定が保管先を含むほど広くても、保管先をコピーし直さず、スキャンでも中に入らせない
func TestPrepareSources_DoesNotArchiveTheArchive(t *testing.T) {
	root := t.TempDir()
	pluginDir := filepath.Join(root, "plugins", "testuser", "gkill_plugin_test")
	base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	writeFileAt(t, filepath.Join(root, "logs", "a.jsonl"), "a\n", base)
	src := ExpandSourcePatterns([]string{root})

	for range 3 {
		prepared, report := PrepareSources(pluginDir, src, true, appendOnlyRule)
		if report.Err != nil {
			t.Fatal(report.Err)
		}
		if report.Archived != 1 {
			t.Fatalf("保管先のコピーが %d 件, want 1（保管先をコピーし直している）", report.Archived)
		}
		if !prepared.ShouldSkipDir(SourceArchiveDir(pluginDir)) {
			t.Fatal("PrepareSources の結果が保管先をたどらせる")
		}
		if prepared.ShouldSkipDir(filepath.Join(root, "logs")) {
			t.Fatal("取り込み元のフォルダまでスキャンさせない")
		}
	}
}

// コピーできなかったら報告だけして構築は続け、次の構築でコピーし直す。書きかけのコピーは残さない
func TestPrepareSources_FailedCopyIsRetriedNextTime(t *testing.T) {
	sourceDir := t.TempDir()
	pluginDir := t.TempDir()
	logPath := filepath.Join(sourceDir, "a.jsonl")
	writeFileAt(t, logPath, "a\n", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	src := ExpandSourcePatterns([]string{sourceDir})

	restore := copyArchiveFile
	copyArchiveFile = func(src string, dst string) error {
		if err := os.WriteFile(dst, []byte("partial"), 0o644); err != nil {
			return err
		}
		return errors.New("disk full")
	}
	_, report := PrepareSources(pluginDir, src, true, appendOnlyRule)
	copyArchiveFile = restore
	if report.Err == nil || !strings.Contains(report.Err.Error(), "disk full") || report.Copied != 0 {
		t.Fatalf("失敗が報告されない: %+v", report)
	}
	if report.Archived != 0 {
		t.Fatalf("書きかけのコピーが %d 件残っている", report.Archived)
	}
	entries, _ := filepath.Glob(filepath.Join(filepath.Dir(archivedPathFor(t, pluginDir, logPath)), "*"))
	if len(entries) != 0 {
		t.Fatalf("書きかけのファイルが残っている: %v", entries)
	}

	if _, report := PrepareSources(pluginDir, src, true, appendOnlyRule); report.Err != nil || report.Copied != 1 {
		t.Fatalf("次の構築でコピーし直さない: %+v", report)
	}
}

// 書きかけのコピー（強制終了されたプロセスの残り）は読ませず、古いものは消す
func TestArchivedSubstitutes_SkipsAndCleansTempFiles(t *testing.T) {
	pluginDir := t.TempDir()
	archiveDir := SourceArchiveDir(pluginDir)
	sourcePath := filepath.Join(t.TempDir(), "gone.jsonl")
	archived, _ := archivePathOf(archiveDir, sourcePath)
	oldTemp := archived + archiveTempMarker + "1"
	freshTemp := archived + archiveTempMarker + "2"
	writeFileAt(t, oldTemp, "x", time.Now().Add(-archiveTempMaxAge-time.Hour))
	writeFileAt(t, freshTemp, "x", time.Now())

	writeFileAt(t, archived+"-journal", "x", time.Now())
	substitutes, _, count, err := archivedSubstitutes(archiveDir, nil)
	if err != nil {
		t.Fatal(err)
	}
	if count != 0 || len(substitutes) != 0 {
		t.Fatalf("書きかけ・SQLite の付随ファイルをコピーとして数えた: count=%d substitutes=%v", count, substitutes)
	}
	if _, err := os.Stat(oldTemp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("古い書きかけが消えていない: %v", err)
	}
	if _, err := os.Stat(freshTemp); err != nil {
		t.Fatalf("新しい書きかけ（別のプロセスが書いている途中）まで消した: %v", err)
	}
}

// コピー先は元の絶対パスをそのまま階層にする（祖先のフォルダ名から ID を取り出すプラグインが、コピーからも同じ ID を取り出せる）
func TestArchivePathOf_RoundTrip(t *testing.T) {
	archiveDir := filepath.Join(t.TempDir(), SourceArchiveDirName)
	sources := []string{filepath.Join(t.TempDir(), "brain", "01234567-89ab-cdef-0123-456789abcdef", "transcript_full.jsonl")}
	if runtime.GOOS == "windows" {
		sources = append(sources, `\\server\share\logs\a.txt`, `c:\Users\testuser\a.jsonl`)
	}
	for _, source := range sources {
		archived, ok := archivePathOf(archiveDir, source)
		if !ok {
			t.Fatalf("archivePathOf(%s) = false", source)
		}
		if !isInside(archived, archiveDir) {
			t.Fatalf("コピー先 %s が保管先の外", archived)
		}
		if !strings.Contains(filepath.ToSlash(archived), "/01234567-89ab-cdef-0123-456789abcdef/") && strings.Contains(source, "01234567") {
			t.Fatalf("コピー先 %s に会話 ID のフォルダが残っていない", archived)
		}
		back, ok := sourcePathOf(archiveDir, archived)
		if !ok || !samePath(back, source) {
			t.Fatalf("sourcePathOf(%s) = %s %v, want %s", archived, back, ok, source)
		}
	}
	if _, ok := archivePathOf(archiveDir, "relative/a.txt"); ok {
		t.Fatal("相対パスにコピー先を返した")
	}
}

func TestArchiveSourcesEnabledAndForm(t *testing.T) {
	cases := []struct {
		cfg  Config
		want bool
	}{
		{nil, false},
		{Config{}, false}, // キーが無い config.json は保管しない（利用者が気づかないうちにディスクを使い始めない）
		{Config{ConfigKeyArchiveSources: true}, true},
		{Config{ConfigKeyArchiveSources: false}, false},
		{Config{ConfigKeyArchiveSources: "1"}, true},
		{Config{ConfigKeyArchiveSources: "on"}, true},
		{Config{ConfigKeyArchiveSources: ""}, false},
		{Config{ConfigKeyArchiveSources: float64(1)}, true},
	}
	for _, c := range cases {
		if got := ArchiveSourcesEnabled(c.cfg); got != c.want {
			t.Errorf("ArchiveSourcesEnabled(%v) = %v, want %v", c.cfg, got, c.want)
		}
	}
	if enabled, ok := ArchiveSourcesFromForm(map[string]string{ConfigKeyArchiveSources: "1"}); !ok || !enabled {
		t.Error("チェックありの '1' をオンと読まない")
	}
	if enabled, ok := ArchiveSourcesFromForm(map[string]string{ConfigKeyArchiveSources: ""}); !ok || enabled {
		t.Error("チェックなしの '' をオフと読まない")
	}
	if _, ok := ArchiveSourcesFromForm(map[string]string{}); ok {
		t.Error("欄が無いのに ok を返した")
	}
}

// 元から行が消えることのある索引（ArchiveMerge）は毎回 Merge を呼び、コピーは元があっても読ませる。元が消えたら代わりとして数える
func TestPrepareSources_MergeAlwaysReadsArchivedCopy(t *testing.T) {
	sourceDir := t.TempDir()
	pluginDir := t.TempDir()
	indexPath := filepath.Join(sourceDir, "index.jsonl")
	writeFileAt(t, indexPath, "a\n", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC))
	calls := 0
	rule := func(path string) ArchiveRule {
		return ArchiveRule{Mode: ArchiveMerge, Merge: func(src string, archived string) (bool, error) {
			calls++
			data, err := os.ReadFile(src)
			if err != nil {
				return false, err
			}
			previous, _ := os.ReadFile(archived)
			if strings.Contains(string(previous), string(data)) {
				return false, nil
			}
			return true, os.WriteFile(archived, append(previous, data...), 0o644)
		}}
	}
	archived := archivedPathFor(t, pluginDir, indexPath)

	for round := range 2 {
		prepared, report := PrepareSources(pluginDir, ExpandSourcePatterns([]string{sourceDir}), true, rule)
		if report.Err != nil {
			t.Fatal(report.Err)
		}
		if calls != round+1 {
			t.Fatalf("Merge を %d 回呼んだ, want %d（毎回呼ぶ）", calls, round+1)
		}
		if wantCopied := 1 - round; report.Copied != wantCopied {
			t.Fatalf("round %d: Copied = %d, want %d（変わったときだけ数える）", round, report.Copied, wantCopied)
		}
		if !slices.Contains(prepared.Files, archived) || !prepared.InArchive(archived) || prepared.InArchive(indexPath) {
			t.Fatalf("元があるのに統合のコピーを読ませない、または見分けられない: %v", prepared.Files)
		}
		if report.Substituted != 0 {
			t.Fatalf("元があるのに代わりとして数えた: %+v", report)
		}
	}

	if err := os.Remove(indexPath); err != nil {
		t.Fatal(err)
	}
	prepared, report := PrepareSources(pluginDir, ExpandSourcePatterns([]string{sourceDir}), false, rule)
	if report.Substituted != 1 || !slices.Contains(prepared.Files, archived) {
		t.Fatalf("元が消えた統合のコピーを代わりに読ませない: %+v %v", report, prepared.Files)
	}
	if got := readFileString(t, archived); got != "a\n" {
		t.Fatalf("コピーの中身 = %q", got)
	}
}
