package main

import (
	"math"
	"slices"
	"strconv"
)

// registryVersion は下の表（名前・単位の換算・桁）の版。変えると全日を畳み直す（取り込み直しはしない）。
// キャッシュにはヘルスコネクトの単位のまま値を持っているので、換算や桁を変えても書き出しを読み直す必要は無い。
const registryVersion = "1"

// seriesDef は日別の数値記録（KC）1系列の定義。
//
// **Title は後から変えられない。** 推移グラフ（Dnote）は KC の Title でまとまりを作るので、変えると
// 過去の記録と別の線になる。単位は [ ] に入れ、末尾は必ず「(ヘルスコネクト)」にする
// （Fitbit プラグインの同じ指標と混ざらないように）。
type seriesDef struct {
	Key   string
	Title string
	// Scale はヘルスコネクトの単位から表示の単位への倍率（距離 m → km、エネルギー cal → kcal）。
	Scale float64
	// Decimals は丸める小数の桁。
	Decimals int
	// How は設定画面に出す集計方法の説明。
	How string
	// Tag は rykv のタグ名（必須）。Fitbit プラグインのタグと同じ書き方にする: 単位は付けず、日ごとに足すものは
	// 「(日計)」、日平均は「(日平均)」を末尾に付ける。Fitbit に同じ指標があればその名前（gkill_plugin_fitbit/metrics.go の
	// Title）そのものにして SameAsFitbit を立て、タグツリーで両方の記録をまとめて選べるようにする。
	// Title と違って推移グラフの鍵ではないので後から変えてよい（タグは検索のたびに作るので、キャッシュも作り直さない）。
	Tag string
	// SameAsFitbit は Tag が Fitbit プラグインの指標の名前と同じか（テストが Fitbit のソースと突き合わせる）。
	SameAsFitbit bool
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
	howPriority             = "日合計（アプリの重なりは優先順位で1つだけ採る）"
	howPriorityMinutes      = "日合計の分（アプリの重なりは優先順位で1つだけ採る）"
)

