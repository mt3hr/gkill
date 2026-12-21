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
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleUpdateURLog はブックマークのKyouを更新します。
//
// POST /api/update_urlog（wrapAuthRepos）
// req_res.UpdateURLogRequest / req_res.UpdateURLogResponse
//
// ReGetURLogContentがtrueなら、保存前にサーバがURL先を取得し直して、説明・サムネイル・faviconを置き換えます
// （タイトルは空のときだけ埋めます）。取れなかった項目は、リクエストに入っている値のまま残します。
// 取得に失敗してもログに残すだけで、更新はそのまま続行します。
// 更新は追記です（同一IDに新しいUPDATE_TIMEのバージョンを足す）。TXIDが非nilならtempリポジトリに積むだけで、
// commit_txするまで実リポジトリには反映されません。対象IDが存在しない場合はerrorsに載せて返します。
// WantResponseKyouがtrueのときだけURLogとKyouを読み直して返します
// （読み直し先は実リポジトリなので、TXID指定時はtempに積んだ内容が載りません）。
func (g *GkillServerAPI) HandleUpdateURLog(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.UpdateURLogRequest{}
	response := &req_res.UpdateURLogResponse{}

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
			err = fmt.Errorf("error at parse update urlog response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse update urlog response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidUpdateURLogResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_URLOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse update urlog request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse update urlog request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidUpdateURLogRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_URLOG_MESSAGE"}),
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

	if request.ReGetURLogContent {
		var currentServerConfig *server_config.ServerConfig
		serverConfigs, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(r.Context())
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
		for _, serverConfig := range serverConfigs {
			if serverConfig.Device == device {
				currentServerConfig = serverConfig
				break
			}
		}
		if currentServerConfig == nil {
			err = fmt.Errorf("error at get serverConfig user id = %s device = %s: %w", userID, device, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get serverConfig user id", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetServerConfigError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_SERVER_CONFIG_MESSAGE"}),
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		applicationConfig, err := g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(r.Context(), userID, device)
		if err != nil || applicationConfig == nil {
			err = fmt.Errorf("error at get applicationConfig user id = %s device = %s: %w", userID, device, err)
			err = fmt.Errorf("try create application config user id = %s device = %s: %w", userID, device, err)
			slog.Log(r.Context(), gkill_log.Debug, "try create application config user id", "error", fmt.Sprintf("%q", err))

			defaultApplicationConfig := user_config.GetDefaultApplicationConfig(userID, device)
			_, err = g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.AddApplicationConfig(r.Context(), defaultApplicationConfig)

			if err != nil {
				gkillError := &message.GkillError{
					ErrorCode:    message.GetApplicationConfigError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
					Cause:        err,
				}
				response.Errors = append(response.Errors, gkillError)
				return
			}
			applicationConfig, err = g.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetApplicationConfig(r.Context(), userID, device)
			if err != nil || applicationConfig == nil {
				gkillError := &message.GkillError{
					ErrorCode:    message.GetApplicationConfigError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
					Cause:        err,
				}
				response.Errors = append(response.Errors, gkillError)
				return
			}
		}

		err = request.URLog.RefetchURLogField(currentServerConfig, applicationConfig)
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
	}

	gkillErrors, err := g.UsecaseCtx.UpdateURLog(r.Context(), repositories, userID, device, request.LocaleName, request.URLog, request.TXID)
	if err != nil {
		slog.Log(r.Context(), gkill_log.Debug, "error at update ur log", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.UpdateURLogError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_URLOG_MESSAGE"}),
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
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_URLOG_UPDATED_GET_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		response.UpdatedURLog = urlog
		kyou, err := repositories.URLogReps.GetKyou(r.Context(), request.URLog.ID, nil)
		if err != nil {
			err = fmt.Errorf("error at get urlog user id = %s device = %s id = %s: %w", userID, device, request.URLog.ID, err)
			slog.Log(r.Context(), gkill_log.Debug, "error at get urlog user id", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetURLogError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_URLOG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		response.UpdatedKyou = kyou
	}
	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.UpdateURLogSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_URLOG_MESSAGE"}),
	})
}
