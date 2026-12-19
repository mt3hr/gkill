package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"slices"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 取り込み元のログの保管（ADR-0324）。

func kyouIDsOf(t *testing.T, c *cache) []string {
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

func titleOfConversation(t *testing.T, c *cache, conversationID string) string {
	t.Helper()
	title := ""
	if err := c.conn().QueryRow(`SELECT title FROM kyou_cache WHERE conversation_id = ? LIMIT 1`, conversationID).Scan(&title); err != nil {
		t.Fatalf("select title: %v", err)
	}
	return title
}

func archiveConfig(archive bool, patterns ...string) pluginConfig {
	config := testConfig(patterns...)
	config.ArchiveSources = archive
	return config
}

func dropCacheDB(t *testing.T, c *cache, pluginDir string) {
	t.Helper()
	_ = c.db.Close()
	c.db = nil
	for _, suffix := range []string{"", "-wal", "-shm"} {
		_ = os.Remove(sdk.CacheDBPath(pluginDir) + suffix)
	}
}

// 保管しておけば、Antigravity が古い会話を消しても（本文のフォルダと会話タイトルの行が消えても）、
// 同じ ID・同じタイトルの記録が残る。キャッシュを作り直しても残る
func TestArchivedLogsKeepConversationsAfterAntigravityDeletesThem(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageConversations(t, conversationA, conversationB)
	summariesPath := filepath.Join(sourceDir, summariesFileName)
	writeSummariesDB(t, summariesPath,
		map[string]string{conversationA: "タイトルA", conversationB: "タイトルB"},
		map[string]string{conversationA: `["file:///c:/example/repo-alpha"]`})
	config := archiveConfig(true, sourceDir)
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	before := kyouIDsOf(t, c)
	if len(before) == 0 {
		t.Fatal("取り込めていない")
	}

	// 会話 A を消す（本文のフォルダごと、タイトルの行も）。B のタイトルは変わる
	if err := os.RemoveAll(filepath.Join(sourceDir, conversationA)); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(summariesPath))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`DELETE FROM conversation_summaries WHERE conversation_id = ?`, conversationA); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE conversation_summaries SET title = ? WHERE conversation_id = ?`, "改めたタイトルB", conversationB); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()

	for _, rebuild := range []bool{false, true} {
		if rebuild {
			dropCacheDB(t, c, pluginDir)
		}
		if err := c.build(pluginDir, config); err != nil {
			t.Fatalf("build (rebuild=%v): %v", rebuild, err)
		}
		if after := kyouIDsOf(t, c); !slices.Equal(before, after) {
			t.Fatalf("rebuild=%v: 消えた会話の記録が変わった\nbefore=%v\nafter =%v", rebuild, before, after)
		}
		if got := titleOfConversation(t, c, conversationA); got != "タイトルA" {
			t.Fatalf("rebuild=%v: 消えた会話のタイトル = %q, want 保管したタイトル", rebuild, got)
		}
		if got := titleOfConversation(t, c, conversationB); got != "改めたタイトルB" {
			t.Fatalf("rebuild=%v: 元で変わったタイトルがコピーより優先されていない: %q", rebuild, got)
		}
	}
	if got := c.getMeta(sdk.ArchiveMetaSubstituted); got != "1" {
		t.Fatalf("コピーから読んだ数 = %s, want 1（会話 A の本文）", got)
	}
}

// 会話タイトルのコピーは読む3列だけの DB で、変わった行だけを書く。元から消えた行は残す
func TestMergeConversationSummaries(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, summariesFileName)
	archived := filepath.Join(dir, "archived", summariesFileName)
	if err := os.MkdirAll(filepath.Dir(archived), 0o755); err != nil {
		t.Fatal(err)
	}
	writeSummariesDB(t, src, map[string]string{conversationA: "A", conversationB: "B"}, nil)
	if changed, err := mergeConversationSummaries(src, archived); err != nil || !changed {
		t.Fatalf("1回目: changed=%v err=%v", changed, err)
	}
	if changed, err := mergeConversationSummaries(src, archived); err != nil || changed {
		t.Fatalf("変わっていないのに書いた: changed=%v err=%v", changed, err)
	}

	if err := os.Remove(src); err != nil {
		t.Fatal(err)
	}
	writeSummariesDB(t, src, map[string]string{conversationB: "B2"}, nil)
	if changed, err := mergeConversationSummaries(src, archived); err != nil || !changed {
		t.Fatalf("変わったのに書かない: changed=%v err=%v", changed, err)
	}
	metas, err := readConversationSummaries(archived)
	if err != nil {
		t.Fatal(err)
	}
	if metas[conversationA].Title != "A" || metas[conversationB].Title != "B2" {
		t.Fatalf("コピーのタイトル = %+v", metas)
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
