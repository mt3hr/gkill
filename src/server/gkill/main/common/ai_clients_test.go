package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	toml "github.com/pelletier/go-toml/v2"
)

// aiClientsTestHarness は一時ディレクトリを利用者のホーム・%APPDATA%・%LOCALAPPDATA% に見立てる。実際の AI アプリの設定には触れない。
type aiClientsTestHarness struct {
	t        *testing.T
	manager  *aiClientsManager
	out      *bytes.Buffer
	home     string
	appData  string
	localApp string
	// paths は LookPath が見つけるコマンド
	paths map[string]string
	// running は Claude Desktop が起動中か
	running bool
	// packages は登録済みの Store アプリ
	packages []string
	// runs は Run に渡されたコマンド
	runs [][]string
	// onRun は Run の中身（Claude Code の CLI の振る舞いを真似る）
	onRun func(name string, args []string) error
}

func newAIClientsTestHarness(t *testing.T) *aiClientsTestHarness {
	t.Helper()
	root := t.TempDir()
	h := &aiClientsTestHarness{
		t:        t,
		out:      &bytes.Buffer{},
		home:     filepath.Join(root, "home"),
		appData:  filepath.Join(root, "home", "AppData", "Roaming"),
		localApp: filepath.Join(root, "home", "AppData", "Local"),
		paths:    map[string]string{},
	}
	for _, dir := range []string{h.home, h.appData, h.localApp} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	h.manager = &aiClientsManager{
		Env: aiClientsEnv{
			UserHome:     h.home,
			AppData:      h.appData,
			LocalAppData: h.localApp,
			LookPath: func(file string) (string, error) {
				if path, ok := h.paths[file]; ok {
					return path, nil
				}
				return "", errors.New("not found")
			},
			Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
				h.runs = append(h.runs, append([]string{name}, args...))
				if h.onRun != nil {
					if err := h.onRun(name, args); err != nil {
						return []byte(err.Error()), err
					}
				}
				return nil, nil
			},
			ClaudeDesktopRunning: func() (bool, error) { return h.running, nil },
			InstalledPackages:    func() []string { return h.packages },
		},
		RecordPath: filepath.Join(root, "gkill_home", "configs", aiClientsRecordFileName),
		Out:        h.out,
	}
	return h
}

func (h *aiClientsTestHarness) mkdir(parts ...string) string {
	h.t.Helper()
	dir := filepath.Join(parts...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		h.t.Fatal(err)
	}
	return dir
}

func (h *aiClientsTestHarness) write(path string, content string) {
	h.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		h.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		h.t.Fatal(err)
	}
}

func (h *aiClientsTestHarness) read(path string) string {
	h.t.Helper()
	content, err := os.ReadFile(path)
	if err != nil {
		h.t.Fatal(err)
	}
	return string(content)
}

func (h *aiClientsTestHarness) record() *aiClientsRecord {
	h.t.Helper()
	record, err := readAIClientsRecord(h.manager.RecordPath)
	if err != nil {
		h.t.Fatal(err)
	}
	return record
}

func testAIClientEntry(name string, kind string) aiClientEntry {
	return aiClientEntry{
		Name:    name,
		Command: `C:\Program Files\gkill test\gkill_server.exe`,
		Args:    []string{"--gkill_home_dir", `C:\gkill test\home`, "mcp", "--kind", kind},
	}
}

