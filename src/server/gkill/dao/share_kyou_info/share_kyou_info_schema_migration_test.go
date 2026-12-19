package share_kyou_info

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	_ "modernc.org/sqlite"
)

// newSchema100ShareKyouInfoDB はスキーマ1.0.0相当のshare_kyou_info.dbを作る。
// 1.0.0のFIND_QUERY_JSONは use_* フラグ入りの旧形式FindQuery JSONを保持していた。
func newSchema100ShareKyouInfoDB(t *testing.T, findQueryJSONByID map[string]string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "share_kyou_info.db")
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	stmts := []string{
		`CREATE TABLE "SHARE_KYOU_INFO" (
  ID PRIMARY KEY NOT NULL,
  USER_ID NOT NULL,
  DEVICE NOT NULL,
  SHARE_TITLE NOT NULL,
  SHARE_ID NOT NULL,
  FIND_QUERY_JSON NOT NULL,
  VIEW_TYPE NOT NULL
);`,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_SHARE_KYOU_INFO', '1.0.0');`,
	}
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("failed to exec %q: %v", stmt, err)
		}
	}

	for id, findQueryJSON := range findQueryJSONByID {
		_, err := db.ExecContext(ctx,
			`INSERT INTO SHARE_KYOU_INFO(ID, USER_ID, DEVICE, SHARE_TITLE, SHARE_ID, FIND_QUERY_JSON, VIEW_TYPE) VALUES(?, 'testuser', 'device1', 'title', ?, ?, 'rykv')`,
			id, "share_"+id, findQueryJSON)
		if err != nil {
			t.Fatalf("failed to insert share kyou info %s: %v", id, err)
		}
	}
	return filename
}

// newShareKyouInfoDBWithStatements は指定したSQLだけを実行したDBを作る。
// バージョンの行が無い・テーブルが無いといった不完全なDBを組み立てるために使う。
func newShareKyouInfoDBWithStatements(t *testing.T, stmts ...string) string {
	t.Helper()
	filename := filepath.Join(t.TempDir(), "share_kyou_info.db")
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()

	ctx := context.Background()
	for _, stmt := range stmts {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("failed to exec %q: %v", stmt, err)
		}
	}
	return filename
}

// migrateShareKyouInfoDBForTest は migrate サブコマンドと同じ入口（MigrateShareKyouInfoSchemaToCurrent）で移行する。
// DAO は開いた瞬間に移行しないので、移行後の形を検査するテストはこれを先に呼ぶ（ADR-0224）。
func migrateShareKyouInfoDBForTest(t *testing.T, filename string) {
	t.Helper()
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(filename)
	if err != nil {
		t.Fatalf("failed to open db for migration: %v", err)
	}
	defer db.Close()
	if err := MigrateShareKyouInfoSchemaToCurrent(context.Background(), db); err != nil {
		t.Fatalf("MigrateShareKyouInfoSchemaToCurrent failed: %v", err)
	}
}

func selectSchemaVersion(t *testing.T, filename string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	version := ""
	if err := db.QueryRowContext(context.Background(), `SELECT VALUE FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_SHARE_KYOU_INFO'`).Scan(&version); err != nil {
		t.Fatalf("failed to select schema version: %v", err)
	}
	return version
}

// assertShareKyouInfoDAOIsUsable は共有情報を1件書いて読み戻せることを確認する。
func assertShareKyouInfoDAOIsUsable(t *testing.T, dao ShareKyouInfoDAO) {
	t.Helper()
	ctx := context.Background()

	ok, err := dao.AddKyouShareInfo(ctx, makeTestShareKyouInfo("id-after-migration", "share-after-migration", "testuser", "device1"))
	if err != nil {
		t.Fatalf("AddKyouShareInfo failed: %v", err)
	}
	if !ok {
		t.Fatal("AddKyouShareInfo returned false")
	}
	got, err := dao.GetKyouShareInfo(ctx, "share-after-migration")
	if err != nil {
		t.Fatalf("GetKyouShareInfo failed: %v", err)
	}
	if got == nil {
		t.Fatal("GetKyouShareInfo returned nil")
	}
}

func selectFindQueryJSON(t *testing.T, filename string, id string) string {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	findQueryJSON := ""
	if err := db.QueryRowContext(context.Background(), `SELECT FIND_QUERY_JSON FROM SHARE_KYOU_INFO WHERE ID = ?`, id).Scan(&findQueryJSON); err != nil {
		t.Fatalf("failed to select find query json %s: %v", id, err)
	}
	return findQueryJSON
}

