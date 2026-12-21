package migration

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	_ "modernc.org/sqlite"
)

// testNow はバックアップのディレクトリ名に使う固定時刻（テスト由来の切りのよい値）
var testNow = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// execStatements は filename に SQL を順に実行する（無ければ作る）。古い形の DB を組み立てるのに使う。
func execStatements(t *testing.T, filename string, stmts ...string) {
	t.Helper()
	db, err := sql.Open("sqlite", "file:"+filename)
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	for _, stmt := range stmts {
		if _, err := db.ExecContext(context.Background(), stmt); err != nil {
			t.Fatalf("failed to exec %q: %v", stmt, err)
		}
	}
}

// newHomeWithServerConfig は server_config.db だけがある（データのバージョンの記録が無い）configs ディレクトリを作る。
func newHomeWithServerConfig(t *testing.T) string {
	t.Helper()
	configDir := t.TempDir()
	ctx := context.Background()
	dao, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(configDir, ServerConfigDBName))
	if err != nil {
		t.Fatalf("NewServerConfigDAOSQLite3Impl failed: %v", err)
	}
	if err := dao.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	return configDir
}

// putSchema100AccountDB は configDir にスキーマ 1.0.0 の account.db を置く。
func putSchema100AccountDB(t *testing.T, configDir string) {
	t.Helper()
	execStatements(t, filepath.Join(configDir, "account.db"),
		`CREATE TABLE "ACCOUNT" (USER_ID PRIMARY KEY NOT NULL, PASSWORD_SHA256, IS_ADMIN NOT NULL, IS_ENABLE NOT NULL, PASSWORD_RESET_TOKEN);`,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_ACCOUNT', '1.0.0');`,
		`INSERT INTO ACCOUNT(USER_ID, PASSWORD_SHA256, IS_ADMIN, IS_ENABLE, PASSWORD_RESET_TOKEN) VALUES('testuser', 'x', 0, 1, NULL);`,
	)
}

// putSchema100ShareKyouInfoDB は configDir にスキーマ 1.0.0 の share_kyou_info.db を置く（旧形式の検索条件を1行持つ）。
func putSchema100ShareKyouInfoDB(t *testing.T, configDir string) {
	t.Helper()
	execStatements(t, filepath.Join(configDir, "share_kyou_info.db"),
		`CREATE TABLE "SHARE_KYOU_INFO" (ID PRIMARY KEY NOT NULL, USER_ID NOT NULL, DEVICE NOT NULL, SHARE_TITLE NOT NULL, SHARE_ID NOT NULL, FIND_QUERY_JSON NOT NULL, VIEW_TYPE NOT NULL);`,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_SHARE_KYOU_INFO', '1.0.0');`,
		`INSERT INTO SHARE_KYOU_INFO VALUES('legacy', 'testuser', 'device1', 'title', 'share_legacy', '{"use_words": true, "words": ["w1"]}', 'rykv');`,
	)
}

// putCurrentConfigDBs は現行の DAO で account.db と share_kyou_info.db を作る（移行済みのホームの形）。
func putCurrentConfigDBs(t *testing.T, configDir string) {
	t.Helper()
	ctx := context.Background()
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(configDir, "account.db"))
	if err != nil {
		t.Fatalf("NewAccountDAOSQLite3Impl failed: %v", err)
	}
	if err := accountDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	shareDAO, err := share_kyou_info.NewShareKyouInfoDAOSQLite3Impl(ctx, filepath.Join(configDir, "share_kyou_info.db"))
	if err != nil {
		t.Fatalf("NewShareKyouInfoDAOSQLite3Impl failed: %v", err)
	}
	if err := shareDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
}

func mkdirAll(t *testing.T, dir string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
}

func recordedVersion(t *testing.T, configDir string) *int {
	t.Helper()
	version, err := readDataVersion(context.Background(), filepath.Join(configDir, ServerConfigDBName))
	if err != nil {
		t.Fatalf("readDataVersion failed: %v", err)
	}
	return version
}

func accountNeedsMigration(t *testing.T, configDir string) bool {
	t.Helper()
	needed, err := checkConfigDB(context.Background(), filepath.Join(configDir, "account.db"), account.AccountSchemaMigrationNeeded)
	if err != nil {
		t.Fatalf("checkConfigDB failed: %v", err)
	}
	return needed
}

func listBackupDirs(t *testing.T, backupRoot string) []string {
	t.Helper()
	entries, err := os.ReadDir(backupRoot)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	return names
}

