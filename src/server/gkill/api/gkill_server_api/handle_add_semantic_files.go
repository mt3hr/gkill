package gkill_server_api

import (
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// HandleAddSemanticFiles は、ファイルの中身を調べた結果（場所と見分け）をキャッシュへ保存し、ベクトルのまだ無いものを返します。
//
// POST /api/add_semantic_files（wrapAuthRepos）
// req_res.AddSemanticFilesRequest / req_res.AddSemanticFilesResponse
//
// generate_semantic_cache だけが使います。記録にもファイルにも触りません。
// ベクトルを送る前に止まっても、次に get_semantic_pending_files が同じファイルを返すので、続きから作れます。
func (g *GkillServerAPI) HandleAddSemanticFiles(w http.ResponseWriter, r *http.Request) {
	request := &req_res.AddSemanticFilesRequest{}
	response := &req_res.AddSemanticFilesResponse{}
	serveSemantic(w, r, request, response, &request.LocaleName, semanticResponse{&response.Messages, &response.Errors, "SUCCESS_UPDATE_SEMANTIC_CACHE_MESSAGE", "FAILED_UPDATE_SEMANTIC_CACHE_MESSAGE"}, func(auth *AuthContext) error {
		files := make([]semantic_search.ExtractedFile, 0, len(request.Files))
		for _, file := range request.Files {
			extracted := semantic_search.ExtractedFile{
				ID: file.ID, Kind: semantic_search.FileKind(file.Kind), Size: file.Size, ModTime: file.ModTime, Status: semantic_search.FileStatus(file.Status),
			}
			for _, segment := range file.Segments {
				extracted.Segments = append(extracted.Segments, semantic_search.FileSegment{
					Target: semantic_search.Target(segment.Target), Key: segment.Key, Locator: segment.Locator, Excerpt: segment.Excerpt,
				})
			}
			files = append(files, extracted)
		}
		missing, err := semantic_search.AddFiles(auth.UserID, files)
		if err != nil {
			return err
		}
		response.MissingKeys = missing
		return nil
	})
}
