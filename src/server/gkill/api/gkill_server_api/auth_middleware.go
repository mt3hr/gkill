package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// maxAuthBodyBytes は認証系ミドルウェアが認証前に読むボディの上限。
// 未認証の攻撃者に無制限のメモリを確保させないための上限。大容量が正規に必要な
// アップロード系（/api/upload_files 等）は wrapNoAuth 登録でこの経路を通らないため、
// 別枠の maxUploadBodyBytes を wrapNoAuthCapped で掛ける（指摘 F-002）。
const maxAuthBodyBytes = 32 * 1024 * 1024 // 32MB

// maxUploadBodyBytes はアップロード3経路（/api/upload_files, /api/upload_gps_log_files, /api/upload_skill）の
// ボディ上限。ファイル本体が base64 のデータURIとしてJSONへ入るため、実ファイル合計の
// 約1.33倍を見込んでも実容量で700MB級まで1リクエストで送れる値にしてある。
// これを超えるファイルは rep ディレクトリへの直置き + UpdateCache の取り込みで入れる。
//
// ログインを確かめる前に読むのは maxAuthBodyBytes まで。それを超える本文は、ログインを確かめてから
// 続きを読む（readUploadBody）。ログインしていない人にサーバのメモリを 1GB 確保させないため。
const maxUploadBodyBytes = 1 << 30 // 1GB

// uploadSessionHeader は、本文の末尾に session_id を置く送り手（MCP）がセッション ID を先に知らせるヘッダ。
// 画面（gkill-api.ts）は GkillAPIRequest のコンストラクタが session_id を最初に入れるので、本文の先頭から読める。
const uploadSessionHeader = "X-Gkill-Session-ID"

// noAuthBodyReadTimeout / uploadBodyReadTimeout は wrapNoAuthCapped が掛ける
// そのリクエストの読み取り期限。サーバ全体の ReadTimeout は大容量応答を切らないよう
// 0（無制限）のままにしてある（serve.go）ので、ヘッダだけ送って本文を極小レートで
// 送り続ける型のスローボディはここで打ち切る。
const noAuthBodyReadTimeout = 5 * time.Minute
const uploadBodyReadTimeout = 30 * time.Minute

// sessionPeek はリクエストボディからSessionIDとLocaleNameだけを読み取るための構造体
type sessionPeek struct {
	SessionID  string `json:"session_id"`
	LocaleName string `json:"locale_name"`
}

// readAuthBody は認証前のボディ読み取りを上限付きで行う。
// 上限超過なら 413、その他の読み取り失敗なら 500 を返し、読めたかどうかを ok で返す。
func readAuthBody(w http.ResponseWriter, r *http.Request, ctx context.Context) ([]byte, bool) {
	return readBodyCapped(w, r, ctx, maxAuthBodyBytes)
}

// readBodyCapped は認証前のボディ読み取りを指定の上限付きで行う本体。
// 上限超過なら 413、その他の読み取り失敗なら 500 を返し、読めたかどうかを ok で返す。
//
// どちらの失敗も writeGkillErrorResponse で JSON の errors 本文ごと返す。単純な
// WriteHeader だけだと本文が空になり、ステータスを見ずに res.json() する
// クライアント(gkill-api.ts)側で例外になる(writeGkillErrorResponse の doc コメント)。
// ボディが読めていないので locale_name も分からず、文言はデフォルト言語で返す。
func readBodyCapped(w http.ResponseWriter, r *http.Request, ctx context.Context, limitBytes int64) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, limitBytes)
	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			slog.Log(ctx, gkill_log.Debug, "request body too large in auth middleware", "error", fmt.Sprintf("%q", err))
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.RequestBodyTooLargeError,
				ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "REQUEST_BODY_TOO_LARGE_MESSAGE"}),
				Cause:        err,
			})
			return nil, false
		}
		slog.Log(ctx, gkill_log.Debug, "error at read request body in auth middleware", "error", fmt.Sprintf("%q", err))
		writeGkillErrorResponse(ctx, w, &message.GkillError{
			ErrorCode:    message.ReadRequestBodyError,
			ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
			Cause:        err,
		})
		return nil, false
	}
	_ = r.Body.Close()
	return rawBody, true
}

