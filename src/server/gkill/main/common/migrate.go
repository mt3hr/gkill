package common

import (
	"context"
	"errors"
	"fmt"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/spf13/cobra"
)

// migrateDryRun は --dry_run。やることを並べるだけで何も書かない。
var migrateDryRun bool

// MigrateCmd はデータの形を現行のバージョンへ移行する。
//
// サーバを止めた状態で実行する（稼働中なら何もせずに止まる）。移行の前に、手順が触る設定 DB を
// $GKILL_HOME/backups/ へコピーする。やることが無ければ何もせず成功する（何度呼んでもよい）。
// サーバは移行が済んでいないデータでは起動しない（InitGkillServerAPI の checkDataVersionBeforeStart）。
// documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md
var MigrateCmd = &cobra.Command{
	Use:           "migrate",
	Short:         "データの形式を、この gkill のバージョンへ移行する（先にバックアップを取る。サーバを止めて実行する）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		err := runMigrate(cmd.Context(), migrateRunOptionsForHome(migrateDryRun), os.Stdout)
		if err != nil {
			// main の gkill_log.Fatal はログファイルにしか書かない（--log none なら何も残らない）。
			// 「サーバを止めて」「バックアップはここ」は打った人が読む必要があるので、stderr にも出す
			fmt.Fprintf(os.Stderr, cli_lang.Text("migrate に失敗しました: %v\n", "migrate failed: %v\n"), err)
		}
		return err
	},
}

func init() {
	MigrateCmd.Flags().BoolVar(&migrateDryRun, "dry_run", false, "やることを並べるだけで、何も書かない")
}

// migrateRunOptions は runMigrate の入力。ServerRunning はテストで差し替える。
type migrateRunOptions struct {
	ConfigDir     string
	BackupRootDir string
	Now           time.Time
	DryRun        bool

	// ServerRunning はこのホームのサーバが待ち受けているかを返す。address は案内に出す宛先
	ServerRunning func(ctx context.Context, configDir string) (running bool, address string, err error)
}

// migrateRunOptionsForHome は、このホーム（--gkill_home_dir）に対する migrate の入力を組み立てる。
// migrate サブコマンドとデスクトップアプリ版の起動前（MigrateBeforeAppStart）で同じ入力を使う。
func migrateRunOptionsForHome(dryRun bool) migrateRunOptions {
	gkillHomeDir := filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir))
	return migrateRunOptions{
		ConfigDir:     filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir)),
		BackupRootDir: filepath.Join(gkillHomeDir, "backups"),
		Now:           time.Now(),
		DryRun:        dryRun,
		ServerRunning: localServerIsListening,
	}
}

// MigrateBeforeAppStart は、デスクトップアプリ版（gkill）がサーバを組み立てる前に migrate を実行する。
//
// Android の APK ラッパが同梱サーバの起動前に migrate を呼ぶのと同じ扱い（ADR-0224）。gkill.exe は
// コンソールを持たないウィンドウだけのアプリで、起動を拒否しても理由と実行するコマンドを見せる場所が無い。
// zip の exe を差し替えるだけの更新で「ダブルクリックしても何も起きない」にしないため、ラッパである
// アプリ自身が移行する。中身は migrate サブコマンドと同じで、移行の前に設定 DB をバックアップし、
// このホームのサーバが動いていれば何もせずに止まり、やることが無ければ何もしない。
// サーバ版（gkill_server）は起動時に移行しない（明示実行だけ）ので、ここからは呼ばない。
func MigrateBeforeAppStart(ctx context.Context, out io.Writer) error {
	return runMigrate(ctx, migrateRunOptionsForHome(false), out)
}

// StartupFailureMessage は、InitGkillServerAPI の失敗を利用者に見せる文にする。
// データのバージョンで起動を拒否したときは、実行するコマンドまで示す（RefusalMessage と同じ文）。
func StartupFailureMessage(err error) string {
	if errors.Is(err, migration.ErrMigrationPending) || errors.Is(err, migration.ErrDowngrade) || errors.Is(err, sqlite3impl.ErrMigrationRequired) {
		return migration.RefusalMessage(err, AppName, filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir)))
	}
	return fmt.Sprintf(cli_lang.Text("gkill を起動できません: %v", "cannot start gkill: %v"), err)
}

