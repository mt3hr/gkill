package main

import (
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは位置情報固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・一覧の体裁は持たない。
// 文言は config.Language（config.json の language、無ければ OS の言語）で出す。
// 設定の保存は gkill 本体の設定ダイアログが postMessage で代わりに行う（欄のキーは PostConfig が読むキーと同じ。
// チェックボックスは '1' / ” で届く）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats) string {
	lang := config.Language
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Intro: tr(lang, "CONFIG_INTRO"),
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TOTAL_POINTS"), Value: configview.Count(stats.TotalPoints)},
			{Label: tr(lang, "STAT_FILTERED_POINTS"), Value: configview.Count(stats.FilteredPoints)},
			{Label: tr(lang, "STAT_UNIQUE_POINTS"), Value: configview.Count(stats.UniquePoints)},
		},
		Notices: []configview.Notice{
			listNotice(tr(lang, "NOTICE_UNSUPPORTED_FILES"), stats.UnsupportedFiles),
			listNotice(tr(lang, "NOTICE_SCAN_ERRORS"), stats.ScanErrors),
			configview.MissingPatterns(lang, sdk.ExpandSourcePatterns(config.Patterns).Missing),
			sourceProblemsNotice(lang, stats.Problems, stats.ProblemsLanguage),
		},
		Sections: []configview.Section{
			countTableSection(tr(lang, "SECTION_FORMATS"), tr(lang, "HEADER_FORMAT"), tr(lang, "HEADER_FILES"), stats.FileCountByFormat,
				func(formatID string) string { return formatLabel(lang, formatID) }),
			// 出所（GPS / WIFI / …）はデータの値なので訳さない
			countTableSection(tr(lang, "SECTION_SOURCES"), tr(lang, "HEADER_SOURCE"), tr(lang, "HEADER_POINTS"), stats.PointsBySource,
				func(s string) string { return s }),
			exportsSection(lang, stats.Exports),
		},
		Patterns: config.Patterns,
		Form: &configview.Form{Fields: []configview.Field{
			{Key: configKeySourceDirs, Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n")},
			{Key: configKeyAccuracyMaxMeters, Kind: configview.FieldText, Label: tr(lang, "FORM_ACCURACY_LABEL"),
				Value: strconv.Itoa(config.AccuracyMaxMeters)},
			{Key: configKeySources, Kind: configview.FieldText, Label: tr(lang, "FORM_SOURCES_LABEL"),
				Value: strings.Join(config.Sources, ", ")},
			{Key: configKeyMaxPoints, Kind: configview.FieldText, Label: tr(lang, "FORM_MAX_POINTS_LABEL"),
				Value: strconv.Itoa(config.MaxPoints)},
			{Key: configKeyIncludeFitbitGPS, Kind: configview.FieldCheckbox, Label: tr(lang, "FORM_INCLUDE_FITBIT_GPS_LABEL"),
				Checked: config.IncludeFitbitGPS},
			{Key: configKeyVisitPoints, Kind: configview.FieldCheckbox, Label: tr(lang, "FORM_VISIT_POINTS_LABEL"),
				Checked: config.VisitPoints},
			configview.LanguageField(lang, config.ConfiguredLanguage),
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfigIn(lang)),
		},
	}
	if stats.OldestUnixMilli != 0 {
		page.Stats = append(page.Stats, configview.Row{Label: tr(lang, "STAT_PERIOD"),
			Value: tr(lang, "STAT_PERIOD_RANGE",
				"oldest", formatMilli(stats.OldestUnixMilli), "newest", formatMilli(stats.NewestUnixMilli))})
	}
	page.Stats = append(page.Stats,
		configview.Row{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
		configview.Row{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
	)
	return configview.Render(page)
}

// listNotice はパスやメッセージの一覧を警告にする。0件なら空。
func listNotice(title string, lines []string) configview.Notice {
	if len(lines) == 0 {
		return configview.Notice{}
	}
	n := configview.Notice{Title: title}
	for _, line := range lines {
		n.Items = append(n.Items, configview.Item{Code: line})
	}
	return n
}

// sourceProblemsNotice はスキャンで見つかった問題を警告にする。0件なら空。
//
// 問題の文はスキャンしたときの言語（problemsLang）。画面の言語と違えば（言語を変えた直後、次のスキャンの前）
// 文を出さずパスだけを出す。言語が混ざった画面にしないため。
func sourceProblemsNotice(lang string, problems []sourceProblemRow, problemsLang string) configview.Notice {
	if len(problems) == 0 {
		return configview.Notice{}
	}
	n := configview.Notice{Title: tr(lang, "NOTICE_SOURCE_PROBLEMS")}
	for _, problem := range problems {
		text := problem.Message
		if problemsLang != lang {
			text = ""
		}
		n.Items = append(n.Items, configview.Item{Code: problem.Path, Text: text})
	}
	return n
}

// countTableSection は「名前 → 件数」の map をキー順に並べた表にする。0件なら節ごと出ない。
func countTableSection(title string, keyHeader string, countHeader string, counts map[string]int, label func(string) string) configview.Section {
	keys := make([]string, 0, len(counts))
	for key := range counts {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	section := configview.Section{
		Title: title,
		Max:   -1,
		Table: &configview.Table{Header: []string{keyHeader, countHeader}},
	}
	for _, key := range keys {
		section.Table.Rows = append(section.Table.Rows, []string{label(key), configview.Count(counts[key])})
	}
	return section
}

// formatLabel は形式IDの表示名。未対応の形式にはその旨を付ける。
func formatLabel(lang string, formatID string) string {
	format, exist := formatByID[formatID]
	if !exist {
		return formatID
	}
	label := tr(lang, format.LabelKey)
	if format.Parse == nil {
		label = tr(lang, "FORMAT_UNSUPPORTED", "label", label)
	}
	return label
}

// exportsSection は取り込み元の書き出し（Takeout の世代）の表。
func exportsSection(lang string, exports []exportRow) configview.Section {
	section := configview.Section{
		Title: tr(lang, "SECTION_EXPORTS"),
		Empty: tr(lang, "SECTION_EXPORTS_EMPTY"),
		Table: &configview.Table{Header: []string{
			tr(lang, "HEADER_FOLDER"), tr(lang, "HEADER_ZIP_COUNT"), tr(lang, "HEADER_EXPORTED_AT"), tr(lang, "HEADER_ENTRIES"),
		}},
	}
	for _, export := range exports {
		section.Table.Rows = append(section.Table.Rows, []string{
			export.Dir, configview.Count(export.ArchiveCount),
			configview.FormatUnix(export.NewestUnix), configview.Count(export.EntryCount),
		})
	}
	if len(exports) != 0 {
		section.Note = tr(lang, "SECTION_EXPORTS_NOTE_DEDUP") + configview.SentenceSeparator(lang) +
			tr(lang, "SECTION_EXPORTS_NOTE_OLD")
	}
	return section
}

// formatMilli は Unix ミリ秒を日付にする。0 なら空。
func formatMilli(unixMilli int64) string {
	if unixMilli == 0 {
		return ""
	}
	return time.UnixMilli(unixMilli).Local().Format("2006-01-02")
}
