package common

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// stdio の MCP の自己発行セッション（ADR-0638）の検査。

// newMCPLocalSessionTestConfigDir は account.db に複数のアカウントを登録した config ディレクトリを返す。
func newMCPLocalSessionTestConfigDir(t *testing.T, accounts ...*account.Account) string {
	t.Helper()
	ctx := context.Background()
	// t.TempDir ではなく os.MkdirTemp なのは、SQLite のハンドルが残ると Windows で自動削除が失敗するため（newTestConfigDir と同じ）。
	dir, err := os.MkdirTemp("", "gkill_mcp_local_session_test_*")
	if err != nil {
		t.Fatalf("MkdirTemp: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })

	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(dir, "account.db"))
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl: %v", err)
	}
	for _, acc := range accounts {
		if _, err := accountDAO.AddAccount(ctx, acc); err != nil {
			t.Fatalf("AddAccount %s: %v", acc.UserID, err)
		}
	}
	if err := accountDAO.Close(ctx); err != nil {
		t.Fatalf("account dao close: %v", err)
	}
	return dir
}

func stdioSettings(client mcp.ClientConfig) mcp.Settings {
	return mcp.Settings{Kind: "read", Transport: "stdio", Client: client}
}

func TestMCPLocalSessionApplies(t *testing.T) {
	cases := []struct {
		name     string
		settings mcp.Settings
		want     bool
	}{
		{"stdio, no credentials, default base URL", stdioSettings(mcp.ClientConfig{}), true},
		{"stdio, localhost", stdioSettings(mcp.ClientConfig{BaseURL: "http://localhost:9999"}), true},
		{"stdio, 127.0.0.1 with https", stdioSettings(mcp.ClientConfig{BaseURL: "https://127.0.0.1:9999"}), true},
		{"stdio, [::1]", stdioSettings(mcp.ClientConfig{BaseURL: "http://[::1]:9999"}), true},
		{"stdio, user only", stdioSettings(mcp.ClientConfig{UserID: "testuser"}), true},
		// 外から来た利用者に手元の利用者のセッションを渡さない
		{"http transport", mcp.Settings{Transport: "http"}, false},
		// 資格情報が与えられていれば従来どおりそれを使う
		{"password hash given", stdioSettings(mcp.ClientConfig{PasswordSha256: "abc"}), false},
		{"plain password given", stdioSettings(mcp.ClientConfig{Password: "pw"}), false},
		{"session id given", stdioSettings(mcp.ClientConfig{SessionID: "sess"}), false},
		// 手元の configs に書いたセッションは、ほかの PC の gkill では使えない
		{"remote host", stdioSettings(mcp.ClientConfig{BaseURL: "https://gkill.example.com"}), false},
		{"LAN address", stdioSettings(mcp.ClientConfig{BaseURL: "http://192.0.2.10:9999"}), false},
		{"broken URL", stdioSettings(mcp.ClientConfig{BaseURL: "http://%zz"}), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := mcpLocalSessionApplies(tc.settings); got != tc.want {
				t.Errorf("mcpLocalSessionApplies = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestResolveMCPLocalUser(t *testing.T) {
	ctx := context.Background()
	resetToken := "reset-token"
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true},
		&account.Account{UserID: "admin", IsAdmin: true, IsEnable: true, AllowPasswordlessLocalLogin: true},
		&account.Account{UserID: "testuser_nomark", IsEnable: true},
		&account.Account{UserID: "testuser_disabled", IsEnable: false, AllowPasswordlessLocalLogin: true},
		&account.Account{UserID: "testuser_reset", IsEnable: true, AllowPasswordlessLocalLogin: true, PasswordResetToken: &resetToken},
	)

	cases := []struct {
		name    string
		userID  string
		want    string
		wantErr string
	}{
		// 省略時は自動ログインと同じ規則（フラグ・有効・リセット待ちでない・管理者でない利用者がちょうど1人）
		{"omitted picks the single passwordless user", "", "testuser", ""},
		{"named passwordless user", "testuser", "testuser", ""},
		// 管理者でもフラグがあれば名前を指定すれば入れる（ブラウザのパスワードなしログインと同じ）
		{"named passwordless admin", "admin", "admin", ""},
		{"no mark needs a password", "testuser_nomark", "", "needs a password"},
		{"disabled", "testuser_disabled", "", "is disabled"},
		{"waiting for reset", "testuser_reset", "", "waiting for a password reset"},
		{"unknown", "testuser_unknown", "", "was not found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveMCPLocalUser(ctx, dir, tc.userID)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("resolveMCPLocalUser: %v", err)
			}
			if got != tc.want {
				t.Errorf("user = %q, want %q", got, tc.want)
			}
		})
	}
}

// フラグのある一般の利用者が2人いると、どちらで入るかを並び順で決めない（ADR-0715 の自動ログインと同じ）
func TestResolveMCPLocalUser_AmbiguousWhenTwoPasswordlessUsers(t *testing.T) {
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser_a", IsEnable: true, AllowPasswordlessLocalLogin: true},
		&account.Account{UserID: "testuser_b", IsEnable: true, AllowPasswordlessLocalLogin: true},
	)
	_, err := resolveMCPLocalUser(context.Background(), dir, "")
	if err == nil || !strings.Contains(err.Error(), "Set GKILL_USER") {
		t.Fatalf("error = %v, want it to ask for GKILL_USER", err)
	}
}

