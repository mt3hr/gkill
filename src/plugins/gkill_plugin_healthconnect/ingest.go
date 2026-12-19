package main

import (
	"database/sql"
	"slices"
	"strconv"
	"strings"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 書き出し1つを読んで、日別の値・測定・セッション・日ごとのオフセットにする。
// 値はヘルスコネクトの単位のまま持つ（表示の単位への換算はまとめるときに series.go の表で行う）。

// dayValue は書き出し1つの中での (系列, 現地の日) の値。
type dayValue struct {
	SeriesKey  string
	Day        int64
	Value      float64
	Count      int
	Apps       []string
	UpdateUnix int64
}

// itemRow は書き出し1つの中の測定かセッション1件。
type itemRow struct {
	Kind      string
	Day       int64
	UUID      string
	StartUnix int64
	EndUnix   int64
	Value     float64
	Value2    float64
	// Title はセッションの TimeIs の日本語の名前（言語に依らないキー。i18n.go）。測定では空（名前は measureDef から付ける）。
	Title       string
	AppName     string
	SearchExtra string
	UpdateUnix  int64
}

// ingestResult は書き出し1つを読んだ結果。
type ingestResult struct {
	DataNewestUnix int64
	DefaultOffset  int32
	Days           []dayValue
	Items          []itemRow
	Offsets        map[int64]int32
	// Notes は読めなかった列の一覧（"表.列, 表.列"。言語に依らない）。設定画面で訳して出す（localizedNote）。
	Notes []string
}

// prioritySources は優先順位でまとめる累積値の表と列。
var prioritySources = []struct {
	Table     string
	Column    string
	SeriesKey string
	Category  int
}{
	{"steps_record_table", "count", seriesSteps, categoryActivity},
	{"distance_record_table", "distance", seriesDistance, categoryActivity},
	{"total_calories_burned_record_table", "energy", seriesTotalCalories, categoryActivity},
	{"active_calories_burned_record_table", "energy", seriesActiveCalories, categoryActivity},
	{"floors_climbed_record_table", "floors", seriesFloors, categoryActivity},
	{"elevation_gained_record_table", "elevation", seriesElevation, categoryActivity},
}

// ingestSnapshot は書き出しの DB を展開して読み、展開したファイルを消す。
func ingestSnapshot(entry sdk.SourceEntry, dir string) (*ingestResult, error) {
	path, err := extractSnapshot(entry, dir)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err := removeExtracted(path); err != nil {
			sdk.LogWarn("gkill_plugin_healthconnect: 展開したファイルを消せませんでした %s: %v", path, err)
		}
	}()
	db, err := openExtracted(path)
	if err != nil {
		return nil, err
	}
	// 消す前に閉じる（defer は後に登録したものから実行される）
	defer func() { _ = db.Close() }()
	return ingestDB(db)
}

