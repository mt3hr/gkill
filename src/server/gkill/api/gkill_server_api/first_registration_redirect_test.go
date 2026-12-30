package gkill_server_api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
)

// firstRegistrationAdmin は初回起動で作られた admin を返す。
func firstRegistrationAdmin(t *testing.T, gkillAPI *GkillServerAPI) *account.Account {
	t.Helper()
	admin, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(context.Background(), "admin")
	if err != nil {
		t.Fatalf("GetAccount failed: %v", err)
	}
	if admin == nil || admin.PasswordResetToken == nil {
		t.Fatal("初回起動の admin にリセットトークンが無い")
	}
	return admin
}

// expireFirstRegistrationToken は初回登録のトークンを期限切れにして、そのトークンを返す。
func expireFirstRegistrationToken(t *testing.T, gkillAPI *GkillServerAPI) string {
	t.Helper()
	admin := firstRegistrationAdmin(t, gkillAPI)
	expiration := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	admin.PasswordResetTokenExpiration = &expiration
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(context.Background(), admin); err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}
	return *admin.PasswordResetToken
}

// openTop はトップを開いたときに、登録画面へ送られたかと、付いていたトークンを返す。
func openTop(t *testing.T, gkillAPI *GkillServerAPI, mutate func(r *http.Request)) (redirected bool, token string) {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, "http://localhost:9999/", nil)
	r.RemoteAddr = "127.0.0.1:54321"
	if mutate != nil {
		mutate(r)
	}
	w := httptest.NewRecorder()
	if !gkillAPI.ifRedirectResetAdminAccountIsNotFound(w, r) {
		return false, ""
	}
	if w.Code != http.StatusTemporaryRedirect {
		t.Errorf("status = %d, want %d", w.Code, http.StatusTemporaryRedirect)
	}
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatalf("Location を読めない: %v", err)
	}
	if location.Path != "/register_first_account" {
		t.Errorf("転送先 = %q, want /register_first_account", location.Path)
	}
	return true, location.Query().Get("reset_token")
}

// 期限内なら、何度開いても同じトークンのまま登録画面へ送ること。
// 開くたびに出し直すと、先に開いた登録画面のトークンと、起動時に標準出力へ出した URL が使えなくなる。
func TestFirstRegistrationRedirect_KeepsValidToken(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()

	want := *firstRegistrationAdmin(t, gkillAPI).PasswordResetToken
	for range 2 {
		redirected, token := openTop(t, gkillAPI, nil)
		if !redirected {
			t.Fatal("登録画面へ送られない")
		}
		if token != want {
			t.Error("期限内なのにトークンが変わった")
		}
	}
}

// 期限切れなら、同じ端末から開いたときに出し直し、新しいトークンでパスワードを決められること（ADR-0725）。
func TestFirstRegistrationRedirect_RenewsExpiredToken(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()
	expired := expireFirstRegistrationToken(t, gkillAPI)

	before := time.Now()
	redirected, token := openTop(t, gkillAPI, nil)
	if !redirected {
		t.Fatal("登録画面へ送られない")
	}
	if token == "" || token == expired {
		t.Fatal("期限切れのトークンのまま登録画面へ送っている")
	}

	admin := firstRegistrationAdmin(t, gkillAPI)
	if !admin.IsPasswordResetTokenValid(token, time.Now()) {
		t.Error("転送先のトークンでパスワードを決められない")
	}
	if admin.IsPasswordResetTokenValid(expired, time.Now()) {
		t.Error("期限切れだったトークンが使えるようになっている")
	}
	// 期限は保存のときに秒より細かい部分が落ちうるので、1分の幅で見る
	wantExpiration := before.Add(account.PasswordResetTokenTTL)
	if admin.PasswordResetTokenExpiration == nil || admin.PasswordResetTokenExpiration.Sub(wantExpiration).Abs() > time.Minute {
		t.Errorf("出し直した期限 = %v, want %v 前後", admin.PasswordResetTokenExpiration, wantExpiration)
	}
	if !admin.IsAdmin || !admin.IsEnable || admin.PasswordHash != nil || admin.AllowPasswordlessLocalLogin {
		t.Error("トークンと期限のほかの欄が変わっている")
	}

	// もう一度開いても、出し直したトークンのまま
	if _, again := openTop(t, gkillAPI, nil); again != token {
		t.Error("出し直した直後にもう一度出し直している")
	}
}