// seriesRegistry は日別の系列の一覧。設定画面の一覧もこの順に並ぶ。
var seriesRegistry = []seriesDef{
	{Key: seriesSteps, Title: "歩数" + titleSuffix, Scale: 1, Decimals: 0, How: howPriority, Tag: "歩数(日計)", SameAsFitbit: true},
	{Key: seriesDistance, Title: "距離[km]" + titleSuffix, Scale: 0.001, Decimals: 2, How: howPriority, Tag: "距離(日計)", SameAsFitbit: true},
	{Key: seriesTotalCalories, Title: "総消費カロリー[kcal]" + titleSuffix, Scale: 0.001, Decimals: 0, How: howPriority, Tag: "消費カロリー(日計)", SameAsFitbit: true},
	{Key: seriesActiveCalories, Title: "活動消費カロリー[kcal]" + titleSuffix, Scale: 0.001, Decimals: 0, How: howPriority, Tag: "活動カロリー(日計)", SameAsFitbit: true},
	{Key: seriesFloors, Title: "上った階数" + titleSuffix, Scale: 1, Decimals: 1, How: howPriority, Tag: "上った階数", SameAsFitbit: true},
	{Key: seriesElevation, Title: "獲得標高[m]" + titleSuffix, Scale: 1, Decimals: 1, How: howPriority, Tag: "上昇高度", SameAsFitbit: true},
	{Key: seriesHeartRateAvg, Title: "心拍数の平均[bpm]" + titleSuffix, Scale: 1, Decimals: 0, How: "日平均（全アプリの測定値）", Tag: "心拍数(日平均)", SameAsFitbit: true},
	{Key: seriesHeartRateMin, Title: "心拍数の最小[bpm]" + titleSuffix, Scale: 1, Decimals: 0, How: "日最小（全アプリの測定値）", Tag: "心拍数(最小)", SameAsFitbit: true},
	{Key: seriesHeartRateMax, Title: "心拍数の最大[bpm]" + titleSuffix, Scale: 1, Decimals: 0, How: "日最大（全アプリの測定値）", Tag: "心拍数(最大)", SameAsFitbit: true},
	{Key: seriesRestingHeartRate, Title: "安静時心拍数[bpm]" + titleSuffix, Scale: 1, Decimals: 0, How: "日平均", Tag: "安静時心拍数", SameAsFitbit: true},
	{Key: seriesHRV, Title: "心拍変動RMSSD[ms]" + titleSuffix, Scale: 1, Decimals: 1, How: "日平均", Tag: "心拍変動(HRV)", SameAsFitbit: true},
	{Key: seriesSleepMinutes, Title: "睡眠時間[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "目覚めた日の合計（覚醒の段階を除く）", Tag: "睡眠時間(日計)"},
	{Key: seriesSleepDeep, Title: "深い睡眠[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "目覚めた日の合計", Tag: "深い睡眠(日計)"},
	{Key: seriesSleepLight, Title: "浅い睡眠[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "目覚めた日の合計", Tag: "浅い睡眠(日計)"},
	{Key: seriesSleepREM, Title: "レム睡眠[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "目覚めた日の合計", Tag: "レム睡眠(日計)"},
	{Key: seriesSleepAwake, Title: "睡眠中の覚醒[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "目覚めた日の合計", Tag: "睡眠中の覚醒(日計)"},
	{Key: seriesExerciseMinutes, Title: "運動時間[分]" + titleSuffix, Scale: 1, Decimals: 0, How: "日合計（0時で分ける）", Tag: "運動時間(日計)"},
	// 皮膚温は基準からの変化なので、Fitbit の「皮膚温(日平均)」「睡眠時皮膚温」（どちらも温度そのもの）とはタグを分ける
	{Key: seriesSkinTemperature, Title: "皮膚温の変化[℃]" + titleSuffix, Scale: 1, Decimals: 2, How: "日平均（測定の終わった日）", Tag: "皮膚温の変化(日平均)"},
	{Key: seriesIntensityModerate, Title: "中強度の活動時間[分]" + titleSuffix, Scale: 1, Decimals: 0, How: howPriorityMinutes, Tag: "活動時間(中程度)", SameAsFitbit: true},
	{Key: seriesIntensityVigorous, Title: "高強度の活動時間[分]" + titleSuffix, Scale: 1, Decimals: 0, How: howPriorityMinutes, Tag: "活動時間(高強度)", SameAsFitbit: true},
}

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

// measureDef は測定ごとの数値記録（KC）1種類の定義。Title と Tag の約束は seriesDef と同じ。
type measureDef struct {
	// Key は KyouID の種に入る。血圧は上と下で2件の記録になるので別のキーを持つ。
	Key          string
	Title        string
	Scale        float64
	Decimals     int
	Tag          string
	SameAsFitbit bool
}

// 測定値のタグは Fitbit の「体重」と同じく、かっこを付けない（1回の測定の値で、日の集計ではない）。
var (
	measureWeight       = measureDef{Key: "weight", Title: "体重[kg]" + titleSuffix, Scale: 0.001, Decimals: 2, Tag: "体重", SameAsFitbit: true}
	measureBodyFat      = measureDef{Key: "body_fat", Title: "体脂肪率[%]" + titleSuffix, Scale: 1, Decimals: 1, Tag: "体脂肪率"}
	measureSystolic     = measureDef{Key: "blood_pressure_systolic", Title: "最高血圧[mmHg]" + titleSuffix, Scale: 1, Decimals: 0, Tag: "最高血圧"}
	measureDiastolic    = measureDef{Key: "blood_pressure_diastolic", Title: "最低血圧[mmHg]" + titleSuffix, Scale: 1, Decimals: 0, Tag: "最低血圧"}
	measureRegistry     = []measureDef{measureWeight, measureBodyFat, measureSystolic, measureDiastolic}
	timeIsTitleExamples = []string{sleepTimeIsTitle, exerciseTimeIsTitle(53)}
)

// tagByTitle は日別・測定の記録の名前からタグ名を引く。名前は全部違う（main_test.go が見張る）。
// 時間帯（睡眠・運動）はここに無く、tagOfTitle が名前から「(ヘルスコネクト)」を外す。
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
