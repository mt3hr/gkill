package main

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 読み取りは buildMu を取らない。構築中でも「そこまで取り込めたぶん」を返す。
// これが仕様どおりの挙動で、初回呼び出しが空になるのもそのため。

// recordRow はキャッシュの1行。
type recordRow struct {
	ID          string
	Kind        string
	Title       string
	StartUnix   int64
	EndUnix     int64
	URL         string
	Description string
	Content     string
	Tags        string
	SearchText  string
	RelatedUnix int64
	UpdateUnix  int64
}

const recordColumns = `kyou_id, kind, title, start_unix, end_unix, url, description, content, tags, `

func scanRecordRow(scan func(...any) error) (recordRow, error) {
	var row recordRow
	err := scan(&row.ID, &row.Kind, &row.Title, &row.StartUnix, &row.EndUnix, &row.URL,
		&row.Description, &row.Content, &row.Tags, &row.SearchText, &row.RelatedUnix, &row.UpdateUnix)
	return row, err
}

// kyouQuery は QueryKyous の条件。
type kyouQuery struct {
	start, end *time.Time
	limit      int
	// hasWordFilter が true なら search_text を読み、LIMIT は SQL に付けない
	// （単語で絞る前に切ると、後の絞り込みで除外されたぶん件数が足りなくなる）。
	hasWordFilter bool
	// includeEndTimeIs が true なら、終了時刻が期間に入る TimeIs の行も取得する（終了の Kyou の材料）。
	// 1行から Kyou が2つできうるので、LIMIT は SQL に付けない。
	includeEndTimeIs bool
	// ids は Kyou の ID の指定。nil は指定なし、[] は0件。
	ids []string
}

