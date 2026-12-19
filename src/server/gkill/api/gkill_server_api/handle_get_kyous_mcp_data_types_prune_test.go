package gkill_server_api

// data_types による rep の絞り込み（api/find_filter_data_types.go。ADR-0116）で
// 返る記録が変わらないことの固定。
//
// この絞り込みを入れる前は「全 rep を検索 → data_types で後から絞る」だった。同じ条件を data_types 無しで引き、
// 手元で同じ絞り込み（expandMCPDataTypes + applyMCPDataTypesFilter と同じ規則）を掛けた並びと、
// data_types 付きで引いた並びが（順序込みで）一致することを、種類・語・キャッシュの有無ごとに確かめる。
// 絞り込みの判定そのもの（何を外し何を残すか）は api/find_filter_data_types_test.go。

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestHandleGetKyousMCP_DataTypesPruningKeepsResults(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

			// 語 "prunecheck" に当たる記録を種類ごとに置き、当たらないものも混ぜる
			now := time.Now().Truncate(time.Second)
			kmemoID := addTestKmemoAtTime(t, tsURL, sessionID, "prunecheck のメモ", now.Add(-10*time.Minute))
			addTestKmemoAtTime(t, tsURL, sessionID, "無関係なメモ", now.Add(-9*time.Minute))
			endTime := now.Add(-30 * time.Minute)
			addTestTimeIsWithPeriod(t, tsURL, sessionID, "prunecheck の作業", now.Add(-time.Hour), &endTime)
			addTestCheckedMiWithTimes(t, tsURL, sessionID, "prunecheck のタスク", now.Add(-2*time.Hour), now.Add(-time.Hour))
			addTestMiReKyou(t, tsURL, sessionID, kmemoID, "inbox")
			addTestReKyouTo(t, tsURL, sessionID, kmemoID, now.Add(-5*time.Minute))
			addTestKC(t, tsURL, sessionID, "prunecheck の数値", "10")
			addTestLantana(t, tsURL, sessionID, 7)
			addTestNlog(t, tsURL, sessionID, "prunecheck の支出", "店", "100")

			entries := func(query map[string]any, extra map[string]any) ([]string, int) {
				t.Helper()
				body := map[string]any{"limit": 1000}
				for k, v := range extra {
					body[k] = v
				}
				res := getKyousMCP(t, tsURL, sessionID, query, body)
				out := make([]string, 0, len(res.Kyous))
				for _, kyou := range res.Kyous {
					out = append(out, kyou.ID+"|"+kyou.DataType)
				}
				total := -1
				if res.TotalCount != nil {
					total = *res.TotalCount
				}
				return out, total
			}

			queries := map[string]func() map[string]any{
				"条件なし": func() map[string]any { return map[string]any{} },
				"語あり":  func() map[string]any { return map[string]any{"words": []string{"prunecheck"}} },
				"除外語あり": func() map[string]any {
					return map[string]any{"words": []string{"prunecheck"}, "not_words": []string{"作業"}}
				},
			}
			dataTypesCases := [][]string{
				{"kmemo"},
				{"timeis"},
				{"timeis_start"},
				{"mi"},
				{"mi_create"},
				{"mirekyou"},
				{"rekyou"},
				{"kc", "lantana"},
				{"nlog"},
				{"git_commit_log"},
				{"kmemo", "git_commit_log", "idf"},
				{},
			}
			for queryName, newQuery := range queries {
				baseline, _ := entries(newQuery(), nil)
				if len(baseline) == 0 {
					t.Fatalf("%s: data_types 無しで0件（テストデータが置けていない）", queryName)
				}
				for _, dataTypes := range dataTypesCases {
					allow := map[string]struct{}{}
					for _, dataType := range expandMCPDataTypes(dataTypes) {
						allow[dataType] = struct{}{}
					}
					want := slices.DeleteFunc(slices.Clone(baseline), func(entry string) bool {
						_, ok := allow[entry[strings.LastIndex(entry, "|")+1:]]
						return !ok
					})
					got, total := entries(newQuery(), map[string]any{"data_types": dataTypes})
					if !slices.Equal(got, want) {
						t.Errorf("%s / data_types=%v: 絞り込みで結果が変わった\n got = %v\nwant = %v", queryName, dataTypes, got, want)
					}
					if total != -1 && total != len(want) {
						t.Errorf("%s / data_types=%v: total_count = %d, want %d", queryName, dataTypes, total, len(want))
					}
				}
			}
		})
	}
}

// query.ids を指定したときは rep を絞り込まない。ID の不一致の警告は data_types で絞る前の結果と
// 比較するので、絞り込むと「存在するのに一致なし」と誤って警告する。
func TestHandleGetKyousMCP_DataTypesWithIDsDoesNotWarnUnmatched(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", mcpTestPasswordHash)

	kmemoID := addTestKmemo(t, tsURL, sessionID, "ID 指定用のメモ")
	// テスト環境に rep がある種類を指定する（どの rep も出さない値だと絞り込み自体が起きない）
	res := getKyousMCP(t, tsURL, sessionID, map[string]any{"ids": []string{kmemoID}},
		map[string]any{"data_types": []string{"timeis"}})
	if len(res.Kyous) != 0 {
		t.Errorf("data_types=timeis で kmemo が返った: %d件", len(res.Kyous))
	}
	for _, warning := range res.Warnings {
		if strings.Contains(warning, kmemoID) {
			t.Errorf("実在する ID が一致なしとして警告された: %q", warning)
		}
	}
}
