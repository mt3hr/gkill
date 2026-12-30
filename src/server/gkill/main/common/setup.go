package common

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/spf13/cobra"
)

// setup のアカウントの作り方（--account）。
const (
	setupAccountQuick  = "quick"
	setupAccountCustom = "custom"
	setupAccountKeep   = "keep"
)

// setupAdminUserID は初回起動でサーバが作る管理者（gkill_server_api.go）。
const setupAdminUserID = "admin"

// setupFallbackUserID は Windows の利用者名が利用者 ID に使えないときの名前。
const setupFallbackUserID = "user"

// setupServerWaitTimeout はタスクから起動したサーバが応答するまで待つ上限。新規のホームは設定 DB の作成から始まるので長めにとる。
const setupServerWaitTimeout = 2 * time.Minute

var (
	setupAccount     string
	setupAccountFile string
	setupPlugins     string
	setupPluginsFrom string
	setupComponents  string
	setupAIClients   string
	setupAIKind      string
	setupPluginLang  string
	// setupPluginArchive は --plugin_archive_sources（on / off / ""）
	setupPluginArchive string
	// setupPluginGuideFile は --plugin_guide_file（データの入れ方の説明の書き出し先）
	setupPluginGuideFile string
)

// SetupCmd は Windows インストーラーがファイルをコピーしたあとの手順を、決まった順で全部行う。
//
//  1. migrate（データの形の移行。ADR-0224）
//  2. ログオン時タスクの登録
//  3. 同梱プラグインを揃える（サーバが止まっているうちに。動いていると exe を上書きできない）
//  4. タスクを起動し、サーバが応答するまで待つ
//  5. アカウントを作る（quick は、一般の利用者がもういれば作らない。起動中のサーバの既存 API を呼び出す HTTP クライアント。DB は直接書かない）
//  6. プラグインの取り込み元のフォルダを作る（利用者を作り終えてから。先にあると、サーバが新しい利用者の初期化を止める。ADR-0327）
//  7. AI アプリへの登録（--ai_clients を渡されたときだけ。ai_clients.go。ADR-1005）
//
// どれも何度実行しても同じ結果になり、修復・更新ではインストールと同じ手順をもう一度通す。順序はここ（Go）が持ち、インストーラーの Pascal には持たせない。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
var SetupCmd = &cobra.Command{
	Use:           "setup",
	Short:         "インストール後の手順（migrate・自動起動・プラグイン・アカウント）をまとめて行う（Windows インストーラーが呼ぶ）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		controller, err := newAutostartControllerFromFlags(cmd)
		if err != nil {
			return err
		}
		gkillHomeDir := filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir))
		configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
		from := setupPluginsFrom
		if from == "" {
			from = defaultPluginInstallFrom()
		}
		plugins := parsePluginSelection(setupPlugins)
		if cmd.Flags().Changed("components") {
			if cmd.Flags().Changed("plugins") {
				return errors.New("--plugins と --components は同時に指定できません")
			}
			plugins = pluginSelectionFromComponents(setupComponents)
		}
		pluginLanguage := ""
		if setupPluginLang != "" {
			// インストーラーの言語（Inno の [Languages] の名前 = ja / en / …）。対応外は何かを変える前に止める
			pluginLanguage = sdk.NormalizeLanguage(setupPluginLang)
			if pluginLanguage == "" {
				return fmt.Errorf("--plugin_language に使えない言語です: %s（使えるのは %s）", setupPluginLang, strings.Join(sdk.SupportedLanguages, " / "))
			}
		}
		pluginArchiveSources, err := parsePluginArchiveSources(setupPluginArchive)
		if err != nil {
			return err
		}
		var aiClients func(ctx context.Context, endpoint *LocalServerEndpoint, out io.Writer) error
		if cmd.Flags().Changed("ai_clients") {
			aiClients, err = setupAIClientsStep(setupAIClients, setupAIKind)
			if err != nil {
				return err
			}
		}
		err = runSetup(cmd.Context(), setupRunOptions{
			Account:           setupAccount,
			AccountFile:       setupAccountFile,
			Plugins:           plugins,
			PluginsFrom:       from,
			PluginLanguage:    pluginLanguage,
			InitPluginConf:    runPluginInitConfig,
			PluginArchive:     pluginArchiveSources,
			PrintPluginConf:   runPluginPrintConfig,
			PreparePluginData: runPluginPrepareDataFolder,
			PluginGuideFile:   setupPluginGuideFile,
			HomeDir:           gkillHomeDir,
			ConfigDir:         configDir,
			Autostart:         controller,
			Migrate:           defaultSetupMigrate(gkillHomeDir, configDir),
			WaitServer:        waitLocalServer(configDir, setupServerWaitTimeout),
			NewPassword:       newRandomPassword,
			WindowsUser:       currentWindowsUserName,
			IssueAdminSess:    issueLocalAdminSession,
			AIClients:         aiClients,
		}, os.Stdout)
		if err != nil {
			// インストーラーは出力を画面に出す。ログファイルだけに書くと、失敗の理由が誰にも見えない
			fmt.Fprintf(os.Stderr, "setup に失敗しました: %v\n", err)
		}
		return err
	},
}

