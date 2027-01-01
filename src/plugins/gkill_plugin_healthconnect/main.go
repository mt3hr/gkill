package main

import (
	"cmp"
	"context"
	_ "embed"
	"encoding/json"
	"os"
	"slices"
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
//
// GetContentHTML は持たない。data_type が kc / timeis の記録は、クライアントも MCP も本文を使わない
// （型別のビューで数値と時間帯を出す）ので、作っても表示されない。
func newHandler(pluginDir string) sdk.Handler {
	return sdk.Handler{
		RepName:          repName,
		DataFolder:       dataFolder,
		DataGuide:        dataGuide,
		NewDefaultConfig: defaultConfig,

		// 単独モード（gkill_server generate_plugin_cache）。常駐ビルダは起動せず、同期で1周する。
		// 利用者が自分で実行するものなので、読めなかった書き出しも読み直す。
		// 読めなかった書き出しがあればエラーを返して exit 1 にする（キャッシュ自体は使える）。
		BuildCache: func(_ context.Context, cfg sdk.Config) error {
			return globalCache.build(pluginDir, configOf(pluginDir, cfg), true)
		},

		FindKyous: func(_ context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
			startBuilder(pluginDir, cfg)
			// ワード判定は SDK に任せる（gkill 本体は再判定しないので、ここが唯一の判定）。
			matcher := q.Matcher()
			rows, err := globalCache.QueryKyous(pluginDir, kyouQuery{
				start:            q.CalendarStartTime,
				end:              q.CalendarEndTime,
				ids:              q.IDs,
				limit:            q.Limit,
				hasWordFilter:    matcher.HasWords(),
				includeEndTimeIs: q.IncludeEndTimeIs,
			})
			if err != nil {
				// 構築中や読めないときは空を返す。検索全体を失敗させない
				sdk.LogError("gkill_plugin_healthconnect: find_kyous: %v", err)
				return []sdk.Kyou{}, nil
			}
			// 記録の名前は読み出し時に設定の言語へ訳す（キャッシュには日本語の名前が入っている。i18n.go）
			return kyousOfRows(languageOf(pluginDir, cfg), rows, q), nil
		},

		// GetKyou は必ず実装する。SDK のデフォルト実装は FindKyous を全件やり直して線形探索する。
		GetKyou: func(_ context.Context, id string, cfg sdk.Config) (*sdk.Kyou, error) {
			startBuilder(pluginDir, cfg)
			row, err := globalCache.QueryKyou(pluginDir, id)
			if err != nil || row == nil {
				return nil, err
			}
			kyou := kyouOf(languageOf(pluginDir, cfg), *row)
			return &kyou, nil
		},

		GetConfigHTML: func(_ context.Context, cfg sdk.Config) (string, error) {
			config := configOf(pluginDir, cfg)
			startBuilder(pluginDir, cfg)
			// ここで ZIP を開き直さない。ハンドラは数十ミリ秒で返す必要がある。
			// スキャン結果はビルダがキャッシュに書き残したものを読む。
			stats := globalCache.Stats(pluginDir)
			if stats.ProblemsLanguage != "" && stats.ProblemsLanguage != config.Language {
				// config.json を直接編集して言語を変えたとき。スキャンの警告を新しい言語で作り直させる（待たない）
				globalBuilder.Kick()
			}
			return renderConfigHTML(pluginDir, config, stats), nil
		},

		PostConfig: func(_ context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
			if cfg == nil {
				cfg = sdk.Config{}
			}
			if value, ok := form[configKeySourceDirs]; ok {
				cfg[configKeySourceDirs] = splitSourceDirsForm(value)
			}
			// 言語は記録の名前にも影響するが、キャッシュには日本語の名前が入っていて読み出し時に訳すので、作り直さない。
			// スキャンの警告だけは保存した後の構築（ConfigSaved）で新しい言語になる
			if lang, ok := sdk.LanguageFromForm(form); ok {
				cfg = sdk.ApplyLanguage(cfg, lang)
			}
			// 設定を保存したら、読めなかった書き出しももう一度読む（置き直した ZIP を取り込めるように）
			retryErrorsRequested.Store(true)
			return cfg, nil
		},

		ConfigSaved: globalBuilder.RunNow,
	}
}

// startBuilder は裏の取り込みを起動する。ハンドラは待たない。起動済みなら何もしない（元データは5分ごとに見に行く）。
func startBuilder(pluginDir string, cfg sdk.Config) {
	globalBuilder.EnsureStarted(func() { runOnce(pluginDir, configOf(pluginDir, cfg)) })
}

// kyousOfRows は行を語と期間で絞って Kyou にする。lang は記録の名前の言語。
//
// 語は lang の名前で一致を判定する（画面に出ている名前で引けるように。localizedSearchText）。
// TimeIs は IncludeEndTimeIs のとき終了の Kyou も返す。開始と終了はそれぞれの時刻で期間を判定する
// （SQL は「開始か終了のどちらかが期間に入る」行を返している）。LIMIT は絞った後に掛ける。
func kyousOfRows(lang string, rows []recordRow, q sdk.Query) []sdk.Kyou {
	matcher := q.Matcher()
	hasWords := matcher.HasWords()
	kyous := make([]sdk.Kyou, 0, len(rows))
	for _, row := range rows {
		if hasWords && !matcher.MatchText(localizedSearchText(lang, row), row.KyouID) {
			continue
		}
		if inCalendar(row.RelatedUnix, q) {
			kyous = append(kyous, kyouOf(lang, row))
		}
		if q.IncludeEndTimeIs && row.Kind == recordKindTimeIs && row.EndUnix != 0 && inCalendar(row.EndUnix, q) {
			kyous = append(kyous, endKyouOf(lang, row))
		}
		if !q.IncludeEndTimeIs && q.Limit > 0 && len(kyous) >= q.Limit {
			break
		}
	}
	if q.IncludeEndTimeIs {
		slices.SortStableFunc(kyous, func(a, b sdk.Kyou) int {
			if c := b.RelatedTime.Compare(a.RelatedTime); c != 0 {
				return c
			}
			return cmp.Compare(a.ID, b.ID)
		})
		if q.Limit > 0 && len(kyous) > q.Limit {
			kyous = kyous[:q.Limit]
		}
	}
	return kyous
}

// inCalendar は時刻が検索の期間に入るか。
func inCalendar(unix int64, q sdk.Query) bool {
	if q.CalendarStartTime != nil && unix < q.CalendarStartTime.Unix() {
		return false
	}
	if q.CalendarEndTime != nil && unix > q.CalendarEndTime.Unix() {
		return false
	}
	return true
}

// kyouOf は行を Kyou にする。lang は記録の名前の言語。
//
// 時刻は秒に切り捨ててある（クライアントは型別データを秒単位の精度で対応付けるので、端数があると読み込まれない）。
// ID とタグはキャッシュの値（日本語の名前から作ったもの）のまま。言語を変えても ID もタグも変わらない。
func kyouOf(lang string, row recordRow) sdk.Kyou {
	relatedTime := time.Unix(row.RelatedUnix, 0).UTC()
	updateTime := time.Unix(row.UpdateUnix, 0).UTC()
	if row.UpdateUnix == 0 {
		updateTime = relatedTime
	}
	device := strings.Join(strings.Split(row.Devices, "\n"), "/")
	kyou := sdk.Kyou{
		ID:           row.KyouID,
		RepName:      repName,
		DataType:     dataTypeKC,
		RelatedTime:  relatedTime,
		CreateTime:   updateTime,
		UpdateTime:   updateTime,
		CreateApp:    appName,
		UpdateApp:    appName,
		CreateDevice: device,
		UpdateDevice: device,
		// 名前をタグにしておくと、rykv のタグツリーから指標だけを選べる。
		Tags: []string{tagHealthConnect, tagOfTitle(row.Title)},
	}
	if row.Kind == recordKindTimeIs {
		kyou.DataType = dataTypeTimeIs
		// 終了時刻は必ず埋める。終了なしにすると、画面の「終了」ボタンで native の記録の新しいバージョンが書かれてしまう（ADR-0317）。
		start := time.Unix(row.StartUnix, 0).UTC()
		end := time.Unix(row.EndUnix, 0).UTC()
		kyou.Typed = &sdk.TypedData{TimeIs: &sdk.TimeIs{Title: localizedTitle(lang, row.Title), StartTime: start, EndTime: &end}}
		return kyou
	}
	kyou.Typed = &sdk.TypedData{KC: &sdk.KC{Title: localizedTitle(lang, row.Title), NumValue: json.Number(row.NumValue)}}
	return kyou
}

// tagOfTitle は記録の名前からタグ名を決める。日別・測定の記録は series.go の Tag（Fitbit プラグインと同じ書き方で、
// 同じ指標があればその名前そのもの。「歩数(ヘルスコネクト)」→「歩数(日計)」、「睡眠時間[分](ヘルスコネクト)」→
// 「睡眠時間(日計)」）、時間帯の記録は末尾の「(ヘルスコネクト)」を外したもの（「睡眠」「ウォーキング」）。
//
// 名前（KC / TimeIs の Title）は推移グラフで同じ系列にまとめるキーなので Fitbit と混ざらないようサフィックスを残すが、タグは
// わざと Fitbit と重ねて、rykv のタグツリーで両方の記録をまとめて選べるようにする。出所は一緒に付く
// 「HealthConnect」/「fitbit」タグで分かる。
//
// title はキャッシュに入った日本語の名前。表示の言語が何であってもタグは訳さない。
func tagOfTitle(title string) string {
	if tag, ok := tagByTitle[title]; ok {
		return tag
	}
	return strings.TrimSuffix(title, titleSuffix)
}

// endKyouOf は TimeIs の終了の Kyou。ID・バージョン・型別データ・タグは開始と同じで、data_type と関連時刻だけが違う。
func endKyouOf(lang string, row recordRow) sdk.Kyou {
	kyou := kyouOf(lang, row)
	kyou.DataType = dataTypeTimeIsEnd
	kyou.RelatedTime = time.Unix(row.EndUnix, 0).UTC()
	return kyou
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
