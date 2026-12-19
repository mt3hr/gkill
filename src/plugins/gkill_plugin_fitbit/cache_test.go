package main

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// テスト用のZIPはここで組み立てる。testdata には加工前のCSVを置いたままにして、
// gitで差分が読めるようにするため（バイナリはコミットしない）。
const (
	// testEntryDir はZIP内でCSVを置く場所。実データと同じ形にしてある。
	testEntryDir = "Takeout/Fit/Physical Activity_GoogleData/"

	// testZipName はデフォルトのZIP名。Takeout の命名に合わせてあるので、
	// 世代の識別子に書き出し時刻が混ざる経路も通る。
	testZipName = "takeout-20240501T000000Z-1-001.zip"
)

// readTestData は testdata のCSVを読む。
func readTestData(t *testing.T, name string) []byte {
	t.Helper()
	body, err := os.ReadFile(filepath.Join(testDataDir, name))
	if err != nil {
		t.Fatalf("read %s: %v", name, err)
	}
	return body
}

// writeTestZip は取り込み元のZIPを作る（既にあれば作り直す）。
//
// modified は全エントリに同じ値を入れる。Takeout の実物がそうなっているので、
// 「更新時刻では中身の変化を判定できない」という前提もそのまま再現される。
func writeTestZip(t *testing.T, dir string, zipName string, files map[string][]byte, modified time.Time) string {
	t.Helper()
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	buffer := &bytes.Buffer{}
	writer := zip.NewWriter(buffer)
	for name, body := range files {
		header := &zip.FileHeader{Name: testEntryDir + name, Method: zip.Deflate}
		header.Modified = modified
		entry, err := writer.CreateHeader(header)
		if err != nil {
			t.Fatalf("create zip entry %s: %v", name, err)
		}
		if _, err := entry.Write(body); err != nil {
			t.Fatalf("write zip entry %s: %v", name, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip writer: %v", err)
	}
	zipPath := filepath.Join(dir, zipName)
	if err := os.WriteFile(zipPath, buffer.Bytes(), 0o600); err != nil {
		t.Fatalf("write %s: %v", zipPath, err)
	}
	return zipPath
}

// writeTestZipFromTestData は testdata のCSVを詰めたZIPを作る。
func writeTestZipFromTestData(t *testing.T, dir string, zipName string, modified time.Time, names ...string) string {
	t.Helper()
	files := map[string][]byte{}
	for _, name := range names {
		files[name] = readTestData(t, name)
	}
	return writeTestZip(t, dir, zipName, files, modified)
}

// newTestCache は独立したキャッシュを作る。
// globalCache は共有なのでテストでは使わない。
//
// GKILL_HOME を空にしておく（gkill_plugin_healthconnect と同じ）。設定されたままだと、
// キャッシュが本物の $GKILL_HOME の下に作られる（sdk.CacheDBPath が pluginDir より先に見る）。
func newTestCache(t *testing.T, pluginDir string) *cache {
	t.Helper()
	t.Setenv("GKILL_HOME", "")
	c := &cache{}
	if err := c.openDB(pluginDir); err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() {
		if c.db != nil {
			_ = c.db.Close()
		}
	})
	return c
}

// testExportTime はデフォルトの書き出し時刻。
var testExportTime = time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)

// copyTestData はテストデータを詰めたZIPを作り、それを置いたフォルダを返す。
func copyTestData(t *testing.T, names ...string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "GoogleTakeout_Test_20240501")
	writeTestZipFromTestData(t, dir, testZipName, testExportTime, names...)
	return dir
}

func testConfig(t *testing.T, sourceDir string) pluginConfig {
	t.Helper()
	patterns := []string{sourceDir}
	return pluginConfig{
		Patterns:             patterns,
		Source:               sdk.ExpandSourcePatterns(patterns),
		Timezone:             "Asia/Tokyo",
		ScanWorkers:          1,
		SecondaryDataSources: defaultSecondaryDataSources(),
		Language:             "ja",
	}
}

// stepsCSV は歩数のCSV本文を組み立てる。行は (UTC時刻, 歩数, データソース)。
func stepsCSV(rows ...[3]string) []byte {
	var sb strings.Builder
	sb.WriteString("timestamp,steps,data source\n")
	for _, row := range rows {
		sb.WriteString(row[0] + "," + row[1] + "," + row[2] + "\n")
	}
	return []byte(sb.String())
}

