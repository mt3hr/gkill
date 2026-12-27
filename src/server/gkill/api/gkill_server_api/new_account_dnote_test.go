package gkill_server_api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// 新しいアカウントの集計ビューの最初の定義（new_account_dnote.go）。
func TestNewAccountDnoteJSONData(t *testing.T) {
	raw, err := newAccountDnoteJSONData("en")
	if err != nil {
		t.Fatal(err)
	}
	type item struct {
		Title           string `json:"title"`
		AggregateTarget struct {
			Type string `json:"type"`
		} `json:"aggregate_target"`
		KeyGetter *struct {
			Type string `json:"type"`
		} `json:"key_getter"`
		SortOrder string `json:"sort_order"`
	}
	var definitions []struct {
		Name  string   `json:"name"`
		Items [][]item `json:"dnote_item_table_view_data"`
		Lists []item   `json:"dnote_list_item_table_view_data"`
	}
	if err := json.Unmarshal(*raw, &definitions); err != nil {
		t.Fatalf("集計ビューの定義の配列として読めない: %v", err)
	}
	if len(definitions) != 1 || len(definitions[0].Items) != 1 || len(definitions[0].Lists) != 1 {
		t.Fatalf("定義 = %+v, want タブ1つ・項目の列1つ・リスト1つ", definitions)
	}
	titles := []string{}
	for _, it := range definitions[0].Items[0] {
		titles = append(titles, it.Title)
	}
	// 題名はアカウントを作った人の言語で入る
	if strings.Join(titles, ",") != "Spent,Income,Mood" {
		t.Errorf("項目の題名 = %v, want 英語の Spent,Income,Mood", titles)
	}
	list := definitions[0].Lists[0]
	if list.KeyGetter == nil || list.KeyGetter.Type != "NlogShopNameGetter" || list.SortOrder != "desc" {
		t.Errorf("支出の内訳のリスト = %+v, want 店ごと・多く使った店が上（絶対値で比べるので desc）", list)
	}

	// 項目ごとに新しい ID を発行する（同じ ID が2つあると、画面で編集したときに別の項目まで変わる）
	again, _ := newAccountDnoteJSONData("en")
	if string(*raw) == string(*again) {
		t.Error("2回作って同じ JSON になった, want 項目の ID は毎回新しく発行する")
	}
}

// 使っている型の名前が、画面の集計の実装にあること（名前を変えたのにここを直し忘れると、その項目は読めずに消える）。
func TestNewAccountDnoteJSONData_TypesExistInClient(t *testing.T) {
	raw, err := newAccountDnoteJSONData("ja")
	if err != nil {
		t.Fatal(err)
	}
	clientDnoteDir := filepath.Join("..", "..", "..", "..", "client", "classes", "dnote")
	var source strings.Builder
	err = filepath.WalkDir(clientDnoteDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".ts") {
			return err
		}
		data, err := os.ReadFile(path)
		source.Write(data)
		return err
	})
	if err != nil {
		t.Fatalf("画面の集計の実装を読めない: %v", err)
	}
	for _, typeName := range []string{"AndPredicate", "DataTypePrefixPredicate", "NlogAmountLessThanPredicate", "NlogAmountGreaterThanPredicate",
		"AggregateSumNlogAmount", "AggregateAverageLantanaMood", "NlogShopNameGetter"} {
		if !strings.Contains(string(*raw), `"`+typeName+`"`) {
			t.Errorf("%s を使っていない（このテストの一覧を直す）", typeName)
		}
		if !strings.Contains(source.String(), `"`+typeName+`"`) {
			t.Errorf("%s が画面の集計の実装（src/client/classes/dnote）に無い", typeName)
		}
	}
}