// setupDetectCmd は、インストーラーが「今あるアカウントを使う」と画面に出すために、一般の利用者を1行ずつ出す。
var setupDetectCmd = &cobra.Command{
	Use:           "detect",
	Short:         "今ある有効な一般の利用者を user_id=<ID> の形で1行ずつ出す（何も変えない）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	// 状態を見るだけなので、親の PersistentPreRun（ログを開き、ホームにフォルダーを作る）を通さない
	PersistentPreRun: func(_ *cobra.Command, _ []string) { InitGkillOptions() },
	RunE: func(cmd *cobra.Command, _ []string) error {
		err := runSetupDetect(cmd.Context(), filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir)), os.Stdout)
		if err != nil {
			fmt.Fprintf(os.Stderr, "setup detect に失敗しました: %v\n", err)
		}
		return err
	},
}

func runSetupDetect(ctx context.Context, configDir string, out io.Writer) error {
	userIDs, err := account.ListEnabledGeneralUserIDs(ctx, filepath.Join(configDir, "account.db"))
	if err != nil {
		return err
	}
	for _, userID := range userIDs {
		fmt.Fprintf(out, "user_id=%s\n", userID)
	}
	return nil
}

func init() {
	SetupCmd.AddCommand(setupDetectCmd)
	SetupCmd.Flags().StringVar(&setupAccount, "account", setupAccountKeep, "アカウントの作り方: quick（Windows の利用者名で作り、パスワードなしで入れる設定にする。一般の利用者がもういれば、作らずに今のまま使う） / custom（--account_file の内容で作る） / keep（変えない）")
	SetupCmd.Flags().StringVar(&setupAccountFile, "account_file", "", "custom の入力（key=value の行。user_id / password / admin_password / passwordless_local_login）。読んだら消す")
	SetupCmd.Flags().StringVar(&setupPlugins, "plugins", pluginSelectionKeep, "同梱プラグイン: keep（入っているものを入れ替えるだけ） / none（同梱のものを全部外す） / 名前のカンマ区切り（指定したものだけにする）")
	SetupCmd.Flags().StringVar(&setupComponents, "components", "", "インストーラーで選ばれたコンポーネント（WizardSelectedComponents のまま。plugins\\<名前> だけを取り出し、選ばれたとおりにする）")
	SetupCmd.Flags().StringVar(&setupPluginLang, "plugin_language", "", "同梱プラグインの表示の言語（ja / en / zh / ko / es / fr / de）。置いたプラグインの config.json に language が無いときだけ書く（あれば利用者の選択を残す）。省略すると書かない")
	SetupCmd.Flags().StringVar(&setupPluginArchive, "plugin_archive_sources", "", "ログを読む同梱プラグインに、取り込み元のログをプラグインのフォルダへ保管させるか（on / off）。置いたプラグインのうち対応するものの config.json の archive_sources を上書きする。省略すると書かない（雛形のデフォルトはオン）")
	SetupCmd.Flags().StringVar(&setupPluginGuideFile, "plugin_guide_file", "", "置いた同梱プラグインのデータの入れ方の説明を書き出すファイル（UTF-8。インストーラーが最後の画面に出す）。省略すると書かない")
	SetupCmd.Flags().StringVar(&setupPluginsFrom, "plugins_from", "", "同梱プラグインのフォルダ（デフォルトはこの exe の隣の plugins/）")
	SetupCmd.Flags().StringVar(&setupAIClients, "ai_clients", "", "MCP サーバを登録する AI アプリ（ai_clients の --clients と同じ名前のカンマ区切り）。渡すと、選ばなかったアプリからは gkill が書いたままの設定項目を外す。省略すると何も変えない")
	SetupCmd.Flags().StringVar(&setupAIKind, "ai_kind", "read", "AI に許す操作: read（読み取りだけ） / readwrite（読み書き）")
	SetupCmd.Flags().StringVar(&autostartTaskName, "task_name", defaultAutostartTaskName, "ログオン時タスクの名前")
	SetupCmd.Flags().StringVar(&autostartLauncher, "launcher", "", "タスクが起動する gkill_launcher.exe（デフォルトはこの exe の隣）")
}

// pluginSelectionFromComponents はインストーラーの選択（"main,plugins,plugins\gkill_plugin_codex" のような並び）から
// 同梱プラグインの名前だけを取り出す。Inno はコンポーネント名を小文字で返すので、同梱プラグインの名前（manifest の name）が小文字であることを前提にする
// （ビルドが小文字でない名前を止める）。何も選ばれていなければ「同梱のものを全部外す」（none と同じ）。
func pluginSelectionFromComponents(components string) pluginSelection {
	names := []string{}
	for _, component := range strings.Split(components, ",") {
		component = strings.TrimSpace(component)
		name, ok := strings.CutPrefix(strings.ReplaceAll(component, "/", "\\"), "plugins\\")
		if !ok || name == "" || slices.Contains(names, name) {
			continue
		}
		names = append(names, name)
	}
	return pluginSelection{Names: names}
}

