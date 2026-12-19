package common

// 編集前に読む: .claude/skills/gkill-cli-ops/SKILL.md・.claude/skills/gkill-mcp/SKILL.md
//
// gkill_server ai_clients detect|add|remove
//
// AI アプリ（Claude Desktop・Claude Code・ChatGPT と Codex・Antigravity）の設定に、この gkill の MCP サーバ（stdio）を登録する・外す。
// Windows インストーラーの「AI 連携」とサンプルデータのバッチが呼ぶ。
//   - 書く項目は「この exe のフルパス + --gkill_home_dir <絶対パス> mcp --kind <種別>」。資格情報は書かない
//     （パスワードなしのフラグがある利用者なら、stdio の MCP が手元でセッションを発行する。ADR-0638）
//   - gkill が書いた項目は $GKILL_HOME/configs/ai_clients.json にハッシュ値と一緒に記録し、消すのは「書いたまま」の項目だけ
//   - 書き方: Claude Code は公式 CLI（claude mcp）。ほかは設定ファイルを直接（バックアップ・一時ファイルから差し替え・読み直し）
//
// documents/adr/1005-installer-registers-gkill-to-ai-clients.md

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
	"github.com/spf13/cobra"
)

// AI アプリの識別子（インストーラーとバッチが --clients に渡す名前）。
const (
	aiClientClaudeDesktop = "claude_desktop"
	aiClientClaudeCode    = "claude_code"
	// aiClientCodex は ChatGPT デスクトップと Codex の両方。どちらも ~/.codex/config.toml を読むので分けられない
	aiClientCodex       = "codex"
	aiClientAntigravity = "antigravity"
)

// aiClientIDs は表示と処理の順。
var aiClientIDs = []string{aiClientClaudeDesktop, aiClientClaudeCode, aiClientCodex, aiClientAntigravity}

// aiClientsDetected は --clients に渡すと「インストールされているもの全部」を表す。
const aiClientsDetected = "detected"

// defaultAIClientEntryName は項目の名前のデフォルト（インストーラーは gkill、サンプルデータは gkill_sample_data）。
const defaultAIClientEntryName = "gkill"

// aiClientsRecordFileName は gkill が書いた項目の記録（$GKILL_HOME/configs/ の下）。
const aiClientsRecordFileName = "ai_clients.json"

// 登録の状態（detect の registered=）。
const (
	aiClientRegisteredNone     = "none"     // 項目が無い
	aiClientRegisteredManaged  = "managed"  // gkill が書いたまま
	aiClientRegisteredModified = "modified" // gkill が書いた後に書き換えられた（消さない）
	aiClientRegisteredOther    = "other"    // 同じ名前の項目を gkill 以外が書いた（触らない）
)

// 設定ファイルの形式。
const (
	aiClientFormatJSON = "json"
	aiClientFormatTOML = "toml"
)

var (
	aiClientsName    string
	aiClientsList    string
	aiClientsKind    string
	aiClientsManaged bool
	aiClientsStopExe string
)

// AIClientsCmd は `gkill_server ai_clients`。
var AIClientsCmd = &cobra.Command{
	Use: "ai_clients",
	// 親の PersistentPreRun は logs/gkill.log を開き、ホームにフォルダを作る。インストーラーはインストールの前に detect を呼ぶので、
	// ホームを決めるだけにする（cobra は最寄りの PersistentPreRun だけを走らせる。mcp.go と同じ形）
	PersistentPreRun: func(cmd *cobra.Command, _ []string) {
		applyGkillHomeEnv(cmd)
		InitGkillOptions()
	},
	Short: "AI アプリ（Claude Desktop・Claude Code・ChatGPT/Codex・Antigravity）に gkill の MCP サーバを登録する・外す（detect / add / remove / stop）",
}

var aiClientsDetectCmd = &cobra.Command{
	Use:           "detect",
	Short:         "AI アプリごとに、入っているか・起動中か・登録の状態を1行ずつ出す",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		manager := newAIClientsManagerFromOptions(os.Stdout)
		statuses, err := manager.Detect(aiClientsName)
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("ai_clients detect に失敗しました: %v\n", "ai_clients detect failed: %v\n"), err)
			return err
		}
		for _, status := range statuses {
			fmt.Fprintln(os.Stdout, status.line())
		}
		return nil
	},
}

var aiClientsAddCmd = &cobra.Command{
	Use:           "add",
	Short:         "選んだ AI アプリに gkill の設定項目を追加する（同じ内容なら何もしない）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		err := runAIClientsAdd(cmd.Context())
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("ai_clients add に失敗しました: %v\n", "ai_clients add failed: %v\n"), err)
		}
		return err
	},
}

