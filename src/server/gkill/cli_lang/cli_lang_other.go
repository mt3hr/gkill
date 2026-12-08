//go:build !windows

package cli_lang

import "os"

// uiLanguages は、メッセージの言語を POSIX の優先順（LC_ALL → LC_MESSAGES → LANG）で最初に設定されているものから返す。例: ["ja_JP.UTF-8"]
func uiLanguages() []string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if value := os.Getenv(name); value != "" {
			return []string{value}
		}
	}
	return nil
}
