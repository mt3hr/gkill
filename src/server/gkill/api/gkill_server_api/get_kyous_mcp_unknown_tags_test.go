package gkill_server_api

// MCP の記録取得でタグを指定したときの「そんな名前のタグは無い」の警告のテスト。
//
// 警告のために毎回すべてのタグを読んでいたのを、名前ごとに索引で引く形にした。
// 変更前の判定（unknownTagWarningsFromFullList）をこのファイルに残し、警告が1文字も変わらないことを比べる。

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// unknownTagWarningsFromFullList は変更前の判定。名前が1つでもあれば全部のタグの一覧を読み、strings.ToLower で比べる。
func unknownTagWarningsFromFullList(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) []string {
	warnings := []string{}
	add := func(warning string) {
		if !slices.Contains(warnings, warning) {
			warnings = append(warnings, warning)
		}
	}
	query.Walk(func(path string, condition *find.FindQuery) {
		if len(condition.Tags)+len(condition.HideTags)+len(condition.TimeIsTags) == 0 {
			return
		}
		allTagNames, err := repositories.GetAllTagNamesIncludingDeletedTargets(ctx)
		if err != nil {
			add(fmt.Sprintf("could not validate tag names against the tag list: %v", err))
			return
		}
		knownTags := map[string]struct{}{}
		for _, tagName := range allTagNames {
			knownTags[strings.ToLower(tagName)] = struct{}{}
		}
		check := func(fieldName string, tagNames []string, allowNoTags bool) {
			for _, tagName := range tagNames {
				if allowNoTags && tagName == api.NoTags {
					continue
				}
				if _, ok := knownTags[strings.ToLower(tagName)]; !ok {
					add(fmt.Sprintf("unknown tag %q in %s (no tag with this name exists)", tagName, mcpQueryPath(path)+fieldName))
				}
			}
		}
		check(".tags", condition.Tags, true)
		check(".hide_tags", condition.HideTags, false)
		check(".timeis_tags", condition.TimeIsTags, true)
	})
	return warnings
}

// countingTagRep は、全部のタグの読み取りと名前での検索の回数を数えるテスト用の rep。失敗もさせられる。
//
// 包むと、キャッシュ rep だけが持つ読み方（必要な列だけ・件数を限る）は見えなくなり、GetAllTags と GetTagsByTagName で
// 読まれる。包まない rep での結果は unknownTagTestRepos.warnings が一緒に比べる。
type countingTagRep struct {
	reps.TagRepository
	m            sync.Mutex
	allTags      int
	byName       map[string]int
	allTagsErr   error
	byNameErr    error
	historiesErr error
}

func (c *countingTagRep) GetAllTags(ctx context.Context) ([]reps.Tag, error) {
	c.m.Lock()
	c.allTags++
	c.m.Unlock()
	if c.allTagsErr != nil {
		return nil, c.allTagsErr
	}
	return c.TagRepository.GetAllTags(ctx)
}

func (c *countingTagRep) GetTagsByTagName(ctx context.Context, tagName string) ([]reps.Tag, error) {
	c.m.Lock()
	c.byName[tagName]++
	c.m.Unlock()
	if c.byNameErr != nil {
		return nil, c.byNameErr
	}
	return c.TagRepository.GetTagsByTagName(ctx, tagName)
}

func (c *countingTagRep) GetTagHistories(ctx context.Context, id string) ([]reps.Tag, error) {
	if c.historiesErr != nil {
		return nil, c.historiesErr
	}
	return c.TagRepository.GetTagHistories(ctx, id)
}

// pluginLikeTagRep は、プラグインのタグの rep（dao/reps の pluginTagRepositoryImpl）と同じ答え方をするテスト用の rep。
// 名前は大文字と小文字を区別して比べ、1つの ID につき1つのバージョンだけを持つ。
type pluginLikeTagRep struct {
	reps.TagRepository // ほかの関数が呼ばれたら nil 参照で気付けるように、中身は入れない
	tagsByID           map[string]reps.Tag
}

