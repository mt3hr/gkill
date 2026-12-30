package dao

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// UserDataDirIn はサーバ設定の USER_DATA_DIRECTORY（環境変数は未展開のまま）から、利用者のデータのフォルダを組み立てる。
// 利用者の Kmemo.db などがある場所（initializeNewUserReps が作るフォルダ）と同じ。
// userID がパスの1要素として使えない、または設定が空なら空を返す。
func UserDataDirIn(userDataDirectory string, userID string) string {
	if userDataDirectory == "" || !isSingleSafePathElement(userID) {
		return ""
	}
	return filepath.Join(filepath.Clean(os.ExpandEnv(userDataDirectory)), userID)
}

// UserDataDir は利用者のデータのフォルダを返す。サーバ設定を読めなければ、理由をログに残して空を返す。
// 使うのはプラグインを起動するときだけなので、覚えておかずに毎回読む（設定画面で変えた値がすぐ使われる）。
func (g *GkillDAOManager) UserDataDir(userID string) string {
	ctx := context.Background()
	if g.ConfigDAOs == nil || g.ConfigDAOs.ServerConfigDAO == nil {
		return ""
	}
	serverConfigs, err := g.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at get server configs for the user data directory", "error", fmt.Sprintf("%q", err))
		return ""
	}
	for _, serverConfig := range serverConfigs {
		if serverConfig.EnableThisDevice {
			return UserDataDirIn(serverConfig.UserDataDirectory, userID)
		}
	}
	return ""
}