var aiClientsRemoveCmd = &cobra.Command{
	Use:           "remove",
	Short:         "gkill が書いた内容のままの設定項目だけを消す（書き換えられた項目は残す）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		if aiClientsManaged == cmd.Flags().Changed("clients") {
			return errors.New(cli_lang.Text("--clients か --managed のどちらか一方を指定してください", "specify either --clients or --managed"))
		}
		manager := newAIClientsManagerFromOptions(os.Stdout)
		var clients []string
		if aiClientsManaged {
			clients = manager.managedClients(aiClientsName)
		} else {
			var err error
			clients, err = manager.parseClients(aiClientsList)
			if err != nil {
				return err
			}
		}
		err := manager.Remove(cmd.Context(), clients, aiClientsName)
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("ai_clients remove に失敗しました: %v\n", "ai_clients remove failed: %v\n"), err)
		}
		return err
	},
}

// aiClientsStopCmd は、AI アプリが起動した gkill（この exe の MCP サーバ）を止める。
// インストーラーが exe を上書き・削除する前に呼ぶ（AI アプリを開いたままだと exe が使用中になり、更新もアンインストールも止まる）。
// 止めたら1つにつき「stopped <PID>」を1行出す。インストーラーはこの行を見て、終わりに AI アプリを開き直すよう案内する。
// インストーラーは、これから入れるバージョン（{tmp} に出したもの）から --exe でインストール済みの exe を渡す（古いバージョンには stop が無い）。
var aiClientsStopCmd = &cobra.Command{
	Use:           "stop",
	Short:         "AI アプリが起動した gkill（この exe の MCP サーバ）を止める（インストーラーが exe を上書き・削除する前に呼ぶ）",
	Args:          cobra.NoArgs,
	SilenceUsage:  true,
	SilenceErrors: true,
	RunE: func(cmd *cobra.Command, _ []string) error {
		exe := aiClientsStopExe
		if exe == "" {
			var err error
			exe, err = os.Executable()
			if err != nil {
				return fmt.Errorf("error at get executable path: %w", err)
			}
		}
		if resolved, err := filepath.EvalSymlinks(exe); err == nil {
			exe = resolved
		}
		stopped, err := stopMCPProcesses(exe)
		for _, pid := range stopped {
			fmt.Fprintf(os.Stdout, "stopped %d\n", pid)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, cli_lang.Text("ai_clients stop に失敗しました: %v\n", "ai_clients stop failed: %v\n"), err)
		}
		return err
	},
}

// isMCPCommandLine は、gkill_server のコマンドライン（先頭は exe）が MCP サーバ（`mcp` サブコマンド）かを返す。
// 待ち受けるサーバ（引数なし・--gkill_home_dir だけ）と見分けるために使う。
func isMCPCommandLine(args []string) bool {
	if len(args) < 2 {
		return false
	}
	return slices.Contains(args[1:], "mcp")
}

func init() {
	AIClientsCmd.PersistentFlags().StringVar(&aiClientsName, "name", defaultAIClientEntryName, "AI アプリの設定に書く項目の名前（MCP サーバの名前）")
	aiClientsAddCmd.Flags().StringVar(&aiClientsList, "clients", "", "登録するアプリ（claude_desktop,claude_code,codex,antigravity のカンマ区切り。detected で入っているもの全部）")
	aiClientsAddCmd.Flags().StringVar(&aiClientsKind, "kind", "read", "AI に許す操作: read（読み取りだけ） / readwrite（読み書き） / write")
	aiClientsRemoveCmd.Flags().StringVar(&aiClientsList, "clients", "", "登録を外すアプリ（カンマ区切り。detected で入っているもの全部）")
	aiClientsRemoveCmd.Flags().BoolVar(&aiClientsManaged, "managed", false, "gkill が登録した記録のあるアプリすべてから外す")
	aiClientsStopCmd.Flags().StringVar(&aiClientsStopExe, "exe", "", "止める MCP サーバの実行ファイル（デフォルトはこの exe）")
	AIClientsCmd.AddCommand(aiClientsDetectCmd, aiClientsAddCmd, aiClientsRemoveCmd, aiClientsStopCmd)
}

func runAIClientsAdd(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	manager := newAIClientsManagerFromOptions(os.Stdout)
	clients, err := manager.parseClients(aiClientsList)
	if err != nil {
		return err
	}
	if len(clients) == 0 {
		fmt.Fprintln(os.Stdout, cli_lang.Text("登録できる AI アプリが見つかりませんでした。", "No AI apps to register were found."))
		return nil
	}
	configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
	endpoint, err := resolveLocalServerEndpointReadOnly(ctx, configDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf(cli_lang.Text("%s がありません。gkill を一度起動してから、もう一度実行してください", "%s does not exist. Start gkill once, then run this again"), filepath.Join(configDir, "server_config.db"))
		}
		return err
	}
	entry, err := aiClientEntryForThisGkill(aiClientsName, aiClientsKind, endpoint)
	if err != nil {
		return err
	}
	return manager.Add(ctx, clients, entry)
}

