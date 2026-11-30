package main

import (
	"path/filepath"
	"testing"
)

// TestGkillHomeDirFromArgs は、ログの置き場をサーバと同じホームにすることを固定する（試験用の --gkill_home_dir でも本番のログへ書かない）。
func TestGkillHomeDirFromArgs(t *testing.T) {
	home := filepath.Join("testhome")
	cases := []struct {
		args []string
		want string
	}{
		{nil, filepath.Join(home, "gkill")},
		{[]string{"--address", "127.0.0.1:19997"}, filepath.Join(home, "gkill")},
		{[]string{"--gkill_home_dir", filepath.Join("x", "y")}, filepath.Join("x", "y")},
		{[]string{"--gkill_home_dir=" + filepath.Join("x", "z")}, filepath.Join("x", "z")},
		{[]string{"--gkill_home_dir"}, filepath.Join(home, "gkill")},
	}
	for _, c := range cases {
		if got := gkillHomeDirFromArgs(c.args, home); got != c.want {
			t.Errorf("gkillHomeDirFromArgs(%v) = %q, want %q", c.args, got, c.want)
		}
	}
}

func TestUserHomeDirOrder(t *testing.T) {
	env := func(values map[string]string) func(string) string {
		return func(key string) string { return values[key] }
	}
	if got := userHomeDir(env(map[string]string{"HOME": "h", "HOMEDRIVE": "C:", "HOMEPATH": `\p`, "USERPROFILE": "u"})); got != "h" {
		t.Errorf("HOME が先: %q", got)
	}
	if got := userHomeDir(env(map[string]string{"HOMEDRIVE": "C:", "HOMEPATH": `\p`, "USERPROFILE": "u"})); got != `C:\p` {
		t.Errorf("次は HOMEDRIVE+HOMEPATH（gkill_server と同じ）: %q", got)
	}
	if got := userHomeDir(env(map[string]string{"USERPROFILE": "u"})); got != "u" {
		t.Errorf("最後は USERPROFILE: %q", got)
	}
}

func TestConsoleLogPaths(t *testing.T) {
	current, previous := consoleLogPaths(filepath.Join("h", "gkill"))
	if current != filepath.Join("h", "gkill", "logs", "gkill_server_console.log") || previous != filepath.Join("h", "gkill", "logs", "gkill_server_console.prev.log") {
		t.Errorf("current=%q previous=%q", current, previous)
	}
}

func TestLastLines(t *testing.T) {
	if got := lastLines("a\r\nb\r\nc\r\n", 2); got != "b\nc" {
		t.Errorf("lastLines = %q", got)
	}
	if got := lastLines("a\nb", 5); got != "a\nb" {
		t.Errorf("lastLines = %q", got)
	}
}
