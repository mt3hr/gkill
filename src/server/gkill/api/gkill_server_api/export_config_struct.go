package gkill_server_api

// 「HTML で出力」したファイルへ埋め込む ApplicationConfig の木（タグ・記録保管場所・
// 端末・記録種別）から、**チェックされていなかったノードを取り除く**。
//
// 木は利用者が設定画面で並べたもので、出力に含めなかったタグ名・rep 名まで入っている。
// そのまま埋め込むと、渡した相手に「ほかにこういうタグがある」と伝わってしまう。
// **表示を止めるだけでは足りない** —— ファイルの中に残っていれば読まれる。

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

// exportStructNameKeys は木ごとの「葉が持つ名前の欄」。
// クライアントのデータクラス（tag-struct-element-data.ts ほか）と対。
const (
	exportStructTagNameKey     = "tag_name"
	exportStructRepNameKey     = "rep_name"
	exportStructDeviceNameKey  = "device_name"
	exportStructRepTypeNameKey = "rep_type_name"
	exportStructMiBoardNameKey = "board_name"
)

// exportMiAllBoardKey はボードツリーの「すべて」の判定用の特別な値。
// クライアントの MI_ALL_BOARD_KEY（mi-board-names.ts）と同じ値であること ——
// ずれると、出力した mi のサイドバーから「すべて」の列を選べなくなる。
// ロケール非依存の固定値で、表示名（name）だけが訳語になる。
const exportMiAllBoardKey = "すべて"

// exportAllowedNames は埋め込んでよい名前の一覧。
// nil は「絞らない」（その列は全部を出すと決めた列なので、ここで削ると本人の意図より狭くなる）。
type exportAllowedNames struct {
	Tags     map[string]bool
	Reps     map[string]bool
	RepTypes map[string]bool
	Devices  map[string]bool
	// MiBoards は mi のボード名。列の MiBoardName から集める（1列1ボード）。
	// **nil のときは絞らない** —— mi_board_name が nil の列（「すべて」）が
	// 1本でもあれば、その列はボードをまたいで全部を出すと決めた列なので、
	// 木から取り除くと本人の意図より狭くなる。rykv の出力では常に nil（ボードツリーを使わない）。
	MiBoards map[string]bool
}

// collectExportAllowedNames は列の検索条件から、チェックされていた名前を集める。
//
// **非 nil の空配列は「0件指定」**なので、空の集合としてそのまま扱う（絞らないではない）。
// 1列でも nil なら、その欄は絞らない。
func collectExportAllowedNames(columns []find.FindQuery) *exportAllowedNames {
	columns = slices.Clone(columns)
	for i := range columns {
		column := &columns[i]
		column.Tags, column.Reps, column.RepTypes =
			exportNamesInCombination(column, func(q *find.FindQuery) []string { return q.Tags }),
			exportNamesInCombination(column, func(q *find.FindQuery) []string { return q.Reps }),
			exportNamesInCombination(column, func(q *find.FindQuery) []string { return q.RepTypes })
	}
	allowed := &exportAllowedNames{
		Tags:     map[string]bool{},
		Reps:     map[string]bool{},
		RepTypes: map[string]bool{},
		Devices:  map[string]bool{},
	}
	for i := range columns {
		if columns[i].Tags == nil {
			allowed.Tags = nil
		}
		if columns[i].Reps == nil {
			allowed.Reps = nil
		}
		if columns[i].RepTypes == nil {
			allowed.RepTypes = nil
		}
	}
	for i := range columns {
		if allowed.Tags != nil {
			for _, tag := range columns[i].Tags {
				allowed.Tags[tag] = true
			}
		}
		if allowed.Reps != nil {
			for _, repName := range columns[i].Reps {
				allowed.Reps[repName] = true
			}
		}
		if allowed.RepTypes != nil {
			for _, repType := range columns[i].RepTypes {
				allowed.RepTypes[repType] = true
			}
		}
	}

	// 端末と記録種別は rep 名から導く。
	//
	// **端末には検索条件の欄が無く、記録種別の欄（RepTypes）はサイドバーが使っていない**
	// （チェックはクライアント専用の rep_types_in_sidebar に入り、実際の絞り込みは reps で行われる）。
	// そのため、どちらも許された rep 名から導く。規則はクライアントと同じ
	// （application-config.ts の get_device_from_rep_name / get_rep_type_from_rep_name。
	// rep 名は `<種別>_<端末>_<日付>`）。ずれるとその木だけ空になるか、外したはずの名前が残る。
	if allowed.Reps == nil {
		allowed.Devices = nil
	} else {
		for repName := range allowed.Reps {
			if device := exportDeviceFromRepName(repName); device != "" {
				allowed.Devices[device] = true
			} else {
				// 3つに割れない rep 名からは端末名が分からない。その場合に使うのが「なし」
				allowed.Devices["なし"] = true
			}
		}
	}

	// 記録種別。RepTypes が明示されていればそれを優先し、無ければ rep 名から導く。
	// （最初のループで RepTypes が nil なら「絞らない」になっているので、
	//  rep から導けるときだけ作り直す）
	if len(allowed.RepTypes) == 0 && allowed.Reps != nil {
		allowed.RepTypes = map[string]bool{}
		for repName := range allowed.Reps {
			if repType := exportRepTypeFromRepName(repName); repType != "" {
				allowed.RepTypes[repType] = true
			}
		}
	}
	return allowed
}

