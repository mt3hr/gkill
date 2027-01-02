package api

import (
	"context"
	"database/sql"
	"fmt"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

func newCachedTagRepForPlanTest(t *testing.T) reps.TagRepository {
	t.Helper()
	cacheDB, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	// ":memory:" は接続ごとに別の DB になるので1本にそろえる
	cacheDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = cacheDB.Close() })
	rep, err := reps.NewTagRepositoryCachedSQLite3Impl(context.Background(), reps.TagRepositories{}, cacheDB, &sync.RWMutex{}, "TAG_PLAN_TEST")
	if err != nil {
		t.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
	}
	return rep
}

// 付け先から引けない rep（キャッシュを使わない設定の rep）の代わり。
type tagRepWithoutLookup struct{ reps.TagRepository }

func TestPlanTagCollection(t *testing.T) {
	cached := reps.TagRepositories{newCachedTagRepForPlanTest(t)}
	at := time.Date(2024, 1, 1, 9, 0, 0, 0, time.Local)
	manyNames := []string{}
	for i := range maxTagNamesForSQLFilter + 1 {
		manyNames = append(manyNames, fmt.Sprintf("Tag%02d", i))
	}
	for _, tt := range []struct {
		name              string
		query             find.FindQuery
		tagReps           reps.TagRepositories
		isNeeded          bool
		readsAllTags      bool
		isAfterMainSearch bool
		canNarrow         bool
	}{
		{"タグの条件なし", find.FindQuery{}, cached, false, false, false, false},
		{"空のタグ条件", find.FindQuery{Tags: []string{}}, cached, true, false, false, true},
		{"名前が少ない", find.FindQuery{Tags: []string{"TagA"}}, cached, true, false, false, true},
		{"非表示タグだけ", find.FindQuery{HideTags: []string{"TagA"}}, cached, true, false, false, false},
		{"上限ちょうどの名前", find.FindQuery{Tags: manyNames[1:]}, cached, true, false, false, true},
		{"上限より1つ多い名前", find.FindQuery{Tags: manyNames}, cached, true, true, true, false},
		{"非表示タグと合わせて上限より多い", find.FindQuery{Tags: manyNames[1:], HideTags: []string{"TagA"}}, cached, true, true, true, false},
		{"非表示タグだけで上限より多い", find.FindQuery{HideTags: manyNames}, cached, true, true, true, false},
		{"タグなし", find.FindQuery{Tags: []string{NoTags}}, cached, true, true, true, false},
		{"名前と打刻の語", find.FindQuery{Tags: []string{"TagA"}, TimeIsWords: []string{"word"}}, cached, true, false, false, true},
		{"タグなしと打刻の語", find.FindQuery{Tags: []string{NoTags}, TimeIsWords: []string{"word"}}, cached, true, true, false, false},
		{"打刻のタグなし", find.FindQuery{TimeIsWords: []string{"word"}, TimeIsTags: []string{NoTags}}, cached, true, true, false, false},
		{"付け先から引けない", find.FindQuery{Tags: []string{NoTags}}, reps.TagRepositories{cached[0], tagRepWithoutLookup{cached[0]}}, true, true, false, false},
		{"語あり", find.FindQuery{Tags: []string{"TagA"}, Words: []string{"word"}}, cached, true, false, false, false},
		{"除外語あり", find.FindQuery{Tags: []string{"TagA"}, NotWords: []string{"word"}}, cached, true, false, false, false},
		{"期間の始まりあり", find.FindQuery{Tags: []string{"TagA"}, CalendarStartTime: &at}, cached, true, false, false, false},
		{"期間の終わりあり", find.FindQuery{Tags: []string{"TagA"}, CalendarEndTime: &at}, cached, true, false, false, false},
		{"時間帯あり", find.FindQuery{Tags: []string{"TagA"}, PeriodOfTimeWeekOfDays: []find.WeekOfDays{find.SunDay}}, cached, true, false, false, false},
		{"mi", find.FindQuery{Tags: []string{"TagA"}, ForMi: true}, cached, true, false, false, false},
		{"その時刻に動いていた打刻", find.FindQuery{Tags: []string{"TagA"}, PlayingTime: &at}, cached, true, false, false, false},
	} {
		plan := planTagCollection(&tt.query, tt.tagReps)
		got := []bool{plan.isNeeded(), plan.readsAllTags, plan.isAfterMainSearch, plan.canNarrowMainSearch}
		want := []bool{tt.isNeeded, tt.readsAllTags, tt.isAfterMainSearch, tt.canNarrow}
		if !slices.Equal(got, want) {
			t.Errorf("%s: isNeeded, readsAllTags, isAfterMainSearch, canNarrowMainSearch = %v, want %v", tt.name, got, want)
		}
	}
}

