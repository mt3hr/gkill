package api

// selectMatchRepsFromQuery の回帰テスト。
//
// 1. タイプフィルタ（miボード / 画像のみ / Playing / rep種別指定）のときに
//    インメモリキャッシュのrepをUnWrap()してディスク上のrepに戻してしまわないこと。
//    UnWrap()するとキャッシュを丸ごとバイパスし、同一ファイルの端末別重複登録ぶん
//    ディスクを読みに行くことになる（実データで数百repのうち大半が重複登録だったケースがある）。
// 2. Reps / RepTypes の nil と非nil空の区別（非nil空 = 候補0件 = 検索結果0件）。
//    len()で指定の有無を判定すると、非nil空が「未指定」と扱われて全rep検索になる。
// 3. タイプフィルタ同士が和集合になること（以前はif/else ifで、
//    ForMiとrep種別指定を併用するとRepTypesが無視されていた）。

import (
	"context"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// stubIDFRep は reps.IDFKyouRepository を埋め込んで必要なメソッドだけ差し替えたスタブ。
// 埋め込みが nil なので、テストで呼ばない他のメソッドを実装する必要がない。
type stubIDFRep struct {
	reps.IDFKyouRepository
	repName     string
	unwrapCalls *int
	// UnWrap()の戻り。実際のcached repは配下の生repを**複数**返すので、それを模す。
	unwrapped []reps.Repository
}

func (s *stubIDFRep) GetRepName(_ context.Context) (string, error) {
	return s.repName, nil
}

func (s *stubIDFRep) UnWrap() ([]reps.Repository, error) {
	*s.unwrapCalls++
	return s.unwrapped, nil
}

type stubRawRep struct {
	reps.IDFKyouRepository
	repName string
}

func (s *stubRawRep) GetRepName(_ context.Context) (string, error) {
	return s.repName, nil
}

func (s *stubRawRep) UnWrap() ([]reps.Repository, error) {
	return []reps.Repository{s}, nil
}

// 画像のみ検索（IsImageOnly = タイプフィルタあり / rep名指定なし）で
// キャッシュrepがそのまま使われること。
func TestSelectMatchRepsFromQuery_ImageOnlyKeepsCachedRep(t *testing.T) {
	ctx := context.Background()

	unwrapCalls := 0
	raw := &stubRawRep{repName: "RawIDFRep"}
	cached := &stubIDFRep{repName: "CachedIDFReps", unwrapCalls: &unwrapCalls, unwrapped: []reps.Repository{raw}}

	findCtx := &FindKyouContext{
		MatchReps: map[string]reps.Repository{},
		Repositories: &reps.GkillRepositories{
			IDFKyouReps: reps.IDFKyouRepositories{cached},
		},
		ParsedFindQuery: &find.FindQuery{
			IsImageOnly: true,
		},
	}

	f := &FindFilter{}
	if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
		t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
	}

	if unwrapCalls != 0 {
		t.Errorf("UnWrap() が %d 回呼ばれた。タイプフィルタのみの検索でキャッシュをバイパスしてはいけない", unwrapCalls)
	}
	if len(findCtx.MatchReps) != 1 {
		t.Fatalf("MatchReps の件数 = %d, want 1 (%v)", len(findCtx.MatchReps), findCtx.MatchReps)
	}
	got, ok := findCtx.MatchReps["CachedIDFReps"]
	if !ok {
		t.Fatalf("MatchReps にキャッシュrepが入っていない: %v", findCtx.MatchReps)
	}
	if got != reps.Repository(cached) {
		t.Errorf("MatchReps に入っているのがキャッシュrepではない: %#v", got)
	}
}

