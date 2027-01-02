package api

// TimeIs系フィルタ（filterTagsTimeIs / findTimeIs）の回帰テスト。
//
// 修正対象のバグ:
//   - TimeIsの非表示タグが TimeIsTags!=nil のとき適用されていなかった(計算条件が適用側と逆)。
//     タグ絞りなし(TimeIsTags==nil)では Kyou 側と対称に適用しない(旧コードの nil 分岐 delete は
//     集合が常に空で一度も実行されないコードだった＝指摘 M-5(d))
//   - use_timeis_tags=true + timeis_tags=nil でどの分岐にも入らず検索全体が0件になっていた
//   - AND分岐で存在しないタグ名が、エラーも出ずに無視され、タグ名の比較が大小を区別していた
//   - findTimeIs のクエリに OnlyLatestData が無く、編集前タイトルの旧バージョンがヒットしていた
//   - findTimeIs の本文ヒットID検索が leaf rep を直接呼び出していて findChunkedByIDs を回避していた(M-5(a))

import (
	"context"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

func timeIsMapOf(ids ...string) map[string]reps.TimeIs {
	m := map[string]reps.TimeIs{}
	for _, id := range ids {
		m[id] = reps.TimeIs{ID: id}
	}
	return m
}

// タグ絞りなし(TimeIsTags=nil)でも非表示タグ(hide_tags)は適用されること（Kyou 側と対称）。
//
// 以前は「タグ絞り込みを使うときだけ」集合が埋まり、hide_tags 単独指定が、エラーも出ずに
// 無視されていた（このテストもその挙動を固定していた）。単独有効化に伴い期待を反転。
// 経緯と却下案: documents/adr/0109-hide-tags-standalone.md
func TestFilterTagsTimeIs_NoTagFilter_AppliesHideTags(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords: []string{},
			TimeIsTags:  nil,
		},
		MatchTimeIssAtFindTimeIs: timeIsMapOf("timeis-visible", "timeis-hidden"),
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{},
		// hide_tags 単独指定で埋まる集合（本番では getMatchHideTagsWhenUnckedTimeIs が埋める）
		MatchHideTagsWhenUncheckedTimeIs: tagMapOf(
			tagFor("timeis-hidden", "非表示タグ"),
		),
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	// タグ絞りなしでも、非表示タグの対象は消える
	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-hidden"]; exist {
		t.Errorf("タグ絞りなしでも非表示タグは適用される: timeis-hidden は消えるはず")
	}
	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-visible"]; !exist {
		t.Errorf("timeis-visible は残るはず")
	}
}

// M-5(b): findTimeIsTags は名前の個数で SQL経路(≤32)と Goで比較する経路(>32)を切り替える。
// **どちらを通っても MatchTimeIsTags が同じ**でなければ、タグの個数で検索結果が変わる
// が、エラーが出ないので気づけない。以前は名前ごとに GetTagsByTagName を投げて O(行数×名前数) だった。
func TestFindTimeIsTags_BothPathsAgree(t *testing.T) {
	ctx := context.Background()

	tagRep, err := reps.NewTagRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "tag.db"), true)
	if err != nil {
		t.Fatalf("failed to create tag repository: %v", err)
	}
	t.Cleanup(func() { tagRep.Close(ctx) })

	baseTime := time.Date(2024, 3, 10, 9, 0, 0, 0, time.Local)
	targetTag := reps.Tag{
		ID: "tag-hit", TargetID: "timeis-1", Tag: "会議",
		RelatedTime: baseTime, CreateTime: baseTime, UpdateTime: baseTime,
		CreateApp: "test", CreateDevice: "test", CreateUser: "test",
		UpdateApp: "test", UpdateDevice: "test", UpdateUser: "test",
	}
	if err := tagRep.AddTagInfo(ctx, targetTag); err != nil {
		t.Fatalf("AddTagInfo failed: %v", err)
	}

	latestDataAddresses := map[string]gkill_cache.LatestDataRepositoryAddress{
		"tag-hit": {TargetID: "timeis-1", DataUpdateTime: baseTime},
	}

	// 33名前(>32) は Goで比較する経路、["会議"] 単独は SQL経路。ダミー名はどのタグにも一致しない。
	manyNames := []string{"会議"}
	for i := 0; i < 33; i++ {
		manyNames = append(manyNames, "dummy-"+string(rune('a'+i%26))+string(rune('0'+i/26)))
	}

	for _, disableCache := range []bool{true, false} {
		run := func(names []string) map[string]reps.Tag {
			repositories := &reps.GkillRepositories{TagReps: reps.TagRepositories{tagRep}}
			repositories.SetLatestDataRepositoryAddresses(latestDataAddresses)
			findCtx := &FindKyouContext{
				DisableLatestDataRepositoryCache: disableCache,
				ParsedFindQuery:                  &find.FindQuery{TimeIsTags: names},
				Repositories:                     repositories,
				MatchTimeIsTags:                  map[string]reps.Tag{},
			}
			f := &FindFilter{}
			if _, err := f.findTimeIsTags(ctx, findCtx, func() ([]reps.TagRef, error) { return findAllLatestTagRefs(ctx, repositories.TagReps) }); err != nil {
				t.Fatalf("findTimeIsTags failed: %v", err)
			}
			return findCtx.MatchTimeIsTags
		}

		sqlPath := run([]string{"会議"}) // 1名前 → SQL経路
		goPath := run(manyNames)       // 33名前 → Goで比較する経路

		if len(sqlPath) != 1 || len(goPath) != 1 {
			t.Fatalf("disableCache=%v: SQL経路=%d件 Go経路=%d件, どちらも1件のはず", disableCache, len(sqlPath), len(goPath))
		}
		for id := range sqlPath {
			if _, exist := goPath[id]; !exist {
				t.Errorf("disableCache=%v: SQL経路にしか無いタグ %q(2経路がずれている)", disableCache, id)
			}
		}
	}
}

