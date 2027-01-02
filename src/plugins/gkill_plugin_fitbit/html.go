package main

import (
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは fitbit 固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・進捗・一覧の体裁は持たない。
// 設定の保存は gkill 本体の設定ダイアログが postMessage で代わりに行う（欄のキーは PostConfig が読むキーと同じ）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats) string {
	lang := config.Language
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		// 取り込みの進捗。バックグラウンドで作っているので、ここでしか見えない。
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDoneFiles, Total: stats.BuildTotalFiles, Unit: tr(lang, "PROGRESS_UNIT_FILES"),
			Note: tr(lang, "PROGRESS_NOTE"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TARGET_FILES"), Value: configview.Count(stats.TargetFileCount)},
			{Label: tr(lang, "STAT_INGESTED_FILES"), Value: configview.Count(stats.ScannedFileCount)},
			{Label: tr(lang, "STAT_DAYS"), Value: configview.Count(stats.DayCount)},
			{Label: tr(lang, "STAT_METRICS"), Value: configview.Count(stats.MetricCount)},
			{Label: tr(lang, "STAT_RECORDS"), Value: configview.Count(stats.KyouCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: tr(lang, "STAT_TIMEZONE"), Value: stats.Timezone},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.ErrorNotice(tr(lang, "NOTICE_BUILD_ERROR"), stats.BuildError),
			configview.MissingPatterns(lang, sdk.ExpandSourcePatterns(config.Patterns).Missing),
			sourceProblemsNotice(lang, stats.Problems),
		},
		Sections: []configview.Section{
			exportsSection(lang, stats.Exports),
			metricRegistrySection(lang),
		},
		Patterns: config.Patterns,
		Form: &configview.Form{Fields: []configview.Field{
			{Key: configKeySourceDirs, Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n")},
			{Key: configKeyTimezone, Kind: configview.FieldText, Label: tr(lang, "FORM_TIMEZONE_LABEL"),
				Value: config.Timezone},
			{Key: configKeyMetrics, Label: tr(lang, "FORM_METRICS_LABEL"),
				Value: strings.Join(config.Metrics, "\n"), Rows: 3},
			{Key: configKeySecondaryDataSources, Label: tr(lang, "FORM_SECONDARY_DATA_SOURCES_LABEL"),
				Value: strings.Join(config.SecondaryDataSources, "\n"), Rows: 3},
			{Key: configKeyScanWorkers, Kind: configview.FieldText, Label: tr(lang, "FORM_SCAN_WORKERS_LABEL"),
				Value: strconv.Itoa(config.ScanWorkers)},
			configview.LanguageField(lang, config.ConfiguredLanguage),
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfigIn(lang)),
		},
	}
	return configview.Render(page)
}

// sourceProblemsNotice はスキャンで見つかった問題を警告にする。0件なら空。
// 問題の文は構築したときの言語（storeSourceProblems）。見出しだけ画面の言語で出す。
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

// exportsSection は取り込み元の書き出し（Takeout の世代）の表。
func exportsSection(lang string, exports []exportRow) configview.Section {
	section := configview.Section{
		Title: tr(lang, "EXPORTS_TITLE"),
		Empty: tr(lang, "EXPORTS_EMPTY"),
		Table: &configview.Table{Header: []string{
			tr(lang, "EXPORTS_HEADER_RANK"), tr(lang, "EXPORTS_HEADER_FOLDER"), tr(lang, "EXPORTS_HEADER_ZIPS"),
			tr(lang, "EXPORTS_HEADER_EXPORTED_AT"), tr(lang, "EXPORTS_HEADER_DAYS"),
		}},
	}
	for _, export := range exports {
		label := tr(lang, "EXPORTS_RANK_NEWEST")
		if export.Rank != 0 {
			// 日が重なったぶんだけ上位に譲る。重ならない日はこの書き出しの値が使われる
			label = tr(lang, "EXPORTS_RANK_NTH", "rank", export.Rank+1)
		}
		section.Table.Rows = append(section.Table.Rows, []string{
			label, export.Dir, configview.Count(export.ArchiveCount),
			configview.FormatUnix(export.NewestUnix), configview.Count(export.DayCount),
		})
	}
	if len(exports) != 0 {
		section.Note = tr(lang, "EXPORTS_NOTE")
	}
	return section
}

// metricRegistrySection は取り込める指標の一覧（折りたたみ）。設定欄 metrics のキーの参照先。
func metricRegistrySection(lang string) configview.Section {
	section := configview.Section{
		Title:     tr(lang, "REGISTRY_TITLE", "count", len(metricRegistry)),
		Collapsed: true,
		Max:       -1,
		Table: &configview.Table{Header: []string{
			tr(lang, "REGISTRY_HEADER_KEY"), tr(lang, "REGISTRY_HEADER_NAME"),
			tr(lang, "REGISTRY_HEADER_UNIT"), tr(lang, "REGISTRY_HEADER_AGG"),
		}},
	}
	for _, def := range metricRegistry {
		section.Table.Rows = append(section.Table.Rows, []string{def.Key, def.title(lang), def.unit(lang), aggLabel(lang, def.Agg)})
	}
	return section
}

// aggLabel は集計方法の表示名。
func aggLabel(lang string, agg aggKind) string {
	switch agg {
	case aggSum:
		return tr(lang, "AGG_SUM")
	case aggMean:
		return tr(lang, "AGG_MEAN")
	case aggMax:
		return tr(lang, "AGG_MAX")
	case aggMin:
		return tr(lang, "AGG_MIN")
	case aggLast:
		return tr(lang, "AGG_LAST")
	case aggCount:
		return tr(lang, "AGG_COUNT")
	}
	return ""
}