func (p *pluginLikeTagRep) AddTagInfo(_ context.Context, tag reps.Tag) error {
	p.tagsByID[tag.ID] = tag
	return nil
}

func (p *pluginLikeTagRep) GetTag(_ context.Context, id string, _ *time.Time) (*reps.Tag, error) {
	tag, exist := p.tagsByID[id]
	if !exist {
		return nil, nil
	}
	return &tag, nil
}

func (p *pluginLikeTagRep) GetTagHistories(ctx context.Context, id string) ([]reps.Tag, error) {
	tag, _ := p.GetTag(ctx, id, nil)
	if tag == nil {
		return []reps.Tag{}, nil
	}
	return []reps.Tag{*tag}, nil
}

func (p *pluginLikeTagRep) GetTagsByTagName(_ context.Context, tagName string) ([]reps.Tag, error) {
	tags := []reps.Tag{}
	for _, tag := range p.tagsByID {
		if tag.Tag == tagName {
			tags = append(tags, tag)
		}
	}
	return tags, nil
}

func (p *pluginLikeTagRep) GetAllTags(_ context.Context) ([]reps.Tag, error) {
	tags := []reps.Tag{}
	for _, tag := range p.tagsByID {
		tags = append(tags, tag)
	}
	return tags, nil
}

// unknownTagTestRepos は、比べるための2つの GkillRepositories。中の rep は同じもの。
type unknownTagTestRepos struct {
	plain    *reps.GkillRepositories // 変更前の判定に渡す
	counting *reps.GkillRepositories // 今の判定に渡す。読み取りを数える
	// 記録先。キャッシュを使うときは main と other が同じキャッシュ rep になる
	main, other, plugin reps.TagRepository
}

// newUnknownTagTestRepos は、本番と同じ並び（キャッシュ rep か端末ごとの rep、その後ろにプラグイン）で rep を組み立てる。
func newUnknownTagTestRepos(tb testing.TB, cacheInMemory bool) *unknownTagTestRepos {
	tb.Helper()
	ctx := context.Background()
	openMemoryDB := func() *sql.DB {
		db, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			tb.Fatalf("open memory db: %v", err)
		}
		db.SetMaxOpenConns(1) // ":memory:" は接続ごとに別の DB になる
		tb.Cleanup(func() { _ = db.Close() })
		return db
	}
	newLeaf := func(name string) reps.TagRepository {
		rep, err := reps.NewTagRepositorySQLite3Impl(ctx, filepath.Join(tb.TempDir(), name+".db"), true)
		if err != nil {
			tb.Fatalf("NewTagRepositorySQLite3Impl: %v", err)
		}
		tb.Cleanup(func() { _ = rep.Close(ctx) })
		return rep
	}
	addrDAO, err := gkill_cache.NewLatestDataRepositoryAddressSQLite3Impl("testuser", openMemoryDB(), &sync.RWMutex{})
	if err != nil {
		tb.Fatalf("NewLatestDataRepositoryAddressSQLite3Impl: %v", err)
	}

	r := &unknownTagTestRepos{
		plain:    &reps.GkillRepositories{LatestDataRepositoryAddressDAO: addrDAO},
		counting: &reps.GkillRepositories{},
		plugin:   &pluginLikeTagRep{tagsByID: map[string]reps.Tag{}},
	}
	if cacheInMemory {
		// タグはキャッシュ rep へ直接足す。元になる rep は読まれないので空でよい（ファイルの DB を作らない分、速い）
		cached, err := reps.NewTagRepositoryCachedSQLite3Impl(ctx, &pluginLikeTagRep{}, openMemoryDB(), &sync.RWMutex{}, "testuser_TAG")
		if err != nil {
			tb.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
		}
		r.main, r.other = cached, cached
		r.plain.TagReps = reps.TagRepositories{cached, r.plugin}
		r.plain.CachedReps.Tag, r.counting.CachedReps.Tag = cached, cached
	} else {
		r.main, r.other = newLeaf("Tag_TestPC_20240101"), newLeaf("Tag_TestPhone_20240101")
		r.plain.TagReps = reps.TagRepositories{r.main, r.other, r.plugin}
	}
	for _, rep := range r.plain.TagReps {
		r.counting.TagReps = append(r.counting.TagReps, &countingTagRep{TagRepository: rep})
	}
	return r
}

