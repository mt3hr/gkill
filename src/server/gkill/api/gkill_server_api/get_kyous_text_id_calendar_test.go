package gkill_server_api

// 付随テキストに当たった記録の引き直しに利用者が指定した期間を引き継いでも、結果が変わらないことの確認
// （api/find_filter.go の textIDSearchCalendar）。実際の rep をキャッシュ ON/OFF の両方で通す。
//   - 付随テキストで当たった期間内の記録は出る（kmemo と、data_type が複数ある Mi）
//   - 付随テキストで当たっても、本体が期間外の記録は出ない
//   - 本体に除外語を含む期間内の記録は、付随テキストで当たっても出ない（除外語 (B) の再検査）
// 期間を見ない rep と見る rep であとの結果が一致することの確認は api/find_filter_text_id_calendar_test.go。
//
// ファイル名を handle_ で始めていないのは、資料の自動チェック（verify_docs）が
// handle_*.go の本数を「ハンドラ数」として数えているため。

import (
	"fmt"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

func TestHandleGetKyous_AttachedTextHitRespectsCalendar_CacheOnOff(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)

			// 付随テキストの語。本体と ID には現れない綴りにする
			const word = "zqattachedword"

			inPeriod := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "語の無い本文（期間内）", wordFilterTestNow)
			addTestTextTo(t, tsURL, sessionID, inPeriod, word+" を持つ付随テキスト")

			outOfPeriod := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "語の無い本文（期間外）", wordFilterTestNow.Add(-72*time.Hour))
			addTestTextTo(t, tsURL, sessionID, outOfPeriod, word+" を持つ付随テキスト")

			miInPeriod := addTestMi(t, tsURL, sessionID, "語の無いタスク", "Board")
			addTestTextTo(t, tsURL, sessionID, miInPeriod, word+" を持つ付随テキスト")

			bodyHasNotWord := addTestKmemoWithRelatedTime(t, tsURL, sessionID, "zqnotword を含む本文", wordFilterTestNow)
			addTestTextTo(t, tsURL, sessionID, bodyHasNotWord, word+" を持つ付随テキスト")

			t.Run("期間内だけが出る", func(t *testing.T) {
				ids := searchWordIDs(t, tsURL, sessionID, wordFilterQuery([]string{word}, nil))
				if !ids[inPeriod] {
					t.Errorf("付随テキストで当たった期間内の kmemo が出ていない")
				}
				if !ids[miInPeriod] {
					t.Errorf("付随テキストで当たった期間内の Mi が出ていない")
				}
				if !ids[bodyHasNotWord] {
					t.Errorf("付随テキストで当たった期間内の kmemo（除外語なしの検索）が出ていない")
				}
				if ids[outOfPeriod] {
					t.Errorf("本体が期間外の記録が、付随テキストで当たって出てしまった")
				}
			})

			t.Run("期間なしなら期間外も出る", func(t *testing.T) {
				ids := searchWordIDs(t, tsURL, sessionID, &find.FindQuery{Words: []string{word}})
				if !ids[inPeriod] || !ids[outOfPeriod] || !ids[miInPeriod] {
					t.Errorf("期間なしの検索で付随テキストのヒットが欠けた: in=%v out=%v mi=%v", ids[inPeriod], ids[outOfPeriod], ids[miInPeriod])
				}
			})

			t.Run("本体に除外語を含む記録は出ない", func(t *testing.T) {
				ids := searchWordIDs(t, tsURL, sessionID, wordFilterQuery([]string{word}, []string{"zqnotword"}))
				if ids[bodyHasNotWord] {
					t.Errorf("本体に除外語を含む記録が、付随テキストの語で出てしまった")
				}
				if !ids[inPeriod] {
					t.Errorf("除外語を含まない期間内の記録まで消えた")
				}
			})
		})
	}
}
