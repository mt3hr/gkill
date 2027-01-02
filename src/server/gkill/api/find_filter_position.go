package api

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

// 検索条件で、位置情報の点を絞る。地図の「経路」「訪問」と、共有ページ・HTML 出力で渡す位置情報が使う。
//
// 点には記録の中身が無いので、時刻と座標で決まる条件（期間・時間帯と曜日・打刻・場所）だけを見る。
// タグや語のように点からは決められない条件を「合わない」と数えると、Not を付けた条件が点を全部消すので、
// 判定は「合う」「合わない」「決められない」の3通りにして、「合わない」点だけを除く。
//
// 条件の見る順と、中の条件へ期間を渡すしかたは、検索（find_filter_combination.go の search）と同じにする。
// 仕様と却下案: documents/adr/0436-narrow-map-positions-by-find-query.md

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// positionGapToSplit は、続けて条件に合っていたとみなす、点と点の間の長さの上限。
// 間に記録された点が無いと、そこで条件から外れたかどうかが分からないので、長く空いたら別の範囲にする。
const positionGapToSplit = 30 * time.Minute

// positionMatch は、1つの点が条件に合うか。かつ＝小さいほう、または＝大きいほう、Not＝符号の反転で計算できる値にしてある。
type positionMatch int8

const (
	positionNotMatched   positionMatch = -1
	positionUndetermined positionMatch = 0
	positionMatched      positionMatch = 1
)

type positionMatcher func(gpsLog *reps.GPSLog) positionMatch

// PositionFilter は、検索条件に合う位置情報の点を選ぶ。
type PositionFilter struct {
	match positionMatcher
	// splitsByGap は、点が長く空いた所で範囲を分けるか。点ごとに合うかが変わる条件（時間帯・打刻・場所）があるときだけ
	splitsByGap bool
}

// NewPositionFilter は、findQuery で位置情報の点を選ぶ PositionFilter を作る。
//
// ignoresCalendar が true なら、条件の期間を見ない（期間の外の日を地図で選んだとき。期間まで見ると必ず0点になる）。
// 読む日や月に合わせて findQuery の期間を書き換えないこと。組み合わせた条件は1つずつ別の期間を持てるので、
// 書き換えると、ほかの期間の条件まで、その日に合うことになる。
//
// 作れなければエラーを返す。絞らずに続けると、条件の外の位置が共有の相手に渡る。
func (f *FindFilter) NewPositionFilter(ctx context.Context, repositories *reps.GkillRepositories, findQuery *find.FindQuery, ignoresCalendar bool) (*PositionFilter, error) {
	findQuery = findQuery.WithNormalizedWords()
	if err := findQuery.ValidateResultOptions(); err != nil {
		return nil, fmt.Errorf("error at validate find query: %w", err)
	}
	builder := &positionFilterBuilder{
		findFilter:      f,
		repositories:    repositories,
		ignoresCalendar: ignoresCalendar,
		refreshLatestAddresses: sync.OnceValue(func() error {
			return repositories.RefreshLatestDataRepositoryAddresses(ctx)
		}),
		readAllTags: sync.OnceValues(func() ([]reps.TagRef, error) {
			return findAllLatestTagRefs(ctx, repositories.TagReps)
		}),
		readAllTagNames: sync.OnceValues(func() ([]string, error) {
			return readSelectableTagNames(ctx, repositories, findQuery)
		}),
		readAllRepNames: sync.OnceValues(func() ([]string, error) {
			return repositories.GetAllRepNames(ctx)
		}),
	}
	inside := findQuery
	if ignoresCalendar {
		inside = withoutCalendar(findQuery)
	}
	match, err := builder.build(ctx, findQuery, inside, nil, false)
	if err != nil {
		return nil, fmt.Errorf("error at build position filter: %w", err)
	}
	return &PositionFilter{match: match, splitsByGap: builder.hasPointCondition}, nil
}