// setErrors は、読み取りを数える側の全部の rep に失敗をさせる。
func (r *unknownTagTestRepos) setErrors(allTagsErr, byNameErr, historiesErr error) {
	for _, rep := range r.counting.TagReps {
		counting := rep.(*countingTagRep)
		counting.allTagsErr, counting.byNameErr, counting.historiesErr = allTagsErr, byNameErr, historiesErr
	}
}

// warnings は今の判定の警告と、その間に全部のタグの一覧を読んだ回数・引いた名前を返す。
func (r *unknownTagTestRepos) warnings(t *testing.T, query *find.FindQuery) (warnings []string, listReads int, lookedUp []string) {
	t.Helper()
	for _, rep := range r.counting.TagReps {
		counting := rep.(*countingTagRep)
		counting.allTags, counting.byName = 0, map[string]int{}
	}
	warnings = collectMCPUnknownValueWarnings(context.Background(), r.counting, query, nil)
	for i, rep := range r.counting.TagReps {
		counting := rep.(*countingTagRep)
		if i != 0 && counting.allTags != listReads {
			t.Errorf("一覧を読んだ回数が rep ごとに違う: %d / %d", counting.allTags, listReads)
		}
		listReads = counting.allTags
		for name, count := range counting.byName {
			if count != 1 {
				t.Errorf("%q を同じ rep で %d 回引いている", name, count)
			}
			lookedUp = append(lookedUp, name)
		}
	}
	slices.Sort(lookedUp)
	return warnings, listReads, slices.Compact(lookedUp)
}

func unknownTagTestTime(offset time.Duration) time.Time {
	return time.Date(2024, 1, 1, 9, 0, 0, 0, time.Local).Add(offset)
}

// addTagVersion はタグのバージョンを1つ足す。時刻は基準からの差で渡す。
func addTagVersion(tb testing.TB, rep reps.TagRepository, id, name string, updated, related time.Duration, isDeleted bool) {
	tb.Helper()
	err := rep.AddTagInfo(context.Background(), reps.Tag{
		ID: id, TargetID: "target-of-" + id, Tag: name, IsDeleted: isDeleted, RelatedTime: unknownTagTestTime(related),
		CreateTime: unknownTagTestTime(0), CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "testuser",
		UpdateTime: unknownTagTestTime(updated), UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "testuser",
	})
	if err != nil {
		tb.Fatalf("AddTagInfo: %v", err)
	}
}

