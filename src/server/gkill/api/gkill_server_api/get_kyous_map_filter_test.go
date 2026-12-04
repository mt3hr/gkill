package gkill_server_api

// 地図条件（map_latitude / map_longitude / map_radius）の検索結果を、実際の GPX フォルダの rep と
// キャッシュ ON/OFF の両方で固定する。以前は FindKyous を通す地図のテストが無く、
// GPS の読み込みを本検索と並行に走らせる変更（api/find_filter.go の startGPSLogLoadForMapFilter）で
// 結果が変わらないことを確かめる手段が無かった。並行に走ることそのものの固定は
// api/find_filter_location_parallel_test.go。
//
// 判定の規則（api/find_filter.go の filterLocationKyous）:
//   - 時刻順に隣り合う2点のどちらかが圏内なら、その2点の間（両端を含む）を「そこにいた」区間とする
//   - 記録の関連時刻がどれかの区間に入れば残す。最初の点より前・最後の点より後は落ちる
//   - 半径0以下は絞り込まずに素通しする
//
// 座標と時刻は合成値。ファイル名を handle_ で始めていないのは、資料の機械検査（verify_docs）が
// handle_*.go の本数を「ハンドラ数」として数えているため。

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// mapFilterTestPoint は GPX に書く1点（合成値）。
type mapFilterTestPoint struct {
	at        time.Time
	latitude  float64
	longitude float64
}

// writeMapFilterTestGPX は addTestRepositories が作る GPX フォルダ（datas/gpslog_dir）へ、
// 点の日付（UTC）の yyyyMMdd.gpx を書く。
func writeMapFilterTestGPX(t *testing.T, points []mapFilterTestPoint) {
	t.Helper()
	trkpts := &strings.Builder{}
	for _, p := range points {
		fmt.Fprintf(trkpts, "      <trkpt lat=\"%.4f\" lon=\"%.4f\"><time>%s</time></trkpt>\n",
			p.latitude, p.longitude, p.at.UTC().Format(time.RFC3339))
	}
	content := `<?xml version="1.0" encoding="UTF-8"?>
<gpx version="1.1" creator="gkill_test" xmlns="http://www.topografix.com/GPX/1/1">
  <trk>
    <trkseg>
` + trkpts.String() + `    </trkseg>
  </trk>
</gpx>
`
	dir := filepath.Join(gkill_options.GkillHomeDir, "datas", "gpslog_dir")
	name := points[0].at.UTC().Format("20060102") + ".gpx"
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatalf("write gpx: %v", err)
	}
}

func TestHandleGetKyous_MapFilter_CacheOnOff(t *testing.T) {
	at := func(hour int, minute int) time.Time { return time.Date(2026, 9, 1, hour, minute, 0, 0, time.UTC) }
	centerLatitude, centerLongitude := 35.0, 139.0
	farLatitude, farLongitude := 35.1, 139.1

	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)

			// 9:00 圏外 → 10:00 圏内 → 11:00 圏外 → 13:00 圏外 → 14:00 圏外
			// 区間は [9:00, 10:00] と [10:00, 11:00]（10:00 の点が圏内なので前後両方）
			writeMapFilterTestGPX(t, []mapFilterTestPoint{
				{at: at(9, 0), latitude: farLatitude, longitude: farLongitude},
				{at: at(10, 0), latitude: centerLatitude, longitude: centerLongitude},
				{at: at(11, 0), latitude: farLatitude, longitude: farLongitude},
				{at: at(13, 0), latitude: farLatitude, longitude: farLongitude},
				{at: at(14, 0), latitude: farLatitude, longitude: farLongitude},
			})

			inside := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "区間の中", at(10, 30))
			onEdge := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "区間の端ちょうど", at(11, 0))
			between := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "圏外どうしの間", at(12, 0))
			beforeFirst := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "最初の点より前", at(8, 0))
			afterLast := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "最後の点より後", at(14, 30))
			all := []string{inside, onEdge, between, beforeFirst, afterLast}

			radius := 300.0
			dayStart := at(0, 0)
			dayEnd := time.Date(2026, 9, 1, 23, 59, 59, 0, time.UTC)
			mapQuery := func(start *time.Time, end *time.Time, radius float64) *find.FindQuery {
				return &find.FindQuery{
					MapLatitude:       &centerLatitude,
					MapLongitude:      &centerLongitude,
					MapRadius:         &radius,
					CalendarStartTime: start,
					CalendarEndTime:   end,
				}
			}
			assertIDs := func(t *testing.T, got map[string]bool, want []string) {
				t.Helper()
				wantSet := map[string]bool{}
				for _, id := range want {
					wantSet[id] = true
				}
				for _, id := range all {
					if got[id] != wantSet[id] {
						t.Errorf("記録 %s: 出たか=%v、出るべきか=%v", id, got[id], wantSet[id])
					}
				}
			}

			t.Run("期間あり", func(t *testing.T) {
				assertIDs(t, searchWordIDs(t, tsURL, sessionID, mapQuery(&dayStart, &dayEnd, radius)), []string{inside, onEdge})
			})
			t.Run("開始だけ", func(t *testing.T) {
				assertIDs(t, searchWordIDs(t, tsURL, sessionID, mapQuery(&dayStart, nil, radius)), []string{inside, onEdge})
			})
			t.Run("期間なし（GPX を全部読む）", func(t *testing.T) {
				assertIDs(t, searchWordIDs(t, tsURL, sessionID, mapQuery(nil, nil, radius)), []string{inside, onEdge})
			})
			t.Run("半径0は素通し", func(t *testing.T) {
				assertIDs(t, searchWordIDs(t, tsURL, sessionID, mapQuery(&dayStart, &dayEnd, 0)), all)
			})
		})
	}
}
