// Package main は gkill_launcher（Windows のログオン時タスクが起動する、窓を持たない起動用 exe）。
//
// 同じフォルダの gkill_server.exe を、受け取った引数のまま窓なしで起動し、終わるまで待つ。
// 標準出力と標準エラーは $GKILL_HOME/logs/gkill_server_console.log へ書く（移行が済んでいないときの起動拒否の理由などが残る）。
// サーバはジョブオブジェクトに入れるので、タスクの停止（schtasks /End）でランチャが止まると、サーバとプラグインもまとめて止まる。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
package main

import (
	"path/filepath"
	"strings"
)

// consoleLogFileName はサーバの標準出力・標準エラーを書くファイル。前回の分は consolePrevLogFileName へ回す。
const (
	consoleLogFileName     = "gkill_server_console.log"
	consolePrevLogFileName = "gkill_server_console.prev.log"
)

// gkillHomeDirFromArgs は gkill_server へ渡す引数から --gkill_home_dir を読む。無ければ既定（<ホーム>/gkill）。
// userHome は gkill_server と同じ求め方（HOME、無ければ HOMEDRIVE+HOMEPATH）で呼び出し側が渡す。
func gkillHomeDirFromArgs(args []string, userHome string) string {
	for i, arg := range args {
		if arg == "--gkill_home_dir" || arg == "-gkill_home_dir" {
			if i+1 < len(args) {
				return filepath.Clean(args[i+1])
			}
			break
		}
		if value, ok := strings.CutPrefix(arg, "--gkill_home_dir="); ok {
			return filepath.Clean(value)
		}
	}
	return filepath.Join(userHome, "gkill")
}

// userHomeDir は gkill_server の InitGkillOptions と同じ順で利用者のホームを決める。
func userHomeDir(getenv func(string) string) string {
	if home := getenv("HOME"); home != "" {
		return home
	}
	if drive, path := getenv("HOMEDRIVE"), getenv("HOMEPATH"); drive != "" || path != "" {
		return drive + path
	}
	return getenv("USERPROFILE")
}

// consoleLogPaths はログの場所（今回と前回）を返す。
func consoleLogPaths(gkillHomeDir string) (current string, previous string) {
	logDir := filepath.Join(gkillHomeDir, "logs")
	return filepath.Join(logDir, consoleLogFileName), filepath.Join(logDir, consolePrevLogFileName)
}

// lastLines は s の末尾 n 行を返す（起動に失敗したときに見せる分）。
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
