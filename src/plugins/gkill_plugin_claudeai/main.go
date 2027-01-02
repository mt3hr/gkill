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

const repName = "Claude.ai"
const dataType = "claude_conversation"

// configKeySourceDirs は config.json に書くデータソースの指定。
// 未設定ならプラグインフォルダ自身を見る(従来どおりの配置で動く)。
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
			"$GKILL_USER_DATA/ClaudeAI_*",
			"~/Downloads/claude_export/conversations-*.zip",
		},
		configKeySourceDirs: defaultSourceDirs(),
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

// pluginConfig は config.json を解釈した結果。
type pluginConfig struct {
	// Patterns はデータソースの指定。
	Patterns []string
	// Language は設定画面・会話表示・スキャンの警告の言語（sdk.LanguageOf。config.json の language、無ければ OS の言語）。
	// 記録の値（本文・会話タイトル）は書き出しのままで訳さないので、キャッシュは言語に依らない。
	Language string
	// ConfiguredLanguage は config.json に書かれた言語（"" は OS に合わせる）。設定画面の選択欄に出す。
	ConfiguredLanguage string
	// ConfiguredSourceDirs は config.json に書かれたままの取り込み元（展開しない。空ならデフォルトの場所を読む）。設定画面の欄に出す。
	ConfiguredSourceDirs []string
}

// configOf は設定を解釈する。
// SDKはconfig.jsonを起動時に一度しか読まないが、この設定は手動で書き換えるものなので
// 毎回読み直して即座に反映されるようにする。
func configOf(pluginDir string, cfg sdk.Config) pluginConfig {
	c := cfg
	if latest, err := sdk.LoadConfig(pluginDir); err == nil {
		c = latest
	}
	config := pluginConfig{
		Language:             sdk.LanguageOf(c),
		ConfiguredLanguage:   sdk.ConfiguredLanguage(c),
		ConfiguredSourceDirs: sdk.ConfiguredSourceDirs(c),
	}
	if c == nil {
		config.Patterns = parseSourcePatterns(nil, pluginDir)
	} else {
		config.Patterns = parseSourcePatterns(c[configKeySourceDirs], pluginDir)
	}
	return config
}

// latestConfig はハンドラが受け取った最新の設定。ビルダから読む。
var latestConfig atomic.Pointer[sdk.Config]

func rememberConfig(cfg sdk.Config) {
	if cfg == nil {
		return
	}
	latestConfig.Store(&cfg)
}

// configProviderOf はビルダに渡す「今の設定（データソースの指定と言語）を返す関数」を作る。
// 設定画面や config.json の編集を反映できるよう、呼ばれるたびに読み直す。
// 展開（グロブ・ZIP を開く）はビルダ側の build がやる。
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
		FindKyous: func(ctx context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			msgs, err := globalCache.GetMessages(pluginDir, messageQueryOf(q))
			if err != nil {
				sdk.LogError("%s: find kyous: %v", repName, err)
				return []sdk.Kyou{}, nil
			}
			return kyousOfMessages(msgs, q), nil
		},

		GetContentHTML: func(ctx context.Context, kyouID string, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			// 言語は表示のときに当てる（キャッシュには訳した値を入れていないので、言語を変えても作り直さない）
			lang := configOf(pluginDir, cfg).Language
			convTitle, msg, err := globalCache.GetMsgByID(pluginDir, kyouID)
			if err != nil {
				return chatview.RenderNotFound(lang), nil
			}
			return renderMessageHTML(lang, convTitle, msg), nil
		},

		// ここでファイルをスキャンしてはいけない。IsAlive(5秒)と同じスロットに並ぶ。
		GetConfigHTML: func(ctx context.Context, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			// 展開はグロブと stat だけで ZIP は開かない（ZIP を開くのはビルダだけ）。
			config := configOf(pluginDir, cfg)
			src := sdk.ExpandSourcePatterns(config.Patterns)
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
			// 言語を変えたら、次の構築でスキャンの警告をその言語で書き直す（記録はキャッシュに訳を持たないので作り直さない）
			if lang, ok := sdk.LanguageFromForm(form); ok {
				cfg = sdk.ApplyLanguage(cfg, lang)
			}
			rememberConfig(cfg)
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	})
}

// kyousOfMessages はキャッシュのメッセージ一覧を検索条件で絞って Kyou にする。
//
// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
// 対象はメッセージ本文と会話タイトル。LIMIT は絞った後に掛ける。
// 期間と ID は GetMessages の SQL でも先に絞ってあるが（messageQuery）、ここで同じ判定をし直す。
// SQL は読む量を減らすだけで、最終的な判定はここで行う（find_kyous_sql_test.go が以前の経路と結果を比べる）。
func kyousOfMessages(msgs []cachedMessage, q sdk.Query) []sdk.Kyou {
	matcher := q.Matcher()
	// ID の指定（gkill の FindQuery.IDs。ADR-0318）。本文の検索より先に除外する。
	idMatcher := q.IDMatcher()

	var kyous []sdk.Kyou
	for _, msg := range msgs {
		relatedTime := unixToTimeFromCache(msg.RelatedTimeUnix)

		// カレンダーフィルタ
		if q.CalendarStartTime != nil && relatedTime.Before(*q.CalendarStartTime) {
			continue
		}
		if q.CalendarEndTime != nil && relatedTime.After(*q.CalendarEndTime) {
			continue
		}

		if !idMatcher.Match(msg.MsgID) {
			continue
		}

		// ワードフィルタ（メッセージ単位。本文と会話タイトル）
		if !matcher.MatchText(msg.Text+"\n"+msg.ConvTitle, msg.MsgID) {
			continue
		}

		createTime := unixToTimeFromCache(msg.CreateTimeUnix)
		updateTime := unixToTimeFromCache(msg.UpdateTimeUnix)
		if updateTime.IsZero() {
			updateTime = createTime
		}

		k := sdk.Kyou{
			ID:          msg.MsgID,
			RepName:     repName,
			DataType:    dataType,
			RelatedTime: relatedTime,
			CreateTime:  createTime,
			UpdateTime:  updateTime,
			CreateApp:   "gkill_plugin_claudeai",
			UpdateApp:   "gkill_plugin_claudeai",
		}
		kyous = append(kyous, k)
	}

	if q.Limit > 0 && len(kyous) > q.Limit {
		kyous = kyous[:q.Limit]
	}
	return kyous
}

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