// wrapNoAuth wraps handler with filterLocalOnly only
//
// ボディを読む経路には使わないこと。認証ミドルウェアを通らないため readAuthBody の
// 32MB上限が適用されず、未認証の無制限ボディがそのままメモリに読み込まれる。ボディ付きの
// 無認証経路は wrapNoAuthCapped を使う（auth_middleware_capped_test.go が自動でチェックする）。
func (g *GkillServerAPI) wrapNoAuth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.filterLocalOnly(w, r) {
			return
		}
		h(w, r)
	}
}

// wrapNoAuthCapped は wrapNoAuth にボディ上限とリクエスト単位の読み取り期限を付けたもの。
// wrapNoAuth のボディ付き経路は認証ミドルウェアを通らず 32MB 上限が適用されないため、
// ここで経路別の上限を掛ける（指摘 F-002）。上限超過は 413 の JSON、
// 期限超過は読み取りエラーとして打ち切られる。期限はこのリクエストの読み取りに
// だけ適用され、次のリクエストでは net/http がヘッダ読み取り時に設定し直す。
func (g *GkillServerAPI) wrapNoAuthCapped(h http.HandlerFunc, limitBytes int64, readTimeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.filterLocalOnly(w, r) {
			return
		}
		rc := http.NewResponseController(w)
		if err := rc.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			// 期限を設定できないとスローボディ対策が1つ減る(上限だけで守る状態になる)ので Warn。
			// 本番経路のラッパ(responseRecorder / gzipResponseWriter)は Unwrap を実装しており
			// ここへは来ない。来るのは httptest.ResponseRecorder 等、期限を持てない実装だけ。
			slog.Log(r.Context(), gkill_log.Warn, "error at set read deadline for no-auth capped route", "error", fmt.Sprintf("%q", err))
		}
		rawBody, ok := readBodyCapped(w, r, r.Context(), limitBytes)
		if !ok {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(rawBody))
		h(w, r)
	}
}

// wrapUploadCapped はアップロード経路のラッパ。wrapNoAuthCapped と同じく読み取り期限を掛け、
// 本文は readUploadBody で読む（preAuthLimit を超えたらログインを確かめてから limit まで読む）。
func (g *GkillServerAPI) wrapUploadCapped(h http.HandlerFunc, preAuthLimit int64, limit int64, readTimeout time.Duration) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.filterLocalOnly(w, r) {
			return
		}
		rc := http.NewResponseController(w)
		if err := rc.SetReadDeadline(time.Now().Add(readTimeout)); err != nil {
			slog.Log(r.Context(), gkill_log.Warn, "error at set read deadline for upload route", "error", fmt.Sprintf("%q", err))
		}
		rawBody, ok := g.readUploadBody(w, r, r.Context(), preAuthLimit, limit)
		if !ok {
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(rawBody))
		h(w, r)
	}
}

