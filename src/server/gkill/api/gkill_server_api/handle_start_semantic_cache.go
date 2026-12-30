package gkill_server_api

import (
	"fmt"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleStartSemanticCache は、ログイン中の利用者の意味検索用のデータを、別のプロセスで作り始めます。
//
// POST /api/start_semantic_cache（wrapAuth）
// req_res.StartSemanticCacheRequest / req_res.StartSemanticCacheResponse
//
// 誰の分を作るかはセッションで決め、要求では受け取りません。同じ利用者の分をもう作っているときと、
// 画面から始めた別の利用者の分を作っているときは 409 です（ADR-0137）。
func (g *GkillServerAPI) HandleStartSemanticCache(w http.ResponseWriter, r *http.Request) {
	request := &req_res.StartSemanticCacheRequest{}
	response := &req_res.StartSemanticCacheResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_START_SEMANTIC_CACHE_MESSAGE", "FAILED_START_SEMANTIC_CACHE_MESSAGE"}, func(auth *AuthContext) error {
		if !semantic_search.IsEnabled() {
			return semantic_search.ErrDisabled
		}
		if !semantic_search.IsAvailable() {
			return fmt.Errorf("%w: the model is not installed", semantic_search.ErrModelVersionMismatch)
		}
		return startSemanticCache(auth.UserID)
	})
}
