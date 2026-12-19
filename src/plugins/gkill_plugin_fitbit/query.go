package main

import (
	"database/sql"
	"fmt"
	"strconv"
	"strings"
)

// dailyMetricColumns は daily_metric から読む列。Scan の順序と一致させること。
//
// title / unit / search_text の列は読まない。表示名・単位・検索対象のテキストは言語に依るので、
// 読み出し時に metric_key から訳して作る（localize）。
const dailyMetricColumns = `kyou_id, metric_key, date_local, num_value,
 sample_count, min_value, max_value, devices, source_paths, hour_sums, hour_counts,
 related_unix, update_unix`

// QueryDailyMetrics は期間に含まれる集計結果を返す。
//
// 期間の絞り込みはSQLに付ける。ここをGoでやると、
// 期間指定なしの検索で全件（数万件）を毎回メモリに載せることになる。
//
// ids は gkill の FindQuery.IDs（ADR-0318）。nil は指定なし、[] は0件。
func (c *cache) QueryDailyMetrics(pluginDir string, config pluginConfig, startUnix *int64, endUnix *int64, limit int, ids []string) ([]dailyMetric, error) {
	if ids != nil && len(ids) == 0 {
		return []dailyMetric{}, nil
	}
	// 構築を待たない。取り込めたぶんだけを返す
	// （待つと初回構築のあいだ検索が全部待たされ、プロセスが強制終了される）。
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}

	query := `SELECT ` + dailyMetricColumns + ` FROM daily_metric`
	conditions := []string{}
	args := []any{}
	if startUnix != nil {
		conditions = append(conditions, "related_unix >= ?")
		args = append(args, *startUnix)
	}
	if endUnix != nil {
		conditions = append(conditions, "related_unix <= ?")
		args = append(args, *endUnix)
	}
	if enabled := config.enabledMetrics(); len(enabled) != 0 {
		placeholders := make([]string, 0, len(enabled))
		for key := range enabled {
			placeholders = append(placeholders, "?")
			args = append(args, key)
		}
		conditions = append(conditions, "metric_key IN ("+strings.Join(placeholders, ",")+")")
	}
	if ids != nil {
		conditions = append(conditions, "kyou_id IN ("+inPlaceholders(len(ids))+")")
		for _, id := range ids {
			args = append(args, id)
		}
	}
	if len(conditions) != 0 {
		query += " WHERE " + strings.Join(conditions, " AND ")
	}
	query += " ORDER BY related_unix DESC"
	if limit > 0 {
		query += " LIMIT ?"
		args = append(args, limit)
	}

	rows, err := c.db.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("error at query daily metrics: %w", err)
	}
	defer func() { _ = rows.Close() }()

	metrics := []dailyMetric{}
	for rows.Next() {
		metric, err := scanDailyMetric(rows)
		if err != nil {
			return nil, err
		}
		metrics = append(metrics, metric.localize(config.Language))
	}
	return metrics, rows.Err()
}

// QueryDailyMetric は1件を返す。無ければ (nil, nil)。表示名などは lang で訳す。
func (c *cache) QueryDailyMetric(pluginDir string, lang string, kyouID string) (*dailyMetric, error) {
	// 構築を待たない（QueryDailyMetrics と同じ理由）
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}

	rows, err := c.db.Query(`SELECT `+dailyMetricColumns+` FROM daily_metric WHERE kyou_id = ?`, kyouID)
	if err != nil {
		return nil, fmt.Errorf("error at query daily metric: %w", err)
	}
	defer func() { _ = rows.Close() }()

	if !rows.Next() {
		return nil, rows.Err()
	}
	metric, err := scanDailyMetric(rows)
	if err != nil {
		return nil, err
	}
	metric = metric.localize(lang)
	return &metric, nil
}

func scanDailyMetric(rows *sql.Rows) (dailyMetric, error) {
	var metric dailyMetric
	err := rows.Scan(
		&metric.KyouID, &metric.MetricKey, &metric.DateLocal,
		&metric.NumValue, &metric.SampleCount,
		&metric.MinValue, &metric.MaxValue, &metric.Devices, &metric.SourcePaths,
		&metric.HourSums, &metric.HourCounts,
		&metric.RelatedUnix, &metric.UpdateUnix)
	if err != nil {
		return dailyMetric{}, fmt.Errorf("error at scan daily metric: %w", err)
	}
	return metric, nil
}

// localize は表示名・単位・タグ・検索対象のテキストを lang で埋める。
//
// 検索対象のテキストは「表示名 キー 単位 数値 デバイス 日付 rep名」を空白でつないだもの
// （多言語対応の前にキャッシュへ埋め込んでいたものと同じ並び）。表示名と単位はその言語のものなので、
// 日本語では今までどおり日本語の名前で、英語なら英語の名前で当たる。キーは言語に依らず当たる。
func (m dailyMetric) localize(lang string) dailyMetric {
	def, known := metricByKey[m.MetricKey]
	if known {
		m.Title = def.title(lang)
		m.Unit = def.unit(lang)
		m.Tag = def.tag()
	} else {
		// レジストリから消えた指標（次の再集計で消える）。キーをそのまま名前にする
		m.Title, m.Unit, m.Tag = m.MetricKey, "", m.MetricKey
	}
	// devices は改行区切りで持っている。埋め込んでいたときは空白でつないでいた
	devices := strings.ReplaceAll(m.Devices, "\n", " ")
	m.SearchText = strings.Join([]string{
		m.Title, m.MetricKey, m.Unit, m.NumValue, devices, m.DateLocal, repName,
	}, " ")
	return m
}

// Stats は設定画面に出す統計を返す。
func (c *cache) Stats(pluginDir string, config pluginConfig) cacheStats {
	// 構築を待たない。進捗を出すのが仕事なので、むしろ構築中こそ返る必要がある

	stats := cacheStats{Timezone: config.Timezone}
	if err := c.openDB(pluginDir); err != nil {
		stats.BuildError = err.Error()
		return stats
	}

	_ = c.db.QueryRow(`SELECT COUNT(*) FROM file_cache`).Scan(&stats.ScannedFileCount)
	_ = c.db.QueryRow(`SELECT COUNT(DISTINCT date_local) FROM daily_metric`).Scan(&stats.DayCount)
	_ = c.db.QueryRow(`SELECT COUNT(DISTINCT metric_key) FROM daily_metric`).Scan(&stats.MetricCount)
	_ = c.db.QueryRow(`SELECT COUNT(*) FROM daily_metric`).Scan(&stats.KyouCount)

	stats.TargetFileCount, _ = strconv.Atoi(c.meta("target_file_count"))
	stats.Exports = c.loadExports()
	stats.Problems = c.loadSourceProblems()

	stats.BuildState = c.meta("build_state")
	stats.BuildError = c.meta("build_error")
	stats.BuildDoneFiles, _ = strconv.Atoi(c.meta("build_done_files"))
	stats.BuildTotalFiles, _ = strconv.Atoi(c.meta("build_total_files"))
	stats.LastScanUnix, _ = strconv.ParseInt(c.meta("last_scan_unix"), 10, 64)
	return stats
}

// inPlaceholders は SQL の IN 句の "?, ?, ?" を n 個ぶん作る。
func inPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?, ", n), ", ")
}
