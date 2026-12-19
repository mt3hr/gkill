package api

import (
	"cmp"
	"context"
	"fmt"
	"iter"
	"slices"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// KyouSortKey は、並び順を決める値。CompareKyouSortKeys の並びで、1件ごとに違う位置になる
// （カーソルはこの値だけで「どこまで返したか」を表す）。
type KyouSortKey struct {
	// Time は作成日時順・更新日時順・関連日時の古い順のときの値
	Time time.Time
	// Score は近い順のときの値
	Score       float64
	RelatedTime time.Time
	ID          string
	DataType    string
}

// KyouSortKeyOf は kyou の KyouSortKey を返す。result は意味検索の結果（していなければ nil）。
func KyouSortKeyOf(kyou *reps.Kyou, sortType find.KyouSortType, result *semantic_search.Result) KyouSortKey {
	key := KyouSortKey{RelatedTime: kyou.RelatedTime, ID: kyou.ID, DataType: kyou.DataType}
	switch sortType {
	case find.KyouSortCreateTimeDesc, find.KyouSortCreateTimeAsc:
		key.Time = kyou.CreateTime
	case find.KyouSortUpdateTimeDesc, find.KyouSortUpdateTimeAsc:
		key.Time = kyou.UpdateTime
	case find.KyouSortRelatedTimeAsc:
		key.Time = kyou.RelatedTime
	case find.KyouSortSemanticScore:
		if result != nil {
			key.Score = result.Matches[kyou.ID].Score
		}
	}
	return key
}

// CompareKyouSortKeys は sortType の順に比べる。同じ値どうしは、関連日時の新しい順 → ID → 種類。
//
// Mirrors: compare_kyous（src/client/classes/kyou-sort.ts）。両方が testdata/kyou_sort.json の同じ表で検査される。
func CompareKyouSortKeys(a, b KyouSortKey, sortType find.KyouSortType) int {
	primary := 0
	switch sortType {
	case find.KyouSortCreateTimeDesc, find.KyouSortUpdateTimeDesc:
		primary = b.Time.Compare(a.Time)
	case find.KyouSortCreateTimeAsc, find.KyouSortUpdateTimeAsc, find.KyouSortRelatedTimeAsc:
		primary = a.Time.Compare(b.Time)
	case find.KyouSortSemanticScore:
		primary = cmp.Compare(b.Score, a.Score)
	}
	return cmp.Or(primary, b.RelatedTime.Compare(a.RelatedTime), strings.Compare(a.ID, b.ID), strings.Compare(a.DataType, b.DataType))
}

// SortKyous は kyous をその場で sortType の順に並べ替える。
// 重複した行の除去（dedupAdjacentResultKyous）は関連日時順が前提なので、済ませてから呼ぶこと。
func SortKyous(kyous []reps.Kyou, sortType find.KyouSortType, result *semantic_search.Result) {
	// 本体（1件200バイト超）を動かしながら並べると、件数が多いときのコピーが大きいので、
	// 位置だけを並べてから本体を1回ずつ動かす（sortResultKyousByKey と同じ）
	order := make([]int32, len(kyous))
	for i := range order {
		order[i] = int32(i)
	}
	slices.SortFunc(order, func(a, b int32) int {
		return CompareKyouSortKeys(KyouSortKeyOf(&kyous[a], sortType, result), KyouSortKeyOf(&kyous[b], sortType, result), sortType)
	})
	permuteKyous(kyous, func(i int32) *int32 { return &order[i] })
}

// permuteKyous は、sourceOf(i) が「位置 i に来るべき元の位置」を指すときに、kyous をその順へ並べ替える。
// sourceOf の指す値は書き換える。
//
// **単純な swap ループにしてはいけない** ―― `swap(kyous[i], kyous[*sourceOf(i)])` を
// 回す書き方は逆順列を適用してしまい、エラーも出ずに並びが変わる
// (sort_result_kyous_test.go の参照実装との比較で失敗する)。
// 巡回をたどって「次に来るべき要素」を引き寄せる形にすると、
// 各要素はちょうど1回だけ動き、一時領域も1件ぶんで済む。
func permuteKyous(kyous []reps.Kyou, sourceOf func(i int32) *int32) {
	for i := range int32(len(kyous)) {
		if *sourceOf(i) == i {
			continue
		}
		current := i
		carried := kyous[i]
		for {
			source := sourceOf(current)
			next := *source
			*source = current
			if next == i {
				kyous[current] = carried
				break
			}
			kyous[current] = kyous[next]
			current = next
		}
	}
}

// SearchBySemantic は query の意味検索の条件で kyous から近いものを選び、結果を semantic_search.ReportOf で読めるようにする。
// しきい値は query.SemanticMinScore、無ければ利用者の設定、それも無ければ semantic_search.DefaultMinScore。
//
// Web の検索（FindKyous の最後）と MCP の検索（create_apps などで絞った後）が、どちらもこれを使う。
func SearchBySemantic(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, repositories *reps.GkillRepositories, query *find.FindQuery, kyous iter.Seq[*reps.Kyou]) (*semantic_search.Result, error) {
	options := semantic_search.Options{Text: strings.TrimSpace(*query.SemanticText), MinScore: semantic_search.DefaultMinScore}
	if query.SemanticMinScore != nil {
		options.MinScore = *query.SemanticMinScore
	} else {
		config, err := gkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(ctx, userID, device)
		if err != nil {
			return nil, fmt.Errorf("error at get application config for semantic search: %w", err)
		}
		if config.SemanticMinScore != nil {
			options.MinScore = *config.SemanticMinScore
		}
	}
	if query.SemanticTopK != nil {
		options.TopK = *query.SemanticTopK
	}
	if query.SemanticMaxPerText != nil {
		options.MaxPerText = *query.SemanticMaxPerText
	}
	result, err := semantic_search.Search(ctx, userID, repositories, options, kyous)
	if err != nil {
		return nil, fmt.Errorf("error at search by semantic text: %w", err)
	}
	semantic_search.Report(ctx, result)
	return result, nil
}
