package gkill_server_api

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// HandleGetSemanticClusters は、意味の近い記録のまとまり（概念）を、検索文なしで一覧します。概念は文・ファイル・画像をまとめた1本の木です。
//
// POST /api/get_semantic_clusters（wrapAuthRepos）
// req_res.GetSemanticClustersRequest / req_res.GetSemanticClustersResponse
//
// 件数・特徴語・期間・例は、どれも Query に合う記録だけから作ります。分類を作るときに数えた全体の値は返しません
// （非表示のタグなどで隠した記録があることが、件数や語から分からないように。ADR-0124）。
func (g *GkillServerAPI) HandleGetSemanticClusters(w http.ResponseWriter, r *http.Request) {
	request := &req_res.GetSemanticClustersRequest{}
	response := &req_res.GetSemanticClustersResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_GET_SEMANTIC_INFO_MESSAGE", "FAILED_GET_SEMANTIC_INFO_MESSAGE"}, func(auth *AuthContext) error {
		if request.Depth < 0 || request.Offset < 0 {
			return fmt.Errorf("%w: depth and offset must not be negative", errInvalidSemanticRequest)
		}
		options := semantic_search.ClusterOptions{
			ParentID: request.ParentID, ClusterIDs: request.ClusterIDs, IsFlat: request.Flat, Depth: request.Depth, IsDetailed: request.Detail,
			Sort: semantic_search.ClusterSortCountDesc, RelatedTo: request.RelatedTo, Contains: request.Contains,
			Offset: request.Offset, Limit: clampCount(&request.Limit, 0, 500),
		}
		examples := 0
		if request.Detail {
			options.TermCount, examples = clampCount(request.Terms, 8, 20), 2
		}
		options.RepresentativeCount, options.PeripheralCount = clampCount(request.Representatives, examples, 20), clampCount(request.Peripherals, 0, 20)
		if options.Limit == 0 {
			options.Limit = 50
		}
		if request.RelatedTo != "" {
			options.Sort = semantic_search.ClusterSortRelated
		}
		if request.Sort != "" {
			options.Sort = semantic_search.ClusterSort(request.Sort)
			if !slices.Contains(semantic_search.ClusterSorts, options.Sort) {
				return fmt.Errorf("%w: unknown sort %q", errInvalidSemanticRequest, request.Sort)
			}
		}
		if options.Sort == semantic_search.ClusterSortRelated && request.RelatedTo == "" {
			return fmt.Errorf("%w: sort related needs related_to", errInvalidSemanticRequest)
		}
		kyous, err := g.findKyousForSemantic(r.Context(), auth, request.Query)
		if err != nil {
			return err
		}
		if options.Sort == semantic_search.ClusterSortDistinctive && request.Query != nil && (request.Query.CalendarStartTime != nil || request.Query.CalendarEndTime != nil) {
			query := *request.Query
			query.CalendarStartTime, query.CalendarEndTime = nil, nil
			baseline, err := g.findKyousForSemantic(r.Context(), auth, &query)
			if err != nil {
				return err
			}
			options.Baseline = eachKyou(baseline)
		}
		list, err := semantic_search.ListClusters(r.Context(), auth.UserID, auth.Repositories, options, eachKyou(kyous))
		if err != nil {
			return err
		}
		response.Status, response.Generation, response.Replaced = string(list.Status), list.Generation, list.Replaced
		if !list.BuiltAt.IsZero() {
			builtAt := localTime(list.BuiltAt)
			response.BuiltAt = &builtAt
		}
		response.TotalClusters = list.Total
		response.CandidateRecords, response.AssignedRecords = list.CandidateRecords, list.AssignedRecords
		response.PendingRecords, response.AddedRecords = list.PendingRecords, list.AddedRecords
		response.Clusters = semanticClusterDTOs(list.Clusters)
		if list.Unassigned != nil {
			unassigned := semanticClusterDTO(list.Unassigned)
			response.Unassigned = &unassigned
		}
		return fillSemanticSampleFiles(r.Context(), auth.Repositories, response, request.WithFileURL)
	})
}