// setupAutostart は setup が使うログオン時タスクの操作（テストで差し替える）。
type setupAutostart interface {
	Register(ctx context.Context, out io.Writer) error
	Start(ctx context.Context, out io.Writer) error
	Stop(ctx context.Context, out io.Writer) error
}

// setupRunOptions は runSetup の入力。外へ出る操作はすべて差し替えられるようにしてある。
type setupRunOptions struct {
	Account     string
	AccountFile string
	Plugins     pluginSelection
	PluginsFrom string
	HomeDir     string
	ConfigDir   string
	// PluginLanguage は置いた同梱プラグインの config.json に書く言語（"" なら書かない）。setup_plugin_language.go
	PluginLanguage string
	// InitPluginConf はプラグインに config.json の雛形を置かせる（--gkill-init-config）
	InitPluginConf initPluginConfigFunc
	// PluginArchive は置いた同梱プラグインの archive_sources に書く値（on / off。"" なら書かない）。setup_plugin_archive.go
	PluginArchive string
	// PrintPluginConf はプラグインのデフォルトの config.json を読む（--gkill-print-config。保管に対応するかを見る）
	PrintPluginConf printPluginConfigFunc
	// PreparePluginData はプラグインに取り込み元のフォルダを作らせる（--gkill-prepare-data-folder）
	PreparePluginData preparePluginDataFolderFunc
	// PluginGuideFile はデータの入れ方の説明を書き出すファイル（"" なら書かない）
	PluginGuideFile string

	Autostart setupAutostart
	// Migrate はデータの形式の移行（手順1の migrate と同じ）
	Migrate func(ctx context.Context, out io.Writer) error
	// WaitServer はサーバが応答するまで待ち、宛先を返す
	WaitServer func(ctx context.Context) (*LocalServerEndpoint, error)
	// NewPassword は捨てる前提の乱数のパスワードを作る（quick）
	NewPassword func() (string, error)
	// WindowsUser は Windows の利用者名（DOMAIN\ を除く前）を返す
	WindowsUser func() (string, error)
	// IssueAdminSess は自己発行の管理者セッション（password_admin.go）
	IssueAdminSess func(ctx context.Context, configDBRootDir string, device string) (string, func(), error)
	// AIClients は AI アプリへの登録（nil なら触らない）。失敗しても gkill 自体は使えるので、ほかの手順を終えてから失敗を返す
	AIClients func(ctx context.Context, endpoint *LocalServerEndpoint, out io.Writer) error
}

// setupAccountInput はアカウントを作るときの入力。
type setupAccountInput struct {
	UserID        string
	Password      string
	AdminPassword string
	// Passwordless は、この実行で作ったアカウントに「同じ PC からならパスワードなし」のフラグを付けるか（ADR-0715）
	Passwordless bool
}

