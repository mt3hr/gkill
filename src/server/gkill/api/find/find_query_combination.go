package find

// 検索条件の組み合わせ（FindQuery.And / Or / Not）。
// 形の決め方と却下案: documents/adr/0134-combine-find-queries-with-and-or.md

import (
	"fmt"
	"slices"
	"time"
)

const (
	// MaxCombinationDepth は、組み合わせを入れ子にできる段階の数（いちばん外側の and / or の中が1段階目）。
	MaxCombinationDepth = 4
	// MaxCombinationConditions は、組み合わせられる条件（それ以上 and / or を持たないもの）の数。
	// 検索時間は条件の数にほぼ比例するので、際限なく増やせないようにする。
	MaxCombinationConditions = 16
)

// InvalidCombinationError は、条件の組み合わせ方（and / or / not の形・数・深さ）が正しくないことを表す。
// 並び順や意味検索の指定の間違いと、利用者に見せる文を分けるために使う（usecase.NewInvalidResultOptionsError）。
type InvalidCombinationError struct{ err error }

func (e *InvalidCombinationError) Error() string { return e.err.Error() }

func (e *InvalidCombinationError) Unwrap() error { return e.err }

// HasCombination は、and / or で条件を組み合わせているかを返す。
func (q *FindQuery) HasCombination() bool {
	return q.And != nil || q.Or != nil
}

// Walk は、自分と、組み合わせたすべての条件をたどる。path は自分からの場所（自分は空文字、中の条件は "or[0].and[1]" の形）。
func (q *FindQuery) Walk(visit func(path string, query *FindQuery)) {
	q.walk("", true, visit)
}

// WalkPositive は Walk と同じだが、Not を付けた条件とその中をたどらない。見つかった記録が合っている条件だけを見るときに使う。
func (q *FindQuery) WalkPositive(visit func(path string, query *FindQuery)) {
	q.walk("", false, visit)
}

func (q *FindQuery) walk(path string, withNegated bool, visit func(path string, query *FindQuery)) {
	if q.Not && !withNegated {
		return
	}
	visit(path, q)
	for i := range q.And {
		q.And[i].walk(CombinationPath(path, "and", i), withNegated, visit)
	}
	for i := range q.Or {
		q.Or[i].walk(CombinationPath(path, "or", i), withNegated, visit)
	}
}

// CombinationPath は、path の条件の、key（and / or）の i 番目の条件の場所を返す。
func CombinationPath(path string, key string, i int) string {
	if path != "" {
		path += "."
	}
	return fmt.Sprintf("%s%s[%d]", path, key, i)
}

// anyCondition は、自分か、組み合わせた条件のどれかが match に当てはまるかを返す。
func (q *FindQuery) anyCondition(match func(*FindQuery) bool) bool {
	return match(q) ||
		slices.ContainsFunc(q.And, func(child FindQuery) bool { return child.anyCondition(match) }) ||
		slices.ContainsFunc(q.Or, func(child FindQuery) bool { return child.anyCondition(match) })
}

// HasSemanticFilterInAny は、自分か、組み合わせた条件のどれかが意味検索・類似検索を使うかを返す。
func (q *FindQuery) HasSemanticFilterInAny() bool {
	return q.anyCondition((*FindQuery).HasSemanticFilter)
}

// HasIDsInAny は、自分か、組み合わせた条件のどれかが記録の ID を指定しているかを返す。
func (q *FindQuery) HasIDsInAny() bool {
	return q.anyCondition(func(query *FindQuery) bool { return query.IDs != nil })
}

// HasOwnFilter は、and / or とは別に、自分の欄だけで記録を絞っているかを返す。
//
// ConditionInside が中の条件へ渡すもの（期間・IDs・画像だけ・検索全体の指定）と、最後に掛かる意味検索は数えない。
func (q *FindQuery) HasOwnFilter() bool {
	return q.HasOwnPositiveFilter() || len(q.HideTags) != 0
}

// HasOwnPositiveFilter は、HasOwnFilter のうち、当てはまるものだけを残す条件（非表示のタグのように除くだけではないもの）があるかを返す。
func (q *FindQuery) HasOwnPositiveFilter() bool {
	// 語の無いワードの条件は、何も絞らない（HasWordFilter のコメント）
	return q.RepTypes != nil || q.Reps != nil || q.Tags != nil ||
		len(q.Words)+len(q.NotWords) != 0 || q.HasTimeIsFilter() || q.HasMapFilter() || q.HasPeriodOfTimeFilter() ||
		q.PlayingTime != nil || q.UpdateTime != nil ||
		q.ForMi && (q.MiBoardName != nil || q.MiCheckState != "" && q.MiCheckState != All)
}

