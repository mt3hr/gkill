package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// テスト用の書き出し DB。実データの DB や ZIP はコミットしない。テストの中で modernc で組み、archive/zip で包む。
// 値はすべて合成値（歩数 10000、パッケージ com.example.*、時刻は秒 00）。

const (
	offsetJST = 9 * 3600  // +09:00
	offsetEST = -5 * 3600 // -05:00

	appPhone = int64(1) // com.example.phone
	appWatch = int64(2) // com.example.watch
	appFit   = int64(3) // com.example.fit
	appScale = int64(4) // com.example.scale
)

// hcFixture はテスト用の書き出し DB。
type hcFixture struct {
	t    *testing.T
	db   *sql.DB
	path string
}

// fixtureTables は作る表。実物の列のうち、このプラグインが読むものと共通の列を持たせる。
var fixtureTables = []string{
	`CREATE TABLE application_info_table (row_id INTEGER PRIMARY KEY, package_name TEXT, app_name TEXT, app_icon BLOB)`,
	`CREATE TABLE health_data_category_priority_table (row_id INTEGER PRIMARY KEY, health_data_category INTEGER, app_id_priority_order TEXT)`,
	intervalTableDDL("steps_record_table", "count INTEGER"),
	intervalTableDDL("distance_record_table", "distance REAL"),
	intervalTableDDL("total_calories_burned_record_table", "energy REAL"),
	intervalTableDDL("active_calories_burned_record_table", "energy REAL"),
	intervalTableDDL("floors_climbed_record_table", "floors REAL"),
	intervalTableDDL("elevation_gained_record_table", "elevation REAL"),
	intervalTableDDL("activity_intensity_record_table", "type INTEGER"),
	intervalTableDDL("heart_rate_record_table", ""),
	`CREATE TABLE heart_rate_record_series_table (parent_key INTEGER, beats_per_minute INTEGER, epoch_millis INTEGER)`,
	instantTableDDL("resting_heart_rate_record_table", "beats_per_minute INTEGER"),
	instantTableDDL("heart_rate_variability_rmssd_record_table", "heart_rate_variability_millis REAL"),
	intervalTableDDL("skin_temperature_record_table", "measurement_location INTEGER, baseline REAL"),
	`CREATE TABLE skin_temperature_delta_table (parent_key INTEGER, delta REAL, epoch_millis INTEGER)`,
	intervalTableDDL("sleep_session_record_table", "notes TEXT, title TEXT"),
	`CREATE TABLE sleep_stages_table (parent_key INTEGER, stage_start_time INTEGER, stage_end_time INTEGER, stage_type INTEGER)`,
	intervalTableDDL("exercise_session_record_table", "notes TEXT, exercise_type INTEGER, title TEXT"),
	instantTableDDL("weight_record_table", "weight REAL"),
	instantTableDDL("body_fat_record_table", "percentage REAL"),
	instantTableDDL("blood_pressure_record_table", "measurement_location TEXT, systolic REAL, diastolic REAL, body_position TEXT"),
}

func intervalTableDDL(table string, extra string) string {
	ddl := `CREATE TABLE ` + table + ` (row_id INTEGER PRIMARY KEY AUTOINCREMENT, uuid BLOB, last_modified_time INTEGER,
 app_info_id INTEGER, recording_method INTEGER, start_time INTEGER, start_zone_offset INTEGER,
 end_time INTEGER, end_zone_offset INTEGER, local_date INTEGER`
	if extra != "" {
		ddl += ", " + extra
	}
	return ddl + ")"
}

func instantTableDDL(table string, extra string) string {
	return `CREATE TABLE ` + table + ` (row_id INTEGER PRIMARY KEY AUTOINCREMENT, uuid BLOB, last_modified_time INTEGER,
 app_info_id INTEGER, recording_method INTEGER, time INTEGER, zone_offset INTEGER, local_date INTEGER, ` + extra + `)`
}

