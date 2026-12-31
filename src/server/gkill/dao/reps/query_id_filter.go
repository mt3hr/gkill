package reps

import "github.com/mt3hr/gkill/src/server/gkill/api/find"

// queryIDFilter は、SQL を使わずに1件ずつ判定する rep（git の作業フォルダ・プラグイン）が使う、
// query.IDs による絞り込み。検索1回につき1回だけ集合を作る。
//
// **nil は「指定なし」（全部通す）、空の集合は「0件」。** 取り違えると、検索結果が0件の共有ページ
// （ログイン不要）に、共有していない記録の中身が全部出る。
type queryIDFilter map[string]struct{}

func newQueryIDFilter(query *find.FindQuery) queryIDFilter {
	if query == nil || query.IDs == nil {
		return nil
	}
	ids := make(queryIDFilter, len(query.IDs))
	for _, id := range query.IDs {
		ids[id] = struct{}{}
	}
	return ids
}

func (f queryIDFilter) matches(id string) bool {
	if f == nil {
		return true
	}
	_, exist := f[id]
	return exist
}