// 打刻だけを選ぶときは、付け先から引けるなら、名前の数によらず Go で比べる。
// 名前が少ないときだけ SQL に渡すと、プラグインのタグの名前を gkill で変えたとき、記録の検索と違う打刻を選ぶ。
func TestTagCollectionPlan_ForTimeIs(t *testing.T) {
	lookupable := reps.TagRepositories{}
	notLookupable := reps.TagRepositories{tagRepWithoutLookup{}}
	query := &find.FindQuery{TimeIsWords: []string{"word"}, HideTags: []string{"TagA"}}
	if plan := planTagCollection(query, lookupable).forTimeIs(lookupable); !plan.readsAllTags || !plan.isAfterMainSearch {
		t.Errorf("付け先から引ける: %+v", plan)
	}
	if plan := planTagCollection(query, notLookupable).forTimeIs(notLookupable); plan.readsAllTags || plan.isAfterMainSearch {
		t.Errorf("付け先から引けない: %+v", plan)
	}
}

// 本検索で調べる記録を、名前が一致したタグの付け先だけにする。もとの条件は書き換えない。
func TestNarrowMainQuery(t *testing.T) {
	tagsOf := func(count int) map[string]reps.Tag {
		tags := map[string]reps.Tag{}
		for i := range count {
			// 1つの記録に同じ条件のタグが2つ付いていても、記録は1件と数える
			for _, name := range []string{"TagA", "TagB"} {
				id := fmt.Sprintf("%s-%d", name, i)
				tags[id] = reps.Tag{ID: id, TargetID: fmt.Sprintf("kyou-%d", i), Tag: name}
			}
		}
		return tags
	}
	plan := tagCollectionPlan{canNarrowMainSearch: true}
	for _, tt := range []struct {
		name string
		plan tagCollectionPlan
		ids  []string
		tags map[string]reps.Tag
		want []string // nil は、狭めずにもとの条件のまま渡すこと
	}{
		{"付け先だけにする", plan, nil, tagsOf(2), []string{"kyou-0", "kyou-1"}},
		{"もとの ID の指定も残す", plan, []string{"kyou-1", "kyou-9"}, tagsOf(2), []string{"kyou-1"}},
		{"もとから1件だけの指定", plan, []string{"kyou-1"}, tagsOf(2), []string{"kyou-1"}},
		{"タグが無ければ0件", plan, nil, nil, []string{}},
		{"狭めてはいけない検索", tagCollectionPlan{}, nil, tagsOf(2), nil},
		{"上限より1件多い", plan, nil, tagsOf(maxTagTargetsToNarrowMainSearch + 1), nil},
	} {
		query := &find.FindQuery{Tags: []string{"TagA", "TagB"}, IDs: tt.ids}
		got := tt.plan.narrowMainQuery(query, tt.tags)
		if tt.want == nil {
			if got != query {
				t.Errorf("%s: 狭めている（%d件）", tt.name, len(got.IDs))
			}
			continue
		}
		slices.Sort(got.IDs)
		if got.IDs == nil || !slices.Equal(got.IDs, tt.want) {
			t.Errorf("%s: IDs = %#v, want %#v", tt.name, got.IDs, tt.want)
		}
		if got == query || !slices.Equal(query.IDs, tt.ids) || query.IsIDsNarrowedByTags {
			t.Errorf("%s: もとの条件を書き換えている", tt.name)
		}
		if want := len(tt.ids) != 1; got.IsIDsNarrowedByTags != want {
			t.Errorf("%s: IsIDsNarrowedByTags = %v, want %v", tt.name, got.IsIDsNarrowedByTags, want)
		}
	}
	if got := plan.narrowMainQuery(&find.FindQuery{}, tagsOf(maxTagTargetsToNarrowMainSearch)); len(got.IDs) != maxTagTargetsToNarrowMainSearch {
		t.Errorf("上限ちょうど: %d件, want %d件", len(got.IDs), maxTagTargetsToNarrowMainSearch)
	}
}

