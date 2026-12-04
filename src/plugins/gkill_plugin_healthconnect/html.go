package main

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/configview"
)

// renderConfigHTML は設定画面の HTML を返す。
//
// 描画は SDK の configview が1か所で行う（ADR-0316）。ここではこのプラグイン固有の文言と統計を
// configview.Page へ写すだけ。設定の保存は gkill 本体の設定ダイアログが postMessage で肩代わりする
// （欄のキーは PostConfig が読むキーと同じ）。
func renderConfigHTML(pluginDir string, config pluginConfig, stats cacheStats) string {
	page := configview.Page{
		Title: "ヘルスコネクト プラグイン",
		Intro: "Android のヘルスコネクトの書き出し（**ヘルスコネクト.zip**）を読みます。" +
			"ヘルスコネクトの設定の「データの書き出し」で作った ZIP を、展開せずそのまま取り込み元のフォルダに置いてください。" +
			"同じ時間帯に複数のアプリが書いた歩数などは、ヘルスコネクトの優先順位で1つだけ採ります（優先順位に載っていないアプリの値は数えません）。",
		// 取り込みの進捗。バックグラウンドで作っているので、ここでしか見えない。
		Progress: configview.Progress{
			State: stats.BuildState, Done: stats.BuildDone, Total: stats.BuildTotal, Unit: "書き出し",
			Note: "書き出し1つにつき数十秒〜数分かかります。新しい書き出しから順に取り込み、取り込んだものから表示されます。",
		},
		Stats: []configview.Row{
			{Label: "書き出し", Value: configview.Count(len(stats.Snapshots))},
			{Label: "日数", Value: configview.Count(stats.DayCount)},
			{Label: "記録数", Value: configview.Count(stats.RecordCount)},
			{Label: "数値の記録", Value: configview.Count(stats.KCCount)},
			{Label: "時間帯の記録（睡眠・運動）", Value: configview.Count(stats.TimeIsCount)},
			{Label: "最終スキャン", Value: configview.FormatUnix(stats.LastScanUnix)},
			{Label: "キャッシュDB", Value: sdk.CacheDBPath(pluginDir), Code: true},
		},
		Notices: []configview.Notice{
			configview.ErrorNotice("取り込み時のエラー:", stats.BuildError),
			configview.MissingPatterns(config.Source.Missing),
			sourceProblemsNotice(stats.Problems),
			snapshotErrorsNotice(stats.Snapshots),
			snapshotNotesNotice(stats.Snapshots),
		},
		Sections: []configview.Section{
			snapshotsSection(stats.Snapshots),
			seriesRegistrySection(),
		},
		Form: &configview.Form{Fields: []configview.Field{
			{Key: configKeySourceDirs, Label: "取り込み元（1行に1つ。ZIPを置いたフォルダ、またはZIPそのもの。ワイルドカードも可）",
				Value: strings.Join(config.Patterns, "\n")},
		}},
		ConfigFile: &configview.ConfigFile{
			Path:   filepath.Join(pluginDir, "config.json"),
			Sample: configview.SampleJSON(defaultConfig()),
		},
	}
	return configview.Render(page)
}

// sourceProblemsNotice は走査で見つかった問題を警告にする。0件なら空。
func sourceProblemsNotice(problems []sourceProblemRow) configview.Notice {
	if len(problems) == 0 {
		return configview.Notice{}
	}
	n := configview.Notice{Title: "走査で見つかった問題:"}
	for _, problem := range problems {
		n.Items = append(n.Items, configview.Item{Code: problem.Path, Text: problem.Message})
	}
	return n
}

// snapshotErrorsNotice は読めなかった書き出しの警告。0件なら空。
func snapshotErrorsNotice(snapshots []snapshotStat) configview.Notice {
	n := configview.Notice{
		Title: "読めなかった書き出し:",
		Text:  "設定を保存すると、もう一度読みます（5分ごとの見回りでは読み直しません）。",
	}
	for _, snapshot := range snapshots {
		if snapshot.State == snapshotError {
			n.Items = append(n.Items, configview.Item{Code: snapshot.Path, Text: snapshot.Error})
		}
	}
	if len(n.Items) == 0 {
		return configview.Notice{}
	}
	return n
}

