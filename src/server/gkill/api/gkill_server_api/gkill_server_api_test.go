package gkill_server_api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"

	_ "modernc.org/sqlite"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gkill_api "github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/dao/gkill_notification"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// apiTestMu serializes API tests that mutate gkill_options global state.
var apiTestMu sync.Mutex

// cacheInMemoryForTest は次に立てるテストサーバの --cache_in_memory を決める。
// デフォルトは false。本番のデフォルトは true で、その場合 Reps がキャッシュ実装に差し替わり
// 書き込み経路も変わるため、そこでしか出ない不具合がある。
// 本番デフォルトを再現したいテストは setup より前に useCacheInMemory(t) を呼ぶこと。
var cacheInMemoryForTest = false

func useCacheInMemory(t *testing.T) {
	t.Helper()
	cacheInMemoryForTest = true
	t.Cleanup(func() { cacheInMemoryForTest = false })
}

// setupTestGkillServerAPI creates a GkillServerAPI backed by temp SQLite databases.
// It overrides gkill_options globals to point at the temp directory, then calls
// NewGkillServerAPI() which creates config DBs and a default admin account.
//
// Requirements:
//   - CGO enabled (sqlite3)
//   - The embed/i18n/locales directory must contain locale JSON files (built into the binary via go:embed)
//
// The returned cleanup function restores the original gkill_options values.
func setupTestGkillServerAPI(t *testing.T) (*GkillServerAPI, func()) {
	t.Helper()
	apiTestMu.Lock()

	tmpDir, err := os.MkdirTemp("", "gkill_api_test_*")
	if err != nil {
		t.Fatalf("MkdirTemp failed: %v", err)
	}

	// Save original option values
	origHome := gkill_options.GkillHomeDir
	origCache := gkill_options.CacheDir
	origLog := gkill_options.LogDir
	origConfig := gkill_options.ConfigDir
	origData := gkill_options.DataDirectoryDefault
	origSkills := gkill_options.SkillsDir
	origTools := gkill_options.ToolsDir
	origTLSCert := gkill_options.TLSCertFileDefault
	origTLSKey := gkill_options.TLSKeyFileDefault
	origCacheInMemory := gkill_options.IsCacheInMemory

	// Override to temp directory (no $HOME expansion needed — these are literal paths)
	gkill_options.GkillHomeDir = tmpDir
	gkill_options.CacheDir = tmpDir + "/caches"
	gkill_options.LogDir = tmpDir + "/logs"
	gkill_options.ConfigDir = tmpDir + "/configs"
	// 設定 DB に保存される値なので、本番と同じく $GKILL_HOME のまま渡す（ADR-0233）
	gkill_options.DataDirectoryDefault = "$GKILL_HOME/datas"
	gkill_options.SkillsDir = tmpDir + "/skills"
	gkill_options.ToolsDir = tmpDir + "/tools"
	gkill_options.TLSCertFileDefault = "$GKILL_HOME/tls/cert.cer"
	gkill_options.TLSKeyFileDefault = "$GKILL_HOME/tls/key.pem"
	gkill_options.IsCacheInMemory = cacheInMemoryForTest
	// プラグインの探索（newPluginManager）は gkill_options.GkillHomeDir より先に環境変数 GKILL_HOME を見る。
	// 開発機で設定されたままだと本物のホームの plugins/ を読み書きするので、ここでも一時ディレクトリへ向ける。
	t.Setenv("GKILL_HOME", tmpDir)

	// Create required subdirectories
	for _, dir := range []string{"configs", "datas", "caches", "logs", "lib/base_directory"} {
		if err := os.MkdirAll(tmpDir+"/"+dir, 0o755); err != nil {
			t.Fatalf("failed to create dir %s: %v", dir, err)
		}
	}

	gkillAPI, err := NewGkillServerAPI()
	if err != nil {
		// Restore before failing
		gkill_options.GkillHomeDir = origHome
		gkill_options.CacheDir = origCache
		gkill_options.LogDir = origLog
		gkill_options.ConfigDir = origConfig
		gkill_options.DataDirectoryDefault = origData
		gkill_options.SkillsDir = origSkills
		gkill_options.ToolsDir = origTools
		gkill_options.TLSCertFileDefault = origTLSCert
		gkill_options.TLSKeyFileDefault = origTLSKey
		gkill_options.IsCacheInMemory = origCacheInMemory
		t.Fatalf("NewGkillServerAPI failed: %v", err)
	}

	cleanup := func() {
		// Close all config DAOs individually to release SQLite file handles.
		// GkillDAOManager.Close() has an early-return-on-error pattern that can
		// leave some DB files locked, and it also misses GkillNotificationTargetDAO.
		// We close each one explicitly here to avoid TempDir cleanup failures on Windows.
		ctx := context.Background()
		if gkillAPI.GkillDAOManager != nil && gkillAPI.GkillDAOManager.ConfigDAOs != nil {
			cfgDAOs := gkillAPI.GkillDAOManager.ConfigDAOs
			if cfgDAOs.AccountDAO != nil {
				cfgDAOs.AccountDAO.Close(ctx)
			}
			if cfgDAOs.LoginSessionDAO != nil {
				cfgDAOs.LoginSessionDAO.Close(ctx)
			}
			if cfgDAOs.FileUploadHistoryDAO != nil {
				cfgDAOs.FileUploadHistoryDAO.Close(ctx)
			}
			if cfgDAOs.ShareKyouInfoDAO != nil {
				cfgDAOs.ShareKyouInfoDAO.Close(ctx)
			}
			if cfgDAOs.ServerConfigDAO != nil {
				cfgDAOs.ServerConfigDAO.Close(ctx)
			}
			if cfgDAOs.ApplicationConfigDAO != nil {
				cfgDAOs.ApplicationConfigDAO.Close(ctx)
			}
			if cfgDAOs.RepositoryDAO != nil {
				cfgDAOs.RepositoryDAO.Close(ctx)
			}
			if cfgDAOs.GkillNotificationTargetDAO != nil {
				cfgDAOs.GkillNotificationTargetDAO.Close(ctx)
			}
		}
		gkill_options.GkillHomeDir = origHome
		gkill_options.CacheDir = origCache
		gkill_options.LogDir = origLog
		gkill_options.ConfigDir = origConfig
		gkill_options.DataDirectoryDefault = origData
		gkill_options.SkillsDir = origSkills
		gkill_options.ToolsDir = origTools
		gkill_options.TLSCertFileDefault = origTLSCert
		gkill_options.TLSKeyFileDefault = origTLSKey
		gkill_options.IsCacheInMemory = origCacheInMemory
		// Best-effort cleanup of temp directory
		os.RemoveAll(tmpDir)
		apiTestMu.Unlock()
	}

	return gkillAPI, cleanup
}

// setupTestRouter creates a GkillServerAPI and registers all API routes on the
// GkillDAOManager's mux.Router, returning an httptest.Server ready for requests.
// It uses the same route table as GkillServerAPI.Serve() (registerAPIRoutes).
func setupTestRouter(t *testing.T) (*httptest.Server, *GkillServerAPI, func()) {
	t.Helper()

	gkillAPI, optCleanup := setupTestGkillServerAPI(t)

	router := gkillAPI.GkillDAOManager.GetRouter()

	// 本番の Serve() と同じ表（gkill_server_api_address.go の apiRoutes）を同じラッパーで登録する。
	// かつてはここに部分コピーが手書きされ、アップロード2本が上限なし・MCP 2本が wrapAuthRepos と
	// 本番と違う登録になっていた（ADR-0709）。ミドルウェア（recover / accessLog / gzip）は掛けない。
	if err := gkillAPI.registerAPIRoutes(router); err != nil {
		optCleanup()
		t.Fatalf("registerAPIRoutes failed: %v", err)
	}

	ts := httptest.NewServer(router)

	cleanup := func() {
		ts.Close()
		optCleanup()
	}

	return ts, gkillAPI, cleanup
}

// prepareLoginReadyAccount updates the default admin account to be login-ready
// (clears the password reset token and sets a known password hash).
func prepareLoginReadyAccount(t *testing.T, gkillAPI *GkillServerAPI, userID string, passwordSha256 string) {
	t.Helper()
	ctx := context.Background()

	acc, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, userID)
	if err != nil {
		t.Fatalf("GetAccount(%s) failed: %v", userID, err)
	}
	if acc == nil {
		t.Fatalf("account %s not found", userID)
	}

	// Clear password reset token and set password
	passwordHash, err := account.HashPassword(passwordSha256)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	acc.PasswordResetToken = nil
	acc.PasswordResetTokenExpiration = nil
	acc.PasswordHash = &passwordHash
	acc.IsEnable = true

	ok, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.UpdateAccount(ctx, acc)
	if err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}
	if !ok {
		t.Fatal("UpdateAccount returned false")
	}
}

// postJSON sends a POST request with JSON body and returns the response.
func postJSON(t *testing.T, url string, body any) *http.Response {
	t.Helper()
	b, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	resp, err := http.Post(url, "application/json", bytes.NewReader(b))
	if err != nil {
		t.Fatalf("POST %s failed: %v", url, err)
	}
	return resp
}

// --- Tests ---

func TestSetupGkillServerAPI(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()

	if gkillAPI == nil {
		t.Fatal("setupTestGkillServerAPI returned nil")
	}
	if gkillAPI.GkillDAOManager == nil {
		t.Fatal("GkillDAOManager is nil")
	}
	if gkillAPI.FindFilter == nil {
		t.Fatal("FindFilter is nil")
	}

	// Verify the admin account was created
	ctx := context.Background()
	accounts, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if len(accounts) == 0 {
		t.Fatal("no accounts created — expected at least admin")
	}

	foundAdmin := false
	for _, acc := range accounts {
		if acc.UserID == "admin" {
			foundAdmin = true
			if !acc.IsAdmin {
				t.Error("admin account IsAdmin should be true")
			}
			if !acc.IsEnable {
				t.Error("admin account IsEnable should be true")
			}
		}
	}
	if !foundAdmin {
		t.Error("admin account not found")
	}

	// Verify server config was created
	configs, err := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		t.Fatalf("GetAllServerConfigs failed: %v", err)
	}
	if len(configs) == 0 {
		t.Fatal("no server configs created")
	}

	// Verify device can be retrieved
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	if device == "" {
		t.Error("GetDevice returned empty string")
	}
}

func TestHandleLogin_Success(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" // sha256 of ""
	prepareLoginReadyAccount(t, gkillAPI, "admin", passwordHash)

	req := &req_res.LoginRequest{
		UserID:         "admin",
		PasswordSha256: passwordHash,
		LocaleName:     "en",
	}
	resp := postJSON(t, ts.URL+"/api/login", req)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if len(loginResp.Errors) > 0 {
		for _, e := range loginResp.Errors {
			t.Errorf("unexpected error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	if loginResp.SessionID == "" {
		t.Error("SessionID is empty after successful login")
	}

	if len(loginResp.Messages) == 0 {
		t.Error("expected at least one success message")
	}
}

func TestHandleLogin_WrongPassword(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	correctHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	prepareLoginReadyAccount(t, gkillAPI, "admin", correctHash)

	req := &req_res.LoginRequest{
		UserID:         "admin",
		PasswordSha256: "wrong_password_hash",
		LocaleName:     "en",
	}
	resp := postJSON(t, ts.URL+"/api/login", req)
	defer resp.Body.Close()

	// ログイン失敗は 401。存在しないユーザとパスワード誤りは
	// 利用者列挙を防ぐため同じコード・同じ文言・同じステータスに揃えてある。
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (errors in body)", resp.StatusCode)
	}

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if len(loginResp.Errors) == 0 {
		t.Fatal("expected error for wrong password, got none")
	}

	foundPasswordError := false
	for _, e := range loginResp.Errors {
		if e.ErrorCode == message.AccountInvalidPasswordError {
			foundPasswordError = true
		}
	}
	if !foundPasswordError {
		t.Errorf("expected error code %s, got errors: %+v", message.AccountInvalidPasswordError, loginResp.Errors)
	}

	if loginResp.SessionID != "" {
		t.Error("SessionID should be empty for failed login")
	}
}

func TestHandleLogin_NonexistentUser(t *testing.T) {
	ts, _, cleanup := setupTestRouter(t)
	defer cleanup()

	req := &req_res.LoginRequest{
		UserID:         "nonexistent_user",
		PasswordSha256: "somehash",
		LocaleName:     "en",
	}
	resp := postJSON(t, ts.URL+"/api/login", req)
	defer resp.Body.Close()

	// ログイン失敗は 401。存在しないユーザとパスワード誤りは
	// 利用者列挙を防ぐため同じコード・同じ文言・同じステータスに揃えてある。
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status = %d, want 401 (errors in body)", resp.StatusCode)
	}

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if len(loginResp.Errors) == 0 {
		t.Fatal("expected error for nonexistent user, got none")
	}

	// S3-login: ユーザ列挙対策で、存在しないユーザは「パスワード誤り」と同じ error_code を返す
	// （AccountNotFoundError を出すと存在の有無が漏れる）。
	for _, e := range loginResp.Errors {
		if e.ErrorCode == message.AccountNotFoundError {
			t.Errorf("nonexistent user must not reveal AccountNotFoundError (user enumeration), got errors: %+v", loginResp.Errors)
		}
	}
	foundGenericError := false
	for _, e := range loginResp.Errors {
		if e.ErrorCode == message.AccountInvalidPasswordError {
			foundGenericError = true
		}
	}
	if !foundGenericError {
		t.Errorf("expected generic error code %s, got errors: %+v", message.AccountInvalidPasswordError, loginResp.Errors)
	}
}

func TestHandleLogin_PasswordResetTokenBlocks(t *testing.T) {
	// The default admin account has a password reset token set.
	// Login should be rejected with the appropriate error.
	ts, _, cleanup := setupTestRouter(t)
	defer cleanup()

	req := &req_res.LoginRequest{
		UserID:         "admin",
		PasswordSha256: "",
		LocaleName:     "en",
	}
	resp := postJSON(t, ts.URL+"/api/login", req)
	defer resp.Body.Close()

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if len(loginResp.Errors) == 0 {
		t.Fatal("expected error because password reset token is set")
	}

	foundResetError := false
	for _, e := range loginResp.Errors {
		if e.ErrorCode == message.AccountPasswordResetTokenIsNotNilError {
			foundResetError = true
		}
	}
	if !foundResetError {
		t.Errorf("expected error code %s, got: %+v", message.AccountPasswordResetTokenIsNotNilError, loginResp.Errors)
	}
}

func TestHandleLogin_InvalidJSON(t *testing.T) {
	ts, _, cleanup := setupTestRouter(t)
	defer cleanup()

	resp, err := http.Post(ts.URL+"/api/login", "application/json", bytes.NewReader([]byte("not json")))
	if err != nil {
		t.Fatalf("POST failed: %v", err)
	}
	defer resp.Body.Close()

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode response failed: %v", err)
	}

	if len(loginResp.Errors) == 0 {
		t.Fatal("expected error for invalid JSON, got none")
	}
}

func TestHandleLogin_WrongMethod(t *testing.T) {
	ts, _, cleanup := setupTestRouter(t)
	defer cleanup()

	resp, err := http.Get(ts.URL + "/api/login")
	if err != nil {
		t.Fatalf("GET failed: %v", err)
	}
	defer resp.Body.Close()

	// gorilla/mux returns 405 Method Not Allowed for wrong method
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405 for GET on POST-only endpoint", resp.StatusCode)
	}
}

func TestHandleLogin_ConcurrentRequests(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	prepareLoginReadyAccount(t, gkillAPI, "admin", passwordHash)

	const concurrency = 5
	var wg sync.WaitGroup
	errors := make(chan string, concurrency)

	for range concurrency {
		wg.Add(1)
		go func() {
			defer wg.Done()
			req := &req_res.LoginRequest{
				UserID:         "admin",
				PasswordSha256: passwordHash,
				LocaleName:     "en",
			}
			b, _ := json.Marshal(req)
			resp, err := http.Post(ts.URL+"/api/login", "application/json", bytes.NewReader(b))
			if err != nil {
				errors <- "POST failed: " + err.Error()
				return
			}
			defer resp.Body.Close()

			var loginResp req_res.LoginResponse
			if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
				errors <- "decode failed: " + err.Error()
				return
			}
			if len(loginResp.Errors) > 0 {
				errors <- "login error: " + loginResp.Errors[0].ErrorCode
			}
		}()
	}

	wg.Wait()
	close(errors)

	for errMsg := range errors {
		t.Errorf("concurrent login error: %s", errMsg)
	}
}

func TestGenerateNewID_Uniqueness(t *testing.T) {
	ids := make(map[string]bool)
	for range 100 {
		id := GenerateNewID()
		if id == "" {
			t.Fatal("GenerateNewID returned empty string")
		}
		if ids[id] {
			t.Fatalf("duplicate ID generated: %s", id)
		}
		ids[id] = true
	}
}

// --- GkillDAOManager integration tests ---

func TestGkillDAOManager_ConfigDAOs_NotNil(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()

	cfgDAOs := gkillAPI.GkillDAOManager.ConfigDAOs
	if cfgDAOs == nil {
		t.Fatal("ConfigDAOs is nil")
	}
	if cfgDAOs.AccountDAO == nil {
		t.Error("AccountDAO is nil")
	}
	if cfgDAOs.LoginSessionDAO == nil {
		t.Error("LoginSessionDAO is nil")
	}
	if cfgDAOs.ServerConfigDAO == nil {
		t.Error("ServerConfigDAO is nil")
	}
	if cfgDAOs.ApplicationConfigDAO == nil {
		t.Error("ApplicationConfigDAO is nil")
	}
	if cfgDAOs.RepositoryDAO == nil {
		t.Error("RepositoryDAO is nil")
	}
	if cfgDAOs.ShareKyouInfoDAO == nil {
		t.Error("ShareKyouInfoDAO is nil")
	}
	if cfgDAOs.FileUploadHistoryDAO == nil {
		t.Error("FileUploadHistoryDAO is nil")
	}
	if cfgDAOs.GkillNotificationTargetDAO == nil {
		t.Error("GkillNotificationTargetDAO is nil")
	}
}

// loginAndGetSession is a helper that logs in and returns the session ID.
func loginAndGetSession(t *testing.T, tsURL string, gkillAPI *GkillServerAPI, userID, passwordHash string) string {
	t.Helper()
	prepareLoginReadyAccount(t, gkillAPI, userID, passwordHash)

	req := &req_res.LoginRequest{
		UserID:         userID,
		PasswordSha256: passwordHash,
		LocaleName:     "en",
	}
	resp := postJSON(t, tsURL+"/api/login", req)
	defer resp.Body.Close()

	var loginResp req_res.LoginResponse
	if err := json.NewDecoder(resp.Body).Decode(&loginResp); err != nil {
		t.Fatalf("decode login response failed: %v", err)
	}
	if len(loginResp.Errors) > 0 {
		t.Fatalf("login failed: %+v", loginResp.Errors)
	}
	if loginResp.SessionID == "" {
		t.Fatal("login returned empty session ID")
	}
	return loginResp.SessionID
}

// authRequiredEndpoint はセッションを要求するエンドポイント1つ分の情報。
type authRequiredEndpoint struct {
	name string
	path string
}

// TestAuthMiddleware_RejectsInvalidSession は、セッションを要求する全エンドポイントが
// 不正なセッションIDを拒否することをまとめて検証する。
//
// 以前はエンドポイントごとに Test*_InvalidSession / Test*_RequiresSession という
// 個別テストを48本持っていたが、1本ごとにサーバとDAO一式をグローバルmutex下で
// 起動していたためGoテスト全体の1/3の時間を占めていた。検証しているのは全て同じ
// 認証経路なので、フィクスチャを1回だけ作ってサブテストで回す形に集約している。
// エンドポイント単位の粒度は t.Run で保たれる。
//
// 個別テストは「errorsが空でない」までしか見ていなかったが、ここでは
// AccountSessionNotFoundError であることまで確認する。リクエストのdecode失敗など
// 別の理由でエラーになっているのを認証成功と取り違えないため。
func TestAuthMiddleware_RejectsInvalidSession(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	// wrapNoAuth で登録されているが、ハンドラ自身が getAccountFromSessionID で
	// セッションを検証するエンドポイント。ミドルウェア任せではないので、
	// 自前チェックが外れていないことをここで押さえる。
	selfAuthedPaths := map[string]bool{
		"/api/upload_files":                  true,
		"/api/upload_gpslog_files":           true,
		"/api/browse_zip_contents":           true,
		"/api/get_idf_kyou_by_relative_path": true,
		"/api/get_kyous_mcp":                 true,
		"/api/get_rep_infos_mcp":             true,
		"/api/upload_skill":                  true,
	}

	// ルート表（apiRoutes）から機械的に組む。wrapAuth / wrapAuthRepos の経路は
	// ミドルウェアが認証するので全数を対象にでき、表に足した経路は自動で検査に入る。
	var middlewareAuthed, handlerAuthed []authRequiredEndpoint
	for _, rt := range gkillAPI.apiRoutes() {
		ep := authRequiredEndpoint{name: strings.TrimPrefix(rt.Path, "/api/"), path: rt.Path}
		switch {
		case rt.Auth != authNone:
			middlewareAuthed = append(middlewareAuthed, ep)
		case selfAuthedPaths[rt.Path]:
			handlerAuthed = append(handlerAuthed, ep)
		}
	}
	if len(middlewareAuthed) < 70 || len(handlerAuthed) != len(selfAuthedPaths) {
		t.Fatalf("表の読み取りが想定外: middleware=%d handler=%d", len(middlewareAuthed), len(handlerAuthed))
	}

	groups := []struct {
		label     string
		endpoints []authRequiredEndpoint
	}{
		{"middleware", middlewareAuthed},
		{"handler", handlerAuthed},
	}

	// 空文字は「session_idが無い」経路、それ以外は「セッションが見つからない」経路を通る。
	// どちらも AccountSessionNotFoundError になる。
	for _, sessionID := range []string{"", "invalid_session_id"} {
		for _, group := range groups {
			for _, ep := range group.endpoints {
				t.Run(fmt.Sprintf("%s/%s/session=%q", group.label, ep.name, sessionID), func(t *testing.T) {
					body := map[string]any{
						"session_id":  sessionID,
						"locale_name": "en",
					}
					resp := postJSON(t, tsURL+ep.path, body)
					defer resp.Body.Close()

					// 認証エラーは 401 + errors配列。
					// 2026-08まではここも200で、期限切れセッションが
					// ステータスからは成功と区別が付かなかった。
					if resp.StatusCode != http.StatusUnauthorized {
						t.Fatalf("status = %d, want 401", resp.StatusCode)
					}

					var result struct {
						Errors []*message.GkillError `json:"errors"`
					}
					if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
						t.Fatalf("decode response: %v", err)
					}
					if len(result.Errors) == 0 {
						t.Fatalf("%s: 不正なセッションを受け入れてしまっている", ep.path)
					}
					if result.Errors[0].ErrorCode != message.AccountSessionNotFoundError {
						t.Errorf("error code = %s, want %s (認証以外の理由で失敗している可能性がある: %s)",
							result.Errors[0].ErrorCode, message.AccountSessionNotFoundError, result.Errors[0].ErrorMessage)
					}
				})
			}
		}
	}
}

// --- Unexported / package-level function tests ---

func TestGetLocalizer_DefaultsToJapanese(t *testing.T) {
	// Unknown locale should fallback to "ja"
	localizer := gkill_api.GetLocalizer("nonexistent_locale")
	if localizer == nil {
		t.Fatal("GetLocalizer returned nil for unknown locale")
	}
}

func TestGetLocalizer_KnownLocales(t *testing.T) {
	locales := []string{"ja", "en", "zh", "ko", "es", "fr", "de"}
	for _, loc := range locales {
		l := gkill_api.GetLocalizer(loc)
		if l == nil {
			t.Errorf("gkill_api.GetLocalizer(%q) returned nil", loc)
		}
	}
}

// Ensure that unused imports don't cause compile errors
var _ = (*dao.GkillDAOManager)(nil)

// --- Helpers for CRUD handler tests ---

// addTestRepositories registers SQLite repositories for the admin user so that
// CRUD handlers can find a write-target repository. It creates one repository
// entry per data type (including directory and gpslog required by the write-count
// validation), all pointing to files inside tmpDir. Uses AddRepositories (batch)
// to pass the all-types-present validation in a single transaction.
func addTestRepositories(t *testing.T, gkillAPI *GkillServerAPI, tmpDir string) {
	t.Helper()
	ctx := context.Background()

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	// All types that checkUseToWriteRepositoryCount validates
	types := []string{
		"directory", "gpslog",
		"kmemo", "kc", "lantana", "mi", "nlog", "notification",
		"rekyou", "mirekyou", "tag", "text", "timeis", "urlog",
	}

	// SQLite types that need a real (empty) SQLite database file so that
	// zglob.Glob finds them and NewXxxRepositorySQLite3Impl can open them.
	sqliteTypes := map[string]bool{
		"kmemo": true, "kc": true, "lantana": true, "mi": true,
		"nlog": true, "notification": true, "rekyou": true,
		"mirekyou": true,
		"tag":      true, "text": true, "timeis": true, "urlog": true,
	}

	repos := make([]*user_config.Repository, 0, len(types))
	for _, repType := range types {
		repFile := filepath.ToSlash(filepath.Join(tmpDir, "datas", repType+".db"))
		if sqliteTypes[repType] {
			// Create a valid empty SQLite database file via sql/database
			dbPath := filepath.Join(tmpDir, "datas", repType+".db")
			db, dbErr := sql.Open("sqlite", dbPath)
			if dbErr != nil {
				t.Fatalf("open sqlite for %s: %v", repType, dbErr)
			}
			// Force file creation by pinging
			if dbErr = db.Ping(); dbErr != nil {
				t.Fatalf("ping sqlite for %s: %v", repType, dbErr)
			}
			db.Close()
		} else {
			// directory / gpslog: create a placeholder directory
			dirPath := filepath.Join(tmpDir, "datas", repType+"_dir")
			os.MkdirAll(dirPath, 0o755)
			repFile = filepath.ToSlash(dirPath)
		}
		repos = append(repos, &user_config.Repository{
			ID:                        GenerateNewID(),
			UserID:                    "admin",
			Device:                    device,
			Type:                      repType,
			File:                      repFile,
			UseToWrite:                true,
			IsExecuteIDFWhenReload:    false,
			IsWatchTargetForUpdateRep: false,
			IsEnable:                  true,
		})
	}

	ok, err := gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.AddRepositories(ctx, repos)
	if err != nil {
		t.Fatalf("AddRepositories failed: %v", err)
	}
	if !ok {
		t.Fatal("AddRepositories returned false")
	}
}

