// Package migration はデータの形の更新（移行）を、バージョン番号つきの手順として持つ。
//
// 手順を実行するのは `migrate` サブコマンドだけで、実行する前に手順が触る DB をバックアップする。
// サーバは起動時に CheckBeforeStart で「やることのある手順が残っていないか」を確かめ、
// 残っていれば起動を拒否して migrate を案内する。DAO は開いた瞬間に移行しない
// （古いバージョンは sqlite3impl.ErrMigrationRequired で止まる）。
//
// 新しい移行は、DAO のコンストラクタではなくここの steps に手順として足すこと。
// documents/adr/0224-data-migration-runs-only-by-explicit-migrate.md
package migration

import (
	"context"
	"errors"
	"fmt"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// CurrentDataVersion はこのバイナリが扱うデータのバージョン。手順を足したら上げる。
//
// バイナリのバージョンの文字列（package.json の値）とは比べない。開発版は "-dev" が付き、
// version.json が埋め込まれないテストやオプションなしの go build では取れないので、比べる基準にならない。
const CurrentDataVersion = 3

// dataVersionKey は configs/server_config.db の GKILL_META_INFO でデータのバージョンを持つキー。
// server_config.db は起動時に最初に開かれ、どのホームにもあるのでここに置く。
const dataVersionKey = "DATA_VERSION"

// ServerConfigDBName はデータのバージョンを持つ設定 DB のファイル名。このファイルが無いホームは新規とみなす。
const ServerConfigDBName = "server_config.db"

// ErrDowngrade は、記録されたデータのバージョンがこのバイナリより新しいことを表す。
var ErrDowngrade = cli_lang.Error("データのバージョンがこの gkill より新しい（新しいバージョンの gkill で移行したデータを古い gkill で開こうとしている）", "the data version is newer than this gkill (data migrated by a newer gkill is being opened with an older gkill)")

// ErrMigrationPending は、やることのある移行手順が残っていることを表す。
var ErrMigrationPending = cli_lang.Error("移行が済んでいない", "migration is pending")

// Step は移行手順の1つ。From のバージョンのデータを To のバージョンにする。
type Step struct {
	From        int
	To          int
	Description string

	// DescriptionEn は Description の英語。表示言語が日本語でない利用者に出す（cli_lang。TestStepsHaveEnglishDescription が確かめる）
	DescriptionEn string

	// ConfigDBs は手順が触る設定 DB のファイル名（configs/ からの相対）。移行の前にバックアップする
	ConfigDBs []string

	// Needed はやることがあるかを返す。DB を書き換えない（起動時の確認からも呼ぶ）
	Needed func(ctx context.Context, configDir string) (bool, error)

	// Run は手順を実行する。何度実行しても同じ結果になるようにすること（途中で失敗した移行をもう一度実行するため）
	Run func(ctx context.Context, configDir string) error
}

// description は利用者の表示言語に合わせた手順の説明を返す。
func (s Step) description() string {
	return cli_lang.Text(s.Description, s.DescriptionEn)
}

// steps は登録済みの手順。From の昇順に並べ、バージョンを飛ばさないこと（TestStepsAreContiguous が確かめる）。
var steps = []Step{
	stepMoveDAOAutoMigrations,
	stepAccountPasswordlessLocalLogin,
	stepHomeRelativePaths,
}

// Status は移行の要否を調べた結果。
type Status struct {
	// Fresh は configs/server_config.db がまだ無い（新規のホーム）ことを表す
	Fresh bool

	// RecordedVersion は記録されたデータのバージョン。記録が無ければ nil（バージョン管理が入る前のホームはこの形）
	RecordedVersion *int

	// Pending はやることのある手順（From の昇順）
	Pending []Step
}

// Downgrade は記録されたデータのバージョンがこのバイナリより新しいかを返す。
func (s *Status) Downgrade() bool {
	return s.RecordedVersion != nil && *s.RecordedVersion > CurrentDataVersion
}

// UpToDate は移行することが無く、バージョンの記録も現行と一致しているかを返す。
func (s *Status) UpToDate() bool {
	return len(s.Pending) == 0 && s.RecordedVersion != nil && *s.RecordedVersion == CurrentDataVersion
}

// Inspect は configDir のデータについて、移行の要否を DB を書き換えずに調べる。
func Inspect(ctx context.Context, configDir string) (*Status, error) {
	return inspect(ctx, configDir, steps)
}

func inspect(ctx context.Context, configDir string, registered []Step) (*Status, error) {
	status := &Status{}
	serverConfigDBPath := filepath.Join(configDir, ServerConfigDBName)
	if _, err := os.Stat(serverConfigDBPath); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			status.Fresh = true
			return status, nil
		}
		return nil, fmt.Errorf("error at stat %s: %w", serverConfigDBPath, err)
	}

	recorded, err := readDataVersion(ctx, serverConfigDBPath)
	if err != nil {
		return nil, err
	}
	status.RecordedVersion = recorded
	if status.Downgrade() {
		return status, nil
	}

	// 記録されたバージョンに関わらず、全手順に「やることがあるか」を聞く。記録されたバージョンで手順を飛ばすと、
	// 古い形の DB だけが（同期や手動での書き戻しで）届いたホームで「最新です」と答えたまま、
	// DAO が起動を拒否し続ける（抜け出す手段が無くなる）。Needed は読み取り専用で軽い。
	for _, step := range registered {
		needed, err := step.Needed(ctx, configDir)
		if err != nil {
			return nil, fmt.Errorf("error at check migration step %d→%d (%s): %w", step.From, step.To, step.Description, err)
		}
		if needed {
			status.Pending = append(status.Pending, step)
		}
	}
	return status, nil
}

