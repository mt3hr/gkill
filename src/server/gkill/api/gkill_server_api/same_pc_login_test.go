package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
)

// TestIsSamePCRequest は「同じ PC」の条件を1つずつ欠いた要求が通らないことを固定する（ADR-0715）。
// どれか1つでも緩めると、MCP の HTTP OAuth の中継・同じ PC の上のリバースプロキシ・DNS リバインディング・
// 別サイトからの要求のどれかで、外からパスワードなしログインが通る。
func TestIsSamePCRequest(t *testing.T) {
	base := func() *http.Request {
		r := httptest.NewRequest(http.MethodPost, "http://localhost:9999/api/login", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		r.Host = "localhost:9999"
		r.Header.Set("Sec-Fetch-Site", "same-origin")
		r.Header.Set("Origin", "http://localhost:9999")
		return r
	}
	cases := []struct {
		name   string
		mutate func(r *http.Request)
		want   bool
	}{
		{"すべて満たす", func(*http.Request) {}, true},
		{"Origin が無くても same-origin なら通す", func(r *http.Request) { r.Header.Del("Origin") }, true},
		{"IPv6 のループバック", func(r *http.Request) {
			r.RemoteAddr = "[::1]:54321"
			r.Host = "[::1]:9999"
			r.Header.Set("Origin", "http://[::1]:9999")
		}, true},
		{"接続元が LAN", func(r *http.Request) { r.RemoteAddr = "192.0.2.10:54321" }, false},
		{"転送ヘッダ付き（リバースプロキシ・MCP の中継）", func(r *http.Request) { r.Header.Set("X-Forwarded-For", "192.0.2.10") }, false},
		{"Host がループバックでない（DNS リバインディング）", func(r *http.Request) {
			r.Host = "attacker.example:9999"
			r.Header.Set("Origin", "http://attacker.example:9999")
		}, false},
		{"Sec-Fetch-Site が無い（Go の HTTP クライアント・他のプロセス）", func(r *http.Request) { r.Header.Del("Sec-Fetch-Site") }, false},
		{"Sec-Fetch-Site が cross-site", func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, false},
		{"Origin が別のポート", func(r *http.Request) { r.Header.Set("Origin", "http://localhost:5173") }, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := base()
			c.mutate(r)
			if got := isSamePCRequest(r); got != c.want {
				t.Errorf("isSamePCRequest = %v, want %v", got, c.want)
			}
		})
	}
}

// postJSONFromSamePC は同じ PC のブラウザが gkill の画面から送ったのと同じヘッダで POST する。
func postJSONFromSamePC(t *testing.T, tsURL string, path string, body any, extraHeaders map[string]string) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, tsURL+path, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("NewRequest failed: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	req.Header.Set("Origin", tsURL)
	for k, v := range extraHeaders {
		if v == "" {
			req.Header.Del(k)
			continue
		}
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s failed: %v", path, err)
	}
	return resp
}

func addPasswordlessAccount(t *testing.T, gkillAPI *GkillServerAPI, userID string, isAdmin bool) {
	t.Helper()
	err := addAccountForTest(gkillAPI, &account.Account{UserID: userID, IsAdmin: isAdmin, IsEnable: true, AllowPasswordlessLocalLogin: true})
	if err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
}

func addAccountForTest(gkillAPI *GkillServerAPI, target *account.Account) error {
	_, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(context.Background(), target)
	return err
}

func passwordlessLogin(t *testing.T, tsURL string, userID string, extraHeaders map[string]string) req_res.LoginResponse {
	t.Helper()
	resp := postJSONFromSamePC(t, tsURL, "/api/login", &req_res.LoginRequest{UserID: userID, PasswordSha256: "", LocaleName: "en"}, extraHeaders)
	defer resp.Body.Close()
	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode login response: %v", err)
	}
	return loginResp
}

// パスワード不要のフラグがある利用者は、同じ PC のブラウザからパスワード欄を空にしてログインできる。条件が1つ欠ければ入れない。
func TestHandleLogin_PasswordlessFromSamePC(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	addPasswordlessAccount(t, gkillAPI, "testuser", false)
	if err := addAccountForTest(gkillAPI, &account.Account{UserID: "testuser_noflag", IsEnable: true}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}

	if resp := passwordlessLogin(t, ts.URL, "testuser", nil); len(resp.Errors) != 0 || resp.SessionID == "" {
		t.Fatalf("フラグがある利用者が同じ PC から入れない: %+v", resp)
	}

	cases := []struct {
		name    string
		userID  string
		headers map[string]string
	}{
		{"フラグが無い", "testuser_noflag", nil},
		{"Sec-Fetch-Site が無い（MCP の中継と同じ形）", "testuser", map[string]string{"Sec-Fetch-Site": ""}},
		{"転送ヘッダ付き", "testuser", map[string]string{"X-Forwarded-For": "192.0.2.10"}},
		{"Origin が別のサイト", "testuser", map[string]string{"Origin": "http://attacker.example"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			resp := passwordlessLogin(t, ts.URL, c.userID, c.headers)
			if resp.SessionID != "" || len(resp.Errors) == 0 || resp.Errors[0].ErrorCode != message.AccountInvalidPasswordError {
				t.Fatalf("パスワードなしで入れてしまう、または想定外のエラー: %+v", resp)
			}
		})
	}
}

