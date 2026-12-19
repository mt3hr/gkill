package migration

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// stepMoveDAOAutoMigrations は、データのバージョンを記録する仕組みより前に DAO のコンストラクタが
// 開いた瞬間に知らせずに実行していた2つの移行を、migrate の手順として持つ。
//
//   - account.db 1.0.0→1.1.0: 無塩 SHA-256 のパスワードを無効化し、リセットトークンを発行し直す（不可逆）
//   - share_kyou_info.db 1.0.0→1.1.0: 保存済みの旧形式 FindQuery JSON を新形式へ書き換える
//
// どちらも既に移行済みのホーム（バージョン管理が入る前の gkill で一度でも開いたもの）では、やることが無い。
var stepMoveDAOAutoMigrations = Step{
	From:          0,
	To:            1,
	Description:   "アカウント（パスワードの保存方式）と共有設定（検索条件の JSON）を現在のデータ形式に変換する",
	DescriptionEn: "Bring accounts (how passwords are stored) and share settings (search condition JSON) to the current form",
	ConfigDBs:     []string{"account.db", "share_kyou_info.db"},
	Needed: func(ctx context.Context, configDir string) (bool, error) {
		accountNeeded, err := checkConfigDB(ctx, filepath.Join(configDir, "account.db"), account.Account100To110Needed)
		if err != nil || accountNeeded {
			return accountNeeded, err
		}
		return checkConfigDB(ctx, filepath.Join(configDir, "share_kyou_info.db"), share_kyou_info.ShareKyouInfoSchemaMigrationNeeded)
	},
	Run: func(ctx context.Context, configDir string) error {
		if err := runOnConfigDB(ctx, filepath.Join(configDir, "account.db"), account.MigrateAccount100To110); err != nil {
			return err
		}
		return runOnConfigDB(ctx, filepath.Join(configDir, "share_kyou_info.db"), share_kyou_info.MigrateShareKyouInfoSchemaToCurrent)
	},
}

// checkConfigDB は設定 DB を読み取り専用で開いて check を呼ぶ。ファイルが無ければやることは無い。
func checkConfigDB(ctx context.Context, filename string, check func(context.Context, *sql.DB) (bool, error)) (bool, error) {
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer sqlite3impl.CloseQuietly(db)
	return check(ctx, db)
}

// runOnConfigDB は設定 DB を書き込み可能で開いて run を呼ぶ。ファイルが無ければ何もしない（作らない）。
func runOnConfigDB(ctx context.Context, filename string, run func(context.Context, *sql.DB) error) error {
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer sqlite3impl.CloseQuietly(db)
	return run(ctx, db)
}
