package gkill_server_api

import (
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleGetSemanticStatus は、意味検索の様子（モデル・作ったデータの数・残り・失敗したファイル）を返します。
//
// POST /api/get_semantic_status（wrapAuthRepos）
// req_res.GetSemanticStatusRequest / req_res.GetSemanticStatusResponse
//
// 記録は調べず、前に数えた値とキャッシュだけから作るので、管理画面を開くたびに呼んでも重くありません。
func (g *GkillServerAPI) HandleGetSemanticStatus(w http.ResponseWriter, r *http.Request) {
	request := &req_res.GetSemanticStatusRequest{}
	response := &req_res.GetSemanticStatusResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_GET_SEMANTIC_INFO_MESSAGE", "FAILED_GET_SEMANTIC_INFO_MESSAGE"}, func(auth *AuthContext) error {
		status, err := semantic_search.StatusOfUser(r.Context(), auth.UserID)
		if err != nil {
			return err
		}
		response.IsEnabled = status.IsEnabled
		response.ModelVersion, response.ImageModelVersion = status.ModelVersion, status.ImageModelVersion
		response.PreparedTexts, response.PreparedImages = status.TextVectors, status.ImageVectors
		response.CacheBytes = status.CacheBytes
		response.Files = map[string]int{}
		for fileStatus, count := range status.Files {
			response.Files[string(fileStatus)] = count
		}
		response.FailedFiles = []req_res.SemanticFailedFile{}
		for _, file := range status.FailedFiles {
			response.FailedFiles = append(response.FailedFiles, req_res.SemanticFailedFile{ID: file.ID, Status: string(file.Status)})
		}
		runState, isLastRunFailed := semantic_search.RunStatusOf(auth.UserID)
		response.RunState, response.IsLastRunFailed = string(runState), isLastRunFailed
		response.CanStart = status.ModelVersion != "" && runState == semantic_search.RunStateIdle
		now := time.Now()
		response.Works = []req_res.SemanticWork{}
		for _, kind := range semantic_search.WorkKinds {
			work, exist := status.Works[kind]
			if !exist {
				continue
			}
			response.Works = append(response.Works, req_res.SemanticWork{
				Kind: string(kind), RemainingCount: work.Remaining(), TotalCount: work.Total, IsCounting: work.IsCounting, CountedAt: work.CountedAt,
				// 最後にデータが増えた日時だけで決めると、止めた後もしばらく作成中と出る
				IsRunning:        runState != semantic_search.RunStateIdle && work.IsRunning(now),
				RemainingSeconds: int64(work.SecondsPerItem * float64(work.Remaining())),
			})
		}
		return nil
	})
}
