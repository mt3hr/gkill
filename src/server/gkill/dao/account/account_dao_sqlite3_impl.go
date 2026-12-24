package account

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

// 1.1.0でPASSWORD_SHA256をPASSWORD_HASH (Argon2idのPHC文字列) に置き換え、
// PASSWORD_RESET_TOKEN_EXPIRATIONを追加した。
// 1.2.0でALLOW_PASSWORDLESS_LOCAL_LOGIN（同じ PC からならパスワード不要のフラグ。ADR-0715）を追加した。
// バージョンを上げたら、移行の手順を dao/migration に足すこと（DAO を開いた瞬間には移行しない。ADR-0224）。
const CURRENT_SCHEMA_VERSION_ACCOUNT_DAO = "1.2.0"

// accountSchemaVersion110 / accountSchemaVersion100 は移行の手順が書く・見る過去のバージョン。
// 手順は「次のバージョン」を書く。CURRENT を書くと、途中の手順を飛ばした形を現行バージョンと記録してしまう。
const (
	accountSchemaVersion100 = "1.0.0"
	accountSchemaVersion110 = "1.1.0"
)

// formatPasswordResetTokenExpiration はリセットトークンの期限をDBに入れる形に変換する。
// 未設定のときはNULLを入れる。
func formatPasswordResetTokenExpiration(expiration *time.Time) any {
	if expiration == nil {
		return nil
	}
	return expiration.Format(sqlite3impl.TimeLayout)
}

type accountDAOSQLite3Impl struct {
	filename string
	db       *sql.DB
	m        *sync.RWMutex
}

func NewAccountDAOSQLite3Impl(ctx context.Context, filename string) (AccountDAO, error) {
	var err error
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filename)+sqlite3impl.ConfigDBDSNParams)
	if err != nil {
		err = fmt.Errorf("error at open database %s: %w", filename, err)
		return nil, err
	}
	sqlite3impl.KeepConfigDBConnections(db)

	if isOld, oldVerDAO, err := checkAndResolveDataSchemaAccountDAO(ctx, db); err != nil {
		// 移行が要る（ErrMigrationRequired）ときも含め、開いた接続を残さない
		sqlite3impl.CloseQuietly(db)
		return nil, err
	} else if isOld {
		if oldVerDAO != nil {
			return oldVerDAO, nil
		} else {
			err = fmt.Errorf("error at load database schema %s", filename)
			return nil, err
		}
	}

	if gkill_options.Optimize {
		err = sqlite3impl.DeleteAllIndex(db)
		if err != nil {
			err = fmt.Errorf("error at delete all index %w", err)
			return nil, err
		}
	}

	// PASSWORD_HASHにはArgon2idのPHC文字列が入る (password_hash.go を参照)。
	// 旧スキーマのPASSWORD_SHA256は無塩SHA-256をそのまま保持していたが、
	// スキーマ1.1.0への移行でカラム名を変えたうえで全アカウントのパスワードを無効化している。
	sql := `
CREATE TABLE IF NOT EXISTS "ACCOUNT" (
  USER_ID PRIMARY KEY NOT NULL,
  PASSWORD_HASH,
  IS_ADMIN NOT NULL,
  IS_ENABLE NOT NULL,
  PASSWORD_RESET_TOKEN,
  PASSWORD_RESET_TOKEN_EXPIRATION,
  ALLOW_PASSWORDLESS_LOCAL_LOGIN NOT NULL DEFAULT 0
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create ACCOUNT table statement %s: %w", filename, err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create ACCOUNT table to %s: %w", filename, err)
		return nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_ACCOUNT ON ACCOUNT (USER_ID);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create ACCOUNT index statement %s: %w", filename, err)
		return nil, err
	}
	defer func() {
		err := indexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogIndexSQL(ctx, indexSQL)
	_, err = indexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create ACCOUNT index to %s: %w", filename, err)
		return nil, err
	}

	if gkill_options.Optimize {
		err = sqlite3impl.Optimize(db)
		if err != nil {
			err = fmt.Errorf("error at optimize db %w", err)
			return nil, err
		}
	}

	accountDAO := &accountDAOSQLite3Impl{
		filename: filename,
		db:       db,
		m:        &sync.RWMutex{},
	}
	return accountDAO, nil
}
func (a *accountDAOSQLite3Impl) GetAllAccounts(ctx context.Context) ([]*Account, error) {
	a.m.RLock()
	defer a.m.RUnlock()
	sql := `