// Apply は、新しい順に並んだ点から、条件に合わない点を除いて返す。受け取ったスライスは書き換えない。
// 2つ目の戻り値は、続けて条件に合った時刻の範囲（古い順）。地図の線をつなぐのは、1つの範囲の中だけにする。
func (p *PositionFilter) Apply(gpsLogs []reps.GPSLog) ([]reps.GPSLog, []reps.GPSLogRange) {
	kept := make([]reps.GPSLog, 0, len(gpsLogs))
	ranges := []reps.GPSLogRange{}
	isSplit := true
	for i := range gpsLogs {
		if p.match(&gpsLogs[i]) == positionNotMatched {
			isSplit = true
			continue
		}
		at := gpsLogs[i].RelatedTime
		if !isSplit && p.splitsByGap && ranges[len(ranges)-1].StartTime.Sub(at) >= positionGapToSplit {
			isSplit = true
		}
		if isSplit {
			ranges = append(ranges, reps.GPSLogRange{StartTime: at, EndTime: at})
			isSplit = false
		} else {
			ranges[len(ranges)-1].StartTime = at
		}
		kept = append(kept, gpsLogs[i])
	}
	slices.Reverse(ranges)
	return kept, ranges
}

// withoutCalendar は、組み合わせた条件も含めて、期間の指定を外したコピーを返す。
func withoutCalendar(query *find.FindQuery) *find.FindQuery {
	copied := *query
	copied.CalendarStartTime, copied.CalendarEndTime = nil, nil
	copied.And, copied.Or = slices.Clone(query.And), slices.Clone(query.Or)
	for _, children := range [][]find.FindQuery{copied.And, copied.Or} {
		for i := range children {
			children[i] = *withoutCalendar(&children[i])
		}
	}
	return &copied
}

// positionFilterBuilder は、PositionFilter を1つ作る間の状態。
type positionFilterBuilder struct {
	findFilter      *FindFilter
	repositories    *reps.GkillRepositories
	ignoresCalendar bool

	// どれも、要る条件があるときに1回だけ呼ぶ
	refreshLatestAddresses func() error
	readAllTags            func() ([]reps.TagRef, error)
	readAllTagNames        func() ([]string, error)
	readAllRepNames        func() ([]string, error)

	hasPointCondition bool
}

// build は、1つの条件（組み合わせでもよい）の判定を作る。
//
//   - written は書かれたままの条件。点からは決められない条件かどうかは、こちらで見る
//   - inside は、外側の期間を渡した条件（FindQuery.ConditionInside）。時刻の判定と打刻の検索は、こちらを使う
//   - outer は、Not の外にあって、残る記録が必ず合っている条件（外側から順に）
func (b *positionFilterBuilder) build(ctx context.Context, written *find.FindQuery, inside *find.FindQuery, outer []*find.FindQuery, isNegated bool) (positionMatcher, error) {
	node := *inside
	if inside.HasCombination() {
		node.CalendarStartTime, node.CalendarEndTime = inside.OverallCalendarRange()
	}
	if !isNegated {
		outer = append(slices.Clone(outer), written)
	}

	own, err := b.buildOwn(ctx, written, node.OwnCondition(), outer, isNegated)
	if err != nil {
		return nil, err
	}
	buildChildren := func(writtenChildren []find.FindQuery, children []find.FindQuery) ([]positionMatcher, error) {
		matchers := make([]positionMatcher, 0, len(children))
		for i := range children {
			matcher, err := b.buildChild(ctx, &writtenChildren[i], &node, &children[i], outer, isNegated)
			if err != nil {
				return nil, err
			}
			matchers = append(matchers, matcher)
		}
		return matchers, nil
	}
	ands, err := buildChildren(written.And, node.And)
	if err != nil {
		return nil, err
	}
	ors, err := buildChildren(written.Or, node.Or)
	if err != nil {
		return nil, err
	}

	return func(gpsLog *reps.GPSLog) positionMatch {
		result := own(gpsLog)
		for _, match := range ands {
			if result == positionNotMatched {
				return result
			}
			result = min(result, match(gpsLog))
		}
		if len(ors) == 0 || result == positionNotMatched {
			return result
		}
		best := positionNotMatched
		for _, match := range ors {
			best = max(best, match(gpsLog))
		}
		return min(result, best)
	}, nil
}

