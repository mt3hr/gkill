package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 取り込み元のログの保管（ADR-0324）。VRChat は古いログを数日で消す。

func recordIDs(t *testing.T, c *cache) []string {
	t.Helper()
	rows, err := c.conn().Query(`SELECT kyou_id FROM record ORDER BY kyou_id`)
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

// 保管しておけば、VRChat がログを消しても同じ ID の記録が残る（保管をやめてもコピーは読む）。
// 同じフォルダの出力ログ以外のファイルはコピーしない
func TestArchivedLogsKeepRecordsAfterVRChatDeletesThem(t *testing.T) {
	for _, offAfterArchive := range []bool{false, true} {
		c, pluginDir := newTestCache(t)
		dir := t.TempDir()
		stageLog(t, dir, normalFixture(), "")
		stageLog(t, dir, crashFixture(), "")
		stageLog(t, dir, filepath.Join("testdata", "fixtures", "not_an_output_log.txt"), "")
		build := func(archive bool) {
			t.Helper()
			if err := c.build(pluginDir, pluginConfig{Patterns: []string{dir}, Language: "ja", ArchiveSources: archive}); err != nil {
				t.Fatalf("build: %v", err)
			}
		}
		build(true)
		before := recordIDs(t, c)
		if len(before) == 0 {
			t.Fatal("取り込めていない")
		}
		if got := c.getMeta(sdk.ArchiveMetaFiles); got != "2" {
			t.Fatalf("保管した数 = %s, want 2（出力ログだけ）", got)
		}

		if err := os.RemoveAll(dir); err != nil {
			t.Fatal(err)
		}
		build(!offAfterArchive)
		if after := recordIDs(t, c); !slices.Equal(before, after) {
			t.Fatalf("off=%v: ログを消したら記録が変わった\nbefore=%v\nafter =%v", offAfterArchive, before, after)
		}
		if got := c.getMeta(sdk.ArchiveMetaSubstituted); got != "2" {
			t.Fatalf("off=%v: コピーから読んだ数 = %s, want 2", offAfterArchive, got)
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
