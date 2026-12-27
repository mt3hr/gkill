package gkill_server_api

import (
	"encoding/json"
	"fmt"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// newAccountDnoteJSONData は、新しく作ったアカウントの集計ビュー（Dnote）の最初の定義を返す。
//
// 何も入っていないと、集計ビューを開いても空のタブが1つあるだけで、何ができるのか分からない。
// 支出・収入・気分と、支出の店ごとの内訳を最初から入れておく（利用者があとから消したり変えたりしてよい）。
// 題名はアカウントを作った人の言語で入れる（保存されるのは文字列なので、あとから言語を変えても変わらない）。
//
// 入れるのはアカウントを作るとき（handle_add_account.go と、初めて起動したときの admin）だけ。
// デフォルト値（DNOTE_JSON_DATA = null）は変えない ―― デフォルト値は「その端末の設定がまだ無い」ときにも使われるので、
// 変えると今いる利用者にも入ってしまう（NewAccountDefaultPage と同じ理由）。
func newAccountDnoteJSONData(localeName string) (*json.RawMessage, error) {
	localizer := api.GetLocalizer(localeName)
	t := func(id string) string {
		return localizer.MustLocalizeMessage(&i18n.Message{ID: id})
	}
	typePredicate := func(dataType string) map[string]any {
		return map[string]any{"type": "DataTypePrefixPredicate", "value": dataType}
	}
	and := func(predicates ...map[string]any) map[string]any {
		return map[string]any{"logic": "AND", "type": "AndPredicate", "predicates": predicates}
	}
	item := func(title string, aggregateTarget string, predicate map[string]any) map[string]any {
		return map[string]any{
			"id":               GenerateNewID(),
			"prefix":           "",
			"suffix":           "",
			"title":            title,
			"aggregate_target": map[string]any{"type": aggregateTarget},
			"predicate":        predicate,
		}
	}
	// 支出は負の金額、収入は正の金額（支出の記録は金額を負で保存する）
	expense := and(typePredicate("nlog"), map[string]any{"type": "NlogAmountLessThanPredicate", "value": 0})
	income := and(typePredicate("nlog"), map[string]any{"type": "NlogAmountGreaterThanPredicate", "value": 0})

	expenseByShop := item(t("DNOTE_DEFAULT_EXPENSE_BY_SHOP_TITLE"), "AggregateSumNlogAmount", expense)
	expenseByShop["key_getter"] = map[string]any{"type": "NlogShopNameGetter"}
	// 並べ替えは絶対値で比べる（dnote-list-sort.ts）ので、降順にすると多く使った店が上に来る
	expenseByShop["sort_target"] = "value"
	expenseByShop["sort_order"] = "desc"

	definitions := []map[string]any{{
		"name": t("DNOTE_DEFINITION_DEFAULT_NAME"),
		"dnote_item_table_view_data": [][]map[string]any{{
			item(t("DNOTE_DEFAULT_EXPENSE_TITLE"), "AggregateSumNlogAmount", expense),
			item(t("DNOTE_DEFAULT_INCOME_TITLE"), "AggregateSumNlogAmount", income),
			item(t("DNOTE_DEFAULT_MOOD_TITLE"), "AggregateAverageLantanaMood", and(typePredicate("lantana"))),
		}},
		"dnote_list_item_table_view_data":   []map[string]any{expenseByShop},
		"dnote_trend_graph_view_data":       []map[string]any{},
		"dnote_correlation_graph_view_data": []map[string]any{},
	}}
	data, err := json.Marshal(definitions)
	if err != nil {
		return nil, fmt.Errorf("error at marshal new account dnote json data: %w", err)
	}
	raw := json.RawMessage(data)
	return &raw, nil
}
