package reps

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// タグ名の一覧を名前ごとに引いて作っても、全部のタグを読んで作ったときと同じになることのテスト。
// ずれてもエラーは出ず、画面の候補に名前が足りない・余るだけになる。

// namesByReadingAllTags は、全部のタグを読んで作った一覧です（以前の作り方）。
func namesByReadingAllTags(t *testing.T, tagReps TagRepositories, isCounted func(targetID string) bool) []string {
	t.Helper()
	refs, err := tagReps.latestTagRefs(context.Background())
	if err != nil {
		t.Fatalf("latestTagRefs: %v", err)
	}
	names := []string{}
	for _, ref := range refs {
		if isCounted(ref.TargetID) {
			names = append(names, ref.Tag)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func liveTagNamesOf(t *testing.T, tagReps TagRepositories, isCounted func(targetID string) bool) []string {
	t.Helper()
	if _, ok := tagReps.liveTagNamesFinders(); !ok {
		t.Fatal("名前ごとに引けない rep が混ざっている（全部を読む処理とだけ比べることになる）")
	}
	names, err := tagReps.liveTagNames(context.Background(), isCounted)
	if err != nil {
		t.Fatalf("liveTagNames: %v", err)
	}
	return names
}

// 名前の変更・削除・同じ秒の2つのバージョン・大文字と小文字だけが違う名前・付け先の変更を、
// 2つのキャッシュ rep にまたがって混ぜ、付け先の消し方を変えながら比べる（乱数の種は固定）。
func TestLiveTagNames_SameAsReadingAllTags(t *testing.T) {
	ctx := context.Background()
	names := []string{"TagA", "taga", "TAGA", "タグ", "ＴＡＧ", "ｔａｇ", "", "tag b", "TagC", "TagD"}
	for seed := range 30 {
		random := rand.New(rand.NewPCG(uint64(seed), 1))
		first := newCachedTagRepoForTargetTest(t, fmt.Sprintf("LIVE_NAMES_A_%d", seed))
		second := newCachedTagRepoForTargetTest(t, fmt.Sprintf("LIVE_NAMES_B_%d", seed))
		for i := range 40 {
			for range 1 + random.IntN(4) {
				tag := makeTag(fmt.Sprintf("tag-%02d", i), fmt.Sprintf("target-%02d", random.IntN(12)), names[random.IntN(len(names))])
				tag.IsDeleted = random.IntN(4) == 0
				tag.RelatedTime = testTime().Add(time.Duration(random.IntN(3)) * time.Hour)
				// 幅を小さくして、rep の中でも rep をまたいでも同じ秒を作る
				tag.UpdateTime = testTime().Add(time.Duration(random.IntN(3)) * time.Second)
				rep := []TagRepository{first, second}[random.IntN(2)]
				if err := rep.AddTagInfo(ctx, tag); err != nil {
					t.Fatalf("AddTagInfo: %v", err)
				}
			}
		}
		for _, deletedCount := range []int{0, 6, 11, 12} {
			isCounted := func(targetID string) bool { return targetID >= fmt.Sprintf("target-%02d", deletedCount) }
			for label, tagReps := range map[string]TagRepositories{
				"1つの rep": {first}, "2つの rep": {first, second}, "逆の順": {second, first},
			} {
				want := namesByReadingAllTags(t, tagReps, isCounted)
				if got := liveTagNamesOf(t, tagReps, isCounted); !slices.Equal(got, want) {
					t.Errorf("seed=%d %s 消した付け先=%d: got %q, want %q", seed, label, deletedCount, got, want)
				}
				if deletedCount == 12 && len(want) != 0 {
					t.Errorf("seed=%d %s: 付け先を全部消したのに名前が残っている %q", seed, label, want)
				}
			}
		}
	}
}

// 付け先が消されたタグが先に並んでいても、後ろにある1件まで読む。1回に読む数の境目も確かめる。
func TestLiveTagNames_ReadsUntilLiveTagIsFound(t *testing.T) {
	ctx := context.Background()
	for _, deadCount := range []int{0, 1, firstLiveTagRead - 1, firstLiveTagRead, firstLiveTagRead + 1, firstLiveTagRead*liveTagReadGrowth - 1, firstLiveTagRead * liveTagReadGrowth, 300} {
		rep := newCachedTagRepoForTargetTest(t, fmt.Sprintf("LIVE_NAMES_DEEP_%d", deadCount))
		for i := range deadCount {
			if err := rep.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-dead-%03d", i), "target-dead", "TagA")); err != nil {
				t.Fatalf("AddTagInfo: %v", err)
			}
			if err := rep.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-dead-only-%03d", i), "target-dead", "TagB")); err != nil {
				t.Fatalf("AddTagInfo: %v", err)
			}
		}
		if err := rep.AddTagInfo(ctx, makeTag("tag-live", "target-live", "TagA")); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
		got := liveTagNamesOf(t, TagRepositories{rep}, func(targetID string) bool { return targetID == "target-live" })
		if !slices.Equal(got, []string{"TagA"}) {
			t.Errorf("付け先を消したタグが%d件: got %q, want [TagA]", deadCount, got)
		}
	}
}

// 1件見つかった名前は、それ以上読まない（読むと、全部のタグを読むのと変わらなくなる）。
func TestLiveTagNames_StopsAtFirstLiveTag(t *testing.T) {
	rep := newCachedTagRepoForTargetTest(t, "LIVE_NAMES_STOP")
	seedTagTableForBench(t, rep.cachedDB, rep.dbName, 5000)
	calls := 0
	names, err := rep.liveTagNames(context.Background(), func(TagRef) (bool, error) { calls++; return true, nil })
	if err != nil {
		t.Fatalf("liveTagNames: %v", err)
	}
	if len(names) != 200 || calls != len(names) {
		t.Errorf("名前 %d 個に対して %d 件を確かめた（1つの名前につき1件のはず。コード由来の合成データ）", len(names), calls)
	}
}

// プラグインが付けたタグを gkill で直した・消したときは、gkill のほうの新しいバージョンで決まる。
func TestLiveTagNames_PluginTagsEditedInGkill(t *testing.T) {
	ctx := context.Background()
	fake := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	plugin := NewPluginTypedRepositories(fake.rep).Tag
	if err := fake.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	pluginTags, err := plugin.FindTags(ctx, &find.FindQuery{OnlyLatestData: true})
	if err != nil || len(pluginTags) == 0 {
		t.Fatalf("プラグインのタグが無い: %v %v", pluginTags, err)
	}
	isAny := func(string) bool { return true }

	for label, edit := range map[string]func(tag *Tag){
		"名前を変えた":          func(tag *Tag) { tag.Tag = "直した名前"; tag.UpdateTime = tag.UpdateTime.Add(time.Hour) },
		"消した":             func(tag *Tag) { tag.IsDeleted = true; tag.UpdateTime = tag.UpdateTime.Add(time.Hour) },
		"古いバージョンがある":      func(tag *Tag) { tag.Tag = "古い名前"; tag.UpdateTime = tag.UpdateTime.Add(-time.Hour) },
		"同じ更新時刻のバージョンがある": func(tag *Tag) { tag.Tag = "同じ時刻の名前" },
	} {
		t.Run(label, func(t *testing.T) {
			cached := newCachedTagRepoForTargetTest(t, "LIVE_NAMES_PLUGIN")
			for _, tag := range pluginTags {
				edit(&tag)
				if err := cached.AddTagInfo(ctx, tag); err != nil {
					t.Fatalf("AddTagInfo: %v", err)
				}
			}
			for _, tagReps := range []TagRepositories{{cached, plugin}, {plugin, cached}} {
				want := namesByReadingAllTags(t, tagReps, isAny)
				if got := liveTagNamesOf(t, tagReps, isAny); !slices.Equal(got, want) {
					t.Errorf("got %q, want %q", got, want)
				}
			}
		})
	}
}

// プラグインの同じ名前のタグも、付け先が生きているものが1つ見つかるまで調べる。
func TestLiveTagNames_PluginTagsWithSameName(t *testing.T) {
	tags := map[string]Tag{}
	for i := range 20 {
		targetID := "target-dead"
		if i == 0 {
			targetID = "target-live"
		}
		tags[fmt.Sprintf("a-%02d", i)] = makeTag(fmt.Sprintf("a-%02d", i), targetID, "TagA")
		tags[fmt.Sprintf("b-%02d", i)] = makeTag(fmt.Sprintf("b-%02d", i), "target-dead", "TagB")
	}
	index := &PluginTypedIndex{}
	index.snapshot.Store(&pluginIndexSnapshot{ok: true, builtAt: time.Now(), tagsByID: tags})
	plugin := &pluginTagRepositoryImpl{pluginAdapterBase{index: index}}
	// map を読む順は毎回変わるので、くり返す
	for range 20 {
		if got := liveTagNamesOf(t, TagRepositories{plugin}, func(targetID string) bool { return targetID == "target-live" }); !slices.Equal(got, []string{"TagA"}) {
			t.Fatalf("got %q, want [TagA]", got)
		}
	}
}

// 名前ごとに引けない rep（キャッシュを使わない設定）が1つでもあれば、全部を読む作り方に戻る。
func TestLiveTagNames_ReadsAllTagsForRepWithoutLookup(t *testing.T) {
	cached, raw := newTagRefTestRepos(t)
	isCounted := func(targetID string) bool { return targetID >= "target-10" }
	for label, tagReps := range map[string]TagRepositories{"キャッシュを使わない rep だけ": {raw}, "両方": {cached, raw}} {
		want := namesByReadingAllTags(t, tagReps, isCounted)
		got, err := tagReps.liveTagNames(context.Background(), isCounted)
		if err != nil || len(want) == 0 || !slices.Equal(got, want) {
			t.Errorf("%s: got %q (%v), want %q", label, got, err, want)
		}
	}
}

// 読めなかったときに、足りない一覧をそのまま返さない。
func TestLiveTagNames_ReturnsReadErrors(t *testing.T) {
	ctx := context.Background()
	rep := newCachedTagRepoForTargetTest(t, "LIVE_NAMES_ERROR")
	if err := rep.AddTagInfo(ctx, makeTag("tag-1", "target-1", "TagA")); err != nil {
		t.Fatalf("AddTagInfo: %v", err)
	}
	wantErr := errors.New("読めない")
	if names, err := rep.liveTagNames(ctx, func(TagRef) (bool, error) { return false, wantErr }); !errors.Is(err, wantErr) {
		t.Errorf("確かめる処理の失敗: names=%q err=%v", names, err)
	}
	failing := failingTagRefLookup{tagRepositoryCachedSQLite3Impl: rep, byIDErr: wantErr}
	for _, tagReps := range []TagRepositories{{rep, failing}, {failing, rep}} {
		if names, err := tagReps.liveTagNames(ctx, func(string) bool { return true }); !errors.Is(err, wantErr) {
			t.Errorf("ほかの rep を読めない: names=%q err=%v", names, err)
		}
	}
	if err := rep.cachedDB.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if names, err := (TagRepositories{rep}).liveTagNames(ctx, func(string) bool { return true }); err == nil {
		t.Errorf("DB を読めないのにエラーにならない: %q", names)
	}
}

// 付け先が消されたかはアドレス表で決まり、表に無い付け先は消されていないものとして扱う。
func TestGkillRepositoriesGetAllTagNames_SameAsReadingAllTags(t *testing.T) {
	ctx := context.Background()
	repositories := newIDsSemanticsRepositories(t)
	repositories.TagReps = TagRepositories{newCachedTagRepoForTargetTest(t, "LIVE_NAMES_ADDRESS")}
	isDeleted := map[string]bool{}
	for i := range 30 {
		targetID := fmt.Sprintf("target-%02d", i%20)
		if err := repositories.TagReps[0].AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-%02d", i), targetID, fmt.Sprintf("Tag%02d", i%25))); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
		// 3つに1つは表に載せない
		if i%20%3 != 0 {
			isDeleted[targetID] = i%20%3 == 1
			repositories.SetLatestDataRepositoryAddress(targetID, gkill_cache.LatestDataRepositoryAddress{TargetID: targetID, IsDeleted: isDeleted[targetID]})
		}
	}
	got, err := repositories.GetAllTagNames(ctx)
	if err != nil {
		t.Fatalf("GetAllTagNames: %v", err)
	}
	want := namesByReadingAllTags(t, repositories.TagReps, func(targetID string) bool { return !isDeleted[targetID] })
	all := namesByReadingAllTags(t, repositories.TagReps, func(string) bool { return true })
	if !slices.Equal(got, want) || len(want) == 0 || len(want) == len(all) {
		t.Errorf("got %q, want %q（全部は %q）", got, want, all)
	}
}

// 名前から引く SQL が索引を使う。使わないと、エラーも出ないまま名前の数だけ全行を調べる。
func TestLatestTagRefsNamedSQL_UsesIndexes(t *testing.T) {
	rep := newCachedTagRepoForTargetTest(t, "LIVE_NAMES_PLAN")
	seedTagTableForBench(t, rep.cachedDB, rep.dbName, 5000)
	for _, isAnalyzed := range []bool{false, true} {
		if isAnalyzed {
			if _, err := rep.cachedDB.Exec("ANALYZE"); err != nil {
				t.Fatalf("ANALYZE: %v", err)
			}
		}
		plan := queryPlanOf(t, rep.cachedDB, latestTagRefsNamedSQL(rep.dbName), []any{"タグ001", "タグ001", firstLiveTagRead})
		if strings.Contains(plan, "SCAN") || strings.Contains(plan, "TEMP B-TREE") || !strings.Contains(plan, "SEARCH TAG1 USING INDEX INDEX_"+rep.dbName+"_LOWER_TAG") {
			t.Errorf("ANALYZE=%v: 名前の索引を使っていない\n%s", isAnalyzed, plan)
		}
	}
}

// 名前が200種類のとき、全部のタグを読む作り方と比べる。
func BenchmarkTagNames(b *testing.B) {
	ctx := context.Background()
	for _, tagCount := range []int{20_000, 200_000} {
		cacheDB := openBenchMemoryDB(b)
		cacheDB.SetMaxOpenConns(1)
		cached, err := NewTagRepositoryCachedSQLite3Impl(ctx, TagRepositories{}, cacheDB, &sync.RWMutex{}, "LIVE_NAMES_BENCH")
		if err != nil {
			b.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
		}
		rep := cached.(*tagRepositoryCachedSQLite3Impl)
		seedTagTableForBench(b, rep.cachedDB, rep.dbName, tagCount)
		if _, err := rep.cachedDB.Exec("ANALYZE"); err != nil {
			b.Fatalf("ANALYZE: %v", err)
		}
		b.Run(fmt.Sprintf("tags=%d/all", tagCount), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := (TagRepositories{rep}).latestTagRefs(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run(fmt.Sprintf("tags=%d/names", tagCount), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := (TagRepositories{rep}).liveTagNames(ctx, func(string) bool { return true }); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