// runMigrate は migrate の本体。出力は out へ書き、失敗は error で返す（main が exit 1 にする）。
func runMigrate(ctx context.Context, opts migrateRunOptions, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}
	status, err := migration.Inspect(ctx, opts.ConfigDir)
	if err != nil {
		return fmt.Errorf("error at inspect data version: %w", err)
	}

	// 書くことがあるときだけ、稼働中のサーバを確かめる。--dry_run と「やることなし」は読むだけなので止めない。
	// 新規のホームでは server_config.db を開かない（開くとファイルを作ってしまう）。
	if !opts.DryRun && !status.Fresh && !status.UpToDate() && !status.Downgrade() && opts.ServerRunning != nil {
		running, address, err := opts.ServerRunning(ctx, opts.ConfigDir)
		if err != nil {
			return fmt.Errorf(cli_lang.Text("サーバが動いているかを確認できなかったので、移行しません: %w", "could not check whether the server is running, so nothing is migrated: %w"), err)
		}
		if running {
			return fmt.Errorf(cli_lang.Text("サーバが動いています（%s）。サーバを止めてから migrate を実行してください", "the server is running (%s). Stop the server, then run migrate"), address)
		}
	}

	return migration.Migrate(ctx, migration.Options{
		ConfigDir:     opts.ConfigDir,
		BackupRootDir: opts.BackupRootDir,
		Now:           opts.Now,
		DryRun:        opts.DryRun,
	}, out)
}

// localServerIsListening は server_config.db の待受アドレス（--address があればそちら）へ TCP で繋いでみる。
// 繋がればこのホームのサーバが動いているとみなす。
func localServerIsListening(ctx context.Context, configDir string) (bool, string, error) {
	serverConfigDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, filepath.Join(configDir, migration.ServerConfigDBName))
	if err != nil {
		return false, "", fmt.Errorf("error at create server config dao: %w", err)
	}
	defer func() {
		if err := serverConfigDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close server config dao", "error", fmt.Sprintf("%q", err))
		}
	}()
	serverConfigs, err := serverConfigDAO.GetAllServerConfigs(ctx)
	if err != nil {
		return false, "", fmt.Errorf("error at get all server configs: %w", err)
	}
	configured := ""
	for _, sc := range serverConfigs {
		if sc.EnableThisDevice {
			configured = sc.Address
			break
		}
	}
	address := dialableAddress(gkill_options.ResolveServerAddress(configured))
	if address == "" {
		return false, "", nil
	}
	conn, err := net.DialTimeout("tcp", address, time.Second)
	if err != nil {
		return false, address, nil
	}
	if err := conn.Close(); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at close probe connection", "error", fmt.Sprintf("%q", err))
	}
	return true, address, nil
}

// dialableAddress は待受アドレスを、このマシンから繋ぐ宛先へ直す。
// ホスト部が空・全インターフェース（":9999" / "0.0.0.0:9999" / "[::]:9999"）ならループバックへ繋ぐ。
func dialableAddress(listenAddress string) string {
	host, port, err := net.SplitHostPort(listenAddress)
	if err != nil || port == "" {
		return ""
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port)
}

// checkDataVersionBeforeStart は、データの移行が済んでいるかをサーバを組み立てる前に確かめる。
//
// 拒否するときは理由と打つコマンドを stderr へ直接出す。gkill_log.Fatal はログファイルにしか書かないので、
// そのままでは Android・E2E・コンソールのどれにも理由が見えない。
// fresh（新規のホーム）なら、呼び出し側が組み立てのあとで現行のデータのバージョンを記録する。
func checkDataVersionBeforeStart(ctx context.Context, stderr io.Writer) (fresh bool, err error) {
	configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
	fresh, err = migration.CheckBeforeStart(ctx, configDir)
	if err != nil {
		gkillHomeDir := filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir))
		fmt.Fprintln(stderr, migration.RefusalMessage(err, AppName, gkillHomeDir))
		return false, err
	}
	return fresh, nil
}

// recordDataVersionForFreshHome は新規のホームに現行のデータのバージョンを書く。
// 失敗しても起動は止めない（次の migrate で記録される。記録が無くても、やることが無ければ起動はできる）。
func recordDataVersionForFreshHome(ctx context.Context) {
	configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
	if err := migration.RecordCurrentDataVersion(ctx, configDir); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Log(ctx, gkill_log.Warn, "新規のホームにデータのバージョンを記録できませんでした", "error", fmt.Sprintf("%q", err))
	}
}
