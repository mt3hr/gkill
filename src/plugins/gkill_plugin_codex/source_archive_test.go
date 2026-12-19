package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 取り込み元のログの保管（ADR-0324）。

func kyouIDs(t *testing.T, c *cache) []string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT kyou_id FROM kyou_cache ORDER BY kyou_id`)
	if err != nil {
		t.Fatalf("select: %v", err)
	}
	defer func() { _ = rows.Close() }()
	ids := []string{}
	for rows.Next() {
		id := ""
		if err := rows.Scan(&id); err != nil {
			t.Fatalf("scan: %v", err)
		}
		ids = append(ids, id)
	}
	return ids
}

// 保管しておけば、元のロールアウトとスレッド名の表が消えても、同じ ID の記録が残る（保管をやめてもコピーは読む）
func TestArchivedLogsKeepKyousAfterOriginalsAreDeleted(t *testing.T) {
	for _, offAfterArchive := range []bool{false, true} {
		c, pluginDir := newTestCache(t)
		sourceDir := stageSources(t, "parent", "sub", "old", "index")
		config := testConfig(sourceDir)
		config.ArchiveSources = true
		if err := c.build(pluginDir, config); err != nil {
			t.Fatalf("build: %v", err)
		}
		before := kyouIDs(t, c)
		if len(before) == 0 {
			t.Fatal("取り込めていない")
		}
		if got := c.getMeta(sdk.ArchiveMetaFiles); got != "4" {
			t.Fatalf("保管した数 = %s, want 4（ロールアウト3つとスレッド名の表）", got)
		}

		entries, err := os.ReadDir(sourceDir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if err := os.Remove(filepath.Join(sourceDir, entry.Name())); err != nil {
				t.Fatal(err)
			}
		}
		config.ArchiveSources = !offAfterArchive
		if err := c.build(pluginDir, config); err != nil {
			t.Fatalf("build after delete: %v", err)
		}
		if after := kyouIDs(t, c); !slices.Equal(before, after) {
			t.Fatalf("off=%v: 元を消したら記録が変わった\nbefore=%v\nafter =%v", offAfterArchive, before, after)
		}
		if got := c.getMeta(sdk.ArchiveMetaSubstituted); got != "4" {
			t.Fatalf("off=%v: コピーから読んだ数 = %s, want 4", offAfterArchive, got)
		}
		if got := countRows(t, c, `SELECT COUNT(*) FROM kyou_cache WHERE title != ''`); got == 0 {
			t.Fatalf("off=%v: スレッド名の表のコピーを読んでいない", offAfterArchive)
		}
	}
}

// 同じスレッドのロールアウトが2か所にあるとき、片方を消してもスレッドは消えない（大きいほうだけを読む）
func TestDuplicateRolloutKeepsThreadWhenOneCopyIsRemoved(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "parent", "sub", "old")
	mirrorDir := stageSources(t, "parent")
	config := testConfig(sourceDir)
	config.Patterns = []string{sourceDir, mirrorDir}
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	before := countRows(t, c, `SELECT COUNT(*) FROM kyou_cache WHERE thread_id = ?`, parentThreadID)
	if before == 0 {
		t.Fatal("親スレッドを取り込めていない")
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE thread_id = ?`, parentThreadID); got != 1 {
		t.Fatalf("同じスレッドのファイルを %d 個読んだ, want 1", got)
	}

	// 読んでいるほうを先に消す（読んでいないほうを消しても file_cache に行が無く、何も起きない）
	ingested := ""
	if err := c.conn().QueryRow(`SELECT path FROM file_cache WHERE thread_id = ?`, parentThreadID).Scan(&ingested); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(sourceDir, filepath.Base(parentFixture()))
	if filepath.Dir(ingested) == sourceDir {
		other = filepath.Join(mirrorDir, filepath.Base(parentFixture()))
	}
	for i, path := range []string{ingested, other} {
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := c.build(pluginDir, config); err != nil {
			t.Fatalf("build: %v", err)
		}
		got := countRows(t, c, `SELECT COUNT(*) FROM kyou_cache WHERE thread_id = ?`, parentThreadID)
		if i == 0 && got != before {
			t.Fatalf("読んでいたほうを消したら親スレッドの記録が %d → %d 件になった（残ったほうで読み直していない）", before, got)
		}
		if i == 0 && countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE path = ?`, other) != 1 {
			t.Fatal("残ったほうを読んでいない")
		}
		if i == 1 && got != 0 {
			t.Fatalf("両方消したのに親スレッドの記録が %d 件残っている", got)
		}
	}
}

// 新しい雛形は保管をオンにし、キーの無い既存の config.json はオフとして読む
func TestArchiveSourcesDefaultAndMissingKey(t *testing.T) {
	if enabled, _ := defaultConfigIn("ja")[sdk.ConfigKeyArchiveSources].(bool); !enabled {
		t.Error("雛形の archive_sources が true でない")
	}
	pluginDir := t.TempDir()
	if err := sdk.SaveConfig(pluginDir, sdk.Config{configKeySourceDirs: []string{"x"}}); err != nil {
		t.Fatal(err)
	}
	if configOf(pluginDir, nil).ArchiveSources {
		t.Error("archive_sources の無い config.json を保管オンと読んだ")
	}
	if err := sdk.SaveConfig(pluginDir, sdk.Config{configKeySourceDirs: []string{"x"}, sdk.ConfigKeyArchiveSources: true}); err != nil {
		t.Fatal(err)
	}
	if !configOf(pluginDir, nil).ArchiveSources {
		t.Error("archive_sources: true を読まない")
	}
}

// 前のバージョンは同じスレッドのファイルを2つとも読んでいた。その状態から片方を外しても（大きいほうだけを読むようになっても）、
// スレッドは消えず、残ったほうで読み直す
func TestThreadSurvivesWhenOldCacheHadBothCopies(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "parent", "sub", "old")
	mirrorDir := stageSources(t, "parent")
	config := testConfig(sourceDir)
	config.Patterns = []string{sourceDir, mirrorDir}
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	before := countRows(t, c, `SELECT COUNT(*) FROM kyou_cache WHERE thread_id = ?`, parentThreadID)

	// 読んでいないほうの行を、読んだほうのコピーとして足す（前のバージョンのキャッシュの形）
	ingested := ""
	if err := c.conn().QueryRow(`SELECT path FROM file_cache WHERE thread_id = ?`, parentThreadID).Scan(&ingested); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(sourceDir, filepath.Base(parentFixture()))
	if filepath.Dir(ingested) == sourceDir {
		other = filepath.Join(mirrorDir, filepath.Base(parentFixture()))
	}
	for _, statement := range []string{
		`CREATE TEMP TABLE old_row AS SELECT * FROM file_cache WHERE path = ?`,
		`UPDATE old_row SET path = ?`,
		`INSERT INTO file_cache SELECT * FROM old_row`,
	} {
		arg := ingested
		if statement == `UPDATE old_row SET path = ?` {
			arg = other
		}
		if _, err := c.conn().Exec(statement, arg); err != nil {
			t.Fatalf("%s: %v", statement, err)
		}
	}

	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM kyou_cache WHERE thread_id = ?`, parentThreadID); got != before {
		t.Fatalf("読まなくなったほうを外したら親スレッドの記録が %d → %d 件になった", before, got)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE thread_id = ?`, parentThreadID); got != 1 {
		t.Fatalf("同じスレッドのファイルの行が %d, want 1", got)
	}
}

// スレッド名の表は行をコピーへ反映する。元から行が消えても、キャッシュを作り直したあとも名前が残る
func TestArchivedSessionIndexKeepsTitlesOfRemovedRows(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "parent", "sub", "old", "index")
	config := testConfig(sourceDir)
	config.ArchiveSources = true
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	titleOf := func() string {
		title := ""
		_ = c.conn().QueryRow(`SELECT title FROM thread_title WHERE thread_id = ?`, parentThreadID).Scan(&title)
		return title
	}
	if got := titleOf(); got != "バグ修正スレッド" {
		t.Fatalf("スレッド名 = %q", got)
	}

	// Codex が表を書き直し、親スレッドの行が消えて、別のスレッドの名前が変わった
	indexPath := filepath.Join(sourceDir, "session_index.jsonl")
	rewritten := `{"id":"00000000-0000-7000-8000-000000000003","thread_name":"リネームした古いバージョン","updated_at":"2026-01-03T00:00:00.0000000Z"}` + "\n"
	if err := os.WriteFile(indexPath, []byte(rewritten), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}

	// キャッシュを消して作り直す（clear_cache・スキーマの更新と同じ）
	_ = c.db.Close()
	c.db = nil
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(sdk.CacheDBPath(pluginDir) + suffix)
	}
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("rebuild: %v", err)
	}
	if got := titleOf(); got != "バグ修正スレッド" {
		t.Fatalf("元の表から消えたスレッドの名前が作り直しで消えた: %q", got)
	}
	renamed := ""
	_ = c.conn().QueryRow(`SELECT title FROM thread_title WHERE thread_id = ?`, "00000000-0000-7000-8000-000000000003").Scan(&renamed)
	if renamed != "リネームした古いバージョン" {
		t.Fatalf("元で変わった名前がコピーより優先されていない: %q", renamed)
	}
}

// コピーに足すのは、スレッドごとの元の最後の行がコピーと違うときだけ（名前を戻したときも足す）
func TestMergeSessionIndexAppendsOnlyChangedLatestLines(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "session_index.jsonl")
	archived := filepath.Join(dir, "archived", "session_index.jsonl")
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	line := func(id, name string) string {
		return `{"id":"` + id + `","thread_name":"` + name + `"}` + "\n"
	}
	steps := []struct {
		original    string
		wantChanged bool
		wantTitles  map[string]string
	}{
		{line("A", "n1") + line("A", "n2") + line("B", "b"), true, map[string]string{"a": "n2", "b": "b"}},
		{line("A", "n1") + line("A", "n2") + line("B", "b"), false, map[string]string{"a": "n2", "b": "b"}},
		{line("A", "n2") + line("A", "n1"), true, map[string]string{"a": "n1", "b": "b"}},
	}
	for i, step := range steps {
		if err := os.WriteFile(src, []byte(step.original), 0o600); err != nil {
			t.Fatal(err)
		}
		changed, err := mergeSessionIndex(src, archived)
		if err != nil {
			t.Fatal(err)
		}
		if changed != step.wantChanged {
			t.Fatalf("step %d: changed = %v, want %v", i, changed, step.wantChanged)
		}
		titles, err := readSessionIndex(archived)
		if err != nil {
			t.Fatal(err)
		}
		for id, want := range step.wantTitles {
			if titles[id] != want {
				t.Fatalf("step %d: コピーの %s の名前 = %q, want %q", i, id, titles[id], want)
			}
		}
	}
}
