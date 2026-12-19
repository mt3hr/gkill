package main

import (
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
)

// recordColumns は record から読む列（search_text を除く）。scanRecordRow の順序と一致させること。
const recordColumns = `kyou_id, kind, group_key, date_local, title, num_value, start_unix, end_unix, related_unix, update_unix, devices, `

// kyouQuery は検索の条件。
type kyouQuery struct {
	start            *time.Time
	end              *time.Time
	ids              []string
	limit            int
	hasWordFilter    bool
	includeEndTimeIs bool
}

func scanRecordRow(scan func(...any) error) (recordRow, error) {
	var row recordRow
	err := scan(&row.KyouID, &row.Kind, &row.GroupKey, &row.DateLocal, &row.Title, &row.NumValue,
		&row.StartUnix, &row.EndUnix, &row.RelatedUnix, &row.UpdateUnix, &row.Devices, &row.SearchText)
	return row, err
}

// QueryKyous は条件に合う行を、関連時刻の新しい順に返す。
//
// 期間の絞り込みは SQL に付ける（Go でやると、期間指定なしの検索で全件を毎回メモリに載せる）。
// 構築を待たない。取り込めたぶんだけを返す（待つと初回構築のあいだ検索が全部待たされ、プロセスが強制終了される）。
//
// ids は gkill の FindQuery.IDs（ADR-0318）。nil は指定なし、[] は0件。
// 語で絞るときと、TimeIs の終了の Kyou も返すときは LIMIT を SQL に付けない
// （絞る前に切ると取りこぼす。終了の Kyou は開始と別の時刻で並ぶ）。
func (c *cache) QueryKyous(pluginDir string, q kyouQuery) ([]recordRow, error) {
	if q.ids != nil && len(q.ids) == 0 {
		return []recordRow{}, nil
	}
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}
	db := c.conn()

	searchColumn := `''`
	if q.hasWordFilter {
		searchColumn = `search_text`
	}
	query := `SELECT ` + recordColumns + searchColumn + ` FROM record WHERE 1 = 1`
	args := []any{}
	if q.start != nil || q.end != nil {
		relatedCond, relatedArgs := unixRangeCondition("related_unix", q.start, q.end)
		if q.includeEndTimeIs {
			endCond, endArgs := unixRangeCondition("end_unix", q.start, q.end)
			query += ` AND ((` + relatedCond + `) OR (kind = ? AND ` + endCond + `))`
			args = append(args, relatedArgs...)
			args = append(args, recordKindTimeIs)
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
	result := []recordRow{}
	for rows.Next() {
		row, err := scanRecordRow(rows.Scan)
		if err != nil {
			return nil, fmt.Errorf("error at scan record: %w", err)
		}
		result = append(result, row)
	}
	return result, rows.Err()
}

// unixRangeCondition は column の期間の条件。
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

// QueryKyou は1件を返す。無ければ (nil, nil)。
func (c *cache) QueryKyou(pluginDir string, kyouID string) (*recordRow, error) {
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}
	row, err := scanRecordRow(c.conn().QueryRow(`SELECT `+recordColumns+`search_text FROM record WHERE kyou_id = ?`, kyouID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("error at select record %s: %w", kyouID, err)
	}
	return &row, nil
}

// snapshotStat は設定画面に出す書き出し1つ。
type snapshotStat struct {
	ID             string
	Path           string
	SourceCount    int
	EntryMtimeUnix int64
	State          string
	Pruned         bool
	Error          string
	Notes          string
	DayCount       int
	ActiveDays     int
	Rank           int
}

// cacheStats は設定画面に出す統計。
type cacheStats struct {
	Snapshots    []snapshotStat
	RecordCount  int
	KCCount      int
	TimeIsCount  int
	DayCount     int
	BuildState   string
	BuildError   string
	BuildDone    int
	BuildTotal   int
	LastScanUnix int64
	Problems     []sourceProblemRow
	// ProblemsLanguage は Problems の文の言語。設定の言語と違えば、設定画面が構築を促して文を作り直させる。
	ProblemsLanguage string
}

// Stats は設定画面に出す統計を返す。構築を待たない（進捗を出すのが仕事なので、構築中こそ返る必要がある）。
func (c *cache) Stats(pluginDir string) cacheStats {
	stats := cacheStats{}
	if err := c.openDB(pluginDir); err != nil {
		stats.BuildError = err.Error()
		return stats
	}
	db := c.conn()
	_ = db.QueryRow(`SELECT COUNT(*), COALESCE(SUM(kind = 'kc'), 0), COALESCE(SUM(kind = 'timeis'), 0), COUNT(DISTINCT date_local) FROM record`).
		Scan(&stats.RecordCount, &stats.KCCount, &stats.TimeIsCount, &stats.DayCount)

	rows, err := db.Query(`SELECT s.snapshot_id, COALESCE((SELECT MIN(path) FROM snapshot_source p WHERE p.snapshot_id = s.snapshot_id), ''),
 (SELECT COUNT(*) FROM snapshot_source p WHERE p.snapshot_id = s.snapshot_id),
 s.entry_mtime_unix, s.state, s.pruned, s.error, s.notes, s.day_count, s.rank,
 (SELECT COUNT(DISTINCT d.date_local) FROM day_value d WHERE d.snapshot_id = s.snapshot_id)
 FROM snapshot s ORDER BY s.rank, s.snapshot_id`)
	if err == nil {
		for rows.Next() {
			var snapshot snapshotStat
			var pruned int
			if rows.Scan(&snapshot.ID, &snapshot.Path, &snapshot.SourceCount, &snapshot.EntryMtimeUnix, &snapshot.State, &pruned,
				&snapshot.Error, &snapshot.Notes, &snapshot.DayCount, &snapshot.Rank, &snapshot.ActiveDays) == nil {
				snapshot.Pruned = pruned != 0
				stats.Snapshots = append(stats.Snapshots, snapshot)
			}
		}
		_ = rows.Close()
	}

	stats.Problems = c.loadSourceProblems()
	stats.ProblemsLanguage = c.meta("source_problems_language")
	stats.BuildState = c.meta("build_state")
	stats.BuildError = c.meta("build_error")
	stats.BuildDone = atoiOrZero(c.meta("build_done_files"))
	stats.BuildTotal = atoiOrZero(c.meta("build_total_files"))
	stats.LastScanUnix, _ = strconv.ParseInt(c.meta("last_scan_unix"), 10, 64)
	return stats
}
