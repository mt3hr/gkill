package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleUpdateServerConfigs は全端末分のサーバ設定を、送られてきた内容で置き換えます。
//
// POST /api/update_server_configs（wrapAuth）
// req_res.UpdateServerConfigsRequest / req_res.UpdateServerConfigsResponse
//
// 管理者でなければ弾きます。
// この端末でTLSを有効にする設定のときは、証明書ファイルと鍵ファイルが実在しなければエラーにします。
// 通知用のVAPID鍵が空の設定には、この時点で鍵を生成して埋めます。
// 設定を書き込めたときだけ、応答を書き終えたあとにHTTPサーバをシャットダウンします。
// 待ち受けは common.LaunchGkillServerAPI のループが開き直すので、新しい設定で起動し直されます。
// 書き込む前に断った要求（管理者でない・JSONの形が違う・証明書が無い）では止めません。
// 止めると、管理者でない利用者が失敗する要求を送るだけで、全員の接続が切れます。
func (g *GkillServerAPI) HandleUpdateServerConfigs(w http.ResponseWriter, r *http.Request) {
	isServerConfigWritten := false
	defer func() {
		if isServerConfigWritten {
			go g.ShutdownHTTPServer()
		}
	}()
	func() {
		w.Header().Set("Content-Type", "application/json")
		request := &req_res.UpdateServerConfigsRequest{}
		response := &req_res.UpdateServerConfigsResponse{}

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
				err = fmt.Errorf("error at parse update server config response to json: %w", err)
				slog.Log(r.Context(), gkill_log.Debug, "error at parse update server config response to json", "error", fmt.Sprintf("%q", err))
				gkillError := &message.GkillError{
					ErrorCode:    message.InvalidUpdateServerConfigResponseDataError,
					ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SETTINGS_MESSAGE"}),
					Cause:        err,
				}
				response.Errors = append(response.Errors, gkillError)
				return
			}
		}()

		err := json.NewDecoder(r.Body).Decode(request)
		if err != nil {
			err = fmt.Errorf("error at parse update server config request to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse update server config request to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidUpdateServerConfigRequestDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SETTINGS_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		auth := AuthFromContext(r.Context())
		userID := auth.UserID
		device := auth.Device

		// adminじゃなかったら弾く
		if !auth.Account.IsAdmin {
			err = fmt.Errorf("%s is not admin", userID)
			slog.Log(r.Context(), gkill_log.Debug, "error at errorf", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.AccountNotHasAdminError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "NO_ADMIN_PRIVILEGE_MESSAGE"}),
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		// TLS設定値がTRUEで設定されるとき、証明書ファイルが実在しない場合はエラー
		for _, serverConfig := range request.ServerConfigs {
			if serverConfig.EnableThisDevice {
				if !serverConfig.EnableTLS {
					continue
				}
				_, err := os.Stat(os.ExpandEnv(serverConfig.TLSCertFile))
				if err != nil {
					err = fmt.Errorf("not found tls cert file user id = %s device = %s: %w", userID, device, err)
					slog.Log(r.Context(), gkill_log.Debug, "not found tls cert file user id", "error", fmt.Sprintf("%q", err))
					gkillError := &message.GkillError{
						ErrorCode:    message.NotFoundTLSCertFileError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "CERT_FILE_NOT_CREATED_MESSAGE"}),
						Cause:        err,
					}
					response.Errors = append(response.Errors, gkillError)
					return
				}
				_, err = os.Stat(os.ExpandEnv(serverConfig.TLSKeyFile))
				if err != nil {
					err = fmt.Errorf("not found tls key file user id = %s device = %s: %w", userID, device, err)
					slog.Log(r.Context(), gkill_log.Debug, "not found tls key file user id", "error", fmt.Sprintf("%q", err))
					gkillError := &message.GkillError{
						ErrorCode:    message.NotFoundTLSCertFileError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "CERT_FILE_NOT_CREATED_MESSAGE"}),
						Cause:        err,
					}
					response.Errors = append(response.Errors, gkillError)
					return
				}
			}
		}

		// mi通知用キーが空のものは登録する
		for _, serverConfig := range request.ServerConfigs {
			if serverConfig.GkillNotificationPrivateKey == "" {
				serverConfig.GkillNotificationPrivateKey, serverConfig.GkillNotificationPublicKey, err = webpush.GenerateVAPIDKeys()
				if err != nil {
					err = fmt.Errorf("error at generate vapid keys: %w", err)

					slog.Log(r.Context(), gkill_log.Debug, "error at errorf", "error", fmt.Sprintf("%q", err))
					gkillError := &message.GkillError{
						ErrorCode:    message.GenerateVAPIDKeysError,
						ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "KEY_GENERATION_ERROR_MESSAGE"}),
						Cause:        err,
					}
					response.Errors = append(response.Errors, gkillError)
					return
				}
			}
		}

		// ServerConfigを更新する
		ok, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.DeleteWriteServerConfigs(r.Context(), request.ServerConfigs)
		if !ok || err != nil {
			if err != nil {
				err = fmt.Errorf("error at update server config user user id = %s device = %s: %w", userID, device, err)
				slog.Log(r.Context(), gkill_log.Error, "error at update server config", "error", fmt.Sprintf("%q", err))
			}
			gkillError := &message.GkillError{
				ErrorCode:    message.UpdateServerConfigError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SETTINGS_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		// この先で失敗しても、書き込んだ設定で起動し直す必要がある（DAO も閉じ始めている）
		isServerConfigWritten = true

		err = g.GkillDAOManager.Close()
		if err != nil {
			if err != nil {
				err = fmt.Errorf("error at close gkill dao manager: %w", err)
				slog.Log(r.Context(), gkill_log.Warn, "error at close gkill dao manager", "error", fmt.Sprintf("%q", err))
			}
			gkillError := &message.GkillError{
				ErrorCode:    message.UpdateServerConfigError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_SETTINGS_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
		response.Messages = append(response.Messages, &message.GkillMessage{
			MessageCode: message.UpdateServerConfigSuccessMessage,
			Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_SETTINGS_MESSAGE"}),
		})
		response.Messages = append(response.Messages, &message.GkillMessage{
			MessageCode: message.RebootingMessage,
			Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "JUST_A_MOMENT_MESSAGE"}),
		})
	}()
}