// リセット待ちの利用者は、フラグがあってもパスワードなしで入れない（ログインで必ず守る条件を保つ）。
func TestHandleLogin_PasswordlessKeepsResetPendingRefusal(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	token := "reset-token-for-test"
	if err := addAccountForTest(gkillAPI, &account.Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true, PasswordResetToken: &token}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
	resp := passwordlessLogin(t, ts.URL, "testuser", nil)
	if resp.SessionID != "" || len(resp.Errors) == 0 || resp.Errors[0].ErrorCode != message.AccountPasswordResetTokenIsNotNilError {
		t.Fatalf("リセット待ちなのに入れる、または想定外のエラー: %+v", resp)
	}
}

func localAutoLogin(t *testing.T, tsURL string, extraHeaders map[string]string) req_res.LocalAutoLoginResponse {
	t.Helper()
	resp := postJSONFromSamePC(t, tsURL, "/api/local_auto_login", &req_res.LocalAutoLoginRequest{LocaleName: "en"}, extraHeaders)
	defer resp.Body.Close()
	var autoResp req_res.LocalAutoLoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&autoResp); err != nil {
		t.Fatalf("decode local auto login response: %v", err)
	}
	return autoResp
}

// 自動ログインは、フラグがあって管理者でない利用者がちょうど1人のときだけ、その人のセッションを発行する。
func TestHandleLocalAutoLogin_OnlyWhenExactlyOneNonAdminCandidate(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	// 0人（admin にフラグがあっても管理者は対象外）
	addPasswordlessAccount(t, gkillAPI, "testadmin", true)
	if resp := localAutoLogin(t, ts.URL, nil); resp.SessionID != "" || len(resp.Errors) != 0 {
		t.Fatalf("対象が0人なのにセッションが出た、またはエラー: %+v", resp)
	}

	// 1人
	addPasswordlessAccount(t, gkillAPI, "testuser", false)
	resp := localAutoLogin(t, ts.URL, nil)
	if len(resp.Errors) != 0 || resp.SessionID == "" || resp.UserID != "testuser" {
		t.Fatalf("対象が1人なのに自動ログインしない: %+v", resp)
	}

	// デフォルトの「ローカルアクセスのみ許可」では、転送ヘッダ付きの要求はハンドラに届く前に拒まれる（ADR-0717）
	resp = localAutoLogin(t, ts.URL, map[string]string{"X-Forwarded-For": "192.0.2.10"})
	if resp.SessionID != "" || len(resp.Errors) != 1 || resp.Errors[0].ErrorCode != message.LocalOnlyAccessDeniedError {
		t.Fatalf("転送ヘッダ付きの要求が拒まれない、または想定外のエラー: %+v", resp)
	}

	// 設定を外していても、同じ PC でなければ1人でも発行しない（エラーにもしない）
	setLocalOnlyAccessForTest(t, gkillAPI, false)
	if resp := localAutoLogin(t, ts.URL, map[string]string{"X-Forwarded-For": "192.0.2.10"}); resp.SessionID != "" || len(resp.Errors) != 0 {
		t.Fatalf("転送ヘッダ付きの要求に自動ログインした、またはエラー: %+v", resp)
	}
	if resp := localAutoLogin(t, ts.URL, map[string]string{"Sec-Fetch-Site": ""}); resp.SessionID != "" || len(resp.Errors) != 0 {
		t.Fatalf("Sec-Fetch-Site の無い要求に自動ログインした、またはエラー: %+v", resp)
	}

	// 2人（どちらで入るかが並び順で決まるので、発行しない）
	addPasswordlessAccount(t, gkillAPI, "testuser2", false)
	if resp := localAutoLogin(t, ts.URL, nil); resp.SessionID != "" || len(resp.Errors) != 0 {
		t.Fatalf("対象が2人なのにセッションが出た、またはエラー: %+v", resp)
	}
}

func TestLocalAutoLoginTarget(t *testing.T) {
	token := "reset-token-for-test"
	cases := []struct {
		name     string
		accounts []*account.Account
		want     string
	}{
		{"無効は除く", []*account.Account{{UserID: "testuser", AllowPasswordlessLocalLogin: true}}, ""},
		{"リセット待ちは除く", []*account.Account{{UserID: "testuser", AllowPasswordlessLocalLogin: true, IsEnable: true, PasswordResetToken: &token}}, ""},
		{"管理者は除く", []*account.Account{{UserID: "testuser", AllowPasswordlessLocalLogin: true, IsEnable: true, IsAdmin: true}}, ""},
		{"フラグが無ければ除く", []*account.Account{{UserID: "testuser", IsEnable: true}}, ""},
		{"1人", []*account.Account{{UserID: "testadmin", AllowPasswordlessLocalLogin: true, IsEnable: true, IsAdmin: true}, {UserID: "testuser", AllowPasswordlessLocalLogin: true, IsEnable: true}}, "testuser"},
		{"2人", []*account.Account{{UserID: "testuser", AllowPasswordlessLocalLogin: true, IsEnable: true}, {UserID: "testuser2", AllowPasswordlessLocalLogin: true, IsEnable: true}}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := localAutoLoginTarget(c.accounts)
			gotID := ""
			if got != nil {
				gotID = got.UserID
			}
			if gotID != c.want {
				t.Errorf("localAutoLoginTarget = %q, want %q", gotID, c.want)
			}
		})
	}
}