// newHCFixture は空の書き出し DB を作る。アプリ4つと、優先順位（スマホ → 時計 → Fit）を入れておく。
// skipTables に書いた表は作らない（表が無いバージョンの書き出しを作るため）。
func newHCFixture(t *testing.T, skipTables ...string) *hcFixture {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.db")
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path))
	if err != nil {
		t.Fatalf("open fixture db: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	for _, ddl := range fixtureTables {
		skip := false
		for _, table := range skipTables {
			if strings.Contains(ddl, "CREATE TABLE "+table+" ") {
				skip = true
			}
		}
		if skip {
			continue
		}
		if _, err := db.Exec(ddl); err != nil {
			t.Fatalf("create fixture table: %v\n%s", err, ddl)
		}
	}
	f := &hcFixture{t: t, db: db, path: path}
	f.exec(`INSERT INTO application_info_table(row_id, package_name, app_name) VALUES
 (1, 'com.example.phone', 'PhoneApp'), (2, 'com.example.watch', 'WatchApp'), (3, 'com.example.fit', ''), (4, 'com.example.scale', 'ScaleApp')`)
	return f
}

func (f *hcFixture) exec(query string, args ...any) {
	f.t.Helper()
	if _, err := f.db.Exec(query, args...); err != nil {
		f.t.Fatalf("fixture exec: %v\n%s", err, query)
	}
}

// priority はカテゴリの優先順位を入れる（"1,2" のように先頭が最優先）。
func (f *hcFixture) priority(category int, order string) {
	f.exec(`INSERT INTO health_data_category_priority_table(health_data_category, app_id_priority_order) VALUES(?, ?)`, category, order)
}

// localMillis は現地の時刻（"2024-01-01 10:00"）とオフセットからミリ秒の時刻を作る。
func localMillis(t *testing.T, local string, offsetSec int) int64 {
	t.Helper()
	parsed, err := time.Parse("2006-01-02 15:04", local)
	if err != nil {
		t.Fatalf("parse %q: %v", local, err)
	}
	return parsed.Unix()*1000 - int64(offsetSec)*1000
}

// uuidBlob は16バイトの uuid を作る（hex にすると name の各文字のコードが並ぶ）。
func uuidBlob(name string) []byte {
	blob := make([]byte, 16)
	copy(blob, name)
	return blob
}

// hexOf は uuidBlob(name) の hex(uuid)（SQLite の hex は大文字）。
func hexOf(name string) string {
	return strings.ToUpper(bytesToHex(uuidBlob(name)))
}

func bytesToHex(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, 0, len(b)*2)
	for _, c := range b {
		out = append(out, digits[c>>4], digits[c&0x0f])
	}
	return string(out)
}

// interval は区間の記録を1件入れて row_id を返す。valueColumn が空なら値の列は書かない。
func (f *hcFixture) interval(table, valueColumn, uuid, startLocal, endLocal string, offsetSec int, value any, app int64, lastModified int64) int64 {
	f.t.Helper()
	start := localMillis(f.t, startLocal, offsetSec)
	end := localMillis(f.t, endLocal, offsetSec)
	columns := "uuid, last_modified_time, app_info_id, start_time, start_zone_offset, end_time, end_zone_offset, local_date"
	args := []any{uuidBlob(uuid), lastModified, app, start, offsetSec, end, offsetSec, epochDayOf(start, int32(offsetSec))}
	placeholders := "?, ?, ?, ?, ?, ?, ?, ?"
	if valueColumn != "" {
		columns += ", " + valueColumn
		args = append(args, value)
		placeholders += ", ?"
	}
	result, err := f.db.Exec(`INSERT INTO `+table+`(`+columns+`) VALUES(`+placeholders+`)`, args...)
	if err != nil {
		f.t.Fatalf("insert %s: %v", table, err)
	}
	id, _ := result.LastInsertId()
	return id
}

// instant は時点の記録を1件入れる。columns と values は値の列。
func (f *hcFixture) instant(table, uuid, local string, offsetSec int, app int64, lastModified int64, columns string, values ...any) {
	f.t.Helper()
	at := localMillis(f.t, local, offsetSec)
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(values)), ", ")
	args := append([]any{uuidBlob(uuid), lastModified, app, at, offsetSec, epochDayOf(at, int32(offsetSec))}, values...)
	f.exec(`INSERT INTO `+table+`(uuid, last_modified_time, app_info_id, time, zone_offset, local_date, `+columns+`) VALUES(?, ?, ?, ?, ?, ?, `+placeholders+`)`, args...)
}

// bytes は DB を閉じて中身を返す。
func (f *hcFixture) bytes() []byte {
	f.t.Helper()
	if err := f.db.Close(); err != nil {
		f.t.Fatalf("close fixture db: %v", err)
	}
	body, err := os.ReadFile(f.path)
	if err != nil {
		f.t.Fatalf("read fixture db: %v", err)
	}
	return body
}

