package main

import (
	"strconv"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// pluginConfig は設定を解釈した結果。
//
// 取り込み元を展開した結果（sdk.ExpandedSource）は持たない。configOf は検索のたびに呼ばれるので、
// 展開するとハンドラがフォルダを見に行くのを待つ。使うのは設定画面だけ（html.go）。
type pluginConfig struct {
	Patterns    []string
	Timezone    string
	Metrics     []string
	ScanWorkers int

	// SecondaryDataSources は「時計の行が無い日にだけ使う」データソース名（大小無視）。
	// 空なら全データソースを合算する（2026-09-20 以前の挙動）。デフォルトは defaultSecondaryDataSources。
	SecondaryDataSources []string

	// Language は記録の値（表示名・単位）と設定画面の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
	// 訳はキャッシュに埋め込まず読み出し時に訳すので、変えても取り込み直しは要らない。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
}

// defaultSecondaryDataSources はデフォルトの補助データソース。
//
// Takeout の CSV ではある日からスマホの歩数計（Phone Health Connect）の行が時計の行と
// 同じ日に並ぶ。Fitbit アプリ自身の日計は時計の値だけを採り、スマホの行は足さない
// （実データの混在する全日で一致）。アプリ本体（Google Health App）の行も、時計と同じ日に
// あるときは端数（距離で数 m）で、アプリの日計には入っていない。
func defaultSecondaryDataSources() []string {
	return []string{"Phone Health Connect", "Google Health App"}
}

// foldRule は再集計の規則を1つの文字列にしたもの。cache_meta に保存して、
// 変わったら全日を再集計させる（取り込み直しは要らない）。
func (c pluginConfig) foldRule() string {
	normalized := make([]string, 0, len(c.SecondaryDataSources))
	for _, source := range c.SecondaryDataSources {
		normalized = append(normalized, normalizeDataSource(source))
	}
	return "secondary=" + strings.Join(normalized, "\n")
}

// enabledMetrics は取り込む指標のキー集合を返す。空なら全部。
func (c pluginConfig) enabledMetrics() map[string]struct{} {
	if len(c.Metrics) == 0 {
		return nil
	}
	enabled := map[string]struct{}{}
	for _, key := range c.Metrics {
		enabled[key] = struct{}{}
	}
	return enabled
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
			"$GKILL_USER_DATA/GoogleTakeout_*",
			"~/Downloads/takeout-20240310T000000Z-1-001.zip",
			"D:/backup/GoogleTakeout_*",
		},
		configKeySourceDirs:           defaultSourceDirs(),
		configKeyTimezone:             defaultTimezone,
		configKeyMetrics:              []string{},
		configKeySecondaryDataSources: defaultSecondaryDataSources(),
		configKeyScanWorkers:          0,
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

	timezone := defaultTimezone
	if value, ok := latest[configKeyTimezone].(string); ok && strings.TrimSpace(value) != "" {
		timezone = strings.TrimSpace(value)
	}

	// キーが無い（この設定がまだ無かったころの古い config.json）ならデフォルト、空配列なら「全部合算」。
	// nil と [] を区別するのは、既存の config.json を自動生成し直さないため。
	secondary := defaultSecondaryDataSources()
	if value, present := latest[configKeySecondaryDataSources]; present {
		secondary = parseStringList(value)
	}

	return pluginConfig{
		Patterns:             parseSourcePatterns(latest[configKeySourceDirs]),
		Timezone:             timezone,
		Metrics:              parseStringList(latest[configKeyMetrics]),
		ScanWorkers:          parseInt(latest[configKeyScanWorkers]),
		SecondaryDataSources: secondary,
		Language:             sdk.LanguageOf(latest),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(latest),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(latest),
	}
}

// languageOf は表示の言語だけを読む（config.json を読み直す）。
// 一覧の行数ぶん呼ばれる GetKyou / GetContentHTML ではこちらを使う。
func languageOf(pluginDir string, cfg sdk.Config) string {
	if reloaded, err := sdk.LoadConfig(pluginDir); err == nil && len(reloaded) != 0 {
		return sdk.LanguageOf(reloaded)
	}
	return sdk.LanguageOf(cfg)
}

// parseStringList は配列でも改行区切りの文字列でも受け取る。
func parseStringList(value any) []string {
	values := []string{}
	add := func(s string) {
		s = strings.TrimSpace(strings.TrimSuffix(s, "\r"))
		if s != "" {
			values = append(values, s)
		}
	}
	switch v := value.(type) {
	case nil:
	case string:
		for line := range strings.SplitSeq(v, "\n") {
			add(line)
		}
	case []string:
		for _, s := range v {
			add(s)
		}
	case []any:
		for _, e := range v {
			if s, ok := e.(string); ok {
				add(s)
			}
		}
	}
	return values
}

// parseInt は JSON の数値（float64）でも文字列でも受け取る。
func parseInt(value any) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		parsed, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0
		}
		return parsed
	}
	return 0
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