// stepsSourceDir は歩数CSV1本だけを詰めたZIPを置いたフォルダを作る。
func stepsSourceDir(t *testing.T, body []byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "GoogleTakeout_Test_20240501")
	writeTestZip(t, dir, testZipName, map[string][]byte{"steps_2024-03-10.csv": body}, testExportTime)
	return dir
}

// buildAndRead はキャッシュを作って (指標キー|日付) → 値 の形で返す。
func buildAndRead(t *testing.T, c *cache, pluginDir string, config pluginConfig) map[string]dailyMetric {
	t.Helper()
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}
	metrics, err := c.QueryDailyMetrics(pluginDir, config, nil, nil, 0, nil)
	if err != nil {
		t.Fatalf("QueryDailyMetrics: %v", err)
	}
	byKey := map[string]dailyMetric{}
	for _, metric := range metrics {
		byKey[metric.MetricKey+"|"+metric.DateLocal] = metric
	}
	return byKey
}

// TestCache_FoldsAcrossFilesForOneLocalDay は差分キャッシュの中核を確認する。
//
// 心拍は1日1ファイルなので、JSTの1日はUTCの2ファイルにまたがる。
// 部分集計をファイル単位で持ち、日次の値は再集計して出す仕組みが働いているか。
func TestCache_FoldsAcrossFilesForOneLocalDay(t *testing.T) {
	sourceDir := copyTestData(t, "heart_rate_2024-04-03.csv", "heart_rate_2024-04-04.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	metrics := buildAndRead(t, c, pluginDir, config)

	// JST 04-04 は 15:00Z(80) + 16:00Z(100) + 翌ファイルの 01:00Z(120) の3件
	avg, exist := metrics["heart_rate_avg|2024-04-04"]
	if !exist {
		t.Fatalf("04-04 の心拍平均が無い: %v", metrics)
	}
	if avg.SampleCount != 3 {
		t.Errorf("件数 = %d, want 3（2ファイルの寄与がまとめられていない）", avg.SampleCount)
	}
	if avg.NumValue != "100.0" {
		t.Errorf("平均 = %s, want 100.0", avg.NumValue)
	}
	if avg.MaxValue != 120 {
		t.Errorf("最大 = %v, want 120", avg.MaxValue)
	}
}

// TestCache_IncrementalUpdate は、変化したファイルだけを読み直すことと、
// 読み直した結果が正しく再集計されることを確認する。
func TestCache_IncrementalUpdate(t *testing.T) {
	sourceDir := copyTestData(t, "heart_rate_2024-04-03.csv", "heart_rate_2024-04-04.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	buildAndRead(t, c, pluginDir, config)

	// 2回目は何も変わっていないので取り込みが走らない
	before := c.meta("build_total_files")
	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build(2回目): %v", err)
	}
	if c.meta("build_total_files") != "0" {
		t.Errorf("変更が無いのに %s ファイルを取り込もうとした（前回 %s）", c.meta("build_total_files"), before)
	}

	// 片方のファイルだけを書き換えたZIPに差し替える。
	//
	// エントリの更新時刻は変えない。Takeout は全エントリに書き出し時刻を入れるので
	// 中身が変わっても更新時刻は動かない ―― 差分判定が CRC32 を見ていなければ
	// ここで変更を取りこぼす。
	writeTestZip(t, sourceDir, testZipName, map[string][]byte{
		"heart_rate_2024-04-03.csv": readTestData(t, "heart_rate_2024-04-03.csv"),
		"heart_rate_2024-04-04.csv": []byte(
			"timestamp,beats per minute,data source\n" +
				"2024-04-04T01:00:00Z,60.0,Fitbit App\n" +
				"2024-04-04T02:00:00Z,60.0,Fitbit App\n"),
	}, testExportTime)

	metrics := buildAndRead(t, c, pluginDir, config)
	if c.meta("build_total_files") != "1" {
		t.Errorf("変更したのは1ファイルなのに %s ファイル取り込んだ", c.meta("build_total_files"))
	}
	// JST 04-04 は 80 + 100 + 60 + 60 の4件で平均75
	avg := metrics["heart_rate_avg|2024-04-04"]
	if avg.SampleCount != 4 {
		t.Errorf("件数 = %d, want 4", avg.SampleCount)
	}
	if avg.NumValue != "75.0" {
		t.Errorf("平均 = %s, want 75.0", avg.NumValue)
	}
}

// TestCache_RemovedFileDropsItsContribution は、ファイルが消えたら
// その寄与だけが消え、他のファイルの寄与が残ることを確認する。
func TestCache_RemovedFileDropsItsContribution(t *testing.T) {
	sourceDir := copyTestData(t, "heart_rate_2024-04-03.csv", "heart_rate_2024-04-04.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	buildAndRead(t, c, pluginDir, config)

	// 片方のエントリを除いたZIPに差し替える
	writeTestZipFromTestData(t, sourceDir, testZipName, testExportTime, "heart_rate_2024-04-03.csv")
	metrics := buildAndRead(t, c, pluginDir, config)

	// 04-04 は残るが、消したファイルの1件ぶん減る
	avg, exist := metrics["heart_rate_avg|2024-04-04"]
	if !exist {
		t.Fatal("消したのは片方だけなのに 04-04 が丸ごと消えた")
	}
	if avg.SampleCount != 2 {
		t.Errorf("件数 = %d, want 2", avg.SampleCount)
	}
	// 04-03 は別ファイル由来なので無傷
	if _, exist := metrics["heart_rate_avg|2024-04-03"]; !exist {
		t.Error("04-03 まで消えている")
	}
}

// TestCache_AllFilesRemovedDropsTheDay は、寄与ファイルが全部消えたら
// 集計結果ごと消えることを確認する。
func TestCache_AllFilesRemovedDropsTheDay(t *testing.T) {
	sourceDir := copyTestData(t, "steps_2024-04-01.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	metrics := buildAndRead(t, c, pluginDir, config)
	if _, exist := metrics["steps_daily|2024-04-03"]; !exist {
		t.Fatalf("歩数が取り込まれていない: %v", metrics)
	}

	if err := os.Remove(filepath.Join(sourceDir, testZipName)); err != nil {
		t.Fatalf("remove: %v", err)
	}
	metrics = buildAndRead(t, c, pluginDir, config)
	if _, exist := metrics["steps_daily|2024-04-03"]; exist {
		t.Error("寄与ファイルが全部消えたのに集計結果が残っている")
	}
}

// TestCache_SplitArchivesAreSummed は、1つの書き出しが複数のZIPに分かれていても
// 日次の値が合算されることを確認する。
//
// Google Takeout は大きい書き出しを -1-001.zip / -1-002.zip … に分ける。
// 心拍のように現地1日がUTC2ファイルにまたがる指標は、
// その2ファイルが別のパートに入りうるので、合算できないと値が半分になる。
func TestCache_SplitArchivesAreSummed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "GoogleTakeout_Test_20240501")
	// 同じ書き出し時刻＝同じ世代。パートごとに別のZIPへ入れる
	writeTestZipFromTestData(t, dir, "takeout-20240501T000000Z-1-001.zip", testExportTime, "heart_rate_2024-04-03.csv")
	writeTestZipFromTestData(t, dir, "takeout-20240501T000000Z-1-002.zip", testExportTime, "heart_rate_2024-04-04.csv")

	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	metrics := buildAndRead(t, c, pluginDir, testConfig(t, dir))

	// 分割していないときと同じ3件（15:00Z, 16:00Z, 翌ファイルの01:00Z）
	avg, exist := metrics["heart_rate_avg|2024-04-04"]
	if !exist {
		t.Fatalf("04-04 の心拍平均が無い: %v", metrics)
	}
	if avg.SampleCount != 3 {
		t.Errorf("件数 = %d, want 3（分割されたパートの寄与が合算されていない）", avg.SampleCount)
	}

	// 世代は1つにまとまっているはず
	exports := c.loadExports()
	if len(exports) != 1 {
		t.Fatalf("世代数 = %d, want 1: %+v", len(exports), exports)
	}
	if exports[0].ArchiveCount != 2 {
		t.Errorf("ZIP数 = %d, want 2", exports[0].ArchiveCount)
	}
}

// TestCache_NewerExportWinsInsteadOfSumming は、書き出しをまたぐ同じ日が
// 合算されず、新しい書き出しの値だけが使われることを確認する。
//
// ここが正しく動かないと、古い書き出しを消さずに新しいのを置いたときに
// 歩数やカロリーが2倍になる。
func TestCache_NewerExportWinsInsteadOfSumming(t *testing.T) {
	root := t.TempDir()
	oldDir := filepath.Join(root, "GoogleTakeout_Test_20240501")
	newDir := filepath.Join(root, "GoogleTakeout_Test_20240601")
	oldTime := time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC)
	newTime := time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC)

	writeTestZipFromTestData(t, oldDir, "takeout-20240501T000000Z-1-001.zip", oldTime, "steps_2024-04-01.csv")
	writeTestZipFromTestData(t, newDir, "takeout-20240601T000000Z-1-001.zip", newTime, "steps_2024-04-01.csv")

	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, filepath.Join(root, "GoogleTakeout_Test_*"))

	// 片方だけを取り込んだときの値を基準にする
	single := newTestCache(t, t.TempDir())
	singlePluginDir := t.TempDir()
	expected := buildAndRead(t, single, singlePluginDir, testConfig(t, oldDir))["steps_daily|2024-04-03"]
	if expected.KyouID == "" {
		t.Fatal("基準にする歩数が取り込めていない")
	}

	metrics := buildAndRead(t, c, pluginDir, config)
	got, exist := metrics["steps_daily|2024-04-03"]
	if !exist {
		t.Fatalf("歩数が無い: %v", metrics)
	}
	if got.NumValue != expected.NumValue {
		t.Errorf("歩数 = %s, want %s（書き出しをまたいで合算している）", got.NumValue, expected.NumValue)
	}
	if got.SampleCount != expected.SampleCount {
		t.Errorf("件数 = %d, want %d（書き出しをまたいで合算している）", got.SampleCount, expected.SampleCount)
	}

	// 採用したのは新しいほうであること
	exports := c.loadExports()
	if len(exports) != 2 {
		t.Fatalf("世代数 = %d, want 2: %+v", len(exports), exports)
	}
	if exports[0].Dir != newDir {
		t.Errorf("採用した世代 = %s, want %s", exports[0].Dir, newDir)
	}

	// 新しいほうを消したら古いほうが復活する
	if err := os.RemoveAll(newDir); err != nil {
		t.Fatalf("remove: %v", err)
	}
	metrics = buildAndRead(t, c, pluginDir, config)
	revived, exist := metrics["steps_daily|2024-04-03"]
	if !exist {
		t.Fatal("新しい書き出しを消したら歩数ごと消えた（古いほうが復活していない）")
	}
	if revived.NumValue != expected.NumValue {
		t.Errorf("復活後の歩数 = %s, want %s", revived.NumValue, expected.NumValue)
	}
}

