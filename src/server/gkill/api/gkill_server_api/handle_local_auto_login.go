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
	accountdao "github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// HandleLocalAutoLogin は、同じ PC のブラウザからログイン画面を開いたときの自動ログインです。
//
// POST /api/local_auto_login（wrapNoAuth）
// req_res.LocalAutoLoginRequest / req_res.LocalAutoLoginResponse
//
// 同じ PC からの要求（isSamePCRequest）で、「同じ PC ならパスワード不要」のフラグがある・有効な・リセット待ちでない・
// **管理者でない**利用者がちょうど1人のときだけ、その利用者のセッションを発行します（ADR-0715）。
// 0人・2人以上・同じ PC でない要求には、セッションを付けずに成功を返します（ログイン画面を出すだけ）。
// 2人以上で発行しないのは、どちらで入るかが並び順で決まり、気づかないまま別人の記録を開くことになるからです。
// 管理者を外すのは、管理者の操作（LAN 公開・アカウント管理）を開いただけで渡さないためです。
// 手動のログインとは別のレート制限の枠を使います（ログイン画面を開くたびに走るため）。
func (g *GkillServerAPI) HandleLocalAutoLogin(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	request := &req_res.LocalAutoLoginRequest{}
	response := &req_res.LocalAutoLoginResponse{}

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
			err = fmt.Errorf("error at parse local auto login response to json: %w", err)
			slog.Log(r.Context(), gkill_log.Error, "error at encode local auto login response", "error", fmt.Sprintf("%q", err))
			gkillError := &message.GkillError{
				ErrorCode:    message.InvalidLocalAutoLoginResponseDataError,
				ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGIN_MESSAGE"}),
				Cause:        err,
			}
			response.Errors = append(response.Errors, gkillError)
			return
		}
	}()

	err := json.NewDecoder(r.Body).Decode(request)
	if err != nil {
		err = fmt.Errorf("error at parse local auto login request to json: %w", err)
		slog.Log(r.Context(), gkill_log.Warn, "local auto login request json decode failed", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.InvalidLocalAutoLoginRequestDataError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGIN_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	// 同じ PC からでなければ、何もせずに成功を返す（ログイン画面を出すだけ）。エラーにしないのは、
	// LAN の別の端末から開いたときにも毎回この問い合わせが走るので、警告を出すと画面がうるさくなるため
	if !isSamePCRequest(r) {
		return
	}

	if g.localAutoLoginRateLimiter != nil && !g.localAutoLoginRateLimiter.allow(extractIP(r.RemoteAddr)) {
		slog.Log(r.Context(), gkill_log.Warn, "local auto login rate limited", "remote_addr", fmt.Sprintf("%q", extractIP(r.RemoteAddr)))
		gkillError := &message.GkillError{
			ErrorCode:    message.LoginRateLimitError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "LOGIN_RATE_LIMITED_MESSAGE"}),
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	accounts, err := g.GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(r.Context())
	if err != nil {
		err = fmt.Errorf("error at get all accounts for local auto login: %w", err)
		slog.Log(r.Context(), gkill_log.Error, "error at get all accounts for local auto login", "error", fmt.Sprintf("%q", err))
		gkillError := &message.GkillError{
			ErrorCode:    message.LocalAutoLoginError,
			ErrorMessage: api.GetLocalizer(request.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_LOGIN_INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		}
		response.Errors = append(response.Errors, gkillError)
		return
	}

	target := localAutoLoginTarget(accounts)
	if target == nil {
		return
	}

	sessionID, gkillError := g.issueLoginSession(r, target.UserID, request.LocaleName)
	if gkillError != nil {
		response.Errors = append(response.Errors, gkillError)
		return
	}
	slog.Log(r.Context(), gkill_log.Info, "local auto login", "user_id", fmt.Sprintf("%q", target.UserID))
	response.SessionID = sessionID
	response.UserID = target.UserID
}

// LocalAutoLoginTarget は localAutoLoginTarget の公開口。stdio の MCP が接続先の利用者を省略されたとき、
// 自動ログインと同じ規則で利用者を選ぶために使う（main/common/mcp_local_session.go。ADR-0638）。
// 規則を2か所に書くと片方だけ変わってずれるので、選び方はここの1実装だけにする。
func LocalAutoLoginTarget(accounts []*accountdao.Account) *accountdao.Account {
	return localAutoLoginTarget(accounts)
}

// localAutoLoginTarget は自動ログインの対象を返す。フラグがある・有効な・リセット待ちでない・管理者でない利用者が
// ちょうど1人のときだけその人を返し、0人・2人以上なら nil を返す。
func localAutoLoginTarget(accounts []*accountdao.Account) *accountdao.Account {
	var target *accountdao.Account
	for _, candidate := range accounts {
		if candidate == nil || !candidate.AllowPasswordlessLocalLogin || !candidate.IsEnable || candidate.IsAdmin || candidate.PasswordResetToken != nil {
			continue
		}
		if target != nil {
			return nil
		}
		target = candidate
	}
	return target
}