func TestNewMCPLocalSession_NilWhenNotApplicable(t *testing.T) {
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true},
	)
	if session := newMCPLocalSession(context.Background(), mcp.Settings{Transport: "http"}, dir); session != nil {
		t.Fatal("HTTP transport must not get a local session")
	}
	if session := newMCPLocalSession(context.Background(), stdioSettings(mcp.ClientConfig{PasswordSha256: "abc"}), dir); session != nil {
		t.Fatal("a configured password must be used instead of a local session")
	}
}

func TestMCPLocalSession_IssueAndClose(t *testing.T) {
	ctx := context.Background()
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true},
	)
	session := newMCPLocalSession(ctx, stdioSettings(mcp.ClientConfig{}), dir)
	if session == nil {
		t.Fatal("newMCPLocalSession returned nil")
	}
	if session.UserID() != "testuser" {
		t.Fatalf("UserID = %q, want testuser", session.UserID())
	}

	first, err := session.Issue(ctx)
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	// 発行し直しても前のセッションを消さない（並行して Login し直したツール呼び出しが互いを消し合わない）
	second, err := session.Issue(ctx)
	if err != nil {
		t.Fatalf("Issue (second): %v", err)
	}
	if first == second {
		t.Fatal("each Issue must return a new session id")
	}

	loginSessionDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, filepath.Join(dir, "account_state.db"))
	if err != nil {
		t.Fatalf("NewLoginSessionDAOSQLite3Impl: %v", err)
	}
	defer func() {
		if err := loginSessionDAO.Close(ctx); err != nil {
			t.Errorf("login session dao close: %v", err)
		}
	}()

	for _, sessionID := range []string{first, second} {
		got, err := loginSessionDAO.GetLoginSession(ctx, sessionID)
		if err != nil {
			t.Fatalf("GetLoginSession: %v", err)
		}
		if got == nil {
			t.Fatalf("issued session %s not found", sessionID)
		}
		if got.UserID != "testuser" || got.Device != "mcp" {
			t.Errorf("session user/device = %q/%q, want testuser/mcp", got.UserID, got.Device)
		}
		// open_file / open_directory のゲートを開けない最小権限
		if got.IsLocalAppUser {
			t.Error("IsLocalAppUser must be false for an MCP-issued session")
		}
		if until := time.Until(got.ExpirationTime); until <= 0 || until > mcpLocalSessionTTL+time.Minute {
			t.Errorf("expiration in %v, want within %v", until, mcpLocalSessionTTL)
		}
	}

	session.Close(ctx)
	for _, sessionID := range []string{first, second} {
		got, err := loginSessionDAO.GetLoginSession(ctx, sessionID)
		if err != nil {
			t.Fatalf("GetLoginSession after Close: %v", err)
		}
		if got != nil {
			t.Errorf("session %s must be deleted by Close", sessionID)
		}
	}
}

// フラグを外したら、次の発行からパスワードが要る（起動時に1回確かめただけで済ませない）
func TestMCPLocalSession_IssueRechecksTheMark(t *testing.T) {
	ctx := context.Background()
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true},
	)
	session := newMCPLocalSession(ctx, stdioSettings(mcp.ClientConfig{UserID: "testuser"}), dir)
	if session == nil {
		t.Fatal("newMCPLocalSession returned nil")
	}
	defer session.Close(ctx)
	if _, err := session.Issue(ctx); err != nil {
		t.Fatalf("Issue: %v", err)
	}

	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(dir, "account.db"))
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl: %v", err)
	}
	acc, err := accountDAO.GetAccount(ctx, "testuser")
	if err != nil || acc == nil {
		t.Fatalf("GetAccount: %v", err)
	}
	acc.AllowPasswordlessLocalLogin = false
	if _, err := accountDAO.UpdateAccount(ctx, acc); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
	if err := accountDAO.Close(ctx); err != nil {
		t.Fatalf("account dao close: %v", err)
	}

	if _, err := session.Issue(ctx); err == nil || !strings.Contains(err.Error(), "needs a password") {
		t.Fatalf("error = %v, want it to say a password is needed", err)
	}
}

// 利用者を決められなくても起動は止めず、最初のツール呼び出しで理由を返す
func TestMCPLocalSession_ResolveErrorIsReturnedByIssue(t *testing.T) {
	dir := newMCPLocalSessionTestConfigDir(t,
		&account.Account{UserID: "testuser_nomark", IsEnable: true},
	)
	session := newMCPLocalSession(context.Background(), stdioSettings(mcp.ClientConfig{}), dir)
	if session == nil {
		t.Fatal("newMCPLocalSession returned nil")
	}
	if session.UserID() != "" {
		t.Fatalf("UserID = %q, want empty", session.UserID())
	}
	if _, err := session.Issue(context.Background()); err == nil || !strings.Contains(err.Error(), "Set GKILL_USER") {
		t.Fatalf("error = %v, want it to ask for GKILL_USER", err)
	}
}
