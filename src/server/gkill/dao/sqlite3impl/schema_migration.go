package sqlite3impl

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// ErrMigrationRequired は、DAO が自分より古いバージョンのスキーマを開いたことを表す。
//
// DAO は開いた瞬間に移行しない。移行はサーバを止めた状態で `migrate` サブコマンドだけが、
// 先にバックアップを取ってから行う（dao/migration）。DAO を開いた瞬間に移行すると、
// バックアップの無いまま不可逆な変更（account 1.0.0→1.1.0 は全員のパスワードを無効化する）が
// 誰も見ていないところで走る。
// documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md
var ErrMigrationRequired = errors.New("データの形がこの gkill より古い。サーバを止めて migrate サブコマンドを実行すること")

// configDBReadOnlyDSNParams は移行が要るかを調べるだけのときの接続パラメータ。
// 調べるだけで DB を書き換えたり作ったりしないよう mode=ro にする。
const configDBReadOnlyDSNParams = "?_pragma=busy_timeout(6000)&mode=ro"

// OpenExistingDBReadOnly は既にある DB ファイルを読み取り専用で開く。
// 無ければ os.ErrNotExist を包んだエラーを返す（作らない）。
func OpenExistingDBReadOnly(filename string) (*sql.DB, error) {
	if err := RequireDBFile(filename); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", SQLiteFileURI(filename)+configDBReadOnlyDSNParams)
	if err != nil {
		return nil, fmt.Errorf("error at open database read only %s: %w", filename, err)
	}
	return db, nil
}

// OpenExistingConfigDBForMigration は既にある設定 DB を、移行のために書き込み可能で開く。
// 無ければ os.ErrNotExist を包んだエラーを返す（作らない）。
func OpenExistingConfigDBForMigration(filename string) (*sql.DB, error) {
	if err := RequireDBFile(filename); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", SQLiteFileURI(filename)+ConfigDBDSNParams+openExistingMode)
	if err != nil {
		return nil, fmt.Errorf("error at open database %s: %w", filename, err)
	}
	return db, nil
}

// TableExists は db に tableName のテーブルがあるかを返す。
func TableExists(ctx context.Context, db *sql.DB, tableName string) (bool, error) {
	count := 0
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE type = 'table' AND name = ?`, tableName).Scan(&count)
	if err != nil {
		return false, fmt.Errorf("error at check table existence %s: %w", tableName, err)
	}
	return count != 0, nil
}

// ReadMetaInfoValue は GKILL_META_INFO の key の値を返す。
// テーブルか行が無ければ found=false で、エラーにはしない（バージョン管理が入る前の DB はこの形）。
// テーブルを作らないので、読み取り専用の接続でも使える。
func ReadMetaInfoValue(ctx context.Context, db *sql.DB, key string) (value string, found bool, err error) {
	exists, err := TableExists(ctx, db, "GKILL_META_INFO")
	if err != nil {
		return "", false, err
	}
	if !exists {
		return "", false, nil
	}
	err = db.QueryRowContext(ctx, `SELECT VALUE FROM GKILL_META_INFO WHERE KEY = ?`, key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("error at get meta info %s: %w", key, err)
	}
	return value, true, nil
}

// WriteMetaInfoValue は GKILL_META_INFO に key の値を書く。テーブルが無ければ作る。
func WriteMetaInfoValue(ctx context.Context, db *sql.DB, key string, value string) error {
	createTableSQL := `
CREATE TABLE IF NOT EXISTS GKILL_META_INFO (
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(KEY)
);`
	gkill_log.LogSQL(ctx, createTableSQL)
	if _, err := db.ExecContext(ctx, createTableSQL); err != nil {
		return fmt.Errorf("error at create gkill meta info table: %w", err)
	}
	upsertSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO UPDATE SET VALUE = excluded.VALUE`
	gkill_log.LogSQLQuery(ctx, upsertSQL, []any{key, value})
	if _, err := db.ExecContext(ctx, upsertSQL, key, value); err != nil {
		return fmt.Errorf("error at write meta info %s: %w", key, err)
	}
	return nil
}

// CloseQuietly は移行と点検のための一時的な接続を閉じる。閉じる失敗は結果を変えないので返さず、Warn に残す
// （呼び出し元へ返らないエラーを Debug で出さない。ADR-1001）。
func CloseQuietly(db *sql.DB) {
	if err := db.Close(); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at close database", "error", fmt.Sprintf("%q", err))
	}
}