// runSetup は setup の本体。手順の順序はここだけが持つ。
func runSetup(ctx context.Context, opts setupRunOptions, out io.Writer) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// 入力を先に読む（何かを変える前に、入力の誤りで止める）。custom の入力ファイルはパスワードを含むので、読んだらすぐ消す
	input, err := resolveSetupAccountInput(opts)
	if err != nil {
		return err
	}

	// 移行の前に読むので、古い形の account.db でも読める関数を使う（読み取り専用。新規のホームでは何も作らない）
	generalUserIDs, listErr := account.ListEnabledGeneralUserIDs(ctx, filepath.Join(opts.ConfigDir, "account.db"))
	if listErr != nil && input != nil {
		// 既にアカウントがあるか分からないまま作ると、別のアカウントで開くようになってしまう
		return fmt.Errorf("今あるアカウントを確かめられません: %w", listErr)
	}

	// クイックは、もう一般の利用者がいればアカウントを作らず、設定も変えない。
	// 作ると、フラグ（ADR-0715）が付くのは新しいほうだけなので、以後は記録の無いアカウントへ自動でログインしてしまう
	// ただし、前の setup が途中で止まって残った利用者（フラグは付いたがパスワードが未設定で、誰も入れない）なら続きから作る
	if opts.Account == setupAccountQuick && slices.Equal(generalUserIDs, []string{input.UserID}) {
		unfinished, err := account.IsPasswordlessFlaggedWithoutPassword(ctx, filepath.Join(opts.ConfigDir, "account.db"), input.UserID)
		if err != nil {
			return fmt.Errorf("今あるアカウントを確かめられません: %w", err)
		}
		if unfinished {
			generalUserIDs = nil
		}
	}
	if opts.Account == setupAccountQuick && len(generalUserIDs) != 0 {
		fmt.Fprintf(out, "今あるアカウント（%s）をそのまま使います（新しいアカウントは作りません）\n", strings.Join(generalUserIDs, ", "))
		input = nil
		opts.Plugins = pluginSelectionForExistingUser(opts.Plugins)
	}

	// プラグインを揃える先の利用者。アカウントを作る・指定されたならその利用者、変えないなら既にいる一般の利用者（ちょうど1人のとき）。
	// 利用者を決められないとき（一般の利用者が0人・2人以上）は、プラグインに触らずに続ける。名前を挙げた指定なら止める
	pluginUserID := ""
	if input != nil {
		pluginUserID = input.UserID
		if slices.Contains(generalUserIDs, input.UserID) {
			opts.Plugins = pluginSelectionForExistingUser(opts.Plugins)
		}
	} else {
		err := listErr
		if err == nil {
			pluginUserID, err = soleGeneralUserID(generalUserIDs)
		}
		if err != nil && !opts.Plugins.Keep {
			return err
		}
	}

	// インストーラーはファイルをコピーする前に止めているが、setup を単独で実行したときのためにここでも止める（止まっていれば何もしない）。
	// 動いたままだと migrate が止まり、プラグインの exe も上書きできない
	fmt.Fprintln(out, "== gkill を止める")
	if err := opts.Autostart.Stop(ctx, out); err != nil {
		return err
	}

	fmt.Fprintln(out, "== データの移行（migrate）")
	if err := opts.Migrate(ctx, out); err != nil {
		return fmt.Errorf("データの移行に失敗しました: %w", err)
	}

	fmt.Fprintln(out, "== ログオン時の自動起動")
	if err := opts.Autostart.Register(ctx, out); err != nil {
		return err
	}

	fmt.Fprintln(out, "== プラグイン")
	bundledPlugins, installedPlugins, err := setupPluginsForUser(ctx, opts, pluginUserID, out)
	if err != nil {
		return err
	}

	fmt.Fprintln(out, "== gkill の起動")
	if err := opts.Autostart.Start(ctx, out); err != nil {
		return err
	}
	endpoint, err := opts.WaitServer(ctx)
	if err != nil {
		return fmt.Errorf("gkill が起動しませんでした（理由は %s を見てください）: %w",
			filepath.Join(opts.HomeDir, "logs", "gkill_server_console.log"), err)
	}

	userID := pluginUserID
	if input != nil {
		fmt.Fprintln(out, "== アカウント")
		if err := setupAccounts(ctx, opts, endpoint, *input, out); err != nil {
			return err
		}
		userID = input.UserID
	}

	if len(installedPlugins) != 0 && opts.PreparePluginData != nil {
		fmt.Fprintln(out, "== プラグインのデータのフォルダ")
		userDataDir := dao.UserDataDirIn(endpoint.UserDataDirectory, userID)
		guide := preparePluginDataFolders(ctx, pluginUserDirIn(opts.HomeDir, userID), userID, userDataDir, bundledPlugins, installedPlugins, opts.PluginLanguage, opts.PreparePluginData, out)
		// 入れ替えるだけ（keep）のときは、もう使っている利用者なので説明を出さない
		if opts.PluginGuideFile != "" && guide != "" && !opts.Plugins.Keep {
			// 説明を出せないだけなので、setup は止めない（設定画面でも見られる）
			if err := writePluginGuideFile(opts.PluginGuideFile, guide); err != nil {
				fmt.Fprintln(out, err)
			}
		}
	}

	var aiErr error
	if opts.AIClients != nil {
		fmt.Fprintln(out, "== AI 連携（MCP）")
		if err := opts.AIClients(ctx, endpoint, out); err != nil {
			aiErr = fmt.Errorf("AI 連携の設定に一部失敗しました（gkill はこのまま使えます。直したら、インストーラーの「AI 連携の設定を変える」でやり直せます）: %w", err)
		}
	}

	if userID != "" {
		fmt.Fprintf(out, "user_id: %s\n", userID)
	}
	fmt.Fprintf(out, "url: %s/\n", endpoint.BaseURL)
	return aiErr
}

// setupAIClientsStep は setup の AI 連携の手順を作る。入力の誤り（未対応のアプリ名・種別）は、何かを変える前にエラーにする。
func setupAIClientsStep(list string, kind string) (func(ctx context.Context, endpoint *LocalServerEndpoint, out io.Writer) error, error) {
	selected, err := newAIClientsManagerFromOptions(io.Discard).parseClients(list)
	if err != nil {
		return nil, err
	}
	if _, err := buildAIClientEntry(defaultAIClientEntryName, kind, "probe", "probe", nil); err != nil {
		return nil, err
	}
	return func(ctx context.Context, endpoint *LocalServerEndpoint, out io.Writer) error {
		entry, err := aiClientEntryForThisGkill(defaultAIClientEntryName, kind, endpoint)
		if err != nil {
			return err
		}
		return newAIClientsManagerFromOptions(out).Sync(ctx, selected, entry)
	}, nil
}

