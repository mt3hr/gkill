package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

const repName = "Twitter"

// config.json のキー。
const (
	configKeySourceDirs            = "source_dirs"
	configKeyIncludeLikes          = "include_likes"
	configKeyIncludeGrok           = "include_grok"
	configKeyIncludeDirectMessages = "include_direct_messages"
	// JSONにはコメントが書けないので、読み飛ばされるキーで書式を書き残す。
	configKeyComment           = "_comment"
	configKeyExampleSourceDirs = "_example_source_dirs"
)

// includeDefaults は取り込む種類のデフォルト。投稿はいつも取り込む。
//
// 「いいね」だけオフなのは、いいねした日時が書き出されず、相手の投稿の日時に置くしかないため。
// オンにすると、自分が何もしていない日にも記録が並ぶ（ADR-0326）。
var includeDefaults = map[string]bool{
	configKeyIncludeLikes:          false,
	configKeyIncludeGrok:           true,
	configKeyIncludeDirectMessages: true,
}

// defaultConfig は config.json が無いときに書き出すデフォルト設定。
// 説明（_comment）は OS の言語で書く。language は書かない（無ければ OS の言語。インストーラーが入れるときは書き足す）。
func defaultConfig() sdk.Config { return defaultConfigIn(sdk.TemplateLanguage()) }

// defaultConfigIn は lang で説明を書いたデフォルト設定（設定画面の見本は画面の言語で出す）。
func defaultConfigIn(lang string) sdk.Config {
	cfg := sdk.Config{
		configKeyComment:           tr(lang, "CONFIG_COMMENT"),
		configKeyExampleSourceDirs: []string{"$GKILL_USER_DATA/Twitter_*", "~/Downloads/twitter-*.zip"},
		configKeySourceDirs:        defaultSourceDirs(),
	}
	for key, value := range includeDefaults {
		cfg[key] = value
	}
	return cfg
}

func printDefaultConfig() error {
	data, err := json.MarshalIndent(defaultConfig(), "", "  ")
	if err != nil {
		return err
	}
	_, err = os.Stdout.Write(append(data, '\n'))
	return err
}

// manifest.json をバイナリに埋め込み、--gkill-print-manifest で出力できるようにする（配置スクリプト用）。
//
//go:embed manifest.json
var manifestJSON []byte

func extractPluginDir(args []string) string {
	for i, a := range args {
		if a == "--gkill-plugin-dir" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
}

// pluginConfig は config.json を解釈した結果。
type pluginConfig struct {
	Patterns []string
	// Include は include_* の値。キーが無ければ includeDefaults。
	Include map[string]bool
	// Language は表示の言語。記録には訳した値を埋め込まないので、言語を変えてもキャッシュは作り直さない。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
}

// includes は kind の記録を取り込むかを返す。
func (c pluginConfig) includes(kind string) bool {
	key := map[string]string{
		kindLike: configKeyIncludeLikes, kindGrok: configKeyIncludeGrok, kindDM: configKeyIncludeDirectMessages,
	}[kind]
	if key == "" {
		return true
	}
	if value, ok := c.Include[key]; ok {
		return value
	}
	return includeDefaults[key]
}

// configOf は設定を読み直して解釈する。SDK は config.json を起動時に一度しか読まないが、
// 手動で書き換えるものなので、毎回読み直して次の検索から反映する。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	if latest, err := sdk.LoadConfig(pluginDir); err == nil {
		cfg = latest
	}
	config := pluginConfig{
		Language:             sdk.LanguageOf(cfg),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(cfg),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(cfg),
		Patterns:             parseSourcePatterns(cfg[configKeySourceDirs], pluginDir),
		Include:              map[string]bool{},
	}
	for key := range includeDefaults {
		switch value := cfg[key].(type) {
		case bool:
			config.Include[key] = value
		case string:
			config.Include[key] = value == "1" || strings.EqualFold(value, "true")
		}
	}
	return config
}

// latestConfig はハンドラが受け取った最新の設定。ビルダから読む。
var latestConfig atomic.Pointer[sdk.Config]

func rememberConfig(cfg sdk.Config) {
	if cfg != nil {
		latestConfig.Store(&cfg)
	}
}

// configProviderOf はビルダに渡す「今の設定を返す関数」を作る。
func configProviderOf(pluginDir string) func() pluginConfig {
	return func() pluginConfig {
		var base sdk.Config
		if stored := latestConfig.Load(); stored != nil {
			base = *stored
		}
		return configOf(pluginDir, base)
	}
}

