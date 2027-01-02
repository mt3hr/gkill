package main

import (
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// pluginConfig は設定を解釈した結果。
type pluginConfig struct {
	Patterns []string
	// Language は記録の名前と設定画面の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
}

// defaultConfig は config.json が無いときに書き出すデフォルト設定。
//
// 説明（_comment）は OS の言語で書く。language は書かない（無ければ OS の言語。インストーラーが入れるときは書き足す）。
func defaultConfig() sdk.Config {
	return defaultConfigIn(sdk.TemplateLanguage())
}

// defaultConfigIn は lang で説明を書いたデフォルト設定（設定画面の見本は画面の言語で出す）。
func defaultConfigIn(lang string) sdk.Config {
	return sdk.Config{
		configKeyComment: tr(lang, "CONFIG_COMMENT"),
		configKeyExampleSourceDirs: []string{
			"$GKILL_USER_DATA/HealthConnect_*",
			// 書き出しの ZIP の名前は端末の言語で変わる
			"~/Downloads/" + tr(lang, "HC_ZIP_NAME"),
			"D:/backup/HealthConnect_*",
		},
		configKeySourceDirs: defaultSourceDirs(),
	}
}

// currentConfig は config.json を読み直した設定。読めなければ cfg（SDK が起動時に読んだもの）。
//
// SDKは config.json をプロセス起動時に一度しか読まないが、この設定は
// プラグインフォルダの config.json を編集して変えるものなので、
// 毎回読み直して gkill の再起動なしに反映されるようにする。
func currentConfig(pluginDir string, cfg sdk.Config) sdk.Config {
	latest := cfg
	if reloaded, err := sdk.LoadConfig(pluginDir); err == nil && len(reloaded) != 0 {
		latest = reloaded
	}
	if latest == nil {
		latest = sdk.Config{}
	}
	return latest
}

// configOf は設定を読み直して解釈する。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	latest := currentConfig(pluginDir, cfg)
	return pluginConfig{
		Patterns:             sdk.ParseSourcePatterns(latest[configKeySourceDirs], defaultSourceDirs()...),
		Language:             sdk.LanguageOf(latest),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(latest),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(latest),
	}
}

// languageOf は記録の名前を出す言語だけを読む（検索のたびに呼ぶ）。
func languageOf(pluginDir string, cfg sdk.Config) string {
	return sdk.LanguageOf(currentConfig(pluginDir, cfg))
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
