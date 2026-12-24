package account

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	_ "modernc.org/sqlite"
)

// newSchema100AccountDB はスキーマ1.0.0相当のaccount.dbを作る。
// 1.0.0はPASSWORD_SHA256に無塩SHA-256をそのまま入れていた。
func newSchema100AccountDB(t *testing.T, accounts map[string]*string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "account.db")
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	stmts := []string{
		`CREATE TABLE "ACCOUNT" (
  USER_ID PRIMARY KEY NOT NULL,
  PASSWORD_SHA256,
  IS_ADMIN NOT NULL,
  IS_ENABLE NOT NULL,
  PASSWORD_RESET_TOKEN
);`,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_ACCOUNT', '1.0.0');`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("failed to exec %q: %v", stmt, err)
		}
	}

	for userID, passwordSha256 := range accounts {
		_, err := db.ExecContext(ctx,
			`INSERT INTO ACCOUNT(USER_ID, PASSWORD_SHA256, IS_ADMIN, IS_ENABLE, PASSWORD_RESET_TOKEN) VALUES(?, ?, ?, ?, NULL)`,
			userID, passwordSha256, userID == "admin", true)
		if err != nil {
			t.Fatalf("failed to insert account %s: %v", userID, err)
		}
	}
	return filename
}

// newSchema100AccountDBWithoutVersionRow は GKILL_META_INFO を持たない
// 1.0.0 相当の account.db を作る。バージョン管理の仕組みが入る前のDBはこの形。
func newSchema100AccountDBWithoutVersionRow(t *testing.T, accounts map[string]*string) string {
	t.Helper()
	filename := newSchema100AccountDB(t, accounts)

	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	if _, err := db.ExecContext(context.Background(), `DROP TABLE GKILL_META_INFO`); err != nil {
		t.Fatalf("failed to drop GKILL_META_INFO: %v", err)
	}
	return filename
}

// migrateAccountDBForTest は migrate サブコマンドと同じ入口（MigrateAccountSchemaToCurrent）で移行する。
// DAO は開いた瞬間に移行しないので、移行後の形を検査するテストはこれを先に呼ぶ（ADR-0224）。
func migrateAccountDBForTest(t *testing.T, filename string) {
	t.Helper()
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(filename)
	if err != nil {
		t.Fatalf("failed to open db for migration: %v", err)
	}
	defer db.Close()
	if err := MigrateAccountSchemaToCurrent(context.Background(), db); err != nil {
		t.Fatalf("MigrateAccountSchemaToCurrent failed: %v", err)
	}
}

// accountColumns は ACCOUNT テーブルの列名の集合を返す。
func accountColumns(t *testing.T, filename string) map[string]bool {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	rows, err := db.QueryContext(context.Background(), "PRAGMA table_info(ACCOUNT)")
	if err != nil {
		t.Fatalf("PRAGMA table_info failed: %v", err)
	}
	defer rows.Close()
	columns := map[string]bool{}
	for rows.Next() {
		var cid int
		var name string
		var columnType, notNull, defaultValue, primaryKey any
		if err := rows.Scan(&cid, &name, &columnType, &notNull, &defaultValue, &primaryKey); err != nil {
			t.Fatalf("scan table info failed: %v", err)
		}
		columns[name] = true
	}
	return columns
}

// TestOldSchemaRefusesToOpenWithoutMigrate は、DAO が古いバージョンを開いた瞬間に移行せず、
// ErrMigrationRequired で止まって DB を書き換えないことを確認する。
// 開いた瞬間に移行すると、バックアップの無いまま全員のパスワードが無効化される（ADR-0224）。
func TestOldSchemaRefusesToOpenWithoutMigrate(t *testing.T) {
	oldHash := testCredential
	cases := map[string]string{
		"バージョンの行が 1.0.0":      newSchema100AccountDB(t, map[string]*string{"admin": &oldHash}),
		"バージョンの行が無い 1.0.0 の形": newSchema100AccountDBWithoutVersionRow(t, map[string]*string{"admin": &oldHash}),
	}
	for name, filename := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := NewAccountDAOSQLite3Impl(context.Background(), filename)
			if !errors.Is(err, sqlite3impl.ErrMigrationRequired) {
				t.Fatalf("err = %v, want ErrMigrationRequired", err)
			}
			if !accountColumns(t, filename)["PASSWORD_SHA256"] {
				t.Error("DAO を開いただけで PASSWORD_SHA256 が書き換えられた。移行は migrate の仕事")
			}
		})
	}
}

