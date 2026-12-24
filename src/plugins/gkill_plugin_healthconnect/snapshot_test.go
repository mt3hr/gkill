package main

import (
	"os"
	"path/filepath"
	"reflect"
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

// 取り込み元を2つ指定していて片方だけが見つからない回は、その取り込み元の書き出しも「消えた」とみなして消す。
// ADR-0325 で変えずに残した動作で、望ましい動作としてではなく、気づかずに変わらないように見ている。
// つなぎ直せば読み直して元に戻る（記録の ID も同じ）。
func TestOneOfTwoSourcesMissingDropsItsRecordsUntilItComesBack(t *testing.T) {
	root := t.TempDir()
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	ingests := countIngests(t)
	writeExport(t, filepath.Join(root, "inside"), "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 1000}), testExportTime)
	writeExport(t, filepath.Join(root, "external"), "HealthConnect_TestPhone_20240108", stepsExport(t, map[string]int{"2024-01-02": 2000}), testExportTime.AddDate(0, 0, 7))
	patterns := []string{filepath.ToSlash(filepath.Join(root, "inside", "HealthConnect_*")), filepath.ToSlash(filepath.Join(root, "external", "HealthConnect_*"))}
	build := func() map[string]recordRow {
		t.Helper()
		if err := c.build(pluginDir, pluginConfig{Patterns: patterns, Source: sdk.ExpandSourcePatterns(patterns)}, false); err != nil {
			t.Fatalf("build: %v", err)
		}
		return recordsOf(t, c, pluginDir)
	}
	before := build()
	if first, second := dailyValue(before, seriesSteps, "2024-01-01"), dailyValue(before, seriesSteps, "2024-01-02"); first != "1000" || second != "2000" {
		t.Fatalf("歩数 = %q・%q, want 1000・2000", first, second)
	}

	if err := os.Rename(filepath.Join(root, "external"), filepath.Join(root, "unplugged")); err != nil {
		t.Fatal(err)
	}
	missing := build()
	if first, second := dailyValue(missing, seriesSteps, "2024-01-01"), dailyValue(missing, seriesSteps, "2024-01-02"); first != "1000" || second != "" {
		t.Errorf("片方が見つからないとき = %q・%q, want 残っているほうの 1000 だけ", first, second)
	}
	if stats := c.Stats(pluginDir); len(stats.Snapshots) != 1 || len(stats.Problems) != 1 {
		t.Errorf("書き出し = %+v・注意 = %+v, want 1つずつ（設定画面で気づける）", stats.Snapshots, stats.Problems)
	}

	if err := os.Rename(filepath.Join(root, "unplugged"), filepath.Join(root, "external")); err != nil {
		t.Fatal(err)
	}
	if after := build(); !reflect.DeepEqual(after, before) {
		t.Errorf("つなぎ直した後 = %+v, want %+v", after, before)
	}
	if *ingests != 3 {
		t.Errorf("読んだ回数 = %d, want 3（戻ってきた書き出しだけを読み直す）", *ingests)
	}
}

// キャッシュのバージョンが変わったら、要る分だけを作り直す。作り直した後は、また何も読まない。
func TestCacheVersionChangeRebuilds(t *testing.T) {
	for _, tt := range []struct {
		key         string
		wantIngests int
	}{
		{"schema_version", 1},   // 表の形: 表を作り直して読み直す
		{"ingest_version", 1},   // 書き出しの読み方: 読み直す
		{"registry_version", 0}, // 名前・換算・桁: 読み直さず、集計だけをやり直す
	} {
		t.Run(tt.key, func(t *testing.T) {
			root := t.TempDir()
			pluginDir := t.TempDir()
			c := newTestCache(t, pluginDir)
			ingests := countIngests(t)
			writeExport(t, root, "HealthConnect_TestPhone_20240101", stepsExport(t, map[string]int{"2024-01-01": 10000}), testExportTime)
			build := func(c *cache) string {
				t.Helper()
				if err := buildFrom(t, c, pluginDir, root, false); err != nil {
					t.Fatalf("build: %v", err)
				}
				return dailyValue(recordsOf(t, c, pluginDir), seriesSteps, "2024-01-01")
			}
			if got := build(c); got != "10000" {
				t.Fatalf("歩数 = %q, want 10000", got)
			}
			// 前のバージョンが作った記録の代わり。バージョンが同じなら、このまま残る
			if _, err := c.conn().Exec(`UPDATE record SET num_value = '1'`); err != nil {
				t.Fatal(err)
			}
			if got := build(c); got != "1" || *ingests != 1 {
				t.Fatalf("バージョンが同じとき = %q（読んだ回数 %d）, want 作り直さない", got, *ingests)
			}

			c.setMeta(tt.key, "0")
			// プラグインを入れ替えた後の起動と同じく、開き直す
			if err := c.conn().Close(); err != nil {
				t.Fatal(err)
			}
			reopened := newTestCache(t, pluginDir)
			*ingests = 0
			if got := build(reopened); got != "10000" || *ingests != tt.wantIngests {
				t.Errorf("作り直した後 = %q（読んだ回数 %d）, want 10000（%d）", got, *ingests, tt.wantIngests)
			}
			*ingests = 0
			if got := build(reopened); got != "10000" || *ingests != 0 {
				t.Errorf("もう一度作るとき = %q（読んだ回数 %d）, want 何も読まない", got, *ingests)
			}
		})
	}
}
