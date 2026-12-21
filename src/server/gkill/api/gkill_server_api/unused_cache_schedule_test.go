package gkill_server_api

import (
	"context"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// writeUnusedThumb は、元のファイルが無いサムネイルを1つ置きます。
func writeUnusedThumb(t *testing.T, repName string) string {
	t.Helper()
	const name = "0000000000000000000000000000000000000000_1_200x200.jpg" // 元のファイルが無いサムネイルの名前（架空の値）
	path := filepath.Join(gkill_options.CacheDir, reps.ThumbCacheDirName, "admin", repName, name)
	if err := os.MkdirAll(filepath.Dir(path), os.ModePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRemoveUnusedCachesOfAllUsers(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	thumb := writeUnusedThumb(t, "Files")
	day0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) // テストの固定時刻

	// 記録先を読み込んでいない間は、サムネイルに日付を付けない（整理のために読み込みを始めない）
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0)
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0.AddDate(0, 0, 40))
	if _, err := os.Stat(thumb); err != nil {
		t.Fatal("読み込んでいない利用者のサムネイルが消えた")
	}

	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	repName := writableDirectoryRepName(t, tsURL, sessionID)
	thumb = writeUnusedThumb(t, repName)
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0.AddDate(0, 0, 50))
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0.AddDate(0, 0, 79))
	if _, err := os.Stat(thumb); err != nil {
		t.Fatal("30日たつ前に消えた")
	}
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0.AddDate(0, 0, 80))
	if _, err := os.Stat(thumb); !os.IsNotExist(err) {
		t.Fatalf("30日たっても残っている: %v", err)
	}
}

// サーバが止まる（設定の変更で作り直される）ときに、整理も終わること。残ると二重に動く。
func TestUnusedCacheScheduleStopsWithServer(t *testing.T) {
	_, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		gkillAPI.runUnusedCacheSchedule(ctx, time.Millisecond, time.Millisecond)
	}()
	time.Sleep(50 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(30 * time.Second):
		t.Fatal("ctx を終わらせても整理が止まらない")
	}
}

// 切り離された rep があると、その記録は一覧に出ない。無くなったものとして意味検索のデータを消さないこと。
func TestRemoveUnusedSemanticCacheKeepsAllWhenRepIsDetached(t *testing.T) {
	s := newSemanticTestServer(t, true)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "メモ", semanticTestNow)
	s.addVectors("検索文", map[string]float64{"メモ": 0.9})
	cacheDir, err := semantic_search.CacheDir("admin")
	if err != nil {
		t.Fatal(err)
	}
	snapshot := func() map[string]string {
		t.Helper()
		entries, err := os.ReadDir(cacheDir)
		if err != nil {
			t.Fatal(err)
		}
		contents := map[string]string{}
		for _, entry := range entries {
			b, err := os.ReadFile(filepath.Join(cacheDir, entry.Name()))
			if err != nil {
				t.Fatal(err)
			}
			contents[entry.Name()] = string(b)
		}
		return contents
	}
	before := snapshot()
	// 記録の rep が1つも見えず、読み込みの失敗だけが残っている状態
	detached := &reps.GkillRepositories{}
	detached.AppendLoadFailure(reps.RepLoadFailure{RepName: "Kmemo", RepType: "kmemo"})
	if removed, err := semantic_search.RemoveUnused(t.Context(), "admin", detached); err != nil || removed != 0 {
		t.Fatalf("RemoveUnused = %d, %v; want 0, nil", removed, err)
	}
	if after := snapshot(); !maps.Equal(before, after) {
		t.Error("切り離されている間に、意味検索のデータか「使われていない」日付を書き換えている")
	}
	// 比べるため: 失敗が無ければ、同じ状態は「無くなった」とみなして日付が付く
	if _, err := semantic_search.RemoveUnused(t.Context(), "admin", &reps.GkillRepositories{}); err != nil {
		t.Fatal(err)
	}
	if after := snapshot(); maps.Equal(before, after) {
		t.Error("日付が付くはずの状態で何も変わらない（上の確認が意味を持たない）")
	}
}

// 画面からのキャッシュ削除（reload_repositories）の後は、整理の日付も一緒に消えていること。
func TestReloadRepositoriesClearsUnusedCacheLedger(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	repName := writableDirectoryRepName(t, tsURL, sessionID)
	writeUnusedThumb(t, repName)
	day0 := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC) // テストの固定時刻
	gkillAPI.removeUnusedCachesOfAllUsers(t.Context(), day0)

	resp := postJSON(t, tsURL+"/api/reload_repositories", &req_res.ReloadRepositoriesRequest{SessionID: sessionID, ClearThumbCache: true, LocaleName: "en"})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("reload_repositories status = %d", resp.StatusCode)
	}
	// 消した後に作り直されたものは、前の日付を引き継がない
	thumb := writeUnusedThumb(t, repName)
	device, err := gkillAPI.GetDevice()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := gkillAPI.GkillDAOManager.GetRepositories("admin", device); err != nil {
		t.Fatal(err)
	}
	reports, err := gkillAPI.GkillDAOManager.RemoveUnusedCaches(t.Context(), dao.UnusedCacheRequest{
		UserID: "admin", Device: device, Kinds: []dao.UnusedCacheKind{dao.UnusedCacheThumb},
		Options: unused_cache.Options{Now: day0.AddDate(0, 0, 60)},
	})
	if err != nil || len(reports) != 1 || reports[0].Result.NewlyUnused != 1 {
		t.Fatalf("消した後の整理 = %+v, %v", reports, err)
	}
	if _, err := os.Stat(thumb); err != nil {
		t.Error("作り直されたサムネイルが、前の日付のせいで消えた")
	}
}
