package find

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// keywordsCase は testdata/keywords.json の1行。同じ表を画面側の
// src/client/__tests__/unit/api/find-kyou-query.test.ts も読む（語の分け方が食い違ったら、どちらかのテストが失敗する）。
type keywordsCase struct {
	Name     string   `json:"name"`
	Keywords string   `json:"keywords"`
	Words    []string `json:"words"`
	NotWords []string `json:"not_words"`
}

func loadKeywordsCases(t *testing.T) []keywordsCase {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", "keywords.json"))
	if err != nil {
		t.Fatalf("read keywords.json: %v", err)
	}
	var cases []keywordsCase
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatalf("parse keywords.json: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("keywords.json に1件も無い")
	}
	return cases
}

// 画面が保存する形（words / timeis_words は空配列で、語は keywords にだけある）を、語へ分けて読む。
func TestParseClientFindQueryJSON_SplitsKeywords(t *testing.T) {
	for _, testCase := range loadKeywordsCases(t) {
		t.Run(testCase.Name, func(t *testing.T) {
			raw, err := json.Marshal(map[string]any{
				"keywords": testCase.Keywords, "words": []string{}, "not_words": []string{},
				"timeis_keywords": testCase.Keywords, "timeis_words": []string{}, "timeis_not_words": []string{},
			})
			if err != nil {
				t.Fatal(err)
			}
			query, err := ParseClientFindQueryJSON(raw)
			if err != nil {
				t.Fatalf("ParseClientFindQueryJSON: %v", err)
			}
			if !slices.Equal(query.Words, testCase.Words) || !slices.Equal(query.NotWords, testCase.NotWords) {
				t.Errorf("ワード = %q 除外 %q, want %q 除外 %q", query.Words, query.NotWords, testCase.Words, testCase.NotWords)
			}
			if !slices.Equal(query.TimeIsWords, testCase.Words) || !slices.Equal(query.TimeIsNotWords, testCase.NotWords) {
				t.Errorf("状況 = %q 除外 %q, want %q 除外 %q", query.TimeIsWords, query.TimeIsNotWords, testCase.Words, testCase.NotWords)
			}
		})
	}
}

func TestParseClientFindQueryJSON_KeepsTheRest(t *testing.T) {
	for _, testCase := range []struct {
		name string
		raw  string
		want FindQuery
	}{
		{
			name: "keywords が無ければ、書かれた語のまま",
			raw:  `{"words": ["a b"], "not_words": ["c"], "words_and": true}`,
			want: FindQuery{Words: []string{"a b"}, NotWords: []string{"c"}, WordsAnd: true},
		},
		{
			name: "keywords が空白だけなら、書かれた語を消さない",
			raw:  `{"keywords": " ", "words": ["a"]}`,
			want: FindQuery{Words: []string{"a"}},
		},
		{
			name: "使っていない条件（null）は、keywords に文字が残っていても使わない",
			raw:  `{"keywords": "a", "words": null, "not_words": null, "timeis_keywords": "b", "tags": ["TagA"]}`,
			want: FindQuery{Tags: []string{"TagA"}},
		},
		{
			name: "状況の空配列は「いずれかの打刻の間」なので空のまま残す",
			raw:  `{"timeis_keywords": "", "timeis_words": [], "timeis_not_words": []}`,
			want: FindQuery{TimeIsWords: []string{}, TimeIsNotWords: []string{}},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := ParseClientFindQueryJSON([]byte(testCase.raw))
			if err != nil {
				t.Fatalf("ParseClientFindQueryJSON: %v", err)
			}
			// null と [] を区別して比べるため JSON にする
			gotJSON, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			wantJSON, err := json.Marshal(&testCase.want)
			if err != nil {
				t.Fatal(err)
			}
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("got  %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}

	if _, err := ParseClientFindQueryJSON([]byte(`{broken`)); err == nil {
		t.Error("不正な JSON がエラーにならない（共有では、条件なしとして全部公開してしまう）")
	}
}
