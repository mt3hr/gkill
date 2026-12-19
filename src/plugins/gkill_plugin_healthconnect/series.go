package main

import (
	"math"
	"slices"
	"strconv"
)

// registryVersion は下の表（名前・単位の換算・桁）のバージョン。変えると全日を再集計する（取り込み直しはしない）。
// キャッシュにはヘルスコネクトの単位のまま値を持っているので、換算や桁を変えても書き出しを読み直す必要は無い。
const registryVersion = "1"

// seriesDef は日別の数値記録（KC）1系列の定義。
//
// **Title（日本語の名前）は後から変えられない。** 推移グラフ（Dnote）は KC の Title でまとまりを作るので、変えると
// 過去の記録と別の線になる。単位は [ ] に入れ、末尾は必ず「(ヘルスコネクト)」にする
// （Fitbit プラグインの同じ指標と混ざらないように）。名前は locales/<言語>.json の NameKey にあり、
// 表示の言語の名前は Kyou を作るときに titleIn で訳す（キャッシュには日本語の名前を入れる。i18n.go）。
type seriesDef struct {
	Key string
	// NameKey は名前（単位込み、サフィックスなし）の訳のキー。
	NameKey string
	// Title はキャッシュに入れる日本語の名前（newSeriesDefs が NameKey から作る）。
	Title string
	// Scale はヘルスコネクトの単位から表示の単位への倍率（距離 m → km、エネルギー cal → kcal）。
	Scale float64
	// Decimals は丸める小数の桁。
	Decimals int
	// HowKey は設定画面に出す集計方法の説明の訳のキー。
	HowKey string
	// Tag は rykv のタグ名（必須。訳さない）。Fitbit プラグインのタグと同じ書き方にする: 単位は付けず、日ごとに足すものは
	// 「(日計)」、日平均は「(日平均)」を末尾に付ける。Fitbit に同じ指標があればその名前（gkill_plugin_fitbit/metrics.go の
	// Title）そのものにして SameAsFitbit を立て、タグツリーで両方の記録をまとめて選べるようにする。
	// Title と違って推移グラフのキーではないので後から変えてよい（タグは検索のたびに作るので、キャッシュも作り直さない）。
	Tag string
	// SameAsFitbit は Tag が Fitbit プラグインの指標の名前と同じか（テストが Fitbit のソースと比べる）。
	SameAsFitbit bool
}

// titleIn は lang での記録の名前。
func (d seriesDef) titleIn(lang string) string {
	return titleOf(lang, tr(lang, d.NameKey))
}

// howIn は lang での集計方法の説明。
func (d seriesDef) howIn(lang string) string {
	return tr(lang, d.HowKey)
}

// newSeriesDefs は Title（キャッシュに入れる日本語の名前）を埋める。
func newSeriesDefs(defs []seriesDef) []seriesDef {
	for i := range defs {
		defs[i].Title = defs[i].titleIn(canonicalLanguage)
	}
	return defs
}

// 日別の系列のキー。キャッシュの series_key・KyouID の種に入るので変えない。
const (
	seriesSteps             = "steps"
	seriesDistance          = "distance"
	seriesTotalCalories     = "total_calories"
	seriesActiveCalories    = "active_calories"
	seriesFloors            = "floors"
	seriesElevation         = "elevation"
	seriesHeartRateAvg      = "heart_rate_avg"
	seriesHeartRateMin      = "heart_rate_min"
	seriesHeartRateMax      = "heart_rate_max"
	seriesRestingHeartRate  = "resting_heart_rate"
	seriesHRV               = "hrv_rmssd"
	seriesSleepMinutes      = "sleep_minutes"
	seriesSleepDeep         = "sleep_deep"
	seriesSleepLight        = "sleep_light"
	seriesSleepREM          = "sleep_rem"
	seriesSleepAwake        = "sleep_awake"
	seriesExerciseMinutes   = "exercise_minutes"
	seriesSkinTemperature   = "skin_temperature_delta"
	seriesIntensityModerate = "intensity_moderate"
	seriesIntensityVigorous = "intensity_vigorous"
)

