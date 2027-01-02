package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面の HTML を返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここではこのプラグイン固有の文言と統計を
// configview.Page へ変換するだけ。設定の保存は gkill 本体の設定ダイアログが postMessage で代わりに行う
// （欄のキーは PostConfig が読むキーと同じ）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats) string {
	lang := config.Language
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Intro: tr(lang, "CONFIG_INTRO", "zip", tr(lang, "HC_ZIP_NAME")),
		// 取り込みの進捗。バックグラウンドで作っているので、ここでしか見えない。
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_EXPORTS"),
			Note: tr(lang, "PROGRESS_NOTE"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_EXPORTS"), Value: configview.Count(len(stats.Snapshots))},
			{Label: tr(lang, "STAT_DAYS"), Value: configview.Count(stats.DayCount)},
			{Label: tr(lang, "STAT_RECORDS"), Value: configview.Count(stats.RecordCount)},
			{Label: tr(lang, "STAT_KC"), Value: configview.Count(stats.KCCount)},
			{Label: tr(lang, "STAT_TIMEIS"), Value: configview.Count(stats.TimeIsCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.ErrorNotice(tr(lang, "NOTICE_BUILD_ERROR"), stats.BuildError),
			configview.MissingPatterns(lang, sdk.ExpandSourcePatterns(config.Patterns).Missing),
			sourceProblemsNotice(lang, stats.Problems),
			snapshotErrorsNotice(lang, stats.Snapshots),
			snapshotNotesNotice(lang, stats.Snapshots),
		},
		Sections: []configview.Section{
			snapshotsSection(lang, stats.Snapshots),
			seriesRegistrySection(lang),
		},
		Patterns: config.Patterns,
		Form: &configview.Form{Fields: []configview.Field{
			{Key: configKeySourceDirs, Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n")},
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
// 問題の文は SDK が構築のときの言語で作ったもの（言語が変わっていれば GetConfigHTML が作り直しを促す）。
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

// snapshotErrorsNotice は読めなかった書き出しの警告。0件なら空。
func snapshotErrorsNotice(lang string, snapshots []snapshotStat) configview.Notice {
	n := configview.Notice{
		Title: tr(lang, "NOTICE_SNAPSHOT_ERRORS_TITLE"),
		Text:  tr(lang, "NOTICE_SNAPSHOT_ERRORS_TEXT"),
	}
	for _, snapshot := range snapshots {
		if snapshot.State == snapshotError {
			n.Items = append(n.Items, configview.Item{Code: snapshot.Path, Text: localizedSnapshotError(lang, snapshot.Error)})
		}
	}
	if len(n.Items) == 0 {
		return configview.Notice{}
	}
	return n
}

// snapshotNotesNotice は読めなかった列などの注記。0件なら空。
func snapshotNotesNotice(lang string, snapshots []snapshotStat) configview.Notice {
	n := configview.Notice{
		Title: tr(lang, "NOTICE_NOTES_TITLE"),
		Text:  tr(lang, "NOTICE_NOTES_TEXT"),
	}
	seen := map[string]bool{}
	for _, snapshot := range snapshots {
		for note := range strings.SplitSeq(snapshot.Notes, "\n") {
			if note == "" {
				continue
			}
			text := localizedNote(lang, note)
			if seen[text] {
				continue
			}
			seen[text] = true
			n.Items = append(n.Items, configview.Item{Text: text})
		}
	}
	if len(n.Items) == 0 {
		return configview.Notice{}
	}
	return n
}

// snapshotsSection は取り込み元の書き出しの表。
func snapshotsSection(lang string, snapshots []snapshotStat) configview.Section {
	section := configview.Section{
		Title: tr(lang, "SECTION_SNAPSHOTS_TITLE"),
		Empty: tr(lang, "SECTION_SNAPSHOTS_EMPTY"),
		Table: &configview.Table{Header: []string{
			tr(lang, "HEADER_RANK"), "ZIP", tr(lang, "HEADER_EXPORTED_AT"), tr(lang, "HEADER_STATE"), tr(lang, "HEADER_DAYS"),
		}},
	}
	for _, snapshot := range snapshots {
		label := tr(lang, "RANK_LATEST")
		if snapshot.Rank != 0 {
			label = tr(lang, "RANK_NTH", "rank", snapshot.Rank+1)
		}
		path := snapshot.Path
		if snapshot.SourceCount > 1 {
			path = tr(lang, "PATH_WITH_DUPLICATES", "path", path, "count", snapshot.SourceCount-1)
		}
		section.Table.Rows = append(section.Table.Rows, []string{
			label, path, configview.FormatUnix(snapshot.EntryMtimeUnix), snapshotStateLabel(lang, snapshot),
			configview.Count(snapshot.ActiveDays) + " / " + configview.Count(snapshot.DayCount),
		})
	}
	if len(snapshots) != 0 {
		section.Note = tr(lang, "SECTION_SNAPSHOTS_NOTE")
	}
	return section
}

// snapshotStateLabel は書き出しの状態の表示名。
func snapshotStateLabel(lang string, snapshot snapshotStat) string {
	switch snapshot.State {
	case snapshotPending:
		return tr(lang, "STATE_PENDING")
	case snapshotError:
		return tr(lang, "STATE_ERROR")
	case snapshotIngested:
		if snapshot.Pruned {
			return tr(lang, "STATE_INGESTED_PRUNED")
		}
		return tr(lang, "STATE_INGESTED")
	}
	return snapshot.State
}

// seriesRegistrySection は記録の名前の一覧（折りたたみ）。推移グラフの名前の参照先なので、表示の言語の名前を出す。
func seriesRegistrySection(lang string) configview.Section {
	section := configview.Section{
		Title:     tr(lang, "SECTION_TITLES_TITLE", "count", len(seriesRegistry)+len(measureRegistry)+len(timeIsExampleTitles)),
		Collapsed: true,
		Max:       -1,
		Table:     &configview.Table{Header: []string{tr(lang, "HEADER_NAME"), tr(lang, "HEADER_KIND"), tr(lang, "HEADER_HOW")}},
	}
	for _, def := range seriesRegistry {
		section.Table.Rows = append(section.Table.Rows, []string{def.titleIn(lang), tr(lang, "KIND_DAILY"), def.howIn(lang)})
	}
	for _, def := range measureRegistry {
		section.Table.Rows = append(section.Table.Rows, []string{def.titleIn(lang), tr(lang, "KIND_MEASUREMENT"), tr(lang, "HOW_MEASUREMENT")})
	}
	for _, title := range timeIsExampleTitles {
		section.Table.Rows = append(section.Table.Rows, []string{title(lang), tr(lang, "KIND_SESSION"), tr(lang, "HOW_SESSION")})
	}
	section.Note = tr(lang, "SECTION_TITLES_NOTE")
	return section
}
