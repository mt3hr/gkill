package gkill_options

import (
	"os"
	"path/filepath"
	"testing"
)

func TestToHomeVariablePath(t *testing.T) {
	home := filepath.Join(t.TempDir(), "gkill")
	t.Setenv("GKILL_TEST_PARENT", filepath.Dir(home))
	t.Setenv("GKILL_TEST_USER", "testuser")
	t.Setenv("GKILL_HOME", home)

	for name, c := range map[string]struct {
		path string
		want string // 空なら変換しない
	}{
		"ホームの中の絶対パス":       {filepath.Join(home, "datas", "testuser", "Kmemo.db"), "$GKILL_HOME/datas/testuser/Kmemo.db"},
		"区切りが / の絶対パス":     {filepath.ToSlash(home) + "/datas/testuser/Mi.db", "$GKILL_HOME/datas/testuser/Mi.db"},
		"ワイルドカード入り":        {filepath.Join(home, "datas") + "/*_Kmemo.db", "$GKILL_HOME/datas/*_Kmemo.db"},
		"ほかの変数でホームを指すパス":   {"$GKILL_TEST_PARENT/gkill/datas/a.db", "$GKILL_HOME/datas/a.db"},
		"変換済み":             {"$GKILL_HOME/datas/a.db", ""},
		"ホームの外":            {filepath.Join(filepath.Dir(home), "other", "a.db"), ""},
		"名前の先頭が同じだけの別フォルダ": {home + "_test/datas/a.db", ""},
		"ホームより下にほかの変数がある":  {filepath.ToSlash(home) + "/datas/$GKILL_TEST_USER/a.db", ""},
		"ホームそのもの":          {home, ""},
		"空":                {"", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got, ok := ToHomeVariablePath(home, c.path)
			if got != c.want || ok != (c.want != "") {
				t.Errorf("ToHomeVariablePath(%q) = %q, %v, want %q", c.path, got, ok, c.want)
			}
		})
	}
}

func TestIsUnderHome(t *testing.T) {
	home := filepath.Join(t.TempDir(), "gkill")
	t.Setenv("GKILL_HOME", home)
	for path, want := range map[string]bool{
		"$GKILL_HOME/datas/a.db":                       true,
		filepath.Join(home, "datas"):                   true,
		home + "_test/a.db":                            false,
		filepath.Join(filepath.Dir(home), "x", "a.db"): false,
	} {
		if got := IsUnderHome(home, path); got != want {
			t.Errorf("IsUnderHome(%q) = %v, want %v", path, got, want)
		}
	}
}

// ホームを相対パスで渡したとき（サンプルデータの起動バッチは --gkill_home_dir . で起動する）も、中と外を取り違えない。
func TestIsUnderHomeWithRelativeHome(t *testing.T) {
	root := t.TempDir()
	home := filepath.Join(root, "gkill")
	if err := os.Mkdir(home, 0o755); err != nil {
		t.Fatalf("Mkdir failed: %v", err)
	}

	for name, c := range map[string]struct {
		workDir string
		homeDir string
	}{
		"今のフォルダがホーム":  {home, "."},
		"ホームの1つ上から起動": {root, "gkill"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Chdir(c.workDir)
			t.Setenv("GKILL_HOME", c.homeDir) // InitGkillOptions は相対パスのまま入れる
			for path, want := range map[string]bool{
				"$GKILL_HOME":                        true,
				"$GKILL_HOME/datas/a.db":             true,
				filepath.Join(home, "datas", "a.db"): true,
				"$GKILL_HOME/../other/a.db":          false,
				home + "_test/a.db":                  false,
				filepath.Join(root, "other", "a.db"): false,
			} {
				if got := IsUnderHome(c.homeDir, path); got != want {
					t.Errorf("IsUnderHome(%q, %q) = %v, want %v", c.homeDir, path, got, want)
				}
			}
		})
	}
}