// readUploadBody はアップロードの本文を読む。
//
// 先に preAuthLimit まで読み、そこで終われば今までどおりハンドラへ渡す（ログインの確認はハンドラが行う）。
// 続きがあるときは、ヘッダ uploadSessionHeader か、読んだ範囲の JSON の最上位の session_id でログインを確かめ、
// 通ったときだけ limit まで読む。通らなければ続きを読まずにログインのエラーを返す。
// 確かめたセッションと本文のセッションが違っても、ハンドラが本文のセッションでもう一度確かめる。
func (g *GkillServerAPI) readUploadBody(w http.ResponseWriter, r *http.Request, ctx context.Context, preAuthLimit int64, limit int64) ([]byte, bool) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	head, err := io.ReadAll(io.LimitReader(r.Body, preAuthLimit+1))
	if err == nil && int64(len(head)) <= preAuthLimit {
		_ = r.Body.Close()
		return head, true
	}
	if err == nil {
		sessionID := r.Header.Get(uploadSessionHeader)
		if sessionID == "" {
			sessionID = peekTopLevelString(head, "session_id")
		}
		// 先頭で読めなければデフォルトの言語で返す
		localeName := peekTopLevelString(head, "locale_name")
		if sessionID == "" {
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.AccountSessionNotFoundError,
				ErrorMessage: api.GetLocalizer(localeName).MustLocalizeMessage(&i18n.Message{ID: "FAILED_ACCOUNT_AUTH_MESSAGE"}),
			})
			return nil, false
		}
		if _, gkillError, authErr := g.getAccountFromSessionID(ctx, sessionID, localeName); authErr != nil {
			writeGkillErrorResponse(ctx, w, gkillError)
			return nil, false
		}
		var rest []byte
		rest, err = io.ReadAll(r.Body)
		if err == nil {
			_ = r.Body.Close()
			return append(head, rest...), true
		}
	}
	var maxErr *http.MaxBytesError
	if errors.As(err, &maxErr) {
		slog.Log(ctx, gkill_log.Debug, "request body too large in upload route", "error", fmt.Sprintf("%q", err))
		writeGkillErrorResponse(ctx, w, &message.GkillError{
			ErrorCode:    message.RequestBodyTooLargeError,
			ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "REQUEST_BODY_TOO_LARGE_MESSAGE"}),
			Cause:        err,
		})
		return nil, false
	}
	slog.Log(ctx, gkill_log.Debug, "error at read request body in upload route", "error", fmt.Sprintf("%q", err))
	writeGkillErrorResponse(ctx, w, &message.GkillError{
		ErrorCode:    message.ReadRequestBodyError,
		ErrorMessage: localeUnawareLocalizer().MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
		Cause:        err,
	})
	return nil, false
}

// peekTopLevelString は、途中で切れた JSON の先頭から、最上位のオブジェクトの文字列の値 key を探す。
// 見つかる前に切れ目へ来たら空を返す（ファイル名などに同じ文字列があっても、最上位のキーしか見ない）。
func peekTopLevelString(head []byte, wantKey string) string {
	dec := json.NewDecoder(bytes.NewReader(head))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return ""
	}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return ""
		}
		key, _ := keyTok.(string)
		if key == wantKey {
			var value string
			if err := dec.Decode(&value); err != nil {
				return ""
			}
			return value
		}
		var skip json.RawMessage
		if err := dec.Decode(&skip); err != nil {
			return ""
		}
	}
	return ""
}

// wrapAuth wraps with filterLocalOnly + auth (no repos)
func (g *GkillServerAPI) wrapAuth(h http.HandlerFunc) http.HandlerFunc {
	wrapped := g.authMiddleware(http.HandlerFunc(h))
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.filterLocalOnly(w, r) {
			return
		}
		wrapped.ServeHTTP(w, r)
	}
}

// wrapAuthRepos wraps with filterLocalOnly + auth + repos
func (g *GkillServerAPI) wrapAuthRepos(h http.HandlerFunc) http.HandlerFunc {
	wrapped := g.authWithReposMiddleware(http.HandlerFunc(h))
	return func(w http.ResponseWriter, r *http.Request) {
		if !g.filterLocalOnly(w, r) {
			return
		}
		wrapped.ServeHTTP(w, r)
	}
}

