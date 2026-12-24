package migration

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// WriteFilesOutsideHome は、この端末の記録の書き込み先のうち、ホームの外を指しているものを重複なしで名前順に返す。
//
// 別の場所へ復元したバックアップの設定が元のホームを指したままだと、試しに書いた記録が元のデータへ入る。
// 移行の手順はホームの外のパスを書き換えないので（stepHomeRelativePaths）、migrate が知らせるのに使う（ADR-0233）。
// 数える条件は、サーバの起動時の注意（main/common の writeRepositoryFilesOutsideHome）と同じ。
// 設定 DB は読み取り専用で開く。無ければ空を返す（作らない）。
func WriteFilesOutsideHome(ctx context.Context, configDir string) ([]string, error) {
	homeDir := filepath.Dir(filepath.Clean(configDir))
	device := ""
	_, err := checkConfigDB(ctx, filepath.Join(configDir, ServerConfigDBName), func(ctx context.Context, db *sql.DB) (bool, error) {
		exists, err := sqlite3impl.TableExists(ctx, db, "SERVER_CONFIG")
		if err != nil || !exists {
			return false, err
		}
		device, err = readEnabledDevice(ctx, db)
		return false, err
	})
	if err != nil {
		return nil, err
	}

	files := []string{}
	_, err = checkConfigDB(ctx, filepath.Join(configDir, userConfigDBName), func(ctx context.Context, db *sql.DB) (bool, error) {
		exists, err := sqlite3impl.TableExists(ctx, db, "REPOSITORY")
		if err != nil || !exists {
			return false, err
		}
		rows, err := queryStrings(ctx, db, `SELECT FILE, IS_ENABLE, USE_TO_WRITE FROM REPOSITORY WHERE DEVICE = ?`, 3, device)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			if isTrueValue(row[1]) && isTrueValue(row[2]) && !gkill_options.IsUnderHome(homeDir, row[0]) {
				files = append(files, row[0])
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	slices.Sort(files)
	return slices.Compact(files), nil
}
