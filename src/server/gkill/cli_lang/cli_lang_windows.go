//go:build windows

package cli_lang

import "golang.org/x/sys/windows"

// uiLanguages は、利用者の表示言語（Windows の設定の「Windows の表示言語」）を好む順に返す。例: ["ja-JP"]
// コンソールのコードページや地域の設定（日付の書式）は見ない。英語の Windows で地域だけ日本にしている人もいるため。
func uiLanguages() []string {
	languages, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil {
		return nil
	}
	return languages
}
