package main

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// 書き出しの DB（health_connect_export.db）を読む部分。
//
// 表や列はヘルスコネクトのバージョンによって増える（減ることもありうる）。読む前に有無を確かめ、
// 無い表は0件として、無い列はその系列だけ飛ばして注記に残す。1つ欠けただけで書き出し全体を
// 読めなくしない。

const dayMillis = 86400 * 1000

// hcSchema は書き出しの DB にある表と列。
type hcSchema struct {
	tables map[string]map[string]bool
}

// loadSchema は表と列の一覧を読む。
func loadSchema(db *sql.DB) (hcSchema, error) {
	schema := hcSchema{tables: map[string]map[string]bool{}}
	rows, err := db.Query(`SELECT name FROM sqlite_master WHERE type = 'table'`)
	if err != nil {
		return schema, fmt.Errorf("error at read table list: %w", err)
	}
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			_ = rows.Close()
			return schema, fmt.Errorf("error at scan table name: %w", err)
		}
		names = append(names, name)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return schema, fmt.Errorf("error at read table list: %w", err)
	}
	for _, name := range names {
		columns := map[string]bool{}
		// 表の名前は sqlite_master から来たもの。文字列として埋めるので ' だけ二重にする
		columnRows, err := db.Query(`SELECT name FROM pragma_table_info('` + strings.ReplaceAll(name, `'`, `''`) + `')`)
		if err != nil {
			return schema, fmt.Errorf("error at read columns of %s: %w", name, err)
		}
		for columnRows.Next() {
			var column string
			if err := columnRows.Scan(&column); err != nil {
				_ = columnRows.Close()
				return schema, fmt.Errorf("error at scan column of %s: %w", name, err)
			}
			columns[column] = true
		}
		_ = columnRows.Close()
		schema.tables[name] = columns
	}
	return schema, nil
}

// hasTable は表があるか。
func (s hcSchema) hasTable(table string) bool {
	_, ok := s.tables[table]
	return ok
}

// missingColumns は表にない列を返す。表そのものが無ければ nil（0件として扱うので注記も出さない）。
func (s hcSchema) missingColumns(table string, columns ...string) []string {
	have, ok := s.tables[table]
	if !ok {
		return nil
	}
	missing := []string{}
	for _, column := range columns {
		if !have[column] {
			missing = append(missing, table+"."+column)
		}
	}
	return missing
}

// readable は表があって列もそろっているか。列が欠けていれば注記を足して false を返す。
func (s hcSchema) readable(table string, notes *[]string, columns ...string) bool {
	if !s.hasTable(table) {
		return false
	}
	if missing := s.missingColumns(table, columns...); len(missing) != 0 {
		// 言語に依らない形（列の一覧だけ）で持ち、設定画面で訳す（localizedNote）
		*notes = append(*notes, strings.Join(missing, ", "))
		return false
	}
	return true
}

// 区間・瞬間の記録に共通する列。
var (
	intervalColumns = []string{"uuid", "start_time", "end_time", "start_zone_offset", "app_info_id", "last_modified_time"}
	instantColumns  = []string{"uuid", "time", "zone_offset", "app_info_id", "last_modified_time"}
)

