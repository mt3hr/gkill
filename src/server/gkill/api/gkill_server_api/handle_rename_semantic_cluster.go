package gkill_server_api

import (
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleRenameSemanticCluster は、意味検索の概念に名前を付けます。記録やタグは変えません（名前は意味検索のキャッシュに置きます。ADR-0124）。
//
// POST /api/rename_semantic_cluster（wrapAuthRepos）
// req_res.RenameSemanticClusterRequest / req_res.RenameSemanticClusterResponse
func (g *GkillServerAPI) HandleRenameSemanticCluster(w http.ResponseWriter, r *http.Request) {
	request := &req_res.RenameSemanticClusterRequest{}
	response := &req_res.RenameSemanticClusterResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_RENAME_SEMANTIC_CLUSTER_MESSAGE", "FAILED_RENAME_SEMANTIC_CLUSTER_MESSAGE"}, func(auth *AuthContext) error {
		return semantic_search.RenameCluster(r.Context(), auth.UserID, request.ID, request.Name)
	})
}
