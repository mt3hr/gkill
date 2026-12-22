package reps

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// 必要な列だけを読む処理が、15列すべてを読む FindTags・GetAllTags と同じタグを返すことのテスト。
// ずれてもエラーは出ず、タグの絞り込みとタグ名の一覧だけが変わる。

// newTagRefTestRepos は、キャッシュ rep とキャッシュを使わない rep を1つずつ作り、
// 名前の変更・削除・同じ秒の2つのバージョンを混ぜたタグを両方に入れる（乱数の種は固定）。
func newTagRefTestRepos(t *testing.T) (cached TagRepository, raw TagRepository) {
	t.Helper()
	ctx := context.Background()
	cacheDB := openBenchMemoryDB(t)
	// ":memory:" は接続ごとに別の DB になるので1本にそろえる
	cacheDB.SetMaxOpenConns(1)
	cached, err := NewTagRepositoryCachedSQLite3Impl(ctx, newTempTagRepo(t), cacheDB, &sync.RWMutex{}, "TAG_REF_TEST")
	if err != nil {
		t.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
	}
	raw = newTempTagRepo(t)

	random := rand.New(rand.NewPCG(1, 2))
	for i := range 80 {
		id := fmt.Sprintf("tag-%02d", i)
		for version := range 1 + random.IntN(3) {
			tag := makeTag(id, fmt.Sprintf("target-%02d", random.IntN(20)), fmt.Sprintf("Tag%02d-%d", random.IntN(10), version))
			tag.IsDeleted = random.IntN(5) == 0
			tag.RelatedTime = testTime().Add(time.Duration(random.IntN(3)) * time.Hour)
			// 0〜2秒のどれかなので、同じ秒の2つのバージョンもできる。rep ごとに偶数と奇数の秒へ分けて、
			// rep をまたいで同じ秒にはしない（その場合にどちらが残るかは、以前から決まっていない）
			second := 2 * random.IntN(3)
			rep := cached
			if random.IntN(3) == 0 {
				rep, second = raw, second+1
			}
			tag.UpdateTime = testTime().Add(time.Duration(second) * time.Second)
			if err := rep.AddTagInfo(ctx, tag); err != nil {
				t.Fatalf("AddTagInfo: %v", err)
			}
		}
	}
	return cached, raw
}

// 並びまで同じこと。同じ秒の2つのバージョンは両方が返り、受け取る側は先に来たほうを残す。
func TestFindLatestTagRefs_SameRowsAndOrderAsFindTags(t *testing.T) {
	ctx := context.Background()
	cached, raw := newTagRefTestRepos(t)
	if _, ok := cached.(latestTagRefsFinder); !ok {
		t.Fatal("キャッシュ rep が必要な列だけを読む処理を実装していない")
	}
	for name, rep := range map[string]TagRepository{"キャッシュ rep": cached, "キャッシュを使わない rep": raw} {
		tags, err := rep.FindTags(ctx, &find.FindQuery{OnlyLatestData: true})
		if err != nil {
			t.Fatalf("%s: FindTags: %v", name, err)
		}
		refs, err := FindLatestTagRefs(ctx, rep)
		if err != nil {
			t.Fatalf("%s: FindLatestTagRefs: %v", name, err)
		}
		if want := tagRefsOf(tags); !reflect.DeepEqual(refs, want) {
			t.Errorf("%s: FindTags と違う\n got = %v\nwant = %v", name, refs, want)
		}
		ids := map[string]struct{}{}
		for _, ref := range refs {
			ids[ref.ID] = struct{}{}
		}
		if len(ids) == 0 || len(ids) == len(refs) {
			t.Errorf("%s: 同じ秒の2つのバージョンを持つタグが無い（テストの前提が崩れている）", name)
		}
	}
}

// タグ名の一覧が、全部の列を読んでいたときと同じこと（rep をまたぐ名前の変更と削除を含む）。
func TestGetAllTagNames_SameNamesAsGetAllTags(t *testing.T) {
	ctx := context.Background()
	cached, raw := newTagRefTestRepos(t)
	for name, tagReps := range map[string]TagRepositories{
		"キャッシュ rep だけ":           {cached},
		"キャッシュを使わない rep だけ":      {raw},
		"両方（キャッシュ rep とほかの rep）": {cached, raw},
	} {
		tags, err := tagReps.GetAllTags(ctx)
		if err != nil {
			t.Fatalf("%s: GetAllTags: %v", name, err)
		}
		want := []string{}
		for _, tag := range tags {
			want = append(want, tag.Tag)
		}
		slices.Sort(want)
		want = slices.Compact(want)

		got, err := tagReps.GetAllTagNames(ctx)
		if err != nil {
			t.Fatalf("%s: GetAllTagNames: %v", name, err)
		}
		slices.Sort(got)
		if len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: GetAllTagNames = %v, want %v", name, got, want)
		}
	}
}

// プラグインのタグも、必要な列だけを読む経路に入る。
func TestFindLatestTagRefs_PluginTags(t *testing.T) {
	ctx := context.Background()
	fake := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	adapters := NewPluginTypedRepositories(fake.rep)
	if err := fake.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	tags, err := adapters.Tag.FindTags(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil {
		t.Fatalf("FindTags: %v", err)
	}
	refs, err := FindLatestTagRefs(ctx, adapters.Tag)
	if err != nil {
		t.Fatalf("FindLatestTagRefs: %v", err)
	}
	byID := func(a, b TagRef) int { return cmp.Compare(a.ID, b.ID) }
	want := tagRefsOf(tags)
	slices.SortFunc(want, byID)
	slices.SortFunc(refs, byID)
	if !reflect.DeepEqual(refs, want) {
		t.Errorf("プラグインのタグ = %v, want %v", refs, want)
	}
}
