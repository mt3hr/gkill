package find

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

func day(d int) *time.Time {
	t := time.Date(2024, 1, d, 0, 0, 0, 0, time.UTC)
	return &t
}

func TestValidateResultOptions_Combination(t *testing.T) {
	nested := func(depth int) string {
		return strings.Repeat(`{"or":[`, depth) + `{}` + strings.Repeat(`]}`, depth)
	}
	many := func(count int) string {
		return `{"or":[` + strings.TrimSuffix(strings.Repeat(`{},`, count), ",") + `]}`
	}
	for _, testCase := range []struct {
		name string
		raw  string
		// want はエラーに含まれる文（空ならエラーなし）
		want string
	}{
		{"使わない", `{"and": null, "or": null}`, ""},
		{"1つだけ", `{"or": [{"words": ["a"]}]}`, ""},
		{"空の or", `{"or": []}`, "or: must have at least one condition"},
		{"中の空の and", `{"or": [{}, {"and": []}]}`, "or[1].and: must have at least one condition"},
		{"入れ子の上限", nested(MaxCombinationDepth), ""},
		{"入れ子が深すぎる", nested(MaxCombinationDepth + 1), "nested up to 4 levels"},
		{"条件の数の上限", many(MaxCombinationConditions), ""},
		{"条件が多すぎる", many(MaxCombinationConditions + 1), "up to 16 conditions: 17"},
		{"中の not", `{"and": [{"not": true, "or": [{}, {"not": true}]}]}`, ""},
		{"いちばん外側の not", `{"not": true, "or": [{}]}`, "not: write it on a condition inside and / or"},
		{"中の使えない値", `{"and": [{"or": [{}, {"semantic_top_k": 0}]}]}`, "and[0].or[1]: semantic_top_k must be 1 or more"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			query := &FindQuery{}
			if err := json.Unmarshal([]byte(testCase.raw), query); err != nil {
				t.Fatal(err)
			}
			err := query.WithNormalizedWords().ValidateResultOptions()
			if testCase.want == "" && err != nil || testCase.want != "" && (err == nil || !strings.Contains(err.Error(), testCase.want)) {
				t.Errorf("err = %v, want %q", err, testCase.want)
			}
		})
	}
}

func TestOverallCalendarRange(t *testing.T) {
	period := func(start *time.Time, end *time.Time) FindQuery {
		return FindQuery{CalendarStartTime: start, CalendarEndTime: end}
	}
	for _, testCase := range []struct {
		name       string
		query      FindQuery
		start, end *time.Time
	}{
		{"組み合わせなし", period(day(1), day(9)), day(1), day(9)},
		{"or は全部を含む範囲", FindQuery{Or: []FindQuery{period(day(5), day(9)), period(day(1), day(3))}}, day(1), day(9)},
		{"or に制限なしがあれば制限なし", FindQuery{Or: []FindQuery{period(day(5), day(9)), period(nil, day(3))}}, nil, day(9)},
		{"and は重なるところ", FindQuery{And: []FindQuery{period(day(1), day(6)), period(day(4), nil)}}, day(4), day(6)},
		{"外側の期間とも重ねる", FindQuery{CalendarStartTime: day(2), Or: []FindQuery{period(day(1), day(3)), period(day(5), day(9))}}, day(2), day(9)},
		{"入れ子", FindQuery{And: []FindQuery{
			{Or: []FindQuery{period(day(1), day(3)), period(day(5), day(9))}},
			{Or: []FindQuery{period(day(2), day(4)), {}}},
		}}, day(1), day(9)},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			start, end := testCase.query.OverallCalendarRange()
			equal := func(a, b *time.Time) bool { return (a == nil) == (b == nil) && (a == nil || a.Equal(*b)) }
			if !equal(start, testCase.start) || !equal(end, testCase.end) {
				t.Errorf("= %v 〜 %v, want %v 〜 %v", start, end, testCase.start, testCase.end)
			}
		})
	}
}

