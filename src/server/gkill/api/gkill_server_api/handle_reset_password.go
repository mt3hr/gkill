package gkill_server_api

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleResetPassword は、対象アカウントのパスワードを消してリセットトークンを発行します。
//
// POST /api/reset_password（wrapNoAuth）
// req_res.ResetPasswordRequest / req_res.ResetPasswordResponse
//
// 実行者はSessionIDから解決し、IsAdmin でなければ弾きます。
// 対象アカウント (TargetUserID) はPasswordHashがnilになり、
// リセットトークンと期限 (account.PasswordResetTokenTTL) が設定された状態になるので、
// HandleSetNewPassword で新しいパスワードを設定するまでログインできなくなります。
// PasswordResetPathWithoutHost には発行したトークンそのものが入ります。
func (g *GkillServerAPI) HandleResetPassword(w http.ResponseWriter, r *http.Request) {

	w.Header().Set("Content-Type", "application/json")
	request := &req_res.ResetPasswordRequest{}
	response := &req_res.ResetPasswordResponse{}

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
			err = fmt.Errorf("error at parse reset password to json: %w", err)
			slog.Log(r.Context(), gkill_log.Debug, "error at parse reset password to json", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.AccountInvalidResetPasswordResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse reset password request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at parse reset password request to json", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountInvalidResetPasswordRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// パスワードリセット操作をしたユーザを特定する。
	//
	// LoginSessionDAO.GetLoginSession を直接呼ぶと、セッションIDが一致するかしか見ない。
	// getAccountFromSessionID を通すことで、他のエンドポイントと同じく
	//   - セッションの有効期限切れ
	//   - ApplicationName の不一致（urlog_bookmarklet 用セッションでの実行）
	//   - アカウントが無効化済み (IsEnable == false)
	// を弾ける。ブックマークレット用セッションはURLのクエリ文字列に載って
	// ブラウザ履歴やブックマーク同期に残る値なので、それで任意アカウントの
	// パスワードをリセットできる状態は塞いでおく必要がある。
	requesterAccount, gkillError, err := g.getAccountFromSessionID(r.Context(), request.SessionID, request.LocaleName)
	if requesterAccount == nil || err != nil {
		if err != nil {
			err = fmt.Errorf("error at get account from session: %w", err)
			slog.Log(r.Context(), gkill_log.Warn, "error at get account from session", "error", fmt.Sprintf("%q", err))
		}
		if gkillError == nil {
			gkillError = &message.GkillError{
				ErrorCode:    message.AccountSessionNotFoundError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
				Cause:        err,
			}
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 管理者権限がなければ弾く
	if !requesterAccount.IsAdmin {
		err = fmt.Errorf("account not has admin user id = %s", requesterAccount.UserID)
		slog.Log(r.Context(), gkill_log.Debug, "account not has admin user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountNotHasAdminError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_NO_AUTH_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 対象のアカウント情報を取得して更新
	targetAccount, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(r.Context(), request.TargetUserID)
	if err != nil {
		err = fmt.Errorf("error at get account user id = %s: %w", request.TargetUserID, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get account user id", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.GetAccountError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}
	if targetAccount == nil {
		gkillError := &message.GkillError{
			ErrorCode:    message.TargetAccountNotFoundError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	passwordResetToken := GenerateNewID()
	passwordResetTokenExpiration := time.Now().Add(account.PasswordResetTokenTTL)
	updateTargetAccount := &account.Account{
		UserID:                       targetAccount.UserID,
		IsAdmin:                      targetAccount.IsAdmin,
		IsEnable:                     targetAccount.IsEnable,
		PasswordHash:                 nil,
		PasswordResetToken:           &passwordResetToken,
		PasswordResetTokenExpiration: &passwordResetTokenExpiration,
		// コピーし忘れると、パスワードの再発行で、エラーも出ずにフラグが消える（account.Account の欄のコメント）
		AllowPasswordlessLocalLogin: targetAccount.AllowPasswordlessLocalLogin,
	}
	ok, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(r.Context(), updateTargetAccount)
	if !ok || err != nil {
		if err != nil {
			err = fmt.Errorf("error at update account user id = %s: %w", request.TargetUserID, err)
			slog.Log(r.Context(), gkill_log.Error, "error at update account", "error", fmt.Sprintf("%q", err))
		}
		gkillError := &message.GkillError{
			ErrorCode:    message.AccountInfoUpdateError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_PASSWORD_RESET_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	response.Messages = append(response.Messages, &message.GkillMessage{
		MessageCode: message.PasswordResetSuccessMessage,
		Message:     api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_PASSWORD_RESET_MESSAGE"}),
	})
	response.PasswordResetPathWithoutHost = *updateTargetAccount.PasswordResetToken
}
