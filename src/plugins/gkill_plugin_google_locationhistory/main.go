package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"slices"
	"strconv"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

//go:embed manifest.json
var manifestJSON []byte

// pluginConfig は設定を解釈した結果。
//
// 取り込み元を展開した結果（sdk.ExpandedSource）は持たない。configOf は地図を出すたびに呼ばれるので、
// 展開するとハンドラがフォルダを見に行くのを待つ。使うのは設定画面だけ（html.go）。
type pluginConfig struct {
	Patterns          []string
	AccuracyMaxMeters int
	Sources           []string
	IncludeFitbitGPS  bool
	VisitPoints       bool
	MaxPoints         int
	// Language は設定画面とスキャンの警告の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
	// 位置情報の点には言葉が無いので、キャッシュ（点）は言語に依らない。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
}

func main() {
	// sdk.Run の flag.Parse は未定義のフラグを受け取るとエラー終了するため先に処理する
	if slices.Contains(os.Args[1:], "--gkill-print-manifest") {
		if _, err := os.Stdout.Write(manifestJSON); err != nil {
			sdk.LogError("error at write manifest.json to stdout: %v", err)
			os.Exit(1)
		}
		return
	}
	if slices.Contains(os.Args[1:], "--gkill-print-config") {
		if err := printDefaultConfig(); err != nil {
			sdk.LogError("error at write default config.json to stdout: %v", err)
			os.Exit(1)
		}
		return
	}

	pluginDir := extractPluginDir(os.Args)

	sdk.Run(newHandler(pluginDir))
}

// newHandler はハンドラ一式を組む。main と、単独モード（BuildCache）や PostConfig を直接呼ぶテストが共有する。
func newHandler(pluginDir string) sdk.Handler {
	return sdk.Handler{
		RepName:          repName,
		DataFolder:       dataFolder,
		DataGuide:        dataGuide,
		NewDefaultConfig: defaultConfig,

		// 単独モード（gkill_server generate_plugin_cache）。バックグラウンドのスキャン（kickRefresh）は
		// 起動せず、同期で1周する。
		BuildCache: func(_ context.Context, cfg sdk.Config) error {
			return globalCache.refresh(pluginDir, configOf(pluginDir, cfg))
		},

		// 位置情報だけを提供するプラグインなので Kyou は出さない。
		//
		// FindKyous を nil にすると find_kyous が「未実装」エラーになり、
		// gkill側が検索のたびに警告を足す。空を返す実装を必ず置く。
		FindKyous: func(context.Context, sdk.Query, sdk.Config) ([]sdk.Kyou, error) {
			return []sdk.Kyou{}, nil
		},

		GetGPSLogs: func(_ context.Context, q sdk.GPSLogQuery, cfg sdk.Config) (sdk.GPSLogPage, error) {
			return globalCache.GetGPSLogs(pluginDir, configOf(pluginDir, cfg), q)
		},

		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			config := configOf(pluginDir, cfg)
			// ここでスキャンを待たない。ハンドラは数十ミリ秒で返す必要があり、
			// 数GBぶんの中央ディレクトリを読むと動作確認の期限(5秒)に間に合わない。
			globalCache.kickRefresh(pluginDir, config)
			return renderConfigHTML(pluginDir, config, globalCache.Stats(pluginDir, config)), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			if cfg == nil {
				cfg = sdk.Config{}
			}
			if value, ok := form[configKeySourceDirs]; ok {
				cfg[configKeySourceDirs] = splitLinesForm(value)
			}
			if value, ok := form[configKeyAccuracyMaxMeters]; ok {
				if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil {
					cfg[configKeyAccuracyMaxMeters] = parsed
				}
			}
			if value, ok := form[configKeySources]; ok {
				sources := []string{}
				for part := range strings.SplitSeq(value, ",") {
					part = strings.ToUpper(strings.TrimSpace(part))
					if part != "" {
						sources = append(sources, part)
					}
				}
				cfg[configKeySources] = sources
			}
			if value, ok := form[configKeyIncludeFitbitGPS]; ok {
				cfg[configKeyIncludeFitbitGPS] = value == "1"
			}
			if value, ok := form[configKeyVisitPoints]; ok {
				cfg[configKeyVisitPoints] = value == "1"
			}
			if value, ok := form[configKeyMaxPoints]; ok {
				if parsed, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && parsed > 0 {
					cfg[configKeyMaxPoints] = parsed
				}
			}
			// 言語の欄。点には言葉が無いのでキャッシュの作り直しは要らない
			// （スキャンの警告の文だけは言語つきで保存し、次のスキャンで新しい言語に書き直される）。
			// ここでスキャンを起動しないのは、保存前の config.json（古い指定）で走ってしまい、
			// 直後の設定画面の kickRefresh が二重起動の防止で無視されるため。
			if lang, ok := sdk.LanguageFromForm(form); ok {
				cfg = sdk.ApplyLanguage(cfg, lang)
			}
			return cfg, nil
		},
	}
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
		configKeySourceDirs:        defaultSourceDirs(),
		configKeyAccuracyMaxMeters: defaultAccuracyMaxMeters,
		configKeySources:           []string{},
		configKeyIncludeFitbitGPS:  true,
		configKeyVisitPoints:       false,
		configKeyMaxPoints:         defaultMaxPoints,
	}
}

// configOf は設定を読み直して解釈する。
// SDKは config.json をプロセス起動時に一度しか読まないので、毎回読み直す。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	latest := cfg
	if reloaded, err := sdk.LoadConfig(pluginDir); err == nil && len(reloaded) != 0 {
		latest = reloaded
	}
	if latest == nil {
		latest = sdk.Config{}
	}

	return pluginConfig{
		Patterns:             parseSourcePatterns(latest[configKeySourceDirs]),
		AccuracyMaxMeters:    parseIntOr(latest[configKeyAccuracyMaxMeters], defaultAccuracyMaxMeters),
		Sources:              parseStringList(latest[configKeySources]),
		IncludeFitbitGPS:     parseBoolOr(latest[configKeyIncludeFitbitGPS], true),
		VisitPoints:          parseBoolOr(latest[configKeyVisitPoints], false),
		MaxPoints:            parseIntOr(latest[configKeyMaxPoints], defaultMaxPoints),
		Language:             sdk.LanguageOf(latest),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(latest),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(latest),
	}
}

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
		for part := range strings.SplitSeq(v, ",") {
			add(part)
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

func parseIntOr(value any, fallback int) int {
	switch v := value.(type) {
	case float64:
		return int(v)
	case int:
		return v
	case string:
		if parsed, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
			return parsed
		}
	}
	return fallback
}

func parseBoolOr(value any, fallback bool) bool {
	switch v := value.(type) {
	case bool:
		return v
	case string:
		return v == "1" || strings.EqualFold(v, "true")
	}
	return fallback
}

// splitLinesForm は設定画面のテキストエリアを配列にする。
func splitLinesForm(value string) []string {
	values := []string{}
	for line := range strings.SplitSeq(value, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line != "" {
			values = append(values, line)
		}
	}
	return values
}

// extractPluginDir は起動引数から --gkill-plugin-dir を取り出す。
func extractPluginDir(args []string) string {
	for i, arg := range args {
		if arg == "--gkill-plugin-dir" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// printDefaultConfig はデフォルトの config.json を標準出力に書く。
func printDefaultConfig() error {
	encoded, err := json.MarshalIndent(defaultConfig(), "", "    ")
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(encoded, '\n'))
	return err
}
