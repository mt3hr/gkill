package main

// ヘルスコネクトの定数。書き出しの DB には platform（android.health.connect）の値が入る。
// Jetpack（androidx.health.connect.client）の定数とは値が違うものがあるので、こちらを基準にする。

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

// isAwakeStage は睡眠時間から除く段階か。ヘルスコネクト自身の睡眠時間の集計と同じ3つ。
func isAwakeStage(stageType int) bool {
	return stageType == stageAwake || stageType == stageOutOfBed || stageType == stageAwakeInBed
}

// 活動の強さ（activity_intensity_record_table の type）。
const (
	intensityModerate = 0
	intensityVigorous = 1
)

// 運動の種類（exercise_session_record_table の exercise_type）は platform の ExerciseSessionType の値。53 がウォーキング。
// 種類の名前は locales/<言語>.json の EXERCISE_<番号>（i18n.go の exerciseTypeName）。
