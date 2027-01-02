package api

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"context"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

const (
	NoTags = "no tags"
)

// containsNoTags はタグ条件に「タグ無し」仮想タグ(NoTags)が含まれるかを返します。
//
// 比較は完全一致。NoTags の判定は filterTagsKyous / filterTagsTimeIs でも
// `tag == NoTags` の完全一致で行っているので、ここだけ大小無視にしてはいけません
// (片方だけ当たると「タグなし集合を作らないのに NoTags 分岐へ入る」= 常に0件になります)。
func containsNoTags(tags []string) bool {
	return slices.Contains(tags, NoTags)
}

type FindFilter struct {
}

// FindKyous は findQuery に合う記録を、並べ替えて返す。
func (f *FindFilter) FindKyous(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findQuery *find.FindQuery) ([]reps.Kyou, []*message.GkillError, error) {
	return f.FindKyousWithResultFilter(ctx, userID, device, gkillDAOManager, findQuery, nil)
}

// ResultFilter は、FindQuery では表せない絞り込み（MCP の create_apps など）。残す記録を返す。kyous はその場で書き換えてよい。
type ResultFilter func(ctx context.Context, kyous []reps.Kyou) ([]reps.Kyou, error)

// FindKyousWithResultFilter は FindKyous と同じ検索をする。条件を組み合わせているときは、意味検索の手前で filter も掛ける
// （後から掛けると、除外される記録が semantic_top_k などの枠を使ってしまう）。
//
// **filter は、返す結果の全部には掛からない。** 意味検索を使わない条件の結果はそのまま返るので、
// 呼び出し側が、返った結果にもう一度掛けること。
func (f *FindFilter) FindKyousWithResultFilter(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findQuery *find.FindQuery, filter ResultFilter) ([]reps.Kyou, []*message.GkillError, error) {
	// 検索語の正規化（前後の空白を取り除き、空になった語を捨てる）は Kyou 検索の入口であるここで1回だけ行う。
	// 空文字の語を通すと SQL の LIKE '%%' が全件に一致し、除外語なら全件が消える。
	// 画面のパーサは空語を作らないが、MCP や API を直接呼び出すと届く。
	// 呼び出し元の query は書き換えず、浅いコピーを以後の全処理で使う。
	findQuery = findQuery.WithNormalizedWords()
	if err := findQuery.ValidateResultOptions(); err != nil {
		// 利用者へ理由を返すのは、言語の分かる呼び出し側（usecase.GetKyous・HandleGetKyousMCP）が先に行う
		return nil, nil, fmt.Errorf("error at validate find query: %w", err)
	}

	if findQuery.HasCombination() {
		return f.findCombinedKyous(ctx, userID, device, gkillDAOManager, findQuery, filter)
	}

	findKyouContext, gkillErr, err := f.findOneCondition(ctx, userID, device, gkillDAOManager, findQuery)
	if err != nil {
		return nil, gkillErr, err
	}

	// 意味検索は最後に掛ける。「近いほうから何件」で切る指定（SemanticTopK）があるので、先に掛けると、
	// 後の絞り込み（タグ・非表示タグ・地図など）で除外される記録が件数の枠を使ってしまう。
	var semanticResult *semantic_search.Result
	if findQuery.HasSemanticFilter() {
		semanticResult, err = SearchBySemantic(ctx, userID, device, gkillDAOManager, findKyouContext.Repositories, findQuery, func(yield func(*reps.Kyou) bool) {
			for _, kyous := range findKyouContext.MatchKyousCurrent {
				for i := range kyous {
					if !yield(&kyous[i]) {
						return
					}
				}
			}
		}, false)
		if err != nil {
			return nil, nil, err
		}
		// 意味で選ぶのは記録であって時刻ではないので、打刻の開始と終了のように何行もある記録も1行にする。
		selected := make(map[string][]reps.Kyou, len(semanticResult.Matches))
		for id := range semanticResult.Matches {
			if kyous := findKyouContext.MatchKyousCurrent[id]; len(kyous) != 0 {
				selected[id] = []reps.Kyou{slices.MinFunc(kyous, compareSemanticRows)}
			}
		}
		findKyouContext.MatchKyousCurrent = selected
		findKyouContext.phaseTimer.Mark("semantic")
	}

	if gkillErr, err := f.finishResultKyous(ctx, findKyouContext, semanticResult); err != nil {
		return nil, gkillErr, err
	}
	findKyouContext.logDone(ctx)
	return findKyouContext.ResultKyous, findKyouContext.parallelGkillErrs, nil
}

// finishResultKyous は、残った記録（MatchKyousCurrent）を1つの列にして並べ替え、ResultKyous に入れる。
func (f *FindFilter) finishResultKyous(ctx context.Context, findKyouContext *FindKyouContext, semanticResult *semantic_search.Result) ([]*message.GkillError, error) {
	// 先に総数を数えてから確保する。事前確保しないと数十万件で二十回近い再確保が起き、
	// そのたびに確保済みぶん(最終的に百MB級)をコピーし直すことになる。
	// マップをもう1周するほうが遥かに安い。
	totalResultKyouCount := 0
	for _, kyous := range findKyouContext.MatchKyousCurrent {
		totalResultKyouCount += len(kyous)
	}
	findKyouContext.ResultKyous = slices.Grow(findKyouContext.ResultKyous, totalResultKyouCount)
	for _, kyous := range findKyouContext.MatchKyousCurrent {
		findKyouContext.ResultKyous = append(findKyouContext.ResultKyous, kyous...)
	}
	findKyouContext.phaseTimer.Mark("post_filters")

	gkillErr, err := f.sortResultKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at sort result kyous: %w", err)
		return gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish sortResultKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	if sortType := findKyouContext.ParsedFindQuery.EffectiveSortType(); sortType != find.KyouSortRelatedTimeDesc {
		SortKyous(findKyouContext.ResultKyous, sortType, semanticResult)
	}
	findKyouContext.phaseTimer.Mark("sort")
	return nil, nil
}

// logDone は、検索1回の処理ごとの所要時間を1行で出す。
func (c *FindKyouContext) logDone(ctx context.Context) {
	// 検索語やタグ名は載せない（利用者の入力。件数だけ）
	c.phaseTimer.Log(ctx, "find_kyous done",
		"match_reps", len(c.MatchReps),
		"pruned_reps", c.prunedReps,
		"has_words", c.ParsedFindQuery.HasWordFilter(),
		"has_semantic", c.ParsedFindQuery.HasSemanticFilter(),
		"text_hits", len(c.MatchTexts),
		"results", len(c.ResultKyous),
		"slow_reps", c.repStat.SlowRepsSummary())
}

// newFindKyouContext は、途中の結果を入れる map を全部用意した FindKyouContext を作る（用意しないと、書き込みで panic する）。
func newFindKyouContext(findQuery *find.FindQuery) *FindKyouContext {
	return &FindKyouContext{
		ParsedFindQuery:                  findQuery,
		MatchReps:                        map[string]reps.Repository{},
		AllHideTagsWhenUnchecked:         map[string]reps.Tag{},
		MatchHideTagsWhenUncheckedKyou:   map[string]reps.Tag{},
		MatchHideTagsWhenUncheckedTimeIs: map[string]reps.Tag{},
		RelatedTagIDs:                    map[string]struct{}{},
		MatchTags:                        map[string]reps.Tag{},
		MatchTexts:                       map[string]reps.Text{},
		NotWordMatchTexts:                map[string]reps.Text{},
		MatchTimeIssAtFindTimeIs:         map[string]reps.TimeIs{},
		MatchTimeIssAtFilterTags:         map[string]reps.TimeIs{},
		MatchTimeIsTags:                  map[string]reps.Tag{},
		MatchTimeIsTexts:                 map[string]reps.Text{},
		MatchKyousCurrent:                map[string][]reps.Kyou{},
		// メモリキャッシュ有効の場合、型につき1つのDBに全部のデータがある。
		// だから、LatestDataRepositoryAddressを知る必要がない
		DisableLatestDataRepositoryCache: gkill_options.IsCacheInMemory,
	}
}