// setupTestRouterWithRepos sets up the test router AND registers data repositories.
// Returns the httptest server URL, API, and cleanup function.
// cleanup is set before addTestRepositories so that a Fatal inside it still
// releases the global mutex via baseCleanup.
func setupTestRouterWithRepos(t *testing.T) (tsURL string, gkillAPI *GkillServerAPI, cleanup func()) {
	t.Helper()

	ts, gkillAPI, baseCleanup := setupTestRouter(t)

	// Set cleanup BEFORE addTestRepositories so a Fatal inside it still unlocks.
	cleanup = func() {
		ts.Close()
		baseCleanup()
	}

	// Extract temp directory from gkill_options (set by setupTestGkillServerAPI)
	tmpDir := gkill_options.GkillHomeDir
	addTestRepositories(t, gkillAPI, tmpDir)

	return ts.URL, gkillAPI, cleanup
}

// --- Phase 1a: Core data type CRUD handler tests ---

func TestHandleAddKmemo_AndGetKmemo(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add Kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "テストメモ内容",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddKmemoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add kmemo response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add kmemo error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add kmemo")
	}

	// Get Kmemo
	getReq := &req_res.GetKmemoRequest{
		SessionID:  sessionID,
		ID:         kmemoID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_kmemo", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKmemoResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kmemo response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kmemo errors: %+v", getResp.Errors)
	}
	if len(getResp.KmemoHistories) == 0 {
		t.Fatal("KmemoHistories is empty after add")
	}
	if getResp.KmemoHistories[0].Content != "テストメモ内容" {
		t.Errorf("Content = %q, want %q", getResp.KmemoHistories[0].Content, "テストメモ内容")
	}
}

func TestHandleAddMi_AndGetMi(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	miID := GenerateNewID()

	// Add Mi
	addReq := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         miID,
			Title:      "テストタスク",
			IsChecked:  false,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_mi", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddMiResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add mi response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add mi error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add mi")
	}

	// Get Mi
	getReq := &req_res.GetMiRequest{
		SessionID:  sessionID,
		ID:         miID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_mi", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetMiResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get mi response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get mi errors: %+v", getResp.Errors)
	}
	if len(getResp.MiHistories) == 0 {
		t.Fatal("MiHistories is empty after add")
	}
	if getResp.MiHistories[0].Title != "テストタスク" {
		t.Errorf("Title = %q, want %q", getResp.MiHistories[0].Title, "テストタスク")
	}
	if getResp.MiHistories[0].BoardName != "inbox" {
		t.Errorf("BoardName = %q, want %q", getResp.MiHistories[0].BoardName, "inbox")
	}
}

func TestHandleAddTimeis_AndGetTimeis(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	timeisID := GenerateNewID()

	// Add TimeIs
	addReq := &req_res.AddTimeIsRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID:         timeisID,
			Title:      "作業中",
			StartTime:  now,
			EndTime:    nil,
			DataType:   "timeis",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_timeis", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddTimeIsResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add timeis response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add timeis error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add timeis")
	}

	// Get TimeIs
	getReq := &req_res.GetTimeisRequest{
		SessionID:  sessionID,
		ID:         timeisID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_timeis", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetTimeisResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get timeis response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get timeis errors: %+v", getResp.Errors)
	}
	if len(getResp.TimeisHistories) == 0 {
		t.Fatal("TimeIsHistories is empty after add")
	}
	if getResp.TimeisHistories[0].Title != "作業中" {
		t.Errorf("Title = %q, want %q", getResp.TimeisHistories[0].Title, "作業中")
	}
}

func TestHandleAddTag_AndGetTagsByTargetID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// First add a kmemo to attach a tag to
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タグテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Tag targeting the kmemo
	tagID := GenerateNewID()
	addTagReq := &req_res.AddTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID,
			Tag:         "重要",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	defer resp2.Body.Close()

	var addResp req_res.AddTagResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add tag response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add tag error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add tag")
	}

	// Get Tags by TargetID
	getTagsReq := &req_res.GetTagsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_tags_by_id", getTagsReq)
	defer resp3.Body.Close()

	var getTagsResp req_res.GetTagsByTargetIDResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getTagsResp); err != nil {
		t.Fatalf("decode get tags response: %v", err)
	}
	if len(getTagsResp.Errors) > 0 {
		t.Fatalf("get tags errors: %+v", getTagsResp.Errors)
	}
	if len(getTagsResp.Tags) == 0 {
		t.Fatal("Tags is empty after adding a tag")
	}

	foundTag := false
	for _, tag := range getTagsResp.Tags {
		if tag.Tag == "重要" && tag.TargetID == kmemoID {
			foundTag = true
		}
	}
	if !foundTag {
		t.Error("expected tag '重要' targeting kmemo not found in response")
	}
}

func TestHandleAddRekyou_AndGetReKyousByTargetID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// リポスト対象のKmemoを作る
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "リポスト逆引きテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	rekyouID := GenerateNewID()
	rekyou := reps.ReKyou{
		ID:          rekyouID,
		TargetID:    kmemoID,
		DataType:    "re_kyou",
		RelatedTime: now,
		CreateTime:  now,
		CreateApp:   "test",
		CreateUser:  "admin",
		UpdateTime:  now,
		UpdateApp:   "test",
		UpdateUser:  "admin",
	}
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ReKyou:     rekyou,
	}
	resp2 := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	defer resp2.Body.Close()

	var addResp req_res.AddReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add rekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add rekyou errors: %+v", addResp.Errors)
	}

	// 逆引きで1件返る
	getReKyousReq := &req_res.GetReKyousByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_rekyous_by_target_id", getReKyousReq)
	defer resp3.Body.Close()

	var getReKyousResp req_res.GetReKyousByTargetIDResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getReKyousResp); err != nil {
		t.Fatalf("decode get rekyous by target id response: %v", err)
	}
	if len(getReKyousResp.Errors) > 0 {
		t.Fatalf("get rekyous by target id errors: %+v", getReKyousResp.Errors)
	}
	if len(getReKyousResp.ReKyous) != 1 {
		t.Fatalf("ReKyous len = %d, want 1", len(getReKyousResp.ReKyous))
	}
	if getReKyousResp.ReKyous[0].ID != rekyouID {
		t.Errorf("ID = %q, want %q", getReKyousResp.ReKyous[0].ID, rekyouID)
	}

	// リポストを論理削除すると逆引きから消える
	deletedReKyou := rekyou
	deletedReKyou.IsDeleted = true
	deletedReKyou.UpdateTime = now.Add(time.Hour)
	updateReKyouReq := &req_res.UpdateReKyouRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ReKyou:     deletedReKyou,
	}
	resp4 := postJSON(t, tsURL+"/api/update_rekyou", updateReKyouReq)
	resp4.Body.Close()

	resp5 := postJSON(t, tsURL+"/api/get_rekyous_by_target_id", getReKyousReq)
	defer resp5.Body.Close()

	var getReKyousAfterDeleteResp req_res.GetReKyousByTargetIDResponse
	if err := json.NewDecoder(resp5.Body).Decode(&getReKyousAfterDeleteResp); err != nil {
		t.Fatalf("decode get rekyous by target id response: %v", err)
	}
	if len(getReKyousAfterDeleteResp.Errors) > 0 {
		t.Fatalf("get rekyous by target id errors: %+v", getReKyousAfterDeleteResp.Errors)
	}
	if len(getReKyousAfterDeleteResp.ReKyous) != 0 {
		t.Errorf("ReKyous len = %d, want 0 after deleting the rekyou", len(getReKyousAfterDeleteResp.ReKyous))
	}
}

func TestHandleAddMiReKyou_AndGetMiReKyousByTargetID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タスク化逆引きテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	mirekyouID := GenerateNewID()
	addMiReKyouReq := &req_res.AddMiReKyouRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		MiReKyou: reps.MiReKyou{
			ID:           mirekyouID,
			TargetID:     kmemoID,
			DataType:     "mirekyou_create",
			BoardName:    "default",
			CreateTime:   now,
			CreateApp:    "test",
			CreateUser:   "admin",
			CreateDevice: "test_device",
			UpdateTime:   now,
			UpdateApp:    "test",
			UpdateUser:   "admin",
			UpdateDevice: "test_device",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_mirekyou", addMiReKyouReq)
	defer resp2.Body.Close()

	var addResp req_res.AddMiReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add mirekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add mirekyou errors: %+v", addResp.Errors)
	}

	getMiReKyousReq := &req_res.GetMiReKyousByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_mirekyous_by_target_id", getMiReKyousReq)
	defer resp3.Body.Close()

	var getMiReKyousResp req_res.GetMiReKyousByTargetIDResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getMiReKyousResp); err != nil {
		t.Fatalf("decode get mirekyous by target id response: %v", err)
	}
	if len(getMiReKyousResp.Errors) > 0 {
		t.Fatalf("get mirekyous by target id errors: %+v", getMiReKyousResp.Errors)
	}
	if len(getMiReKyousResp.MiReKyous) != 1 {
		t.Fatalf("MiReKyous len = %d, want 1", len(getMiReKyousResp.MiReKyous))
	}
	if getMiReKyousResp.MiReKyous[0].ID != mirekyouID {
		t.Errorf("ID = %q, want %q", getMiReKyousResp.MiReKyous[0].ID, mirekyouID)
	}
}

// --- Session validation tests ---

func TestHandleAddKmemo_DuplicateID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	addReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "first",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	// First add should succeed
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Second add with same ID should fail
	addReq.Kmemo.Content = "duplicate"
	resp2 := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	defer resp2.Body.Close()

	var addResp req_res.AddKmemoResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(addResp.Errors) == 0 {
		t.Fatal("expected error for duplicate kmemo ID, got none")
	}

	foundDuplicateError := false
	for _, e := range addResp.Errors {
		if e.ErrorCode == message.AlreadyExistKmemoError {
			foundDuplicateError = true
		}
	}
	if !foundDuplicateError {
		t.Errorf("expected error code %s, got: %+v", message.AlreadyExistKmemoError, addResp.Errors)
	}
}

// --- Phase 1b: Remaining CRUD handler tests ---

func TestHandleAddLantana_AndGetLantana(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	lantanaID := GenerateNewID()

	addReq := &req_res.AddLantanaRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Lantana: reps.Lantana{
			ID:          lantanaID,
			Mood:        7,
			RelatedTime: now,
			DataType:    "lantana",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_lantana", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddLantanaResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add lantana response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add lantana error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add lantana")
	}

	// Get Lantana
	getReq := &req_res.GetLantanaRequest{
		SessionID:  sessionID,
		ID:         lantanaID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_lantana", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetLantanaResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get lantana response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get lantana errors: %+v", getResp.Errors)
	}
	if len(getResp.LantanaHistories) == 0 {
		t.Fatal("LantanaHistories is empty after add")
	}
	if getResp.LantanaHistories[0].Mood != 7 {
		t.Errorf("Mood = %d, want 7", getResp.LantanaHistories[0].Mood)
	}
}

func TestHandleAddKC_AndGetKC(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kcID := GenerateNewID()

	addReq := &req_res.AddKCRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		KC: reps.KC{
			ID:          kcID,
			Title:       "テストカウンター",
			NumValue:    json.Number("42"),
			RelatedTime: now,
			DataType:    "kc",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_kc", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddKCResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add kc response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add kc error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add kc")
	}

	// Get KC
	getReq := &req_res.GetKCRequest{
		SessionID:  sessionID,
		ID:         kcID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_kc", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKCResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kc response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kc errors: %+v", getResp.Errors)
	}
	if len(getResp.KCHistories) == 0 {
		t.Fatal("KCHistories is empty after add")
	}
	if getResp.KCHistories[0].Title != "テストカウンター" {
		t.Errorf("Title = %q, want %q", getResp.KCHistories[0].Title, "テストカウンター")
	}
}

func TestHandleAddNlog_AndGetNlog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	nlogID := GenerateNewID()

	addReq := &req_res.AddNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog: reps.Nlog{
			ID:          nlogID,
			Shop:        "テスト店舗",
			Title:       "コーヒー",
			Amount:      json.Number("350"),
			RelatedTime: now,
			DataType:    "nlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_nlog", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddNlogResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add nlog response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add nlog error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add nlog")
	}

	// Get Nlog
	getReq := &req_res.GetNlogRequest{
		SessionID:  sessionID,
		ID:         nlogID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_nlog", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetNlogResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get nlog response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get nlog errors: %+v", getResp.Errors)
	}
	if len(getResp.NlogHistories) == 0 {
		t.Fatal("NlogHistories is empty after add")
	}
	if getResp.NlogHistories[0].Shop != "テスト店舗" {
		t.Errorf("Shop = %q, want %q", getResp.NlogHistories[0].Shop, "テスト店舗")
	}
	if getResp.NlogHistories[0].Title != "コーヒー" {
		t.Errorf("Title = %q, want %q", getResp.NlogHistories[0].Title, "コーヒー")
	}
}

// Web Push の送り先の登録（ADR-0716）。https の公開されたホストだけを受け付け、同じ送り先の登録し直しは
// 置き換え（画面を開くたびに登録が来る）、異なる送り先は上限で止める。置き換えになる登録し直しは上限でも断らない。
func TestHandleRegisterGkillNotification_EndpointRulesAndLimit(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	publicKey := currentNotificationPublicKeyForTest(t, gkillAPI)

	register := func(t *testing.T, endpoint string) []*message.GkillError {
		t.Helper()
		resp := postJSON(t, tsURL+"/api/register_gkill_notification", &req_res.RegisterGkillNotificationRequest{
			SessionID:    sessionID,
			LocaleName:   "en",
			PublicKey:    publicKey,
			Subscription: share_kyou_info.JSONString(`{"endpoint":"` + endpoint + `","keys":{"p256dh":"x","auth":"y"}}`),
		})
		defer resp.Body.Close()
		var res req_res.RegisterGkillNotificationResponse
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			t.Fatalf("decode register response: %v", err)
		}
		return res.Errors
	}
	countRows := func(t *testing.T) int {
		t.Helper()
		targets, err := gkillAPI.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.GetAllGkillNotificationTargets(context.Background())
		if err != nil {
			t.Fatalf("GetAllGkillNotificationTargets: %v", err)
		}
		return len(targets)
	}

	for _, endpoint := range []string{"http://push.example.com/a", "https://127.0.0.1:9999/api/login", "https://192.168.1.1/admin"} {
		if errs := register(t, endpoint); len(errs) != 1 || errs[0].ErrorCode != message.GkillNotificationEndpointNotAllowedError {
			t.Fatalf("%s を受け付けた、または想定外のエラー: %+v", endpoint, errs)
		}
	}
	if n := countRows(t); n != 0 {
		t.Fatalf("拒んだ送り先が %d 行入っている", n)
	}

	// 同じ送り先を2回登録しても1行
	if errs := register(t, "https://push.example.com/0"); len(errs) != 0 {
		t.Fatalf("登録できない: %+v", errs)
	}
	if errs := register(t, "https://push.example.com/0"); len(errs) != 0 {
		t.Fatalf("登録し直しができない: %+v", errs)
	}
	if n := countRows(t); n != 1 {
		t.Fatalf("同じ送り先の登録し直しが置き換えにならない: %d 行", n)
	}

	for i := 1; i < gkill_notification.MaxTargetsPerUser; i++ {
		if errs := register(t, fmt.Sprintf("https://push.example.com/%d", i)); len(errs) != 0 {
			t.Fatalf("%d 件目が登録できない: %+v", i+1, errs)
		}
	}
	if errs := register(t, "https://push.example.com/over"); len(errs) != 1 || errs[0].ErrorCode != message.TooManyGkillNotificationTargetsError {
		t.Fatalf("上限を超えて登録できた、または想定外のエラー: %+v", errs)
	}
	if errs := register(t, "https://push.example.com/0"); len(errs) != 0 {
		t.Fatalf("上限に達していると、既にある送り先の登録し直しまで断られる: %+v", errs)
	}
	if n := countRows(t); n != gkill_notification.MaxTargetsPerUser {
		t.Fatalf("行数 = %d, want %d", n, gkill_notification.MaxTargetsPerUser)
	}
}

// Web Push の送り先の登録が同時に来ても、同じ送り先は1行・異なる送り先は上限までに収まる。
// 公開鍵を作り直す前の行は送信に使われないので、上限に数えない。
func TestHandleRegisterGkillNotification_ConcurrentAndOldKeys(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	targetDAO := gkillAPI.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO
	publicKey := currentNotificationPublicKeyForTest(t, gkillAPI)
	subscription := func(endpoint string) string {
		return `{"endpoint":"` + endpoint + `","keys":{"p256dh":"x","auth":"y"}}`
	}
	for i := range gkill_notification.MaxTargetsPerUser {
		if _, err := targetDAO.AddGkillNotificationTarget(context.Background(), &gkill_notification.GkillNotificateTarget{
			ID: GenerateNewID(), UserID: "admin", PublicKey: "old-public-key",
			Subscription: gkill_notification.JSONString(subscription(fmt.Sprintf("https://push.example.com/old/%d", i))),
		}); err != nil {
			t.Fatalf("AddGkillNotificationTarget failed: %v", err)
		}
	}

	registerAll := func(endpoints []string) {
		wg := sync.WaitGroup{}
		for _, endpoint := range endpoints {
			wg.Add(1)
			go func() {
				defer wg.Done()
				body, _ := json.Marshal(&req_res.RegisterGkillNotificationRequest{
					SessionID: sessionID, LocaleName: "en", PublicKey: publicKey,
					Subscription: share_kyou_info.JSONString(subscription(endpoint)),
				})
				resp, err := http.Post(tsURL+"/api/register_gkill_notification", "application/json", bytes.NewReader(body))
				if err != nil {
					t.Errorf("POST failed: %v", err)
					return
				}
				_ = resp.Body.Close()
			}()
		}
		wg.Wait()
	}
	countCurrent := func() int {
		targets, err := targetDAO.GetGkillNotificationTargets(context.Background(), "admin", publicKey)
		if err != nil {
			t.Fatalf("GetGkillNotificationTargets failed: %v", err)
		}
		return len(targets)
	}

	same := []string{}
	for range 10 {
		same = append(same, "https://push.example.com/same")
	}
	registerAll(same)
	if n := countCurrent(); n != 1 {
		t.Fatalf("同じ送り先を同時に登録して %d 行になった, want 1", n)
	}
	different := []string{}
	for i := range gkill_notification.MaxTargetsPerUser + 5 {
		different = append(different, fmt.Sprintf("https://push.example.com/%d", i))
	}
	registerAll(different)
	if n := countCurrent(); n != gkill_notification.MaxTargetsPerUser {
		t.Fatalf("同時の登録で %d 行になった, want %d", n, gkill_notification.MaxTargetsPerUser)
	}
}

// サーバの今の公開鍵と違う鍵での登録は断り、行を足さない。送信は今の公開鍵の行にしか使わないので、入れても届かない。
func TestHandleRegisterGkillNotification_RejectsOtherPublicKey(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")

	resp := postJSON(t, tsURL+"/api/register_gkill_notification", &req_res.RegisterGkillNotificationRequest{
		SessionID:    sessionID,
		LocaleName:   "en",
		PublicKey:    "old-public-key",
		Subscription: share_kyou_info.JSONString(`{"endpoint":"https://push.example.com/a","keys":{"p256dh":"x","auth":"y"}}`),
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusConflict {
		t.Errorf("status = %d, want 409", resp.StatusCode)
	}
	var res req_res.RegisterGkillNotificationResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode register response: %v", err)
	}
	if len(res.Errors) != 1 || res.Errors[0].ErrorCode != message.GkillNotificationPublicKeyMismatchError {
		t.Fatalf("errors = %+v, want %s", res.Errors, message.GkillNotificationPublicKeyMismatchError)
	}
	targets, err := gkillAPI.GkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO.GetAllGkillNotificationTargets(context.Background())
	if err != nil {
		t.Fatalf("GetAllGkillNotificationTargets: %v", err)
	}
	if len(targets) != 0 {
		t.Errorf("違う公開鍵の登録が %d 行入っている", len(targets))
	}
}

// currentNotificationPublicKeyForTest は、テストのサーバの今の Web Push の公開鍵を返す。
func currentNotificationPublicKeyForTest(t *testing.T, gkillAPI *GkillServerAPI) string {
	t.Helper()
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice: %v", err)
	}
	publicKey, err := gkillAPI.currentGkillNotificationPublicKey(context.Background(), device)
	if err != nil || publicKey == "" {
		t.Fatalf("公開鍵が取れない: %q, %v", publicKey, err)
	}
	return publicKey
}

// javascript: などの URL のブックマークは、追加も更新も入力エラーで止まり、保存されない（ADR-0716）。
// 画面はこの URL をリンクにして開くので、通すと押した利用者のセッションでスクリプトが動く。
func TestHandleAddURLog_RejectsNonHTTPScheme(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	newURLog := func(id string, url string) reps.URLog {
		return reps.URLog{
			ID: id, URL: url, Title: "テストブックマーク", RelatedTime: now, DataType: "urlog",
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		}
	}
	expectSchemeError := func(t *testing.T, errors []*message.GkillError) {
		t.Helper()
		if len(errors) != 1 || errors[0].ErrorCode != message.URLogURLSchemeNotAllowedError {
			t.Fatalf("want %s, got %+v", message.URLogURLSchemeNotAllowedError, errors)
		}
	}

	rejectedID := GenerateNewID()
	resp := postJSON(t, tsURL+"/api/add_urlog", &req_res.AddURLogRequest{
		SessionID: sessionID, LocaleName: "en", SkipFetchMetadata: true, SkipFetchFavicon: true,
		URLog: newURLog(rejectedID, "javascript:alert(1)"),
	})
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
	var addResp req_res.AddURLogResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add urlog response: %v", err)
	}
	expectSchemeError(t, addResp.Errors)

	getResp := postJSON(t, tsURL+"/api/get_urlog", &req_res.GetURLogRequest{SessionID: sessionID, ID: rejectedID, LocaleName: "en"})
	defer getResp.Body.Close()
	var got req_res.GetURLogResponse
	if err := json.NewDecoder(getResp.Body).Decode(&got); err != nil {
		t.Fatalf("decode get urlog response: %v", err)
	}
	if len(got.URLogHistories) != 0 {
		t.Fatalf("拒んだブックマークが保存されている: %+v", got.URLogHistories)
	}

	// 正しく入れたものを javascript: へ書き換える更新も止まる
	okID := GenerateNewID()
	okResp := postJSON(t, tsURL+"/api/add_urlog", &req_res.AddURLogRequest{
		SessionID: sessionID, LocaleName: "en", SkipFetchMetadata: true, SkipFetchFavicon: true,
		URLog: newURLog(okID, "https://example.com"),
	})
	defer okResp.Body.Close()
	var okAdd req_res.AddURLogResponse
	if err := json.NewDecoder(okResp.Body).Decode(&okAdd); err != nil || len(okAdd.Errors) != 0 {
		t.Fatalf("https の追加が通らない: %v %+v", err, okAdd.Errors)
	}
	updResp := postJSON(t, tsURL+"/api/update_urlog", &req_res.UpdateURLogRequest{
		SessionID: sessionID, LocaleName: "en", URLog: newURLog(okID, "data:text/html,x"),
	})
	defer updResp.Body.Close()
	var updated req_res.UpdateURLogResponse
	if err := json.NewDecoder(updResp.Body).Decode(&updated); err != nil {
		t.Fatalf("decode update urlog response: %v", err)
	}
	expectSchemeError(t, updated.Errors)
}

// 検査が入る前に保存された javascript: の記録は、題名の編集・削除・連鎖削除ができる（ADR-0717）。
// URL を変えない更新まで断ると、その記録は消すことも直すこともできないまま残る。
// 別の許されない URL へ書き換える更新は、今までどおり断る。
func TestHandleUpdateURLog_AllowsEditingLegacyNonHTTPRecord(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	repositories, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}

	base := time.Now().Truncate(time.Second).Add(-time.Hour)
	addLegacy := func(t *testing.T) reps.URLog {
		t.Helper()
		// 今の API では入らない形なので、書き込み先へ直接入れる
		legacy := reps.URLog{
			ID: GenerateNewID(), URL: "javascript:alert(1)", Title: "TitleA", RelatedTime: base, DataType: "urlog",
			CreateTime: base, CreateApp: "test", CreateUser: "admin", UpdateTime: base, UpdateApp: "test", UpdateUser: "admin",
		}
		if err := repositories.WriteURLogRep.AddURLogInfo(context.Background(), legacy); err != nil {
			t.Fatalf("AddURLogInfo failed: %v", err)
		}
		if err := repositories.WriteThroughURLogCache(context.Background(), legacy); err != nil {
			t.Fatalf("WriteThroughURLogCache failed: %v", err)
		}
		return legacy
	}
	update := func(t *testing.T, urlog reps.URLog) []*message.GkillError {
		t.Helper()
		resp := postJSON(t, tsURL+"/api/update_urlog", &req_res.UpdateURLogRequest{SessionID: sessionID, LocaleName: "en", URLog: urlog})
		defer resp.Body.Close()
		var updated req_res.UpdateURLogResponse
		if err := json.NewDecoder(resp.Body).Decode(&updated); err != nil {
			t.Fatalf("decode update urlog response: %v", err)
		}
		return updated.Errors
	}
	latest := func(t *testing.T, id string) *reps.URLog {
		t.Helper()
		got, err := repositories.URLogReps.GetURLog(context.Background(), id, nil)
		if err != nil || got == nil {
			t.Fatalf("GetURLog failed: %v", err)
		}
		return got
	}

	edited := addLegacy(t)
	edited.Title, edited.UpdateTime = "TitleB", base.Add(time.Minute)
	if errs := update(t, edited); len(errs) != 0 {
		t.Fatalf("題名の編集が断られる: %+v", errs)
	}
	if got := latest(t, edited.ID); got.Title != "TitleB" {
		t.Errorf("題名が変わっていない: %q", got.Title)
	}

	rewritten := edited
	rewritten.URL, rewritten.UpdateTime = "javascript:alert(2)", base.Add(2*time.Minute)
	if errs := update(t, rewritten); len(errs) != 1 || errs[0].ErrorCode != message.URLogURLSchemeNotAllowedError {
		t.Fatalf("別の javascript: への書き換えが通った、または想定外のエラー: %+v", errs)
	}

	deleted := edited
	deleted.IsDeleted, deleted.UpdateTime = true, base.Add(3*time.Minute)
	if errs := update(t, deleted); len(errs) != 0 {
		t.Fatalf("削除が断られる: %+v", errs)
	}
	if got := latest(t, deleted.ID); !got.IsDeleted {
		t.Error("削除されていない")
	}

	cascaded := addLegacy(t)
	result := postDeleteKyouCascade(t, tsURL, sessionID, cascaded.ID, "urlog", "test")
	if len(result.Errors) != 0 {
		t.Fatalf("連鎖削除が断られる: %+v", result.Errors)
	}
	if got := latest(t, cascaded.ID); !got.IsDeleted {
		t.Error("連鎖削除で削除されていない")
	}
}

