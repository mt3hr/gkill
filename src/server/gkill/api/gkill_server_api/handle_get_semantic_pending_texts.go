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
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// defaultSemanticPendingTexts と maxSemanticPendingTexts は1回に返す文の数。
// 1つの文の計算に十分の一秒ほどかかるので、数千件あれば受け取りに来る間隔は数分になる。
const (
	defaultSemanticPendingTexts = 2000
	maxSemanticPendingTexts     = 5000
)

// HandleGetSemanticPendingTexts は、意味検索用のデータが未作成の文を新しい記録のものから返します。
//
// POST /api/get_semantic_pending_texts（wrapAuthRepos）
// req_res.GetSemanticPendingTextsRequest / req_res.GetSemanticPendingTextsResponse
//
// generate_semantic_cache だけが使います。計算は重いので、サーバの中ではせず、あちらのプロセスに任せます。
// Query は add_tag のルールと同じ検索条件で、null なら全部の記録が対象です。
func (g *GkillServerAPI) HandleGetSemanticPendingTexts(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.GetSemanticPendingTextsRequest{}
	response := &req_res.GetSemanticPendingTextsResponse{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	addError := func(errorCode string, err error) {
		slog.Log(r.Context(), gkill_log.Debug, "error at get semantic pending texts", "error", fmt.Sprintf("%q", err))
		response.Errors = append(response.Errors, &message.GkillError{
			ErrorCode:    errorCode,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SEMANTIC_CACHE_MESSAGE"}),
			Cause:        err,
		})
	}
	defer func() {
		writeErrorStatus(r.Context(), w, response.Errors)
		if err := json.NewEncoder(w).Encode(response); err != nil {
			addError(message.InvalidGetSemanticPendingTextsResponseDataError, err)
		}
	}()

	if err := json.NewDecoder(r.Body).Decode(request); err != nil {
		addError(message.InvalidGetSemanticPendingTextsRequestDataError, err)
		return
	}

	auth := AuthFromContext(r.Context())
	if !semantic_search.IsEnabled() {
		addError(message.SemanticSearchDisabledError, semantic_search.ErrDisabled)
		return
	}
	isBridge := semantic_search.IsBridgeModelVersion(request.ModelVersion)
	if current, ok := semantic_search.ModelVersion(); !isBridge && (!ok || current != request.ModelVersion) {
		addError(message.SemanticModelMismatchError, semantic_search.ErrModelVersionMismatch)
		return
	}

	var kyous []reps.Kyou
	if isBridge {
		// 概念の代表の文は、利用者の全部の記録から選ぶ。片付けも PendingBridgeTexts がする
	} else if request.Query != nil {
		query := *request.Query
		query.OnlyLatestData = true
		query.UpdateCache = false
		query.ClearResultOptions()
		found, gkillErrors, err := g.FindFilter.FindKyous(r.Context(), auth.UserID, auth.Device, g.GkillDAOManager, &query)
		if len(gkillErrors) != 0 && err == nil {
			err = errors.New("error at find kyous for semantic pending texts")
		}
		if err != nil {
			response.Errors = append(response.Errors, gkillErrors...)
			addError(message.GetSemanticPendingTextsError, err)
			return
		}
		// nil は「全部の記録」の意味なので、0件でも nil にしない
		kyous = append([]reps.Kyou{}, found...)
	} else if request.RemoveUnused {
		removed, err := semantic_search.RemoveUnused(r.Context(), auth.UserID, auth.Repositories)
		if err != nil {
			addError(message.GetSemanticPendingTextsError, err)
			return
		}
		response.RemovedCount = removed
	}

	limit := min(request.Limit, maxSemanticPendingTexts)
	if limit <= 0 {
		limit = defaultSemanticPendingTexts
	}
	var pending []semantic_search.PendingText
	var total int
	var err error
	if isBridge {
		pending, total, err = semantic_search.PendingBridgeTexts(r.Context(), auth.UserID, auth.Repositories, request.ModelVersion, limit)
	} else {
		pending, total, err = semantic_search.PendingTexts(r.Context(), auth.UserID, auth.Repositories, request.ModelVersion, kyous, limit)
	}
	if err != nil {
		addError(message.GetSemanticPendingTextsError, err)
		return
	}
	response.TotalCount = total
	response.Texts = make([]req_res.SemanticPendingText, 0, len(pending))
	for _, text := range pending {
		response.Texts = append(response.Texts, req_res.SemanticPendingText{Key: text.Key, Text: text.Text})
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.GetSemanticPendingTextsSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_SEMANTIC_CACHE_MESSAGE"}),
	})
}