// authMiddleware は認証のみ（リポジトリ取得なし）のミドルウェア
func (g *GkillServerAPI) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// ボディを読み取り（認証前なので上限つき）
		rawBody, ok := readAuthBody(w, r, ctx)
		if !ok {
			return
		}

		// ボディを復元（ハンドラが再度読めるように）
		r.Body = io.NopCloser(bytes.NewReader(rawBody))

		// SessionIDとLocaleNameを抽出
		var peek sessionPeek
		if err := json.Unmarshal(rawBody, &peek); err != nil || peek.SessionID == "" {
			// SessionIDが取得できない場合はエラーレスポンス
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.AccountSessionNotFoundError,
				ErrorMessage: "session_id is required",
				Cause:        err,
			})
			return
		}

		// アカウント認証
		account, gkillError, err := g.getAccountFromSessionID(ctx, peek.SessionID, peek.LocaleName)
		if err != nil {
			writeGkillErrorResponse(ctx, w, gkillError)
			return
		}

		// デバイス取得
		device, err := g.GetDevice()
		if err != nil {
			err = fmt.Errorf("error at get device name in auth middleware: %w", err)
			slog.Log(ctx, gkill_log.Debug, "error at get device name in auth middleware", "error", fmt.Sprintf("%q", err))
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.GetDeviceError,
				ErrorMessage: api.GetLocalizer(peek.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
				Cause:        err,
			})
			return
		}

		auth := &AuthContext{
			Account: account,
			UserID:  account.UserID,
			Device:  device,
		}

		r = r.WithContext(contextWithAuth(ctx, auth))
		next.ServeHTTP(w, r)
	})
}

// authWithReposMiddleware は認証＋リポジトリ取得のミドルウェア
func (g *GkillServerAPI) authWithReposMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// ボディを読み取り（認証前なので上限つき）
		rawBody, ok := readAuthBody(w, r, ctx)
		if !ok {
			return
		}

		// ボディを復元
		r.Body = io.NopCloser(bytes.NewReader(rawBody))

		// SessionIDとLocaleNameを抽出
		var peek sessionPeek
		if err := json.Unmarshal(rawBody, &peek); err != nil || peek.SessionID == "" {
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.AccountSessionNotFoundError,
				ErrorMessage: "session_id is required",
				Cause:        err,
			})
			return
		}

		// アカウント認証
		account, gkillError, err := g.getAccountFromSessionID(ctx, peek.SessionID, peek.LocaleName)
		if err != nil {
			writeGkillErrorResponse(ctx, w, gkillError)
			return
		}

		// デバイス取得
		device, err := g.GetDevice()
		if err != nil {
			err = fmt.Errorf("error at get device name in auth middleware: %w", err)
			slog.Log(ctx, gkill_log.Debug, "error at get device name in auth middleware", "error", fmt.Sprintf("%q", err))
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.GetDeviceError,
				ErrorMessage: api.GetLocalizer(peek.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
				Cause:        err,
			})
			return
		}

		// リポジトリ取得
		repositories, err := g.GkillDAOManager.GetRepositories(account.UserID, device)
		if err != nil {
			err = fmt.Errorf("error at get repositories user id = %s device = %s in auth middleware: %w", account.UserID, device, err)
			// ここは Debug ではなく Error（gkill_error.log へ振り分けられる）。
			// この失敗はそのユーザの**全API**を500にするのに、Debugだと通常のログレベルでは
			// 1行も残らず、「全部エラーになるが理由がどこにも出ない」状態になる。
			// 実際の障害では、--log debug で動いていた回のログが偶然残っていた
			// おかげでしか原因にたどり着けなかった。
			slog.Log(ctx, gkill_log.Error, "error at get repositories in auth middleware", "error", fmt.Sprintf("%q", err))
			writeGkillErrorResponse(ctx, w, &message.GkillError{
				ErrorCode:    message.RepositoriesGetError,
				ErrorMessage: api.GetLocalizer(peek.LocaleName).MustLocalizeMessage(&i18n.Message{ID: "INTERNAL_SERVER_ERROR_MESSAGE"}),
				Cause:        err,
			})
			return
		}

		auth := &AuthContext{
			Account:      account,
			UserID:       account.UserID,
			Device:       device,
			Repositories: repositories,
		}

		r = r.WithContext(contextWithAuth(ctx, auth))
		next.ServeHTTP(w, r)
	})
}
