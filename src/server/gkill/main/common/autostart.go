package common

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/spf13/cobra"
)

// defaultAutostartTaskName はログオン時タスクのデフォルトの名前。試験では --task_name で別の名前にする。
const defaultAutostartTaskName = "gkill"

// autostartStopWaitTimeout は `autostart stop` が待ち受けの閉じるのを待つ上限。
const autostartStopWaitTimeout = 30 * time.Second

// 意味検索用のデータを毎日作るタスク（ADR-1007）。
const (
	// semanticCacheTaskSuffix は、ログオン時タスクの名前の後ろに付けてタスクの名前にする
	semanticCacheTaskSuffix = "_semantic_cache"
	// semanticCacheTaskHour は動かす時刻（時）。PC を使っていないことが多い時間にする
	semanticCacheTaskHour = 3
	// semanticCacheTaskMaxMinutes は1回に計算する上限。終わらなければ次の日に続きから作る
	semanticCacheTaskMaxMinutes = "120"
	// semanticCacheTaskTimeLimit は、止まらなくなったときにタスクスケジューラが止めるまでの時間（上の上限より長くする）
	semanticCacheTaskTimeLimit = "PT3H"
	// semanticCacheJobName は gkill_launcher の --background_job に渡す名前（ログのファイル名になる）
	semanticCacheJobName = "semantic_cache"
)

var (
	autostartTaskName string
	autostartLauncher string
)

// AutostartCmd はログオン時タスク（ログイン中の Windows 利用者で gkill を起動する）を扱う。
//
// Windows サービス（LocalSystem）にはしない。$HOME がシステム用のプロファイルを指してプラグインのデフォルトの読み込み元が見つからず、
// 登録に管理者権限も要るため。タスクは `schtasks /Create /XML` で登録し、管理者権限は要らない。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
//
// 意味検索用のデータを毎日作るタスクもここで扱う。止める・消すときに片方だけ残ると、残ったほうが exe を使用中にして
// 更新で上書きできないので、stop と unregister は必ず両方を対象にする。
// documents/adr/1007-daily-task-prepares-semantic-cache.md
var AutostartCmd = &cobra.Command{
	Use:   "autostart",
	Short: "ログオン時に gkill を起動するタスクと、意味検索用のデータを毎日作るタスクを扱う（Windows 専用）",
}

func newAutostartSubcommand(use string, short string, run func(ctx context.Context, controller *autostartController, out io.Writer) error) *cobra.Command {
	return &cobra.Command{
		Use:           use,
		Short:         short,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			controller, err := newAutostartControllerFromFlags(cmd)
			if err != nil {
				return err
			}
			err = run(cmd.Context(), controller, os.Stdout)
			if err != nil {
				fmt.Fprintf(os.Stderr, "autostart %s に失敗しました: %v\n", use, err)
			}
			return err
		},
	}
}