// rep名指定ありでも、キャッシュrepを UnWrap() してディスク上のrepに差し替えてはいけない。
//
// UnWrap() は「そのラッパに選ばれた実repが1つでもあるか」を見るためだけに使い、
// MatchReps に入れるのはキャッシュrepそのもの。
// 生repに差し替えると、rep名を送ってくる通常のGUI検索（rykv/miは常に送る）が
// **全てキャッシュをバイパスし**、端末別重複repぶんディスクを読みに行く。
// 実データでは十数個のキャッシュrepが数百個のディスク上のrepに置き換わり、gitだけで
// プロファイル1回あたり十数秒を使っていた（ある日の本番での実測）。
//
// rep名での絞り込みは findKyous の結果側（Kyou.RepName）で行う。
func TestSelectMatchRepsFromQuery_RepsSpecifiedKeepsCachedRep(t *testing.T) {
	ctx := context.Background()

	unwrapCalls := 0
	raw := &stubRawRep{repName: "RawIDFRep"}
	cached := &stubIDFRep{repName: "CachedIDFReps", unwrapCalls: &unwrapCalls, unwrapped: []reps.Repository{raw}}

	findCtx := &FindKyouContext{
		MatchReps: map[string]reps.Repository{},
		Repositories: &reps.GkillRepositories{
			IDFKyouReps: reps.IDFKyouRepositories{cached},
		},
		ParsedFindQuery: &find.FindQuery{
			IsImageOnly: true,
			Reps:        []string{"RawIDFRep"},
		},
	}

	f := &FindFilter{}
	if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
		t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
	}

	// 名前解決のためのUnWrap()は要る（選ばれていないrepを検索しないように除くため）
	if unwrapCalls == 0 {
		t.Error("選ばれた実repがあるかの判定に UnWrap() が要る")
	}
	if len(findCtx.MatchReps) != 1 {
		t.Errorf("MatchReps は1件のはず: %v", matchRepNames(findCtx))
	}
	// **これが差し替えの再発の検出。** ディスク上のrepの名前で入っていたら、キャッシュを取り除いている
	if _, ok := findCtx.MatchReps["RawIDFRep"]; ok {
		t.Error("生repに差し替えている（キャッシュを丸ごとバイパスする）")
	}
	got, ok := findCtx.MatchReps["CachedIDFReps"]
	if !ok {
		t.Fatalf("キャッシュrepが MatchReps に入っていない: %v", matchRepNames(findCtx))
	}
	if got != reps.Repository(cached) {
		t.Errorf("MatchReps に入っているのがキャッシュrepではない: %#v", got)
	}
}

// どのrep名にも一致しないときは、そのrepを検索対象にしないこと。
//
// 「結果側で絞るから候補は全部入れておく」にすると、一致0件の検索が
// いまの0コストから全rep検索（プラグインへのIPCを含む）になってしまう。
func TestSelectMatchRepsFromQuery_RepsMatchingNothingSelectsNoRep(t *testing.T) {
	ctx := context.Background()

	unwrapCalls := 0
	raw := &stubRawRep{repName: "RawIDFRep"}
	cached := &stubIDFRep{repName: "CachedIDFReps", unwrapCalls: &unwrapCalls, unwrapped: []reps.Repository{raw}}

	findCtx := &FindKyouContext{
		MatchReps: map[string]reps.Repository{},
		Repositories: &reps.GkillRepositories{
			IDFKyouReps: reps.IDFKyouRepositories{cached},
		},
		ParsedFindQuery: &find.FindQuery{
			IsImageOnly: true,
			Reps:        []string{"no_such_rep"},
		},
	}

	f := &FindFilter{}
	if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
		t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
	}

	if len(findCtx.MatchReps) != 0 {
		t.Errorf("一致するrepが無いので検索対象は0件のはず: %v", matchRepNames(findCtx))
	}
}

// stubMiRep / stubMiReKyouRep / stubKmemoRep はタイプ別候補の組み立てだけを見るためのスタブ。
// stubIDFRep と同じく埋め込みが nil なので、テストで呼ばないメソッドは実装しなくてよい。
type stubMiRep struct {
	reps.MiRepository
	repName string
}

func (s *stubMiRep) GetRepName(_ context.Context) (string, error) {
	return s.repName, nil
}

func (s *stubMiRep) UnWrap() ([]reps.Repository, error) {
	return []reps.Repository{s}, nil
}

type stubMiReKyouRep struct {
	reps.MiReKyouRepository
	repName string
}

func (s *stubMiReKyouRep) GetRepName(_ context.Context) (string, error) {
	return s.repName, nil
}

func (s *stubMiReKyouRep) UnWrap() ([]reps.Repository, error) {
	return []reps.Repository{s}, nil
}

type stubKmemoRep struct {
	reps.KmemoRepository
	repName string
}

func (s *stubKmemoRep) GetRepName(_ context.Context) (string, error) {
	return s.repName, nil
}

func (s *stubKmemoRep) UnWrap() ([]reps.Repository, error) {
	return []reps.Repository{s}, nil
}