func TestConditionInside(t *testing.T) {
	outer := &FindQuery{
		ForMi: true, IncludeCreateMi: true, MiSortType: LimitTime, OnlyLatestData: true, IncludeDeletedData: true, UpdateCache: true,
		SortType: KyouSortCreateTimeAsc, IsImageOnly: true, IDs: []string{"a", "b"}, CalendarStartTime: day(3),
		Tags: []string{"TagA"}, RepSelectionDataTypes: []string{"kmemo"},
	}
	child := &FindQuery{
		IDs: []string{"b", "c"}, CalendarStartTime: day(1), CalendarEndTime: day(5), Words: []string{"x"},
		IncludeEndMi: true, UpdateCache: true, SortType: KyouSortSemanticScore,
	}
	got := outer.ConditionInside(child)
	want := FindQuery{
		ForMi: true, IncludeCreateMi: true, MiSortType: LimitTime, OnlyLatestData: true, IncludeDeletedData: true,
		IsImageOnly: true, IDs: []string{"b"}, CalendarStartTime: day(3), CalendarEndTime: day(5), Words: []string{"x"},
		RepSelectionDataTypes: []string{"kmemo"},
	}
	if gotText, wantText := fmt.Sprintf("%+v", mustJSON(t, got)), fmt.Sprintf("%+v", mustJSON(t, &want)); gotText != wantText {
		t.Errorf("got  %s\nwant %s", gotText, wantText)
	}
	if !slices.Equal(got.RepSelectionDataTypes, want.RepSelectionDataTypes) {
		t.Errorf("RepSelectionDataTypes = %v", got.RepSelectionDataTypes)
	}
	if !child.UpdateCache || !child.IncludeEndMi || len(child.IDs) != 2 {
		t.Error("渡した条件を書き換えている")
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	b, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// 語の無いワードの条件や、中の条件へ渡す期間・IDs だけなら、外側の条件としては検索しない（全期間を読む検索が1回増えるため）。
func TestHasOwnFilter(t *testing.T) {
	for raw, want := range map[string]bool{
		`{}`:                             false,
		`{"words": [], "not_words": []}`: false,
		`{"ids": ["a"], "calendar_start_time": "2024-01-01T00:00:00Z"}`:    false,
		`{"is_image_only": true, "for_mi": true, "mi_check_state": "all"}`: false,
		`{"semantic_text": "a", "sort_type": "semantic_score"}`:            false,
		`{"tags_and": true, "mi_check_state": "checked"}`:                  false,
		`{"words": ["a"]}`:                                            true,
		`{"timeis_words": []}`:                                        true,
		`{"tags": []}`:                                                true,
		`{"hide_tags": ["TagA"]}`:                                     true,
		`{"for_mi": true, "mi_check_state": "checked"}`:               true,
		`{"period_of_time_week_of_days": []}`:                         true,
		`{"map_radius": 1, "map_latitude": 35, "map_longitude": 135}`: true,
		`{"playing_time": "2024-01-01T00:00:00Z"}`:                    true,
	} {
		query := &FindQuery{}
		if err := json.Unmarshal([]byte(raw), query); err != nil {
			t.Fatal(err)
		}
		if got := query.HasOwnFilter(); got != want {
			t.Errorf("%s = %v, want %v", raw, got, want)
		}
	}
}

func TestResultOptionsOfCombination(t *testing.T) {
	text := "a"
	inner := FindQuery{SemanticText: &text, Tags: []string{"TagA"}}
	query := FindQuery{SortType: KyouSortSemanticScore, Or: []FindQuery{{Words: []string{"x"}}, {And: []FindQuery{inner}}}}
	if got := query.EffectiveSortType(); got != KyouSortSemanticScore {
		t.Errorf("中に意味検索があるときの並び順 = %s", got)
	}
	copied := query
	copied.ClearResultOptions()
	if copied.HasSemanticFilterInAny() || copied.SortType != "" || len(copied.Or[1].And[0].Tags) != 1 {
		t.Errorf("外した後 = %+v", copied)
	}
	if !query.HasSemanticFilterInAny() {
		t.Error("浅いコピーの意味検索を外すと、元の条件からも外れる")
	}
	query.ClearOwnResultOptions()
	if !query.HasSemanticFilterInAny() || query.SortType != "" {
		t.Errorf("自分のものだけを外した後 = %+v", query)
	}
	if got := query.EffectiveSortType(); got != KyouSortRelatedTimeDesc {
		t.Errorf("外した後の並び順 = %s", got)
	}
}

func TestWithNormalizedWords_Combination(t *testing.T) {
	query := &FindQuery{Or: []FindQuery{{Words: []string{" a ", ""}}, {And: []FindQuery{{NotWords: []string{" "}}}}}}
	got := query.WithNormalizedWords()
	if !slices.Equal(got.Or[0].Words, []string{"a"}) || got.Or[1].And[0].NotWords == nil || len(got.Or[1].And[0].NotWords) != 0 {
		t.Errorf("= %+v", got.Or)
	}
	if len(query.Or[0].Words) != 2 {
		t.Error("渡した条件を書き換えている")
	}
}

func TestParseClientFindQueryJSON_Combination(t *testing.T) {
	got, err := ParseClientFindQueryJSON([]byte(`{"words": null, "and": null, "or": [
		{"keywords": "a -b", "words": [], "not_words": []},
		{"and": [{"timeis_keywords": "c", "timeis_words": []}, {"keywords": "d", "words": null}]}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	want := &FindQuery{Or: []FindQuery{
		{Words: []string{"a"}, NotWords: []string{"b"}},
		{And: []FindQuery{{TimeIsWords: []string{"c"}, TimeIsNotWords: []string{}}, {}}},
	}}
	if gotJSON, wantJSON := mustJSON(t, got), mustJSON(t, want); gotJSON != wantJSON {
		t.Errorf("got  %s\nwant %s", gotJSON, wantJSON)
	}

	// 空の配列を「使わない」に変えると、断るはずの条件が全件の検索になる
	empty, err := ParseClientFindQueryJSON([]byte(`{"or": []}`))
	if err != nil || empty.ValidateResultOptions() == nil {
		t.Errorf("空の or を断らない: %+v, %v", empty, err)
	}
	for _, raw := range []string{`{"or": [{"words": 1}]}`, `{"or": {}}`, strings.Repeat(`{"or":[`, 50) + `{}` + strings.Repeat(`]}`, 50)} {
		if _, err := ParseClientFindQueryJSON([]byte(raw)); err == nil {
			t.Errorf("%s がエラーにならない", raw[:min(len(raw), 30)])
		}
	}
}

func TestMigrateLegacyFindQueryJSON_Combination(t *testing.T) {
	migrated, changed, err := MigrateLegacyFindQueryJSON([]byte(`{"or": [{"use_tags": false, "tags": ["TagA"]}, {"and": [{"use_words": true, "words": null}]}]}`))
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}
	query := &FindQuery{}
	if err := json.Unmarshal(migrated, query); err != nil {
		t.Fatal(err)
	}
	if query.Or[0].Tags != nil || query.Or[1].And[0].Words == nil {
		t.Errorf("= %s", migrated)
	}
}

// TestCoversTime は、離れた2つの期間を or でつないだとき、間の時刻が当てはまらないことを見る。
func TestCoversTime(t *testing.T) {
	period := func(start *time.Time, end *time.Time) FindQuery {
		return FindQuery{CalendarStartTime: start, CalendarEndTime: end}
	}
	not := func(q FindQuery) FindQuery { q.Not = true; return q }
	apart := FindQuery{CalendarStartTime: day(2), Or: []FindQuery{period(day(1), day(3)), period(day(6), day(8))}}
	for _, testCase := range []struct {
		name  string
		query FindQuery
		want  []int
	}{
		{"組み合わせなし（両端を含む）", period(day(2), day(4)), []int{2, 3, 4}},
		{"離れた期間の or", apart, []int{2, 3, 6, 7, 8}},
		{"and", FindQuery{And: []FindQuery{apart, period(nil, day(6))}}, []int{2, 3, 6}},
		{"期間の無い条件がある or", FindQuery{Or: []FindQuery{period(day(2), day(3)), {}}}, []int{1, 2, 3, 4, 5, 6, 7, 8, 9}},
		{"期間だけの条件の not", FindQuery{And: []FindQuery{period(day(1), day(5)), not(period(day(2), day(3)))}}, []int{1, 4, 5}},
		{"ほかの条件もある not（合わなかった記録がありうる）", FindQuery{And: []FindQuery{period(day(1), day(5)), not(FindQuery{Words: []string{"a"}, CalendarStartTime: day(2)})}}, []int{1, 2, 3, 4, 5}},
	} {
		got := []int{}
		for i := 1; i <= 9; i++ {
			if testCase.query.CoversTime(*day(i)) {
				got = append(got, i)
			}
		}
		if !slices.Equal(got, testCase.want) {
			t.Errorf("%s: 当てはまる日 = %v, want %v", testCase.name, got, testCase.want)
		}
	}

	boundaries := []int{}
	apart.And = []FindQuery{not(FindQuery{Words: []string{"a"}, CalendarEndTime: day(7)})}
	for _, boundary := range apart.CalendarBoundaries() {
		boundaries = append(boundaries, boundary.Day())
	}
	if want := []int{2, 3, 6, 8}; !slices.Equal(boundaries, want) {
		t.Errorf("CalendarBoundaries = %v, want %v", boundaries, want)
	}
}
