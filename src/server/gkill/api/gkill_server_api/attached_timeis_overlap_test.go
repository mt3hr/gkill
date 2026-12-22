package gkill_server_api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

// 記録に付く「その時刻に動いていた打刻」は、返す記録の時刻に重なる打刻だけを読んで付ける（ADR-0131）。
// 読む範囲を狭くしすぎると、エラーも出ずに打刻が付かなくなる。並び順・ページ分け・キャッシュの有無で確かめる。
func TestAttachedTimeIs_ReadsOnlyOverlappingPeriod(t *testing.T) {
	base := time.Date(2025, 1, 15, 9, 0, 0, 0, time.Local)
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

			at := func(hour int) time.Time { return base.Add(time.Duration(hour) * time.Hour) }
			addTimeIs := func(title string, startHour, endHour int) {
				end := at(endHour)
				addTestTimeIsWithPeriod(t, tsURL, sessionID, title, at(startHour), &end)
			}
			addTimeIs("0時間後から2時間", 0, 2)
			addTimeIs("2時間後から3時間", 2, 5)
			addTimeIs("どの記録にも重ならない", 6, 7)
			addTimeIs("全部を含む", -10, 100)
			addTestTimeIsWithPeriod(t, tsURL, sessionID, "終了していない", at(9), nil)
			ids := map[string]int{}
			for _, hour := range []int{-20, 0, 2, 5, 10} {
				ids[addTestKmemoWithRelatedTime(t, tsURL, sessionID, "メモ", at(hour))] = hour
			}
			want := map[int][]string{
				-20: {},
				0:   {"0時間後から2時間", "全部を含む"},
				2:   {"0時間後から2時間", "2時間後から3時間", "全部を含む"}, // 終了と開始の時刻ちょうど
				5:   {"2時間後から3時間", "全部を含む"},
				10:  {"全部を含む", "終了していない"},
			}

			// どの並び順でも、1件ずつのページに分けても、付く打刻は同じ
			for _, sortType := range []string{"related_time_desc", "related_time_asc"} {
				for _, limit := range []int{1, 100} {
					seen := 0
					cursor := ""
					for range len(ids) + 1 {
						extra := map[string]any{"data_types": []string{"kmemo"}, "limit": limit}
						if cursor != "" {
							extra["cursor"] = cursor
						}
						res := getKyousMCP(t, tsURL, sessionID, map[string]any{"sort_type": sortType}, extra)
						for _, kyou := range res.Kyous {
							got := []string{}
							for _, timeis := range kyou.TimeIs {
								got = append(got, timeis.Title)
							}
							slices.Sort(got)
							if !slices.Equal(got, slices.Sorted(slices.Values(want[ids[kyou.ID]]))) {
								t.Errorf("%s・%d件ずつ: %d時間後の記録に付いた打刻 = %v, want %v", sortType, limit, ids[kyou.ID], got, want[ids[kyou.ID]])
							}
							seen++
						}
						if !res.HasMore {
							break
						}
						cursor = res.NextCursor
					}
					if seen != len(ids) {
						t.Errorf("%s・%d件ずつ: 返った記録 = %d件, want %d件", sortType, limit, seen, len(ids))
					}
				}
			}

			// 関連する記録
			for id, hour := range ids {
				resp := postJSON(t, tsURL+"/api/get_related_kyous", map[string]any{"session_id": sessionID, "id": id})
				related := req_res.GetRelatedKyousResponse{}
				err := json.NewDecoder(resp.Body).Decode(&related)
				_ = resp.Body.Close()
				if err != nil {
					t.Fatalf("decode: %v", err)
				}
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("get_related_kyous = %d", resp.StatusCode)
				}
				count := 0
				for _, kyou := range related.Explicit.Kyous {
					if kyou.Relation == "timeis" {
						count++
					}
				}
				if count != len(want[hour]) {
					t.Errorf("%d時間後の記録に関連する打刻 = %d件, want %d件", hour, count, len(want[hour]))
				}
			}
		})
	}
}