// seriesRegistry は日別の系列の一覧。設定画面の一覧もこの順に並ぶ。
var seriesRegistry = newSeriesDefs([]seriesDef{
	{Key: seriesSteps, NameKey: "SERIES_STEPS", Scale: 1, Decimals: 0, HowKey: "HOW_PRIORITY", Tag: "歩数(日計)", SameAsFitbit: true},
	{Key: seriesDistance, NameKey: "SERIES_DISTANCE", Scale: 0.001, Decimals: 2, HowKey: "HOW_PRIORITY", Tag: "距離(日計)", SameAsFitbit: true},
	{Key: seriesTotalCalories, NameKey: "SERIES_TOTAL_CALORIES", Scale: 0.001, Decimals: 0, HowKey: "HOW_PRIORITY", Tag: "消費カロリー(日計)", SameAsFitbit: true},
	{Key: seriesActiveCalories, NameKey: "SERIES_ACTIVE_CALORIES", Scale: 0.001, Decimals: 0, HowKey: "HOW_PRIORITY", Tag: "活動カロリー(日計)", SameAsFitbit: true},
	{Key: seriesFloors, NameKey: "SERIES_FLOORS", Scale: 1, Decimals: 1, HowKey: "HOW_PRIORITY", Tag: "上った階数", SameAsFitbit: true},
	{Key: seriesElevation, NameKey: "SERIES_ELEVATION", Scale: 1, Decimals: 1, HowKey: "HOW_PRIORITY", Tag: "上昇高度", SameAsFitbit: true},
	{Key: seriesHeartRateAvg, NameKey: "SERIES_HEART_RATE_AVG", Scale: 1, Decimals: 0, HowKey: "HOW_MEAN_ALL_APPS", Tag: "心拍数(日平均)", SameAsFitbit: true},
	{Key: seriesHeartRateMin, NameKey: "SERIES_HEART_RATE_MIN", Scale: 1, Decimals: 0, HowKey: "HOW_MIN_ALL_APPS", Tag: "心拍数(最小)", SameAsFitbit: true},
	{Key: seriesHeartRateMax, NameKey: "SERIES_HEART_RATE_MAX", Scale: 1, Decimals: 0, HowKey: "HOW_MAX_ALL_APPS", Tag: "心拍数(最大)", SameAsFitbit: true},
	{Key: seriesRestingHeartRate, NameKey: "SERIES_RESTING_HEART_RATE", Scale: 1, Decimals: 0, HowKey: "HOW_MEAN", Tag: "安静時心拍数", SameAsFitbit: true},
	{Key: seriesHRV, NameKey: "SERIES_HRV", Scale: 1, Decimals: 1, HowKey: "HOW_MEAN", Tag: "心拍変動(HRV)", SameAsFitbit: true},
	{Key: seriesSleepMinutes, NameKey: "SERIES_SLEEP_MINUTES", Scale: 1, Decimals: 0, HowKey: "HOW_WAKE_DAY_SUM_ASLEEP", Tag: "睡眠時間(日計)"},
	{Key: seriesSleepDeep, NameKey: "SERIES_SLEEP_DEEP", Scale: 1, Decimals: 0, HowKey: "HOW_WAKE_DAY_SUM", Tag: "深い睡眠(日計)"},
	{Key: seriesSleepLight, NameKey: "SERIES_SLEEP_LIGHT", Scale: 1, Decimals: 0, HowKey: "HOW_WAKE_DAY_SUM", Tag: "浅い睡眠(日計)"},
	{Key: seriesSleepREM, NameKey: "SERIES_SLEEP_REM", Scale: 1, Decimals: 0, HowKey: "HOW_WAKE_DAY_SUM", Tag: "レム睡眠(日計)"},
	{Key: seriesSleepAwake, NameKey: "SERIES_SLEEP_AWAKE", Scale: 1, Decimals: 0, HowKey: "HOW_WAKE_DAY_SUM", Tag: "睡眠中の覚醒(日計)"},
	{Key: seriesExerciseMinutes, NameKey: "SERIES_EXERCISE_MINUTES", Scale: 1, Decimals: 0, HowKey: "HOW_SPLIT_AT_MIDNIGHT", Tag: "運動時間(日計)"},
	// 皮膚温は基準からの変化なので、Fitbit の「皮膚温(日平均)」「睡眠時皮膚温」（どちらも温度そのもの）とはタグを分ける
	{Key: seriesSkinTemperature, NameKey: "SERIES_SKIN_TEMPERATURE", Scale: 1, Decimals: 2, HowKey: "HOW_MEAN_END_DAY", Tag: "皮膚温の変化(日平均)"},
	{Key: seriesIntensityModerate, NameKey: "SERIES_INTENSITY_MODERATE", Scale: 1, Decimals: 0, HowKey: "HOW_PRIORITY_MINUTES", Tag: "活動時間(中程度)", SameAsFitbit: true},
	{Key: seriesIntensityVigorous, NameKey: "SERIES_INTENSITY_VIGOROUS", Scale: 1, Decimals: 0, HowKey: "HOW_PRIORITY_MINUTES", Tag: "活動時間(高強度)", SameAsFitbit: true},
})

