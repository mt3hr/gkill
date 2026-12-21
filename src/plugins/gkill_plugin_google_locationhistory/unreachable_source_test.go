package main

import (
	"os"
	"testing"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/sdktest"
)

// 取り込み元が今は確かめられないとき（外付けのドライブを外しているなど）は行を残し、
// 本当に消えたときは次の構築で消す（ADR-0325）。

const unreachableTestData = "records.json"

func refreshAndCountPoints(t *testing.T, c *cache, pluginDir string, patterns ...string) int {
	t.Helper()
	config := testConfig("")
	config.Patterns = patterns
	if err := c.refresh(pluginDir, config); err != nil {
		t.Fatalf("refresh: %v", err)
	}
	count := 0
	if err := c.db.QueryRow(`SELECT COUNT(*) FROM gps_point_cache`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestUnpluggedSourceKeepsPoints(t *testing.T) {
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	drive := sdktest.NewDrive(t)
	drive.Mkdir("other") // ドライブが空だと、外れているのと見分けられない
	dir := drive.Mkdir("export")
	zipPath := writeTestZipFromTestData(t, dir, testZipName, testExportTime, unreachableTestData)
	before := refreshAndCountPoints(t, c, pluginDir, dir)
	if before == 0 {
		t.Fatal("取り込めていない")
	}

	drive.Unplug()
	if got := refreshAndCountPoints(t, c, pluginDir, dir); got != before {
		t.Errorf("外したら点が変わった: %d → %d", before, got)
	}
	// 設定から外したら、つながっていなくても消す
	if got := refreshAndCountPoints(t, c, pluginDir, t.TempDir()); got != 0 {
		t.Errorf("設定から外したのに点が %d 個残った", got)
	}
	drive.Plug()
	if got := refreshAndCountPoints(t, c, pluginDir, dir); got != before {
		t.Errorf("つなぎ直したら点が変わった: %d → %d", before, got)
	}
	if err := os.Remove(zipPath); err != nil {
		t.Fatal(err)
	}
	if got := refreshAndCountPoints(t, c, pluginDir, dir); got != 0 {
		t.Errorf("ZIP を消したのに点が %d 個残った", got)
	}
}

// 読んでいる途中でドライブが外れたら、前回の点を残す。初めて読む ZIP も「位置情報ではない」と記録しない
func TestArchiveReadFailureKeepsPoints(t *testing.T) {
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	dir := t.TempDir()
	fail := func() int {
		t.Helper()
		defer sdk.SetArchiveReadErrorForTesting(os.ErrClosed)()
		return refreshAndCountPoints(t, c, pluginDir, dir)
	}
	writeTestZipFromTestData(t, dir, testZipName, testExportTime, unreachableTestData)
	fail()
	before := refreshAndCountPoints(t, c, pluginDir, dir)
	if before == 0 {
		t.Fatal("読めなかった ZIP を、読めるようになっても取り込まない")
	}

	writeTestZip(t, dir, testZipName, map[string][]byte{unreachableTestData: []byte(`{"locations": []}`)}, testExportTime)
	if got := fail(); got != before {
		t.Errorf("読めなかったら点が変わった: %d → %d", before, got)
	}
	if got := refreshAndCountPoints(t, c, pluginDir, dir); got != 0 {
		t.Errorf("読めるようになったのに新しい中身に入れ替わらない: %d", got)
	}
}