// CheckBeforeStart はサーバを起動してよいかを、DB を書き換えずに確かめる。
//
// 拒否するのは、データのバージョンがこのバイナリより新しいとき（ErrDowngrade）と、
// やることのある手順が残っているとき（ErrMigrationPending）だけ。バージョンの記録が無くても、
// やることが無ければ起動させる（バージョン管理が入る前に作られ、既に移行済みのホームを止めないため）。
// fresh は新規のホームかどうかで、新規なら呼び出し側が起動後に RecordCurrentDataVersion を呼ぶ。
func CheckBeforeStart(ctx context.Context, configDir string) (fresh bool, err error) {
	status, err := Inspect(ctx, configDir)
	if err != nil {
		return false, err
	}
	if status.Fresh {
		return true, nil
	}
	if status.Downgrade() {
		return false, fmt.Errorf(cli_lang.Text("データのバージョン %d、この gkill のデータのバージョン %d: %w", "data version %d, data version of this gkill %d: %w"), *status.RecordedVersion, CurrentDataVersion, ErrDowngrade)
	}
	if len(status.Pending) != 0 {
		return false, fmt.Errorf("%s: %w", describeSteps(status.Pending), ErrMigrationPending)
	}
	return false, nil
}

// RefusalMessage は起動を拒否したときに利用者へ見せる文を作る。何を打てばよいかまで言う。
func RefusalMessage(err error, appName string, gkillHomeDir string) string {
	command := fmt.Sprintf("%s --gkill_home_dir %q migrate", appName, gkillHomeDir)
	switch {
	case errors.Is(err, ErrDowngrade):
		return fmt.Sprintf(cli_lang.Text("gkill を起動できません: %v\n新しいバージョンの gkill を使ってください（このデータは新しいバージョンで移行済みです）。", "cannot start gkill: %v\nUse a newer gkill (this data has been migrated by a newer version)."), err)
	case errors.Is(err, ErrMigrationPending), errors.Is(err, sqlite3impl.ErrMigrationRequired):
		return fmt.Sprintf(cli_lang.Text("gkill を起動できません: %v\nサーバを止めた状態で、次を実行してからもう一度起動してください（先にバックアップを取ります）:\n  %s", "cannot start gkill: %v\nWith the server stopped, run the following, then start it again (a backup is taken first):\n  %s"), err, command)
	default:
		return fmt.Sprintf(cli_lang.Text("gkill を起動できません（データのバージョンの確認に失敗）: %v", "cannot start gkill (failed to check the data version): %v"), err)
	}
}