SELECT
  USER_ID,
  PASSWORD_HASH,
  IS_ADMIN,
  IS_ENABLE,
  PASSWORD_RESET_TOKEN,
  PASSWORD_RESET_TOKEN_EXPIRATION,
  ALLOW_PASSWORDLESS_LOCAL_LOGIN
FROM ACCOUNT
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all accounts sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	accounts := []*Account{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			account := &Account{}
			var resetTokenExpirationStr *string
			err = rows.Scan(
				&account.UserID,
				&account.PasswordHash,
				&account.IsAdmin,
				&account.IsEnable,
				&account.PasswordResetToken,
				&resetTokenExpirationStr,
				&account.AllowPasswordlessLocalLogin,
			)
			if err != nil {
				err = fmt.Errorf("error at scan account: %w", err)
				return nil, err
			}
			if resetTokenExpirationStr != nil && *resetTokenExpirationStr != "" {
				resetTokenExpiration, err := time.Parse(sqlite3impl.TimeLayout, *resetTokenExpirationStr)
				if err != nil {
					err = fmt.Errorf("error at parse password reset token expiration %s at %s in ACCOUNT: %w", *resetTokenExpirationStr, account.UserID, err)
					return nil, err
				}
				account.PasswordResetTokenExpiration = &resetTokenExpiration
			}
			accounts = append(accounts, account)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return accounts, nil
}
func (a *accountDAOSQLite3Impl) GetAccount(ctx context.Context, userID string) (*Account, error) {
	a.m.RLock()
	defer a.m.RUnlock()
	sql := `
SELECT
  USER_ID,
  PASSWORD_HASH,
  IS_ADMIN,
  IS_ENABLE,
  PASSWORD_RESET_TOKEN,
  PASSWORD_RESET_TOKEN_EXPIRATION,
  ALLOW_PASSWORDLESS_LOCAL_LOGIN
FROM ACCOUNT
WHERE USER_ID = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get account sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		userID,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	accounts := []*Account{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			account := &Account{}
			var resetTokenExpirationStr *string
			err = rows.Scan(
				&account.UserID,
				&account.PasswordHash,
				&account.IsAdmin,
				&account.IsEnable,
				&account.PasswordResetToken,
				&resetTokenExpirationStr,
				&account.AllowPasswordlessLocalLogin,
			)
			if err != nil {
				err = fmt.Errorf("error at scan account: %w", err)
				return nil, err
			}
			if resetTokenExpirationStr != nil && *resetTokenExpirationStr != "" {
				resetTokenExpiration, err := time.Parse(sqlite3impl.TimeLayout, *resetTokenExpirationStr)
				if err != nil {
					err = fmt.Errorf("error at parse password reset token expiration %s at %s in ACCOUNT: %w", *resetTokenExpirationStr, account.UserID, err)
					return nil, err
				}
				account.PasswordResetTokenExpiration = &resetTokenExpiration
			}
			accounts = append(accounts, account)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(accounts) == 0 {
		return nil, nil
	} else if len(accounts) == 1 {
		return accounts[0], nil
	}
	return nil, fmt.Errorf("複数のアカウントが見つかりました。%s", userID)
}
func (a *accountDAOSQLite3Impl) AddAccount(ctx context.Context, account *Account) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
INSERT INTO ACCOUNT (
  USER_ID,
  PASSWORD_HASH,
  IS_ADMIN,
  IS_ENABLE,
  PASSWORD_RESET_TOKEN,
  PASSWORD_RESET_TOKEN_EXPIRATION,
  ALLOW_PASSWORDLESS_LOCAL_LOGIN
)
VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add account sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		account.UserID,
		account.PasswordHash,
		account.IsAdmin,
		account.IsEnable,
		account.PasswordResetToken,
		formatPasswordResetTokenExpiration(account.PasswordResetTokenExpiration),
		account.AllowPasswordlessLocalLogin,
	}
	// パスワードハッシュ・リセットトークンはログに出さない
	queryArgsForLog := []any{
		account.UserID,
		"***",
		account.IsAdmin,
		account.IsEnable,
		"***",
		formatPasswordResetTokenExpiration(account.PasswordResetTokenExpiration),
		account.AllowPasswordlessLocalLogin,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
	_, err = stmt.ExecContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}
func (a *accountDAOSQLite3Impl) UpdateAccount(ctx context.Context, account *Account) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
UPDATE ACCOUNT SET
  USER_ID = ?,
  PASSWORD_HASH = ?,
  IS_ADMIN = ?,
  IS_ENABLE = ?,
  PASSWORD_RESET_TOKEN = ?,
  PASSWORD_RESET_TOKEN_EXPIRATION = ?,
  ALLOW_PASSWORDLESS_LOCAL_LOGIN = ?
WHERE USER_ID = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at update account sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		account.UserID,
		account.PasswordHash,
		account.IsAdmin,
		account.IsEnable,
		account.PasswordResetToken,
		formatPasswordResetTokenExpiration(account.PasswordResetTokenExpiration),
		account.AllowPasswordlessLocalLogin,
		account.UserID,
	}
	// パスワードハッシュ・リセットトークンはログに出さない
	queryArgsForLog := []any{
		account.UserID,
		"***",
		account.IsAdmin,
		account.IsEnable,
		"***",
		formatPasswordResetTokenExpiration(account.PasswordResetTokenExpiration),
		account.AllowPasswordlessLocalLogin,
		account.UserID,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgsForLog)
	_, err = stmt.ExecContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}
func (a *accountDAOSQLite3Impl) DeleteAccount(ctx context.Context, userID string) (bool, error) {
	a.m.Lock()
	defer a.m.Unlock()
	sql := `
DELETE FROM ACCOUNT
WHERE USER_ID = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := a.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete account sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()
	queryArgs := []any{
		userID,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (a *accountDAOSQLite3Impl) Close(ctx context.Context) error {
	a.m.Lock()
	defer a.m.Unlock()
	return a.db.Close()
}

func checkAndResolveDataSchemaAccountDAO(ctx context.Context, db *sql.DB) (isOld bool, oldVerDAO AccountDAO, err error) {
	schemaVersionKey := "SCHEMA_VERSION_ACCOUNT"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_ACCOUNT_DAO

	// テーブルとインデックスがなければ作る
	createTableSQL := `
CREATE TABLE IF NOT EXISTS GKILL_META_INFO (
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(KEY)
);`
	gkill_log.LogSQL(ctx, createTableSQL)
	stmt, err := db.PrepareContext(ctx, createTableSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, createTableSQL)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table: %w", err)
		return false, nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_GKILL_META_INFO ON GKILL_META_INFO (KEY);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := indexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogIndexSQL(ctx, indexSQL)
	_, err = indexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index: %w", err)
		return false, nil, err
	}

	// スキーマのバージョンを取得する
	selectSchemaVersionSQL := `
SELECT 
  VALUE
FROM GKILL_META_INFO
WHERE KEY = ?
`
	gkill_log.LogSQL(ctx, selectSchemaVersionSQL)
	selectSchemaVersionStmt, err := db.PrepareContext(ctx, selectSchemaVersionSQL)
	if err != nil {
		err = fmt.Errorf("error at get schema version sql: %w", err)
		return false, nil, err
	}
	defer func() {
		err := selectSchemaVersionStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()
	dbSchemaVersion := ""
	queryArgs := []any{schemaVersionKey}
	gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
	err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
	if err != nil {
		// データがなかったら今のバージョンをいれる。
		// ただし GKILL_META_INFO 自体が無かった時代のDBがあるので、
		// 「行が無い＝新規DB」と決めつけずに実際のテーブルの形を見る。
		// 決めつけると、旧スキーマのまま現行バージョンと記録してしまい、
		// 以降 PASSWORD_HASH を参照する全クエリが
		// 「no such column」で失敗し続ける（移行も二度と走らない）。
		if errors.Is(err, sql.ErrNoRows) {
			hasOldPasswordColumn, columnErr := columnExists(ctx, db, "ACCOUNT", "PASSWORD_SHA256")
			if columnErr != nil {
				return false, nil, columnErr
			}
			if hasOldPasswordColumn {
				// バージョン行が無いだけの 1.0.0 のDB。ここでは移行しない（migrate サブコマンドの仕事。ADR-0224）
				return true, nil, fmt.Errorf("account.db はスキーマ 1.0.0（バージョンの行なし）: %w", sqlite3impl.ErrMigrationRequired)
			}
			lacksNewColumn, columnErr := accountTableLacksPasswordlessColumn(ctx, db)
			if columnErr != nil {
				return false, nil, columnErr
			}
			if lacksNewColumn {
				// 表はあるが 1.2.0 の列が無い（バージョンの行が無いだけの 1.1.0 相当）。ここでは移行しない
				return true, nil, fmt.Errorf("account.db はスキーマ 1.1.0 相当（バージョンの行なし）: %w", sqlite3impl.ErrMigrationRequired)
			}

			// 同じ新規の DB を別の接続（起動を待つ setup、同時に起動した別のプロセスなど）が同時に開くと、
			// どちらも「行が無い」と読んで書きに来る。後から来た側を UNIQUE 違反で失敗させず、下で読み直す（ADR-0225）
			insertCurrentVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO NOTHING`
			gkill_log.LogSQL(ctx, insertCurrentVersionSQL)
			insertCurrentVersionStmt, err := db.PrepareContext(ctx, insertCurrentVersionSQL)
			if err != nil {
				err = fmt.Errorf("error at prepare insert schema version sql: %w", err)
				return false, nil, err
			}
			defer func() {
				err := insertCurrentVersionStmt.Close()
				if err != nil {
					slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
				}
			}()
			queryArgs := []any{schemaVersionKey, currentSchemaVersion}
			gkill_log.LogSQLQuery(ctx, insertCurrentVersionSQL, queryArgs)
			_, err = insertCurrentVersionStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at exec insert schema version sql: %w", err)
				return false, nil, err
			}

			queryArgs = []any{schemaVersionKey}
			gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
			err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				return false, nil, err
			}
		} else {
			err = fmt.Errorf("error at query :%w", err)
			return false, nil, err
		}
	}

	// ここから 過去バージョンのスキーマだった場合の対応
	if currentSchemaVersion != dbSchemaVersion {
		switch dbSchemaVersion {
		case accountSchemaVersion100, accountSchemaVersion110:
			// 古いバージョンは移行が要る。ここでは移行しない（migrate サブコマンドの仕事。ADR-0224）
			return true, nil, fmt.Errorf("account.db はスキーマ %s: %w", dbSchemaVersion, sqlite3impl.ErrMigrationRequired)
		}
		err = fmt.Errorf("invalid db schema version %s", dbSchemaVersion)
		return true, nil, err
	}
	// ここまで 過去バージョンのスキーマだった場合の対応

	return false, nil, nil
}

// accountSchemaVersionKey は account.db の GKILL_META_INFO でスキーマバージョンを持つキー。
const accountSchemaVersionKey = "SCHEMA_VERSION_ACCOUNT"

// readAccountSchemaVersion は account.db のバージョンの行を読む。未対応のバージョン（このバイナリより新しい）はエラーにする。
// DB を書き換えないので、読み取り専用の接続で呼べる。
func readAccountSchemaVersion(ctx context.Context, db *sql.DB) (version string, found bool, err error) {
	version, found, err = sqlite3impl.ReadMetaInfoValue(ctx, db, accountSchemaVersionKey)
	if err != nil || !found {
		return version, found, err
	}
	switch version {
	case accountSchemaVersion100, accountSchemaVersion110, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO:
		return version, true, nil
	}
	return version, true, fmt.Errorf("account.db のスキーマバージョン %s はこの gkill が対応していないバージョン（新しいバイナリで作られた可能性）", version)
}

// accountTableLacksPasswordlessColumn は ACCOUNT 表があるのに 1.2.0 の列が無いかを返す。表が無ければ false（新規の DB）。
func accountTableLacksPasswordlessColumn(ctx context.Context, db *sql.DB) (bool, error) {
	exists, err := sqlite3impl.TableExists(ctx, db, "ACCOUNT")
	if err != nil || !exists {
		return false, err
	}
	hasColumn, err := columnExists(ctx, db, "ACCOUNT", "ALLOW_PASSWORDLESS_LOCAL_LOGIN")
	if err != nil {
		return false, err
	}
	return !hasColumn, nil
}

// Account100To110Needed は account.db に 1.0.0→1.1.0 の移行が要るかを返す（移行の手順 0→1 用）。
//
// バージョンの行が 1.0.0 か、バージョンの行が無くても旧列 PASSWORD_SHA256 が残っていれば要る
// （GKILL_META_INFO が無かった時代の DB があるので、行が無い＝新規とは決めつけない）。
// 1.1.0 以降の既知のバージョンは「やることなし」。エラーにしないこと —— 手順 0→1 はバージョンの記録が無いホームで毎回聞かれるので、
// エラーにすると 1.1.0 以降のホームがすべて起動できなくなる。
func Account100To110Needed(ctx context.Context, db *sql.DB) (bool, error) {
	version, found, err := readAccountSchemaVersion(ctx, db)
	if err != nil {
		return false, err
	}
	if found {
		return version == accountSchemaVersion100, nil
	}
	return columnExists(ctx, db, "ACCOUNT", "PASSWORD_SHA256")
}

// MigrateAccount100To110 は account.db を 1.0.0 から 1.1.0 へ移行する。要らなければ何もしない（何度実行しても同じ結果になる）。
// 書くバージョンは 1.1.0 で固定する（CURRENT を書くと、1.2.0 の列が無いまま 1.2.0 と記録してしまう）。
// 呼ぶのは migrate サブコマンド（dao/migration）だけ。DAO を開いた瞬間には呼ばない（ADR-0224）。
func MigrateAccount100To110(ctx context.Context, db *sql.DB) error {
	needed, err := Account100To110Needed(ctx, db)
	if err != nil || !needed {
		return err
	}
	return migrateAccountSchemaFrom100(ctx, db, accountSchemaVersionKey, accountSchemaVersion110)
}

// Account110To120Needed は account.db に 1.1.0→1.2.0 の移行（パスワードなしのフラグの列を足す）が要るかを返す（手順 1→2 用）。
// 1.0.0 の DB も要る（手順 0→1 のあとでこの手順が走る）。表の無い新規の DB は要らない（DAO が今の形で作る）。
func Account110To120Needed(ctx context.Context, db *sql.DB) (bool, error) {
	version, found, err := readAccountSchemaVersion(ctx, db)
	if err != nil {
		return false, err
	}
	if found && version == CURRENT_SCHEMA_VERSION_ACCOUNT_DAO {
		return false, nil
	}
	return accountTableLacksPasswordlessColumn(ctx, db)
}

// MigrateAccount110To120 は account.db を 1.1.0 から 1.2.0 へ移行する。要らなければ何もしない（何度実行しても同じ結果になる）。
// 列 ALLOW_PASSWORDLESS_LOCAL_LOGIN をデフォルト値 0（フラグなし）で足す。既存のアカウントは誰もフラグを持たない。
func MigrateAccount110To120(ctx context.Context, db *sql.DB) error {
	needed, err := Account110To120Needed(ctx, db)
	if err != nil || !needed {
		return err
	}
	if pending, err := Account100To110Needed(ctx, db); err != nil {
		return err
	} else if pending {
		return fmt.Errorf("account.db は 1.0.0 のまま。先に 1.0.0→1.1.0 の手順を実行すること")
	}
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`); err != nil {
		return fmt.Errorf("error at create gkill meta info table for account schema migration: %w", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error at begin tx for account schema migration 1.1.0 to 1.2.0: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if err := tx.Rollback(); err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback account schema migration 1.1.0 to 1.2.0", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	hasColumn, err := columnExistsInTx(ctx, tx, "ACCOUNT", "ALLOW_PASSWORDLESS_LOCAL_LOGIN")
	if err != nil {
		return err
	}
	if !hasColumn {
		addColumnSQL := `ALTER TABLE ACCOUNT ADD COLUMN ALLOW_PASSWORDLESS_LOCAL_LOGIN NOT NULL DEFAULT 0`
		gkill_log.LogSQL(ctx, addColumnSQL)
		if _, err := tx.ExecContext(ctx, addColumnSQL); err != nil {
			return fmt.Errorf("error at add ALLOW_PASSWORDLESS_LOCAL_LOGIN column: %w", err)
		}
	}
	updateVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO UPDATE SET VALUE = excluded.VALUE`
	gkill_log.LogSQLQuery(ctx, updateVersionSQL, []any{accountSchemaVersionKey, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO})
	if _, err := tx.ExecContext(ctx, updateVersionSQL, accountSchemaVersionKey, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO); err != nil {
		return fmt.Errorf("error at update account schema version to 1.2.0: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit account schema migration 1.1.0 to 1.2.0: %w", err)
	}
	committed = true
	return nil
}

// ListEnabledGeneralUserIDs は account.db から、有効な一般の利用者（管理者でない利用者）の ID を名前順に読む。
//
// インストーラー（setup）が、移行（migrate）の前に「もうアカウントがあるか」を確かめるために使う。
// DAO は古いスキーマの DB を開かない（ErrMigrationRequired）ので使えない。zip 版や gkill.exe から移る人の DB はまさに古い。
// どのバージョンのスキーマにもある列だけを、読み取り専用の接続で読む（ファイルも表も作らない）。
// ファイルや表がまだ無いときは、エラーにせず空を返す（新規のホーム）。
func ListEnabledGeneralUserIDs(ctx context.Context, filename string) ([]string, error) {
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer sqlite3impl.CloseQuietly(db)

	exists, err := sqlite3impl.TableExists(ctx, db, "ACCOUNT")
	if err != nil || !exists {
		return nil, err
	}
	listSQL := `SELECT USER_ID, IS_ADMIN, IS_ENABLE FROM ACCOUNT ORDER BY USER_ID`
	gkill_log.LogSQL(ctx, listSQL)
	rows, err := db.QueryContext(ctx, listSQL)
	if err != nil {
		return nil, fmt.Errorf("error at list general users: %w", err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()
	userIDs := []string{}
	for rows.Next() {
		userID, isAdmin, isEnable := "", false, false
		if err := rows.Scan(&userID, &isAdmin, &isEnable); err != nil {
			return nil, fmt.Errorf("error at scan general user: %w", err)
		}
		if !isAdmin && isEnable {
			userIDs = append(userIDs, userID)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate general users: %w", err)
	}
	return userIDs, nil
}

// IsPasswordlessFlaggedWithoutPassword は、userID が「同じ PC からならパスワードなし」のフラグを持ち、パスワードが未設定（リセット待ち）かを返す。
//
// setup はフラグ → パスワードの順に書くので、この形は途中で止まった setup が残したもの。クイックのやり直しで続きから作るために使う。
// ListEnabledGeneralUserIDs と同じく移行の前に、読み取り専用の接続で読む。フラグの列が無い古い DB では、必ず false。
func IsPasswordlessFlaggedWithoutPassword(ctx context.Context, filename string, userID string) (bool, error) {
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer sqlite3impl.CloseQuietly(db)

	for _, column := range []string{"ALLOW_PASSWORDLESS_LOCAL_LOGIN", "PASSWORD_HASH", "PASSWORD_RESET_TOKEN"} {
		exists, err := columnExists(ctx, db, "ACCOUNT", column)
		if err != nil || !exists {
			return false, err
		}
	}
	countSQL := `SELECT COUNT(*) FROM ACCOUNT WHERE USER_ID = ? AND ALLOW_PASSWORDLESS_LOCAL_LOGIN AND PASSWORD_HASH IS NULL AND PASSWORD_RESET_TOKEN IS NOT NULL`
	gkill_log.LogSQLQuery(ctx, countSQL, []any{userID})
	count := 0
	if err := db.QueryRowContext(ctx, countSQL, userID).Scan(&count); err != nil {
		return false, fmt.Errorf("error at check account without password: %w", err)
	}
	return count != 0, nil
}

// AccountSchemaMigrationNeeded は account.db に何らかの移行が要るかを返す（テストと点検用）。
func AccountSchemaMigrationNeeded(ctx context.Context, db *sql.DB) (bool, error) {
	if needed, err := Account100To110Needed(ctx, db); err != nil || needed {
		return needed, err
	}
	return Account110To120Needed(ctx, db)
}

// MigrateAccountSchemaToCurrent は account.db を現行のバージョンまで順に移行する（テスト用。migrate は手順ごとに呼ぶ）。
func MigrateAccountSchemaToCurrent(ctx context.Context, db *sql.DB) error {
	if err := MigrateAccount100To110(ctx, db); err != nil {
		return err
	}
	return MigrateAccount110To120(ctx, db)
}

// migrateAccountSchemaFrom100 はスキーマ1.0.0のACCOUNTテーブルを1.1.0へ移行する。
//
//   - PASSWORD_SHA256をPASSWORD_HASHにリネームする
//   - PASSWORD_RESET_TOKEN_EXPIRATIONを追加する
//   - 全アカウントのパスワードを無効化し、リセットトークンを発行しなおす
//
// 1.0.0の保存値は無塩SHA-256をそのまま持っていて、それ自体がログインに使える
// 資格情報だった。Argon2idで包み直しても「DBを読めた者がログインできる」状態が
// 続いてしまうため、包み直しではなく全員に再設定してもらう。
// 移行後は誰もログインできなくなるので、発行したリセットURLを標準出力に表示する。
func migrateAccountSchemaFrom100(ctx context.Context, db *sql.DB, schemaVersionKey string, currentSchemaVersion string) error {
	// バージョン管理が入る前の DB には GKILL_META_INFO そのものが無い。バージョンの行を書く UPSERT の前に作っておく
	// （以前は DAO のバージョン確認が先にテーブルを作っていた。移行を DAO の外へ出したので自分で作る）
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`); err != nil {
		return fmt.Errorf("error at create gkill meta info table for account schema migration: %w", err)
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error at begin tx for account schema migration: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			if err := tx.Rollback(); err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback account schema migration", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	hasPasswordHash, err := columnExistsInTx(ctx, tx, "ACCOUNT", "PASSWORD_HASH")
	if err != nil {
		return err
	}
	if !hasPasswordHash {
		renameSQL := `ALTER TABLE ACCOUNT RENAME COLUMN PASSWORD_SHA256 TO PASSWORD_HASH`
		gkill_log.LogSQL(ctx, renameSQL)
		if _, err := tx.ExecContext(ctx, renameSQL); err != nil {
			return fmt.Errorf("error at rename PASSWORD_SHA256 to PASSWORD_HASH: %w", err)
		}
	}

	hasExpiration, err := columnExistsInTx(ctx, tx, "ACCOUNT", "PASSWORD_RESET_TOKEN_EXPIRATION")
	if err != nil {
		return err
	}
	if !hasExpiration {
		addColumnSQL := `ALTER TABLE ACCOUNT ADD COLUMN PASSWORD_RESET_TOKEN_EXPIRATION`
		gkill_log.LogSQL(ctx, addColumnSQL)
		if _, err := tx.ExecContext(ctx, addColumnSQL); err != nil {
			return fmt.Errorf("error at add PASSWORD_RESET_TOKEN_EXPIRATION column: %w", err)
		}
	}

	selectSQL := `SELECT USER_ID FROM ACCOUNT`
	gkill_log.LogSQL(ctx, selectSQL)
	rows, err := tx.QueryContext(ctx, selectSQL)
	if err != nil {
		return fmt.Errorf("error at get user ids for account schema migration: %w", err)
	}
	userIDs := []string{}
	for rows.Next() {
		userID := ""
		if err := rows.Scan(&userID); err != nil {
			rows.Close()
			return fmt.Errorf("error at scan user id for account schema migration: %w", err)
		}
		userIDs = append(userIDs, userID)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("error at iterate user ids for account schema migration: %w", err)
	}
	rows.Close()

	updateSQL := `
UPDATE ACCOUNT SET
  PASSWORD_HASH = NULL,
  PASSWORD_RESET_TOKEN = ?,
  PASSWORD_RESET_TOKEN_EXPIRATION = ?
WHERE USER_ID = ?
`
	expiration := time.Now().Add(PasswordResetTokenTTL)
	resetTokens := map[string]string{}
	for _, userID := range userIDs {
		token := sqlite3impl.GenerateNewID()
		if gkill_log.TraceSQLEnabled(ctx) {
			slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", updateSQL), "query", fmt.Sprintf("%q", fmt.Sprint([]any{"***", expiration.Format(sqlite3impl.TimeLayout), userID})))
		}
		if _, err := tx.ExecContext(ctx, updateSQL, token, expiration.Format(sqlite3impl.TimeLayout), userID); err != nil {
			return fmt.Errorf("error at reset password for account schema migration user id = %s: %w", userID, err)
		}
		resetTokens[userID] = token
	}

	// バージョン管理の仕組みが入る前のDBには行そのものが無い。
	// UPDATE だけだと0行更新でもエラーにならず、次の起動でまた移行を試みることになるので
	// 行が無ければ作る
	updateVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO UPDATE SET VALUE = excluded.VALUE`
	if gkill_log.TraceSQLEnabled(ctx) {
		slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", updateVersionSQL), "query", fmt.Sprintf("%q", fmt.Sprint([]any{schemaVersionKey, currentSchemaVersion})))
	}
	if _, err := tx.ExecContext(ctx, updateVersionSQL, schemaVersionKey, currentSchemaVersion); err != nil {
		return fmt.Errorf("error at update account schema version: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit account schema migration: %w", err)
	}
	committed = true

	printMigrationNotice(len(userIDs), expiration)
	return nil
}

// printMigrationNotice は移行で何が起きたかを標準出力に表示する。
//
// 実際のリセットURLはサーバ起動時に printInitialSetupURLs が出す。
// あちらはホストとポートを知っているのでそのまま開けるURLになる。ここでは理由だけ伝える。
func printMigrationNotice(accountCount int, expiration time.Time) {
	if accountCount == 0 {
		return
	}
	var sb strings.Builder
	sb.WriteString("\n")
	sb.WriteString("================================================================\n")
	sb.WriteString("gkill: パスワードの保存方式をArgon2idに変更しました。\n")
	sb.WriteString("以前の保存方式ではDBの値がそのままログインに使えてしまうため、\n")
	fmt.Fprintf(&sb, "全アカウント (%d件) のパスワードを無効化しました。\n", accountCount)
	sb.WriteString("サーバを起動すると表示されるURLから、パスワードを設定しなおしてください。\n")
	fmt.Fprintf(&sb, "リセットトークンの有効期限: %s\n", expiration.Format(sqlite3impl.TimeLayout))
	sb.WriteString("================================================================\n")
	os.Stdout.WriteString(sb.String())
}

// columnExists は指定したテーブルに指定した名前のカラムがあるかを返す。
// テーブル自体が無いときは false を返す（PRAGMA は空を返すだけでエラーにならない）。
func columnExists(ctx context.Context, db *sql.DB, tableName string, columnName string) (bool, error) {
	rows, err := db.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", tableName))
	if err != nil {
		return false, fmt.Errorf("error at get table info %s: %w", tableName, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()
	return scanColumnExists(rows, tableName, columnName)
}

// columnExistsInTx は指定したテーブルに指定した名前のカラムがあるかを返す。
func columnExistsInTx(ctx context.Context, tx *sql.Tx, tableName string, columnName string) (bool, error) {
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("PRAGMA table_info(%s)", tableName))
	if err != nil {
		return false, fmt.Errorf("error at get table info %s: %w", tableName, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()
	return scanColumnExists(rows, tableName, columnName)
}

// scanColumnExists は PRAGMA table_info の結果から目的のカラムを探す。
func scanColumnExists(rows *sql.Rows, tableName string, columnName string) (bool, error) {
	for rows.Next() {
		var cid int
		var name string
		var columnType any
		var notNull any
		var defaultValue any
		var primaryKey any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			return false, fmt.Errorf("error at scan table info %s: %w", tableName, err)
		}
		if name == columnName {
			return true, nil
		}
	}
	if err := rows.Err(); err != nil {
		return false, fmt.Errorf("error at iterate table info %s: %w", tableName, err)
	}
	return false, nil
}