// TestStepsAreContiguous は、手順が 0 からバージョンを飛ばさずに並び、最後が CurrentDataVersion で終わることを確かめる。
// 飛ぶと、そのバージョンのデータが「やることなし」と判定されたまま古い形で残る。
func TestStepsAreContiguous(t *testing.T) {
	want := 0
	for _, step := range steps {
		if step.From != want || step.To != want+1 {
			t.Fatalf("手順 %d→%d は %d→%d であるべき（バージョンを飛ばさない・From の昇順）", step.From, step.To, want, want+1)
		}
		if step.Needed == nil || step.Run == nil || step.Description == "" {
			t.Errorf("手順 %d→%d に Needed / Run / Description が無い", step.From, step.To)
		}
		want = step.To
	}
	if want != CurrentDataVersion {
		t.Errorf("最後の手順の To = %d, want CurrentDataVersion = %d", want, CurrentDataVersion)
	}
}

func TestCheckBeforeStartTreatsMissingServerConfigAsFresh(t *testing.T) {
	configDir := t.TempDir()
	fresh, err := CheckBeforeStart(context.Background(), configDir)
	if err != nil {
		t.Fatalf("CheckBeforeStart failed: %v", err)
	}
	if !fresh {
		t.Error("server_config.db の無いホームは新規とみなすはず")
	}
	if _, err := os.Stat(filepath.Join(configDir, ServerConfigDBName)); !errors.Is(err, os.ErrNotExist) {
		t.Error("確認だけで server_config.db が作られた")
	}
}

// バージョン管理が入る前に作られて既に移行済みのホーム（記録が無い）は、止めずに起動させる。
// 止めると、今動いている本番・Android・サンプルデータが、やることも無いのに起動しなくなる。
func TestCheckBeforeStartAllowsMigratedHomeWithoutRecord(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putCurrentConfigDBs(t, configDir)

	fresh, err := CheckBeforeStart(context.Background(), configDir)
	if err != nil {
		t.Fatalf("CheckBeforeStart failed: %v", err)
	}
	if fresh {
		t.Error("server_config.db のあるホームを新規とみなした")
	}
	if recordedVersion(t, configDir) != nil {
		t.Error("確認だけでデータのバージョンが書かれた（書くのは migrate と新規作成だけ）")
	}
}

func TestCheckBeforeStartRefusesPendingMigration(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putSchema100AccountDB(t, configDir)

	_, err := CheckBeforeStart(context.Background(), configDir)
	if !errors.Is(err, ErrMigrationPending) {
		t.Fatalf("err = %v, want ErrMigrationPending", err)
	}
	if !accountNeedsMigration(t, configDir) {
		t.Error("確認だけで account.db が移行された")
	}
}

func TestCheckBeforeStartRefusesDowngrade(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	if err := writeDataVersion(context.Background(), filepath.Join(configDir, ServerConfigDBName), CurrentDataVersion+1); err != nil {
		t.Fatalf("writeDataVersion failed: %v", err)
	}
	_, err := CheckBeforeStart(context.Background(), configDir)
	if !errors.Is(err, ErrDowngrade) {
		t.Fatalf("err = %v, want ErrDowngrade", err)
	}
	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: t.TempDir(), Now: testNow}, &bytes.Buffer{}); !errors.Is(err, ErrDowngrade) {
		t.Fatalf("Migrate err = %v, want ErrDowngrade", err)
	}
}

// 移行はバックアップを取ってから走り、終わったらデータのバージョンを記録する。もう一度呼んでも何もしない。
func TestMigrateBacksUpThenMigratesAndIsIdempotent(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putSchema100AccountDB(t, configDir)
	putSchema100ShareKyouInfoDB(t, configDir)
	backupRoot := filepath.Join(t.TempDir(), "backups")
	ctx := context.Background()

	out := &bytes.Buffer{}
	if err := Migrate(ctx, Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, out); err != nil {
		t.Fatalf("Migrate failed: %v\n%s", err, out.String())
	}

	if accountNeedsMigration(t, configDir) {
		t.Error("account.db が移行されていない")
	}
	shareNeeded, err := checkConfigDB(ctx, filepath.Join(configDir, "share_kyou_info.db"), share_kyou_info.ShareKyouInfoSchemaMigrationNeeded)
	if err != nil {
		t.Fatalf("checkConfigDB failed: %v", err)
	}
	if shareNeeded {
		t.Error("share_kyou_info.db が移行されていない")
	}
	if got := recordedVersion(t, configDir); got == nil || *got != CurrentDataVersion {
		t.Errorf("データのバージョンの記録 = %v, want %d", got, CurrentDataVersion)
	}

	// バックアップには移行前の形が残っている
	backups := listBackupDirs(t, backupRoot)
	wantBackup := "migrate_0_to_" + strconv.Itoa(CurrentDataVersion) + "_20240101T000000"
	if len(backups) != 1 || backups[0] != wantBackup {
		t.Fatalf("バックアップ = %v, want [%s]", backups, wantBackup)
	}
	backupNeeded, err := checkConfigDB(ctx, filepath.Join(backupRoot, wantBackup, "account.db"), account.AccountSchemaMigrationNeeded)
	if err != nil {
		t.Fatalf("checkConfigDB(backup) failed: %v", err)
	}
	if !backupNeeded {
		t.Error("バックアップの account.db が移行前の形ではない（移行のあとでコピーした）")
	}
	for _, name := range []string{"share_kyou_info.db", ServerConfigDBName} {
		if _, err := os.Stat(filepath.Join(backupRoot, wantBackup, name)); err != nil {
			t.Errorf("バックアップに %s が無い: %v", name, err)
		}
	}

	// 2回目は何もしない（バックアップも増やさない）
	out.Reset()
	if err := Migrate(ctx, Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow.Add(time.Hour)}, out); err != nil {
		t.Fatalf("second Migrate failed: %v", err)
	}
	if !strings.Contains(out.String(), "最新") {
		t.Errorf("2回目の出力 = %q, 「最新」と言うはず", out.String())
	}
	if backups := listBackupDirs(t, backupRoot); len(backups) != 1 {
		t.Errorf("2回目でバックアップが増えた: %v", backups)
	}

	// 移行のあとは DAO で開ける
	if _, err := CheckBeforeStart(ctx, configDir); err != nil {
		t.Errorf("移行のあとも起動を拒否する: %v", err)
	}
}

