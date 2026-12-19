package dao

// 利用者 ID に `-`・空白・`.`・日本語が入っていても、キャッシュ ON（本番のデフォルト）の GetRepositories が通り、
// 追加した記録が検索・ボード名一覧に出ること。
//
// キャッシュ rep の表名は "<利用者ID>_KMEMO" のように利用者 ID を含む。Windows インストーラーのクイックインストールは
// Windows のユーザー名をそのまま利用者 ID にするので、ユーザー名に `-` がある PC ではインストール直後の最初の画面から
// 「error at new cached mi rep: error at get board names sql: SQL logic error: near "-": syntax error」で
// 認証ミドルウェアの GetRepositories が失敗し、全 API が ERR000018（500）になっていた。
// 表名の引用そのものは dao/reps の table_name_quote_test.go が型ごとに確かめる。ここでは rep を組み立てる入口の GetRepositories から確かめる。

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

func TestGetRepositoriesAcceptsUserIDsThatNeedQuoting(t *testing.T) {
	// ファイル名にも使われるので、Windows のファイル名に使えない `"` はここでは使わない（dao/reps 側で見る）。
	userIDs := []string{"testuser-a", "testuser a", "testuser.a", "テストユーザーa"}
	for _, userID := range userIDs {
		t.Run(userID, func(t *testing.T) {
			tmpDir := setupGitRepGlobTestOptions(t)
			// setupGitRepGlobTestOptions はキャッシュを切るので、本番のデフォルト（ON）へ戻す（元の値はそちらの Cleanup が戻す）
			gkill_options.IsCacheInMemory = true
			ctx := context.Background()

			manager, err := NewGkillDAOManager()
			if err != nil {
				t.Fatalf("NewGkillDAOManager failed: %v", err)
			}
			t.Cleanup(func() { _ = manager.Close() })

			device := "test_device"
			dataDir := filepath.Join(tmpDir, "datas", userID)
			if err := os.MkdirAll(dataDir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}
			repositoryDefines := writeRepositoriesForTest(t, userID, device, dataDir)
			// rep 定義の File は glob で展開されるので、ファイルが無い rep は読まれず書き込み先も nil のまま。
			// インストーラーの setup と同じく、書き込み先の DB ファイルを先に置いておく（空のファイルは空の SQLite DB として開ける）。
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
				t.Fatalf("GetRepositories failed（利用者 ID %q）: %v", userID, err)
			}
			if repositories.CachedReps.Kmemo == nil || repositories.CachedReps.Mi == nil {
				t.Fatal("キャッシュ rep が組み立てられていない（キャッシュ OFF で走っている）")
			}
			if repositories.WriteKmemoRep == nil || repositories.WriteMiRep == nil {
				t.Fatal("書き込み先 rep が組み立てられていない")
			}
			now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local)
			kmemo := reps.Kmemo{ID: "quoted-user-kmemo", Content: "表名の引用", RelatedTime: now, DataType: "kmemo",
				CreateTime: now, CreateApp: "test_app", CreateDevice: device, CreateUser: userID,
				UpdateTime: now, UpdateApp: "test_app", UpdateDevice: device, UpdateUser: userID}
			if err := repositories.WriteKmemoRep.AddKmemoInfo(ctx, kmemo); err != nil {
				t.Fatalf("AddKmemoInfo failed: %v", err)
			}
			if err := repositories.WriteThroughKmemoCache(ctx, kmemo); err != nil {
				t.Fatalf("WriteThroughKmemoCache failed: %v", err)
			}
			mi := reps.Mi{ID: "quoted-user-mi", Title: "表名の引用", DataType: "mi", BoardName: "BoardA",
				CreateTime: now, CreateApp: "test_app", CreateDevice: device, CreateUser: userID,
				UpdateTime: now, UpdateApp: "test_app", UpdateDevice: device, UpdateUser: userID}
			if err := repositories.WriteMiRep.AddMiInfo(ctx, mi); err != nil {
				t.Fatalf("AddMiInfo failed: %v", err)
			}
			if err := repositories.WriteThroughMiCache(ctx, mi); err != nil {
				t.Fatalf("WriteThroughMiCache failed: %v", err)
			}

			// 最新版だけを引くデフォルトの検索（GenerateFindSQLCommon の相関サブクエリに表名が入る）
			query := &find.FindQuery{OnlyLatestData: true,
				IncludeCreateMi: true, IncludeCheckMi: true, IncludeLimitMi: true, IncludeStartMi: true, IncludeEndMi: true}
			kyous, err := repositories.Reps.FindKyous(ctx, query)
			if err != nil {
				t.Fatalf("FindKyous failed（利用者 ID %q）: %v", userID, err)
			}
			for _, id := range []string{kmemo.ID, mi.ID} {
				if len(kyous[id]) == 0 {
					t.Errorf("FindKyous が追加した記録 %s を返さない", id)
				}
			}

			boardNames, err := repositories.MiReps.GetBoardNames(ctx)
			if err != nil {
				t.Fatalf("GetBoardNames failed（利用者 ID %q）: %v", userID, err)
			}
			if !slices.Contains(boardNames, mi.BoardName) {
				t.Errorf("GetBoardNames = %v, want %q を含む", boardNames, mi.BoardName)
			}

			if err := repositories.UpdateCache(ctx); err != nil {
				t.Fatalf("UpdateCache failed（利用者 ID %q）: %v", userID, err)
			}
			kyous, err = repositories.Reps.FindKyous(ctx, query)
			if err != nil {
				t.Fatalf("FindKyous after UpdateCache failed（利用者 ID %q）: %v", userID, err)
			}
			if len(kyous[kmemo.ID]) == 0 {
				t.Errorf("UpdateCache の後に FindKyous が追加した記録 %s を返さない", kmemo.ID)
			}
		})
	}
}
