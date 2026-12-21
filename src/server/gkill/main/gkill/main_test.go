package main

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// デスクトップ版はサーバを組み立てる前に migrate を実行する（Android の APK ラッパと同じ。ADR-0224）。
// 順序が逆だと、未移行のデータで InitGkillServerAPI が起動を拒否し、exe を差し替えただけの更新で必ず止まる。
// 起動の途中で止まるときは、すべて exitWithStartupError を通して理由をウィンドウで見せる。
// gkill.exe はコンソールを持たないので、gkill_log.Fatal を直接呼ぶと「何も起きない」に見える。
func TestRunMigratesBeforeInitAndShowsStartupErrors(t *testing.T) {
	data, err := os.ReadFile("main.go")
	if err != nil {
		t.Fatalf("main.go を読めない: %v", err)
	}
	src := string(data)
	migrateAt := strings.Index(src, "common.MigrateBeforeAppStart(")
	initAt := strings.Index(src, "common.InitGkillServerAPI()")
	if migrateAt < 0 {
		t.Fatal("Run が起動前に common.MigrateBeforeAppStart を呼んでいない")
	}
	if initAt < 0 {
		t.Fatal("common.InitGkillServerAPI() の呼び出しが見つからない")
	}
	if migrateAt > initAt {
		t.Error("migrate が InitGkillServerAPI より後にある（未移行のデータで先に起動を拒否される）")
	}
	// gkill_log.Fatal を直接呼んでよいのは main()（サブコマンドの失敗）と exitWithStartupError の中だけ
	if got := strings.Count(src, "gkill_log.Fatal("); got != 2 {
		t.Errorf("gkill_log.Fatal の直接呼び出しが %d 箇所（want 2）。起動の失敗は exitWithStartupError を通すこと", got)
	}
}

func TestAppCmdNotNil(t *testing.T) {
	if AppCmd == nil {
		t.Fatal("AppCmd should not be nil")
	}
	if AppCmd.Use != "gkill" {
		t.Errorf("AppCmd.Use = %q, want %q", AppCmd.Use, "gkill")
	}
}

// TestAppCmdRegistersSubcommands はデスクトップ版に登録するサブコマンドの集合を固定する。
// idf と mcp はサーバ版（gkill_server）だけの意図的な違い。generate_plugin_cache は両方にある。
func TestAppCmdRegistersSubcommands(t *testing.T) {
	want := []string{
		"dvnf", "version",
		"generate_thumb_cache", "generate_video_cache", "optimize",
		"update_cache", "clear_cache", "remove_unused_cache", "generate_plugin_cache", "generate_semantic_cache",
		"reset_password", "add_tag", "migrate", "install_tools",
	}
	got := []string{}
	for _, c := range AppCmd.Commands() {
		got = append(got, c.Name())
	}
	for _, name := range want {
		if !slices.Contains(got, name) {
			t.Errorf("サブコマンド %q が gkill に登録されていない: %v", name, got)
		}
	}
	for _, serverOnly := range []string{"idf", "mcp"} {
		if slices.Contains(got, serverOnly) {
			t.Errorf("サーバ版だけのサブコマンド %q がデスクトップ版に登録されている", serverOnly)
		}
	}
	if len(got) != len(want) {
		t.Errorf("サブコマンドの数 = %d, want %d: %v", len(got), len(want), got)
	}
}
