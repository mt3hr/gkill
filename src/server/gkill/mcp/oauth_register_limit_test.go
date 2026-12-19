package mcp

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// 動的登録は、接続元ごとと全体の回数で止める。時間が過ぎればまた受ける（ADR-0717）。
func TestRegisterLimiter(t *testing.T) {
	clock := time.Date(2024, 1, 15, 10, 0, 0, 0, time.UTC)
	previous := timeNow
	timeNow = func() time.Time { return clock }
	t.Cleanup(func() { timeNow = previous })

	limiter := registerLimiter{}
	for i := range registerLimitPerSource {
		expectTrue(t, limiter.allow("192.0.2.1"), "%d 回目が断られた", i+1)
	}
	expectTrue(t, !limiter.allow("192.0.2.1"), "接続元ごとの上限を超えて受けた")
	expectTrue(t, limiter.allow("192.0.2.2"), "別の接続元まで断られた")

	clock = clock.Add(registerLimitWindow + time.Second)
	expectTrue(t, limiter.allow("192.0.2.1"), "時間が過ぎても断られる")

	// 接続元を変え続けても、全体の上限で止まる
	accepted := 1
	for i := range registerLimitTotal * 2 {
		if limiter.allow(fmt.Sprintf("source-%d", i)) {
			accepted++
		}
	}
	expectEqual(t, accepted, registerLimitTotal)
	// 猶予の間は消さない登録だけで表が満杯にならないこと
	expectTrue(t, registerLimitTotal < MaxOAuthClients, "全体の上限 %d が登録の表 %d より小さくない", registerLimitTotal, MaxOAuthClients)
}

func TestRegisterSourceOf(t *testing.T) {
	cases := []struct {
		remoteAddr   string
		forwardedFor []string
		want         string
	}{
		{"192.0.2.1:1234", nil, "192.0.2.1"},
		{"192.0.2.1:1234", []string{"198.51.100.1"}, "192.0.2.1"}, // 直接つながった相手が付けたヘッダは信用しない
		{"127.0.0.1:1234", nil, "127.0.0.1"},
		{"127.0.0.1:1234", []string{"198.51.100.1"}, "127.0.0.1 198.51.100.1"},
		{"127.0.0.1:1234", []string{"forged", "198.51.100.1, 198.51.100.2"}, "127.0.0.1 198.51.100.2"},
	}
	for _, c := range cases {
		r := httptest.NewRequest(http.MethodPost, "/oauth/register", nil)
		r.RemoteAddr = c.remoteAddr
		for _, value := range c.forwardedFor {
			r.Header.Add("X-Forwarded-For", value)
		}
		expectEqual(t, registerSourceOf(r), c.want)
	}
}

// 上限を超えた登録は 429 で断り、いつやり直せばよいかを返す。
func TestRegisterRouteIsRateLimited(t *testing.T) {
	transport := mustTransport(t, NewReadServer(createTransportMockClient(), nil), 0, makeOAuth(t, "gkill:read"), HttpTransportOptions{})
	port := startTransport(t, transport)
	target := fmt.Sprintf("http://127.0.0.1:%d/oauth/register", port)
	for range registerLimitPerSource {
		res := postJSON(t, target, `{"redirect_uris":["http://localhost/callback"]}`, nil)
		_ = res.Body.Close()
		expectEqual(t, res.StatusCode, 201)
	}
	res := postJSON(t, target, `{"redirect_uris":["http://localhost/callback"]}`, nil)
	expectEqual(t, res.StatusCode, 429)
	expectEqual(t, res.Header.Get("Retry-After"), "600")
	expectEqual(t, httpJSONBody(t, res).Value("error"), "temporarily_unavailable")
}

// 待受がこの PC の外へ開いていたら警告を1行残す。ループバックなら残さない。
// 実際に 0.0.0.0 で待ち受けると Windows がファイアウォールの許可を求めるので、判定だけを確かめる。
func TestIsLoopbackHost(t *testing.T) {
	for host, want := range map[string]bool{
		"127.0.0.1": true, "127.0.0.2": true, "::1": true, "[::1]": true, "localhost": true, "LOCALHOST": true,
		"0.0.0.0": false, "::": false, "192.168.1.20": false, "": false, "localhost.example.com": false,
	} {
		expectEqual(t, isLoopbackHost(host), want)
	}
}

func TestStartDoesNotWarnOnLoopback(t *testing.T) {
	logged := &bytes.Buffer{}
	log := NewLogger(slog.New(slog.NewTextHandler(logged, &slog.HandlerOptions{Level: slog.LevelDebug})))
	transport := mustTransport(t, NewReadServer(createTransportMockClient(), log), 0, makeOAuth(t, "gkill:read"), HttpTransportOptions{BindAddr: "127.0.0.1"})
	startTransport(t, transport)
	expectTrue(t, strings.Contains(logged.String(), "http_listening"), "待受の行が無い: %s", logged.String())
	expectTrue(t, !strings.Contains(logged.String(), "http_listening_beyond_loopback"), "ループバックなのに警告が出た: %s", logged.String())
}
