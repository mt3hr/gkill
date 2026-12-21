package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleGetDeleteKyouCascadeTargets は、記録を削除するといっしょに消えるもの（タグ・テキスト・通知・リポスト・リポストタスク）を返します。
//
// POST /api/get_delete_kyou_cascade_targets（wrapAuthRepos）
// req_res.GetDeleteKyouCascadeTargetsRequest / req_res.GetDeleteKyouCascadeTargetsResponse
//
// 読むだけで、何も消しません。削除の確認画面が、消す前に範囲を見せるために使います（ADR-0721）。
// 断る条件とエラーコードは /api/delete_kyou_cascade と同じです。
func (g *GkillServerAPI) HandleGetDeleteKyouCascadeTargets(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.GetDeleteKyouCascadeTargetsRequest{}
	response := &req_res.GetDeleteKyouCascadeTargetsResponse{}

	defer func() {
		err := r.Body.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close request body", "error", fmt.Sprintf("%q", err))
		}
	}()
	defer func() {
		writeErrorStatus(r.Context(), w, response.Errors)
		err := json.NewEncoder(w).Encode(response)
		if err != nil {
			err = fmt.Errorf("error at parse get delete kyou cascade targets response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse get delete kyou cascade targets response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidDeleteKyouCascadeResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_DELETE_KYOU_TARGETS_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse get delete kyou cascade targets request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse get delete kyou cascade targets request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidDeleteKyouCascadeRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_DELETE_KYOU_TARGETS_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// ミドルウェアで設定された認証情報を取得
	auth := AuthFromContext(r.Context())
	userID := auth.UserID
	device := auth.Device
	repositories := auth.Repositories

	targets, gkillErrors := g.UsecaseCtx.FindDeleteKyouCascadeTargets(r.Context(), repositories, userID, device, request.LocaleName, request.TargetID, request.DataType)
	if len(gkillErrors) > 0 {
		// 探索は削除と同じ関数なので、文言が「削除に失敗しました」になっている。ここでは何も消していないので差し替える
		for _, gkillError := range gkillErrors {
			gkillError.ErrorMessage = api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_DELETE_KYOU_TARGETS_MESSAGE"})
		}
		response.Errors = append(response.Errors, gkillErrors...)
		return
	}

	response.Targets = make([]*req_res.DeleteTargetRecord, 0, len(targets))
	for _, target := range targets {
		response.Targets = append(response.Targets, &req_res.DeleteTargetRecord{ID: target.ID, DataType: target.DataType, Label: target.Label})
	}
}
