package dao

// LoadIDFRepOnly は generate_thumb_cache / generate_video_cache / clear_cache が立てる。
// 「IDF以外のrepを作らない」だけでなく、そこへ着くまでのスキャン
// （パターンの展開とディレクトリ作成）も飛ばせていないと意味がない。
// 展開は対象ディレクトリの列挙を伴うので、外付けストレージ上のrepでは1本あたり秒単位かかる。

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// LoadIDFRepOnlyが立っているとき、IDFのrepだけが読み込まれ、
// IDF以外のrep定義はパターンの展開もディレクトリ作成もされないこと。
func TestGetRepositoriesLoadIDFRepOnlySkipsBeforeExpandingPatterns(t *testing.T) {
	tmpDir := setupGitRepGlobTestOptions(t)
	ctx := context.Background()

	origLoadIDFRepOnly := gkill_options.LoadIDFRepOnly
	gkill_options.LoadIDFRepOnly = true
	t.Cleanup(func() { gkill_options.LoadIDFRepOnly = origLoadIDFRepOnly })

	manager, err := NewGkillDAOManager()
	if err != nil {
		t.Fatalf("NewGkillDAOManager failed: %v", err)
	}
	t.Cleanup(func() { _ = manager.Close() })

	userID := "test_user"
	device := "test_device"
	dataDir := filepath.Join(tmpDir, "datas", userID)
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}

	// 親ディレクトリが存在しないIDF以外のrep。
	// 引き上げた判定より後ろでos.MkdirAllが走ると、ここが作られてしまう。
	neverCreatedDir := filepath.Join(tmpDir, "never_created")
	repositoriesDefine := append(writeRepositoriesForTest(t, userID, device, dataDir), &user_config.Repository{
		ID:       "test_kmemo_not_loaded",
		UserID:   userID,
		Device:   device,
		Type:     "kmemo",
		File:     filepath.ToSlash(filepath.Join(neverCreatedDir, "Kmemo_x.db")),
		IsEnable: true,
	})
	if _, err := manager.ConfigDAOs.RepositoryDAO.AddRepositories(ctx, repositoriesDefine); err != nil {
		t.Fatalf("AddRepositories failed: %v", err)
	}

	repositories, err := manager.GetRepositories(userID, device)
	if err != nil {
		t.Fatalf("GetRepositories failed: %v", err)
	}

	if len(repositories.IDFKyouReps) != 1 {
		t.Errorf("IDFのrepは読み込まれるはず: got %d件", len(repositories.IDFKyouReps))
	}

	notLoaded := map[string]int{
		"KmemoReps":        len(repositories.KmemoReps),
		"KCReps":           len(repositories.KCReps),
		"URLogReps":        len(repositories.URLogReps),
		"TimeIsReps":       len(repositories.TimeIsReps),
		"MiReps":           len(repositories.MiReps),
		"NlogReps":         len(repositories.NlogReps),
		"LantanaReps":      len(repositories.LantanaReps),
		"TagReps":          len(repositories.TagReps),
		"TextReps":         len(repositories.TextReps),
		"NotificationReps": len(repositories.NotificationReps),
		"ReKyouReps":       len(repositories.ReKyouReps.ReKyouRepositories),
		"GPSLogReps":       len(repositories.GPSLogReps),
		"GitCommitLogReps": len(repositories.GitCommitLogReps),
	}
	for name, count := range notLoaded {
		if count != 0 {
			t.Errorf("LoadIDFRepOnlyなのに%sが読み込まれている: got %d件", name, count)
		}
	}

	if _, err := os.Stat(neverCreatedDir); err == nil {
		t.Errorf("IDF以外のrepの親ディレクトリが作られている: %s。判定がos.MkdirAllより後ろに戻っている", neverCreatedDir)
	}

	// プラグインの探索は1プラグインにつき1サブプロセスを起動する。
	// IDFのrepしか使わない経路では丸ごと不要で、実データではここが
	// GetRepositories の大半を占めていた。
	// PluginManager が作られていないことで、探索へ入っていないことを見る。
	if _, exist := manager.pluginManagers[userID]; exist {
		t.Error("LoadIDFRepOnlyなのにプラグインの探索へ入っている")
	}
	if len(repositories.PluginReps) != 0 {
		t.Errorf("LoadIDFRepOnlyなのにプラグインのrepが読み込まれている: got %d件", len(repositories.PluginReps))
	}
}

