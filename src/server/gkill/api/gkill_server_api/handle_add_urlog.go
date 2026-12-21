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
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleAddURLog はブックマーク（URLog）を1件追加します。
//
// POST /api/add_urlog（wrapAuthRepos）
// req_res.AddURLogRequest / req_res.AddURLogResponse
//
// 登録前にFillURLogFieldSkippingを呼び、サーバ側からURL先を実際に取得して空のTitle・
// Description・Favicon・Thumbnailを埋める。ブックマークレットやWeb Share TargetからはURLしか
// 送られてこないため。取得に失敗してもログに残すだけで、埋まらないまま登録を続ける。
// SkipFetchMetadata / SkipFetchFavicon で外向き取得を項目別に抑止できる
// （ID・RelatedTimeの補完は抑止と無関係に必ず行う）。
//
// TXIDがnilなら書き込み用リポジトリへ確定登録し、非nilならそのトランザクションの
// 一時リポジトリへ積む（commit_txするまで検索には出ない）。
// 同じIDのURLogが既にある場合は追加せず、AlreadyExistURLogErrorをerrorsに積んで返す。
// WantResponseKyouがtrueのときだけ、登録後にリポジトリから読み直してAddedURLogとAddedKyouを返す
// （TXID指定時は一時リポジトリにしか無いためどちらもnilになる）。
func (g *GkillServerAPI) HandleAddURLog(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.AddURLogRequest{}
	response := &req_res.AddURLogResponse{}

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
			err = fmt.Errorf("error at parse add urlog response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse add urlog response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidAddURLogResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_URLOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse add urlog request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse add urlog request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidAddURLogRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_URLOG_MESSAGE"}),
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

	// applicationConfigを取得
	applicationConfig, err := g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(r.Context(), userID, device)
	if err != nil {
		err = fmt.Errorf("error at get applicationConfig user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get applicationConfig user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetApplicationConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// serverConfigを取得
	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(r.Context(), device)
	if err != nil {
		err = fmt.Errorf("error at get serverConfig user id = %s device = %s: %w", userID, device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get serverConfig user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetServerConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_SERVER_CONFIG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	err = request.URLog.FillURLogFieldSkipping(serverConfig, applicationConfig, request.SkipFetchMetadata, request.SkipFetchFavicon)
	if err != nil {
		if errors.Is(err, reps.ErrURLogPageNotFetched) {
			// 保存はそのまま続ける。取得できなかったことだけを利用者へ伝える（詳しい原因は取得側が debug で残す）
			response.Messages = append(response.Messages, &message.GkillMessage{
				MessageCode: message.URLogPageNotFetchedWarningMessage,
				Level:       message.MessageLevelWarning,
				Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "URLOG_PAGE_NOT_FETCHED_MESSAGE"}),
			})
		} else {
			slog.Log(r.Context(), gkill_log.Warn, "error at fill urlog field", "error", fmt.Sprintf("%q", err))
		}
	}

	gkillErrors, err := g.UsecaseCtx.AddURLog(r.Context(), repositories, userID, device, request.LocaleName, request.URLog, request.TXID)
	if err != nil {
		slog.Log(r.Context(), gkill_log.Debug, "error at add ur log", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AddURLogError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_URLOG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	if len(gkillErrors) > 0 {
		response.Errors = append(response.Errors, gkillErrors...)
		return
	}

	if request.WantResponseKyou {
		urlog, err := repositories.URLogReps.GetURLog(r.Context(), request.URLog.ID, nil)
		if err != nil {
			err = fmt.Errorf("error at get urlog user id = %s device = %s id = %s: %w", userID, device, request.URLog.ID, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get urlog user id", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetURLogError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_URLOG_ADDED_GET_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		response.AddedURLog = urlog

		kyou, err := repositories.URLogReps.GetKyou(r.Context(), request.URLog.ID, nil)
		if err != nil {
			err = fmt.Errorf("error at get urlog user id = %s device = %s id = %s: %w", userID, device, request.URLog.ID, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get urlog user id", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetURLogError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ADD_URLOG_ADDED_GET_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		response.AddedKyou = kyou
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.AddURLogSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_ADD_URLOG_MESSAGE"}),
	})
}
