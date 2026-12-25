package common

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// fakeSetupServer は setup が呼び出す API だけを持つモックのサーバ。状態は実物の account.db に書くので、
// 2回目の実行は1回目の結果を見て動く（何度実行しても同じ結果になることをそのまま確かめられる）。
type fakeSetupServer struct {
	t         *testing.T
	configDir string
	mu        sync.Mutex
	events    *[]string
	// failPath と failUserID が一致した要求を1回だけ失敗させる（途中で止まった setup を作る）
	failPath   string
	failUserID string
	// sessions は有効なセッション（ID → 利用者）。本物と同じく、パスワードを設定した利用者のものは全部消える
	sessions map[string]string
	issued   int
}

// issueAdminSession は管理者のセッションを1つ作る。返す関数で消す。
func (f *fakeSetupServer) issueAdminSession(context.Context, string, string) (string, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.issued++
	sessionID := fmt.Sprintf("test_session_%d", f.issued)
	f.sessions[sessionID] = "admin"
	return sessionID, func() {
		f.mu.Lock()
		defer f.mu.Unlock()
		delete(f.sessions, sessionID)
	}, nil
}

func (f *fakeSetupServer) openDAO(ctx context.Context) account.AccountDAO {
	f.t.Helper()
	dao, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(f.configDir, "account.db"))
	if err != nil {
		f.t.Fatalf("open account dao: %v", err)
	}
	return dao
}

func (f *fakeSetupServer) record(event string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*f.events = append(*f.events, event)
}

func (f *fakeSetupServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	body, _ := io.ReadAll(r.Body)
	dao := f.openDAO(ctx)
	defer func() { _ = dao.Close(ctx) }()
	ok := map[string]any{"messages": []any{}, "errors": []any{}}
	if f.failPath == r.URL.Path && strings.Contains(string(body), `"`+f.failUserID+`"`) {
		f.failPath = ""
		ok["errors"] = []map[string]string{{"error_code": "ERR_TEST", "error_message": "stopped"}}
		_ = json.NewEncoder(w).Encode(ok)
		return
	}
	if r.URL.Path != "/api/set_new_password" {
		req := struct {
			SessionID string `json:"session_id"`
		}{}
		_ = json.Unmarshal(body, &req)
		f.mu.Lock()
		userID := f.sessions[req.SessionID]
		f.mu.Unlock()
		if userID != "admin" {
			ok["errors"] = []map[string]string{{"error_code": message.AccountSessionNotFoundError, "error_message": "no session"}}
			_ = json.NewEncoder(w).Encode(ok)
			return
		}
	}
	switch r.URL.Path {
	case "/api/set_new_password":
		req := req_res.SetNewPasswordRequest{}
		_ = json.Unmarshal(body, &req)
		a, _ := dao.GetAccount(ctx, req.UserID)
		if a == nil || a.PasswordResetToken == nil || *a.PasswordResetToken != req.ResetToken || len(req.NewPasswordSha256) != 64 {
			ok["errors"] = []map[string]string{{"error_code": "ERR_TEST", "error_message": "bad reset"}}
			break
		}
		hash := "hashed:" + req.NewPasswordSha256
		a.PasswordHash = &hash
		a.PasswordResetToken = nil
		a.PasswordResetTokenExpiration = nil
		_, _ = dao.UpdateAccount(ctx, a)
		f.mu.Lock()
		maps.DeleteFunc(f.sessions, func(_ string, userID string) bool { return userID == req.UserID })
		f.mu.Unlock()
		f.record("set_new_password:" + req.UserID)
	case "/api/add_user":
		req := req_res.AddAccountRequest{}
		_ = json.Unmarshal(body, &req)
		token := "token-" + req.AccountInfo.UserID
		expiration := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(24 * time.Hour * 365 * 100)
		_, _ = dao.AddAccount(ctx, &account.Account{
			UserID:                       req.AccountInfo.UserID,
			IsAdmin:                      req.AccountInfo.IsAdmin,
			IsEnable:                     req.AccountInfo.IsEnable,
			PasswordResetToken:           &token,
			PasswordResetTokenExpiration: &expiration,
		})
		f.record("add_user:" + req.AccountInfo.UserID)
	case "/api/get_server_configs":
		accounts, _ := dao.GetAllAccounts(ctx)
		ok["server_configs"] = []*server_config.ServerConfig{{EnableThisDevice: true, Device: "test_device", Accounts: accounts}}
		f.record("get_server_configs")
	case "/api/update_account_passwordless_local_login":
		req := req_res.UpdateAccountPasswordlessLocalLoginRequest{}
		_ = json.Unmarshal(body, &req)
		a, _ := dao.GetAccount(ctx, req.TargetUserID)
		a.AllowPasswordlessLocalLogin = req.Allow
		_, _ = dao.UpdateAccount(ctx, a)
		f.record("passwordless:" + req.TargetUserID)
	default:
		f.t.Errorf("想定外の API: %s", r.URL.Path)
	}
	_ = json.NewEncoder(w).Encode(ok)
}

