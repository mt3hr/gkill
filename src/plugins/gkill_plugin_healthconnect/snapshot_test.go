package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// stepsExport は歩数だけを持つ書き出しを作る。days は 日付 → 歩数（その日の 10:00-11:00 に1件）。
func stepsExport(t *testing.T, days map[string]int) []byte {
	t.Helper()
	f := newHCFixture(t)
	for date, steps := range days {
		f.interval("steps_record_table", "count", "s"+date, date+" 10:00", date+" 11:00", offsetJST, steps, appPhone, 1)
	}
	return f.bytes()
}

// countIngests は書き出しを読んだ回数を数える。
func countIngests(t *testing.T) *int {
	t.Helper()
	count := 0
	original := ingestSnapshotFn
	ingestSnapshotFn = func(entry sdk.SourceEntry, dir string) (*ingestResult, error) {
		count++
		return original(entry, dir)
	}
	t.Cleanup(func() { ingestSnapshotFn = original })
	return &count
}

// 同じ日は一番新しい書き出しの値だけを使う（足さない）。新しい書き出しに無い日だけ古い書き出しの値を使う。
// 使わなくなった行は削除し、新しい書き出しを消したら古い書き出しを読み直して値が戻る。
func TestSnapshotsNewestWinsPruneAndRestore(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	ingests := countIngests(t)

	writeExport(t, root, "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 1000, "2024-01-02": 2000}),
		time.Date(2024, 1, 3, 0, 0, 0, 0, time.UTC))
	newer := writeExport(t, root, "HealthConnect_TestPhone_20240108", stepsExport(t, map[string]int{"2024-01-02": 5000, "2024-01-03": 3000}),
		time.Date(2024, 1, 8, 0, 0, 0, 0, time.UTC))
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	records := recordsOf(t, c, pluginDir)
	for date, want := range map[string]string{"2024-01-01": "1000", "2024-01-02": "5000", "2024-01-03": "3000"} {
		if got := dailyValue(records, seriesSteps, date); got != want {
			t.Errorf("%s = %q, want %q", date, got, want)
		}
	}
	if *ingests != 2 {
		t.Errorf("読んだ回数 = %d, want 2", *ingests)
	}

	stats := c.Stats(pluginDir)
	if len(stats.Snapshots) != 2 || stats.Snapshots[0].Rank != 0 || stats.Snapshots[1].Pruned != true || stats.Snapshots[0].Pruned {
		t.Errorf("書き出し = %+v, want 新しい方が rank 0、古い方が pruned", stats.Snapshots)
	}
	var dayValues int
	_ = c.conn().QueryRow(`SELECT COUNT(*) FROM day_value WHERE series_key = 'steps'`).Scan(&dayValues)
	if dayValues != 3 {
		t.Errorf("不要な行の削除後の day_value = %d 行, want 3（採用しなかった 2024-01-02 の古い行は消える）", dayValues)
	}

	// 2回目は何も読まない（中身が変わっていない書き出しは展開し直さない）
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build again: %v", err)
	}
	if *ingests != 2 {
		t.Errorf("2回目の構築で読み直した: %d", *ingests)
	}

	// 新しい書き出しを消すと、古い書き出しを読み直して 2024-01-02 の値が戻り、2024-01-03 は消える
	if err := os.RemoveAll(newer); err != nil {
		t.Fatalf("remove newer: %v", err)
	}
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build after removal: %v", err)
	}
	records = recordsOf(t, c, pluginDir)
	for date, want := range map[string]string{"2024-01-01": "1000", "2024-01-02": "2000", "2024-01-03": ""} {
		if got := dailyValue(records, seriesSteps, date); got != want {
			t.Errorf("消した後 %s = %q, want %q", date, got, want)
		}
	}
	if *ingests != 3 {
		t.Errorf("読んだ回数 = %d, want 3（不要な行を削除した古い書き出しを読み直す）", *ingests)
	}
}

// 同じ ZIP が2か所にあっても書き出しは1つとして1回だけ読む。ZIP の名前は問わない。
func TestSameExportInTwoPlacesIsReadOnce(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	ingests := countIngests(t)
	body := stepsExport(t, map[string]int{"2024-01-01": 10000})
	writeExport(t, root, "HealthConnect_TestPhone_20240101", body, testExportTime)
	writeExportZip(t, filepath.Join(root, "HealthConnect_TestPhone_20240101_copy"), "Health Connect.zip", exportDBName, body, testExportTime)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	if *ingests != 1 {
		t.Errorf("読んだ回数 = %d, want 1", *ingests)
	}
	stats := c.Stats(pluginDir)
	if len(stats.Snapshots) != 1 || stats.Snapshots[0].SourceCount != 2 {
		t.Errorf("書き出し = %+v, want 1つ（場所は2か所）", stats.Snapshots)
	}
	if got := dailyValue(recordsOf(t, c, pluginDir), seriesSteps, "2024-01-01"); got != "10000" {
		t.Errorf("歩数 = %q, want 10000（2倍にしない）", got)
	}
}

// 読めなかった書き出しは error にし、5分ごとの定期確認では読み直さない。retryErrors（設定の保存）で読み直す。
func TestErrorSnapshotIsRetriedOnlyOnRequest(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	ingests := countIngests(t)
	writeExportZip(t, filepath.Join(root, "HealthConnect_TestPhone_20240101"), "export.zip", exportDBName,
		[]byte("not a database but long enough"), testExportTime)
	if err := buildFrom(t, c, pluginDir, root, false); err == nil {
		t.Fatal("読めない書き出しがあるのにエラーにならない")
	}
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("定期確認で読み直してエラーになった: %v", err)
	}
	if *ingests != 1 {
		t.Errorf("読んだ回数 = %d, want 1", *ingests)
	}
	if err := buildFrom(t, c, pluginDir, root, true); err == nil {
		t.Fatal("retryErrors で読み直していない")
	}
	if *ingests != 2 {
		t.Errorf("読んだ回数 = %d, want 2", *ingests)
	}
	stats := c.Stats(pluginDir)
	if len(stats.Snapshots) != 1 || stats.Snapshots[0].State != snapshotError || stats.Snapshots[0].Error == "" {
		t.Errorf("書き出し = %+v", stats.Snapshots)
	}
}

// 取り込み元が丸ごと見つからない回（外付けのドライブが外れているなど）は、取り込んだ書き出しを消さない。
func TestMissingSourceKeepsIngestedSnapshots(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	writeExport(t, root, "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 10000}), testExportTime)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	if err := buildFrom(t, c, pluginDir, filepath.Join(root, "unplugged"), false); err != nil {
		t.Fatalf("build without source: %v", err)
	}
	if got := dailyValue(recordsOf(t, c, pluginDir), seriesSteps, "2024-01-01"); got != "10000" {
		t.Errorf("歩数 = %q, want 10000（消さない）", got)
	}
}
