package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// isTrustedLocalRequest は「同じ PC から直接来た」の判定で、次の全部の可否を決める。
//   - filterLocalOnly（「ローカルアクセスのみ許可」の設定）
//   - open_file / open_directory（サーバの PC でファイルを開く）
//   - handle_get_kyous_mcp.go が IDF ペイロードへ file_path（絶対パス）を載せるか
//   - 初回セットアップのリセットトークンの受け渡し
//
// ループバックに見せかけたホスト名を通さないことと、転送ヘッダの付いた要求を1つも通さないことを固定する。
func TestIsTrustedLocalRequest_RemoteAddr(t *testing.T) {
	tests := []struct {
		name       string
		remoteAddr string
		want       bool
	}{
		{"IPv4ループバック", "127.0.0.1:54321", true},
		{"IPv6ループバック", "[::1]:54321", true},
		{"IPv4射影アドレスのループバック", "[::ffff:127.0.0.1]:54321", true},
		{"localhost", "localhost:54321", true},
		{"LAN内の別ホスト", "192.168.1.20:54321", false},
		{"外部ホスト", "203.0.113.7:443", false},
		{"IPv6の外部ホスト", "[2001:db8::1]:443", false},
		{"ループバックに見せかけたホスト名", "127.0.0.1.example.com:80", false},
		{"RemoteAddrが空", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := &http.Request{RemoteAddr: tt.remoteAddr}
			if got := isTrustedLocalRequest(r); got != tt.want {
				t.Errorf("isTrustedLocalRequest(%q) = %v, want %v", tt.remoteAddr, got, tt.want)
			}
		})
	}
}

// 転送ヘッダは、付いていれば値が空でも・空の値が先に並んでいても「中継された」とみなす。
// 期待する名前は forwardingHeaders を参照せず文字列で書く（一覧から消したときに失敗するように）。
func TestIsTrustedLocalRequest_ForwardingHeaders(t *testing.T) {
	names := []string{
		"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto", "X-Forwarded-Port", "X-Forwarded-Server",
		"X-Real-IP", "X-Client-IP", "Forwarded", "Via", "True-Client-IP",
		"CF-Connecting-IP", "CF-Ray", "CF-Visitor", "Fastly-Client-IP", "CloudFront-Viewer-Address",
	}
	values := map[string][]string{
		"値あり":      {"192.0.2.10"},
		"空の値":      {""},
		"空の値が先に並ぶ": {"", "192.0.2.10"},
	}
	for _, name := range names {
		for label, headerValues := range values {
			t.Run(name+"/"+label, func(t *testing.T) {
				r := httptest.NewRequest(http.MethodGet, "http://localhost:9999/", nil)
				r.RemoteAddr = "127.0.0.1:54321"
				for _, v := range headerValues {
					r.Header.Add(name, v)
				}
				if isTrustedLocalRequest(r) {
					t.Errorf("%s: %q の付いた要求を同じ PC からの要求とみなした", name, headerValues)
				}
			})
		}
	}
}

// 「ローカルアクセスのみ許可」で、中継された要求を通してよいのはログインの API 1つだけ。
func TestIsRelayedLoginRequest(t *testing.T) {
	tests := []struct {
		name       string
		method     string
		path       string
		remoteAddr string
		want       bool
	}{
		{"ログイン", http.MethodPost, "/api/login", "127.0.0.1:54321", true},
		{"LAN からのログイン", http.MethodPost, "/api/login", "192.0.2.10:54321", false},
		{"GET", http.MethodGet, "/api/login", "127.0.0.1:54321", false},
		{"末尾のスラッシュ", http.MethodPost, "/api/login/", "127.0.0.1:54321", false},
		{"前方一致だけ", http.MethodPost, "/api/login_other", "127.0.0.1:54321", false},
		{"別の API", http.MethodPost, "/api/get_kyous", "127.0.0.1:54321", false},
		{"自動ログイン", http.MethodPost, "/api/local_auto_login", "127.0.0.1:54321", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(tt.method, "http://localhost:9999"+tt.path, nil)
			r.RemoteAddr = tt.remoteAddr
			if got := isRelayedLoginRequest(r); got != tt.want {
				t.Errorf("isRelayedLoginRequest = %v, want %v", got, tt.want)
			}
		})
	}
}

// setLocalOnlyAccessForTest は「ローカルアクセスのみ許可」の設定を切り替える（デフォルトは有効）。
func setLocalOnlyAccessForTest(t *testing.T, gkillAPI *GkillServerAPI, isLocalOnly bool) {
	t.Helper()
	ctx := context.Background()
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	serverConfig, err := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(ctx, device)
	if err != nil || serverConfig == nil {
		t.Fatalf("GetServerConfig failed: %v", err)
	}
	serverConfig.IsLocalOnlyAccess = isLocalOnly
	if ok, err := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.UpdateServerConfig(ctx, serverConfig); err != nil || !ok {
		t.Fatalf("UpdateServerConfig failed: ok=%v err=%v", ok, err)
	}
}