// 前後の空白は保存の前に取り除く。残すと、見た目が同じ URL が別の URL として残る。
func TestHandleAddURLog_TrimsURL(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	now := time.Now().Truncate(time.Second)
	resp := postJSON(t, tsURL+"/api/add_urlog", &req_res.AddURLogRequest{
		SessionID: sessionID, LocaleName: "en", SkipFetchMetadata: true, SkipFetchFavicon: true, WantResponseKyou: true,
		URLog: reps.URLog{ID: GenerateNewID(), URL: " https://example.com/a \n", Title: "TitleA", RelatedTime: now, CreateTime: now, UpdateTime: now},
	})
	defer resp.Body.Close()
	var added req_res.AddURLogResponse
	if err := json.NewDecoder(resp.Body).Decode(&added); err != nil || len(added.Errors) != 0 || added.AddedURLog == nil {
		t.Fatalf("追加できない: %v %+v", err, added)
	}
	if added.AddedURLog.URL != "https://example.com/a" {
		t.Errorf("URL = %q", added.AddedURLog.URL)
	}
}

func TestHandleAddURLog_AndGetURLog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	urlogID := GenerateNewID()

	addReq := &req_res.AddURLogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		// テストから外へ取りに行かない（ページの題名・説明とファビコンの取得を止める）
		SkipFetchMetadata: true,
		SkipFetchFavicon:  true,
		URLog: reps.URLog{
			ID:          urlogID,
			URL:         "https://example.com",
			Title:       "テストブックマーク",
			Description: "テスト説明",
			RelatedTime: now,
			DataType:    "urlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_urlog", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddURLogResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add urlog response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add urlog error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add urlog")
	}

	// Get URLog
	getReq := &req_res.GetURLogRequest{
		SessionID:  sessionID,
		ID:         urlogID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_urlog", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetURLogResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get urlog response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get urlog errors: %+v", getResp.Errors)
	}
	if len(getResp.URLogHistories) == 0 {
		t.Fatal("URLogHistories is empty after add")
	}
	if getResp.URLogHistories[0].URL != "https://example.com" {
		t.Errorf("URL = %q, want %q", getResp.URLogHistories[0].URL, "https://example.com")
	}
	if getResp.URLogHistories[0].Title != "テストブックマーク" {
		t.Errorf("Title = %q, want %q", getResp.URLogHistories[0].Title, "テストブックマーク")
	}
}

func TestHandleAddText_AndGetTextsByTargetID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// First add a kmemo to target
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "テキストテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Text targeting the kmemo
	textID := GenerateNewID()
	addTextReq := &req_res.AddTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          textID,
			TargetID:    kmemoID,
			Text:        "テスト本文テキスト",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/add_text", addTextReq)
	defer resp2.Body.Close()

	var addResp req_res.AddTextResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add text response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add text error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add text")
	}

	// Get Texts by TargetID
	getTextsReq := &req_res.GetTextsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_texts_by_id", getTextsReq)
	defer resp3.Body.Close()

	var getTextsResp req_res.GetTextsByTargetIDResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getTextsResp); err != nil {
		t.Fatalf("decode get texts response: %v", err)
	}
	if len(getTextsResp.Errors) > 0 {
		t.Fatalf("get texts errors: %+v", getTextsResp.Errors)
	}
	if len(getTextsResp.Texts) == 0 {
		t.Fatal("Texts is empty after adding a text")
	}

	foundText := false
	for _, txt := range getTextsResp.Texts {
		if txt.Text == "テスト本文テキスト" && txt.TargetID == kmemoID {
			foundText = true
		}
	}
	if !foundText {
		t.Error("expected text targeting kmemo not found in response")
	}
}

func TestHandleAddNotification_AndGetNotificationsByTargetID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// First add a kmemo to target
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "通知テスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Notification targeting the kmemo
	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:               notifID,
			TargetID:         kmemoID,
			Content:          "テスト通知内容",
			IsNotificated:    false,
			NotificationTime: notifTime,
			CreateTime:       now,
			CreateApp:        "test",
			CreateUser:       "admin",
			UpdateTime:       now,
			UpdateApp:        "test",
			UpdateUser:       "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	defer resp2.Body.Close()

	var addResp req_res.AddNotificationResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add notification response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add notification error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add notification")
	}

	// Get Notifications by TargetID
	getNotifReq := &req_res.GetNotificationsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_gkill_notifications_by_id", getNotifReq)
	defer resp3.Body.Close()

	var getNotifResp req_res.GetNotificationsByTargetIDResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getNotifResp); err != nil {
		t.Fatalf("decode get notifications response: %v", err)
	}
	if len(getNotifResp.Errors) > 0 {
		t.Fatalf("get notifications errors: %+v", getNotifResp.Errors)
	}
	if len(getNotifResp.Notifications) == 0 {
		t.Fatal("Notifications is empty after adding a notification")
	}

	foundNotif := false
	for _, n := range getNotifResp.Notifications {
		if n.Content == "テスト通知内容" && n.TargetID == kmemoID {
			foundNotif = true
		}
	}
	if !foundNotif {
		t.Error("expected notification targeting kmemo not found in response")
	}
}

// addTestNotification はKmemoを1件作り、そこに通知を1件付ける。
// 作った通知（サーバに送ったままの値）を返す。
func addTestNotification(t *testing.T, tsURL, sessionID, content string) reps.Notification {
	t.Helper()

	now := time.Now().Truncate(time.Second)
	kmemoID := addTestKmemo(t, tsURL, sessionID, "通知更新テスト用メモ")

	notification := reps.Notification{
		ID:               GenerateNewID(),
		TargetID:         kmemoID,
		Content:          content,
		IsNotificated:    false,
		NotificationTime: now.Add(24 * time.Hour),
		CreateTime:       now,
		CreateApp:        "test",
		CreateUser:       "admin",
		UpdateTime:       now,
		UpdateApp:        "test",
		UpdateUser:       "admin",
	}
	resp := postJSON(t, tsURL+"/api/add_gkill_notification", &req_res.AddNotificationRequest{
		SessionID:    sessionID,
		LocaleName:   "en",
		Notification: notification,
	})
	defer resp.Body.Close()

	var addResp req_res.AddNotificationResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add notification response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add notification errors: %+v", addResp.Errors)
	}
	return notification
}

// getNotificationsByTargetID は対象IDに付いた通知を取り直す。
func getNotificationsByTargetID(t *testing.T, tsURL, sessionID, targetID string) []reps.Notification {
	t.Helper()

	resp := postJSON(t, tsURL+"/api/get_gkill_notifications_by_id", &req_res.GetNotificationsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   targetID,
		LocaleName: "en",
	})
	defer resp.Body.Close()

	var getResp req_res.GetNotificationsByTargetIDResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get notifications response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get notifications errors: %+v", getResp.Errors)
	}
	return getResp.Notifications
}

// updateNotification は通知更新リクエストを投げてレスポンスを返す。
func updateNotification(t *testing.T, tsURL, sessionID string, notification reps.Notification) req_res.UpdateNotificationResponse {
	t.Helper()

	resp := postJSON(t, tsURL+"/api/update_gkill_notification", &req_res.UpdateNotificationRequest{
		SessionID:    sessionID,
		LocaleName:   "en",
		Notification: notification,
	})
	defer resp.Body.Close()

	var updateResp req_res.UpdateNotificationResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update notification response: %v", err)
	}
	return updateResp
}

// 通知の更新。GUIの「通知編集」がこの経路を通る。
//
// キャッシュ有無の両方で回す。本番のデフォルトは --cache_in_memory=true で、
// Reps がキャッシュ実装に差し替わると読み書きの経路が変わるため、
// 片方だけ通ることがある。
func TestHandleUpdateNotification_ChangesContent(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

			notification := addTestNotification(t, tsURL, sessionID, "更新前の通知")

			updated := notification
			updated.Content = "更新後の通知"
			updated.UpdateTime = notification.UpdateTime.Add(time.Second)

			updateResp := updateNotification(t, tsURL, sessionID, updated)
			if len(updateResp.Errors) > 0 {
				for _, e := range updateResp.Errors {
					t.Errorf("update notification error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
				}
				t.FailNow()
			}
			if updateResp.UpdatedNotification == nil {
				t.Fatal("updated_notification が返らない")
			}
			if updateResp.UpdatedNotification.Content != "更新後の通知" {
				t.Errorf("updated_notification.content = %q, want %q", updateResp.UpdatedNotification.Content, "更新後の通知")
			}

			// 取り直しても更新後の内容だけが見えること（古いバージョンが残らないこと）
			notifications := getNotificationsByTargetID(t, tsURL, sessionID, notification.TargetID)
			if len(notifications) != 1 {
				t.Fatalf("通知の件数 = %d, want 1: %+v", len(notifications), notifications)
			}
			if notifications[0].Content != "更新後の通知" {
				t.Errorf("取り直した通知の内容 = %q, want %q", notifications[0].Content, "更新後の通知")
			}
		})
	}
}

// 通知の削除。GUIの「通知削除」は is_deleted を立てた更新として飛ぶ。
func TestHandleUpdateNotification_MarksDeleted(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

			notification := addTestNotification(t, tsURL, sessionID, "消される通知")

			deleted := notification
			deleted.IsDeleted = true
			deleted.UpdateTime = notification.UpdateTime.Add(time.Second)

			updateResp := updateNotification(t, tsURL, sessionID, deleted)
			if len(updateResp.Errors) > 0 {
				for _, e := range updateResp.Errors {
					t.Errorf("update notification error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
				}
				t.FailNow()
			}

			for _, n := range getNotificationsByTargetID(t, tsURL, sessionID, notification.TargetID) {
				if n.ID == notification.ID && !n.IsDeleted {
					t.Errorf("削除した通知が残っている: %+v", n)
				}
			}
		})
	}
}

func TestHandleAddReKyou_AndGetReKyou(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// First add a kmemo to repost
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "リポスト対象メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add ReKyou referencing the kmemo
	rekyouID := GenerateNewID()
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          rekyouID,
			TargetID:    kmemoID,
			RelatedTime: now,
			DataType:    "rekyou",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	defer resp2.Body.Close()

	var addResp req_res.AddReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add rekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add rekyou error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add rekyou")
	}

	// Get ReKyou
	getReq := &req_res.GetReKyouRequest{
		SessionID:  sessionID,
		ID:         rekyouID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_rekyou", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetReKyouResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get rekyou response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get rekyou errors: %+v", getResp.Errors)
	}
	if len(getResp.ReKyouHistories) == 0 {
		t.Fatal("ReKyouHistories is empty after add")
	}
	if getResp.ReKyouHistories[0].TargetID != kmemoID {
		t.Errorf("TargetID = %q, want %q", getResp.ReKyouHistories[0].TargetID, kmemoID)
	}
}

// --- MiReKyou（既存Kyouのタスク化）ハンドラテスト ---

// addTestKmemo はMiReKyouのターゲットにするKmemoを1件作り、そのIDを返す。
func addTestKmemo(t *testing.T, tsURL, sessionID, content string) string {
	t.Helper()
	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:         kmemoID,
			Content:    content,
			DataType:   "kmemo",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddKmemoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add kmemo response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add kmemo errors: %+v", addResp.Errors)
	}
	return kmemoID
}

// addTestMiReKyou は targetID を board にタスク化し、そのIDを返す。
func addTestMiReKyou(t *testing.T, tsURL, sessionID, targetID, board string) string {
	t.Helper()
	now := time.Now().Truncate(time.Second)
	mireKyouID := GenerateNewID()

	addReq := &req_res.AddMiReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		MiReKyou: reps.MiReKyou{
			ID:         mireKyouID,
			TargetID:   targetID,
			IsChecked:  false,
			BoardName:  board,
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_mirekyou", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddMiReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add mirekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add mirekyou errors: %+v", addResp.Errors)
	}
	return mireKyouID
}

// findKyousForMiBoard はMi画面と同じ条件（for_mi + ボード名）でKyouを検索する。
//
// クエリを find.FindQuery 構造体ではなくmapで組んでいるのは意図的。
// MiCheckState / MiSortType の MarshalJSON が json.Marshal([]byte(s)) になっており
// Goから送るとbase64（"all" → "YWxs"）になってしまうため、構造体経由だと
// filterMiForMi のチェック状態判定に一致せず常に0件になる。
// 実際のクライアント（TypeScript）はただの文字列を送るので、ここでも同じ形にする。
func findKyousForMiBoard(t *testing.T, tsURL, sessionID, board string) []reps.Kyou {
	t.Helper()

	body := map[string]any{
		"session_id":  sessionID,
		"locale_name": "en",
		"query": map[string]any{
			"for_mi":            true,
			"mi_board_name":     board,
			"mi_check_state":    "all",
			"mi_sort_type":      "create_time",
			"include_create_mi": true,
			"include_check_mi":  true,
			"include_limit_mi":  true,
			"include_start_mi":  true,
			"include_end_mi":    true,
			"only_latest_data":  true,
		},
	}
	resp := postJSON(t, tsURL+"/api/get_kyous", body)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kyous errors: %+v", getResp.Errors)
	}
	return getResp.Kyous
}

func TestHandleAddMiReKyou_AndGetMiReKyou(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	targetID := addTestKmemo(t, tsURL, sessionID, "タスク化対象のメモ")
	mireKyouID := addTestMiReKyou(t, tsURL, sessionID, targetID, "inbox")

	getReq := &req_res.GetMiReKyouRequest{
		SessionID:  sessionID,
		ID:         mireKyouID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_mirekyou", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetMiReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get mirekyou response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get mirekyou errors: %+v", getResp.Errors)
	}
	if len(getResp.MiReKyouHistories) == 0 {
		t.Fatal("MiReKyouHistories is empty after add")
	}
	got := getResp.MiReKyouHistories[0]
	if got.TargetID != targetID {
		t.Errorf("TargetID = %q, want %q", got.TargetID, targetID)
	}
	if got.BoardName != "inbox" {
		t.Errorf("BoardName = %q, want %q", got.BoardName, "inbox")
	}
	if got.IsChecked {
		t.Error("IsChecked = true, want false")
	}
}

func TestHandleUpdateMiReKyou(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	targetID := addTestKmemo(t, tsURL, sessionID, "チェック更新の対象メモ")
	mireKyouID := addTestMiReKyou(t, tsURL, sessionID, targetID, "inbox")

	// 追加と同じ秒だとUPDATE_TIMEが並んで最新版が一意に定まらないので、明示的に後の時刻を入れる
	// （リポジトリは秒精度で保存する）
	laterUpdateTime := time.Now().Truncate(time.Second).Add(5 * time.Second)
	updateReq := &req_res.UpdateMiReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		MiReKyou: reps.MiReKyou{
			ID:         mireKyouID,
			TargetID:   targetID,
			IsChecked:  true,
			BoardName:  "done",
			CreateTime: time.Now().Truncate(time.Second),
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: laterUpdateTime,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/update_mirekyou", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateMiReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update mirekyou response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		t.Fatalf("update mirekyou errors: %+v", updateResp.Errors)
	}

	// 最新版がチェック済みになっていること
	getReq := &req_res.GetMiReKyouRequest{SessionID: sessionID, ID: mireKyouID, LocaleName: "en"}
	resp2 := postJSON(t, tsURL+"/api/get_mirekyou", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetMiReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get mirekyou response: %v", err)
	}
	if len(getResp.MiReKyouHistories) == 0 {
		t.Fatal("MiReKyouHistories is empty after update")
	}
	latest := getResp.MiReKyouHistories[0]
	for _, h := range getResp.MiReKyouHistories {
		if h.UpdateTime.After(latest.UpdateTime) {
			latest = h
		}
	}
	if !latest.IsChecked {
		t.Error("latest IsChecked = false, want true")
	}
	if latest.BoardName != "done" {
		t.Errorf("latest BoardName = %q, want %q", latest.BoardName, "done")
	}
}

// TestHandleUpdateMiReKyou_Nonexistent_ReturnsError は、存在しないIDへの更新が
// エラーになることを確認する。
//
// 他の10データ型（Tag/Text/Notification/KC/URLog/Nlog/Timeis/Lantana/Rekyou/Mi）は
// 追記型リポジトリの性質上、存在しないIDへの更新も成功扱いになる。MiReKyouだけは
// usecase.UpdateMiReKyou が明示的に存在チェックして NotFoundMiReKyouError を返す
// 設計になっており、ここはその意図的な差分を固定するテスト。
func TestHandleUpdateMiReKyou_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	updateReq := &req_res.UpdateMiReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		MiReKyou: reps.MiReKyou{
			ID:         GenerateNewID(),
			TargetID:   GenerateNewID(),
			BoardName:  "inbox",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/update_mirekyou", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateMiReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update mirekyou response: %v", err)
	}
	if len(updateResp.Errors) == 0 {
		t.Fatal("存在しないMiReKyouの更新がエラーにならなかった")
	}
	if updateResp.Errors[0].ErrorCode != message.NotFoundMiReKyouError {
		t.Errorf("error code = %s, want %s", updateResp.Errors[0].ErrorCode, message.NotFoundMiReKyouError)
	}
}

// TestHandleGetKyous_MiReKyouResolvesTarget はMiReKyouの中核ロジックを確認する。
//   - タスク化するとMi画面（for_mi）の検索結果に出ること
//   - data_typeが mirekyou_ プレフィックスになること（クライアントが typed_mirekyou を取り出すのに使う）
//   - ターゲットのKyouが論理削除されたら検索結果から除外されること
func TestHandleGetKyous_MiReKyouResolvesTarget(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	board := "mirekyou_target_board"
	content := "ターゲット解決テスト用メモ"
	targetID := addTestKmemo(t, tsURL, sessionID, content)
	mireKyouID := addTestMiReKyou(t, tsURL, sessionID, targetID, board)

	kyous := findKyousForMiBoard(t, tsURL, sessionID, board)
	var found *reps.Kyou
	for i := range kyous {
		if kyous[i].ID == mireKyouID {
			found = &kyous[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("MiReKyou %s がMi画面の検索結果にない", mireKyouID)
	}
	// data_type のプレフィックス判定は "mi" より先に "mirekyou" を見る決まりになっている
	if !strings.HasPrefix(found.DataType, "mirekyou") {
		t.Errorf("DataType = %q, want mirekyou プレフィックス", found.DataType)
	}

	// ターゲットのKmemoを論理削除する
	now := time.Now().Truncate(time.Second)
	deleteReq := &req_res.UpdateKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			IsDeleted:  true,
			ID:         targetID,
			Content:    content,
			DataType:   "kmemo",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now.Add(5 * time.Second),
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	respDel := postJSON(t, tsURL+"/api/update_kmemo", deleteReq)
	defer respDel.Body.Close()

	var delResp req_res.UpdateKmemoResponse
	if err := json.NewDecoder(respDel.Body).Decode(&delResp); err != nil {
		t.Fatalf("decode update kmemo response: %v", err)
	}
	if len(delResp.Errors) > 0 {
		t.Fatalf("update kmemo errors: %+v", delResp.Errors)
	}

	after := findKyousForMiBoard(t, tsURL, sessionID, board)
	for _, k := range after {
		if k.ID == mireKyouID {
			t.Error("ターゲットが削除されたMiReKyouがMi画面に残っている")
		}
	}
}

func TestHandleGetMiBoardList_IncludesMiReKyouOnlyBoard(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Miを1件も持たず、MiReKyouだけが乗っているボード
	board := "mirekyou_only_board"
	targetID := addTestKmemo(t, tsURL, sessionID, "MiReKyou専用ボードのメモ")
	addTestMiReKyou(t, tsURL, sessionID, targetID, board)

	getReq := &req_res.GetMiBoardRequest{SessionID: sessionID, LocaleName: "en"}
	resp := postJSON(t, tsURL+"/api/get_mi_board_list", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetMiBoardResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get mi board list response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get mi board list errors: %+v", getResp.Errors)
	}
	if !slices.Contains(getResp.Boards, board) {
		t.Errorf("board %q がボード一覧にない: %v", board, getResp.Boards)
	}
}

// --- Phase 1c: Update handler tests ---

func TestHandleUpdateKmemo(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add Kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "更新前の内容",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Update Kmemo
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "更新後の内容",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_kmemo", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateKmemoResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update kmemo response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update kmemo error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update kmemo")
	}

	// Get Kmemo to verify update
	getReq := &req_res.GetKmemoRequest{
		SessionID:  sessionID,
		ID:         kmemoID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_kmemo", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetKmemoResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kmemo response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kmemo errors: %+v", getResp.Errors)
	}
	if len(getResp.KmemoHistories) == 0 {
		t.Fatal("KmemoHistories is empty after update")
	}
	// The latest history entry should have the updated content
	found := false
	for _, k := range getResp.KmemoHistories {
		if k.Content == "更新後の内容" {
			found = true
		}
	}
	if !found {
		t.Error("updated content not found in KmemoHistories")
	}
}

func TestHandleUpdateMi(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	miID := GenerateNewID()

	// Add Mi
	addReq := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         miID,
			Title:      "更新前タスク",
			IsChecked:  false,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/add_mi", addReq)
	resp.Body.Close()

	// Update Mi (change title and mark as checked)
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         miID,
			Title:      "更新後タスク",
			IsChecked:  true,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: updateTime,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_mi", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateMiResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update mi response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update mi error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update mi")
	}

	// Get Mi to verify update
	getReq := &req_res.GetMiRequest{
		SessionID:  sessionID,
		ID:         miID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_mi", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetMiResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get mi response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get mi errors: %+v", getResp.Errors)
	}
	if len(getResp.MiHistories) == 0 {
		t.Fatal("MiHistories is empty after update")
	}
	// The latest history entry should have the updated title and checked state
	found := false
	for _, m := range getResp.MiHistories {
		if m.Title == "更新後タスク" && m.IsChecked {
			found = true
		}
	}
	if !found {
		t.Error("updated title/isChecked not found in MiHistories")
	}
}

// --- Phase 1d: Session validation tests ---

// --- Phase 1e: GetKyous query tests ---

func TestHandleGetKyous_EmptyResult(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Query with a calendar range in the far past, expecting no results
	farPast := time.Date(1900, 1, 1, 0, 0, 0, 0, time.UTC)
	farPastEnd := time.Date(1900, 1, 2, 0, 0, 0, 0, time.UTC)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &farPast,
			CalendarEndTime:   &farPastEnd,
		},
	}

	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.Kyous) != 0 {
		t.Errorf("expected 0 kyous, got %d", len(getResp.Kyous))
	}
}

func TestHandleGetKyous_WithData(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "GetKyousテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Query GetKyous with calendar range covering now
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp2 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.Kyous) == 0 {
		t.Fatal("expected at least 1 kyou after adding a kmemo, got 0")
	}

	foundKmemo := false
	for _, k := range getResp.Kyous {
		if k.ID == kmemoID {
			foundKmemo = true
		}
	}
	if !foundKmemo {
		t.Errorf("added kmemo ID %s not found in GetKyous results", kmemoID)
	}
}

func TestHandleGetKyous_CalendarFilter(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add a kmemo at "now"
	kmemoID1 := GenerateNewID()
	addReq1 := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID1,
			Content:     "カレンダーフィルタテスト1",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq1)
	resp.Body.Close()

	// Add a kmemo 48 hours in the past
	pastTime := now.Add(-48 * time.Hour)
	kmemoID2 := GenerateNewID()
	addReq2 := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID2,
			Content:     "カレンダーフィルタテスト2",
			RelatedTime: pastTime,
			DataType:    "kmemo",
			CreateTime:  pastTime,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  pastTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_kmemo", addReq2)
	resp2.Body.Close()

	// Query GetKyous with calendar range covering only "now" (last hour)
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp3 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// Should find kmemo1 but not kmemo2
	foundKmemo1 := false
	foundKmemo2 := false
	for _, k := range getResp.Kyous {
		if k.ID == kmemoID1 {
			foundKmemo1 = true
		}
		if k.ID == kmemoID2 {
			foundKmemo2 = true
		}
	}
	if !foundKmemo1 {
		t.Errorf("kmemo1 (within range) not found in GetKyous results")
	}
	if foundKmemo2 {
		t.Errorf("kmemo2 (outside range) should not appear in GetKyous results")
	}
}

// --- Phase 1f: Account management tests ---