// newStubRepositories は Mi / MiReKyou / kmemo を1つずつ持つ GkillRepositories を作る。
// Reps（全rep）にも同じ実体を入れておく。
func newStubRepositories() *reps.GkillRepositories {
	miRep := &stubMiRep{repName: "MiRep"}
	miReKyouRep := &stubMiReKyouRep{repName: "MiReKyouRep"}
	kmemoRep := &stubKmemoRep{repName: "KmemoRep"}
	return &reps.GkillRepositories{
		Reps:      reps.Repositories{miRep, miReKyouRep, kmemoRep},
		MiReps:    reps.MiRepositories{miRep},
		KmemoReps: reps.KmemoRepositories{kmemoRep},
		MiReKyouReps: reps.MiReKyouRepositories{
			MiReKyouRepositories: []reps.MiReKyouRepository{miReKyouRep},
		},
	}
}

func matchRepNames(findCtx *FindKyouContext) []string {
	names := make([]string, 0, len(findCtx.MatchReps))
	for name := range findCtx.MatchReps {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// 非nilの空スライスは「候補0件」であって「未指定」ではないこと。
// len()で判定すると全rep検索になり、0件指定のつもりが全件返る。
func TestSelectMatchRepsFromQuery_EmptySliceMeansZeroCandidates(t *testing.T) {
	ctx := context.Background()

	for _, c := range []struct {
		name  string
		query *find.FindQuery
	}{
		{
			// RepTypes: [] → タイプ候補0件。rep名指定は無いのでタイプ候補がそのまま結果になる
			name:  "RepTypesが非nil空",
			query: &find.FindQuery{RepTypes: []string{}},
		},
		{
			// Reps: [] → rep名候補0件。短絡して候補を1つも入れない
			// （lenだけで見ると「未指定」と扱われて全件になるので、nilとは別に扱うこと）
			name:  "Repsが非nil空",
			query: &find.FindQuery{Reps: []string{}},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			findCtx := &FindKyouContext{
				MatchReps:       map[string]reps.Repository{},
				Repositories:    newStubRepositories(),
				ParsedFindQuery: c.query,
			}

			f := &FindFilter{}
			if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
				t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
			}

			if len(findCtx.MatchReps) != 0 {
				t.Errorf("非nil空は候補0件のはず: %v", matchRepNames(findCtx))
			}
		})
	}
}

// タイプフィルタは和集合になること。
// 以前はif/else ifだったため、miボード検索とrep種別指定を併用するとRepTypesが無視されていた。
func TestSelectMatchRepsFromQuery_TypeFiltersAreUnioned(t *testing.T) {
	ctx := context.Background()

	for _, c := range []struct {
		name     string
		query    *find.FindQuery
		wantReps []string
	}{
		{
			// rep名指定なし + rep種別指定 → 種別で絞られる（rep名指定に依存しない）
			name:     "rep名指定なしでもrep種別指定が使われる",
			query:    &find.FindQuery{Reps: nil, RepTypes: []string{"kmemo"}},
			wantReps: []string{"KmemoRep"},
		},
		{
			// miボード + rep種別指定 → Mi/MiReKyou と kmemo の和集合
			name:     "ForMiとrep種別指定は和集合",
			query:    &find.FindQuery{ForMi: true, RepTypes: []string{"kmemo"}},
			wantReps: []string{"KmemoRep", "MiReKyouRep", "MiRep"},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			findCtx := &FindKyouContext{
				MatchReps:       map[string]reps.Repository{},
				Repositories:    newStubRepositories(),
				ParsedFindQuery: c.query,
			}

			f := &FindFilter{}
			if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
				t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
			}

			if got := matchRepNames(findCtx); !slices.Equal(got, c.wantReps) {
				t.Errorf("MatchReps = %v, want %v", got, c.wantReps)
			}
		})
	}
}

