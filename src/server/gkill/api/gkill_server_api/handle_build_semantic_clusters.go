package gkill_server_api

import (
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleBuildSemanticClusters は、意味検索の概念の分類を作ります。前に作ってからあまり変わっていなければ、作り直しません。
//
// POST /api/build_semantic_clusters（wrapAuthRepos）
// req_res.BuildSemanticClustersRequest / req_res.BuildSemanticClustersResponse
//
// 終わるまで応答を返しません（記録が多いと数分かかる）。作るあいだも検索は使えます。
func (g *GkillServerAPI) HandleBuildSemanticClusters(w http.ResponseWriter, r *http.Request) {
	request := &req_res.BuildSemanticClustersRequest{}
	response := &req_res.BuildSemanticClustersResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_UPDATE_SEMANTIC_CACHE_MESSAGE", "FAILED_UPDATE_SEMANTIC_CACHE_MESSAGE"}, func(auth *AuthContext) error {
		result, err := semantic_search.BuildClusters(r.Context(), auth.UserID, auth.Repositories, request.Force)
		if err != nil {
			return err
		}
		response.IsBuilt, response.ClusterCount, response.TopCount = result.IsBuilt, result.ClusterCount, result.TopCount
		response.TextCount, response.ImageCount = result.TextCount, result.ImageCount
		return nil
	})
}
