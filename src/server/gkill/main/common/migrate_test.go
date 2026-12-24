package common

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

// newHomeNeedingMigration は、移行の要る（account.db がスキーマ 1.0.0 の）configs ディレクトリを作る。
func newHomeNeedingMigration(t *testing.T) string {
	t.Helper()
	configDir := t.TempDir()
	ctx := context.Background()
	serverConfigDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(configDir, migration.ServerConfigDBName))
	if err != nil {
		t.Fatalf("NewServerConfigDAOSQLite3Impl failed: %v", err)
	}
	if err := serverConfigDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	db, err := sql.Open("sqlite", "file:"+filepath.Join(configDir, "account.db"))
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	defer db.Close()
	for _, stmt := range []string{
		`CREATE TABLE "ACCOUNT" (USER_ID PRIMARY KEY NOT NULL, PASSWORD_SHA256, IS_ADMIN NOT NULL, IS_ENABLE NOT NULL, PASSWORD_RESET_TOKEN);`,
		`CREATE TABLE GKILL_META_INFO (KEY NOT NULL, VALUE, PRIMARY KEY(KEY));`,
		`INSERT INTO GKILL_META_INFO(KEY, VALUE) VALUES('SCHEMA_VERSION_ACCOUNT', '1.0.0');`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			t.Fatalf("failed to exec %q: %v", stmt, err)
		}
	}
	return configDir
}

func serverRunningStub(running bool) func(context.Context, string) (bool, string, error) {
	return func(context.Context, string) (bool, string, error) {
		return running, "127.0.0.1:19999", nil
	}
}

func stillNeedsMigration(t *testing.T, configDir string) bool {
	t.Helper()
	status, err := migration.Inspect(context.Background(), configDir)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	return len(status.Pending) != 0
}

// サーバの稼働中は移行しない。稼働中のサーバが設定 DB を開いたまま書き換えると、移行の途中の形を読む。
func TestRunMigrateRefusesWhileServerRunning(t *testing.T) {
	configDir := newHomeNeedingMigration(t)
	err := runMigrate(context.Background(), migrateRunOptions{
		ConfigDir:     configDir,
		BackupRootDir: filepath.Join(t.TempDir(), "backups"),
		Now:           time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		ServerRunning: serverRunningStub(true),
	}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "止めて") {
		t.Fatalf("err = %v, サーバを止めるよう案内して止まるはず", err)
	}
	if !stillNeedsMigration(t, configDir) {
		t.Error("サーバの稼働中なのに移行した")
	}
}

// --dry_run は読むだけなので、サーバが動いていても止めない。
func TestRunMigrateDryRunWorksWhileServerRunning(t *testing.T) {
	configDir := newHomeNeedingMigration(t)
	probed := false
	out := &bytes.Buffer{}
	err := runMigrate(context.Background(), migrateRunOptions{
		ConfigDir:     configDir,
		BackupRootDir: filepath.Join(t.TempDir(), "backups"),
		Now:           time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		DryRun:        true,
		ServerRunning: func(context.Context, string) (bool, string, error) {
			probed = true
			return true, "", nil
		},
	}, out)
	if err != nil {
		t.Fatalf("runMigrate failed: %v", err)
	}
	if probed {
		t.Error("--dry_run でサーバの稼働を確かめた（読むだけなので要らない）")
	}
	if !stillNeedsMigration(t, configDir) {
		t.Error("--dry_run で移行した")
	}
}

func TestRunMigrateMigratesWhenServerStopped(t *testing.T) {
	configDir := newHomeNeedingMigration(t)
	out := &bytes.Buffer{}
	err := runMigrate(context.Background(), migrateRunOptions{
		ConfigDir:     configDir,
		BackupRootDir: filepath.Join(t.TempDir(), "backups"),
		Now:           time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		ServerRunning: serverRunningStub(false),
	}, out)
	if err != nil {
		t.Fatalf("runMigrate failed: %v\n%s", err, out.String())
	}
	if stillNeedsMigration(t, configDir) {
		t.Error("移行されていない")
	}
}