// TestAccountSchemaMigrationNeeded は、移行の要否の判定が古い2つの形で true、新規と現行で false を返すことを確認する。
func TestAccountSchemaMigrationNeeded(t *testing.T) {
	oldHash := testCredential
	ctx := context.Background()

	current := filepath.Join(t.TempDir(), "account.db")
	dao, err := NewAccountDAOSQLite3Impl(ctx, current)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	cases := []struct {
		name     string
		filename string
		want     bool
	}{
		{"バージョンの行が 1.0.0", newSchema100AccountDB(t, map[string]*string{"admin": &oldHash}), true},
		{"バージョンの行が無い 1.0.0 の形", newSchema100AccountDBWithoutVersionRow(t, map[string]*string{"admin": &oldHash}), true},
		{"現行", current, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			db, err := sqlite3impl.OpenExistingDBReadOnly(c.filename)
			if err != nil {
				t.Fatalf("OpenExistingDBReadOnly failed: %v", err)
			}
			defer db.Close()
			got, err := AccountSchemaMigrationNeeded(ctx, db)
			if err != nil {
				t.Fatalf("AccountSchemaMigrationNeeded failed: %v", err)
			}
			if got != c.want {
				t.Errorf("AccountSchemaMigrationNeeded = %v, want %v", got, c.want)
			}
		})
	}
}

func TestMigrateFrom100ResetsAllPasswords(t *testing.T) {
	oldHash := testCredential
	filename := newSchema100AccountDB(t, map[string]*string{
		"admin":     &oldHash,
		"e2e_user":  &oldHash,
		"no_passwd": nil,
	})
	migrateAccountDBForTest(t, filename)

	ctx := context.Background()
	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer dao.Close(ctx)

	accounts, err := dao.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if len(accounts) != 3 {
		t.Fatalf("len(accounts) = %d, want 3", len(accounts))
	}

	seenTokens := map[string]string{}
	for _, target := range accounts {
		if target.PasswordHash != nil {
			t.Errorf("%s: PasswordHash = %q, want nil (移行で全員のパスワードを無効化するはず)", target.UserID, *target.PasswordHash)
		}
		if target.PasswordResetToken == nil {
			t.Fatalf("%s: PasswordResetToken is nil, want a freshly issued token", target.UserID)
		}
		if target.PasswordResetTokenExpiration == nil {
			t.Errorf("%s: PasswordResetTokenExpiration is nil, want an expiration", target.UserID)
		}
		if other, ok := seenTokens[*target.PasswordResetToken]; ok {
			t.Errorf("%s と %s に同じリセットトークンが発行された", target.UserID, other)
		}
		seenTokens[*target.PasswordResetToken] = target.UserID

		// 旧パスワードでログインできないこと
		ok, err := target.VerifyPassword(oldHash)
		if err != nil {
			t.Fatalf("%s: VerifyPassword failed: %v", target.UserID, err)
		}
		if ok {
			t.Errorf("%s: 移行後も旧パスワードでログインできてしまった", target.UserID)
		}
	}

	// IS_ADMIN / IS_ENABLE は保たれていること
	for _, target := range accounts {
		if !target.IsEnable {
			t.Errorf("%s: IsEnable = false, want true", target.UserID)
		}
		if (target.UserID == "admin") != target.IsAdmin {
			t.Errorf("%s: IsAdmin = %v", target.UserID, target.IsAdmin)
		}
	}
}

// TestMigrateFrom100WithoutVersionRow は、バージョン行が無いだけの旧DBを
// 「新規DB」と誤認せずに移行することを確認する。
//
// 誤認すると、旧スキーマのまま現行バージョンとして記録してしまい、以降
// PASSWORD_HASH を参照する全クエリが「no such column」で失敗し続ける。
// しかもバージョンは現行値なので移行も二度と走らない（同梱のサンプルデータが
// まさにこの状態で、ログインどころかアカウント一覧の取得すらできなかった）。
func TestMigrateFrom100WithoutVersionRow(t *testing.T) {
	oldHash := testCredential
	filename := newSchema100AccountDBWithoutVersionRow(t, map[string]*string{"admin": &oldHash})
	migrateAccountDBForTest(t, filename)

	ctx := context.Background()
	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer func() {
		if err := dao.Close(ctx); err != nil {
			t.Fatalf("Close failed: %v", err)
		}
	}()

	// 移行後のスキーマで読めること（旧スキーマのままだとここで no such column になる）
	accounts, err := dao.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("accounts = %d件, want 1件", len(accounts))
	}
	// 1.0.0 は無塩SHA-256をそのまま資格情報にしていたので、移行時に無効化される
	if accounts[0].PasswordHash != nil && *accounts[0].PasswordHash != "" {
		t.Errorf("PasswordHash = %q, 移行時に無効化されるはず", *accounts[0].PasswordHash)
	}

	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	version := ""
	if err := db.QueryRowContext(ctx, "SELECT VALUE FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_ACCOUNT'").Scan(&version); err != nil {
		t.Fatalf("failed to get schema version: %v", err)
	}
	if version != CURRENT_SCHEMA_VERSION_ACCOUNT_DAO {
		t.Errorf("schema version = %q, want %q", version, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO)
	}
}

