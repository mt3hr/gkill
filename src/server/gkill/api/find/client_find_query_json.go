package find

// 読むときに分ける理由（保存するときに直さない理由）と却下案:
// documents/adr/0119-split-keywords-when-reading-client-query.md

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParseClientFindQueryJSON は、画面の列や設定に保存された検索条件の JSON を FindQuery として読みます。
//
// **画面が作った条件を検索に使うときは、json.Unmarshal ではなく必ずこれを通すこと。**
// 画面の条件では、入力した語は keywords / timeis_keywords（入力した文字のまま）にだけ入っていて、
// words / timeis_words は「この条件を使う」ことを表す空配列です。画面は検索の直前に
// parse_words_and_not_words()（find-kyou-query.ts）で語へ分けますが、共有・HTML 出力・設定から
// 読む条件はその手前のものなので、そのまま読むとワードの条件が**エラーも出ずに外れます**
// （共有ページでは、見えていたものより多くの記録が公開される）。
//
// keywords の無い条件（MCP や API で words を直接書いたもの）は、書かれたとおりに読みます。
// 組み合わせた条件（and / or）の中の keywords も、同じように分けます。
// 旧形式（use_* フラグ）は扱いません。混ざりうるものは先に MigrateLegacyFindQueryJSON を通してください。
func ParseClientFindQueryJSON(raw []byte) (*FindQuery, error) {
	return parseClientFindQueryJSON(raw, 0)
}

func parseClientFindQueryJSON(raw []byte, depth int) (*FindQuery, error) {
	if depth > MaxCombinationDepth {
		return nil, fmt.Errorf("and / or can be nested up to %d levels", MaxCombinationDepth)
	}
	var client struct {
		FindQuery
		Keywords       string `json:"keywords"`
		TimeIsKeywords string `json:"timeis_keywords"`
		// FindQuery の And / Or へ直に読むと、中の条件の keywords がエラーも出ずに捨てられるので、1つずつこの関数で読む
		And []json.RawMessage `json:"and"`
		Or  []json.RawMessage `json:"or"`
	}
	if err := json.Unmarshal(raw, &client); err != nil {
		return nil, err
	}
	query := client.FindQuery
	for _, list := range []struct {
		raws    []json.RawMessage
		queries *[]FindQuery
	}{{client.And, &query.And}, {client.Or, &query.Or}} {
		if list.raws == nil {
			continue
		}
		*list.queries = make([]FindQuery, 0, len(list.raws))
		for _, rawChild := range list.raws {
			child, err := parseClientFindQueryJSON(rawChild, depth+1)
			if err != nil {
				return nil, err
			}
			*list.queries = append(*list.queries, *child)
		}
	}
	if query.HasWordFilter() {
		if words, notWords := splitKeywords(client.Keywords); len(words)+len(notWords) != 0 {
			query.Words, query.NotWords = words, notWords
		}
	}
	if query.HasTimeIsFilter() {
		if words, notWords := splitKeywords(client.TimeIsKeywords); len(words)+len(notWords) != 0 {
			query.TimeIsWords, query.TimeIsNotWords = words, notWords
		}
	}
	return &query, nil
}

// splitKeywords は入力した文字を、半角・全角の空白で語と除外語へ分けます。
//
// Mirrors: parse_words_and_not_words（src/client/classes/api/find_query/find-kyou-query.ts）。
// 先頭の "-" は除外を表し、1つだけ取り除く（"--a" の除外語は "-a"）。"-" だけの語は次の語を除外にする。
// 両方が testdata/keywords.json の同じ表で検査されるので、片方だけ変えるとテストが失敗します。
func splitKeywords(keywords string) (words []string, notWords []string) {
	words, notWords = []string{}, []string{}
	nextIsNotWord := false
	for _, word := range strings.FieldsFunc(keywords, func(r rune) bool { return r == ' ' || r == '\u3000' }) {
		if rest, found := strings.CutPrefix(word, "-"); found {
			nextIsNotWord = true
			word = rest
		}
		if word == "" || word == "-" {
			continue
		}
		if nextIsNotWord {
			notWords = append(notWords, word)
		} else {
			words = append(words, word)
		}
		nextIsNotWord = false
	}
	return words, notWords
}
