package find

import "strings"

// EntityDataTypeProjections は「エンティティ名 → その記録が検索結果に出るときの data_type 名」の対応表（定義はここだけ）。
//
// data_type の値には2種類ある。検索結果と add_* / update_* の応答が返すのは「どの時刻の行か」まで含む名前
// （mi_create / timeis_start …）、delete / restore / history が受け付けるのはエンティティ名（mi / timeis …。
// MCP 側の対応表は constants.go の PROJECTION_TO_ENTITY_DATA_TYPE で、こちらとは逆向き）。
// MCP の data_types は検索結果の data_type に対する完全一致なので、エンティティ名をそのまま渡すと
// 「既知の値なのに必ず0件」になっていた —— knownMCPDataTypes が mi / timeis / mirekyou を
// 既知として通す一方、Kyou の DataType にその値は SQL が mi_create などの名前を入れるため決して入らない
// （実利用報告: ["timeis","mi","idf"] が idf 単体と同じ件数で警告ゼロ）。
// エンティティ名は対応する全部の data_type へ展開して受け付ける（gkill_server_api の expandMCPDataTypes。ADR-0623）。
//
// data_type の一覧は knownMCPDataTypes・miProjectionDataTypes（gkill_server_api の
// mcpEntityDataTypeProjections はこの表の別名）と、data_types による 検索する rep の絞り込み
// （api/find_filter_data_types.go）もここから引く（表を2つ持たない。ADR-0611）。
// 検索する rep の絞り込みが api パッケージから参照するので、MCP ハンドラのパッケージではなくここに置く。
var EntityDataTypeProjections = map[string][]string{
	"timeis":   {"timeis_start", "timeis_end"},
	"mi":       {"mi_create", "mi_check", "mi_limit", "mi_start", "mi_end"},
	"mirekyou": {"mirekyou_create", "mirekyou_check", "mirekyou_limit", "mirekyou_start", "mirekyou_end"},
}

// DataTypesOfEntity はエンティティ名（または1件が1行でしか出ない data_type）を、
// 検索結果の Kyou が持ちうる data_type の並びにする。
// 複数の data_type で出るもの（timeis / mi / mirekyou）はその全部、それ以外はその値1つ。
// 返すスライスは表と共有しうるので、呼び出し側は書き換えないこと。
func DataTypesOfEntity(entity string) []string {
	if projections, ok := EntityDataTypeProjections[entity]; ok {
		return projections
	}
	return []string{entity}
}

// EntityOfDataType は、検索結果の data_type（mi_create / timeis_start など）を、記録の種類の名前へ変換する。
// 組み込みでないもの（プラグイン固有の data_type など）は、そのまま返す。
func EntityOfDataType(dataType string) string {
	switch {
	case strings.HasPrefix(dataType, "mirekyou_"): // "mi_" より先に見る
		return "mirekyou"
	case strings.HasPrefix(dataType, "mi_"):
		return "mi"
	case strings.HasPrefix(dataType, "timeis_"):
		return "timeis"
	}
	return dataType
}

// IsBuiltinKyouDataType は data_type が組み込みの種類（mi_create のような名前を含む）かを返す。
// 組み込みでないものがプラグイン固有の記録で、画面はプラグインに問い合わせた HTML で表示する。
func IsBuiltinKyouDataType(dataType string) bool {
	switch EntityOfDataType(dataType) {
	case "kmemo", "kc", "urlog", "nlog", "lantana", "rekyou", "idf", "git_commit_log", "mi", "timeis", "mirekyou":
		return true
	}
	return false
}
