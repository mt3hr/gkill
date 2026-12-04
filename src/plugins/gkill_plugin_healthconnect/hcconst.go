package main

import "strconv"

// ヘルスコネクトの定数。書き出しの DB には platform（android.health.connect）の値が入る。
// Jetpack（androidx.health.connect.client）の定数とは値が違うものがあるので、こちらを正とする。

// データのカテゴリ（health_data_category_priority_table の health_data_category）。
// 優先順位はカテゴリごとに1列ある。
const (
	categoryActivity         = 1
	categoryBodyMeasurements = 2
	categorySleep            = 5
	categoryVitals           = 6
)

// 睡眠段階（sleep_stages_table の stage_type）。
const (
	stageUnknown    = 0
	stageAwake      = 1
	stageSleeping   = 2
	stageOutOfBed   = 3
	stageLight      = 4
	stageDeep       = 5
	stageREM        = 6
	stageAwakeInBed = 7
)

// sleepTimeIsTitle は睡眠の TimeIs の名前。
const sleepTimeIsTitle = "睡眠" + titleSuffix

// isAwakeStage は睡眠時間から除く段階か。ヘルスコネクト自身の睡眠時間の集計と同じ3つ。
func isAwakeStage(stageType int) bool {
	return stageType == stageAwake || stageType == stageOutOfBed || stageType == stageAwakeInBed
}

// 活動の強さ（activity_intensity_record_table の type）。
const (
	intensityModerate = 0
	intensityVigorous = 1
)

// exerciseTypeNames は運動の種類（exercise_session_record_table の exercise_type）の日本語名。
// platform の ExerciseSessionType の値。53 がウォーキング。
var exerciseTypeNames = map[int]string{
	0:  "運動",
	1:  "バドミントン",
	2:  "野球",
	3:  "バスケットボール",
	4:  "サイクリング",
	5:  "室内サイクリング",
	6:  "ブートキャンプ",
	7:  "ボクシング",
	8:  "自重トレーニング",
	9:  "クリケット",
	10: "ダンス",
	11: "エクササイズクラス",
	12: "フェンシング",
	13: "アメリカンフットボール",
	14: "オーストラリアンフットボール",
	15: "フリスビー",
	16: "ゴルフ",
	17: "呼吸法",
	18: "体操",
	19: "ハンドボール",
	20: "HIIT",
	21: "ハイキング",
	22: "アイスホッケー",
	23: "アイススケート",
	24: "格闘技",
	25: "パドリング",
	26: "パラグライダー",
	27: "ピラティス",
	28: "ラケットボール",
	29: "ロッククライミング",
	30: "ローラーホッケー",
	31: "ボート",
	32: "ラグビー",
	33: "ランニング",
	34: "トレッドミル",
	35: "セーリング",
	36: "スキューバダイビング",
	37: "スケート",
	38: "スキー",
	39: "スノーボード",
	40: "スノーシュー",
	41: "サッカー",
	42: "ソフトボール",
	43: "スカッシュ",
	44: "階段昇降",
	45: "筋力トレーニング",
	46: "ストレッチ",
	47: "サーフィン",
	48: "水泳(屋外)",
	49: "水泳(プール)",
	50: "卓球",
	51: "テニス",
	52: "バレーボール",
	53: "ウォーキング",
	54: "水球",
	55: "ウェイトリフティング",
	56: "車いす",
	57: "ヨガ",
	58: "その他の運動",
	59: "ステアクライマー",
	60: "エリプティカル",
	61: "ローイングマシン",
}

// exerciseTypeName は運動の種類の日本語名。知らない値は番号付きの名前にする（新しい種類が足されても落とさない）。
func exerciseTypeName(exerciseType int) string {
	if name, ok := exerciseTypeNames[exerciseType]; ok {
		return name
	}
	return "運動(種類" + strconv.Itoa(exerciseType) + ")"
}

// exerciseTimeIsTitle は運動の TimeIs の名前。
func exerciseTimeIsTitle(exerciseType int) string {
	return exerciseTypeName(exerciseType) + titleSuffix
}
