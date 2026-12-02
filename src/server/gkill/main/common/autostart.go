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
	"strings"
	"time"
	"unicode/utf16"

	"github.com/mt3hr/gkill/src/server/gkill/dao/migration"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/spf13/cobra"
)

// defaultAutostartTaskName はログオン時タスクの既定の名前。試験では --task_name で別の名前にする。
const defaultAutostartTaskName = "gkill"

// autostartStopWaitTimeout は `autostart stop` が待ち受けの閉じるのを待つ上限。
const autostartStopWaitTimeout = 30 * time.Second

var (
	autostartTaskName string
	autostartLauncher string
)

// AutostartCmd はログオン時タスク（ログイン中の Windows 利用者で gkill を起動する）を扱う。
//
// Windows サービス（LocalSystem）にはしない。$HOME がシステム用のプロファイルを指してプラグインの既定の読み込み元が空振りし、
// 登録に管理者権限も要るため。タスクは `schtasks /Create /XML` で登録し、管理者権限は要らない。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
var AutostartCmd = &cobra.Command{
	Use:   "autostart",
	Short: "ログオン時に gkill を起動するタスクを扱う（Windows 専用。register / unregister / start / stop）",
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
	AutostartCmd.PersistentFlags().StringVar(&autostartLauncher, "launcher", "", "起動する gkill_launcher.exe（既定はこの exe の隣）")
	AutostartCmd.AddCommand(newAutostartSubcommand("register", "ログオン時タスクを登録する（あれば置き換える）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Register(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("unregister", "ログオン時タスクを止めて消す（無ければ何もしない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Unregister(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("start", "ログオン時タスクを今すぐ起動する",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Start(ctx, out) }))
	AutostartCmd.AddCommand(newAutostartSubcommand("stop", "ログオン時タスクを止め、待ち受けが閉じるまで待つ（無ければ何もしない）",
		func(ctx context.Context, c *autostartController, out io.Writer) error { return c.Stop(ctx, out) }))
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
	// LauncherArgs はタスクがランチャへ渡す引数（既定と違う --gkill_home_dir / --address だけ）
	LauncherArgs []string
	// UserID はタスクを動かす Windows 利用者（DOMAIN\name）
	UserID string
	// TempDir はタスクの XML を一時的に書く場所
	TempDir string
	Run     commandRunner
	// ServerRunning はこのホームのサーバが待ち受けているかを返す。nil なら停止を待たない
	ServerRunning func(ctx context.Context) (bool, error)
	StopTimeout   time.Duration
	Sleep         func(time.Duration)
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
		StopTimeout:   autostartStopWaitTimeout,
		Sleep:         time.Sleep,
	}, nil
}

// launcherArgsFromFlags は、このコマンドに明示された --gkill_home_dir / --address をタスクにも渡す。
// 既定のままなら何も渡さない（試験用のホームとポートが、タスクから起動したサーバにも届くようにするため）。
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
	taskXML, err := buildAutostartTaskXML(c.UserID, c.LauncherPath, c.LauncherArgs)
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
	if output, err := c.Run(ctx, "schtasks", "/Create", "/TN", c.TaskName, "/XML", xmlPath, "/F"); err != nil {
		return fmt.Errorf("タスク %s を登録できませんでした: %w: %s", c.TaskName, err, strings.TrimSpace(string(output)))
	}
	fmt.Fprintf(out, "registered: %s\n", c.TaskName)
	return nil
}

