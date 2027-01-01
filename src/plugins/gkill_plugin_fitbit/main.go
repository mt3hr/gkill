package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

//go:embed manifest.json
var manifestJSON []byte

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

		// 単独モード（gkill_server generate_plugin_cache）。常駐ビルダは起動せず、同期で1周する。
		// build は取り込みを完走したあとスキャン時の問題（読めない ZIP 等）を返すので、それもそのまま
		// 返して exit 1 にする（気づかないうちに成功にすると破損した ZIP に気づけない。キャッシュ自体は使える）。
		BuildCache: func(_ context.Context, cfg sdk.Config) error {
			return globalCache.build(pluginDir, configOf(pluginDir, cfg))
		},

		FindKyous: func(_ context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
			config := configOf(pluginDir, cfg)
			startBuilder(pluginDir, cfg)

			var startUnix, endUnix *int64
			if q.CalendarStartTime != nil {
				unix := q.CalendarStartTime.Unix()
				startUnix = &unix
			}
			if q.CalendarEndTime != nil {
				unix := q.CalendarEndTime.Unix()
				endUnix = &unix
			}

			// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
			// 単語で絞るなら LIMIT を SQL に付けない。絞る前に切ると、後の絞り込みで除外されたぶん件数が足りなくなる。
			matcher := q.Matcher()
			sqlLimit := q.Limit
			if matcher.HasWords() {
				sqlLimit = 0
			}
			metrics, err := globalCache.QueryDailyMetrics(pluginDir, config, startUnix, endUnix, sqlLimit, q.IDs)
			if err != nil {
				// 構築中や読めないときは空を返す。検索全体を失敗させない
				sdk.LogError("gkill_plugin_fitbit: find_kyous: %v", err)
				return []sdk.Kyou{}, nil
			}

			return kyousOfMetrics(metrics, q), nil
		},

		// GetKyou は必ず実装する。
		// SDKのデフォルト実装は FindKyous を全件やり直して線形探索するので、
		// 一覧の行数ぶん呼ばれると毎回数MBのJSONを組み立てることになる。
		GetKyou: func(_ context.Context, id string, cfg sdk.Config) (*sdk.Kyou, error) {
			startBuilder(pluginDir, cfg)
			metric, err := globalCache.QueryDailyMetric(pluginDir, languageOf(pluginDir, cfg), id)
			if err != nil || metric == nil {
				return nil, err
			}
			kyou := kyouOf(*metric)
			return &kyou, nil
		},

		GetContentHTML: func(_ context.Context, kyouID string, cfg sdk.Config) (string, error) {
			startBuilder(pluginDir, cfg)
			lang := languageOf(pluginDir, cfg)
			metric, err := globalCache.QueryDailyMetric(pluginDir, lang, kyouID)
			if err != nil || metric == nil {
				return renderNotFoundHTML(lang), nil
			}
			return renderMetricHTML(*metric, lang), nil
		},

		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			config := configOf(pluginDir, cfg)
			startBuilder(pluginDir, cfg)
			// ここでZIPを開き直さない。ハンドラは数十ミリ秒で返す必要があり、
			// 数GBぶんの中央ディレクトリを読むと動作確認の期限(5秒)に間に合わない。
			// スキャン結果はビルダが cache_meta に書き残したものを読む。
			return renderConfigHTML(pluginDir, config, globalCache.Stats(pluginDir, config)), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			if cfg == nil {
				cfg = sdk.Config{}
			}
			// 誤りの文は画面の言語で返す。言語の欄を変えて保存したなら、選んだ言語で
			lang := languageOf(pluginDir, cfg)
			formLang, langInForm := sdk.LanguageFromForm(form)
			if langInForm {
				lang = sdk.LanguageOf(sdk.ApplyLanguage(cfg, formLang))
			}
			if value, ok := form[configKeySourceDirs]; ok {
				cfg[configKeySourceDirs] = splitSourceDirsForm(value)
			}
			if value, ok := form[configKeyTimezone]; ok {
				timezone := strings.TrimSpace(value)
				if timezone == "" {
					timezone = defaultTimezone
				}
				if _, err := loadLocation(timezone); err != nil {
					return cfg, fmt.Errorf("%s: %w", tr(lang, "POST_ERROR_TIMEZONE", "timezone", strconv.Quote(timezone)), err)
				}
				cfg[configKeyTimezone] = timezone
			}
			if value, ok := form[configKeyMetrics]; ok {
				keys := splitSourceDirsForm(value)
				unknown := []string{}
				for _, key := range keys {
					if _, exist := metricByKey[key]; !exist {
						unknown = append(unknown, key)
					}
				}
				if len(unknown) != 0 {
					return cfg, errors.New(tr(lang, "POST_ERROR_UNKNOWN_METRICS", "keys", strings.Join(unknown, ", ")))
				}
				cfg[configKeyMetrics] = keys
			}
			if value, ok := form[configKeySecondaryDataSources]; ok {
				// 空欄は「全部合算する」の明示。デフォルトに戻すのではない
				cfg[configKeySecondaryDataSources] = splitSourceDirsForm(value)
			}
			if value, ok := form[configKeyScanWorkers]; ok {
				workers, err := strconv.Atoi(strings.TrimSpace(value))
				if err == nil {
					cfg[configKeyScanWorkers] = min(max(workers, 0), 8)
				}
			}
			// 言語は記録の値（表示名・単位）を読み出し時に訳すので、変えても取り込み直しは要らない。
			// スキャンの警告（cache_meta に残る文）は保存した後の構築（ConfigSaved）で新しい言語に書き直される
			if langInForm {
				cfg = sdk.ApplyLanguage(cfg, formLang)
			}
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	}
}