// resolveSetupAccountInput は --account に応じてアカウントの入力を作る。keep なら nil。
func resolveSetupAccountInput(opts setupRunOptions) (*setupAccountInput, error) {
	switch opts.Account {
	case setupAccountKeep, "":
		if opts.AccountFile != "" {
			removeSetupAccountFile(opts.AccountFile)
		}
		return nil, nil
	case setupAccountQuick:
		if opts.AccountFile != "" {
			removeSetupAccountFile(opts.AccountFile)
		}
		windowsUser := ""
		if opts.WindowsUser != nil {
			name, err := opts.WindowsUser()
			if err == nil {
				windowsUser = name
			}
		}
		userPassword, err := opts.NewPassword()
		if err != nil {
			return nil, err
		}
		adminPassword, err := opts.NewPassword()
		if err != nil {
			return nil, err
		}
		return &setupAccountInput{
			UserID:        quickSetupUserID(windowsUser),
			Password:      userPassword,
			AdminPassword: adminPassword,
			Passwordless:  true,
		}, nil
	case setupAccountCustom:
		if opts.AccountFile == "" {
			return nil, errors.New("--account custom には --account_file が必要です")
		}
		input, err := readSetupAccountFile(opts.AccountFile)
		removeSetupAccountFile(opts.AccountFile)
		if err != nil {
			return nil, err
		}
		if err := checkSetupPasswordLength(input); err != nil {
			return nil, err
		}
		// パスワードなしのフラグを付けるなら、パスワードは決めなくてよい。クイックと同じく「誰も知らないパスワード」を設定して捨てる
		// （パスワード未設定ではなく乱数にするのは、リセット待ちの利用者を必ずログインできないようにするという条件を守るため。ADR-0715）
		if input.Password == "" {
			if !input.Passwordless {
				return nil, errors.New("パスワードが空です。パスワードを決めるか、この PC からはパスワードなしで入る設定にしてください")
			}
			input.Password, err = opts.NewPassword()
			if err != nil {
				return nil, err
			}
		}
		return input, nil
	default:
		return nil, fmt.Errorf("--account は quick / custom / keep のどれかです（%q）", opts.Account)
	}
}

// setupMinPasswordLength は、custom で決めるパスワードの最小の文字数（仕様値）。
// 画面の MIN_PASSWORD_LENGTH（src/client/classes/register-first-account-password.ts）とインストーラーの検査と同じ値にする。
const setupMinPasswordLength = 8

// checkSetupPasswordLength は、custom で入れたパスワード（空でないもの）が短すぎないかを見る。
// 空欄は今までどおり（パスワードなしのフラグなら乱数を設定して捨てる。管理者は乱数を設定する）。
func checkSetupPasswordLength(input *setupAccountInput) error {
	if input.Password != "" && utf8.RuneCountInString(input.Password) < setupMinPasswordLength {
		return fmt.Errorf("パスワードは %d 文字以上にしてください", setupMinPasswordLength)
	}
	if input.AdminPassword != "" && utf8.RuneCountInString(input.AdminPassword) < setupMinPasswordLength {
		return fmt.Errorf("管理者のパスワードは %d 文字以上にしてください", setupMinPasswordLength)
	}
	return nil
}

// quickSetupUserID は Windows の利用者名から利用者 ID を作る。小文字にし、使えない形や admin と重なるときは user にする。
func quickSetupUserID(windowsUser string) string {
	name := windowsUser
	if index := strings.LastIndexAny(name, `\/`); index >= 0 {
		name = name[index+1:]
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" || name == setupAdminUserID || !account.IsValidUserID(name) {
		return setupFallbackUserID
	}
	return name
}

// readSetupAccountFile は custom の入力（key=value の行。UTF-8。先頭の BOM は取り除く）を読む。
func readSetupAccountFile(path string) (*setupAccountInput, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("アカウントの入力ファイルを開けません: %w", err)
	}
	defer func() {
		if err := file.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at close account file", "error", fmt.Sprintf("%q", err))
		}
	}()
	input := &setupAccountInput{Passwordless: true}
	seen := map[string]bool{}
	scanner := bufio.NewScanner(file)
	first := true
	for scanner.Scan() {
		line := scanner.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		line = strings.TrimRight(line, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			return nil, errors.New("アカウントの入力ファイルに key=value でない行があります")
		}
		key = strings.TrimSpace(key)
		seen[key] = true
		switch key {
		case "user_id":
			input.UserID = strings.TrimSpace(value)
		case "password":
			input.Password = value
		case "admin_password":
			input.AdminPassword = value
		case "passwordless_local_login":
			switch strings.ToLower(strings.TrimSpace(value)) {
			case "1", "true", "yes":
				input.Passwordless = true
			case "0", "false", "no":
				input.Passwordless = false
			default:
				return nil, fmt.Errorf("passwordless_local_login は true / false です（%q）", value)
			}
		default:
			return nil, fmt.Errorf("アカウントの入力ファイルに未対応の項目があります: %q", key)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("アカウントの入力ファイルを読めません: %w", err)
	}
	if !seen["user_id"] || input.UserID == "" {
		return nil, errors.New("アカウントの入力ファイルに user_id がありません")
	}
	if input.UserID == setupAdminUserID || !account.IsValidUserID(input.UserID) {
		return nil, fmt.Errorf("利用者 ID %q は使えません（英数字で始まる英数字・_・.・- の64文字まで。admin は管理者が使います）", input.UserID)
	}
	// password が空・無いときの扱いは、乱数のパスワードを作れる resolveSetupAccountInput が決める
	return input, nil
}