// seriesByKey は seriesRegistry をキーで引く。
var seriesByKey = func() map[string]seriesDef {
	m := map[string]seriesDef{}
	for _, def := range seriesRegistry {
		m[def.Key] = def
	}
	return m
}()

// 測定・セッションの種類。キャッシュの item.kind・record.group_key に入るので変えない。
// 日別の系列のキーと名前が被らないこと（どちらも record.group_key に入る）。
const (
	itemWeight        = "weight"
	itemBodyFat       = "body_fat"
	itemBloodPressure = "blood_pressure"
	itemSleep         = "sleep_session"
	itemExercise      = "exercise_session"
)

// itemKinds は測定・セッションの種類の一覧。
var itemKinds = []string{itemWeight, itemBodyFat, itemBloodPressure, itemSleep, itemExercise}

// isItemKind は group_key が測定・セッションの種類か（日別の系列ではないか）。
func isItemKind(key string) bool {
	return slices.Contains(itemKinds, key)
}

// measureDef は測定ごとの数値記録（KC）1種類の定義。NameKey・Title と Tag の約束は seriesDef と同じ。
type measureDef struct {
	// Key は KyouID の種に入る。血圧は上と下で2件の記録になるので別のキーを持つ。
	Key          string
	NameKey      string
	Title        string
	Scale        float64
	Decimals     int
	Tag          string
	SameAsFitbit bool
}

// titleIn は lang での記録の名前。
func (d measureDef) titleIn(lang string) string {
	return titleOf(lang, tr(lang, d.NameKey))
}

// newMeasureDef は Title（キャッシュに入れる日本語の名前）を埋める。
func newMeasureDef(def measureDef) measureDef {
	def.Title = def.titleIn(canonicalLanguage)
	return def
}

// 測定値のタグは Fitbit の「体重」と同じく、かっこを付けない（1回の測定の値で、日の集計ではない）。
var (
	measureWeight       = newMeasureDef(measureDef{Key: "weight", NameKey: "MEASURE_WEIGHT", Scale: 0.001, Decimals: 2, Tag: "体重", SameAsFitbit: true})
	measureBodyFat      = newMeasureDef(measureDef{Key: "body_fat", NameKey: "MEASURE_BODY_FAT", Scale: 1, Decimals: 1, Tag: "体脂肪率"})
	measureSystolic     = newMeasureDef(measureDef{Key: "blood_pressure_systolic", NameKey: "MEASURE_SYSTOLIC", Scale: 1, Decimals: 0, Tag: "最高血圧"})
	measureDiastolic    = newMeasureDef(measureDef{Key: "blood_pressure_diastolic", NameKey: "MEASURE_DIASTOLIC", Scale: 1, Decimals: 0, Tag: "最低血圧"})
	measureRegistry     = []measureDef{measureWeight, measureBodyFat, measureSystolic, measureDiastolic}
	timeIsExampleTitles = []func(lang string) string{
		sleepTitleIn,
		func(lang string) string { return exerciseTitleIn(lang, 53) },
	}
)

// tagByTitle は日別・測定の記録の名前（キャッシュに入る日本語の名前）からタグ名を引く。名前は全部違う（main_test.go が確かめる）。
// 時間帯（睡眠・運動）はここに無く、tagOfTitle が名前から「(ヘルスコネクト)」を外す。
// 表示の言語が何であってもタグは日本語の名前から作る（タグは訳さない）。
var tagByTitle = func() map[string]string {
	m := map[string]string{}
	for _, def := range seriesRegistry {
		m[def.Title] = def.Tag
	}
	for _, def := range measureRegistry {
		m[def.Title] = def.Tag
	}
	return m
}()

// formatValue はヘルスコネクトの単位の値を表示の単位に換算して丸め、json.Number に入る文字列にする。
func formatValue(value float64, scale float64, decimals int) string {
	pow := math.Pow(10, float64(decimals))
	rounded := math.Round(value*scale*pow) / pow
	if rounded == 0 {
		// -0 を "0" にする
		rounded = 0
	}
	return strconv.FormatFloat(rounded, 'f', -1, 64)
}