// Unregister はタスクを止めて消す。タスクが無ければ何もしない（アンインストールを何度呼んでもよいように）。
func (c *autostartController) Unregister(ctx context.Context, out io.Writer) error {
	if !c.taskExists(ctx) {
		fmt.Fprintf(out, "not registered: %s\n", c.TaskName)
		return nil
	}
	if err := c.Stop(ctx, out); err != nil {
		return err
	}
	if output, err := c.Run(ctx, "schtasks", "/Delete", "/TN", c.TaskName, "/F"); err != nil {
		return fmt.Errorf("タスク %s を消せませんでした: %w: %s", c.TaskName, err, strings.TrimSpace(string(output)))
	}
	fmt.Fprintf(out, "unregistered: %s\n", c.TaskName)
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

// Stop はタスクを止め、このホームの待ち受けが閉じるまで待つ。タスクが無い・動いていないなら何もしない。
//
// /End はランチャを止めるだけだが、ランチャはサーバとプラグインをジョブオブジェクト（KILL_ON_JOB_CLOSE）に入れているので、
// ランチャが止まるとそれらもまとめて止まる。待ち受けが閉じたのを確かめてから戻るのは、続けて exe を上書きしたり
// migrate を流したりするため（まだ掴まれていると失敗する）。
func (c *autostartController) Stop(ctx context.Context, out io.Writer) error {
	if !c.taskExists(ctx) {
		fmt.Fprintf(out, "not registered: %s\n", c.TaskName)
		return nil
	}
	// 動いていないタスクへの /End は失敗を返すが、止めたい状態にはなっているので気にしない
	_, _ = c.Run(ctx, "schtasks", "/End", "/TN", c.TaskName)
	if c.ServerRunning == nil {
		fmt.Fprintf(out, "stopped: %s\n", c.TaskName)
		return nil
	}
	sleep := c.Sleep
	if sleep == nil {
		sleep = time.Sleep
	}
	deadline := time.Now().Add(c.StopTimeout)
	for {
		running, err := c.ServerRunning(ctx)
		if err != nil {
			return fmt.Errorf("サーバが止まったかを確かめられませんでした: %w", err)
		}
		if !running {
			fmt.Fprintf(out, "stopped: %s\n", c.TaskName)
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("タスク %s を止めましたが、サーバがまだ待ち受けています（タスク以外から起動したサーバかもしれません）", c.TaskName)
		}
		sleep(500 * time.Millisecond)
	}
}

func (c *autostartController) taskExists(ctx context.Context) bool {
	_, err := c.Run(ctx, "schtasks", "/Query", "/TN", c.TaskName)
	return err == nil
}

// buildAutostartTaskXML はログオン時タスクの定義を組む。
//   - ログオン時（その利用者）に、その利用者の対話トークン・最小権限で動かす（管理者権限は要らない）
//   - 実行時間の上限なし（既定の 72 時間で止められないように）。電池の条件なし。多重起動は無視
func buildAutostartTaskXML(userID string, launcherPath string, launcherArgs []string) (string, error) {
	if userID == "" {
		return "", errors.New("タスクを動かす Windows 利用者が分かりません")
	}
	if launcherPath == "" {
		return "", errors.New("起動する gkill_launcher.exe の場所が分かりません")
	}
	quotedArgs := make([]string, 0, len(launcherArgs))
	for _, arg := range launcherArgs {
		quotedArgs = append(quotedArgs, quoteWindowsArg(arg))
	}
	var b bytes.Buffer
	b.WriteString(`<?xml version="1.0" encoding="UTF-16"?>` + "\n")
	b.WriteString(`<Task version="1.2" xmlns="http://schemas.microsoft.com/windows/2004/02/mit/task">` + "\n")
	b.WriteString("  <RegistrationInfo><Description>gkill をログオン時に起動する</Description></RegistrationInfo>\n")
	b.WriteString("  <Triggers><LogonTrigger><Enabled>true</Enabled><UserId>" + escapeXMLText(userID) + "</UserId></LogonTrigger></Triggers>\n")
	b.WriteString(`  <Principals><Principal id="Author"><UserId>` + escapeXMLText(userID) + "</UserId><LogonType>InteractiveToken</LogonType><RunLevel>LeastPrivilege</RunLevel></Principal></Principals>\n")
	b.WriteString("  <Settings>")
	b.WriteString("<MultipleInstancesPolicy>IgnoreNew</MultipleInstancesPolicy>")
	b.WriteString("<DisallowStartIfOnBatteries>false</DisallowStartIfOnBatteries>")
	b.WriteString("<StopIfGoingOnBatteries>false</StopIfGoingOnBatteries>")
	b.WriteString("<AllowHardTerminate>true</AllowHardTerminate>")
	b.WriteString("<StartWhenAvailable>false</StartWhenAvailable>")
	b.WriteString("<RunOnlyIfNetworkAvailable>false</RunOnlyIfNetworkAvailable>")
	b.WriteString("<IdleSettings><StopOnIdleEnd>false</StopOnIdleEnd><RestartOnIdle>false</RestartOnIdle></IdleSettings>")
	b.WriteString("<AllowStartOnDemand>true</AllowStartOnDemand>")
	b.WriteString("<Enabled>true</Enabled>")
	b.WriteString("<Hidden>false</Hidden>")
	b.WriteString("<RunOnlyIfIdle>false</RunOnlyIfIdle>")
	b.WriteString("<WakeToRun>false</WakeToRun>")
	b.WriteString("<ExecutionTimeLimit>PT0S</ExecutionTimeLimit>")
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
// filepath.Dir は Linux では `\` を区切りと見ないので、タスク XML の検査が CI（ubuntu）でだけ `.` になって落ちる。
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

// xmlTextEscaper は要素の中身に要る & < > だけを逃がす（二重引用符はそのまま。コマンドの引用が読める XML にする）。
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