// RecordCurrentDataVersion は新規のホームに現行のデータのバージョンを書く。
// 新規のホームは今の形で作られるので、移行することは無い。
func RecordCurrentDataVersion(ctx context.Context, configDir string) error {
	return writeDataVersion(ctx, filepath.Join(configDir, ServerConfigDBName), CurrentDataVersion)
}

// Options は Migrate の入力。
type Options struct {
	ConfigDir string

	// BackupRootDir はバックアップを置く親ディレクトリ（$GKILL_HOME/backups）
	BackupRootDir string

	// Now はバックアップのディレクトリ名に使う時刻
	Now time.Time

	// DryRun なら、やることを並べるだけで何も書かない
	DryRun bool
}

// Migrate は残っている手順を、触る DB をバックアップしてから実行し、データのバージョンを記録する。
// やることが無ければバージョンの記録だけを書く（DryRun なら何もしない）。何度呼んでも同じ結果になる。
func Migrate(ctx context.Context, opts Options, out io.Writer) error {
	return migrate(ctx, opts, steps, out)
}

func migrate(ctx context.Context, opts Options, registered []Step, out io.Writer) error {
	status, err := inspect(ctx, opts.ConfigDir, registered)
	if err != nil {
		return err
	}
	if status.Fresh {
		fmt.Fprintln(out, cli_lang.Text("新しいホームなので、移行することはありません。", "This is a new home, so there is nothing to migrate."))
		return nil
	}
	if status.Downgrade() {
		return fmt.Errorf(cli_lang.Text("データのバージョン %d、この gkill のデータのバージョン %d: %w", "data version %d, data version of this gkill %d: %w"), *status.RecordedVersion, CurrentDataVersion, ErrDowngrade)
	}
	if status.UpToDate() {
		fmt.Fprintf(out, cli_lang.Text("データは最新です（データのバージョン %d）。\n", "The data is up to date (data version %d).\n"), CurrentDataVersion)
		return nil
	}

	if len(status.Pending) == 0 {
		// やることは無いが、バージョンの記録が無い（バージョン管理が入る前に作られて、既に移行済みのホーム）
		if opts.DryRun {
			fmt.Fprintf(out, cli_lang.Text("移行することはありません。データのバージョン %d を記録します（--dry_run なので書きません）。\n", "Nothing to migrate. Data version %d will be recorded (not written because of --dry_run).\n"), CurrentDataVersion)
			return nil
		}
		if err := writeDataVersion(ctx, filepath.Join(opts.ConfigDir, ServerConfigDBName), CurrentDataVersion); err != nil {
			return err
		}
		fmt.Fprintf(out, cli_lang.Text("移行することはありません。データのバージョン %d を記録しました。\n", "Nothing to migrate. Recorded data version %d.\n"), CurrentDataVersion)
		return nil
	}

	fmt.Fprintln(out, cli_lang.Text("移行する手順:", "Migration steps:"))
	for _, step := range status.Pending {
		fmt.Fprintf(out, "  %d → %d: %s\n", step.From, step.To, step.description())
	}
	if opts.DryRun {
		fmt.Fprintln(out, cli_lang.Text("--dry_run なので、何も書きません。", "Nothing is written because of --dry_run."))
		return nil
	}

	backupDir, err := backupConfigDBs(ctx, opts, status)
	if err != nil {
		return fmt.Errorf(cli_lang.Text("バックアップに失敗したので移行しません: %w", "the backup failed, so nothing is migrated: %w"), err)
	}
	fmt.Fprintf(out, cli_lang.Text("バックアップ: %s\n", "Backup: %s\n"), backupDir)

	for _, step := range status.Pending {
		if err := step.Run(ctx, opts.ConfigDir); err != nil {
			return fmt.Errorf(cli_lang.Text("移行の手順 %d → %d（%s）に失敗しました。バックアップは %s にあります: %w", "migration step %d → %d (%s) failed. The backup is in %s: %w"), step.From, step.To, step.description(), backupDir, err)
		}
		fmt.Fprintf(out, cli_lang.Text("済み: %d → %d: %s\n", "Done: %d → %d: %s\n"), step.From, step.To, step.description())
	}

	if err := writeDataVersion(ctx, filepath.Join(opts.ConfigDir, ServerConfigDBName), CurrentDataVersion); err != nil {
		return err
	}
	fmt.Fprintf(out, cli_lang.Text("移行が終わりました（データのバージョン %d）。\n", "Migration finished (data version %d).\n"), CurrentDataVersion)
	return nil
}