// timeis_tags=nil(未指定)は「タグ絞りなし」として全件通ること
// (旧形式の use_timeis_tags=true + timeis_tags=nil では、以前どの分岐にも入らず0件になっていた)
func TestFilterTagsTimeIs_NilTimeIsTags_PassesAll(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords: []string{},
			TimeIsTags:  nil,
		},
		MatchTimeIssAtFindTimeIs:         timeIsMapOf("timeis-1", "timeis-2"),
		MatchTimeIssAtFilterTags:         map[string]reps.TimeIs{},
		MatchHideTagsWhenUncheckedTimeIs: map[string]reps.Tag{},
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	if len(findCtx.MatchTimeIssAtFilterTags) != 2 {
		t.Errorf("timeis_tags未指定(nil)は全件通るはず: got %d件", len(findCtx.MatchTimeIssAtFilterTags))
	}
}

// タグのチェックが0個(timeis_tags=[])なら0件になること(Kyou側と同じ)
func TestFilterTagsTimeIs_EmptyTimeIsTags_YieldsEmpty(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords: []string{},
			TimeIsTags:  []string{},
		},
		MatchTimeIssAtFindTimeIs: timeIsMapOf("timeis-1"),
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{},
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	if len(findCtx.MatchTimeIssAtFilterTags) != 0 {
		t.Errorf("timeis_tags空なら0件のはず: got %d件", len(findCtx.MatchTimeIssAtFilterTags))
	}
}

// OR分岐: クエリのタグにマッチしたTimeIsが残り、非表示タグの対象が消えること
func TestFilterTagsTimeIs_Or_TagMatchAndHide(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords:   []string{},
			TimeIsTagsAnd: false,
			TimeIsTags:    []string{"tagA"},
		},
		MatchTimeIssAtFindTimeIs: timeIsMapOf("timeis-a", "timeis-b", "timeis-other"),
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{},
		MatchTimeIsTags: tagMapOf(
			tagFor("timeis-a", "tagA"),
			tagFor("timeis-b", "tagA"),
		),
		RelatedTagIDs: map[string]struct{}{
			"timeis-a":     {},
			"timeis-b":     {},
			"timeis-other": {},
		},
		MatchHideTagsWhenUncheckedTimeIs: tagMapOf(
			tagFor("timeis-b", "非表示タグ"),
		),
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-a"]; !exist {
		t.Errorf("tagA付きの timeis-a は残るはず")
	}
	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-b"]; exist {
		t.Errorf("非表示タグの対象 timeis-b は消えるはず")
	}
	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-other"]; exist {
		t.Errorf("クエリに無いタグの timeis-other は残らないはず")
	}
}

