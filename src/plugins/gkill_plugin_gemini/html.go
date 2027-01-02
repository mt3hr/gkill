package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは Gemini 固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・進捗・一覧の体裁は持たない。
// 文言は config.Language（config.json の language、無ければ OS の言語）で出す。
//
// スキャン・読み込みはバックグラウンドのビルダが行う。ここでは絶対にファイルを読まない
// (GetConfigHTML は IsAlive 5秒のスロットに並ぶため)。統計はキャッシュから即答する。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats, src sdk.ExpandedSource) string {
	lang := languageOrOS(config.Language)
	patterns := config.Patterns
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_EXCHANGES"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_ACTIVITY_FILES"), Value: configview.Count(stats.FileCount)},
			{Label: tr(lang, "STAT_CONVERSATIONS"), Value: configview.Count(stats.ConvCount)},
			{Label: tr(lang, "STAT_MESSAGES"), Value: configview.Count(stats.MessageCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.MissingPatterns(lang, src.Missing),
			sourceProblemsNotice(lang, stats.SourceProblems),
			configview.ErrorNotice(tr(lang, "NOTICE_SCAN_ERROR"), stats.LastScanError),
		},
		Patterns: patterns,
		Expanded: &configview.Expanded{Dirs: src.Dirs, Files: src.Files},
		Form: &configview.Form{Fields: []configview.Field{
			{
				Key:   configKeySourceDirs,
				Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n"),
			},
			configview.LanguageField(lang, config.ConfiguredLanguage),
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfigIn(lang)),
			Notes: []string{configview.SourceDirsNote(lang,
				tr(lang, "NOTE_MATCHED"),
				tr(lang, "NOTE_EMPTY_MEANS_PLUGIN_DIR"),
			)},
		},
	}

	if stats.MessageCount > 0 {
		page.Status = &configview.Status{
			Loaded: true,
			Headline: tr(lang, "STATUS_LOADED",
				"messages", configview.Count(stats.MessageCount), "conversations", configview.Count(stats.ConvCount)),
			Lines: []string{tr(lang, "STATUS_LOADED_UPDATE_HINT")},
		}
	} else {
		page.Status = &configview.Status{
			Headline: tr(lang, "STATUS_NOT_LOADED"),
			Lines: []string{
				tr(lang, "STATUS_NOT_LOADED_HINT_BACKGROUND"),
				tr(lang, "STATUS_NOT_LOADED_HINT_TOP_LEVEL"),
				tr(lang, "STATUS_EXPORT_STEPS_HEADING"),
			},
			Steps: []string{
				tr(lang, "EXPORT_STEP_OPEN"),
				tr(lang, "EXPORT_STEP_MY_ACTIVITY"),
				tr(lang, "EXPORT_STEP_GEMINI_ONLY"),
				tr(lang, "EXPORT_STEP_JSON"),
				tr(lang, "EXPORT_STEP_PLACE"),
			},
		}
	}
	return configview.Render(page)
}

// sourceProblemsNotice はスキャンで見つかった問題（ZIP ではないものの指定・HTML 形式など）を警告にする。0件なら空。
// 問題の文は構築したときの言語で cache_meta に入っている（構築のたびに書き直す）。
func sourceProblemsNotice(lang string, problems []sourceProblemRow) configview.Notice {
	if len(problems) == 0 {
		return configview.Notice{}
	}
	n := configview.Notice{Title: tr(lang, "NOTICE_SOURCE_PROBLEMS")}
	for _, problem := range problems {
		n.Items = append(n.Items, configview.Item{Code: problem.Path, Text: problem.Message})
	}
	return n
}