func removeSetupAccountFile(path string) {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		slog.Log(context.Background(), gkill_log.Warn, "アカウントの入力ファイルを消せませんでした", "error", fmt.Sprintf("%q", err))
	}
}

// soleGeneralUserID は有効な一般の利用者がちょうど1人ならその ID を返す（既にいる利用者のプラグインを入れ替えるときの相手）。
func soleGeneralUserID(generalUserIDs []string) (string, error) {
	if len(generalUserIDs) != 1 {
		return "", fmt.Errorf("プラグインを入れる利用者を決められません（一般の利用者が %d 人います）。`plugin install <利用者> <名前>` で入れてください", len(generalUserIDs))
	}
	return generalUserIDs[0], nil
}

// setupPluginsForUser は利用者のフォルダの同梱プラグインを --plugins に揃える。利用者が決まらない keep は何もしない。
// 同梱プラグインの一覧と、置いた（入れ替えた）ものの名前を返す。
func setupPluginsForUser(ctx context.Context, opts setupRunOptions, userID string, out io.Writer) ([]bundledPlugin, []string, error) {
	if userID == "" {
		fmt.Fprintln(out, "（入っている利用者が分からないので、プラグインは変更しません）")
		return nil, nil, nil
	}
	if opts.Plugins.Keep {
		if _, err := os.Stat(pluginUserDirIn(opts.HomeDir, userID)); errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(out, "（入っているプラグインはありません）")
			return nil, nil, nil
		}
	}
	bundled, err := listBundledPlugins(opts.PluginsFrom)
	if err != nil {
		if opts.Plugins.Keep && errors.Is(err, os.ErrNotExist) {
			fmt.Fprintln(out, "（同梱プラグインのフォルダがありません）")
			return nil, nil, nil
		}
		return nil, nil, err
	}
	userDir := pluginUserDirIn(opts.HomeDir, userID)
	installed, removed, err := syncBundledPlugins(userDir, bundled, opts.Plugins)
	for _, name := range installed {
		fmt.Fprintf(out, "installed: %s\n", name)
	}
	for _, name := range removed {
		fmt.Fprintf(out, "uninstalled: %s\n", name)
	}
	if opts.PluginLanguage != "" && opts.InitPluginConf != nil {
		setPluginLanguages(ctx, userDir, userID, bundled, installed, opts.PluginLanguage, opts.InitPluginConf, out)
	}
	if opts.PluginArchive != "" && opts.InitPluginConf != nil && opts.PrintPluginConf != nil {
		setPluginArchiveSources(ctx, userDir, userID, bundled, installed, opts.PluginArchive == pluginArchiveSourcesOn,
			opts.PluginLanguage, opts.InitPluginConf, opts.PrintPluginConf, out)
	}
	return bundled, installed, err
}

func pluginUserDirIn(homeDir string, userID string) string {
	return filepath.Join(homeDir, "plugins", userID)
}

