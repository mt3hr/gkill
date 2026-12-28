package gkill_server_api

import (
	"context"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 認証の結果を覚えて使い回す仕組み（auth_session_cache.go）のテスト。
//
// 覚えた結果を使うと、ログアウトやアカウントの無効化の後もしばらく API が通ってしまう危険がある。
// ここでは「覚えていても、変更の直後の要求は必ず拒まれる」ことを、変更の経路ごとに確かめる。

// countingLoginSessionDAO は GetLoginSession の回数を数える。
// 世代とファイル名は包む前の DAO のものをそのまま返すので、認証は覚えた結果を使える。
type countingLoginSessionDAO struct {
	account_state.LoginSessionDAO
	source dao.AuthDBChangeSource
	gets   atomic.Int64
}

func (d *countingLoginSessionDAO) GetLoginSession(ctx context.Context, sessionID string) (*account_state.LoginSession, error) {
	d.gets.Add(1)
	return d.LoginSessionDAO.GetLoginSession(ctx, sessionID)
}
func (d *countingLoginSessionDAO) AuthWriteGeneration() uint64 { return d.source.AuthWriteGeneration() }
func (d *countingLoginSessionDAO) AuthDBFileName() string      { return d.source.AuthDBFileName() }

// uncountedLoginSessionDAO は世代を返さない（包んでいない DAO と同じ）。
type uncountedLoginSessionDAO struct {
	account_state.LoginSessionDAO
	gets atomic.Int64
}

func (d *uncountedLoginSessionDAO) GetLoginSession(ctx context.Context, sessionID string) (*account_state.LoginSession, error) {
	d.gets.Add(1)
	return d.LoginSessionDAO.GetLoginSession(ctx, sessionID)
}

// NewGkillServerAPI が作る既定のアカウント。
const authCacheTestUserID = "admin"

// setupAuthCacheTest はテスト用のサーバ API を立て、ログインできるアカウントとセッションを1つ作る。
// GetLoginSession を数える DAO へ差し替えて返す。
func setupAuthCacheTest(t *testing.T) (*GkillServerAPI, *countingLoginSessionDAO, string) {
	t.Helper()
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	t.Cleanup(cleanup)
	prepareLoginReadyAccount(t, gkillAPI, authCacheTestUserID, "0000000000000000000000000000000000000000000000000000000000000000")

	sessionID := "session-auth-cache-test"
	addAuthCacheTestSession(t, gkillAPI, sessionID, time.Now().Add(time.Hour))

	original := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO
	source, ok := original.(dao.AuthDBChangeSource)
	if !ok {
		t.Fatalf("ConfigDAOs.LoginSessionDAO が世代を返す DAO で包まれていない: %T", original)
	}
	counting := &countingLoginSessionDAO{LoginSessionDAO: original, source: source}
	gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO = counting
	t.Cleanup(func() { gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO = original })
	return gkillAPI, counting, sessionID
}

func addAuthCacheTestSession(t *testing.T, gkillAPI *GkillServerAPI, sessionID string, expiration time.Time) {
	t.Helper()
	_, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.AddLoginSession(context.Background(), &account_state.LoginSession{
		ID:              "id-" + sessionID,
		UserID:          authCacheTestUserID,
		Device:          "TestPC",
		ApplicationName: "gkill",
		SessionID:       sessionID,
		ClientIPAddress: "127.0.0.1",
		LoginTime:       time.Now(),
		ExpirationTime:  expiration,
	})
	if err != nil {
		t.Fatalf("AddLoginSession: %v", err)
	}
}

func mustAuthenticate(t *testing.T, gkillAPI *GkillServerAPI, sessionID string) {
	t.Helper()
	acc, gkillError, err := gkillAPI.getAccountFromSessionID(context.Background(), sessionID, "ja")
	if gkillError != nil || err != nil || acc == nil {
		t.Fatalf("認証に失敗した: account=%v gkillError=%+v err=%v", acc, gkillError, err)
	}
	if acc.UserID != authCacheTestUserID {
		t.Fatalf("UserID = %q, want %q", acc.UserID, authCacheTestUserID)
	}
}

func mustReject(t *testing.T, gkillAPI *GkillServerAPI, sessionID string, wantCode string) {
	t.Helper()
	acc, gkillError, _ := gkillAPI.getAccountFromSessionID(context.Background(), sessionID, "ja")
	if gkillError == nil {
		t.Fatalf("認証が通ってしまった: account=%+v", acc)
	}
	if gkillError.ErrorCode != wantCode {
		t.Fatalf("ErrorCode = %s, want %s", gkillError.ErrorCode, wantCode)
	}
}

func TestAuthSessionCache_SecondRequestSkipsDB(t *testing.T) {
	gkillAPI, counting, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)
	mustAuthenticate(t, gkillAPI, sessionID)
	mustAuthenticate(t, gkillAPI, sessionID)
	if got := counting.gets.Load(); got != 1 {
		t.Fatalf("GetLoginSession の回数 = %d, want 1（2回目からは覚えた結果を使う）", got)
	}
}

