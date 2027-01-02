package main

import (
	"encoding/json"
	"os"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// pluginConfig は config.json を解釈した結果。
type pluginConfig struct {
	// Patterns は zip の実パス・フォルダ・glob。展開は sdk.OpenSources が行う。
	Patterns []string
	// MaxGitDirBytes は1リポジトリの .git の合計サイズの上限（バイト）。
	MaxGitDirBytes int64
	// Language は設定画面・本文 HTML・スキャンの警告の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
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

// defaultConfigIn は lang で説明を書いたデフォルト設定（設定画面の見本は画面の言語で出す。OS の言語で出すと英語の画面に日本語が混ざる）。
func defaultConfigIn(lang string) sdk.Config {
	return sdk.Config{
		configKeyComment: tr(lang, "CONFIG_COMMENT"),
		configKeyExampleSourceDirs: []string{
			"$GKILL_USER_DATA/ArchivedGit_*",
			"$HOME/Archives/myrepo.zip",
			"D:/backup/repositories/*.zip",
		},
		configKeySourceDirs:  defaultSourceDirs(),
		configKeyMaxGitDirMB: defaultMaxGitDirMB,
	}
}

// printDefaultConfig はデフォルトの config.json を標準出力に書く。--gkill-print-config 用。
func printDefaultConfig() error {
	data, err := json.MarshalIndent(defaultConfig(), "", "  ")
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(data, '\n'))
	return err
}

// configOf は設定を読み直して解釈する。
//
// SDKはconfig.jsonをプロセス起動時に一度だけ読むが、この設定はプラグインフォルダの
// config.jsonを手動で編集したり設定画面から保存したりして変えるものなので、
// 毎回読み直して即座に反映されるようにする。
// 読めなかったときは起動時に読んだ設定にフォールバックする。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	current := cfg
	if latest, err := sdk.LoadConfig(pluginDir); err == nil {
		current = latest
	}

	config := pluginConfig{
		MaxGitDirBytes:       defaultMaxGitDirMB << 20,
		Language:             sdk.LanguageOf(current),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(current),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(current),
	}
	config.Patterns = sdk.ParseSourcePatterns(current[configKeySourceDirs], defaultSourceDirs()...)
	if mb := parsePositiveInt(current[configKeyMaxGitDirMB]); mb > 0 {
		config.MaxGitDirBytes = int64(mb) << 20
	}
	return config
}

// parsePositiveInt は正の整数を取り出す。JSONの数値は float64 で来る。0以下・非数値は 0。
func parsePositiveInt(value any) int {
	switch typed := value.(type) {
	case float64:
		if typed > 0 {
			return int(typed)
		}
	case int:
		if typed > 0 {
			return typed
		}
	case json.Number:
		if parsed, err := typed.Int64(); err == nil && parsed > 0 {
			return int(parsed)
		}
	}
	return 0
}

// splitSourceDirsForm は設定画面のテキストエリア(1行1指定)を config.json 用の配列にする。
// 空行は取り除く。展開(~ や環境変数)はしない —— 書いたとおりを保存し、
// 読み出し時に ParseSourcePatterns が展開する。
func splitSourceDirsForm(v string) []string {
	dirs := make([]string, 0)
	for line := range strings.SplitSeq(v, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" {
			continue
		}
		dirs = append(dirs, line)
	}
	return dirs
}
