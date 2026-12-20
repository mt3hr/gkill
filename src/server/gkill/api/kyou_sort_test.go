package api

import (
	"encoding/json"
	"math/rand/v2"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// TestSortKyousMatchesSharedTable は、並び順ごとの並びを testdata/kyou_sort.json で固定する。
// 画面の手元の並べ替え（src/client/classes/kyou-sort.ts）も同じ表で検査する。片方だけ変わると、
// アイコンで並べ替えた一覧と、開き直した一覧の並びが変わる。
func TestSortKyousMatchesSharedTable(t *testing.T) {
	b, err := os.ReadFile("testdata/kyou_sort.json")
	if err != nil {
		t.Fatal(err)
	}
	table := struct {
		Kyous []struct {
			ID          string    `json:"id"`
			RelatedTime time.Time `json:"related_time"`
			CreateTime  time.Time `json:"create_time"`
			UpdateTime  time.Time `json:"update_time"`
			Score       float64   `json:"score"`
			// CenterDistance は、選んだ概念の中心からの遠さ
			CenterDistance float64 `json:"center_distance"`
			DataType       string  `json:"data_type"`
		} `json:"kyous"`
		Orders map[find.KyouSortType][]string `json:"orders"`
	}{}
	if err := json.Unmarshal(b, &table); err != nil {
		t.Fatal(err)
	}
	kyous := []reps.Kyou{}
	result := &semantic_search.Result{Matches: map[string]semantic_search.Match{}}
	for _, row := range table.Kyous {
		kyous = append(kyous, reps.Kyou{ID: row.ID, RelatedTime: row.RelatedTime, CreateTime: row.CreateTime, UpdateTime: row.UpdateTime, DataType: row.DataType})
		result.Matches[row.ID] = semantic_search.Match{SortScore: row.Score, CenterDistance: &row.CenterDistance}
	}
	if len(table.Orders) != len(find.KyouSortTypes) {
		t.Errorf("表にある並び順 = %d 種, want %d 種", len(table.Orders), len(find.KyouSortTypes))
	}
	for _, sortType := range find.KyouSortTypes {
		for range 20 {
			rand.Shuffle(len(kyous), func(i, j int) { kyous[i], kyous[j] = kyous[j], kyous[i] })
			SortKyous(kyous, sortType, result)
			got := []string{}
			for _, kyou := range kyous {
				got = append(got, kyou.ID+"/"+kyou.DataType)
			}
			if !slices.Equal(got, table.Orders[sortType]) {
				t.Fatalf("%s = %v, want %v", sortType, got, table.Orders[sortType])
			}
		}
	}
}