// AND分岐: クエリ中のタグ名が1件もヒットしなければ結果は空になること
func TestFilterTagsTimeIs_And_MissingTagNameYieldsEmpty(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords:   []string{},
			TimeIsTagsAnd: true,
			TimeIsTags:    []string{"tagA", "存在しないタグ"},
		},
		MatchTimeIssAtFindTimeIs: timeIsMapOf("timeis-a"),
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{},
		MatchTimeIsTags: tagMapOf(
			tagFor("timeis-a", "tagA"),
		),
		RelatedTagIDs: map[string]struct{}{
			"timeis-a": {},
		},
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	if len(findCtx.MatchTimeIssAtFilterTags) != 0 {
		t.Errorf("存在しないタグ名とのANDは空になるはず: got %d件", len(findCtx.MatchTimeIssAtFilterTags))
	}
}

// AND分岐: タグ名の比較が大文字小文字を無視すること
func TestFilterTagsTimeIs_And_TagNameCaseInsensitive(t *testing.T) {
	ctx := context.Background()

	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{
			TimeIsWords:   []string{},
			TimeIsTagsAnd: true,
			TimeIsTags:    []string{"work"},
		},
		MatchTimeIssAtFindTimeIs: timeIsMapOf("timeis-a"),
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{},
		MatchTimeIsTags: tagMapOf(
			tagFor("timeis-a", "Work"),
		),
		RelatedTagIDs: map[string]struct{}{
			"timeis-a": {},
		},
	}

	f := &FindFilter{}
	if _, err := f.filterTagsTimeIs(ctx, findCtx); err != nil {
		t.Fatalf("filterTagsTimeIs failed: %v", err)
	}

	if _, exist := findCtx.MatchTimeIssAtFilterTags["timeis-a"]; !exist {
		t.Errorf("タグ名の比較は大文字小文字を無視するはず")
	}
}

// findTimeIs は編集前タイトルの旧バージョンでヒットしないこと(OnlyLatestData必須)。
// findTags/findTextsGenericと同型のバグの回帰テスト。
func TestFindTimeIs_ExcludeRenamedAwayVersion(t *testing.T) {
	ctx := context.Background()

	timeIsRep, err := reps.NewTimeIsRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "timeis.db"), true)
	if err != nil {
		t.Fatalf("failed to create timeis repository: %v", err)
	}
	t.Cleanup(func() { timeIsRep.Close(ctx) })

	baseTime := time.Date(2024, 3, 10, 9, 0, 0, 0, time.Local)
	latestTime := baseTime.Add(1 * time.Minute)
	newTimeIs := func(title string, updateTime time.Time) reps.TimeIs {
		return reps.TimeIs{
			ID: "timeis-renamed", Title: title, StartTime: baseTime,
			CreateTime: baseTime, UpdateTime: updateTime,
			CreateApp: "test", CreateDevice: "test", CreateUser: "test",
			UpdateApp: "test", UpdateDevice: "test", UpdateUser: "test",
		}
	}
	for _, timeis := range []reps.TimeIs{newTimeIs("会議", baseTime), newTimeIs("打合せ", latestTime)} {
		if err := timeIsRep.AddTimeIsInfo(ctx, timeis); err != nil {
			t.Fatalf("AddTimeIsInfo failed: %v", err)
		}
	}

	latestDataAddresses := map[string]gkill_cache.LatestDataRepositoryAddress{
		"timeis-renamed": {TargetID: "timeis-renamed", DataUpdateTime: latestTime},
	}

	for _, disableCache := range []bool{true, false} {
		for _, c := range []struct {
			word      string
			wantCount int
		}{
			{"会議", 0},  // 編集前のタイトルではヒットしない
			{"打合せ", 1}, // 最新のタイトルではヒットする
		} {
			repositories := &reps.GkillRepositories{
				TimeIsReps: reps.TimeIsRepositories{timeIsRep},
			}
			repositories.SetLatestDataRepositoryAddresses(latestDataAddresses)
			findCtx := &FindKyouContext{
				DisableLatestDataRepositoryCache: disableCache,
				ParsedFindQuery: &find.FindQuery{
					TimeIsWords: []string{c.word},
				},
				Repositories:             repositories,
				MatchTimeIsTexts:         map[string]reps.Text{},
				MatchTimeIssAtFindTimeIs: map[string]reps.TimeIs{},
			}

			f := &FindFilter{}
			if _, err := f.findTimeIs(ctx, findCtx); err != nil {
				t.Fatalf("findTimeIs failed: %v", err)
			}
			if len(findCtx.MatchTimeIssAtFindTimeIs) != c.wantCount {
				t.Errorf("disableCache=%v word=%q: MatchTimeIss = %d, want %d", disableCache, c.word, len(findCtx.MatchTimeIssAtFindTimeIs), c.wantCount)
			}
		}
	}
}

