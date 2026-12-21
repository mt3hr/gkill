package sdk

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"
)

// 前回あって今回見つからないものを、「消えた」と「今は確かめられない」に分ける（ADR-0325）。

var presenceTestTime = time.Date(2024, 1, 15, 10, 30, 0, 0, time.UTC)

// assertSplit は、missing のうち行を残すものが wantKept と一致することを確かめる。
func assertSplit(t *testing.T, src ExpandedSource, missing []string, wantKept []string) {
	t.Helper()
	gone, kept := src.SplitMissing(missing)
	if !slices.Equal(kept, wantKept) && len(kept)+len(wantKept) != 0 {
		t.Errorf("残すもの = %v, want %v", kept, wantKept)
	}
	if len(gone)+len(kept) != len(missing) {
		t.Errorf("gone=%v kept=%v を合わせても missing=%v にならない", gone, kept, missing)
	}
}

// つながっている場所から消えたファイル・フォルダは、次の構築ですぐ消してよい（猶予を付けない）
func TestSplitMissing_DeletedSourcesAreGone(t *testing.T) {
	root := filepath.Join(t.TempDir(), "logs")
	kept := filepath.Join(root, "a", "kept.jsonl")
	writeFileAt(t, kept, "x", presenceTestTime)
	deletedFile := filepath.Join(root, "a", "deleted.jsonl")
	deletedFolder := filepath.Join(root, "b", "c", "deleted.jsonl")

	for name, pattern := range map[string]string{
		"フォルダ":      root,
		"ワイルドカード":   filepath.Join(filepath.Dir(root), "lo*"),
		"2つの*":      filepath.Join(root, "**", "*.jsonl"),
		"消えたファイル自身": deletedFile,
	} {
		t.Run(name, func(t *testing.T) {
			assertSplit(t, ExpandSourcePatterns([]string{pattern}), []string{deletedFile, deletedFolder}, nil)
		})
	}

	// 取り込み元のフォルダごと消えても、親を読めれば消えたと分かる
	if err := os.RemoveAll(root); err != nil {
		t.Fatal(err)
	}
	assertSplit(t, ExpandSourcePatterns([]string{root}), []string{kept}, nil)
}

// ドライブが外れている間は残す。設定から外した場所の行は、外れていても消す
func TestSplitMissing_UnpluggedDriveIsKeptUnlessRemovedFromConfig(t *testing.T) {
	mountParent := filepath.Join(t.TempDir(), "mount")
	t.Cleanup(SetMountParentForTesting(mountParent))
	drive := filepath.Join(mountParent, "drive")
	source := filepath.Join(drive, "logs_2024")
	file := filepath.Join(source, "a", "log.jsonl")
	if err := os.MkdirAll(mountParent, 0o755); err != nil {
		t.Fatal(err)
	}

	patterns := map[string][]string{
		"フォルダ":    {source},
		"ワイルドカード": {filepath.Join(drive, "logs_*")},
		"2つの*":    {filepath.Join(drive, "**", "*.jsonl")},
	}
	for name, pattern := range patterns {
		t.Run(name, func(t *testing.T) {
			assertSplit(t, ExpandSourcePatterns(pattern), []string{file}, []string{file})
		})
	}
	other := filepath.Join(drive, "other")
	assertSplit(t, ExpandSourcePatterns([]string{other}), []string{file}, nil)
	assertSplit(t, ExpandSourcePatterns(nil), []string{file}, nil)
	// 名前の先頭が同じだけの別のフォルダは、設定に入っているとはみなさない
	assertSplit(t, ExpandSourcePatterns([]string{filepath.Join(drive, "logs_20")}), []string{file}, nil)

	// 固定のフォルダにつなぐ場合（/mnt/nas）は、外すとフォルダが空になる
	if err := os.MkdirAll(drive, 0o755); err != nil {
		t.Fatal(err)
	}
	assertSplit(t, ExpandSourcePatterns([]string{source}), []string{file}, []string{file})
	// 中身があれば、つながっているので消えたと分かる
	writeFileAt(t, filepath.Join(drive, "readme.txt"), "x", presenceTestTime)
	assertSplit(t, ExpandSourcePatterns([]string{source}), []string{file}, nil)
}