// 残った記録が少なければ全部のタグは読まず、多ければ全部読む。どちらでも、残った記録に付いたタグは同じ。
func TestCollectTagsForFilter_ReadsOnlyTagsOfRemainingKyous(t *testing.T) {
	ctx := context.Background()
	tagRep := newCachedTagRepForPlanTest(t)
	at := time.Date(2024, 1, 1, 9, 0, 0, 0, time.Local)
	for i := range 40 {
		if err := tagRep.AddTagInfo(ctx, reps.Tag{
			ID: fmt.Sprintf("tag-%02d", i), TargetID: fmt.Sprintf("kyou-%02d", i), Tag: []string{"TagA", "TagB"}[i%2],
			RelatedTime: at, CreateTime: at, UpdateTime: at,
		}); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	repositories := &reps.GkillRepositories{TagReps: reps.TagRepositories{tagRep}}
	query := &find.FindQuery{Tags: []string{NoTags, "TagA"}, HideTags: []string{"TagB"}}

	for remainingCount, wantReadCount := range map[int]int{0: 0, 1: 0, 10: 0, 11: 1, 40: 1} {
		findCtx := &FindKyouContext{
			DisableLatestDataRepositoryCache: true,
			ParsedFindQuery:                  query,
			Repositories:                     repositories,
			MatchTags:                        map[string]reps.Tag{},
			AllHideTagsWhenUnchecked:         map[string]reps.Tag{},
			RelatedTagIDs:                    map[string]struct{}{},
			MatchKyousCurrent:                map[string][]reps.Kyou{},
		}
		for i := range remainingCount {
			id := fmt.Sprintf("kyou-%02d", i)
			findCtx.MatchKyousCurrent[id] = []reps.Kyou{{ID: id}}
		}
		readCount := 0
		_, err := (&FindFilter{}).collectTagsForFilter(ctx, findCtx, planTagCollection(query, repositories.TagReps), func() ([]reps.TagRef, error) {
			readCount++
			return findAllLatestTagRefs(ctx, repositories.TagReps)
		})
		if err != nil {
			t.Fatalf("collectTagsForFilter: %v", err)
		}
		if readCount != wantReadCount {
			t.Errorf("残り%d件: 全部のタグを%d回読んだ, want %d回", remainingCount, readCount, wantReadCount)
		}
		for i := range remainingCount {
			kyouID, tagID := fmt.Sprintf("kyou-%02d", i), fmt.Sprintf("tag-%02d", i)
			_, isRelated := findCtx.RelatedTagIDs[kyouID]
			_, isMatched := findCtx.MatchTags[tagID]
			_, isHidden := findCtx.AllHideTagsWhenUnchecked[tagID]
			if !isRelated || isMatched != (i%2 == 0) || isHidden != (i%2 == 1) {
				t.Errorf("残り%d件: %s のタグが違う: タグあり = %v, 名前が一致 = %v, 非表示 = %v", remainingCount, kyouID, isRelated, isMatched, isHidden)
			}
		}
		if remainingCount == 0 && len(findCtx.RelatedTagIDs) != 0 {
			t.Error("残りが0件なのにタグを読んだ")
		}
	}
}