// exportNamesInCombination は、組み合わせた条件のどこかでチェックされていた名前を全部集める。nil は「絞らない」。
// or は、1つでも絞らない条件があれば nil。and は、絞っている条件が1つでもあれば、その名前だけにする
// （外側だけを見ると、組み合わせた列の外側は必ず nil なので、チェックしていない名前まで全部埋め込まれる）。
func exportNamesInCombination(query *find.FindQuery, namesOf func(*find.FindQuery) []string) []string {
	names := slices.Clone(namesOf(query))
	add := func(more []string) {
		if more != nil {
			names = append(append([]string{}, names...), more...)
		}
	}
	for i := range query.And {
		add(exportNamesInCombination(&query.And[i], namesOf))
	}
	either := []string{}
	for i := range query.Or {
		more := exportNamesInCombination(&query.Or[i], namesOf)
		if more == nil {
			return names
		}
		either = append(either, more...)
	}
	if len(query.Or) != 0 {
		add(either)
	}
	return names
}

// removeExportTagNames は、埋め込む列の条件からタグの条件を外す。タグを含めずに出力するときに使う。
//
// 記録側にタグが無いので、残すと出力先でどの記録も条件に合わなくなる。タグ名も渡した相手に読まれる。
//
// ふつうの条件は null（絞らない）、Not で裏返る条件は空の配列（どれにも合わない → 裏返すと全部残る）にする。
// 裏返る条件まで null にすると、「タグAではない」が「どれにも合わない」に変わって0件になる。
// クライアントの without_tag_conditions（find-query-tree.ts）と同じ決まり。
func removeExportTagNames(raw json.RawMessage) (json.RawMessage, error) {
	return rewriteExportQuery(raw, func(condition map[string]any, isNegated bool) {
		// 項目が無いときは、クライアントが空の配列（0件）として読む
		tags, hasTags := condition["tags"]
		if isNegated && (!hasTags || tags != nil) {
			condition["tags"] = []any{}
		} else {
			condition["tags"] = nil
		}
		condition["hide_tags"] = []any{}
		condition["timeis_tags"] = nil
	})
}

