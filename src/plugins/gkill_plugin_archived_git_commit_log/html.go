package main

import (
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// maxShownRepos は設定画面に並べるリポジトリの最大件数。
const maxShownRepos = 100

// renderConfigHTML は設定画面のHTMLを返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここでは zip の Git リポジトリ固有の文言と統計を
// configview.Page へ変換するだけで、head・保存スクリプト・進捗・一覧の体裁は持たない。
// 文言は config.Language（config.json の language、無ければ OS の言語）で出す。
//
// キャッシュの状態(cache_meta と repo 表)しか読まない。ここで zip を開いてはいけない ――
// この画面は IsAlive(5秒)と同じスロットに並ぶので、スキャンすると強制終了される。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats) string {
	lang := config.Language
	patterns := config.Patterns
	page := configview.Page{
		Lang:  lang,
		Title: tr(lang, "CONFIG_TITLE"),
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: tr(lang, "PROGRESS_UNIT_REPOS"),
		},
		Stats: []configview.Row{
			{Label: tr(lang, "STAT_TARGET_REPOS"), Value: configview.Count(stats.TargetRepoCount)},
			{Label: tr(lang, "STAT_INGESTED_REPOS"), Value: configview.Count(stats.RepoCount)},
			{Label: tr(lang, "STAT_REP_NAMES"), Value: configview.Count(stats.RepNameCount)},
			{Label: tr(lang, "STAT_COMMITS"), Value: configview.Count(stats.CommitCount)},
			{Label: tr(lang, "STAT_LAST_SCAN"), Value: configview.FormatTime(stats.LastScan)},
			{Label: tr(lang, "STAT_CACHE_DB"), Value: stats.CacheDBPath, Code: true},
		},
		Patterns: patterns,
		Form: &configview.Form{Fields: []configview.Field{
			{
				Key:   configKeySourceDirs,
				Label: tr(lang, "FORM_SOURCE_DIRS_LABEL"),
				Value: strings.Join(config.ConfiguredSourceDirs, "\n"),
				Rows:  6,
			},
			configview.LanguageField(lang, config.ConfiguredLanguage),
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfigIn(lang)),
			Notes: []string{configview.SourceDirsNote(lang,
				tr(lang, "NOTE_MATCHED"),
				tr(lang, "NOTE_GIT_ONLY"),
				tr(lang, "NOTE_SAME_REPO"),
				tr(lang, "NOTE_MAX_GIT_DIR"),
			)},
		},
	}

	if stats.StatsErrorCount > 0 {
		page.Notices = append(page.Notices, configview.Notice{
			Title: tr(lang, "NOTICE_STATS_ERROR", "count", configview.Count(stats.StatsErrorCount)),
		})
	}
	if len(stats.SourceProblems) > 0 {
		n := configview.Notice{Title: tr(lang, "NOTICE_SOURCE_PROBLEMS")}
		for _, problem := range stats.SourceProblems {
			// 文はスキャンしたときの言語。言語を変えた直後（次の構築の前）は別の言語の文なので出さず、パスだけを出す
			text := problem.Message
			if stats.SourceProblemsLanguage != lang {
				text = ""
			}
			n.Items = append(n.Items, configview.Item{Code: problem.Path, Text: text})
		}
		page.Notices = append(page.Notices, n)
	}
	unreadable := configview.Notice{Title: tr(lang, "NOTICE_UNREADABLE_REPOS")}
	for _, repo := range stats.Repos {
		if repo.Note == "" {
			continue
		}
		unreadable.Items = append(unreadable.Items, configview.Item{Code: repo.ArchivePath + "!/" + repo.GitDir, Text: repo.Note})
	}
	if len(unreadable.Items) > 0 {
		page.Notices = append(page.Notices, unreadable)
	}
	page.Notices = append(page.Notices, configview.ErrorNotice(tr(lang, "NOTICE_BUILD_ERROR"), stats.BuildError))
	if stats.Err != nil {
		page.Notices = append(page.Notices, configview.ErrorNotice(tr(lang, "NOTICE_CACHE_OPEN_ERROR"), stats.Err.Error()))
	}

	if len(stats.Repos) > 0 {
		repos := configview.Section{
			Title: tr(lang, "SECTION_REPOS", "count", configview.Count(len(stats.Repos))),
			Max:   maxShownRepos,
		}
		for _, repo := range stats.Repos {
			repos.Items = append(repos.Items, configview.Item{
				Label: repo.RepName,
				Code:  repo.ArchivePath + "!/" + repo.GitDir,
				Text:  tr(lang, "REPO_COMMIT_COUNT", "count", configview.Count(repo.CommitCount)),
			})
		}
		page.Sections = append(page.Sections, repos)
	}

	if stats.CommitCount > 0 {
		page.Status = &configview.Status{
			Loaded: true,
			Headline: tr(lang, "STATUS_LOADED",
				"repos", configview.Count(stats.RepNameCount), "commits", configview.Count(stats.CommitCount)),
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
