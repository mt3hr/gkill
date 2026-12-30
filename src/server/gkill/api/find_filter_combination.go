package api

// 条件の組み合わせ（FindQuery.And / Or / Not）の検索。
//
// 条件を1つずつ、組み合わせの無い検索（findOneCondition）で調べて、記録の行の集まりどうしを合わせる。
// 同時に調べない: 1つの検索が中で並列に動くので、重ねると互いに空きを待って止まる（ADR-0206）。
//
// 行の合わせ方・途中で狭める範囲・却下案: documents/adr/0134-combine-find-queries-with-and-or.md

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// maxIDsToNarrowOwnCondition は、見つかった記録の ID に絞って調べ直すときの ID の数の上限。
// 多いと、ID を分けて何度も検索することになり、絞らないほうが速い。
const maxIDsToNarrowOwnCondition = 1000

// combinationResult は、1つの条件（組み合わせでもよい）に合った記録。
type combinationResult struct {
	// rows は記録の ID → 行。行が空の ID は入れない
	rows map[string][]reps.Kyou
	// conditions は、使った意味検索の条件ごとの結果。Matches は rows にある記録だけ
	conditions []semantic_search.Condition
}

// combinationSearch は、組み合わせた条件の検索1回分の状態。
type combinationSearch struct {
	findFilter      *FindFilter
	userID          string
	device          string
	gkillDAOManager *dao.GkillDAOManager
	resultFilter    ResultFilter
	timer           *SearchPhaseTimer

	// needsUpdateCache は、最初に調べる条件でキャッシュを更新するか。全部の rep が更新されるので1回でよい
	needsUpdateCache bool
	repositories     *reps.GkillRepositories
	// mis / miReKyouIDs は、タスクの並べ替えに使う（FindKyouContext.MatchMisAtFilterMi / MiReKyouIDs を合わせたもの）
	mis               map[string]reps.Mi
	miReKyouIDs       map[string]struct{}
	parallelGkillErrs []*message.GkillError
	conditionCount    int
}

// findCombinedKyous は、And / Or のある findQuery に合う記録を、並べ替えて返す。findQuery は正規化と検査を済ませたもの。
func (f *FindFilter) findCombinedKyous(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, findQuery *find.FindQuery, filter ResultFilter) ([]reps.Kyou, []*message.GkillError, error) {
	ctx = reps.WithTargetResolutionMemo(ctx)
	ctx, repStat := reps.WithFindKyousStat(ctx)
	search := &combinationSearch{
		findFilter:       f,
		userID:           userID,
		device:           device,
		gkillDAOManager:  gkillDAOManager,
		resultFilter:     filter,
		timer:            NewSearchPhaseTimer(),
		needsUpdateCache: findQuery.UpdateCache,
		mis:              map[string]reps.Mi{},
		miReKyouIDs:      map[string]struct{}{},
	}
	found, gkillErrs, err := search.search(ctx, findQuery, "")
	if err != nil {
		return nil, gkillErrs, err
	}

	var semanticResult *semantic_search.Result
	if findQuery.HasSemanticFilterInAny() {
		semanticResult = semantic_search.Combine(found.conditions)
		if semanticResult == nil {
			// ほかの条件で0件になり、意味検索まで進まなかった
			semanticResult = &semantic_search.Result{Status: semantic_search.StatusNoCandidates, Matches: map[string]semantic_search.Match{}}
		}
		semantic_search.Report(ctx, semanticResult)
		// 近さで見つかった記録は、組み合わせの無い意味検索と同じく1行にする。
		// 途中で1行にすると、残した行（打刻の開始）が And のほかの条件に合わず、終了の行だけが合う記録が消える
		for id := range semanticResult.Matches {
			if rows := found.rows[id]; len(rows) > 1 {
				found.rows[id] = []reps.Kyou{slices.MinFunc(rows, compareSemanticRows)}
			}
		}
	}

	findKyouContext := &FindKyouContext{
		ParsedFindQuery:    findQuery,
		MatchKyousCurrent:  found.rows,
		MatchMisAtFilterMi: search.mis,
		MiReKyouIDs:        search.miReKyouIDs,
		phaseTimer:         search.timer,
	}
	if gkillErrs, err := f.finishResultKyous(ctx, findKyouContext, semanticResult); err != nil {
		return nil, gkillErrs, err
	}
	search.timer.Log(ctx, "find_kyous combination done",
		"conditions", search.conditionCount,
		"has_semantic", semanticResult != nil,
		"results", len(findKyouContext.ResultKyous),
		"slow_reps", repStat.SlowRepsSummary())
	return findKyouContext.ResultKyous, search.parallelGkillErrs, nil
}