// readAppNames はアプリの ID → 表示名。表示名が無ければパッケージ名。
func readAppNames(db *sql.DB, schema hcSchema, notes *[]string) (map[int64]string, error) {
	names := map[int64]string{}
	if !schema.readable("application_info_table", notes, "row_id", "package_name", "app_name") {
		return names, nil
	}
	rows, err := db.Query(`SELECT row_id, COALESCE(package_name, ''), COALESCE(app_name, '') FROM application_info_table`)
	if err != nil {
		return nil, fmt.Errorf("error at read application_info_table: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var packageName, name string
		if err := rows.Scan(&id, &packageName, &name); err != nil {
			return nil, fmt.Errorf("error at scan application_info_table: %w", err)
		}
		if strings.TrimSpace(name) == "" {
			name = packageName
		}
		names[id] = strings.TrimSpace(name)
	}
	return names, rows.Err()
}

// readPriorities はカテゴリ → アプリの ID の優先順（先頭が最優先）。
func readPriorities(db *sql.DB, schema hcSchema, notes *[]string) (map[int][]int64, error) {
	priorities := map[int][]int64{}
	if !schema.readable("health_data_category_priority_table", notes, "health_data_category", "app_id_priority_order") {
		return priorities, nil
	}
	rows, err := db.Query(`SELECT health_data_category, COALESCE(app_id_priority_order, '') FROM health_data_category_priority_table`)
	if err != nil {
		return nil, fmt.Errorf("error at read health_data_category_priority_table: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var category int
		var order string
		if err := rows.Scan(&category, &order); err != nil {
			return nil, fmt.Errorf("error at scan health_data_category_priority_table: %w", err)
		}
		priorities[category] = parsePriorityOrder(order)
	}
	return priorities, rows.Err()
}

// parsePriorityOrder は "4,11,2" をアプリの ID の列にする。読めない欄は飛ばす。
func parsePriorityOrder(order string) []int64 {
	ids := []int64{}
	for field := range strings.SplitSeq(order, ",") {
		id, err := strconv.ParseInt(strings.TrimSpace(field), 10, 64)
		if err == nil {
			ids = append(ids, id)
		}
	}
	return ids
}

// readDefaultOffset は、ゾーンオフセットが欠けた記録に使うオフセット（秒）。
// 歩数（無ければ心拍）の記録で最も多いもの。どちらも無ければ 0。
func readDefaultOffset(db *sql.DB, schema hcSchema) int32 {
	for _, table := range []string{"steps_record_table", "heart_rate_record_table"} {
		if !schema.hasTable(table) || len(schema.missingColumns(table, "start_zone_offset")) != 0 {
			continue
		}
		var offset sql.NullInt64
		err := db.QueryRow(`SELECT start_zone_offset FROM ` + table +
			` WHERE start_zone_offset IS NOT NULL GROUP BY start_zone_offset ORDER BY COUNT(*) DESC, start_zone_offset LIMIT 1`).Scan(&offset)
		if err == nil && offset.Valid {
			return int32(offset.Int64)
		}
	}
	return 0
}

// intervalRecord は区間を持つ記録（歩数・距離・消費カロリー・活動の強さなど）1件。
type intervalRecord struct {
	Start        int64 // ミリ秒
	End          int64 // ミリ秒
	Offset       int32 // 開始時のゾーンオフセット（秒）
	Value        float64
	App          int64
	LastModified int64 // ミリ秒
	UUID         string
	// Bucket は同じ表の中の種類（活動の強さの中強度 / 高強度）。分けない表では 0。
	Bucket int
	// Rank は優先順位（小さいほど優先）。まとめるときに埋める。
	Rank int
}

// readIntervals は区間の記録を全部読む。valueColumn が空なら値は区間の長さ（分）にする。
// bucketColumn が空でなければ、その列を Bucket に入れる。
func readIntervals(db *sql.DB, schema hcSchema, table string, valueColumn string, bucketColumn string, defaultOffset int32, notes *[]string, stats *ingestStats) ([]intervalRecord, error) {
	columns := append([]string{}, intervalColumns...)
	valueExpr := "0"
	if valueColumn != "" {
		columns = append(columns, valueColumn)
		valueExpr = valueColumn
	}
	bucketExpr := "0"
	if bucketColumn != "" {
		columns = append(columns, bucketColumn)
		bucketExpr = "COALESCE(" + bucketColumn + ", -1)"
	}
	if !schema.readable(table, notes, columns...) {
		return nil, nil
	}
	rows, err := db.Query(`SELECT start_time, end_time, COALESCE(start_zone_offset, ?), `+valueExpr+`, `+bucketExpr+`,
 COALESCE(app_info_id, -1), COALESCE(last_modified_time, 0), hex(uuid)
 FROM `+table+` WHERE start_time IS NOT NULL AND end_time IS NOT NULL AND `+valueExpr+` IS NOT NULL`, defaultOffset)
	if err != nil {
		return nil, fmt.Errorf("error at read %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	records := []intervalRecord{}
	for rows.Next() {
		var record intervalRecord
		var uuid sql.NullString
		if err := rows.Scan(&record.Start, &record.End, &record.Offset, &record.Value, &record.Bucket,
			&record.App, &record.LastModified, &uuid); err != nil {
			return nil, fmt.Errorf("error at scan %s: %w", table, err)
		}
		if record.End < record.Start {
			continue
		}
		if valueColumn == "" {
			record.Value = float64(record.End-record.Start) / 60000
		}
		record.UUID = uuid.String
		stats.observe(record.Start, record.Offset, record.LastModified)
		records = append(records, record)
	}
	return records, rows.Err()
}

// instantRecord は時点の記録（体重・血圧・安静時心拍など）1件。
type instantRecord struct {
	Time         int64 // ミリ秒
	Offset       int32 // 秒
	Value        float64
	Value2       float64
	App          int64
	LastModified int64 // ミリ秒
	UUID         string
	Rank         int
}

// readInstants は時点の記録を全部読む。value2Column が空なら Value2 は 0。
func readInstants(db *sql.DB, schema hcSchema, table string, valueColumn string, value2Column string, defaultOffset int32, notes *[]string, stats *ingestStats) ([]instantRecord, error) {
	columns := append(append([]string{}, instantColumns...), valueColumn)
	value2Expr := "0"
	if value2Column != "" {
		columns = append(columns, value2Column)
		value2Expr = value2Column
	}
	if !schema.readable(table, notes, columns...) {
		return nil, nil
	}
	rows, err := db.Query(`SELECT time, COALESCE(zone_offset, ?), `+valueColumn+`, `+value2Expr+`,
 COALESCE(app_info_id, -1), COALESCE(last_modified_time, 0), hex(uuid)
 FROM `+table+` WHERE time IS NOT NULL AND `+valueColumn+` IS NOT NULL AND `+value2Expr+` IS NOT NULL`, defaultOffset)
	if err != nil {
		return nil, fmt.Errorf("error at read %s: %w", table, err)
	}
	defer func() { _ = rows.Close() }()
	records := []instantRecord{}
	for rows.Next() {
		var record instantRecord
		var uuid sql.NullString
		if err := rows.Scan(&record.Time, &record.Offset, &record.Value, &record.Value2,
			&record.App, &record.LastModified, &uuid); err != nil {
			return nil, fmt.Errorf("error at scan %s: %w", table, err)
		}
		record.UUID = uuid.String
		stats.observe(record.Time, record.Offset, record.LastModified)
		records = append(records, record)
	}
	return records, rows.Err()
}

// epochDayOf はミリ秒の時刻と、そのときのゾーンオフセット（秒）から、現地の日（1970-01-01 からの日数）を返す。
//
// time.Local も tzdata も使わない。記録ごとにオフセットが書いてあるので、それで現地の日が決まる
// （Termux の Go は端末のタイムゾーンを読めないことがある）。
func epochDayOf(millis int64, offsetSec int32) int64 {
	return floorDiv(millis+int64(offsetSec)*1000, dayMillis)
}

// floorDiv は負の数でも切り下げる割り算。
func floorDiv(a, b int64) int64 {
	q := a / b
	if (a%b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}