// OwnCondition は、and / or と、意味検索と並び順の指定を外した、自分の欄だけの条件を返す。
func (q *FindQuery) OwnCondition() *FindQuery {
	own := *q
	own.And, own.Or, own.Not = nil, nil, false
	own.ClearOwnResultOptions()
	return &own
}

// PositiveCondition は、Not を付けた条件の、裏返す前の中身を返す。非表示のタグ（HideTagsInAny）は裏返さないので、
// 中の条件のものも外す。
func (q *FindQuery) PositiveCondition() *FindQuery {
	positive := *q
	positive.Not = false
	positive.HideTags = nil
	positive.And = withoutHideTags(q.And)
	positive.Or = withoutHideTags(q.Or)
	return &positive
}

func withoutHideTags(children []FindQuery) []FindQuery {
	if children == nil {
		return nil
	}
	copied := make([]FindQuery, len(children))
	for i := range children {
		copied[i] = *children[i].PositiveCondition()
		copied[i].Not = children[i].Not
	}
	return copied
}

// HideTagsInAny は、自分と、組み合わせた条件の非表示のタグを全部返す。
func (q *FindQuery) HideTagsInAny() []string {
	hideTags := []string{}
	q.Walk(func(_ string, query *FindQuery) {
		for _, tag := range query.HideTags {
			if !slices.Contains(hideTags, tag) {
				hideTags = append(hideTags, tag)
			}
		}
	})
	return hideTags
}

// isCalendarOnly は、期間のほかに何も絞っていないかを返す。
func (q *FindQuery) isCalendarOnly() bool {
	return !q.anyCondition(func(query *FindQuery) bool {
		return query.HasOwnFilter() || query.HasSemanticFilter() || query.IDs != nil || query.IsImageOnly
	})
}

// ConditionInside は、組み合わせた条件 child に、自分（外側）の指定を渡したコピーを返す。
//
//   - 検索全体の指定（for_mi・include_*・削除済みを含めるか・タスクの並び順など）は外側だけが有効なので、置き換える
//   - 外側の期間と IDs は、中の条件の期間・IDs と重なる範囲にする。画像だけの指定は、外側にあれば中にも付ける。
//     1つの条件に両方を書いたときと同じ意味になり、読む範囲が狭くなる
//   - UpdateCache は渡さない（組み合わせ全体で1回だけ行えばよいので、呼び出し側が決める）
func (q *FindQuery) ConditionInside(child *FindQuery) *FindQuery {
	inside := *child
	inside.UpdateCache = false
	inside.SortType = ""
	inside.ForMi = q.ForMi
	inside.MiSortType = q.MiSortType
	inside.IncludeCreateMi = q.IncludeCreateMi
	inside.IncludeCheckMi = q.IncludeCheckMi
	inside.IncludeLimitMi = q.IncludeLimitMi
	inside.IncludeStartMi = q.IncludeStartMi
	inside.IncludeEndMi = q.IncludeEndMi
	inside.IncludeEndTimeIs = q.IncludeEndTimeIs
	inside.OnlyLatestData = q.OnlyLatestData
	inside.IncludeDeletedData = q.IncludeDeletedData
	inside.ExcludeURLogThumbnailImage = q.ExcludeURLogThumbnailImage
	inside.RepSelectionDataTypes = q.RepSelectionDataTypes

	inside.IsImageOnly = q.IsImageOnly || child.IsImageOnly
	inside.CalendarStartTime = laterTime(q.CalendarStartTime, child.CalendarStartTime)
	inside.CalendarEndTime = earlierTime(q.CalendarEndTime, child.CalendarEndTime)
	inside.IDs = IntersectIDs(q.IDs, child.IDs)
	return &inside
}

// IntersectIDs は、a と b の両方にある ID を返す。nil は「指定なし」なので、もう一方をそのまま返す。
func IntersectIDs(a []string, b []string) []string {
	if a == nil {
		return b
	}
	if b == nil {
		return a
	}
	inA := make(map[string]struct{}, len(a))
	for _, id := range a {
		inA[id] = struct{}{}
	}
	both := []string{}
	for _, id := range b {
		if _, exist := inA[id]; exist {
			both = append(both, id)
		}
	}
	return both
}

// laterTime は遅いほうの時刻を返す。nil は「制限なし」なので、もう一方を返す。
func laterTime(a *time.Time, b *time.Time) *time.Time {
	if a == nil || b != nil && b.After(*a) {
		return b
	}
	return a
}

// earlierTime は早いほうの時刻を返す。nil は「制限なし」なので、もう一方を返す。
func earlierTime(a *time.Time, b *time.Time) *time.Time {
	if a == nil || b != nil && b.Before(*a) {
		return b
	}
	return a
}