// Windows では、外れたドライブはドライブ文字ごと無くなる
func TestSplitMissing_MissingDriveLetterIsKept(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("ドライブ文字は Windows だけ")
	}
	root := ""
	for letter := 'Z'; letter >= 'D'; letter-- {
		if _, err := os.Stat(string(letter) + `:\`); errors.Is(err, os.ErrNotExist) {
			root = string(letter) + `:\`
			break
		}
	}
	if root == "" {
		t.Skip("使われていないドライブ文字が無い")
	}
	file := filepath.Join(root, "logs", "log.jsonl")
	entry := filepath.Join(root, "logs", "a.zip") + zipEntrySeparator + "dir/a.csv"
	assertSplit(t, ExpandSourcePatterns([]string{filepath.Join(root, "logs")}), []string{file, entry}, []string{file, entry})
}

// 読めなかったフォルダの中と、一覧を読めない親の下は、消えたと言えない
func TestSplitMissing_UnreadableFoldersAreKept(t *testing.T) {
	root := t.TempDir()
	unreadable := filepath.Join(root, "unreadable")
	inUnreadable := filepath.Join(unreadable, "log.jsonl")
	elsewhere := filepath.Join(root, "readable", "log.jsonl")
	src := ExpandSourcePatterns([]string{root})
	src.MarkUnreadable(unreadable)
	// 読めなかった場所の下だけを残し、ほかの場所の削除は続ける
	assertSplit(t, src, []string{inUnreadable, elsewhere}, []string{inUnreadable})

	readDirForPresence = func(string) ([]os.DirEntry, error) { return nil, os.ErrPermission }
	t.Cleanup(func() { readDirForPresence = os.ReadDir })
	assertSplit(t, ExpandSourcePatterns([]string{root}), []string{elsewhere}, []string{elsewhere})
}

// 今もあるファイルは、スキャンした場所の中ならプラグインが採らなかったもの、外ならスキャンできなかったもの
func TestSplitMissing_ExistingFileOutsideScanIsKept(t *testing.T) {
	root := filepath.Join(t.TempDir(), "logs")
	file := filepath.Join(root, "log.jsonl")
	// 展開したときは無く、その後につながった
	before := ExpandSourcePatterns([]string{root})
	writeFileAt(t, file, "x", presenceTestTime)
	assertSplit(t, before, []string{file}, []string{file})
	assertSplit(t, ExpandSourcePatterns([]string{root}), []string{file}, nil)
}

// 保管先のコピー（ADR-0324）は、元が戻れば読まなくなるので行を消す。設定に入っていなくても判定する
func TestSplitMissing_ArchivedCopies(t *testing.T) {
	pluginDir := t.TempDir()
	root := filepath.Join(t.TempDir(), "logs")
	file := filepath.Join(root, "log.jsonl")
	writeFileAt(t, file, "x", presenceTestTime)
	archived := archivedPathFor(t, pluginDir, file)

	src, _ := PrepareSources(pluginDir, ExpandSourcePatterns([]string{root}), true, appendOnlyRule)
	assertSplit(t, src, []string{archived}, nil)

	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	src, _ = PrepareSources(pluginDir, ExpandSourcePatterns([]string{root}), false, appendOnlyRule)
	assertSplit(t, src, []string{archived}, nil) // 読ませたうえで、プラグインが採らなかった
	src.Files = nil                              // 保管先のスキャンに失敗した
	assertSplit(t, src, []string{archived}, []string{archived})

	if err := os.Remove(archived); err != nil {
		t.Fatal(err)
	}
	src, _ = PrepareSources(pluginDir, ExpandSourcePatterns([]string{root}), false, appendOnlyRule)
	assertSplit(t, src, []string{archived}, nil) // 利用者がコピーを消した
}

// ZIP は、開けたものの中に無いエントリと消えた ZIP だけを「消えた」とみなす
func TestSourceSetSplitMissing(t *testing.T) {
	dir := t.TempDir()
	good, broken := filepath.Join(dir, "good.zip"), filepath.Join(dir, "broken.zip")
	buildTestZip(t, good, presenceTestTime, map[string]string{"dir/a.csv": "x"})
	writeFileAt(t, broken, "not a zip", presenceTestTime)
	set := mustOpenSources(t, []string{dir}, nil)

	goneEntry := good + zipEntrySeparator + "dir/old.csv"
	goneZip := filepath.Join(dir, "deleted.zip") + zipEntrySeparator + "dir/a.csv"
	brokenEntry := broken + zipEntrySeparator + "dir/a.csv"
	gone, kept := set.SplitMissing([]string{goneEntry, goneZip, brokenEntry, broken})
	if !slices.Equal(gone, []string{goneEntry, goneZip}) || !slices.Equal(kept, []string{brokenEntry, broken}) {
		t.Errorf("gone=%v kept=%v", gone, kept)
	}
}

func TestSourceFileOf(t *testing.T) {
	for cached, want := range map[string]string{
		"/logs/a.jsonl":              "/logs/a.jsonl",
		"/logs/a.zip":                "/logs/a.zip",
		"/logs/a.zip!/dir/b.csv":     "/logs/a.zip",
		"/logs/a.ZIP!/dir!/b.csv":    "/logs/a.ZIP",
		"/logs/wow!/a.zip!/b!/c.csv": "/logs/wow!/a.zip",
	} {
		if got := sourceFileOf(cached); got != want {
			t.Errorf("sourceFileOf(%q) = %q, want %q", cached, got, want)
		}
	}
}

func TestIsMountParentPath(t *testing.T) {
	for dir, want := range map[string]bool{
		"/Volumes": true, "/media": true, "/media/testuser": true, "/run/media/testuser": true, "/mnt": true, "/storage": true,
		"/": false, "/mnt/nas": false, "/media/testuser/drive": false, "/home/testuser": false, "/storage/emulated/0": false,
	} {
		if got := isMountParentPath(dir); got != want {
			t.Errorf("isMountParentPath(%q) = %v, want %v", dir, got, want)
		}
	}
}

// 開いた後に読めなくなったことを、エントリを読む側が分かる
func TestArchiveReadFailed(t *testing.T) {
	dir := t.TempDir()
	buildTestZip(t, filepath.Join(dir, "a.zip"), presenceTestTime, map[string]string{"a.csv": "x"})
	entry := mustOpenSources(t, []string{dir}, nil).Entries()[0]
	if _, err := entry.ReadHead(1); err != nil || entry.ArchiveReadFailed() {
		t.Fatalf("読めるのに失敗した: err=%v failed=%v", err, entry.ArchiveReadFailed())
	}
	restore := SetArchiveReadErrorForTesting(os.ErrClosed)
	_, err := entry.ReadHead(1)
	restore()
	if err == nil || !entry.ArchiveReadFailed() {
		t.Errorf("読み取りの失敗が伝わらない: err=%v failed=%v", err, entry.ArchiveReadFailed())
	}
}
