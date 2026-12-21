package api

// sortAndTrimKyousMap の回帰テスト。
//
// 修正対象のバグ: 重複排除キーが RelatedTime.Unix() だったため、
// 同一IDの複数バージョン（rep横断で回収されたもの）が同秒に衝突してスライス順で
// 最後の1件だけが残っていた。スライス順はチャネルの回収順で毎回変わりうるので、
// 旧バージョンが残るとあとの replaceLatestKyouInfos がレコードごと除外し、
// 「検索のたびに出たり消えたりする」症状になっていた。
//
// 修正後のキーは (UpdateTime, DataType, RelatedTime) の複合キー。
// 「同じバージョン・同じ DataType の rep 間重複」だけがまとめられ、バージョン違い・DataType 違いは残る。

import (
	"context"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// 同一ID・同一RelatedTimeの新旧2バージョンが両方残り、先頭が新バージョンであること
func TestSortAndTrimKyousMap_KeepsNewestVersionAcrossReps(t *testing.T) {
	ctx := context.Background()

	relatedTime := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	oldVersion := reps.Kyou{
		ID:          "kyou-1",
		DataType:    "kmemo",
		RelatedTime: relatedTime,
		UpdateTime:  time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
		RepName:     "rep-old",
	}
	newVersion := reps.Kyou{
		ID:          "kyou-1",
		DataType:    "kmemo",
		RelatedTime: relatedTime,
		UpdateTime:  time.Date(2026, 8, 2, 12, 0, 0, 0, time.UTC),
		RepName:     "rep-new",
	}

	// 新バージョンを先に置く: 旧実装(RelatedTime.Unix()キー)だと後勝ちで旧バージョンだけが残り、
	// このテストが必ず失敗する
	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"kyou-1": {newVersion, oldVersion},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortAndTrimKyousMap(ctx, findCtx); err != nil {
		t.Fatalf("sortAndTrimKyousMap failed: %v", err)
	}

	kyous := findCtx.MatchKyousCurrent["kyou-1"]
	if len(kyous) != 2 {
		t.Fatalf("新旧2バージョンとも残るはず: got %d件", len(kyous))
	}
	if !kyous[0].UpdateTime.Equal(newVersion.UpdateTime) {
		t.Errorf("先頭は新バージョンのはず: got UpdateTime=%v", kyous[0].UpdateTime)
	}
}

// 同じバージョン・同じDataTypeがrep間で重複した場合は1件にまとめられること
func TestSortAndTrimKyousMap_DedupsSameVersionAcrossReps(t *testing.T) {
	ctx := context.Background()

	kyou := reps.Kyou{
		ID:          "kyou-1",
		DataType:    "kmemo",
		RelatedTime: time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
		UpdateTime:  time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC),
	}
	fromRepA := kyou
	fromRepA.RepName = "rep-a"
	fromRepB := kyou
	fromRepB.RepName = "rep-b"

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"kyou-1": {fromRepA, fromRepB},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortAndTrimKyousMap(ctx, findCtx); err != nil {
		t.Fatalf("sortAndTrimKyousMap failed: %v", err)
	}

	if len(findCtx.MatchKyousCurrent["kyou-1"]) != 1 {
		t.Errorf("同じバージョンのrep間重複は1件にまとめられるはず: got %d件", len(findCtx.MatchKyousCurrent["kyou-1"]))
	}
}

// TimeIsのstart/endの行が同秒でも両方残ること
func TestSortAndTrimKyousMap_KeepsSameSecondProjections(t *testing.T) {
	ctx := context.Background()

	sameSecond := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	updateTime := time.Date(2026, 8, 1, 13, 0, 0, 0, time.UTC)
	startProjection := reps.Kyou{
		ID:          "timeis-1",
		DataType:    "timeis_start",
		RelatedTime: sameSecond,
		UpdateTime:  updateTime,
	}
	endProjection := reps.Kyou{
		ID:          "timeis-1",
		DataType:    "timeis_end",
		RelatedTime: sameSecond,
		UpdateTime:  updateTime,
	}

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"timeis-1": {startProjection, endProjection},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortAndTrimKyousMap(ctx, findCtx); err != nil {
		t.Fatalf("sortAndTrimKyousMap failed: %v", err)
	}

	if len(findCtx.MatchKyousCurrent["timeis-1"]) != 2 {
		t.Errorf("開始と終了の行は同秒でも両方残るはず: got %d件", len(findCtx.MatchKyousCurrent["timeis-1"]))
	}
}