// search は query に合う記録を返す。path は条件の場所（find.FindQuery.Walk と同じ形）。
func (s *combinationSearch) search(ctx context.Context, query *find.FindQuery, path string) (*combinationResult, []*message.GkillError, error) {
	if !query.HasCombination() {
		return s.searchOne(ctx, query, path)
	}

	// 全部の条件に共通する期間だけを調べる
	node := *query
	node.CalendarStartTime, node.CalendarEndTime = query.OverallCalendarRange()
	if node.CalendarStartTime != nil && node.CalendarEndTime != nil && node.CalendarStartTime.After(*node.CalendarEndTime) {
		return &combinationResult{rows: map[string][]reps.Kyou{}}, nil, nil
	}

	var current *combinationResult
	// narrow は、next にも合うものだけを残す
	narrow := func(next *combinationResult) {
		if current == nil {
			current = next
			return
		}
		current = intersectResults(current, next)
	}
	isEmpty := func() bool { return current != nil && len(current.rows) == 0 }

	hasPositive := query.HasOwnPositiveFilter()
	if hasPositive {
		own, gkillErrs, err := s.searchOne(ctx, node.OwnCondition(), path)
		if err != nil {
			return nil, gkillErrs, err
		}
		narrow(own)
	}
	for i := range node.And {
		if isEmpty() {
			break
		}
		if node.And[i].Not {
			continue
		}
		next, gkillErrs, err := s.search(ctx, node.ConditionInside(&node.And[i]), find.CombinationPath(path, "and", i))
		if err != nil {
			return nil, gkillErrs, err
		}
		narrow(next)
	}
	if !isEmpty() && len(node.Or) != 0 {
		matches := make([]*combinationResult, 0, len(node.Or))
		for i := range node.Or {
			childPath := find.CombinationPath(path, "or", i)
			next, gkillErrs, err := (*combinationResult)(nil), []*message.GkillError(nil), error(nil)
			if node.Or[i].Not {
				next, gkillErrs, err = s.exclude(ctx, &node, &node.Or[i], childPath, nil)
			} else {
				next, gkillErrs, err = s.search(ctx, node.ConditionInside(&node.Or[i]), childPath)
			}
			if err != nil {
				return nil, gkillErrs, err
			}
			matches = append(matches, next)
		}
		narrow(uniteResults(matches))
	}
	// Not を付けた条件は、ほかの条件で残った記録から除くだけなので、最後に調べる
	for i := range node.And {
		if isEmpty() {
			break
		}
		if !node.And[i].Not {
			continue
		}
		next, gkillErrs, err := s.exclude(ctx, &node, &node.And[i], find.CombinationPath(path, "and", i), current)
		if err != nil {
			return nil, gkillErrs, err
		}
		current = next
	}
	// 非表示のタグは除くだけの条件で、単独で調べるとほとんど全部の記録を読む。見つかった記録だけを調べる
	if !hasPositive && query.HasOwnFilter() && !isEmpty() {
		own := node.OwnCondition()
		current.narrowIDs(own)
		next, gkillErrs, err := s.searchOne(ctx, own, path)
		if err != nil {
			return nil, gkillErrs, err
		}
		narrow(next)
	}

	if query.HasSemanticFilter() {
		if err := s.applySemantic(ctx, query, path, current); err != nil {
			return nil, nil, err
		}
	}
	return current, nil, nil
}

