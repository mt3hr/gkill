package main

import (
	"embed"
	"strconv"
	"strings"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 訳は locales/<言語>.json（gkill 本体の src/locales と同じ形）。7言語そろっていることは i18n_test.go が見る。
//
// このプラグインは訳した値をキャッシュに埋め込まない。キャッシュ（record.title / record.search_text /
// item.title）には今までどおり日本語の名前（canonicalLanguage の名前）を入れ、それを言語に依らないキーとして使い、
// Kyou を作るとき（読み出し時）に表示の言語へ訳す。言語を変えても ZIP の中の SQLite を展開し直さずに済み、
// 既存のキャッシュもそのまま使える。
//
// **日本語の名前は変えないこと。** KC のタイトルは推移グラフ（Dnote）の集計のキーで、利用者の設定が
// 「…(ヘルスコネクト)」の名前で絞っている。1文字でも変わると集計がエラーを出さずに0になる。さらに日本語の名前は
// キャッシュの中のキーでもあるので、変えると既存のキャッシュの記録が訳されなくなる（i18n_test.go が確かめる）。
//
//go:embed locales/*.json
var localeFiles embed.FS

var catalog = sdk.MustLoadCatalog(localeFiles, "locales")

// canonicalLanguage はキャッシュに入れる名前の言語。タグもこの言語の名前から作る（タグは訳さない）。
const canonicalLanguage = "ja"

// tr は key の訳を lang で返す。params は名前と値の組で、{name} に差し込む。
func tr(lang, key string, params ...any) string {
	return catalog.T(lang, key, params...)
}

// titleOf は指標の名前（単位込み）に「(ヘルスコネクト)」のサフィックスを付けた記録の名前。
// サフィックスは Fitbit プラグインの同じ指標と推移グラフで混ざらないようにするためのもので、どの言語でも付ける。
func titleOf(lang, name string) string {
	return tr(lang, "TITLE_FORMAT", "name", name)
}

// titleSuffixOf は記録の名前のサフィックス（ja なら「(ヘルスコネクト)」、en なら「 (Health Connect)」）。
func titleSuffixOf(lang string) string {
	return titleOf(lang, "")
}

// titleSuffix はキャッシュに入る名前のサフィックス。
var titleSuffix = titleSuffixOf(canonicalLanguage)

// exerciseNameKey は運動の種類の名前のキー。
func exerciseNameKey(exerciseType int) string {
	return "EXERCISE_" + strconv.Itoa(exerciseType)
}

// exerciseTypeName は運動の種類の名前。未対応の値は番号付きの名前にする（新しい種類が足されても捨てない）。
func exerciseTypeName(lang string, exerciseType int) string {
	if key := exerciseNameKey(exerciseType); catalog.Has(key) {
		return tr(lang, key)
	}
	return tr(lang, "EXERCISE_UNKNOWN", "type", exerciseType)
}

// exerciseTitleIn は運動の TimeIs の名前。
func exerciseTitleIn(lang string, exerciseType int) string {
	return titleOf(lang, exerciseTypeName(lang, exerciseType))
}

// exerciseTimeIsTitle はキャッシュに入れる運動の TimeIs の名前。
func exerciseTimeIsTitle(exerciseType int) string {
	return exerciseTitleIn(canonicalLanguage, exerciseType)
}

// exerciseSearchLabel は運動のセッションを語で引くときの見出し（「運動 ウォーキング」）。
func exerciseSearchLabel(lang string, exerciseType int) string {
	return tr(lang, "SEARCH_LABEL_EXERCISE") + " " + exerciseTypeName(lang, exerciseType)
}

// sleepSearchLabel は睡眠のセッションを語で引くときの見出し（「睡眠」）。
func sleepSearchLabel(lang string) string {
	return tr(lang, "SESSION_SLEEP")
}

// sleepTitleIn は睡眠の TimeIs の名前。
func sleepTitleIn(lang string) string {
	return titleOf(lang, tr(lang, "SESSION_SLEEP"))
}

// sleepTimeIsTitle はキャッシュに入れる睡眠の TimeIs の名前。
var sleepTimeIsTitle = sleepTitleIn(canonicalLanguage)

// knownExerciseTypes は名前の訳がある運動の種類の数（0 から順に）。
var knownExerciseTypes = func() int {
	n := 0
	for catalog.Has(exerciseNameKey(n)) {
		n++
	}
	return n
}()

// titleInfo はキャッシュに入った名前1つから、表示の言語の名前と語の検索の見出しを作る。
type titleInfo struct {
	// title は lang での記録の名前。
	title func(lang string) string
	// searchLabel はセッションの語の検索の見出し（キャッシュの search_text では名前の直後に入っている）。KC では nil。
	searchLabel func(lang string) string
}

// titleInfos はキャッシュに入る名前（日本語）から titleInfo を引く。
var titleInfos = func() map[string]titleInfo {
	m := map[string]titleInfo{}
	for _, def := range seriesRegistry {
		m[def.Title] = titleInfo{title: def.titleIn}
	}
	for _, def := range measureRegistry {
		m[def.Title] = titleInfo{title: def.titleIn}
	}
	m[sleepTimeIsTitle] = titleInfo{title: sleepTitleIn, searchLabel: sleepSearchLabel}
	for exerciseType := range knownExerciseTypes {
		m[exerciseTimeIsTitle(exerciseType)] = exerciseTitleInfo(exerciseType)
	}
	return m
}()

func exerciseTitleInfo(exerciseType int) titleInfo {
	return titleInfo{
		title:       func(lang string) string { return exerciseTitleIn(lang, exerciseType) },
		searchLabel: func(lang string) string { return exerciseSearchLabel(lang, exerciseType) },
	}
}

// titleInfoOf はキャッシュに入った名前の titleInfo。未対応の運動の種類（「運動(種類999)(ヘルスコネクト)」）は番号を読み取る。
func titleInfoOf(canonicalTitle string) (titleInfo, bool) {
	if info, ok := titleInfos[canonicalTitle]; ok {
		return info, true
	}
	name, ok := strings.CutSuffix(canonicalTitle, titleSuffix)
	if !ok {
		return titleInfo{}, false
	}
	template := tr(canonicalLanguage, "EXERCISE_UNKNOWN")
	prefix, suffix, ok := strings.Cut(template, "{type}")
	if !ok {
		return titleInfo{}, false
	}
	number, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return titleInfo{}, false
	}
	number, ok = strings.CutSuffix(number, suffix)
	if !ok {
		return titleInfo{}, false
	}
	exerciseType, err := strconv.Atoi(number)
	if err != nil {
		return titleInfo{}, false
	}
	return exerciseTitleInfo(exerciseType), true
}

