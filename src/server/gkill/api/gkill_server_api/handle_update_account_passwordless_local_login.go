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

// HandleUpdateAccountPasswordlessLocalLogin は対象アカウントの「同じ PC ならパスワード不要」のフラグを付け外しします。
//
// POST /api/update_account_passwordless_local_login（wrapAuth）
// req_res.UpdateAccountPasswordlessLocalLoginRequest / req_res.UpdateAccountPasswordlessLocalLoginResponse
//
// 管理者でなければ弾きます（ADR-0715）。書き換えるのはフラグだけで、ほかの欄は GetAccount で取った値をそのまま書き戻します
// （欄を1つずつ組み直さないので、あとで欄が増えてもコピーのし忘れが起きない）。
func (g *GkillServerAPI) HandleUpdateAccountPasswordlessLocalLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.UpdateAccountPasswordlessLocalLoginRequest{}
	response := &req_res.UpdateAccountPasswordlessLocalLoginResponse{}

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
			err = fmt.Errorf("error at parse update account passwordless local login response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse update account passwordless local login response to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidUpdateAccountPasswordlessLocalLoginResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse update account passwordless local login request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse update account passwordless local login request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidUpdateAccountPasswordlessLocalLoginRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	auth := AuthFromContext(r.Context())
	if !auth.Account.IsAdmin {
		err = fmt.Errorf("account not has admin user id = %s", auth.Account.UserID)
		slog.Log(r.Context(), gkill_log.Debug, "account not has admin user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountNotHasAdminError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_NO_AUTH_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	targetAccount, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(r.Context(), request.TargetUserID)
	if err != nil {
		err = fmt.Errorf("error at get account user id = %s: %w", request.TargetUserID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get account user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetAccountError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	// GetAccount は「見つからなかった」をerrorではなくnilで返す
	if targetAccount == nil {
		err = fmt.Errorf("error at account not found user id = %s", request.TargetUserID)
		slog.Log(r.Context(), gkill_log.Debug, "error at account not found user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.TargetAccountNotFoundError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	targetAccount.AllowPasswordlessLocalLogin = request.Allow
	ok, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(r.Context(), targetAccount)
	if !ok || err != nil {
		if err != nil {
			err = fmt.Errorf("error at update account passwordless local login user id = %s: %w", request.TargetUserID, err)
			slog.Log(r.Context(), gkill_log.Error, "error at update account passwordless local login", "error", fmt.Sprintf("%q", err))
		}
		gkillError := &message.GkillError{
			ErrorCode:    message.UpdateAccountPasswordlessLocalLoginError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.UpdateAccountPasswordlessLocalLoginSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_UPDATE_ACCOUNT_PASSWORDLESS_LOCAL_LOGIN_MESSAGE"}),
	})
}
