package main

import (
	"context"
	_ "embed"
	"os"
	"slices"
	"sync/atomic"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"
)

// manifest.json をバイナリに埋め込み、--gkill-print-manifest で出力できるようにする。
// 配置スクリプトが manifest.json を用意できるようにするため。
// バイナリと manifest が必ず一致するので、別々に配る必要がない。
//
//go:embed manifest.json
var manifestJSON []byte

// latestConfig はハンドラが受け取った最新の設定。ビルダから読む。
var latestConfig atomic.Pointer[sdk.Config]

func rememberConfig(cfg sdk.Config) {
	if cfg == nil {
		return
	}
	latestConfig.Store(&cfg)
}

// configProviderOf はビルダに渡す「今の設定を返す関数」を作る。
// 設定画面や config.json の編集を反映できるよう、呼ばれるたびに読み直す。
func configProviderOf(pluginDir string) func() pluginConfig {
	return func() pluginConfig {
		var base sdk.Config
		if stored := latestConfig.Load(); stored != nil {
			base = *stored
		}
		return configOf(pluginDir, base)
	}
}

func extractPluginDir(args []string) string {
	for i, arg := range args {
		if arg == "--gkill-plugin-dir" && i+1 < len(args) {
			return args[i+1]
		}
	}
	return ""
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

			// 単語で絞るなら LIMIT を SQL に付けない。
			// 絞る前に切ると、後の絞り込みで除外されたぶん件数が足りなくなる。
			matcher := q.Matcher()
			rows, err := globalCache.QueryKyous(pluginDir, q.CalendarStartTime, q.CalendarEndTime,
				q.Limit, matcher.HasWords(), q.IDs)
			if err != nil {
				sdk.LogError("%s: find kyous: %v", appName, err)
				return []sdk.Kyou{}, nil
			}
			return kyousOfRows(rows, q), nil
		},

		// SDKのデフォルト実装は FindKyous を全件やり直して線形探索するので必ず自前で持つ。
		// 一覧は行数ぶんこれを呼ぶ。
		GetKyou: func(_ context.Context, id string, cfg sdk.Config) (*sdk.Kyou, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			row, err := globalCache.QueryKyou(pluginDir, id)
			if err != nil {
				return nil, nil
			}
			kyou := kyouOf(row)
			return &kyou, nil
		},

		GetContentHTML: func(_ context.Context, kyouID string, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			// 注記の見出しはキャッシュに埋め込んであり、ラベル・折りたたみの見出しはここで訳す。どちらも同じ設定の言語
			lang := languageOrOS(configOf(pluginDir, cfg).Language)
			built, err := globalCache.QueryBody(pluginDir, kyouID)
			if err != nil {
				return chatview.RenderNotFound(lang), nil
			}
			return renderMessageHTML(lang, built), nil
		},

		// ここでファイルをスキャンしてはいけない。IsAlive(5秒)と同じスロットに並ぶ。
		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			rememberConfig(cfg)
			startBuilder(pluginDir, provider)

			config := configOf(pluginDir, cfg)
			stats := globalCache.Stats(pluginDir)
			return renderConfigHTML(pluginDir, config, stats, expandPatterns(config.Patterns)), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			if cfg == nil {
				cfg = sdk.Config{}
			}
			if v, ok := form[configKeySourceDirs]; ok {
				// 設定画面のテキストエリアは1行1指定。config.json には配列で書き戻す
				// (1行の文字列でも ParseSourcePatterns は読めるが、配列のほうが手動で編集しやすい)。
				cfg[configKeySourceDirs] = splitSourceDirsForm(v)
			}
			// 言語を変えたら、次の構築で記録を作り直す（cache.resetIfLanguageChanged）
			if lang, ok := sdk.LanguageFromForm(form); ok {
				cfg = sdk.ApplyLanguage(cfg, lang)
			}
			if enabled, ok := sdk.ArchiveSourcesFromForm(form); ok {
				cfg[sdk.ConfigKeyArchiveSources] = enabled
			}
			rememberConfig(cfg)
			// 対象から外れたファイルは、次のスキャンで「消えたファイル」として
			// 自動的にキャッシュから削除される
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	})
}

// kyousOfRows はキャッシュの行をワードで絞って Kyou にする。
//
// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
// 対象は search_text と会話タイトル・プロジェクト名（この2つは search_text に埋め込んでいないので
// 検索時に連結する。conversation_summaries.db の更新で全会話を読み直さずに済ませるため）。
// LIMIT は絞った後に掛ける。
func kyousOfRows(rows []kyouRow, q sdk.Query) []sdk.Kyou {
	matcher := q.Matcher()
	kyous := make([]sdk.Kyou, 0, len(rows))
	for _, row := range rows {
		if !matcher.MatchText(row.SearchText+"\n"+row.Title+"\n"+row.Project, row.ID) {
			continue
		}
		kyous = append(kyous, kyouOf(row))
		if q.Limit > 0 && len(kyous) >= q.Limit {
			break
		}
	}
	return kyous
}

// kyouOf はキャッシュの1行を gkill へ返す Kyou にする。
//
// タグは付けない。gkillのタグ一覧(get_all_tag_names)にはプラグインが返したタグが載らないため、
// タグを付けるとrykvのデフォルトの絞り込み「タグ無し」から漏れて何も表示されなくなる。
// 同梱の ChatGPT / Claude.ai / Claude Code / Codex プラグインと揃えて宣言していない。
// プロジェクト名・モデル名はワード検索で引けるようにしている。
func kyouOf(row kyouRow) sdk.Kyou {
	relatedTime := unixToTime(row.RelatedUnix)
	updateTime := unixToTime(row.UpdateUnix)
	if updateTime.IsZero() {
		updateTime = relatedTime
	}
	return sdk.Kyou{
		ID:          row.ID,
		RepName:     repName,
		DataType:    dataType,
		RelatedTime: relatedTime,
		CreateTime:  relatedTime,
		UpdateTime:  updateTime,
		CreateApp:   appName,
		UpdateApp:   appName,
	}
}

// unixToTime はUNIX秒を時刻にする。0はゼロ値のまま返す。
func unixToTime(unix int64) time.Time {
	if unix == 0 {
		return time.Time{}
	}
	return time.Unix(unix, 0).UTC()
}