// Claude Desktop: 既存のキーの並び・ほかの項目・値を変えずに足し、2回目は何もしない。gkill が書いたままなら消せる。
func TestAIClientsJSONKeepsOtherKeysAndIsIdempotent(t *testing.T) {
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.appData, "Claude"), "claude_desktop_config.json")
	original := `{
  "zeta": 1,
  "mcpServers": {
    "other": {"command": "other.exe", "args": ["a"]}
  },
  "alpha": {"nested": [1, 2, 3]}
}
`
	h.write(configPath, original)
	entry := testAIClientEntry("gkill", "read")

	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, entry); err != nil {
		t.Fatal(err)
	}
	written := h.read(configPath)
	// キーの並びは zeta → mcpServers → alpha のまま、mcpServers の中は other → gkill
	order := []string{`"zeta"`, `"mcpServers"`, `"other"`, `"gkill"`, `"alpha"`}
	last := -1
	for _, key := range order {
		index := strings.Index(written, key)
		if index <= last {
			t.Fatalf("キーの並びが変わった（%s）:\n%s", key, written)
		}
		last = index
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(written), &decoded); err != nil {
		t.Fatal(err)
	}
	if got := decoded["alpha"].(map[string]any)["nested"].([]any); len(got) != 3 {
		t.Errorf("ほかの値が変わった: %v", got)
	}
	gkillEntry := decoded["mcpServers"].(map[string]any)["gkill"].(map[string]any)
	if gkillEntry["command"] != entry.Command {
		t.Errorf("command = %v", gkillEntry["command"])
	}
	if _, ok := gkillEntry["env"]; ok {
		t.Errorf("デフォルトの接続先なのに env を書いた: %v", gkillEntry)
	}
	if backup := h.read(configPath + aiClientBackupSuffix); backup != original {
		t.Errorf("バックアップが元の内容でない:\n%s", backup)
	}
	if len(h.record().Entries) != 1 {
		t.Fatalf("記録 = %+v", h.record().Entries)
	}

	// 2回目は書かない
	if err := os.Remove(configPath + aiClientBackupSuffix); err != nil {
		t.Fatal(err)
	}
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, entry); err != nil {
		t.Fatal(err)
	}
	if h.read(configPath) != written {
		t.Error("2回目に内容が変わった")
	}
	if _, err := os.Stat(configPath + aiClientBackupSuffix); !errors.Is(err, os.ErrNotExist) {
		t.Error("2回目に書き直した（バックアップができている）")
	}

	statuses, err := h.manager.Detect("gkill")
	if err != nil {
		t.Fatal(err)
	}
	if statuses[0].Registered != aiClientRegisteredManaged {
		t.Errorf("detect = %+v", statuses[0])
	}

	if err := h.manager.Remove(context.Background(), []string{aiClientClaudeDesktop}, "gkill"); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(h.read(configPath)), &decoded); err != nil {
		t.Fatal(err)
	}
	servers := decoded["mcpServers"].(map[string]any)
	if _, ok := servers["gkill"]; ok {
		t.Error("消えていない")
	}
	if _, ok := servers["other"]; !ok {
		t.Error("ほかの項目まで消えた")
	}
	if len(h.record().Entries) != 0 {
		t.Errorf("記録が残った: %+v", h.record().Entries)
	}
}

// 利用者が書き換えた項目は消さない。gkill 以外が書いた同じ名前の項目は書き換えない。
func TestAIClientsJSONLeavesUserEdits(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.packages = []string{"Claude_1.0.0.0_x64__testpkg"}
	configPath := filepath.Join(h.mkdir(h.appData, "Claude"), "claude_desktop_config.json")
	entry := testAIClientEntry("gkill", "read")
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, entry); err != nil {
		t.Fatal(err)
	}
	if err := writeJSONEntry(configPath, "gkill", map[string]any{"command": "edited.exe", "args": []any{}}); err != nil {
		t.Fatal(err)
	}
	statuses, _ := h.manager.Detect("gkill")
	if statuses[0].Registered != aiClientRegisteredModified {
		t.Errorf("detect = %+v", statuses[0])
	}
	if err := h.manager.Remove(context.Background(), h.manager.managedClients("gkill"), "gkill"); err != nil {
		t.Fatal(err)
	}
	if entry, _ := readJSONEntry(configPath, "gkill"); entry == nil || entry["command"] != "edited.exe" {
		t.Errorf("書き換えた項目が消えた: %v", entry)
	}
	if !strings.Contains(h.out.String(), "書き換えられているので残します") {
		t.Errorf("残した旨が出ていない: %s", h.out.String())
	}

	// 記録が外れたので、もう gkill の項目ではない。足そうとしても書き換えない
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, entry); err == nil {
		t.Error("gkill 以外の項目を書き換えた")
	}
	if entry, _ := readJSONEntry(configPath, "gkill"); entry["command"] != "edited.exe" {
		t.Errorf("gkill 以外の項目を書き換えた: %v", entry)
	}
}