// sortAndTrimKyousMap は入力の map をその場で書き換える。残さない ID（空・期間外・期間外だけの複数行）は
// キーごと消え、残す ID は今までどおりの中身になること。消し忘れると、期間外の記録が結果に残る。
func TestSortAndTrimKyousMap_InPlaceRemovesFilteredIDs(t *testing.T) {
	startSecond := int64(9 * 60 * 60)
	endSecond := int64(18 * 60 * 60)
	query := &find.FindQuery{
		PeriodOfTimeStartTimeSecond: &startSecond,
		PeriodOfTimeEndTimeSecond:   &endSecond,
	}
	at := func(hour int) time.Time { return time.Date(2026, 8, 3, hour, 0, 0, 0, time.Local) }
	kyou := func(id string, hour int, updateHour int) reps.Kyou {
		return reps.Kyou{ID: id, DataType: "kmemo", RelatedTime: at(hour), UpdateTime: at(updateHour)}
	}
	input := map[string][]reps.Kyou{
		"empty":          {},
		"single-in":      {kyou("single-in", 10, 10)},
		"single-out":     {kyou("single-out", 20, 20)},
		"multi-in":       {kyou("multi-in", 11, 11), kyou("multi-in", 12, 12)},
		"multi-all-out":  {kyou("multi-all-out", 6, 6), kyou("multi-all-out", 7, 7)},
		"multi-some-out": {kyou("multi-some-out", 13, 13), kyou("multi-some-out", 22, 22)},
	}
	findCtx := &FindKyouContext{ParsedFindQuery: query, MatchKyousCurrent: input}
	if _, err := (&FindFilter{}).sortAndTrimKyousMap(context.Background(), findCtx); err != nil {
		t.Fatalf("sortAndTrimKyousMap: %v", err)
	}
	got := findCtx.MatchKyousCurrent
	wantKeys := []string{"multi-in", "multi-some-out", "single-in"}
	gotKeys := slices.Sorted(maps.Keys(got))
	if !slices.Equal(gotKeys, wantKeys) {
		t.Fatalf("残った ID = %v、want %v", gotKeys, wantKeys)
	}
	if len(got["multi-in"]) != 2 || !got["multi-in"][0].RelatedTime.Equal(at(12)) {
		t.Errorf("multi-in は2行が新しい順に並ぶはず: %+v", got["multi-in"])
	}
	if len(got["multi-some-out"]) != 1 || !got["multi-some-out"][0].RelatedTime.Equal(at(13)) {
		t.Errorf("multi-some-out は期間内の1行だけ残るはず: %+v", got["multi-some-out"])
	}
}

func BenchmarkSortAndTrimKyousMap_PeriodOfTime(b *testing.B) {
	const kyouCount = 20_000
	startSecond := int64(9 * 60 * 60)
	endSecond := int64(18 * 60 * 60)
	query := &find.FindQuery{
		PeriodOfTimeStartTimeSecond: &startSecond,
		PeriodOfTimeEndTimeSecond:   &endSecond,
		PeriodOfTimeWeekOfDays:      []find.WeekOfDays{find.MonDay, find.TuesDay, find.WednesDay, find.ThursDay, find.FriDay},
	}
	base := time.Date(2026, 8, 3, 0, 0, 0, 0, time.Local)
	kyous := make(map[string][]reps.Kyou, kyouCount)
	for i := range kyouCount {
		id := string(rune(i + 1))
		relatedTime := base.Add(time.Duration(i) * time.Minute)
		kyous[id] = []reps.Kyou{{
			ID:          id,
			DataType:    "kmemo",
			RelatedTime: relatedTime,
			UpdateTime:  relatedTime,
		}}
	}

	filter := &FindFilter{}
	b.ReportAllocs()
	for b.Loop() {
		// sortAndTrimKyousMap は入力の map をその場で書き換えるので、回ごとにコピーする（コピーは測らない）
		b.StopTimer()
		input := maps.Clone(kyous)
		b.StartTimer()
		findCtx := &FindKyouContext{ParsedFindQuery: query, MatchKyousCurrent: input}
		if _, err := filter.sortAndTrimKyousMap(context.Background(), findCtx); err != nil {
			b.Fatal(err)
		}
	}
}