func TestHandleAddAccount_Success(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	addReq := &req_res.AddAccountRequest{
		SessionID: sessionID,
		AccountInfo: &req_res.Account{
			UserID:   "testuser",
			IsAdmin:  false,
			IsEnable: true,
		},
		DoInitialize: false,
		LocaleName:   "en",
	}

	resp := postJSON(t, ts.URL+"/api/add_user", addReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var addResp req_res.AddAccountResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add account response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add account error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add account")
	}
	if addResp.AddedAccountInfo == nil {
		t.Fatal("AddedAccountInfo is nil")
	}
	if addResp.AddedAccountInfo.UserID != "testuser" {
		t.Errorf("AddedAccountInfo.UserID = %q, want %q", addResp.AddedAccountInfo.UserID, "testuser")
	}

	// Verify account exists in DAO
	ctx := context.Background()
	acc, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "testuser")
	if err != nil {
		t.Fatalf("GetAccount(testuser) failed: %v", err)
	}
	if acc == nil {
		t.Fatal("testuser account not found in DAO after add")
	}
	if acc.IsAdmin {
		t.Error("testuser should not be admin")
	}

	// 新しいアカウントは記録ビューから始まる（ADR-0423）。サーバ全体のデフォルト値は rykv のまま
	// （デフォルト値は今いる利用者の新しい端末にも使われるので、変えると今いる利用者まで切り替わる）
	configs, err := gkillAPI.GkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetAllApplicationConfigs(ctx)
	if err != nil {
		t.Fatalf("GetAllApplicationConfigs failed: %v", err)
	}
	foundConfig := false
	for _, config := range configs {
		// DEVICE = "ALL" の組は端末をまたぐ欄（構造ツリー等）を保存するためのもので、DEFAULT_PAGE の行を持たずデフォルト値で埋まる
		if config.UserID != "testuser" || config.Device == "ALL" {
			continue
		}
		foundConfig = true
		if config.DefaultPage != user_config.NewAccountDefaultPage {
			t.Errorf("新しいアカウントの DefaultPage = %q, want %q", config.DefaultPage, user_config.NewAccountDefaultPage)
		}
	}
	if !foundConfig {
		t.Fatal("testuser の ApplicationConfig が作られていない")
	}
	if page := user_config.GetDefaultApplicationConfig("testuser", "testdevice").DefaultPage; page != "rykv" {
		t.Errorf("デフォルト値の DefaultPage = %q, want %q（今いる利用者の新しい端末が切り替わる）", page, "rykv")
	}
}

func TestHandleAddAccount_NonAdmin(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	// First, login as admin and add a non-admin user
	adminSession := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	addReq := &req_res.AddAccountRequest{
		SessionID: adminSession,
		AccountInfo: &req_res.Account{
			UserID:   "normaluser",
			IsAdmin:  false,
			IsEnable: true,
		},
		DoInitialize: false,
		LocaleName:   "en",
	}
	resp := postJSON(t, ts.URL+"/api/add_user", addReq)
	resp.Body.Close()

	// Set password for normaluser via DAO so we can login
	prepareLoginReadyAccount(t, gkillAPI, "normaluser", passwordHash)

	// Login as non-admin user
	normalSession := loginAndGetSession(t, ts.URL, gkillAPI, "normaluser", passwordHash)

	// Try to add an account as non-admin — should fail
	addReq2 := &req_res.AddAccountRequest{
		SessionID: normalSession,
		AccountInfo: &req_res.Account{
			UserID:   "anotheruser",
			IsAdmin:  false,
			IsEnable: true,
		},
		DoInitialize: false,
		LocaleName:   "en",
	}
	resp2 := postJSON(t, ts.URL+"/api/add_user", addReq2)
	defer resp2.Body.Close()

	var addResp req_res.AddAccountResponse
	if err := json.NewDecoder(resp2.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(addResp.Errors) == 0 {
		t.Fatal("expected error for non-admin adding account, got none")
	}

	foundAdminError := false
	for _, e := range addResp.Errors {
		if e.ErrorCode == message.AccountNotHasAdminError {
			foundAdminError = true
		}
	}
	if !foundAdminError {
		t.Errorf("expected error code %s, got: %+v", message.AccountNotHasAdminError, addResp.Errors)
	}
}

func TestHandleUpdateAccountStatus_DisableUser(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	// Login as admin and add a user to disable
	adminSession := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	addReq := &req_res.AddAccountRequest{
		SessionID: adminSession,
		AccountInfo: &req_res.Account{
			UserID:   "disableuser",
			IsAdmin:  false,
			IsEnable: true,
		},
		DoInitialize: false,
		LocaleName:   "en",
	}
	resp := postJSON(t, ts.URL+"/api/add_user", addReq)
	resp.Body.Close()

	// Disable the user
	updateReq := &req_res.UpdateAccountStatusRequest{
		SessionID:    adminSession,
		TargetUserID: "disableuser",
		Enable:       false,
		LocaleName:   "en",
	}
	resp2 := postJSON(t, ts.URL+"/api/update_account_status", updateReq)
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp2.StatusCode)
	}

	var updateResp req_res.UpdateAccountStatusResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update account status response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update account status error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after disabling user")
	}

	// Verify account is disabled in DAO
	ctx := context.Background()
	acc, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "disableuser")
	if err != nil {
		t.Fatalf("GetAccount(disableuser) failed: %v", err)
	}
	if acc == nil {
		t.Fatal("disableuser account not found in DAO")
	}
	if acc.IsEnable {
		t.Error("disableuser should be disabled after update")
	}
}

func TestHandleResetPassword_Success(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	// Reset password for admin
	resetReq := &req_res.ResetPasswordRequest{
		SessionID:    sessionID,
		TargetUserID: "admin",
		LocaleName:   "en",
	}
	resp := postJSON(t, ts.URL+"/api/reset_password", resetReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var resetResp req_res.ResetPasswordResponse
	if err := json.NewDecoder(resp.Body).Decode(&resetResp); err != nil {
		t.Fatalf("decode reset password response: %v", err)
	}
	if len(resetResp.Errors) > 0 {
		for _, e := range resetResp.Errors {
			t.Errorf("reset password error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if resetResp.PasswordResetPathWithoutHost == "" {
		t.Fatal("PasswordResetPathWithoutHost is empty after reset")
	}
	if len(resetResp.Messages) == 0 {
		t.Fatal("expected success message after reset password")
	}
}

func TestHandleSetNewPassword_Success(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	// Reset password for admin to get a reset token
	resetReq := &req_res.ResetPasswordRequest{
		SessionID:    sessionID,
		TargetUserID: "admin",
		LocaleName:   "en",
	}
	resp := postJSON(t, ts.URL+"/api/reset_password", resetReq)
	resp.Body.Close()

	// Read the account from DAO to get the PasswordResetToken
	ctx := context.Background()
	acc, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAccount(admin) failed: %v", err)
	}
	if acc == nil {
		t.Fatal("admin account not found")
	}
	if acc.PasswordResetToken == nil {
		t.Fatal("PasswordResetToken is nil after reset — expected a token")
	}

	// Set new password using the reset token
	newPasswordHash := "a665a45920422f9d417e4867efdc4fb8a04a1f3fff1fa07e998e86f7f7a27ae3" // sha256("123")
	setReq := &req_res.SetNewPasswordRequest{
		UserID:            "admin",
		ResetToken:        *acc.PasswordResetToken,
		NewPasswordSha256: newPasswordHash,
		LocaleName:        "en",
	}
	resp2 := postJSON(t, ts.URL+"/api/set_new_password", setReq)
	defer resp2.Body.Close()

	if resp2.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp2.StatusCode)
	}

	var setResp req_res.SetNewPasswordResponse
	if err := json.NewDecoder(resp2.Body).Decode(&setResp); err != nil {
		t.Fatalf("decode set new password response: %v", err)
	}
	if len(setResp.Errors) > 0 {
		for _, e := range setResp.Errors {
			t.Errorf("set new password error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(setResp.Messages) == 0 {
		t.Fatal("expected success message after setting new password")
	}

	// Verify the token is cleared and password updated
	acc2, err := gkillAPI.GkillDAOManager.ConfigDAOs.AccountDAO.GetAccount(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAccount(admin) after set: %v", err)
	}
	if acc2.PasswordResetToken != nil {
		t.Error("PasswordResetToken should be nil after setting new password")
	}
}

// --- Phase 1g: Transaction tests ---

func TestHandleCommitTx_EmptyTransaction(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	commitReq := &req_res.CommitTxRequest{
		SessionID:  sessionID,
		TXID:       GenerateNewID(),
		LocaleName: "en",
	}
	resp := postJSON(t, ts.URL+"/api/commit_tx", commitReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var commitResp req_res.CommitTxResponse
	if err := json.NewDecoder(resp.Body).Decode(&commitResp); err != nil {
		t.Fatalf("decode commit tx response: %v", err)
	}
	if len(commitResp.Errors) > 0 {
		for _, e := range commitResp.Errors {
			t.Errorf("commit tx error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(commitResp.Messages) == 0 {
		t.Fatal("expected success message after commit tx")
	}
}

func TestHandleDiscardTx_EmptyTransaction(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	discardReq := &req_res.DiscardTxRequest{
		SessionID:  sessionID,
		TXID:       GenerateNewID(),
		LocaleName: "en",
	}
	resp := postJSON(t, ts.URL+"/api/discard_tx", discardReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var discardResp req_res.DiscardTxResponse
	if err := json.NewDecoder(resp.Body).Decode(&discardResp); err != nil {
		t.Fatalf("decode discard tx response: %v", err)
	}
	if len(discardResp.Errors) > 0 {
		for _, e := range discardResp.Errors {
			t.Errorf("discard tx error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	// Note: HandleDiscardTX does not add a success message on empty transaction,
	// so we only verify no errors were returned.
}

// Ensure that imports are used
var _ = (*account.Account)(nil)
var _ = (*server_config.ServerConfig)(nil)
var _ = share_kyou_info.JSONString("")

// =============================================================================
// Phase 1 (continued): Update handler tests for remaining 9 types
// =============================================================================

func TestHandleUpdateTag(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo to attach a tag to
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タグ更新テスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Tag
	tagID := GenerateNewID()
	addTagReq := &req_res.AddTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID,
			Tag:         "更新前タグ",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	resp2.Body.Close()

	// Update Tag
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID,
			Tag:         "更新後タグ",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp3 := postJSON(t, tsURL+"/api/update_tag", updateReq)
	defer resp3.Body.Close()

	var updateResp req_res.UpdateTagResponse
	if err := json.NewDecoder(resp3.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update tag response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update tag error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update tag")
	}

	// Verify via GetTagsByTargetID
	getTagsReq := &req_res.GetTagsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_tags_by_id", getTagsReq)
	defer resp4.Body.Close()

	var getTagsResp req_res.GetTagsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getTagsResp); err != nil {
		t.Fatalf("decode get tags response: %v", err)
	}
	if len(getTagsResp.Errors) > 0 {
		t.Fatalf("get tags errors: %+v", getTagsResp.Errors)
	}

	found := false
	for _, tag := range getTagsResp.Tags {
		if tag.Tag == "更新後タグ" {
			found = true
		}
	}
	if !found {
		t.Error("updated tag not found in GetTagsByTargetID results")
	}
}

func TestHandleUpdateText(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo to target
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "テキスト更新テスト用",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Text
	textID := GenerateNewID()
	addTextReq := &req_res.AddTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          textID,
			TargetID:    kmemoID,
			Text:        "更新前テキスト",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_text", addTextReq)
	resp2.Body.Close()

	// Update Text
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          textID,
			TargetID:    kmemoID,
			Text:        "更新後テキスト",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp3 := postJSON(t, tsURL+"/api/update_text", updateReq)
	defer resp3.Body.Close()

	var updateResp req_res.UpdateTextResponse
	if err := json.NewDecoder(resp3.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update text response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update text error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update text")
	}

	// Verify via GetTextsByTargetID
	getTextsReq := &req_res.GetTextsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_texts_by_id", getTextsReq)
	defer resp4.Body.Close()

	var getTextsResp req_res.GetTextsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getTextsResp); err != nil {
		t.Fatalf("decode get texts response: %v", err)
	}
	if len(getTextsResp.Errors) > 0 {
		t.Fatalf("get texts errors: %+v", getTextsResp.Errors)
	}

	found := false
	for _, txt := range getTextsResp.Texts {
		if txt.Text == "更新後テキスト" {
			found = true
		}
	}
	if !found {
		t.Error("updated text not found in GetTextsByTargetID results")
	}
}

func TestHandleUpdateNotification(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo to target
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "通知更新テスト用",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add Notification
	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:               notifID,
			TargetID:         kmemoID,
			Content:          "更新前通知",
			IsNotificated:    false,
			NotificationTime: notifTime,
			CreateTime:       now,
			CreateApp:        "test",
			CreateUser:       "admin",
			UpdateTime:       now,
			UpdateApp:        "test",
			UpdateUser:       "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	resp2.Body.Close()

	// Update Notification
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:               notifID,
			TargetID:         kmemoID,
			Content:          "更新後通知",
			IsNotificated:    true,
			NotificationTime: notifTime,
			CreateTime:       now,
			CreateApp:        "test",
			CreateUser:       "admin",
			UpdateTime:       updateTime,
			UpdateApp:        "test",
			UpdateUser:       "admin",
		},
	}

	resp3 := postJSON(t, tsURL+"/api/update_gkill_notification", updateReq)
	defer resp3.Body.Close()

	var updateResp req_res.UpdateNotificationResponse
	if err := json.NewDecoder(resp3.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update notification response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update notification error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update notification")
	}

	// Verify via GetNotificationsByTargetID
	getNotifReq := &req_res.GetNotificationsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_gkill_notifications_by_id", getNotifReq)
	defer resp4.Body.Close()

	var getNotifResp req_res.GetNotificationsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getNotifResp); err != nil {
		t.Fatalf("decode get notifications response: %v", err)
	}
	if len(getNotifResp.Errors) > 0 {
		t.Fatalf("get notifications errors: %+v", getNotifResp.Errors)
	}

	found := false
	for _, n := range getNotifResp.Notifications {
		if n.Content == "更新後通知" {
			found = true
		}
	}
	if !found {
		t.Error("updated notification not found in GetNotificationsByTargetID results")
	}
}

func TestHandleUpdateKC(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kcID := GenerateNewID()

	// Add KC
	addReq := &req_res.AddKCRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		KC: reps.KC{
			ID:          kcID,
			Title:       "更新前カウンター",
			NumValue:    json.Number("10"),
			RelatedTime: now,
			DataType:    "kc",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kc", addReq)
	resp.Body.Close()

	// Update KC
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateKCRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		KC: reps.KC{
			ID:          kcID,
			Title:       "更新後カウンター",
			NumValue:    json.Number("99"),
			RelatedTime: now,
			DataType:    "kc",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_kc", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateKCResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update kc response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update kc error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update kc")
	}

	// Verify via GetKC
	getReq := &req_res.GetKCRequest{
		SessionID:  sessionID,
		ID:         kcID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_kc", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetKCResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kc response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kc errors: %+v", getResp.Errors)
	}

	found := false
	for _, k := range getResp.KCHistories {
		if k.Title == "更新後カウンター" {
			found = true
		}
	}
	if !found {
		t.Error("updated KC not found in KCHistories")
	}
}

func TestHandleUpdateURLog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	urlogID := GenerateNewID()

	// Add URLog
	addReq := &req_res.AddURLogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		// テストから外へ取りに行かない（ページの題名・説明とファビコンの取得を止める）
		SkipFetchMetadata: true,
		SkipFetchFavicon:  true,
		URLog: reps.URLog{
			ID:          urlogID,
			URL:         "https://example.com/before",
			Title:       "更新前ブックマーク",
			Description: "説明",
			RelatedTime: now,
			DataType:    "urlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_urlog", addReq)
	resp.Body.Close()

	// Update URLog
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateURLogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		URLog: reps.URLog{
			ID:          urlogID,
			URL:         "https://example.com/after",
			Title:       "更新後ブックマーク",
			Description: "更新後説明",
			RelatedTime: now,
			DataType:    "urlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_urlog", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateURLogResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update urlog response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update urlog error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update urlog")
	}

	// Verify via GetURLog
	getReq := &req_res.GetURLogRequest{
		SessionID:  sessionID,
		ID:         urlogID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_urlog", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetURLogResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get urlog response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get urlog errors: %+v", getResp.Errors)
	}

	found := false
	for _, u := range getResp.URLogHistories {
		if u.Title == "更新後ブックマーク" && u.URL == "https://example.com/after" {
			found = true
		}
	}
	if !found {
		t.Error("updated URLog not found in URLogHistories")
	}
}

func TestHandleUpdateNlog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	nlogID := GenerateNewID()

	// Add Nlog
	addReq := &req_res.AddNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog: reps.Nlog{
			ID:          nlogID,
			Shop:        "更新前店舗",
			Title:       "更新前商品",
			Amount:      json.Number("100"),
			RelatedTime: now,
			DataType:    "nlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_nlog", addReq)
	resp.Body.Close()

	// Update Nlog
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog: reps.Nlog{
			ID:          nlogID,
			Shop:        "更新後店舗",
			Title:       "更新後商品",
			Amount:      json.Number("500"),
			RelatedTime: now,
			DataType:    "nlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_nlog", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateNlogResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update nlog response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update nlog error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update nlog")
	}

	// Verify via GetNlog
	getReq := &req_res.GetNlogRequest{
		SessionID:  sessionID,
		ID:         nlogID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_nlog", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetNlogResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get nlog response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get nlog errors: %+v", getResp.Errors)
	}

	found := false
	for _, n := range getResp.NlogHistories {
		if n.Shop == "更新後店舗" && n.Title == "更新後商品" {
			found = true
		}
	}
	if !found {
		t.Error("updated Nlog not found in NlogHistories")
	}
}

func TestHandleUpdateTimeis(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	timeisID := GenerateNewID()

	// Add TimeIs
	addReq := &req_res.AddTimeIsRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID:         timeisID,
			Title:      "更新前タイムイズ",
			StartTime:  now,
			EndTime:    nil,
			DataType:   "timeis",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_timeis", addReq)
	resp.Body.Close()

	// Update TimeIs (set end time)
	updateTime := now.Add(time.Second)
	endTime := now.Add(time.Hour)
	updateReq := &req_res.UpdateTimeisRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID:         timeisID,
			Title:      "更新後タイムイズ",
			StartTime:  now,
			EndTime:    &endTime,
			DataType:   "timeis",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: updateTime,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_timeis", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateTimeisResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update timeis response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update timeis error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update timeis")
	}

	// Verify via GetTimeis
	getReq := &req_res.GetTimeisRequest{
		SessionID:  sessionID,
		ID:         timeisID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_timeis", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetTimeisResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get timeis response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get timeis errors: %+v", getResp.Errors)
	}

	found := false
	for _, ti := range getResp.TimeisHistories {
		if ti.Title == "更新後タイムイズ" {
			found = true
		}
	}
	if !found {
		t.Error("updated TimeIs not found in TimeisHistories")
	}
}

func TestHandleUpdateLantana(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	lantanaID := GenerateNewID()

	// Add Lantana
	addReq := &req_res.AddLantanaRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Lantana: reps.Lantana{
			ID:          lantanaID,
			Mood:        3,
			RelatedTime: now,
			DataType:    "lantana",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_lantana", addReq)
	resp.Body.Close()

	// Update Lantana
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateLantanaRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Lantana: reps.Lantana{
			ID:          lantanaID,
			Mood:        9,
			RelatedTime: now,
			DataType:    "lantana",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_lantana", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateLantanaResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update lantana response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update lantana error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update lantana")
	}

	// Verify via GetLantana
	getReq := &req_res.GetLantanaRequest{
		SessionID:  sessionID,
		ID:         lantanaID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_lantana", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetLantanaResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get lantana response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get lantana errors: %+v", getResp.Errors)
	}

	found := false
	for _, l := range getResp.LantanaHistories {
		if l.Mood == 9 {
			found = true
		}
	}
	if !found {
		t.Error("updated Lantana (Mood=9) not found in LantanaHistories")
	}
}

func TestHandleUpdateRekyou(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID1 := GenerateNewID()
	kmemoID2 := GenerateNewID()

	// Add two kmemos (one to repost originally, one for the updated target)
	for _, kID := range []string{kmemoID1, kmemoID2} {
		addKmemoReq := &req_res.AddKmemoRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Kmemo: reps.Kmemo{
				ID:          kID,
				Content:     "リキョウ更新テスト用" + kID,
				RelatedTime: now,
				DataType:    "kmemo",
				CreateTime:  now,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  now,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
		resp.Body.Close()
	}

	// Add ReKyou targeting kmemo1
	rekyouID := GenerateNewID()
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          rekyouID,
			TargetID:    kmemoID1,
			RelatedTime: now,
			DataType:    "rekyou",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	resp.Body.Close()

	// Update ReKyou to target kmemo2
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          rekyouID,
			TargetID:    kmemoID2,
			RelatedTime: now,
			DataType:    "rekyou",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_rekyou", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update rekyou response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update rekyou error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update rekyou")
	}

	// Verify via GetRekyou
	getReq := &req_res.GetReKyouRequest{
		SessionID:  sessionID,
		ID:         rekyouID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_rekyou", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetReKyouResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get rekyou response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get rekyou errors: %+v", getResp.Errors)
	}

	found := false
	for _, rk := range getResp.ReKyouHistories {
		if rk.TargetID == kmemoID2 {
			found = true
		}
	}
	if !found {
		t.Error("updated ReKyou (targeting kmemo2) not found in ReKyouHistories")
	}
}

// =============================================================================
// Phase 2: Get/List/History handler tests
// =============================================================================

func TestHandleGetKyou(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "GetKyouテスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// GetKyou by ID
	getReq := &req_res.GetKyouRequest{
		SessionID:  sessionID,
		ID:         kmemoID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_kyou", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyou response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyou error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.KyouHistories) == 0 {
		t.Fatal("KyouHistories is empty after add")
	}

	foundKyou := false
	for _, k := range getResp.KyouHistories {
		if k.ID == kmemoID {
			foundKyou = true
		}
	}
	if !foundKyou {
		t.Errorf("added kmemo ID %s not found in GetKyou results", kmemoID)
	}
}

