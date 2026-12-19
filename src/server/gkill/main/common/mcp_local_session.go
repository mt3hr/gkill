package common

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_server_api"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// mcpLocalSessionTTL は stdio の MCP が自分で発行するセッションの有効期間。
// 切れたら gkill が認証エラーを返し、GkillClient.CallApi が1回だけ Login し直す（＝新しいセッションを発行する）ので、
// 長くする必要は無い。短くしておくと、フラグを外した・アカウントを無効にした変更が1時間以内に反映される。
const mcpLocalSessionTTL = time.Hour

// mcpLocalSessionDevice はセッションの端末欄。MCP の書き込みの端末欄（mcp.WriteDevice）と揃える。
const mcpLocalSessionDevice = "mcp"

// mcpLocalSession は、stdio の MCP がパスワードなしの利用者として gkill へ入るための自己発行セッション（ADR-0638）。
//
// gkill のパスワードなしログイン（ADR-0715）は、ブラウザが gkill の画面から送った要求（Sec-Fetch-Site: same-origin）にしか許さない。
// MCP の Go の HTTP クライアントにそのヘッダを付けさせると、「このヘッダはブラウザだけが付ける」という前提が崩れ、
// OAuth の中継を塞ぐ2枚目の防御が無くなる。代わりに update_cache / add_tag と同じく、
// 「サーバと同じ PC で configs を読み書きできる」ことを本人の証拠にして、account_state.db へセッションを直接書く。
//
// 発行したセッションは、プロセスの終わりに Close で消す。発行し直したときに古いものを消さないのは、
// 並行したツール呼び出しが同時に Login し直したとき、互いのセッションを消し合わないようにするため（古いものは期限で切れる）。
type mcpLocalSession struct {
	configDir string
	userID    string
	// resolveErr は起動時に利用者を決められなかった理由。起動は止めず、最初のツール呼び出しで返す
	// （資格情報が足りないときの従来の振る舞いと同じ。ツール一覧は出る）。
	resolveErr error

	mu     sync.Mutex
	issued []string
}

// mcpLocalSessionApplies は自己発行セッションを使う条件を満たすか。
//   - stdio であること（HTTP モードの利用者は OAuth で自分のパスワードを入れる。手元の利用者のセッションを渡してはいけない）
//   - パスワード・パスワードのハッシュ・セッション ID のどれも与えられていないこと（与えられていれば従来どおりそれを使う）
//   - 接続先がループバックであること（手元の configs に書いたセッションは、手元の gkill でしか使えない）
func mcpLocalSessionApplies(settings mcp.Settings) bool {
	if settings.Transport != "stdio" {
		return false
	}
	client := settings.Client
	if client.PasswordSha256 != "" || client.Password != "" || client.SessionID != "" {
		return false
	}
	baseURL := client.BaseURL
	if baseURL == "" {
		baseURL = mcp.DefaultGkillBaseURL
	}
	return isLoopbackBaseURL(baseURL)
}

// isLoopbackBaseURL は接続先の URL のホストがループバックか。
func isLoopbackBaseURL(baseURL string) bool {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return false
	}
	host := parsed.Hostname()
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// newMCPLocalSession は条件を満たすときだけ自己発行セッションを用意する。満たさなければ nil を返す。
// 利用者が省略されていれば、自動ログインと同じ規則（gkill_server_api.LocalAutoLoginTarget）で選ぶ。
func newMCPLocalSession(ctx context.Context, settings mcp.Settings, configDir string) *mcpLocalSession {
	if !mcpLocalSessionApplies(settings) {
		return nil
	}
	session := &mcpLocalSession{configDir: configDir}
	session.userID, session.resolveErr = resolveMCPLocalUser(ctx, configDir, settings.Client.UserID)
	return session
}

