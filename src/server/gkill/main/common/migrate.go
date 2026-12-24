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
		err := runMigrate(cmd.Context(), migrateRunOptionsForHome(migrateDryRun), cmd.OutOrStdout())
		if err != nil {
			// main の gkill_log.Fatal はログファイルにしか書かない（--log none なら何も残らない）。
			// 「サーバを止めて」「バックアップはここ」は打った人が読む必要があるので、stderr にも出す
			fmt.Fprintf(os.Stderr, cli_lang.Text("migrate に失敗しました: %v\n", "migrate failed: %v\n"), err)
			return err
		}
		noteWriteFilesOutsideHome(cmd.Context(), filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir)), cmd.OutOrStdout())
		return nil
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

// noteWriteFilesOutsideHome は、記録の書き込み先がホームの外を指していれば、件数とパスを知らせる。
//
// 復元したバックアップでは、「移行することはありません」と出たあとに試しに記録すると、元のデータへ書き込む。
// 起動時にも知らせる（warnWriteRepositoriesOutsideHome）が、ウィンドウの無い起動では誰にも見えないので、
// 復元したあとに必ず打つ migrate でも知らせる。利用者がわざと外を選んでいることもあるので、失敗にはしない（ADR-0233）。
// runMigrate の中では出さない。インストーラーの setup も runMigrate を呼び、進み具合の表示に使っている。
func noteWriteFilesOutsideHome(ctx context.Context, configDir string, out io.Writer) {
	if ctx == nil {
		ctx = context.Background()
	}
	files, err := migration.WriteFilesOutsideHome(ctx, configDir)
	if err != nil {
		// 移行は済んでいる。知らせるための読み取りの失敗で、migrate を失敗にしない
		slog.Log(ctx, gkill_log.Warn, "error at find write files outside of gkill home", "error", fmt.Sprintf("%q", err))
		return
	}
	if len(files) == 0 {
		return
	}
	fmt.Fprintf(out, cli_lang.Text(
		"注意: 記録の書き込み先のうち %d 件が、このホームの外を指しています。migrate は書き換えません。バックアップを復元して試しているときは、このまま起動して記録すると、元のデータに書き込みます。\n",
		"Note: %d of the places records are written to are outside this home. migrate does not change them. If you are trying out a restored backup, starting gkill and adding records as it is writes to the original data.\n"), len(files))
	for _, file := range files {
		fmt.Fprintf(out, "  %s\n", file)
	}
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
