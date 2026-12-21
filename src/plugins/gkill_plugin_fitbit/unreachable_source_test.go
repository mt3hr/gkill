package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/sdktest"
)

// 取り込み元が今は確かめられないとき（外付けのドライブを外しているなど）は行を残し、
// 本当に消えたときは次の構築で消す（ADR-0325）。

const unreachableStepsKey = "steps_daily|2024-03-10"

// writeStepsExport は歩数1日ぶん（合成値）の書き出しを作る。
func writeStepsExport(t *testing.T, dir string, steps string, exported time.Time) string {
	t.Helper()
	zipName := "takeout-" + exported.Format("20060102T150405Z") + "-1-001.zip"
	return writeTestZip(t, dir, zipName, map[string][]byte{
		"steps_2024-03-10.csv": stepsCSV([3]string{"2024-03-10T02:00:00Z", steps, "Pixel Watch 2"}),
	}, exported)
}

func assertSteps(t *testing.T, step string, metrics map[string]dailyMetric, want string) {
	t.Helper()
	if got := metrics[unreachableStepsKey].NumValue; got != want {
		t.Errorf("%s: 歩数 = %q, want %q", step, got, want)
	}
}

// 新しい書き出しがあるドライブを外しても、日次の値は新しい書き出しのまま変わらない。
// 本当に消したら、残っている古い書き出しの値に戻る
func TestUnpluggedExportKeepsValues(t *testing.T) {
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	drive := sdktest.NewDrive(t)
	drive.Mkdir("other") // ドライブが空だと、外れているのと見分けられない
	newer, older := drive.Mkdir("newer"), t.TempDir()
	newerZip := writeStepsExport(t, newer, "10000", testExportTime.AddDate(0, 1, 0))
	writeStepsExport(t, older, "5000", testExportTime)
	config := testConfig(t, older)
	config.Patterns = []string{newer, older}
	assertSteps(t, "取り込んだ", buildAndRead(t, c, pluginDir, config), "10000")

	drive.Unplug()
	assertSteps(t, "外した", buildAndRead(t, c, pluginDir, config), "10000")
	if exports := c.loadExports(); len(exports) != 2 || exports[0].Dir != newer {
		t.Errorf("外した書き出しが一覧から消えた・並びが変わった: %+v", exports)
	}
	// タイムゾーンを変えて全部を読み直しても、外した書き出しの行は残る
	config.Timezone = "UTC"
	assertSteps(t, "外したままタイムゾーンを変えた", buildAndRead(t, c, pluginDir, config), "10000")

	drive.Plug()
	assertSteps(t, "つなぎ直した", buildAndRead(t, c, pluginDir, config), "10000")
	var stale int
	if err := c.db.QueryRow(`SELECT COUNT(*) FROM file_cache WHERE size < 0`).Scan(&stale); err != nil || stale != 0 {
		t.Errorf("つなぎ直したのに読み直していないファイルが %d 個ある（err=%v）", stale, err)
	}

	if err := os.Remove(newerZip); err != nil {
		t.Fatal(err)
	}
	assertSteps(t, "新しい書き出しを消した", buildAndRead(t, c, pluginDir, config), "5000")
	if exports := c.loadExports(); len(exports) != 1 {
		t.Errorf("消した書き出しが残っている: %+v", exports)
	}
}

// 設定から外した取り込み元と、取り込む指標から外したものは、つながっていなくても消す
func TestUnconfiguredSourceRemovesValuesWhileUnplugged(t *testing.T) {
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	drive := sdktest.NewDrive(t)
	dir := drive.Mkdir("export")
	writeStepsExport(t, dir, "10000", testExportTime)
	config := testConfig(t, dir)
	assertSteps(t, "取り込んだ", buildAndRead(t, c, pluginDir, config), "10000")

	drive.Unplug()
	onlyWeight := config
	onlyWeight.Metrics = []string{"weight"}
	assertSteps(t, "指標から外した", buildAndRead(t, c, pluginDir, onlyWeight), "")

	drive.Plug()
	assertSteps(t, "指標を戻した", buildAndRead(t, c, pluginDir, config), "10000")
	drive.Unplug()
	config.Patterns = []string{filepath.Join(t.TempDir(), "empty")}
	assertSteps(t, "設定から外した", buildAndRead(t, c, pluginDir, config), "")
}

// 読んでいる途中でドライブが外れたら、前回の値を残し、次の構築で読み直す
func TestExportReadFailureKeepsValues(t *testing.T) {
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	dir := t.TempDir()
	writeStepsExport(t, dir, "5000", testExportTime)
	config := testConfig(t, dir)
	assertSteps(t, "取り込んだ", buildAndRead(t, c, pluginDir, config), "5000")

	writeStepsExport(t, dir, "10000", testExportTime)
	restore := sdk.SetArchiveReadErrorForTesting(os.ErrClosed)
	failed := buildAndRead(t, c, pluginDir, config)
	restore()
	assertSteps(t, "読めなかった", failed, "5000")
	assertSteps(t, "読めた", buildAndRead(t, c, pluginDir, config), "10000")
}
