package main

import "testing"

// 体重は g から kg に直し、血圧は上と下を別々の記録（ID も別）にする。
func TestMeasurementRecordsWeightAndBloodPressure(t *testing.T) {
	f := newHCFixture(t)
	lm := millisAt(t, "2024-01-01 00:00")
	f.instant("weight_record_table", "w1", "2024-01-01 07:00", offsetJST, appScale, lm, "weight", 65430.0)
	f.instant("body_fat_record_table", "b1", "2024-01-01 07:00", offsetJST, appScale, lm, "percentage", 20.04)
	f.instant("blood_pressure_record_table", "p1", "2024-01-01 07:10", offsetJST, appScale, lm, "systolic, diastolic", 120.0, 80.0)

	root := t.TempDir()
	writeExport(t, root, "HealthConnect_TestPhone_20240101", f.bytes(), testExportTime)
	pluginDir := t.TempDir()
	c := newTestCache(t, pluginDir)
	if err := buildFrom(t, c, pluginDir, root, false); err != nil {
		t.Fatalf("build: %v", err)
	}
	records := recordsOf(t, c, pluginDir)
	for _, want := range []struct {
		def   measureDef
		uuid  string
		value string
		at    string
	}{
		{measureWeight, hexOf("w1"), "65.43", "2024-01-01 07:00"},
		{measureBodyFat, hexOf("b1"), "20", "2024-01-01 07:00"},
		{measureSystolic, hexOf("p1"), "120", "2024-01-01 07:10"},
		{measureDiastolic, hexOf("p1"), "80", "2024-01-01 07:10"},
	} {
		row, ok := records[measureKyouIDOf(want.def, want.uuid)]
		if !ok {
			t.Errorf("%s の記録が無い", want.def.Title)
			continue
		}
		if row.NumValue != want.value || row.Title != want.def.Title || row.Kind != recordKindKC {
			t.Errorf("%s = %+v, want %s", want.def.Title, row, want.value)
		}
		if row.RelatedUnix != localMillis(t, want.at, offsetJST)/1000 {
			t.Errorf("%s の時刻 = %d", want.def.Title, row.RelatedUnix)
		}
	}
	if measureKyouIDOf(measureSystolic, hexOf("p1")) == measureKyouIDOf(measureDiastolic, hexOf("p1")) {
		t.Error("血圧の上と下が同じ ID")
	}
}

// 違うアプリの同じ測定（±60秒・値の差が許容幅以内）は優先順位の高い方だけ残す。
// 同じアプリの記録どうしは残す。時刻か値が離れていれば別の測定として残す。
func TestDedupeMeasurementsAcrossAppsOnly(t *testing.T) {
	order := newPriorityOrder([]int64{appScale, appFit})
	minute := int64(60000)
	records := []instantRecord{
		{UUID: "scale", App: appScale, Time: 0, Value: 65000},
		{UUID: "fit-copy", App: appFit, Time: 30000, Value: 65040},       // 転記。除く
		{UUID: "scale-again", App: appScale, Time: 20000, Value: 65000},  // 同じアプリ。残す
		{UUID: "fit-later", App: appFit, Time: 5 * minute, Value: 65000}, // 時刻が離れている。残す
		{UUID: "fit-heavier", App: appFit, Time: 10000, Value: 65100},    // 値が離れている。残す
		{UUID: "phone", App: appPhone, Time: 10000, Value: 65000},        // 表に無い（最下位）。除く
	}
	got := dedupeMeasurements(records, order, toleranceWeight)
	kept := map[string]bool{}
	for _, record := range got {
		kept[record.UUID] = true
	}
	for uuid, want := range map[string]bool{"scale": true, "fit-copy": false, "scale-again": true, "fit-later": true, "fit-heavier": true, "phone": false} {
		if kept[uuid] != want {
			t.Errorf("%s: kept = %v, want %v", uuid, kept[uuid], want)
		}
	}

	// 血圧は上と下の組で比べる。下だけ離れていれば別の測定
	pressures := []instantRecord{
		{UUID: "a", App: appScale, Time: 0, Value: 120, Value2: 80},
		{UUID: "b", App: appFit, Time: 0, Value: 120, Value2: 80.4},
		{UUID: "c", App: appFit, Time: 0, Value: 120, Value2: 85},
	}
	got = dedupeMeasurements(pressures, order, toleranceBloodPressure)
	if len(got) != 2 || got[0].UUID == "b" || got[1].UUID == "b" {
		t.Errorf("血圧 = %+v, want a と c", got)
	}
}
