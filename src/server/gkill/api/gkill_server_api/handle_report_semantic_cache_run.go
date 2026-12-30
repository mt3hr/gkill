package gkill_server_api

import (
	"fmt"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// maxSemanticRunIDLength は実行 ID の長さの上限（作る側は UUID を使う）。
const maxSemanticRunIDLength = 64

// HandleReportSemanticCacheRun は、意味検索用のデータを作っているプロセスからの「動いている」「終わった」という報告を受け取り、
// やめるかどうかを返します。
//
// POST /api/report_semantic_cache_run（wrapAuth）
// req_res.ReportSemanticCacheRunRequest / req_res.ReportSemanticCacheRunResponse
//
// generate_semantic_cache だけが使います（semantic_search.RunReportInterval ごと）。
func (g *GkillServerAPI) HandleReportSemanticCacheRun(w http.ResponseWriter, r *http.Request) {
	request := &req_res.ReportSemanticCacheRunRequest{}
	response := &req_res.ReportSemanticCacheRunResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_GET_SEMANTIC_INFO_MESSAGE", "FAILED_GET_SEMANTIC_INFO_MESSAGE"}, func(auth *AuthContext) error {
		if request.RunID == "" || len(request.RunID) > maxSemanticRunIDLength {
			return fmt.Errorf("%w: run_id is empty or too long", errInvalidSemanticRequest)
		}
		if request.IsFinished {
			semantic_search.FinishRun(auth.UserID, request.RunID)
			return nil
		}
		if !semantic_search.IsEnabled() {
			return semantic_search.ErrDisabled
		}
		reply := semantic_search.ReportRun(auth.UserID, request.RunID, request.IsExclusive)
		response.IsStopRequested, response.IsAnotherRunActive = reply.IsStopRequested, reply.IsAnotherRunActive
		return nil
	})
}