// removeExportUnusedKeywords は、埋め込む列の条件から、使っていない検索語の文字を消す。
//
// 「ワード」「状況」のチェックを外しても、画面は付け直したときに戻せるように keywords / timeis_keywords を持ち続ける。
// そのまま埋め込むと、渡した相手にファイルの中を読まれる。
//
// 使っているかは null かどうかだけで決める（空の配列は「使っている」）。使っている語は残す ——
// 出力先のサイドバーは、この文字から条件を作り直す。
func removeExportUnusedKeywords(raw json.RawMessage) (json.RawMessage, error) {
	return rewriteExportQuery(raw, func(condition map[string]any, _ bool) {
		for _, group := range []struct {
			keywords string
			usedBy   []string
		}{
			{"keywords", []string{"words", "not_words", "semantic_text"}},
			{"timeis_keywords", []string{"timeis_words", "timeis_not_words"}},
		} {
			if _, exist := condition[group.keywords]; !exist {
				continue
			}
			if !slices.ContainsFunc(group.usedBy, func(key string) bool { return condition[key] != nil }) {
				condition[group.keywords] = ""
			}
		}
	})
}

// rewriteExportQuery は、埋め込む列の条件を JSON のまま書き換える。rewrite は、組み合わせた条件（and / or）の中も含めて、
// 条件1つにつき1回呼ばれる。isNegated は、外側の Not も数えて、その条件が裏返るか。
//
// find.FindQuery には変換しない（query_id など、画面だけの項目が消える）。
func rewriteExportQuery(raw json.RawMessage, rewrite func(condition map[string]any, isNegated bool)) (json.RawMessage, error) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	// 数値を float64 に丸めない
	decoder.UseNumber()
	var query map[string]any
	if err := decoder.Decode(&query); err != nil {
		return nil, fmt.Errorf("error at parse export column query: %w", err)
	}
	rewriteExportCondition(query, false, rewrite)
	rewritten, err := json.Marshal(query)
	if err != nil {
		return nil, fmt.Errorf("error at marshal export column query: %w", err)
	}
	return json.RawMessage(rewritten), nil
}

func rewriteExportCondition(condition map[string]any, isNegated bool, rewrite func(condition map[string]any, isNegated bool)) {
	if isNot, _ := condition["not"].(bool); isNot {
		isNegated = !isNegated
	}
	rewrite(condition, isNegated)
	for _, key := range []string{"and", "or"} {
		children, _ := condition[key].([]any)
		for _, child := range children {
			if childCondition, ok := child.(map[string]any); ok {
				rewriteExportCondition(childCondition, isNegated, rewrite)
			}
		}
	}
}

// collectExportAllowedMiBoards は列の検索条件から、埋め込んでよいボード名を集める。
//
// mi の列は1本につきボード1つ（`mi_board_name`）で、nil が「すべて」を意味する。
// nil の列が1本でもあれば絞らない（nil を返す）。
// 「すべて」の判定用の特別な値ノードは実在のボードではないので、常に残す。
//
// rykv の出力ではこの関数を呼ばない（ボードツリーは使わないので取り除く必要が無い）。
func collectExportAllowedMiBoards(columns []find.FindQuery) map[string]bool {
	boards := map[string]bool{}
	for i := range columns {
		if columns[i].MiBoardName == nil {
			return nil
		}
		boards[*columns[i].MiBoardName] = true
	}
	// 判定用の特別な値は実在のボードではないので、取り除かれないように入れておく
	boards[exportMiAllBoardKey] = true
	return boards
}

// exportDeviceFromRepName は rep 名から端末名を導く。
// クライアントの get_device_from_rep_name と同じ規則にすること。
func exportDeviceFromRepName(repName string) string {
	splited := strings.Split(repName, "_")
	if len(splited) != 3 {
		return ""
	}
	return splited[1]
}

// exportRepTypeFromRepName は rep 名から記録種別を導く。
// クライアントの get_rep_type_from_rep_name と同じ規則にすること
// （**3つに割れないときは rep 名そのものが種別**。端末と違って null にはならない）。
func exportRepTypeFromRepName(repName string) string {
	splited := strings.Split(repName, "_")
	if len(splited) != 3 {
		return repName
	}
	return splited[0]
}