// 名前の種類ごとに、変更前の判定と警告が同じこと（キャッシュの有無、3つの欄のどれに書いても）。
func TestCollectMCPUnknownValueWarnings_TagsSameAsFullList(t *testing.T) {
	const live, deleted = false, true
	cases := []struct {
		title   string
		tagName string
		isKnown bool
	}{
		{"実在する名前", "TagA", true},
		{"半角の大文字と小文字の違い", "tAGa", true},
		{"全角の大文字と小文字の違い", "ｔａｇＢ", true},
		{"strings.ToLower でだけ同じになる文字", "itag", true},
		{"strings.EqualFold でだけ同じになる文字", "ſharp", false},
		{"綴り違い", "TagAA", false},
		{"タグの ID", "id-live", false},
		{"消した記録にだけ付いたタグ", "TagOnDeletedKyou", true},
		{"消したタグ", "TagDeleted", false},
		{"同じ名前の、消したタグと消していないタグ", "TagHalfDeleted", true},
		{"名前を変えたタグの前の名前", "TagOldName", false},
		{"名前を変えたタグの今の名前", "TagNewName", true},
		{"プラグインのタグ", "PluginTag", true},
		{"プラグインのタグの大文字と小文字の違い", "plugintag", true},
		{"gkill で名前を変えたプラグインのタグの前の名前", "PluginOldName", false},
		{"gkill で名前を変えたプラグインのタグの今の名前", "PluginNewName", true},
		{"gkill で消したプラグインのタグ", "PluginDeleted", false},
		{"gkill で名前を変えた後に、プラグインが新しく書き直したタグの gkill 側の名前", "GkillSideName", false},
		{"gkill で名前を変えた後に、プラグインが新しく書き直したタグのプラグイン側の名前", "PluginSideName", true},
		{"同じ秒に2回書いたタグの、一覧に載らないほうの名前", "SameSecondHidden", false},
		{"同じ秒に2回書いたタグの、一覧に載るほうの名前", "SameSecondListed", true},
		{"空の名前", "", false},
	}
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			ctx := context.Background()
			r := newUnknownTagTestRepos(t, cacheInMemory)
			add := func(rep reps.TagRepository, id, name string, updatedHour int, isDeleted bool) {
				addTagVersion(t, rep, id, name, time.Duration(updatedHour)*time.Hour, 0, isDeleted)
			}
			add(r.main, "id-live", "TagA", 0, live)
			add(r.main, "id-full-width", "ＴａｇＢ", 0, live)
			add(r.main, "id-dotted-i", "İtag", 0, live)
			add(r.main, "id-sharp", "sharp", 0, live)
			add(r.main, "id-on-deleted-kyou", "TagOnDeletedKyou", 0, live)
			add(r.main, "id-deleted", "TagDeleted", 0, live)
			add(r.other, "id-deleted", "TagDeleted", 1, deleted)
			add(r.main, "id-half-deleted", "TagHalfDeleted", 1, deleted)
			add(r.main, "id-half-live", "TagHalfDeleted", 0, live)
			add(r.main, "id-renamed", "TagOldName", 0, live)
			add(r.other, "id-renamed", "TagNewName", 1, live)
			add(r.plugin, "id-plugin", "PluginTag", 0, live)
			add(r.plugin, "id-plugin-renamed", "PluginOldName", 0, live)
			add(r.main, "id-plugin-renamed", "PluginNewName", 1, live)
			add(r.plugin, "id-plugin-deleted", "PluginDeleted", 0, live)
			add(r.main, "id-plugin-deleted", "PluginDeleted", 1, deleted)
			add(r.main, "id-plugin-rewritten", "GkillSideName", 1, live)
			add(r.plugin, "id-plugin-rewritten", "PluginSideName", 2, live)
			// 更新時刻は秒までなので、同じ秒の2つのバージョンはどちらも最新になる。一覧は関連時刻の新しいほうを選ぶ
			addTagVersion(t, r.main, "id-same-second", "SameSecondHidden", time.Hour, 0, live)
			addTagVersion(t, r.main, "id-same-second", "SameSecondListed", time.Hour, time.Hour, live)

			// 記録を消したタグは、候補の一覧（GetAllTagNames）には出ないが、実在するかの判定では「ある」（ADR-0112）
			if _, err := r.plain.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, gkill_cache.LatestDataRepositoryAddress{
				IsDeleted: true, TargetID: "target-of-id-on-deleted-kyou", LatestDataRepositoryName: "Box_TestPC_20240101",
				DataUpdateTime: unknownTagTestTime(0), LatestDataRepositoryAddressUpdatedTime: unknownTagTestTime(0),
			}); err != nil {
				t.Fatalf("AddOrUpdateLatestDataRepositoryAddress: %v", err)
			}
			if names, err := r.plain.GetAllTagNames(ctx); err != nil || slices.Contains(names, "TagOnDeletedKyou") || !slices.Contains(names, "TagA") {
				t.Fatalf("テストの前提が違う: 候補の一覧 = %v, err = %v", names, err)
			}

			compare := func(title string, query *find.FindQuery) []string {
				t.Helper()
				want := unknownTagWarningsFromFullList(ctx, r.plain, query)
				if got, _, _ := r.warnings(t, query); !slices.Equal(got, want) {
					t.Errorf("%s: 警告が変更前と違う\n got = %q\nwant = %q", title, got, want)
				}
				if got := collectMCPUnknownValueWarnings(ctx, r.plain, query, nil); !slices.Equal(got, want) {
					t.Errorf("%s（包まない rep）: 警告が変更前と違う\n got = %q\nwant = %q", title, got, want)
				}
				return want
			}
			all := []string{}
			for _, c := range cases {
				all = append(all, c.tagName)
				for field, query := range map[string]*find.FindQuery{
					"tags":        {Tags: []string{c.tagName}},
					"hide_tags":   {HideTags: []string{c.tagName}},
					"timeis_tags": {TimeIsTags: []string{c.tagName}},
				} {
					want := []string{}
					if !c.isKnown {
						want = append(want, fmt.Sprintf("unknown tag %q in query.%s (no tag with this name exists)", c.tagName, field))
					}
					// 同じ秒に2回書いたタグは、キャッシュを使わない rep では選ばれるほうが違う（以前から）
					isSameSecond := strings.HasPrefix(c.tagName, "SameSecond")
					if warnings := compare(c.title+" "+field, query); !slices.Equal(warnings, want) && (cacheInMemory || !isSameSecond) {
						t.Errorf("%s %s: 変更前の判定 = %q, want %q", c.title, field, warnings, want)
					}
				}
			}

			// 「タグなし」は tags と timeis_tags でだけ特別な意味を持つ
			if warnings := compare("タグなし", &find.FindQuery{Tags: []string{api.NoTags}, TimeIsTags: []string{api.NoTags}}); len(warnings) != 0 {
				t.Errorf("タグなし: %q", warnings)
			}
			if warnings := compare("hide_tags のタグなし", &find.FindQuery{HideTags: []string{api.NoTags}}); len(warnings) != 1 {
				t.Errorf("hide_tags のタグなし: %q", warnings)
			}

			// まとめて指定したとき・組み合わせたときの、文と並びと件数
			withNoTags := append([]string{api.NoTags}, all...)
			compare("全部の名前", &find.FindQuery{Tags: withNoTags, HideTags: withNoTags, TimeIsTags: withNoTags})
			for _, names := range [][]string{all, {"TagA", "PluginTag"}, {"TagA", "TagAA"}} {
				compare("組み合わせた条件", &find.FindQuery{Tags: names[:1], And: []find.FindQuery{
					{HideTags: names, Not: true},
					{Words: []string{"語"}, Or: []find.FindQuery{{TimeIsTags: names}, {Tags: names}, {Tags: nil}, {Tags: []string{}}}},
				}})
			}
		})
	}
}

