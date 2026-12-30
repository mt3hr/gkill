package gkill_server_api

import (
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleStopSemanticCache は、ログイン中の利用者の意味検索用のデータを作るのを止めるよう頼みます。
//
// POST /api/stop_semantic_cache（wrapAuth）
// req_res.StopSemanticCacheRequest / req_res.StopSemanticCacheResponse
//
// 始め方（画面・毎日のタスク・手動の generate_semantic_cache）は問いません。すぐには終わらず、作る側が
// 次の報告（report_semantic_cache_run）で受け取り、計算し終えた分を送ってから終わります。動いていなければ何もせず成功します。
func (g *GkillServerAPI) HandleStopSemanticCache(w http.ResponseWriter, r *http.Request) {
	request := &req_res.StopSemanticCacheRequest{}
	response := &req_res.StopSemanticCacheResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_STOP_SEMANTIC_CACHE_MESSAGE", "FAILED_STOP_SEMANTIC_CACHE_MESSAGE"}, func(auth *AuthContext) error {
		semantic_search.StopRuns(auth.UserID)
		return nil
	})
}
