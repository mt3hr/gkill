package main

import (
	"testing"
	"time"
)

// KyouID は名前空間と種から決まる固定値。変わると利用者が付けたタグやテキストが全部外れるので、値を固定して見張る。
// （下の値はこのテストの入力から計算したもの。実データ由来ではない）
func TestKyouIDsAreStable(t *testing.T) {
	for name, tc := range map[string]struct{ got, want string }{
		"日別":    {dailyKyouIDOf(seriesSteps, "2024-01-01"), "89e5f15e-3f25-5148-98f0-92423649daab"},
		"測定":    {measureKyouIDOf(measureSystolic, hexOf("p1")), "065288fa-e432-56f5-afa1-f75ac7e8f045"},
		"セッション": {sessionKyouIDOf(itemSleep, hexOf("z1")), "cc15f812-5e5e-5881-8604-e50f393370df"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s: %s, want %s", name, tc.got, tc.want)
		}
	}
	if sessionKyouIDOf(itemSleep, "X") == sessionKyouIDOf(itemExercise, "X") {
		t.Error("睡眠と運動で同じ ID になる")
	}
}

// TimeIs の終了の Kyou は、ID・版・型別データ・タグが開始と同じで、data_type と関連時刻だけが違う。
func TestEndKyouSharesIDAndVersionWithStart(t *testing.T) {
	row := recordRow{
		KyouID: "id-1", Kind: recordKindTimeIs, Title: sleepTimeIsTitle,
		StartUnix: 1704114000, EndUnix: 1704142800, RelatedUnix: 1704114000, UpdateUnix: 1704146400,
		Devices: "WatchApp",
	}
	start := kyouOf(row)
	end := endKyouOf(row)
	if start.DataType != dataTypeTimeIs || end.DataType != dataTypeTimeIsEnd {
		t.Errorf("data_type = %s / %s", start.DataType, end.DataType)
	}
	if end.ID != start.ID || !end.UpdateTime.Equal(start.UpdateTime) || end.Typed.TimeIs.Title != start.Typed.TimeIs.Title {
		t.Errorf("終了の Kyou が開始と違う: %+v / %+v", start, end)
	}
	if !end.RelatedTime.Equal(time.Unix(row.EndUnix, 0)) || !start.RelatedTime.Equal(time.Unix(row.StartUnix, 0)) {
		t.Errorf("関連時刻 = %v / %v", start.RelatedTime, end.RelatedTime)
	}
	if start.Typed.TimeIs.EndTime == nil || !start.Typed.TimeIs.EndTime.Equal(time.Unix(row.EndUnix, 0)) {
		t.Error("終了時刻が埋まっていない（画面の「終了」ボタンで native の版が書かれてしまう）")
	}
	if len(end.Tags) != 2 || end.Tags[0] != tagHealthConnect || end.Tags[1] != "睡眠" {
		t.Errorf("タグ = %v", end.Tags)
	}
}

// タグは「HealthConnect」と、記録の名前から「(ヘルスコネクト)」を外したもの。名前（Title）には接尾辞を残す
// （推移グラフで Fitbit と混ざらないため）。タグは他のプラグインと同じ名前になってよい。
func TestTagsDropTitleSuffix(t *testing.T) {
	for _, tc := range []struct {
		row     recordRow
		wantTag string
	}{
		{recordRow{KyouID: "id-1", Kind: recordKindKC, Title: seriesByKey[seriesSteps].Title, NumValue: "10000"}, "歩数"},
		{recordRow{KyouID: "id-2", Kind: recordKindKC, Title: measureWeight.Title, NumValue: "60"}, "体重[kg]"},
		{recordRow{KyouID: "id-3", Kind: recordKindTimeIs, Title: exerciseTimeIsTitle(53), StartUnix: 1704114000, EndUnix: 1704117600}, "ウォーキング"},
	} {
		kyou := kyouOf(tc.row)
		if len(kyou.Tags) != 2 || kyou.Tags[0] != tagHealthConnect || kyou.Tags[1] != tc.wantTag {
			t.Errorf("%s: タグ = %v, want [%s %s]", tc.row.Title, kyou.Tags, tagHealthConnect, tc.wantTag)
		}
		var title string
		if kyou.Typed.KC != nil {
			title = kyou.Typed.KC.Title
		} else {
			title = kyou.Typed.TimeIs.Title
		}
		if title != tc.row.Title {
			t.Errorf("名前が変わった: %q, want %q", title, tc.row.Title)
		}
	}
}

// 日別の記録の時刻は、その日の記録で最も多いオフセットで見た現地の正午。
func TestDailyRecordAtNoonOfMostFrequentOffset(t *testing.T) {
	f := newHCFixture(t)
	// 2024-01-01 は +09:00 の記録が2件、-05:00 の記録が1件。正午は +09:00 で決める
	f.interval("steps_record_table", "count", "a", "2024-01-01 08:00", "2024-01-01 09:00", offsetJST, 100, appPhone, 1)
	f.interval("steps_record_table", "count", "b", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 100, appPhone, 1)
	f.interval("steps_record_table", "count", "c", "2024-01-01 20:00", "2024-01-01 21:00", offsetEST, 100, appPhone, 1)
	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	row, ok := recordsOf(t, c, pluginDir)[dailyKyouIDOf(seriesSteps, "2024-01-01")]
	if !ok {
		t.Fatal("2024-01-01 の歩数が無い")
	}
	if want := localMillis(t, "2024-01-01 12:00", offsetJST) / 1000; row.RelatedUnix != want {
		t.Errorf("関連時刻 = %d, want %d（+09:00 の正午）", row.RelatedUnix, want)
	}
	if row.NumValue != "300" {
		t.Errorf("歩数 = %s, want 300", row.NumValue)
	}
}