// OverallCalendarRange は、組み合わせた条件に当てはまる記録がありうる期間を返す（nil は制限なし）。
// and は全部の期間が重なるところ、or は全部の期間を含む範囲。重ならないときは、開始が終了より後になる。
// Not を付けた条件に当てはまる記録は、どの時刻にもありうるので、制限なしとして扱う。
func (q *FindQuery) OverallCalendarRange() (start *time.Time, end *time.Time) {
	start, end = q.CalendarStartTime, q.CalendarEndTime
	for i := range q.And {
		childStart, childEnd := q.And[i].calendarRangeInParent()
		start, end = laterTime(start, childStart), earlierTime(end, childEnd)
	}
	if len(q.Or) == 0 {
		return start, end
	}
	orStart, orEnd := q.Or[0].calendarRangeInParent()
	for i := range q.Or[1:] {
		childStart, childEnd := q.Or[1+i].calendarRangeInParent()
		// 1つでも制限の無い条件があれば、全体も制限なし
		if orStart != nil && (childStart == nil || childStart.Before(*orStart)) {
			orStart = childStart
		}
		if orEnd != nil && (childEnd == nil || childEnd.After(*orEnd)) {
			orEnd = childEnd
		}
	}
	return laterTime(start, orStart), earlierTime(end, orEnd)
}

func (q *FindQuery) calendarRangeInParent() (start *time.Time, end *time.Time) {
	if q.Not {
		return nil, nil
	}
	return q.OverallCalendarRange()
}

// CoversTime は、t が、組み合わせた条件の期間に当てはまるかを返す（両端を含む）。期間のほかの条件は見ない。
// OverallCalendarRange と違い、離れた2つの期間を or でつないだときの、間の時刻は当てはまらない。
func (q *FindQuery) CoversTime(t time.Time) bool {
	if q.CalendarStartTime != nil && t.Before(*q.CalendarStartTime) || q.CalendarEndTime != nil && t.After(*q.CalendarEndTime) {
		return false
	}
	covers := func(child FindQuery) bool {
		if child.Not {
			// 期間だけの条件の Not は、その期間に記録が無い。ほかの条件もあれば、同じ期間に、合わなかった記録がありうる
			return !child.isCalendarOnly() || !child.CoversTime(t)
		}
		return child.CoversTime(t)
	}
	return !slices.ContainsFunc(q.And, func(child FindQuery) bool { return !covers(child) }) &&
		(len(q.Or) == 0 || slices.ContainsFunc(q.Or, covers))
}

// CalendarBoundaries は、組み合わせた条件の期間の端（開始と終了）を重複なく返す。ほかの条件の期間の外にある端と、
// Not を付けた条件の期間の端は返さない（残る記録の期間の端ではない）。
func (q *FindQuery) CalendarBoundaries() []time.Time {
	boundaries := []time.Time{}
	q.WalkPositive(func(_ string, query *FindQuery) {
		for _, t := range []*time.Time{query.CalendarStartTime, query.CalendarEndTime} {
			if t != nil && q.CoversTime(*t) && !slices.ContainsFunc(boundaries, t.Equal) {
				boundaries = append(boundaries, *t)
			}
		}
	})
	return boundaries
}

// validateCombination は、組み合わせの形（いちばん外側の not・空の and / or・入れ子の深さ・条件の数）を確かめる。
func (q *FindQuery) validateCombination() error {
	if q.Not {
		return fmt.Errorf("not: write it on a condition inside and / or, not on the outermost query")
	}
	conditions := 0
	var validate func(query *FindQuery, path string, depth int) error
	validate = func(query *FindQuery, path string, depth int) error {
		if depth > MaxCombinationDepth {
			return fmt.Errorf("%s: and / or can be nested up to %d levels", path, MaxCombinationDepth)
		}
		if !query.HasCombination() {
			conditions++
		}
		for _, list := range []struct {
			key      string
			children []FindQuery
		}{{"and", query.And}, {"or", query.Or}} {
			// 空の配列は「全部」とも「0件」とも読めるので、どちらかに決めずに断る
			if list.children != nil && len(list.children) == 0 {
				return fmt.Errorf("%s: must have at least one condition (omit the key when it is not used)", joinPath(path, list.key))
			}
			for i := range list.children {
				if err := validate(&list.children[i], CombinationPath(path, list.key, i), depth+1); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := validate(q, "", 0); err != nil {
		return err
	}
	if q.HasCombination() && conditions > MaxCombinationConditions {
		return fmt.Errorf("and / or can combine up to %d conditions: %d", MaxCombinationConditions, conditions)
	}
	return nil
}

func joinPath(path string, key string) string {
	if path == "" {
		return key
	}
	return path + "." + key
}