func init() {
	AutostartCmd.PersistentFlags().StringVar(&autostartTaskName, "task_name", defaultAutostartTaskName, "タスクの名前")
	AutostartCmd.PersistentFlags().StringVar(&autostartLauncher, "launcher", "", "起動する gkill_launcher.exe（デフォルトはこの exe の隣）")
	AutostartCmd.AddCommand(newAutostartSubcommand("register", "ログオン時タスクを登録する（あれば置き換える）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Register(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("unregister", "ログオン時タスクと、意味検索用のデータを毎日作るタスクを止めて消す（無ければ何もしない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Unregister(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("start", "ログオン時タスクを今すぐ起動する",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Start(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("stop", "ログオン時タスクと、意味検索用のデータを毎日作るタスクを止め、待ち受けが閉じるまで待つ（無ければ何もしない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Stop(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("register_semantic_cache", "意味検索用のデータを毎日作るタスクを登録する（あれば置き換える）",
		func(ctx context.Context, c *autostartController, out io.Writer) error {
			return c.RegisterSemanticCache(ctx, out)
		}))
	AutostartCmd.AddCommand(newAutostartSubcommand("unregister_semantic_cache", "意味検索用のデータを毎日作るタスクを止めて消す（無ければ何もしない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error {
			return c.UnregisterSemanticCache(ctx, out)
		}))
	statusCmd := newAutostartSubcommand("status", "登録されているタスクを1行ずつ出す（何も変えない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Status(ctx, out) })
	// 状態を見るだけなので、親の PersistentPreRun（ログを開き、ホームにフォルダーを作る）を通さない
	statusCmd.PersistentPreRun = func(_ *cobra.Command, _ []string) { InitGkillOptions() }
	AutostartCmd.AddCommand(statusCmd)
}

// commandRunner は外部コマンド（schtasks）を実行する。テストで差し替える。
type commandRunner func(ctx context.Context, name string, args ...string) (output []byte, err error)

func execCommandRunner(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

// autostartController はログオン時タスクの登録・解除・起動・停止。
type autostartController struct {
	TaskName     string
	LauncherPath string
	// LauncherArgs はタスクがランチャへ渡す引数（デフォルトと違う --gkill_home_dir / --address だけ）
	LauncherArgs []string
	// UserID はタスクを動かす Windows 利用者（DOMAIN\name）
	UserID string
	// TempDir はタスクの XML を一時的に書く場所
	TempDir string
	Run     commandRunner
	// ServerRunning はこのホームのサーバが待ち受けているかを返す。nil なら停止を待たない
	ServerRunning func(ctx context.Context) (bool, error)
	// SemanticCacheRunning は、タスクと同じ exe で意味検索用のデータを作っている最中かを返す。nil なら停止を待たない
	SemanticCacheRunning func() (bool, error)
	StopTimeout          time.Duration
	Sleep                func(time.Duration)
}

// newAutostartControllerFromFlags はコマンドの引数と、このプロセスの --gkill_home_dir / --address から組み立てる。
func newAutostartControllerFromFlags(cmd *cobra.Command) (*autostartController, error) {
	if runtime.GOOS != "windows" {
		return nil, errors.New("autostart は Windows 専用です")
	}
	launcher := autostartLauncher
	if launcher == "" {
		exe, err := os.Executable()
		if err != nil {
			return nil, fmt.Errorf("error at get executable path: %w", err)
		}
		launcher = filepath.Join(filepath.Dir(exe), "gkill_launcher.exe")
	}
	current, err := user.Current()
	if err != nil {
		return nil, fmt.Errorf("error at get current windows user: %w", err)
	}
	configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
	return &autostartController{
		TaskName:      autostartTaskName,
		LauncherPath:  launcher,
		LauncherArgs:  launcherArgsFromFlags(cmd),
		UserID:        current.Username,
		TempDir:       os.TempDir(),
		Run:           execCommandRunner,
		ServerRunning: serverRunningInHome(configDir),
		SemanticCacheRunning: func() (bool, error) {
			return semanticCacheProcessRunning(filepath.Join(filepath.Dir(launcher), "gkill_server.exe"))
		},
		StopTimeout: autostartStopWaitTimeout,
		Sleep:       time.Sleep,
	}, nil
}

// isSemanticCacheCommandLine は、gkill_server のコマンドライン（先頭は exe）が generate_semantic_cache かを返す。
func isSemanticCacheCommandLine(args []string) bool {
	return len(args) > 1 && slices.Contains(args[1:], GenerateSemanticCacheCmd.Name())
}

// launcherArgsFromFlags は、このコマンドに明示された --gkill_home_dir / --address をタスクにも渡す。
// デフォルトのままなら何も渡さない（試験用のホームとポートが、タスクから起動したサーバにも届くようにするため）。
func launcherArgsFromFlags(cmd *cobra.Command) []string {
	args := []string{}
	flags := cmd.Root().PersistentFlags()
	if flags.Changed("gkill_home_dir") {
		args = append(args, "--gkill_home_dir", filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir)))
	}
	if flags.Changed("address") {
		args = append(args, "--address", gkill_options.ServerAddress)
	}
	return args
}

// serverRunningInHome は、そのホームのサーバが待ち受けているかを返す関数を作る。
// server_config.db がまだ無い（新規のホーム）なら、開かずに「動いていない」と答える（開くとファイルを作ってしまう）。
func serverRunningInHome(configDir string) func(ctx context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		if _, err := os.Stat(filepath.Join(configDir, migration.ServerConfigDBName)); errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		running, _, err := localServerIsListening(ctx, configDir)
		return running, err
	}
}

// Register はタスクの XML を書いて登録する。同じ名前のタスクがあれば置き換える（/F）。
func (c *autostartController) Register(ctx context.Context, out io.Writer) error {
	return c.createTask(ctx, out, c.TaskName, autostartTaskDefinition(c.UserID, c.LauncherArgs))
}

// semanticCacheTaskName は、意味検索用のデータを毎日作るタスクの名前（--task_name を変えれば一緒に変わる）。
func (c *autostartController) semanticCacheTaskName() string {
	return c.TaskName + semanticCacheTaskSuffix
}

// RegisterSemanticCache は、意味検索用のデータを毎日作るタスクを登録する（すぐには動かさない。最初は次の午前3時）。
func (c *autostartController) RegisterSemanticCache(ctx context.Context, out io.Writer) error {
	return c.createTask(ctx, out, c.semanticCacheTaskName(), semanticCacheTaskDefinition(time.Now(), c.LauncherArgs))
}

// UnregisterSemanticCache は、意味検索用のデータを毎日作るタスクを止めて消す。作ったデータは残る。
func (c *autostartController) UnregisterSemanticCache(ctx context.Context, out io.Writer) error {
	if !c.taskExists(ctx, c.semanticCacheTaskName()) {
		fmt.Fprintf(out, "not registered: %s\n", c.semanticCacheTaskName())
		return nil
	}
	if err := c.stopSemanticCache(ctx, out); err != nil {
		return err
	}
	return c.deleteTask(ctx, out, c.semanticCacheTaskName())
}

// Status は、登録されているタスクを1行ずつ出す。インストーラーが読むので、項目の名前を変えない。
func (c *autostartController) Status(ctx context.Context, out io.Writer) error {
	for _, task := range []struct{ kind, name string }{{"server", c.TaskName}, {semanticCacheJobName, c.semanticCacheTaskName()}} {
		registered := 0
		if c.taskExists(ctx, task.name) {
			registered = 1
		}
		fmt.Fprintf(out, "task=%s registered=%d name=%s\n", task.kind, registered, task.name)
	}
	return nil
}

func (c *autostartController) createTask(ctx context.Context, out io.Writer, taskName string, definition taskDefinition) error {
	taskXML, err := buildTaskXML(c.UserID, c.LauncherPath, definition)
	if err != nil {
		return err
	}
	file, err := os.CreateTemp(c.TempDir, "gkill_autostart_*.xml")
	if err != nil {
		return fmt.Errorf("error at create task xml file: %w", err)
	}
	xmlPath := file.Name()
	defer func() { _ = os.Remove(xmlPath) }()
	if _, err := file.Write(encodeUTF16LEWithBOM(taskXML)); err != nil {
		_ = file.Close()
		return fmt.Errorf("error at write task xml file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("error at close task xml file: %w", err)
	}
	if output, err := c.Run(ctx, "schtasks", "/Create", "/TN", taskName, "/XML", xmlPath, "/F"); err != nil {
		return fmt.Errorf("タスク %s を登録できませんでした: %w: %s", taskName, err, strings.TrimSpace(string(output)))
	}
	fmt.Fprintf(out, "registered: %s\n", taskName)
	return nil
}

// Unregister は2つのタスクを止めて消す。タスクが無ければ何もしない（アンインストールを何度呼んでもよいように）。
func (c *autostartController) Unregister(ctx context.Context, out io.Writer) error {
	if err := c.UnregisterSemanticCache(ctx, out); err != nil {
		return err
	}
	if !c.taskExists(ctx, c.TaskName) {
		fmt.Fprintf(out, "not registered: %s\n", c.TaskName)
		return nil
	}
	if err := c.stopServer(ctx, out); err != nil {
		return err
	}
	return c.deleteTask(ctx, out, c.TaskName)
}

func (c *autostartController) deleteTask(ctx context.Context, out io.Writer, taskName string) error {
	if output, err := c.Run(ctx, "schtasks", "/Delete", "/TN", taskName, "/F"); err != nil {
		return fmt.Errorf("タスク %s を消せませんでした: %w: %s", taskName, err, strings.TrimSpace(string(output)))
	}
	fmt.Fprintf(out, "unregistered: %s\n", taskName)
	return nil
}

// Start はタスクを今すぐ起動する（起動を待たない。待つのは setup）。
func (c *autostartController) Start(ctx context.Context, out io.Writer) error {
	if output, err := c.Run(ctx, "schtasks", "/Run", "/TN", c.TaskName); err != nil {
		return fmt.Errorf("タスク %s を起動できませんでした: %w: %s", c.TaskName, err, strings.TrimSpace(string(output)))
	}
	fmt.Fprintf(out, "started: %s\n", c.TaskName)
	return nil
}

// Stop は2つのタスクを止める。タスクが無い・動いていないなら何もしない。
// データを作る側を先に止める（動いているサーバに計算結果を送っているので、逆だと通信の失敗で終わる）。
func (c *autostartController) Stop(ctx context.Context, out io.Writer) error {
	if c.taskExists(ctx, c.semanticCacheTaskName()) {
		if err := c.stopSemanticCache(ctx, out); err != nil {
			return err
		}
	}
	return c.stopServer(ctx, out)
}

// stopSemanticCache は、データを作るタスクを止め、その gkill_server が終わるまで待つ（終わるまで exe が使用中になる）。
// 途中で止めても、計算して送った分は残り、次は続きから始まる。
func (c *autostartController) stopSemanticCache(ctx context.Context, out io.Writer) error {
	taskName := c.semanticCacheTaskName()
	// 動いていないタスクへの /End は失敗を返すが、止めたい状態にはなっているので気にしない
	_, _ = c.Run(ctx, "schtasks", "/End", "/TN", taskName)
	if c.SemanticCacheRunning != nil {
		if err := c.waitUntilStopped(c.SemanticCacheRunning,
			cli_lang.Text("意味検索用のデータを作っている gkill_server が止まりません。手動で実行したものなら、止めてからもう一度実行してください",
				"a gkill_server that prepares data for meaning search is still running; if you started it yourself, stop it and try again")); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "stopped: %s\n", taskName)
	return nil
}

// waitUntilStopped は、running が false を返すまで StopTimeout だけ待つ。
func (c *autostartController) waitUntilStopped(running func() (bool, error), timeoutMessage string) error {
	sleep := c.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	deadline := time.Now().Add(c.StopTimeout)
	for {
		stillRunning, err := running()
		if err != nil {
			return fmt.Errorf("止まったかを確かめられませんでした: %w", err)
		}
		if !stillRunning {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New(timeoutMessage)
		}
		sleep(500 * time.Millisecond)
	}
}

// stopServer はログオン時タスクを止め、このホームの待ち受けが閉じるまで待つ。タスクが無い・動いていないなら何もしない。
//
// /End はランチャを止めるだけだが、ランチャはサーバとプラグインをジョブオブジェクト（KILL_ON_JOB_CLOSE）に入れているので、
// ランチャが止まるとそれらもまとめて止まる。待ち受けが閉じたのを確かめてから戻るのは、続けて exe を上書きしたり
// migrate を実行したりするため（まだ使用中だと失敗する）。
func (c *autostartController) stopServer(ctx context.Context, out io.Writer) error {
	if !c.taskExists(ctx, c.TaskName) {
		fmt.Fprintf(out, "not registered: %s\n", c.TaskName)
		return nil
	}
	// 動いていないタスクへの /End は失敗を返すが、止めたい状態にはなっているので気にしない
	_, _ = c.Run(ctx, "schtasks", "/End", "/TN", c.TaskName)
	if c.ServerRunning != nil {
		if err := c.waitUntilStopped(func() (bool, error) { return c.ServerRunning(ctx) },
			fmt.Sprintf("タスク %s を止めましたが、サーバがまだ待ち受けています（タスク以外から起動したサーバかもしれません）", c.TaskName)); err != nil {
			return err
		}
	}
	fmt.Fprintf(out, "stopped: %s\n", c.TaskName)
	return nil
}

func (c *autostartController) taskExists(ctx context.Context, taskName string) bool {
	_, err := c.Run(ctx, "schtasks", "/Query", "/TN", taskName)
	return err == nil
}

// taskDefinition は、タスクごとに違うところ。
type taskDefinition struct {
	Description string
	// TriggerXML はいつ動かすか（<Triggers> の中身）
	TriggerXML string
	// LauncherArgs は gkill_launcher へ渡す引数
	LauncherArgs []string
	// OnlyOnACPower は、電池で動いているときは始めず、電池に切り替わったら止める
	OnlyOnACPower bool
	// CatchUp は、時刻に PC が動いていなかったら、次に使い始めたときに動かす
	CatchUp bool
	// ExecutionTimeLimit はタスクスケジューラが止めるまでの時間（PT0S は上限なし）
	ExecutionTimeLimit string
}

// autostartTaskDefinition はログオン時タスクの定義。
// 実行時間の上限なし（デフォルトの 72 時間で止められないように）。バッテリー駆動の条件なし。
func autostartTaskDefinition(userID string, launcherArgs []string) taskDefinition {
	return taskDefinition{
		Description:        "gkill をログオン時に起動する",
		TriggerXML:         "<LogonTrigger><Enabled>true</Enabled><UserId>" + escapeXMLText(userID) + "</UserId></LogonTrigger>",
		LauncherArgs:       launcherArgs,
		ExecutionTimeLimit: "PT0S",
	}
}

// semanticCacheTaskDefinition は、意味検索用のデータを毎日作るタスクの定義。
// 計算が重いので電池では動かさない。最初の日時は now より後にする（過ぎた日時だと、登録した直後に動き出しうる）。
func semanticCacheTaskDefinition(now time.Time, launcherArgs []string) taskDefinition {
	start := time.Date(now.Year(), now.Month(), now.Day(), semanticCacheTaskHour, 0, 0, 0, now.Location())
	if !start.After(now) {
		start = start.AddDate(0, 0, 1)
	}
	return taskDefinition{
		Description: cli_lang.Text("gkill の意味検索用のデータを毎日作る", "Prepares the data for meaning search in gkill every day"),
		TriggerXML: "<CalendarTrigger><StartBoundary>" + start.Format("2006-01-02T15:04:05") + "</StartBoundary><Enabled>true</Enabled>" +
			"<ScheduleByDay><DaysInterval>1</DaysInterval></ScheduleByDay></CalendarTrigger>",
		LauncherArgs: append([]string{"--background_job", semanticCacheJobName,
			GenerateSemanticCacheCmd.Name(), semanticCacheAllUsers, "--max_minutes", semanticCacheTaskMaxMinutes}, launcherArgs...),
		OnlyOnACPower:      true,
		CatchUp:            true,
		ExecutionTimeLimit: semanticCacheTaskTimeLimit,
	}
}

// buildTaskXML はタスクの定義を組む。
// どのタスクも、その利用者の対話トークン・最小権限で動かす（管理者権限は要らない）。多重起動は無視。
func buildTaskXML(userID string, launcherPath string, definition taskDefinition) (string, error) {
	if userID == "" {
		return "", errors.New("タスクを動かす Windows 利用者が分かりません")
	}
	if launcherPath == "" {
		return "", errors.New("起動する gkill_launcher.exe の場所が分かりません")
	}
	quotedArgs := make([]string, 0, len(definition.LauncherArgs))
	for _, arg := range definition.LauncherArgs {
		quotedArgs = append(quotedArgs, quoteWindowsArg(arg))
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-16"?>` + "\n")
	b.WriteString(`<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">` + "\n")
	b.WriteString("  <RegistrationInfo><Description>" + escapeXMLText(definition.Description) + "</Description></RegistrationInfo>\n")
	b.WriteString("  <Triggers>" + definition.TriggerXML + "</Triggers>\n")
	b.WriteString(`  <Principals><Principal id="Author"><UserId>` + escapeXMLText(userID) + "</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>\n")
	b.WriteString("  <Settings>")
	b.WriteString("<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>")
	b.WriteString("<DisallowStartIfOnBatteries>" + strconv.FormatBool(definition.OnlyOnACPower) + "</DisallowStartIfOnBatteries>")
	b.WriteString("<StopIfGoingOnBatteries>" + strconv.FormatBool(definition.OnlyOnACPower) + "</StopIfGoingOnBatteries>")
	b.WriteString("<AllowHardTerminate>true</AllowHardTerminate>")
	b.WriteString("<StartWhenAvailable>" + strconv.FormatBool(definition.CatchUp) + "</StartWhenAvailable>")
	b.WriteString("<RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>")
	b.WriteString("<IdleSettings><StopOnIdleEnd>false</StopOnIdleEnd><RestartOnIdle>false</RestartOnIdle></IdleSettings>")
	b.WriteString("<AllowStartOnDemand>true</AllowStartOnDemand>")
	b.WriteString("<Enabled>true</Enabled>")
	b.WriteString("<Hidden>false</Hidden>")
	b.WriteString("<RunOnlyIfIdle>false</RunOnlyIfIdle>")
	b.WriteString("<WakeToRun>false</WakeToRun>")
	b.WriteString("<ExecutionTimeLimit>" + definition.ExecutionTimeLimit + "</ExecutionTimeLimit>")
	b.WriteString("<Priority>7</Priority>")
	b.WriteString("</Settings>\n")
	b.WriteString(`  <Actions Context="Author"><Exec>`)
	b.WriteString("<Command>" + escapeXMLText(quoteWindowsArg(launcherPath)) + "</Command>")
	if len(quotedArgs) != 0 {
		b.WriteString("<Arguments>" + escapeXMLText(strings.Join(quotedArgs, " ")) + "</Arguments>")
	}
	b.WriteString("<WorkingDirectory>" + escapeXMLText(windowsDir(launcherPath)) + "</WorkingDirectory>")
	b.WriteString("</Exec></Actions>\n")
	b.WriteString("</Task>\n")
	return b.String(), nil
}

// windowsDir は Windows のパスの親ディレクトリを、動いている OS に依らず返す（`\` と `/` の両方を区切りとみなす）。
// filepath.Dir は Linux では `\` を区切りと見ないので、タスク XML の検査が CI（ubuntu）でだけ `.` になって失敗する。
// ドライブ直下は `C:\` のように末尾の区切りを残す（Windows の filepath.Dir と同じ）。区切りが無ければ `.`。
func windowsDir(p string) string {
	i := strings.LastIndexAny(p, `\/`)
	if i < 0 {
		return "."
	}
	dir := p[:i]
	if dir == "" || strings.HasSuffix(dir, ":") {
		return p[:i+1]
	}
	return dir
}

// xmlTextEscaper は要素の中身に要る & < > だけをエスケープする（二重引用符はそのまま。コマンドの引用符が読める XML にする）。
var xmlTextEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

func escapeXMLText(s string) string {
	return xmlTextEscaper.Replace(s)
}

// quoteWindowsArg は空白や引用符を含む引数を、Windows のコマンドラインの規則で二重引用符に包む。
func quoteWindowsArg(arg string) string {
	if arg != "" && !strings.ContainsAny(arg, " \t\"") {
		return arg
	}
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range arg {
		switch r {
		case '\\':
			backslashes++
		case '"':
			b.WriteString(strings.Repeat(`\`, backslashes*2+1))
			b.WriteRune('"')
			backslashes = 0
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
			backslashes = 0
			b.WriteRune(r)
		}
	}
	b.WriteString(strings.Repeat(`\`, backslashes*2))
	b.WriteByte('"')
	return b.String()
}

// encodeUTF16LEWithBOM は schtasks /XML が読む UTF-16（BOM 付きリトルエンディアン）にする。
func encodeUTF16LEWithBOM(s string) []byte {
	units := utf16.Encode([]rune(s))
	out := make([]byte, 2+len(units)*2)
	out[0], out[1] = 0xFF, 0xFE
	for i, unit := range units {
		binary.LittleEndian.PutUint16(out[2+i*2:], unit)
	}
	return out
}