// 旧形式行が新形式へ書き換わり、バージョンが1.1.0になること。JSONが不正な行はスキップされ他行は移行されること
func TestMigrateShareKyouInfoFrom100(t *testing.T) {
	filename := newSchema100ShareKyouInfoDB(t, map[string]string{
		"legacy-disabled": `{"use_tags": false, "tags": ["t1"], "use_words": false, "words": ["w1"], "use_calendar": false, "calendar_start_date": "2020-01-01T00:00:00+09:00"}`,
		"legacy-enabled":  `{"use_tags": true, "tags": ["t1"], "use_words": true, "words": ["w1"], "words_and": true}`,
		"already-new":     `{"tags": ["t1"], "words": null}`,
		"broken":          `{"use_tags": tru`,
	})

	ctx := context.Background()
	migrateShareKyouInfoDBForTest(t, filename)

	// use_*=false の行は値がnullへ、use_*キーは消える
	disabled := selectFindQueryJSON(t, filename, "legacy-disabled")
	if strings.Contains(disabled, `"use_`) {
		t.Errorf("legacy-disabled still contains use_* keys: %s", disabled)
	}
	if !strings.Contains(disabled, `"tags":null`) {
		t.Errorf("legacy-disabled tags should be null: %s", disabled)
	}
	if !strings.Contains(disabled, `"calendar_start_time":null`) {
		t.Errorf("legacy-disabled calendar_start_time should be null: %s", disabled)
	}

	// use_*=true の行は値が維持される
	enabled := selectFindQueryJSON(t, filename, "legacy-enabled")
	if strings.Contains(enabled, `"use_`) {
		t.Errorf("legacy-enabled still contains use_* keys: %s", enabled)
	}
	if !strings.Contains(enabled, `"tags":["t1"]`) {
		t.Errorf("legacy-enabled tags should be preserved: %s", enabled)
	}
	if !strings.Contains(enabled, `"words":["w1"]`) {
		t.Errorf("legacy-enabled words should be preserved: %s", enabled)
	}
	if !strings.Contains(enabled, `"words_and":true`) {
		t.Errorf("legacy-enabled words_and should be preserved: %s", enabled)
	}

	// 新形式の行は変わらない
	alreadyNew := selectFindQueryJSON(t, filename, "already-new")
	if alreadyNew != `{"tags": ["t1"], "words": null}` {
		t.Errorf("already-new should be unchanged: %s", alreadyNew)
	}

	// JSONが不正な行はスキップされそのまま残る（起動は成功する）
	broken := selectFindQueryJSON(t, filename, "broken")
	if broken != `{"use_tags": tru` {
		t.Errorf("broken row should be left as-is: %s", broken)
	}

	// バージョンが更新されている
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	version := ""
	if err := db.QueryRowContext(ctx, `SELECT VALUE FROM GKILL_META_INFO WHERE KEY = 'SCHEMA_VERSION_SHARE_KYOU_INFO'`).Scan(&version); err != nil {
		t.Fatalf("failed to select schema version: %v", err)
	}
	if version != CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO {
		t.Errorf("schema version = %q, want %q", version, CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO)
	}
}