// exclude は、from から、Not を付けた条件 child に合う記録を除いて返す。from が nil なら、外側 node の期間と IDs の中の
// 全部の記録から除く（ほかに絞る条件が無いので、全部を読むしかない）。
func (s *combinationSearch) exclude(ctx context.Context, node *find.FindQuery, child *find.FindQuery, path string, from *combinationResult) (*combinationResult, []*message.GkillError, error) {
	hideTags := child.HideTagsInAny()
	isHidden := false
	if from == nil {
		all, gkillErrs, err := s.searchOne(ctx, node.ConditionInside(&find.FindQuery{HideTags: hideTags}), path)
		if err != nil {
			return nil, gkillErrs, err
		}
		from, isHidden = all, true
	}
	if len(from.rows) == 0 {
		return from, nil, nil
	}

	positive := node.ConditionInside(child.PositiveCondition())
	if !child.HasSemanticFilterInAny() {
		// 件数を指定した意味検索の結果は、一緒に検索した範囲で変わるので、ID で狭めない
		from.narrowIDs(positive)
	}
	excluded, gkillErrs, err := s.search(ctx, positive, path)
	if err != nil {
		return nil, gkillErrs, err
	}
	rest := subtractResult(from, excluded)

	if len(hideTags) != 0 && !isHidden && len(rest.rows) != 0 {
		visibleQuery := node.ConditionInside(&find.FindQuery{HideTags: hideTags})
		rest.narrowIDs(visibleQuery)
		visible, gkillErrs, err := s.searchOne(ctx, visibleQuery, path)
		if err != nil {
			return nil, gkillErrs, err
		}
		rest = intersectResults(rest, visible)
	}
	return rest, nil, nil
}

// narrowIDs は、見つかった記録が少なければ、query で調べる記録をそれだけに狭める。
func (r *combinationResult) narrowIDs(query *find.FindQuery) {
	if len(r.rows) <= maxIDsToNarrowOwnCondition {
		query.IDs = find.IntersectIDs(query.IDs, slices.Collect(maps.Keys(r.rows)))
	}
}

// searchOne は、組み合わせの無い条件 query に合う記録を返す。
func (s *combinationSearch) searchOne(ctx context.Context, query *find.FindQuery, path string) (*combinationResult, []*message.GkillError, error) {
	condition := *query
	condition.UpdateCache = s.needsUpdateCache
	s.needsUpdateCache = false
	s.conditionCount++

	findKyouContext, gkillErrs, err := s.findFilter.findOneCondition(ctx, s.userID, s.device, s.gkillDAOManager, &condition)
	if err != nil {
		return nil, gkillErrs, err
	}
	s.repositories = findKyouContext.Repositories
	s.parallelGkillErrs = append(s.parallelGkillErrs, findKyouContext.parallelGkillErrs...)
	maps.Copy(s.mis, findKyouContext.MatchMisAtFilterMi)
	maps.Copy(s.miReKyouIDs, findKyouContext.MiReKyouIDs)

	found := &combinationResult{rows: findKyouContext.MatchKyousCurrent}
	maps.DeleteFunc(found.rows, func(_ string, rows []reps.Kyou) bool { return len(rows) == 0 })
	if condition.IDs != nil {
		// 付随テキストに語が当たった記録は、IDs の外のものも見つかる（findKyous の matchTextFindByIDQuery）ので、ここで除く
		allowed := make(map[string]struct{}, len(condition.IDs))
		for _, id := range condition.IDs {
			allowed[id] = struct{}{}
		}
		maps.DeleteFunc(found.rows, func(id string, _ []reps.Kyou) bool {
			_, isAllowed := allowed[id]
			return !isAllowed
		})
	}
	if condition.HasSemanticFilter() {
		if err := s.applySemantic(ctx, &condition, path, found); err != nil {
			return nil, nil, err
		}
	}
	s.timer.Mark("query." + path)
	return found, nil, nil
}

// applySemantic は、found から、query の意味検索の条件に近い記録だけを残す。1つの記録の行は全部残す。
func (s *combinationSearch) applySemantic(ctx context.Context, query *find.FindQuery, path string, found *combinationResult) error {
	if s.resultFilter != nil {
		kyous := []reps.Kyou{}
		for _, rows := range found.rows {
			kyous = append(kyous, rows...)
		}
		kyous, err := s.resultFilter(ctx, kyous)
		if err != nil {
			return err
		}
		found.rows = make(map[string][]reps.Kyou, len(kyous))
		for _, kyou := range kyous {
			found.rows[kyou.ID] = append(found.rows[kyou.ID], kyou)
		}
	}
	result, err := SearchBySemantic(ctx, s.userID, s.device, s.gkillDAOManager, s.repositories, query, func(yield func(*reps.Kyou) bool) {
		for _, rows := range found.rows {
			for i := range rows {
				if !yield(&rows[i]) {
					return
				}
			}
		}
	}, true)
	if err != nil {
		return err
	}
	maps.DeleteFunc(found.rows, func(id string, _ []reps.Kyou) bool {
		_, isMatch := result.Matches[id]
		return !isMatch
	})
	found.conditions = append(found.restrictedConditions(), semantic_search.NewCondition(path, result))
	return nil
}

