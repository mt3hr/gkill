package gkill_server_api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// TestFileServeSetsSecurityHeaders は、/files/ の応答にも /zip_cache/ と同じ
// セキュリティヘッダが付くことを確認する（表は handle_zip_cache_file_serve_test.go と共有）。
//
// 取り込んだ HTML は allow-scripts 付きの sandbox で開き、allow-same-origin は付けない。
// 文書は opaque origin になるので、スクリプトは動くが gkill のクッキーにも
// localStorage にも触れない（ADR-0711）。SVG やその他は従来どおりスクリプトの動かない
// sandbox、PDF は内蔵ビューワのために CSP を付けない。
//
// ルートは serve.go と同じ形（withUserContentSecurityHeaders → wrapNoAuth → HandleFileServe）で
// 登録する。setupTestRouter は /api/* しか登録しないので、ここで足さないとラッパーを通らない。
func TestFileServeSetsSecurityHeaders(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()

	router := gkillAPI.GkillDAOManager.GetRouter()
	router.PathPrefix("/files/").HandlerFunc(
		withUserContentSecurityHeaders(gkillAPI.wrapNoAuth(gkillAPI.HandleFileServe)))

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)

	// addTestRepositories が作る directory 型 rep。rep 名はディレクトリ名（filepath.Base）になる
	const repName = "directory_dir"
	repDir := filepath.Join(gkill_options.GkillHomeDir, "datas", repName)
	cases := userContentHeaderCases()
	for _, c := range cases {
		if err := os.WriteFile(filepath.Join(repDir, c.fileName), []byte(c.content), 0o600); err != nil {
			t.Fatalf("failed to write %s: %v", c.fileName, err)
		}
	}

	for _, c := range cases {
		t.Run(c.requestName(), func(t *testing.T) {
			resp := getWithSessionCookie(t, tsURL+"/files/"+repName+"/"+c.requestName(), sessionID)
			defer resp.Body.Close()
			assertUserContentSecurityHeaders(t, resp, c)
		})
	}
}

// GetRepositories 失敗時のステータスの回帰テスト。
//
// HandleFileServe は req_res を使わずファイル本体を返す経路で、
// response_status_guard_test.go の免除対象。エラーコード表(http_status.go)を
// 通らないので、ステータスはこのハンドラの WriteHeader 直書きだけが頼りになる。
// リポジトリ取得の失敗はかつて 403(クッキー不備・セッション不正と同じ)を返しており、
// ステータスを見る層から認可の失敗とサーバ障害が区別できなかった。
// 同じ失敗を返す他の経路(auth_middleware / handle_urlog_bookmarklet_address)と
// 揃えて 500 を返すことをここで固定する。
func TestHandleFileServe_GetRepositoriesFailureReturns500(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()

	// 認証は成功させたいので、セッションは先に正規の手順で作る。
	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", regressionTestPasswordHash)

	// RepositoryDAO だけを先に閉じ、リポジトリ設定の読み取り
	// (GkillDAOManager.GetRepositories → ConfigDAOs.RepositoryDAO.GetRepositories)を
	// 失敗させる。認証に使う LoginSessionDAO / AccountDAO は開いたままなので、
	// クッキーの検証は成功し、失敗するのは GetRepositories だけになる。
	// cleanup がもう一度呼ぶ Close は database/sql では無害(何度呼んでも同じ)。
	if err := gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.Close(context.Background()); err != nil {
		t.Fatalf("RepositoryDAO.Close failed: %v", err)
	}

	// エラーを起こす準備の確認: この準備で GetRepositories が実際にエラーになること。
	// (成功して返るなら、このテストは何も検証せずに通ってしまう)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	if _, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device); err == nil {
		t.Fatal("前提が崩れている: RepositoryDAO を閉じたのに GetRepositories が成功した")
	}

	req := httptest.NewRequest(http.MethodGet, "/files/TestRep/test.png", nil)
	req.AddCookie(&http.Cookie{Name: "gkill_session_id", Value: sessionID})
	rec := httptest.NewRecorder()
	gkillAPI.HandleFileServe(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 (リポジトリ取得の失敗は認可の失敗ではなくサーバ障害)", rec.Code)
	}
}