// filterTimeIssByTags は、findTimeIs で見つけた打刻のうち、タグと非表示のタグの条件に合うものを MatchTimeIssAtFilterTags に入れる。
// タグ（findTimeIsTags・collectTagsForFilter）を先に読んでおくこと。
func (f *FindFilter) filterTimeIssByTags(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	// 非表示タグ集合はfilterTagsTimeIsが適用する。
	// 以前は条件が「TimeIsタグを使わないとき」と逆になっており、
	// 適用する側と条件が合わずTimeIsの非表示タグが一度も機能していなかった。
	// hide_tags はタグ絞り込みの有無と独立に働く（単独有効化。ADR-0109）ので、
	// TimeIsTags が未指定でも HideTags があれば集合を作る
	if findCtx.ParsedFindQuery.TimeIsTags != nil || len(findCtx.ParsedFindQuery.HideTags) != 0 {
		gkillErr, err := f.getMatchHideTagsWhenUnckedTimeIs(ctx, findCtx)
		if err != nil {
			return gkillErr, fmt.Errorf("error at get match hide tags when unchecked timeis: %w", err)
		}
		slog.Log(ctx, gkill_log.Trace, "finish getMatchHideTagsWhenUnckedTimeIs", "CurrentMatchKyous", findCtx.MatchKyousCurrent)
	}

	gkillErr, err := f.filterTagsTimeIs(ctx, findCtx)
	if err != nil {
		return gkillErr, fmt.Errorf("error at filter tags timeis: %w", err)
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterTagsTimeIs", "CurrentMatchKyous", findCtx.MatchKyousCurrent)
	return nil, nil
}

// findOneCondition は、組み合わせていない1つの条件（findQuery.And / Or は見ない）に合う記録を MatchKyousCurrent に入れて返す。
// findQuery は正規化と検査を済ませたもの。意味検索と並べ替えはまだ掛けない（呼び出し側が最後に掛ける）。
func (f *FindFilter) findOneCondition(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findQuery *find.FindQuery) (*FindKyouContext, []*message.GkillError, error) {
	// ReKyou/MiReKyouのターゲット解決を1検索の中で使い回すためのメモ。
	// 委譲が入れ子になっていて、同じqueryでの解決が何度も走る。
	// メモが無くても各repは今までどおり自前で解決するので、
	// ここを通らない経路(単体テスト・repを直接呼び出す処理)も動く。
	ctx = reps.WithTargetResolutionMemo(ctx)

	// 処理ごとの所要時間（find_kyous_stat.go）と、遅かったrep（reps/find_kyous_stat.go）。
	// 最後に1行へまとめて出す。遅い検索の切り分けは実データでしかできないので、普段のログで見えるようにする
	ctx, repStat := reps.WithFindKyousStat(ctx)
	phaseTimer := NewSearchPhaseTimer()

	findKyouContext := newFindKyouContext(findQuery)
	findKyouContext.phaseTimer = phaseTimer
	findKyouContext.repStat = repStat
	findKyouContext.UserID = userID
	findKyouContext.Device = device
	findKyouContext.GkillDAOManager = gkillDAOManager

	// ユーザのRep取得
	gkillErr, err := f.getRepositories(ctx, userID, device, gkillDAOManager, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at get repositories: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish getRepositories")

	// 地図条件の GPS の点は検索結果に依らないので、ここから本検索と並行に読む（filterLocationKyous が受け取る）
	startGPSLogLoadForMapFilter(ctx, findKyouContext)

	// フィルタ
	gkillErr, err = f.selectMatchRepsFromQuery(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at select match reps: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish selectMatchRepsFromQuery")
	// MCP の data_types を出しえない rep を外す（RepSelectionDataTypes が nil なら何もしない）。
	// rep の選択（rep_types・rep名）が済んだ後に掛けるので、選択の意味は変わらない
	findKyouContext.prunedReps = pruneMatchRepsByDataTypes(ctx, findKyouContext)
	if findKyouContext.ParsedFindQuery.UpdateCache {
		gkillErr, err = f.updateCache(ctx, findKyouContext)
		if err != nil {
			err = fmt.Errorf("error at update cache: %w", err)
			return nil, gkillErr, err
		}
		slog.Log(ctx, gkill_log.Trace, "finish updateCache")

	}
	phaseTimer.Mark("select_reps")

	// 「件数を見て分岐 → 読み込み → 書き戻し」を1つのロックで囲む必要があるので、
	// GkillRepositories側のメソッドにまとめてある
	if err := findKyouContext.Repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
		return nil, nil, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish update latest data repository address")
	phaseTimer.Mark("latest_address")

	wg := &sync.WaitGroup{}
	// 容量は送信箇所数(現在7: タグ2+タグ検索1+テキスト2+TimeIs2)以上であればよい(全送信がブロックしないためのバッファ)
	errch := make(chan error, 7)
	gkillErrch := make(chan []*message.GkillError, 7)
	defer close(errch)
	defer close(gkillErrch)

	catchErrFunc := func() ([]*message.GkillError, error) {
		return drainFindErrors(wg, errch, gkillErrch)
	}

	// タグの取得は**1回のスキャンで済ませる**。
	//
	// ここで作るのは3つ。
	//   - MatchTags               … クエリのタグ名に一致するタグ(Kyouタグ絞り込み用)
	//   - RelatedTagIDs           … タグが1つでも付いているIDの集合(「タグ無し」仮想タグ用)
	//   - AllHideTagsWhenUnchecked … 強制非表示タグ(チェックが外れているときに対象を消す)
	//
	// 名前で絞って読むか全部読むか、本検索の前に読むか後に読むかは planTagCollection が決める。
	tagPlan := planTagCollection(findQuery, findKyouContext.Repositories.TagReps)
	// 打刻のタグ条件もあると全部のタグを2か所で使うので、読むのは1回にする
	readAllTags := sync.OnceValues(func() ([]reps.TagRef, error) {
		return findAllLatestTagRefs(ctx, findKyouContext.Repositories.TagReps)
	})
	collectTags := func() ([]*message.GkillError, error) {
		gkillErr, err := f.collectTagsForFilter(ctx, findKyouContext, tagPlan, readAllTags)
		if err != nil {
			return gkillErr, fmt.Errorf("error at collect tags for filter: %w", err)
		}
		slog.Log(ctx, gkill_log.Trace, "finish collectTagsForFilter", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
		return gkillErr, nil
	}
	if tagPlan.isNeeded() && !tagPlan.isAfterMainSearch {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ge, e := collectTags()
			errch <- e
			gkillErrch <- ge
		}()
	}

	// テキスト取得
	if findQuery.HasWordFilter() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ge, e := f.findTexts(ctx, findKyouContext)
			if e != nil {
				e = fmt.Errorf("error at find texts: %w", e)
			} else {
				slog.Log(ctx, gkill_log.Trace, "finish findTexts", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
			}
			errch <- e
			gkillErrch <- ge
		}()
	}

	// 除外語を含む付随テキストの取得（findKyous でその対象を除外する）
	if len(findQuery.NotWords) != 0 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ge, e := f.findNotWordTexts(ctx, findKyouContext)
			if e != nil {
				e = fmt.Errorf("error at find not word texts: %w", e)
			} else {
				slog.Log(ctx, gkill_log.Trace, "finish findNotWordTexts", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
			}
			errch <- e
			gkillErrch <- ge
		}()
	}

	if findQuery.HasTimeIsFilter() {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ge, e := f.findTimeIsTexts(ctx, findKyouContext)
			if e != nil {
				e = fmt.Errorf("error at find timeis texts: %w", e)
			} else {
				slog.Log(ctx, gkill_log.Trace, "finish findTimeIsTexts", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
			}
			errch <- e
			gkillErrch <- ge
		}()

		wg.Add(1)
		go func() {
			defer wg.Done()
			ge, e := f.findTimeIsTags(ctx, findKyouContext, readAllTags)
			if e != nil {
				e = fmt.Errorf("error at find timeis tags: %w", e)
			} else {
				slog.Log(ctx, gkill_log.Trace, "finish findTimeIsTags", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
			}
			errch <- e
			gkillErrch <- ge
		}()
	}

	// タグなどの取得待ち（drainFindErrorsの中で待ち合わせてから回収する）
	gkillErr, err = catchErrFunc()
	if err != nil {
		return nil, gkillErr, err
	}
	// 並列取得で回収したGkillErrorは後続ステップのgkillErr代入で上書きされるため、
	// 別の欄に保持して成功時にも返す(以前は最後のreturnが常にnilを返し、エラーが失われていた)
	findKyouContext.parallelGkillErrs = gkillErr
	phaseTimer.Mark("prefetch")

	// TimeIs取得
	if findQuery.HasTimeIsFilter() {
		gkillErr, err = f.findTimeIs(ctx, findKyouContext)
		if err != nil {
			err = fmt.Errorf("error at find timeis: %w", err)
			return nil, gkillErr, err
		}
		slog.Log(ctx, gkill_log.Trace, "finish findTimeIs", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)

		gkillErr, err = f.filterTimeIssByTags(ctx, findKyouContext)
		if err != nil {
			return nil, gkillErr, err
		}
		phaseTimer.Mark("timeis")
	}

	findKyouContext.mainQuery = tagPlan.narrowMainQuery(findQuery, findKyouContext.MatchTags)
	gkillErr, err = f.findKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at find kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish findKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	gkillErr, err = f.sortAndTrimKyousMap(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at sort and trim kyousMap: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish sortAndTrimKyousMap", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	gkillErr, err = f.filterMiForMi(ctx, findKyouContext) //miの場合のみ
	if err != nil {
		err = fmt.Errorf("error at filter mi for mi: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterMiForMi", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	if tagPlan.isAfterMainSearch {
		phaseTimer.Mark("post_filters")
		gkillErr, err = collectTags()
		if err != nil {
			return nil, gkillErr, err
		}
		phaseTimer.Mark("kyou_tags")
	}
	// hide_tags はタグ絞り込みの有無と独立に働く（単独有効化。ADR-0109）
	if findQuery.Tags != nil || len(findQuery.HideTags) != 0 {
		gkillErr, err = f.getMatchHideTagsWhenUnckedKyou(ctx, findKyouContext)
		if err != nil {
			err = fmt.Errorf("error at get match hide tags when unchecked kyou: %w", err)
			return nil, gkillErr, err
		}
		slog.Log(ctx, gkill_log.Trace, "finish getMatchHideTagsWhenUnckedKyou", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	}
	if findQuery.Tags != nil {
		gkillErr, err = f.filterTagsKyous(ctx, findKyouContext)
		if err != nil {
			err = fmt.Errorf("error at filter tags kyous: %w", err)
			return nil, gkillErr, err
		}
		slog.Log(ctx, gkill_log.Trace, "finish filterTagsKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	}
	gkillErr, err = f.filterHideTagsKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at filter hide tags kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterHideTagsKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	gkillErr, err = f.filterPlayingTimeIsKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at filter playing time is kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterPlayingTimeIsKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	gkillErr, err = f.filterLocationKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at filter location kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterLocationKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	gkillErr, err = f.filterImageKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at filter image kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish filterImageKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)

	gkillErr, err = f.replaceLatestKyouInfos(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at replace latest kyou infos: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish replaceLatestKyouInfos", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)

	gkillErr, err = f.overrideKyous(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at override kyous: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish overrideKyous", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)

	gkillErr, err = f.refilterOverriddenKyousForMi(ctx, findKyouContext)
	if err != nil {
		err = fmt.Errorf("error at refilter overridden kyous for mi: %w", err)
		return nil, gkillErr, err
	}
	slog.Log(ctx, gkill_log.Trace, "finish refilterOverriddenKyousForMi", "CurrentMatchKyous", findKyouContext.MatchKyousCurrent)
	phaseTimer.Mark("post_filters")
	return findKyouContext, nil, nil
}

func (f *FindFilter) getRepositories(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	var err error
	repositories, err := gkillDAOManager.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories user id = %s device = %s: %w", userID, device, err)
		return nil, err
	}
	findCtx.Repositories = repositories

	// 読み込めなかったrepを検索の警告として積む。
	//
	// ここは /api/get_kyous と /api/get_kyous_mcp の唯一の合流点なので、
	// 両方の経路にまとめて載る。回収して GkillMessage にするのは usecase 側。
	//
	// 切り離したrepを利用者へ知らせるための経路。知らせないと、保存済みの検索条件(列のReps)に
	// 残った名前が filterKyousByRepName に「実在するが選ばれていない」と扱われ、
	// エラーも警告も無いまま0件になる。GetAllRepNamesからも消えるのでUIの候補にも出ない。
	for _, failure := range repositories.LoadFailures() {
		reps.AppendRepLoadWarning(ctx, failure.RepName)
	}

	return nil, nil
}

// RepsOfKyouRepType は rep_types に指定できる値1つに対応するrep群を返す。
//
// 受け付ける値の一覧は find.KyouRepTypes が定義元で、この関数との集合一致を
// TestKyouRepTypesCoversRepsOfKyouRepType が固定する（switchに値を足したら
// find/rep_types.go にも足すこと。逆も同じ）。
// 未知の値には空を返す（エラーにしない。「綴り違いが、エラーも出ずに0件」への防御は
// get_kyous_mcp の未知値警告が担う）。
// 表示ラベル（ApplicationConfig の rep_type_struct）とは別の値で、
// とくにファイル系repは "directory"（REPOSITORY.TYPE 列の値）が正しい値。
func RepsOfKyouRepType(repositories *reps.GkillRepositories, repType string) []reps.Repository {
	matchReps := []reps.Repository{}
	switch repType {
	case "kmemo":
		for _, rep := range repositories.KmemoReps {
			matchReps = append(matchReps, rep)
		}
	case "kc":
		for _, rep := range repositories.KCReps {
			matchReps = append(matchReps, rep)
		}
	case "urlog":
		for _, rep := range repositories.URLogReps {
			matchReps = append(matchReps, rep)
		}
	case "timeis":
		for _, rep := range repositories.TimeIsReps {
			matchReps = append(matchReps, rep)
		}
	case "mi":
		for _, rep := range repositories.MiReps {
			matchReps = append(matchReps, rep)
		}
	case "nlog":
		for _, rep := range repositories.NlogReps {
			matchReps = append(matchReps, rep)
		}
	case "lantana":
		for _, rep := range repositories.LantanaReps {
			matchReps = append(matchReps, rep)
		}
	case "rekyou":
		for _, rep := range repositories.ReKyouReps.ReKyouRepositories {
			matchReps = append(matchReps, rep)
		}
	case "mirekyou":
		for _, rep := range repositories.MiReKyouReps.MiReKyouRepositories {
			matchReps = append(matchReps, rep)
		}
	case "directory":
		for _, rep := range repositories.IDFKyouReps {
			matchReps = append(matchReps, rep)
		}
	case "git_commit_log":
		for _, rep := range repositories.GitCommitLogReps {
			matchReps = append(matchReps, rep)
		}
	}
	return matchReps
}

func (f *FindFilter) selectMatchRepsFromQuery(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	repositories := findCtx.Repositories

	// Step1: タイプ系フィルタ（ForMi / IsImageOnly / PlayingTime指定 / RepTypes指定）で候補repを構築する
	// rep名指定（Reps）の有無に関わらず先に評価することで、rep種別指定がrep名指定に依存していたバグを修正する
	// 複数指定された場合は和集合にする（以前はif/else ifだったため、
	// ForMiとrep種別指定を併用するとRepTypesが無視されていた）
	typeMatchReps := []reps.Repository{}
	hasTypeFilter := findCtx.ParsedFindQuery.ForMi ||
		findCtx.ParsedFindQuery.IsImageOnly ||
		findCtx.ParsedFindQuery.PlayingTime != nil ||
		findCtx.ParsedFindQuery.RepTypes != nil

	if findCtx.ParsedFindQuery.ForMi {
		// ForMiだったらMi/MiReKyou以外は無視する
		for _, rep := range repositories.MiReps {
			typeMatchReps = append(typeMatchReps, rep)
		}
		for _, rep := range repositories.MiReKyouReps.MiReKyouRepositories {
			typeMatchReps = append(typeMatchReps, rep)
		}
	}
	if findCtx.ParsedFindQuery.IsImageOnly {
		// ImageOnlyだったらIDFRep以外は無視する
		for _, rep := range repositories.IDFKyouReps {
			typeMatchReps = append(typeMatchReps, rep)
		}
	}
	if findCtx.ParsedFindQuery.PlayingTime != nil {
		// PlayingだったらTimeIsRep以外は無視する
		for _, rep := range repositories.TimeIsReps {
			typeMatchReps = append(typeMatchReps, rep)
		}
	}
	// RepTypes は nil=未指定 / 非nil空=タイプ候補0件（hasTypeFilterは真のまま）
	if findCtx.ParsedFindQuery.RepTypes != nil {
		// RepType指定の場合、指定以外は除外する
		for _, repType := range findCtx.ParsedFindQuery.RepTypes {
			typeMatchReps = append(typeMatchReps, RepsOfKyouRepType(repositories, repType)...)
		}
	}

	// Step2: タイプフィルタもrep名指定も無し → 全repをそのまま追加して終了
	// （Reps は nil=未指定 / 非nil空=rep名候補0件=0件）
	if !hasTypeFilter && findCtx.ParsedFindQuery.Reps == nil {
		for _, rep := range repositories.Reps {
			repName, err := rep.GetRepName(ctx)
			if err != nil {
				return nil, err
			}
			if _, exist := findCtx.MatchReps[repName]; !exist {
				findCtx.MatchReps[repName] = rep
			}
		}
		return nil, nil
	}

	// タイプフィルタなし（rep名のみ指定）→ 全repを候補にする
	if !hasTypeFilter {
		typeMatchReps = append(typeMatchReps, repositories.Reps...)
	}

	// Step3: 候補repを MatchReps へ入れる。
	//
	// **キャッシュrepを UnWrap() でディスク上のrepに差し替えてはいけない。**
	// typeMatchReps の要素は repositories.Reps などから採っており、
	// --cache_in_memory（デフォルトtrue）ではインメモリキャッシュのrepが入っている。
	// UnWrap() するとその中のディスク上のrepに戻ってしまい、
	// **キャッシュを丸ごとバイパスして**重複rep（同一ファイルの端末別登録）の数だけディスクを読むことになる。
	// --cache_reps_local のローカルコピーも同時に使われなくなり、外付けの元DBを読むことになる。
	// 実データでは十数個のキャッシュrepが数百個のディスク上のrepに置き換わり、
	// gitだけでプロファイル1回の計測時間あたり十数秒を使っていた（ある日の本番での実測）。
	//
	// rep名での絞り込みは**検索対象repではなく検索結果**で行う（findKyous の filterKyousByRepName）。
	// キャッシュ表は行ごとに実rep名の REP_NAME を持ち、それが Kyou.RepName に入るので絞れる。
	// ここで UnWrap() を使うのは「そのラッパに選ばれた実repが1つでもあるか」の判定だけ。
	//
	// 却下案（SQLで絞り込む／dao/reps で絞り込む／対象外のrepを除く判定も省く）と実測:
	// documents/adr/0101-filter-rep-after-cache.md
	if findCtx.ParsedFindQuery.Reps == nil {
		for _, matchRep := range typeMatchReps {
			repName, err := matchRep.GetRepName(ctx)
			if err != nil {
				return nil, err
			}
			if _, exist := findCtx.MatchReps[repName]; !exist {
				findCtx.MatchReps[repName] = matchRep
			}
		}
		return nil, nil
	}

	// Step4: rep名指定あり
	// 非nil空は「候補0件」。ここで短絡しないと、下の判定で誰も選ばれないだけになり
	// 結果は同じでも全repを無駄に列挙することになる
	targetRepNames := findCtx.ParsedFindQuery.Reps
	if len(targetRepNames) == 0 {
		return nil, nil
	}
	targetRepNameSet := make(map[string]struct{}, len(targetRepNames))
	for _, targetRepName := range targetRepNames {
		targetRepNameSet[targetRepName] = struct{}{}
	}

	for _, matchRep := range typeMatchReps {
		// UnWrap() は名前解決だけに使う。返ってきた生repを MatchReps に入れてはいけない（上のコメント）
		repImpls, err := matchRep.UnWrap()
		if err != nil {
			return nil, err
		}
		selected := false
		for _, repImpl := range repImpls {
			// 1つの leaf が複数の名前を返すことがある（RepNamesProvider。zip の Git リポジトリを
			// まとめるプラグインは manifest の名前ではなくリポジトリ名を返す）。
			// GetRepName だけを見ると、その名前を選んでもプラグインが検索対象に入らず、エラーも出ないまま0件になる。
			repNames, err := reps.RepNamesOf(ctx, repImpl)
			if err != nil {
				return nil, err
			}
			for _, repName := range repNames {
				if _, exist := targetRepNameSet[repName]; exist {
					selected = true
					break
				}
			}
			if selected {
				break
			}
		}
		// 1つも選ばれていないrepは検索しない。
		// これを省くと「kmemoだけチェック」でもgitキャッシュとプラグイン全部を呼び出すことになる
		if !selected {
			continue
		}

		repName, err := matchRep.GetRepName(ctx)
		if err != nil {
			return nil, err
		}
		if _, exist := findCtx.MatchReps[repName]; !exist {
			findCtx.MatchReps[repName] = matchRep
		}
	}
	return nil, nil
}
func (f *FindFilter) updateCache(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	err := findCtx.Repositories.UpdateCache(ctx)
	if err != nil {
		err = fmt.Errorf("error at update repositories cache: %w", err)
		return nil, err
	}
	findCtx.ParsedFindQuery.UpdateCache = false
	return nil, nil
}

// maxTagNamesForSQLFilter はタグ名の絞り込みをSQLへ降ろす上限です。
//
// 実測表と却下案（SQL一本化／Go一本化／行数で閾値を動かす）:
// documents/adr/0103-tag-filter-threshold-32.md
//
// tag rep のワード検索は `LOWER(TAG) = LOWER(?) OR LOWER(ID) = LOWER(?)` を出す。
// キャッシュのタグ表には同じ式の索引があるので、名前1つにつき索引を2回引くだけで済む
// （2026-12-21 まで索引が無く、名前の数だけ全行に LOWER() をかけていた）。
// 一方「全部取ってGoで比較」は名前の数によらず、reps.Tag(240バイト + 文字列10本)を
// 行数ぶんメモリ上に作るコストが毎回かかる。今は名前 100 個まで SQL 側のほうが安い
// （dao/reps/tag_find_bench_test.go）。
//
// それでもしきい値を 32 のままにしているのは、2経路の大小無視の範囲が違うため。
// SQL の LOWER() は ASCII だけ、Go の strings.EqualFold は Unicode まで畳むので、
// 全角の英字などの大小違いは経路で結果が変わる。しきい値を動かすと結果が変わりうる（ADR-0103 の追記）。
// 全タグスキャンを「タグ無し」検索のときだけ行う理由:
// documents/adr/0104-related-tag-ids-only-for-no-tags.md
const maxTagNamesForSQLFilter = 32

// findAllLatestTagRefs は全部のタグを読みます。IDごとの最新版だけを、必要な列だけ読みます(reps.Tag を行数ぶん作らない)。
func findAllLatestTagRefs(ctx context.Context, tagReps reps.TagRepositories) ([]reps.TagRef, error) {
	return collectFromRepos([]reps.TagRepository(tagReps), func(tagRep reps.TagRepository) ([]reps.TagRef, error) {
		return reps.FindLatestTagRefs(ctx, tagRep)
	})
}

// collectTagsForFilter はタグ絞り込みに要る3つ(MatchTags・RelatedTagIDs・AllHideTagsWhenUnchecked)を、plan のとおりに作ります。
//
// plan.isAfterMainSearch のときは、MatchKyousCurrent に残っている記録に付いたタグだけを読みます（plan.isForTimeIs なら、見つけた打刻に付いたタグ）。
// 残りが多く、全部読むほうが速いときは readAllTags で全部読みます。
//
// **「タグ無し」仮想タグを使う検索では、名前の比較もGo側でやる。**
// RelatedTagIDs のために結局は全タグを取るので、そこから名前を探しても追加の取得は要らない。
// 以前は「全タグの取得」「クエリのタグ名で絞る検索」「非表示タグ名で絞る検索」を
// 別々に投げていて、ある日の本番のプロファイルではタグ名の絞り込みだけで
// 実質CPUの半分近く（数十秒）、非表示タグの取得でさらに十数秒を使っていた。
//
// 比較は `strings.EqualFold` の完全一致・大小無視（tagNameMatcher が、名前の数によらない手間で同じ判定をする）。
// filterTagsKyous のAND分岐と同じ動作で、SQLが出していた `LOWER(TAG) = LOWER(?)` と等価。SQL は TAG 列だけでなく
// ID 列とも比較していたので、そこも同じにしてある。
func (f *FindFilter) collectTagsForFilter(ctx context.Context, findCtx *FindKyouContext, plan tagCollectionPlan, readAllTags func() ([]reps.TagRef, error)) ([]*message.GkillError, error) {
	if !plan.readsAllTags {
		if plan.needMatchTags {
			if ge, err := f.findTagsByNameInSQL(ctx, findCtx); err != nil {
				return ge, err
			}
		}
		if plan.needHideTags {
			if ge, err := f.findHideTagsByNameInSQL(ctx, findCtx, plan.hideTagNames); err != nil {
				return ge, err
			}
		}
		return nil, nil
	}

	var tags []reps.TagRef
	var err error
	isNarrowed := false
	if plan.isAfterMainSearch {
		targetIDs := slices.Collect(maps.Keys(findCtx.MatchKyousCurrent))
		if plan.isForTimeIs {
			targetIDs = slices.Collect(maps.Keys(findCtx.MatchTimeIssAtFindTimeIs))
		}
		tags, isNarrowed, err = findCtx.Repositories.TagReps.FindLatestTagRefsOfTargets(ctx, targetIDs)
		if err != nil {
			return nil, fmt.Errorf("error at get tags of remaining kyous: %w", err)
		}
	}
	if !isNarrowed {
		tags, err = readAllTags()
		if err != nil {
			return nil, fmt.Errorf("error at get all tags: %w", err)
		}
	}

	// rep跨ぎでIDごとの最新バージョンを決める。保持するのは判定に必要な3つだけ。
	// ここで reps.Tag(240バイト)をそのまま持つと実データで百MB超になる
	type latestTagRef struct {
		updateTime time.Time
		targetID   string
		isDeleted  bool
	}
	latestTags := make(map[string]latestTagRef, len(tags))
	// 名前が一致したタグだけは実体で持つ(件数が少ないので安い)
	matchTagCandidates := map[string]reps.TagRef{}
	hideTagCandidates := map[string]reps.TagRef{}
	// 新しいバージョンで名前が変わって一致しなくなったなら、古いバージョンの分を取り消す
	queryTagMatcher, hideTagMatcher := newTagNameMatcher(plan.queryTagNames), newTagNameMatcher(plan.hideTagNames)
	collectByName := func(matcher *tagNameMatcher, candidates map[string]reps.TagRef, tag reps.TagRef) {
		if matcher.matches(tag) {
			candidates[tag.ID] = tag
			return
		}
		delete(candidates, tag.ID)
	}
	for _, tag := range tags {
		if existing, exist := latestTags[tag.ID]; exist && !tag.UpdateTime.After(existing.updateTime) {
			continue
		}
		latestTags[tag.ID] = latestTagRef{updateTime: tag.UpdateTime, targetID: tag.TargetID, isDeleted: tag.IsDeleted}
		if plan.needMatchTags {
			collectByName(queryTagMatcher, matchTagCandidates, tag)
		}
		if plan.needHideTags {
			collectByName(hideTagMatcher, hideTagCandidates, tag)
		}
	}

	if plan.needRelatedTagIDs {
		// タグの対象をリスト
		for id, tag := range latestTags {
			if !findCtx.isLatestData(id, tag.updateTime) {
				continue
			}
			if tag.isDeleted {
				continue
			}
			findCtx.RelatedTagIDs[tag.targetID] = struct{}{}
		}
	}

	putLatestNotDeleted := func(candidates map[string]reps.TagRef, output map[string]reps.Tag) {
		for id, tag := range candidates {
			if !findCtx.isLatestData(id, tag.UpdateTime) {
				continue
			}
			if tag.IsDeleted {
				continue
			}
			output[id] = tagFromRef(tag)
		}
	}
	putLatestNotDeleted(matchTagCandidates, findCtx.MatchTags)
	putLatestNotDeleted(hideTagCandidates, findCtx.AllHideTagsWhenUnchecked)

	return nil, nil
}

// tagFromRef は、全タグを読む経路で名前が一致したタグを、SQLで名前を絞る経路と同じ型にそろえます。
// **ID・TargetID・Tag・UpdateTime しか入っていません**(以降の絞り込みが使うのは ID・TargetID・Tag だけ)。
// 作成者などを使う処理を後段に足すときは、2つの経路で中身が違うことに注意してください。
func tagFromRef(ref reps.TagRef) reps.Tag {
	return reps.Tag{ID: ref.ID, TargetID: ref.TargetID, Tag: ref.Tag, UpdateTime: ref.UpdateTime, IsDeleted: ref.IsDeleted}
}

// findTagsByNameInSQL はクエリのタグ名の絞り込みをSQLへ降ろします。
// 名前が少ないうちは全タグをメモリ上に作らずに済むぶんこちらが安い(上のしきい値を参照)。
func (f *FindFilter) findTagsByNameInSQL(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	query := &find.FindQuery{
		Words:    findCtx.ParsedFindQuery.Tags,
		WordsAnd: false,
		// 編集前のタグ名でヒットしないよう、IDごとの最新版のみを対象にする
		OnlyLatestData: true,
	}
	matchTags, err := findCtx.Repositories.TagReps.FindTags(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("error at get tags by name %#v: %w", findCtx.ParsedFindQuery.Tags, err)
	}
	for _, tag := range matchTags {
		if !findCtx.isLatestData(tag.ID, tag.UpdateTime) {
			continue
		}
		if tag.IsDeleted {
			continue
		}
		findCtx.MatchTags[tag.ID] = tag
	}
	return nil, nil
}

// findHideTagsByNameInSQL は強制非表示タグの取得をSQLへ降ろします。
// GetTagsByTagName は1つの名前につき全行へ LOWER() をかけるので、名前の数だけ全行を調べます。
func (f *FindFilter) findHideTagsByNameInSQL(ctx context.Context, findCtx *FindKyouContext, hideTagNames []string) ([]*message.GkillError, error) {
	for _, hideTagName := range hideTagNames {
		hideTagsInReps, err := findCtx.Repositories.TagReps.GetTagsByTagName(ctx, hideTagName)
		if err != nil {
			return nil, fmt.Errorf("error at get tags by tagname tagname=%s: %w", hideTagName, err)
		}
		for _, hideTag := range hideTagsInReps {
			if !findCtx.isLatestData(hideTag.ID, hideTag.UpdateTime) {
				continue
			}
			if hideTag.IsDeleted {
				continue
			}
			findCtx.AllHideTagsWhenUnchecked[hideTag.ID] = hideTag
		}
	}
	return nil, nil
}

func (f *FindFilter) getMatchHideTagsWhenUnchecked(
	findCtx *FindKyouContext,
	checkedTagNames []string,
	output map[string]reps.Tag,
) {
	checkedTagNameSet := make(map[string]struct{}, len(checkedTagNames))
	for _, checkedTagName := range checkedTagNames {
		checkedTagNameSet[checkedTagName] = struct{}{}
	}
	for _, hideTag := range findCtx.AllHideTagsWhenUnchecked {
		if _, checked := checkedTagNameSet[hideTag.Tag]; !checked {
			output[hideTag.ID] = hideTag
		}
	}
}

func (f *FindFilter) getMatchHideTagsWhenUnckedKyou(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	// Tags==nil でも走る（hide_tags 単独有効化。ADR-0109）。
	// checkedTagNames が nil なら「チェック済みのタグは無い」= 全 hide_tags が有効。
	f.getMatchHideTagsWhenUnchecked(findCtx, findCtx.ParsedFindQuery.Tags, findCtx.MatchHideTagsWhenUncheckedKyou)
	return nil, nil
}

func (f *FindFilter) getMatchHideTagsWhenUnckedTimeIs(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	f.getMatchHideTagsWhenUnchecked(findCtx, findCtx.ParsedFindQuery.TimeIsTags, findCtx.MatchHideTagsWhenUncheckedTimeIs)
	return nil, nil
}

func (f *FindFilter) findTimeIsTags(ctx context.Context, findCtx *FindKyouContext, readAllTags func() ([]reps.TagRef, error)) ([]*message.GkillError, error) {
	// タグを使わない場合はnil
	if findCtx.ParsedFindQuery.TimeIsTags == nil {
		return nil, nil
	}

	names := uniqueStrings(findCtx.ParsedFindQuery.TimeIsTags)

	// 名前が少ないうちは SQL に絞らせる。名前1つにつき全行へ LOWER() を適用する
	// (GetTagsByTagName の LOWER(TAG)=LOWER(?) OR LOWER(ID)=LOWER(?)) ので、
	// 名前が多いと O(行数 × 名前数) になる。多いときは全タグを1回取って Go で比較する
	// (O(行数))。しきい値と動作は collectTagsForFilter と同じ(maxTagNamesForSQLFilter)。
	if len(names) <= maxTagNamesForSQLFilter {
		for _, tagName := range names {
			matchTags, err := findCtx.Repositories.TagReps.GetTagsByTagName(ctx, tagName)
			if err != nil {
				err = fmt.Errorf("error at get tags by name %s: %w", tagName, err)
				return nil, err
			}
			for _, tag := range matchTags {
				if !findCtx.isLatestData(tag.ID, tag.UpdateTime) {
					continue
				}
				if tag.IsDeleted {
					continue
				}
				findCtx.MatchTimeIsTags[tag.ID] = tag
			}
		}
		return nil, nil
	}

	// 全タグ取得 → Go で比較。collectTagsForFilter の Go 経路と同じ動作
	// (rep跨ぎで UpdateTime 最大のバージョンを選び、strings.EqualFold で Tag/ID を完全一致・大小無視)。
	allTagsList, err := readAllTags()
	if err != nil {
		return nil, fmt.Errorf("error at get all tags for timeis tags: %w", err)
	}
	candidates := map[string]reps.TagRef{}
	latest := map[string]time.Time{}
	matcher := newTagNameMatcher(names)
	for _, tag := range allTagsList {
		if ut, exist := latest[tag.ID]; exist && !tag.UpdateTime.After(ut) {
			continue
		}
		latest[tag.ID] = tag.UpdateTime
		// 新しいバージョンで名前が変わって一致しなくなったら古いバージョンの分を取り消す
		if matcher.matches(tag) {
			candidates[tag.ID] = tag
		} else {
			delete(candidates, tag.ID)
		}
	}
	for id, tag := range candidates {
		if !findCtx.isLatestData(id, tag.UpdateTime) {
			continue
		}
		if tag.IsDeleted {
			continue
		}
		findCtx.MatchTimeIsTags[id] = tagFromRef(tag)
	}
	return nil, nil
}

// filterKyousByRepName は指定されたrep名のKyouだけを残します。**その場で詰め直します。**
//
// 数十万件の結果に対して新しいマップを作らないこと(このファイルは確保数を数えて削ってある)。
// スライスは Repositories.findKyous が呼び出しごとに新しく作るので、他所から参照されていません。
//
// **全部除外されたIDはキーごと消すこと。** 空スライスを残すと、あとの
// filterLocationKyous / filterMiForMi / overrideKyous が kyous[0] を見て panic します。
//
// **RepName が空の行は残すこと。** キャッシュrepへの write-through は
// 呼び出し側が渡した Kmemo などをそのまま INSERT するので、REP_NAME 列が空のまま入る
// (実rep名が入るのは次の UpdateCache で leaf から取り直したとき)。
// ここで除外すると、**いま追加したばかりの記録が、次の UpdateCache までずっと一覧から消える**
// (デフォルトでは自動で実行されないので、待っても戻らない)。
// 逆に残しすぎても「チェックを外したrepの、たった今書いた記録が次の UpdateCache まで残る」で済む。
// 消えるほうが明らかに重いので、判断できない行は残す。
//
// **書き込み側に「実在しないrep名」を入れさせないこと。** この関数は非空のrep名を
// 「実在するが選ばれていないrep」とみなして除外するので、合成した名前を渡されると
// 記録が、エラーも出ずに消える。実例: commit_tx(KFTLの送信経路)は一時リポジトリから読み直した記録を
// write-through していたが、GetXxxByTXID は `? AS REP_NAME` に temp rep の名前
// ("KmemoTemp" / "KC_TEMP" / "lantana_temp" …)を差し込んで返すため、
// **KFTLで書いた記録だけが一覧から丸ごと消えていた**(2026-08-19 修正)。
// ここに `*Temp` を通す例外を足してはいけない ―― temp rep の名前は付け方がばらばらで、
// 名前の一覧を2箇所で維持することになる。直すのは常に書き込み側。
// 回帰は get_kyous_tx_rep_filter_test.go が**キャッシュON/OFFの両方**で守る。
// 落とし穴5件がなぜ生まれたか（結果側で絞ることの代償）:
// documents/adr/0101-filter-rep-after-cache.md
func filterKyousByRepName(kyousMap map[string][]reps.Kyou, allowedRepNames map[string]struct{}) {
	for id, kyous := range kyousMap {
		kept := kyous[:0]
		for _, kyou := range kyous {
			if kyou.RepName == "" {
				kept = append(kept, kyou)
				continue
			}
			if _, exist := allowedRepNames[kyou.RepName]; exist {
				kept = append(kept, kyou)
			}
		}
		if len(kept) == 0 {
			delete(kyousMap, id)
			continue
		}
		kyousMap[id] = kept
	}
}

// textIDSearchCalendar は、付随テキストに当たった記録を ID で引き直すとき（と、その本体側の除外語の再検査）に
// 掛けてよい期間を返す。掛けられないときは nil, nil（今までどおり期間なしで引く）。
//
// 引き直しは期間なしだと全 rep を全期間で引き、AI 会話プラグインなどはチャンクごとに全件を読み直す。
// 期間を掛けても結果は変わらない:
//   - SQL の期間判定は秒切り捨て同士で、あとの Go の判定（newKyouTimeFilter）を必ず含む。
//     期間外のバージョンはどのみち sortAndTrimKyousMap が1件ずつ除外する。
//   - 最新バージョンを選ぶ副問い合わせには期間が掛からないので、期間外に新しいバージョンがある記録で古いバージョンに入れ替わらない。
//   - 本検索（mainQuery）は最初から同じ期間で引いている。
//
// 引き継がないもの:
//   - PeriodOfTime（時間帯・曜日）。SQL は SQLite の 'localtime'、Go は time.Local で判定し、
//     Android でだけ両者がずれる（main/common/fix_timezone.go）。SQL の結果が Go の判定結果を必ず含むとは言えないので引き継がない。
//   - ForMi と playing_time の検索。Mi の代表の選び方と期間の判定が本検索と別の経路（filterMiForMi・
//     filterPlayingTimeIsKyous）で、引き直しで全 data_type の行を返す今の形に頼っているので、今までどおり期間なしで引く。
func textIDSearchCalendar(query *find.FindQuery) (*time.Time, *time.Time) {
	if query == nil || query.ForMi || query.PlayingTime != nil {
		return nil, nil
	}
	return query.CalendarStartTime, query.CalendarEndTime
}

func (f *FindFilter) findKyous(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	var err error

	// text検索用クエリ
	targetIDs := []string{}
	for _, text := range findCtx.MatchTexts {
		targetIDs = append(targetIDs, text.TargetID)
	}

	// 付随テキストに当たった記録の引き直しにも、利用者が指定した期間を引き継ぐ（textIDSearchCalendar のコメント）。
	textIDCalendarStart, textIDCalendarEnd := textIDSearchCalendar(findCtx.ParsedFindQuery)
	matchTextFindByIDQuery := &find.FindQuery{
		IDs:               targetIDs,
		OnlyLatestData:    true,
		CalendarStartTime: textIDCalendarStart,
		CalendarEndTime:   textIDCalendarEnd,
	}

	matchReps := reps.Repositories{}
	for _, rep := range findCtx.MatchReps {
		matchReps = append(matchReps, rep)
	}

	// rep名の絞り込みは**検索結果**に対して行う。
	// 検索対象repのほうで絞ろうとするとキャッシュrepを UnWrap() することになり、
	// ディスク上のrepへ戻ってキャッシュを一切使わなくなる
	// (理由は selectMatchRepsFromQuery のコメント)。
	// nil は「未使用」。len() で判定すると全件消えるので、必ず nil で見ること
	allowedRepNames := map[string]struct{}{}
	if findCtx.ParsedFindQuery.Reps != nil {
		for _, repName := range findCtx.ParsedFindQuery.Reps {
			allowedRepNames[repName] = struct{}{}
		}
	}
	filterByRepName := findCtx.ParsedFindQuery.Reps != nil

	// 除外語（NotWords）の意味は「本体か付随テキストに除外語を含む記録を除外する」。実装は語の有無で2経路。
	//
	//   (A) 語なし・除外語あり: 「絞り込まない全体から除外語のヒットを引く」。
	//       本検索は除外語を外して絞り込まずに全体 S を取り、除外語を**肯定語として**検索した集合 E と、
	//       除外語を含む付随テキストの対象を S から引く。ReKyou は E の検索で参照先も調べるので、参照先の除外語も反映される。
	//       E は IDs で絞らない（S は全件なので、絞ると 4000 件チャンク × rep 数の無駄になる）。
	//   (B) 語あり・除外語あり: 本検索は従来どおり SQL の NOT LIKE（本体）＋ ReKyou 委譲で除外し、
	//       付随テキストで合流した記録だけ本体側を再検査する（IDs で絞った肯定検索）。
	//       (B) も (A) に統一しない理由: `foo -の` のような頻出除外語で E が巨大になり、本検索と同規模のスキャンと
	//       メモリ上への読み込みが2回になる。SQL の NOT LIKE は同じスキャンの中で済む。
	//
	// 除外語を肯定語として再検索する内部クエリは必ず WordsSkipIDMatch を立てる。
	// 立てないと「ID が除外語で始まる記録」まで除外され、「除外語は ID を見ない」が破れる。
	notWords := findCtx.ParsedFindQuery.NotWords
	notWordsOnly := len(findCtx.ParsedFindQuery.Words) == 0 && len(notWords) != 0

	mainQuery := findCtx.ParsedFindQuery
	if findCtx.mainQuery != nil {
		mainQuery = findCtx.mainQuery
	}
	if notWordsOnly {
		copied := *mainQuery
		copied.NotWords = nil
		mainQuery = &copied
	}

	// repで検索
	kyousMap, err := matchReps.FindKyous(ctx, mainQuery)
	if err != nil {
		return nil, err
	}
	if filterByRepName {
		filterKyousByRepName(kyousMap, allowedRepNames)
	}
	findCtx.phaseTimer.Mark("main_search")
	// textでマッチしたものをID検索
	textMatchKyousMap := map[string][]reps.Kyou{}
	if len(targetIDs) != 0 {
		textMatchKyousMap, err = matchReps.FindKyous(ctx, matchTextFindByIDQuery)
		if err != nil {
			return nil, err
		}
		// **こちらにも同じ絞り込みが要る。** 省くと、本文がヒットした記録だけ
		// チェックしていないrepのぶんが混ざる
		if filterByRepName {
			filterKyousByRepName(textMatchKyousMap, allowedRepNames)
		}
	}
	for id, textMatchKyous := range textMatchKyousMap {
		if _, exist := kyousMap[id]; !exist {
			kyousMap[id] = []reps.Kyou{}
		}
		kyousMap[id] = append(kyousMap[id], textMatchKyous...)
	}
	findCtx.phaseTimer.Mark("text_id_search")

	// 除外語の適用（上のコメントの (A) / (B)）
	if len(notWords) != 0 {
		var excludeQuery *find.FindQuery
		if notWordsOnly {
			// (A) 絞り込まない全体から引くための集合 E。Calendar / IDs 等はコピー元のまま（S の一部になるので軽い）
			copied := *findCtx.ParsedFindQuery
			copied.Words = notWords
			copied.NotWords = nil
			copied.WordsAnd = false
			copied.WordsSkipIDMatch = true
			excludeQuery = &copied
		} else if len(targetIDs) != 0 {
			// (B) 付随テキストで合流した記録の本体側を再検査する。
			// ID 再検索に NotWords を直接足す案は不採用: ReKyou の委譲が IDs 付きで走り、
			// 付随テキストが当たった ReKyou が全部除外される。肯定検索なら ReKyou は保守的に残る
			excludeQuery = &find.FindQuery{
				IDs:               targetIDs,
				Words:             notWords,
				WordsAnd:          false,
				WordsSkipIDMatch:  true,
				OnlyLatestData:    true,
				CalendarStartTime: textIDCalendarStart,
				CalendarEndTime:   textIDCalendarEnd,
			}
		}
		if excludeQuery != nil {
			excludeKyousMap, err := matchReps.FindKyous(ctx, excludeQuery)
			if err != nil {
				return nil, err
			}
			for id := range excludeKyousMap {
				delete(kyousMap, id)
			}
		}
		// 付随テキストに除外語を含む記録は、本体がどうであれ除外する
		for _, text := range findCtx.NotWordMatchTexts {
			delete(kyousMap, text.TargetID)
		}
		findCtx.phaseTimer.Mark("not_words")
	}

	// 削除済みのものは消す。
	//
	// IncludeDeletedData が立っているときだけ残す。デフォルト(false)は従来どおり除外。
	// **IsDeleted は使わないこと。** 唯一の読み手である
	// git_commit_log_repository_local_dir_impl.go は IsDeleted=true を
	// 「削除済みのみを探す」という逆の意味で読んでおり、意味が食い違う。
	// IncludeDeletedData は tag / text / notification の集約で既に
	// 「削除済みも含める」の意味を持っているので、1つのフラグがどの層でも同じ意味になる。
	//
	// 利用者のクエリが TagReps.FindTags / TextReps.FindTexts へ渡ることは無い
	// （それらは呼び出しごとに新しい FindQuery を組む）ので、
	// ここでフラグを立てても隠しタグや削除済みタグが漏れることはない。
	//
	// なお rekyou / mirekyou は rep の内部で削除済みを弾いており、
	// git_commit_log には削除の概念そのものが無いので、このフラグの対象外。
	if !findCtx.ParsedFindQuery.IncludeDeletedData {
		deleteTargetIDs := []string{}
		for id, kyous := range kyousMap {
			var latestKyou reps.Kyou
			for _, kyou := range kyous {
				if kyou.UpdateTime.After(latestKyou.UpdateTime) {
					latestKyou = kyou
				}
			}
			if latestKyou.IsDeleted {
				deleteTargetIDs = append(deleteTargetIDs, id)
			}
		}
		for _, deleteTargetID := range deleteTargetIDs {
			delete(kyousMap, deleteTargetID)
		}
	}
	findCtx.MatchKyousCurrent = kyousMap
	return nil, nil
}

// newKyouTimeFilter は「カレンダー期間 + 時間帯 + 曜日」の判定関数を作る。
//
// 検索中に変わらない値（期間の秒・許可曜日）を最初に一度だけ計算しておき、返す関数は
// 比較だけを行う。時刻への変換と曜日スライスのスキャンは、検索結果が多いほど
// 無視できない負荷になるため。
//
// sortAndTrimKyousMap の本判定と、ForMi で RelatedTime をdata_type ごとの時刻へ上書きした後の
// 再判定（refilterOverriddenKyousForMi）が同じ動作を共有するために切り出してある。
func newKyouTimeFilter(query *find.FindQuery) func(kyou reps.Kyou) bool {
	passes := newTimeFilter(query)
	return func(kyou reps.Kyou) bool { return passes(kyou.RelatedTime) }
}

// newTimeFilter は newKyouTimeFilter の、時刻だけを見る判定。位置情報の点（find_filter_position.go）も同じ規則で絞る。
func newTimeFilter(query *find.FindQuery) func(target time.Time) bool {
	filterPeriodOfTime := query.HasPeriodOfTimeFilter()
	var filterWeekdays bool
	var allowedWeekdays [7]bool
	var hasPeriodStart, hasPeriodEnd bool
	var periodStartSecond, periodEndSecond int64
	if filterPeriodOfTime {
		// 曜日フィルタ（nil=曜日制限なし / 非nil空=0件 / 全7曜日=制限なし）
		// nil を len==0 や len!=7 の分岐で扱うと全件が消えるので、必ず nil を先に外すこと
		filterWeekdays = query.PeriodOfTimeWeekOfDays != nil && len(query.PeriodOfTimeWeekOfDays) != 7
		if filterWeekdays {
			for _, weekday := range query.PeriodOfTimeWeekOfDays {
				if weekday >= find.SunDay && weekday <= find.SaturDay {
					allowedWeekdays[weekday] = true
				}
			}
		}

		// 秒の解釈（epoch か、その日の何秒目か）は find パッケージのアクセサで決める:
		// documents/adr/0108-period-of-time-second-of-day.md
		if sec, ok := query.PeriodStartSecondOfDay(); ok {
			hasPeriodStart = true
			periodStartSecond = int64(sec)
		}
		if sec, ok := query.PeriodEndSecondOfDay(); ok {
			hasPeriodEnd = true
			periodEndSecond = int64(sec)
		}
	}

	return func(target time.Time) bool {
		if (query.CalendarStartTime != nil && target.Before(*query.CalendarStartTime)) ||
			(query.CalendarEndTime != nil && target.After(*query.CalendarEndTime)) {
			return false
		}
		if !filterPeriodOfTime {
			return true
		}
		localTime := target.In(time.Local)

		// 曜日フィルタ
		if filterWeekdays && !allowedWeekdays[localTime.Weekday()] {
			return false
		}

		// 時間帯フィルタ
		timeSec := int64(localTime.Hour()*3600 + localTime.Minute()*60 + localTime.Second())
		if hasPeriodStart && hasPeriodEnd {
			if periodStartSecond > periodEndSecond {
				// 日付をまたぐ場合: timeSec >= start OR timeSec <= end
				if timeSec < periodStartSecond && timeSec > periodEndSecond {
					return false
				}
			} else {
				// 通常: timeSec >= start AND timeSec <= end
				if timeSec < periodStartSecond || timeSec > periodEndSecond {
					return false
				}
			}
		} else if hasPeriodStart {
			if timeSec < periodStartSecond {
				return false
			}
		} else if hasPeriodEnd {
			if timeSec > periodEndSecond {
				return false
			}
		}
		return true
	}
}

func (f *FindFilter) sortAndTrimKyousMap(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	query := findCtx.ParsedFindQuery
	// 結果は入力の map をその場で書き換えて作る（残さないキーは delete、重複排除したものは差し替え）。
	// 以前は入力と同じ容量の map を新しく作っており、数十万件では map 1つぶんの確保がまるごと要った
	// （BenchmarkFindKyousPostPipeline で、replaceLatestKyouInfos と合わせて確保の回数が約7割減。ベンチの値）。
	// Go は range 中の自キーの delete と、既にあるキーへの代入を許す（新しいキーは足さない）。
	// MatchKyousCurrent は検索ごとに作り直した map で、ほかから使われていない
	// （rep の FindKyous も意味検索の絞り込みも、呼び出しごとに新しい map を返す）。
	resultKyous := findCtx.MatchKyousCurrent

	// Kyou1件ぶんの期間判定。検索中に変わらない値は newKyouTimeFilter が1回だけ計算済みで、
	// ここは比較だけ。単一entryの高速路と従来の重複排除路の両方から同じ判定を使う。
	passesPeriodFilter := newKyouTimeFilter(query)

	for id, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 {
			delete(resultKyous, id)
			continue
		}

		// 単一entryの高速路。
		//
		// usecase.GetKyous が OnlyLatestData=true を固定し、--cache_in_memory(デフォルトtrue)では
		// 型ごとにrepが1つへまとめられるので、実データではIDの大半がここを通る。
		// 1件しかないバケツに重複排除も並び替えも要らないのに、従来はIDごとに一時マップを作り、
		// slices.Collectでスライスへ集め直してからno-opのソートをかけていた。
		// 集め直したスライスはID 1件につき1確保で、実データ(数十万件)では無視できない。
		//
		// 入力スライスをそのまま使い続けるが、あとの処理でこれを書き換えるのは overrideKyous だけで、
		// そこは ForMi のときに他が保持していないスライスに対して行われる
		// (Repositories.FindKyous も各リポジトリ実装も、呼び出しごとに新しいスライスを作る)。
		if len(kyous) == 1 {
			if !passesPeriodFilter(kyous[0]) {
				delete(resultKyous, id)
			}
			continue
		}

		// 重複排除キーは「バージョン(UpdateTime) × DataType × 表示時刻(RelatedTime)」。
		// 同じバージョン・同じDataTypeがrep間で重複したものだけを1件にまとめる。
		// 以前はRelatedTime.Unix()だけをキーにしていたため、同一IDの新旧バージョンが同秒に衝突して
		// スライス順(チャネルの回収順なので毎回変わりうる)で片方だけが残り、旧バージョンが残った検索では
		// replaceLatestKyouInfosがレコードごと除外して「出たり消えたり」していた。
		trimedKyousMap := map[kyouEntryKey]reps.Kyou{}
		for _, kyou := range kyous {
			if !passesPeriodFilter(kyou) {
				continue
			}
			trimedKyousMap[kyouEntryKey{
				updateTimeUnix:  kyou.UpdateTime.Unix(),
				dataType:        kyou.DataType,
				relatedTimeUnix: kyou.RelatedTime.Unix(),
			}] = kyou
		}

		sortedKyous := slices.Collect(maps.Values(trimedKyousMap))
		if len(sortedKyous) == 0 {
			delete(resultKyous, id)
			continue
		}
		// RelatedTime降順。同時刻はUpdateTime降順→DataTypeで決定化し、
		// あとのkyous[0]参照が常に最新バージョンを見るようにする
		slices.SortFunc(sortedKyous, func(a, b reps.Kyou) int {
			if c := b.RelatedTime.Compare(a.RelatedTime); c != 0 {
				return c
			}
			if c := b.UpdateTime.Compare(a.UpdateTime); c != 0 {
				return c
			}
			return strings.Compare(a.DataType, b.DataType)
		})

		resultKyous[id] = sortedKyous
	}

	if query.PlayingTime != nil || query.ForMi {
		for id, kyousInID := range resultKyous {
			// 最新バージョンの代表の1件に、毎回同じ結果になるように絞る(以前は不安定ソートで
			// 開始/終了の行のどちらが残るかが実行毎に変わり、playingの表示時刻が毎回違っていた)。
			// 既に1件なら選び直す余地が無いので、スライスを作り直さない。
			if len(kyousInID) == 1 {
				continue
			}
			resultKyous[id] = []reps.Kyou{newestKyouEntry(kyousInID)}
		}
	}

	findCtx.MatchKyousCurrent = resultKyous
	return nil, nil
}

func (f *FindFilter) filterMiForMi(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !(findCtx.ParsedFindQuery.ForMi) {
		return nil, nil
	}

	// Miを取得位する
	// 作成日時以外の条件でmiを取得する。その後、作成日時で取得して追加する。
	allMis := map[string]reps.Mi{}
	withoutCreatedMiFindQuery := *findCtx.ParsedFindQuery
	withoutCreatedMiFindQuery.IncludeCreateMi = false
	withoutCreatedMis, err := findCtx.Repositories.MiReps.FindMi(ctx, &withoutCreatedMiFindQuery)
	if err != nil {
		err = fmt.Errorf("error at get without created mis: %w", err)
		return nil, err
	}
	for _, mi := range withoutCreatedMis {
		if existMi, exist := allMis[mi.ID]; exist {
			if mi.UpdateTime.After(existMi.UpdateTime) {
				allMis[mi.ID] = mi
			}
		} else {
			allMis[mi.ID] = mi
		}
	}

	// IncludeCreateMi が既に false なら withoutCreatedMiFindQuery と ParsedFindQuery は
	// 同じ内容の構造体なので、この2回目は1回目とまったく同じ行を返す。
	// 受け側のループは `if !exist` しか見ないので何も足さない ―― 丸ごと無駄な集約検索。
	// miボードの追加検索が4回から2回になる。
	if findCtx.ParsedFindQuery.IncludeCreateMi {
		withCreatedMis, err := findCtx.Repositories.MiReps.FindMi(ctx, findCtx.ParsedFindQuery)
		if err != nil {
			err = fmt.Errorf("error at get all mis: %w", err)
			return nil, err
		}
		for _, mi := range withCreatedMis {
			if _, exist := allMis[mi.ID]; !exist {
				allMis[mi.ID] = mi
			}
		}
	}

	// MiReKyouもMiと同じ扱いでボードに並べる。Miへ変換してから同じパイプラインに乗せる
	mireKyouIDs := map[string]struct{}{}
	withoutCreatedMiReKyous, err := findCtx.Repositories.MiReKyouReps.FindMiReKyou(ctx, &withoutCreatedMiFindQuery)
	if err != nil {
		err = fmt.Errorf("error at get without created mirekyous: %w", err)
		return nil, err
	}
	for _, mirekyou := range withoutCreatedMiReKyous {
		mi := mirekyou.ToMi()
		mireKyouIDs[mi.ID] = struct{}{}
		if existMi, exist := allMis[mi.ID]; exist {
			if mi.UpdateTime.After(existMi.UpdateTime) {
				allMis[mi.ID] = mi
			}
		} else {
			allMis[mi.ID] = mi
		}
	}

	// IncludeCreateMi が既に false なら withoutCreatedMiFindQuery と ParsedFindQuery は
	// 同じ内容の構造体なので、この2回目は1回目とまったく同じ行を返す。
	// 受け側のループは `if !exist` しか見ないので何も足さない ―― 丸ごと無駄な集約検索。
	// miボードの追加検索が4回から2回になる。
	if findCtx.ParsedFindQuery.IncludeCreateMi {
		withCreatedMiReKyous, err := findCtx.Repositories.MiReKyouReps.FindMiReKyou(ctx, findCtx.ParsedFindQuery)
		if err != nil {
			err = fmt.Errorf("error at get all mirekyous: %w", err)
			return nil, err
		}
		for _, mirekyou := range withCreatedMiReKyous {
			mi := mirekyou.ToMi()
			mireKyouIDs[mi.ID] = struct{}{}
			if _, exist := allMis[mi.ID]; !exist {
				allMis[mi.ID] = mi
			}
		}
	}

	// チェック状態から対象Miを抽出する
	targetMis := []reps.Mi{}
	for _, mi := range allMis {
		switch string(findCtx.ParsedFindQuery.MiCheckState) {
		case string(find.Checked):
			if mi.IsChecked {
				targetMis = append(targetMis, mi)
			}
		case string(find.UncCheck):
			if !mi.IsChecked {
				targetMis = append(targetMis, mi)
			}
		default:
			// find.All、および未指定(空文字)・未知の値は全件対象にする。
			// 以前はdefault節が無く、mi_check_stateを送らないクライアント(MCP等)で
			// mi検索が無条件0件になっていた
			targetMis = append(targetMis, mi)
		}
	}

	// 対象MiのKyouのみを抽出する
	// 主経路(get_kyous)はOnlyLatestData=true固定でMatchKyousCurrentのキーはkyou.IDそのものだが、
	// OnlyLatestData=falseの場合はID+UpdateTime.Unix()形式になりmi.IDで直接引けない。
	// どちらでも動くよう、値の kyous[0].ID を見てキーをmi.IDにそろえて格納する。
	//
	// Mi 1件ごとに MatchKyousCurrent を全部調べると O(Mi数 × Kyou数) になる。
	// miボードは Mi数 ≒ Kyou数 なので実質 O(K^2)。
	// kyous[0].ID を引ける索引を1回だけ作って引く。
	kyousByKyouID := make(map[string][]reps.Kyou, len(findCtx.MatchKyousCurrent))
	for _, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 {
			continue
		}
		if _, exist := kyousByKyouID[kyous[0].ID]; !exist {
			kyousByKyouID[kyous[0].ID] = kyous
		}
	}
	filteredKyous := map[string][]reps.Kyou{}
	for _, mi := range targetMis {
		if kyous, exist := kyousByKyouID[mi.ID]; exist {
			filteredKyous[mi.ID] = kyous
		}
	}

	findCtx.MatchMisAtFilterMi = allMis
	findCtx.MiReKyouIDs = mireKyouIDs
	findCtx.MatchKyousCurrent = filteredKyous
	return nil, nil
}

func (f *FindFilter) filterTagsKyous(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	// タグで絞る指定なのにタグが1つもチェックされていない場合は0件にする。
	// 以前はORが「何かタグの付いた全Kyou」・ANDが0件と挙動が割れていた
	if len(findCtx.ParsedFindQuery.Tags) == 0 {
		findCtx.MatchKyousCurrent = map[string][]reps.Kyou{}
		return nil, nil
	}

	if !(findCtx.ParsedFindQuery.TagsAnd) {
		// ORの場合のフィルタリング処理。
		//
		// 以前は「タグ一致」「タグ無し」「合成」の3つのマップを結果件数ぶん作っていた。
		// 求める集合は同じなので、MatchKyousCurrentを1周して残さないキーをdeleteする形にしてある
		// (Goはrange中の自キーのdeleteを許す)。数十万件ではマップ3つぶんの確保がまるごと消える。
		// MatchKyousCurrentは検索ごとに作り直した map で、ほかから使われていないので、
		// その場で削って問題ない（sortAndTrimKyousMap・replaceLatestKyouInfos も同じ map を書き換える）。

		// クエリのタグが付いているKyouのID集合
		matchOrTagTargetIDs := make(map[string]struct{}, len(findCtx.MatchTags))
		for _, tag := range findCtx.MatchTags {
			matchOrTagTargetIDs[tag.TargetID] = struct{}{}
		}

		// タグ無し込であればそれもいれる
		existNoTags := false
		for _, tag := range findCtx.ParsedFindQuery.Tags {
			if tag == NoTags {
				existNoTags = true
				break
			}
		}

		for id := range findCtx.MatchKyousCurrent {
			if _, hasQueryTag := matchOrTagTargetIDs[id]; hasQueryTag {
				continue
			}
			if existNoTags {
				if _, relatedTagKyou := findCtx.RelatedTagIDs[id]; !relatedTagKyou {
					continue
				}
			}
			delete(findCtx.MatchKyousCurrent, id)
		}
		// 非表示タグ(hide_tags)の適用は独立ステップ filterHideTagsKyous が行う(ADR-0109)
	} else {
		// ANDの場合のフィルタリング処理
		// クエリのタグ名を基準に交差する。
		//  - クエリ中のタグ名が1件もヒットしなければ結果は空(ANDの動作。
		//    以前は実在タグだけを回っていたため、存在しないタグ名が、エラーも出ずに無視され、ANDの条件が甘くなっていた)
		//  - タグ名の比較は大文字小文字を無視(OR分岐が使うSQLの LOWER()= と同じ動作。
		//    以前はGoの==で大小を区別しており、OR/ANDで結果が非対称だった)
		//  - NoTags("no tags")は「タグが1つも付いていない」という仮想タグとして交差に参加する
		queryTagNames := uniqueStrings(findCtx.ParsedFindQuery.Tags)

		// クエリタグ名ごとに、そのタグを持つKyouをkyou.IDで引けるmapを作る。
		// 比較はmap参照で行うこと。
		// 以前は交差の内側もループして文字列比較しており、
		// タグAND5個 × Kyou 5,000件で約1.25億回の比較になっていた。
		kyousByQueryTagName := make(map[string]map[string][]reps.Kyou, len(queryTagNames))
		queryTagNamesByFoldKey := groupTagNamesByFoldKey(queryTagNames)
		for _, tag := range findCtx.MatchTags {
			kyous, exist := findCtx.MatchKyousCurrent[tag.TargetID]
			if !exist {
				continue
			}
			for _, queryTagName := range queryTagNamesByFoldKey[tagNameFoldKey(tag.Tag)] {
				if _, exist := kyousByQueryTagName[queryTagName]; !exist {
					kyousByQueryTagName[queryTagName] = map[string][]reps.Kyou{}
				}
				kyousByQueryTagName[queryTagName][tag.TargetID] = kyous
			}
		}

		// タグ無し(NoTags)の対象Kyouを構築する
		for _, queryTagName := range queryTagNames {
			if queryTagName != NoTags {
				continue
			}
			noTagKyous := make(map[string][]reps.Kyou, len(findCtx.MatchKyousCurrent))
			for id, kyous := range findCtx.MatchKyousCurrent {
				if _, relatedTagKyou := findCtx.RelatedTagIDs[id]; !relatedTagKyou {
					noTagKyous[id] = kyous
				}
			}
			kyousByQueryTagName[queryTagName] = noTagKyous
		}

		// クエリの全タグ名に存在するKyouだけを抽出
		filteredByTags := map[string][]reps.Kyou{}
		for index, queryTagName := range queryTagNames {
			currentMatchKyous := kyousByQueryTagName[queryTagName] // ヒット無しならnil=空集合
			if index == 0 {
				for kyouID, kyous := range currentMatchKyous {
					filteredByTags[kyouID] = kyous
				}
				continue
			}
			matchThisLoopKyousMap := make(map[string][]reps.Kyou, len(filteredByTags))
			for kyouID, kyous := range filteredByTags {
				if _, exist := currentMatchKyous[kyouID]; exist {
					matchThisLoopKyousMap[kyouID] = kyous
				}
			}
			filteredByTags = matchThisLoopKyousMap
		}

		// 非表示タグ(hide_tags)の適用は独立ステップ filterHideTagsKyous が行う(ADR-0109)
		findCtx.MatchKyousCurrent = filteredByTags
	}

	return nil, nil
}

// filterHideTagsKyous は非表示タグ(hide_tags)の対象を結果から消す。
//
// filterTagsKyous から独立したステップなのは、Tags==nil(タグ絞り込みなし)でも
// hide_tags を単独で働かせるため。「同じ名前が tags にも入っていれば消さない」
// 動作は集合を作る getMatchHideTagsWhenUnchecked 側が担っており、ここは
// 出来上がった集合の対象を消すだけ。集合が空なら実質no-op。
// 経緯と却下案: documents/adr/0109-hide-tags-standalone.md
func (f *FindFilter) filterHideTagsKyous(_ context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	for _, hideTag := range findCtx.MatchHideTagsWhenUncheckedKyou {
		delete(findCtx.MatchKyousCurrent, hideTag.TargetID)
	}
	return nil, nil
}

func (f *FindFilter) filterTagsTimeIs(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	// TimeIsタグ絞り込みを使わない場合(タグ列が未指定=nil)は、削除済みを除いた全TimeIsを通す。
	// 以前はTimeIsTags==nilだとOR/ANDどちらの分岐にも入らず、
	// MatchTimeIssAtFilterTagsが空のまま=検索全体が0件になっていた。
	//
	// 非表示タグ(hide_tags)はタグ絞り込みの有無と独立に適用する（単独有効化。
	// Kyou 側の filterHideTagsKyous と対称。ADR-0109）。TimeIsTags==nil でも
	// HideTags があれば集合が埋まっているので、この分岐でも消してから返す。
	if findCtx.ParsedFindQuery.TimeIsTags == nil {
		for _, timeis := range findCtx.MatchTimeIssAtFindTimeIs {
			if timeis.IsDeleted {
				continue
			}
			findCtx.MatchTimeIssAtFilterTags[timeis.ID] = timeis
		}
		for _, hideTag := range findCtx.MatchHideTagsWhenUncheckedTimeIs {
			delete(findCtx.MatchTimeIssAtFilterTags, hideTag.TargetID)
		}
		return nil, nil
	}

	// タグで絞る指定なのにタグが1つもチェックされていない場合は0件にする(Kyou側と同じ)
	if len(findCtx.ParsedFindQuery.TimeIsTags) == 0 {
		return nil, nil
	}

	if !(findCtx.ParsedFindQuery.TimeIsTagsAnd) {
		// ORの場合のフィルタリング処理

		// タグ対象Kyouリスト
		matchOrTagTimeIss := map[string]reps.TimeIs{}
		for _, tag := range findCtx.MatchTimeIsTags {
			matchTimeis, exist := findCtx.MatchTimeIssAtFindTimeIs[tag.TargetID]
			if !exist {
				continue
			}
			matchOrTagTimeIss[matchTimeis.ID] = matchTimeis
		}

		// タグ無しKyouリスト
		noTagTimeIss := map[string]reps.TimeIs{}
		for _, timeis := range findCtx.MatchTimeIssAtFindTimeIs {
			_, relatedTagTimeIs := findCtx.RelatedTagIDs[timeis.ID]
			if !relatedTagTimeIs {
				noTagTimeIss[timeis.ID] = timeis
			}
		}

		// タグ無し込であればそれもいれる
		existNoTags := false
		for _, tag := range findCtx.ParsedFindQuery.TimeIsTags {
			if tag == NoTags {
				existNoTags = true
				break
			}
		}

		// タグフィルタしたものをCtxに収める
		for _, timeis := range matchOrTagTimeIss {
			findCtx.MatchTimeIssAtFilterTags[timeis.ID] = timeis
		}
		if existNoTags {
			for _, timeis := range noTagTimeIss {
				findCtx.MatchTimeIssAtFilterTags[timeis.ID] = timeis
			}
		}

		// 非表示タグの対象を消す
		for _, hideTag := range findCtx.MatchHideTagsWhenUncheckedTimeIs {
			delete(findCtx.MatchTimeIssAtFilterTags, hideTag.TargetID)
		}

	} else {
		// ANDの場合のフィルタリング処理
		// Kyou側(filterTagsKyous)と同じく、クエリのタグ名を基準に交差する。
		//  - クエリ中のタグ名が1件もヒットしなければ結果は空(ANDの動作)
		//  - タグ名の比較は大文字小文字を無視(SQLの LOWER()= と同じ動作)
		//  - NoTags("no tags")は仮想タグとして交差に参加する。
		//    以前はNoTags用の内側mapを初期化しないままnil mapへ代入しており、
		//    タグ無しTimeIsが1件でもあるとpanicしていた
		queryTagNames := uniqueStrings(findCtx.ParsedFindQuery.TimeIsTags)

		timeIssByQueryTagName := make(map[string]map[string]reps.TimeIs, len(queryTagNames))
		queryTagNamesByFoldKey := groupTagNamesByFoldKey(queryTagNames)
		for _, tag := range findCtx.MatchTimeIsTags {
			timeis, exist := findCtx.MatchTimeIssAtFindTimeIs[tag.TargetID]
			if !exist {
				continue
			}
			for _, queryTagName := range queryTagNamesByFoldKey[tagNameFoldKey(tag.Tag)] {
				if _, exist := timeIssByQueryTagName[queryTagName]; !exist {
					timeIssByQueryTagName[queryTagName] = map[string]reps.TimeIs{}
				}
				timeIssByQueryTagName[queryTagName][timeis.ID] = timeis
			}
		}

		// タグ無し(NoTags)の対象TimeIsを構築する
		for _, queryTagName := range queryTagNames {
			if queryTagName != NoTags {
				continue
			}
			noTagTimeIss := map[string]reps.TimeIs{}
			for _, timeis := range findCtx.MatchTimeIssAtFindTimeIs {
				if _, relatedTagTimeIs := findCtx.RelatedTagIDs[timeis.ID]; !relatedTagTimeIs {
					noTagTimeIss[timeis.ID] = timeis
				}
			}
			timeIssByQueryTagName[queryTagName] = noTagTimeIss
		}

		// クエリの全タグ名に存在するTimeIsだけを抽出
		hasAllMatchTagsTimeIssMap := map[string]reps.TimeIs{}
		for index, queryTagName := range queryTagNames {
			currentMatchTimeIss := timeIssByQueryTagName[queryTagName] // ヒット無しならnil=空集合
			if index == 0 {
				for id, timeis := range currentMatchTimeIss {
					hasAllMatchTagsTimeIssMap[id] = timeis
				}
				continue
			}
			matchThisLoopTimeIssMap := make(map[string]reps.TimeIs, len(hasAllMatchTagsTimeIssMap))
			for id, timeis := range hasAllMatchTagsTimeIssMap {
				if _, exist := currentMatchTimeIss[id]; exist {
					matchThisLoopTimeIssMap[id] = timeis
				}
			}
			hasAllMatchTagsTimeIssMap = matchThisLoopTimeIssMap
		}

		findCtx.MatchTimeIssAtFilterTags = hasAllMatchTagsTimeIssMap

		// 非表示タグの対象を消す
		for _, hideTag := range findCtx.MatchHideTagsWhenUncheckedTimeIs {
			delete(findCtx.MatchTimeIssAtFilterTags, hideTag.TargetID)
		}
	}
	return nil, nil
}

// matchTimeIsIntervals は、条件に合った打刻（MatchTimeIssAtFilterTags）の、始まりから終わりまでの区間を返す。
func (c *FindKyouContext) matchTimeIsIntervals() inclusiveTimeIntervalIndex {
	intervals := make([]inclusiveTimeInterval, 0, len(c.MatchTimeIssAtFilterTags))
	for _, timeis := range c.MatchTimeIssAtFilterTags {
		intervals = append(intervals, inclusiveTimeInterval{start: timeis.StartTime, end: timeis.EndTime})
	}
	return newInclusiveTimeIntervalIndex(intervals)
}

func (f *FindFilter) filterPlayingTimeIsKyous(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !findCtx.ParsedFindQuery.HasTimeIsFilter() {
		return nil, nil
	}

	intervalIndex := findCtx.matchTimeIsIntervals()

	filteredByTimeIs := make(map[string][]reps.Kyou, len(findCtx.MatchKyousCurrent))
	for id, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 {
			continue
		}
		if intervalIndex.contains(kyous[0].RelatedTime) {
			filteredByTimeIs[id] = kyous
		}
	}
	findCtx.MatchKyousCurrent = filteredByTimeIs
	return nil, nil
}

// findTimeIs は「状況」の条件に合う打刻を選ぶ。期間の条件があれば、**期間に重なる打刻を全部**選ぶ。
//
// 期間は、記録を絞る条件であって、打刻の始まりや終わりを絞る条件ではない。打刻の検索に期間をそのまま渡すと、
// 期間の中で始まるか終わる打刻だけが返り、期間の前から後まで続く打刻と、まだ終わっていない打刻が抜ける。
// 抜けると「状況 X」で記録が出ず、「状況 X ではない」で除いたはずの記録と位置が残る（共有と HTML 出力では相手に渡る）。
func (f *FindFilter) findTimeIs(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	query := findCtx.ParsedFindQuery
	if !query.HasTimeIsFilter() {
		return nil, nil
	}
	from, to := timeIsSearchPeriod(query)

	allTimeIss := []reps.TimeIs{}
	var err error
	if len(query.TimeIsWords)+len(query.TimeIsNotWords) == 0 && query.HasCalendarFilter() {
		// 語が無いと全部の打刻が対象になるので、期間に重なるものだけを読む。
		// 付いたテキストで探す打刻も、語が無ければ無い（findTimeIsTexts）
		allTimeIss, err = findCtx.Repositories.TimeIsReps.FindLatestTimeIsOverlapping(ctx, from, to)
	} else {
		// 期間は渡さず、語だけで探す。
		// 編集前のタイトルで見つけないよう、IDごとの最新版だけを対象にする(findTags/findTextsGenericと同じ考慮)
		timeisFindKyouQuery := &find.FindQuery{
			Words:          query.TimeIsWords,
			NotWords:       query.TimeIsNotWords,
			WordsAnd:       query.TimeIsWordsAnd,
			OnlyLatestData: true,
		}
		allTimeIss, err = collectFromRepos([]reps.TimeIsRepository(findCtx.Repositories.TimeIsReps), func(rep reps.TimeIsRepository) ([]reps.TimeIs, error) {
			return rep.FindTimeIs(ctx, timeisFindKyouQuery)
		})
	}
	if err != nil {
		return nil, fmt.Errorf("error at find timeiss: %w", err)
	}

	// 本文ヒット由来のID検索は、leaf rep を直接呼び出さず、まとめ役の repositories を通す。
	// IDリストはヒット数ぶん膨らみ、leaf の FindTimeIs はIDを分割しないので、
	// バインド変数が上限(SQLITE_MAX_VARIABLE_NUMBER)を超えると検索が丸ごとエラーになる。
	// 集約の TimeIsReps.FindTimeIs は findChunkedByIDs で分割する。
	// findTimeIs はリクエストの本流から呼ばれ、threads.Go の入れ子にならない。
	targetIDs := []string{}
	for _, text := range findCtx.MatchTimeIsTexts {
		targetIDs = append(targetIDs, text.TargetID)
	}
	if len(targetIDs) != 0 {
		textMatchTimeiss, err := findCtx.Repositories.TimeIsReps.FindTimeIs(ctx, &find.FindQuery{IDs: targetIDs, OnlyLatestData: true})
		if err != nil {
			return nil, fmt.Errorf("error at find timeiss by text-matched ids: %w", err)
		}
		allTimeIss = append(allTimeIss, textMatchTimeiss...)
	}

	// TimeIs集約
	for _, timeis := range allTimeIss {
		if !findCtx.isLatestData(timeis.ID, timeis.UpdateTime) {
			continue
		}
		upsertIfNewer(findCtx.MatchTimeIssAtFindTimeIs, timeis.ID, timeis, func(t reps.TimeIs) time.Time { return t.UpdateTime })
	}

	// 期間に重なるかは、最新のバージョンを決めた後で見る。先に外すと、期間の外へ動かした打刻の、編集前のバージョンが残る
	maps.DeleteFunc(findCtx.MatchTimeIssAtFindTimeIs, func(_ string, timeis reps.TimeIs) bool {
		return timeis.IsDeleted || !timeis.Overlaps(from, to)
	})

	return nil, nil
}

// timeIsSearchPeriod は、打刻を探す期間（両端を含む）を返す。決めていない側は、どの打刻も外れない時刻にする。
//
// 記録の期間は秒の単位で比べるので、ここでも開始の秒の始めから、終了の秒の終わりまでに広げる。
// 広げないと、開始に1秒未満の端数があるとき、同じ秒に終わった打刻が外れる（キャッシュの表の時刻は秒に切り捨ててある）。
func timeIsSearchPeriod(query *find.FindQuery) (from time.Time, to time.Time) {
	to = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC)
	if query.CalendarStartTime != nil {
		from = query.CalendarStartTime.Truncate(time.Second)
	}
	if query.CalendarEndTime != nil {
		to = query.CalendarEndTime.Truncate(time.Second).Add(time.Second - time.Nanosecond)
	}
	return from, to
}

// mapFilterGPSWindow は地図条件の判定で GPS の点を読む期間を決める。isAllDays なら全日を読む。
//   - 開始だけ: 開始日の 0:00:00 から 23:59:59 まで
//   - 開始と終了: 開始から、終了日の 23:59:59 まで
//   - それ以外（終了だけを含む）: 全日
func mapFilterGPSWindow(query *find.FindQuery) (startTime *time.Time, endTime *time.Time, isAllDays bool) {
	start := query.CalendarStartTime
	end := query.CalendarEndTime
	switch {
	case start != nil && end == nil:
		s := time.Time(*start)
		e := time.Time(*start).Add(time.Hour*23 + time.Minute*59 + time.Second*59)
		return &s, &e, false
	case start != nil && end != nil:
		s := time.Time(*start)
		e := time.Time(*end).Add(time.Hour*23 + time.Minute*59 + time.Second*59)
		return &s, &e, false
	default:
		return nil, nil, true
	}
}

// loadGPSLogsForMapFilter は地図条件の判定に使う GPS の点を、全 GPS rep から読む（並び替える前）。
func loadGPSLogsForMapFilter(ctx context.Context, gpsLogReps []reps.GPSLogRepository, query *find.FindQuery) ([]reps.GPSLog, error) {
	startTime, endTime, isAllDays := mapFilterGPSWindow(query)
	return collectFromRepos(gpsLogReps, func(rep reps.GPSLogRepository) ([]reps.GPSLog, error) {
		if isAllDays {
			return rep.GetAllGPSLogs(ctx)
		}
		return rep.GetGPSLogs(ctx, startTime, endTime)
	})
}

// startGPSLogLoadForMapFilter は、地図条件（半径が正）があれば GPS の点の読み込みを goroutine で始める。
//
// 以前は本検索・あとの絞り込みが終わってから直列に読んでいた。GPS の点は検索結果に依らず、
// 読む期間も同じ ParsedFindQuery から同じ規則（mapFilterGPSWindow）で決まるので、先に読み始めても点の集合は同じ。
// 期間の無い地図条件は GPX を全部読むので、本検索の裏に隠せるかどうかで時間が大きく変わる。
//
// 結果はバッファ1のチャネルに1つだけ置く。検索が途中のエラーで戻って誰も受け取らなくても goroutine は詰まらない。
func startGPSLogLoadForMapFilter(ctx context.Context, findCtx *FindKyouContext) {
	query := findCtx.ParsedFindQuery
	if query == nil || !query.HasMapFilter() || *query.MapRadius <= 0 || findCtx.Repositories == nil {
		return
	}
	gpsLogReps := []reps.GPSLogRepository(findCtx.Repositories.GPSLogReps)
	resultCh := make(chan gpsLogLoadResult, 1)
	go func() {
		started := time.Now()
		logs, err := loadGPSLogsForMapFilter(ctx, gpsLogReps, query)
		resultCh <- gpsLogLoadResult{logs: logs, err: err, elapsed: time.Since(started)}
	}()
	findCtx.gpsLogsForMapFilter = resultCh
}

// receiveGPSLogsForMapFilter は地図条件の GPS の点を返す。startGPSLogLoadForMapFilter が読み始めていれば
// その結果を待って受け取り、読み始めていなければ（FindKyouContext を直に組むテストなど）ここで読む。
// 待った時間は処理 gps_wait、裏で読むのにかかった時間は gps_load として計測の行に載せる。
func receiveGPSLogsForMapFilter(ctx context.Context, findCtx *FindKyouContext) ([]reps.GPSLog, error) {
	if findCtx.gpsLogsForMapFilter == nil {
		return loadGPSLogsForMapFilter(ctx, []reps.GPSLogRepository(findCtx.Repositories.GPSLogReps), findCtx.ParsedFindQuery)
	}
	findCtx.phaseTimer.Mark("post_filters")
	result := <-findCtx.gpsLogsForMapFilter
	findCtx.gpsLogsForMapFilter = nil
	findCtx.phaseTimer.Mark("gps_wait")
	findCtx.phaseTimer.Record("gps_load", result.elapsed)
	return result.logs, result.err
}

func (f *FindFilter) filterLocationKyous(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !findCtx.ParsedFindQuery.HasMapFilter() {
		return nil, nil
	}

	matchKyous := map[string][]reps.Kyou{}

	// radius, latitude, longitudeを取得
	// 半径が未指定(0以下)の場合は絞り込まない。
	// 以前はradius=0のまま距離判定に使われ、全Kyouが、エラーも出ずに消えていた
	if *findCtx.ParsedFindQuery.MapRadius <= 0 {
		return nil, nil
	}
	radius := *findCtx.ParsedFindQuery.MapRadius / 1000
	latitude := *findCtx.ParsedFindQuery.MapLatitude
	longitude := *findCtx.ParsedFindQuery.MapLongitude

	// GPSLogを取得する（本検索と並行に読み始めていれば、その結果を受け取る）
	matchGPSLogs, err := receiveGPSLogsForMapFilter(ctx, findCtx)
	if err != nil {
		return nil, fmt.Errorf("error at filter gpslogs: %w", err)
	}

	// 並び替え
	slices.SortFunc(matchGPSLogs, func(a, b reps.GPSLog) int { return a.RelatedTime.Compare(b.RelatedTime) })

	// 該当する時間を出す
	matchGPSLogSetList := [][]reps.GPSLog{}

	// 圏内の点の前後両方の区間を滞在区間とする。
	// 以前は「圏内点→次点」しか追加されず、圏外→圏内の入りの区間が抜け、
	// 最後の点だけが圏内の場合は区間が1つも作られず全Kyouが消えていた
	preTrue := false // 一つ前の点が圏内だった
	for i := range matchGPSLogs {
		inRadius := calcDistanceKm(latitude, longitude, matchGPSLogs[i].Latitude, matchGPSLogs[i].Longitude) <= radius
		if i > 0 && (preTrue || inRadius) {
			matchGPSLogSetList = append(matchGPSLogSetList, []reps.GPSLog{
				matchGPSLogs[i-1],
				matchGPSLogs[i],
			})
		}
		preTrue = inRadius
	}

	intervals := make([]inclusiveTimeInterval, 0, len(matchGPSLogSetList))
	for _, gpsLogSet := range matchGPSLogSetList {
		end := gpsLogSet[1].RelatedTime
		intervals = append(intervals, inclusiveTimeInterval{start: gpsLogSet[0].RelatedTime, end: &end})
	}
	intervalIndex := newInclusiveTimeIntervalIndex(intervals)

	// KyouがLocation内か判定。他の時刻フィルタと同じく両端を含む。
	for id, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 {
			continue
		}
		if intervalIndex.contains(kyous[0].RelatedTime) {
			matchKyous[id] = kyous
		}
	}

	findCtx.MatchKyousCurrent = matchKyous
	return nil, nil
}
func (f *FindFilter) overrideKyous(_ context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !findCtx.ParsedFindQuery.ForMi {
		// kyou検索の場合は何もしない
		return nil, nil
	}
	// miの場合は
	// 表示したとき、指定日時か作成日時かわかるようにDataTypeを上書きする
	for _, mi := range findCtx.MatchMisAtFilterMi {
		kyous, exist := findCtx.MatchKyousCurrent[mi.ID]
		if exist {
			// MiReKyou由来のものはクライアントがtyped_mirekyouを引けるようプレフィックスを変える
			dataTypePrefix := "mi"
			if _, isMiReKyou := findCtx.MiReKyouIDs[mi.ID]; isMiReKyou {
				dataTypePrefix = "mirekyou"
			}

			if string(findCtx.ParsedFindQuery.MiSortType) == string(find.CreateTime) {
				kyous[0].DataType = dataTypePrefix + "_create"
				kyous[0].RelatedTime = mi.CreateTime
			} else if string(findCtx.ParsedFindQuery.MiSortType) == string(find.EstimateStartTime) && mi.EstimateStartTime != nil {
				kyous[0].DataType = dataTypePrefix + "_start"
				kyous[0].RelatedTime = *mi.EstimateStartTime
			} else if string(findCtx.ParsedFindQuery.MiSortType) == string(find.EstimateEndTime) && mi.EstimateEndTime != nil {
				kyous[0].DataType = dataTypePrefix + "_end"
				kyous[0].RelatedTime = *mi.EstimateEndTime
			} else if string(findCtx.ParsedFindQuery.MiSortType) == string(find.LimitTime) && mi.LimitTime != nil {
				kyous[0].DataType = dataTypePrefix + "_limit"
				kyous[0].RelatedTime = *mi.LimitTime
			} else {
				// ソート基準の時刻(見積開始等)が未設定のMiは作成日時にフォールバックする。
				// 以前は_createとしながらUpdateTimeを入れており、表示時刻が作成日時とずれていた
				kyous[0].DataType = dataTypePrefix + "_create"
				kyous[0].RelatedTime = mi.CreateTime
			}

		}
	}
	return nil, nil
}

// refilterOverriddenKyousForMi は、overrideKyous が RelatedTime を mi_sort_type の
// data_type ごとの時刻（期限・見積開始など）へ上書きした後に、カレンダー期間・時間帯・曜日の
// フィルタを上書き後の時刻でもう一度適用する。
//
// sortAndTrimKyousMap の判定は上書き前の時刻に対して行われるため、ここで再判定
// しないと「判定した時刻」と「表示される時刻」が別物になり、for_mi + 期間/時間帯
// 指定の検索で期間の外の時刻を持つ行が返る（指摘 S1'）。
// 「for_mi の期間・時間帯・曜日フィルタは mi_sort_type に対応する時刻に対して掛かる」が仕様。
//
// 除外した ID はキーごと削除する（空スライスを残すとあとの kyous[0] 参照が panic する）。
func (f *FindFilter) refilterOverriddenKyousForMi(_ context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	query := findCtx.ParsedFindQuery
	if !query.ForMi {
		return nil, nil
	}
	if !query.HasCalendarFilter() && !query.HasPeriodOfTimeFilter() {
		return nil, nil
	}
	passes := newKyouTimeFilter(query)
	for id, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 || !passes(kyous[0]) {
			delete(findCtx.MatchKyousCurrent, id)
		}
	}
	return nil, nil
}

func (f *FindFilter) sortResultKyous(_ context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !findCtx.ParsedFindQuery.ForMi {
		// kyouとしてソート。並び順は RelatedTime(秒)降順、同着はID昇順。
		//
		// **本体スライスを直接 SortFunc しない。** reps.Kyou は232バイトあり、
		// pdqsort はその実体を動かすので、数十万件では比較のたびの Unix() 計算
		// (n log n 回で数千万回級)と合わせて memmove がGB級になる。
		// 32バイトのキーだけ並べ替えてから、本体は巡回置換で1要素あたり1回だけ動かす。
		// 追加で確保するのはキー配列1本(1件32バイト)だけで、本体のコピーは作らない。
		sortResultKyousByKey(findCtx.ResultKyous)
		findCtx.ResultKyous = dedupAdjacentResultKyous(findCtx.ResultKyous)
		return nil, nil
	}

	// miとしてソート。指定日時でソートする。指定日時がないものは、末尾に作成日時でくっつける
	sortType := findCtx.ParsedFindQuery.MiSortType
	slices.SortFunc(findCtx.ResultKyous, func(a, b reps.Kyou) int {
		aMi := findCtx.MatchMisAtFilterMi[a.ID]
		bMi := findCtx.MatchMisAtFilterMi[b.ID]

		compareTimes := func(aT, bT *time.Time) int {
			if aT != nil && bT != nil {
				return aT.Compare(*bT)
			}
			if aT == nil && bT != nil {
				return 1
			}
			if aT != nil && bT == nil {
				return -1
			}
			return aMi.CreateTime.Compare(bMi.CreateTime)
		}

		result := 0
		switch string(sortType) {
		case string(find.CreateTime):
			result = compareTimes(&aMi.CreateTime, &bMi.CreateTime)
		case string(find.EstimateStartTime):
			result = compareTimes(aMi.EstimateStartTime, bMi.EstimateStartTime)
		case string(find.EstimateEndTime):
			result = compareTimes(aMi.EstimateEndTime, bMi.EstimateEndTime)
		case string(find.LimitTime):
			result = compareTimes(aMi.LimitTime, bMi.LimitTime)
		}
		if result != 0 {
			return result
		}
		// 同着はIDで決定化する。slices.SortFuncは安定ソートではないため、
		// タイブレークが無いと実行毎に並び順と直後のID重複除去の生き残りが変わる
		if a.ID < b.ID {
			return -1
		} else if a.ID > b.ID {
			return 1
		}
		return 0
	})

	// IDが重複するKyouを除去する（ソート済みのため先頭がソート条件に最もマッチする）
	seen := map[string]struct{}{}
	deduped := make([]reps.Kyou, 0, len(findCtx.ResultKyous))
	for _, kyou := range findCtx.ResultKyous {
		if _, exist := seen[kyou.ID]; !exist {
			seen[kyou.ID] = struct{}{}
			deduped = append(deduped, kyou)
		}
	}
	findCtx.ResultKyous = deduped

	return nil, nil
}

// kyouSortKey は sortResultKyous の並べ替え用キー。
// index は「並べ替え後のその位置に来るべき、元の位置」を持ちます。
type kyouSortKey struct {
	relatedTimeUnix int64
	id              string
	index           int32
}

// sortResultKyousByKey は kyous を RelatedTime(秒)降順・同着ID昇順に並べ替えます。
// 比較と並べ替えはキー配列で行い、本体は巡回置換でその場で入れ替えます。
// 結果は本体を直接 slices.SortFunc したときと同一です。
func sortResultKyousByKey(kyous []reps.Kyou) {
	if len(kyous) < 2 {
		return
	}
	keys := make([]kyouSortKey, len(kyous))
	for i := range kyous {
		keys[i] = kyouSortKey{
			relatedTimeUnix: kyous[i].RelatedTime.Unix(),
			id:              kyous[i].ID,
			index:           int32(i),
		}
	}
	slices.SortFunc(keys, func(a, b kyouSortKey) int {
		if a.relatedTimeUnix != b.relatedTimeUnix {
			if a.relatedTimeUnix > b.relatedTimeUnix {
				return -1
			}
			return 1
		}
		return strings.Compare(a.id, b.id)
	})

	// 本体は巡回置換で動かす。keys[i].index は「位置 i に来るべき元の位置」。
	permuteKyous(kyous, func(i int32) *int32 { return &keys[i].index })
}

// dedupAdjacentResultKyous は並べ替え済み(RelatedTime秒降順・同着ID昇順)の結果から、
// (ID, DataType, RelatedTimeナノ秒) が完全一致する重複行をまとめる。
//
// 同一IDから複数entryが正当に出るケースがあるため、**IDだけでの重複排除は不可**:
// TimeIs は同じIDから timeis_start / timeis_end の2行が出る(DataTypeが違う)。
// そのため複合キーで、かつソート順により同一(秒,ID)のランは連続することを利用して
// ラン内だけを線形に見る(ラン長は実データで高々数件)。in-placeで詰めるので追加確保ゼロ。
//
// 上流の kyouEntryKey(sortAndTrimKyousMap) は (UpdateTime, DataType, RelatedTime) で
// IDバケツ内の重複をまとめるが、経路の合流(本文ヒットの2本目検索など)でIDバケツを
// またいだ完全重複が残ることがあり、ここが最終防衛線になる（指摘 C2 の一部）。
func dedupAdjacentResultKyous(kyous []reps.Kyou) []reps.Kyou {
	if len(kyous) < 2 {
		return kyous
	}
	out := kyous[:1]
	for i := 1; i < len(kyous); i++ {
		kyou := kyous[i]
		isDup := false
		// 同一(秒,ID)のランの中だけ遡って比べる
		for j := len(out) - 1; j >= 0; j-- {
			prev := out[j]
			if prev.RelatedTime.Unix() != kyou.RelatedTime.Unix() || prev.ID != kyou.ID {
				break
			}
			if prev.DataType == kyou.DataType && prev.RelatedTime.Equal(kyou.RelatedTime) {
				isDup = true
				break
			}
		}
		if !isDup {
			out = append(out, kyou)
		}
	}
	return out
}

func (f *FindFilter) findTexts(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	return f.findTextsGeneric(ctx, findCtx,
		findCtx.ParsedFindQuery.Words, findCtx.ParsedFindQuery.NotWords, findCtx.ParsedFindQuery.WordsAnd, false,
		findCtx.MatchTexts)
}

// findNotWordTexts は除外語を**含む**付随テキストを集める（除外語を肯定語として検索する）。
// findKyous がその TargetID を結果から除外する。ID が除外語で始まるテキストまで当たらないよう、ID は見ない。
func (f *FindFilter) findNotWordTexts(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	return f.findTextsGeneric(ctx, findCtx,
		findCtx.ParsedFindQuery.NotWords, nil, false, true,
		findCtx.NotWordMatchTexts)
}

// findTextsGeneric は付随テキスト(Text rep)を語で検索して targetMap に最新版だけ集める。
// skipIDMatch は肯定語で ID を見ない指示（find.FindQuery.WordsSkipIDMatch）。
func (f *FindFilter) findTextsGeneric(
	ctx context.Context, findCtx *FindKyouContext,
	words, notWords []string, wordsAnd bool, skipIDMatch bool,
	targetMap map[string]reps.Text,
) ([]*message.GkillError, error) {
	// words, notWordsをパースする
	w := []string{}
	nw := []string{}
	if words != nil {
		w = words
	}
	if notWords != nil {
		nw = notWords
	}

	findTextsQuery := &find.FindQuery{
		Words:            w,
		NotWords:         nw,
		WordsAnd:         wordsAnd,
		WordsSkipIDMatch: skipIDMatch,
		// 編集前の本文でヒットしないよう、IDごとの最新版のみを対象にする
		OnlyLatestData: true,
	}

	repos := make([]reps.TextRepository, 0, len(findCtx.Repositories.TextReps))
	for _, rep := range findCtx.Repositories.TextReps {
		repos = append(repos, rep)
	}

	allTexts, err := collectFromRepos(repos, func(textRep reps.TextRepository) ([]reps.Text, error) {
		return textRep.FindTexts(ctx, findTextsQuery)
	})
	if err != nil {
		return nil, fmt.Errorf("error at find texts: %w", err)
	}

	// Text集約
	for _, text := range allTexts {
		if !findCtx.isLatestData(text.ID, text.UpdateTime) {
			continue
		}
		upsertIfNewer(targetMap, text.ID, text, func(t reps.Text) time.Time { return t.UpdateTime })
	}

	return nil, nil
}

func (f *FindFilter) filterImageKyous(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	if !(findCtx.ParsedFindQuery.IsImageOnly) {
		return nil, nil
	}

	filterdImageKyous := map[string][]reps.Kyou{}
	for id, kyous := range findCtx.MatchKyousCurrent {
		if len(kyous) == 0 {
			continue
		}
		if kyous[0].IsImage || kyous[0].IsVideo {
			filterdImageKyous[id] = kyous
		}
	}
	findCtx.MatchKyousCurrent = filterdImageKyous
	return nil, nil
}

func (f *FindFilter) findTimeIsTexts(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	return f.findTextsGeneric(ctx, findCtx,
		findCtx.ParsedFindQuery.TimeIsWords, findCtx.ParsedFindQuery.TimeIsNotWords, findCtx.ParsedFindQuery.TimeIsWordsAnd, false,
		findCtx.MatchTimeIsTexts)
}
func (f *FindFilter) replaceLatestKyouInfos(ctx context.Context, findCtx *FindKyouContext) ([]*message.GkillError, error) {
	// 入力の map をその場で書き換える（理由は sortAndTrimKyousMap の冒頭）。除外するキーは delete する。
	latestKyousMap := findCtx.MatchKyousCurrent

	// 最新版アドレスは結果1件ごとに引く。GetLatestDataRepositoryAddressを直接呼ぶと
	// 1件ごとに遅延初期化のプロセス共有mutexと読み取りロックを取り直すので、
	// 数十万件では最内ループの頻度で全リクエストが互いを待つことになる。ロックは1回だけ取る。
	// このループの中からアドレス表を触る他のメソッドを呼んではいけない(再帰RLock)。
	latestDataAddressReader, releaseLatestDataAddressRead := findCtx.Repositories.BeginLatestDataRepositoryAddressRead()
	defer releaseLatestDataAddressRead()

	// キャッシュ設定(DisableLatestDataRepositoryCache)によらず同じ規則で判定する。
	// 以前は2ブランチに分かれており、Playing判定の粒度(Equal=ナノ秒 vs Unix=秒)、
	// アドレス未登録時の扱い(そのまま残す vs 全除外)、保持件数(1件 vs 同UpdateTime全件)が
	// 食い違っていて、キャッシュ設定で検索結果が変わっていた。
	for id, currentKyou := range findCtx.MatchKyousCurrent {
		if len(currentKyou) == 0 {
			delete(latestKyousMap, id)
			continue
		}

		// マッチした中の最新UpdateTime
		var newestUpdateTime time.Time
		for _, kyou := range currentKyou {
			if kyou.UpdateTime.After(newestUpdateTime) {
				newestUpdateTime = kyou.UpdateTime
			}
		}

		// マッチした中の最新がグローバル最新(LatestDataRepositoryAddress)でなければ、
		// 最新バージョンは別rep(非表示/未同期rep)にあり検索には古いバージョンしか載っていない。
		// 検索条件に合う最新版が存在しないのでレコードごと除外する。
		// アドレス表に載らないrep種(plugin/gpsなど)は hasLatestData=false のままそのまま残す
		// (以前はキャッシュ無効時に無条件で除外され、プラグイン由来のKyouが全滅していた)。
		// 判定粒度はアドレス表の格納精度(Unix秒)に合わせる。
		latestData, hasLatestData := latestDataAddressReader.Get(id)
		if hasLatestData {
			if findCtx.ParsedFindQuery.PlayingTime != nil {
				if newestUpdateTime.Unix() != latestData.DataUpdateTime.Unix() {
					delete(latestKyousMap, id)
					continue
				}
			} else if newestUpdateTime.Unix() < latestData.DataUpdateTime.Unix() {
				delete(latestKyousMap, id)
				continue
			}
		}

		// 最新バージョン(newestUpdateTime)のentryのみ残す。TimeIsのstart/end・ForMi時のMiのdata_typeごとの行は
		// 同一UpdateTimeなので全部残り、他repの古いバージョンentryだけが除外される。
		isMiData := strings.HasPrefix(currentKyou[0].DataType, "mi") && findCtx.ParsedFindQuery.ForMi
		isTimeIsData := strings.HasPrefix(currentKyou[0].DataType, "timeis")
		if isTimeIsData || isMiData {
			// 全部が最新バージョン(古いバージョンentryが1件も無い)なら、選び直す必要が無いのでそのまま使う。
			// 実データではこちらが普通で、作り直すとID 1件につき1確保になる。
			allLatest := true
			for _, kyou := range currentKyou {
				if !kyou.UpdateTime.Equal(newestUpdateTime) {
					allLatest = false
					break
				}
			}
			if allLatest {
				latestKyousMap[id] = currentKyou
				continue
			}
			latestVersionKyous := make([]reps.Kyou, 0, len(currentKyou))
			for _, kyou := range currentKyou {
				if kyou.UpdateTime.Equal(newestUpdateTime) {
					latestVersionKyous = append(latestVersionKyous, kyou)
				}
			}
			latestKyousMap[id] = latestVersionKyous
		} else if len(currentKyou) == 1 {
			// 候補が1件なら newestKyouEntry の戻り値はその1件そのものなので、
			// 1要素スライスを作り直さずに入力をそのまま使う。
			// 実データではIDの大半がここを通る。
			latestKyousMap[id] = currentKyou
		} else {
			// 1件が1行でしか出ない型は、最新バージョンの代表1件に、毎回同じ結果になるように絞る
			latestKyousMap[id] = []reps.Kyou{newestKyouEntry(currentKyou)}
		}
	}

	// miの場合は最新以外消す
	if findCtx.ParsedFindQuery.ForMi {
		for id, kyous := range latestKyousMap {
			// 0件は触らない。1件なら選び直す余地が無いのでスライスを作り直さない。
			if len(kyous) <= 1 {
				continue
			}
			latestKyousMap[id] = []reps.Kyou{newestKyouEntry(kyous)}
		}
	}

	findCtx.MatchKyousCurrent = latestKyousMap
	return nil, nil
}
