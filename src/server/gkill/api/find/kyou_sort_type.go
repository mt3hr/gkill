package find

import (
	"errors"
	"fmt"
	"slices"
	"strings"
)

// KyouSortType は検索結果の並び順（FindQuery.SortType）。空文字は KyouSortRelatedTimeDesc と同じ。
//
// Mi 画面の並び（MiSortType）とは別物。ForMi の検索は、SortType がデフォルトのままなら今までどおり MiSortType で並ぶ。
// 並び順の決め方と却下案: documents/adr/0121-kyou-sort-type-in-find-query.md
type KyouSortType string

const (
	KyouSortRelatedTimeDesc KyouSortType = "related_time_desc"
	KyouSortRelatedTimeAsc  KyouSortType = "related_time_asc"
	KyouSortCreateTimeDesc  KyouSortType = "create_time_desc"
	KyouSortCreateTimeAsc   KyouSortType = "create_time_asc"
	KyouSortUpdateTimeDesc  KyouSortType = "update_time_desc"
	KyouSortUpdateTimeAsc   KyouSortType = "update_time_asc"
	// KyouSortSemanticScore は検索文か起点の記録に近い順。どちらも指定していなければデフォルトの順になる
	KyouSortSemanticScore KyouSortType = "semantic_score"
)

// KyouSortTypes は指定できる並び順の全部。MCP のスキーマもここから作る。
var KyouSortTypes = []KyouSortType{
	KyouSortRelatedTimeDesc, KyouSortRelatedTimeAsc,
	KyouSortCreateTimeDesc, KyouSortCreateTimeAsc,
	KyouSortUpdateTimeDesc, KyouSortUpdateTimeAsc,
	KyouSortSemanticScore,
}

// IsByScore は、記録そのものの値ではなく、検索で決まる値（近さ）で並べるか。
func (t KyouSortType) IsByScore() bool {
	return t == KyouSortSemanticScore
}

// EffectiveSortType は実際に使う並び順を返す。
func (q *FindQuery) EffectiveSortType() KyouSortType {
	if q.SortType == "" || q.SortType == KyouSortSemanticScore && !q.HasSemanticFilterInAny() {
		return KyouSortRelatedTimeDesc
	}
	return q.SortType
}

// SemanticTargetNames は SemanticTargets に使える値（semantic_search.Targets と同じ）。
var SemanticTargetNames = []string{"text", "file", "image"}

// ValidateResultOptions は、並び順と意味検索の絞り方（SortType / SemanticXxx）と、条件の組み合わせ（And / Or）に
// 使えない値があればエラーを返す。組み合わせの間違いは InvalidCombinationError になる。
// 使えない値をデフォルトの動きに読み替えると、頼んだのと違う結果だと気付けない。
func (q *FindQuery) ValidateResultOptions() error {
	if err := q.validateCombination(); err != nil {
		return &InvalidCombinationError{err: err}
	}
	var invalid error
	q.Walk(func(path string, query *FindQuery) {
		if invalid != nil {
			return
		}
		if invalid = query.validateOwnResultOptions(); invalid != nil && path != "" {
			invalid = fmt.Errorf("%s: %w", path, invalid)
		}
	})
	return invalid
}

func (q *FindQuery) validateOwnResultOptions() error {
	if q.SortType != "" && !slices.Contains(KyouSortTypes, q.SortType) {
		names := make([]string, len(KyouSortTypes))
		for i, sortType := range KyouSortTypes {
			names[i] = string(sortType)
		}
		return fmt.Errorf("sort_type %q is not one of %s", q.SortType, strings.Join(names, ", "))
	}
	if q.HasSemanticText() && q.SimilarKyouID != nil {
		return errors.New("semantic_text and similar_kyou_id cannot be used together")
	}
	if q.SemanticMinScore != nil && !IsSemanticScore(*q.SemanticMinScore) {
		return fmt.Errorf("semantic_min_score must be between -1 and 1: %v", *q.SemanticMinScore)
	}
	if q.SemanticImageMinScore != nil && !IsSemanticScore(*q.SemanticImageMinScore) {
		return fmt.Errorf("semantic_image_min_score must be between -1 and 1: %v", *q.SemanticImageMinScore)
	}
	if q.SemanticDiversity != nil && !(*q.SemanticDiversity >= 0 && *q.SemanticDiversity <= 1) {
		return fmt.Errorf("semantic_diversity must be between 0 and 1: %v", *q.SemanticDiversity)
	}
	for _, target := range q.SemanticTargets {
		if !slices.Contains(SemanticTargetNames, target) {
			return fmt.Errorf("semantic_targets %q is not one of %s", target, strings.Join(SemanticTargetNames, ", "))
		}
	}
	if q.SemanticTopK != nil && *q.SemanticTopK < 1 {
		return fmt.Errorf("semantic_top_k must be 1 or more: %d", *q.SemanticTopK)
	}
	if q.SemanticMaxPerText != nil && *q.SemanticMaxPerText < 1 {
		return fmt.Errorf("semantic_max_per_text must be 1 or more: %d", *q.SemanticMaxPerText)
	}
	return nil
}

// IsSemanticScore は近さ（cosine 類似度）としてありうる値か（NaN は false）。
func IsSemanticScore(score float64) bool {
	return score >= -1 && score <= 1
}

// ClearResultOptions は、意味検索と並び順の指定を、組み合わせた条件（And / Or）のものも含めて外す。
//
// 意味検索だけの条件を外すと「何でも当てはまる条件」になる。Or の中にあれば全体も絞られなくなるので、
// 結果を利用者に見せる検索には使わないこと。
//
// 検索条件を内部で使い回すところ（付随する打刻集め・プラグインへ渡す条件・カーソルのページの選び直しなど）で必ず呼ぶ。
// 意味検索の上位何件かは一緒に検索した範囲で変わるので、別の範囲で掛け直すと、残るはずの記録が除外される。
func (q *FindQuery) ClearResultOptions() {
	q.ClearOwnResultOptions()
	q.And, q.Or = withoutResultOptions(q.And), withoutResultOptions(q.Or)
}

// withoutResultOptions は、意味検索と並び順の指定を外した新しいスライスを返す。スライスは浅いコピーの元と
// 共有されているので、その場では書き換えない。
func withoutResultOptions(queries []FindQuery) []FindQuery {
	copied := slices.Clone(queries)
	for i := range copied {
		copied[i].ClearResultOptions()
	}
	return copied
}

// ClearOwnResultOptions は、自分の意味検索と並び順の指定だけを外す。組み合わせた条件のものは残す。
func (q *FindQuery) ClearOwnResultOptions() {
	q.SemanticText = nil
	q.SimilarKyouID = nil
	q.SemanticMinScore = nil
	q.SemanticTopK = nil
	q.SemanticMaxPerText = nil
	q.SemanticTargets = nil
	q.SemanticImageMinScore = nil
	q.SemanticDiversity = nil
	q.SortType = ""
}