// 起動中の Claude Desktop には書かない（起動中のアプリが設定を書き戻すため）。
func TestAIClientsClaudeDesktopRefusesWhileRunning(t *testing.T) {
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.appData, "Claude"), "claude_desktop_config.json")
	h.write(configPath, "{}\n")
	h.running = true
	err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read"))
	if err == nil || !strings.Contains(err.Error(), "起動しています") {
		t.Fatalf("err = %v", err)
	}
	if h.read(configPath) != "{}\n" {
		t.Error("起動中なのに書いた")
	}
	statuses, _ := h.manager.Detect("gkill")
	if !statuses[0].Running {
		t.Errorf("detect が起動中を出さない: %+v", statuses[0])
	}
}

// 表示言語が日本語でなければ、登録・解除の結果と断る理由は英語で出る（サンプルデータのバッチとインストーラーに出るため）。
func TestAIClientsMessagesFollowUILanguage(t *testing.T) {
	restore := cli_lang.SetJapaneseForTest(false)
	defer restore()
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.appData, "Claude"), "claude_desktop_config.json")
	h.write(configPath, "{}\n")

	h.running = true
	err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read"))
	if err == nil || !strings.Contains(err.Error(), "Claude Desktop is running. Quit it, then run this again") {
		t.Fatalf("err = %v", err)
	}

	h.running = false
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	if err := h.manager.Remove(context.Background(), []string{aiClientClaudeDesktop}, "gkill"); err != nil {
		t.Fatal(err)
	}
	want := "Claude Desktop: registered (" + configPath + ")\nClaude Desktop: unregistered (" + configPath + ")\n"
	if h.out.String() != want {
		t.Errorf("out = %q, want %q", h.out.String(), want)
	}
}

// MSIX 版の場所と %APPDATA% の両方があれば両方に書く。
func TestAIClientsClaudeDesktopWritesEveryExistingConfigDir(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.mkdir(h.appData, "Claude")
	msixDir := h.mkdir(h.localApp, "Packages", "Claude_testpkg", "LocalCache", "Roaming", "Claude")
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(h.appData, "Claude", "claude_desktop_config.json"), filepath.Join(msixDir, "claude_desktop_config.json")} {
		if entry, err := readJSONEntry(path, "gkill"); err != nil || entry == nil {
			t.Errorf("%s に書いていない: %v", path, err)
		}
	}
	if got := len(h.record().Entries); got != 2 {
		t.Errorf("記録の数 = %d", got)
	}
}

