package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは Antigravity 固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・進捗・一覧の体裁は持たない。
// 統計はキャッシュから即答した値だけを渡す（ここでファイルをスキャンすると IsAlive の5秒を超える）。
// 文言は config.Language（config.json の language、無ければ OS の言語）で出す。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats, src sdk.ExpandedSource) string {
	lang := languageOrOS(config.Language)
	patterns := config.Patterns
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_CONVERSATIONS"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TARGET_FILES"), Value: configview.Count(stats.FileCount)},
			{Label: tr(lang, "STAT_CONVERSATIONS"), Value: configview.Count(stats.ConversationCount)},
			{Label: tr(lang, "STAT_KYOU"), Value: configview.Count(stats.KyouCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatTime(stats.LastScan)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: stats.CacheDBPath, Code: true},
		},
		Notices: []configview.Notice{
			configview.MissingPatterns(lang, src.Missing),
			missingConversationIDNotice(lang, stats.MissingIDFiles),
			shadowedNotice(lang, stats.ShadowedCount),
			droppedLinesNotice(lang, stats.DroppedLines),
			configview.ErrorNotice(tr(lang, "NOTICE_BUILD_ERROR"), stats.BuildError),
			configview.ErrorNotice(tr(lang, "NOTICE_CACHE_OPEN_ERROR"), errorTextOf(stats.Err)),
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
				tr(lang, "NOTE_READ_FILES", "transcript", transcriptFileName, "summaries", summariesFileName),
				tr(lang, "NOTE_COPIES", "truncated", truncatedTranscriptFileName),
				tr(lang, "NOTE_DEFAULT", "dir", strings.Join(defaultSourceDirs(), ", ")),
			)},
		},
	}

	page.Stats = append(page.Stats, configview.ArchiveRows(lang, pluginDir, stats.ArchiveFiles, stats.ArchiveSubstituted)...)

	if stats.KyouCount > 0 {
		page.Status = &configview.Status{
			Loaded:   true,
			Headline: tr(lang, "STATUS_LOADED", "count", configview.Count(stats.KyouCount)),
		}
	} else {
		page.Status = &configview.Status{
			Headline: tr(lang, "STATUS_NOT_LOADED"),
			Lines: []string{
				tr(lang, "STATUS_NOT_LOADED_HINT_SOURCE"),
				tr(lang, "STATUS_NOT_LOADED_HINT_ID_FOLDER", "transcript", transcriptFileName),
				tr(lang, "STATUS_NOT_LOADED_HINT_BACKGROUND"),
			},
		}
	}
	return configview.Render(page)
}

// missingConversationIDNotice は会話IDのフォルダに入っていないため読まなかったファイルを並べる。
func missingConversationIDNotice(lang string, paths []string) configview.Notice {
	if len(paths) == 0 {
		return configview.Notice{}
	}
	items := make([]configview.Item, 0, len(paths))
	for _, path := range paths {
		items = append(items, configview.Item{Code: path})
	}
	return configview.Notice{
		Title: tr(lang, "NOTICE_MISSING_ID_TITLE"),
		Text:  tr(lang, "NOTICE_MISSING_ID_TEXT", "transcript", transcriptFileName),
		Items: items,
	}
}

// shadowedNotice は同じ会話が複数の場所にあって使わなかった件数を出す。
func shadowedNotice(lang string, count int) configview.Notice {
	if count == 0 {
		return configview.Notice{}
	}
	return configview.Notice{
		Title: tr(lang, "NOTICE_SHADOWED_TITLE", "count", configview.Count(count)),
		Text:  tr(lang, "NOTICE_SHADOWED_TEXT"),
	}
}

// droppedLinesNotice は読めなかった行の数を出す。
func droppedLinesNotice(lang string, count int) configview.Notice {
	if count == 0 {
		return configview.Notice{}
	}
	return configview.Notice{
		Title: tr(lang, "NOTICE_DROPPED_TITLE", "count", configview.Count(count)),
		Text:  tr(lang, "NOTICE_DROPPED_TEXT"),
	}
}

func errorTextOf(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
