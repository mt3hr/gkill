package main

import (
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// defaultSourcePattern は設定が空のときに使う既定の取り込み元。
//
// 書き出しの置き場は「<Kyou>/HealthConnect_<端末>_<日付>/ヘルスコネクト.zip」の慣習に合わせる
// （fitbit の ~/Kyou/GoogleTakeout_* と同じ形）。
const defaultSourcePattern = "~/Kyou/HealthConnect_*"

// pluginConfig は設定を解釈した結果。
type pluginConfig struct {
	Patterns []string
	Source   sdk.ExpandedSource
}

// defaultConfig は config.json が無いときに書き出す既定設定。
func defaultConfig() sdk.Config {
	return sdk.Config{
		configKeyComment: "source_dirs にヘルスコネクトの書き出し（ZIP）を置いたフォルダを書きます。" +
			"ZIP は展開せずそのまま置いてください（ZIP の中の health_connect_export.db を読みます。ZIP の名前は問いません）。" +
			"フォルダを指定すると、その下の *.zip を再帰的に探します。ZIP を直接指定しても構いません。" +
			"* ** ? [] のワイルドカード、先頭の ~ と環境変数($HOME など)が使えます。" +
			"書き出しは毎回データ全体を含むので、週ごとの書き出しを別のフォルダに並べて置けます。" +
			"日付が重なったときは新しい書き出しの値だけを使います(合算しません)。" +
			"編集は次の検索から反映されます(gkill の再起動は不要)。" +
			"_ で始まるキーは説明用なので消して構いません。",
		configKeyExampleSourceDirs: []string{
			"~/Kyou/HealthConnect_*",
			"~/Downloads/ヘルスコネクト.zip",
			"D:/backup/HealthConnect_*",
		},
		configKeySourceDirs: []string{defaultSourcePattern},
	}
}

// configOf は設定を読み直して解釈する。
//
// SDKは config.json をプロセス起動時に一度しか読まないが、この設定は
// プラグインフォルダの config.json を編集して変えるものなので、
// 毎回読み直して gkill の再起動なしに反映されるようにする。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	latest := cfg
	if reloaded, err := sdk.LoadConfig(pluginDir); err == nil && len(reloaded) != 0 {
		latest = reloaded
	}
	if latest == nil {
		latest = sdk.Config{}
	}
	patterns := sdk.ParseSourcePatterns(latest[configKeySourceDirs], defaultSourcePattern)
	return pluginConfig{
		Patterns: patterns,
		Source:   sdk.ExpandSourcePatterns(patterns),
	}
}

// splitSourceDirsForm は設定画面のテキストエリアを配列にする。
// ここでは ~ や環境変数を展開しない（読み出し時に展開する）。
func splitSourceDirsForm(value string) []string {
	values := []string{}
	for line := range strings.SplitSeq(value, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" {
			values = append(values, line)
		}
	}
	return values
}