// backupConfigDBs は、残っている手順が触る設定 DB とデータのバージョンを持つ server_config.db を
// VACUUM INTO でコピーする。ファイルのコピーではなく VACUUM INTO にするのは、書き途中のジャーナルを
// 含まない一貫したコピーを取るため。
func backupConfigDBs(ctx context.Context, opts Options, status *Status) (string, error) {
	from := 0
	if status.RecordedVersion != nil {
		from = *status.RecordedVersion
	}
	backupDir := filepath.Join(opts.BackupRootDir, fmt.Sprintf("migrate_%d_to_%d_%s", from, CurrentDataVersion, opts.Now.Format("20060102T150405")))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return "", fmt.Errorf("error at create backup directory %s: %w", backupDir, err)
	}

	names := []string{ServerConfigDBName}
	for _, step := range status.Pending {
		for _, name := range step.ConfigDBs {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		src := filepath.Join(opts.ConfigDir, name)
		if _, err := os.Stat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := vacuumInto(ctx, src, filepath.Join(backupDir, name)); err != nil {
			return "", err
		}
	}
	return backupDir, nil
}

func vacuumInto(ctx context.Context, src string, dst string) error {
	db, err := sqlite3impl.OpenExistingDBReadOnly(src)
	if err != nil {
		return err
	}
	defer sqlite3impl.CloseQuietly(db)
	if _, err := db.ExecContext(ctx, `VACUUM INTO ?`, dst); err != nil {
		return fmt.Errorf("error at backup %s to %s: %w", src, dst, err)
	}
	return nil
}

func readDataVersion(ctx context.Context, serverConfigDBPath string) (*int, error) {
	db, err := sqlite3impl.OpenExistingDBReadOnly(serverConfigDBPath)
	if err != nil {
		return nil, err
	}
	defer sqlite3impl.CloseQuietly(db)
	value, found, err := sqlite3impl.ReadMetaInfoValue(ctx, db, dataVersionKey)
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, nil
	}
	version, err := strconv.Atoi(value)
	if err != nil {
		return nil, fmt.Errorf(cli_lang.Text("データのバージョンの記録が読めない（%q）: %w", "cannot read the recorded data version (%q): %w"), value, err)
	}
	return &version, nil
}

func writeDataVersion(ctx context.Context, serverConfigDBPath string, version int) error {
	db, err := sqlite3impl.OpenExistingConfigDBForMigration(serverConfigDBPath)
	if err != nil {
		return err
	}
	defer sqlite3impl.CloseQuietly(db)
	return sqlite3impl.WriteMetaInfoValue(ctx, db, dataVersionKey, strconv.Itoa(version))
}

func describeSteps(pending []Step) string {
	var sb strings.Builder
	for i, step := range pending {
		if i > 0 {
			sb.WriteString(" / ")
		}
		fmt.Fprintf(&sb, "%d → %d: %s", step.From, step.To, step.description())
	}
	return sb.String()
}