// 名前の変更・削除・同じ秒の2つのバージョン・rep をまたぐ編集を乱数で混ぜて、変更前の判定と比べる（乱数の種は固定）。
func TestCollectMCPUnknownValueWarnings_TagsSameAsFullListRandom(t *testing.T) {
	ctx := context.Background()
	confirmed, listed := 0, 0
	for seed := range 30 {
		random := rand.New(rand.NewPCG(uint64(seed), 1))
		r := newUnknownTagTestRepos(t, true)
		names := []string{"TagA", "taga", "ＴａｇＢ", "ｔａｇｂ", "TagC", "TagD", "TagE", "TagF"}
		for i := range 8 {
			for range 1 + random.IntN(3) {
				// 偶数の秒はキャッシュ rep、奇数の秒はプラグイン。rep をまたいで同じ秒にはしない
				// （その場合にどちらが一覧に載るかは、以前から決まっていない）
				rep, second := r.main, 2*random.IntN(3)
				if random.IntN(3) == 0 {
					rep, second = r.plugin, second+1
				}
				addTagVersion(t, rep, fmt.Sprintf("tag-%d", i), names[random.IntN(len(names))],
					time.Duration(second)*time.Second, time.Duration(random.IntN(3))*time.Hour, random.IntN(4) == 0)
			}
		}
		for _, name := range append(names, "TAGC", "TagZ", "tag-0") {
			query := &find.FindQuery{Tags: []string{name}}
			want := unknownTagWarningsFromFullList(ctx, r.plain, query)
			got, listReads, _ := r.warnings(t, query)
			if !slices.Equal(got, want) {
				t.Errorf("種 %d の %q: 警告 = %q, want %q", seed, name, got, want)
			}
			if got := collectMCPUnknownValueWarnings(ctx, r.plain, query, nil); !slices.Equal(got, want) {
				t.Errorf("種 %d の %q（包まない rep）: 警告 = %q, want %q", seed, name, got, want)
			}
			if listReads == 0 {
				confirmed++
			} else {
				listed++
			}
		}
	}
	if confirmed == 0 || listed == 0 {
		t.Errorf("テストの前提が違う: 一覧を読まずに済んだ = %d 回, 一覧を読んだ = %d 回（テストの値）", confirmed, listed)
	}
}

