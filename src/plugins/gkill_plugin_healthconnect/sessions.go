package main

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"
	"strings"
)

// 睡眠と運動のセッション。
//
// 同じ睡眠を複数のアプリ（時計のアプリと、それを転記する別のアプリなど）が書くことがある。
// 優先順位の高い順に採っていき、下位のセッションは、その長さの半分以上が採用済みのセッションと
// 重なっていれば捨てる。少しかかっただけの昼寝や、続けて行った別の運動は残す。

// sessionOverlapDropRatio は、これ以上採用済みと重なった下位のセッションを捨てる割合。
const sessionOverlapDropRatio = 0.5

// sleepStage は睡眠段階1つ。
type sleepStage struct {
	Start int64 // ミリ秒
	End   int64 // ミリ秒
	Type  int
}

// session は睡眠か運動のセッション1件。
type session struct {
	RowID        int64
	UUID         string
	Start        int64 // ミリ秒
	End          int64 // ミリ秒
	StartOffset  int32
	EndOffset    int32
	App          int64
	LastModified int64 // ミリ秒
	Title        string
	Notes        string
	ExerciseType int
	Stages       []sleepStage
	Rank         int
}

// readSessions はセッションを読む。exercise が true なら運動、false なら睡眠（段階も読む）。
func readSessions(db *sql.DB, schema hcSchema, exercise bool, defaultOffset int32, notes *[]string, stats *ingestStats) ([]session, error) {
	table := "sleep_session_record_table"
	columns := append(append([]string{}, intervalColumns...), "row_id", "end_zone_offset", "title", "notes")
	typeExpr := "0"
	if exercise {
		table = "exercise_session_record_table"
		columns = append(columns, "exercise_type")
		typeExpr = "COALESCE(exercise_type, 0)"
	}
	if !schema.readable(table, notes, columns...) {
		return nil, nil
	}
	rows, err := db.Query(`SELECT row_id, hex(uuid), start_time, end_time, COALESCE(start_zone_offset, ?),
 COALESCE(end_zone_offset, start_zone_offset, ?), COALESCE(app_info_id, -1), COALESCE(last_modified_time, 0),
 COALESCE(title, ''), COALESCE(notes, ''), `+typeExpr+`
 FROM `+table+` WHERE start_time IS NOT NULL AND end_time IS NOT NULL AND end_time > start_time`, defaultOffset, defaultOffset)
	if err != nil {
		return nil, fmt.Errorf("error at read %s: %w", table, err)
	}
	sessions := []session{}
	byRowID := map[int64]int{}
	for rows.Next() {
		var s session
		var uuid sql.NullString
		if err := rows.Scan(&s.RowID, &uuid, &s.Start, &s.End, &s.StartOffset, &s.EndOffset, &s.App, &s.LastModified,
			&s.Title, &s.Notes, &s.ExerciseType); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("error at scan %s: %w", table, err)
		}
		s.UUID = uuid.String
		stats.observe(s.Start, s.StartOffset, s.LastModified)
		byRowID[s.RowID] = len(sessions)
		sessions = append(sessions, s)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at read %s: %w", table, err)
	}

	if exercise || !schema.readable("sleep_stages_table", notes, "parent_key", "stage_start_time", "stage_end_time", "stage_type") {
		return sessions, nil
	}
	stageRows, err := db.Query(`SELECT parent_key, stage_start_time, stage_end_time, stage_type FROM sleep_stages_table
 WHERE stage_start_time IS NOT NULL AND stage_end_time IS NOT NULL AND stage_type IS NOT NULL`)
	if err != nil {
		return nil, fmt.Errorf("error at read sleep_stages_table: %w", err)
	}
	defer func() { _ = stageRows.Close() }()
	for stageRows.Next() {
		var parent int64
		var stage sleepStage
		if err := stageRows.Scan(&parent, &stage.Start, &stage.End, &stage.Type); err != nil {
			return nil, fmt.Errorf("error at scan sleep_stages_table: %w", err)
		}
		if index, ok := byRowID[parent]; ok && stage.End > stage.Start {
			sessions[index].Stages = append(sessions[index].Stages, stage)
		}
	}
	return sessions, stageRows.Err()
}

