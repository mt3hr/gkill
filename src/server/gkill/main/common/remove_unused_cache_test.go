package common

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/spf13/cobra"
)

// 引数が足りない・未対応の種類のときは、利用者のデータを開かずに使い方を出すこと。
func TestRemoveUnusedCacheCmdRejectsArgsBeforeInit(t *testing.T) {
	orig := gkillServerAPI
	gkillServerAPI = nil
	t.Cleanup(func() { gkillServerAPI = orig })
	origLoadIDFRepOnly := gkill_options.LoadIDFRepOnly
	t.Cleanup(func() { gkill_options.LoadIDFRepOnly = origLoadIDFRepOnly })
	RemoveUnusedCacheCmd.SetOut(&bytes.Buffer{})
	RemoveUnusedCacheCmd.SetErr(&bytes.Buffer{})
	t.Cleanup(func() { RemoveUnusedCacheCmd.SetOut(nil); RemoveUnusedCacheCmd.SetErr(nil) })
	for _, args := range [][]string{{}, {"all"}, {"semantic", "testuser"}, {"source_archive", "testuser"}} {
		if err := RemoveUnusedCacheCmd.RunE(RemoveUnusedCacheCmd, args); err != nil {
			t.Errorf("args=%v: %v", args, err)
		}
		if gkillServerAPI != nil {
			t.Fatalf("args=%v: 使い方を出すだけのはずが、初期化まで進んだ", args)
		}
	}
	if RemoveUnusedCacheCmd.Flags().Lookup("dry_run") == nil {
		t.Error("--dry_run が無い")
	}
}

func TestPrintUnusedCacheReports(t *testing.T) {
	reports := []dao.UnusedCacheReport{{Kind: dao.UnusedCacheThumb, Result: unused_cache.Result{Checked: 9, InUse: 1, NewlyUnused: 2, Waiting: 3, Deleted: 3, DeletedBytes: 300}}} // テスト用の値
	out := &bytes.Buffer{}
	printUnusedCacheReports(out, "testuser", reports, true)
	if got := out.String(); !strings.HasPrefix(got, "(dry run) thumb user id = testuser:") || !strings.Contains(got, "削除 3 (300 バイト)") {
		t.Errorf("出力 = %q", got)
	}
}

