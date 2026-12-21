package gkill_server_api

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRateLimiter_Allow(t *testing.T) {
	rl := newLoginRateLimiter()
	ip := "192.168.1.1"

	// First 10 attempts should be allowed
	for i := range 10 {
		if !rl.allow(ip) {
			t.Fatalf("attempt %d should be allowed", i+1)
		}
	}

	// 11th attempt should be denied
	if rl.allow(ip) {
		t.Fatal("attempt 11 should be denied")
	}
}

func TestRateLimiter_DifferentIPs(t *testing.T) {
	rl := newLoginRateLimiter()

	// Exhaust limit for IP1
	for range 10 {
		rl.allow("10.0.0.1")
	}

	// IP2 should still be allowed
	if !rl.allow("10.0.0.2") {
		t.Fatal("different IP should be allowed independently")
	}
}

func TestRateLimiter_WindowExpiry(t *testing.T) {
	rl := &loginRateLimiter{
		attempts: make(map[string][]time.Time),
		limit:    10,
		window:   15 * time.Minute,
	}
	ip := "172.16.0.1"

	// Add 10 attempts that are 16 minutes old (expired)
	old := time.Now().Add(-16 * time.Minute)
	for range 10 {
		rl.attempts[ip] = append(rl.attempts[ip], old)
	}

	// Should be allowed because old attempts are outside the window
	if !rl.allow(ip) {
		t.Fatal("should be allowed after window expiry")
	}
}

// ログインに成功した分は数えないこと、取り消すのが1回だけであることを確かめる。
func TestRateLimiter_RefundReturnsOnlyOneAttempt(t *testing.T) {
	rl := newLoginRateLimiter()
	for range 9 {
		rl.allow("10.0.0.1")
	}
	// 失敗9回のあとに成功を何度繰り返しても、残りの1回は使い切られない
	for i := range 20 {
		if !rl.allow("10.0.0.1") {
			t.Fatalf("成功 %d 回目が回数制限で止まった", i+1)
		}
		rl.refund("10.0.0.1")
	}
	if !rl.allow("10.0.0.1") {
		t.Fatal("失敗10回目が止まった")
	}
	if rl.allow("10.0.0.1") {
		t.Fatal("成功で失敗の回数まで消えている")
	}
}

// 中継されたログインが、同じアドレスからの直接のログインと別に数えられること、
// 転送ヘッダの値を変えても枠が増えないことを確かめる。
func TestLoginRateLimitKey_SeparatesForwardedRequests(t *testing.T) {
	newRequest := func(forwardedFor string) *http.Request {
		r := httptest.NewRequest(http.MethodPost, "/api/login", nil)
		r.RemoteAddr = "127.0.0.1:50000"
		if forwardedFor != "" {
			r.Header.Set("X-Forwarded-For", forwardedFor)
		}
		return r
	}
	direct := loginRateLimitKey(newRequest(""))
	forwarded := loginRateLimitKey(newRequest("192.0.2.10"))
	if direct == forwarded {
		t.Error("中継されたログインが、直接のログインと同じ枠になっている")
	}
	if other := loginRateLimitKey(newRequest("192.0.2.11")); other != forwarded {
		t.Error("転送ヘッダの値で枠が分かれている（値を変えるだけで制限を避けられる）")
	}
}

func TestExtractIP_IPv4WithPort(t *testing.T) {
	got := extractIP("192.168.1.1:8080")
	if got != "192.168.1.1" {
		t.Errorf("expected '192.168.1.1', got %q", got)
	}
}

func TestExtractIP_IPv6WithPort(t *testing.T) {
	got := extractIP("[::1]:8080")
	if got != "[::1]" {
		t.Errorf("expected '[::1]', got %q", got)
	}
}

func TestExtractIP_NoPort(t *testing.T) {
	got := extractIP("192.168.1.1")
	if got != "192.168.1.1" {
		t.Errorf("expected '192.168.1.1', got %q", got)
	}
}
