package main

import "testing"

// 心拍は全アプリの測定値から日平均・最小・最大を出す。測定値の日は親の記録のオフセットで決める。
func TestIngestHeartRateDailyAverageMinMax(t *testing.T) {
	f := newHCFixture(t)
	lm := millisAt(t, "2024-01-02 00:00")
	parent := f.interval("heart_rate_record_table", "", "h1", "2024-01-01 23:00", "2024-01-02 01:00", offsetJST, nil, appWatch, lm)
	other := f.interval("heart_rate_record_table", "", "h2", "2024-01-01 12:00", "2024-01-01 12:10", offsetJST, nil, appPhone, lm)
	for _, sample := range []struct {
		parent int64
		local  string
		bpm    int
	}{
		{parent, "2024-01-01 23:00", 60},
		{parent, "2024-01-01 23:30", 70}, // 2024-01-01
		{parent, "2024-01-02 00:30", 90}, // 2024-01-02（0時を過ぎた）
		{other, "2024-01-01 12:00", 110},
	} {
		f.exec(`INSERT INTO heart_rate_record_series_table(parent_key, beats_per_minute, epoch_millis) VALUES(?, ?, ?)`,
			sample.parent, sample.bpm, localMillis(t, sample.local, offsetJST))
	}
	days := daysOf(ingestFixture(t, f))
	if got := days[seriesHeartRateAvg+"|2024-01-01"]; !near(got, 80) {
		t.Errorf("平均 = %v, want (60+70+110)/3", got)
	}
	if got := days[seriesHeartRateMin+"|2024-01-01"]; got != 60 {
		t.Errorf("最小 = %v, want 60", got)
	}
	if got := days[seriesHeartRateMax+"|2024-01-01"]; got != 110 {
		t.Errorf("最大 = %v, want 110", got)
	}
	if got := days[seriesHeartRateAvg+"|2024-01-02"]; got != 90 {
		t.Errorf("翌日の平均 = %v, want 90", got)
	}
}

// 安静時心拍・心拍変動は日平均。皮膚温の変化は記録ごとの平均を、測定の終わった日に振る。
func TestIngestRestingHeartRateHRVAndSkinTemperature(t *testing.T) {
	f := newHCFixture(t)
	lm := millisAt(t, "2024-01-02 00:00")
	f.instant("resting_heart_rate_record_table", "r1", "2024-01-01 07:00", offsetJST, appWatch, lm, "beats_per_minute", 50)
	f.instant("resting_heart_rate_record_table", "r2", "2024-01-01 08:00", offsetJST, appPhone, lm, "beats_per_minute", 60)
	f.instant("heart_rate_variability_rmssd_record_table", "v1", "2024-01-01 03:00", offsetJST, appWatch, lm, "heart_rate_variability_millis", 40.0)
	skin := f.interval("skin_temperature_record_table", "baseline", "k1", "2024-01-01 23:00", "2024-01-02 07:00", offsetJST, 33.0, appWatch, lm)
	for _, delta := range []float64{-0.5, 0.5, 0.3} {
		f.exec(`INSERT INTO skin_temperature_delta_table(parent_key, delta, epoch_millis) VALUES(?, ?, ?)`,
			skin, delta, localMillis(t, "2024-01-02 01:00", offsetJST))
	}
	days := daysOf(ingestFixture(t, f))
	if got := days[seriesRestingHeartRate+"|2024-01-01"]; got != 55 {
		t.Errorf("安静時心拍 = %v, want 55", got)
	}
	if got := days[seriesHRV+"|2024-01-01"]; got != 40 {
		t.Errorf("心拍変動 = %v, want 40", got)
	}
	if got, ok := days[seriesSkinTemperature+"|2024-01-02"]; !ok || !near(got, 0.1) {
		t.Errorf("皮膚温の変化（終わった日）= %v, want 0.1", got)
	}
	if _, ok := days[seriesSkinTemperature+"|2024-01-01"]; ok {
		t.Error("皮膚温の変化が始まった日に振られている")
	}
}
