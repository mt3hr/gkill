package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは Claude Code 固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・進捗・一覧の体裁は持たない。
// 設定の保存は gkill 本体の設定ダイアログが postMessage で代わりに行い、config.json を直接編集する経路も残る。
// 文言は config.Language で訳す（locales/）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats, src expandedSource) string {
	lang := config.Language
	patterns := config.Patterns
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_SESSIONS"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TARGET_FILES"), Value: configview.Count(stats.FileCount)},
			{Label: tr(lang, "STAT_KYOU_COUNT"), Value: configview.Count(stats.MessageCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.MissingPatterns(lang, src.Missing),
			configview.ErrorNotice(tr(lang, "NOTICE_SCAN_ERROR"), stats.LastScanError),
			configview.ArchiveErrorNotice(lang, stats.ArchiveError),
		},
		Patterns: patterns,
		Expanded: &configview.Expanded{Dirs: src.Dirs, Files: src.Files},
		Form: &configview.Form{Fields: []configview.Field{
			{
				Key:   configKeySourceDirs,
				Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n"),
			},
			configview.ArchiveSourcesField(lang, config.ArchiveSources),
			configview.LanguageField(lang, config.ConfiguredLanguage),
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfigIn(lang)),
			Notes: []string{configview.SourceDirsNote(lang,
				tr(lang, "NOTE_MATCHED"),
				tr(lang, "NOTE_DEFAULT_DIR", "dir", strings.Join(defaultSourceDirs(), ", ")),
			)},
		},
	}

	page.Stats = append(page.Stats, configview.ArchiveRows(lang, pluginDir, stats.ArchiveFiles, stats.ArchiveSubstituted)...)

	if stats.MessageCount > 0 {
		page.Status = &configview.Status{
			Loaded:   true,
			Headline: tr(lang, "STATUS_LOADED", "count", configview.Count(stats.MessageCount)),
		}
	} else {
		page.Status = &configview.Status{
			Headline: tr(lang, "STATUS_NOT_LOADED"),
			Lines: []string{
				tr(lang, "STATUS_NOT_LOADED_HINT_SOURCE"),
				tr(lang, "STATUS_NOT_LOADED_HINT_BACKGROUND"),
			},
		}
	}
	return configview.Render(page)
}