// postForErrorCodes は POST して、ステータスとエラーコードを返す。
func postForErrorCodes(t *testing.T, url string, body any, headers map[string]string) (int, []string) {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		t.Fatalf("NewRequest failed: %v", err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	defer resp.Body.Close()
	decoded := struct {
		Errors []struct {
			ErrorCode string `json:"error_code"`
		} `json:"errors"`
	}{}
	if err := json.NewDecoder(resp.Body).Decode(&decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	codes := []string{}
	for _, e := range decoded.Errors {
		codes = append(codes, e.ErrorCode)
	}
	return resp.StatusCode, codes
}

// デフォルトの設定（ローカルアクセスのみ許可）では、同じ PC の上のトンネルを通った要求を拒む。設定を外せば通る。
func TestFilterLocalOnly_RejectsTunneledRequests(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	body := &req_res.GetApplicationConfigRequest{SessionID: sessionID, LocaleName: "en"}
	tunneled := map[string]string{"Cf-Connecting-Ip": "192.0.2.10"}

	if status, codes := postForErrorCodes(t, ts.URL+"/api/get_application_config", body, nil); status != http.StatusOK {
		t.Fatalf("同じ PC から直接の要求が通らない: status=%d codes=%v", status, codes)
	}
	status, codes := postForErrorCodes(t, ts.URL+"/api/get_application_config", body, tunneled)
	if status != http.StatusForbidden || len(codes) != 1 || codes[0] != message.LocalOnlyAccessDeniedError {
		t.Fatalf("トンネル越しの要求を拒まない: status=%d codes=%v", status, codes)
	}

	setLocalOnlyAccessForTest(t, gkillAPI, false)
	if status, codes := postForErrorCodes(t, ts.URL+"/api/get_application_config", body, tunneled); status != http.StatusOK {
		t.Fatalf("設定を外したのにトンネル越しの要求が通らない: status=%d codes=%v", status, codes)
	}
}

// デフォルトの設定のままでも、HTTP の MCP は OAuth のログインを中継でき、得たセッションで gkill を使える（ADR-0715・ADR-0717）。
func TestFilterLocalOnly_KeepsMCPOAuthLoginWorking(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	prepareLoginReadyAccount(t, gkillAPI, "admin", passwordHash)

	client := mcp.NewGkillClient(mcp.ClientConfig{BaseURL: ts.URL, Locale: "en"})
	authenticate := mcp.MakeOAuthAuthenticateUser(client, nil)
	sessionID, err := authenticate(mcp.WithForwardedFor(context.Background(), "192.0.2.10"), "admin", passwordHash)
	if err != nil || sessionID == "" {
		t.Fatalf("MCP が中継したログインが通らない: session=%q err=%v", sessionID, err)
	}
	status, codes := postForErrorCodes(t, ts.URL+"/api/get_application_config",
		&req_res.GetApplicationConfigRequest{SessionID: sessionID, LocaleName: "en"}, nil)
	if status != http.StatusOK {
		t.Fatalf("中継で得たセッションで gkill を使えない: status=%d codes=%v", status, codes)
	}
}

// open_file / open_directory は、同じ PC のフラグがあるセッションでも、要求がトンネルを通っていれば開かない。
// フラグはログインしたときの経路で付くので、フラグだけを見ると、同じ PC で取ったセッションを外から使われたときに開いてしまう。
func TestOpenFile_RejectsTunneledRequestEvenWithLocalSession(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	setLocalOnlyAccessForTest(t, gkillAPI, false)

	for _, path := range []string{"/api/open_file", "/api/open_directory"} {
		body := &req_res.OpenFileRequest{SessionID: sessionID, TargetID: GenerateNewID(), LocaleName: "en"}
		// 直接の要求はフラグの判定を通り、その先（対象が無い）で失敗する。実際にコマンドは起動しない
		if _, codes := postForErrorCodes(t, ts.URL+path, body, nil); len(codes) != 1 || codes[0] == message.OpenFolderNotLocalAccountError {
			t.Errorf("%s: 同じ PC から直接の要求がフラグの判定で拒否された: %v", path, codes)
		}
		_, codes := postForErrorCodes(t, ts.URL+path, body, map[string]string{"X-Forwarded-For": "192.0.2.10"})
		if len(codes) != 1 || codes[0] != message.OpenFolderNotLocalAccountError {
			t.Errorf("%s: トンネル越しの要求を拒まない: %v", path, codes)
		}
	}
}

// ブックマークレット用のセッションのフラグは、ログインのたびに付け直す。付け直さないと、
// 最初に付いたフラグが、外からのログインのあとも期限と一緒に延び続ける。
func TestIssueLoginSession_RefreshesBookmarkletLocalMark(t *testing.T) {
	_, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	if err := addAccountForTest(gkillAPI, &account.Account{UserID: "testuser", IsEnable: true}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
	bookmarkletSession := func() *account_state.LoginSession {
		sessions, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetAllLoginSessions(context.Background())
		if err != nil {
			t.Fatalf("GetAllLoginSessions failed: %v", err)
		}
		var found *account_state.LoginSession
		for _, s := range sessions {
			if s.UserID == "testuser" && s.ApplicationName == "urlog_bookmarklet" {
				if found != nil {
					t.Fatal("ブックマークレット用のセッションが2つある")
				}
				found = s
			}
		}
		if found == nil {
			t.Fatal("ブックマークレット用のセッションが無い")
		}
		return found
	}
	login := func(headers map[string]string) {
		r := httptest.NewRequest(http.MethodPost, "http://localhost:9999/api/login", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		for k, v := range headers {
			r.Header.Set(k, v)
		}
		if _, gkillError := gkillAPI.issueLoginSession(r, "testuser", "en"); gkillError != nil {
			t.Fatalf("issueLoginSession failed: %+v", gkillError)
		}
	}

	login(nil)
	first := bookmarkletSession()
	if !first.IsLocalAppUser {
		t.Fatal("同じ PC から直接のログインでフラグが付かない")
	}
	login(map[string]string{"X-Forwarded-For": "192.0.2.10"})
	second := bookmarkletSession()
	if second.IsLocalAppUser {
		t.Error("トンネル越しのログインのあともフラグが残っている")
	}
	if second.SessionID != first.SessionID || !second.ExpirationTime.After(time.Now()) {
		t.Error("ブックマークレットの session_id が変わった、または期限が切れている")
	}
}