// betterSession は x が y より優先されるか。
func betterSession(x, y session) bool {
	if x.Rank != y.Rank {
		return x.Rank < y.Rank
	}
	if x.LastModified != y.LastModified {
		return x.LastModified > y.LastModified
	}
	if x.Start != y.Start {
		return x.Start > y.Start
	}
	if x.End != y.End {
		return x.End > y.End
	}
	return x.UUID > y.UUID
}

// dedupeSessions は重なったセッションを除く。返す順は開始の早い順。
func dedupeSessions(sessions []session, order priorityOrder) []session {
	candidates := make([]session, len(sessions))
	copy(candidates, sessions)
	for i := range candidates {
		candidates[i].Rank = order.looseRank(candidates[i].App)
	}
	slices.SortFunc(candidates, func(a, b session) int {
		switch {
		case betterSession(a, b):
			return -1
		case betterSession(b, a):
			return 1
		}
		return 0
	})
	accepted := []session{}
	for _, candidate := range candidates {
		overlap := coveredLength(candidate.Start, candidate.End, accepted)
		if float64(overlap) >= float64(candidate.End-candidate.Start)*sessionOverlapDropRatio {
			continue
		}
		accepted = append(accepted, candidate)
	}
	slices.SortFunc(accepted, func(a, b session) int {
		if c := cmp.Compare(a.Start, b.Start); c != 0 {
			return c
		}
		return cmp.Compare(a.UUID, b.UUID)
	})
	return accepted
}

// coveredLength は [start, end) のうち、採用済みのセッションのどれかに覆われている長さ。
// 採用済みどうしが重なっていても二重に数えない。
func coveredLength(start, end int64, accepted []session) int64 {
	type span struct{ from, to int64 }
	spans := []span{}
	for _, other := range accepted {
		from, to := max(start, other.Start), min(end, other.End)
		if from < to {
			spans = append(spans, span{from, to})
		}
	}
	slices.SortFunc(spans, func(a, b span) int { return cmp.Compare(a.from, b.from) })
	var covered int64
	var currentFrom, currentTo int64
	open := false
	for _, s := range spans {
		if open && s.from <= currentTo {
			currentTo = max(currentTo, s.to)
			continue
		}
		if open {
			covered += currentTo - currentFrom
		}
		currentFrom, currentTo, open = s.from, s.to, true
	}
	if open {
		covered += currentTo - currentFrom
	}
	return covered
}

// sleepBreakdown は睡眠セッション1件の内訳（ミリ秒）。
type sleepBreakdown struct {
	Asleep int64
	Deep   int64
	Light  int64
	REM    int64
	Awake  int64
	// HasStages は段階の記録があったか。無ければ段階別の値は出さない（0 と区別する）。
	HasStages bool
}

// breakdownOf は睡眠時間と段階別の時間を出す。
//
// 睡眠時間は（終了 − 開始）から覚醒の段階（1・3・7）を引いたもの（ヘルスコネクト自身の集計と同じ）。
// 段階はセッションの範囲で切ってから数える。段階の記録が無いセッションは全体を睡眠時間とする。
func breakdownOf(s session) sleepBreakdown {
	result := sleepBreakdown{HasStages: len(s.Stages) != 0}
	for _, stage := range s.Stages {
		from, to := max(stage.Start, s.Start), min(stage.End, s.End)
		if from >= to {
			continue
		}
		length := to - from
		switch {
		case isAwakeStage(stage.Type):
			result.Awake += length
		case stage.Type == stageDeep:
			result.Deep += length
		case stage.Type == stageLight:
			result.Light += length
		case stage.Type == stageREM:
			result.REM += length
		}
	}
	result.Asleep = max(s.End-s.Start-result.Awake, 0)
	return result
}

// sessionSearchText は語で検索するときの対象に足す、セッションの自由入力。
func sessionSearchText(s session) string {
	return strings.TrimSpace(strings.Join([]string{s.Title, s.Notes}, " "))
}

// splitMinutesByDay は [start, end) を開始時のオフセットで見た現地の0時で切り、日ごとの分を返す。
func splitMinutesByDay(start, end int64, offsetSec int32) map[int64]float64 {
	result := map[int64]float64{}
	offset := int64(offsetSec) * 1000
	for from := start; from < end; {
		day := floorDiv(from+offset, dayMillis)
		to := min(end, (day+1)*dayMillis-offset)
		result[day] += float64(to-from) / 60000
		from = to
	}
	return result
}