// fillSemanticSampleFiles は、例のうちファイルの記録に、ファイルの名前（と URL）を書き込む。
func fillSemanticSampleFiles(ctx context.Context, repositories *reps.GkillRepositories, response *req_res.GetSemanticClustersResponse, withURL bool) error {
	samplesOf := map[string][]*req_res.SemanticClusterSample{}
	collect := func(samples []req_res.SemanticClusterSample) {
		for i := range samples {
			if samples[i].DataType == "idf" {
				samplesOf[samples[i].ID] = append(samplesOf[samples[i].ID], &samples[i])
			}
		}
	}
	for i := range response.Clusters {
		collect(response.Clusters[i].Representatives)
		collect(response.Clusters[i].Peripherals)
	}
	if response.Unassigned != nil {
		collect(response.Unassigned.Representatives)
		collect(response.Unassigned.Peripherals)
	}
	if len(samplesOf) == 0 {
		return nil
	}
	files, err := repositories.IDFKyouReps.FindIDFKyou(ctx, &find.FindQuery{IDs: slices.Collect(maps.Keys(samplesOf)), OnlyLatestData: true})
	if err != nil {
		return fmt.Errorf("error at find files of semantic clusters: %w", err)
	}
	for i := range files {
		for _, sample := range samplesOf[files[i].ID] {
			sample.FileName = files[i].TargetFile
			if withURL {
				sample.FileURL = files[i].FileURL
			}
		}
	}
	return nil
}

func semanticClusterDTOs(clusters []semantic_search.Cluster) []req_res.SemanticCluster {
	dtos := make([]req_res.SemanticCluster, 0, len(clusters))
	for i := range clusters {
		dtos = append(dtos, semanticClusterDTO(&clusters[i]))
	}
	return dtos
}

func semanticClusterDTO(cluster *semantic_search.Cluster) req_res.SemanticCluster {
	dto := req_res.SemanticCluster{
		ID: cluster.ID, Name: cluster.Name, ParentID: cluster.ParentID, Path: cluster.Path, ChildCount: cluster.ChildTotal, RecordCount: cluster.RecordCount,
		Terms: cluster.Terms, Tags: cluster.Tags, DistinctCount: cluster.DistinctCount, ImageRecordCount: cluster.ImageRecordCount,
		FirstTime: localTimeOrNil(cluster.FirstTime), LastTime: localTimeOrNil(cluster.LastTime),
		MainFrom: localTimeOrNil(cluster.MainFrom), MainTo: localTimeOrNil(cluster.MainTo),
		Lift: cluster.Lift, Representatives: semanticClusterSampleDTOs(cluster.Representatives), Peripherals: semanticClusterSampleDTOs(cluster.Peripherals),
	}
	if len(cluster.Children) != 0 {
		dto.Children = semanticClusterDTOs(cluster.Children)
	}
	if relation := cluster.Relation; relation != nil {
		dto.Relation = &req_res.SemanticClusterRelation{
			SemanticSimilarity: relation.Similarity, IsSimilarityFromSamples: relation.IsSimilarityFromSamples, SharedRecords: relation.SharedRecords,
			NearbyRecords: relation.NearbyRecords, NearbyDays: relation.NearbyDays, NearbyLift: relation.NearbyLift,
		}
	}
	return dto
}

// localTimeOrNil は、期間を調べていないとき（ゼロ値）に nil を返す。
func localTimeOrNil(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	local := localTime(t)
	return &local
}

func semanticClusterSampleDTOs(samples []semantic_search.ClusterSample) []req_res.SemanticClusterSample {
	dtos := []req_res.SemanticClusterSample{}
	for _, sample := range samples {
		dto := req_res.SemanticClusterSample{
			ID: sample.ID, DataType: sample.DataType, RelatedTime: localTime(sample.RelatedTime),
			Text: clipSemanticText(sample.Text.Text), Field: sample.Text.Field, Locator: sample.Text.Locator, CenterDistance: sample.CenterDistance,
		}
		if sample.SameTextCount > 1 {
			dto.SameTextCount = sample.SameTextCount
		}
		dtos = append(dtos, dto)
	}
	return dtos
}
