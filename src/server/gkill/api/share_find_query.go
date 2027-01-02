package api

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// ReleaseAllSelectedInNot は、共有する検索条件（JSON）のうち、Not の中で「全部の記録保管場所」「全部のタグ」を
// 選んでいる所を、null（絞らない）に書き換えて返す。
//
// 画面の条件は、全部を選んでいても名前を並べて持つ。そのまま保存すると、共有した後に記録保管場所やタグが1つ増えただけで
// 「一部だけを選んだ Not」に変わり、除いたはずの記録と位置が、同じ URL を開いた相手に渡り始める。
// 書き換える所が無いときと、条件として読めないときは、受け取ったものをそのまま返す。
func ReleaseAllSelectedInNot(ctx context.Context, repositories *reps.GkillRepositories, findQueryJSON string) (string, error) {
	query := &find.FindQuery{}
	if err := json.Unmarshal([]byte(findQueryJSON), query); err != nil {
		return findQueryJSON, nil
	}
	if !hasSelectionInNot(query, false) {
		return findQueryJSON, nil
	}
	allRepNames, err := repositories.GetAllRepNames(ctx)
	if err != nil {
		return "", fmt.Errorf("error at get all rep names: %w", err)
	}
	allTagNames, err := readSelectableTagNames(ctx, repositories, query)
	if err != nil {
		return "", err
	}

	// 知らない欄を消さないように、読んだ JSON の該当する欄だけを書き換える
	decoder := json.NewDecoder(bytes.NewReader([]byte(findQueryJSON)))
	decoder.UseNumber()
	root := map[string]any{}
	if err := decoder.Decode(&root); err != nil {
		return "", fmt.Errorf("error at decode find query: %w", err)
	}
	isChanged := false
	var release func(raw map[string]any, condition *find.FindQuery, isNegated bool)
	release = func(raw map[string]any, condition *find.FindQuery, isNegated bool) {
		isNegated = isNegated || condition.Not
		if isNegated && condition.Reps != nil && containsAll(condition.Reps, allRepNames) {
			raw["reps"], isChanged = nil, true
		}
		if isNegated && containsNoTags(condition.Tags) && !condition.TagsAnd && containsAll(condition.Tags, allTagNames) {
			raw["tags"], isChanged = nil, true
		}
		for key, children := range map[string][]find.FindQuery{"and": condition.And, "or": condition.Or} {
			rawChildren, _ := raw[key].([]any)
			for i := range min(len(children), len(rawChildren)) {
				if rawChild, ok := rawChildren[i].(map[string]any); ok {
					release(rawChild, &children[i], isNegated)
				}
			}
		}
	}
	release(root, query, false)
	if !isChanged {
		return findQueryJSON, nil
	}
	released, err := json.Marshal(root)
	if err != nil {
		return "", fmt.Errorf("error at encode find query: %w", err)
	}
	return string(released), nil
}

// hasSelectionInNot は、Not の中に、記録保管場所かタグを選んでいる条件があるかを返す。
func hasSelectionInNot(query *find.FindQuery, isNegated bool) bool {
	isNegated = isNegated || query.Not
	if isNegated && (query.Reps != nil || query.Tags != nil) {
		return true
	}
	has := func(child find.FindQuery) bool { return hasSelectionInNot(&child, isNegated) }
	return slices.ContainsFunc(query.And, has) || slices.ContainsFunc(query.Or, has)
}