// 全部のタグを読む回数。実在する名前だけなら0回で、同じ名前は条件がいくつあっても1回だけ引く。
func TestCollectMCPUnknownValueWarnings_TagListReadCount(t *testing.T) {
	const limit = maxMCPTagNamesForIndexLookup
	liveNames := []string{}
	for i := range limit + 1 {
		liveNames = append(liveNames, fmt.Sprintf("TagLive%02d", i))
	}
	combined := &find.FindQuery{Tags: []string{"TagLive00", api.NoTags}, And: []find.FindQuery{
		{HideTags: []string{"TagLive01", "TagLive00"}, Not: true},
		{Or: []find.FindQuery{{TimeIsTags: []string{"taglive00", api.NoTags}}, {Tags: []string{"PluginTag", "TagLive01"}}}},
	}}
	withUnknown := &find.FindQuery{Tags: []string{"TagLive00"}, Or: []find.FindQuery{
		{Tags: []string{"TagZ"}}, {Tags: []string{"TagLive01", "TagZ"}}, {HideTags: []string{"TagY"}},
	}}
	cases := []struct {
		title        string
		noCache      bool
		query        *find.FindQuery
		wantList     int
		wantLookedUp []string // nil なら見ない
		wantWarnings int
	}{
		{title: "タグの指定が無い", query: &find.FindQuery{Words: []string{"語"}}, wantLookedUp: []string{}},
		{title: "タグなしだけ", query: &find.FindQuery{Tags: []string{api.NoTags}}, wantLookedUp: []string{}},
		{title: "実在する名前", query: &find.FindQuery{Tags: []string{"TagLive00"}}, wantLookedUp: []string{"TagLive00"}},
		{title: "組み合わせた条件で同じ名前を何度も書く", query: combined, wantLookedUp: []string{"PluginTag", "TagLive00", "TagLive01"}},
		{title: "無い名前がある", query: withUnknown, wantList: 1, wantWarnings: 3},
		{title: "上限と同じ数", query: &find.FindQuery{Tags: liveNames[:limit]}, wantLookedUp: liveNames[:limit]},
		{title: "上限と同じ数と、大文字と小文字だけが違う名前", query: &find.FindQuery{Tags: liveNames[:limit], HideTags: []string{"TAGLIVE00"}}, wantLookedUp: liveNames[:limit]},
		{title: "上限を1つ超える", query: &find.FindQuery{Tags: liveNames}, wantList: 1, wantLookedUp: []string{}},
		{title: "複数の条件の合計が上限を1つ超える", query: &find.FindQuery{Tags: liveNames[:20], Or: []find.FindQuery{{Tags: liveNames[20:]}}}, wantList: 1, wantLookedUp: []string{}},
		{title: "キャッシュが無効", noCache: true, query: &find.FindQuery{Tags: []string{"TagLive00"}}, wantList: 1, wantLookedUp: []string{}},
	}
	for _, c := range cases {
		t.Run(c.title, func(t *testing.T) {
			r := newUnknownTagTestRepos(t, !c.noCache)
			for i, name := range liveNames {
				addTagVersion(t, r.main, fmt.Sprintf("tag-%02d", i), name, 0, 0, false)
			}
			addTagVersion(t, r.plugin, "plugin-tag", "PluginTag", 0, 0, false)

			warnings, listReads, lookedUp := r.warnings(t, c.query)
			if want := unknownTagWarningsFromFullList(context.Background(), r.plain, c.query); !slices.Equal(warnings, want) || len(want) != c.wantWarnings {
				t.Errorf("警告 = %q, 変更前 = %q, want %d件", warnings, want, c.wantWarnings)
			}
			if listReads != c.wantList {
				t.Errorf("全部のタグの一覧を読んだ回数 = %d, want %d", listReads, c.wantList)
			}
			if c.wantLookedUp != nil && !slices.Equal(lookedUp, c.wantLookedUp) {
				t.Errorf("引いた名前 = %q, want %q", lookedUp, c.wantLookedUp)
			}
		})
	}
}

