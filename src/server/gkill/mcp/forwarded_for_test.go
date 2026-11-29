package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// OAuth のログインを中継するときだけ、gkill への要求に X-Forwarded-For が付くこと（ADR-0715）。
// 付かないと、外へ開いた OAuth のログイン画面から来た資格情報が gkill から「同じ PC からの要求」に見えうる。
func TestPostAddsForwardedForOnlyWhenRelaying(t *testing.T) {
	var mu sync.Mutex
	seen := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seen = append(seen, r.Header.Get("X-Forwarded-For"))
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[],"errors":[],"session_id":"s"}`))
	}))
	defer server.Close()
	client := NewGkillClient(ClientConfig{BaseURL: server.URL, UserID: "testuser", Locale: "ja"})

	if _, err := client.Post(context.Background(), "/api/login", nil); err != nil {
		t.Fatalf("Post failed: %v", err)
	}
	if _, err := client.Post(WithForwardedFor(context.Background(), "192.0.2.10"), "/api/login", nil); err != nil {
		t.Fatalf("Post failed: %v", err)
	}
	if _, err := client.Post(WithForwardedFor(context.Background(), ""), "/api/login", nil); err != nil {
		t.Fatalf("Post failed: %v", err)
	}

	want := []string{"", "192.0.2.10", "unknown"}
	if len(seen) != len(want) {
		t.Fatalf("要求の数 = %d, want %d", len(seen), len(want))
	}
	for i := range want {
		if seen[i] != want[i] {
			t.Errorf("要求 %d の X-Forwarded-For = %q, want %q", i, seen[i], want[i])
		}
	}
}

// OAuth の認可（ログイン画面の POST）は、中継元（外の接続元）を載せた ctx で利用者認証を呼ぶ。
// ここで載せ忘れると、gkill への中継に X-Forwarded-For が付かない。
func TestOAuthAuthorizePostRelaysWithForwardedFor(t *testing.T) {
	var mu sync.Mutex
	got := "（呼ばれていない）"
	oauth, err := NewOAuthServer(OAuthServerOptions{
		Issuer: "http://127.0.0.1:0",
		Scope:  "gkill:read",
		AuthenticateUser: func(ctx context.Context, _ string, _ string) (string, error) {
			mu.Lock()
			got = forwardedForFrom(ctx)
			mu.Unlock()
			return "sess-testuser", nil
		},
	})
	expectNoError(t, err)
	t.Cleanup(oauth.Close)
	transport := mustTransport(t, NewReadServer(createTransportMockClient(), nil), 0, oauth, HttpTransportOptions{})
	port := startTransport(t, transport)
	clientID := registerClient(t, oauth)
	pair := newS256Pair()
	form := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {"http://localhost/callback"},
		"code_challenge":        {pair.challenge},
		"code_challenge_method": {"S256"},
		"scope":                 {"gkill:read"},
		"state":                 {"s"},
		"user_id":               {"testuser"},
		"password_sha256":       {""},
	}
	res, err := http.Post("http://127.0.0.1:"+strconv.Itoa(port)+"/oauth/authorize", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	expectNoError(t, err)
	res.Body.Close()

	mu.Lock()
	defer mu.Unlock()
	if got != "127.0.0.1" {
		t.Errorf("利用者認証に渡った中継元 = %q, want 127.0.0.1（外の接続元を載せていない）", got)
	}
}