// ingestDB は開いた書き出しの DB を読む。
func ingestDB(db *sql.DB) (*ingestResult, error) {
	notes := []string{}
	schema, err := loadSchema(db)
	if err != nil {
		return nil, err
	}
	appNames, err := readAppNames(db, schema, &notes)
	if err != nil {
		return nil, err
	}
	priorities, err := readPriorities(db, schema, &notes)
	if err != nil {
		return nil, err
	}
	orderOf := func(category int) priorityOrder { return newPriorityOrder(priorities[category]) }
	defaultOffset := readDefaultOffset(db, schema)
	stats := newIngestStats()
	result := &ingestResult{DefaultOffset: defaultOffset}
	namesOf := func(apps map[int64]struct{}) []string { return appNamesOf(apps, appNames) }

	// 累積値（優先順位でまとめる）
	for _, source := range prioritySources {
		records, err := readIntervals(db, schema, source.Table, source.Column, "", defaultOffset, &notes, stats)
		if err != nil {
			return nil, err
		}
		for key, accumulator := range foldByPriority(records, orderOf(source.Category)) {
			result.Days = append(result.Days, dayValue{
				SeriesKey: source.SeriesKey, Day: key.Day, Value: accumulator.Value, Count: accumulator.Records,
				Apps: namesOf(accumulator.Apps), UpdateUnix: accumulator.LastModified / 1000,
			})
		}
	}

	// 活動の強さ（優先順位でまとめる。種類ごとに分を足す）
	intensities, err := readIntervals(db, schema, "activity_intensity_record_table", "", "type", defaultOffset, &notes, stats)
	if err != nil {
		return nil, err
	}
	for key, accumulator := range foldByPriority(intensities, orderOf(categoryActivity)) {
		seriesKey := ""
		switch key.Bucket {
		case intensityModerate:
			seriesKey = seriesIntensityModerate
		case intensityVigorous:
			seriesKey = seriesIntensityVigorous
		default:
			continue
		}
		result.Days = append(result.Days, dayValue{
			SeriesKey: seriesKey, Day: key.Day, Value: accumulator.Value, Count: accumulator.Records,
			Apps: namesOf(accumulator.Apps), UpdateUnix: accumulator.LastModified / 1000,
		})
	}

	// 生体の値（全アプリの平均・最小・最大）
	heartRates, err := readHeartRateDays(db, schema, defaultOffset, &notes, stats)
	if err != nil {
		return nil, err
	}
	for day, accumulator := range heartRates {
		apps := namesOf(accumulator.Apps)
		update := accumulator.LastModified / 1000
		result.Days = append(result.Days,
			dayValue{SeriesKey: seriesHeartRateAvg, Day: day, Value: accumulator.mean(), Count: accumulator.Count, Apps: apps, UpdateUnix: update},
			dayValue{SeriesKey: seriesHeartRateMin, Day: day, Value: accumulator.Min, Count: accumulator.Count, Apps: apps, UpdateUnix: update},
			dayValue{SeriesKey: seriesHeartRateMax, Day: day, Value: accumulator.Max, Count: accumulator.Count, Apps: apps, UpdateUnix: update},
		)
	}
	for _, source := range []struct{ Table, Column, SeriesKey string }{
		{"resting_heart_rate_record_table", "beats_per_minute", seriesRestingHeartRate},
		{"heart_rate_variability_rmssd_record_table", "heart_rate_variability_millis", seriesHRV},
	} {
		records, err := readInstants(db, schema, source.Table, source.Column, "", defaultOffset, &notes, stats)
		if err != nil {
			return nil, err
		}
		for day, accumulator := range instantDays(records) {
			result.Days = append(result.Days, dayValue{
				SeriesKey: source.SeriesKey, Day: day, Value: accumulator.mean(), Count: accumulator.Count,
				Apps: namesOf(accumulator.Apps), UpdateUnix: accumulator.LastModified / 1000,
			})
		}
	}
	skinTemperatures, err := readSkinTemperatureDays(db, schema, defaultOffset, &notes, stats)
	if err != nil {
		return nil, err
	}
	for day, accumulator := range skinTemperatures {
		result.Days = append(result.Days, dayValue{
			SeriesKey: seriesSkinTemperature, Day: day, Value: accumulator.mean(), Count: accumulator.Count,
			Apps: namesOf(accumulator.Apps), UpdateUnix: accumulator.LastModified / 1000,
		})
	}

	// 睡眠（目覚めた日に振る）
	sleeps, err := readSessions(db, schema, false, defaultOffset, &notes, stats)
	if err != nil {
		return nil, err
	}
	sessionSums := map[string]dayStats{}
	addSessionSum := func(seriesKey string, day int64, minutes float64, s session) {
		days, ok := sessionSums[seriesKey]
		if !ok {
			days = dayStats{}
			sessionSums[seriesKey] = days
		}
		days.add(day, minutes, s.App, s.LastModified)
	}
	for _, s := range dedupeSessions(sleeps, orderOf(categorySleep)) {
		wakeDay := epochDayOf(s.End, s.EndOffset)
		breakdown := breakdownOf(s)
		addSessionSum(seriesSleepMinutes, wakeDay, float64(breakdown.Asleep)/60000, s)
		if breakdown.HasStages {
			addSessionSum(seriesSleepDeep, wakeDay, float64(breakdown.Deep)/60000, s)
			addSessionSum(seriesSleepLight, wakeDay, float64(breakdown.Light)/60000, s)
			addSessionSum(seriesSleepREM, wakeDay, float64(breakdown.REM)/60000, s)
			addSessionSum(seriesSleepAwake, wakeDay, float64(breakdown.Awake)/60000, s)
		}
		result.Items = append(result.Items, sessionItemOf(itemSleep, wakeDay, sleepTimeIsTitle, sleepSearchLabel(canonicalLanguage), s, appNames))
	}

	// 運動（運動時間は0時で分けて日に振る。TimeIs は開始の日）
	exercises, err := readSessions(db, schema, true, defaultOffset, &notes, stats)
	if err != nil {
		return nil, err
	}
	for _, s := range dedupeSessions(exercises, orderOf(categoryActivity)) {
		for day, minutes := range splitMinutesByDay(s.Start, s.End, s.StartOffset) {
			addSessionSum(seriesExerciseMinutes, day, minutes, s)
		}
		result.Items = append(result.Items, sessionItemOf(itemExercise, epochDayOf(s.Start, s.StartOffset),
			exerciseTimeIsTitle(s.ExerciseType), exerciseSearchLabel(canonicalLanguage, s.ExerciseType), s, appNames))
	}
	for seriesKey, days := range sessionSums {
		for day, accumulator := range days {
			result.Days = append(result.Days, dayValue{
				SeriesKey: seriesKey, Day: day, Value: accumulator.Sum, Count: accumulator.Count,
				Apps: namesOf(accumulator.Apps), UpdateUnix: accumulator.LastModified / 1000,
			})
		}
	}

	// 測定（違うアプリの同じ測定を除く）
	for _, source := range []struct {
		Table, Column, Column2, Kind string
		Category                     int
		Tolerance                    measurementTolerance
	}{
		{"weight_record_table", "weight", "", itemWeight, categoryBodyMeasurements, toleranceWeight},
		{"body_fat_record_table", "percentage", "", itemBodyFat, categoryBodyMeasurements, toleranceBodyFat},
		{"blood_pressure_record_table", "systolic", "diastolic", itemBloodPressure, categoryVitals, toleranceBloodPressure},
	} {
		records, err := readInstants(db, schema, source.Table, source.Column, source.Column2, defaultOffset, &notes, stats)
		if err != nil {
			return nil, err
		}
		for _, record := range dedupeMeasurements(records, orderOf(source.Category), source.Tolerance) {
			unix := floorDiv(record.Time, 1000)
			uuid := record.UUID
			if uuid == "" {
				// ヘルスコネクトの記録には必ず uuid があるはずだが、無くても主キーがぶつからないようにする
				uuid = "time" + strconv.FormatInt(record.Time, 10) + "app" + strconv.FormatInt(record.App, 10)
			}
			appName := appNameOf(record.App, appNames)
			result.Items = append(result.Items, itemRow{
				Kind: source.Kind, Day: epochDayOf(record.Time, record.Offset), UUID: uuid,
				StartUnix: unix, EndUnix: unix, Value: record.Value, Value2: record.Value2,
				AppName: appName, SearchExtra: appName, UpdateUnix: record.LastModified / 1000,
			})
		}
	}

	result.DataNewestUnix = stats.newestModified / 1000
	result.Offsets = stats.dayOffsets()
	slices.Sort(notes)
	result.Notes = slices.Compact(notes)
	return result, nil
}

