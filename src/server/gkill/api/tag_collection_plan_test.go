package api

import (
	"context"
	"database/sql"
	"fmt"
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
	}{
		{"タグの条件なし", find.FindQuery{}, cached, false, false, false},
		{"空のタグ条件", find.FindQuery{Tags: []string{}}, cached, true, false, false},
		{"名前が少ない", find.FindQuery{Tags: []string{"TagA"}}, cached, true, false, false},
		{"非表示タグだけ", find.FindQuery{HideTags: []string{"TagA"}}, cached, true, false, false},
		{"上限ちょうどの名前", find.FindQuery{Tags: manyNames[1:]}, cached, true, false, false},
		{"上限より1つ多い名前", find.FindQuery{Tags: manyNames}, cached, true, true, true},
		{"非表示タグと合わせて上限より多い", find.FindQuery{Tags: manyNames[1:], HideTags: []string{"TagA"}}, cached, true, true, true},
		{"非表示タグだけで上限より多い", find.FindQuery{HideTags: manyNames}, cached, true, true, true},
		{"タグなし", find.FindQuery{Tags: []string{NoTags}}, cached, true, true, true},
		{"タグなしと打刻の語", find.FindQuery{Tags: []string{NoTags}, TimeIsWords: []string{"word"}}, cached, true, true, false},
		{"打刻のタグなし", find.FindQuery{TimeIsWords: []string{"word"}, TimeIsTags: []string{NoTags}}, cached, true, true, false},
		{"付け先から引けない", find.FindQuery{Tags: []string{NoTags}}, reps.TagRepositories{cached[0], tagRepWithoutLookup{cached[0]}}, true, true, false},
	} {
		plan := planTagCollection(&tt.query, tt.tagReps)
		if plan.isNeeded() != tt.isNeeded || plan.readsAllTags != tt.readsAllTags || plan.isAfterMainSearch != tt.isAfterMainSearch {
			t.Errorf("%s: isNeeded = %v, readsAllTags = %v, isAfterMainSearch = %v, want %v, %v, %v", tt.name,
				plan.isNeeded(), plan.readsAllTags, plan.isAfterMainSearch, tt.isNeeded, tt.readsAllTags, tt.isAfterMainSearch)
		}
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
