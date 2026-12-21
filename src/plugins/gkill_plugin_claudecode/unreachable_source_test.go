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
	if err := os.CopyFS(dir, os.DirFS(stageSources(t, "main", "agent", "meta", "history"))); err != nil {
		t.Fatal(err)
	}
}

func buildUnreachable(t *testing.T, c *pluginCache, pluginDir string, archive bool, lang string, patterns ...string) {
	t.Helper()
	src := c.prepareSources(pluginDir, expandSourcePatterns(patterns), archive)
	if err := c.build(pluginDir, src, lang); err != nil {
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
			if got := messageIDs(t, c); !slices.Equal(got, want) {
				t.Fatalf("archive=%v %s: 記録が変わった\ngot =%v\nwant=%v", archive, step, got, want)
			}
		}
		buildUnreachable(t, c, pluginDir, archive, "ja", dir)
		before := messageIDs(t, c)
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
		return len(messageIDs(t, c))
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

// 同じセッションの続きを別の場所で書き足したとき、外したドライブにしか無い発言を残したまま、
// 書き足した発言が増える。つなぎ直したら両方から作り直す
func TestUnpluggedSourceKeepsOtherFilesOfRebuiltSession(t *testing.T) {
	c, pluginDir := newTestCache(t)
	drive := sdktest.NewDrive(t)
	dir := drive.Mkdir("logs")
	local := t.TempDir()
	writeSession(t, dir, "a.jsonl", "S2", "外したドライブの質問")
	build := func() []string {
		t.Helper()
		buildUnreachable(t, c, pluginDir, false, "ja", dir, local)
		return messageIDs(t, c)
	}
	first := build()

	drive.Unplug()
	extra := `{"type":"user","uuid":"S2U2","promptSource":"typed","timestamp":"2026-02-01T02:00:00Z","sessionId":"S2","message":{"role":"user","content":"手元の質問"}}` + "\n"
	if err := os.WriteFile(filepath.Join(local, "b.jsonl"), []byte(extra), 0o600); err != nil {
		t.Fatal(err)
	}
	unplugged := build()
	if len(unplugged) != len(first)+1 {
		t.Fatalf("発言 = %v, want %v に1件足したもの", unplugged, first)
	}
	if again := build(); !slices.Equal(again, unplugged) {
		t.Errorf("続けて構築したら変わった: %v → %v", unplugged, again)
	}
	drive.Plug()
	if plugged := build(); !slices.Equal(plugged, unplugged) {
		t.Errorf("つなぎ直したら変わった: %v → %v", unplugged, plugged)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE mtime_unix = ?`, sdk.StaleMtimeUnix); got != 0 {
		t.Errorf("つなぎ直したのに読み直していないファイルが %d 個ある", got)
	}
}

// 読んでいる途中で読めなくなったファイルの発言は残し、file_cache も進めない（次の構築で読み直す）
func TestUnreadableTranscriptKeepsMessages(t *testing.T) {
	c, pluginDir := newTestCache(t)
	sourceDir := t.TempDir()
	writeSession(t, sourceDir, "a.jsonl", "S2", "質問")
	mustBuild(t, c, pluginDir, sourceDir)
	before := messageIDs(t, c)
	path := filepath.Join(sourceDir, "a.jsonl")
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	mains := map[string][]scannedFile{"S2": {{Path: path, Kind: kindMain, SessionID: "S2", MtimeUnix: 1, Size: 1}}}
	if err := c.ingestSessions([]string{"S2"}, mains, nil, nil, nil, "ja"); err != nil {
		t.Fatal(err)
	}
	if after := messageIDs(t, c); !slices.Equal(before, after) || len(before) == 0 {
		t.Errorf("発言が変わった: %v → %v", before, after)
	}
	if got := countRows(t, c, `SELECT COUNT(*) FROM file_cache WHERE path = ? AND mtime_unix = ?`, path, sdk.StaleMtimeUnix); got != 1 {
		t.Error("次に読み直すことを記録していない")
	}
}
