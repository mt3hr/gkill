package common

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/unused_cache"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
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
