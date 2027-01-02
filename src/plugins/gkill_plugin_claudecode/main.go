package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"slices"
	"strings"
	"sync/atomic"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// configKeySourceDirs は config.json に保存するデータソースフォルダのキー。
const configKeySourceDirs = "source_dirs"

// JSONにはコメントが書けないので、読み飛ばされるキーで書式を書き残す。
// parseSourcePatterns は source_dirs しか見ないため、残っていても害はない。
const (
	configKeyComment           = "_comment"
	configKeyExampleSourceDirs = "_example_source_dirs"
)

// defaultConfig は config.json が無いときに書き出すデフォルト設定。
// pluginDir に依存しない値にすること(--gkill-print-config から同じものを出すため)。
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
			"~/.claude/projects",
			"$GKILL_USER_DATA/ClaudeCode_*",
			"D:/backup/ClaudeCode_*/**/*.jsonl",
		},
		configKeySourceDirs:         defaultSourceDirs(),
		sdk.ConfigKeyArchiveSources: true,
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

// manifest.json をバイナリに埋め込み、--gkill-print-manifest で出力できるようにする。
// 配置スクリプトが manifest.json を用意できるようにするため。
// バイナリと manifest が必ず一致するので、別々に配る必要がない。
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

// latestConfig はハンドラが受け取った最新の設定。ビルダから読む。
var latestConfig atomic.Pointer[sdk.Config]

func rememberConfig(cfg sdk.Config) {
	if cfg == nil {
		return
	}
	latestConfig.Store(&cfg)
}

// configProviderOf はビルダに渡す「今の設定を返す関数」を作る。
// 設定画面や config.json の編集（データソースと言語）を反映できるよう、呼ばれるたびに読み直す。
func configProviderOf(pluginDir string) func() pluginConfig {
	return func() pluginConfig {
		var base sdk.Config
		if stored := latestConfig.Load(); stored != nil {
			base = *stored
		}
		return configOf(pluginDir, base)
	}
}

// kyousOfMessages はキャッシュの発言一覧を検索条件で絞って Kyou にする。
//
// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
// 対象は search_text（発言本文＋セッション名＋project/branch＋ツール名/要約）。LIMIT は絞った後に掛ける。
// 期間と ID は GetMessages の SQL でも先に絞ってあるが（messageQuery）、ここで同じ判定をし直す。
// SQL は読む量を減らすだけで、最終的な判定はここで行う（find_kyous_sql_test.go が以前の経路と結果を比べる）。
func kyousOfMessages(messages []messageSummary, q sdk.Query) []sdk.Kyou {
	matcher := q.Matcher()
	// ID の指定（gkill の FindQuery.IDs。ADR-0318）。本文の検索より先に除外する。
	idMatcher := q.IDMatcher()

	var kyous []sdk.Kyou
	for _, t := range messages {
		relatedTime := unixToTime(t.RelatedTimeUnix)

		// カレンダーフィルタ
		if q.CalendarStartTime != nil && relatedTime.Before(*q.CalendarStartTime) {
			continue
		}
		if q.CalendarEndTime != nil && relatedTime.After(*q.CalendarEndTime) {
			continue
		}

		if !idMatcher.Match(t.MessageID) {
			continue
		}

		// ワードフィルタ（発言単位）
		if !matcher.MatchText(t.SearchText, t.MessageID) {
			continue
		}

		updateTime := unixToTime(t.UpdateTimeUnix)
		if updateTime.IsZero() {
			updateTime = relatedTime
		}

		kyous = append(kyous, sdk.Kyou{
			ID:          t.MessageID,
			RepName:     repName,
			DataType:    dataType,
			RelatedTime: relatedTime,
			CreateTime:  relatedTime,
			UpdateTime:  updateTime,
			CreateApp:   appName,
			UpdateApp:   appName,
		})
	}

	if q.Limit > 0 && len(kyous) > q.Limit {
		kyous = kyous[:q.Limit]
	}
	return kyous
}

// pluginConfig は config.json を解釈した結果。
type pluginConfig struct {
	// Patterns はデータソースのパターン一覧。
	Patterns []string
	// Language は記録の値と画面の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
	// ArchiveSources は取り込み元のログをプラグインのフォルダへコピーして残すか（sdk.PrepareSources。ADR-0324）。
	// キーが無い config.json はオフ。
	ArchiveSources bool
}

