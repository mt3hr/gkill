package main

import (
	"os"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 取り込み元のログの保管（ADR-0324）。

func messageIDs(t *testing.T, c *pluginCache) []string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT message_id FROM message_cache ORDER BY message_id`)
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

func buildWithArchive(t *testing.T, c *pluginCache, pluginDir, sourceDir string, archive bool) {
	t.Helper()
	src := c.prepareSources(pluginDir, testSource(sourceDir), archive)
	if err := c.build(pluginDir, src, "ja"); err != nil {
		t.Fatalf("build: %v", err)
	}
}

// 保管しておけば、元の会話ログが消えても同じ ID の記録が残る（保管をやめてもコピーは読む）
func TestArchivedLogsKeepMessagesAfterOriginalsAreDeleted(t *testing.T) {
	for _, offAfterArchive := range []bool{false, true} {
		c, pluginDir := newTestCache(t)
		sourceDir := stageSources(t, "main", "agent", "meta", "history")
		buildWithArchive(t, c, pluginDir, sourceDir, true)
		before := messageIDs(t, c)
		if len(before) == 0 {
			t.Fatal("取り込めていない")
		}
		// 会話ログ（main・agent・history の .jsonl）と .meta.json をコピーする
		if got := c.getMeta(sdk.ArchiveMetaFiles); got != "4" {
			t.Fatalf("保管した数 = %s, want 4", got)
		}

		if err := os.RemoveAll(sourceDir); err != nil {
			t.Fatal(err)
		}
		buildWithArchive(t, c, pluginDir, sourceDir, !offAfterArchive)
		if after := messageIDs(t, c); !slices.Equal(before, after) {
			t.Fatalf("off=%v: 元を消したら記録が変わった\nbefore=%v\nafter =%v", offAfterArchive, before, after)
		}
		if got := c.getMeta(sdk.ArchiveMetaSubstituted); got != "4" {
			t.Fatalf("off=%v: コピーから読んだ数 = %s, want 4", offAfterArchive, got)
		}
	}
}

// 保管していないなら、元が消えたら記録も消える（今までどおり）
func TestWithoutArchiveDeletedLogsRemoveMessages(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := stageSources(t, "main", "agent", "meta")
	buildWithArchive(t, c, pluginDir, sourceDir, false)
	if len(messageIDs(t, c)) == 0 {
		t.Fatal("取り込めていない")
	}
	if _, err := os.Stat(sdk.SourceArchiveDir(pluginDir)); !os.IsNotExist(err) {
		t.Fatalf("保管がオフなのに保管先ができた: %v", err)
	}
	if err := os.RemoveAll(sourceDir); err != nil {
		t.Fatal(err)
	}
	buildWithArchive(t, c, pluginDir, sourceDir, false)
	if got := messageIDs(t, c); len(got) != 0 {
		t.Fatalf("元を消したのに記録が %d 件残っている", len(got))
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