// 新しい MSIX 版は %LOCALAPPDATA%\Claude-Data\claude_<発行元 ID>\ を読む。そこにある設定（ほかのキー入り）へ項目を足す。
func TestAIClientsClaudeDesktopWritesClaudeDataDir(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.mkdir(h.localApp, "Packages", "Claude_testpkg", "LocalCache", "Roaming", "Claude")
	dataDir := h.mkdir(h.localApp, "Claude-Data", "claude_testpkg")
	configPath := filepath.Join(dataDir, "claude_desktop_config.json")
	if err := os.WriteFile(configPath, []byte("{\n  \"preferences\": {\n    \"keep\": true\n  }\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	if entry, err := readJSONEntry(configPath, "gkill"); err != nil || entry == nil {
		t.Fatalf("Claude-Data の設定に書いていない: %v", err)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"keep": true`) {
		t.Errorf("ほかのキーが消えた: %s", data)
	}
}

// BOM 付きのファイルは BOM を残す。不正な JSON は書き換えない。
func TestAIClientsJSONKeepsBOMAndRefusesBrokenFile(t *testing.T) {
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.appData, "Claude"), "claude_desktop_config.json")
	h.write(configPath, "\uFEFF{\"a\": true}")
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h.read(configPath), "\uFEFF{") {
		t.Error("BOM が消えた")
	}

	h.write(configPath, `{"a": `)
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeDesktop}, testAIClientEntry("gkill2", "read")); err == nil {
		t.Error("不正な JSON に書いた")
	}
	if h.read(configPath) != `{"a": ` {
		t.Error("不正な JSON を書き換えた")
	}
}

// ChatGPT・Codex: 始まりと終わりを示す行で囲んだブロックを末尾に足し、全体が TOML として読める。消すと元に戻る。種別を変えるとブロックを置き換える。
func TestAIClientsTOMLBlockAddReplaceRemove(t *testing.T) {
	h := newAIClientsTestHarness(t)
	codexDir := h.mkdir(h.home, ".codex")
	configPath := filepath.Join(codexDir, "config.toml")
	original := "model = 'gpt-test'\n\n[mcp_servers.other]\ncommand = 'other.exe'\n"
	h.write(configPath, original)

	if err := h.manager.Add(context.Background(), []string{aiClientCodex}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	written := h.read(configPath)
	if !strings.HasPrefix(written, original) {
		t.Errorf("元の内容が変わった:\n%s", written)
	}
	document := map[string]any{}
	if err := toml.Unmarshal([]byte(written), &document); err != nil {
		t.Fatalf("TOML として読めない: %v\n%s", err, written)
	}
	servers := document["mcp_servers"].(map[string]any)
	gkill := servers["gkill"].(map[string]any)
	if gkill["command"] != `C:\Program Files\gkill test\gkill_server.exe` {
		t.Errorf("パスの \\ が崩れた: %v", gkill["command"])
	}
	if _, ok := servers["other"]; !ok {
		t.Error("ほかの項目が消えた")
	}

	// 種別を変えると置き換える（ブロックは1つのまま）
	withEnv := testAIClientEntry("gkill", "readwrite")
	withEnv.Env = map[string]string{"GKILL_BASE_URL": "http://127.0.0.1:8888"}
	if err := h.manager.Add(context.Background(), []string{aiClientCodex}, withEnv); err != nil {
		t.Fatal(err)
	}
	replaced := h.read(configPath)
	if strings.Count(replaced, tomlBlockBegin("gkill")) != 1 {
		t.Errorf("ブロックが1つでない:\n%s", replaced)
	}
	entry, inBlock, err := readTOMLEntry(configPath, "gkill")
	if err != nil || !inBlock || entry["env"].(map[string]any)["GKILL_BASE_URL"] != "http://127.0.0.1:8888" {
		t.Errorf("置き換わっていない: %v %v %v", entry, inBlock, err)
	}
	// インストーラーの保守は、detect の kind= で今の選択を出す
	statuses, err := h.manager.Detect("gkill")
	if err != nil {
		t.Fatal(err)
	}
	if line := statuses[2].line(); line != "client=codex installed=1 running=0 registered=managed kind=readwrite" {
		t.Errorf("detect = %q", line)
	}

	if err := h.manager.Remove(context.Background(), []string{aiClientCodex}, "gkill"); err != nil {
		t.Fatal(err)
	}
	if got := h.read(configPath); got != original {
		t.Errorf("消した後が元と違う:\n%q\n%q", got, original)
	}
}

// ChatGPT・Codex がツールの許可をブロックの中に書き足しても、gkill が書いたままと見なして、ブロックごと消せる。
func TestAIClientsTOMLToolApprovalsKeepItManaged(t *testing.T) {
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.home, ".codex"), "config.toml")
	original := "model = 'gpt-test'\n"
	h.write(configPath, original)
	if err := h.manager.Add(context.Background(), []string{aiClientCodex}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	// アプリが書き足す形（gkill の表の直後、終わりを示す行の前）
	approvals := "\n[mcp_servers.gkill.tools.gkill_get_kyous]\napproval_mode = \"approve\"\n"
	h.write(configPath, strings.Replace(h.read(configPath), tomlBlockEnd("gkill"), strings.TrimPrefix(approvals, "\n")+tomlBlockEnd("gkill"), 1))
	if !strings.Contains(h.read(configPath), "approval_mode") {
		t.Fatal("許可を書き足せていない")
	}
	statuses, err := h.manager.Detect("gkill")
	if err != nil {
		t.Fatal(err)
	}
	if line := statuses[2].line(); line != "client=codex installed=1 running=0 registered=managed kind=read" {
		t.Errorf("detect = %q", line)
	}
	// 同じ内容を足しても書き直さない（許可が残る）
	if err := h.manager.Add(context.Background(), []string{aiClientCodex}, testAIClientEntry("gkill", "read")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(h.read(configPath), "approval_mode") {
		t.Error("同じ内容なのに書き直して、許可が消えた")
	}
	if err := h.manager.Remove(context.Background(), []string{aiClientCodex}, "gkill"); err != nil {
		t.Fatal(err)
	}
	if got := h.read(configPath); got != original {
		t.Errorf("消した後が元と違う（許可の表が残った）:\n%q", got)
	}
}

// 利用者がブロックの外に書いた同じ名前の項目は書き換えない。インライン表のように足すと TOML として読めなくなるファイルにも書かない。
func TestAIClientsTOMLRefusesUnmanagedAndBreakingWrites(t *testing.T) {
	h := newAIClientsTestHarness(t)
	configPath := filepath.Join(h.mkdir(h.home, ".codex"), "config.toml")
	userWritten := "[mcp_servers.gkill]\ncommand = 'gkill_server'\nargs = ['mcp', '--kind', 'read']\n"
	h.write(configPath, userWritten)
	if err := h.manager.Add(context.Background(), []string{aiClientCodex}, testAIClientEntry("gkill", "read")); err == nil {
		t.Error("利用者の項目を書き換えた")
	}
	if h.read(configPath) != userWritten {
		t.Error("利用者の項目を書き換えた")
	}
	statuses, _ := h.manager.Detect("gkill")
	if statuses[2].Registered != aiClientRegisteredOther {
		t.Errorf("detect = %+v", statuses[2])
	}

	inline := "mcp_servers = { other = { command = 'other.exe' } }\n"
	h.write(configPath, inline)
	err := h.manager.Add(context.Background(), []string{aiClientCodex}, testAIClientEntry("gkill", "read"))
	if err == nil || !strings.Contains(err.Error(), "TOML として読めなくなる") {
		t.Errorf("err = %v", err)
	}
	if h.read(configPath) != inline {
		t.Error("TOML として読めなくなる書き込みをした")
	}
}

// TOML の文字列: ' を含むパスは基本文字列にし、読み戻して同じ値になる。
func TestTOMLStringRoundTrip(t *testing.T) {
	for _, value := range []string{`C:\Users\testuser\gkill`, `C:\it's\gkill`, "tab\there", `"quoted"`} {
		document := map[string]any{}
		if err := toml.Unmarshal([]byte("v = "+tomlString(value)+"\n"), &document); err != nil {
			t.Errorf("%q: %v", value, err)
			continue
		}
		if document["v"] != value {
			t.Errorf("%q → %q", value, document["v"])
		}
	}
}

// Claude Code は CLI（claude mcp add/remove）で書く。名前は -e より前、コマンドは -- の後ろ。
// CLI が足す "type": "stdio" や空の env があっても、gkill が書いたままと見なす。
func TestAIClientsClaudeCodeUsesCLI(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.paths["claude"] = `C:\testbin\claude.exe`
	claudeJSON := filepath.Join(h.home, ".claude.json")
	h.write(claudeJSON, `{"numStartups": 3, "mcpServers": {}}`)
	h.onRun = func(_ string, args []string) error {
		switch {
		case len(args) >= 3 && args[0] == "mcp" && args[1] == "add":
			separator := slices.Index(args, "--")
			env := map[string]any{}
			for index := 3; index < separator; index++ {
				if args[index] == "-e" {
					key, value, _ := strings.Cut(args[index+1], "=")
					env[key] = value
				}
			}
			rest := []any{}
			for _, arg := range args[separator+2:] {
				rest = append(rest, arg)
			}
			return writeJSONEntry(claudeJSON, args[2], map[string]any{"type": "stdio", "command": args[separator+1], "args": rest, "env": env})
		case len(args) >= 3 && args[0] == "mcp" && args[1] == "remove":
			return writeJSONEntry(claudeJSON, args[2], nil)
		}
		return errors.New("unexpected")
	}

	entry := testAIClientEntry("gkill_sample_data", "read")
	entry.Env = map[string]string{"GKILL_BASE_URL": "http://127.0.0.1:8888"}
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeCode}, entry); err != nil {
		t.Fatal(err)
	}
	want := append([]string{`C:\testbin\claude.exe`, "mcp", "add", "gkill_sample_data", "--scope", "user", "-e", "GKILL_BASE_URL=http://127.0.0.1:8888", "--", entry.Command}, entry.Args...)
	if len(h.runs) != 1 || !slices.Equal(h.runs[0], want) {
		t.Fatalf("CLI の呼び方\n got  %q\n want %q", h.runs, want)
	}
	statuses, _ := h.manager.Detect("gkill_sample_data")
	if statuses[1].Registered != aiClientRegisteredManaged {
		t.Errorf("detect = %+v", statuses[1])
	}

	// 2回目は CLI を呼ばない
	if err := h.manager.Add(context.Background(), []string{aiClientClaudeCode}, entry); err != nil {
		t.Fatal(err)
	}
	if len(h.runs) != 1 {
		t.Errorf("2回目に CLI を呼んだ: %q", h.runs)
	}

	if err := h.manager.Remove(context.Background(), h.manager.managedClients("gkill_sample_data"), "gkill_sample_data"); err != nil {
		t.Fatal(err)
	}
	if got := h.runs[len(h.runs)-1]; !slices.Equal(got, []string{`C:\testbin\claude.exe`, "mcp", "remove", "gkill_sample_data", "--scope", "user"}) {
		t.Errorf("remove の呼び方 = %q", got)
	}
	var decoded map[string]any
	if err := json.Unmarshal([]byte(h.read(claudeJSON)), &decoded); err != nil {
		t.Fatal(err)
	}
	if decoded["numStartups"] != float64(3) {
		t.Errorf("ほかの値が変わった: %v", decoded)
	}
}

// 入っていないアプリは detected に含めず、名前を指定して足そうとすると止める。
func TestAIClientsDetectedListsOnlyInstalled(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.mkdir(h.home, ".codex")
	clients, err := h.manager.parseClients(aiClientsDetected)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(clients, []string{aiClientCodex}) {
		t.Errorf("detected = %v", clients)
	}
	if err := h.manager.Add(context.Background(), []string{aiClientAntigravity}, testAIClientEntry("gkill", "read")); err == nil {
		t.Error("入っていないアプリに書いた")
	}
	if _, err := h.manager.parseClients("unknown_app"); err == nil {
		t.Error("未対応の名前を受け付けた")
	}
}

// setup の同期: 選んだものには足し、外したものからは gkill が書いたままの項目を消す。
func TestAIClientsSyncRemovesUnselectedManaged(t *testing.T) {
	h := newAIClientsTestHarness(t)
	h.mkdir(h.home, ".codex")
	h.packages = []string{"Claude_1.0.0.0_x64__testpkg"}
	entry := testAIClientEntry("gkill", "read")
	if err := h.manager.Sync(context.Background(), []string{aiClientClaudeDesktop, aiClientCodex}, entry); err != nil {
		t.Fatal(err)
	}
	if err := h.manager.Sync(context.Background(), []string{aiClientCodex}, entry); err != nil {
		t.Fatal(err)
	}
	if got := h.manager.managedClients("gkill"); !slices.Equal(got, []string{aiClientCodex}) {
		t.Errorf("managed = %v", got)
	}
	if entry, _ := readJSONEntry(filepath.Join(h.appData, "Claude", "claude_desktop_config.json"), "gkill"); entry != nil {
		t.Error("外したアプリに項目が残った")
	}
}

func TestBuildAIClientEntryEnv(t *testing.T) {
	cases := []struct {
		name    string
		baseURL string
		wantEnv map[string]string
	}{
		{"デフォルトの接続先は書かない", "http://localhost:9999", nil},
		{"別のポートは書く", "http://localhost:8888", map[string]string{"GKILL_BASE_URL": "http://127.0.0.1:8888"}},
		{"TLS は検証を外す", "https://localhost:9999", map[string]string{"GKILL_BASE_URL": "https://127.0.0.1:9999", "GKILL_INSECURE": "true"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			entry, err := buildAIClientEntry("gkill", "read", `C:\gkill\gkill_server.exe`, `C:\gkill home`, &LocalServerEndpoint{BaseURL: c.baseURL})
			if err != nil {
				t.Fatal(err)
			}
			if len(entry.Env) != len(c.wantEnv) {
				t.Fatalf("env = %v", entry.Env)
			}
			for key, value := range c.wantEnv {
				if entry.Env[key] != value {
					t.Errorf("env[%s] = %q", key, entry.Env[key])
				}
			}
			if !slices.Equal(entry.Args, []string{"--gkill_home_dir", `C:\gkill home`, "mcp", "--kind", "read"}) {
				t.Errorf("args = %q", entry.Args)
			}
		})
	}
	if _, err := buildAIClientEntry("gkill", "admin", "x", "y", nil); err == nil {
		t.Error("未対応の種別を受け付けた")
	}
}

func TestIsClaudeDesktopImage(t *testing.T) {
	cases := map[string]bool{
		`C:\Program Files\WindowsApps\Claude_1.0.0.0_x64__test\app\claude.exe`:  true,
		`C:\Users\testuser\AppData\Local\AnthropicClaude\app-1.0.0\claude.exe`:  true,
		`C:\Users\testuser\.local\bin\claude.exe`:                               false,
		`C:\Users\testuser\AppData\Roaming\Claude\claude-code\2.0.0\claude.exe`: false,
		``: false,
	}
	for path, want := range cases {
		if got := isClaudeDesktopImage(path); got != want {
			t.Errorf("%q = %v", path, got)
		}
	}
}

// AI アプリが起動した gkill（mcp サブコマンド）だけを止める対象にし、待ち受けるサーバは止めない。
func TestIsMCPCommandLine(t *testing.T) {
	cases := []struct {
		args []string
		want bool
	}{
		{[]string{`C:\gkill\gkill_server.exe`, "--gkill_home_dir", `C:\home`, "mcp", "--kind", "read"}, true},
		{[]string{`C:\gkill\gkill_server.exe`, "mcp"}, true},
		{[]string{`C:\gkill\gkill_server.exe`}, false},
		{[]string{`C:\gkill\gkill_server.exe`, "--gkill_home_dir", `C:\home`}, false},
		{[]string{`C:\mcp\gkill_server.exe`, "--gkill_home_dir", `C:\mcp home`}, false},
		{nil, false},
	}
	for _, c := range cases {
		if got := isMCPCommandLine(c.args); got != c.want {
			t.Errorf("isMCPCommandLine(%q) = %v, want %v", c.args, got, c.want)
		}
	}
}