// sessionItemOf はセッション1件を itemRow にする。
func sessionItemOf(kind string, day int64, title string, searchLabel string, s session, appNames map[int64]string) itemRow {
	appName := appNameOf(s.App, appNames)
	uuid := s.UUID
	if uuid == "" {
		uuid = "row" + strconv.FormatInt(s.RowID, 10)
	}
	return itemRow{
		Kind: kind, Day: day, UUID: uuid,
		StartUnix: floorDiv(s.Start, 1000), EndUnix: floorDiv(s.End, 1000),
		Title: title, AppName: appName,
		SearchExtra: strings.TrimSpace(strings.Join([]string{searchLabel, sessionSearchText(s), appName}, " ")),
		UpdateUnix:  s.LastModified / 1000,
	}
}

// appNameOf はアプリの ID の表示名。表に無ければ ID を名前にする。
func appNameOf(app int64, appNames map[int64]string) string {
	if name, ok := appNames[app]; ok && name != "" {
		return name
	}
	return "app" + strconv.FormatInt(app, 10)
}

// appNamesOf はアプリの ID の集合を表示名の昇順の列にする。
func appNamesOf(apps map[int64]struct{}, appNames map[int64]string) []string {
	names := make([]string, 0, len(apps))
	for app := range apps {
		names = append(names, appNameOf(app, appNames))
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// dateOfDay は現地の日（1970-01-01 からの日数）を YYYY-MM-DD にする。
func dateOfDay(day int64) string {
	return time.Unix(day*86400, 0).UTC().Format("2006-01-02")
}

// noonUnixOf はその日の現地の正午（Unix 秒）。日別の記録の時刻にする。
func noonUnixOf(day int64, offsetSec int32) int64 {
	return day*86400 + 43200 - int64(offsetSec)
}