// 整理の途中でほかの処理がロックを持っていても、一括生成の結果は変わらず、clear_cache も終わること。
func TestUnusedCacheLockDoesNotBlockOthers(t *testing.T) {
	home := t.TempDir()
	origCacheDir := gkill_options.CacheDir
	gkill_options.CacheDir = filepath.Join(home, "caches")
	t.Cleanup(func() { gkill_options.CacheDir = origCacheDir })
	cache := filepath.Join(gkill_options.CacheDir, "plugin_cache", "testuser", "example")
	if err := os.MkdirAll(cache, os.ModePerm); err != nil {
		t.Fatal(err)
	}
	unlock, err := unused_cache.Lock(gkill_options.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if _, err := unused_cache.Lock(gkill_options.CacheDir); !errors.Is(err, unused_cache.ErrLocked) {
		t.Fatalf("2つ目のロック = %v; want ErrLocked", err)
	}
	startedAt := time.Now()
	if err := ClearPluginCache("testuser"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(cache); !os.IsNotExist(err) {
		t.Error("ロックを取れないと clear_cache が消さない")
	}
	if elapsed := time.Since(startedAt); elapsed > 30*time.Second {
		t.Errorf("待ちすぎ: %v", elapsed)
	}
}

// newHomeForCacheCommand は、一時フォルダを gkill のホームにし、admin と userIDs のアカウントを作る。
// どの利用者にも、もう無いプラグインのキャッシュを1つ置く。
func newHomeForCacheCommand(t *testing.T, userIDs ...string) {
	t.Helper()
	// t.TempDir ではなく os.MkdirTemp なのは、SQLite のハンドルが残ると Windows で自動削除が失敗するため（newTestConfigDir と同じ）
	home, err := os.MkdirTemp("", "gkill_cache_command_test_*")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("GKILL_HOME", home)
	for option, value := range map[*string]string{
		&gkill_options.GkillHomeDir: home, &gkill_options.CacheDir: filepath.Join(home, "caches"), &gkill_options.LogDir: filepath.Join(home, "logs"),
		&gkill_options.ConfigDir: filepath.Join(home, "configs"), &gkill_options.DataDirectoryDefault: "$GKILL_HOME/datas",
		&gkill_options.SkillsDir: filepath.Join(home, "skills"), &gkill_options.ToolsDir: filepath.Join(home, "tools"),
	} {
		orig := *option
		*option = value
		t.Cleanup(func() { *option = orig })
	}
	origAPI, origLoadIDFRepOnly, origDryRun := gkillServerAPI, gkill_options.LoadIDFRepOnly, removeUnusedCacheDryRun
	t.Cleanup(func() {
		gkillServerAPI, gkill_options.LoadIDFRepOnly, removeUnusedCacheDryRun = origAPI, origLoadIDFRepOnly, origDryRun
	})

	if err := os.MkdirAll(gkill_options.ConfigDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InitGkillServerAPI(); err != nil {
		t.Fatal(err)
	}
	for _, userID := range userIDs {
		if _, err := gkillServerAPI.GkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(t.Context(), &account.Account{UserID: userID, IsEnable: true}); err != nil {
			t.Fatal(err)
		}
	}
	if err := gkillServerAPI.Close(); err != nil {
		t.Fatal(err)
	}
	for _, userID := range append([]string{"admin"}, userIDs...) {
		cache := filepath.Join(gkill_options.CacheDir, dao.PluginCacheDirName, userID, "removed_plugin", "cache.db")
		if err := errors.Join(os.MkdirAll(filepath.Dir(cache), 0o755), os.WriteFile(cache, []byte("x"), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

// runCacheCommand は、コマンドを1回実行して、終了コードになるエラーを返す。
func runCacheCommand(t *testing.T, cmd *cobra.Command, args ...string) error {
	t.Helper()
	cmd.SetContext(t.Context())
	defer cmd.SetContext(context.Background())
	err := cmd.RunE(cmd, args)
	if closeErr := gkillServerAPI.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	return err
}

// usersWithUnusedDate は、使われていないプラグインのキャッシュに日付が付いた利用者を返す。
func usersWithUnusedDate(t *testing.T) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(gkill_options.CacheDir, dao.PluginCacheDirName, "*", ".gkill_unused_cache"))
	if err != nil {
		t.Fatal(err)
	}
	userIDs := []string{}
	for _, path := range paths {
		userIDs = append(userIDs, filepath.Base(filepath.Dir(path)))
	}
	slices.Sort(userIDs)
	return userIDs
}

func TestRemoveUnusedCacheCmdRunsForEveryUser(t *testing.T) {
	newHomeForCacheCommand(t, "testuser1", "testuser2")

	// --dry_run は数えるだけで、日付も書かない
	removeUnusedCacheDryRun = true
	if err := runCacheCommand(t, RemoveUnusedCacheCmd, "all", "all"); err != nil {
		t.Fatal(err)
	}
	if got := usersWithUnusedDate(t); len(got) != 0 {
		t.Errorf("--dry_run なのに日付を書いた: %v", got)
	}
	removeUnusedCacheDryRun = false

	// 1人が失敗しても残りの利用者は続け、失敗は終了コードに出す
	err := runCacheCommand(t, RemoveUnusedCacheCmd, "plugin", "testuser_unknown", "testuser2")
	if err == nil || !strings.Contains(err.Error(), "testuser_unknown") || strings.Contains(err.Error(), "testuser2") {
		t.Errorf("存在しない利用者を含むとき = %v", err)
	}
	if got := usersWithUnusedDate(t); !slices.Equal(got, []string{"testuser2"}) {
		t.Errorf("日付が付いた利用者 = %v, want 指定した testuser2 だけ", got)
	}

	if err := runCacheCommand(t, RemoveUnusedCacheCmd, "plugin", "all"); err != nil {
		t.Fatal(err)
	}
	if got := usersWithUnusedDate(t); !slices.Equal(got, []string{"admin", "testuser1", "testuser2"}) {
		t.Errorf("all で日付が付いた利用者 = %v, want 全員", got)
	}
	for _, userID := range []string{"admin", "testuser1", "testuser2"} {
		if _, err := os.Stat(filepath.Join(gkill_options.CacheDir, dao.PluginCacheDirName, userID, "removed_plugin", "cache.db")); err != nil {
			t.Errorf("使われていないと分かった日に消している: %v", err)
		}
	}
}

// ほかの処理が整理している間は、整理だけを頼んだコマンドは失敗を伝え、一括生成は成功のまま終わること。
func TestUnusedCacheLockDoesNotFailGenerate(t *testing.T) {
	newHomeForCacheCommand(t)
	unlock, err := unused_cache.Lock(gkill_options.CacheDir)
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	if err := runCacheCommand(t, RemoveUnusedCacheCmd, "plugin", "admin"); !errors.Is(err, unused_cache.ErrLocked) {
		t.Errorf("remove_unused_cache = %v, want %v", err, unused_cache.ErrLocked)
	}
	for _, cmd := range []*cobra.Command{GenerateThumbCacheCmd, GenerateVideoCacheCmd} {
		if err := runCacheCommand(t, cmd, "admin"); err != nil {
			t.Errorf("%s = %v, want 成功", cmd.Name(), err)
		}
	}
}