// fakeSetupAutostart はログオン時タスクの操作を記録するだけ。
type fakeSetupAutostart struct{ server *fakeSetupServer }

func (a *fakeSetupAutostart) Register(context.Context, io.Writer) error {
	a.server.record("autostart:register")
	return nil
}
func (a *fakeSetupAutostart) Start(context.Context, io.Writer) error {
	a.server.record("autostart:start")
	return nil
}
func (a *fakeSetupAutostart) Stop(context.Context, io.Writer) error {
	a.server.record("autostart:stop")
	return nil
}

type setupTestHome struct {
	homeDir   string
	configDir string
	fromDir   string
	events    []string
	server    *fakeSetupServer
	endpoint  *LocalServerEndpoint
}

// newSetupTestHome は、サーバの初回起動の直後と同じ状態（admin がパスワード無し・リセットトークンあり）のホームを作る。
func newSetupTestHome(t *testing.T) *setupTestHome {
	t.Helper()
	ctx := context.Background()
	homeDir := t.TempDir()
	h := &setupTestHome{homeDir: homeDir, configDir: filepath.Join(homeDir, "configs"), fromDir: filepath.Join(homeDir, "bundled")}
	if err := os.MkdirAll(h.configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	dao, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(h.configDir, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	token := "admin-token"
	expiration := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC).Add(24 * time.Hour * 365 * 100)
	if _, err := dao.AddAccount(ctx, &account.Account{UserID: "admin", IsAdmin: true, IsEnable: true, PasswordResetToken: &token, PasswordResetTokenExpiration: &expiration}); err != nil {
		t.Fatal(err)
	}
	_ = dao.Close(ctx)
	writeBundledPlugin(t, h.fromDir, "gkill_plugin_alpha")
	writeBundledPlugin(t, h.fromDir, "gkill_plugin_beta")

	h.server = &fakeSetupServer{t: t, configDir: h.configDir, events: &h.events, sessions: map[string]string{}}
	srv := httptest.NewServer(h.server)
	t.Cleanup(srv.Close)
	h.endpoint = &LocalServerEndpoint{BaseURL: srv.URL, Device: "test_device", Client: srv.Client()}
	return h
}

func (h *setupTestHome) options(accountMode string, plugins string) setupRunOptions {
	return setupRunOptions{
		Account:     accountMode,
		Plugins:     parsePluginSelection(plugins),
		PluginsFrom: h.fromDir,
		HomeDir:     h.homeDir,
		ConfigDir:   h.configDir,
		Autostart:   &fakeSetupAutostart{server: h.server},
		Migrate: func(context.Context, io.Writer) error {
			h.server.record("migrate")
			return nil
		},
		WaitServer: func(context.Context) (*LocalServerEndpoint, error) {
			h.server.record("wait")
			return h.endpoint, nil
		},
		NewPassword:    func() (string, error) { return "random-password", nil },
		WindowsUser:    func() (string, error) { return `TESTPC\TestUser`, nil },
		IssueAdminSess: h.server.issueAdminSession,
	}
}

func (h *setupTestHome) account(t *testing.T, userID string) *account.Account {
	t.Helper()
	ctx := context.Background()
	dao, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(h.configDir, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dao.Close(ctx) }()
	a, err := dao.GetAccount(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// TestRunSetupQuickFreshRunsStepsInOrder は新規のクイックインストールの順序を固定する。
// 止める → 移行 → タスク登録 → （プラグイン）→ 起動 → 待つ → admin のフラグ → admin のパスワード → 利用者を作る → 利用者のフラグ → 利用者のパスワード → AI 連携。
// フラグはパスワードより先（途中で止まっても続きから用意できる。TestRunSetupRetryAfterFailureLeavesUsableAccounts）。
// 移行より前に起動すると移行が止まり、起動より前に API を呼び出すと繋がらない。AI 連携は、MCP が入る利用者（フラグつき）ができてから。
func TestRunSetupQuickFreshRunsStepsInOrder(t *testing.T) {
	h := newSetupTestHome(t)
	opts := h.options(setupAccountQuick, pluginSelectionNone)
	opts.AIClients = func(context.Context, *LocalServerEndpoint, io.Writer) error {
		h.server.record("ai_clients")
		return nil
	}
	var out strings.Builder
	if err := runSetup(context.Background(), opts, &out); err != nil {
		t.Fatalf("runSetup: %v\n%s", err, out.String())
	}
	want := []string{
		"autostart:stop", "migrate", "autostart:register", "autostart:start", "wait",
		"passwordless:admin", "set_new_password:admin",
		"add_user:testuser", "passwordless:testuser", "get_server_configs", "set_new_password:testuser", "ai_clients",
	}
	if !slices.Equal(h.events, want) {
		t.Errorf("手順の順序\n got  %v\n want %v", h.events, want)
	}
	if !strings.Contains(out.String(), "user_id: testuser\n") || !strings.Contains(out.String(), "url: "+h.endpoint.BaseURL+"/\n") {
		t.Errorf("利用者 ID と URL が出ていない:\n%s", out.String())
	}
	if a := h.account(t, "testuser"); a == nil || a.PasswordHash == nil || !a.AllowPasswordlessLocalLogin || a.IsAdmin {
		t.Errorf("利用者の状態がおかしい: %+v", a)
	}
	if len(h.server.sessions) != 0 {
		t.Errorf("管理者のセッションが残っている: %v", h.server.sessions)
	}
}

// TestRunSetupQuickFreshAgainstRealServer は、新規のクイックインストールのアカウントの用意が、本物のサーバを相手に最後まで通ることを確かめる。
// モックだけで見ていたとき、管理者のパスワードを設定するとサーバが管理者のセッションを全部消すことを再現できておらず、
// 新しい PC へのインストールが ERR000013 で必ず止まるのに、テストは通っていた。
func TestRunSetupQuickFreshAgainstRealServer(t *testing.T) {
	newHomeForCacheCommand(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	origAddress := gkill_options.ServerAddress
	gkill_options.ServerAddress = listener.Addr().String()
	t.Cleanup(func() { gkill_options.ServerAddress = origAddress })
	if err := errors.Join(listener.Close(), InitGkillServerAPI()); err != nil {
		t.Fatal(err)
	}
	serveCtx, stopServer := context.WithCancel(context.Background())
	served := make(chan error, 1)
	go func() { served <- gkillServerAPI.Serve(serveCtx) }()
	t.Cleanup(func() {
		stopServer()
		if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
			t.Errorf("サーバの終了: %v", err)
		}
		if err := gkillServerAPI.Close(); err != nil {
			t.Errorf("サーバの後片付け: %v", err)
		}
	})

	h := &setupTestHome{homeDir: gkill_options.GkillHomeDir, configDir: gkill_options.ConfigDir, fromDir: t.TempDir()}
	h.server = &fakeSetupServer{t: t, events: &h.events}
	opts := h.options(setupAccountQuick, pluginSelectionNone)
	opts.WaitServer = waitLocalServer(h.configDir, time.Minute)
	opts.IssueAdminSess = issueLocalAdminSession
	// 2回目は修復。すでにあるアカウントのまま成功する
	for _, name := range []string{"新規", "修復"} {
		var out strings.Builder
		if err := runSetup(context.Background(), opts, &out); err != nil {
			t.Fatalf("%s: %v\n%s", name, err, out.String())
		}
		for _, userID := range []string{"admin", "testuser"} {
			a := h.account(t, userID)
			if a == nil || a.PasswordHash == nil || a.PasswordResetToken != nil || !a.AllowPasswordlessLocalLogin {
				t.Errorf("%s: %s が使えない: %+v", name, userID, a)
			}
		}
	}
}

// TestRunSetupSecondRunWritesNothing は修復（同じ手順をもう一度）でアカウントへの書き込みが1本も無いことを固定する。
// 管理者が後から外したフラグも戻さない。
func TestRunSetupSecondRunWritesNothing(t *testing.T) {
	h := newSetupTestHome(t)
	if err := runSetup(context.Background(), h.options(setupAccountQuick, pluginSelectionNone), io.Discard); err != nil {
		t.Fatal(err)
	}
	// 管理者がフラグを外した、という状態にする
	ctx := context.Background()
	dao, _ := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(h.configDir, "account.db"))
	a, _ := dao.GetAccount(ctx, "testuser")
	a.AllowPasswordlessLocalLogin = false
	_, _ = dao.UpdateAccount(ctx, a)
	_ = dao.Close(ctx)

	h.events = nil
	if err := runSetup(context.Background(), h.options(setupAccountQuick, pluginSelectionNone), io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, event := range h.events {
		if strings.Contains(event, ":") && !strings.HasPrefix(event, "autostart:") {
			t.Errorf("2回目にアカウントを書いた: %s（全体 %v）", event, h.events)
		}
	}
	if h.account(t, "testuser").AllowPasswordlessLocalLogin {
		t.Error("管理者が外したフラグが修復で戻った")
	}
}

// TestRunSetupCustomIgnoresAdminPasswordWhenAdminIsSet は、admin が設定済みなら管理者パスワードの入力を無視し、
// フラグも作った利用者にだけ付けることを固定する。
func TestRunSetupCustomIgnoresAdminPasswordWhenAdminIsSet(t *testing.T) {
	h := newSetupTestHome(t)
	ctx := context.Background()
	dao, _ := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(h.configDir, "account.db"))
	admin, _ := dao.GetAccount(ctx, "admin")
	hash := "already-set"
	admin.PasswordHash = &hash
	admin.PasswordResetToken = nil
	_, _ = dao.UpdateAccount(ctx, admin)
	_ = dao.Close(ctx)

	accountFile := filepath.Join(t.TempDir(), "account.txt")
	if err := os.WriteFile(accountFile, []byte("\ufeffuser_id=testuser2\r\npassword=p@ss=word\r\nadmin_password=ignored-admin\r\npasswordless_local_login=true\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := h.options(setupAccountCustom, "gkill_plugin_alpha")
	opts.AccountFile = accountFile
	if err := runSetup(ctx, opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{
		"autostart:stop", "migrate", "autostart:register", "autostart:start", "wait",
		"add_user:testuser2", "passwordless:testuser2", "get_server_configs", "set_new_password:testuser2",
	}
	if !slices.Equal(h.events, want) {
		t.Errorf("got  %v\nwant %v", h.events, want)
	}
	if _, err := os.Stat(accountFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("パスワードを含む入力ファイルが残っている")
	}
	if got := h.account(t, "testuser2").PasswordHash; got == nil || *got != "hashed:"+passwordSha256Hex("p@ss=word") {
		t.Errorf("パスワードが入力どおりでない（= を含む値を切っていないか）: %v", got)
	}
	if !pluginInstalled(pluginUserDirIn(h.homeDir, "testuser2"), "gkill_plugin_alpha") || pluginInstalled(pluginUserDirIn(h.homeDir, "testuser2"), "gkill_plugin_beta") {
		t.Error("選んだプラグインだけが入っていない")
	}
}

// TestRunSetupRetryAfterFailureLeavesUsableAccounts は、アカウントを用意する途中で失敗しても、もう一度実行すれば
// 利用者と管理者の両方が使える形（パスワードとフラグの両方がある）になることを固定する。
// 以前はフラグをパスワードの後に付けていて、間で失敗すると、誰も知らないパスワードだけが決まってフラグの無い、誰も入れない利用者が残っていた。
func TestRunSetupRetryAfterFailureLeavesUsableAccounts(t *testing.T) {
	const passwordAPI, flagAPI = "/api/set_new_password", "/api/update_account_passwordless_local_login"
	customFile := func(t *testing.T) string {
		accountFile := filepath.Join(t.TempDir(), "account.txt")
		if err := os.WriteFile(accountFile, []byte("user_id=testuser\npassword=\npasswordless_local_login=true\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return accountFile
	}
	cases := map[string]struct{ mode, failPath, failUserID string }{
		"クイック・管理者のフラグ":   {setupAccountQuick, flagAPI, "admin"},
		"クイック・管理者のパスワード": {setupAccountQuick, passwordAPI, "admin"},
		"クイック・利用者のパスワード": {setupAccountQuick, passwordAPI, "testuser"},
		"カスタム・利用者のフラグ":   {setupAccountCustom, flagAPI, "testuser"},
		"カスタム・利用者のパスワード": {setupAccountCustom, passwordAPI, "testuser"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newSetupTestHome(t)
			run := func() error {
				opts := h.options(c.mode, pluginSelectionNone)
				if c.mode == setupAccountCustom {
					opts.AccountFile = customFile(t)
				}
				return runSetup(context.Background(), opts, io.Discard)
			}
			h.server.failPath, h.server.failUserID = c.failPath, c.failUserID
			if err := run(); err == nil {
				t.Fatal("途中で失敗させたのに成功した")
			}
			if err := run(); err != nil {
				t.Fatalf("やり直し: %v", err)
			}
			for _, userID := range []string{"testuser", "admin"} {
				a := h.account(t, userID)
				if a == nil || a.PasswordHash == nil || a.PasswordResetToken != nil || !a.AllowPasswordlessLocalLogin {
					t.Errorf("やり直しても %s が使えない: %+v", userID, a)
				}
			}
		})
	}
}

// TestRunSetupKeepTouchesNoAccounts は保守（--account keep）で、アカウントの API を1本も呼ばないことと、
// プラグインの入れ替え先を一般の利用者（1人）から決めることを固定する。
func TestRunSetupKeepTouchesNoAccounts(t *testing.T) {
	h := newSetupTestHome(t)
	if err := runSetup(context.Background(), h.options(setupAccountQuick, "gkill_plugin_alpha"), io.Discard); err != nil {
		t.Fatal(err)
	}
	h.events = nil
	if err := runSetup(context.Background(), h.options(setupAccountKeep, "gkill_plugin_beta"), io.Discard); err != nil {
		t.Fatal(err)
	}
	want := []string{"autostart:stop", "migrate", "autostart:register", "autostart:start", "wait"}
	if !slices.Equal(h.events, want) {
		t.Errorf("got  %v\nwant %v", h.events, want)
	}
	userDir := pluginUserDirIn(h.homeDir, "testuser")
	if pluginInstalled(userDir, "gkill_plugin_alpha") || !pluginInstalled(userDir, "gkill_plugin_beta") {
		t.Error("プラグインが選び直したとおりになっていない")
	}
}

// TestRunSetupRejectsBadInputBeforeAnyChange は、入力の誤りでは何も変えずに止まることを固定する（タスクも止めない）。
func TestRunSetupRejectsBadInputBeforeAnyChange(t *testing.T) {
	h := newSetupTestHome(t)
	accountFile := filepath.Join(t.TempDir(), "account.txt")
	if err := os.WriteFile(accountFile, []byte("user_id=admin\npassword=x\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := h.options(setupAccountCustom, pluginSelectionNone)
	opts.AccountFile = accountFile
	if err := runSetup(context.Background(), opts, io.Discard); err == nil {
		t.Fatal("admin を利用者 ID にした入力が通った")
	}
	if len(h.events) != 0 {
		t.Errorf("入力の誤りなのに何かを変えた: %v", h.events)
	}
	if _, err := os.Stat(accountFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("失敗しても入力ファイルは消す（パスワードを残さない）")
	}
}

// TestRunSetupCustomBlankPasswordWithPasswordless は、カスタムでパスワードを空にしても、
// 「この PC からはパスワードなしで入る」のフラグを付けるなら進めることを固定する。
// パスワードはクイックと同じく乱数を設定して捨てる（未設定のままにすると、リセット待ちとしてログインから弾かれる。ADR-0715）。
func TestRunSetupCustomBlankPasswordWithPasswordless(t *testing.T) {
	cases := map[string]string{
		"empty password":   "user_id=testuser2\npassword=\nadmin_password=\npasswordless_local_login=true\n",
		"password omitted": "user_id=testuser2\npasswordless_local_login=true\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			h := newSetupTestHome(t)
			accountFile := filepath.Join(t.TempDir(), "account.txt")
			if err := os.WriteFile(accountFile, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			opts := h.options(setupAccountCustom, pluginSelectionNone)
			opts.AccountFile = accountFile
			if err := runSetup(context.Background(), opts, io.Discard); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(h.events, "passwordless:testuser2") {
				t.Errorf("パスワードなしのフラグが付いていない: %v", h.events)
			}
			if got := h.account(t, "testuser2").PasswordHash; got == nil || *got != "hashed:"+passwordSha256Hex("random-password") {
				t.Errorf("乱数のパスワードが設定されていない: %v", got)
			}
		})
	}
}

// TestRunSetupCustomBlankPasswordWithoutPasswordlessIsRejected は、フラグを付けないのにパスワードが空なら、
// 何も変えずに止まることを固定する（誰も入れないアカウントを作らない）。
func TestRunSetupCustomBlankPasswordWithoutPasswordlessIsRejected(t *testing.T) {
	h := newSetupTestHome(t)
	accountFile := filepath.Join(t.TempDir(), "account.txt")
	if err := os.WriteFile(accountFile, []byte("user_id=testuser2\npassword=\npasswordless_local_login=false\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	opts := h.options(setupAccountCustom, pluginSelectionNone)
	opts.AccountFile = accountFile
	err := runSetup(context.Background(), opts, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "パスワードが空です") {
		t.Fatalf("error = %v, want it to say the password is empty", err)
	}
	if len(h.events) != 0 {
		t.Errorf("入力の誤りなのに何かを変えた: %v", h.events)
	}
	if _, err := os.Stat(accountFile); !errors.Is(err, os.ErrNotExist) {
		t.Error("失敗しても入力ファイルは消す（パスワードを残さない）")
	}
}

func TestQuickSetupUserID(t *testing.T) {
	cases := map[string]string{
		`TESTPC\TestUser`: "testuser",
		"testuser":        "testuser",
		`TESTPC\admin`:    "user",
		`TESTPC\利用者`:      "user",
		`TESTPC\.hidden`:  "user",
		"":                "user",
		`TESTPC\a.b-c_d`:  "a.b-c_d",
		`TESTPC\user one`: "user",
	}
	for in, want := range cases {
		if got := quickSetupUserID(in); got != want {
			t.Errorf("quickSetupUserID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestReadSetupAccountFileRejectsBrokenInput(t *testing.T) {
	cases := map[string]string{
		"unknown key":     "user_id=testuser\npassword=x\nfoo=bar\n",
		"no user_id":      "password=x\n",
		"bad user id":     "user_id=../x\npassword=x\n",
		"bad bool":        "user_id=testuser\npassword=x\npasswordless_local_login=maybe\n",
		"not key=value":   "user_id=testuser\npassword=x\njunk\n",
		"admin as userid": "user_id=admin\npassword=x\n",
	}
	for name, content := range cases {
		path := filepath.Join(t.TempDir(), "account.txt")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := readSetupAccountFile(path); err == nil {
			t.Errorf("%s: 通ってしまった", name)
		}
	}
}

// custom で入れたパスワードは、空でなければ 8 文字以上（画面の MIN_PASSWORD_LENGTH と同じ）。空欄は今までどおり通す。
func TestCheckSetupPasswordLength(t *testing.T) {
	cases := []struct {
		name    string
		input   setupAccountInput
		wantErr bool
	}{
		{"空欄は通す", setupAccountInput{Password: "", AdminPassword: ""}, false},
		{"8 文字は通す", setupAccountInput{Password: "abcdefgh", AdminPassword: "abcdefgh"}, false},
		{"日本語 8 文字は通す（バイト数ではなく文字数）", setupAccountInput{Password: "あいうえおかきく"}, false},
		{"7 文字は断る", setupAccountInput{Password: "abcdefg"}, true},
		{"管理者の 7 文字も断る", setupAccountInput{Password: "abcdefgh", AdminPassword: "abcdefg"}, true},
	}
	for _, c := range cases {
		input := c.input
		if err := checkSetupPasswordLength(&input); (err != nil) != c.wantErr {
			t.Errorf("%s: err = %v, wantErr %v", c.name, err, c.wantErr)
		}
	}
}

func TestPasswordSha256HexMatchesClient(t *testing.T) {
	// クライアントの compute_password_sha256 と同じ（SHA-256("") の既知の値。仕様値）
	if got := passwordSha256Hex(""); got != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Errorf("passwordSha256Hex(\"\") = %s", got)
	}
}

// TestWaitLocalServerWritesNothingToServerConfigDB は、起動待ちが server_config.db を読み取り専用で開き、
// サーバが作り始めたばかりの DB に何も書かないことを固定する。書くとサーバのバージョンの確認と競合し、
// 新規のホームでサーバのほうが UNIQUE 違反で異常終了し、setup が2分待ち続けた（ADR-0225）。
func TestWaitLocalServerWritesNothingToServerConfigDB(t *testing.T) {
	configDir := t.TempDir()
	filename := filepath.Join(configDir, migration.ServerConfigDBName)
	if err := os.WriteFile(filename, nil, 0o600); err != nil {
		t.Fatalf("failed to create empty db file: %v", err)
	}

	if _, err := waitLocalServer(configDir, 1200*time.Millisecond)(context.Background()); err == nil {
		t.Fatal("表の無い server_config.db で、サーバが応答したと答えた")
	}
	info, err := os.Stat(filename)
	if err != nil {
		t.Fatalf("failed to stat db file: %v", err)
	}
	if info.Size() != 0 {
		t.Fatalf("起動待ちが server_config.db に %d バイト書いた", info.Size())
	}
}

// TestWaitLocalServerReturnsEndpointFromServerConfigDB は、サーバが設定を書き終えて待ち受けを始めたら、
// 起動待ちがその宛先を返し、server_config.db の中身は変えないことを固定する。
func TestWaitLocalServerReturnsEndpointFromServerConfigDB(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	port := server.URL[strings.LastIndex(server.URL, ":")+1:]

	configDir := t.TempDir()
	filename := filepath.Join(configDir, migration.ServerConfigDBName)
	writer, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("failed to create server config dao: %v", err)
	}
	if _, err := writer.AddServerConfig(ctx, &server_config.ServerConfig{
		EnableThisDevice:     true,
		Device:               "test_device",
		IsLocalOnlyAccess:    true,
		Address:              "127.0.0.1:" + port,
		UploadSizeLimitMonth: -1,
	}); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	if err := writer.Close(ctx); err != nil {
		t.Fatalf("failed to close server config dao: %v", err)
	}
	before, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("failed to read db file: %v", err)
	}

	endpoint, err := waitLocalServer(configDir, 10*time.Second)(ctx)
	if err != nil {
		t.Fatalf("waitLocalServer failed: %v", err)
	}
	if endpoint.BaseURL != "http://localhost:"+port || endpoint.Device != "test_device" {
		t.Errorf("endpoint = %s / %s", endpoint.BaseURL, endpoint.Device)
	}
	after, err := os.ReadFile(filename)
	if err != nil {
		t.Fatalf("failed to read db file: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("起動待ちのあと、server_config.db の中身が変わった")
	}
}

// TestRunSetupAIClientsFailureFinishesOtherSteps は、AI 連携の失敗（Claude Desktop が起動中など）で
// ほかの手順を止めないことを固定する。失敗は最後に返し、インストーラーが画面に出す。
func TestRunSetupAIClientsFailureFinishesOtherSteps(t *testing.T) {
	h := newSetupTestHome(t)
	opts := h.options(setupAccountQuick, pluginSelectionNone)
	opts.AIClients = func(context.Context, *LocalServerEndpoint, io.Writer) error {
		return errors.New("Claude Desktop が起動しています")
	}
	var out strings.Builder
	err := runSetup(context.Background(), opts, &out)
	if err == nil || !strings.Contains(err.Error(), "Claude Desktop が起動しています") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(out.String(), "url: "+h.endpoint.BaseURL+"/\n") {
		t.Errorf("URL が出ていない:\n%s", out.String())
	}
	if a := h.account(t, "testuser"); a == nil || !a.AllowPasswordlessLocalLogin {
		t.Errorf("アカウントが作られていない: %+v", a)
	}
}

// TestSetupAIClientsStepRejectsBadInputBeforeAnyChange は、未対応のアプリ名・種別を setup の最初で止めることを固定する。
func TestSetupAIClientsStepRejectsBadInputBeforeAnyChange(t *testing.T) {
	if _, err := setupAIClientsStep("claude_desktop,unknown_app", "read"); err == nil {
		t.Error("未対応のアプリ名を受け付けた")
	}
	if _, err := setupAIClientsStep("claude_desktop", "admin"); err == nil {
		t.Error("未対応の種別を受け付けた")
	}
	if _, err := setupAIClientsStep("", "read"); err != nil {
		t.Errorf("空（全部外す）を受け付けない: %v", err)
	}
}

// addExistingAccount は、setup の前からいた利用者（パスワードあり・フラグなし）を足す。
func (h *setupTestHome) addExistingAccount(t *testing.T, userID string, enable bool) {
	t.Helper()
	ctx := context.Background()
	dao, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(h.configDir, "account.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = dao.Close(ctx) }()
	hash := "existing-hash"
	if _, err := dao.AddAccount(ctx, &account.Account{UserID: userID, IsEnable: enable, PasswordHash: &hash}); err != nil {
		t.Fatal(err)
	}
}

// setupStepsWithoutAccounts は、アカウントの API を1本も呼ばない setup の手順。
var setupStepsWithoutAccounts = []string{"autostart:stop", "migrate", "autostart:register", "autostart:start", "wait"}

// TestRunSetupQuickUsesExistingAccount は、一般の利用者がもういるホームでは、クイックでもアカウントを作らず、
// パスワードもフラグも変えないことを固定する。以前は Windows の利用者名で新しいアカウントを作り、フラグがそちらにだけ付くので、
// zip 版などから移った人が、記録の無いアカウントへ自動でログインしていた。
func TestRunSetupQuickUsesExistingAccount(t *testing.T) {
	cases := map[string]struct {
		users      []string
		wantUserID string
	}{
		"Windows の利用者名と違う ID が1人": {[]string{"testuser2"}, "testuser2"},
		"Windows の利用者名と同じ ID が1人": {[]string{"testuser"}, "testuser"},
		"2人（どちらの物か決められない）":        {[]string{"testuser2", "testuser3"}, ""},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			h := newSetupTestHome(t)
			for _, userID := range c.users {
				h.addExistingAccount(t, userID, true)
			}
			opts := h.options(setupAccountQuick, "")
			// クイックのインストーラーが渡すのはこの形（プラグインは1つも選ばれていない）
			opts.Plugins = pluginSelectionFromComponents("main")
			var out strings.Builder
			if err := runSetup(context.Background(), opts, &out); err != nil {
				t.Fatalf("runSetup: %v\n%s", err, out.String())
			}
			if !slices.Equal(h.events, setupStepsWithoutAccounts) {
				t.Errorf("アカウントの API を呼んだ\n got  %v\n want %v", h.events, setupStepsWithoutAccounts)
			}
			for _, userID := range c.users {
				a := h.account(t, userID)
				if a == nil || a.PasswordHash == nil || *a.PasswordHash != "existing-hash" || a.AllowPasswordlessLocalLogin {
					t.Errorf("今あるアカウント %s が変わった: %+v", userID, a)
				}
			}
			if !slices.Contains(c.users, "testuser") && h.account(t, "testuser") != nil {
				t.Error("Windows の利用者名のアカウントを作った")
			}
			if admin := h.account(t, "admin"); admin.PasswordHash != nil || admin.AllowPasswordlessLocalLogin {
				t.Errorf("管理者の設定が変わった: %+v", admin)
			}
			if got := strings.Contains(out.String(), "\nuser_id: "+c.wantUserID+"\n"); got != (c.wantUserID != "") {
				t.Errorf("user_id の出力が違う（want %q）:\n%s", c.wantUserID, out.String())
			}
		})
	}
}

// TestRunSetupQuickIgnoresDisabledUsers は、有効な一般の利用者がいなければ、クイックが今までどおり作ることを固定する。
func TestRunSetupQuickIgnoresDisabledUsers(t *testing.T) {
	h := newSetupTestHome(t)
	h.addExistingAccount(t, "testuser2", false)
	if err := runSetup(context.Background(), h.options(setupAccountQuick, pluginSelectionNone), io.Discard); err != nil {
		t.Fatal(err)
	}
	if a := h.account(t, "testuser"); a == nil || !a.AllowPasswordlessLocalLogin {
		t.Errorf("アカウントが作られていない: %+v", a)
	}
}

// TestRunSetupQuickReadsAccountsBeforeMigrate は、移行の前の古い account.db でも、今いる利用者を見つけることを固定する。
// DAO は古い DB を開かない（ADR-0224）ので、DAO で読むと「誰もいない」か、移行の前に失敗するかになる。
func TestRunSetupQuickReadsAccountsBeforeMigrate(t *testing.T) {
	h := newSetupTestHome(t)
	h.addExistingAccount(t, "testuser2", true)
	ctx := context.Background()
	filename := filepath.Join(h.configDir, "account.db")
	db, err := sql.Open("sqlite", filename)
	if err != nil {
		t.Fatal(err)
	}
	// 1.1.0 の形に戻す（1.2.0 で足した列を消し、バージョンの行を書き換える）
	for _, statement := range []string{
		`ALTER TABLE ACCOUNT DROP COLUMN ALLOW_PASSWORDLESS_LOCAL_LOGIN`,
		`UPDATE GKILL_META_INFO SET VALUE = '1.1.0' WHERE KEY = 'SCHEMA_VERSION_ACCOUNT'`,
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}
	opts := h.options(setupAccountQuick, "gkill_plugin_alpha")
	opts.Migrate = func(ctx context.Context, _ io.Writer) error {
		h.server.record("migrate")
		defer func() { _ = db.Close() }()
		return account.MigrateAccount110To120(ctx, db)
	}
	if err := runSetup(ctx, opts, io.Discard); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(h.events, setupStepsWithoutAccounts) {
		t.Errorf("got  %v\nwant %v", h.events, setupStepsWithoutAccounts)
	}
	if !pluginInstalled(pluginUserDirIn(h.homeDir, "testuser2"), "gkill_plugin_alpha") {
		t.Error("プラグインが、今いる利用者に入っていない")
	}
}

// TestRunSetupKeepsPluginsOfExistingUser は、初めてのインストール（quick / custom）が、今いる利用者のプラグインと設定を消さないことを固定する。
// インストーラーの選択の画面は、その利用者に何が入っているかを知らない。選ばれなかったものを外すと、config.json ごと消える。
func TestRunSetupKeepsPluginsOfExistingUser(t *testing.T) {
	for _, mode := range []string{setupAccountQuick, setupAccountCustom} {
		for _, components := range []string{"main", `main,plugins,plugins\gkill_plugin_beta`} {
			t.Run(mode+" "+components, func(t *testing.T) {
				h := newSetupTestHome(t)
				h.addExistingAccount(t, "testuser2", true)
				userDir := pluginUserDirIn(h.homeDir, "testuser2")
				alphaDir := filepath.Join(userDir, "gkill_plugin_alpha")
				if err := os.MkdirAll(alphaDir, 0o755); err != nil {
					t.Fatal(err)
				}
				for file, content := range map[string]string{"manifest.json": "old", "config.json": "mine"} {
					if err := os.WriteFile(filepath.Join(alphaDir, file), []byte(content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				opts := h.options(mode, "")
				opts.Plugins = pluginSelectionFromComponents(components)
				if mode == setupAccountCustom {
					opts.AccountFile = filepath.Join(t.TempDir(), "account.txt")
					if err := os.WriteFile(opts.AccountFile, []byte("user_id=testuser2\npassword=\npasswordless_local_login=true\n"), 0o600); err != nil {
						t.Fatal(err)
					}
				}
				if err := runSetup(context.Background(), opts, io.Discard); err != nil {
					t.Fatal(err)
				}
				if got := readFileString(t, filepath.Join(alphaDir, "config.json")); got != "mine" {
					t.Errorf("config.json が変わった: %q", got)
				}
				if got := readFileString(t, filepath.Join(alphaDir, "manifest.json")); got == "old" {
					t.Error("入っていたプラグインが新しいものに入れ替わっていない")
				}
				if got, want := pluginInstalled(userDir, "gkill_plugin_beta"), strings.Contains(components, "beta"); got != want {
					t.Errorf("gkill_plugin_beta が入っているか = %v, want %v", got, want)
				}
			})
		}
	}
}

// TestRunSetupQuickStopsWhenAccountsAreUnreadable は、今あるアカウントを確かめられないとき、何も変えずに止まることを固定する。
func TestRunSetupQuickStopsWhenAccountsAreUnreadable(t *testing.T) {
	h := newSetupTestHome(t)
	if err := os.WriteFile(filepath.Join(h.configDir, "account.db"), []byte(strings.Repeat("not a database ", 100)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := runSetup(context.Background(), h.options(setupAccountQuick, pluginSelectionNone), io.Discard); err == nil {
		t.Fatal("アカウントを確かめられないのに進んだ")
	}
	if len(h.events) != 0 {
		t.Errorf("確かめられないのに何かを変えた: %v", h.events)
	}
}

// TestRunSetupDetectListsGeneralUsers は、インストーラーが読む `setup detect` の行の形と、
// 新規のホームでは何も出さず何も作らないことを固定する。
func TestRunSetupDetectListsGeneralUsers(t *testing.T) {
	h := newSetupTestHome(t)
	h.addExistingAccount(t, "testuser3", true)
	h.addExistingAccount(t, "testuser2", true)
	h.addExistingAccount(t, "testuser4", false)
	var out strings.Builder
	if err := runSetupDetect(context.Background(), h.configDir, &out); err != nil {
		t.Fatal(err)
	}
	if want := "user_id=testuser2\nuser_id=testuser3\n"; out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}

	out.Reset()
	configDir := filepath.Join(t.TempDir(), "configs")
	if err := runSetupDetect(context.Background(), configDir, &out); err != nil || out.String() != "" {
		t.Errorf("新規のホームで err = %v, out = %q", err, out.String())
	}
	if _, err := os.Stat(configDir); !errors.Is(err, os.ErrNotExist) {
		t.Error("調べただけで configs フォルダを作った")
	}
}
