package main

import (
	"strings"
	"testing"
)

// 表が無いバージョンの書き出しは、その表を0件として読む（注記も出さない）。
// 列が欠けた表はその系列だけ飛ばして注記に残し、ほかの系列は読む。
func TestIngestToleratesMissingTablesAndColumns(t *testing.T) {
	f := newHCFixture(t, "health_data_category_priority_table", "distance_record_table", "sleep_stages_table")
	f.exec(`ALTER TABLE floors_climbed_record_table DROP COLUMN floors`)
	f.interval("steps_record_table", "count", "s1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 10000, appPhone, 1)
	f.interval("floors_climbed_record_table", "", "f1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, nil, appPhone, 1)
	f.interval("sleep_session_record_table", "", "z1", "2024-01-01 23:00", "2024-01-02 07:00", offsetJST, nil, appWatch, 1)

	result := ingestFixture(t, f)
	days := daysOf(result)
	if days[seriesSteps+"|2024-01-01"] != 10000 {
		t.Errorf("歩数 = %v（優先順位の表が無ければ全アプリを使う）", days)
	}
	if !near(days[seriesSleepMinutes+"|2024-01-02"], 480) {
		t.Errorf("睡眠時間 = %v（段階の表が無ければ全体を睡眠時間とする）", days[seriesSleepMinutes+"|2024-01-02"])
	}
	if len(result.Notes) != 1 || !strings.Contains(result.Notes[0], "floors_climbed_record_table.floors") {
		t.Errorf("注記 = %v, want 階数の列だけ", result.Notes)
	}
}