func TestFilterPlayingTimeIsKyous_UsesInclusiveMergedIntervals(t *testing.T) {
	end11 := intervalTestTime(11)
	end12 := intervalTestTime(12)
	findCtx := &FindKyouContext{
		ParsedFindQuery: &find.FindQuery{TimeIsWords: []string{}},
		MatchTimeIssAtFilterTags: map[string]reps.TimeIs{
			"first":  {ID: "first", StartTime: intervalTestTime(10), EndTime: &end11},
			"second": {ID: "second", StartTime: intervalTestTime(11), EndTime: &end12},
			"open":   {ID: "open", StartTime: intervalTestTime(15)},
		},
		MatchKyousCurrent: map[string][]reps.Kyou{
			"start":    {{ID: "start", RelatedTime: intervalTestTime(10)}},
			"shared":   {{ID: "shared", RelatedTime: intervalTestTime(11)}},
			"end":      {{ID: "end", RelatedTime: intervalTestTime(12)}},
			"gap":      {{ID: "gap", RelatedTime: intervalTestTime(13)}},
			"open-end": {{ID: "open-end", RelatedTime: intervalTestTime(23)}},
		},
	}

	filter := &FindFilter{}
	if _, err := filter.filterPlayingTimeIsKyous(context.Background(), findCtx); err != nil {
		t.Fatalf("filterPlayingTimeIsKyous failed: %v", err)
	}
	for _, id := range []string{"start", "shared", "end", "open-end"} {
		if _, exist := findCtx.MatchKyousCurrent[id]; !exist {
			t.Errorf("%s should match", id)
		}
	}
	if _, exist := findCtx.MatchKyousCurrent["gap"]; exist {
		t.Error("gap should not match")
	}
}

