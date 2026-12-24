package migration

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// userConfigDBName は記録の保存先（REPOSITORY）を持つ設定 DB のファイル名。
const userConfigDBName = "user_config.db"

// stepHomeRelativePaths は、ホームの中を絶対パスで指している保存先を "$GKILL_HOME/..." の形にする。
//
// 以前のアカウント作成は、展開済みの絶対パスを設定 DB に保存していた。そのバックアップを別のフォルダへ
// 復元して起動すると、復元した先ではなく元のホームのデータを読み書きする（ADR-0233）。
//
// 直すのは、この端末の設定のうち、いまのホームの中を指しているものだけ。ホームの外（利用者が選んだ保存先や、
// 復元してきた設定が指す元のホーム）は、どこを指すのが正しいか分からないので触らない。
//
// この手順だけは記録されたデータのバージョンを見る。絶対パスのままでも gkill は動くので、移行のあとに利用者が
// 設定画面で絶対パスを書いただけで、次の起動を拒否しないようにする。
var stepHomeRelativePaths = Step{
	From:          2,
	To:            3,
	Description:   "ホームの中を指している記録の保存先を、ホームの場所が変わっても使える書き方にする",
	DescriptionEn: "Rewrite repository locations inside the home so that they keep working when the home is moved or restored elsewhere",
	ConfigDBs:     []string{userConfigDBName, ServerConfigDBName},
	Needed: func(ctx context.Context, configDir string) (bool, error) {
		recorded, err := readDataVersion(ctx, filepath.Join(configDir, ServerConfigDBName))
		if err != nil {
			return false, err
		}
		if recorded != nil && *recorded >= 3 {
			return false, nil
		}
		changes, err := findHomePathChanges(ctx, configDir)
		return len(changes) != 0, err
	},
	Run: func(ctx context.Context, configDir string) error {
		changes, err := findHomePathChanges(ctx, configDir)
		if err != nil {
			return err
		}
		for _, change := range changes {
			err := runOnConfigDB(ctx, filepath.Join(configDir, change.dbName), func(ctx context.Context, db *sql.DB) error {
				_, err := db.ExecContext(ctx, change.updateSQL, change.args...)
				return err
			})
			if err != nil {
				return fmt.Errorf("error at rewrite home path in %s: %w", change.dbName, err)
			}
		}
		return nil
	},
}

// homePathChange は書き換える値の1つ。
type homePathChange struct {
	dbName    string
	updateSQL string
	args      []any
}

// findHomePathChanges は書き換える値を、DB を書き換えずに集める。
func findHomePathChanges(ctx context.Context, configDir string) ([]homePathChange, error) {
	homeDir := filepath.Dir(filepath.Clean(configDir))
	changes := []homePathChange{}
	device := ""

	_, err := checkConfigDB(ctx, filepath.Join(configDir, ServerConfigDBName), func(ctx context.Context, db *sql.DB) (bool, error) {
		exists, err := sqlite3impl.TableExists(ctx, db, "SERVER_CONFIG")
		if err != nil || !exists {
			return false, err
		}
		device, err = readEnabledDevice(ctx, db)
		if err != nil {
			return false, err
		}
		rows, err := queryStrings(ctx, db, `SELECT KEY, VALUE FROM SERVER_CONFIG WHERE DEVICE = ? AND KEY IN ('USER_DATA_DIRECTORY', 'TLS_CERT_FILE', 'TLS_KEY_FILE')`, 2, device)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			if path, ok := gkill_options.ToHomeVariablePath(homeDir, row[1]); ok {
				changes = append(changes, homePathChange{
					dbName:    ServerConfigDBName,
					updateSQL: `UPDATE SERVER_CONFIG SET VALUE = ? WHERE DEVICE = ? AND KEY = ?`,
					args:      []any{path, device, row[0]},
				})
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}

	_, err = checkConfigDB(ctx, filepath.Join(configDir, userConfigDBName), func(ctx context.Context, db *sql.DB) (bool, error) {
		exists, err := sqlite3impl.TableExists(ctx, db, "REPOSITORY")
		if err != nil || !exists {
			return false, err
		}
		rows, err := queryStrings(ctx, db, `SELECT ID, FILE FROM REPOSITORY WHERE DEVICE = ?`, 2, device)
		if err != nil {
			return false, err
		}
		for _, row := range rows {
			if path, ok := gkill_options.ToHomeVariablePath(homeDir, row[1]); ok {
				changes = append(changes, homePathChange{
					dbName:    userConfigDBName,
					updateSQL: `UPDATE REPOSITORY SET FILE = ? WHERE ID = ?`,
					args:      []any{path, row[0]},
				})
			}
		}
		return false, nil
	})
	if err != nil {
		return nil, err
	}
	return changes, nil
}

// readEnabledDevice は、SERVER_CONFIG からこの端末の名前を読む。無ければ空文字を返す。
func readEnabledDevice(ctx context.Context, db *sql.DB) (string, error) {
	rows, err := queryStrings(ctx, db, `SELECT DEVICE, VALUE FROM SERVER_CONFIG WHERE KEY = 'ENABLE_THIS_DEVICE'`, 2)
	if err != nil {
		return "", err
	}
	device := ""
	for _, row := range rows {
		if isTrueValue(row[1]) {
			device = row[0]
		}
	}
	return device, nil
}

// isTrueValue は、文字列として読んだ真偽値が真かを返す。書いた時期によって 1 / 1.0 / true のどれかで入っている。
func isTrueValue(value string) bool {
	return value == "1" || value == "1.0" || strings.EqualFold(value, "true")
}

// queryStrings は query の結果を、全部の列を文字列として読んで返す。NULL は空文字にする。
func queryStrings(ctx context.Context, db *sql.DB, query string, columns int, args ...any) ([][]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("error at query %s: %w", query, err)
	}
	defer func() { _ = rows.Close() }()
	result := [][]string{}
	for rows.Next() {
		values := make([]sql.NullString, columns)
		pointers := make([]any, columns)
		for i := range values {
			pointers[i] = &values[i]
		}
		if err := rows.Scan(pointers...); err != nil {
			return nil, fmt.Errorf("error at scan %s: %w", query, err)
		}
		row := make([]string, columns)
		for i, value := range values {
			row[i] = value.String
		}
		result = append(result, row)
	}
	return result, rows.Err()
}
