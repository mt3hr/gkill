package common

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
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

// migrate サブコマンドとデスクトップ版の起動前の移行（MigrateBeforeAppStart）は、同じホームの configs と
// backups を使い、書き込む前にこのホームのサーバの稼働を確かめる。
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

// デスクトップ版の起動前の移行は、未移行のホームを移行して、そのまま起動できる状態にする。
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

// 起動を拒否した理由をウィンドウで見せるときも、データのバージョンでの拒否なら実行するコマンドまで示す。
func TestStartupFailureMessage(t *testing.T) {
	savedHomeDir := gkill_options.GkillHomeDir
	t.Cleanup(func() { gkill_options.GkillHomeDir = savedHomeDir })
	gkill_options.GkillHomeDir = t.TempDir()

	pending := StartupFailureMessage(fmt.Errorf("手順 1 → 2: %w", migration.ErrMigrationPending))
	if !strings.Contains(pending, "--gkill_home_dir") || !strings.Contains(pending, " migrate") {
		t.Errorf("未移行の拒否で打つコマンドが無い: %s", pending)
	}
	other := StartupFailureMessage(errors.New("error at open account db"))
	if !strings.Contains(other, "error at open account db") {
		t.Errorf("元のエラーが文に無い: %s", other)
	}
	if strings.Contains(other, " migrate") {
		t.Errorf("データのバージョンと関係ない失敗で migrate を案内した: %s", other)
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