// キャッシュrepが配下に複数の生repを持ち、そのうち**一部だけ**が指定されたとき。
//
// これが本番の形。--cache_in_memory=true では型ごとに1個のキャッシュrepへまとめられ、
// その配下に端末別の重複登録を含む数百個のディスク上のrepがぶら下がる
// （実データの一例では数百 rep のうち大半が重複）。rykv/mi はそのうちの一部だけを
// チェックした状態で `reps` を送ってくる。
//
// 期待する挙動は「1つでも選ばれていればラッパごと検索対象にし、
// 実際にどの行を残すかは結果側（filterKyousByRepName）で決める」。
//   - 1つも選ばれていないラッパは検索対象にしない（対象から除く）
//   - 選ばれたラッパは**キャッシュrepのまま**入れる（生repに差し替えない）
//
// 旧実装は「選ばれた生repだけを MatchReps に入れる」だったので、
// このケースで raw-b だけがディスク直読みで検索されていた。
func TestSelectMatchRepsFromQuery_PartiallyMatchedWrapperKeepsCachedRep(t *testing.T) {
	ctx := context.Background()

	unwrapCallsA := 0
	unwrapCallsB := 0
	rawA1 := &stubRawRep{repName: "raw-a1"}
	rawA2 := &stubRawRep{repName: "raw-a2"}
	rawB1 := &stubRawRep{repName: "raw-b1"}
	cachedA := &stubIDFRep{
		repName:     "CachedA",
		unwrapCalls: &unwrapCallsA,
		unwrapped:   []reps.Repository{rawA1, rawA2},
	}
	cachedB := &stubIDFRep{
		repName:     "CachedB",
		unwrapCalls: &unwrapCallsB,
		unwrapped:   []reps.Repository{rawB1},
	}

	findCtx := &FindKyouContext{
		MatchReps: map[string]reps.Repository{},
		Repositories: &reps.GkillRepositories{
			IDFKyouReps: reps.IDFKyouRepositories{cachedA, cachedB},
		},
		ParsedFindQuery: &find.FindQuery{
			IsImageOnly: true,
			// CachedA の配下2個のうち1個だけを指定する
			Reps: []string{"raw-a2"},
		},
	}

	f := &FindFilter{}
	if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
		t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
	}

	if got := matchRepNames(findCtx); !slices.Equal(got, []string{"CachedA"}) {
		t.Fatalf("MatchReps = %v, want [CachedA]。"+
			"1つでも選ばれていればラッパごと対象に、1つも選ばれていなければ対象外にすること", got)
	}
	if got := findCtx.MatchReps["CachedA"]; got != reps.Repository(cachedA) {
		t.Errorf("MatchReps に入っているのがキャッシュrepではない: %#v。"+
			"生repに差し替えるとキャッシュを丸ごとバイパスする", got)
	}
	// 対象から除く判定に UnWrap() は要る。両方のラッパについて呼ばれる
	if unwrapCallsA == 0 || unwrapCallsB == 0 {
		t.Errorf("対象から除く判定の UnWrap() が呼ばれていない (A=%d B=%d)", unwrapCallsA, unwrapCallsB)
	}
}

// stubMultiNameRep は複数の rep 名を返すリーフ（RepNamesProvider）。
// zip の Git リポジトリをまとめるプラグインは manifest の名前（GetRepName）ではなく
// リポジトリ名（GetRepNames）を返す。
type stubMultiNameRep struct {
	reps.IDFKyouRepository
	repName  string
	repNames []string
}

func (s *stubMultiNameRep) GetRepName(_ context.Context) (string, error) { return s.repName, nil }
func (s *stubMultiNameRep) GetRepNames(_ context.Context) ([]string, error) {
	return s.repNames, nil
}
func (s *stubMultiNameRep) UnWrap() ([]reps.Repository, error) { return []reps.Repository{s}, nil }

// rep名指定が、リーフの GetRepName ではなく申告した rep 名の集合（GetRepNames）と比較されること。
//
// プラグインの Kyou はリポジトリ名を rep_name に持ち、GUI はサイドバーで選ばれた
// その名前を query.reps に送る。manifest 名だけで比較すると、名前が一覧に載っているのに
// そのプラグインが検索対象から外れ、エラーも警告も無く0件になる。
func TestSelectMatchRepsFromQuery_RepsMatchDeclaredRepNames(t *testing.T) {
	ctx := context.Background()

	for _, tc := range []struct {
		name string
		reps []string
		want bool
	}{
		{name: "申告名の1つを指定すれば選ばれる", reps: []string{"repo-beta"}, want: true},
		{name: "manifest名（GetRepName）の指定では選ばれない", reps: []string{"ArchivedGit"}, want: false},
		{name: "どの申告名でもなければ選ばれない", reps: []string{"other"}, want: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plugin := &stubMultiNameRep{repName: "ArchivedGit", repNames: []string{"repo-beta", "repo-alpha"}}
			findCtx := &FindKyouContext{
				MatchReps: map[string]reps.Repository{},
				Repositories: &reps.GkillRepositories{
					IDFKyouReps: reps.IDFKyouRepositories{plugin},
				},
				ParsedFindQuery: &find.FindQuery{
					IsImageOnly: true,
					Reps:        tc.reps,
				},
			}

			f := &FindFilter{}
			if _, err := f.selectMatchRepsFromQuery(ctx, findCtx); err != nil {
				t.Fatalf("selectMatchRepsFromQuery failed: %v", err)
			}
			_, selected := findCtx.MatchReps["ArchivedGit"]
			if selected != tc.want {
				t.Errorf("selected = %v, want %v (MatchReps=%v)", selected, tc.want, findCtx.MatchReps)
			}
		})
	}
}
