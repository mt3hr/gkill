package sdk

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func mkdirForTest(t *testing.T, elements ...string) string {
	t.Helper()
	dir := filepath.Join(elements...)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

// gkill が渡した値を優先し、無ければ $GKILL_HOME/datas/〈利用者ID〉 とみなす。
func TestSetUserDataEnv(t *testing.T) {
	home := t.TempDir()
	t.Setenv("GKILL_HOME", home)
	cases := []struct {
		name, given, userID, want string
	}{
		{"gkill が渡した値を使う", filepath.Join(home, "elsewhere", "testuser"), "testuser", filepath.Join(home, "elsewhere", "testuser")},
		{"渡されなければ datas の下", "", "testuser", filepath.Join(home, "datas", "testuser")},
		{"利用者 ID が分からなければ決めない", "", "", ""},
		{"パスになる利用者 ID は使わない", "", "../testuser", ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Setenv(UserDataEnv, c.given)
			setUserDataEnv("", c.userID)
			if got := os.Getenv(UserDataEnv); got != c.want {
				t.Errorf("%s = %q, want %q", UserDataEnv, got, c.want)
			}
		})
	}
}

// GKILL_USER_DATA が分からないとき、ドライブの直下（/Twitter）を読みに行かない。
func TestParseSourcePatternsKeepsUnknownUserData(t *testing.T) {
	t.Setenv(UserDataEnv, "")
	want := UserDataSourceDirs("Twitter")
	if got := ParseSourcePatterns(nil, want...); !slices.Equal(got, want) {
		t.Errorf("patterns = %v, want %v", got, want)
	}
}

// デフォルトは2つとも読む。日付などを付けたフォルダは、無くても警告しない。
func TestExpandDefaultUserDataPatterns(t *testing.T) {
	root := t.TempDir()
	t.Setenv(UserDataEnv, root)
	patterns := ParseSourcePatterns([]any{}, UserDataSourceDirs("Twitter")...)

	if src := ExpandSourcePatterns(patterns); len(src.Missing) != 2 {
		t.Errorf("元のフォルダも無いときは警告する: Missing = %v", src.Missing)
	}
	base := mkdirForTest(t, root, "Twitter")
	src := ExpandSourcePatterns(patterns)
	if len(src.Missing) != 0 || !slices.Equal(src.Dirs, []string{base}) {
		t.Errorf("Dirs = %v, Missing = %v", src.Dirs, src.Missing)
	}
	dated := mkdirForTest(t, root, "Twitter_20240101")
	if src := ExpandSourcePatterns(patterns); !slices.Equal(src.Dirs, []string{base, dated}) {
		t.Errorf("Dirs = %v", src.Dirs)
	}
	// 利用者のフォルダの外の指定は、これまでどおり警告する
	other := filepath.ToSlash(t.TempDir())
	mkdirForTest(t, other, "Twitter")
	if src := ExpandSourcePatterns([]string{other + "/Twitter_*"}); len(src.Missing) != 1 {
		t.Errorf("Missing = %v", src.Missing)
	}
}

// フォルダを作るのは、設定がそのフォルダを読む利用者だけ。
func TestEnsureDataFolder(t *testing.T) {
	cases := []struct {
		name    string
		cfg     Config
		created bool
	}{
		{"デフォルトの設定", Config{ConfigKeySourceDirs: UserDataSourceDirs("Twitter")}, true},
		{"取り込み元が空", Config{ConfigKeySourceDirs: []any{}}, true},
		{"別の場所にしている", Config{ConfigKeySourceDirs: []any{"~/Kyou/Twitter_*"}}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// 利用者のフォルダごと無くても作る
			root := filepath.Join(t.TempDir(), "datas", "testuser")
			t.Setenv(UserDataEnv, root)
			for range 2 { // 2回目は何も変わらない
				folder, used, err := ensureDataFolder("Twitter", c.cfg)
				if err != nil || used != c.created || folder != filepath.Join(root, "Twitter") {
					t.Fatalf("folder = %q, used = %v, err = %v", folder, used, err)
				}
			}
			if _, err := os.Stat(filepath.Join(root, "Twitter")); (err == nil) != c.created {
				t.Errorf("作られたか = %v, want %v", err == nil, c.created)
			}
		})
	}
}

