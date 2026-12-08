package migration

import (
	"context"
	"path/filepath"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
)

// stepAccountPasswordlessLocalLogin は account.db を 1.1.0 から 1.2.0 にする。
// 列 ALLOW_PASSWORDLESS_LOCAL_LOGIN（同じ PC からならパスワードなしでログインできる印。ADR-0715）を、
// 既定値 0（印なし）で足す。既存のアカウントは誰も印を持たないので、ログインの挙動は変わらない。
var stepAccountPasswordlessLocalLogin = Step{
	From:          1,
	To:            2,
	Description:   "アカウントに「同じ PC からならパスワードなし」の印の欄を足す（既定は印なし）",
	DescriptionEn: "Add the column for the mark \"no password from the same PC\" to accounts (no mark by default)",
	ConfigDBs:     []string{"account.db"},
	Needed: func(ctx context.Context, configDir string) (bool, error) {
		return checkConfigDB(ctx, filepath.Join(configDir, "account.db"), account.Account110To120Needed)
	},
	Run: func(ctx context.Context, configDir string) error {
		return runOnConfigDB(ctx, filepath.Join(configDir, "account.db"), account.MigrateAccount110To120)
	},
}
