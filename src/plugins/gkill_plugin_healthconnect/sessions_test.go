package main

import "testing"

// 睡眠時間は覚醒の段階（1・3・7）を除き、段階別の時間と一緒に目覚めた日へ振る。
func TestIngestSleepBreakdownOnWakeDay(t *testing.T) {
	f := newHCFixture(t)
	f.priority(categorySleep, "2")
	lm := millisAt(t, "2024-01-02 00:00")
	session := f.interval("sleep_session_record_table", "", "z1", "2024-01-01 23:00", "2024-01-02 07:00", offsetJST, nil, appWatch, lm)
	for _, stage := range []struct {
		from, to  string
		stageType int
	}{
		{"2024-01-01 23:00", "2024-01-02 01:00", stageLight},
		{"2024-01-02 01:00", "2024-01-02 02:00", stageDeep},
		{"2024-01-02 02:00", "2024-01-02 02:30", stageAwake},
		{"2024-01-02 02:30", "2024-01-02 04:00", stageREM},
		{"2024-01-02 04:00", "2024-01-02 06:30", stageSleeping},
		{"2024-01-02 06:30", "2024-01-02 07:00", stageAwakeInBed},
	} {
		f.exec(`INSERT INTO sleep_stages_table(parent_key, stage_start_time, stage_end_time, stage_type) VALUES(?, ?, ?, ?)`,
			session, localMillis(t, stage.from, offsetJST), localMillis(t, stage.to, offsetJST), stage.stageType)
	}
	result := ingestFixture(t, f)
	days := daysOf(result)
	for key, want := range map[string]float64{
		seriesSleepMinutes: 420, // 8時間 − 覚醒 60分
		seriesSleepLight:   120,
		seriesSleepDeep:    60,
		seriesSleepREM:     90,
		seriesSleepAwake:   60,
	} {
		if got := days[key+"|2024-01-02"]; !near(got, want) {
			t.Errorf("%s = %v, want %v", key, got, want)
		}
		if _, ok := days[key+"|2024-01-01"]; ok {
			t.Errorf("%s が寝た日に振られている", key)
		}
	}
	if len(result.Items) != 1 || result.Items[0].Kind != itemSleep || dateOfDay(result.Items[0].Day) != "2024-01-02" ||
		result.Items[0].Title != "睡眠(ヘルスコネクト)" {
		t.Errorf("睡眠の TimeIs = %+v", result.Items)
	}
}

// 段階の記録が無い睡眠は全体を睡眠時間とし、段階別の値は出さない（0 と区別する）。
func TestIngestSleepWithoutStages(t *testing.T) {
	f := newHCFixture(t)
	f.interval("sleep_session_record_table", "", "z1", "2024-01-01 13:00", "2024-01-01 13:30", offsetJST, nil, appPhone, 1)
	days := daysOf(ingestFixture(t, f))
	if got := days[seriesSleepMinutes+"|2024-01-01"]; !near(got, 30) {
		t.Errorf("睡眠時間 = %v, want 30", got)
	}
	if _, ok := days[seriesSleepDeep+"|2024-01-01"]; ok {
		t.Error("段階が無いのに深い睡眠が出ている")
	}
}

// 下位のセッションは、その長さの半分以上が採用済みと重なれば捨て、半分未満なら残す。
func TestDedupeSessionsByOverlapRatio(t *testing.T) {
	order := newPriorityOrder([]int64{appWatch, appPhone})
	minute := int64(60000)
	sessions := []session{
		{UUID: "w", App: appWatch, Start: 0, End: 480 * minute},             // 採用
		{UUID: "p1", App: appPhone, Start: 10 * minute, End: 470 * minute},  // 全部重なる → 捨てる
		{UUID: "p2", App: appPhone, Start: 460 * minute, End: 520 * minute}, // 20/60 だけ重なる → 残す
		{UUID: "f", App: appFit, Start: 400 * minute, End: 500 * minute},    // 表に無い（最下位）。80/100 重なる → 捨てる
	}
	got := dedupeSessions(sessions, order)
	if len(got) != 2 || got[0].UUID != "w" || got[1].UUID != "p2" {
		t.Errorf("got %+v, want w と p2", got)
	}
}

// 運動は種類の名前を TimeIs の名前にし（53 = ウォーキング）、運動時間は0時で分けて日に振る。
// 自由入力のタイトルとメモは、語で検索するときの対象に入る。
func TestIngestExerciseTitleAndMinutes(t *testing.T) {
	f := newHCFixture(t)
	id := f.interval("exercise_session_record_table", "", "x1", "2024-01-01 23:30", "2024-01-02 00:30", offsetJST, nil, appWatch, 1)
	f.exec(`UPDATE exercise_session_record_table SET exercise_type = 53, title = '朝の散歩', notes = 'MemoText' WHERE row_id = ?`, id)
	unknown := f.interval("exercise_session_record_table", "", "x2", "2024-01-03 10:00", "2024-01-03 10:30", offsetJST, nil, appWatch, 1)
	f.exec(`UPDATE exercise_session_record_table SET exercise_type = 999 WHERE row_id = ?`, unknown)
	result := ingestFixture(t, f)
	days := daysOf(result)
	if !near(days[seriesExerciseMinutes+"|2024-01-01"], 30) || !near(days[seriesExerciseMinutes+"|2024-01-02"], 30) {
		t.Errorf("運動時間 = %v", days)
	}
	if len(result.Items) != 2 {
		t.Fatalf("運動の TimeIs = %+v", result.Items)
	}
	walk := result.Items[0]
	if walk.Title != "ウォーキング(ヘルスコネクト)" || dateOfDay(walk.Day) != "2024-01-01" {
		t.Errorf("ウォーキング = %+v", walk)
	}
	if walk.SearchExtra != "運動 ウォーキング 朝の散歩 MemoText WatchApp" {
		t.Errorf("検索の対象 = %q", walk.SearchExtra)
	}
	if result.Items[1].Title != "運動(種類999)(ヘルスコネクト)" {
		t.Errorf("知らない種類 = %q", result.Items[1].Title)
	}
}