// setupAccounts は起動中のサーバの既存 API でアカウントを作る（初回登録画面と同じ API。DB は直接書かない）。
//
//   - admin が初期状態（パスワード無し・リセットトークンあり）なら、トークンを account.db から読んでパスワードを設定する。
//     読むのはサーバへ入る前に要るトークンだけで、reset_password と同じ扱い（ADR-1004 の例外）
//   - 管理者のセッションは自己発行（issueLocalAdminSession）。quick は admin のパスワードを乱数にして捨てるので、
//     修復のときにログインし直す手段はこれしかない
//   - フラグ（ADR-0715）は、この実行で用意したアカウント（作ったか、未設定だったパスワードを設定するもの）にだけ付ける。
//     パスワードのあるアカウントの設定は変えない（管理者が外したフラグを戻さない）
//   - フラグはパスワードより先に付ける。パスワードを最後にすると「パスワードが未設定」がそのまま「用意が終わっていない」になり、
//     途中で失敗しても、やり直したときに続きから用意できる。逆の順だと、パスワード（クイックは誰も知らない乱数）だけが決まって
//     フラグの無い、誰も入れない利用者が残る。パスワードが未設定の間は、フラグがあってもログインできない（リセット待ちは拒否される）
func setupAccounts(ctx context.Context, opts setupRunOptions, endpoint *LocalServerEndpoint, input setupAccountInput, out io.Writer) error {
	adminAccount, userAccount, err := readSetupAccounts(ctx, opts.ConfigDir, input.UserID)
	if err != nil {
		return err
	}
	if adminAccount == nil {
		return errors.New("管理者 admin が見つかりません（サーバの初回起動が済んでいません）")
	}
	client := &addTagAPIClient{Endpoint: endpoint}
	openAdminSession := func() (func(), error) {
		sessionID, cleanup, err := opts.IssueAdminSess(ctx, opts.ConfigDir, endpoint.Device)
		if err != nil {
			return nil, fmt.Errorf("管理者のセッションを作成できませんでした: %w", err)
		}
		client.SessionID = sessionID
		return cleanup, nil
	}

	if adminAccount.PasswordHash == nil && adminAccount.PasswordResetToken != nil {
		if input.Passwordless {
			// このセッションはフラグのためだけに使う。パスワードを設定すると、サーバが管理者のセッションを全部消す
			cleanup, err := openAdminSession()
			if err != nil {
				return err
			}
			err = setupAllowPasswordless(ctx, client, setupAdminUserID, out)
			cleanup()
			if err != nil {
				return err
			}
		}
		adminPassword := input.AdminPassword
		if adminPassword == "" {
			adminPassword, err = opts.NewPassword()
			if err != nil {
				return err
			}
		}
		if err := setupSetNewPassword(ctx, client, setupAdminUserID, *adminAccount.PasswordResetToken, adminPassword); err != nil {
			return err
		}
		fmt.Fprintln(out, "管理者 admin のパスワードを設定しました")
	}

	// 管理者のパスワードを設定した後に作る（前に作ったセッションは、もう使えない）
	cleanup, err := openAdminSession()
	if err != nil {
		return err
	}
	defer cleanup()

	userCreated := false
	if userAccount == nil {
		response := &req_res.AddAccountResponse{}
		if err := client.post(ctx, "/api/add_user", &req_res.AddAccountRequest{
			SessionID:    client.SessionID,
			AccountInfo:  &req_res.Account{UserID: input.UserID, IsAdmin: false, IsEnable: true},
			DoInitialize: true,
			LocaleName:   addTagLocaleName,
		}, response); err != nil {
			return err
		}
		if err := addTagResponseError("/api/add_user", response.Errors); err != nil {
			return err
		}
		userCreated = true
		fmt.Fprintf(out, "利用者 %s を作成しました\n", input.UserID)
	}

	if userCreated || (userAccount.PasswordHash == nil && userAccount.PasswordResetToken != nil) {
		if input.Passwordless {
			if err := setupAllowPasswordless(ctx, client, input.UserID, out); err != nil {
				return err
			}
		}
		token, err := setupFindResetToken(ctx, client, input.UserID)
		if err != nil {
			return err
		}
		if err := setupSetNewPassword(ctx, client, input.UserID, token, input.Password); err != nil {
			return err
		}
		fmt.Fprintf(out, "利用者 %s のパスワードを設定しました\n", input.UserID)
	} else {
		fmt.Fprintf(out, "利用者 %s は既にあります（変更しません）\n", input.UserID)
	}

	return nil
}

// setupAllowPasswordless は「同じ PC からならパスワードなし」のフラグ（ADR-0715）を付ける。
func setupAllowPasswordless(ctx context.Context, client *addTagAPIClient, userID string, out io.Writer) error {
	response := &req_res.UpdateAccountPasswordlessLocalLoginResponse{}
	if err := client.post(ctx, "/api/update_account_passwordless_local_login", &req_res.UpdateAccountPasswordlessLocalLoginRequest{
		SessionID:    client.SessionID,
		TargetUserID: userID,
		Allow:        true,
		LocaleName:   addTagLocaleName,
	}, response); err != nil {
		return err
	}
	if err := addTagResponseError("/api/update_account_passwordless_local_login", response.Errors); err != nil {
		return err
	}
	fmt.Fprintf(out, "%s に「同じ PC からならパスワードなし」を有効にしました\n", userID)
	return nil
}

// readSetupAccounts は admin と対象の利用者を account.db から読む（読むだけ。書くのは API）。
func readSetupAccounts(ctx context.Context, configDir string, userID string) (adminAccount *account.Account, userAccount *account.Account, err error) {
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, filepath.Join(configDir, "account.db"))
	if err != nil {
		return nil, nil, fmt.Errorf("error at create account dao: %w", err)
	}
	defer func() {
		if err := accountDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close account dao", "error", fmt.Sprintf("%q", err))
		}
	}()
	adminAccount, err = accountDAO.GetAccount(ctx, setupAdminUserID)
	if err != nil {
		return nil, nil, fmt.Errorf("error at get account admin: %w", err)
	}
	userAccount, err = accountDAO.GetAccount(ctx, userID)
	if err != nil {
		return nil, nil, fmt.Errorf("error at get account %s: %w", userID, err)
	}
	return adminAccount, userAccount, nil
}

func setupSetNewPassword(ctx context.Context, client *addTagAPIClient, userID string, resetToken string, password string) error {
	response := &req_res.SetNewPasswordResponse{}
	if err := client.post(ctx, "/api/set_new_password", &req_res.SetNewPasswordRequest{
		UserID:            userID,
		ResetToken:        resetToken,
		NewPasswordSha256: passwordSha256Hex(password),
		LocaleName:        addTagLocaleName,
	}, response); err != nil {
		return err
	}
	return addTagResponseError("/api/set_new_password", response.Errors)
}

