package reps

// ReKyou/MiReKyou のワード委譲（ターゲット解決）の回帰テスト。
//
// 委譲を広げても狭めても、一致判定に使う参照先の結果が同じなら結果は変わらない。
// だから通常のテストでは退行に気づけない。
// 末端repの FindKyous 呼び出し回数と渡された IDs を記録し、
// 「引く量が減ったこと」と「結果集合が変わらないこと」を一緒に確かめる。
// 別々のテストにすると片方だけ通ってしまう。

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// countingRepository は FindKyous の呼び出し回数と、渡された IDs を記録する末端repのスタブ。
// 実データrepと同じく query.IDs との共通部分に絞る（nil は絞らない）。語は見ない（全件が語に一致する扱い）。
type countingRepository struct {
	repName string
	kyouIDs []string

	m        sync.Mutex
	calls    int
	queryIDs [][]string
}

func (c *countingRepository) FindKyous(_ context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	c.m.Lock()
	c.calls++
	c.queryIDs = append(c.queryIDs, query.IDs)
	c.m.Unlock()

	matchKyous := map[string][]Kyou{}
	for _, id := range c.kyouIDs {
		if query.IDs != nil && !slices.Contains(query.IDs, id) {
			continue
		}
		matchKyous[id] = []Kyou{{ID: id, RepName: c.repName}}
	}
	return matchKyous, nil
}

func (c *countingRepository) callCount() int {
	c.m.Lock()
	defer c.m.Unlock()
	return c.calls
}

func (c *countingRepository) receivedIDs() [][]string {
	c.m.Lock()
	defer c.m.Unlock()
	return slices.Clone(c.queryIDs)
}

func (c *countingRepository) GetKyou(_ context.Context, _ string, _ *time.Time) (*Kyou, error) {
	return nil, nil
}
func (c *countingRepository) GetKyouHistories(_ context.Context, _ string) ([]Kyou, error) {
	return nil, nil
}
func (c *countingRepository) GetPath(_ context.Context, _ string) (string, error) { return "", nil }
func (c *countingRepository) GetRepName(_ context.Context) (string, error)        { return c.repName, nil }
func (c *countingRepository) UpdateCache(_ context.Context) error                 { return nil }
func (c *countingRepository) GetLatestDataRepositoryAddress(_ context.Context, _ bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	return nil, nil
}
func (c *countingRepository) Close(_ context.Context) error { return nil }
func (c *countingRepository) UnWrap() ([]Repository, error) { return []Repository{c}, nil }
func newCountingRep(name string, ids ...string) *countingRepository {
	return &countingRepository{repName: name, kyouIDs: ids}
}

func wordQuery() *find.FindQuery {
	return &find.FindQuery{Words: []string{"word"}}
}

func sortedKeys(ids map[string]bool) []string {
	keys := make([]string, 0, len(ids))
	for id := range ids {
		keys = append(keys, id)
	}
	return keys
}

func assertIDSet(t *testing.T, got map[string]bool, want ...string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("ID集合 = %v, want %v", sortedKeys(got), want)
	}
	for _, id := range want {
		if !got[id] {
			t.Errorf("%s が無い (got=%v)", id, sortedKeys(got))
		}
	}
}

