package main

import (
	"database/sql"
	"fmt"
	"math"
)

// 生体の値（心拍・安静時心拍・心拍変動・皮膚温）の日別集計。
//
// これらは累積値ではないので優先順位でまとめない。全アプリの測定値から日平均・最小・最大を出す
// （同じ時刻の値を2つのアプリが書いていても、平均・最小・最大はほとんど動かない）。

// statAccumulator は1日ぶんの平均・最小・最大。
type statAccumulator struct {
	Sum          float64
	Count        int
	Min          float64
	Max          float64
	Apps         map[int64]struct{}
	LastModified int64 // ミリ秒
}

func (a *statAccumulator) add(value float64, app int64, lastModified int64) {
	if a.Count == 0 {
		a.Min, a.Max = value, value
	} else {
		a.Min = math.Min(a.Min, value)
		a.Max = math.Max(a.Max, value)
	}
	a.Sum += value
	a.Count++
	if a.Apps == nil {
		a.Apps = map[int64]struct{}{}
	}
	a.Apps[app] = struct{}{}
	a.LastModified = max(a.LastModified, lastModified)
}

func (a *statAccumulator) mean() float64 {
	if a.Count == 0 {
		return 0
	}
	return a.Sum / float64(a.Count)
}

// dayStats は 現地の日 → 集計。
type dayStats map[int64]*statAccumulator

func (d dayStats) add(day int64, value float64, app int64, lastModified int64) {
	accumulator, ok := d[day]
	if !ok {
		accumulator = &statAccumulator{}
		d[day] = accumulator
	}
	accumulator.add(value, app, lastModified)
}

// readHeartRateDays は心拍の系列（1つの記録に多数の測定値）を先頭から順に少しずつ読んで日別に集計する。
//
// 測定値は数百万件になりうるので、メモリに並べずに1行ずつ足す。
// 測定値の日は、親の記録の開始時のオフセットで決める（測定値自身はオフセットを持たない）。
func readHeartRateDays(db *sql.DB, schema hcSchema, defaultOffset int32, notes *[]string, stats *ingestStats) (dayStats, error) {
	days := dayStats{}
	if !schema.readable("heart_rate_record_table", notes, "row_id", "start_time", "start_zone_offset", "app_info_id", "last_modified_time") ||
		!schema.readable("heart_rate_record_series_table", notes, "parent_key", "epoch_millis", "beats_per_minute") {
		return days, nil
	}
	rows, err := db.Query(`SELECT COALESCE(r.start_zone_offset, ?), s.epoch_millis, s.beats_per_minute,
 COALESCE(r.app_info_id, -1), COALESCE(r.last_modified_time, 0)
 FROM heart_rate_record_series_table s JOIN heart_rate_record_table r ON r.row_id = s.parent_key
 WHERE s.epoch_millis IS NOT NULL AND s.beats_per_minute IS NOT NULL`, defaultOffset)
	if err != nil {
		return nil, fmt.Errorf("error at read heart rate series: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var offset int32
		var millis, app, lastModified int64
		var bpm float64
		if err := rows.Scan(&offset, &millis, &bpm, &app, &lastModified); err != nil {
			return nil, fmt.Errorf("error at scan heart rate series: %w", err)
		}
		if bpm <= 0 {
			continue
		}
		stats.observeModified(lastModified)
		days.add(epochDayOf(millis, offset), bpm, app, lastModified)
	}
	return days, rows.Err()
}

// instantDays は時点の記録を日別に集計する（安静時心拍・心拍変動）。
func instantDays(records []instantRecord) dayStats {
	days := dayStats{}
	for _, record := range records {
		days.add(epochDayOf(record.Time, record.Offset), record.Value, record.App, record.LastModified)
	}
	return days
}

// readSkinTemperatureDays は皮膚温の変化を日別に集計する。
//
// 記録1件（多くは一晩）に変化量の系列が付いている。記録ごとに系列の平均を取り、
// 測定の終わった日（終了時刻の現地の日）に振る。日に複数あれば、その平均。
func readSkinTemperatureDays(db *sql.DB, schema hcSchema, defaultOffset int32, notes *[]string, stats *ingestStats) (dayStats, error) {
	days := dayStats{}
	if !schema.readable("skin_temperature_record_table", notes, "row_id", "start_time", "end_time", "start_zone_offset", "end_zone_offset", "app_info_id", "last_modified_time") ||
		!schema.readable("skin_temperature_delta_table", notes, "parent_key", "delta") {
		return days, nil
	}
	rows, err := db.Query(`SELECT r.end_time, COALESCE(r.end_zone_offset, r.start_zone_offset, ?),
 COALESCE(r.app_info_id, -1), COALESCE(r.last_modified_time, 0), AVG(d.delta)
 FROM skin_temperature_record_table r JOIN skin_temperature_delta_table d ON d.parent_key = r.row_id
 WHERE r.end_time IS NOT NULL AND d.delta IS NOT NULL
 GROUP BY r.row_id`, defaultOffset)
	if err != nil {
		return nil, fmt.Errorf("error at read skin temperature: %w", err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var endMillis, app, lastModified int64
		var offset int32
		var delta float64
		if err := rows.Scan(&endMillis, &offset, &app, &lastModified, &delta); err != nil {
			return nil, fmt.Errorf("error at scan skin temperature: %w", err)
		}
		stats.observe(endMillis, offset, lastModified)
		days.add(epochDayOf(endMillis, offset), delta, app, lastModified)
	}
	return days, rows.Err()
}

// ingestStats は書き出し1つを読みながら集める付随の情報。
type ingestStats struct {
	// newestModified は last_modified_time の最大（ミリ秒）。書き出しの新旧を決める2番目の基準。
	newestModified int64
	// offsets は 現地の日 → オフセット → 記録数。日別の記録の時刻（その日の現地の正午）に使う。
	offsets map[int64]map[int32]int
}

func newIngestStats() *ingestStats {
	return &ingestStats{offsets: map[int64]map[int32]int{}}
}

// observe は記録1件の時刻・オフセット・更新時刻を数える。
func (s *ingestStats) observe(millis int64, offset int32, lastModified int64) {
	s.observeModified(lastModified)
	day := epochDayOf(millis, offset)
	counts, ok := s.offsets[day]
	if !ok {
		counts = map[int32]int{}
		s.offsets[day] = counts
	}
	counts[offset]++
}

// observeModified は更新時刻だけを数える（オフセットを数えるほどでもない大量の測定値）。
func (s *ingestStats) observeModified(lastModified int64) {
	s.newestModified = max(s.newestModified, lastModified)
}

// dayOffsets は日ごとに最も多いオフセット。同数なら値の小さい方（同じ入力なら必ず同じ結果にする）。
func (s *ingestStats) dayOffsets() map[int64]int32 {
	result := make(map[int64]int32, len(s.offsets))
	for day, counts := range s.offsets {
		bestOffset, bestCount := int32(0), -1
		for offset, count := range counts {
			if count > bestCount || (count == bestCount && offset < bestOffset) {
				bestOffset, bestCount = offset, count
			}
		}
		result[day] = bestOffset
	}
	return result
}
