package gkill_server_api

import (
	"errors"
	"os"
	"os/exec"
	"strings"
)

// errEmptyOpenCommand は、サーバ設定の「開く」コマンドが空のときのエラーです。
var errEmptyOpenCommand = errors.New("open command is empty")

// newOpenCommand は、サーバ設定の「フォルダを開く」「ファイルを開く」コマンドから、起動するプロセスを作ります。
//
// コマンドは先に空白で分け、そのあとで $filename・$dirname を入れます。
// 先に名前を入れてから分けると、空白を含むファイル名が別の引数に分かれて、違うファイルを開いたり失敗したりします。
// Windows では、名前の部分だけを引用符で囲んだコマンドラインをそのまま渡します（explorer は /select,"…" の形でしか読まない）。
func newOpenCommand(template string, vars map[string]string) (*exec.Cmd, error) {
	fields := strings.Fields(template)
	if len(fields) == 0 {
		return nil, errEmptyOpenCommand
	}
	args := expandOpenCommandArgs(fields, vars)
	cmd := exec.Command(args[0], args[1:]...)
	setOpenCommandLine(cmd, fields, vars)
	return cmd, nil
}

// expandOpenCommandArgs は、空白で分けたコマンドの各部分に変数を入れます。値の中の空白では分けません。
func expandOpenCommandArgs(fields []string, vars map[string]string) []string {
	args := make([]string, 0, len(fields))
	for _, field := range fields {
		args = append(args, os.Expand(field, func(name string) string { return vars[name] }))
	}
	return args
}

// windowsOpenCommandLine は、Windows に渡すコマンドラインを作ります。
// コマンドの書き方はサーバ設定のまま残し、入れる値だけを引用符で囲みます。
func windowsOpenCommandLine(fields []string, vars map[string]string) string {
	parts := make([]string, 0, len(fields))
	for _, field := range fields {
		parts = append(parts, os.Expand(field, func(name string) string {
			value, ok := vars[name]
			if !ok {
				return ""
			}
			return quoteWindowsCommandLineValue(value)
		}))
	}
	return strings.Join(parts, " ")
}

// quoteWindowsCommandLineValue は、値を引用符で囲みます。
// 閉じる引用符の直前の \ は、Windows の決まりで2つに重ねないと引用符を打ち消してしまう（C:\ のようなルート）。
func quoteWindowsCommandLineValue(value string) string {
	var b strings.Builder
	b.WriteByte('"')
	backslashes := 0
	for _, r := range value {
		switch r {
		case '\\':
			backslashes++
			continue
		case '"':
			b.WriteString(strings.Repeat(`\`, backslashes*2+1))
			b.WriteRune(r)
		default:
			b.WriteString(strings.Repeat(`\`, backslashes))
			b.WriteRune(r)
		}
		backslashes = 0
	}
	b.WriteString(strings.Repeat(`\`, backslashes*2))
	b.WriteByte('"')
	return b.String()
}
