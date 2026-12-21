package gkill_server_api

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// 別のフォルダへ復元したホームで書いた記録が、元のホームへ入らないことを確かめる（ADR-0233）。
// 以前はアカウント作成が保存先を絶対パスで保存していたので、復元先で起動しても元のデータを読み書きしていた。
func TestRestoredHomeDoesNotWriteToOriginalHome(t *testing.T) {
	ts, gkillAPI, cleanup := setupTestRouter(t)
	defer cleanup()
	ctx := context.Background()
	originalHome := gkill_options.GkillHomeDir

	sessionID := loginAndGetSession(t, ts.URL, gkillAPI, "admin", "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855")
	resp := postJSON(t, ts.URL+"/api/add_user", &req_res.AddAccountRequest{
		SessionID:    sessionID,
		AccountInfo:  &req_res.Account{UserID: "testuser", IsEnable: true},
		DoInitialize: true,
		LocaleName:   "ja",
	})
	resp.Body.Close()

	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatalf("GetDevice failed: %v", err)
	}
	repositories, err := gkillAPI.GkillDAOManager.ConfigDAOs.RepositoryDAO.GetRepositories(ctx, "testuser", device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	if len(repositories) == 0 {
		t.Fatal("新しいアカウントの保存先が作られていない")
	}
	for _, repository := range repositories {
		if !strings.HasPrefix(repository.File, "$GKILL_HOME/datas/testuser/") {
			t.Errorf("%s の保存先 = %q, want $GKILL_HOME/datas/testuser/ で始まる", repository.Type, repository.File)
		}
	}

	// 設定とデータを別のフォルダへコピーし、そこをホームにして開く
	restoredHome := filepath.Join(t.TempDir(), "restored")
	for _, dir := range []string{"configs", "datas"} {
		if err := os.CopyFS(filepath.Join(restoredHome, dir), os.DirFS(filepath.Join(originalHome, dir))); err != nil {
			t.Fatalf("CopyFS failed: %v", err)
		}
	}
	gkill_options.GkillHomeDir = restoredHome
	gkill_options.ConfigDir = filepath.Join(restoredHome, "configs")
	gkill_options.CacheDir = filepath.Join(restoredHome, "caches")
	t.Setenv("GKILL_HOME", restoredHome)
	manager, err := dao.NewGkillDAOManager()
	if err != nil {
		t.Fatalf("NewGkillDAOManager failed: %v", err)
	}
	defer func() {
		notificationTargetDAO := manager.ConfigDAOs.GkillNotificationTargetDAO
		_ = manager.Close()
		if notificationTargetDAO != nil {
			_ = notificationTargetDAO.Close(ctx)
		}
	}()
	restored, err := manager.GetRepositories("testuser", device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	if err := restored.WriteKmemoRep.AddKmemoInfo(ctx, reps.Kmemo{ID: GenerateNewID(), Content: "復元先で書いた", RelatedTime: now, CreateTime: now, UpdateTime: now, CreateUser: "testuser", UpdateUser: "testuser"}); err != nil {
		t.Fatalf("AddKmemoInfo failed: %v", err)
	}

	size := func(home string) int64 {
		info, err := os.Stat(filepath.Join(home, "datas", "testuser", "Kmemo.db"))
		if err != nil {
			t.Fatalf("Stat failed: %v", err)
		}
		return info.Size()
	}
	if got := size(originalHome); got != 0 {
		t.Errorf("元のホームの Kmemo.db に書き込まれた（%d バイト）", got)
	}
	if size(restoredHome) == 0 {
		t.Error("復元先の Kmemo.db に書き込まれていない")
	}
}
