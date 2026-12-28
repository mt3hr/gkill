package gkill_server_api

import (
	"errors"
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleGetSemanticPendingFiles は、意味検索のために中身を調べる必要のあるファイルを、新しい記録のものから返します。
//
// POST /api/get_semantic_pending_files（wrapAuthRepos）
// req_res.GetSemanticPendingFilesRequest / req_res.GetSemanticPendingFilesResponse
//
// generate_semantic_cache だけが使います。ファイルの場所を返すので、同じ PC から直接来た要求にしか応えません
// （中身を読んで計算するのは、あちらのプロセスです）。
func (g *GkillServerAPI) HandleGetSemanticPendingFiles(w http.ResponseWriter, r *http.Request) {
	request := &req_res.GetSemanticPendingFilesRequest{}
	response := &req_res.GetSemanticPendingFilesResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_UPDATE_SEMANTIC_CACHE_MESSAGE", "FAILED_UPDATE_SEMANTIC_CACHE_MESSAGE"}, func(auth *AuthContext) error {
		if !isTrustedLocalRequest(r) {
			return errors.Join(errInvalidSemanticRequest, errors.New("only requests from the same computer are accepted"))
		}
		if !semantic_search.IsEnabled() {
			return semantic_search.ErrDisabled
		}
		kind, err := semantic_search.ParseFileKind(request.Kind)
		if err != nil {
			return err
		}
		options := semantic_search.PendingFilesOptions{Kind: kind, RetryFailed: request.RetryFailed, Limit: min(request.Limit, maxSemanticPendingFiles)}
		if options.Limit <= 0 {
			options.Limit = defaultSemanticPendingFiles
		}
		if request.CountOnly {
			options.Limit = 0
		}
		if request.RecentDays > 0 {
			options.Since = time.Now().AddDate(0, 0, -request.RecentDays)
		}
		if request.Query != nil {
			query := *request.Query
			query.ClearResultOptions()
			if options.Kyous, err = g.findKyousForSemantic(r.Context(), auth, &query); err != nil {
				return err
			}
		}
		pending, count, err := semantic_search.PendingFiles(r.Context(), auth.UserID, auth.Repositories, options)
		if err != nil {
			return err
		}
		response.TotalCount, response.AllCount = count.Pending, count.All
		response.ImageModelVersion, _ = semantic_search.ImageModelVersion()
		response.Files = make([]req_res.SemanticPendingFile, 0, len(pending))
		for _, file := range pending {
			response.Files = append(response.Files, req_res.SemanticPendingFile{ID: file.ID, Path: file.Path, Size: file.Size, ModTime: file.ModTime})
		}
		return nil
	})
}

// defaultSemanticPendingFiles と maxSemanticPendingFiles は1回に返すファイルの数。
const (
	defaultSemanticPendingFiles = 500
	maxSemanticPendingFiles     = 5000
)
