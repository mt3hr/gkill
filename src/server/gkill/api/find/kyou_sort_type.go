package find

import (
	"fmt"
	"slices"
	"strings"
)

// KyouSortType は検索結果の並び順（FindQuery.SortType）。空文字は KyouSortRelatedTimeDesc と同じ。
//
// Mi 画面の並び（MiSortType）とは別物。ForMi の検索は、SortType が既定のままなら今までどおり MiSortType で並ぶ。
// 並び順の決め方と却下案: documents/adr/0121-kyou-sort-type-in-find-query.md
type KyouSortType string

const (
	KyouSortRelatedTimeDesc KyouSortType = "related_time_desc"
	KyouSortRelatedTimeAsc  KyouSortType = "related_time_asc"
	KyouSortCreateTimeDesc  KyouSortType = "create_time_desc"
	KyouSortCreateTimeAsc   KyouSortType = "create_time_asc"
	KyouSortUpdateTimeDesc  KyouSortType = "update_time_desc"
	KyouSortUpdateTimeAsc   KyouSortType = "update_time_asc"
	// KyouSortSemanticScore は検索文に近い順。意味検索をしていなければ既定の順になる
	KyouSortSemanticScore KyouSortType = "semantic_score"
)

// KyouSortTypes は指定できる並び順の全部。MCP のスキーマもここから作る。
var KyouSortTypes = []KyouSortType{
	KyouSortRelatedTimeDesc, KyouSortRelatedTimeAsc,
	KyouSortCreateTimeDesc, KyouSortCreateTimeAsc,
	KyouSortUpdateTimeDesc, KyouSortUpdateTimeAsc,
	KyouSortSemanticScore,
}

// EffectiveSortType は実際に使う並び順を返す。
func (q *FindQuery) EffectiveSortType() KyouSortType {
	if q.SortType == "" || (q.SortType == KyouSortSemanticScore && !q.HasSemanticFilter()) {
		return KyouSortRelatedTimeDesc
	}
	return q.SortType
}

// ValidateResultOptions は、並び順と意味検索の絞り方（SortType / SemanticXxx）に使えない値があればエラーを返す。
// 使えない値を既定の動きに読み替えると、頼んだのと違う結果だと気付けない。
func (q *FindQuery) ValidateResultOptions() error {
	if q.SortType != "" && !slices.Contains(KyouSortTypes, q.SortType) {
		names := make([]string, len(KyouSortTypes))
		for i, sortType := range KyouSortTypes {
			names[i] = string(sortType)
		}
		return fmt.Errorf("sort_type %q is not one of %s", q.SortType, strings.Join(names, ", "))
	}
	if q.SemanticMinScore != nil && !IsSemanticScore(*q.SemanticMinScore) {
		return fmt.Errorf("semantic_min_score must be between -1 and 1: %v", *q.SemanticMinScore)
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

// ClearResultOptions は、意味検索と並び順の指定を外す。
//
// 検索条件を内部で使い回すところ（付随する打刻集め・プラグインへ渡す条件・カーソル頁の選び直しなど）で必ず呼ぶ。
// 意味検索の上位何件かは一緒に検索した範囲で変わるので、別の範囲で掛け直すと、残るはずの記録が落ちる。
func (q *FindQuery) ClearResultOptions() {
	q.SemanticText = nil
	q.SemanticMinScore = nil
	q.SemanticTopK = nil
	q.SemanticMaxPerText = nil
	q.SortType = ""
}
