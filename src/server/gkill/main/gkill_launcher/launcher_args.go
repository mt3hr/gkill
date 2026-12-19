// Package main は gkill_launcher（Windows のログオン時タスクが起動する、ウィンドウを表示しない起動用 exe）。
//
// 同じフォルダの gkill_server.exe を、受け取った引数のままウィンドウを表示せずに起動し、終わるまで待つ。
// 標準出力と標準エラーは $GKILL_HOME/logs/gkill_server_console.log へ書く（移行が済んでいないときの起動拒否の理由などが残る）。
// サーバはジョブオブジェクトに入れるので、タスクの停止（schtasks /End）でランチャが止まると、サーバとプラグインもまとめて止まる。
//
// 先頭に --background_job <名前> を付けると、サーバではなく、1回実行して終わる処理（毎日のタスク）として動かす。
// 違うのは、ログを別のファイル（logs/gkill_<名前>_console.log）に書くことと、失敗してもウィンドウを出さないことだけ。
// documents/adr/1004-windows-installer-is-inno-setup-over-subcommands.md
// documents/adr/1007-daily-task-prepares-semantic-cache.md
package main

import (
	"path/filepath"
	"strings"
)

// serverLogName は、--background_job を付けないとき（サーバの起動）のログの名前。
const serverLogName = "server"

// backgroundJobFlag は、毎日のタスクなどの「1回実行して終わる処理」として動かすフラグ。
const backgroundJobFlag = "--background_job"

// splitBackgroundJob は、先頭の --background_job <名前> を取り除き、名前と gkill_server へ渡す引数を返す。付いていなければ名前は空。
// 名前はログのファイル名になるので、英小文字と _ だけを受け取る（違えば、付いていないものとして扱わずに ok を false にする）。
func splitBackgroundJob(args []string) (jobName string, serverArgs []string, ok bool) {
	if len(args) == 0 || args[0] != backgroundJobFlag {
		return "", args, true
	}
	if len(args) < 2 || args[1] == "" || strings.Trim(args[1], "abcdefghijklmnopqrstuvwxyz_") != "" {
		return "", nil, false
	}
	return args[1], args[2:], true
}

// gkillHomeDirFromArgs は gkill_server へ渡す引数から --gkill_home_dir を読む。無ければデフォルト（<ホーム>/gkill）。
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

// consoleLogPaths は、gkill_server の標準出力・標準エラーを書くログの場所（今回と前回）を返す。
// 仕事ごとに分けるのは、毎日の仕事が、動いているサーバのログを前回の分へ回して消さないため。
func consoleLogPaths(gkillHomeDir string, jobName string) (current string, previous string) {
	if jobName == "" {
		jobName = serverLogName
	}
	base := filepath.Join(gkillHomeDir, "logs", "gkill_"+jobName+"_console")
	return base + ".log", base + ".prev.log"
}

// lastLines は s の末尾 n 行を返す（起動に失敗したときに見せる分）。
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(strings.ReplaceAll(s, "\r\n", "\n"), "\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