func main() {
	// 出力だけして終わるフラグは sdk.Run より前に処理する（sdk.Run の flag.Parse は未定義のフラグでエラー終了する）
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
	provider := configProviderOf(pluginDir)

	sdk.Run(sdk.Handler{
		RepName:          repName,
		DataFolder:       dataFolder,
		DataGuide:        dataGuide,
		NewDefaultConfig: defaultConfig,

		// 単独モード（gkill_server generate_plugin_cache）。常駐ビルダは起動せず、同期で1周する。
		BuildCache: func(_ context.Context, cfg sdk.Config) error {
			return buildOnce(pluginDir, configOf(pluginDir, cfg))
		},

		// ハンドラは全部「ビルダを起動して、今キャッシュにあるぶんを即返す」。初回が空なのは仕様。
		FindKyous: func(_ context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			mq := messageQueryOf(q)
			records, err := globalCache.GetRecords(pluginDir, mq)
			if err != nil {
				sdk.LogError("%s: find kyous: %v", repName, err)
				return []sdk.Kyou{}, nil
			}
			kyous, trimmed := kyousOfRecords(configOf(pluginDir, cfg).Language, records, q)
			rememberTrimmed(mq, trimmed)
			return kyous, nil
		},

		GetContent: func(_ context.Context, kyouID string, cfg sdk.Config) (sdk.Content, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			lang := languageOrOS(configOf(pluginDir, cfg).Language)
			r, err := globalCache.GetRecord(pluginDir, kyouID)
			if err != nil {
				return sdk.Content{HTML: chatview.RenderNotFound(lang)}, nil
			}
			return renderRecord(lang, r), nil
		},

		OpenAttachment: func(_ context.Context, kyouID string, key string, cfg sdk.Config) (sdk.AttachmentBody, error) {
			rememberConfig(cfg)

			r, err := globalCache.GetRecord(pluginDir, kyouID)
			if err != nil {
				return sdk.AttachmentBody{}, fmt.Errorf("error at get record: %w", err)
			}
			return openAttachment(r, key)
		},

		// ここでファイルをスキャンしてはいけない。IsAlive(5秒)と同じスロットに並ぶ。
		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			config := configOf(pluginDir, cfg)
			return renderConfigHTML(pluginDir, config, globalCache.GetStats(pluginDir), sdk.ExpandSourcePatterns(config.Patterns)), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			cfg = applyForm(cfg, form)
			rememberConfig(cfg)
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	})
}

// rememberTrimmed は、応答の上限で省いた「いいね」の数を設定画面のために覚える。
// 絞り込んだ検索では数が変わるので、条件の無い検索（gkill が索引を作るときの問い合わせ）だけを見る。
func rememberTrimmed(mq messageQuery, trimmed int) {
	if mq.start != nil || mq.end != nil || mq.ids != nil || !mq.skipText {
		return
	}
	if previous := globalCache.trimmedLikes.Swap(int64(trimmed)); trimmed > 0 && previous != int64(trimmed) {
		sdk.LogWarn("%s: response is too large, %d old likes are omitted", appName, trimmed)
	}
}

// applyForm は設定画面から届いた値を config.json の値にする。
func applyForm(cfg sdk.Config, form map[string]string) sdk.Config {
	if cfg == nil {
		cfg = sdk.Config{}
	}
	if v, ok := form[configKeySourceDirs]; ok {
		cfg[configKeySourceDirs] = splitSourceDirsForm(v)
	}
	for key := range includeDefaults {
		if v, ok := form[key]; ok {
			cfg[key] = v == "1"
		}
	}
	if lang, ok := sdk.LanguageFromForm(form); ok {
		cfg = sdk.ApplyLanguage(cfg, lang)
	}
	return cfg
}

// splitSourceDirsForm は設定画面のテキストエリア(1行1指定)を config.json 用の配列にする。
// 空行は取り除く。展開はしない（書いたとおりを保存し、読み出し時に展開する）。
func splitSourceDirsForm(v string) []string {
	dirs := make([]string, 0)
	for line := range strings.Lines(v) {
		if line = strings.TrimSpace(line); line != "" {
			dirs = append(dirs, line)
		}
	}
	return dirs
}