// buildChild は、node の And / Or に並べた条件 child の判定を作る。Not の付いた条件は、裏返す前の判定を作ってから裏返す。
func (b *positionFilterBuilder) buildChild(ctx context.Context, written *find.FindQuery, node *find.FindQuery, child *find.FindQuery, outer []*find.FindQuery, isNegated bool) (positionMatcher, error) {
	if !child.Not {
		return b.build(ctx, written, node.ConditionInside(child), outer, isNegated)
	}
	match, err := b.build(ctx, written.PositiveCondition(), node.ConditionInside(child.PositiveCondition()), outer, true)
	if err != nil {
		return nil, err
	}
	return func(gpsLog *reps.GPSLog) positionMatch { return -match(gpsLog) }, nil
}

// buildOwn は、and / or を除いた、自分の欄だけの判定を作る。
func (b *positionFilterBuilder) buildOwn(ctx context.Context, written *find.FindQuery, inside *find.FindQuery, outer []*find.FindQuery, isNegated bool) (positionMatcher, error) {
	matched := positionMatched
	// 「決められない」は、Not で裏返さない限り「合う」と同じに扱われるので、調べるのは Not の中だけでよい
	if isNegated {
		isDetermined, err := b.isDeterminedByPosition(written, outer)
		if err != nil {
			return nil, err
		}
		if !isDetermined {
			matched = positionUndetermined
		}
	}

	passesTime := newTimeFilter(inside)
	if inside.PeriodOfTimeStartTimeSecond != nil || inside.PeriodOfTimeEndTimeSecond != nil ||
		inside.PeriodOfTimeWeekOfDays != nil && len(inside.PeriodOfTimeWeekOfDays) != 7 {
		b.hasPointCondition = true
	}

	passesTimeIs := func(time.Time) bool { return true }
	if inside.HasTimeIsFilter() {
		intervals, err := b.findTimeIsIntervals(ctx, inside)
		if err != nil {
			return nil, err
		}
		passesTimeIs = intervals.contains
		b.hasPointCondition = true
	}

	passesMap := func(*reps.GPSLog) bool { return true }
	// 半径が0以下なら絞らない（filterLocationKyous と同じ）。
	// 記録の検索は、円の中の点の前後の点までを「そこにいた」と数えるが、ここでは円の中の点だけを選ぶ。
	// 前後の点も選ぶと、円の外の場所（自宅など）が共有の相手に渡る
	if inside.HasMapFilter() && *inside.MapRadius > 0 {
		latitude, longitude, radiusKm := *inside.MapLatitude, *inside.MapLongitude, *inside.MapRadius/1000
		passesMap = func(gpsLog *reps.GPSLog) bool {
			return calcDistanceKm(latitude, longitude, gpsLog.Latitude, gpsLog.Longitude) <= radiusKm
		}
		b.hasPointCondition = true
	}

	return func(gpsLog *reps.GPSLog) positionMatch {
		if !passesTime(gpsLog.RelatedTime) || !passesTimeIs(gpsLog.RelatedTime) || !passesMap(gpsLog) {
			return positionNotMatched
		}
		return matched
	}, nil
}