// TestCache_SameFolderExportsAreNotSummed は、1つのフォルダに時期の違う
// 書き出しを置いても合算されないことを確認する。
//
// 世代の単位をフォルダだけにすると、この置き方で値が2倍になる。
func TestCache_SameFolderExportsAreNotSummed(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "GoogleTakeout_Test")
	writeTestZipFromTestData(t, dir, "takeout-20240501T000000Z-1-001.zip",
		time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC), "steps_2024-04-01.csv")
	writeTestZipFromTestData(t, dir, "takeout-20240601T000000Z-1-001.zip",
		time.Date(2024, 6, 1, 0, 0, 0, 0, time.UTC), "steps_2024-04-01.csv")

	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	metrics := buildAndRead(t, c, pluginDir, testConfig(t, dir))

	single := newTestCache(t, t.TempDir())
	singleDir := filepath.Join(t.TempDir(), "GoogleTakeout_Only")
	writeTestZipFromTestData(t, singleDir, "takeout-20240501T000000Z-1-001.zip",
		time.Date(2024, 5, 1, 0, 0, 0, 0, time.UTC), "steps_2024-04-01.csv")
	expected := buildAndRead(t, single, t.TempDir(), testConfig(t, singleDir))["steps_daily|2024-04-03"]

	got := metrics["steps_daily|2024-04-03"]
	if got.NumValue != expected.NumValue {
		t.Errorf("歩数 = %s, want %s（同じフォルダの別の書き出しを合算している）", got.NumValue, expected.NumValue)
	}
	if len(c.loadExports()) != 2 {
		t.Errorf("世代数 = %d, want 2（書き出し時刻で分かれていない）", len(c.loadExports()))
	}
}