// LoadIDFRepOnlyがtrueのとき、GetRepositoriesは構築の最後のUpdateCacheを走らせないこと（ADR-0228）。
//
// そこでは自動IDFの全フォルダスキャンとメモリ上のキャッシュの全件作り直しが走るが、
// IDFだけのCLIはleaf（末端のrep）の索引DBを直接読むので使わない。外付けストレージのrepではスキャンだけで長く待たされていた。
// 「スキャンしていない」は、索引に入っていないファイルが索引に入らないままであることで見る。
// 対照として、LoadIDFRepOnlyでないときは同じ置き方で索引に入ることも確かめる（観測の仕方が正しいことの証明）。
func TestGetRepositoriesLoadIDFRepOnlySkipsUpdateCache(t *testing.T) {
	for _, tc := range []struct {
		name           string
		loadIDFRepOnly bool
		wantIndexed    int
	}{
		{name: "LoadIDFRepOnlyではスキャンしない", loadIDFRepOnly: true, wantIndexed: 0},
		{name: "対照: 通常の構築ではスキャンする", loadIDFRepOnly: false, wantIndexed: 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tmpDir := setupGitRepGlobTestOptions(t)
			ctx := context.Background()

			origLoadIDFRepOnly := gkill_options.LoadIDFRepOnly
			gkill_options.LoadIDFRepOnly = tc.loadIDFRepOnly
			t.Cleanup(func() { gkill_options.LoadIDFRepOnly = origLoadIDFRepOnly })

			manager, err := NewGkillDAOManager()
			if err != nil {
				t.Fatalf("NewGkillDAOManager failed: %v", err)
			}
			t.Cleanup(func() { _ = manager.Close() })

			userID := "test_user"
			device := "test_device"
			dataDir := filepath.Join(tmpDir, "datas", userID)
			if err := os.MkdirAll(dataDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}

			repositoriesDefine := writeRepositoriesForTest(t, userID, device, dataDir)
			filesDir := ""
			for _, rep := range repositoriesDefine {
				if rep.Type == "directory" {
					rep.IsExecuteIDFWhenReload = true
					filesDir = filepath.FromSlash(rep.File)
				}
			}
			if filesDir == "" {
				t.Fatal("テスト用のrep一式にdirectoryのrepが無い")
			}
			// まだ索引に入っていないファイル
			if err := os.WriteFile(filepath.Join(filesDir, "not_indexed_yet.txt"), []byte("x"), 0o600); err != nil {
				t.Fatalf("WriteFile failed: %v", err)
			}
			if _, err := manager.ConfigDAOs.RepositoryDAO.AddRepositories(ctx, repositoriesDefine); err != nil {
				t.Fatalf("AddRepositories failed: %v", err)
			}

			repositories, err := manager.GetRepositories(userID, device)
			if err != nil {
				t.Fatalf("GetRepositories failed: %v", err)
			}

			leafReps, err := repositories.IDFKyouReps.UnWrapTyped()
			if err != nil {
				t.Fatalf("UnWrapTyped failed: %v", err)
			}
			indexed := 0
			for _, leafRep := range leafReps {
				idfKyous, err := leafRep.FindIDFKyou(ctx, &find.FindQuery{})
				if err != nil {
					t.Fatalf("FindIDFKyou failed: %v", err)
				}
				indexed += len(idfKyous)
			}
			if indexed != tc.wantIndexed {
				t.Errorf("索引に入った件数: got %d, want %d", indexed, tc.wantIndexed)
			}
		})
	}
}