// QueryKyous は期間で絞った記録を新しい順（related_unix）に返す。
//
// LIMIT を SQL に付けるのは、単語でも終了の Kyou でも絞り直さないときだけ。
// そのときは search_text も読まない。
func (c *cache) QueryKyous(pluginDir string, q kyouQuery) ([]recordRow, error) {
	if q.ids != nil && len(q.ids) == 0 {
		return nil, nil
	}
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}
	db := c.conn()
	if db == nil {
		return nil, fmt.Errorf("cache db is not opened")
	}

	searchColumn := `''`
	if q.hasWordFilter {
		searchColumn = `search_text`
	}
	query := `SELECT ` + recordColumns + searchColumn + `, related_unix, update_unix FROM record WHERE 1 = 1`
	args := []any{}
	if q.start != nil || q.end != nil {
		relatedCond, relatedArgs := unixRangeCondition("related_unix", q.start, q.end)
		if q.includeEndTimeIs {
			endCond, endArgs := unixRangeCondition("end_unix", q.start, q.end)
			query += ` AND ((` + relatedCond + `) OR (kind IN (?, ?) AND ` + endCond + `))`
			args = append(args, relatedArgs...)
			args = append(args, kindWorldTimeIs, kindPlayer)
			args = append(args, endArgs...)
		} else {
			query += ` AND ` + relatedCond
			args = append(args, relatedArgs...)
		}
	}
	if q.ids != nil {
		query += ` AND kyou_id IN (` + strings.TrimSuffix(strings.Repeat("?, ", len(q.ids)), ", ") + `)`
		for _, id := range q.ids {
			args = append(args, id)
		}
	}
	query += ` ORDER BY related_unix DESC, kyou_id`
	if !q.hasWordFilter && !q.includeEndTimeIs && q.limit > 0 {
		query += ` LIMIT ?`
		args = append(args, q.limit)
	}

	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("error at select record: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var result []recordRow
	for rows.Next() {
		row, err := scanRecordRow(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("error at scan record: %w", err)
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// unixRangeCondition は「列が期間に入る」の SQL 条件と引数を返す。両端を含み、nil の側は開いている。
func unixRangeCondition(column string, start, end *time.Time) (string, []any) {
	conds := []string{}
	args := []any{}
	if start != nil {
		conds = append(conds, column+" >= ?")
		args = append(args, start.Unix())
	}
	if end != nil {
		conds = append(conds, column+" <= ?")
		args = append(args, end.Unix())
	}
	if len(conds) == 0 {
		return "1 = 1", args
	}
	return strings.Join(conds, " AND "), args
}

// QueryKyou はIDで1件返す。
func (c *cache) QueryKyou(pluginDir, kyouID string) (recordRow, error) {
	if err := c.openDB(pluginDir); err != nil {
		return recordRow{}, err
	}
	db := c.conn()
	if db == nil {
		return recordRow{}, fmt.Errorf("cache db is not opened")
	}
	row, err := scanRecordRow(db.QueryRow(`SELECT `+recordColumns+`search_text, related_unix, update_unix
FROM record WHERE kyou_id = ?`, kyouID).Scan)
	if err != nil {
		return recordRow{}, fmt.Errorf("error at select record %s: %w", kyouID, err)
	}
	return row, nil
}

// cacheStats は設定画面に出す状態。ファイルは1バイトも開かずに作る。
type cacheStats struct {
	CacheDBPath     string
	FileCount       int
	SessionCount    int
	WorldCount      int
	PlayerCount     int
	EventCount      int
	VideoCount      int
	RecordCount     int
	TargetFileCount int
	BuildState      string
	BuildError      string
	BuildTotal      int
	BuildDone       int
	DirtyCount      int
	DroppedLines    int
	SourceProblems  []string
	LastScan        time.Time
	Err             error
	// ログの保管（前回の構築の結果。ADR-0324）
	ArchiveFiles       int
	ArchiveSubstituted int
	ArchiveError       string
}

// Stats はキャッシュの状態を返す。
//
// GetConfigHTML から呼ぶので、ここでスキャンしてはいけない。
// 5秒の IsAlive を超えるとプロセスが強制終了される。
func (c *cache) Stats(pluginDir string) cacheStats {
	stats := cacheStats{CacheDBPath: sdk.CacheDBPath(pluginDir)}
	if err := c.openDB(pluginDir); err != nil {
		stats.Err = err
		return stats
	}
	db := c.conn()
	if db == nil {
		stats.Err = fmt.Errorf("cache db is not opened")
		return stats
	}

	_ = db.QueryRow(`SELECT COUNT(*) FROM file_cache`).Scan(&stats.FileCount)
	_ = db.QueryRow(`SELECT COUNT(DISTINCT session_key) FROM file_cache WHERE session_key <> ''`).Scan(&stats.SessionCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM record WHERE kind = ?`, kindWorldTimeIs).Scan(&stats.WorldCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM record WHERE kind = ?`, kindPlayer).Scan(&stats.PlayerCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM record WHERE kind = ?`, kindEvent).Scan(&stats.EventCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM record WHERE kind = ?`, kindVideo).Scan(&stats.VideoCount)
	_ = db.QueryRow(`SELECT COUNT(*) FROM record`).Scan(&stats.RecordCount)
	_ = db.QueryRow(`SELECT COALESCE(SUM(dropped_lines), 0) FROM file_cache`).Scan(&stats.DroppedLines)

	stats.BuildState = c.getMeta("build_state")
	stats.BuildError = c.getMeta("build_error")
	stats.BuildTotal = atoiOrZero(c.getMeta("build_total_files"))
	stats.BuildDone = atoiOrZero(c.getMeta("build_done_files"))
	stats.DirtyCount = atoiOrZero(c.getMeta("dirty_session_count"))
	stats.TargetFileCount = atoiOrZero(c.getMeta("target_file_count"))
	stats.ArchiveFiles = atoiOrZero(c.getMeta(sdk.ArchiveMetaFiles))
	stats.ArchiveSubstituted = atoiOrZero(c.getMeta(sdk.ArchiveMetaSubstituted))
	stats.ArchiveError = c.getMeta(sdk.ArchiveMetaError)

	if raw := c.getMeta("source_problems"); raw != "" {
		var problems []string
		if json.Unmarshal([]byte(raw), &problems) == nil {
			stats.SourceProblems = problems
		}
	}
	if unix := atoiOrZero(c.getMeta("last_scan_unix")); unix > 0 {
		stats.LastScan = time.Unix(int64(unix), 0)
	}
	return stats
}

func atoiOrZero(s string) int {
	value, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return value
}
