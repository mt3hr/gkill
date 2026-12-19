package mcp

// gkill のセッションが切れた OAuth トークンを、HTTP のエンドポイントが 401 invalid_token で断り、
// 同じセッションのトークンを破棄することの回帰テスト（ADR-0639）。
//
// 以前は gkill のセッション切れ（ERR000373）がツールの結果（HTTP 200 の isError）で返るだけで、
// 更新トークンは延び続けたので、クライアントは再ログインを求めず全ツールが失敗し続けた。

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// expiredSessionGkill は、セッション "sess-expired" だけを期限切れ（ERR000373 / ファイルは 401）として断るモックの gkill。
func expiredSessionGkill(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if strings.HasPrefix(r.URL.Path, "/files/") {
			cookie, _ := r.Cookie("gkill_session_id")
			if cookie == nil || cookie.Value == "sess-expired" {
				w.WriteHeader(401)
				return
			}
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write([]byte("x"))
			return
		}
		raw, _ := io.ReadAll(r.Body)
		body, _ := jsonobj.UnmarshalObject(raw)
		sessionID := ""
		if body != nil {
			sessionID, _ = body.String("session_id")
		}
		if sessionID == "sess-expired" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"messages":[],"errors":[{"error_code":"ERR000373","error_message":"session expired"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"messages":[],"errors":[],"application_config":{"user_id":"testuser","device":"TestDevice"}}`))
	}))
	t.Cleanup(server.Close)
	return server
}

// mintTokenPair は認可コードフローを回して access token と refresh token を得る。
// makeOAuth の AuthenticateUser は userID から "sess-<userID>" のセッションを作る。
func mintTokenPair(t *testing.T, oauth *OAuthServer, userID, clientID string) (string, string) {
	t.Helper()
	pair := newS256Pair()
	post := oauth.HandleAuthorizePost(context.Background(), map[string]string{
		"response_type":         "code",
		"client_id":             clientID,
		"redirect_uri":          "http://localhost/callback",
		"code_challenge":        pair.challenge,
		"code_challenge_method": "S256",
		"scope":                 oauth.Scope,
		"state":                 "s",
		"user_id":               userID,
		"password_sha256":       "pw",
	})
	redirectURL, err := url.Parse(extractRedirectURL(post.HTML))
	expectNoError(t, err)
	tok := oauth.HandleTokenRequest(map[string]string{
		"grant_type":    "authorization_code",
		"code":          redirectURL.Query().Get("code"),
		"code_verifier": pair.verifier,
		"client_id":     clientID,
		"redirect_uri":  "http://localhost/callback",
	})
	expectEqual(t, tok.Status, 200)
	return strAt(t, tok.JSON, "access_token"), strAt(t, tok.JSON, "refresh_token")
}

const statusCallBody = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gkill_status","arguments":{}}}`

func TestExpiredGkillSessionAsksClientToReauthorize(t *testing.T) {
	for _, variant := range serverVariants {
		t.Run(variant.scope, func(t *testing.T) {
			gkill := expiredSessionGkill(t)
			client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
			oauth := makeOAuth(t, variant.scope)
			transport := mustTransport(t, variant.make(client, nil), 0, oauth, HttpTransportOptions{})
			port := startTransport(t, transport)
			endpoint := fmt.Sprintf("http://127.0.0.1:%d/mcp", port)
			clientID := registerClient(t, oauth)

			expiredAccess, expiredRefresh := mintTokenPair(t, oauth, "expired", clientID)
			liveAccess, liveRefresh := mintTokenPair(t, oauth, "alive", clientID)

			// 生きているセッションのトークンは今までどおり 200 で答える
			res := postJSON(t, endpoint, statusCallBody, map[string]string{"Authorization": "Bearer " + liveAccess})
			expectEqual(t, res.StatusCode, 200)
			body := httpJSONBody(t, res)
			expectEqual(t, objAt(t, body, "result").Value("isError"), false)

			// 期限切れのセッションのトークンは、ツールの失敗ではなく 401 invalid_token で断る
			res = postJSON(t, endpoint, statusCallBody, map[string]string{"Authorization": "Bearer " + expiredAccess})
			expectEqual(t, res.StatusCode, 401)
			challenge := res.Header.Get("Www-Authenticate")
			mustContain(t, challenge, `error="invalid_token"`)
			mustContain(t, challenge, "resource_metadata=")
			body = httpJSONBody(t, res)
			expectEqual(t, body.Value("error"), "invalid_token")

			// 同じセッションのトークンは破棄され、更新でも延命できない（クライアントは認可からやり直す）
			_, ok := oauth.ValidateAccessToken(expiredAccess)
			expectTrue(t, !ok, "access token of the expired session must be revoked")
			refreshed := oauth.HandleTokenRequest(map[string]string{"grant_type": "refresh_token", "refresh_token": expiredRefresh, "client_id": clientID})
			expectEqual(t, refreshed.Status, 400)
			expectEqual(t, refreshed.JSON.Value("error"), "invalid_grant")

			// 別のセッションのトークンには触らない
			_, ok = oauth.ValidateAccessToken(liveAccess)
			expectTrue(t, ok, "access token of another session must stay")
			_, ok = oauth.Store.GetRefreshToken(liveRefresh)
			expectTrue(t, ok, "refresh token of another session must stay")
		})
	}
}

// 読み取りツール（gkill_get_kyous）も同じ経路で 401 になる。status だけの特別扱いではない。
func TestExpiredGkillSessionOnReadToolReturns401(t *testing.T) {
	gkill := expiredSessionGkill(t)
	client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
	oauth := makeOAuth(t, "gkill:readwrite")
	transport := mustTransport(t, NewReadWriteServer(client, nil), 0, oauth, HttpTransportOptions{})
	port := startTransport(t, transport)
	clientID := registerClient(t, oauth)
	access, _ := mintTokenPair(t, oauth, "expired", clientID)

	res := postJSON(t, fmt.Sprintf("http://127.0.0.1:%d/mcp", port),
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"gkill_get_kyous","arguments":{"limit":1}}}`,
		map[string]string{"Authorization": "Bearer " + access})
	defer res.Body.Close()
	expectEqual(t, res.StatusCode, 401)
	mustContain(t, res.Header.Get("Www-Authenticate"), `error="invalid_token"`)
}

func TestCallerSessionRejectionIsMarkedOnlyForCallerSessions(t *testing.T) {
	gkill := expiredSessionGkill(t)

	t.Run("CallApi with the caller's session marks the watch and does not re-login", func(t *testing.T) {
		client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
		ctx, watch := WithCallerSessionWatch(context.Background())
		_, err := client.CallApi(ctx, "/api/get_application_config", jsonobj.New(), true, "sess-expired")
		expectErrorContains(t, err, "ERR000373")
		rejected, reason := watch.Rejected()
		expectTrue(t, rejected, "watch must be marked")
		expectEqual(t, reason, "ERR000373")
	})

	t.Run("CallApi with a live caller session leaves the watch clean", func(t *testing.T) {
		client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
		ctx, watch := WithCallerSessionWatch(context.Background())
		_, err := client.CallApi(ctx, "/api/get_application_config", jsonobj.New(), true, "sess-alive")
		expectNoError(t, err)
		rejected, _ := watch.Rejected()
		expectTrue(t, !rejected, "watch must stay clean")
	})

	t.Run("FetchFile with the caller's session marks the watch on HTTP 401", func(t *testing.T) {
		client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
		ctx, watch := WithCallerSessionWatch(context.Background())
		_, err := client.FetchFile(ctx, "/files/rep/a.txt", "sess-expired")
		expectErrorContains(t, err, "HTTP 401")
		rejected, reason := watch.Rejected()
		expectTrue(t, rejected, "watch must be marked")
		expectEqual(t, reason, "HTTP 401")
	})

	t.Run("without a watch in the context (stdio) marking is a no-op", func(t *testing.T) {
		client := NewGkillClient(ClientConfig{BaseURL: gkill.URL, UserID: "testuser", PasswordSha256: "pw", Locale: "ja"})
		_, err := client.CallApi(context.Background(), "/api/get_application_config", jsonobj.New(), true, "sess-expired")
		expectErrorContains(t, err, "ERR000373")
	})
}

func TestRevokeGkillSessionRemovesOnlyThatSession(t *testing.T) {
	store := NewOAuthStore("", nil)
	defer store.StopCleanup()
	store.PutAccessToken("a1", jsonobj.Obj("gkillSessionId", "s1"))
	store.PutAccessToken("a2", jsonobj.Obj("gkillSessionId", "s2"))
	store.PutRefreshToken("r1", jsonobj.Obj("gkillSessionId", "s1"))
	store.PutRefreshToken("r1b", jsonobj.Obj("gkillSessionId", "s1"))
	store.PutRefreshToken("r2", jsonobj.Obj("gkillSessionId", "s2"))

	accessCount, refreshCount := store.RevokeGkillSession("s1")
	expectEqual(t, accessCount, 1)
	expectEqual(t, refreshCount, 2)
	_, ok := store.GetAccessToken("a1")
	expectTrue(t, !ok, "a1 must be revoked")
	_, ok = store.GetRefreshToken("r1")
	expectTrue(t, !ok, "r1 must be revoked")
	_, ok = store.GetAccessToken("a2")
	expectTrue(t, ok, "a2 must stay")
	_, ok = store.GetRefreshToken("r2")
	expectTrue(t, ok, "r2 must stay")

	// 空のセッション ID では何も消さない（セッションを持たないトークンまで消さない）
	store.PutAccessToken("a3", jsonobj.New())
	accessCount, refreshCount = store.RevokeGkillSession("")
	expectEqual(t, accessCount, 0)
	expectEqual(t, refreshCount, 0)
	_, ok = store.GetAccessToken("a3")
	expectTrue(t, ok, "a3 must stay")
}