// pruneExportApplicationConfigStructs は埋め込む前に木から不要なノードを取り除く。
//
// 木は *json.RawMessage（設定 DB に入っていた JSON そのまま）なので、
// 一般的な map としてたどる。末端のノードは名前が許されているものだけ、
// フォルダ（is_dir）は中身が残ったものだけを残す。ルートは必ず残す。
func pruneExportApplicationConfigStructs(config *user_config.ApplicationConfig, allowed *exportAllowedNames) error {
	targets := []struct {
		raw     **json.RawMessage
		nameKey string
		names   map[string]bool
	}{
		{&config.TagStruct, exportStructTagNameKey, allowed.Tags},
		{&config.RepStruct, exportStructRepNameKey, allowed.Reps},
		{&config.DeviceStruct, exportStructDeviceNameKey, allowed.Devices},
		{&config.RepTypeStruct, exportStructRepTypeNameKey, allowed.RepTypes},
		// ボードツリー。mi の出力だけ非 nil になる（rykv はボードツリーを使わない）。
		// 取り除かないと、出力に含めなかったボード名が渡した相手に読まれる
		{&config.MiBoardStruct, exportStructMiBoardNameKey, allowed.MiBoards},
	}
	for _, target := range targets {
		if target.names == nil || *target.raw == nil {
			// 絞らない欄、または木そのものが無い（設定画面を一度も触っていない利用者）
			continue
		}
		pruned, err := pruneExportStructJSON(**target.raw, target.nameKey, target.names)
		if err != nil {
			return fmt.Errorf("error at prune export struct %s: %w", target.nameKey, err)
		}
		*target.raw = &pruned
	}
	return nil
}

// pruneExportStructJSON は木1つから不要なノードを取り除いて JSON へ戻す。
func pruneExportStructJSON(raw json.RawMessage, nameKey string, names map[string]bool) (json.RawMessage, error) {
	var root any
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, fmt.Errorf("error at parse struct json: %w", err)
	}
	node, ok := root.(map[string]any)
	if !ok {
		// 木として読めない（null など）。触らずそのまま返す
		return raw, nil
	}
	// ルートは必ず残す。中身だけ取り除く
	node["children"] = pruneExportStructChildren(node["children"], nameKey, names)
	pruned, err := json.Marshal(node)
	if err != nil {
		return nil, fmt.Errorf("error at marshal pruned struct: %w", err)
	}
	return json.RawMessage(pruned), nil
}

// pruneExportStructChildren は子の一覧から不要なノードを取り除く。残るものが無ければ空の配列を返す
// （null にすると、クライアントが「まだ読み込んでいない」と見分けられない）。
func pruneExportStructChildren(children any, nameKey string, names map[string]bool) []any {
	list, ok := children.([]any)
	if !ok {
		return []any{}
	}
	kept := []any{}
	for _, child := range list {
		node, ok := child.(map[string]any)
		if !ok {
			continue
		}
		originalChildren, hasChildren := node["children"].([]any)
		survivors := pruneExportStructChildren(node["children"], nameKey, names)
		name, _ := node[nameKey].(string)
		isDir, _ := node["is_dir"].(bool)

		// **子を持つノードは、残る子が1つも無ければ親ごと消す。**
		// 親自身がチェックされていても消す（中身が空のフォルダだけが残っても意味が無く、
		// フォルダの名前そのものが出力に含めなかった区分を伝えてしまう）。
		// フォルダの名前はタグ名の欄に入ることがある（木の編集画面が folder_name をコピーする）ので、
		// 「名前が許されているか」だけで判断すると空の親が残る
		if hasChildren && len(originalChildren) != 0 {
			if len(survivors) == 0 {
				continue
			}
			node["children"] = survivors
			kept = append(kept, node)
			continue
		}

		// 子を持たない葉。名前が許されているときだけ残す
		if name == "" || !names[name] {
			continue
		}
		if isDir {
			node["children"] = survivors
		}
		kept = append(kept, node)
	}
	return kept
}
