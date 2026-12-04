package main

import (
	"math"
	"testing"
)

// rec は区間の記録を作る。時刻は UTC のミリ秒の起点 base からの分。
func rec(app int64, startMinute, endMinute int64, value float64, offsetSec int32, lastModified int64, uuid string) intervalRecord {
	const base = int64(1704067200000) // 2024-01-01 00:00:00 UTC（合成値）
	return intervalRecord{
		Start: base + startMinute*60000, End: base + endMinute*60000, Offset: offsetSec,
		Value: value, App: app, LastModified: lastModified, UUID: uuid,
	}
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

// 3つのアプリが同じ時間帯に書いた歩数は、区間ごとに優先順位の高い1つだけを採って按分する。
// 優先順位の表に無いアプリの値は数えない（ヘルスコネクトと同じ）。
func TestFoldByPriorityTakesOneAppPerInterval(t *testing.T) {
	order := newPriorityOrder([]int64{appPhone, appWatch})
	records := []intervalRecord{
		rec(appPhone, 60, 120, 1000, 0, 1, "a"), // 01:00-02:00 最優先
		rec(appWatch, 60, 180, 3000, 0, 1, "b"), // 01:00-03:00 2番目。02:00-03:00 だけ採られ 1500
		rec(appFit, 60, 240, 9000, 0, 9, "c"),   // 表に無い。03:00-04:00 も数えない
	}
	got := foldByPriority(records, order)
	day := dayKey{Day: 19723} // 2024-01-01
	if len(got) != 1 || !near(got[day].Value, 2500) {
		t.Fatalf("got %+v, want 2500 on 2024-01-01", got[day])
	}
	if got[day].Records != 2 || len(got[day].Apps) != 2 {
		t.Errorf("寄与 = %d 件 / %d アプリ, want 2 / 2", got[day].Records, len(got[day].Apps))
	}
}

// カテゴリの優先順位の行が無いときは全アプリを同じ順位で扱い、新しく書かれた方を採る。
func TestFoldByPriorityWithoutPriorityRowUsesAllAppsAndNewest(t *testing.T) {
	order := newPriorityOrder(nil)
	records := []intervalRecord{
		rec(appPhone, 0, 60, 600, 0, 100, "a"),
		rec(appFit, 0, 60, 900, 0, 200, "b"), // 新しい
		rec(appFit, 60, 120, 300, 0, 50, "c"),
	}
	got := foldByPriority(records, order)
	if v := got[dayKey{Day: 19723}].Value; !near(v, 1200) {
		t.Errorf("got %v, want 900 + 300", v)
	}
}

// 0時をまたぐ記録は、その記録のオフセットで見た現地の0時で切って按分する（+09:00 と -05:00）。
func TestFoldByPrioritySplitsAtLocalMidnight(t *testing.T) {
	order := newPriorityOrder([]int64{appPhone})
	// +09:00 の 23:00-01:00 = UTC 14:00-16:00
	jst := foldByPriority([]intervalRecord{rec(appPhone, 14*60, 16*60, 1200, offsetJST, 1, "a")}, order)
	if !near(jst[dayKey{Day: 19723}].Value, 600) || !near(jst[dayKey{Day: 19724}].Value, 600) {
		t.Errorf("+09:00: %v / %v, want 600 / 600", jst[dayKey{Day: 19723}], jst[dayKey{Day: 19724}])
	}
	// -05:00 の 23:30-00:30 = UTC 04:30-05:30（翌日）。UTC 2024-01-02 なので現地 2024-01-01 23:30
	est := foldByPriority([]intervalRecord{rec(appPhone, 24*60+4*60+30, 24*60+5*60+30, 100, offsetEST, 1, "a")}, order)
	if !near(est[dayKey{Day: 19723}].Value, 50) || !near(est[dayKey{Day: 19724}].Value, 50) {
		t.Errorf("-05:00: %v / %v, want 50 / 50", est[dayKey{Day: 19723}], est[dayKey{Day: 19724}])
	}
}

// 長さ0の記録は、その時点で開いている上位の記録に負けていれば数えず、開いている記録が無ければそのまま数える。
func TestFoldByPriorityZeroLengthRecords(t *testing.T) {
	order := newPriorityOrder([]int64{appPhone, appWatch})
	records := []intervalRecord{
		rec(appPhone, 0, 60, 600, 0, 1, "a"),
		rec(appWatch, 30, 30, 50, 0, 1, "b"),   // 上位の a が開いている → 数えない
		rec(appWatch, 120, 120, 70, 0, 1, "c"), // 開いている記録が無い → 数える
		rec(appPhone, 60, 60, 5, 0, 1, "d"),    // a の終わりちょうど（a はもう閉じている）→ 数える
	}
	got := foldByPriority(records, order)
	if v := got[dayKey{Day: 19723}].Value; !near(v, 675) {
		t.Errorf("got %v, want 600 + 70 + 5", v)
	}
}

// 活動の強さは種類（Bucket）ごとに分を足す。優先順位は種類をまたいで1つだけ採る。
func TestFoldByPriorityIntensityBuckets(t *testing.T) {
	order := newPriorityOrder([]int64{appWatch, appPhone})
	moderate := rec(appWatch, 0, 30, 30, 0, 1, "a")
	moderate.Bucket = intensityModerate
	vigorous := rec(appWatch, 30, 40, 10, 0, 1, "b")
	vigorous.Bucket = intensityVigorous
	shadow := rec(appPhone, 0, 40, 40, 0, 1, "c") // 下位。全部隠れる
	shadow.Bucket = intensityVigorous
	got := foldByPriority([]intervalRecord{moderate, vigorous, shadow}, order)
	if v := got[dayKey{Bucket: intensityModerate, Day: 19723}].Value; !near(v, 30) {
		t.Errorf("moderate = %v, want 30", v)
	}
	if v := got[dayKey{Bucket: intensityVigorous, Day: 19723}].Value; !near(v, 10) {
		t.Errorf("vigorous = %v, want 10", v)
	}
}

// 書き出しの DB から読むと、歩数・距離・カロリーが表示の単位（km・kcal）になって日別の記録になる。
func TestIngestPrioritySeriesUnits(t *testing.T) {
	f := newHCFixture(t)
	f.priority(categoryActivity, "1,2")
	lm := millisAt(t, "2024-01-02 00:00")
	f.interval("steps_record_table", "count", "s1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 6000, appPhone, lm)
	f.interval("steps_record_table", "count", "s2", "2024-01-01 10:00", "2024-01-01 12:00", offsetJST, 8000, appWatch, lm)
	f.interval("distance_record_table", "distance", "d1", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 4250.0, appPhone, lm)
	f.interval("total_calories_burned_record_table", "energy", "e1", "2024-01-01 00:00", "2024-01-02 00:00", offsetJST, 2000000.0, appWatch, lm)

	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	records := recordsOf(t, c, pluginDir)
	if got := dailyValue(records, seriesSteps, "2024-01-01"); got != "10000" {
		t.Errorf("歩数 = %q, want 10000（6000 + 8000 の後半 4000）", got)
	}
	if got := dailyValue(records, seriesDistance, "2024-01-01"); got != "4.25" {
		t.Errorf("距離 = %q, want 4.25", got)
	}
	if got := dailyValue(records, seriesTotalCalories, "2024-01-01"); got != "2000" {
		t.Errorf("総消費カロリー = %q, want 2000", got)
	}
	steps := records[dailyKyouIDOf(seriesSteps, "2024-01-01")]
	if steps.Title != "歩数(ヘルスコネクト)" || steps.Devices != "PhoneApp\nWatchApp" {
		t.Errorf("歩数の行 = %+v", steps)
	}
}