// ログインのセッションに付く「この PC の利用者」のフラグ（open_file / open_directory を許す）は、
// 転送ヘッダの付いた要求には付けない。同じ PC の上のトンネル越しに外からログインした利用者が、
// サーバの PC でファイルを開けるようになるため。
func TestIssueLoginSession_LocalAppUserRequiresTrustedLocalRequest(t *testing.T) {
	_, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	if err := addAccountForTest(gkillAPI, &account.Account{UserID: "testuser", IsEnable: true}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
	cases := []struct {
		name       string
		remoteAddr string
		headers    map[string]string
		want       bool
	}{
		{"ループバックから直接", "127.0.0.1:54321", nil, true},
		{"ループバックからの中継（X-Forwarded-For）", "127.0.0.1:54321", map[string]string{"X-Forwarded-For": "192.0.2.10"}, false},
		{"ループバックからの中継（Cloudflare）", "127.0.0.1:54321", map[string]string{"Cf-Connecting-Ip": "192.0.2.10"}, false},
		{"LAN から", "192.0.2.10:54321", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "http://localhost:9999/api/login", nil)
			r.RemoteAddr = c.remoteAddr
			for k, v := range c.headers {
				r.Header.Set(k, v)
			}
			sessionID, gkillError := gkillAPI.issueLoginSession(r, "testuser", "en")
			if gkillError != nil {
				t.Fatalf("issueLoginSession failed: %+v", gkillError)
			}
			session, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(context.Background(), sessionID)
			if err != nil || session == nil {
				t.Fatalf("GetLoginSession failed: %v", err)
			}
			if session.IsLocalAppUser != c.want {
				t.Errorf("IsLocalAppUser = %v, want %v", session.IsLocalAppUser, c.want)
			}
		})
	}
}

// 自動ログインの回数の上限は、手動のログインと別に数える。ログイン画面を開くたびに自動で走るので、
// 同じ枠だと、画面を何度か開いただけで正しいパスワードでも入れなくなる。
func TestLocalAutoLoginRateLimitIsSeparateFromLogin(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	addPasswordlessAccount(t, gkillAPI, "testuser", false)

	// 手動の枠（10回）より多く自動ログインしても、手動でログインできる
	for i := range gkillAPI.loginRateLimiter.limit + 1 {
		if resp := localAutoLogin(t, ts.URL, nil); len(resp.Errors) != 0 || resp.SessionID == "" {
			t.Fatalf("%d 回目の自動ログイン: %+v", i+1, resp.Errors)
		}
	}
	if resp := passwordlessLogin(t, ts.URL, "testuser", nil); len(resp.Errors) != 0 || resp.SessionID == "" {
		t.Fatalf("自動ログインの後に手動でログインできない: %+v", resp.Errors)
	}

	// 手動の枠を使い切っても、自動ログインはできる
	isLimited := func(errors message.GkillErrors) bool {
		return len(errors) == 1 && errors[0].ErrorCode == message.LoginRateLimitError
	}
	for range gkillAPI.loginRateLimiter.limit {
		if resp := passwordlessLogin(t, ts.URL, "testuser_unknown", nil); len(resp.Errors) == 0 || isLimited(resp.Errors) {
			t.Fatalf("上限の前の手動ログイン: %+v", resp.Errors)
		}
	}
	if resp := passwordlessLogin(t, ts.URL, "testuser", nil); !isLimited(resp.Errors) {
		t.Fatalf("手動ログインが上限で止まらない: %+v", resp.Errors)
	}
	if resp := localAutoLogin(t, ts.URL, nil); len(resp.Errors) != 0 || resp.SessionID == "" {
		t.Fatalf("手動の枠を使い切ったら自動ログインもできなくなった: %+v", resp.Errors)
	}

	// 自動ログインにも、別の上限がある。同じ PC でない要求は数えない
	limiter := gkillAPI.localAutoLoginRateLimiter
	for limiter.allow("127.0.0.1") {
	}
	if resp := localAutoLogin(t, ts.URL, nil); !isLimited(resp.Errors) || resp.SessionID != "" {
		t.Fatalf("自動ログインが上限で止まらない: %+v", resp)
	}
	if resp := localAutoLogin(t, ts.URL, map[string]string{"Sec-Fetch-Site": ""}); len(resp.Errors) != 0 {
		t.Fatalf("自動ログインの対象でない要求までエラーになる: %+v", resp.Errors)
	}
}