// writeExportZip は dir に ZIP を書き、そのパスを返す。中身は entryName に body。
func writeExportZip(t *testing.T, dir string, zipName string, entryName string, body []byte, modified time.Time) string {
	t.Helper()
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	buffer := &bytes.Buffer{}
	writer := zip.NewWriter(buffer)
	header := &zip.FileHeader{Name: entryName, Method: zip.Deflate}
	header.Modified = modified
	entry, err := writer.CreateHeader(header)
	if err != nil {
		t.Fatalf("create zip entry: %v", err)
	}
	if _, err := io.Copy(entry, bytes.NewReader(body)); err != nil {
		t.Fatalf("write zip entry: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	path := filepath.Join(dir, zipName)
	if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return path
}

// writeExport は書き出しを「HealthConnect_TestPhone_<日付>/ヘルスコネクト.zip」の形で置き、そのフォルダを返す。
func writeExport(t *testing.T, root string, folder string, body []byte, modified time.Time) string {
	t.Helper()
	dir := filepath.Join(root, folder)
	writeExportZip(t, dir, "ヘルスコネクト.zip", exportDBName, body, modified)
	return dir
}

// newTestCache は独立したキャッシュを作る（globalCache は共有なのでテストでは使わない）。
//
// GKILL_HOME を空にしておく。設定されたままだと、キャッシュが本物の $GKILL_HOME の下に作られる。
func newTestCache(t *testing.T, pluginDir string) *cache {
	t.Helper()
	t.Setenv("GKILL_HOME", "")
	c := &cache{}
	if err := c.openDB(pluginDir); err != nil {
		t.Fatalf("openDB: %v", err)
	}
	t.Cleanup(func() {
		if db := c.conn(); db != nil {
			_ = db.Close()
		}
	})
	return c
}

// buildFrom は root の下の HealthConnect_* を取り込み元にして1周構築する。
func buildFrom(t *testing.T, c *cache, pluginDir string, root string, retryErrors bool) error {
	t.Helper()
	patterns := []string{filepath.ToSlash(filepath.Join(root, "HealthConnect_*"))}
	return c.build(pluginDir, pluginConfig{Patterns: patterns, Source: sdk.ExpandSourcePatterns(patterns)}, retryErrors)
}

// recordsOf は record を全部読む（kyou_id → 行）。
func recordsOf(t *testing.T, c *cache, pluginDir string) map[string]recordRow {
	t.Helper()
	rows, err := c.QueryKyous(pluginDir, kyouQuery{hasWordFilter: true})
	if err != nil {
		t.Fatalf("QueryKyous: %v", err)
	}
	result := map[string]recordRow{}
	for _, row := range rows {
		result[row.KyouID] = row
	}
	return result
}

// dailyValue は (系列, 日) の record の値。無ければ ""。
func dailyValue(records map[string]recordRow, seriesKey string, date string) string {
	row, ok := records[dailyKyouIDOf(seriesKey, date)]
	if !ok {
		return ""
	}
	return row.NumValue
}

// millisAt は "2024-01-01 10:00" を UTC として読んだミリ秒（last_modified_time 用）。
func millisAt(t *testing.T, utc string) int64 {
	t.Helper()
	return localMillis(t, utc, 0)
}

// testExportTime はデフォルトの書き出しの時刻（ZIP のエントリ時刻）。
var testExportTime = time.Date(2024, 1, 8, 0, 0, 0, 0, time.UTC)

// ingestFixture は書き出し DB を ZIP に包まずにそのまま読む。
func ingestFixture(t *testing.T, f *hcFixture) *ingestResult {
	t.Helper()
	f.bytes()
	db, err := openExtracted(f.path)
	if err != nil {
		t.Fatalf("openExtracted: %v", err)
	}
	defer func() { _ = db.Close() }()
	result, err := ingestDB(db)
	if err != nil {
		t.Fatalf("ingestDB: %v", err)
	}
	return result
}

// daysOf は ingestResult の日別の値を "系列|YYYY-MM-DD" → 値（ヘルスコネクトの単位）にする。
func daysOf(result *ingestResult) map[string]float64 {
	days := map[string]float64{}
	for _, value := range result.Days {
		days[value.SeriesKey+"|"+dateOfDay(value.Day)] = value.Value
	}
	return days
}