// ログアウト（このプロセスでのセッションの削除）の直後の要求は拒まれる。
func TestAuthSessionCache_LogoutTakesEffectImmediately(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.DeleteLoginSession(context.Background(), sessionID); err != nil {
		t.Fatalf("DeleteLoginSession: %v", err)
	}
	mustReject(t, gkillAPI, sessionID, message.AccountSessionNotFoundError)
}

// パスワードの再設定（利用者の全セッションの削除）の直後の要求は拒まれる。
func TestAuthSessionCache_DeleteSessionsByUserTakesEffectImmediately(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.DeleteLoginSessionsByUserID(context.Background(), authCacheTestUserID); err != nil {
		t.Fatalf("DeleteLoginSessionsByUserID: %v", err)
	}
	mustReject(t, gkillAPI, sessionID, message.AccountSessionNotFoundError)
}

// アカウントの無効化（このプロセス）の直後の要求は拒まれる。
func TestAuthSessionCache_AccountDisableTakesEffectImmediately(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)
	disableAuthCacheTestAccount(t, gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO)
	mustReject(t, gkillAPI, sessionID, message.AccountDisabledError)
}

func disableAuthCacheTestAccount(t *testing.T, accountDAO account.AccountDAO) {
	t.Helper()
	ctx := context.Background()
	acc, err := accountDAO.GetAccount(ctx, authCacheTestUserID)
	if err != nil || acc == nil {
		t.Fatalf("GetAccount: %v %v", acc, err)
	}
	acc.IsEnable = false
	if _, err := accountDAO.UpdateAccount(ctx, acc); err != nil {
		t.Fatalf("UpdateAccount: %v", err)
	}
}

// 別のプロセス（CLI のパスワードの再設定・stdio の MCP）がセッションを消した直後の要求は拒まれる。
// 別のプロセスの代わりに、同じファイルを別に開いた DAO から消す（このプロセスの世代は進まない）。
func TestAuthSessionCache_OtherProcessSessionDeleteTakesEffectImmediately(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)

	ctx := context.Background()
	otherDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, filepath.Join(gkill_options.ConfigDir, "account_state.db"))
	if err != nil {
		t.Fatalf("NewLoginSessionDAOSQLite3Impl: %v", err)
	}
	defer otherDAO.Close(ctx)
	if _, err := otherDAO.DeleteLoginSession(ctx, sessionID); err != nil {
		t.Fatalf("DeleteLoginSession: %v", err)
	}
	mustReject(t, gkillAPI, sessionID, message.AccountSessionNotFoundError)
}

// 別のプロセスがアカウントを無効にした直後の要求は拒まれる。
func TestAuthSessionCache_OtherProcessAccountDisableTakesEffectImmediately(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	mustAuthenticate(t, gkillAPI, sessionID)

	ctx := context.Background()
	otherDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(gkill_options.ConfigDir, "account.db"))
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl: %v", err)
	}
	defer otherDAO.Close(ctx)
	disableAuthCacheTestAccount(t, otherDAO)
	mustReject(t, gkillAPI, sessionID, message.AccountDisabledError)
}

