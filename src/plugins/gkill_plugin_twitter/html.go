package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。描画は SDK の configview が行う（ADR-0316）。
// ここでは絶対にファイルを読まない（GetConfigHTML は IsAlive 5秒のスロットに並ぶため）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats, src sdk.ExpandedSource) string {
	lang := languageOrOS(config.Language)
	checkbox := func(key, kind, label string) configview.Field {
		return configview.Field{Key: key, Kind: configview.FieldCheckbox, Label: tr(lang, label), Checked: config.includes(kind)}
	}
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_ARCHIVES"), Value: configview.Count(stats.ArchiveCount)},
			{Label: tr(lang, "STAT_TWEETS"), Value: configview.Count(stats.Counts[kindTweet])},
			{Label: tr(lang, "STAT_LIKES"), Value: configview.Count(stats.Counts[kindLike])},
			{Label: tr(lang, "STAT_GROK"), Value: configview.Count(stats.Counts[kindGrok])},
			{Label: tr(lang, "STAT_DMS"), Value: configview.Count(stats.Counts[kindDM])},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.MissingPatterns(lang, src.Missing),
			sourceProblemsNotice(lang, stats.SourceProblems),
			configview.ErrorNotice(tr(lang, "NOTICE_SCAN_ERROR"), stats.BuildError),
			countNotice(lang, "NOTICE_UNDATED_LIKES", stats.UndatedLikes),
			countNotice(lang, "NOTICE_TRIMMED_LIKES", stats.TrimmedLikes),
		},
		Patterns: config.Patterns,
		Expanded: &configview.Expanded{Dirs: src.Dirs, Files: src.Files},
		Form: &configview.Form{Fields: []configview.Field{
			{Key: configKeySourceDirs, Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"), Value: strings.Join(config.ConfiguredSourceDirs, "\n")},
			checkbox(configKeyIncludeLikes, kindLike, "FORM_INCLUDE_LIKES_LABEL"),
			checkbox(configKeyIncludeGrok, kindGrok, "FORM_INCLUDE_GROK_LABEL"),
			checkbox(configKeyIncludeDirectMessages, kindDM, "FORM_INCLUDE_DMS_LABEL"),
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
	if total := stats.total(); total > 0 {
		page.Status = &configview.Status{
			Loaded:   true,
			Headline: tr(lang, "STATUS_LOADED", "count", configview.Count(total)),
			Lines:    []string{tr(lang, "STATUS_LOADED_UPDATE_HINT")},
		}
	} else {
		page.Status = &configview.Status{
			Headline: tr(lang, "STATUS_NOT_LOADED"),
			Lines:    []string{tr(lang, "STATUS_NOT_LOADED_HINT"), tr(lang, "STATUS_EXPORT_STEPS_HEADING")},
			Steps:    []string{tr(lang, "EXPORT_STEP_REQUEST"), tr(lang, "EXPORT_STEP_WAIT"), tr(lang, "EXPORT_STEP_PLACE")},
		}
	}
	return configview.Render(page)
}

// countNotice は count が1以上のときだけ出す警告。
func countNotice(lang, key string, count int) configview.Notice {
	if count <= 0 {
		return configview.Notice{}
	}
	return configview.Notice{Text: tr(lang, key, "count", configview.Count(count))}
}

// sourceProblemsNotice はスキャンで見つかった問題を警告にする。0件なら空。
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
