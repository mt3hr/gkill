package gkill_options

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// homeVariable は、設定 DB に保存するパスでこのホーム（--gkill_home_dir）を表す変数。
// 値は起動のたびに InitGkillOptions が入れるので、ホームを別の場所へ復元しても、そのホームの中を指す。
const homeVariable = "$GKILL_HOME"

// IsUnderHome は path が homeDir の中（homeDir 自身を含む）を指しているかを返す。
// どちらも変数を展開してから比べる。Windows では大文字と小文字を区別しない。
func IsUnderHome(homeDir string, path string) bool {
	_, ok := relativeToHome(homeDir, path)
	return ok
}

// ToHomeVariablePath は、homeDir の中を直接指しているパスを "$GKILL_HOME/..." の形にする。
//
// 直す必要が無いとき（ホームの外・既に $GKILL_HOME を使っている）と、ホームより下の部分に
// ほかの変数が入っているとき（展開した値で固定してしまうため）は false を返す。
func ToHomeVariablePath(homeDir string, path string) (string, bool) {
	if strings.HasPrefix(path, homeVariable) || strings.HasPrefix(path, "${GKILL_HOME}") {
		return "", false
	}
	relative, ok := relativeToHome(homeDir, path)
	if !ok || relative == "" || !strings.HasSuffix(cleanSlash(path), relative) {
		return "", false
	}
	return homeVariable + "/" + relative, true
}

func relativeToHome(homeDir string, path string) (string, bool) {
	home := strings.TrimSuffix(cleanSlash(os.ExpandEnv(homeDir)), "/")
	target := cleanSlash(os.ExpandEnv(path))
	if len(target) < len(home) {
		return "", false
	}
	head, rest := target[:len(home)], target[len(home):]
	if head != home && !(runtime.GOOS == "windows" && strings.EqualFold(head, home)) {
		return "", false
	}
	if rest == "" {
		return "", true
	}
	if rest[0] != '/' {
		return "", false
	}
	return rest[1:], true
}

func cleanSlash(path string) string {
	return filepath.ToSlash(filepath.Clean(path))
}