// TestFreshDBWithoutVersionRowIsNotTreatedAsOld は、本当に新規のDB
// （ACCOUNTテーブルがまだ無い）を旧スキーマ扱いしないことを確認する。
// 上の判定を「バージョン行が無ければ移行」だけにすると、新規DBで移行が走ってしまう。
func TestFreshDBWithoutVersionRowIsNotTreatedAsOld(t *testing.T) {
	filename := filepath.Join(t.TempDir(), "account.db")

	ctx := context.Background()
	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer func() {
		if err := dao.Close(ctx); err != nil {
			t.Fatalf("Close failed: %v", err)
		}
	}()

	accounts, err := dao.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if len(accounts) != 0 {
		t.Errorf("accounts = %d件, want 0件", len(accounts))
	}
}

func TestMigrateFrom100RenamesColumnAndBumpsVersion(t *testing.T) {
	oldHash := testCredential
	filename := newSchema100AccountDB(t, map[string]*string{"admin": &oldHash})
	migrateAccountDBForTest(t, filename)

	columns := accountColumns(t, filename)
	if columns["PASSWORD_SHA256"] {
		t.Error("PASSWORD_SHA256 が残っている。PASSWORD_HASH にリネームされるはず")
	}
	if !columns["PASSWORD_HASH"] {
		t.Error("PASSWORD_HASH が無い")
	}
	if !columns["PASSWORD_RESET_TOKEN_EXPIRATION"] {
		t.Error("PASSWORD_RESET_TOKEN_EXPIRATION が無い")
	}

	ctx := context.Background()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	version := ""
	if err := db.QueryRowContext(ctx, "SELECT VALUE FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_ACCOUNT'").Scan(&version); err != nil {
		t.Fatalf("failed to get schema version: %v", err)
	}
	if version != CURRENT_SCHEMA_VERSION_ACCOUNT_DAO {
		t.Errorf("schema version = %q, want %q", version, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO)
	}
}

// TestMigrateFrom100IsIdempotent は、移行をもう一度走らせても何も起きない（リセットトークンを発行し直さない）
// ことを確認する。migrate は何度呼んでもよい作りで、途中で失敗した移行はもう一度実行して直す。
func TestMigrateFrom100IsIdempotent(t *testing.T) {
	oldHash := testCredential
	filename := newSchema100AccountDB(t, map[string]*string{"admin": &oldHash})
	ctx := context.Background()

	migrateAccountDBForTest(t, filename)
	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("first open failed: %v", err)
	}
	first, err := dao.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	migrateAccountDBForTest(t, filename)
	dao2, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("second open failed: %v", err)
	}
	defer dao2.Close(ctx)
	second, err := dao2.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}

	if len(first) != 1 || len(second) != 1 {
		t.Fatalf("len(first) = %d, len(second) = %d, want 1 and 1", len(first), len(second))
	}
	if *first[0].PasswordResetToken != *second[0].PasswordResetToken {
		t.Error("2回目の移行でリセットトークンが再発行された。移行をもう一度実行すると結果が変わっている")
	}
}

func TestSetPasswordAfterMigration(t *testing.T) {
	oldHash := testCredential
	filename := newSchema100AccountDB(t, map[string]*string{"admin": &oldHash})
	migrateAccountDBForTest(t, filename)
	ctx := context.Background()

	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer dao.Close(ctx)

	target, err := dao.GetAccount(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAccount failed: %v", err)
	}

	newHash, err := HashPassword(testCredential)
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}
	target.PasswordHash = &newHash
	target.PasswordResetToken = nil
	target.PasswordResetTokenExpiration = nil
	if _, err := dao.UpdateAccount(ctx, target); err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}

	got, err := dao.GetAccount(ctx, "admin")
	if err != nil {
		t.Fatalf("GetAccount failed: %v", err)
	}
	if got.PasswordResetToken != nil {
		t.Error("PasswordResetToken should be nil after setting a password")
	}
	if got.PasswordResetTokenExpiration != nil {
		t.Error("PasswordResetTokenExpiration should be nil after setting a password")
	}
	ok, err := got.VerifyPassword(testCredential)
	if err != nil {
		t.Fatalf("VerifyPassword failed: %v", err)
	}
	if !ok {
		t.Error("設定しなおしたパスワードでログインできない")
	}
}

