package gkill_server_api

import (
	"fmt"
	"log/slog"
	"net/http"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// filterLocalOnly は「ローカルアクセスのみ許可」の設定が有効なとき、同じ PC から直接来た要求だけを通す。
//
// 転送ヘッダの付いた要求は、接続元がループバックでも拒む。同じ PC の上のトンネル（cloudflared など）や
// リバースプロキシは外からの要求を 127.0.0.1 から中継するので、接続元だけで決めると、
// この設定のままでも外から gkill の画面に届く（ADR-0717）。
func (g *GkillServerAPI) filterLocalOnly(w http.ResponseWriter, r *http.Request) bool {
	device, err := g.GetDevice()
	if err != nil {
		err = fmt.Errorf("error at get device name: %w", err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get device name", "error", fmt.Sprintf("%q", err))
		writeGkillErrorResponse(r.Context(), w, &message.GkillError{
			ErrorCode:    message.GetDeviceError,
			ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		})
		return false
	}

	// serverConfigを取得
	serverConfig, err := g.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(r.Context(), device)
	if err != nil {
		err = fmt.Errorf("error at get serverConfig device = %s: %w", device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at get serverConfig device", "error", fmt.Sprintf("%q", err))
		writeGkillErrorResponse(r.Context(), w, &message.GkillError{
			ErrorCode:    message.GetServerConfigError,
			ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_SERVER_CONFIG_MESSAGE"}),
			Cause:        err,
		})
		return false
	}
	if serverConfig == nil {
		err = fmt.Errorf("error at server config is nil device = %s: %w", device, err)
		slog.Log(r.Context(), gkill_log.Debug, "error at server config is nil device", "error", fmt.Sprintf("%q", err))
		writeGkillErrorResponse(r.Context(), w, &message.GkillError{
			ErrorCode:    message.GetServerConfigError,
			ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "FAILED_GET_SERVER_CONFIG_MESSAGE"}),
		})
		return false
	}
	if !serverConfig.IsLocalOnlyAccess {
		return true
	}

	if isTrustedLocalRequest(r) || isRelayedLoginRequest(r) {
		return true
	}
	writeGkillErrorResponse(r.Context(), w, &message.GkillError{
		ErrorCode:    message.LocalOnlyAccessDeniedError,
		ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "LOCAL_ONLY_ACCESS_DENIED_MESSAGE"}),
	})
	return false
}

// localeUnawareLocalizer は locale_name を読む前に打ち切る経路のための localizer。
//
// filterLocalOnly はリクエストボディを読むより手前で走るので、利用者が選んだ言語が分からない。
// api.GetLocalizer("") はデフォルトの言語にフォールバックするので、それを使う。
// (認証ミドルウェアはボディから locale_name だけ先読みできるので、あちらは利用者の言語で返せる)
func localeUnawareLocalizer() *i18n.Localizer {
	return api.GetLocalizer("")
}

// isRelayedLoginRequest は、同じ PC から中継されてきたログインの要求かを返す。
//
// HTTP の MCP は、OAuth のログイン画面で受けた資格情報を 127.0.0.1 から X-Forwarded-For 付きで
// /api/login へ中継する（ADR-0715）。これを拒むと、デフォルトの設定で HTTP の MCP にログインできなくなるので、
// ログインの API 1つだけを通す。トンネル越しの人もここまでは届くが、得たセッションで呼べる API は無い。
// パスは完全一致で見る（前方一致にすると、後から足した経路まで知らないうちに通してしまう）。
func isRelayedLoginRequest(r *http.Request) bool {
	return r.Method == http.MethodPost && r.URL != nil && r.URL.Path == "/api/login" && isLoopbackRemoteAddr(r.RemoteAddr)
}
