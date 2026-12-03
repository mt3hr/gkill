package find

// EntityDataTypeProjections は「エンティティ名 → その記録が検索結果に出るときの射影名」の唯一の表。
//
// data_type には語彙が2つある。検索結果と add_* / update_* の応答が返すのは射影名
// （mi_create / timeis_start …）、delete / restore / history が受理するのはエンティティ名（mi / timeis …。
// MCP 側の対応表は constants.go の PROJECTION_TO_ENTITY_DATA_TYPE で、射影名→エンティティ名の向き）。
// MCP の data_types は検索結果の射影名に対する完全一致なので、エンティティ名をそのまま渡すと
// 「既知の値なのに必ず0件」になっていた —— knownMCPDataTypes が素の mi / timeis / mirekyou を
// 既知として通す一方、Kyou の DataType にその値は SQL が射影名を焼き込むため決して入らない
// （実利用報告: ["timeis","mi","idf"] が idf 単体と同じ件数で警告ゼロ）。
// エンティティ名は全射影へ展開して受理する（gkill_server_api の expandMCPDataTypes。ADR-0623）。
//
// 射影の一覧は knownMCPDataTypes・miProjectionDataTypes（gkill_server_api の
// mcpEntityDataTypeProjections はこの表の別名）と、data_types による rep の刈り込み
// （api/find_filter_data_types.go）もここから引く（表を2つ持たない。ADR-0611）。
// 検索の刈り込みが api パッケージから引くので、MCP ハンドラのパッケージではなくここに置く。
var EntityDataTypeProjections = map[string][]string{
	"timeis":   {"timeis_start", "timeis_end"},
	"mi":       {"mi_create", "mi_check", "mi_limit", "mi_start", "mi_end"},
	"mirekyou": {"mirekyou_create", "mirekyou_check", "mirekyou_limit", "mirekyou_start", "mirekyou_end"},
}

// DataTypesOfEntity はエンティティ名（または射影を持たない data_type）を、
// 検索結果の Kyou が持ちうる data_type の並びにする。
// 射影を持つもの（timeis / mi / mirekyou）は全射影、それ以外はその値1つ。
// 返すスライスは表と共有しうるので、呼び出し側は書き換えないこと。
func DataTypesOfEntity(entity string) []string {
	if projections, ok := EntityDataTypeProjections[entity]; ok {
		return projections
	}
	return []string{entity}
}