// findTimeIs は、期間に重なる打刻を全部選ぶこと。期間の中で始まるか終わる打刻だけを選ぶと、期間の前から後まで続く打刻と、
// 期間の前に始まってまだ終わっていない打刻が抜け、「状況 X ではない」で除いたはずの記録と位置が残る。
func TestFindTimeIs_SelectsEveryTimeIsOverlappingPeriod(t *testing.T) {
	ctx := context.Background()
	timeIsRep, err := reps.NewTimeIsRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "timeis.db"), true)
	if err != nil {
		t.Fatalf("failed to create timeis repository: %v", err)
	}
	t.Cleanup(func() { timeIsRep.Close(ctx) })

	at := func(day int) time.Time { return time.Date(2026, 9, day, 12, 0, 0, 0, time.Local) }
	end := func(day int) *time.Time { return new(at(day)) }
	latestDataAddresses := map[string]gkill_cache.LatestDataRepositoryAddress{}
	add := func(id string, title string, start time.Time, endTime *time.Time, version int, isDeleted bool) {
		t.Helper()
		updateTime := at(1).Add(time.Duration(version) * time.Minute)
		if err := timeIsRep.AddTimeIsInfo(ctx, reps.TimeIs{
			ID: id, Title: title, StartTime: start, EndTime: endTime, IsDeleted: isDeleted,
			CreateTime: at(1), UpdateTime: updateTime,
			CreateApp: "test", CreateDevice: "test", CreateUser: "test",
			UpdateApp: "test", UpdateDevice: "test", UpdateUser: "test",
		}); err != nil {
			t.Fatalf("AddTimeIsInfo failed: %v", err)
		}
		latestDataAddresses[id] = gkill_cache.LatestDataRepositoryAddress{TargetID: id, DataUpdateTime: updateTime}
	}
	// 期間は 10日から12日まで
	add("前から後まで", "旅行", at(8), end(14), 0, false)
	add("前から続いている", "旅行", at(8), nil, 0, false)
	add("前から中まで", "旅行", at(8), end(11), 0, false)
	add("中から後まで", "旅行", at(11), end(14), 0, false)
	add("始まりの時刻に終わる", "旅行", at(8), end(10), 0, false)
	add("終わりの時刻に始まる", "旅行", at(12), end(14), 0, false)
	add("前だけ", "旅行", at(8), end(9), 0, false)
	add("後だけ", "旅行", at(13), nil, 0, false)
	add("ほかの語", "仕事", at(8), end(14), 0, false)
	// 編集前は期間に重なっていた打刻。編集前のバージョンで選ばないこと
	add("期間の外へ動かした", "旅行", at(8), end(14), 0, false)
	add("期間の外へ動かした", "旅行", at(8), end(9), 1, false)
	add("削除した", "旅行", at(8), end(14), 0, false)
	add("削除した", "旅行", at(8), end(14), 1, true)
	add("期間の中へ動かした", "旅行", at(8), end(9), 0, false)
	add("期間の中へ動かした", "旅行", at(8), end(14), 1, false)

	trips := []string{"前から後まで", "前から続いている", "前から中まで", "中から後まで", "始まりの時刻に終わる", "終わりの時刻に始まる", "期間の中へ動かした"}
	for _, c := range []struct {
		name  string
		query find.FindQuery
		want  []string
	}{
		{"語", find.FindQuery{TimeIsWords: []string{"旅行"}, CalendarStartTime: end(10), CalendarEndTime: end(12)}, trips},
		{"始まりに1秒未満の端数がある期間", find.FindQuery{TimeIsWords: []string{"旅行"}, CalendarStartTime: new(at(10).Add(500 * time.Millisecond)), CalendarEndTime: end(12)}, trips},
		{"始まりに1秒未満の端数がある期間（語なし）", find.FindQuery{TimeIsWords: []string{}, CalendarStartTime: new(at(10).Add(500 * time.Millisecond)), CalendarEndTime: end(12)}, slices.Concat(trips, []string{"ほかの語"})},
		{"語なし", find.FindQuery{TimeIsWords: []string{}, CalendarStartTime: end(10), CalendarEndTime: end(12)}, slices.Concat(trips, []string{"ほかの語"})},
		{"除外語だけ", find.FindQuery{TimeIsNotWords: []string{"旅行"}, CalendarStartTime: end(10), CalendarEndTime: end(12)}, []string{"ほかの語"}},
		{"付いたテキストで当たった打刻", find.FindQuery{TimeIsWords: []string{"友人A"}, CalendarStartTime: end(10), CalendarEndTime: end(12)}, []string{"前から後まで"}},
		{"始まりだけの期間", find.FindQuery{TimeIsWords: []string{}, CalendarStartTime: end(13)}, []string{"前から後まで", "前から続いている", "中から後まで", "終わりの時刻に始まる", "後だけ", "ほかの語", "期間の中へ動かした"}},
		{"終わりだけの期間", find.FindQuery{TimeIsWords: []string{}, CalendarEndTime: end(8)}, []string{"前から後まで", "前から続いている", "前から中まで", "始まりの時刻に終わる", "前だけ", "ほかの語", "期間の外へ動かした", "期間の中へ動かした"}},
		{"期間なし", find.FindQuery{TimeIsWords: []string{"仕事"}}, []string{"ほかの語"}},
	} {
		for _, disableCache := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/disableCache=%v", c.name, disableCache), func(t *testing.T) {
				repositories := &reps.GkillRepositories{TimeIsReps: reps.TimeIsRepositories{timeIsRep}}
				repositories.SetLatestDataRepositoryAddresses(latestDataAddresses)
				findCtx := newFindKyouContext(&c.query)
				findCtx.DisableLatestDataRepositoryCache = disableCache
				findCtx.Repositories = repositories
				if slices.Contains(c.query.TimeIsWords, "友人A") {
					for _, id := range []string{"前から後まで", "前だけ"} {
						findCtx.MatchTimeIsTexts[id] = reps.Text{ID: id, TargetID: id}
					}
				}
				if _, err := (&FindFilter{}).findTimeIs(ctx, findCtx); err != nil {
					t.Fatalf("findTimeIs failed: %v", err)
				}
				got := slices.Sorted(maps.Keys(findCtx.MatchTimeIssAtFindTimeIs))
				if want := slices.Sorted(slices.Values(c.want)); !slices.Equal(got, want) {
					t.Errorf("選んだ打刻 = %v\nwant %v", got, want)
				}
			})
		}
	}
}

// 期間は秒の単位で見る。終わりの秒の途中に始まった打刻も、終わりの時刻に始まったものとして含める。
func TestTimeIsSearchPeriodCoversWholeSeconds(t *testing.T) {
	second := time.Date(2026, 9, 10, 12, 0, 0, 0, time.Local)
	middle := second.Add(500 * time.Millisecond)
	from, to := timeIsSearchPeriod(&find.FindQuery{CalendarStartTime: &middle, CalendarEndTime: &second})
	if !from.Equal(second) {
		t.Errorf("始まり = %v, want %v", from, second)
	}
	if to.Before(middle) || !to.Before(second.Add(time.Second)) {
		t.Errorf("終わり = %v, want %v の秒の終わり", to, second)
	}
}