// startBuilder は裏の取り込みを起動する。ハンドラは待たない。起動済みなら何もしない（元データは5分ごとに見に行く）。
func startBuilder(pluginDir string, cfg sdk.Config) {
	globalBuilder.EnsureStarted(func() { runOnce(pluginDir, configOf(pluginDir, cfg)) })
}

// kyouOf は集計結果を Kyou に変換する。
func kyouOf(metric dailyMetric) sdk.Kyou {
	// 秒に切り捨てる。クライアントは型別データを秒単位の精度で対応付けるので、
	// ここに端数があるとKCが読み込まれなくなる。
	relatedTime := time.Unix(metric.RelatedUnix, 0).UTC()
	updateTime := time.Unix(metric.UpdateUnix, 0).UTC()
	if metric.UpdateUnix == 0 {
		updateTime = relatedTime
	}
	device := strings.Join(strings.Split(metric.Devices, "\n"), "/")

	return sdk.Kyou{
		ID:          metric.KyouID,
		RepName:     repName,
		DataType:    dataType,
		RelatedTime: relatedTime,
		CreateTime:  updateTime,
		UpdateTime:  updateTime,

		CreateApp:    appName,
		UpdateApp:    appName,
		CreateDevice: device,
		UpdateDevice: device,

		// タグはgkill側でタグ一覧に載るようになったので付けてよい。
		// 指標名を付けておくと、rykvのタグツリーから指標だけを選べる。
		// タグは訳さない（metricDef.tag。言語を変えてもタグの絞り込みが外れないように）。
		Tags: []string{"fitbit", metric.Tag},

		Typed: &sdk.TypedData{
			KC: &sdk.KC{
				Title:    metric.Title,
				NumValue: json.Number(metric.NumValue),
			},
		},
	}
}

// kyousOfMetrics は集計結果をワードで絞って Kyou にする。
//
// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
// 対象は search_text（指標名・キー・単位・数値・デバイス・日付）。LIMIT は絞った後に掛ける。
func kyousOfMetrics(metrics []dailyMetric, q sdk.Query) []sdk.Kyou {
	matcher := q.Matcher()
	kyous := make([]sdk.Kyou, 0, len(metrics))
	for _, metric := range metrics {
		if !matcher.MatchText(metric.SearchText, metric.KyouID) {
			continue
		}
		kyous = append(kyous, kyouOf(metric))
		if q.Limit > 0 && len(kyous) >= q.Limit {
			break
		}
	}
	return kyous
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
