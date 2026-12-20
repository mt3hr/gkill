package gkill_server_api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleAddSemanticVectors は、計算された意味検索用のデータ（ベクトル）をキャッシュへ保存します。
//
// POST /api/add_semantic_vectors（wrapAuthRepos）
// req_res.AddSemanticVectorsRequest / req_res.AddSemanticVectorsResponse
//
// generate_semantic_cache だけが使います。保存先はログインしている利用者のキャッシュ（caches/semantic_cache）で、
// 記録には触りません。すでにある文のものは飛ばすので、同じものを2回送っても構いません。
func (g *GkillServerAPI) HandleAddSemanticVectors(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.AddSemanticVectorsRequest{}
	response := &req_res.AddSemanticVectorsResponse{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	addError := func(errorCode string, err error) {
		slog.Log(r.Context(), gkill_log.Debug, "error at add semantic vectors", "error", fmt.Sprintf("%q", err))
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    errorCode,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SEMANTIC_CACHE_MESSAGE"}),
			Cause:        err,
		})
	}
	defer func() {
		writeErrorStatus(r.Context(), w, response.Errors)
		if err := json.NewEncoder(w).Encode(response); err != nil {
			addError(message.InvalidAddSemanticVectorsResponseDataError, err)
		}
	}()

	if err := json.NewDecoder(r.Body).Decode(request); err != nil {
		addError(message.InvalidAddSemanticVectorsRequestDataError, err)
		return
	}

	vectors := make(map[string][]float32, len(request.Vectors))
	for _, v := range request.Vectors {
		vector, err := semantic_search.DecodeVector(v.Vector)
		if err != nil {
			addError(message.InvalidAddSemanticVectorsRequestDataError, err)
			return
		}
		vectors[v.Key] = vector
	}

	err := semantic_search.AddVectors(AuthFromContext(r.Context()).UserID, request.ModelVersion, vectors)
	switch {
	case errors.Is(err, semantic_search.ErrDisabled):
		addError(message.SemanticSearchDisabledError, err)
		return
	case errors.Is(err, semantic_search.ErrModelVersionMismatch):
		addError(message.SemanticModelMismatchError, err)
		return
	case errors.Is(err, semantic_search.ErrInvalidVector):
		addError(message.InvalidAddSemanticVectorsRequestDataError, err)
		return
	case err != nil:
		addError(message.AddSemanticVectorsError, err)
		return
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.AddSemanticVectorsSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_SEMANTIC_CACHE_MESSAGE"}),
	})
}