func TestRunPrepareDataFolder(t *testing.T) {
	root := t.TempDir()
	t.Setenv(UserDataEnv, root)
	h := Handler{RepName: "Twitter", DataFolder: "Twitter", DataGuide: func(lang string) string { return "guide:" + lang }}
	lang := ""
	run := func(h Handler, cfg Config) DataFolderResult {
		t.Helper()
		var out bytes.Buffer
		if !runPrepareDataFolder(h, cfg, lang, &out) {
			t.Fatal("失敗した")
		}
		result := DataFolderResult{}
		if err := json.Unmarshal(out.Bytes(), &result); err != nil {
			t.Fatalf("%v: %s", err, out.String())
		}
		return result
	}
	want := DataFolderResult{Name: "Twitter", Folder: filepath.Join(root, "Twitter"), Guide: "guide:en"}
	if got := run(h, Config{ConfigKeyLanguage: "en"}); got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	// インストーラーの画面の言語があれば、そちらで書く
	lang = "fr"
	if got := run(h, Config{ConfigKeyLanguage: "en"}); got.Guide != "guide:fr" {
		t.Errorf("Guide = %q, want guide:fr", got.Guide)
	}
	// 取り込み元を変えている利用者には、変えた場所を案内する
	custom := filepath.Join(root, "custom")
	if got := run(h, Config{ConfigKeySourceDirs: []any{custom}}); got.Folder != custom {
		t.Errorf("Folder = %q, want %q", got.Folder, custom)
	}
	if got := run(Handler{RepName: "Example"}, Config{}); got != (DataFolderResult{Name: "Example"}) {
		t.Errorf("フォルダも説明も無いプラグイン: %+v", got)
	}
	// 作れないときは失敗にする（ファイルが邪魔をしている）
	blocked := filepath.Join(root, "file")
	if err := os.WriteFile(blocked, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv(UserDataEnv, blocked)
	var out bytes.Buffer
	if runPrepareDataFolder(h, Config{}, "", &out) || strings.TrimSpace(out.String()) != "" {
		t.Errorf("作れないのに成功した: %s", out.String())
	}
}

// 同梱プラグインは全部、利用者のデータのフォルダの下に自分のフォルダを持つ（ADR-0327）。
// 登録を忘れると、エラーも出ないまま、フォルダが作られず、インストーラーにもデータの入れ方が出ない。
func TestBundledPluginsHaveDataFolder(t *testing.T) {
	want := map[string]string{
		"gkill_plugin_antigravity":             "Antigravity",
		"gkill_plugin_archived_git_commit_log": "ArchivedGit",
		"gkill_plugin_chatgpt":                 "ChatGPT",
		"gkill_plugin_claudeai":                "ClaudeAI",
		"gkill_plugin_claudecode":              "ClaudeCode",
		"gkill_plugin_codex":                   "Codex",
		"gkill_plugin_fitbit":                  "GoogleTakeout",
		"gkill_plugin_gemini":                  "GoogleTakeout",
		"gkill_plugin_google_locationhistory":  "GoogleTakeout",
		"gkill_plugin_healthconnect":           "HealthConnect",
		"gkill_plugin_twitter":                 "Twitter",
		"gkill_plugin_vrchat":                  "VRChat",
	}
	dirs, err := filepath.Glob(filepath.Join("..", "..", "..", "..", "plugins", "gkill_plugin_*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("src/plugins が読めない（レイアウトが変わったならこのテストを直す）: %v", err)
	}
	folder := regexp.MustCompile(`(?m)^const dataFolder = "([^"]+)"`)
	useDefault := regexp.MustCompile(`configKeySourceDirs:\s+defaultSourceDirs\(\),`)
	for _, dir := range dirs {
		name := filepath.Base(dir)
		var source strings.Builder
		files, _ := filepath.Glob(filepath.Join(dir, "*.go"))
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			content, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			source.Write(content)
		}
		match := folder.FindStringSubmatch(source.String())
		if want[name] == "" || match == nil || match[1] != want[name] {
			t.Errorf("%s: dataFolder = %v, want %q（新しいプラグインはこの表にも足す）", name, match, want[name])
		}
		for _, needed := range []string{"DataFolder: ", "DataGuide: "} {
			if !strings.Contains(strings.Join(strings.Fields(source.String()), " "), needed+"data") {
				t.Errorf("%s: sdk.Handler に %s が無い", name, needed)
			}
		}
		if !useDefault.MatchString(source.String()) {
			t.Errorf("%s: デフォルトの設定が defaultSourceDirs() を使っていない", name)
		}
		// 展開した値を欄に入れると、保存しただけで指定が絶対パスに変わる（ADR-0331）
		for _, needed := range []string{"sdk.ConfiguredSourceDirs(", `strings.Join(config.ConfiguredSourceDirs, "\n")`} {
			if !strings.Contains(source.String(), needed) {
				t.Errorf("%s: 設定画面の取り込み元の欄に、書かれたままの指定を出していない（%s が無い）", name, needed)
			}
		}
	}
}