// isDeterminedByPosition は、Not の中の条件 written の自分の欄が、点の時刻と座標だけで決まるかを返す。
//
// 画面で足した条件は、もとの条件のタグと記録保管場所をコピーして持っている。それを「決められない」と数えると、
// 画面で作った Not が位置に1つも効かないので、Not の外の条件で必ず選ばれているものは、絞っていないとみなす。
func (b *positionFilterBuilder) isDeterminedByPosition(written *find.FindQuery, outer []*find.FindQuery) (bool, error) {
	if b.ignoresCalendar && written.HasCalendarFilter() && !isCalendarImpliedByOuter(outer, written) ||
		len(written.Words)+len(written.NotWords) != 0 || written.HasSemanticFilter() ||
		written.IDs != nil || written.IsImageOnly || written.RepTypes != nil ||
		written.PlayingTime != nil || written.UpdateTime != nil ||
		written.ForMi && (written.MiBoardName != nil || written.MiCheckState != "" && written.MiCheckState != find.All) {
		return false, nil
	}
	isDetermined, err := b.isNotNarrowedByTags(written, outer)
	if err != nil || !isDetermined {
		return false, err
	}
	if written.Reps == nil || isSelectedByOuter(outer, selectsReps, written.Reps) {
		return true, nil
	}
	allRepNames, err := b.readAllRepNames()
	if err != nil {
		return false, fmt.Errorf("error at get all rep names: %w", err)
	}
	return containsAll(written.Reps, allRepNames), nil
}

// isNotNarrowedByTags は、written のタグの条件に、Not の外の条件に合う記録なら必ず当てはまるかを返す。
func (b *positionFilterBuilder) isNotNarrowedByTags(written *find.FindQuery, outer []*find.FindQuery) (bool, error) {
	if written.Tags == nil {
		return true, nil
	}
	if written.TagsAnd && len(written.Tags) > 1 {
		// 全部のタグが付いていることを、1つずつ確かめる
		return !slices.ContainsFunc(written.Tags, func(tag string) bool {
			return !isSelectedByOuter(outer, selectsTags, []string{tag})
		}), nil
	}
	if isSelectedByOuter(outer, selectsTags, written.Tags) {
		return true, nil
	}
	if !containsNoTags(written.Tags) {
		return false, nil
	}
	allTagNames, err := b.readAllTagNames()
	if err != nil {
		return false, err
	}
	return containsAll(written.Tags, allTagNames), nil
}

// readSelectableTagNames は、query の検索で出る記録に付いていることのあるタグの名前を返す。
// どの条件でも選んでいない非表示のタグは、付いた記録が出ないので除く。
func readSelectableTagNames(ctx context.Context, repositories *reps.GkillRepositories, query *find.FindQuery) ([]string, error) {
	tagNames, err := repositories.GetAllTagNames(ctx)
	if err != nil {
		return nil, fmt.Errorf("error at get all tag names: %w", err)
	}
	hidden := map[string]struct{}{}
	for _, tag := range query.HideTagsInAny() {
		hidden[strings.ToLower(tag)] = struct{}{}
	}
	query.Walk(func(_ string, condition *find.FindQuery) {
		for _, tag := range condition.Tags {
			delete(hidden, strings.ToLower(tag))
		}
	})
	return slices.DeleteFunc(slices.Clone(tagNames), func(tag string) bool {
		_, isHidden := hidden[strings.ToLower(tag)]
		return isHidden
	}), nil
}

// isCalendarImpliedByOuter は、Not の外の条件の期間が、query の期間にすっぽり入っているかを返す。
func isCalendarImpliedByOuter(outer []*find.FindQuery, query *find.FindQuery) bool {
	return slices.ContainsFunc(outer, func(outerQuery *find.FindQuery) bool {
		start, end := outerQuery.OverallCalendarRange()
		return (query.CalendarStartTime == nil || start != nil && !start.Before(*query.CalendarStartTime)) &&
			(query.CalendarEndTime == nil || end != nil && !end.After(*query.CalendarEndTime))
	})
}

// selectsTags は、query の自分の欄に合う記録なら、必ず names のどれかのタグが付いているかを返す。
func selectsTags(query *find.FindQuery, names []string) bool {
	if query.Tags == nil {
		return false
	}
	if query.TagsAnd {
		return slices.ContainsFunc(query.Tags, func(tag string) bool { return slices.Contains(names, tag) })
	}
	return containsAll(names, query.Tags)
}

// selectsReps は、query の自分の欄に合う記録なら、必ず names のどれかの記録保管場所にあるかを返す。
func selectsReps(query *find.FindQuery, names []string) bool {
	return query.Reps != nil && containsAll(names, query.Reps)
}