// 最後の重複排除は (ID, DataType, RelatedTimeナノ秒) の複合キーで行う。
//
// **IDだけでの重複排除にしてはいけない** ―― TimeIs は同じIDから timeis_start /
// timeis_end の2行が正当に出る（DataTypeが違う）。複合キーならこの2行は残り、
// 完全重複（同一コミットが2経路から合流した等）だけがまとめられる。
// 経路の合流で残る完全重複の最終防衛線（指摘 C2 の一部）。
func TestSortResultKyous_DedupKeepsTimeIsProjections(t *testing.T) {
	ctx := context.Background()
	commitTime := time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local)
	startTime := time.Date(2026, 8, 1, 10, 0, 0, 0, time.Local)
	endTime := time.Date(2026, 8, 1, 11, 0, 0, 0, time.Local)

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{},
		ResultKyous: []reps.Kyou{
			// 完全重複（同一git commitが2つのrep経由で合流したケース）→ 1本になる
			{ID: "commit-1", DataType: "git_commit_log", RelatedTime: commitTime, UpdateTime: commitTime},
			{ID: "commit-1", DataType: "git_commit_log", RelatedTime: commitTime, UpdateTime: commitTime},
			// TimeIs の start/end の2行（同一ID・別DataType）→ 両方残る
			{ID: "timeis-1", DataType: "timeis_start", RelatedTime: startTime, UpdateTime: startTime},
			{ID: "timeis-1", DataType: "timeis_end", RelatedTime: endTime, UpdateTime: startTime},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortResultKyous(ctx, findCtx); err != nil {
		t.Fatalf("sortResultKyous failed: %v", err)
	}

	counts := map[string]int{}
	for _, kyou := range findCtx.ResultKyous {
		counts[kyou.ID+"/"+kyou.DataType]++
	}
	if counts["commit-1/git_commit_log"] != 1 {
		t.Errorf("完全重複のcommit-1は1本にまとめられるはず: got %d", counts["commit-1/git_commit_log"])
	}
	if counts["timeis-1/timeis_start"] != 1 || counts["timeis-1/timeis_end"] != 1 {
		t.Errorf("TimeIsのstart/endの2行は両方残るはず: got %v", counts)
	}
	if len(findCtx.ResultKyous) != 3 {
		t.Errorf("結果は3本のはず: got %d", len(findCtx.ResultKyous))
	}
}

// 同一秒・同一ID・同一DataTypeでもナノ秒が違えば別entryとして残る
// (dedupの同一性はナノ秒精度。秒に丸めると別時刻の行まで消してしまう)。
func TestSortResultKyous_DedupKeepsSubsecondDistinct(t *testing.T) {
	ctx := context.Background()
	base := time.Date(2026, 8, 1, 12, 0, 0, 0, time.Local)

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{},
		ResultKyous: []reps.Kyou{
			{ID: "kyou-1", DataType: "kmemo", RelatedTime: base, UpdateTime: base},
			{ID: "kyou-1", DataType: "kmemo", RelatedTime: base.Add(500 * time.Millisecond), UpdateTime: base},
		},
	}

	f := &FindFilter{}
	if _, err := f.sortResultKyous(ctx, findCtx); err != nil {
		t.Fatalf("sortResultKyous failed: %v", err)
	}
	if len(findCtx.ResultKyous) != 2 {
		t.Errorf("ナノ秒違いの2本は両方残るはず: got %d", len(findCtx.ResultKyous))
	}
}