func TestDialableAddress(t *testing.T) {
	cases := map[string]string{
		":9999":           "127.0.0.1:9999",
		"0.0.0.0:9999":    "127.0.0.1:9999",
		"[::]:9999":       "127.0.0.1:9999",
		"127.0.0.1:9998":  "127.0.0.1:9998",
		"192.0.2.10:9999": "192.0.2.10:9999", // ドキュメント用のアドレス範囲（RFC 5737）
		"":                "",
		"9999":            "",
	}
	for listen, want := range cases {
		if got := dialableAddress(listen); got != want {
			t.Errorf("dialableAddress(%q) = %q, want %q", listen, got, want)
		}
	}
}

// migrate サブコマンドは、このホームの configs と backups を使い、書き込む前にこのホームのサーバの稼働を確かめる。
func TestMigrateRunOptionsForHome(t *testing.T) {
	savedConfigDir, savedHomeDir := gkill_options.ConfigDir, gkill_options.GkillHomeDir
	t.Cleanup(func() {
		gkill_options.ConfigDir, gkill_options.GkillHomeDir = savedConfigDir, savedHomeDir
	})
	homeDir := t.TempDir()
	gkill_options.GkillHomeDir = homeDir
	gkill_options.ConfigDir = filepath.Join(homeDir, "configs")

	opts := migrateRunOptionsForHome(false)
	if opts.ConfigDir != filepath.Join(homeDir, "configs") {
		t.Errorf("ConfigDir = %q", opts.ConfigDir)
	}
	if opts.BackupRootDir != filepath.Join(homeDir, "backups") {
		t.Errorf("BackupRootDir = %q, want <home>/backups", opts.BackupRootDir)
	}
	if opts.DryRun {
		t.Error("DryRun = true, want false")
	}
	if opts.ServerRunning == nil {
		t.Error("ServerRunning が nil（稼働中のサーバのデータを書き換える）")
	}
	if !migrateRunOptionsForHome(true).DryRun {
		t.Error("migrateRunOptionsForHome(true).DryRun = false")
	}
}

// migrate は、未移行のホームを移行して、そのまま起動できる状態にする。
func TestMigrateForHomeMakesPendingHomeStartable(t *testing.T) {
	configDir := newHomeNeedingMigration(t)
	savedConfigDir, savedHomeDir := gkill_options.ConfigDir, gkill_options.GkillHomeDir
	t.Cleanup(func() {
		gkill_options.ConfigDir, gkill_options.GkillHomeDir = savedConfigDir, savedHomeDir
	})
	gkill_options.ConfigDir = configDir
	gkill_options.GkillHomeDir = t.TempDir()

	opts := migrateRunOptionsForHome(false)
	// 実際のポートへ繋ぎに行かない（開発機で動いているサーバを「このホームのサーバ」と取り違える）
	opts.ServerRunning = serverRunningStub(false)
	out := &bytes.Buffer{}
	if err := runMigrate(context.Background(), opts, out); err != nil {
		t.Fatalf("runMigrate failed: %v\n%s", err, out.String())
	}
	if _, err := migration.CheckBeforeStart(context.Background(), configDir); err != nil {
		t.Errorf("移行したのに起動を拒否された: %v", err)
	}
}