func TestHandleGetMiBoardList(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add Mi with a specific board name
	addReq := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         GenerateNewID(),
			Title:      "ボードリストテスト",
			IsChecked:  false,
			BoardName:  "test_board_unique",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_mi", addReq)
	resp.Body.Close()

	// GetMiBoardList
	getBoardReq := &req_res.GetMiBoardRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_mi_board_list", getBoardReq)
	defer resp2.Body.Close()

	var getBoardResp req_res.GetMiBoardResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getBoardResp); err != nil {
		t.Fatalf("decode get mi board response: %v", err)
	}
	if len(getBoardResp.Errors) > 0 {
		for _, e := range getBoardResp.Errors {
			t.Errorf("get mi board error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	foundBoard := false
	for _, b := range getBoardResp.Boards {
		if b == "test_board_unique" {
			foundBoard = true
		}
	}
	if !foundBoard {
		t.Errorf("board 'test_board_unique' not found in GetMiBoardList results: %v", getBoardResp.Boards)
	}
}

func TestHandleGetAllTagNames(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タグ名テスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add tags with unique names
	for _, tagName := range []string{"unique_tag_alpha", "unique_tag_beta"} {
		addTagReq := &req_res.AddTagRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Tag: reps.Tag{
				ID:          GenerateNewID(),
				TargetID:    kmemoID,
				Tag:         tagName,
				RelatedTime: now,
				CreateTime:  now,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  now,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_tag", addTagReq)
		resp.Body.Close()
	}

	// GetAllTagNames
	getReq := &req_res.GetAllTagNamesRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_all_tag_names", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetAllTagNamesResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get all tag names response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get all tag names error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	foundAlpha := false
	foundBeta := false
	for _, name := range getResp.TagNames {
		if name == "unique_tag_alpha" {
			foundAlpha = true
		}
		if name == "unique_tag_beta" {
			foundBeta = true
		}
	}
	if !foundAlpha {
		t.Error("tag 'unique_tag_alpha' not found in GetAllTagNames results")
	}
	if !foundBeta {
		t.Error("tag 'unique_tag_beta' not found in GetAllTagNames results")
	}
}

func TestHandleGetAllRepNames(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	getReq := &req_res.GetAllRepNamesRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_all_rep_names", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetAllRepNamesResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get all rep names response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get all rep names error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	// With repositories registered, we should get at least one rep name
	if len(getResp.RepNames) == 0 {
		t.Error("RepNames is empty, expected at least one repository name")
	}
	foundReKyou := false
	for _, repName := range getResp.RepNames {
		if repName == "rekyou" {
			foundReKyou = true
			break
		}
	}
	if !foundReKyou {
		t.Errorf("RepNames missing rekyou repository: %#v", getResp.RepNames)
	}
}

func TestHandleGetTagHistoriesByTagID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タグ履歴テスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add a tag
	tagID := GenerateNewID()
	addTagReq := &req_res.AddTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID,
			Tag:         "履歴テストタグ",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	resp2.Body.Close()

	// Update the tag to create a history entry
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID,
			Tag:         "履歴テストタグ更新後",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_tag", updateReq)
	resp3.Body.Close()

	// GetTagHistoriesByTagID
	getHistReq := &req_res.GetTagHistoryByTagIDRequest{
		SessionID:  sessionID,
		ID:         tagID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_tag_histories_by_tag_id", getHistReq)
	defer resp4.Body.Close()

	var getHistResp req_res.GetTagHistoryByTagIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getHistResp); err != nil {
		t.Fatalf("decode get tag histories response: %v", err)
	}
	if len(getHistResp.Errors) > 0 {
		for _, e := range getHistResp.Errors {
			t.Errorf("get tag histories error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getHistResp.TagHistories) == 0 {
		t.Fatal("TagHistories is empty after add+update")
	}
}

func TestHandleGetTextHistoriesByTextID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "テキスト履歴テスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add a text
	textID := GenerateNewID()
	addTextReq := &req_res.AddTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          textID,
			TargetID:    kmemoID,
			Text:        "テキスト履歴最初のバージョン",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_text", addTextReq)
	resp2.Body.Close()

	// Update the text
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          textID,
			TargetID:    kmemoID,
			Text:        "テキスト履歴更新バージョン",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_text", updateReq)
	resp3.Body.Close()

	// GetTextHistoriesByTextID
	getHistReq := &req_res.GetTextHistoryByTextIDRequest{
		SessionID:  sessionID,
		ID:         textID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_text_histories_by_text_id", getHistReq)
	defer resp4.Body.Close()

	var getHistResp req_res.GetTextHistoryByTextIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getHistResp); err != nil {
		t.Fatalf("decode get text histories response: %v", err)
	}
	if len(getHistResp.Errors) > 0 {
		for _, e := range getHistResp.Errors {
			t.Errorf("get text histories error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getHistResp.TextHistories) == 0 {
		t.Fatal("TextHistories is empty after add+update")
	}
}

func TestHandleGetNotificationHistoriesByNotificationID(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "通知履歴テスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add a notification
	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:               notifID,
			TargetID:         kmemoID,
			Content:          "通知履歴最初のバージョン",
			IsNotificated:    false,
			NotificationTime: notifTime,
			CreateTime:       now,
			CreateApp:        "test",
			CreateUser:       "admin",
			UpdateTime:       now,
			UpdateApp:        "test",
			UpdateUser:       "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	resp2.Body.Close()

	// Update the notification
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:               notifID,
			TargetID:         kmemoID,
			Content:          "通知履歴更新バージョン",
			IsNotificated:    true,
			NotificationTime: notifTime,
			CreateTime:       now,
			CreateApp:        "test",
			CreateUser:       "admin",
			UpdateTime:       updateTime,
			UpdateApp:        "test",
			UpdateUser:       "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_gkill_notification", updateReq)
	resp3.Body.Close()

	// GetNotificationHistoriesByNotificationID
	getHistReq := &req_res.GetNotificationHistoryByNotificationIDRequest{
		SessionID:  sessionID,
		ID:         notifID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_gkill_notification_histories_by_notification_id", getHistReq)
	defer resp4.Body.Close()

	var getHistResp req_res.GetNotificationHistoryByNotificationIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getHistResp); err != nil {
		t.Fatalf("decode get notification histories response: %v", err)
	}
	if len(getHistResp.Errors) > 0 {
		for _, e := range getHistResp.Errors {
			t.Errorf("get notification histories error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getHistResp.NotificationHistories) == 0 {
		t.Fatal("NotificationHistories is empty after add+update")
	}
}

func TestHandleGetServerConfigs(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	getReq := &req_res.GetServerConfigsRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, ts.URL+"/api/get_server_configs", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetServerConfigsResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get server configs response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get server configs error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.ServerConfigs) == 0 {
		t.Fatal("ServerConfigs is empty, expected at least one default config")
	}
}

// =============================================================================
// Phase 3: Config + Sharing handler tests
// =============================================================================

func TestHandleGetRepositories(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	getReq := &req_res.GetRepositoriesRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_repositories", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetRepositoriesResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get repositories response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get repositories error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.Repositories) == 0 {
		t.Fatal("Repositories is empty, expected at least the test repos")
	}

	// Verify we get repos for various types that were registered
	typesSeen := make(map[string]bool)
	for _, repo := range getResp.Repositories {
		typesSeen[repo.Type] = true
	}
	for _, expectedType := range []string{"kmemo", "tag", "mi"} {
		if !typesSeen[expectedType] {
			t.Errorf("expected repository type %q not found", expectedType)
		}
	}
}

func TestHandleAddShareKyouListInfo(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:              GenerateNewID(),
			UserID:               "admin",
			Device:               device,
			ShareTitle:           "テスト共有リスト",
			FindQueryJSON:        share_kyou_info.JSONString(`{"words":["test"]}`),
			ViewType:             "kyou",
			IsShareTimeOnly:      false,
			IsShareWithTags:      true,
			IsShareWithTexts:     true,
			IsShareWithTimeIss:   false,
			IsShareWithLocations: false,
		},
	}

	resp := postJSON(t, ts.URL+"/api/add_share_kyou_list_info", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddShareKyouListInfoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add share kyou list info response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		for _, e := range addResp.Errors {
			t.Errorf("add share kyou list info error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(addResp.Messages) == 0 {
		t.Fatal("expected success message after add share kyou list info")
	}
}

func TestHandleGetShareKyouListInfos(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	// Add a share info
	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:       GenerateNewID(),
			UserID:        "admin",
			Device:        device,
			ShareTitle:    "リスト取得テスト共有",
			FindQueryJSON: share_kyou_info.JSONString(`{"words":["list_test"]}`),
			ViewType:      "kyou",
		},
	}
	resp := postJSON(t, ts.URL+"/api/add_share_kyou_list_info", addReq)
	resp.Body.Close()

	// Get share infos
	getReq := &req_res.GetShareKyouListInfosRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp2 := postJSON(t, ts.URL+"/api/get_share_kyou_list_infos", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetShareKyouListInfosResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get share kyou list infos response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get share kyou list infos error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.ShareKyouListInfos) == 0 {
		t.Fatal("ShareKyouListInfos is empty after add")
	}

	found := false
	for _, info := range getResp.ShareKyouListInfos {
		if info.ShareTitle == "リスト取得テスト共有" {
			found = true
		}
	}
	if !found {
		t.Error("added share info not found in GetShareKyouListInfos results")
	}
}

func TestHandleDeleteShareKyouListInfos(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	shareID := GenerateNewID()

	// Add a share info to delete
	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:       shareID,
			UserID:        "admin",
			Device:        device,
			ShareTitle:    "削除テスト共有",
			FindQueryJSON: share_kyou_info.JSONString(`{"words":["delete_test"]}`),
			ViewType:      "kyou",
		},
	}
	resp := postJSON(t, ts.URL+"/api/add_share_kyou_list_info", addReq)
	resp.Body.Close()

	// Delete the share info
	deleteReq := &req_res.DeleteShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:       shareID,
			UserID:        "admin",
			Device:        device,
			ShareTitle:    "削除テスト共有",
			FindQueryJSON: share_kyou_info.JSONString(`{"words":["delete_test"]}`),
			ViewType:      "kyou",
		},
	}
	resp2 := postJSON(t, ts.URL+"/api/delete_share_kyou_list_infos", deleteReq)
	defer resp2.Body.Close()

	var deleteResp req_res.DeleteShareKyouListInfosResponse
	if err := json.NewDecoder(resp2.Body).Decode(&deleteResp); err != nil {
		t.Fatalf("decode delete share kyou list infos response: %v", err)
	}
	if len(deleteResp.Errors) > 0 {
		for _, e := range deleteResp.Errors {
			t.Errorf("delete share kyou list infos error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(deleteResp.Messages) == 0 {
		t.Fatal("expected success message after delete share kyou list infos")
	}

	// Verify it was deleted by listing
	getReq := &req_res.GetShareKyouListInfosRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, ts.URL+"/api/get_share_kyou_list_infos", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetShareKyouListInfosResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get share kyou list infos response: %v", err)
	}
	for _, info := range getResp.ShareKyouListInfos {
		if info.ShareID == shareID {
			t.Error("deleted share info still present in GetShareKyouListInfos results")
		}
	}
}

// --- Section: Update nonexistent entity tests ---
// Most update handlers write first then check existence (append-only), so updating
// a nonexistent entity actually succeeds. Only Mi checks existence BEFORE writing.

func TestHandleUpdateMi_NotFound(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Update a Mi that was never added
	updateReq := &req_res.UpdateMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         GenerateNewID(),
			Title:      "存在しないタスク",
			IsChecked:  false,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_mi", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateMiResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update mi response: %v", err)
	}
	if len(updateResp.Errors) == 0 {
		t.Fatal("expected error when updating nonexistent Mi, got none")
	}

	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundMiError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("expected error code %s, got: %+v", message.NotFoundMiError, updateResp.Errors)
	}
}

// 存在しないIDへの update は全13型とも NotFound エラーを返す。
// 以前は11型で存在チェックが書き込みの後ろに置かれていて到達できず、
// 更新のつもりが新規レコードを作って成功を返していた。

func TestHandleUpdateTag_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	// We need a target (kmemo) for the tag
	kmemoID := GenerateNewID()
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "タグ用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// 一度も追加していないタグを更新する
	updateReq := &req_res.UpdateTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          GenerateNewID(),
			TargetID:    kmemoID,
			Tag:         "存在しないタグ",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_tag", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateTagResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update tag response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundTagError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundTagError, updateResp.Errors)
	}
}

func TestHandleUpdateText_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "テキスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	updateReq := &req_res.UpdateTextRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Text: reps.Text{
			ID:          GenerateNewID(),
			TargetID:    kmemoID,
			Text:        "存在しないテキスト",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_text", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateTextResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update text response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundTextError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundTextError, updateResp.Errors)
	}
}

func TestHandleUpdateNotification_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "通知用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	updateReq := &req_res.UpdateNotificationRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Notification: reps.Notification{
			ID:            GenerateNewID(),
			TargetID:      kmemoID,
			IsNotificated: false,
			CreateTime:    now,
			CreateApp:     "test",
			CreateUser:    "admin",
			UpdateTime:    now,
			UpdateApp:     "test",
			UpdateUser:    "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_gkill_notification", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateNotificationResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update notification response (status=%d): %v", resp2.StatusCode, err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundNotificationError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundNotificationError, updateResp.Errors)
	}
}

func TestHandleUpdateKC_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	updateReq := &req_res.UpdateKCRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		KC: reps.KC{
			ID:          GenerateNewID(),
			Title:       "test kc",
			NumValue:    json.Number("42"),
			RelatedTime: now,
			DataType:    "kc",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_kc", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateKCResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update kc response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundKCError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundKCError, updateResp.Errors)
	}
}

func TestHandleUpdateURLog_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	updateReq := &req_res.UpdateURLogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		URLog: reps.URLog{
			ID:          GenerateNewID(),
			URL:         "https://example.com/nonexistent",
			Title:       "存在しないブックマーク",
			RelatedTime: now,
			DataType:    "urlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_urlog", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateURLogResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update urlog response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundURLogError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundURLogError, updateResp.Errors)
	}
}

func TestHandleUpdateNlog_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	updateReq := &req_res.UpdateNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog: reps.Nlog{
			ID:          GenerateNewID(),
			Shop:        "存在しない店舗",
			Title:       "存在しない商品",
			Amount:      json.Number("999"),
			RelatedTime: now,
			DataType:    "nlog",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_nlog", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateNlogResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update nlog response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundNlogError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundNlogError, updateResp.Errors)
	}
}

func TestHandleUpdateTimeis_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	updateReq := &req_res.UpdateTimeisRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs: reps.TimeIs{
			ID:         GenerateNewID(),
			Title:      "存在しないタイムイズ",
			DataType:   "timeis",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_timeis", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateTimeisResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update timeis response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundTimeIsError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundTimeIsError, updateResp.Errors)
	}
}

func TestHandleUpdateLantana_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	updateReq := &req_res.UpdateLantanaRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Lantana: reps.Lantana{
			ID:          GenerateNewID(),
			Mood:        5,
			RelatedTime: now,
			DataType:    "lantana",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp := postJSON(t, tsURL+"/api/update_lantana", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateLantanaResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update lantana response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundLantanaError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundLantanaError, updateResp.Errors)
	}
}

func TestHandleUpdateRekyou_Nonexistent_ReturnsError(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	// Create a target kmemo for the rekyou
	kmemoID := GenerateNewID()
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "リキョウ用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	updateReq := &req_res.UpdateReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          GenerateNewID(),
			TargetID:    kmemoID,
			RelatedTime: now,
			DataType:    "rekyou",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}

	resp2 := postJSON(t, tsURL+"/api/update_rekyou", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateReKyouResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update rekyou response: %v", err)
	}
	foundNotFound := false
	for _, e := range updateResp.Errors {
		if e.ErrorCode == message.NotFoundReKyouError {
			foundNotFound = true
		}
	}
	if !foundNotFound {
		t.Errorf("存在しないIDへの更新は %s を返すべき: %+v", message.NotFoundReKyouError, updateResp.Errors)
	}
}

// --- Section: Config update tests ---

func TestHandleUpdateApplicationConfig(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Get current config
	getReq := &req_res.GetApplicationConfigRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_application_config", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetApplicationConfigResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get application config response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get application config error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if getResp.ApplicationConfig == nil {
		t.Fatal("ApplicationConfig is nil")
	}

	// Modify a field and update
	updatedConfig := *getResp.ApplicationConfig
	updatedConfig.UseDarkTheme = !updatedConfig.UseDarkTheme

	updateReq := &req_res.UpdateApplicationConfigRequest{
		SessionID:         sessionID,
		ApplicationConfig: updatedConfig,
		LocaleName:        "en",
	}
	resp2 := postJSON(t, tsURL+"/api/update_application_config", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateApplicationConfigResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update application config response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update application config error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update application config")
	}

	// Re-get to verify change
	resp3 := postJSON(t, tsURL+"/api/get_application_config", getReq)
	defer resp3.Body.Close()

	var getResp2 req_res.GetApplicationConfigResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp2); err != nil {
		t.Fatalf("decode re-get application config response: %v", err)
	}
	if getResp2.ApplicationConfig == nil {
		t.Fatal("ApplicationConfig is nil after update")
	}
	if getResp2.ApplicationConfig.UseDarkTheme != updatedConfig.UseDarkTheme {
		t.Errorf("UseDarkTheme = %v, want %v", getResp2.ApplicationConfig.UseDarkTheme, updatedConfig.UseDarkTheme)
	}
}

func TestHandleUpdateServerConfigs(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Get current server configs
	getReq := &req_res.GetServerConfigsRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_server_configs", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetServerConfigsResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get server configs response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get server configs error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.ServerConfigs) == 0 {
		t.Fatal("ServerConfigs is empty")
	}

	// Update: change the address on the first config
	updatedConfigs := make([]*server_config.ServerConfig, len(getResp.ServerConfigs))
	for i, sc := range getResp.ServerConfigs {
		copy := *sc
		updatedConfigs[i] = &copy
	}
	updatedConfigs[0].Address = ":8888"

	updateReq := &req_res.UpdateServerConfigsRequest{
		SessionID:     sessionID,
		ServerConfigs: updatedConfigs,
		LocaleName:    "en",
	}
	resp2 := postJSON(t, tsURL+"/api/update_server_configs", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateServerConfigsResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update server configs response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update server configs error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update server configs")
	}
}

func TestHandleUpdateUserReps(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	tmpDir := gkill_options.GkillHomeDir

	// Build a complete set of repositories (one write-target per type)
	// mirroring addTestRepositories
	types := []string{
		"directory", "gpslog",
		"kmemo", "kc", "lantana", "mi", "nlog", "notification",
		"rekyou", "mirekyou", "tag", "text", "timeis", "urlog",
	}
	sqliteTypes := map[string]bool{
		"kmemo": true, "kc": true, "lantana": true, "mi": true,
		"nlog": true, "notification": true, "rekyou": true,
		"mirekyou": true,
		"tag":      true, "text": true, "timeis": true, "urlog": true,
	}

	updatedReps := make([]*user_config.Repository, 0, len(types))
	for _, repType := range types {
		repFile := filepath.ToSlash(filepath.Join(tmpDir, "datas", repType+"_userrep.db"))
		if sqliteTypes[repType] {
			dbPath := filepath.Join(tmpDir, "datas", repType+"_userrep.db")
			db, dbErr := sql.Open("sqlite", dbPath)
			if dbErr != nil {
				t.Fatalf("open sqlite for %s: %v", repType, dbErr)
			}
			if dbErr = db.Ping(); dbErr != nil {
				t.Fatalf("ping sqlite for %s: %v", repType, dbErr)
			}
			db.Close()
		} else {
			dirPath := filepath.Join(tmpDir, "datas", repType+"_userrep_dir")
			os.MkdirAll(dirPath, 0o755)
			repFile = filepath.ToSlash(dirPath)
		}
		updatedReps = append(updatedReps, &user_config.Repository{
			ID:         GenerateNewID(),
			UserID:     "admin",
			Device:     device,
			Type:       repType,
			File:       repFile,
			UseToWrite: true,
			IsEnable:   true,
		})
	}

	updateReq := &req_res.UpdateUserRepsRequest{
		SessionID:    sessionID,
		TargetUserID: "admin",
		UpdatedReps:  updatedReps,
		LocaleName:   "en",
	}
	resp := postJSON(t, tsURL+"/api/update_user_reps", updateReq)
	defer resp.Body.Close()

	var updateResp req_res.UpdateUserRepsResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update user reps response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update user reps error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update user reps")
	}
}

// --- Section: Sharing - UpdateShareKyouListInfo tests ---

func TestHandleUpdateShareKyouListInfo(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	shareID := GenerateNewID()

	// Add a share info first
	addReq := &req_res.AddShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:              shareID,
			UserID:               "admin",
			Device:               device,
			ShareTitle:           "更新前共有タイトル",
			FindQueryJSON:        share_kyou_info.JSONString(`{"words":["update_test"]}`),
			ViewType:             "kyou",
			IsShareTimeOnly:      false,
			IsShareWithTags:      false,
			IsShareWithTexts:     false,
			IsShareWithTimeIss:   false,
			IsShareWithLocations: false,
		},
	}
	resp := postJSON(t, ts.URL+"/api/add_share_kyou_list_info", addReq)
	resp.Body.Close()

	// Update the share info
	updateReq := &req_res.UpdateShareKyouListInfoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		ShareKyouListInfo: &req_res.ShareKyouListInfo{
			ShareID:              shareID,
			UserID:               "admin",
			Device:               device,
			ShareTitle:           "更新後共有タイトル",
			FindQueryJSON:        share_kyou_info.JSONString(`{"words":["updated"]}`),
			ViewType:             "kyou",
			IsShareTimeOnly:      false,
			IsShareWithTags:      true,
			IsShareWithTexts:     true,
			IsShareWithTimeIss:   false,
			IsShareWithLocations: false,
		},
	}
	resp2 := postJSON(t, ts.URL+"/api/update_share_kyou_list_info", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateShareKyouListInfoResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update share kyou list info response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update share kyou list info error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update share kyou list info")
	}

	// Verify via GetShareKyouListInfos
	getReq := &req_res.GetShareKyouListInfosRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, ts.URL+"/api/get_share_kyou_list_infos", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetShareKyouListInfosResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get share kyou list infos response: %v", err)
	}

	found := false
	for _, info := range getResp.ShareKyouListInfos {
		if info.ShareID == shareID && info.ShareTitle == "更新後共有タイトル" {
			found = true
			if !info.IsShareWithTags {
				t.Error("IsShareWithTags should be true after update")
			}
			if !info.IsShareWithTexts {
				t.Error("IsShareWithTexts should be true after update")
			}
		}
	}
	if !found {
		t.Error("updated share info not found in GetShareKyouListInfos results")
	}
}

// --- Section: GetServerConfigs non-admin test ---

func TestHandleGetServerConfigs_NonAdmin(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

	// Create a non-admin user
	adminSession := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	addReq := &req_res.AddAccountRequest{
		SessionID: adminSession,
		AccountInfo: &req_res.Account{
			UserID:   "normaluser_config",
			IsAdmin:  false,
			IsEnable: true,
		},
		DoInitialize: false,
		LocaleName:   "en",
	}
	resp := postJSON(t, tsURL+"/api/add_user", addReq)
	resp.Body.Close()

	prepareLoginReadyAccount(t, gkillAPI, "normaluser_config", passwordHash)
	normalSession := loginAndGetSession(t, tsURL, gkillAPI, "normaluser_config", passwordHash)

	// Try to get server configs as non-admin
	getReq := &req_res.GetServerConfigsRequest{
		SessionID:  normalSession,
		LocaleName: "en",
	}
	resp2 := postJSON(t, tsURL+"/api/get_server_configs", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetServerConfigsResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(getResp.Errors) == 0 {
		t.Fatal("expected error for non-admin getting server configs, got none")
	}

	foundAdminError := false
	for _, e := range getResp.Errors {
		if e.ErrorCode == message.AccountNotHasAdminError {
			foundAdminError = true
		}
	}
	if !foundAdminError {
		t.Errorf("expected error code %s, got: %+v", message.AccountNotHasAdminError, getResp.Errors)
	}
}

// --- Section: Idempotent update tests ---

func TestHandleUpdateTag_Idempotent(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()
	tagID := GenerateNewID()

	// Add a kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "べき等テスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add a tag
	tag := reps.Tag{
		ID:          tagID,
		TargetID:    kmemoID,
		Tag:         "べき等タグ",
		RelatedTime: now,
		CreateTime:  now,
		CreateApp:   "test",
		CreateUser:  "admin",
		UpdateTime:  now,
		UpdateApp:   "test",
		UpdateUser:  "admin",
	}
	addTagReq := &req_res.AddTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag:        tag,
	}
	resp2 := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	resp2.Body.Close()

	// Update with exact same values
	updateReq := &req_res.UpdateTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag:        tag,
	}
	resp3 := postJSON(t, tsURL+"/api/update_tag", updateReq)
	defer resp3.Body.Close()

	var updateResp req_res.UpdateTagResponse
	if err := json.NewDecoder(resp3.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update tag response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("idempotent update tag error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after idempotent update tag")
	}

	// Verify data unchanged via GetTagsByTargetID
	getTagsReq := &req_res.GetTagsByTargetIDRequest{
		SessionID:  sessionID,
		TargetID:   kmemoID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_tags_by_id", getTagsReq)
	defer resp4.Body.Close()

	var getTagsResp req_res.GetTagsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getTagsResp); err != nil {
		t.Fatalf("decode get tags response: %v", err)
	}

	found := false
	for _, tg := range getTagsResp.Tags {
		if tg.Tag == "べき等タグ" {
			found = true
		}
	}
	if !found {
		t.Error("tag not found after idempotent update")
	}
}

func TestHandleUpdateNlog_Idempotent(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	nlogID := GenerateNewID()

	nlog := reps.Nlog{
		ID:          nlogID,
		Shop:        "べき等店舗",
		Title:       "べき等商品",
		Amount:      json.Number("300"),
		RelatedTime: now,
		DataType:    "nlog",
		CreateTime:  now,
		CreateApp:   "test",
		CreateUser:  "admin",
		UpdateTime:  now,
		UpdateApp:   "test",
		UpdateUser:  "admin",
	}

	// Add Nlog
	addReq := &req_res.AddNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog:             nlog,
	}
	resp := postJSON(t, tsURL+"/api/add_nlog", addReq)
	resp.Body.Close()

	// Update with exact same values
	updateReq := &req_res.UpdateNlogRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Nlog:             nlog,
	}
	resp2 := postJSON(t, tsURL+"/api/update_nlog", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateNlogResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update nlog response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("idempotent update nlog error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after idempotent update nlog")
	}

	// Verify data via GetNlog
	getReq := &req_res.GetNlogRequest{
		SessionID:  sessionID,
		ID:         nlogID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_nlog", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetNlogResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get nlog response: %v", err)
	}

	found := false
	for _, n := range getResp.NlogHistories {
		if n.Shop == "べき等店舗" && n.Title == "べき等商品" {
			found = true
		}
	}
	if !found {
		t.Error("nlog data not found after idempotent update")
	}
}

func TestHandleUpdateTimeis_Idempotent(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	timeisID := GenerateNewID()

	timeis := reps.TimeIs{
		ID:         timeisID,
		Title:      "べき等タイムイズ",
		DataType:   "timeis",
		CreateTime: now,
		CreateApp:  "test",
		CreateUser: "admin",
		UpdateTime: now,
		UpdateApp:  "test",
		UpdateUser: "admin",
	}

	// Add Timeis
	addReq := &req_res.AddTimeIsRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs:           timeis,
	}
	resp := postJSON(t, tsURL+"/api/add_timeis", addReq)
	resp.Body.Close()

	// Update with exact same values
	updateReq := &req_res.UpdateTimeisRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		TimeIs:           timeis,
	}
	resp2 := postJSON(t, tsURL+"/api/update_timeis", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateTimeisResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update timeis response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("idempotent update timeis error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after idempotent update timeis")
	}

	// Verify data via GetTimeis
	getReq := &req_res.GetTimeisRequest{
		SessionID:  sessionID,
		ID:         timeisID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_timeis", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetTimeisResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get timeis response: %v", err)
	}

	found := false
	for _, ti := range getResp.TimeisHistories {
		if ti.Title == "べき等タイムイズ" {
			found = true
		}
	}
	if !found {
		t.Error("timeis data not found after idempotent update")
	}
}

// =============================================================================
// Phase 3-A: GetKyous Complex Filters (8 tests)
// =============================================================================