// localizedTitle はキャッシュに入った名前を lang の名前にする。未対応の名前はそのまま返す。
func localizedTitle(lang string, canonicalTitle string) string {
	if lang == canonicalLanguage {
		return canonicalTitle
	}
	if info, ok := titleInfoOf(canonicalTitle); ok {
		return info.title(lang)
	}
	return canonicalTitle
}

// localizedSearchText は語の検索の対象にするテキストを lang にする。
//
// キャッシュの search_text は「<日本語の名前> <セッションなら日本語の見出し> <言語に依らない部分…>」の形
// （cache.go の foldSeries / recordsOfItem）。先頭の日本語の名前と見出しを lang のものに置き換える。
// 日本語のときはキャッシュの値そのまま（今までの検索対象と1文字も変えない）。
func localizedSearchText(lang string, row recordRow) string {
	if lang == canonicalLanguage {
		return row.SearchText
	}
	info, ok := titleInfoOf(row.Title)
	if !ok {
		return row.SearchText
	}
	rest, found := strings.CutPrefix(row.SearchText, row.Title)
	if !found {
		// 形が想定と違う。訳した名前を足して、どちらの名前でも引けるようにしておく
		return info.title(lang) + " " + row.SearchText
	}
	parts := []string{info.title(lang)}
	if info.searchLabel != nil {
		if trimmed, ok := strings.CutPrefix(rest, " "+info.searchLabel(canonicalLanguage)); ok {
			rest = trimmed
		}
		parts = append(parts, info.searchLabel(lang))
	}
	return strings.Join(parts, " ") + rest
}

// localizedNote は書き出しの注記を lang にする。注記は列の一覧（言語に依らない）で保存してある。
// 前のバージョンが日本語の文で保存したもの（「列がありません: …」）は、その文を外してから訳す。
func localizedNote(lang string, note string) string {
	columns := strings.TrimPrefix(note, tr(canonicalLanguage, "NOTE_MISSING_COLUMNS", "columns", ""))
	return tr(lang, "NOTE_MISSING_COLUMNS", "columns", columns)
}

// localizedSnapshotError は読めなかった書き出しのエラーを lang にする。errNotSQLite だけはこのプラグインの文なので訳す
// （ほかは Go の標準ライブラリなどの英語のエラー）。
func localizedSnapshotError(lang string, message string) string {
	return strings.ReplaceAll(message, errNotSQLite.Error(), tr(lang, "ERROR_NOT_SQLITE"))
}
