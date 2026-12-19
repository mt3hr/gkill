package main

import (
	"path/filepath"
	"slices"
	"testing"
)

// TestGkillHomeDirFromArgs は、ログの保存先をサーバと同じホームにすることを固定する（テスト用の --gkill_home_dir でも本番のログへ書かない）。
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
	logDir := filepath.Join("h", "gkill", "logs")
	current, previous := consoleLogPaths(filepath.Join("h", "gkill"), "")
	if current != filepath.Join(logDir, "gkill_server_console.log") || previous != filepath.Join(logDir, "gkill_server_console.prev.log") {
		t.Errorf("current=%q previous=%q", current, previous)
	}
	// 毎日の仕事は別のファイルに書く（同じだと、動いているサーバのログを消してしまう）
	current, previous = consoleLogPaths(filepath.Join("h", "gkill"), "semantic_cache")
	if current != filepath.Join(logDir, "gkill_semantic_cache_console.log") || previous != filepath.Join(logDir, "gkill_semantic_cache_console.prev.log") {
		t.Errorf("current=%q previous=%q", current, previous)
	}
}

func TestSplitBackgroundJob(t *testing.T) {
	for _, tt := range []struct {
		args    []string
		jobName string
		want    []string
		ok      bool
	}{
		{nil, "", nil, true},
		{[]string{"--address", "127.0.0.1:19997"}, "", []string{"--address", "127.0.0.1:19997"}, true},
		{[]string{"--background_job", "semantic_cache", "generate_semantic_cache", "all"}, "semantic_cache", []string{"generate_semantic_cache", "all"}, true},
		{[]string{"--background_job"}, "", nil, false},
		{[]string{"--background_job", ""}, "", nil, false},
		{[]string{"--background_job", "../evil", "x"}, "", nil, false},
	} {
		jobName, got, ok := splitBackgroundJob(tt.args)
		if jobName != tt.jobName || !slices.Equal(got, tt.want) || ok != tt.ok {
			t.Errorf("splitBackgroundJob(%v) = %q %v %v", tt.args, jobName, got, ok)
		}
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