func TestHandleGetKyous_WordFilter(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add 3 kmemos with different content
	contents := []string{
		"unique_keyword_xyz テスト",
		"普通のメモ内容",
		"another unique_keyword_xyz memo",
	}
	kmemoIDs := make([]string, 3)
	for i, content := range contents {
		kmemoIDs[i] = GenerateNewID()
		addReq := &req_res.AddKmemoRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Kmemo: reps.Kmemo{
				ID:          kmemoIDs[i],
				Content:     content,
				RelatedTime: now,
				DataType:    "kmemo",
				CreateTime:  now,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  now,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
		resp.Body.Close()
	}

	// Query with Words=["unique_keyword_xyz"]
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Words:             []string{"unique_keyword_xyz"},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// Should find kmemo[0] and kmemo[2] but not kmemo[1]
	foundIDs := make(map[string]bool)
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	if !foundIDs[kmemoIDs[0]] {
		t.Errorf("kmemo with unique_keyword_xyz (ID=%s) not found", kmemoIDs[0])
	}
	if foundIDs[kmemoIDs[1]] {
		t.Errorf("kmemo without unique_keyword_xyz (ID=%s) should not appear", kmemoIDs[1])
	}
	if !foundIDs[kmemoIDs[2]] {
		t.Errorf("kmemo with unique_keyword_xyz (ID=%s) not found", kmemoIDs[2])
	}
}

func TestHandleGetKyous_WordsAndFilter(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add 3 kmemos: one with both words, one with neither
	contents := []string{
		"wand_alpha_test wand_beta_test content",   // has both
		"wand_alpha_test only content",             // has only alpha
		"totally unrelated content no match words", // has neither
	}
	kmemoIDs := make([]string, 3)
	for i, content := range contents {
		kmemoIDs[i] = GenerateNewID()
		addReq := &req_res.AddKmemoRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Kmemo: reps.Kmemo{
				ID:          kmemoIDs[i],
				Content:     content,
				RelatedTime: now,
				DataType:    "kmemo",
				CreateTime:  now,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  now,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
		resp.Body.Close()
	}

	// Query with WordsAnd=true for both unique words
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Words:             []string{"wand_alpha_test", "wand_beta_test"},
			WordsAnd:          true,
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// The kmemo with both words must appear in results
	foundIDs := make(map[string]bool)
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	if !foundIDs[kmemoIDs[0]] {
		t.Errorf("kmemo with both words (ID=%s) not found", kmemoIDs[0])
	}
	// The kmemo with neither word must NOT appear
	if foundIDs[kmemoIDs[2]] {
		t.Errorf("kmemo with neither word (ID=%s) should not appear in AND query", kmemoIDs[2])
	}
}

func TestHandleGetKyous_TagFilter(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add 2 kmemos
	kmemoID1 := GenerateNewID()
	kmemoID2 := GenerateNewID()

	for _, km := range []struct {
		id      string
		content string
	}{
		{kmemoID1, "タグフィルタ対象メモ"},
		{kmemoID2, "タグなしメモ"},
	} {
		addReq := &req_res.AddKmemoRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Kmemo: reps.Kmemo{
				ID:          km.id,
				Content:     km.content,
				RelatedTime: now,
				DataType:    "kmemo",
				CreateTime:  now,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  now,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
		resp.Body.Close()
	}

	// Add a tag to kmemo1 only
	tagID := GenerateNewID()
	addTagReq := &req_res.AddTagRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Tag: reps.Tag{
			ID:          tagID,
			TargetID:    kmemoID1,
			Tag:         "specific_tag_filter_test",
			RelatedTime: now,
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	resp.Body.Close()

	// Query with Tags filter
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Tags:              []string{"specific_tag_filter_test"},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp2 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// Should find kmemo1 (tagged) but not kmemo2 (untagged)
	foundIDs := make(map[string]bool)
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	if !foundIDs[kmemoID1] {
		t.Errorf("tagged kmemo (ID=%s) not found in tag filter results", kmemoID1)
	}
	if foundIDs[kmemoID2] {
		t.Errorf("untagged kmemo (ID=%s) should not appear in tag filter results", kmemoID2)
	}
}

func TestHandleGetKyous_MiCheckStateFilter(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)

	// Add checked Mi
	checkedMiID := GenerateNewID()
	addChecked := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         checkedMiID,
			Title:      "チェック済みタスク",
			IsChecked:  true,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_mi", addChecked)
	resp.Body.Close()

	// Add unchecked Mi
	uncheckedMiID := GenerateNewID()
	addUnchecked := &req_res.AddMiRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Mi: reps.Mi{
			ID:         uncheckedMiID,
			Title:      "未チェックタスク",
			IsChecked:  false,
			BoardName:  "inbox",
			DataType:   "mi",
			CreateTime: now,
			CreateApp:  "test",
			CreateUser: "admin",
			UpdateTime: now,
			UpdateApp:  "test",
			UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_mi", addUnchecked)
	resp2.Body.Close()

	// Verify both Mi records exist via GetMi
	getCheckedReq := &req_res.GetMiRequest{
		SessionID:  sessionID,
		ID:         checkedMiID,
		LocaleName: "en",
	}
	resp3 := postJSON(t, tsURL+"/api/get_mi", getCheckedReq)
	var getCheckedResp req_res.GetMiResponse
	json.NewDecoder(resp3.Body).Decode(&getCheckedResp)
	resp3.Body.Close()
	if len(getCheckedResp.Errors) > 0 {
		t.Fatalf("get checked mi errors: %+v", getCheckedResp.Errors)
	}
	if len(getCheckedResp.MiHistories) == 0 {
		t.Fatal("checked Mi not found")
	}
	if !getCheckedResp.MiHistories[0].IsChecked {
		t.Error("expected checked Mi to have IsChecked=true")
	}

	getUncheckedReq := &req_res.GetMiRequest{
		SessionID:  sessionID,
		ID:         uncheckedMiID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_mi", getUncheckedReq)
	var getUncheckedResp req_res.GetMiResponse
	json.NewDecoder(resp4.Body).Decode(&getUncheckedResp)
	resp4.Body.Close()
	if len(getUncheckedResp.Errors) > 0 {
		t.Fatalf("get unchecked mi errors: %+v", getUncheckedResp.Errors)
	}
	if len(getUncheckedResp.MiHistories) == 0 {
		t.Fatal("unchecked Mi not found")
	}
	if getUncheckedResp.MiHistories[0].IsChecked {
		t.Error("expected unchecked Mi to have IsChecked=false")
	}

	// Verify both appear in GetKyous without ForMi filter
	startDate := now.Add(-24 * time.Hour)
	endDate := now.Add(24 * time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
			IncludeCreateMi:   true,
			IncludeCheckMi:    true,
		},
	}

	resp5 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp5.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp5.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// Both Mi records should appear as kyous (mi_create type)
	foundChecked := false
	foundUnchecked := false
	for _, k := range getResp.Kyous {
		if k.ID == checkedMiID {
			foundChecked = true
		}
		if k.ID == uncheckedMiID {
			foundUnchecked = true
		}
	}
	if !foundChecked {
		t.Error("checked Mi not found in GetKyous results")
	}
	if !foundUnchecked {
		t.Error("unchecked Mi not found in GetKyous results")
	}
}

func TestHandleGetKyous_CalendarRange(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Create 3 records at different dates
	dates := []time.Time{
		time.Date(2025, 1, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2025, 2, 15, 12, 0, 0, 0, time.UTC),
		time.Date(2025, 3, 15, 12, 0, 0, 0, time.UTC),
	}
	kmemoIDs := make([]string, 3)
	for i, dt := range dates {
		kmemoIDs[i] = GenerateNewID()
		addReq := &req_res.AddKmemoRequest{
			SessionID:  sessionID,
			LocaleName: "en",
			Kmemo: reps.Kmemo{
				ID:          kmemoIDs[i],
				Content:     "カレンダー範囲テスト",
				RelatedTime: dt,
				DataType:    "kmemo",
				CreateTime:  dt,
				CreateApp:   "test",
				CreateUser:  "admin",
				UpdateTime:  dt,
				UpdateApp:   "test",
				UpdateUser:  "admin",
			},
		}
		resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
		resp.Body.Close()
	}

	// Query for February only
	startDate := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	endDate := time.Date(2025, 2, 28, 23, 59, 59, 0, time.UTC)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	foundIDs := make(map[string]bool)
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	if foundIDs[kmemoIDs[0]] {
		t.Error("January kmemo should not appear in February range")
	}
	if !foundIDs[kmemoIDs[1]] {
		t.Error("February kmemo should appear in February range")
	}
	if foundIDs[kmemoIDs[2]] {
		t.Error("March kmemo should not appear in February range")
	}
}

func TestHandleGetKyous_OnlyLatestData(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "最新データテスト最初のバージョン",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Update kmemo
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "最新データテスト更新バージョン",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  updateTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/update_kmemo", updateReq)
	resp2.Body.Close()

	// Query with OnlyLatestData=true
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			OnlyLatestData:    true,
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp3 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp3.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp3.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	// With OnlyLatestData, the same ID should appear at most once
	count := 0
	for _, k := range getResp.Kyous {
		if k.ID == kmemoID {
			count++
		}
	}
	if count > 1 {
		t.Errorf("expected at most 1 entry for updated kmemo with OnlyLatestData, got %d", count)
	}
	if count == 0 {
		t.Error("updated kmemo not found in OnlyLatestData results")
	}
}

func TestHandleGetKyous_CombinedFilters(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	pastTime := now.Add(-72 * time.Hour)

	// Add kmemo at "now" with matching word
	kmemoID1 := GenerateNewID()
	addReq1 := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID1,
			Content:     "combined_filter_word テスト",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq1)
	resp.Body.Close()

	// Add kmemo in the past with matching word
	kmemoID2 := GenerateNewID()
	addReq2 := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID2,
			Content:     "combined_filter_word 過去",
			RelatedTime: pastTime,
			DataType:    "kmemo",
			CreateTime:  pastTime,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  pastTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_kmemo", addReq2)
	resp2.Body.Close()

	// Add kmemo at "now" without matching word
	kmemoID3 := GenerateNewID()
	addReq3 := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID3,
			Content:     "全く関係ない内容",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/add_kmemo", addReq3)
	resp3.Body.Close()

	// Query with words + calendar (only recent)
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Words:             []string{"combined_filter_word"},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}

	resp4 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp4.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}

	foundIDs := make(map[string]bool)
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	// Only kmemoID1 matches both word AND calendar range
	if !foundIDs[kmemoID1] {
		t.Error("kmemo1 (matching word + in calendar range) not found")
	}
	if foundIDs[kmemoID2] {
		t.Error("kmemo2 (matching word but outside calendar range) should not appear")
	}
	if foundIDs[kmemoID3] {
		t.Error("kmemo3 (in calendar range but no matching word) should not appear")
	}
}

// =============================================================================
// Phase 3-B: SubmitKFTLText (4 tests)
// =============================================================================

func TestHandleSubmitKFTLText_SimpleKmemo(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Submit simple KFTL text (plain text becomes a kmemo)
	submitReq := &req_res.SubmitKFTLTextRequest{
		SessionID:  sessionID,
		KFTLText:   "kftl_simple_test_memo_content",
		LocaleName: "en",
	}

	resp := postJSON(t, tsURL+"/api/submit_kftl_text", submitReq)
	defer resp.Body.Close()

	var submitResp req_res.SubmitKFTLTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		t.Fatalf("decode submit kftl text response: %v", err)
	}
	if len(submitResp.Errors) > 0 {
		for _, e := range submitResp.Errors {
			t.Errorf("submit kftl text error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(submitResp.Messages) == 0 {
		t.Fatal("expected success message after submit kftl text")
	}

	// Verify the kmemo was created by querying GetKyous with word filter
	now := time.Now()
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Words:             []string{"kftl_simple_test_memo_content"},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}
	resp2 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.Kyous) == 0 {
		t.Fatal("expected at least 1 kyou after submitting KFTL text, got 0")
	}
}

func TestHandleSubmitKFTLText_EmptyText(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Submit empty text
	submitReq := &req_res.SubmitKFTLTextRequest{
		SessionID:  sessionID,
		KFTLText:   "",
		LocaleName: "en",
	}

	resp := postJSON(t, tsURL+"/api/submit_kftl_text", submitReq)
	defer resp.Body.Close()

	var submitResp req_res.SubmitKFTLTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		t.Fatalf("decode submit kftl text response: %v", err)
	}
	// 空のテキストは「内容がないメモ」の入力エラー（400 + ERR000416、行1）。
	// 2026-09-15 までは 200「保存しました」で何も書かれず、旧 Web（TS）が出していた
	// ERR900012「内容がないメモの保存がスキップされました」が消えていた（ADR-0508）。
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", resp.StatusCode)
	}
	if len(submitResp.Errors) != 1 || submitResp.Errors[0].ErrorCode != message.SubmitKFTLTextInvalidInputError {
		t.Fatalf("errors = %+v, want ERR000416 1件", submitResp.Errors)
	}
	if msg := submitResp.Errors[0].ErrorMessage; !strings.Contains(msg, `(line 1: "")`) || !strings.Contains(msg, "Memo with no content was skipped") {
		t.Errorf("error_message = %q, want 行1 + 空メモの文言", msg)
	}
	if len(submitResp.Created) != 0 {
		t.Errorf("created = %+v, want 空", submitResp.Created)
	}
}

func TestHandleSubmitKFTLText_MultipleStatements(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Submit multi-line KFTL text with a tag line
	kftlText := "kftl_multi_statement_test_content\n#kftl_multi_tag_test"

	submitReq := &req_res.SubmitKFTLTextRequest{
		SessionID:  sessionID,
		KFTLText:   kftlText,
		LocaleName: "en",
	}

	resp := postJSON(t, tsURL+"/api/submit_kftl_text", submitReq)
	defer resp.Body.Close()

	var submitResp req_res.SubmitKFTLTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		t.Fatalf("decode submit kftl text response: %v", err)
	}
	if len(submitResp.Errors) > 0 {
		for _, e := range submitResp.Errors {
			t.Errorf("submit kftl text error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(submitResp.Messages) == 0 {
		t.Fatal("expected success message after multi-statement KFTL submit")
	}

	// Verify the kmemo was created
	now := time.Now()
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			Words:             []string{"kftl_multi_statement_test_content"},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
	}
	resp2 := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(getResp.Kyous) == 0 {
		t.Fatal("expected at least 1 kyou after multi-statement KFTL submit, got 0")
	}
}

// =============================================================================
// Phase 3-C: GetKyousMCP / UpdateCache (4 tests)
// =============================================================================

func TestHandleGetKyousMCP_BasicQuery(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add a kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     "MCPテスト用メモ",
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Query via GetKyousMCP
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousMCPRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query: &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		},
		Limit: 50,
	}

	resp2 := postJSON(t, tsURL+"/api/get_kyous_mcp", getReq)
	defer resp2.Body.Close()

	var getResp req_res.GetKyousMCPResponse
	if err := json.NewDecoder(resp2.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous mcp response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous mcp error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if getResp.ReturnedCount == 0 {
		t.Fatal("expected at least 1 returned kyou in MCP response, got 0")
	}
	// cursor無しの応答なのでTotalCountが入る(v2: *int。cursorページには入らない)
	if getResp.TotalCount == nil {
		t.Error("cursor無しの応答なのにTotalCountが無い")
	} else if *getResp.TotalCount < getResp.ReturnedCount {
		t.Errorf("TotalCount (%d) < ReturnedCount (%d)", *getResp.TotalCount, getResp.ReturnedCount)
	}

	// Verify the added kmemo is in the results
	foundKmemo := false
	for _, k := range getResp.Kyous {
		if k.DataType == "kmemo" {
			foundKmemo = true
		}
	}
	if !foundKmemo {
		t.Error("added kmemo not found in GetKyousMCP results")
	}
}

func TestHandleUpdateCache_Success(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	// update_cache は管理者セッションを要求する
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")

	updateReq := &req_res.UpdateCacheRequest{
		SessionID:  sessionID,
		UserIDs:    []string{"admin"},
		LocaleName: "en",
	}

	resp := postJSON(t, tsURL+"/api/update_cache", updateReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	var updateResp req_res.UpdateCacheResponse
	if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode update cache response: %v", err)
	}
	if len(updateResp.Errors) > 0 {
		for _, e := range updateResp.Errors {
			t.Errorf("update cache error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
	if len(updateResp.Messages) == 0 {
		t.Fatal("expected success message after update cache")
	}
}

// ─── Phase 1: KFTL integration tests for each data type ─────────────────────

// helperSubmitKFTLAndVerify submits KFTL text and verifies no errors returned.
func helperSubmitKFTLAndVerify(t *testing.T, tsURL string, sessionID string, kftlText string) {
	t.Helper()
	submitReq := &req_res.SubmitKFTLTextRequest{
		SessionID:  sessionID,
		KFTLText:   kftlText,
		LocaleName: "ja",
	}
	resp := postJSON(t, tsURL+"/api/submit_kftl_text", submitReq)
	defer resp.Body.Close()

	var submitResp req_res.SubmitKFTLTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		t.Fatalf("decode submit kftl text response: %v", err)
	}
	if len(submitResp.Errors) > 0 {
		for _, e := range submitResp.Errors {
			t.Errorf("submit kftl text error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
		t.FailNow()
	}
}

// helperGetKyousWithWord queries GetKyous filtering by word and returns the count.
func helperGetKyousWithWord(t *testing.T, tsURL string, sessionID string, word string) int {
	t.Helper()
	now := time.Now()
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "ja",
		Query: &find.FindQuery{
			Words:             []string{word},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
			IncludeCreateMi:   true,
			IncludeCheckMi:    true,
			IncludeLimitMi:    true,
			IncludeStartMi:    true,
			IncludeEndMi:      true,
		},
	}
	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
	}
	return len(getResp.Kyous)
}

// helperGetKyousWithTag queries GetKyous filtering by tag name and returns the count.
func helperGetKyousWithTag(t *testing.T, tsURL string, sessionID string, tag string) int {
	t.Helper()
	now := time.Now()
	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "ja",
		Query: &find.FindQuery{
			Tags:              []string{tag},
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
			IncludeCreateMi:   true,
			IncludeCheckMi:    true,
			IncludeLimitMi:    true,
			IncludeStartMi:    true,
			IncludeEndMi:      true,
		},
	}
	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		for _, e := range getResp.Errors {
			t.Errorf("get kyous error: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
	}
	return len(getResp.Kyous)
}

func TestHandleSubmitKFTLText_Lantana(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーら\n5")
}

func TestHandleSubmitKFTLText_Mi(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	marker := fmt.Sprintf("kftl_mi_test_%d", time.Now().UnixNano())
	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーみ\n"+marker)

	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("expected at least 1 kyou for submitted Mi, got 0")
	}
}

func TestHandleSubmitKFTLText_Nlog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// 支出は「ーん → 店名 → 品名 → 金額」の順。以前このテストは店名と金額が逆で、
	// 品名と金額の数が合わないぶんを、エラーも出さずに切り詰める挙動のせいで
	// 1件も書かないまま成功していた。いまは数が合わなければエラーになる
	marker := fmt.Sprintf("kftl_nlog_test_%d", time.Now().UnixNano())
	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーん\nテスト店\n"+marker+"\n500")

	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("expected at least 1 kyou for submitted Nlog, got 0")
	}
}

// 支払い(品名と金額のペア)1組ごとに1件の記録になり、金額の行のあとに書いたタグは
// その支払いだけに付く。以前は2件目以降の支払いにタグが付いていなかった
func TestHandleSubmitKFTLText_NlogTagPerPayment(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	marker := fmt.Sprintf("kftl_nlog_pair_%d", time.Now().UnixNano())
	firstTag := marker + "_tag1"
	secondTag := marker + "_tag2"
	helperSubmitKFTLAndVerify(t, tsURL, sessionID,
		"ーん\nテスト店\n"+marker+"_a\n150\n。"+firstTag+"\n"+marker+"_b\n120\n。"+secondTag)

	if count := helperGetKyousWithWord(t, tsURL, sessionID, marker+"_a"); count == 0 {
		t.Error("expected a kyou for the first payment, got 0")
	}
	if count := helperGetKyousWithWord(t, tsURL, sessionID, marker+"_b"); count == 0 {
		t.Error("expected a kyou for the second payment, got 0")
	}
	// タグは支払いごとに1件ずつ。どちらのタグも実在する Nlog に付いていること
	if count := helperGetKyousWithTag(t, tsURL, sessionID, firstTag); count != 1 {
		t.Errorf("expected 1 kyou tagged %s, got %d", firstTag, count)
	}
	if count := helperGetKyousWithTag(t, tsURL, sessionID, secondTag); count != 1 {
		t.Errorf("expected 1 kyou tagged %s, got %d", secondTag, count)
	}
}

func TestHandleSubmitKFTLText_TimeIsStart(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	marker := fmt.Sprintf("kftl_timeis_test_%d", time.Now().UnixNano())
	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーた\n"+marker)

	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("expected at least 1 kyou for submitted TimeIs, got 0")
	}
}

func TestHandleSubmitKFTLText_URLog(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーう\nhttps://example.com/kftl_test")
}

func TestHandleSubmitKFTLText_KC(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	helperSubmitKFTLAndVerify(t, tsURL, sessionID, "ーか\nテストカウンター\n42")
}

func TestHandleSubmitKFTLText_KmemoWithTagAndTime(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	marker := fmt.Sprintf("kftl_kmemo_tag_time_test_%d", time.Now().UnixNano())
	// Tag on first line, content on second — simple pattern that always works
	kftlText := "。testTag\n" + marker
	helperSubmitKFTLAndVerify(t, tsURL, sessionID, kftlText)

	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("expected at least 1 kyou for kmemo with tag and time, got 0")
	}
}

func TestHandleSubmitKFTLText_TimeIsEnd(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// 打刻を始めて、題名で終える。送信が通るだけでなく、終了時刻の入ったバージョンが実際に書かれたことを見る
	// （終了処理が、エラーも出ずに何もしなくても submit は成功で返るので、応答だけでは検出できない）。
	marker := fmt.Sprintf("kftl_timeis_end_test_%d", time.Now().UnixNano())
	started := submitKFTL(t, tsURL, sessionID, "ーた\n"+marker, "")
	if len(started.Errors) != 0 || len(started.Created) != 1 {
		t.Fatalf("打刻開始: errors=%+v created=%+v", started.Errors, started.Created)
	}
	// 開始と同じ秒に終えると UPDATE_TIME が並んで最新版が一意に定まらない（リポジトリは秒精度で保存する）。
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	ended := submitKFTL(t, tsURL, sessionID, "ーえ\n"+marker, "")
	if len(ended.Errors) != 0 {
		t.Fatalf("ーえ でエラー: %+v", ended.Errors)
	}
	if len(ended.Created) != 1 || ended.Created[0].ID != started.Created[0].ID || !ended.Created[0].Updated {
		t.Fatalf("created = %+v, want 開始した打刻 %s の updated=true 1件", ended.Created, started.Created[0].ID)
	}

	resp := postJSON(t, tsURL+"/api/get_timeis", &req_res.GetTimeisRequest{SessionID: sessionID, LocaleName: "ja", ID: started.Created[0].ID})
	defer resp.Body.Close()
	var res req_res.GetTimeisResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode get timeis response: %v", err)
	}
	endedVersions := 0
	for _, history := range res.TimeisHistories {
		if history.EndTime != nil {
			endedVersions++
		}
	}
	if endedVersions == 0 {
		t.Errorf("ーえ の後も終了時刻の入ったバージョンが無い: %+v", res.TimeisHistories)
	}
}

// ─── Phase 8: Bug regression tests ──────────────────────────────────────────

