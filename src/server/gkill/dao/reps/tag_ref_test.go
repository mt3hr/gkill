package reps

import (
	"cmp"
	"context"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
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

// HasLiveTagNamed が true と答えた名前は、タグ名の一覧にも必ずある（逆は言えない）。
func TestHasLiveTagNamed_TrueOnlyWhenListed(t *testing.T) {
	ctx := context.Background()
	cached, raw := newTagRefTestRepos(t)
	for name, tagReps := range map[string]TagRepositories{
		"キャッシュ rep だけ":           {cached},
		"キャッシュを使わない rep だけ":      {raw},
		"両方（キャッシュ rep とほかの rep）": {cached, raw},
	} {
		tagNames, err := tagReps.GetAllTagNames(ctx)
		if err != nil {
			t.Fatalf("%s: GetAllTagNames: %v", name, err)
		}
		listed := map[string]bool{}
		for _, tagName := range tagNames {
			listed[strings.ToLower(tagName)] = true
		}
		// newTagRefTestRepos が付けうる名前の全部（大文字にしたもの）と、タグの ID
		asked := []string{"tag-00", "tag-01", ""}
		for i := range 10 {
			for version := range 3 {
				asked = append(asked, fmt.Sprintf("TAG%02d-%d", i, version))
			}
		}
		confirmed, notListed := 0, 0
		for _, tagName := range asked {
			got, err := tagReps.HasLiveTagNamed(ctx, tagName)
			if err != nil {
				t.Fatalf("%s: HasLiveTagNamed(%q): %v", name, tagName, err)
			}
			isListed := listed[strings.ToLower(tagName)]
			if got && !isListed {
				t.Errorf("%s: %q は一覧に無いのに、あると答えた", name, tagName)
			}
			if got {
				confirmed++
			}
			if !isListed {
				notListed++
			}
		}
		if confirmed == 0 || notListed <= 3 {
			t.Errorf("%s: テストの前提が違う: あると答えた = %d, 一覧に無い = %d（テストの値）", name, confirmed, notListed)
		}
	}
}

// プラグインのタグ。gkill 側で名前を変えたら、プラグインに残っている前の名前を「ある」と答えない。
func TestHasLiveTagNamed_PluginTags(t *testing.T) {
	ctx := context.Background()
	fake := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	adapters := NewPluginTypedRepositories(fake.rep)
	if err := fake.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	pluginTags, err := adapters.Tag.GetAllTags(ctx)
	if err != nil || len(pluginTags) == 0 {
		t.Fatalf("テストの前提が違う: プラグインのタグ = %d件, err = %v", len(pluginTags), err)
	}
	cached, _ := newTagRefTestRepos(t)
	tagReps := TagRepositories{cached, adapters.Tag}
	check := func(tagName string, want bool) {
		t.Helper()
		got, err := tagReps.HasLiveTagNamed(ctx, tagName)
		if err != nil || got != want {
			t.Errorf("HasLiveTagNamed(%q) = %v, err = %v, want %v", tagName, got, err, want)
		}
	}
	oldName := pluginTags[0].Tag
	check(oldName, true)
	for _, tag := range pluginTags {
		if tag.Tag != oldName {
			continue
		}
		tag.Tag, tag.UpdateTime = "gkill で付けた名前", tag.UpdateTime.Add(time.Hour)
		if err := cached.AddTagInfo(ctx, tag); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	check(oldName, false)
	check("gkill で付けた名前", true)
}

// 名前の索引で引き、件数を限り、前の名前と消したタグを候補に入れないこと。
func TestFindLiveTagIDsByName(t *testing.T) {
	ctx := context.Background()
	repo, cacheDB := newTagLowerIndexTestRepo(t)
	plan := explainQueryPlan(t, cacheDB, liveTagIDsByNameSQL(repo.dbName), "TagA", 1)
	if !strings.Contains(plan, "INDEX_"+tagLowerIndexTestTable+"_LOWER_TAG") || strings.Contains(plan, "SCAN") {
		t.Errorf("実行計画が名前の索引を使っていない（索引の式と SQL の式がずれている可能性）: %s", plan)
	}

	renamed := makeTag("tag-0001", "target-0001", "TagRenamed")
	renamed.UpdateTime = renamed.UpdateTime.Add(time.Hour)
	deleted := makeTag("tag-0002", "target-0002", "taga")
	deleted.UpdateTime, deleted.IsDeleted = deleted.UpdateTime.Add(time.Hour), true
	for _, tag := range []Tag{renamed, deleted} {
		if err := repo.AddTagInfo(ctx, tag); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	if ids, err := repo.findLiveTagIDsByName(ctx, "TagA", 10); err != nil || !slices.Equal(ids, []string{"tag-0003"}) {
		t.Errorf("TagA の候補 = %v, err = %v, want [tag-0003]", ids, err)
	}
	for i := range 5 {
		if err := repo.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-many-%d", i), "target-many", "TagMany")); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	if ids, err := repo.findLiveTagIDsByName(ctx, "tagmany", 3); err != nil || len(ids) != 3 {
		t.Errorf("上限3件（テストの値）で %d件, err = %v", len(ids), err)
	}
}
