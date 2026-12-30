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
	// Score は、検索で決まる値で並べるとき（KyouSortType.IsByScore）の値。どれも大きいほうが先。
	// 近さの無い記録は noSemanticScore
	Score       float64
	RelatedTime time.Time
	ID          string
	DataType    string
}

// noSemanticScore は、近さの無い記録の Score。近さは -1 以上なので、必ず近さのある記録の後ろに並ぶ
// （「意味が近い」または「タグが付いている」で検索したとき、タグだけで見つかった記録がこれになる）。
//
// Mirrors: NO_SEMANTIC_SCORE（src/client/classes/kyou-sort.ts）
const noSemanticScore = -2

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
		key.Score = noSemanticScore
		if result != nil {
			if match, isMatch := result.Matches[kyou.ID]; isMatch {
				key.Score = match.SortScore
			}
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

// compareSemanticRows は、1つの記録の行（打刻の開始と終了・タスクの作成と期限など）のうち、意味検索の結果に残す行を先にする。
// 検索条件に合う行の中で、いちばん早い時刻のもの（打刻なら開始。開始が期間の外なら終了）。
func compareSemanticRows(a, b reps.Kyou) int {
	return cmp.Or(a.RelatedTime.Compare(b.RelatedTime), strings.Compare(a.DataType, b.DataType))
}

// SelectSemanticMatches は、意味検索の結果に残った記録だけを、1つの記録につき1行にして返す。
func SelectSemanticMatches(kyous []reps.Kyou, result *semantic_search.Result) []reps.Kyou {
	selected := make([]reps.Kyou, 0, len(result.Matches))
	rowOf := make(map[string]int, len(result.Matches))
	for i := range kyous {
		if _, isMatch := result.Matches[kyous[i].ID]; !isMatch {
			continue
		}
		if row, exist := rowOf[kyous[i].ID]; !exist {
			rowOf[kyous[i].ID] = len(selected)
			selected = append(selected, kyous[i])
		} else if compareSemanticRows(kyous[i], selected[row]) < 0 {
			selected[row] = kyous[i]
		}
	}
	return selected
}

// SearchBySemantic は query の意味検索の条件で kyous から近いものを選び、結果を semantic_search.ReportOf で読めるようにする。
// しきい値は query.SemanticMinScore、無ければ利用者の設定、それも無ければ semantic_search.DefaultMinScore。
// 起点の記録に似たものを探すときは、近さの出方が違うので利用者の設定を使わず、DefaultSimilarMinScore にする。
//
// Web の検索（FindKyous の最後）と MCP の検索（create_apps などで絞った後）が、どちらもこれを使う。
// 組み合わせた条件（query.And / Or）は見ない。条件ごとの結果を後でまとめるとき（semantic_search.Combine）は
// isPartOfCombination を true にする。
func SearchBySemantic(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, repositories *reps.GkillRepositories, query *find.FindQuery, kyous iter.Seq[*reps.Kyou], isPartOfCombination bool) (*semantic_search.Result, error) {
	options := semantic_search.Options{
		MinScore: semantic_search.DefaultMinScore, ImageMinScore: semantic_search.DefaultImageMinScore,
		KeepsRecordStates: isPartOfCombination,
	}
	if query.HasSemanticText() {
		options.Text = strings.TrimSpace(*query.SemanticText)
	}
	if query.SimilarKyouID != nil {
		options.SimilarKyouID = query.SimilarKyouID
		options.MinScore, options.ImageMinScore = semantic_search.DefaultSimilarMinScore, semantic_search.DefaultSimilarImageMinScore
		origin, err := findSimilarOrigin(ctx, userID, device, gkillDAOManager, *query.SimilarKyouID)
		if err != nil {
			return nil, err
		}
		options.SimilarKyou = origin
	}
	if query.SemanticTargets != nil {
		options.Targets = []semantic_search.Target{}
		for _, target := range query.SemanticTargets {
			options.Targets = append(options.Targets, semantic_search.Target(target))
		}
	}
	if query.SemanticImageMinScore != nil {
		options.ImageMinScore = *query.SemanticImageMinScore
	}
	if query.SemanticDiversity != nil {
		options.Diversity = *query.SemanticDiversity
	}
	if query.SemanticMinScore != nil {
		options.MinScore = *query.SemanticMinScore
	} else if options.SimilarKyouID == nil {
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

// findSimilarOrigin は、似た記録を探すときの起点の記録を返す。見つからなければ nil。
//
// 期間やタグなど、探す側の条件は使わない（今年の記録を起点に、10年前の記録を探せるように）。
// 探すのは利用者自身の保管場所だけなので、ほかの利用者の記録は「見つからない」になる。
func findSimilarOrigin(ctx context.Context, userID string, device string, gkillDAOManager *dao.GkillDAOManager, id string) (*reps.Kyou, error) {
	if id == "" || !semantic_search.IsEnabled() {
		return nil, nil
	}
	query := &find.FindQuery{IDs: []string{id}, OnlyLatestData: true, IncludeCreateMi: true}
	// 警告は本体の検索が出すので、ここでは集めない（同じ警告が2回出る）
	kyous, gkillErrors, err := (&FindFilter{}).FindKyous(reps.WithFindWarnings(ctx), userID, device, gkillDAOManager, query)
	if err != nil {
		return nil, fmt.Errorf("error at find the record to search similar records of: %w", err)
	}
	if len(gkillErrors) != 0 {
		return nil, fmt.Errorf("error at find the record to search similar records of: %s", gkillErrors[0].ErrorMessage)
	}
	for i := range kyous {
		if kyous[i].ID == id {
			return &kyous[i], nil
		}
	}
	return nil, nil
}