// newSchema110AccountDB は 1.0.0 から 1.1.0 へだけ移行した account.db（1.2.0 の列が無い）を作る。
func newSchema110AccountDB(t *testing.T) string {
	t.Helper()
	oldHash := testCredential
	filename := newSchema100AccountDB(t, map[string]*string{"admin": &oldHash, "testuser": &oldHash})
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(filename)
	if err != nil {
		t.Fatalf("failed to open db for migration: %v", err)
	}
	defer db.Close()
	if err := MigrateAccount100To110(context.Background(), db); err != nil {
		t.Fatalf("MigrateAccount100To110 failed: %v", err)
	}
	return filename
}

func accountSchemaVersionOf(t *testing.T, filename string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	version := ""
	if err := db.QueryRowContext(context.Background(), "SELECT VALUE FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_ACCOUNT'").Scan(&version); err != nil {
		t.Fatalf("failed to get schema version: %v", err)
	}
	return version
}

// 手順 0→1 は 1.1.0 を書く。CURRENT を書くと、1.2.0 の列が無いまま 1.2.0 と記録され、以後の移行が二度と走らない。
func TestMigrateAccount100To110WritesOnly110(t *testing.T) {
	filename := newSchema110AccountDB(t)
	if got := accountSchemaVersionOf(t, filename); got != "1.1.0" {
		t.Errorf("schema version = %q, want 1.1.0", got)
	}
	if accountColumns(t, filename)["ALLOW_PASSWORDLESS_LOCAL_LOGIN"] {
		t.Error("1.0.0→1.1.0 の手順が 1.2.0 の列まで足した")
	}
}

// 1.1.0 の DB は DAO が開いた瞬間に移行せず止まる。手順 0→1 は「やることなし」と答え、エラーにしない
// （エラーにすると、バージョンの記録が無い 1.1.0 のホームがすべて起動できなくなる）。
func TestSchema110IsRefusedByDAOAndSkippedByStep0001(t *testing.T) {
	filename := newSchema110AccountDB(t)
	ctx := context.Background()
	if _, err := NewAccountDAOSQLite3Impl(ctx, filename); !errors.Is(err, sqlite3impl.ErrMigrationRequired) {
		t.Fatalf("err = %v, want ErrMigrationRequired", err)
	}
	db, err := sqlite3impl.OpenExistingDBReadOnly(filename)
	if err != nil {
		t.Fatalf("OpenExistingDBReadOnly failed: %v", err)
	}
	defer db.Close()
	if needed, err := Account100To110Needed(ctx, db); err != nil || needed {
		t.Errorf("Account100To110Needed = %v, %v; want false, nil", needed, err)
	}
	if needed, err := Account110To120Needed(ctx, db); err != nil || !needed {
		t.Errorf("Account110To120Needed = %v, %v; want true, nil", needed, err)
	}
}

// 1.1.0→1.2.0 はフラグの列を「フラグなし」で足し、ほかの欄（リセットトークンなど）を保つ。2回目は何もしない。
func TestMigrateAccount110To120AddsColumnWithoutFlags(t *testing.T) {
	filename := newSchema110AccountDB(t)
	ctx := context.Background()
	for range 2 {
		db, err := sqlite3impl.OpenExistingConfigDBForMigration(filename)
		if err != nil {
			t.Fatalf("failed to open db for migration: %v", err)
		}
		if err := MigrateAccount110To120(ctx, db); err != nil {
			db.Close()
			t.Fatalf("MigrateAccount110To120 failed: %v", err)
		}
		db.Close()
	}
	if got := accountSchemaVersionOf(t, filename); got != CURRENT_SCHEMA_VERSION_ACCOUNT_DAO {
		t.Errorf("schema version = %q, want %q", got, CURRENT_SCHEMA_VERSION_ACCOUNT_DAO)
	}
	dao, err := NewAccountDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer dao.Close(ctx)
	accounts, err := dao.GetAllAccounts(ctx)
	if err != nil {
		t.Fatalf("GetAllAccounts failed: %v", err)
	}
	if len(accounts) != 2 {
		t.Fatalf("accounts = %d件, want 2件", len(accounts))
	}
	for _, target := range accounts {
		if target.AllowPasswordlessLocalLogin {
			t.Errorf("%s: 移行でフラグが付いた（デフォルトはフラグなし）", target.UserID)
		}
		if target.PasswordResetToken == nil {
			t.Errorf("%s: 1.1.0 で発行したリセットトークンが消えた", target.UserID)
		}
	}
}

