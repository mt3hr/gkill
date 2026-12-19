package dao

// ホームのパスと利用者 ID に `#` や `%41` のような「SQLite の URI で意味を持つ文字」が入っていても、
// 設定 DB・rep の DB・キャッシュ DB をちょうどそのパスに作って開き、組み立てから検索まで通ること。
//
// DB は "file:" で始まる DSN（SQLite の URI）で開く。"file:" + パスの連結のままだと、`#` から先が捨てられて
// 切り詰めた別のパスの DB を開き（無ければ作り）、`%41` は文字にデコードされて開けなかった。
// ホームは Windows では C:\Users\〈ユーザー名〉で、Windows のユーザー名には `#` と `%` が使える。
// パスのエスケープの仕方そのものは dao/sqlite3impl の sqlite_file_uri_test.go が確かめる。ここでは rep を組み立てる入口の GetRepositories から確かめる。

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// setupHomeWithURISpecialChars は setupGitRepGlobTestOptions のホームを、名前に `#` と `%41` を含む子フォルダへ付け替える。
// 元の値は setupGitRepGlobTestOptions の Cleanup が戻す。返すのは (一時フォルダの根, ホーム)。
func setupHomeWithURISpecialChars(t *testing.T) (string, string) {
	t.Helper()
	root := setupGitRepGlobTestOptions(t)
	home := filepath.Join(root, "home#a%41b")
	t.Setenv("GKILL_HOME", home)
	gkill_options.GkillHomeDir = home
	gkill_options.SkillsDir = filepath.Join(home, "skills")
	gkill_options.ToolsDir = filepath.Join(home, "tools")
	gkill_options.LibDir = filepath.Join(home, "lib", "base_directory")
	gkill_options.CacheDir = filepath.Join(home, "caches")
	gkill_options.LogDir = filepath.Join(home, "logs")
	gkill_options.ConfigDir = filepath.Join(home, "configs")
	gkill_options.DataDirectoryDefault = filepath.Join(home, "datas")
	for _, dir := range []string{"configs", "datas", "caches", "logs", "plugins"} {
		if err := os.MkdirAll(filepath.Join(home, dir), 0o755); err != nil {
			t.Fatalf("MkdirAll %s failed: %v", dir, err)
		}
	}
	return root, home
}

func TestGetRepositoriesUnderHomeAndUserIDWithURISpecialChars(t *testing.T) {
	for _, cacheInMemory := range []bool{true, false} {
		name := "cache_off"
		if cacheInMemory {
			name = "cache_on"
		}
		t.Run(name, func(t *testing.T) {
			root, home := setupHomeWithURISpecialChars(t)
			gkill_options.IsCacheInMemory = cacheInMemory
			// 準備（setupGitRepGlobTestOptions）がルートに作ったものを記録しておき、後で増えたものだけを見る
			entriesBefore := map[string]bool{}
			if entries, err := os.ReadDir(root); err == nil {
				for _, entry := range entries {
					entriesBefore[entry.Name()] = true
				}
			}
			ctx := context.Background()

			manager, err := NewGkillDAOManager()
			if err != nil {
				t.Fatalf("NewGkillDAOManager failed: %v", err)
			}
			t.Cleanup(func() { _ = manager.Close() })

			userID := "testuser#b%41"
			device := "test_device"
			dataDir := filepath.Join(home, "datas", userID)
			if err := os.MkdirAll(dataDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			repositoryDefines := writeRepositoriesForTest(t, userID, device, dataDir)
			// rep 定義の File は glob で展開されるので、書き込み先の DB ファイルを先に置いておく（空のファイルは空の SQLite DB として開ける）
			for _, define := range repositoryDefines {
				if filepath.Ext(define.File) != ".db" {
					continue
				}
				if err := os.WriteFile(filepath.FromSlash(define.File), nil, 0o600); err != nil {
					t.Fatalf("WriteFile %s failed: %v", define.File, err)
				}
			}
			if _, err := manager.ConfigDAOs.RepositoryDAO.AddRepositories(ctx, repositoryDefines); err != nil {
				t.Fatalf("AddRepositories failed: %v", err)
			}

			repositories, err := manager.GetRepositories(userID, device)
			if err != nil {
				t.Fatalf("GetRepositories failed: %v", err)
			}
			if repositories.WriteKmemoRep == nil {
				t.Fatal("書き込み先 rep が組み立てられていない")
			}

			now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
			kmemo := reps.Kmemo{ID: "uri-special-kmemo", Content: "パスのエスケープ", RelatedTime: now, DataType: "kmemo",
				CreateTime: now, CreateApp: "test_app", CreateDevice: device, CreateUser: userID,
				UpdateTime: now, UpdateApp: "test_app", UpdateDevice: device, UpdateUser: userID}
			if err := repositories.WriteKmemoRep.AddKmemoInfo(ctx, kmemo); err != nil {
				t.Fatalf("AddKmemoInfo failed: %v", err)
			}
			if err := repositories.WriteThroughKmemoCache(ctx, kmemo); err != nil {
				t.Fatalf("WriteThroughKmemoCache failed: %v", err)
			}
			kyous, err := repositories.Reps.FindKyous(ctx, &find.FindQuery{OnlyLatestData: true})
			if err != nil {
				t.Fatalf("FindKyous failed: %v", err)
			}
			if len(kyous[kmemo.ID]) == 0 {
				t.Errorf("FindKyous が追加した記録 %s を返さない", kmemo.ID)
			}

			// 設定 DB と書き込み先の rep の DB が、ちょうどそのパスにあること
			for _, path := range []string{
				filepath.Join(home, "configs", "account.db"),
				filepath.Join(home, "configs", "user_config.db"),
				filepath.Join(dataDir, "Kmemo.db"),
			} {
				info, err := os.Stat(path)
				if err != nil {
					t.Errorf("%s にファイルが無い: %v", path, err)
					continue
				}
				if info.Size() == 0 {
					t.Errorf("%s が空のまま（別のパスの DB へ書いている）", path)
				}
			}
			// 切り詰めたパス（`#` より前の "home"）に DB を作っていないこと
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatalf("ReadDir failed: %v", err)
			}
			for _, entry := range entries {
				if !entriesBefore[entry.Name()] {
					t.Errorf("一時フォルダの根に余計なもの %q ができている（`#` から先を捨てたパスで DB を開いた）", entry.Name())
				}
			}
		})
	}
}