// 名前での検索に失敗したら一覧で確かめる。一覧も読めないときの警告は、変更前と同じ文で1行だけ。
func TestCollectMCPUnknownValueWarnings_TagLookupErrors(t *testing.T) {
	readErr := errors.New("テスト用の読み取りの失敗")
	query := &find.FindQuery{Tags: []string{"TagA"}, Or: []find.FindQuery{{Tags: []string{"TagA"}}, {HideTags: []string{"TagA"}}}}
	for _, c := range []struct {
		title                               string
		allTagsErr, byNameErr, historiesErr error
		wantWarnings                        int
	}{
		{title: "名前での検索が失敗", byNameErr: readErr},
		{title: "バージョンの読み取りが失敗", historiesErr: readErr},
		{title: "名前での検索も一覧も失敗", byNameErr: readErr, allTagsErr: readErr, wantWarnings: 1},
	} {
		t.Run(c.title, func(t *testing.T) {
			r := newUnknownTagTestRepos(t, true)
			addTagVersion(t, r.main, "id-live", "TagA", 0, 0, false)
			r.setErrors(c.allTagsErr, c.byNameErr, c.historiesErr)
			warnings, listReads, _ := r.warnings(t, query)
			if listReads != 1 {
				t.Errorf("全部のタグの一覧を読んだ回数 = %d, want 1", listReads)
			}
			want := unknownTagWarningsFromFullList(context.Background(), r.counting, query)
			if !slices.Equal(warnings, want) || len(warnings) != c.wantWarnings {
				t.Errorf("警告 = %q, 変更前 = %q, want %d件", warnings, want, c.wantWarnings)
			}
		})
	}
}

// BenchmarkMCPUnknownTagCheck は、実在する名前1つの確認を「名前ごとに引く」と「全部のタグの一覧を読む」で比べる。
// 何件に付いたタグでも、名前で引くほうの時間が変わらないこと（一致した行を全部読むと、一覧を読むより遅くなる）を見る。
func BenchmarkMCPUnknownTagCheck(b *testing.B) {
	const tagCount = 20_000 // ベンチの値
	for _, percent := range []int{0, 10, 50, 100} {
		r := newUnknownTagTestRepos(b, true)
		for i := range tagCount {
			name := fmt.Sprintf("Tag%05d", i%500)
			if i*100 < percent*tagCount || i == 0 {
				name = "TagA"
			}
			addTagVersion(b, r.main, fmt.Sprintf("tag-%05d", i), name, 0, 0, false)
		}
		query := &find.FindQuery{Tags: []string{"TagA"}}
		b.Run(fmt.Sprintf("名前ごとに引く/TagAの割合=%d%%", percent), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				collectMCPUnknownValueWarnings(context.Background(), r.plain, query, nil)
			}
		})
		b.Run(fmt.Sprintf("一覧を読む/TagAの割合=%d%%", percent), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				unknownTagWarningsFromFullList(context.Background(), r.plain, query)
			}
		})
	}
}