// GKILL_META_INFO にバージョンの行が無いDBでも起動でき、現行バージョンとして扱われること。
//
// バージョンの読み出しが sql.ErrNoRows になった場合は現行バージョンを書き込んでそのまま進む。
// 副作用として、旧形式JSONを持つがバージョンの行が無いDBでは移行が走らない
// （バージョンの行の有無が唯一の判定材料で、中身は見ていないため）。
func TestMigrateShareKyouInfoWithoutSchemaVersionRow(t *testing.T) {
	filename := newShareKyouInfoDBWithStatements(t,
		`CREATE TABLE "SHARE_KYOU_INFO" (
  ID PRIMARY KEY NOT NULL,
  USER_ID NOT NULL,
  DEVICE NOT NULL,
  SHARE_TITLE NOT NULL,
  SHARE_ID NOT NULL,
  FIND_QUERY_JSON NOT NULL,
  VIEW_TYPE NOT NULL
);`,
		// GKILL_META_INFO は作るがバージョンの行は入れない
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO SHARE_KYOU_INFO(ID, USER_ID, DEVICE, SHARE_TITLE, SHARE_ID, FIND_QUERY_JSON, VIEW_TYPE)
VALUES('legacy', 'testuser', 'device1', 'title', 'share_legacy', '{"use_words": true, "words": ["w1"]}', 'rykv');`,
	)

	ctx := context.Background()
	dao, err := NewShareKyouInfoDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("バージョンの行が無いDBで起動できていない: %v", err)
	}
	assertShareKyouInfoDAOIsUsable(t, dao)
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	if version := selectSchemaVersion(t, filename); version != CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO {
		t.Errorf("schema version = %q, want %q（バージョンの行が無いDBには現行バージョンが書き込まれる）", version, CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO)
	}
	// バージョンの行が無い＝現行バージョンとみなされるので、旧形式JSONは移行されずそのまま残る
	if legacy := selectFindQueryJSON(t, filename, "legacy"); legacy != `{"use_words": true, "words": ["w1"]}` {
		t.Errorf("バージョンの行が無いDBでは移行は走らないはず: %s", legacy)
	}
}

// SHARE_KYOU_INFO テーブルが未作成でバージョン番号だけ 1.0.0 のDBでも起動できること。
//
// スキーマ検査は CREATE TABLE より前に走るので、移行処理はテーブルの実在を
// 自分で確かめる必要がある。確かめずにSELECTすると no such table で起動が止まる。
func TestMigrateShareKyouInfoFrom100WithoutShareKyouInfoTable(t *testing.T) {
	filename := newShareKyouInfoDBWithStatements(t,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_SHARE_KYOU_INFO', '1.0.0');`,
	)

	ctx := context.Background()
	migrateShareKyouInfoDBForTest(t, filename)
	dao, err := NewShareKyouInfoDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("SHARE_KYOU_INFO が無くバージョン番号だけあるDBで、移行のあと開けていない: %v", err)
	}
	assertShareKyouInfoDAOIsUsable(t, dao)
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	if version := selectSchemaVersion(t, filename); version != CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO {
		t.Errorf("schema version = %q, want %q（移行対象の行が無くてもバージョンは更新される）", version, CURRENT_SCHEMA_VERSION_SHARE_KYOU_INFO_DAO)
	}
}

// 移行をもう一度走らせても二重移行されないこと（何度実行しても同じ結果になること）。migrate は何度呼んでもよい作り
func TestMigrateShareKyouInfoFrom100Idempotent(t *testing.T) {
	filename := newSchema100ShareKyouInfoDB(t, map[string]string{
		"legacy": `{"use_words": true, "words": ["w1"]}`,
	})

	migrateShareKyouInfoDBForTest(t, filename)
	first := selectFindQueryJSON(t, filename, "legacy")

	migrateShareKyouInfoDBForTest(t, filename)
	second := selectFindQueryJSON(t, filename, "legacy")

	ctx := context.Background()
	dao, err := NewShareKyouInfoDAOSQLite3Impl(ctx, filename)
	if err != nil {
		t.Fatalf("移行のあと開けていない: %v", err)
	}
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}

	if first != second {
		t.Errorf("migration should be idempotent:\nfirst:  %s\nsecond: %s", first, second)
	}
}

// DAO が 1.0.0 を開いた瞬間に移行せず、ErrMigrationRequired で止まって DB を書き換えないこと（ADR-0224）
func TestOldShareKyouInfoSchemaRefusesToOpenWithoutMigrate(t *testing.T) {
	legacy := `{"use_words": true, "words": ["w1"]}`
	filename := newSchema100ShareKyouInfoDB(t, map[string]string{"legacy": legacy})

	_, err := NewShareKyouInfoDAOSQLite3Impl(context.Background(), filename)
	if !errors.Is(err, sqlite3impl.ErrMigrationRequired) {
		t.Fatalf("err = %v, want ErrMigrationRequired", err)
	}
	if got := selectFindQueryJSON(t, filename, "legacy"); got != legacy {
		t.Errorf("DAO を開いただけで共有の検索条件が書き換えられた。移行は migrate の仕事: %s", got)
	}
	if version := selectSchemaVersion(t, filename); version != "1.0.0" {
		t.Errorf("schema version = %q, want 1.0.0（開いただけでバージョンが進んだ）", version)
	}
}