// 実データrepへの委譲は参照先IDに絞って引くこと（ADR-0107 の続き）。
// 以前は利用者の条件のまま実データrep全部を検索し、参照先以外の行まで語で判定していた。
func TestMiReKyouWordResolutionNarrowsToTargetIDs(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	kmemo := newCountingRep("Kmemo", "kmemo-1", "kmemo-2")
	urlog := newCountingRep("URLog", "urlog-1")
	dataReps := Repositories{kmemo, urlog}
	query := wordQuery()

	ids, err := resolveMiReKyouWordMatchTargetIDs(ctx, dataReps, query, map[string]struct{}{"kmemo-1": {}, "urlog-1": {}})
	if err != nil {
		t.Fatalf("resolveMiReKyouWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, ids, "kmemo-1", "urlog-1")

	for _, rep := range []*countingRepository{kmemo, urlog} {
		got := rep.receivedIDs()
		if len(got) != 1 || !slices.Equal(got[0], []string{"kmemo-1", "urlog-1"}) {
			t.Errorf("%s に渡った IDs = %v, want 1回・参照先IDだけ [kmemo-1 urlog-1]", rep.repName, got)
		}
	}
	if query.IDs != nil {
		t.Errorf("利用者の query を書き換えた: IDs = %v", query.IDs)
	}
}

// 参照先が1件も無ければ委譲しないこと（リポストが0件でも実データrepを全部検索していた）。
func TestWordResolutionSkipsWhenNoTargets(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	kmemo := newCountingRep("Kmemo", "kmemo-1")
	miReKyou := newCountingRep("MiReKyou", "mirekyou-1")

	reKyouIDs, err := resolveReKyouWordMatchTargetIDs(ctx, Repositories{kmemo}, Repositories{miReKyou}, wordQuery(), map[string]struct{}{})
	if err != nil {
		t.Fatalf("resolveReKyouWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, reKyouIDs)
	miReKyouIDs, err := resolveMiReKyouWordMatchTargetIDs(ctx, Repositories{kmemo}, wordQuery(), map[string]struct{}{})
	if err != nil {
		t.Fatalf("resolveMiReKyouWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, miReKyouIDs)

	if kmemo.callCount() != 0 || miReKyou.callCount() != 0 {
		t.Errorf("参照先0件なのに委譲した: Kmemo %d 回 / MiReKyou %d 回", kmemo.callCount(), miReKyou.callCount())
	}
}

// 利用者が IDs を指定していれば参照先との積で絞ること。
// 委譲先でも IDs は共通部分で絞られていた（参照先も IDs に入っていないと一致しなかった）ので、一致するかどうかは変わらない。
func TestWordResolutionIntersectsUserIDs(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	kmemo := newCountingRep("Kmemo", "kmemo-1", "kmemo-2")
	dataReps := Repositories{kmemo}
	targets := map[string]struct{}{"kmemo-1": {}, "kmemo-2": {}}

	query := &find.FindQuery{Words: []string{"word"}, IDs: []string{"kmemo-2", "other", "kmemo-2"}}
	ids, err := resolveMiReKyouWordMatchTargetIDs(ctx, dataReps, query, targets)
	if err != nil {
		t.Fatalf("resolveMiReKyouWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, ids, "kmemo-2")
	if got := kmemo.receivedIDs(); len(got) != 1 || !slices.Equal(got[0], []string{"kmemo-2"}) {
		t.Errorf("渡った IDs = %v, want [[kmemo-2]]（積・重複なし）", got)
	}
	if !slices.Equal(query.IDs, []string{"kmemo-2", "other", "kmemo-2"}) {
		t.Errorf("利用者の query を書き換えた: IDs = %v", query.IDs)
	}

	// 積が空なら引かない（非nilの空 IDs を渡すと「0件指定」で同じ結果だが、rep を回る分だけ無駄）
	disjoint := &find.FindQuery{Words: []string{"word"}, IDs: []string{"other"}}
	ids, err = resolveMiReKyouWordMatchTargetIDs(ctx, dataReps, disjoint, targets)
	if err != nil {
		t.Fatalf("resolveMiReKyouWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, ids)
	if got := kmemo.callCount(); got != 1 {
		t.Errorf("積が空なのに委譲した（FindKyous 計 %d 回）", got)
	}
}

// ReKyouの委譲先は「実データrep + MiReKyou」で、結果は両者の和になること。
// 実データrepぶんは参照先IDに絞り、MiReKyouぶんは利用者の条件のまま引く。
// MiReKyouぶんを絞ると、MiReKyouがさらに実データrepへ委譲するときにその IDs が積で掛かり、
// MiReKyouの参照先（実データのID）が全部除外される。
func TestReKyouTargetResolutionNarrowsDataButNotMiReKyou(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	kmemo := newCountingRep("Kmemo", "kmemo-1", "kmemo-unrelated")
	miReKyou := newCountingRep("MiReKyou", "mirekyou-1")
	dataReps := Repositories{kmemo}
	miReKyouReps := Repositories{miReKyou}
	query := wordQuery()
	targets := map[string]struct{}{"kmemo-1": {}, "mirekyou-1": {}}

	for range 2 {
		reKyouIDs, err := resolveReKyouWordMatchTargetIDs(ctx, dataReps, miReKyouReps, query, targets)
		if err != nil {
			t.Fatalf("resolveReKyouWordMatchTargetIDs failed: %v", err)
		}
		assertIDSet(t, reKyouIDs, "kmemo-1", "mirekyou-1")
	}

	for _, got := range kmemo.receivedIDs() {
		if !slices.Equal(got, []string{"kmemo-1", "mirekyou-1"}) {
			t.Errorf("実データrepに渡った IDs = %v, want 参照先IDだけ", got)
		}
	}
	miReKyouIDs := miReKyou.receivedIDs()
	if len(miReKyouIDs) != 1 || miReKyouIDs[0] != nil {
		t.Errorf("MiReKyou repに渡った IDs = %v, want 1回（同じ検索の中はメモ）・絞らない（nil）", miReKyouIDs)
	}
}

// ReKyou側で和をとってもメモに載っているmapを汚さないこと。
// 汚すと同じ検索の別のReKyou repの解決に実データ側のIDが混ざったまま残る。
func TestReKyouTargetResolutionDoesNotMutateMemoizedSet(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	dataReps := Repositories{newCountingRep("Kmemo", "kmemo-1")}
	miReKyouReps := Repositories{newCountingRep("MiReKyou", "mirekyou-1")}
	query := wordQuery()

	if _, err := resolveReKyouWordMatchTargetIDs(ctx, dataReps, miReKyouReps, query, map[string]struct{}{"kmemo-1": {}}); err != nil {
		t.Fatalf("resolveReKyouWordMatchTargetIDs failed: %v", err)
	}
	memoized, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, query)
	if err != nil {
		t.Fatalf("resolveWordMatchTargetIDs failed: %v", err)
	}
	assertIDSet(t, memoized, "mirekyou-1")
}

// 同じ scope・同じ query なら末端repは1回しか検索されないこと（MiReKyouぶんのメモ）。
// 結果は毎回同じであること。
func TestTargetResolutionMemoSweepsEachRepOnce(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	miReKyouA := newCountingRep("MiReKyouA", "mirekyou-1")
	miReKyouB := newCountingRep("MiReKyouB", "mirekyou-2")
	miReKyouReps := Repositories{miReKyouA, miReKyouB}
	query := wordQuery()

	for range 3 {
		ids, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, query)
		if err != nil {
			t.Fatalf("resolveWordMatchTargetIDs failed: %v", err)
		}
		assertIDSet(t, ids, "mirekyou-1", "mirekyou-2")
	}

	for _, rep := range []*countingRepository{miReKyouA, miReKyouB} {
		if got := rep.callCount(); got != 1 {
			t.Errorf("%s の FindKyous が %d 回呼ばれた。同じqueryなら1回に収まるべき", rep.repName, got)
		}
	}
}

// queryが違えば別の解決になること。
// メモがqueryを見ずに使い回すと、絞り込みの違う検索の結果を返してしまう。
func TestTargetResolutionMemoIsPerQuery(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	miReKyou := newCountingRep("MiReKyou", "mirekyou-1")
	miReKyouReps := Repositories{miReKyou}

	if _, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, wordQuery()); err != nil {
		t.Fatalf("1回目: %v", err)
	}
	if _, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, wordQuery()); err != nil {
		t.Fatalf("2回目: %v", err)
	}

	if got := miReKyou.callCount(); got != 2 {
		t.Errorf("FindKyous が %d 回。別のqueryなら別々に解決すべき", got)
	}
}

// contextにメモが無くても今までどおり動くこと。
// repを直接呼び出す経路や単体テストはメモを載せない。
func TestTargetResolutionWithoutMemoStillResolves(t *testing.T) {
	ctx := context.Background()
	miReKyou := newCountingRep("MiReKyou", "mirekyou-1")
	miReKyouReps := Repositories{miReKyou}
	query := wordQuery()

	for range 2 {
		ids, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, query)
		if err != nil {
			t.Fatalf("resolveWordMatchTargetIDs failed: %v", err)
		}
		assertIDSet(t, ids, "mirekyou-1")
	}
	if got := miReKyou.callCount(); got != 2 {
		t.Errorf("FindKyous が %d 回。メモが無ければ毎回解決するべき", got)
	}
}

// 並行に呼ばれても1回しか解決しないこと。
// find_filter はrepを並列に検索するので、複数のReKyou repは同時に走りうる。
func TestTargetResolutionMemoIsSafeForConcurrentCalls(t *testing.T) {
	ctx := WithTargetResolutionMemo(context.Background())
	miReKyou := newCountingRep("MiReKyou", "mirekyou-1")
	miReKyouReps := Repositories{miReKyou}
	query := wordQuery()

	wg := &sync.WaitGroup{}
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ids, err := resolveWordMatchTargetIDs(ctx, targetResolutionScopeMiReKyou, miReKyouReps, query)
			if err != nil || !ids["mirekyou-1"] {
				t.Errorf("resolveWordMatchTargetIDs = %v, %v", sortedKeys(ids), err)
			}
		}()
	}
	wg.Wait()

	if got := miReKyou.callCount(); got != 1 {
		t.Errorf("並行呼び出しで FindKyous が %d 回。1回に収まるべき", got)
	}
}

// 候補のReKyouの参照先だけを集めること。IDs 指定はReKyou自身のIDに掛かる。
func TestReKyouCandidateTargetIDs(t *testing.T) {
	rekyous := []ReKyou{
		{ID: "rekyou-1", TargetID: "target-1"},
		{ID: "rekyou-2", TargetID: "target-2"},
		{ID: "rekyou-3", TargetID: "target-1"},
	}
	if got := reKyouCandidateTargetIDs(rekyous, nil); len(got) != 2 {
		t.Errorf("IDs 指定なし: %v, want target-1 / target-2", got)
	}
	got := reKyouCandidateTargetIDs(rekyous, []string{"rekyou-2"})
	if _, ok := got["target-2"]; !ok || len(got) != 1 {
		t.Errorf("IDs=[rekyou-2]: %v, want target-2 だけ", got)
	}
	if got := reKyouCandidateTargetIDs(rekyous, []string{}); len(got) != 0 {
		t.Errorf("IDs=[]（0件指定）: %v, want 空", got)
	}
}

// ReKyouの委譲先が「実データrep + MiReKyou」であること。
// 委譲はこの関係を前提に実データrepぶんとMiReKyouぶんを分けて引いているので、
// 片方にだけrep種別が足されると、その種別がReKyouのワード検索から漏れる。
func TestCollectNonReKyouRepositoriesIsDataPlusMiReKyou(t *testing.T) {
	repositories := &GkillRepositories{}
	kmemoRep, err := NewKmemoRepositorySQLite3Impl(context.Background(), t.TempDir()+"/kmemo.db", true)
	if err != nil {
		t.Fatalf("failed to create kmemo repo: %v", err)
	}
	t.Cleanup(func() { _ = kmemoRep.Close(context.Background()) })
	repositories.KmemoReps = KmemoRepositories{kmemoRep}

	nonReKyou := repositories.collectNonReKyouRepositories()
	data := repositories.collectTargetDataRepositories()
	miReKyou := repositories.collectMiReKyouRepositories()

	if len(nonReKyou) != len(data)+len(miReKyou) {
		t.Fatalf("ReKyouの委譲先が %d 件。実データ %d 件 + MiReKyou %d 件 と一致すべき",
			len(nonReKyou), len(data), len(miReKyou))
	}
	for i, rep := range append(append(Repositories{}, data...), miReKyou...) {
		if nonReKyou[i] != rep {
			t.Errorf("%d 番目のrepが一致しない", i)
		}
	}
}

// リポジトリ群をたどれないReKyouにワード検索をかけてもnil参照で異常終了しないこと。
// 集約実装だけ !allowAllTargets の判定が抜けていた。
func TestReKyouRepositoriesFindKyousWithoutRepositoriesDoesNotPanic(t *testing.T) {
	rekyouReps := &ReKyouRepositories{GkillRepositories: nil}
	if _, err := rekyouReps.FindKyous(context.Background(), wordQuery()); err != nil {
		t.Fatalf("FindKyous failed: %v", err)
	}
}

// リポジトリ群をたどれないReKyou repが、ReKyouを1件でも持っていても異常終了しないこと。
// この経路(allowAllTargets)ではターゲット解決をせず全部通すので、
// 解決に使う repsWithoutRekyou には触ってはいけない。
// TX中の一時repや単体テストがこの形になる。
func TestReKyouRepositoryFindKyousWithoutRepositoriesDoesNotPanic(t *testing.T) {
	ctx := context.Background()
	repo := newTempReKyouRepo(t, nil)
	if err := repo.AddReKyouInfo(ctx, makeReKyou("rekyou-allow-all", "target-allow-all")); err != nil {
		t.Fatalf("AddReKyouInfo failed: %v", err)
	}

	for name, query := range map[string]*find.FindQuery{
		"ワード指定あり": wordQuery(),
		"ワード指定なし": {},
	} {
		matchKyous, err := repo.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("%s: FindKyous failed: %v", name, err)
		}
		if len(matchKyous) != 1 {
			t.Errorf("%s: ヒット件数 = %d, want 1 (ターゲット解決できないときは全部通す)", name, len(matchKyous))
		}
	}
}

// ワード委譲検索が要るかの判定は「語が1つでもあるか」だけを見ること。
//
// FindQuery のゲート判定 HasWordFilter() は「Words/NotWordsが非nilか」なので、
// 非nil空(明示的に語なし)でもtrueになる。これをそのまま委譲の要否に使うと、
// 語が1つも無いのに実データrepを全部検索してターゲット解決を走らせてしまう。
// SQL側は語なしなら条件を足さない（＝そのまま通す）ので、解決した結果で絞る意味も無い。
func TestIsWordFilterEnabledIgnoresEmptyWordSlices(t *testing.T) {
	for name, testCase := range map[string]struct {
		query *find.FindQuery
		want  bool
	}{
		"Words/NotWordsともnil":   {&find.FindQuery{}, false},
		"Wordsが非nil空":           {&find.FindQuery{Words: []string{}}, false},
		"NotWordsが非nil空":        {&find.FindQuery{NotWords: []string{}}, false},
		"Words/NotWordsとも非nil空": {&find.FindQuery{Words: []string{}, NotWords: []string{}}, false},
		"Wordsに語がある":            {&find.FindQuery{Words: []string{"word"}}, true},
		"NotWordsに語がある":         {&find.FindQuery{NotWords: []string{"word"}}, true},
	} {
		if got := isWordFilterEnabled(testCase.query); got != testCase.want {
			t.Errorf("%s: isWordFilterEnabled = %v, want %v", name, got, testCase.want)
		}
	}

	// 非nil空でも HasWordFilter は真。両者を取り違えないことをここで示しておく
	emptyWordsQuery := &find.FindQuery{Words: []string{}}
	if !emptyWordsQuery.HasWordFilter() {
		t.Fatal("前提が変わっている: 非nil空の Words は HasWordFilter では有効のはず")
	}
}