// restrictedConditions は、条件ごとの意味検索の結果を、rows にある記録だけにして返す。
func (r *combinationResult) restrictedConditions() []semantic_search.Condition {
	restricted := make([]semantic_search.Condition, 0, len(r.conditions)+1)
	for _, condition := range r.conditions {
		restricted = append(restricted, condition.Restrict(func(id string) bool {
			_, exist := r.rows[id]
			return exist
		}))
	}
	return restricted
}

// combinedRowKey は、打刻の行を見分けるキー（開始と終了は別の行）。
type combinedRowKey struct {
	dataType        string
	relatedTimeNano int64
}

func combinedRowKeyOf(kyou *reps.Kyou) combinedRowKey {
	return combinedRowKey{dataType: kyou.DataType, relatedTimeNano: kyou.RelatedTime.UnixNano()}
}

// isMatchedByRow は、1つの記録のどの行が条件に合ったかまで比べる種類か。打刻だけが、1件で何行も一覧に出る。
// ほかの種類は1件が1行で、タスクは条件によって代表の行（作成・期限など）が違うことがあるので、記録の ID だけで比べる。
func isMatchedByRow(rows []reps.Kyou) bool {
	return strings.HasPrefix(rows[0].DataType, "timeis")
}

// uniteRows は、同じ記録の行を合わせる。打刻でなければ、代表の1行にする。
func uniteRows(a []reps.Kyou, b []reps.Kyou) []reps.Kyou {
	if !isMatchedByRow(a) {
		return []reps.Kyou{newestKyouEntry(slices.Concat(a, b))}
	}
	united := slices.Clone(a)
	for i := range b {
		key := combinedRowKeyOf(&b[i])
		if !slices.ContainsFunc(a, func(row reps.Kyou) bool { return combinedRowKeyOf(&row) == key }) {
			united = append(united, b[i])
		}
	}
	return united
}

// uniteResults は、どれかの条件に合った記録を返す（or）。
func uniteResults(results []*combinationResult) *combinationResult {
	united := &combinationResult{rows: map[string][]reps.Kyou{}}
	for _, result := range results {
		for id, rows := range result.rows {
			if current, exist := united.rows[id]; exist {
				rows = uniteRows(current, rows)
			}
			united.rows[id] = rows
		}
		united.conditions = append(united.conditions, result.conditions...)
	}
	return united
}

// intersectResults は、両方の条件に合った記録を返す（and）。
func intersectResults(a *combinationResult, b *combinationResult) *combinationResult {
	both := &combinationResult{rows: map[string][]reps.Kyou{}, conditions: slices.Concat(a.conditions, b.conditions)}
	for id, aRows := range a.rows {
		bRows, exist := b.rows[id]
		if !exist {
			continue
		}
		if !isMatchedByRow(aRows) {
			both.rows[id] = uniteRows(aRows, bRows)
			continue
		}
		rows := slices.DeleteFunc(slices.Clone(aRows), func(row reps.Kyou) bool {
			key := combinedRowKeyOf(&row)
			return !slices.ContainsFunc(bRows, func(other reps.Kyou) bool { return combinedRowKeyOf(&other) == key })
		})
		if len(rows) != 0 {
			both.rows[id] = rows
		}
	}
	both.conditions = both.restrictedConditions()
	return both
}

// subtractResult は、from から excluded に合った記録を除いて返す（not）。打刻は、合った行だけを除く。
// 意味検索の結果は、探せたかどうかを伝えるために残すが、近さは付けない（近くない記録が残っているため）。
func subtractResult(from *combinationResult, excluded *combinationResult) *combinationResult {
	rest := &combinationResult{rows: map[string][]reps.Kyou{}, conditions: from.conditions}
	for id, rows := range from.rows {
		if excludedRows, exist := excluded.rows[id]; exist {
			if !isMatchedByRow(rows) {
				continue
			}
			rows = slices.DeleteFunc(slices.Clone(rows), func(row reps.Kyou) bool {
				key := combinedRowKeyOf(&row)
				return slices.ContainsFunc(excludedRows, func(other reps.Kyou) bool { return combinedRowKeyOf(&other) == key })
			})
			if len(rows) == 0 {
				continue
			}
		}
		rest.rows[id] = rows
	}
	rest.conditions = rest.restrictedConditions()
	for _, condition := range excluded.conditions {
		rest.conditions = append(rest.conditions, condition.Negate())
	}
	return rest
}