// snapshotNotesNotice は読めなかった列などの注記。0件なら空。
func snapshotNotesNotice(snapshots []snapshotStat) configview.Notice {
	n := configview.Notice{
		Title: "書き出しの注記:",
		Text:  "ヘルスコネクトの版によって表や列が違うことがあります。下の列が無かったので、その値だけ読んでいません。",
	}
	seen := map[string]bool{}
	for _, snapshot := range snapshots {
		for note := range strings.SplitSeq(snapshot.Notes, "\n") {
			if note == "" || seen[note] {
				continue
			}
			seen[note] = true
			n.Items = append(n.Items, configview.Item{Text: note})
		}
	}
	if len(n.Items) == 0 {
		return configview.Notice{}
	}
	return n
}

// snapshotsSection は取り込み元の書き出しの表。
func snapshotsSection(snapshots []snapshotStat) configview.Section {
	section := configview.Section{
		Title: "取り込み元の書き出し",
		Empty: "書き出しがまだ見つかっていません。取り込み元のフォルダにヘルスコネクトの ZIP を展開せずそのまま置いてください。",
		Table: &configview.Table{Header: []string{"採用順", "ZIP", "書き出し日時", "状態", "日数（使用中 / 全体）"}},
	}
	for _, snapshot := range snapshots {
		label := "最新"
		if snapshot.Rank != 0 {
			label = fmt.Sprintf("%d 番目", snapshot.Rank+1)
		}
		path := snapshot.Path
		if snapshot.SourceCount > 1 {
			path = fmt.Sprintf("%s（ほか同じ中身 %d か所）", path, snapshot.SourceCount-1)
		}
		section.Table.Rows = append(section.Table.Rows, []string{
			label, path, configview.FormatUnix(snapshot.EntryMtimeUnix), snapshotStateLabel(snapshot),
			configview.Count(snapshot.ActiveDays) + " / " + configview.Count(snapshot.DayCount),
		})
	}
	if len(snapshots) != 0 {
		section.Note = "書き出しは毎回データ全体を含みます。同じ日の値は一番新しい書き出しのものだけを使い、合算しません。" +
			"新しい書き出しに無い日（アプリ側で消えたデータなど）だけ、古い書き出しの値を使います。"
	}
	return section
}

// snapshotStateLabel は書き出しの状態の表示名。
func snapshotStateLabel(snapshot snapshotStat) string {
	switch snapshot.State {
	case snapshotPending:
		return "未取り込み"
	case snapshotError:
		return "読めませんでした"
	case snapshotIngested:
		if snapshot.Pruned {
			return "取り込み済み（重なる日は新しい書き出しを使用）"
		}
		return "取り込み済み"
	}
	return snapshot.State
}

// seriesRegistrySection は記録の名前の一覧（折りたたみ）。推移グラフの名前の参照先。
func seriesRegistrySection() configview.Section {
	section := configview.Section{
		Title:     fmt.Sprintf("記録の名前 (%d件)", len(seriesRegistry)+len(measureRegistry)+len(timeIsTitleExamples)),
		Collapsed: true,
		Max:       -1,
		Table:     &configview.Table{Header: []string{"名前", "種類", "集計"}},
	}
	for _, def := range seriesRegistry {
		section.Table.Rows = append(section.Table.Rows, []string{def.Title, "日別の数値", def.How})
	}
	for _, def := range measureRegistry {
		section.Table.Rows = append(section.Table.Rows, []string{def.Title, "測定ごとの数値", "測定1回につき1件（違うアプリの同じ測定は1件にまとめる）"})
	}
	for _, title := range timeIsTitleExamples {
		section.Table.Rows = append(section.Table.Rows, []string{title, "時間帯", "セッション1つにつき1件（重なったセッションは優先順位で1つにまとめる）"})
	}
	section.Note = "運動の時間帯の名前は運動の種類ごとに変わります（上は例）。"
	return section
}
