package main

import "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"

// dataFolder は取り込み元のデフォルトのフォルダの名前（$GKILL_USER_DATA の下。無ければ SDK が作る。ADR-0327）。
const dataFolder = "Antigravity"

// defaultSourceDirs は source_dirs のデフォルト。config.json に書くので、~ と環境変数は展開しない。
// アプリがログを書き出す場所と、ほかの PC からコピーしたログを置く場所。
func defaultSourceDirs() []string {
	return append([]string{"~/.gemini/antigravity/brain", "~/.gemini/antigravity/conversation_summaries.db"}, sdk.UserDataSourceDirs(dataFolder)...)
}

// dataGuide はデータの入れ方の説明（インストーラーが最後の画面に出す）。
func dataGuide(lang string) string { return tr(lang, "DATA_GUIDE") }