// aiClientEntryForThisGkill は、この exe とこのホームで MCP サーバを起動する項目を作る。
func aiClientEntryForThisGkill(name string, kind string, endpoint *LocalServerEndpoint) (aiClientEntry, error) {
	exe, err := os.Executable()
	if err != nil {
		return aiClientEntry{}, fmt.Errorf("error at get executable path: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	homeDir, err := filepath.Abs(filepath.Clean(os.ExpandEnv(gkill_options.GkillHomeDir)))
	if err != nil {
		return aiClientEntry{}, fmt.Errorf("error at resolve gkill home dir: %w", err)
	}
	return buildAIClientEntry(name, kind, exe, homeDir, endpoint)
}

// buildAIClientEntry は項目の中身を決める。接続先はデフォルト（127.0.0.1:9999 の http）と違うときだけ環境変数で渡す。
func buildAIClientEntry(name string, kind string, exe string, homeDir string, endpoint *LocalServerEndpoint) (aiClientEntry, error) {
	if mcp.StartSpecFor(kind).Kind == "" {
		return aiClientEntry{}, fmt.Errorf(cli_lang.Text("--kind は read / write / readwrite のどれかです（%q）", "--kind must be read, write or readwrite (%q)"), kind)
	}
	if strings.TrimSpace(name) == "" {
		return aiClientEntry{}, errors.New(cli_lang.Text("--name が空です", "--name is empty"))
	}
	entry := aiClientEntry{
		Name:    name,
		Command: exe,
		Args:    []string{"--gkill_home_dir", homeDir, "mcp", "--kind", kind},
	}
	if endpoint == nil {
		return entry, nil
	}
	baseURL, err := loopbackBaseURL(endpoint.BaseURL)
	if err != nil {
		return aiClientEntry{}, err
	}
	env := map[string]string{}
	if baseURL != mcp.DefaultGkillBaseURL {
		env["GKILL_BASE_URL"] = baseURL
	}
	if strings.HasPrefix(baseURL, "https://") {
		// 手元の自己署名証明書（サブコマンドがサーバへ繋ぐときと同じく、ループバックに限って検証を外す）
		env["GKILL_INSECURE"] = "true"
	}
	if len(env) != 0 {
		entry.Env = env
	}
	return entry, nil
}

// loopbackBaseURL は "http://localhost:9999" を "http://127.0.0.1:9999" にする（MCP のデフォルトと同じ書き方に揃える）。
func loopbackBaseURL(baseURL string) (string, error) {
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("error at parse base url %q: %w", baseURL, err)
	}
	if strings.EqualFold(parsed.Hostname(), "localhost") {
		parsed.Host = net.JoinHostPort("127.0.0.1", parsed.Port())
		if parsed.Port() == "" {
			parsed.Host = "127.0.0.1"
		}
	}
	return strings.TrimSuffix(parsed.String(), "/"), nil
}

// ── 環境（テストで差し替える）────────────────────────────────────────────

// aiClientsEnv は AI アプリを探す場所と、外へ出る操作。
type aiClientsEnv struct {
	UserHome     string
	AppData      string
	LocalAppData string
	// CodexHome は CODEX_HOME（空なら ~/.codex）
	CodexHome string
	LookPath  func(file string) (string, error)
	Run       commandRunner
	// ClaudeDesktopRunning は Claude Desktop が起動しているかを返す（起動中は設定ファイルを書き戻されるので書かない）
	ClaudeDesktopRunning func() (bool, error)
	// InstalledPackages はこの利用者に登録された Store（MSIX）アプリのパッケージ名（Claude_1.0.0.0_x64__xxxx の形）
	InstalledPackages func() []string
}

func defaultAIClientsEnv() aiClientsEnv {
	home, err := os.UserHomeDir()
	if err != nil {
		home = os.Getenv("USERPROFILE")
	}
	return aiClientsEnv{
		UserHome:             home,
		AppData:              os.Getenv("APPDATA"),
		LocalAppData:         os.Getenv("LOCALAPPDATA"),
		CodexHome:            os.Getenv("CODEX_HOME"),
		LookPath:             exec.LookPath,
		Run:                  execCommandRunner,
		ClaudeDesktopRunning: claudeDesktopRunning,
		InstalledPackages:    installedPackages,
	}
}

// hasPackage は、この名前で始まる Store アプリが登録されているかを返す。
func hasPackage(env aiClientsEnv, prefixes ...string) bool {
	if env.InstalledPackages == nil {
		return false
	}
	for _, name := range env.InstalledPackages() {
		for _, prefix := range prefixes {
			if strings.HasPrefix(strings.ToLower(name), strings.ToLower(prefix)) {
				return true
			}
		}
	}
	return false
}

// isClaudeDesktopImage は claude.exe の場所が Claude Desktop のものかを返す（Claude Code の claude.exe を除く）。
func isClaudeDesktopImage(path string) bool {
	lower := strings.ToLower(strings.ReplaceAll(path, "/", `\`))
	return strings.Contains(lower, `\windowsapps\claude_`) || strings.Contains(lower, `\anthropicclaude\`)
}

func dirExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func globDirs(pattern string) []string {
	matches, err := filepath.Glob(pattern)
	if err != nil {
		return nil
	}
	dirs := []string{}
	for _, match := range matches {
		if dirExists(match) {
			dirs = append(dirs, match)
		}
	}
	slices.Sort(dirs)
	return dirs
}

// ── AI アプリごとの定義 ──────────────────────────────────────────────

// aiClientTarget は項目を置く1つの設定ファイル。
type aiClientTarget struct {
	File   string
	Format string
	// ClaudeCLI が空でなければ、書き込みは `claude mcp add/remove` に任せる（~/.claude.json は動いているセッションも書くため）
	ClaudeCLI string
}

type aiClientDef struct {
	ID    string
	Label string
	// Installed は入っているかを返す
	Installed func(env aiClientsEnv) bool
	// Targets は項目を置く設定ファイル（Claude Desktop は複数ありうる）
	Targets func(env aiClientsEnv) []aiClientTarget
	// TargetForFile は記録にあるファイルを、今の環境で扱う形にする
	TargetForFile func(env aiClientsEnv, file string) aiClientTarget
	// Running が true を返す間は書かない（nil なら起動中でも書ける）
	Running func(env aiClientsEnv) (bool, error)
}

// claudeDesktopConfigDirs は Claude Desktop が設定を読む場所の候補。MSIX 版は %APPDATA% への書き込みが
// パッケージの LocalCache へ転送され、どちらを読むかがバージョンによって違うため、存在する候補には全部書く。
// 新しい MSIX 版はさらに %LOCALAPPDATA%\Claude-Data\claude_<パッケージの発行元 ID>\ へ移り、LocalCache には
// 移ったことを示す印のファイルだけが残る（VM の実機で確かめた）。
func claudeDesktopConfigDirs(env aiClientsEnv) []string {
	dirs := []string{}
	if env.AppData != "" {
		dirs = append(dirs, filepath.Join(env.AppData, "Claude"))
	}
	if env.LocalAppData != "" {
		for _, packageDir := range globDirs(filepath.Join(env.LocalAppData, "Packages", "Claude_*")) {
			dirs = append(dirs, filepath.Join(packageDir, "LocalCache", "Roaming", "Claude"))
		}
		dirs = append(dirs, globDirs(filepath.Join(env.LocalAppData, "Claude-Data", "claude_*"))...)
	}
	return dirs
}

func claudeCodeCLI(env aiClientsEnv) string {
	if env.LookPath != nil {
		if path, err := env.LookPath("claude"); err == nil {
			return path
		}
	}
	if env.UserHome != "" {
		native := filepath.Join(env.UserHome, ".local", "bin", "claude.exe")
		if fileExists(native) {
			return native
		}
	}
	return ""
}

func codexHome(env aiClientsEnv) string {
	if env.CodexHome != "" {
		return env.CodexHome
	}
	return filepath.Join(env.UserHome, ".codex")
}

func lookPathOK(env aiClientsEnv, names ...string) bool {
	if env.LookPath == nil {
		return false
	}
	for _, name := range names {
		if _, err := env.LookPath(name); err == nil {
			return true
		}
	}
	return false
}

var aiClientDefs = map[string]aiClientDef{
	aiClientClaudeDesktop: {
		ID:    aiClientClaudeDesktop,
		Label: "Claude Desktop",
		Installed: func(env aiClientsEnv) bool {
			return hasPackage(env, "Claude_") ||
				(env.LocalAppData != "" && dirExists(filepath.Join(env.LocalAppData, "AnthropicClaude"))) ||
				(env.LocalAppData != "" && len(globDirs(filepath.Join(env.LocalAppData, "Packages", "Claude_*"))) != 0) ||
				(env.AppData != "" && fileExists(filepath.Join(env.AppData, "Claude", "claude_desktop_config.json")))
		},
		Targets: func(env aiClientsEnv) []aiClientTarget {
			candidates := claudeDesktopConfigDirs(env)
			targets := []aiClientTarget{}
			for _, dir := range candidates {
				if dirExists(dir) {
					targets = append(targets, aiClientTarget{File: filepath.Join(dir, "claude_desktop_config.json"), Format: aiClientFormatJSON})
				}
			}
			if len(targets) == 0 && len(candidates) != 0 {
				targets = append(targets, aiClientTarget{File: filepath.Join(candidates[0], "claude_desktop_config.json"), Format: aiClientFormatJSON})
			}
			return targets
		},
		TargetForFile: func(_ aiClientsEnv, file string) aiClientTarget {
			return aiClientTarget{File: file, Format: aiClientFormatJSON}
		},
		Running: func(env aiClientsEnv) (bool, error) {
			if env.ClaudeDesktopRunning == nil {
				return false, nil
			}
			return env.ClaudeDesktopRunning()
		},
	},
	aiClientClaudeCode: {
		ID:    aiClientClaudeCode,
		Label: "Claude Code",
		Installed: func(env aiClientsEnv) bool {
			return claudeCodeCLI(env) != ""
		},
		Targets: func(env aiClientsEnv) []aiClientTarget {
			return []aiClientTarget{{File: filepath.Join(env.UserHome, ".claude.json"), Format: aiClientFormatJSON, ClaudeCLI: claudeCodeCLI(env)}}
		},
		TargetForFile: func(env aiClientsEnv, file string) aiClientTarget {
			return aiClientTarget{File: file, Format: aiClientFormatJSON, ClaudeCLI: claudeCodeCLI(env)}
		},
	},
	aiClientCodex: {
		ID:    aiClientCodex,
		Label: "ChatGPT/Codex",
		Installed: func(env aiClientsEnv) bool {
			// ChatGPT デスクトップ・Codex アプリ（Store）・Codex CLI のどれか
			return hasPackage(env, "OpenAI.ChatGPT", "OpenAI.Codex_") || lookPathOK(env, "codex") || dirExists(codexHome(env))
		},
		Targets: func(env aiClientsEnv) []aiClientTarget {
			return []aiClientTarget{{File: filepath.Join(codexHome(env), "config.toml"), Format: aiClientFormatTOML}}
		},
		TargetForFile: func(_ aiClientsEnv, file string) aiClientTarget {
			return aiClientTarget{File: file, Format: aiClientFormatTOML}
		},
	},
	aiClientAntigravity: {
		ID:    aiClientAntigravity,
		Label: "Antigravity",
		Installed: func(env aiClientsEnv) bool {
			return lookPathOK(env, "agy", "antigravity") ||
				(env.LocalAppData != "" && dirExists(filepath.Join(env.LocalAppData, "Programs", "Antigravity"))) ||
				dirExists(filepath.Join(env.UserHome, ".gemini", "antigravity")) ||
				dirExists(filepath.Join(env.UserHome, ".gemini", "config"))
		},
		Targets: func(env aiClientsEnv) []aiClientTarget {
			return []aiClientTarget{{File: filepath.Join(env.UserHome, ".gemini", "config", "mcp_config.json"), Format: aiClientFormatJSON}}
		},
		TargetForFile: func(_ aiClientsEnv, file string) aiClientTarget {
			return aiClientTarget{File: file, Format: aiClientFormatJSON}
		},
	},
}

// ── gkill が書いた項目の記録 ──────────────────────────────────────────

type aiClientsRecord struct {
	Entries []aiClientsRecordEntry `json:"entries"`
}

type aiClientsRecordEntry struct {
	Client string `json:"client"`
	Name   string `json:"name"`
	File   string `json:"file"`
	// Hash は書いた直後の項目のハッシュ値（aiClientEntryHash）
	Hash string `json:"hash"`
}

func readAIClientsRecord(path string) (*aiClientsRecord, error) {
	record := &aiClientsRecord{}
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return record, nil
	}
	if err != nil {
		return nil, fmt.Errorf(cli_lang.Text("%s を読めません: %w", "cannot read %s: %w"), path, err)
	}
	if err := json.Unmarshal(content, record); err != nil {
		return nil, fmt.Errorf(cli_lang.Text("%s が読めません: %w", "cannot read %s: %w"), path, err)
	}
	return record, nil
}

func writeAIClientsRecord(path string, record *aiClientsRecord) error {
	content, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("error at encode %s: %w", path, err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf(cli_lang.Text("%s を作れません: %w", "cannot create %s: %w"), filepath.Dir(path), err)
	}
	temp := path + ".tmp"
	if err := os.WriteFile(temp, append(content, '\n'), 0o600); err != nil {
		return fmt.Errorf(cli_lang.Text("%s を書けません: %w", "cannot write %s: %w"), temp, err)
	}
	if err := os.Rename(temp, path); err != nil {
		_ = os.Remove(temp)
		return fmt.Errorf(cli_lang.Text("%s を差し替えられません: %w", "cannot replace %s: %w"), path, err)
	}
	return nil
}

func (r *aiClientsRecord) find(client, name, file string) *aiClientsRecordEntry {
	for index := range r.Entries {
		entry := &r.Entries[index]
		if entry.Client == client && entry.Name == name && strings.EqualFold(entry.File, file) {
			return entry
		}
	}
	return nil
}

func (r *aiClientsRecord) upsert(client, name, file, hash string) {
	if entry := r.find(client, name, file); entry != nil {
		entry.Hash = hash
		return
	}
	r.Entries = append(r.Entries, aiClientsRecordEntry{Client: client, Name: name, File: file, Hash: hash})
}

func (r *aiClientsRecord) drop(client, name, file string) {
	r.Entries = slices.DeleteFunc(r.Entries, func(entry aiClientsRecordEntry) bool {
		return entry.Client == client && entry.Name == name && strings.EqualFold(entry.File, file)
	})
}

// ── 本体 ─────────────────────────────────────────────────────────

type aiClientsManager struct {
	Env        aiClientsEnv
	RecordPath string
	Out        io.Writer
}

func newAIClientsManagerFromOptions(out io.Writer) *aiClientsManager {
	configDir := filepath.Clean(os.ExpandEnv(gkill_options.ConfigDir))
	return &aiClientsManager{
		Env:        defaultAIClientsEnv(),
		RecordPath: filepath.Join(configDir, aiClientsRecordFileName),
		Out:        out,
	}
}

// aiClientStatus は detect の1行。
type aiClientStatus struct {
	Client     string
	Installed  bool
	Running    bool
	Registered string
	// Kind は gkill が書いたままの項目の種別（read / readwrite / write。分からなければ空）。インストーラーの保守で今の選択を出すのに使う
	Kind string
}

func (s aiClientStatus) line() string {
	line := fmt.Sprintf("client=%s installed=%s running=%s registered=%s", s.Client, boolDigit(s.Installed), boolDigit(s.Running), s.Registered)
	if s.Kind != "" {
		line += " kind=" + s.Kind
	}
	return line
}

// aiClientEntryKind は項目の args から --kind の値を取り出す。
func aiClientEntryKind(entry map[string]any) string {
	args, _ := entry["args"].([]any)
	for index := 0; index+1 < len(args); index++ {
		if flag, _ := args[index].(string); flag == "--kind" {
			kind, _ := args[index+1].(string)
			return kind
		}
	}
	return ""
}

func boolDigit(value bool) string {
	if value {
		return "1"
	}
	return "0"
}

// parseClients は --clients を識別子の並びにする。detected は入っているもの全部。
func (m *aiClientsManager) parseClients(list string) ([]string, error) {
	clients := []string{}
	for _, item := range strings.Split(list, ",") {
		item = strings.ToLower(strings.TrimSpace(item))
		switch {
		case item == "":
			continue
		case item == aiClientsDetected:
			for _, id := range aiClientIDs {
				if aiClientDefs[id].Installed(m.Env) && !slices.Contains(clients, id) {
					clients = append(clients, id)
				}
			}
		case slices.Contains(aiClientIDs, item):
			if !slices.Contains(clients, item) {
				clients = append(clients, item)
			}
		default:
			return nil, fmt.Errorf(cli_lang.Text("未対応の AI アプリです: %q（%s・%s のどれか）", "unknown AI app: %q (one of %s, %s)"), item, strings.Join(aiClientIDs, ","), aiClientsDetected)
		}
	}
	return clients, nil
}

// managedClients は、この名前の項目を gkill が書いた記録のあるアプリ。
func (m *aiClientsManager) managedClients(name string) []string {
	record, err := readAIClientsRecord(m.RecordPath)
	if err != nil {
		return nil
	}
	clients := []string{}
	for _, id := range aiClientIDs {
		for _, entry := range record.Entries {
			if entry.Client == id && entry.Name == name {
				clients = append(clients, id)
				break
			}
		}
	}
	return clients
}

// aiClientTargetState は設定ファイルの今の項目。
type aiClientTargetState struct {
	Entry map[string]any
	Hash  string
	// Removable は gkill が消せる状態か（TOML は gkill のブロックの中にあること）
	Removable bool
}

func readAIClientTarget(target aiClientTarget, name string) (aiClientTargetState, error) {
	var entry map[string]any
	removable := true
	var err error
	switch target.Format {
	case aiClientFormatTOML:
		entry, removable, err = readTOMLEntry(target.File, name)
	default:
		entry, err = readJSONEntry(target.File, name)
	}
	if err != nil || entry == nil {
		return aiClientTargetState{}, err
	}
	hash, err := aiClientEntryHash(entry)
	if err != nil {
		return aiClientTargetState{}, err
	}
	return aiClientTargetState{Entry: entry, Hash: hash, Removable: removable}, nil
}

// writeAIClientTarget は項目を置く（entry が nil なら消す）。
func (m *aiClientsManager) writeAIClientTarget(ctx context.Context, target aiClientTarget, name string, entry *aiClientEntry, exists bool) error {
	if target.ClaudeCLI != "" {
		if exists {
			if output, err := m.Env.Run(ctx, target.ClaudeCLI, "mcp", "remove", name, "--scope", "user"); err != nil {
				return fmt.Errorf(cli_lang.Text("claude mcp remove に失敗しました: %w: %s", "claude mcp remove failed: %w: %s"), err, strings.TrimSpace(string(output)))
			}
		}
		if entry == nil {
			return nil
		}
		// 名前を先に置く（-e は値を複数とる指定なので、後ろに名前を置くと -e の値として扱われる）
		args := []string{"mcp", "add", name, "--scope", "user"}
		for _, key := range sortedKeys(entry.Env) {
			args = append(args, "-e", key+"="+entry.Env[key])
		}
		args = append(args, "--", entry.Command)
		args = append(args, entry.Args...)
		if output, err := m.Env.Run(ctx, target.ClaudeCLI, args...); err != nil {
			return fmt.Errorf(cli_lang.Text("claude mcp add に失敗しました: %w: %s", "claude mcp add failed: %w: %s"), err, strings.TrimSpace(string(output)))
		}
		return nil
	}
	switch target.Format {
	case aiClientFormatTOML:
		return writeTOMLEntry(target.File, entry, name)
	default:
		if entry == nil {
			return writeJSONEntry(target.File, name, nil)
		}
		return writeJSONEntry(target.File, name, entry.object())
	}
}

// Detect はアプリごとの状態を返す。
func (m *aiClientsManager) Detect(name string) ([]aiClientStatus, error) {
	record, err := readAIClientsRecord(m.RecordPath)
	if err != nil {
		return nil, err
	}
	statuses := []aiClientStatus{}
	for _, id := range aiClientIDs {
		def := aiClientDefs[id]
		status := aiClientStatus{Client: id, Installed: def.Installed(m.Env), Registered: aiClientRegisteredNone}
		if def.Running != nil && status.Installed {
			running, err := def.Running(m.Env)
			status.Running = err == nil && running
		}
		if status.Installed {
			status.Registered, status.Kind = m.registeredState(def, record, name)
		}
		statuses = append(statuses, status)
	}
	return statuses, nil
}

// registeredState は、項目のあるファイルを全部見て状態をまとめる（gkill 以外の項目 > 書き換え > gkill が書いたまま の順に優先する）。
// あわせて、gkill が書いたままの項目の種別を返す。
func (m *aiClientsManager) registeredState(def aiClientDef, record *aiClientsRecord, name string) (string, string) {
	state, kind := aiClientRegisteredNone, ""
	rank := map[string]int{aiClientRegisteredNone: 0, aiClientRegisteredManaged: 1, aiClientRegisteredModified: 2, aiClientRegisteredOther: 3}
	for _, target := range def.Targets(m.Env) {
		current, err := readAIClientTarget(target, name)
		if err != nil || current.Entry == nil {
			continue
		}
		recorded := record.find(def.ID, name, target.File)
		next := aiClientRegisteredOther
		switch {
		case recorded != nil && recorded.Hash == current.Hash && current.Removable:
			next = aiClientRegisteredManaged
			if kind == "" {
				kind = aiClientEntryKind(current.Entry)
			}
		case recorded != nil:
			next = aiClientRegisteredModified
		}
		if rank[next] > rank[state] {
			state = next
		}
	}
	if state != aiClientRegisteredManaged {
		kind = ""
	}
	return state, kind
}

// Add は選んだアプリに項目を足す。1つのアプリで失敗しても残りは続け、失敗をまとめて返す。
func (m *aiClientsManager) Add(ctx context.Context, clients []string, entry aiClientEntry) error {
	record, err := readAIClientsRecord(m.RecordPath)
	if err != nil {
		return err
	}
	desiredHash, err := aiClientEntryHash(entry.object())
	if err != nil {
		return err
	}
	errs := []error{}
	for _, id := range clients {
		if err := m.addToClient(ctx, aiClientDefs[id], record, entry, desiredHash); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", aiClientDefs[id].Label, err))
		}
	}
	if err := writeAIClientsRecord(m.RecordPath, record); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *aiClientsManager) addToClient(ctx context.Context, def aiClientDef, record *aiClientsRecord, entry aiClientEntry, desiredHash string) error {
	if !def.Installed(m.Env) {
		return errors.New(cli_lang.Text("見つかりません（インストールされていません）", "not found (not installed)"))
	}
	targets := def.Targets(m.Env)
	if len(targets) == 0 {
		return errors.New(cli_lang.Text("設定ファイルの場所が分かりません", "the location of the config file is unknown"))
	}
	// 先に全部読んで、書けるかを決める（途中まで書いて止まらないように）
	states := make([]aiClientTargetState, len(targets))
	needWrite := false
	for index, target := range targets {
		state, err := readAIClientTarget(target, entry.Name)
		if err != nil {
			return err
		}
		states[index] = state
		recorded := record.find(def.ID, entry.Name, target.File)
		switch {
		case state.Entry == nil:
			needWrite = true
		case state.Hash == desiredHash:
		case recorded != nil && recorded.Hash == state.Hash && state.Removable:
			needWrite = true
		default:
			return fmt.Errorf(cli_lang.Text("%s には既に %s という設定項目があります。gkill が書いたものではないので書き換えません（--name で別の名前にするか、その項目を削除してから、もう一度実行してください）", "%s already has an entry named %s that gkill did not write, so it is left as is (use another name, or remove that entry and try again)"), target.File, entry.Name)
		}
	}
	if needWrite && def.Running != nil {
		running, err := def.Running(m.Env)
		if err != nil {
			return fmt.Errorf(cli_lang.Text("起動しているかを確かめられません: %w", "cannot check whether it is running: %w"), err)
		}
		if running {
			return fmt.Errorf(cli_lang.Text("%s が起動しています。終了してから、もう一度実行してください（起動中は設定ファイルを書き戻されます）", "%s is running. Quit it, then run this again (while it is running, it writes its config file back)"), def.Label)
		}
	}
	for index, target := range targets {
		state := states[index]
		if state.Entry != nil && state.Hash == desiredHash {
			if state.Removable {
				record.upsert(def.ID, entry.Name, target.File, state.Hash)
			}
			fmt.Fprintf(m.Out, cli_lang.Text("%s: 登録済みです（%s）\n", "%s: already registered (%s)\n"), def.Label, target.File)
			continue
		}
		if err := m.writeAIClientTarget(ctx, target, entry.Name, &entry, state.Entry != nil); err != nil {
			return err
		}
		written, err := readAIClientTarget(target, entry.Name)
		if err != nil {
			return fmt.Errorf(cli_lang.Text("書き込んだ後に読み直せません: %w", "cannot read it again after writing: %w"), err)
		}
		if written.Entry == nil || written.Hash != desiredHash {
			return fmt.Errorf(cli_lang.Text("書き込んだ後に読み直すと、%s の %s が書いた内容と違います", "after writing, %s has %s different from what was written"), target.File, entry.Name)
		}
		record.upsert(def.ID, entry.Name, target.File, written.Hash)
		fmt.Fprintf(m.Out, cli_lang.Text("%s: 登録しました（%s）\n", "%s: registered (%s)\n"), def.Label, target.File)
	}
	return nil
}

// Remove は選んだアプリから、gkill が書いたままの項目だけを消す。書き換えられた項目・gkill 以外の項目は残して、その旨を出す。
func (m *aiClientsManager) Remove(ctx context.Context, clients []string, name string) error {
	record, err := readAIClientsRecord(m.RecordPath)
	if err != nil {
		return err
	}
	errs := []error{}
	for _, id := range clients {
		if err := m.removeFromClient(ctx, aiClientDefs[id], record, name); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", aiClientDefs[id].Label, err))
		}
	}
	if err := writeAIClientsRecord(m.RecordPath, record); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func (m *aiClientsManager) removeFromClient(ctx context.Context, def aiClientDef, record *aiClientsRecord, name string) error {
	// 記録にあるファイルと、今の場所のファイルの両方を見る
	targets := []aiClientTarget{}
	for _, entry := range record.Entries {
		if entry.Client == def.ID && entry.Name == name {
			targets = append(targets, def.TargetForFile(m.Env, entry.File))
		}
	}
	if def.Installed(m.Env) {
		for _, target := range def.Targets(m.Env) {
			if !slices.ContainsFunc(targets, func(t aiClientTarget) bool { return strings.EqualFold(t.File, target.File) }) {
				targets = append(targets, target)
			}
		}
	}

	removals := []aiClientTarget{}
	for _, target := range targets {
		state, err := readAIClientTarget(target, name)
		if err != nil {
			return err
		}
		recorded := record.find(def.ID, name, target.File)
		switch {
		case state.Entry == nil:
			record.drop(def.ID, name, target.File)
		case recorded == nil:
			fmt.Fprintf(m.Out, cli_lang.Text("%s: %s の %s は gkill が書いたものではないので残します\n", "%s: in %s, %s was not written by gkill, so it is kept\n"), def.Label, target.File, name)
		case recorded.Hash != state.Hash || !state.Removable:
			fmt.Fprintf(m.Out, cli_lang.Text("%s: %s の %s は書き換えられているので残します\n", "%s: in %s, %s has been changed, so it is kept\n"), def.Label, target.File, name)
			record.drop(def.ID, name, target.File)
		default:
			if def.ID == aiClientClaudeCode && target.ClaudeCLI == "" {
				return errors.New(cli_lang.Text(
					"claude コマンドが見つからないので消せません（Claude Code で `claude mcp remove "+name+" --scope user` を実行してください）",
					"cannot remove it because the claude command is not found (run `claude mcp remove "+name+" --scope user` in Claude Code)"))
			}
			removals = append(removals, target)
		}
	}
	if len(removals) == 0 {
		return nil
	}
	if def.Running != nil {
		running, err := def.Running(m.Env)
		if err != nil {
			return fmt.Errorf(cli_lang.Text("起動しているかを確かめられません: %w", "cannot check whether it is running: %w"), err)
		}
		if running {
			return fmt.Errorf(cli_lang.Text("%s が起動しています。終了してから、もう一度実行してください（起動中は設定ファイルを書き戻されます）", "%s is running. Quit it, then run this again (while it is running, it writes its config file back)"), def.Label)
		}
	}
	for _, target := range removals {
		if err := m.writeAIClientTarget(ctx, target, name, nil, true); err != nil {
			return err
		}
		after, err := readAIClientTarget(target, name)
		if err != nil {
			return fmt.Errorf(cli_lang.Text("削除した後に読み直せません: %w", "cannot read it again after removing: %w"), err)
		}
		if after.Entry != nil {
			return fmt.Errorf(cli_lang.Text("削除した後も %s に %s が残っています", "after removing, %s still has %s"), target.File, name)
		}
		record.drop(def.ID, name, target.File)
		fmt.Fprintf(m.Out, cli_lang.Text("%s: 登録を外しました（%s）\n", "%s: unregistered (%s)\n"), def.Label, target.File)
	}
	return nil
}

// Sync は setup（インストーラー）用。選んだアプリには足し、選ばれなかったアプリからは gkill が書いたままの項目を消す。
func (m *aiClientsManager) Sync(ctx context.Context, selected []string, entry aiClientEntry) error {
	errs := []error{}
	if len(selected) != 0 {
		if err := m.Add(ctx, selected, entry); err != nil {
			errs = append(errs, err)
		}
	}
	unselected := []string{}
	for _, id := range m.managedClients(entry.Name) {
		if !slices.Contains(selected, id) {
			unselected = append(unselected, id)
		}
	}
	if len(unselected) != 0 {
		if err := m.Remove(ctx, unselected, entry.Name); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}