// resolveMCPLocalUser は自己発行セッションの利用者を決め、パスワードなしで入れる利用者かを確かめる。
// 確かめる条件はログイン画面のパスワードなしログインと同じ（有効・フラグあり・リセット待ちでない）。
func resolveMCPLocalUser(ctx context.Context, configDir string, userID string) (string, error) {
	accountDBFilename := filepath.Join(configDir, "account.db")
	// エラー文は AI へそのまま渡るので、端末のパスや DB の詳細は書かずにログへ回す（ADR-0707）。
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, accountDBFilename)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at open account db for mcp local session", "path", accountDBFilename, "error", fmt.Sprintf("%q", err))
		return "", errors.New("cannot open the gkill account database (set GKILL_HOME to the home of the gkill server this MCP connects to)")
	}
	defer func() {
		if err := accountDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close account dao", "error", fmt.Sprintf("%q", err))
		}
	}()

	accounts, err := accountDAO.GetAllAccounts(ctx)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at read accounts for mcp local session", "error", fmt.Sprintf("%q", err))
		return "", errors.New("cannot read gkill accounts")
	}

	if userID == "" {
		target := gkill_server_api.LocalAutoLoginTarget(accounts)
		if target == nil {
			return "", errors.New("missing login credentials. Set GKILL_USER (no single account on this PC can sign in without a password) and GKILL_PASSWORD_SHA256 (or GKILL_PASSWORD) if it needs a password")
		}
		return target.UserID, nil
	}

	for _, candidate := range accounts {
		if candidate == nil || candidate.UserID != userID {
			continue
		}
		switch {
		case !candidate.IsEnable:
			return "", fmt.Errorf("the gkill account %q is disabled", userID)
		case candidate.PasswordResetToken != nil:
			return "", fmt.Errorf("the gkill account %q is waiting for a password reset", userID)
		case !candidate.AllowPasswordlessLocalLogin:
			return "", fmt.Errorf("the gkill account %q needs a password. Set GKILL_PASSWORD_SHA256 (or GKILL_PASSWORD)", userID)
		}
		return userID, nil
	}
	slog.Log(ctx, gkill_log.Warn, "mcp local session account not found", "path", accountDBFilename, "user_id", fmt.Sprintf("%q", userID))
	return "", fmt.Errorf("the gkill account %q was not found (set GKILL_HOME to the home of the gkill server this MCP connects to)", userID)
}

// UserID は自己発行セッションの利用者。決められなかったときは空。
func (s *mcpLocalSession) UserID() string {
	return s.userID
}

// Issue はセッションを1つ発行して ID を返す（mcp.GkillClient.LocalSessionIssuer）。
// 発行のたびに利用者の状態を確かめ直すので、フラグを外す・無効にする変更は次の発行から反映される。
func (s *mcpLocalSession) Issue(ctx context.Context) (string, error) {
	if s.resolveErr != nil {
		return "", s.resolveErr
	}
	if _, err := resolveMCPLocalUser(ctx, s.configDir, s.userID); err != nil {
		return "", err
	}

	loginSessionDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, filepath.Join(s.configDir, "account_state.db"))
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at open session db for mcp local session", "error", fmt.Sprintf("%q", err))
		return "", errors.New("cannot open the gkill session database")
	}
	defer func() {
		if err := loginSessionDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close login session dao", "error", fmt.Sprintf("%q", err))
		}
	}()

	loginSession := newLocalLoginSession(s.userID, mcpLocalSessionDevice, mcpLocalSessionTTL)
	if _, err := loginSessionDAO.AddLoginSession(ctx, loginSession); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at add mcp local session", "error", fmt.Sprintf("%q", err))
		return "", errors.New("cannot add a gkill session")
	}

	s.mu.Lock()
	s.issued = append(s.issued, loginSession.SessionID)
	s.mu.Unlock()
	return loginSession.SessionID, nil
}

// Close は発行したセッションをすべて消す。失敗しても期限で切れるので、ログに残すだけにする。
func (s *mcpLocalSession) Close(ctx context.Context) {
	s.mu.Lock()
	issued := s.issued
	s.issued = nil
	s.mu.Unlock()
	if len(issued) == 0 {
		return
	}

	loginSessionDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, filepath.Join(s.configDir, "account_state.db"))
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at create login session dao", "error", fmt.Sprintf("%q", err))
		return
	}
	defer func() {
		if err := loginSessionDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close login session dao", "error", fmt.Sprintf("%q", err))
		}
	}()
	for _, sessionID := range issued {
		if _, err := loginSessionDAO.DeleteLoginSession(ctx, sessionID); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at delete mcp local session", "error", fmt.Sprintf("%q", err))
		}
	}
}