// フラグは DAO で追加・更新しても、取得すると同じ値で返る。
func TestAllowPasswordlessLocalLoginRoundTrip(t *testing.T) {
	ctx := context.Background()
	dao, err := NewAccountDAOSQLite3Impl(ctx, filepath.Join(t.TempDir(), "account.db"))
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	defer dao.Close(ctx)
	if _, err := dao.AddAccount(ctx, &Account{UserID: "testuser", IsEnable: true, AllowPasswordlessLocalLogin: true}); err != nil {
		t.Fatalf("AddAccount failed: %v", err)
	}
	got, err := dao.GetAccount(ctx, "testuser")
	if err != nil || got == nil || !got.AllowPasswordlessLocalLogin {
		t.Fatalf("GetAccount = %+v, %v; want フラグあり", got, err)
	}
	got.AllowPasswordlessLocalLogin = false
	if _, err := dao.UpdateAccount(ctx, got); err != nil {
		t.Fatalf("UpdateAccount failed: %v", err)
	}
	all, err := dao.GetAllAccounts(ctx)
	if err != nil || len(all) != 1 || all[0].AllowPasswordlessLocalLogin {
		t.Fatalf("GetAllAccounts = %+v, %v; want フラグなしの1件", all, err)
	}
}

// TestListEnabledGeneralUserIDsReadsOldSchema は、移行の前の 1.0.0・1.1.0 の DB からも、書き換えずに読めることを固定する。
// インストーラーは移行の前に「もうアカウントがあるか」を見る。
func TestListEnabledGeneralUserIDsReadsOldSchema(t *testing.T) {
	ctx := context.Background()
	for name, filename := range map[string]string{
		"1.0.0":            newSchema100AccountDB(t, map[string]*string{"testuser": nil}),
		"1.0.0（バージョンの行なし）": newSchema100AccountDBWithoutVersionRow(t, map[string]*string{"testuser": nil}),
	} {
		t.Run(name, func(t *testing.T) {
			before, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			got, err := ListEnabledGeneralUserIDs(ctx, filename)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(got, []string{"testuser"}) {
				t.Errorf("got %v", got)
			}
			after, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Error("読んだだけで DB が変わった")
			}
		})
	}
	if _, err := ListEnabledGeneralUserIDs(ctx, newSchema110AccountDB(t)); err != nil {
		t.Errorf("1.1.0 を読めない: %v", err)
	}
}

// TestListEnabledGeneralUserIDsOnFreshHome は、ファイルや表がまだ無ければ空を返し、ファイルを作らないことを固定する。
func TestListEnabledGeneralUserIDsOnFreshHome(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "account.db")
	if got, err := ListEnabledGeneralUserIDs(ctx, filename); err != nil || len(got) != 0 {
		t.Errorf("ファイルなし: got %v, err %v", got, err)
	}
	if _, err := os.Stat(filename); !errors.Is(err, os.ErrNotExist) {
		t.Error("調べただけで account.db を作った")
	}
	if err := os.WriteFile(filename, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := ListEnabledGeneralUserIDs(ctx, filename); err != nil || len(got) != 0 {
		t.Errorf("空のファイル: got %v, err %v", got, err)
	}
}

// TestIsPasswordlessFlaggedWithoutPasswordOnOldSchema は、フラグの列が無い移行の前の DB とファイルが無いホームでは、
// エラーにせず false を返し、DB を書き換えないことを固定する。setup のやり直しは移行の前にこれを読む（ADR-0715）。
func TestIsPasswordlessFlaggedWithoutPasswordOnOldSchema(t *testing.T) {
	ctx := context.Background()
	for name, filename := range map[string]string{
		"1.0.0":            newSchema100AccountDB(t, map[string]*string{"testuser": nil}),
		"1.0.0（バージョンの行なし）": newSchema100AccountDBWithoutVersionRow(t, map[string]*string{"testuser": nil}),
		"1.1.0":            newSchema110AccountDB(t),
	} {
		t.Run(name, func(t *testing.T) {
			before, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			got, err := IsPasswordlessFlaggedWithoutPassword(ctx, filename, "testuser")
			if err != nil || got {
				t.Errorf("got %v, err %v", got, err)
			}
			after, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(before, after) {
				t.Error("読んだだけで DB が変わった")
			}
		})
	}
	missing := filepath.Join(t.TempDir(), "account.db")
	if got, err := IsPasswordlessFlaggedWithoutPassword(ctx, missing, "testuser"); err != nil || got {
		t.Errorf("ファイルなし: got %v, err %v", got, err)
	}
	if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
		t.Error("調べただけで account.db を作った")
	}
}
