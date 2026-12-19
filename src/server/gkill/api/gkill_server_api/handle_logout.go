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

// HandleLogout は、SessionIDのログインセッションを削除します。
//
// POST /api/logout（wrapNoAuth）
// req_res.LogoutRequest / req_res.LogoutResponse
//
// SessionIDからアカウントを解決できたときだけ削除します
// （未認証で任意のsession_idを投げて他人のセッションを消せないようにするため）。
// 解決できなかった場合もエラーにはせず、成功として返します。
// CloseDatabase が true なら、セッション削除の前にそのユーザのリポジトリを閉じます。
func (g *GkillServerAPI) HandleLogout(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.LogoutRequest{}
	response := &req_res.LogoutResponse{}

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
			err = fmt.Errorf("error at parse logout request to json: %w", err)
			slog.Log(r.Context(), gkill_log.Error, "error at encode logout response", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.AccountInvalidLogoutResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGOUT_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse logout request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Warn, "logout request json decode failed", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountInvalidLogoutRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGOUT_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// セッションを解決できたときだけ削除する。
	// この確認が無いと、未認証で任意のsession_idを投げるだけで他人のセッションを消せてしまう。
	//
	// ただし解決できなかった場合もレスポンスは成功のまま返す。
	// ログアウトはべき等であってほしいし、session_idが有効だったかどうかを
	// 応答から読み取れるようにもしたくない。
	// (期限切れのセッションでログアウトを押した利用者が、エラーで手詰まりになるのも避けたい)
	account, _, err := g.getAccountFromSessionID(r.Context(), request.SessionID, request.LocaleName)
	if account == nil || err != nil {
		if err != nil {
			err = fmt.Errorf("error account from session: %w", err)
			slog.Log(r.Context(), gkill_log.Warn, "logout: could not resolve account from session", "error", fmt.Sprintf("%q", err))
		}
		response.Messages = append(response.Messages, &message.GkillMessage{
			MessageCode: message.LogoutSuccessMessage,
			Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_LOGOUT_MESSAGE"}),
		})
		return
	}

	if request.CloseDatabase {
		device, err := g.GetDevice()
		if err != nil {
			err = fmt.Errorf("error at get device name: %w", err)
			slog.Log(r.Context(), gkill_log.Error, "error at get device name for logout", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetDeviceError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}

		_, err = g.GkillDAOManager.CloseUserRepositories(account.UserID, device)
		if err != nil {
			err = fmt.Errorf("error at close repository user id = %s device = %s: %w", account.UserID, device, err)
			slog.Log(r.Context(), gkill_log.Error, "error at close user repositories on logout", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.GetDeviceError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}

	ok, err := g.GkillDAOManager.ConfigDAOs.LoginSessionDAO.DeleteLoginSession(r.Context(), request.SessionID)
	if !ok || err != nil {
		if err != nil {
			err = fmt.Errorf("error at delete login session: %w", err)
			slog.Log(r.Context(), gkill_log.Error, "error at delete login session", "error", fmt.Sprintf("%q", err))
		}
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountLogoutInternalServerError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGOUT_INTERNAL_SERVER_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.LogoutSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_LOGOUT_MESSAGE"}),
	})
}