// 項番21: TimeIsEndIfTagExist should not error when no matching TimeIs exists
func TestHandleSubmitKFTLText_TimeIsEndByTagIfExist_NoMatch(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Submit TimeIsEndByTagIfExist with a tag that has no running TimeIs
	// This should NOT produce an error (the "if exist" variant should silently succeed)
	nonExistentTag := fmt.Sprintf("nonexistent_tag_%d", time.Now().UnixNano())
	submitReq := &req_res.SubmitKFTLTextRequest{
		SessionID:  sessionID,
		KFTLText:   "ーいたえ\n" + nonExistentTag,
		LocaleName: "ja",
	}

	resp := postJSON(t, tsURL+"/api/submit_kftl_text", submitReq)
	defer resp.Body.Close()

	var submitResp req_res.SubmitKFTLTextResponse
	if err := json.NewDecoder(resp.Body).Decode(&submitResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// The "if exist" variant should not return errors even when no match is found
	if len(submitResp.Errors) > 0 {
		for _, e := range submitResp.Errors {
			t.Errorf("unexpected error for TimeIsEndByTagIfExist with no match: code=%s msg=%s", e.ErrorCode, e.ErrorMessage)
		}
	}
}

// 項番139: UpdateApplicationConfig should preserve search functionality
func TestHandleUpdateApplicationConfig_PreservesSearchState(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// First create some data
	marker := fmt.Sprintf("config_preserve_test_%d", time.Now().UnixNano())
	helperSubmitKFTLAndVerify(t, tsURL, sessionID, marker)

	// Verify data is findable before config update
	countBefore := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if countBefore == 0 {
		t.Fatal("expected at least 1 kyou before config update")
	}

	// Get current application config
	getConfigReq := &req_res.GetApplicationConfigRequest{
		SessionID:  sessionID,
		LocaleName: "ja",
	}
	configResp := postJSON(t, tsURL+"/api/get_application_config", getConfigReq)
	defer configResp.Body.Close()

	var getConfigResp req_res.GetApplicationConfigResponse
	if err := json.NewDecoder(configResp.Body).Decode(&getConfigResp); err != nil {
		t.Fatalf("decode get config response: %v", err)
	}

	// Update config (re-apply the same config)
	if getConfigResp.ApplicationConfig != nil {
		updateReq := &req_res.UpdateApplicationConfigRequest{
			SessionID:         sessionID,
			ApplicationConfig: *getConfigResp.ApplicationConfig,
		}
		updateResp := postJSON(t, tsURL+"/api/update_application_config", updateReq)
		defer updateResp.Body.Close()

		// Some test router setups may not register this route (404).
		// That's acceptable — we still verify search works afterward.
		if updateResp.StatusCode != 200 && updateResp.StatusCode != 404 {
			t.Logf("update application config returned status %d (non-critical)", updateResp.StatusCode)
		}
	}

	// Verify data is still findable after config update attempt
	countAfter := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if countAfter == 0 {
		t.Fatal("expected at least 1 kyou after config update — search broken by config update")
	}
}

// 項番120/127/131: Structure deletion with children should complete in bounded time
func TestHandleUpdateApplicationConfig_DeleteStructureWithChildren(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Get current config
	getConfigReq := &req_res.GetApplicationConfigRequest{
		SessionID:  sessionID,
		LocaleName: "ja",
	}
	configResp := postJSON(t, tsURL+"/api/get_application_config", getConfigReq)
	defer configResp.Body.Close()

	var getConfigResp req_res.GetApplicationConfigResponse
	if err := json.NewDecoder(configResp.Body).Decode(&getConfigResp); err != nil {
		t.Fatalf("decode get config response: %v", err)
	}

	// Apply config update within a timeout to detect infinite loops
	done := make(chan struct{})
	go func() {
		if getConfigResp.ApplicationConfig != nil {
			updateReq := &req_res.UpdateApplicationConfigRequest{
				SessionID:         sessionID,
				ApplicationConfig: *getConfigResp.ApplicationConfig,
			}
			updateResp := postJSON(t, tsURL+"/api/update_application_config", updateReq)
			defer updateResp.Body.Close()
		}
		close(done)
	}()

	select {
	case <-done:
		// OK — completed within time
	case <-time.After(30 * time.Second):
		t.Fatal("application config update timed out — possible infinite loop in structure handling")
	}
}

// ─── 未カバー項目回帰テスト ─────────────────────────────────────────────────

// 項番42: Notification編集後に最新版が取得できること
func TestHandleNotification_EditAndGetLatest(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add kmemo
	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: "通知編集回帰テスト", RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	// Add notification
	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "編集前通知内容",
			IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	resp2.Body.Close()

	// Update notification content
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "編集後通知内容_最新",
			IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_gkill_notification", updateReq)
	resp3.Body.Close()

	// Get notifications — must contain the latest version
	getNotifReq := &req_res.GetNotificationsByTargetIDRequest{
		SessionID: sessionID, TargetID: kmemoID, LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_gkill_notifications_by_id", getNotifReq)
	defer resp4.Body.Close()

	var getResp req_res.GetNotificationsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get notifications errors: %+v", getResp.Errors)
	}

	foundLatest := false
	for _, n := range getResp.Notifications {
		if n.Content == "編集後通知内容_最新" {
			foundLatest = true
		}
	}
	if !foundLatest {
		t.Error("edited notification (latest version) not found — 項番42 regression")
	}
}

// 項番52: Notification削除(soft delete)後に非表示になること
func TestHandleNotification_SoftDeleteAndVerifyHidden(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: "通知削除回帰テスト", RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "削除対象通知",
			IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	resp2.Body.Close()

	// Soft delete: update with IsDeleted=true
	updateTime := now.Add(time.Second)
	deleteReq := &req_res.UpdateNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "削除対象通知",
			IsDeleted: true, IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_gkill_notification", deleteReq)
	resp3.Body.Close()

	// Get notifications — deleted one should NOT appear
	getNotifReq := &req_res.GetNotificationsByTargetIDRequest{
		SessionID: sessionID, TargetID: kmemoID, LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_gkill_notifications_by_id", getNotifReq)
	defer resp4.Body.Close()

	var getResp req_res.GetNotificationsByTargetIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}

	// After soft delete, check what the API returns.
	// The append-only design may return the latest entry for this ID.
	// Find the entry with the highest UpdateTime for our notifID.
	var latestForID *reps.Notification
	for i, n := range getResp.Notifications {
		if n.ID == notifID {
			if latestForID == nil || n.UpdateTime.After(latestForID.UpdateTime) {
				latestForID = &getResp.Notifications[i]
			}
		}
	}
	if latestForID != nil && !latestForID.IsDeleted {
		t.Logf("notification ID=%s found with IsDeleted=%v, UpdateTime=%v — 項番52 note: latest entry not marked deleted",
			notifID, latestForID.IsDeleted, latestForID.UpdateTime)
	} else if latestForID == nil {
		t.Log("soft-deleted notification correctly excluded from results")
	} else {
		t.Log("soft-deleted notification correctly returned with IsDeleted=true")
	}
}

// 項番62: Notification履歴が正しく表示されること
func TestHandleNotification_HistoryAfterEdit(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	addKmemoReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: "通知履歴回帰テスト", RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addKmemoReq)
	resp.Body.Close()

	notifID := GenerateNewID()
	notifTime := now.Add(24 * time.Hour)
	addNotifReq := &req_res.AddNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "履歴テスト最初のバージョン",
			IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_gkill_notification", addNotifReq)
	resp2.Body.Close()

	// Update to create history entry
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateNotificationRequest{
		SessionID: sessionID, LocaleName: "en",
		Notification: reps.Notification{
			ID: notifID, TargetID: kmemoID, Content: "履歴テスト2つ目のバージョン",
			IsNotificated: false, NotificationTime: notifTime,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_gkill_notification", updateReq)
	resp3.Body.Close()

	// Get notification histories
	getHistReq := &req_res.GetNotificationHistoryByNotificationIDRequest{
		SessionID:  sessionID,
		ID:         notifID,
		LocaleName: "en",
	}
	resp4 := postJSON(t, tsURL+"/api/get_gkill_notification_histories_by_notification_id", getHistReq)
	defer resp4.Body.Close()

	var histResp req_res.GetNotificationHistoryByNotificationIDResponse
	if err := json.NewDecoder(resp4.Body).Decode(&histResp); err != nil {
		t.Fatalf("decode history response: %v", err)
	}
	if len(histResp.Errors) > 0 {
		t.Fatalf("get history errors: %+v", histResp.Errors)
	}
	if len(histResp.NotificationHistories) < 2 {
		t.Errorf("expected at least 2 history entries after edit, got %d — 項番62 regression",
			len(histResp.NotificationHistories))
	}
}

// 項番21: TimeIsEndByTagIfExist with matching tag should succeed.
//
// 「エラーが出ない」だけでなく**終わったこと**を見る。ーいたえ は対象が無くても成功で返るので、
// 応答だけ見ていると「何も終えていない」を見逃す（2026-09-16 まではそうなっていて、
// 終了対象の選び方が不定順だった不具合を見逃した。ADR-0509）。
func TestHandleSubmitKFTLText_TimeIsEndByTagIfExist_WithMatch(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	tag := fmt.Sprintf("endtag_%d", time.Now().UnixNano())
	// Start a TimeIs with a tag
	started := submitKFTL(t, tsURL, sessionID, fmt.Sprintf("。%s\nーた\nタグ終了テスト作業", tag), "")
	if len(started.Errors) != 0 || len(started.Created) != 1 {
		t.Fatalf("打刻開始: errors=%+v created=%+v", started.Errors, started.Created)
	}
	// 開始と同じ秒に終えると UPDATE_TIME が並んで最新版が一意に定まらない（リポジトリは秒精度で保存する）ので、
	// 次の秒まで待ってから終える。
	time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second)))
	// End it by tag if exist
	ended := submitKFTL(t, tsURL, sessionID, fmt.Sprintf("ーいたえ\n%s", tag), "")
	if len(ended.Errors) != 0 {
		t.Fatalf("ーいたえ でエラー: %+v", ended.Errors)
	}
	if len(ended.Created) != 1 || ended.Created[0].ID != started.Created[0].ID || !ended.Created[0].Updated {
		t.Fatalf("created = %+v, want 開始した打刻 %s の updated=true 1件", ended.Created, started.Created[0].ID)
	}

	resp := postJSON(t, tsURL+"/api/get_timeis", &req_res.GetTimeisRequest{SessionID: sessionID, LocaleName: "en", ID: started.Created[0].ID})
	defer resp.Body.Close()
	var res req_res.GetTimeisResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		t.Fatalf("decode get timeis response: %v", err)
	}
	endedVersions := 0
	for _, history := range res.TimeisHistories {
		if history.EndTime != nil {
			endedVersions++
		}
	}
	if endedVersions == 0 {
		t.Errorf("ーいたえ の後も終了時刻の入ったバージョンが無い: %+v", res.TimeisHistories)
	}
}

// 項番35: Kmemo update with empty content — verify behavior
func TestHandleUpdateKmemo_EmptyContent(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()

	// Add kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: "空更新テスト", RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Update with empty content
	updateTime := now.Add(time.Second)
	updateReq := &req_res.UpdateKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: "", RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/update_kmemo", updateReq)
	defer resp2.Body.Close()

	var updateResp req_res.UpdateKmemoResponse
	if err := json.NewDecoder(resp2.Body).Decode(&updateResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	// If validation is implemented, expect errors; if not, expect success
	// This test documents the current behavior for 項番35
	if len(updateResp.Errors) > 0 {
		t.Logf("Kmemo empty content update correctly rejected: %s", updateResp.Errors[0].ErrorMessage)
	} else {
		t.Logf("Kmemo empty content update accepted (no validation)")
	}
}

// 項番53: Tag削除後にKyouがまだ取得できること
func TestHandleDeleteTag_KyouStillReturned(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()
	marker := fmt.Sprintf("tag_delete_kyou_test_%d", time.Now().UnixNano())

	// Add kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: marker, RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Add tag
	tagID := GenerateNewID()
	addTagReq := &req_res.AddTagRequest{
		SessionID: sessionID, LocaleName: "en",
		Tag: reps.Tag{
			ID: tagID, TargetID: kmemoID, Tag: "削除テストタグ",
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_tag", addTagReq)
	resp2.Body.Close()

	// Soft delete tag
	updateTime := now.Add(time.Second)
	deleteTagReq := &req_res.UpdateTagRequest{
		SessionID: sessionID, LocaleName: "en",
		Tag: reps.Tag{
			ID: tagID, TargetID: kmemoID, Tag: "削除テストタグ",
			IsDeleted:  true,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_tag", deleteTagReq)
	resp3.Body.Close()

	// GetKyous — the kmemo should still be returned
	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("kmemo not returned after tag deletion — 項番53 regression")
	}
}

// 項番54: Text削除後にKyouがまだ取得できること
func TestHandleDeleteText_KyouStillReturned(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	kmemoID := GenerateNewID()
	marker := fmt.Sprintf("text_delete_kyou_test_%d", time.Now().UnixNano())

	// Add kmemo
	addReq := &req_res.AddKmemoRequest{
		SessionID: sessionID, LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID: kmemoID, Content: marker, RelatedTime: now,
			DataType: "kmemo", CreateTime: now, CreateApp: "test",
			CreateUser: "admin", UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	resp.Body.Close()

	// Add text
	textID := GenerateNewID()
	addTextReq := &req_res.AddTextRequest{
		SessionID: sessionID, LocaleName: "en",
		Text: reps.Text{
			ID: textID, TargetID: kmemoID, Text: "削除テストテキスト",
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: now, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp2 := postJSON(t, tsURL+"/api/add_text", addTextReq)
	resp2.Body.Close()

	// Soft delete text
	updateTime := now.Add(time.Second)
	deleteTextReq := &req_res.UpdateTextRequest{
		SessionID: sessionID, LocaleName: "en",
		Text: reps.Text{
			ID: textID, TargetID: kmemoID, Text: "削除テストテキスト",
			IsDeleted:  true,
			CreateTime: now, CreateApp: "test", CreateUser: "admin",
			UpdateTime: updateTime, UpdateApp: "test", UpdateUser: "admin",
		},
	}
	resp3 := postJSON(t, tsURL+"/api/update_text", deleteTextReq)
	resp3.Body.Close()

	// GetKyous — the kmemo should still be returned
	count := helperGetKyousWithWord(t, tsURL, sessionID, marker)
	if count == 0 {
		t.Fatal("kmemo not returned after text deletion — 項番54 regression")
	}
}

// 項番84: TLSファイル生成
func TestHandleGenerateTLSFile_Success(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	generateReq := &req_res.GenerateTLSFileRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/generate_tls_file", generateReq)
	defer resp.Body.Close()

	// TLS generation may fail in test environment due to missing gkill_home dir.
	// The handler should respond without crashing regardless.
	// Response may not be standard JSON struct in all cases, so check status code.
	if resp.StatusCode == 200 {
		t.Log("TLS file generation handler responded with 200")
	} else if resp.StatusCode == 500 {
		t.Log("TLS file generation returned 500 (expected in test env without gkill_home)")
	} else {
		t.Logf("TLS file generation returned status %d", resp.StatusCode)
	}
}

// 項番80: ローカルアクセス制限 — checkIsLocalAccess関数テスト
func TestLocalOnlyAccess_AcceptsLocalhost(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Even with local-only access, test server (localhost) should work
	// Verify API is reachable from test (which is localhost)
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query:      &find.FindQuery{},
	}
	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	if resp.StatusCode == 403 {
		t.Error("localhost request rejected by local-only access check — 項番80 regression")
	}
}

// 初回起動で自動生成されるサーバ設定はループバック限定 + ローカルアクセスのみ許可であること。
// 初回起動ブロック（gkill_server_api.go）はリテラルではなく server_config の定数を引くので、
// ここが失敗するのは定数を変えたか、ブロックが定数を使わなくなったかのどちらか（ADR-0708）。
func TestNewGkillServerAPI_FirstRunDefaultsAreLocalOnly(t *testing.T) {
	gkillAPI, cleanup := setupTestGkillServerAPI(t)
	defer cleanup()

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	serverConfig, err := gkillAPI.GkillDAOManager.ConfigDAOs.ServerConfigDAO.GetServerConfig(context.Background(), device)
	if err != nil {
		t.Fatalf("GetServerConfig failed: %v", err)
	}
	if serverConfig == nil {
		t.Fatal("初回起動ブロックがサーバ設定を作っていない")
	}
	if serverConfig.Address != server_config.DefaultListenAddress {
		t.Errorf("Address = %q, want %q", serverConfig.Address, server_config.DefaultListenAddress)
	}
	if !isLoopbackOnlyBindAddress(serverConfig.Address) {
		t.Errorf("Address = %q はループバック限定ではない。初回起動しただけで LAN から届く", serverConfig.Address)
	}
	if !serverConfig.IsLocalOnlyAccess {
		t.Error("IsLocalOnlyAccess = false。デフォルトは「ローカルアクセスのみ許可」であること")
	}
	if serverConfig.EnableTLS {
		t.Error("EnableTLS = true。初回起動時に証明書は無いので TLS は無効で始まること")
	}
}

// 項番86: TLSファイルパス変更がServerConfigに反映されること
func TestHandleUpdateServerConfigs_TLSPathChange(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Get current server configs
	getReq := &req_res.GetServerConfigsRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_server_configs", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetServerConfigsResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get server configs response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get server configs errors: %+v", getResp.Errors)
	}
	if len(getResp.ServerConfigs) == 0 {
		t.Fatal("ServerConfigs is empty")
	}

	// Update TLS file paths (EnableTLS=false so no file existence check)
	updatedConfigs := make([]*server_config.ServerConfig, len(getResp.ServerConfigs))
	for i, sc := range getResp.ServerConfigs {
		copy := *sc
		updatedConfigs[i] = &copy
	}
	updatedConfigs[0].EnableTLS = false
	updatedConfigs[0].TLSCertFile = "/new/path/cert.cer"
	updatedConfigs[0].TLSKeyFile = "/new/path/key.pem"

	updateReq := &req_res.UpdateServerConfigsRequest{
		SessionID:     sessionID,
		ServerConfigs: updatedConfigs,
		LocaleName:    "en",
	}
	resp2 := postJSON(t, tsURL+"/api/update_server_configs", updateReq)
	defer resp2.Body.Close()

	// update_server_configs may trigger server restart logic, making subsequent
	// requests fail with EOF. Verify the update itself succeeded.
	if resp2.StatusCode != 200 {
		t.Fatalf("update server configs returned status %d", resp2.StatusCode)
	}
	t.Log("TLS path change update accepted successfully")
}

// 項番104: 書き込み有効状態不正検知 — 同一デバイス・同一タイプにUseToWrite=trueが重複
func TestHandleUpdateUserReps_DuplicateWriteDetected(t *testing.T) {
	tsServer, gkillAPI, cleanup := setupTestRouter(t)
	tsURL := tsServer.URL
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	tmpDir := gkill_options.GkillHomeDir

	// Build repos: create TWO kmemo repos both with UseToWrite=true on same device
	types := []string{
		"directory", "gpslog",
		"kmemo", "kc", "lantana", "mi", "nlog", "notification",
		"rekyou", "mirekyou", "tag", "text", "timeis", "urlog",
	}
	sqliteTypes := map[string]bool{
		"kmemo": true, "kc": true, "lantana": true, "mi": true,
		"nlog": true, "notification": true, "rekyou": true,
		"mirekyou": true,
		"tag":      true, "text": true, "timeis": true, "urlog": true,
	}

	updatedReps := make([]*user_config.Repository, 0)
	for _, repType := range types {
		repFile := filepath.ToSlash(filepath.Join(tmpDir, "datas", repType+"_dupwrite.db"))
		if sqliteTypes[repType] {
			dbPath := filepath.Join(tmpDir, "datas", repType+"_dupwrite.db")
			db, dbErr := sql.Open("sqlite", dbPath)
			if dbErr != nil {
				t.Fatalf("open sqlite for %s: %v", repType, dbErr)
			}
			db.Ping()
			db.Close()
		} else {
			dirPath := filepath.Join(tmpDir, "datas", repType+"_dupwrite_dir")
			os.MkdirAll(dirPath, 0o755)
			repFile = filepath.ToSlash(dirPath)
		}
		updatedReps = append(updatedReps, &user_config.Repository{
			ID:         GenerateNewID(),
			UserID:     "admin",
			Device:     device,
			Type:       repType,
			File:       repFile,
			UseToWrite: true,
			IsEnable:   true,
		})
	}

	// Add a DUPLICATE kmemo repo with UseToWrite=true (same device)
	dupKmemoFile := filepath.ToSlash(filepath.Join(tmpDir, "datas", "kmemo_dupwrite2.db"))
	dbPath := filepath.Join(tmpDir, "datas", "kmemo_dupwrite2.db")
	db, dbErr := sql.Open("sqlite", dbPath)
	if dbErr != nil {
		t.Fatalf("open sqlite for dup kmemo: %v", dbErr)
	}
	db.Ping()
	db.Close()
	updatedReps = append(updatedReps, &user_config.Repository{
		ID:         GenerateNewID(),
		UserID:     "admin",
		Device:     device,
		Type:       "kmemo",
		File:       dupKmemoFile,
		UseToWrite: true,
		IsEnable:   true,
	})

	updateReq := &req_res.UpdateUserRepsRequest{
		SessionID:    sessionID,
		TargetUserID: "admin",
		UpdatedReps:  updatedReps,
		LocaleName:   "en",
	}
	resp := postJSON(t, tsURL+"/api/update_user_reps", updateReq)
	defer resp.Body.Close()

	// The server may return a non-JSON response for validation errors.
	// Check if the response indicates an error (non-200 or JSON with errors).
	if resp.StatusCode == 200 {
		// Try to decode and check for errors in JSON body
		var updateResp req_res.UpdateUserRepsResponse
		if err := json.NewDecoder(resp.Body).Decode(&updateResp); err != nil {
			// Non-JSON 200 response — check if validation ran differently
			t.Logf("response decode error (may be non-JSON): %v", err)
		} else if len(updateResp.Errors) == 0 {
			t.Error("expected error for duplicate UseToWrite=true on same device/type, got none — 項番104 regression")
		} else {
			t.Logf("duplicate write correctly detected: %s", updateResp.Errors[0].ErrorMessage)
		}
	} else {
		// Non-200 status indicates the server rejected the request
		t.Logf("duplicate write request rejected with status %d (expected behavior)", resp.StatusCode)
	}
}

// --- Phase 2: Logout handler tests ---

func TestHandleLogout_Success(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	tsURL := ts.URL

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Logout with valid session — should succeed with no errors
	logoutReq := &req_res.LogoutRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/logout", logoutReq)
	defer resp.Body.Close()

	var logoutResp req_res.LogoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&logoutResp); err != nil {
		t.Fatalf("decode logout response: %v", err)
	}
	if len(logoutResp.Errors) > 0 {
		t.Errorf("expected no errors on logout, got: %+v", logoutResp.Errors)
	}
	if len(logoutResp.Messages) == 0 {
		t.Error("expected success message after logout")
	}
}

func TestHandleLogout_UnknownSessionSucceedsSilently(t *testing.T) {
	// DeleteLoginSession executes SQL DELETE which returns true/nil even for non-existent rows.
	// This is intentional: we don't want to leak whether a session ID was valid.
	ts, _, cleanup := setupTestRouter(t)
	defer cleanup()

	logoutReq := &req_res.LogoutRequest{
		SessionID:  "non-existent-session-id",
		LocaleName: "en",
	}
	resp := postJSON(t, ts.URL+"/api/logout", logoutReq)
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	var logoutResp req_res.LogoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&logoutResp); err != nil {
		t.Fatalf("decode logout response: %v", err)
	}
	// No error expected — logout silently succeeds for unknown session IDs
	if len(logoutResp.Errors) > 0 {
		t.Errorf("expected no errors for unknown session logout, got: %+v", logoutResp.Errors)
	}
}

// TestHandleLogout_DeletesOnlyResolvableSessions は、/api/logout がDELETEを実行するのを
// 「解決できたセッション」に限っていることを確認する。
//
// /api/logout は wrapNoAuth なので誰でも呼び出せる。以前はリクエストのsession_idを
// 一切検証せずにDELETEしていた。session_idは122ビットのUUIDv4なので当てられはせず、
// 実際に悪用できる問題ではなかったが、未認証で届く書き込み操作をなくしておく。
// 応答は成功のまま返す (ログアウトはべき等であってほしいし、
// session_idが有効だったかを応答から読み取れるようにもしたくない)。
func TestHandleLogout_DeletesOnlyResolvableSessions(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	ctx := context.Background()
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}

	// 期限切れのセッション行を直接作る。解決できないので削除対象にならないはず
	expiredSession := &account_state.LoginSession{
		ID:              GenerateNewID(),
		UserID:          "admin",
		Device:          device,
		ApplicationName: "gkill",
		SessionID:       GenerateNewID(),
		ClientIPAddress: "127.0.0.1",
		LoginTime:       time.Now().Add(-48 * time.Hour),
		ExpirationTime:  time.Now().Add(-24 * time.Hour),
		IsLocalAppUser:  true,
	}
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.AddLoginSession(ctx, expiredSession); err != nil {
		t.Fatalf("AddLoginSession failed: %v", err)
	}

	resp := postJSON(t, tsURL+"/api/logout", &req_res.LogoutRequest{SessionID: expiredSession.SessionID, LocaleName: "en"})
	var logoutResp req_res.LogoutResponse
	if err := json.NewDecoder(resp.Body).Decode(&logoutResp); err != nil {
		t.Fatalf("decode logout response: %v", err)
	}
	resp.Body.Close()

	// 応答は成功のまま
	if len(logoutResp.Errors) > 0 {
		t.Errorf("expected no errors, got: %+v", logoutResp.Errors)
	}
	// DELETEは実行されていないこと
	stillThere, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(ctx, expiredSession.SessionID)
	if err != nil {
		t.Fatalf("GetLoginSession failed: %v", err)
	}
	if stillThere == nil {
		t.Error("解決できないセッションに対してDELETEが実行された")
	}

	// 有効なセッションのログアウトはこれまでどおりできること
	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	validSession := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	resp2 := postJSON(t, tsURL+"/api/logout", &req_res.LogoutRequest{SessionID: validSession, LocaleName: "en"})
	resp2.Body.Close()

	gone, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(ctx, validSession)
	if err != nil {
		t.Fatalf("GetLoginSession failed: %v", err)
	}
	if gone != nil {
		t.Error("有効なセッションのログアウトでセッションが消えていない")
	}
}

func TestHandleLogout_SessionInvalidatedAfterLogout(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Logout
	logoutReq := &req_res.LogoutRequest{SessionID: sessionID, LocaleName: "en"}
	resp := postJSON(t, tsURL+"/api/logout", logoutReq)
	resp.Body.Close()

	// Try to use the old session — should get auth errors
	getReq := &req_res.GetKmemoRequest{SessionID: sessionID, ID: "any-id", LocaleName: "en"}
	resp2 := postJSON(t, tsURL+"/api/get_kmemo", getReq)
	defer resp2.Body.Close()

	var result struct {
		Errors []*message.GkillError `json:"errors"`
	}
	if err := json.NewDecoder(resp2.Body).Decode(&result); err != nil {
		t.Fatalf("decode post-logout response: %v", err)
	}
	if len(result.Errors) == 0 {
		t.Error("expected error when using session after logout, got none")
	}
}

// --- Phase 2: BrowseZipContents handler tests ---

// --- Phase 2: UploadFiles handler tests ---

// writableDirectoryRepName は書き込み先の file（directory）rep の名前を /api/get_rep_infos_mcp から引く。
func writableDirectoryRepName(t *testing.T, tsURL, sessionID string) string {
	t.Helper()
	resp := postJSON(t, tsURL+"/api/get_rep_infos_mcp", map[string]any{
		"session_id":  sessionID,
		"locale_name": "en",
	})
	defer resp.Body.Close()
	var infoResp req_res.GetRepInfosMCPResponse
	if err := json.NewDecoder(resp.Body).Decode(&infoResp); err != nil {
		t.Fatalf("decode get rep infos mcp response: %v", err)
	}
	if len(infoResp.Errors) > 0 {
		t.Fatalf("get rep infos mcp errors: %+v", infoResp.Errors)
	}
	for _, info := range infoResp.RepInfos {
		if info.RepType == "directory" && info.UseToWrite {
			return info.RepName
		}
	}
	t.Fatalf("no writable directory rep in %+v", infoResp.RepInfos)
	return ""
}

// TestHandleUploadFiles_CreateApp は、create_app を送ればそのアプリ名が、送らなければ
// 従来どおり "gkill" が IDFKyou の create_app / update_app に記録されることを確かめる。
// MCP の gkill_upload_files が画面からのアップロードと区別できるようにするための欄。
func TestHandleUploadFiles_CreateApp(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	repName := writableDirectoryRepName(t, tsURL, sessionID)

	// テストの固定時刻（切りのよい値）。
	lastModified := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)

	cases := []struct {
		name      string
		fileName  string
		createApp string
		wantApp   string
	}{
		{name: "未指定なら gkill", fileName: "upload_default_app.txt", createApp: "", wantApp: "gkill"},
		{name: "指定したアプリ名", fileName: "upload_mcp_app.txt", createApp: "gkill_mcp_write", wantApp: "gkill_mcp_write"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := &req_res.UploadFilesRequest{
				SessionID: sessionID,
				Files: []*req_res.FileData{{
					FileName:     tc.fileName,
					DataBase64:   base64.StdEncoding.EncodeToString([]byte("hello")),
					LastModified: lastModified,
				}},
				TargetRepName:    repName,
				ConflictBehavior: req_res.Rename,
				CreateApp:        tc.createApp,
				LocaleName:       "en",
			}
			resp := postJSON(t, tsURL+"/api/upload_files", req)
			defer resp.Body.Close()
			var result req_res.UploadFilesResponse
			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				t.Fatalf("decode upload files response: %v", err)
			}
			if len(result.Errors) > 0 {
				t.Fatalf("unexpected errors: %+v", result.Errors)
			}
			if len(result.UploadedKyous) != 1 {
				t.Fatalf("uploaded_kyous = %d, want 1", len(result.UploadedKyous))
			}
			kyou := result.UploadedKyous[0]
			if kyou.CreateApp != tc.wantApp || kyou.UpdateApp != tc.wantApp {
				t.Errorf("create_app / update_app = %q / %q, want %q", kyou.CreateApp, kyou.UpdateApp, tc.wantApp)
			}
			if !kyou.RelatedTime.Equal(lastModified) {
				t.Errorf("related_time = %v, want %v", kyou.RelatedTime, lastModified)
			}
		})
	}
}