// セッションの期限は覚えた値で毎回判定する（期限が切れたら、覚えていても拒まれる）。
func TestAuthSessionCache_ExpirationCheckedOnEveryRequest(t *testing.T) {
	gkillAPI, counting, _ := setupAuthCacheTest(t)
	sessionID := "session-auth-cache-expiring"
	// DB の日時は秒までなので、保存すると期限が最大1秒早まる。1秒後にすると、認証する前に切れることがある
	expiration := time.Now().Add(3 * time.Second)
	addAuthCacheTestSession(t, gkillAPI, sessionID, expiration)
	mustAuthenticate(t, gkillAPI, sessionID)
	before := counting.gets.Load()

	time.Sleep(time.Until(expiration) + 10*time.Millisecond)
	mustReject(t, gkillAPI, sessionID, message.AccountSessionExpiredError)
	if got := counting.gets.Load(); got != before {
		t.Fatalf("期限の判定のために DB を引き直した（覚えた値で判定していない）: %d → %d", before, got)
	}
}

// 覚えてから authSessionCacheMaxAge を過ぎたら DB から引き直す。
func TestAuthSessionCache_EntryExpiresAfterMaxAge(t *testing.T) {
	gkillAPI, counting, sessionID := setupAuthCacheTest(t)
	now := time.Now()
	gkillAPI.authCache().now = func() time.Time { return now }
	mustAuthenticate(t, gkillAPI, sessionID)
	mustAuthenticate(t, gkillAPI, sessionID)
	if got := counting.gets.Load(); got != 1 {
		t.Fatalf("GetLoginSession の回数 = %d, want 1", got)
	}
	now = now.Add(authSessionCacheMaxAge)
	mustAuthenticate(t, gkillAPI, sessionID)
	if got := counting.gets.Load(); got != 2 {
		t.Fatalf("期限を過ぎても DB を引き直していない: GetLoginSession の回数 = %d, want 2", got)
	}
}

// 世代を返さない DAO（包んでいない DAO・テストの差し替え）では覚えない。
func TestAuthSessionCache_UntrackedDAOAlwaysQueries(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	uncounted := &uncountedLoginSessionDAO{LoginSessionDAO: gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO}
	gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO = uncounted
	mustAuthenticate(t, gkillAPI, sessionID)
	mustAuthenticate(t, gkillAPI, sessionID)
	if got := uncounted.gets.Load(); got != 2 {
		t.Fatalf("GetLoginSession の回数 = %d, want 2", got)
	}
}

// 見つからなかったセッションは覚えない（直後に別のプロセスが作ったセッションを拒み続けない）。
func TestAuthSessionCache_MissIsNotRemembered(t *testing.T) {
	gkillAPI, _, _ := setupAuthCacheTest(t)
	sessionID := "session-auth-cache-created-later"
	mustReject(t, gkillAPI, sessionID, message.AccountSessionNotFoundError)

	ctx := context.Background()
	otherDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, filepath.Join(gkill_options.ConfigDir, "account_state.db"))
	if err != nil {
		t.Fatalf("NewLoginSessionDAOSQLite3Impl: %v", err)
	}
	defer otherDAO.Close(ctx)
	_, err = otherDAO.AddLoginSession(ctx, &account_state.LoginSession{
		ID: "id-" + sessionID, UserID: authCacheTestUserID, Device: "TestPC", ApplicationName: "gkill",
		SessionID: sessionID, ClientIPAddress: "127.0.0.1", LoginTime: time.Now(), ExpirationTime: time.Now().Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("AddLoginSession: %v", err)
	}
	mustAuthenticate(t, gkillAPI, sessionID)
}

// 覚えた結果を使う認証は、毎回 DB を引く認証より確保が少ないこと（数値はログに出す）。
// ns/op ではなく確保の回数で比べる（ADR-0801）。
func TestAuthSessionCache_FewerAllocsThanQuerying(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	ctx := context.Background()
	authenticate := func() {
		if _, gkillError, err := gkillAPI.getAccountFromSessionID(ctx, sessionID, "ja"); gkillError != nil || err != nil {
			t.Fatalf("認証に失敗した: %+v %v", gkillError, err)
		}
	}
	authenticate()
	cachedAllocs := testing.AllocsPerRun(50, authenticate)

	cached := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO
	gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO = &uncountedLoginSessionDAO{LoginSessionDAO: cached}
	queryingAllocs := testing.AllocsPerRun(50, authenticate)
	gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO = cached

	t.Logf("認証1回あたりの確保: 覚えた結果を使う %.0f 回 / 毎回 DB を引く %.0f 回", cachedAllocs, queryingAllocs)
	if cachedAllocs >= queryingAllocs {
		t.Fatalf("覚えた結果を使っても確保が減っていない: %.0f >= %.0f", cachedAllocs, queryingAllocs)
	}
}
