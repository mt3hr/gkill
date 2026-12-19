package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// KyouID は名前空間と種から決まる固定値。変わると利用者が付けたタグやテキストとの関連付けが全部失われるので、値を固定して確かめる。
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

// TimeIs の終了の Kyou は、ID・バージョン・型別データ・タグが開始と同じで、data_type と関連時刻だけが違う。
func TestEndKyouSharesIDAndVersionWithStart(t *testing.T) {
	row := recordRow{
		KyouID: "id-1", Kind: recordKindTimeIs, Title: sleepTimeIsTitle,
		StartUnix: 1704114000, EndUnix: 1704142800, RelatedUnix: 1704114000, UpdateUnix: 1704146400,
		Devices: "WatchApp",
	}
	start := kyouOf("ja", row)
	end := endKyouOf("ja", row)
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
		t.Error("終了時刻が埋まっていない（画面の「終了」ボタンで native の記録の新しいバージョンが書かれてしまう）")
	}
	if len(end.Tags) != 2 || end.Tags[0] != tagHealthConnect || end.Tags[1] != "睡眠" {
		t.Errorf("タグ = %v", end.Tags)
	}
}

// タグは「HealthConnect」と指標のタグ。指標のタグは Fitbit プラグインと同じ書き方（単位なし・日計は「(日計)」・
// 日平均は「(日平均)」・測定値はかっこなし）で、Fitbit に同じ指標があればその名前そのもの。時間帯は名前から
// 「(ヘルスコネクト)」を外したもの。名前（Title）にはサフィックスを残す（推移グラフで Fitbit と混ざらないため）。
func TestTagsFollowFitbit(t *testing.T) {
	for _, tc := range []struct {
		row     recordRow
		wantTag string
	}{
		{recordRow{KyouID: "id-1", Kind: recordKindKC, Title: seriesByKey[seriesSteps].Title, NumValue: "10000"}, "歩数(日計)"},
		{recordRow{KyouID: "id-2", Kind: recordKindKC, Title: measureWeight.Title, NumValue: "60"}, "体重"},
		{recordRow{KyouID: "id-3", Kind: recordKindKC, Title: seriesByKey[seriesHRV].Title, NumValue: "40"}, "心拍変動(HRV)"},
		{recordRow{KyouID: "id-4", Kind: recordKindKC, Title: seriesByKey[seriesSleepMinutes].Title, NumValue: "420"}, "睡眠時間(日計)"},
		{recordRow{KyouID: "id-5", Kind: recordKindKC, Title: seriesByKey[seriesSkinTemperature].Title, NumValue: "0.5"}, "皮膚温の変化(日平均)"},
		{recordRow{KyouID: "id-6", Kind: recordKindKC, Title: measureBodyFat.Title, NumValue: "20"}, "体脂肪率"},
		{recordRow{KyouID: "id-7", Kind: recordKindKC, Title: measureSystolic.Title, NumValue: "120"}, "最高血圧"},
		{recordRow{KyouID: "id-8", Kind: recordKindTimeIs, Title: exerciseTimeIsTitle(53), StartUnix: 1704114000, EndUnix: 1704117600}, "ウォーキング"},
	} {
		kyou := kyouOf("ja", tc.row)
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

	// 日別・測定の全指標がタグを持ち、単位の [ ] もサフィックスも付けず、重ならない
	seen := map[string]string{}
	check := func(title, tag string) {
		if tag == "" || strings.ContainsAny(tag, "[]") || strings.HasSuffix(tag, titleSuffix) {
			t.Errorf("%s: タグ %q が Fitbit の書き方になっていない", title, tag)
		}
		if other, dup := seen[tag]; dup {
			t.Errorf("タグ %q が %s と %s で重なる", tag, other, title)
		}
		seen[tag] = title
	}
	for _, def := range seriesRegistry {
		check(def.Title, def.Tag)
	}
	for _, def := range measureRegistry {
		check(def.Title, def.Tag)
	}
}

// SameAsFitbit のタグ名は、Fitbit プラグインの指標のタグ（日本語の指標の名前）に実在する。立っていないタグは実在しない。
// Fitbit 側だけ名前が変わると、エラーも出ずにタグが重ならなくなるので、ソースを読んで確かめる。
// Fitbit の指標の日本語の名前は locales/ja.json の METRIC_* にある（多言語対応の前は metrics.go の Title だった）。
func TestFitbitTagsExistInFitbitPlugin(t *testing.T) {
	fitbitNames := fitbitMetricNames(t)
	shared := 0
	check := func(tag string, sameAsFitbit bool) {
		inFitbit := fitbitNames[tag]
		if sameAsFitbit && !inFitbit {
			t.Errorf("タグ %q が Fitbit プラグインの指標の名前に無い", tag)
		}
		if !sameAsFitbit && inFitbit {
			t.Errorf("タグ %q は Fitbit プラグインと同じ名前なのに SameAsFitbit が立っていない", tag)
		}
		if sameAsFitbit {
			shared++
		}
	}
	for _, def := range seriesRegistry {
		check(def.Tag, def.SameAsFitbit)
	}
	for _, def := range measureRegistry {
		check(def.Tag, def.SameAsFitbit)
	}
	if shared == 0 {
		t.Fatal("Fitbit と同じ名前のタグが1つも無い")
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

// fitbitMetricNames は Fitbit プラグインの指標の日本語の名前（＝タグ）の集合。
func fitbitMetricNames(t *testing.T) map[string]bool {
	t.Helper()
	names := map[string]bool{}
	if data, err := os.ReadFile(filepath.Join("..", "gkill_plugin_fitbit", "locales", "ja.json")); err == nil {
		messages := map[string]string{}
		if err := json.Unmarshal(data, &messages); err != nil {
			t.Fatalf("Fitbit プラグインの locales/ja.json が読めない: %v", err)
		}
		for key, value := range messages {
			if strings.HasPrefix(key, "METRIC_") {
				names[value] = true
			}
		}
		return names
	}
	source, err := os.ReadFile(filepath.Join("..", "gkill_plugin_fitbit", "metrics.go"))
	if err != nil {
		t.Fatalf("Fitbit プラグインの metrics.go が読めない: %v", err)
	}
	for _, match := range regexp.MustCompile(`Title: "([^"]+)"`).FindAllStringSubmatch(string(source), -1) {
		names[match[1]] = true
	}
	return names
}
