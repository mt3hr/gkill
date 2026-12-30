package semantic_search

// 組み合わせた条件（FindQuery.And / Or）ごとの意味検索の結果を、1つにまとめる。
// 近さの合わせ方と却下案: documents/adr/0134-combine-find-queries-with-and-or.md

import (
	"cmp"
	"maps"
	"slices"
	"strings"
)

// Condition は、組み合わせた条件の1つの、意味検索の結果。
type Condition struct {
	// Path は条件の場所（"or[0].and[1]" など。いちばん外側の条件は空文字）
	Path string
	// Result は、その条件だけの結果
	Result *Result
	// Matches は Result.Matches のうち、組み合わせた後にも残った記録
	Matches map[string]Match
	// IsNegated は、Not を付けた条件か（この条件に近い記録は、結果から除かれている）
	IsNegated bool
}

// NewCondition は、まだ何も組み合わせていない条件の結果を作る。
func NewCondition(path string, result *Result) Condition {
	return Condition{Path: path, Result: result, Matches: result.Matches}
}

// Restrict は、isKept の記録だけを残した Condition を返す。元の map は書き換えない。
func (c Condition) Restrict(isKept func(id string) bool) Condition {
	kept := make(map[string]Match, len(c.Matches))
	for id, match := range c.Matches {
		if isKept(id) {
			kept[id] = match
		}
	}
	c.Matches = kept
	return c
}

// Negate は、Not を付けた条件の結果にする。除いた記録の近さは残さない。
func (c Condition) Negate() Condition {
	c.Matches = map[string]Match{}
	c.IsNegated = true
	return c
}

// recordState は、1つの記録の状態（重なりうる）。
type recordState uint8

const (
	// recordStatePrepared は、近さを比べられた
	recordStatePrepared recordState = 1 << iota
	// recordStatePending は、データが未作成の文・ファイル・画像がある
	recordStatePending
	// recordStateNoText は、探せる文も画像も無い
	recordStateNoText
)

func recordStateOf(hasUnit bool, isPrepared bool, isPending bool) recordState {
	state := recordState(0)
	if !hasUnit {
		state |= recordStateNoText
	}
	if isPrepared {
		state |= recordStatePrepared
	}
	if isPending {
		state |= recordStatePending
	}
	return state
}

// Combine は、条件ごとの結果を1つにまとめる。条件が無ければ nil。
//
//   - 記録の近さは、当てはまった条件のうち、いちばん高いもの。見つかった場所と文も、その条件のもの
//   - 近さは同じモデルのものどうしでしか比べられない。違うモデルのものが混ざるとき（画像と文・順位を合わせた条件）は、
//     全部の条件を順位から作った値にそろえてから比べる（IsFused になる）
//   - 件数は、同じ記録がいくつもの条件に出てきても1つに数える
//
// 条件は Options.KeepsRecordStates で検索したものを渡すこと。
func Combine(conditions []Condition) *Result {
	if len(conditions) == 0 {
		return nil
	}
	combined := &Result{Matches: map[string]Match{}, Conditions: slices.SortedFunc(slices.Values(conditions), func(a, b Condition) int {
		return strings.Compare(a.Path, b.Path)
	})}
	spaces := map[space]struct{}{}
	for _, condition := range conditions {
		combined.IsFused = combined.IsFused || condition.Result.IsFused && !condition.IsNegated
		for _, match := range condition.Matches {
			spaces[match.Target.space()] = struct{}{}
		}
		if combined.ModelVersion == "" {
			combined.ModelVersion = condition.Result.ModelVersion
		}
	}
	combined.IsFused = combined.IsFused || len(spaces) > 1

	states := map[string]recordState{}
	for _, condition := range combined.Conditions {
		for id, match := range condition.Matches {
			if combined.IsFused {
				match.SortScore = 1 / float64(fusionRankOffset+match.FusedRank)
			}
			if current, exist := combined.Matches[id]; !exist || match.SortScore > current.SortScore {
				combined.Matches[id] = match
			}
		}
		if best := condition.Result.BestScore; best != nil && !condition.IsNegated {
			combined.BestScore = largerScore(combined.BestScore, *best)
		}
		for id, state := range condition.Result.recordStates {
			states[id] |= state
		}
	}
	combined.CandidateRecords = len(states)
	for _, state := range states {
		if state&recordStatePrepared != 0 {
			combined.PreparedRecords++
		}
		if state&recordStatePending != 0 {
			combined.PendingRecords++
		}
		if state == recordStateNoText {
			combined.NoTextRecords++
		}
	}
	combined.rankCombinedMatches()
	combined.Status = combinedStatus(combined)
	return combined
}

// rankCombinedMatches は、まとめた後の順位を付け直し、違う文の数を数える。
func (r *Result) rankCombinedMatches() {
	ids := slices.SortedFunc(maps.Keys(r.Matches), func(a, b string) int {
		ma, mb := r.Matches[a], r.Matches[b]
		return cmp.Or(cmp.Compare(mb.SortScore, ma.SortScore), slices.Compare(ma.key[:], mb.key[:]))
	})
	positions := map[textKey]int{}
	rank, rankScore := 0, 0.0
	for _, id := range ids {
		match := r.Matches[id]
		if _, exist := positions[match.key]; !exist {
			positions[match.key] = len(positions) + 1
			if rank == 0 || match.SortScore != rankScore {
				rank, rankScore = positions[match.key], match.SortScore
			}
		}
		match.FusedRank = positions[match.key]
		if !r.IsFused {
			match.Rank = rank
		}
		r.Matches[id] = match
	}
	r.MatchedTexts = len(positions)
}

// combinedStatus は、まとめた結果の状態を返す。1件でも近い記録が残れば OK、残らなければ、
// 利用者が直せるもの（探せなかった理由）を先に選ぶ。
func combinedStatus(combined *Result) Status {
	if len(combined.Matches) != 0 {
		return StatusOK
	}
	for _, condition := range combined.Conditions {
		if condition.Result.Status.IsNotSearched() {
			return condition.Result.Status
		}
	}
	positives := slices.DeleteFunc(slices.Clone(combined.Conditions), func(c Condition) bool { return c.IsNegated })
	if len(positives) == 0 {
		// 除くだけの条件なので、近い記録が無いのは、結果が無いこととは違う
		return StatusOK
	}
	for _, status := range []Status{StatusBelowMinScore, StatusNotIndexed, StatusNoSearchableText} {
		if slices.ContainsFunc(positives, func(c Condition) bool { return c.Result.Status == status }) {
			return status
		}
	}
	// 近い記録はあったが、ほかの条件に合うものが無かったときもここに来る
	return StatusNoCandidates
}

// EachCondition は、条件ごとの結果を返す。組み合わせていなければ、自分1つ。
func (r *Result) EachCondition() []Condition {
	if r == nil {
		return nil
	}
	if r.Conditions == nil {
		return []Condition{NewCondition("", r)}
	}
	return r.Conditions
}

// IsNotSearched は、探せなかった条件が1つでもあるかを返す。
func (r *Result) IsNotSearched() bool {
	return slices.ContainsFunc(r.EachCondition(), func(c Condition) bool { return c.Result.Status.IsNotSearched() })
}