// configOf は設定を解釈する。
//
// SDKはconfig.jsonをプロセス起動時に一度だけ読むが、この設定はプラグインフォルダの
// config.jsonを手動で編集して変えるものなので、毎回読み直して即座に反映されるようにする。
// 読めなかったときは起動時に読んだ設定にフォールバックする。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	c := cfg
	if latest, err := sdk.LoadConfig(pluginDir); err == nil {
		c = latest
	}
	config := pluginConfig{
		Language:             sdk.LanguageOf(c),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(c),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(c),
		ArchiveSources:       sdk.ArchiveSourcesEnabled(c),
	}
	if c == nil {
		config.Patterns = parseSourcePatterns(nil)
	} else {
		config.Patterns = parseSourcePatterns(c[configKeySourceDirs])
	}
	return config
}

func main() {
	// manifest.json の出力だけして終わる。sdk.Run より前に処理する
	// (sdk.Run の flag.Parse は未定義のフラグを受け取るとエラー終了するため)
	if slices.Contains(os.Args[1:], "--gkill-print-manifest") {
		if _, err := os.Stdout.Write(manifestJSON); err != nil {
			sdk.LogError("error at write manifest.json to stdout: %v", err)
			os.Exit(1)
		}
		return
	}

	// デフォルトの config.json の出力だけして終わる。配置スクリプトが用意できるようにするため。
	// 通常はプラグイン起動時に自動生成されるので、これを使う必要はない。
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

		// ハンドラは全部「ビルダを起動して、今キャッシュにあるぶんを即返す」。
		// 初回が空なのは仕様。取り込みはバックグラウンドで進む。
		FindKyous: func(_ context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			messages, err := globalCache.GetMessages(pluginDir, messageQueryOf(q))
			if err != nil {
				return []sdk.Kyou{}, nil
			}
			return kyousOfMessages(messages, q), nil
		},

		GetContentHTML: func(_ context.Context, kyouID string, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			lang := configOf(pluginDir, cfg).Language
			t, err := globalCache.GetMessage(pluginDir, kyouID)
			if err != nil {
				return chatview.RenderNotFound(lang), nil
			}
			return renderMessageHTML(t, lang), nil
		},

		// ここでファイルをスキャンしてはいけない。IsAlive(5秒)と同じスロットに並ぶ。
		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			config := configOf(pluginDir, cfg)
			src := expandSourcePatterns(config.Patterns)
			stats := globalCache.GetStats(pluginDir)
			return renderConfigHTML(pluginDir, config, stats, src), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			if cfg == nil {
				cfg = sdk.Config{}
			}
			if v, ok := form[configKeySourceDirs]; ok {
				// 設定画面のテキストエリアは1行1指定。config.json には配列で書き戻す
				// (1行の文字列でも parseSourcePatterns は読めるが、配列のほうが手動で編集しやすい)。
				cfg[configKeySourceDirs] = splitSourceDirsForm(v)
			}
			// 言語を変えたら、次の構築でキャッシュを作り直す（cache.resetIfLanguageChanged）
			if lang, ok := sdk.LanguageFromForm(form); ok {
				cfg = sdk.ApplyLanguage(cfg, lang)
			}
			if enabled, ok := sdk.ArchiveSourcesFromForm(form); ok {
				cfg[sdk.ConfigKeyArchiveSources] = enabled
			}
			rememberConfig(cfg)
			// 対象から外れたフォルダのターンは、次回のスキャンで
			// 「消えたファイル」として自動的にキャッシュから削除される。
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	})
}

// タグによる絞り込みは行わない。
// gkillのタグ一覧(get_all_tag_names)にはプラグインが返したタグが載らないため、
// タグを付けるとrykvのデフォルトの絞り込み「no tags」から漏れて何も表示されなくなる。
// Claude.ai/ChatGPTプラグインも同様にタグを扱わない。
// プロジェクト名やブランチ名は searchTextOf に含めてワード検索で引けるようにしている。

// splitSourceDirsForm は設定画面のテキストエリア(1行1指定)を config.json 用の配列にする。
// 空行は取り除く。展開(~ や環境変数)はしない —— 書いたとおりを保存し、
// 読み出し時に parseSourcePatterns が展開する。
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
