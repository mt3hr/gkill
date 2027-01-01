package gkill_server_api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

// 同時に届いた検索が、1本ずつ送ったときと同じ結果を返すこと（重い検索は順番に、軽い検索は待たずに実行される。
// usecase/kyou_search_queue.go）。順番や時間そのものは、usecase の kyou_search_queue_test.go が確かめる。
func TestHandleGetKyous_SimultaneousSearchesReturnSameResults(t *testing.T) {
	useCacheInMemory(t)
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)

	day := time.Date(2024, 1, 1, 0, 0, 0, 0, time.Local)
	var ids []string
	for i := range 20 {
		ids = append(ids, addTestKmemoWithRelatedTime(t, tsURL, sessionID, fmt.Sprintf("メモ%02d", i), day.AddDate(0, 0, i)))
	}
	dayEnd, monthEnd := day.AddDate(0, 0, 1), day.AddDate(0, 1, 0)
	word := find.FindQuery{Words: []string{"メモ1"}}
	queries := []find.FindQuery{
		{},
		word,
		{CalendarStartTime: &day, CalendarEndTime: &monthEnd},
		{CalendarStartTime: &day, CalendarEndTime: &dayEnd},
		{IDs: ids[:3]},
		{Tags: []string{"no tags"}},
		{Or: []find.FindQuery{word, {IDs: ids[:3]}}},
		{ForMi: true},
	}
	// 判定を飛ばして「どれも0件どうしで一致」とならないように、件数も決めておく
	wantCounts := []int{20, 10, 20, 2, 3, 20, 13, 0}

	search := func(query find.FindQuery) ([]string, error) {
		body, err := json.Marshal(&req_res.GetKyousRequest{SessionID: sessionID, LocaleName: "ja", Query: &query})
		if err != nil {
			return nil, err
		}
		resp, err := http.Post(tsURL+"/api/get_kyous", "application/json", bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		defer func() { _ = resp.Body.Close() }()
		var res req_res.GetKyousResponse
		if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
			return nil, err
		}
		if len(res.Errors) != 0 {
			return nil, fmt.Errorf("errors: %+v", res.Errors[0])
		}
		return kyouIDsInOrder(res.Kyous), nil
	}

	want := make([][]string, len(queries))
	for i, query := range queries {
		got, err := search(query)
		if err != nil {
			t.Fatalf("条件%d: %v", i, err)
		}
		if len(got) != wantCounts[i] {
			t.Fatalf("条件%d: %d 件, want %d 件", i, len(got), wantCounts[i])
		}
		want[i] = got
	}

	var wg sync.WaitGroup
	for range 4 {
		for i, query := range queries {
			wg.Go(func() {
				got, err := search(query)
				if err != nil {
					t.Errorf("条件%d（同時）: %v", i, err)
				} else if !slices.Equal(got, want[i]) {
					t.Errorf("条件%d: 同時に送ると結果が違う: %d 件, 1本ずつ送ると %d 件", i, len(got), len(want[i]))
				}
			})
		}
	}
	wg.Wait()
}
