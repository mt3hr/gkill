package main

import (
	"os"
	"slices"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/sdktest"
)

// 取り込み元が今は確かめられないとき（外付けのドライブを外しているなど）は行を残し、
// 本当に消えたときは次の構築で消す（ADR-0325）。

func stageUnreachable(t *testing.T, dir string) {
	t.Helper()
	stageLog(t, dir, normalFixture(), "")
	stageLog(t, dir, crashFixture(), "")
}

func buildUnreachable(t *testing.T, c *cache, pluginDir string, archive bool, lang string, patterns ...string) {
	t.Helper()
	config := pluginConfig{}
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
			if got := recordIDs(t, c); !slices.Equal(got, want) {
				t.Fatalf("archive=%v %s: 記録が変わった\ngot =%v\nwant=%v", archive, step, got, want)
			}
		}
		buildUnreachable(t, c, pluginDir, archive, "ja", dir)
		before := recordIDs(t, c)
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
		return len(recordIDs(t, c))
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

// 読んでいる途中で読めなくなったファイルの記録は残し、file_cache も進めない（次の構築で読み直す）
func TestUnreadableLogKeepsRecords(t *testing.T) {
	c, pluginDir := newTestCache(t)
	dir := t.TempDir()
	path := stageLog(t, dir, normalFixture(), "")
	mustBuild(t, c, pluginDir, dir)
	before := recordIDs(t, c)
	known, err := c.loadFileCache()
	if err != nil {
		t.Fatal(err)
	}
	changed := known[path]
	changed.Size++
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	affected, parsed := map[string]struct{}{}, map[string]parsedLog{}
	if err := c.ingest([]scannedFile{changed}, known, affected, parsed); err != nil {
		t.Fatal(err)
	}
	// 同じ起動の別のファイルが変わって作り直しの対象になっても、読めないファイルから作った記録は残る
	affected[changed.SessionKey] = struct{}{}
	if err := c.rebuildSessions(affected, parsed, "ja"); err != nil {
		t.Fatal(err)
	}
	if after := recordIDs(t, c); !slices.Equal(before, after) || len(before) == 0 {
		t.Errorf("記録が変わった\nbefore=%v\nafter =%v", before, after)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE size = ? AND mtime_unix = ?`, known[path].Size, sdk.StaleMtimeUnix); got != 1 {
		t.Error("次に読み直すことを記録していない")
	}
}