// isSelectedByOuter は、Not の外の条件に合う記録なら、必ず names のどれかが当てはまるかを返す。
func isSelectedByOuter(outer []*find.FindQuery, selects func(query *find.FindQuery, names []string) bool, names []string) bool {
	if len(names) == 0 {
		return false
	}
	var isSelected func(query *find.FindQuery) bool
	isSelected = func(query *find.FindQuery) bool {
		if selects(query, names) {
			return true
		}
		isChildSelected := func(child find.FindQuery) bool { return !child.Not && isSelected(&child) }
		return slices.ContainsFunc(query.And, isChildSelected) ||
			len(query.Or) != 0 && !slices.ContainsFunc(query.Or, func(child find.FindQuery) bool { return !isChildSelected(child) })
	}
	return slices.ContainsFunc(outer, isSelected)
}

// containsAll は、names が wanted を全部含むかを返す。
func containsAll(names []string, wanted []string) bool {
	nameSet := make(map[string]struct{}, len(names))
	for _, name := range names {
		nameSet[name] = struct{}{}
	}
	return !slices.ContainsFunc(wanted, func(name string) bool {
		_, exist := nameSet[name]
		return !exist
	})
}

// findTimeIsIntervals は、打刻の条件に合う打刻の区間を返す。打刻の選び方は、記録の検索（findOneCondition）と同じ。
func (b *positionFilterBuilder) findTimeIsIntervals(ctx context.Context, query *find.FindQuery) (inclusiveTimeIntervalIndex, error) {
	none := inclusiveTimeIntervalIndex{}
	if err := b.refreshLatestAddresses(); err != nil {
		return none, fmt.Errorf("error at refresh latest data repository addresses: %w", err)
	}
	// 記録を選ぶ条件（タグなど）は要らないので、打刻を選ぶ欄だけを渡す
	findCtx := newFindKyouContext(&find.FindQuery{
		TimeIsWords:       query.TimeIsWords,
		TimeIsNotWords:    query.TimeIsNotWords,
		TimeIsWordsAnd:    query.TimeIsWordsAnd,
		TimeIsTags:        query.TimeIsTags,
		TimeIsTagsAnd:     query.TimeIsTagsAnd,
		HideTags:          query.HideTags,
		CalendarStartTime: query.CalendarStartTime,
		CalendarEndTime:   query.CalendarEndTime,
	})
	findCtx.Repositories = b.repositories

	if _, err := b.findFilter.findTimeIsTexts(ctx, findCtx); err != nil {
		return none, fmt.Errorf("error at find timeis texts: %w", err)
	}
	if _, err := b.findFilter.findTimeIs(ctx, findCtx); err != nil {
		return none, fmt.Errorf("error at find timeis: %w", err)
	}
	// 選ぶタグの名前が多いときも、見つけた打刻に付いたタグだけを読む
	readTimeIsTags := func() ([]reps.TagRef, error) {
		if b.repositories.TagReps.CanLookUpByTarget() {
			targetIDs := slices.Collect(maps.Keys(findCtx.MatchTimeIssAtFindTimeIs))
			tags, isNarrowed, err := b.repositories.TagReps.FindLatestTagRefsOfTargets(ctx, targetIDs)
			if err != nil || isNarrowed {
				return tags, err
			}
		}
		return b.readAllTags()
	}
	if _, err := b.findFilter.findTimeIsTags(ctx, findCtx, readTimeIsTags); err != nil {
		return none, fmt.Errorf("error at find timeis tags: %w", err)
	}
	if plan := planTagCollection(findCtx.ParsedFindQuery, b.repositories.TagReps).forTimeIs(b.repositories.TagReps); plan.isNeeded() {
		if _, err := b.findFilter.collectTagsForFilter(ctx, findCtx, plan, b.readAllTags); err != nil {
			return none, fmt.Errorf("error at collect tags for filter: %w", err)
		}
	}
	if _, err := b.findFilter.filterTimeIssByTags(ctx, findCtx); err != nil {
		return none, err
	}
	return findCtx.matchTimeIsIntervals(), nil
}