func TestMigrateDryRunWritesNothing(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putSchema100AccountDB(t, configDir)
	backupRoot := filepath.Join(t.TempDir(), "backups")

	out := &bytes.Buffer{}
	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow, DryRun: true}, out); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if !strings.Contains(out.String(), "0 → 1") {
		t.Errorf("出力 = %q, やる手順を並べるはず", out.String())
	}
	if !accountNeedsMigration(t, configDir) {
		t.Error("--dry_run で account.db が移行された")
	}
	if recordedVersion(t, configDir) != nil {
		t.Error("--dry_run でデータのバージョンが書かれた")
	}
	if backups := listBackupDirs(t, backupRoot); len(backups) != 0 {
		t.Errorf("--dry_run でバックアップが作られた: %v", backups)
	}
}

// 移行済みで記録だけが無いホームでは、バックアップも手順も無しにバージョンだけを記録する。
func TestMigrateRecordsVersionWhenNothingPending(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putCurrentConfigDBs(t, configDir)
	backupRoot := filepath.Join(t.TempDir(), "backups")

	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if got := recordedVersion(t, configDir); got == nil || *got != CurrentDataVersion {
		t.Errorf("データのバージョンの記録 = %v, want %d", got, CurrentDataVersion)
	}
	if backups := listBackupDirs(t, backupRoot); len(backups) != 0 {
		t.Errorf("やることが無いのにバックアップを作った: %v", backups)
	}
}

// 新規のホームでは何も作らない（server_config.db を作ると、以後「新規」と判定できなくなる）。
func TestMigrateDoesNothingForFreshHome(t *testing.T) {
	configDir := t.TempDir()
	out := &bytes.Buffer{}
	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: filepath.Join(t.TempDir(), "backups"), Now: testNow}, out); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(configDir, ServerConfigDBName)); !errors.Is(err, os.ErrNotExist) {
		t.Error("新規のホームに server_config.db を作った")
	}
}

// 手順が途中で失敗したらバージョンを記録しない（次の migrate でやり直せる）。失敗のメッセージにバックアップの場所を出す。
func TestMigrateDoesNotRecordVersionWhenStepFails(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	backupRoot := filepath.Join(t.TempDir(), "backups")
	failing := []Step{{
		From: 0, To: 1, Description: "失敗する手順",
		Needed: func(context.Context, string) (bool, error) { return true, nil },
		Run:    func(context.Context, string) error { return errors.New("boom") },
	}}

	err := migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, failing, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), backupRoot) {
		t.Fatalf("err = %v, バックアップの場所を含む失敗になるはず", err)
	}
	if recordedVersion(t, configDir) != nil {
		t.Error("手順が失敗したのにデータのバージョンを記録した")
	}
}

func TestRecordCurrentDataVersion(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	if err := RecordCurrentDataVersion(context.Background(), configDir); err != nil {
		t.Fatalf("RecordCurrentDataVersion failed: %v", err)
	}
	if got := recordedVersion(t, configDir); got == nil || *got != CurrentDataVersion {
		t.Errorf("データのバージョンの記録 = %v, want %d", got, CurrentDataVersion)
	}
}

