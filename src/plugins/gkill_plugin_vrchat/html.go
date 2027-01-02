package main

import (
	"path/filepath"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは VRChat 固有の文言と統計を
// configview.Page へ変換するだけ。
//
// キャッシュの状態(cache_meta)しか読まない。ここでファイルをスキャンしてはいけない ――
// この画面は IsAlive(5秒)と同じスロットに並ぶので、スキャンすると強制終了される。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats, src sdk.ExpandedSource) string {
	lang := config.Language
	patterns := config.Patterns
	progress := configview.Progress{
		State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_FILES"),
	}
	if stats.BuildState == "folding" {
		progress.Total = 0 // 記録の作り直しはファイル数ではなく起動の数で進む
		progress.Note = tr(lang, "PROGRESS_FOLDING_NOTE", "count", configview.Count(stats.DirtyCount))
	}

	page := configview.Page{
		Lang:     lang,
		Title:    tr(lang, "CONFIG_TITLE"),
		Progress: progress,
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TARGET_FILES"), Value: configview.Count(stats.TargetFileCount)},
			{Label: tr(lang, "STAT_INGESTED_FILES"), Value: configview.Count(stats.FileCount)},
			{Label: tr(lang, "STAT_SESSIONS"), Value: configview.Count(stats.SessionCount)},
			{Label: tr(lang, "STAT_WORLD_STAYS"), Value: configview.Count(stats.WorldCount)},
			{Label: tr(lang, "STAT_PLAYERS"), Value: configview.Count(stats.PlayerCount)},
			{Label: tr(lang, "STAT_AVATAR_CHANGES"), Value: configview.Count(stats.EventCount)},
			{Label: tr(lang, "STAT_VIDEOS"), Value: configview.Count(stats.VideoCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatTime(stats.LastScan)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: stats.CacheDBPath, Code: true},
		},
		Notices: []configview.Notice{
			configview.MissingPatterns(lang, stats.SourceProblems),
			configview.ErrorNotice(tr(lang, "NOTICE_BUILD_ERROR"), stats.BuildError),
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
				tr(lang, "NOTE_LARGEST_FILE"),
			)},
		},
	}

	if stats.DroppedLines > 0 {
		page.Notices = append(page.Notices, configview.Notice{
			Title: tr(lang, "NOTICE_DROPPED_TITLE", "count", configview.Count(stats.DroppedLines)),
			Text:  tr(lang, "NOTICE_DROPPED_TEXT"),
		})
	}
	if stats.Err != nil {
		page.Notices = append(page.Notices, configview.ErrorNotice(tr(lang, "NOTICE_CACHE_OPEN_ERROR"), stats.Err.Error()))
	}

	page.Stats = append(page.Stats, configview.ArchiveRows(lang, pluginDir, stats.ArchiveFiles, stats.ArchiveSubstituted)...)

	if stats.RecordCount > 0 {
		page.Status = &configview.Status{
			Loaded:   true,
			Headline: tr(lang, "STATUS_LOADED", "count", configview.Count(stats.RecordCount)),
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