// setupFileServeSessionTest は、/files/ を serve.go と同じ形で登録し、読めるファイルを1つ置いたサーバと、
// 有効なセッション・期限切れのセッションを用意します。
func setupFileServeSessionTest(t *testing.T) (tsURL string, filePath string, validSessionID string, expiredSessionID string) {
	t.Helper()
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	t.Cleanup(cleanup)
	gkillAPI.GkillDAOManager.GetRouter().PathPrefix("/files/").HandlerFunc(
		withUserContentSecurityHeaders(gkillAPI.wrapNoAuth(gkillAPI.HandleFileServe)))

	const repName = "directory_dir"
	if err := os.WriteFile(filepath.Join(gkill_options.GkillHomeDir, "datas", repName, "session.txt"), []byte("hello"), 0o600); err != nil {
		t.Fatalf("failed to write the test file: %v", err)
	}

	validSessionID = loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	expiredSessionID = "expired-session"
	if _, err := gkillAPI.GkillDAOManager.ConfigDAOs.LoginSessionDAO.AddLoginSession(context.Background(), &account_state.LoginSession{
		ID:              "id-" + expiredSessionID,
		UserID:          "admin",
		Device:          "TestPC",
		ApplicationName: "gkill",
		SessionID:       expiredSessionID,
		ClientIPAddress: "127.0.0.1",
		LoginTime:       time.Now().Add(-2 * time.Hour),
		ExpirationTime:  time.Now().Add(-time.Hour),
	}); err != nil {
		t.Fatalf("AddLoginSession: %v", err)
	}
	return tsURL, "/files/" + repName + "/session.txt", validSessionID, expiredSessionID
}

// /files/ は errors 配列を返さないので、「ログインし直せば通る」ことはステータスでしか伝わらない。
// 以前はセッション切れもクッキー無しも 403 で、MCP の FetchFile（401 だけを見る）が再ログインしなかった。
func TestHandleFileServe_InvalidSessionReturns401(t *testing.T) {
	tsURL, filePath, validSessionID, expiredSessionID := setupFileServeSessionTest(t)
	for _, c := range []struct {
		name      string
		sessionID string
		want      int
	}{
		{"有効なセッション", validSessionID, http.StatusOK},
		{"期限切れのセッション", expiredSessionID, http.StatusUnauthorized},
		{"存在しないセッション", "unknown-session", http.StatusUnauthorized},
		{"クッキーが無い", "", http.StatusForbidden},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp := getWithSessionCookie(t, tsURL+filePath, c.sessionID)
			defer resp.Body.Close()
			if resp.StatusCode != c.want {
				t.Errorf("status = %d, want %d", resp.StatusCode, c.want)
			}
		})
	}
}

// 実際の HandleFileServe と MCP の FetchFile をつなぎ、セッション切れの判定が合っていることを見る。
// mcp パッケージのテストは期限切れを 401 で返すモックを使うので、サーバの応答がずれても気づけない。
func TestHandleFileServe_MCPFetchFileDetectsExpiredSession(t *testing.T) {
	tsURL, filePath, _, expiredSessionID := setupFileServeSessionTest(t)
	config := mcp.ClientConfig{BaseURL: tsURL, UserID: "admin", PasswordSha256: regressionTestPasswordHash, SessionID: expiredSessionID, Locale: "en"}

	t.Run("MCP 自身のセッションが切れたら、ログインし直して読める", func(t *testing.T) {
		file, err := mcp.NewGkillClient(config).FetchFile(context.Background(), filePath, "")
		if err != nil {
			t.Fatalf("FetchFile: %v", err)
		}
		if string(file.Buffer) != "hello" {
			t.Errorf("body = %q, want %q", file.Buffer, "hello")
		}
	})

	t.Run("利用者のセッションが切れたら、別のアカウントで入り直さずに記録する", func(t *testing.T) {
		ctx, watch := mcp.WithCallerSessionWatch(context.Background())
		_, err := mcp.NewGkillClient(config).FetchFile(ctx, filePath, expiredSessionID)
		if err == nil || !strings.Contains(err.Error(), "HTTP 401") {
			t.Errorf("err = %v, want HTTP 401", err)
		}
		if rejected, _ := watch.Rejected(); !rejected {
			t.Error("利用者のセッションが拒否されたことが記録されていない")
		}
	})
}