// 復元したバックアップの設定が元のホームを指したままなら、migrate の終わりに件数とパスを知らせる。
// 「最新です」と --dry_run のどちらでも出す（データの形式が最新のバックアップを復元した人が一番困る）。
func TestMigrateCmdNotesWriteFilesOutsideHome(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	homeDir := filepath.Join(root, "restored")
	configDir := filepath.Join(homeDir, "configs")
	savedConfigDir, savedHomeDir, savedDryRun := gkill_options.ConfigDir, gkill_options.GkillHomeDir, migrateDryRun
	t.Cleanup(func() {
		gkill_options.ConfigDir, gkill_options.GkillHomeDir, migrateDryRun = savedConfigDir, savedHomeDir, savedDryRun
		MigrateCmd.SetOut(nil)
	})
	gkill_options.ConfigDir = configDir
	gkill_options.GkillHomeDir = homeDir
	t.Setenv("GKILL_HOME", homeDir)

	run := func(dryRun bool) string {
		t.Helper()
		migrateDryRun = dryRun
		out := &bytes.Buffer{}
		MigrateCmd.SetOut(out)
		if err := MigrateCmd.RunE(MigrateCmd, nil); err != nil {
			t.Fatalf("migrate failed: %v\n%s", err, out.String())
		}
		return out.String()
	}

	const note = "このホームの外を指しています"
	if got := run(false); strings.Contains(got, note) {
		t.Errorf("新しいホームで知らせた:\n%s", got)
	}
	if _, err := os.Stat(configDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("新しいホームに configs を作った: %v", err)
	}

	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	serverConfigDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(configDir, migration.ServerConfigDBName))
	if err != nil {
		t.Fatalf("NewServerConfigDAOSQLite3Impl failed: %v", err)
	}
	if _, err := serverConfigDAO.AddServerConfig(ctx, &server_config.ServerConfig{Device: "TestPC", EnableThisDevice: true, UserDataDirectory: "$GKILL_HOME/datas"}); err != nil {
		t.Fatalf("AddServerConfig failed: %v", err)
	}
	if err := serverConfigDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	original := filepath.Join(root, "gkill", "datas", "testuser", "Kmemo.db")
	repositoryDAO, err := user_config.NewRepositoryDAOSQLite3Impl(ctx, filepath.Join(configDir, "user_config.db"))
	if err != nil {
		t.Fatalf("NewRepositoryDAOSQLite3Impl failed: %v", err)
	}
	if err := repositoryDAO.Close(ctx); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	// AddRepository は種類ごとに書き込み先が1つずつそろっていることを確かめるので、1件だけの設定は直接書く
	db, err := sql.Open("sqlite", "file:"+filepath.Join(configDir, "user_config.db"))
	if err != nil {
		t.Fatalf("failed to open db: %v", err)
	}
	_, err = db.ExecContext(ctx, `INSERT INTO REPOSITORY VALUES ('outside', 'testuser', 'TestPC', 'kmemo', ?, 1, 1, 0, 1)`, original)
	if closeErr := db.Close(); closeErr != nil {
		t.Fatalf("Close failed: %v", closeErr)
	}
	if err != nil {
		t.Fatalf("insert repository failed: %v", err)
	}
	if err := migration.RecordCurrentDataVersion(ctx, configDir); err != nil {
		t.Fatalf("RecordCurrentDataVersion failed: %v", err)
	}

	for _, dryRun := range []bool{false, true} {
		got := run(dryRun)
		if !strings.Contains(got, "1 件が、"+note) || !strings.Contains(got, original) {
			t.Errorf("--dry_run=%v で件数とパスを知らせない:\n%s", dryRun, got)
		}
	}
}

// 起動を拒否するとき、理由と打つコマンドを stderr に出す（gkill_log.Fatal はログファイルにしか書かない）。
func TestCheckDataVersionBeforeStartPrintsCommand(t *testing.T) {
	configDir := newHomeNeedingMigration(t)
	savedConfigDir, savedHomeDir := gkill_options.ConfigDir, gkill_options.GkillHomeDir
	t.Cleanup(func() {
		gkill_options.ConfigDir, gkill_options.GkillHomeDir = savedConfigDir, savedHomeDir
	})
	gkill_options.ConfigDir = configDir
	gkill_options.GkillHomeDir = filepath.Dir(configDir)

	stderr := &bytes.Buffer{}
	_, err := checkDataVersionBeforeStart(context.Background(), stderr)
	if !errors.Is(err, migration.ErrMigrationPending) {
		t.Fatalf("err = %v, want ErrMigrationPending", err)
	}
	if !strings.Contains(stderr.String(), "--gkill_home_dir") || !strings.Contains(stderr.String(), " migrate") {
		t.Errorf("stderr に打つコマンドが無い: %s", stderr.String())
	}
}
