package main

import "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"

// dataFolder は取り込み元のデフォルトのフォルダの名前（$GKILL_USER_DATA の下。無ければ SDK が作る。ADR-0327）。
const dataFolder = "ClaudeAI"

// defaultSourceDirs は source_dirs のデフォルト。config.json に書くので、~ と環境変数は展開しない。
// 空の指定（source_dirs が無い・[]）のときは、このほかにプラグインのフォルダも見る（parseSourcePatterns）。
func defaultSourceDirs() []string {
	return sdk.UserDataSourceDirs(dataFolder)
}

// dataGuide はデータの入れ方の説明（インストーラーが最後の画面に出す）。
func dataGuide(lang string) string { return tr(lang, "DATA_GUIDE") }
