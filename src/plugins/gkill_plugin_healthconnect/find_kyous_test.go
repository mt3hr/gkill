package main

import (
	"testing"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// findTestCache は日別の歩数（2日）と睡眠1件を取り込んだキャッシュを作り、globalCache を差し替える。
func findTestCache(t *testing.T) (string, *cache) {
	t.Helper()
	f := newHCFixture(t)
	f.interval("steps_record_table", "count", "a", "2024-01-01 10:00", "2024-01-01 11:00", offsetJST, 10000, appPhone, 1)
	f.interval("steps_record_table", "count", "b", "2024-01-02 10:00", "2024-01-02 11:00", offsetJST, 8000, appPhone, 1)
	f.interval("sleep_session_record_table", "", "z1", "2024-01-01 23:00", "2024-01-02 07:00", offsetJST, nil, appWatch, 1)
	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	original := globalCache
	globalCache = c
	t.Cleanup(func() { globalCache = original })
	return pluginDir, c
}

func findIDs(t *testing.T, pluginDir string, q sdk.Query) map[string]string {
	t.Helper()
	rows, err := globalCache.QueryKyous(pluginDir, kyouQuery{
		start: q.CalendarStartTime, end: q.CalendarEndTime, ids: q.IDs, limit: q.Limit,
		hasWordFilter: q.Matcher().HasWords(), includeEndTimeIs: q.IncludeEndTimeIs,
	})
	if err != nil {
		t.Fatalf("QueryKyous: %v", err)
	}
	got := map[string]string{}
	for _, kyou := range kyousOfRows("ja", rows, q) {
		got[kyou.ID+"|"+kyou.DataType] = kyou.RelatedTime.UTC().Format(time.RFC3339)
	}
	return got
}

// 語・IDs・期間・IncludeEndTimeIs で絞れる。
func TestFindKyousFilters(t *testing.T) {
	pluginDir, _ := findTestCache(t)
	steps1 := dailyKyouIDOf(seriesSteps, "2024-01-01")
	steps2 := dailyKyouIDOf(seriesSteps, "2024-01-02")
	sleep := sessionKyouIDOf(itemSleep, hexOf("z1"))
	sleepMinutes := dailyKyouIDOf(seriesSleepMinutes, "2024-01-02") // 睡眠からは目覚めた日の睡眠時間も作られる

	// 語: 名前で引ける
	if got := findIDs(t, pluginDir, sdk.Query{Words: []string{"歩数"}}); len(got) != 2 {
		t.Errorf("語「歩数」= %v, want 2件", got)
	}
	if got := findIDs(t, pluginDir, sdk.Query{Words: []string{"睡眠"}}); len(got) != 2 || got[sleep+"|"+dataTypeTimeIs] == "" ||
		got[sleepMinutes+"|"+dataTypeKC] == "" {
		t.Errorf("語「睡眠」= %v", got)
	}

	// IDs: nil は指定なし、[] は0件
	if got := findIDs(t, pluginDir, sdk.Query{IDs: []string{steps1}}); len(got) != 1 {
		t.Errorf("IDs 1件 = %v", got)
	}
	if got := findIDs(t, pluginDir, sdk.Query{IDs: []string{}}); len(got) != 0 {
		t.Errorf("IDs [] = %v, want 0件", got)
	}
	if got := findIDs(t, pluginDir, sdk.Query{}); len(got) != 4 {
		t.Errorf("条件なし = %v, want 4件", got)
	}

	// 期間: 2024-01-02 の現地の0時〜24時。歩数の2日目と睡眠時間だけ（睡眠の TimeIs は開始が前日）
	start := time.Unix(localMillis(t, "2024-01-02 00:00", offsetJST)/1000, 0)
	end := time.Unix(localMillis(t, "2024-01-02 23:59", offsetJST)/1000, 0)
	got := findIDs(t, pluginDir, sdk.Query{CalendarStartTime: &start, CalendarEndTime: &end})
	if len(got) != 2 || got[steps2+"|"+dataTypeKC] == "" || got[sleepMinutes+"|"+dataTypeKC] == "" {
		t.Errorf("期間 = %v, want 2日目の歩数と睡眠時間", got)
	}

	// IncludeEndTimeIs: 終了がその期間に入る睡眠の終了の Kyou も返る
	got = findIDs(t, pluginDir, sdk.Query{CalendarStartTime: &start, CalendarEndTime: &end, IncludeEndTimeIs: true})
	if len(got) != 3 || got[sleep+"|"+dataTypeTimeIsEnd] == "" || got[sleep+"|"+dataTypeTimeIs] != "" {
		t.Errorf("期間 + IncludeEndTimeIs = %v, want 歩数・睡眠時間・睡眠の終了（開始は期間外）", got)
	}

	// LIMIT は絞った後に掛ける
	if got := findIDs(t, pluginDir, sdk.Query{Words: []string{"歩数"}, Limit: 1}); len(got) != 1 || got[steps2+"|"+dataTypeKC] == "" {
		t.Errorf("語 + LIMIT 1 = %v, want 新しい方の歩数", got)
	}
}

// GetKyou が引く1件は、日別の KC として組み立てられる。無い ID は nil。
// （ハンドラ経由で呼ぶと常駐ビルダが起きてテストのキャッシュと競合するので、キャッシュを直接引く）
func TestQueryKyouBuildsKC(t *testing.T) {
	pluginDir, c := findTestCache(t)
	row, err := c.QueryKyou(pluginDir, dailyKyouIDOf(seriesSteps, "2024-01-01"))
	if err != nil || row == nil {
		t.Fatalf("QueryKyou = %v, %v", row, err)
	}
	kyou := kyouOf("ja", *row)
	if kyou.Typed == nil || kyou.Typed.KC == nil || kyou.Typed.KC.NumValue.String() != "10000" || kyou.RepName != repName ||
		kyou.DataType != dataTypeKC || kyou.Typed.KC.Title != "歩数(ヘルスコネクト)" {
		t.Errorf("kyou = %+v", kyou)
	}
	missing, err := c.QueryKyou(pluginDir, "no-such-id")
	if err != nil || missing != nil {
		t.Errorf("無い ID = %v, %v", missing, err)
	}
}