func TestRefusalMessageNamesTheCommand(t *testing.T) {
	message := RefusalMessage(ErrMigrationPending, "gkill_server", filepath.Join("home", "gkill"))
	if !strings.Contains(message, "gkill_server --gkill_home_dir") || !strings.Contains(message, " migrate") {
		t.Errorf("拒否の文に打つコマンドが無い: %s", message)
	}
	if message := RefusalMessage(sqlite3impl.ErrMigrationRequired, "gkill", "home"); !strings.Contains(message, "gkill --gkill_home_dir") {
		t.Errorf("DAO の ErrMigrationRequired でも打つコマンドを案内するはず: %s", message)
	}
}

// 記録されたバージョンが新しくても、全手順に「やることがあるか」を聞く。古い account.db だけが届いたホームで
// 「最新です」と答えたまま起動を拒否し続けないように。
func TestInspectAsksEveryStepEvenWhenRecordedVersionIsCurrent(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putSchema100AccountDB(t, configDir)
	if err := writeDataVersion(context.Background(), filepath.Join(configDir, ServerConfigDBName), CurrentDataVersion); err != nil {
		t.Fatalf("writeDataVersion failed: %v", err)
	}
	status, err := Inspect(context.Background(), configDir)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	// 手順 2→3（保存先の書き方）だけは記録されたバージョンを見る。古い書き方のままでも起動できるため（ADR-0233）
	if len(status.Pending) != 2 || status.Pending[0].From != 0 || status.Pending[1].From != 1 {
		t.Errorf("Pending = %+v, want 手順 0→1 と 1→2（記録されたバージョンで手順を飛ばした）", status.Pending)
	}
	if status.UpToDate() {
		t.Error("古い account.db があるのに最新と判定した")
	}
}

// 1.1.0 の account.db（バージョンの記録の無いホーム）では、手順 0→1 は要らず 1→2 だけが要る。0→1 の判定がエラーにならない。
func TestInspectOnSchema110HomeNeedsOnlyStep0002(t *testing.T) {
	configDir := newHomeWithServerConfig(t)
	putSchema100AccountDB(t, configDir)
	ctx := context.Background()
	if err := runOnConfigDB(ctx, filepath.Join(configDir, "account.db"), account.MigrateAccount100To110); err != nil {
		t.Fatalf("MigrateAccount100To110 failed: %v", err)
	}
	status, err := Inspect(ctx, configDir)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	if len(status.Pending) != 1 || status.Pending[0].From != 1 {
		t.Fatalf("Pending = %+v, want 手順 1→2 だけ", status.Pending)
	}
	if err := Migrate(ctx, Options{ConfigDir: configDir, BackupRootDir: filepath.Join(t.TempDir(), "backups"), Now: testNow}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if accountNeedsMigration(t, configDir) {
		t.Error("移行のあとも account.db が古い")
	}
}

// TestMain は表示言語を日本語に固定する。文言を比べるテストが、テストを回す PC の表示言語で変わらないように（cli_lang）。
func TestMain(m *testing.M) {
	restore := cli_lang.SetJapaneseForTest(true)
	code := m.Run()
	restore()
	os.Exit(code)
}

// 手順の説明は英語も持つ。日本語でない Windows のコンソール画面（サンプルデータの LAUNCH）やインストーラーに出るため。
func TestStepsHaveEnglishDescription(t *testing.T) {
	for _, step := range steps {
		if step.DescriptionEn == "" {
			t.Errorf("手順 %d→%d に DescriptionEn が無い", step.From, step.To)
		}
		for _, r := range step.DescriptionEn {
			if r > 0x7f {
				t.Errorf("手順 %d→%d の DescriptionEn に ASCII でない文字がある: %q", step.From, step.To, step.DescriptionEn)
				break
			}
		}
	}
}

// 表示言語が日本語でなければ、移行の案内も起動を拒否する文も英語で出る。
func TestMigrateMessagesFollowUILanguage(t *testing.T) {
	restore := cli_lang.SetJapaneseForTest(false)
	defer restore()

	configDir := newHomeWithServerConfig(t)
	putCurrentConfigDBs(t, configDir)
	backupRoot := filepath.Join(t.TempDir(), "backups")
	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, &bytes.Buffer{}); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	out := &bytes.Buffer{}
	if err := Migrate(context.Background(), Options{ConfigDir: configDir, BackupRootDir: backupRoot, Now: testNow}, out); err != nil {
		t.Fatalf("Migrate failed: %v", err)
	}
	if want := "The data is up to date (data version " + strconv.Itoa(CurrentDataVersion) + ").\n"; out.String() != want {
		t.Errorf("out = %q, want %q", out.String(), want)
	}

	message := RefusalMessage(ErrMigrationPending, "gkill_server", "home")
	if !strings.HasPrefix(message, "cannot start gkill: migration is pending\n") {
		t.Errorf("拒否の文が英語でない: %s", message)
	}
}