// TestCache_KyouIDIsStable は、作り直してもKyou IDが変わらないことを確認する。
// IDが揺れると、ユーザが付けたタグやテキストの紐付けが切れる。
func TestCache_KyouIDIsStable(t *testing.T) {
	sourceDir := copyTestData(t, "steps_2024-04-01.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	first := buildAndRead(t, c, pluginDir, config)
	// 世代を変えて全部作り直させる
	c.setMeta("registry_version", "force-rebuild")
	second := buildAndRead(t, c, pluginDir, config)

	for key, metric := range first {
		if second[key].KyouID != metric.KyouID {
			t.Errorf("%s のIDが %q → %q に変わった", key, metric.KyouID, second[key].KyouID)
		}
	}
}

// TestCache_UnitConversion は単位換算を確認する。
func TestCache_UnitConversion(t *testing.T) {
	sourceDir := copyTestData(t, "weight.csv", "height.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	metrics := buildAndRead(t, c, pluginDir, config)

	// 90000g → 90.0kg
	weight, exist := metrics["weight|2024-04-03"]
	if !exist {
		t.Fatalf("体重が無い: %v", metrics)
	}
	if weight.NumValue != "90.0" {
		t.Errorf("体重 = %s, want 90.0", weight.NumValue)
	}
	// 1650mm → 165.0cm
	height, exist := metrics["height|2024-04-02"]
	if !exist {
		t.Fatalf("身長が無い: %v", metrics)
	}
	if height.NumValue != "165.0" {
		t.Errorf("身長 = %s, want 165.0", height.NumValue)
	}
}

// TestCache_TimezoneChangeRebuilds は、タイムゾーンを変えると
// 日付が振り直されることを確認する。
func TestCache_TimezoneChangeRebuilds(t *testing.T) {
	sourceDir := copyTestData(t, "heart_rate_2024-04-03.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)

	jst := testConfig(t, sourceDir)
	jstMetrics := buildAndRead(t, c, pluginDir, jst)
	if _, exist := jstMetrics["heart_rate_avg|2024-04-04"]; !exist {
		t.Fatalf("JSTで04-04が無い: %v", jstMetrics)
	}

	utc := testConfig(t, sourceDir)
	utc.Timezone = "UTC"
	utcMetrics := buildAndRead(t, c, pluginDir, utc)
	// UTCなら3件とも04-03に入る
	if _, exist := utcMetrics["heart_rate_avg|2024-04-04"]; exist {
		t.Error("UTCに変えたのに04-04が残っている（作り直されていない）")
	}
	day3, exist := utcMetrics["heart_rate_avg|2024-04-03"]
	if !exist || day3.SampleCount != 3 {
		t.Errorf("UTCの04-03 = %+v, want 3件", day3)
	}
}

// TestCache_QueryFiltersByPeriod は、期間の絞り込みがSQL側で行われることを確認する。
func TestCache_QueryFiltersByPeriod(t *testing.T) {
	sourceDir := copyTestData(t, "heart_rate_2024-04-03.csv", "heart_rate_2024-04-04.csv")
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)

	if err := c.build(pluginDir, config); err != nil {
		t.Fatalf("build: %v", err)
	}

	loc := testLocation(t)
	start := noonUnixOf("2024-04-04", loc) - 3600
	end := noonUnixOf("2024-04-04", loc) + 3600
	metrics, err := c.QueryDailyMetrics(pluginDir, config, &start, &end, 0, nil)
	if err != nil {
		t.Fatalf("QueryDailyMetrics: %v", err)
	}
	for _, metric := range metrics {
		if metric.DateLocal != "2024-04-04" {
			t.Errorf("期間外の日が返った: %s", metric.DateLocal)
		}
	}
	if len(metrics) == 0 {
		t.Error("期間内の記録が0件")
	}
}

// TestCache_TrackerWinsOverPhoneWithinADay は、同じ日に時計とスマホの行が並ぶとき
// 時計の行だけが日次の値になることを確認する。
//
// 実データではある日から歩数 CSV にスマホ（Phone Health Connect）の行が時計の行と
// 同じ日に並び、両方を足すと歩数がほぼ2倍になっていた。
// Fitbit アプリ自身の日計は時計の値と一致する。
func TestCache_TrackerWinsOverPhoneWithinADay(t *testing.T) {
	sourceDir := stepsSourceDir(t, stepsCSV(
		// JST 2024-03-10: 時計 100+200、スマホ 150+250（スマホは足さない）
		[3]string{"2024-03-10T02:00:00Z", "100", "Pixel Watch 2"},
		[3]string{"2024-03-10T02:30:00Z", "150", "Phone Health Connect"},
		[3]string{"2024-03-10T03:00:00Z", "200", "Pixel Watch 2"},
		[3]string{"2024-03-10T03:30:00Z", "250", "Phone Health Connect"},
		// JST 2024-03-11: スマホだけ（時計を着けていない日）。スマホの値を使う
		[3]string{"2024-03-11T02:00:00Z", "50", "Phone Health Connect"},
		[3]string{"2024-03-11T03:00:00Z", "60", "Phone Health Connect"},
		// JST 2024-03-12: 日の途中で時計を替えた。時計どうしは足し、スマホは足さない
		[3]string{"2024-03-12T02:00:00Z", "10", "Pixel Watch 2"},
		[3]string{"2024-03-12T03:00:00Z", "20", "Pixel Watch 3"},
		[3]string{"2024-03-12T03:30:00Z", "5", "Phone Health Connect"},
	))
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	metrics := buildAndRead(t, c, pluginDir, testConfig(t, sourceDir))

	both := metrics["steps_daily|2024-03-10"]
	if both.NumValue != "300" || both.SampleCount != 2 || both.Devices != "Pixel Watch 2" {
		t.Errorf("時計とスマホが並ぶ日 = %s (%d件, %q), want 300 (2件, \"Pixel Watch 2\")",
			both.NumValue, both.SampleCount, both.Devices)
	}
	// 時刻別の内訳にもスマホの行が漏れていないこと（02:00Z = JST 11時、03:00Z = JST 12時）
	hours := parseFloatVector(both.HourSums)
	if len(hours) != 24 || hours[11] != 100 || hours[12] != 200 {
		t.Errorf("時刻別の歩数 = %v, want [11]=100 [12]=200", hours)
	}

	phoneOnly := metrics["steps_daily|2024-03-11"]
	if phoneOnly.NumValue != "110" || phoneOnly.Devices != "Phone Health Connect" {
		t.Errorf("スマホだけの日 = %s (%q), want 110 (\"Phone Health Connect\")", phoneOnly.NumValue, phoneOnly.Devices)
	}

	twoTrackers := metrics["steps_daily|2024-03-12"]
	if twoTrackers.NumValue != "30" || twoTrackers.Devices != "Pixel Watch 2\nPixel Watch 3" {
		t.Errorf("時計を替えた日 = %s (%q), want 30 (\"Pixel Watch 2\nPixel Watch 3\")", twoTrackers.NumValue, twoTrackers.Devices)
	}
}

// TestCache_SecondaryDataSourcesChangeRefolds は、secondary_data_sources を変えると
// 取り込み直さずに全日が再集計されることを確認する。
func TestCache_SecondaryDataSourcesChangeRefolds(t *testing.T) {
	sourceDir := stepsSourceDir(t, stepsCSV(
		[3]string{"2024-03-10T02:00:00Z", "100", "Pixel Watch 2"},
		[3]string{"2024-03-10T02:30:00Z", "150", "Phone Health Connect"},
		[3]string{"2024-03-10T03:00:00Z", "200", "Pixel Watch 2"},
		[3]string{"2024-03-10T03:30:00Z", "250", "Phone Health Connect"},
	))
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)

	byDefault := buildAndRead(t, c, pluginDir, testConfig(t, sourceDir))["steps_daily|2024-03-10"]
	if byDefault.NumValue != "300" {
		t.Fatalf("デフォルト = %s, want 300", byDefault.NumValue)
	}

	// 空 = 全部合算（2026-09-20 以前の挙動）
	sumAll := testConfig(t, sourceDir)
	sumAll.SecondaryDataSources = []string{}
	summed := buildAndRead(t, c, pluginDir, sumAll)["steps_daily|2024-03-10"]
	if summed.NumValue != "700" || summed.Devices != "Phone Health Connect\nPixel Watch 2" {
		t.Errorf("全部合算 = %s (%q), want 700", summed.NumValue, summed.Devices)
	}
	if c.meta("build_total_files") != "0" {
		t.Errorf("規則の変更で取り込み直している（変更ファイル数 = %s, want 0）", c.meta("build_total_files"))
	}

	// 時計のほうを補助にすればスマホが優先される
	preferPhone := testConfig(t, sourceDir)
	preferPhone.SecondaryDataSources = []string{"Pixel Watch 2"}
	phone := buildAndRead(t, c, pluginDir, preferPhone)["steps_daily|2024-03-10"]
	if phone.NumValue != "400" || phone.Devices != "Phone Health Connect" {
		t.Errorf("時計を補助にした = %s (%q), want 400 (\"Phone Health Connect\")", phone.NumValue, phone.Devices)
	}
}

// 再集計の規則が前回と同じなら dirty_day に入れない（設定画面を保存し直すたびに全日を再集計しない）。
// 違えば sample_daily にある全 (指標, 日) を dirty_day に入れる。
func TestCache_RefoldOnlyWhenFoldRuleChanges(t *testing.T) {
	sourceDir := stepsSourceDir(t, stepsCSV(
		[3]string{"2024-03-10T02:00:00Z", "100", "Pixel Watch 2"},
		[3]string{"2024-03-11T02:00:00Z", "50", "Phone Health Connect"},
	))
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	config := testConfig(t, sourceDir)
	buildAndRead(t, c, pluginDir, config)

	countDirty := func() int {
		t.Helper()
		n := 0
		if err := c.db.QueryRow(`SELECT COUNT(*) FROM dirty_day`).Scan(&n); err != nil {
			t.Fatalf("count dirty_day: %v", err)
		}
		return n
	}
	if got := countDirty(); got != 0 {
		t.Fatalf("構築直後の dirty_day = %d, want 0", got)
	}

	// 同じ規則（大小・空白違いも同じ）なら入れない
	same := config
	same.SecondaryDataSources = []string{" phone health connect ", "GOOGLE HEALTH APP"}
	if err := c.refoldAllIfFoldRuleChanged(same.foldRule()); err != nil {
		t.Fatal(err)
	}
	if got := countDirty(); got != 0 {
		t.Errorf("同じ規則なのに dirty_day = %d, want 0", got)
	}

	// 違う規則なら sample_daily の全 (指標, 日) を dirty_day に入れる（ここでは歩数の2日）
	changed := config
	changed.SecondaryDataSources = []string{}
	if err := c.refoldAllIfFoldRuleChanged(changed.foldRule()); err != nil {
		t.Fatal(err)
	}
	if got := countDirty(); got != 2 {
		t.Errorf("規則を変えたのに dirty_day = %d, want 2", got)
	}
	if c.meta("fold_rule") != changed.foldRule() {
		t.Errorf("fold_rule = %q, want %q", c.meta("fold_rule"), changed.foldRule())
	}
}

// スキーマのバージョンが上がったら（旧バージョンの sample_daily は data_source 列が無い）表を作り直す。
// 旧キャッシュのまま読むと data_source 列が無くて再集計が失敗し、記録が全部消えたように見える。
func TestCache_OldSchemaVersionIsRebuilt(t *testing.T) {
	pluginDir := t.TempDir()

	// 旧バージョン（"2"）のキャッシュを手動で作る: data_source の無い sample_daily と、残っているべきでない行
	{
		old := newTestCache(t, pluginDir)
		if _, err := old.db.Exec(`DROP TABLE sample_daily;
CREATE TABLE sample_daily (file_path TEXT NOT NULL, metric_key TEXT NOT NULL, date_local TEXT NOT NULL, sum REAL NOT NULL, PRIMARY KEY (file_path, metric_key, date_local));
INSERT INTO sample_daily VALUES ('old.csv', 'steps_daily', '2020-01-01', 1);
INSERT OR REPLACE INTO cache_meta(key, value) VALUES ('schema_version', '2');`); err != nil {
			t.Fatalf("prepare old schema: %v", err)
		}
		_ = old.db.Close()
		old.db = nil
	}

	c := newTestCache(t, pluginDir) // openDB → initSchema がバージョンの違いを見て作り直す
	if got := c.meta("schema_version"); got != cacheSchemaVersion {
		t.Fatalf("schema_version = %q, want %q", got, cacheSchemaVersion)
	}
	columns := map[string]bool{}
	rows, err := c.db.Query(`PRAGMA table_info(sample_daily)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notNull, pk int
		var dflt any
		if err := rows.Scan(&cid, &name, &ctype, &notNull, &dflt, &pk); err != nil {
			t.Fatal(err)
		}
		columns[name] = true
	}
	if !columns["data_source"] {
		t.Errorf("作り直した sample_daily に data_source 列が無い: %v", columns)
	}
	n := 0
	if err := c.db.QueryRow(`SELECT COUNT(*) FROM sample_daily`).Scan(&n); err != nil || n != 0 {
		t.Errorf("旧バージョンの行が残っている: %d 件, err=%v", n, err)
	}
}