// setupFindResetToken は作ったばかりの利用者のリセットトークンを、管理者の API（get_server_configs）から取る（初回登録画面と同じ）。
func setupFindResetToken(ctx context.Context, client *addTagAPIClient, userID string) (string, error) {
	response := &req_res.GetServerConfigsResponse{}
	if err := client.post(ctx, "/api/get_server_configs", &req_res.GetServerConfigsRequest{
		SessionID:  client.SessionID,
		LocaleName: addTagLocaleName,
	}, response); err != nil {
		return "", err
	}
	if err := addTagResponseError("/api/get_server_configs", response.Errors); err != nil {
		return "", err
	}
	for _, serverConfig := range response.ServerConfigs {
		if serverConfig == nil || !serverConfig.EnableThisDevice {
			continue
		}
		for _, a := range serverConfig.Accounts {
			if a != nil && a.UserID == userID && a.PasswordResetToken != nil && *a.PasswordResetToken != "" {
				return *a.PasswordResetToken, nil
			}
		}
	}
	return "", fmt.Errorf("利用者 %s のパスワード設定用のトークンが見つかりません", userID)
}

// passwordSha256Hex はクライアントと同じ形（平文の UTF-8 の SHA-256 を小文字の16進）にする。サーバはこれを Argon2id で保存する。
func passwordSha256Hex(password string) string {
	sum := sha256.Sum256([]byte(password))
	return hex.EncodeToString(sum[:])
}

// newRandomPassword は quick 用の、設定して捨てるパスワード。未設定のまま残さないのは、リセット待ちの利用者はログインを拒否されるため（ADR-0715）。
func newRandomPassword() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("error at generate random password: %w", err)
	}
	return hex.EncodeToString(buf), nil
}

func currentWindowsUserName() (string, error) {
	current, err := user.Current()
	if err != nil {
		return "", err
	}
	return current.Username, nil
}

// defaultSetupMigrate は手順1の migrate と同じ処理を実行する（サーバが待ち受けていれば止まる）。
func defaultSetupMigrate(gkillHomeDir string, configDir string) func(ctx context.Context, out io.Writer) error {
	return func(ctx context.Context, out io.Writer) error {
		return runMigrate(ctx, migrateRunOptions{
			ConfigDir:     configDir,
			BackupRootDir: filepath.Join(gkillHomeDir, "backups"),
			Now:           time.Now(),
			ServerRunning: localServerIsListening,
		}, out)
	}
}

// waitLocalServer は、タスクから起動したサーバが応答するまで待つ。
//
// server_config.db は読み取り専用で開き、何も書かない（resolveLocalServerEndpointReadOnly）。
//   - ファイルができる前に開くと空の DB を作ってしまい、サーバが新規のホームと判定できなくなる
//   - ファイルができた直後はサーバがバージョンの行と表を作っている最中で、ここから書くとその初期化と競合する。
//     新規のホームで、サーバのほうが UNIQUE 違反で異常終了し、setup が待ち続けたことがある（ADR-0225）
func waitLocalServer(configDir string, timeout time.Duration) func(ctx context.Context) (*LocalServerEndpoint, error) {
	return func(ctx context.Context) (*LocalServerEndpoint, error) {
		deadline := time.Now().Add(timeout)
		var lastErr error = errServerConfigDBNotYet
		for time.Now().Before(deadline) {
			endpoint, err := resolveLocalServerEndpointReadOnly(ctx, configDir)
			if err == nil {
				lastErr = probeLocalServer(ctx, endpoint)
				if lastErr == nil {
					return endpoint, nil
				}
			} else if errors.Is(err, os.ErrNotExist) {
				lastErr = errServerConfigDBNotYet
			} else {
				lastErr = err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(500 * time.Millisecond):
			}
		}
		return nil, fmt.Errorf("%s 待っても応答しません: %w", timeout, lastErr)
	}
}

// errServerConfigDBNotYet は、サーバがまだ server_config.db を作っていないことを表す（起動待ちの途中経過）。
var errServerConfigDBNotYet = errors.New("server_config.db がまだできていません")

// resolveLocalServerEndpointReadOnly は ResolveLocalServerEndpoint と同じ宛先を、server_config.db を読み取り専用で開いて組み立てる。
// バージョンの行も表も作らない。ファイルが無ければ os.ErrNotExist を包んだエラー、表や設定の行がまだ無ければその読み取りのエラーを返す
// （どちらも起動の途中なので、呼び出し側が待ち直す）。
func resolveLocalServerEndpointReadOnly(ctx context.Context, configDir string) (*LocalServerEndpoint, error) {
	serverConfigDAO, err := server_config.OpenServerConfigDAOReadOnly(filepath.Join(configDir, migration.ServerConfigDBName))
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := serverConfigDAO.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close server config dao", "error", fmt.Sprintf("%q", err))
		}
	}()
	return localServerEndpointFromServerConfigs(ctx, serverConfigDAO)
}

// probeLocalServer はトップページへ GET して、何かしら応答が返るかを見る（リダイレクトは追わない）。
func probeLocalServer(ctx context.Context, endpoint *LocalServerEndpoint) error {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint.BaseURL+"/", nil)
	if err != nil {
		return err
	}
	client := *endpoint.Client
	client.Timeout = 3 * time.Second
	client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := client.Do(request)
	if err != nil {
		return err
	}
	return resp.Body.Close()
}