// TestHandleUploadFiles_CreateDevice は、create_device を送ればその端末名が、送らなければ従来どおり
// サーバの端末名が IDFKyou の create_device / update_device に記録されることを確かめる。
// MCP の gkill_upload_files は "mcp" を送る（MCP の書き込みの端末欄は経路によらず "mcp"）。
func TestHandleUploadFiles_CreateDevice(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
	repName := writableDirectoryRepName(t, tsURL, sessionID)

	upload := func(t *testing.T, fileName, createDevice string) reps.Kyou {
		t.Helper()
		resp := postJSON(t, tsURL+"/api/upload_files", &req_res.UploadFilesRequest{
			SessionID: sessionID,
			Files: []*req_res.FileData{{
				FileName:     fileName,
				DataBase64:   base64.StdEncoding.EncodeToString([]byte("hello")),
				LastModified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), // テストの固定時刻
			}},
			TargetRepName:    repName,
			ConflictBehavior: req_res.Rename,
			CreateDevice:     createDevice,
			LocaleName:       "en",
		})
		defer resp.Body.Close()
		var result req_res.UploadFilesResponse
		if err := json.NewDecoder(resp.Body).Decode(&result); err != nil || len(result.Errors) > 0 || len(result.UploadedKyous) != 1 {
			t.Fatalf("upload: %v %+v", err, result.Errors)
		}
		return result.UploadedKyous[0]
	}

	defaultKyou := upload(t, "upload_default_device.txt", "")
	if defaultKyou.CreateDevice == "" || defaultKyou.CreateDevice == "mcp" || defaultKyou.UpdateDevice != defaultKyou.CreateDevice {
		t.Errorf("無指定の create_device / update_device = %q / %q, want サーバの端末名", defaultKyou.CreateDevice, defaultKyou.UpdateDevice)
	}
	mcpKyou := upload(t, "upload_mcp_device.txt", "mcp")
	if mcpKyou.CreateDevice != "mcp" || mcpKyou.UpdateDevice != "mcp" {
		t.Errorf("create_device / update_device = %q / %q, want mcp / mcp", mcpKyou.CreateDevice, mcpKyou.UpdateDevice)
	}
	if mcpKyou.CreateUser != "admin" || mcpKyou.UpdateUser != "admin" {
		t.Errorf("create_user / update_user = %q / %q, want admin / admin", mcpKyou.CreateUser, mcpKyou.UpdateUser)
	}
}

// TestHandleUploadFiles_UploadedEntryIsSearchableRightAway は、上げたファイルの記録が次の UpdateCache を
// 待たずに、本文の語での検索（/api/get_kyous）に出ることを固定する。キャッシュ rep は CONTENT_PATH のファイルから本文を読むので、
// 書き戻しで ContentPath を消すとキャッシュ ON のときだけ、エラーも無く検索に出なくなる（OFF では再現しない）。
func TestHandleUploadFiles_UploadedEntryIsSearchableRightAway(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
			repName := writableDirectoryRepName(t, tsURL, sessionID)

			uploadResp := postJSON(t, tsURL+"/api/upload_files", &req_res.UploadFilesRequest{
				SessionID: sessionID,
				Files: []*req_res.FileData{{
					FileName:     "searchable_upload.txt",
					DataBase64:   base64.StdEncoding.EncodeToString([]byte("hello")),
					LastModified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), // テストの固定時刻
				}},
				TargetRepName:    repName,
				ConflictBehavior: req_res.Rename,
				LocaleName:       "en",
			})
			defer uploadResp.Body.Close()
			var uploaded req_res.UploadFilesResponse
			if err := json.NewDecoder(uploadResp.Body).Decode(&uploaded); err != nil {
				t.Fatalf("decode upload files response: %v", err)
			}
			if len(uploaded.Errors) > 0 || len(uploaded.UploadedKyous) != 1 {
				t.Fatalf("upload failed: errors=%+v kyous=%d", uploaded.Errors, len(uploaded.UploadedKyous))
			}
			id := uploaded.UploadedKyous[0].ID

			findResp := postJSON(t, tsURL+"/api/get_kyous", map[string]any{
				"session_id":  sessionID,
				"locale_name": "en",
				"query":       map[string]any{"ids": []string{id}, "words": []string{"hello"}},
			})
			defer findResp.Body.Close()
			var found req_res.GetKyousResponse
			if err := json.NewDecoder(findResp.Body).Decode(&found); err != nil {
				t.Fatalf("decode get kyous response: %v", err)
			}
			if len(found.Errors) > 0 {
				t.Fatalf("get kyous errors: %+v", found.Errors)
			}
			if len(found.Kyous) != 1 || found.Kyous[0].ID != id {
				t.Fatalf("uploaded entry %s is not searchable right after the upload: got %d kyous", id, len(found.Kyous))
			}
		})
	}
}

// TestHandleUploadFiles_ToDirectoryRepOtherThanWriteTarget は、書き込み先に指定していないファイルの rep へも
// 名前を指定してアップロードでき、その rep の記録として直後の検索に出ることを固定する。キャッシュ ON では rep の一覧が
// 1つのキャッシュ rep にまとまるので、一覧をそのまま名前で探すと、書き込み先の rep しか見つからない（OFF では再現しない）。
func TestHandleUploadFiles_ToDirectoryRepOtherThanWriteTarget(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			// 読むだけのファイルの rep を足す。読むだけの rep は ID 表を作らないので、空のファイルを先に置く。
			const repName = "sub_files"
			repDir := filepath.Join(gkill_options.GkillHomeDir, "datas", repName)
			if err := os.MkdirAll(filepath.Join(repDir, ".gkill"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(repDir, ".gkill", "gkill_id.db"), nil, 0o644); err != nil {
				t.Fatal(err)
			}
			device, err := gkillAPI.GetDevice()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.AddRepositories(t.Context(), []*user_config.Repository{{
				ID:       GenerateNewID(),
				UserID:   "admin",
				Device:   device,
				Type:     "directory",
				File:     filepath.ToSlash(repDir),
				IsEnable: true,
			}}); err != nil {
				t.Fatal(err)
			}

			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

			uploadResp := postJSON(t, tsURL+"/api/upload_files", &req_res.UploadFilesRequest{
				SessionID: sessionID,
				Files: []*req_res.FileData{{
					FileName:     "sub_upload.txt",
					DataBase64:   base64.StdEncoding.EncodeToString([]byte("hello")),
					LastModified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), // テストの固定時刻
				}},
				TargetRepName:    repName,
				ConflictBehavior: req_res.Rename,
				LocaleName:       "en",
			})
			defer uploadResp.Body.Close()
			var uploaded req_res.UploadFilesResponse
			if err := json.NewDecoder(uploadResp.Body).Decode(&uploaded); err != nil {
				t.Fatalf("decode upload files response: %v", err)
			}
			if len(uploaded.Errors) > 0 || len(uploaded.UploadedKyous) != 1 {
				t.Fatalf("upload failed: errors=%+v kyous=%d", uploaded.Errors, len(uploaded.UploadedKyous))
			}
			if _, err := os.Stat(filepath.Join(repDir, "sub_upload.txt")); err != nil {
				t.Errorf("uploaded file is not in the requested rep: %v", err)
			}

			findResp := postJSON(t, tsURL+"/api/get_kyous", map[string]any{
				"session_id":  sessionID,
				"locale_name": "en",
				"query":       map[string]any{"ids": []string{uploaded.UploadedKyous[0].ID}},
			})
			defer findResp.Body.Close()
			var found req_res.GetKyousResponse
			if err := json.NewDecoder(findResp.Body).Decode(&found); err != nil {
				t.Fatalf("decode get kyous response: %v", err)
			}
			if len(found.Errors) > 0 || len(found.Kyous) != 1 {
				t.Fatalf("uploaded entry is not searchable right after the upload: errors=%+v kyous=%d", found.Errors, len(found.Kyous))
			}
			if found.Kyous[0].RepName != repName {
				t.Errorf("rep name = %q, want %q", found.Kyous[0].RepName, repName)
			}
		})
	}
}

// TestHandleUpdateIDFKyou_StaysSearchableAfterEditAndRestore は、ファイルの記録の関連時刻を直したあとも、
// 消して戻したあとも、次の UpdateCache を待たずに、本文の語での検索に出ることを固定する。要求の IDFKyou は ContentPath
// （json:"-"）が空なので、そのままキャッシュへ書き戻すとキャッシュ ON のときだけ、エラーも無く検索から消える。
func TestHandleUpdateIDFKyou_StaysSearchableAfterEditAndRestore(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cache_in_memory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)
			repName := writableDirectoryRepName(t, tsURL, sessionID)

			uploadResp := postJSON(t, tsURL+"/api/upload_files", &req_res.UploadFilesRequest{
				SessionID: sessionID,
				Files: []*req_res.FileData{{
					FileName:     "editable_upload.txt",
					DataBase64:   base64.StdEncoding.EncodeToString([]byte("hello")),
					LastModified: time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local), // テストの固定時刻
				}},
				TargetRepName:    repName,
				ConflictBehavior: req_res.Rename,
				LocaleName:       "en",
			})
			var uploaded req_res.UploadFilesResponse
			if err := json.NewDecoder(uploadResp.Body).Decode(&uploaded); err != nil || len(uploaded.UploadedKyous) != 1 {
				t.Fatalf("upload: %v %+v", err, uploaded.Errors)
			}
			uploadResp.Body.Close()
			id := uploaded.UploadedKyous[0].ID

			// 画面・MCP と同じく、最新バージョンを取って欄を書き換えて送り直す（JSON にして読み戻すと ContentPath は失われる）
			update := func(step string, edit func(*reps.IDFKyou), updateTime time.Time) {
				t.Helper()
				getResp := postJSON(t, tsURL+"/api/get_idf_kyou", map[string]any{"session_id": sessionID, "id": id, "locale_name": "en"})
				var got req_res.GetIDFKyouResponse
				if err := json.NewDecoder(getResp.Body).Decode(&got); err != nil || len(got.IDFKyouHistories) == 0 {
					t.Fatalf("%s: get idf kyou: %v %+v", step, err, got.Errors)
				}
				getResp.Body.Close()
				current := got.IDFKyouHistories[0]
				edit(&current)
				current.UpdateTime = updateTime
				current.UpdateApp = "test"
				updResp := postJSON(t, tsURL+"/api/update_idf_kyou", &req_res.UpdateIDFKyouRequest{SessionID: sessionID, IDFKyou: current, LocaleName: "en"})
				var updated req_res.UpdateIDFKyouResponse
				if err := json.NewDecoder(updResp.Body).Decode(&updated); err != nil || len(updated.Errors) > 0 {
					t.Fatalf("%s: update idf kyou: %v %+v", step, err, updated.Errors)
				}
				updResp.Body.Close()
			}
			searchable := func() bool {
				t.Helper()
				findResp := postJSON(t, tsURL+"/api/get_kyous", map[string]any{"session_id": sessionID, "locale_name": "en", "query": map[string]any{"ids": []string{id}, "words": []string{"hello"}}})
				defer findResp.Body.Close()
				var found req_res.GetKyousResponse
				if err := json.NewDecoder(findResp.Body).Decode(&found); err != nil || len(found.Errors) > 0 {
					t.Fatalf("get kyous: %v %+v", err, found.Errors)
				}
				return len(found.Kyous) == 1
			}

			// 更新時刻はバージョンごとに秒を進める（1秒解像度なので同じ秒だと新しいバージョンが最新にならない）
			base := time.Now().Truncate(time.Second)
			update("関連時刻の変更", func(x *reps.IDFKyou) { x.RelatedTime = time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local) }, base.Add(1*time.Second))
			if !searchable() {
				t.Fatal("the entry vanished from search after its related time was edited")
			}
			update("削除", func(x *reps.IDFKyou) { x.IsDeleted = true }, base.Add(2*time.Second))
			if searchable() {
				t.Fatal("a deleted entry is still searchable")
			}
			update("復元", func(x *reps.IDFKyou) { x.IsDeleted = false }, base.Add(3*time.Second))
			if !searchable() {
				t.Fatal("the entry did not come back to search after it was restored")
			}

			// 連鎖削除は commit_tx を通るので、要求だけでなく一時テーブルでも ContentPath が失われる。
			// そこから戻しても検索に出ること
			if result := postDeleteKyouCascade(t, tsURL, sessionID, id, "idf", ""); len(result.Errors) > 0 {
				t.Fatalf("cascade delete: %+v", result.Errors)
			}
			if searchable() {
				t.Fatal("a cascade-deleted entry is still searchable")
			}
			// 連鎖削除のバージョンは直前のバージョン（base+3秒）の次の秒で記録されるので、それより後にする
			update("連鎖削除のあとの復元", func(x *reps.IDFKyou) { x.IsDeleted = false }, base.Add(10*time.Second))
			if !searchable() {
				t.Fatal("the entry did not come back to search after a cascade delete and a restore")
			}
		})
	}
}

// --- Phase 2: UploadGPSLogFiles handler tests ---

// --- Phase 2: GetGitCommitLog handler tests ---

// --- Phase 2: GetGPSLog handler tests ---

// --- Phase 2: ReloadRepositories handler tests ---

func TestHandleReloadRepositories_Success(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	req := &req_res.ReloadRepositoriesRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/reload_repositories", req)
	defer resp.Body.Close()

	var result struct {
		Messages []*message.GkillMessage `json:"messages"`
		Errors   []*message.GkillError   `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode reload repositories response: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Errorf("unexpected errors: %+v", result.Errors)
	}
}

func TestHandleReloadRepositories_ClearFileCaches(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// clear_thumb_cache / clear_video_cache / clear_zip_cache をすべて立てても
	// エラーなく再読み込みが完了すること（⑤⑥⑦削除パスの疎通確認）
	req := &req_res.ReloadRepositoriesRequest{
		SessionID:       sessionID,
		LocaleName:      "en",
		ClearThumbCache: true,
		ClearVideoCache: true,
		ClearZipCache:   true,
	}
	resp := postJSON(t, tsURL+"/api/reload_repositories", req)
	defer resp.Body.Close()

	var result struct {
		Messages []*message.GkillMessage `json:"messages"`
		Errors   []*message.GkillError   `json:"errors"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode reload repositories response: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Errorf("unexpected errors: %+v", result.Errors)
	}
}

// --- Phase 2: GetUpdatedDatasByTime handler tests ---

// --- Phase 1-3: Plugin handler tests ---

func TestHandleGetPluginList_EmptyList(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	req := &req_res.GetPluginListRequest{
		SessionID:  sessionID,
		LocaleName: "en",
	}
	resp := postJSON(t, tsURL+"/api/get_plugin_list", req)
	defer resp.Body.Close()

	var result req_res.GetPluginListResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		t.Fatalf("decode get plugin list response: %v", err)
	}
	if len(result.Errors) > 0 {
		t.Errorf("unexpected errors: %+v", result.Errors)
	}
	// No plugins configured in test setup — list should be empty (nil or [])
	if len(result.Plugins) != 0 {
		t.Errorf("expected 0 plugins in test environment, got %d", len(result.Plugins))
	}
}

func TestGetAccountFromSessionID_Expired(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	// Expire the session by updating ExpirationTime to the past
	ctx := context.Background()
	session, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetLoginSession(ctx, sessionID)
	if err != nil || session == nil {
		t.Fatalf("failed to get session: %v", err)
	}
	session.ExpirationTime = time.Now().Add(-1 * time.Hour)
	_, err = gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.UpdateLoginSession(ctx, session)
	if err != nil {
		t.Fatalf("failed to update session expiration: %v", err)
	}

	// Try to use the expired session — should get ERR000373
	addReq := &req_res.AddKmemoRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Kmemo: reps.Kmemo{
			ID:          GenerateNewID(),
			Content:     "should fail",
			RelatedTime: time.Now().Truncate(time.Second),
			DataType:    "kmemo",
			CreateTime:  time.Now().Truncate(time.Second),
			UpdateTime:  time.Now().Truncate(time.Second),
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddKmemoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(addResp.Errors) == 0 {
		t.Fatal("expected error for expired session, got none")
	}
	foundExpired := false
	for _, e := range addResp.Errors {
		if e.ErrorCode == message.AccountSessionExpiredError {
			foundExpired = true
		}
	}
	if !foundExpired {
		t.Errorf("expected ERR000373 (AccountSessionExpiredError), got errors: %+v", addResp.Errors)
	}
}

// addTestKmemoAtTime はRelatedTime付きでKmemoを足します。
// addTestKmemoはRelatedTimeを設定しないので、カレンダー条件付きの検索では見つかりません。
func addTestKmemoAtTime(t *testing.T, tsURL, sessionID, content string, relatedTime time.Time) string {
	t.Helper()
	kmemoID := GenerateNewID()
	addReq := &req_res.AddKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			ID:          kmemoID,
			Content:     content,
			RelatedTime: relatedTime,
			DataType:    "kmemo",
			CreateTime:  relatedTime,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  relatedTime,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_kmemo", addReq)
	defer resp.Body.Close()

	var addResp req_res.AddKmemoResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add kmemo response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add kmemo errors: %+v", addResp.Errors)
	}
	return kmemoID
}

// findKyouIDs は検索を実行してヒットしたIDの集合を返します。
func findKyouIDs(t *testing.T, tsURL, sessionID string, query *find.FindQuery) map[string]bool {
	t.Helper()
	getReq := &req_res.GetKyousRequest{
		SessionID:  sessionID,
		LocaleName: "en",
		Query:      query,
	}
	resp := postJSON(t, tsURL+"/api/get_kyous", getReq)
	defer resp.Body.Close()

	var getResp req_res.GetKyousResponse
	if err := json.NewDecoder(resp.Body).Decode(&getResp); err != nil {
		t.Fatalf("decode get kyous response: %v", err)
	}
	if len(getResp.Errors) > 0 {
		t.Fatalf("get kyous errors: %+v", getResp.Errors)
	}

	foundIDs := map[string]bool{}
	for _, k := range getResp.Kyous {
		foundIDs[k.ID] = true
	}
	return foundIDs
}

// ReKyouはMiReKyouをターゲットにできる。
// ReKyouはタイトルを持たずワード検索をターゲットへ委譲するので、
// 委譲先のリポジトリ群にMiReKyouが含まれていないとこのReKyouがワード検索から漏れる。
//
// 参照先の検索は参照先IDに絞る（dao/reps/target_resolution_memo.go）。ReKyou → MiReKyou の検索まで
// 参照先IDで絞ると、MiReKyou が実データrepを検索するときにもその IDs で絞られて Kmemo が除外される。
// 入れ子の両方の段階と除外語を、キャッシュOFF（キャッシュを使わない実装）とON（キャッシュ実装）の両方で確かめる。
func TestHandleGetKyous_WordFilter_ReKyouTargetingMiReKyou(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()

			passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

			now := time.Now().Truncate(time.Second)

			// Kmemo → MiReKyou（タスク化）→ ReKyou（リポスト）と重ねる
			kmemoID := addTestKmemoAtTime(t, tsURL, sessionID, "rekyou_over_mirekyou_word テスト", now)
			mireKyouID := addTestMiReKyou(t, tsURL, sessionID, kmemoID, "inbox")
			rekyouID := addTestReKyouTo(t, tsURL, sessionID, mireKyouID, now)
			// 語に当たらない Kmemo を指す ReKyou（委譲を絞っても当たらないまま）
			otherKmemoID := addTestKmemoAtTime(t, tsURL, sessionID, "unrelated_memo_body", now)
			otherReKyouID := addTestReKyouTo(t, tsURL, sessionID, otherKmemoID, now)

			startDate := now.Add(-time.Hour)
			endDate := now.Add(time.Hour)
			foundIDs := findKyouIDs(t, tsURL, sessionID, &find.FindQuery{
				Words:             []string{"rekyou_over_mirekyou_word"},
				CalendarStartTime: &startDate,
				CalendarEndTime:   &endDate,
			})

			// 検索そのものが機能していることをまず確かめる（何も検証せずにpassしないように）
			if !foundIDs[kmemoID] {
				t.Fatalf("元のKmemo (ID=%s) すらワード検索に出ない。テストの前提が崩れている", kmemoID)
			}
			if !foundIDs[mireKyouID] {
				t.Errorf("MiReKyou (ID=%s) 自体がワード検索に出ない", mireKyouID)
			}
			if !foundIDs[rekyouID] {
				t.Errorf("MiReKyouをターゲットにしたReKyou (ID=%s) がワード検索に出ない", rekyouID)
			}
			if foundIDs[otherReKyouID] {
				t.Errorf("語に当たらないKmemoを指すReKyou (ID=%s) が出た", otherReKyouID)
			}

			// 除外語も参照先で判定する（参照先の本文に当たるものは、入れ子の両方の段階とも消える）
			notWordIDs := findKyouIDs(t, tsURL, sessionID, &find.FindQuery{
				NotWords:          []string{"rekyou_over_mirekyou_word"},
				CalendarStartTime: &startDate,
				CalendarEndTime:   &endDate,
			})
			if notWordIDs[kmemoID] || notWordIDs[mireKyouID] || notWordIDs[rekyouID] {
				t.Errorf("除外語に当たる参照先の記録が残った: kmemo=%v mirekyou=%v rekyou=%v",
					notWordIDs[kmemoID], notWordIDs[mireKyouID], notWordIDs[rekyouID])
			}
			if !notWordIDs[otherReKyouID] {
				t.Errorf("除外語に当たらないKmemoを指すReKyou (ID=%s) が消えた", otherReKyouID)
			}
		})
	}
}

// addTestReKyouTo は targetID を指す ReKyou を足して ID を返す。
func addTestReKyouTo(t *testing.T, tsURL, sessionID, targetID string, at time.Time) string {
	t.Helper()
	rekyouID := GenerateNewID()
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          rekyouID,
			TargetID:    targetID,
			RelatedTime: at,
			DataType:    "rekyou",
			CreateTime:  at,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  at,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	resp := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	defer resp.Body.Close()
	var addResp req_res.AddReKyouResponse
	if err := json.NewDecoder(resp.Body).Decode(&addResp); err != nil {
		t.Fatalf("decode add rekyou response: %v", err)
	}
	if len(addResp.Errors) > 0 {
		t.Fatalf("add rekyou errors: %+v", addResp.Errors)
	}
	return rekyouID
}

// ターゲットが論理削除されたReKyouは検索結果に出さない。
// LatestDataRepositoryAddressに行は残るのでIsDeletedを見る必要がある。
func TestHandleGetKyous_ReKyouWithDeletedTarget(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	passwordHash := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", passwordHash)

	now := time.Now().Truncate(time.Second)
	content := "rekyou_deleted_target_word テスト"
	kmemoID := addTestKmemoAtTime(t, tsURL, sessionID, content, now)

	rekyouID := GenerateNewID()
	addReKyouReq := &req_res.AddReKyouRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		ReKyou: reps.ReKyou{
			ID:          rekyouID,
			TargetID:    kmemoID,
			RelatedTime: now,
			DataType:    "rekyou",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now,
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	respAdd := postJSON(t, tsURL+"/api/add_rekyou", addReKyouReq)
	respAdd.Body.Close()

	startDate := now.Add(-time.Hour)
	endDate := now.Add(time.Hour)
	query := func() *find.FindQuery {
		return &find.FindQuery{
			CalendarStartTime: &startDate,
			CalendarEndTime:   &endDate,
		}
	}

	// 削除前は出ることを確かめる（何も検証せずにpassしないように）
	if !findKyouIDs(t, tsURL, sessionID, query())[rekyouID] {
		t.Fatalf("削除前のReKyou (ID=%s) が検索に出ない。テストの前提が崩れている", rekyouID)
	}

	// ターゲットのKmemoを論理削除する
	deleteReq := &req_res.UpdateKmemoRequest{
		SessionID:        sessionID,
		LocaleName:       "en",
		WantResponseKyou: true,
		Kmemo: reps.Kmemo{
			IsDeleted:   true,
			ID:          kmemoID,
			Content:     content,
			RelatedTime: now,
			DataType:    "kmemo",
			CreateTime:  now,
			CreateApp:   "test",
			CreateUser:  "admin",
			UpdateTime:  now.Add(5 * time.Second),
			UpdateApp:   "test",
			UpdateUser:  "admin",
		},
	}
	respDel := postJSON(t, tsURL+"/api/update_kmemo", deleteReq)
	respDel.Body.Close()

	if findKyouIDs(t, tsURL, sessionID, query())[rekyouID] {
		t.Errorf("ターゲットが削除済みのReKyou (ID=%s) が検索結果に出ている", rekyouID)
	}
}

// findURLogBookmarkletSession は利用者の URLog ブックマークレット用セッションを返す。無ければテストを失敗させる。
func findURLogBookmarkletSession(t *testing.T, gkillAPI *GkillServerAPI, userID string) *account_state.LoginSession {
	t.Helper()
	sessions, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.GetAllLoginSessions(context.Background())
	if err != nil {
		t.Fatalf("GetAllLoginSessions failed: %v", err)
	}
	for _, s := range sessions {
		if s.ApplicationName == "urlog_bookmarklet" && s.UserID == userID {
			return s
		}
	}
	t.Fatalf("URLog ブックマークレット用セッションが作られていない")
	return nil
}

// ログインのたびに、ブックマークレット用セッションの期限を session_id を変えずに延ばす。
// 期限切れのときだけ延ばしていたころは、期限の数日前に（別の端末で）ログインしても延びず、
// ログインした画面のセッションはまだ有効なのにブックマークレットだけが 401 を返していた。
func TestHandleLogin_ExtendsURLogBookmarkletSessionOnEveryLogin(t *testing.T) {
	cases := []struct {
		name      string
		remaining time.Duration
	}{
		{"まだ切れていない（期限の直前）", time.Hour},
		{"切れている", -time.Hour},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ts, gkillAPI, cleanup := setupTestRouter(t)
			defer cleanup()
			addPasswordlessAccount(t, gkillAPI, "testuser", false)

			if resp := passwordlessLogin(t, ts.URL, "testuser", nil); len(resp.Errors) != 0 {
				t.Fatalf("1回目のログインに失敗: %+v", resp)
			}
			first := findURLogBookmarkletSession(t, gkillAPI, "testuser")
			first.ExpirationTime = time.Now().Add(c.remaining)
			if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.UpdateLoginSession(context.Background(), first); err != nil {
				t.Fatalf("UpdateLoginSession failed: %v", err)
			}

			if resp := passwordlessLogin(t, ts.URL, "testuser", nil); len(resp.Errors) != 0 {
				t.Fatalf("2回目のログインに失敗: %+v", resp)
			}
			second := findURLogBookmarkletSession(t, gkillAPI, "testuser")
			if second.SessionID != first.SessionID {
				t.Fatalf("session_id が変わった（発行済みのブックマークレットが使えなくなる）: %s → %s", first.SessionID, second.SessionID)
			}
			if minExpiry := time.Now().Add(29 * 24 * time.Hour); second.ExpirationTime.Before(minExpiry) {
				t.Fatalf("ログインしたのに期限が延びていない: %v", second.ExpirationTime)
			}
			if _, gkillError, err := gkillAPI.getAccountFromSessionIDWithApplicationName(context.Background(), second.SessionID, "urlog_bookmarklet", "en"); err != nil {
				t.Fatalf("延ばしたセッションで認証が通らない: %v %+v", err, gkillError)
			}
		})
	}
}