// 同じ端末から直接来た要求でなければ、送らないだけでなく、トークンも出し直さないこと。
func TestFirstRegistrationRedirect_DoesNotRenewForOtherRequests(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()
	expired := expireFirstRegistrationToken(t, gkillAPI)

	cases := []struct {
		name   string
		mutate func(r *http.Request)
	}{
		{"別の端末", func(r *http.Request) { r.RemoteAddr = "192.0.2.10:54321" }},
		{"転送ヘッダ付き（同じ PC の上のトンネル）", func(r *http.Request) { r.Header.Set("X-Forwarded-For", "192.0.2.10") }},
		{"画面の表示ではない要求", func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "image") }},
		{"GET 以外", func(r *http.Request) { r.Method = http.MethodPost }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if redirected, _ := openTop(t, gkillAPI, c.mutate); redirected {
				t.Error("登録画面へ送っている")
			}
			if *firstRegistrationAdmin(t, gkillAPI).PasswordResetToken != expired {
				t.Error("トークンを出し直している")
			}
		})
	}
}

// 並んで開いても出し直すのは1回で、全員が同じ使えるトークンを受け取ること。
func TestFirstRegistrationRedirect_ConcurrentRequestsShareOneToken(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()
	expireFirstRegistrationToken(t, gkillAPI)

	tokens := make([]string, 8)
	var wg sync.WaitGroup
	for i := range tokens {
		wg.Go(func() { _, tokens[i] = openTop(t, gkillAPI, nil) })
	}
	wg.Wait()

	admin := firstRegistrationAdmin(t, gkillAPI)
	for i, token := range tokens {
		if !admin.IsPasswordResetTokenValid(token, time.Now()) {
			t.Errorf("%d 番目の要求が受け取ったトークンは使えない", i)
		}
	}
}

// 登録が済んでいるとき・ほかのアカウントもあるときは、期限切れのトークンが残っていても触らないこと。
// ほかの利用者がいる admin のトークンまで出し直すと、同じ端末を使える人が登録後も admin を取れてしまう。
func TestFirstRegistrationRedirect_LeavesRegisteredHomeAlone(t *testing.T) {
	t.Run("パスワードが決まっている", func(t *testing.T) {
		gkillAPI, cleanup := setupTestGkillServerAPI(t)
		defer cleanup()
		expired := expireFirstRegistrationToken(t, gkillAPI)
		admin := firstRegistrationAdmin(t, gkillAPI)
		passwordHash := "dummy"
		admin.PasswordHash = &passwordHash
		if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(context.Background(), admin); err != nil {
			t.Fatalf("UpdateAccount failed: %v", err)
		}
		assertNotRenewed(t, gkillAPI, expired)
	})
	t.Run("ほかのアカウントもある", func(t *testing.T) {
		gkillAPI, cleanup := setupTestGkillServerAPI(t)
		defer cleanup()
		expired := expireFirstRegistrationToken(t, gkillAPI)
		if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(context.Background(), &account.Account{UserID: "testuser", IsEnable: true}); err != nil {
			t.Fatalf("AddAccount failed: %v", err)
		}
		assertNotRenewed(t, gkillAPI, expired)
	})
}

// assertNotRenewed は、登録画面へ送らず、出し直す関数を直に呼んでもトークンが変わらないことを確かめる。
// 後者は、最初に読んでからロックを取るまでの間に登録が済んだ場合に当たる。
func assertNotRenewed(t *testing.T, gkillAPI *GkillServerAPI, want string) {
	t.Helper()
	if redirected, _ := openTop(t, gkillAPI, nil); redirected {
		t.Error("登録画面へ送っている")
	}
	renewed, err := gkillAPI.renewExpiredFirstRegistrationToken(context.Background())
	if err != nil || renewed != nil {
		t.Errorf("renewExpiredFirstRegistrationToken = (%v, %v), want (nil, nil)", renewed != nil, err)
	}
	if *firstRegistrationAdmin(t, gkillAPI).PasswordResetToken != want {
		t.Error("トークンを出し直している")
	}
}
