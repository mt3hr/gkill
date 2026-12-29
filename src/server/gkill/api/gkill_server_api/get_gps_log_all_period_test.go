package gkill_server_api

// /api/get_gps_log の全期間の取得（is_all_period）と、点の数の上限（max_points）。
// 地図は、日付の範囲が無い検索でこの2つを使う（ADR-0433）。
// ファイル名を handle_ で始めていない理由は get_kyous_map_filter_test.go と同じ。

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

func TestHandleGetGPSLog_AllPeriodAndMaxPoints(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)

	at := func(year int, minute int) time.Time { return time.Date(year, 9, 1, 9, minute, 0, 0, time.UTC) }
	// 1年空けた2つのファイル。同じ場所にいた点が続く
	writeMapFilterTestGPX(t, []mapFilterTestPoint{
		{at: at(2024, 0), latitude: 35.0, longitude: 139.0},
		{at: at(2024, 1), latitude: 35.0, longitude: 139.0},
		{at: at(2024, 2), latitude: 35.0, longitude: 139.0},
	})
	writeMapFilterTestGPX(t, []mapFilterTestPoint{
		{at: at(2025, 0), latitude: 35.1, longitude: 139.1},
		{at: at(2025, 1), latitude: 35.1, longitude: 139.1},
		{at: at(2025, 2), latitude: 35.1, longitude: 139.1},
	})

	cases := []struct {
		name    string
		request req_res.GetGPSLogRequest
		// 新しい順
		want []time.Time
	}{
		{"全期間", req_res.GetGPSLogRequest{IsAllPeriod: true},
			[]time.Time{at(2025, 2), at(2025, 1), at(2025, 0), at(2024, 2), at(2024, 1), at(2024, 0)}},
		{"全期間のときは日付を見ない", req_res.GetGPSLogRequest{IsAllPeriod: true, StartDate: at(2025, 0), EndDate: at(2025, 0), MaxPoints: 2},
			[]time.Time{at(2025, 2), at(2024, 0)}},
		{"動いた所の点は残る", req_res.GetGPSLogRequest{IsAllPeriod: true, MaxPoints: 3},
			[]time.Time{at(2025, 2), at(2024, 2), at(2024, 0)}},
		{"日付の範囲だけなら、今までどおり全部の点", req_res.GetGPSLogRequest{StartDate: at(2024, 0), EndDate: at(2024, 2)},
			[]time.Time{at(2024, 2), at(2024, 1), at(2024, 0)}},
		{"日付も全期間の指定も無ければ、全件を返さない", req_res.GetGPSLogRequest{}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			c.request.SessionID = sessionID
			c.request.LocaleName = "ja"
			resp := postJSON(t, tsURL+"/api/get_gps_log", c.request)
			defer resp.Body.Close()
			result := &req_res.GetGPSLogResponse{}
			if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
				t.Fatalf("decode: %v", err)
			}
			if len(result.Errors) != 0 {
				t.Fatalf("unexpected errors: %+v", result.Errors)
			}
			got := []time.Time{}
			for _, gpsLog := range result.GPSLogs {
				got = append(got, gpsLog.RelatedTime)
			}
			if len(got) != len(c.want) {
				t.Fatalf("点の数: got %v, want %v", got, c.want)
			}
			for i := range got {
				if !got[i].Equal(c.want[i]) {
					t.Errorf("%d 個目: got %v, want %v", i, got[i], c.want[i])
				}
			}
		})
	}
}
