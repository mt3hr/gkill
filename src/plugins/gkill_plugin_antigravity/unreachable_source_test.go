package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/sdktest"
)

// 取り込み元が今は確かめられないとき（外付けのドライブを外しているなど）は行を残し、
// 本当に消えたときは次の構築で消す（ADR-0325）。

func stageUnreachable(t *testing.T, dir string) {
	t.Helper()
	stageConversationInto(t, dir, conversationA)
	stageConversationInto(t, dir, conversationB)
	writeSummariesDB(t, filepath.Join(dir, summariesFileName), map[string]string{conversationA: "タイトルA"}, nil)
}

func buildUnreachable(t *testing.T, c *cache, pluginDir string, archive bool, lang string, patterns ...string) {
	t.Helper()
	config := testConfig()
	config.Patterns, config.ArchiveSources, config.Language = patterns, archive, lang
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
}

// ドライブを外している間も記録が残り、つなぎ直しても増えない。言語を変えても消えない。
// 保管（ADR-0324）がオンなら、外している間は保管先のコピーを読むが、二重にならない
func TestUnpluggedSourceKeepsRows(t *testing.T) {
	for _, archive := range []bool{false, true} {
		c, pluginDir := newTestCache(t)
		drive := sdktest.NewDrive(t)
		dir := drive.Mkdir("logs")
		stageUnreachable(t, dir)
		check := func(step string, lang string, want []string) {
			t.Helper()
			buildUnreachable(t, c, pluginDir, archive, lang, dir)
			if got := kyouIDsOf(t, c); !slices.Equal(got, want) {
				t.Fatalf("archive=%v %s: 記録が変わった\ngot =%v\nwant=%v", archive, step, got, want)
			}
		}
		buildUnreachable(t, c, pluginDir, archive, "ja", dir)
		before := kyouIDsOf(t, c)
		if len(before) == 0 {
			t.Fatal("取り込めていない")
		}

		drive.Unplug()
		check("外した", "ja", before)
		check("外したまま", "ja", before)
		check("外したまま言語を変えた", "en", before)
		drive.Plug()
		check("つなぎ直した", "en", before)
		// 外している間に読み直せなかったものは、つなぎ直したときに読み直す
		if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE mtime_unix = ?`, sdk.StaleMtimeUnix); got != 0 {
			t.Errorf("archive=%v: つなぎ直したのに読み直していないファイルが %d 個ある", archive, got)
		}
	}
}

// 本当に消えたファイルと、設定から外した取り込み元の記録は、次の構築で消える
func TestDeletedOrUnconfiguredSourceRemovesRows(t *testing.T) {
	c, pluginDir := newTestCache(t)
	drive := sdktest.NewDrive(t)
	dir := drive.Mkdir("logs")
	drive.Mkdir("other") // ドライブが空だと、外れているのと見分けられない
	stageUnreachable(t, dir)
	build := func(patterns ...string) int {
		t.Helper()
		buildUnreachable(t, c, pluginDir, false, "ja", patterns...)
		return len(kyouIDsOf(t, c))
	}
	if build(dir) == 0 {
		t.Fatal("取り込めていない")
	}
	// 外している間に設定から外したら、つながっていなくても消す
	drive.Unplug()
	if got := build(t.TempDir()); got != 0 {
		t.Errorf("設定から外したのに記録が %d 件残った", got)
	}
	drive.Plug()
	if build(dir) == 0 {
		t.Fatal("取り込み直せていない")
	}
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if got := build(dir); got != 0 {
		t.Errorf("取り込み元を消したのに記録が %d 件残った", got)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache`); got != 0 {
		t.Errorf("取り込み元を消したのに file_cache が %d 行残った", got)
	}
}

// 同じ会話が、外したドライブと別の場所の両方にあるとき、片方を外しても記録は1組のまま。
// 別の場所のほうが大きくなったら、そちらを読む
func TestUnpluggedSourceDoesNotDuplicateConversation(t *testing.T) {
	c, pluginDir := newTestCache(t)
	drive := sdktest.NewDrive(t)
	dir := drive.Mkdir("logs")
	stageConversationInto(t, dir, conversationA)
	local := t.TempDir()
	localPath := stageConversationInto(t, local, conversationA)
	mustBuild(t, c, pluginDir, dir, local)
	before := kyouIDsOf(t, c)

	drive.Unplug()
	mustBuild(t, c, pluginDir, dir, local)
	if after := kyouIDsOf(t, c); !slices.Equal(before, after) {
		t.Fatalf("記録が変わった\nbefore=%v\nafter =%v", before, after)
	}
	data, err := os.ReadFile(localPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(localPath, append(data, '\n', '\n'), 0o600); err != nil {
		t.Fatal(err)
	}
	mustBuild(t, c, pluginDir, dir, local)
	if after := kyouIDsOf(t, c); !slices.Equal(before, after) {
		t.Fatalf("大きくなったほうを読んだら記録が変わった\nbefore=%v\nafter =%v", before, after)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE path = ?`, localPath); got != 1 {
		t.Errorf("大きいほうのファイルを読んでいない")
	}
}
