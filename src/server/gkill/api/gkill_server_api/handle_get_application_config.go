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
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleGetApplicationConfig はログイン中の利用者・端末のアプリケーション設定を返します。
//
// POST /api/get_application_config（wrapAuth）
// req_res.GetApplicationConfigRequest / req_res.GetApplicationConfigResponse
//
// 設定がまだ無い利用者・端末の組み合わせでは、デフォルトの設定を作成してから返します。
// 応答にはDBに保存された設定だけでなく、実行時にしか決まらない値
// （管理者かどうか、ローカルアプリのセッションかどうか、バージョン情報、
// プライベートIP、ホスト名、ブックマークレット用セッションID）も詰めて返します。
// IPとホスト名の取得に失敗してもエラーにはせず、その項目を空のまま返します。
// GlobalIP は常に空です（外部サービスへの公開IP照会は 2026-08-30 に廃止）。
func (g *GkillServerAPI) HandleGetApplicationConfig(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.GetApplicationConfigRequest{}
	response := &req_res.GetApplicationConfigResponse{}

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
			err = fmt.Errorf("error at parse get applicationConfig response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse get applicationConfig response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidGetApplicationConfigResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse get applicationConfig request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse get applicationConfig request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidGetApplicationConfigRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	auth := AuthFromContext(r.Context())
	userID := auth.UserID
	device := auth.Device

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

	session, err := g.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(r.Context(), request.SessionID)
	if session == nil || err != nil {
		err = fmt.Errorf("error at get login session: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get login session", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetApplicationConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	sessions, err := g.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSessions(r.Context(), userID, device)
	if err != nil {
		err = fmt.Errorf("error at get login sessions: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get login sessions", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetApplicationConfigError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_APPLICATION_CONFIG_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	for _, session := range sessions {
		if session.ApplicationName == "urlog_bookmarklet" {
			applicationConfig.URLogBookmarkletSession = session.SessionID
			break
		}
	}

	privateIP, err := privateIPv4s()
	if err != nil {
		slog.Log(r.Context(), gkill_log.Debug, "error at get private ipv4 addresses", "error", fmt.Sprintf("%q", err))
	}
	privateIPStr := ""
	if len(privateIP) != 0 {
		privateIPStr = privateIP[0].String()
	}

	version, err := api.GetVersion()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetDeviceError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	applicationConfig.AccountIsAdmin = auth.Account.IsAdmin
	applicationConfig.SessionIsLocal = isLocalAppRequest(session, r)
	applicationConfig.IsSemanticSearchAvailable = semantic_search.IsAvailable()
	applicationConfig.IsSimilarSearchAvailable = semantic_search.IsSimilarAvailable(auth.UserID)
	applicationConfig.DefaultSemanticMinScore = semantic_search.DefaultMinScore
	response.ApplicationConfig = applicationConfig

	response.ApplicationConfig.UserID = userID
	response.ApplicationConfig.Device = device
	response.ApplicationConfig.UserIsAdmin = auth.Account.IsAdmin
	response.ApplicationConfig.CacheClearCountLimit = gkill_options.CacheClearCountLimit
	// GlobalIP は空のまま返す。以前は設定取得のたびに外部サービスへ公開IPを問い合わせていたが、
	// 取得値を読む画面が1つも無く、README の外部通信の説明にも載らない暗黙の外向き通信
	// だったため廃止した（指摘 F-005）。互換のためフィールド自体は残す。
	response.ApplicationConfig.GlobalIP = ""
	response.ApplicationConfig.PrivateIP = privateIPStr

	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(r.Context(), device)
	if err != nil {
		slog.Log(r.Context(), gkill_log.Warn, "error at get server config for application config", "error", fmt.Sprintf("%q", err))
	}
	if serverConfig != nil {
		response.ApplicationConfig.LanHostname = serverConfig.LanHostname
		response.ApplicationConfig.GlobalHostname = serverConfig.GlobalHostname
		response.ApplicationConfig.ServerPortSuffix = gkill_options.ServerAddressPortSuffix(serverConfig.Address)
		response.ApplicationConfig.ServerEnableTLS = serverConfig.EnableTLS && !gkill_options.DisableTLSForce
	}
	response.ApplicationConfig.Version = version.Version
	response.ApplicationConfig.BuildTime = version.BuildTime
	response.ApplicationConfig.CommitHash = version.CommitHash

	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.GetApplicationConfigSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_GET_APPLICATION_CONFIG_MESSAGE"}),
	})
}
