package gkill_server_api

// 条件の組み合わせ（FindQuery.And / Or）の検索を、API 越しに確かめる。
//
// 期待値は「条件を1つずつ検索して、このテストで合わせた結果」。gkill の合わせ方（find_filter_combination.go）とは
// 別に書いてあるので、片方だけの間違いに気付ける。
//
// ファイル名を handle_ で始めていないのは、資料の自動チェック（verify_docs）が
// handle_*.go の本数を「ハンドラ数」として数えているため。

import (
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/mcp"
)

// combinationDay は記録の時刻の基準。
func combinationDay(day int) time.Time { return time.Date(2024, 3, 1+day, 12, 0, 0, 0, time.UTC) }

// addCombinationRecords は、種類・日付・語・タグの違う記録を足す。
func addCombinationRecords(t *testing.T, tsURL string, sessionID string) {
	t.Helper()
	kmemo := func(content string, day int, tags ...string) string {
		id := addTestKmemoWithRelatedTime(t, tsURL, sessionID, content, combinationDay(day))
		for _, tag := range tags {
			addTestTagTo(t, tsURL, sessionID, id, tag)
		}
		return id
	}
	kmemo("旅行 東京", 0)
	kmemo("旅行 京都", 1, "TagA")
	kmemo("写真 東京", 2, "TagA", "TagB")
	kmemo("買い物 京都", 3, "TagB")
	addTestTextTo(t, tsURL, sessionID, kmemo("付随テキストで当たる", 4), "旅行")
	addTestReKyouTo(t, tsURL, sessionID, kmemo("旅行 奈良", 5), combinationDay(10))

	long, short := combinationDay(8), combinationDay(2).Add(time.Hour)
	addTestTagTo(t, tsURL, sessionID, addTestTimeIsWithPeriod(t, tsURL, sessionID, "旅行の打刻", combinationDay(1), &long), "TagB")
	addTestTimeIsWithPeriod(t, tsURL, sessionID, "東京の打刻", combinationDay(2), &short)
	addTestTagTo(t, tsURL, sessionID, addTestCheckedMiWithTimes(t, tsURL, sessionID, "旅行の準備", combinationDay(2), combinationDay(7)), "TagA")
	addTestCheckedMiWithTimes(t, tsURL, sessionID, "東京の宿", combinationDay(3), combinationDay(4))
}

// combinationRow は結果の1行。打刻だけが、1つの記録で何行も出る。
type combinationRow struct {
	id      string
	timeisT string
}

func combinationRows(kyous []reps.Kyou) map[combinationRow]bool {
	rows := map[combinationRow]bool{}
	for _, kyou := range kyous {
		row := combinationRow{id: kyou.ID}
		if strings.HasPrefix(kyou.DataType, "timeis") {
			row.timeisT = kyou.DataType
		}
		rows[row] = true
	}
	return rows
}

func intersectRows(a, b map[combinationRow]bool) map[combinationRow]bool {
	both := maps.Clone(a)
	maps.DeleteFunc(both, func(row combinationRow, _ bool) bool { return !b[row] })
	return both
}

// expectedRows は、条件を1つずつ検索して合わせた結果を返す。
func expectedRows(t *testing.T, tsURL string, sessionID string, query find.FindQuery) map[combinationRow]bool {
	t.Helper()
	and, or := query.And, query.Or
	query.And, query.Or = nil, nil
	response := getKyousWithQuery(t, tsURL, sessionID, &query)
	if len(response.Errors) != 0 {
		t.Fatalf("get kyous errors: %+v", response.Errors)
	}
	rows := combinationRows(response.Kyous)
	child := func(q find.FindQuery) map[combinationRow]bool {
		q.IncludeCreateMi, q.IncludeEndTimeIs, q.IncludeDeletedData = query.IncludeCreateMi, query.IncludeEndTimeIs, query.IncludeDeletedData
		if !q.Not {
			return expectedRows(t, tsURL, sessionID, q)
		}
		// 裏返す条件: 全部の記録（非表示のタグだけは隠す）から、条件に合う行を除く
		all := find.FindQuery{HideTags: q.HideTagsInAny(), CalendarStartTime: query.CalendarStartTime, CalendarEndTime: query.CalendarEndTime}
		all.IncludeCreateMi, all.IncludeEndTimeIs, all.IncludeDeletedData = q.IncludeCreateMi, q.IncludeEndTimeIs, q.IncludeDeletedData
		rest := expectedRows(t, tsURL, sessionID, all)
		matched := expectedRows(t, tsURL, sessionID, *q.PositiveCondition())
		maps.DeleteFunc(rest, func(row combinationRow, _ bool) bool { return matched[row] })
		return rest
	}
	for _, q := range and {
		rows = intersectRows(rows, child(q))
	}
	if len(or) != 0 {
		either := map[combinationRow]bool{}
		for _, q := range or {
			maps.Copy(either, child(q))
		}
		rows = intersectRows(rows, either)
	}
	return rows
}

func TestCombinedQueryMatchesSeparateSearches(t *testing.T) {
	day := func(d int) *time.Time { return new(combinationDay(d)) }
	word := func(w string) find.FindQuery { return find.FindQuery{Words: []string{w}} }
	tag := func(names ...string) find.FindQuery { return find.FindQuery{Tags: names} }
	or := func(children ...find.FindQuery) find.FindQuery { return find.FindQuery{Or: children} }
	and := func(children ...find.FindQuery) find.FindQuery { return find.FindQuery{And: children} }
	with := func(q find.FindQuery, change func(*find.FindQuery)) find.FindQuery { change(&q); return q }
	not := func(q find.FindQuery) find.FindQuery { q.Not = true; return q }
	period := func(q find.FindQuery, start, end *time.Time) find.FindQuery {
		q.CalendarStartTime, q.CalendarEndTime = start, end
		return q
	}

	// want は、間違った検索条件で0件どうしが一致していないかを見るための件数（行の数。テストの記録から数えたもの）
	tests := []struct {
		name  string
		query find.FindQuery
		want  int
	}{
		{"or: 語かタグ", or(word("旅行"), tag("TagB")), 10},
		{"and: 語とタグ", and(word("旅行"), tag("TagA")), 2},
		{"入れ子", and(or(word("旅行"), word("写真")), or(word("東京"), word("京都"))), 3},
		{"条件ごとの期間", or(period(word("旅行"), day(0), day(0)), period(tag("TagB"), day(3), day(9))), 3},
		{"外側の期間", period(or(word("旅行"), tag("TagB")), day(2), day(9)), 6},
		{"外側の語", with(or(tag("TagA"), tag("TagB")), func(q *find.FindQuery) { q.Words = []string{"東京"} }), 1},
		{"外側の除外語だけ", with(or(tag("TagA"), tag("TagB")), func(q *find.FindQuery) { q.NotWords = []string{"旅行"} }), 2},
		{"外側の非表示タグだけ", with(or(word("旅行"), word("東京")), func(q *find.FindQuery) { q.HideTags = []string{"TagA"} }), 9},
		{"and と or の両方", with(or(word("東京"), word("京都")), func(q *find.FindQuery) { q.And = []find.FindQuery{tag("TagA")} }), 2},
		{"打刻は合った行だけ", and(word("旅行"), period(find.FindQuery{}, day(6), day(9))), 2},
		{"期間が重ならない", and(period(word("旅行"), day(0), day(1)), period(word("旅行"), day(4), day(5))), 0},
		{"0件の条件", and(find.FindQuery{Tags: []string{}}, word("旅行")), 0},
		{"or の片方が0件", or(find.FindQuery{Tags: []string{}}, word("写真")), 1},
		{"1つだけの or", or(word("写真")), 1},
		{"not: 語に合い、タグが付いていない", and(word("旅行"), not(tag("TagA"))), 6},
		{"not: 裏返す条件だけ", and(not(word("旅行"))), 5},
		{"not: or の中", or(word("奈良"), not(word("旅行"))), 7},
		{"not: グループごと", and(word("旅行"), not(or(tag("TagA"), word("京都")))), 6},
		{"not: 二重", and(not(and(word("旅行"), not(tag("TagA"))))), 7},
		{"not: 外側の期間", period(and(not(tag("TagB"))), day(1), day(3)), 5},
		{"not: 打刻は合った行だけを除く", and(word("旅行"), not(period(find.FindQuery{}, day(6), day(9)))), 6},
		{"not: 外側の期間と重ならない条件", period(and(word("旅行"), not(period(word("旅行"), day(4), day(5)))), day(0), day(1)), 3},
		{"not: 非表示のタグは裏返さない", and(not(with(word("旅行"), func(q *find.FindQuery) { q.HideTags = []string{"TagB"} }))), 3},
		{"not: グループの中の非表示のタグも裏返さない", and(not(or(with(word("旅行"), func(q *find.FindQuery) { q.HideTags = []string{"TagB"} }), word("奈良")))), 3},
		{"not: ほかの条件と並ぶ非表示のタグ", and(word("東京"), not(with(word("旅行"), func(q *find.FindQuery) { q.HideTags = []string{"TagB"} }))), 3},
	}
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
			defer cleanup()
			sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
			addCombinationRecords(t, tsURL, sessionID)
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					query := tt.query
					query.IncludeCreateMi, query.IncludeCheckMi, query.IncludeEndTimeIs = true, true, true
					response := getKyousWithQuery(t, tsURL, sessionID, &query)
					if len(response.Errors) != 0 {
						t.Fatalf("errors: %+v", response.Errors)
					}
					got := combinationRows(response.Kyous)
					if want := expectedRows(t, tsURL, sessionID, query); !maps.Equal(got, want) {
						t.Errorf("条件を1つずつ検索した結果と違う: %d 行, want %d 行", len(got), len(want))
					}
					if len(response.Kyous) != tt.want {
						t.Errorf("%d 行, want %d 行", len(response.Kyous), tt.want)
					}
					if !slices.IsSortedFunc(response.Kyous, func(a, b reps.Kyou) int { return b.RelatedTime.Compare(a.RelatedTime) }) {
						t.Error("関連日時の新しい順に並んでいない")
					}
				})
			}
		})
	}
}

// TestCombinedQueryInvalidShape は、空の and / or と多すぎる条件を 400 で断り、場所を伝えることを見る。
func TestCombinedQueryInvalidShape(t *testing.T) {
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	defer cleanup()
	sessionID := loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)
	tooMany := []any{}
	for range find.MaxCombinationConditions + 1 {
		tooMany = append(tooMany, map[string]any{})
	}
	// 初めの文で、組み合わせの間違いか、並び順や意味検索の間違いかが分かること
	const combination, resultOptions = "The combination of search conditions is not valid (up to 16 conditions, nested up to 4 levels)", "The sort order or the search-by-meaning settings are not valid"
	for want, query := range map[string]map[string]any{
		"(or: must":        {"or": []any{}},
		"(or[1].and: must": {"or": []any{map[string]any{}, map[string]any{"and": []any{}}}},
		"up to 16":         {"and": tooMany},
		"(not: write":      {"not": true, "or": []any{map[string]any{}}},
		"(and[0]: ":        {"and": []any{map[string]any{"semantic_text": "検索文", "semantic_top_k": 0}}},
	} {
		for _, path := range []string{"/api/get_kyous", "/api/get_kyous_mcp"} {
			resp := postJSON(t, tsURL+path, map[string]any{"session_id": sessionID, "locale_name": "en", "query": query})
			body := struct {
				Errors []*message.GkillError `json:"errors"`
			}{}
			err := json.NewDecoder(resp.Body).Decode(&body)
			_ = resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != http.StatusBadRequest || len(body.Errors) != 1 || !strings.Contains(body.Errors[0].ErrorMessage, strings.TrimSuffix(want, " ")) {
				t.Errorf("%s %q: status = %d errors = %+v", path, want, resp.StatusCode, body.Errors)
				continue
			}
			wantFirst := combination
			if strings.HasPrefix(want, "(and[0]: ") {
				wantFirst = resultOptions
			}
			if got := body.Errors[0]; got.ErrorCode != message.InvalidKyouResultOptionsError || !strings.HasPrefix(got.ErrorMessage, wantFirst+" (") {
				t.Errorf("%s %q: %s %q, want %s で、初めの文が %q", path, want, got.ErrorCode, got.ErrorMessage, message.InvalidKyouResultOptionsError, wantFirst)
			}
		}
	}
}

// TestCombinedQueryMCPPages は、組み合わせた条件でも、ページをまたいで重複も抜けも無いことと、
// 警告に条件の場所が付くことを見る。
func TestCombinedQueryMCPPages(t *testing.T) {
	s := newSemanticTestServer(t, false)
	addCombinationRecords(t, s.tsURL, s.sessionID)
	query := map[string]any{"include_end_timeis": true, "or": []any{
		map[string]any{"words": []string{"旅行"}},
		map[string]any{"tags": []string{"TagB", "TagZ"}, "ids": nil},
	}}
	keys := func(kyous []req_res.KyouMCPDTO) []string {
		keys := []string{}
		for _, kyou := range kyous {
			keys = append(keys, kyou.ID+" "+kyou.DataType)
		}
		return keys
	}
	all := getKyousMCP(t, s.tsURL, s.sessionID, query, nil)
	if len(all.Kyous) != 10 {
		t.Errorf("全部で %d 件", len(all.Kyous))
	}
	if len(all.Warnings) != 1 || !strings.Contains(all.Warnings[0], `unknown tag "TagZ" in query.or[1].tags`) {
		t.Errorf("warnings = %v", all.Warnings)
	}
	for _, sortType := range []string{"", "create_time_asc"} {
		query["sort_type"] = sortType
		want := keys(getKyousMCP(t, s.tsURL, s.sessionID, query, nil).Kyous)
		if got := keys(s.mcpPages(query, map[string]any{"limit": 2})); !slices.Equal(got, want) {
			t.Errorf("sort_type = %q: ページを続けて取ると %d 件、全部で %d 件", sortType, len(got), len(want))
		}
	}
	delete(query, "sort_type")
	onlyMi := getKyousMCP(t, s.tsURL, s.sessionID, query, map[string]any{"data_types": []string{"mi"}, "count_only": true})
	if *onlyMi.TotalCount != 1 {
		t.Errorf("data_types: %d 件", *onlyMi.TotalCount)
	}
	missing := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"or": []any{
		map[string]any{"ids": []string{"no-such-id"}}, map[string]any{"words": []string{"写真"}},
	}}, nil)
	if len(missing.Kyous) != 1 || len(missing.Warnings) != 1 || !strings.HasPrefix(missing.Warnings[0], "query.or[0].ids: 1 of 1") {
		t.Errorf("ids の不一致: %d 件 warnings = %v", len(missing.Kyous), missing.Warnings)
	}
	excluded := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"words": []string{"写真"}, "and": []any{
		map[string]any{"ids": []string{missing.Kyous[0].ID}, "not": true},
	}}, nil)
	if len(excluded.Kyous) != 0 || len(excluded.Warnings) != 0 {
		t.Errorf("not の ids: %d 件 warnings = %v。除いた ID を「見つからない」と言わない", len(excluded.Kyous), excluded.Warnings)
	}
	query["and"] = []any{map[string]any{"words": []string{"旅行"}, "tags": []string{"TagB"}, "not": true}}
	want := keys(getKyousMCP(t, s.tsURL, s.sessionID, query, nil).Kyous)
	if got := keys(s.mcpPages(query, map[string]any{"limit": 2})); !slices.Equal(got, want) || len(want) == 0 || len(want) >= len(all.Kyous) {
		t.Errorf("not: ページを続けて取ると %d 件、全部で %d 件", len(got), len(want))
	}
}

// TestCombinedQueryWithSemanticText は、条件ごとの意味検索の近さ・並び順・未作成の数・件数の上限と、
// リクエスト側の絞り込みが件数の上限より先に掛かることを見る。
func TestCombinedQueryWithSemanticText(t *testing.T) {
	s := newSemanticTestServer(t, true)
	const text = "検索文"
	add := func(content string, day int, tags ...string) string {
		id := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, content, combinationDay(day))
		for _, tag := range tags {
			addTestTagTo(t, s.tsURL, s.sessionID, id, tag)
		}
		return id
	}
	near, middle, far := add("近い", 0), add("中くらい", 1, "TagA"), add("遠い", 2, "TagA")
	s.addVectors(text, map[string]float64{"近い": 0.95, "中くらい": 0.9, "遠い": 0.3})
	pending := add("未作成", 3, "TagA")

	semantic := func(change func(map[string]any)) map[string]any {
		q := map[string]any{"semantic_text": text}
		if change != nil {
			change(q)
		}
		return q
	}
	tagA := map[string]any{"tags": []string{"TagA"}}
	either := map[string]any{"sort_type": "semantic_score", "or": []any{semantic(nil), tagA}}

	got := getKyousMCP(t, s.tsURL, s.sessionID, either, nil)
	if ids := mcpIDs(got.Kyous); !slices.Equal(ids, []string{near, middle, pending, far}) {
		t.Errorf("近い順の後ろに、近さの無い記録が新しい順で並ばない: %d 件", len(ids))
	}
	if got.Kyous[0].SemanticScore == nil || got.Kyous[2].SemanticScore != nil || got.Kyous[2].SemanticRank != 0 {
		t.Errorf("近さの有無が違う: %+v / %+v", got.Kyous[0], got.Kyous[2])
	}
	if d := got.SemanticSearch; d == nil || d.Status != "ok" || d.MatchedRecords != 2 || d.PendingRecords != 1 || d.CandidateRecords != 4 || d.MinScore != nil ||
		len(d.Conditions) != 1 || d.Conditions[0].Path != "query.or[0]" || d.Conditions[0].MinScore == nil || d.Conditions[0].MatchedRecords != 2 {
		t.Errorf("semantic_search = %+v", d)
	}
	if len(got.Warnings) != 1 || !strings.HasPrefix(got.Warnings[0], "query.or[0].semantic_text: 1 record(s)") {
		t.Errorf("warnings = %v", got.Warnings)
	}
	if pages := mcpIDs(s.mcpPages(either, map[string]any{"limit": 1})); !slices.Equal(pages, mcpIDs(got.Kyous)) {
		t.Errorf("1件ずつ続けて取ると、順番か中身が違う: %d 件", len(pages))
	}
	// 条件の近さの下限を変えたら、前のカーソルは使えない
	first := getKyousMCP(t, s.tsURL, s.sessionID, either, map[string]any{"limit": 1})
	changed := map[string]any{"sort_type": "semantic_score", "or": []any{semantic(func(q map[string]any) { q["semantic_min_score"] = 0.5 }), tagA}}
	resp := postJSON(t, s.tsURL+"/api/get_kyous_mcp", map[string]any{"session_id": s.sessionID, "locale_name": "en", "query": changed, "cursor": first.NextCursor})
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("条件を変えたカーソル: status = %d", resp.StatusCode)
	}

	both := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"and": []any{semantic(nil), tagA}}, nil)
	if ids := mcpIDs(both.Kyous); !slices.Equal(ids, []string{middle}) || both.SemanticSearch.MatchedRecords != 1 {
		t.Errorf("and: %d 件 semantic_search = %+v", len(ids), both.SemanticSearch)
	}

	// 意味が近い記録を除く。残った記録に近さは付かず、未作成の記録は「近くない」ものとして残る
	notNear := semantic(func(q map[string]any) { q["not"] = true })
	negated := getKyousMCP(t, s.tsURL, s.sessionID, map[string]any{"and": []any{tagA, notNear}}, nil)
	if ids := mcpIDs(negated.Kyous); !slices.Equal(ids, []string{pending, far}) {
		t.Errorf("not: %d 件", len(ids))
	}
	if d := negated.SemanticSearch; d == nil || d.Status != "ok" || d.MatchedRecords != 0 || negated.Kyous[0].SemanticScore != nil {
		t.Errorf("not: semantic_search = %+v", d)
	}

	// 後から除外される記録が、近いほうから1件の枠を使わない
	addNlog := addTestNlog(t, s.tsURL, s.sessionID, "いちばん近い", "店", "100")
	s.addVectors(text, map[string]float64{"いちばん近い 店": 0.99})
	top := map[string]any{"or": []any{semantic(func(q map[string]any) { q["semantic_top_k"] = 1 }), map[string]any{"tags": []string{"TagB"}}}}
	if ids := mcpIDs(getKyousMCP(t, s.tsURL, s.sessionID, top, nil).Kyous); !slices.Equal(ids, []string{addNlog}) {
		t.Errorf("top_k: %d 件", len(ids))
	}
	if ids := mcpIDs(getKyousMCP(t, s.tsURL, s.sessionID, top, map[string]any{"data_types": []string{"kmemo"}}).Kyous); !slices.Equal(ids, []string{near}) {
		t.Errorf("data_types で絞った後の top_k: %d 件", len(ids))
	}

	// 画面の検索: 近さは意味で見つかった記録だけ、未作成の数は重複なし
	web := s.find(&find.FindQuery{SortType: find.KyouSortSemanticScore, Or: []find.FindQuery{{SemanticText: new(text)}, {SemanticText: new(text), Tags: []string{"TagA"}}, {Tags: []string{"TagA"}}}})
	if len(web.SemanticScores) != 3 || web.SemanticPendingCount != 1 || len(web.Kyous) != 5 {
		t.Errorf("web: %d 件 近さ = %d 件 未作成 = %d", len(web.Kyous), len(web.SemanticScores), web.SemanticPendingCount)
	}
}

// TestCombinedQueryWarnsUnsearchedCondition は、1つの条件だけ探せなかったとき、見つかった記録と一緒に警告が出ることを見る。
func TestCombinedQueryWarnsUnsearchedCondition(t *testing.T) {
	s := newSemanticTestServer(t, false)
	found := addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "旅行", combinationDay(0))
	text, id := "検索文", "no-such-id"
	response := s.find(&find.FindQuery{Or: []find.FindQuery{{SemanticText: &text}, {SemanticText: &text}, {SimilarKyouID: &id}, {Words: []string{"旅行"}}}})
	if !slices.Equal(kyouIDsInOrder(response.Kyous), []string{found}) {
		t.Errorf("%d 件", len(response.Kyous))
	}
	codes := warningCodes(response.Messages)
	if len(codes) == 0 || !slices.Contains(codes, message.FindKyousSemanticUnavailableWarningMessage) || len(slices.Compact(slices.Sorted(slices.Values(codes)))) != len(codes) {
		t.Errorf("警告 = %v", codes)
	}
}

// TestCombinedQueryShared は、組み合わせた条件の共有で、一覧と一緒に渡すものが、条件に合う記録の分だけになることを見る。
// 条件は画面の形（語は keywords にだけ入る）で保存する。
func TestCombinedQueryShared(t *testing.T) {
	s := newSemanticTestServer(t, false)
	addCombinationRecords(t, s.tsURL, s.sessionID)
	for day := range 12 {
		writeMapFilterTestGPX(t, []mapFilterTestPoint{{at: combinationDay(day), latitude: 35, longitude: 139}})
	}
	stringTime := func(day int) string { return combinationDay(day).Format(time.RFC3339) }
	query := fmt.Sprintf(`{"tags": null, "reps": null, "include_end_timeis": true, "or": [
		{"keywords": "旅行", "words": [], "tags": null, "reps": null, "calendar_start_time": %q, "calendar_end_time": %q},
		{"keywords": "東京", "words": [], "tags": null, "reps": null, "calendar_start_time": %q, "calendar_end_time": %q}
	]}`, stringTime(0), stringTime(1), stringTime(8), stringTime(9))
	info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", query, func(info *req_res.ShareKyouListInfo) {
		info.IsShareWithTimeIss, info.IsShareWithLocations = true, true
	})
	shared := getSharedKyous(t, s.tsURL, info.ShareID)
	if len(shared.Errors) != 0 {
		t.Fatalf("errors: %+v", shared.Errors)
	}
	// 「旅行」の記録は 0・1 日目の3件。8・9 日目に「東京」は無い
	if len(shared.Kyous) != 3 || len(shared.Kmemos) != 2 {
		t.Errorf("記録 = %d 件 メモ = %d 件", len(shared.Kyous), len(shared.Kmemos))
	}
	for _, timeis := range shared.AttachedTimeIss {
		if timeis.Title != "旅行の打刻" {
			t.Errorf("条件に合わない打刻が渡っている")
		}
	}
	for _, gpsLog := range shared.GPSLogs {
		if day := int(gpsLog.RelatedTime.Sub(combinationDay(0)).Hours() / 24); day > 1 && day < 8 {
			t.Errorf("どちらの期間にも入らない %d 日目の位置情報が渡っている", day)
		}
	}
	if len(shared.GPSLogs) == 0 {
		t.Error("期間の中の位置情報が無い")
	}
}

// TestOuterOnlyFieldsMatchMCP は、MCP が中の条件で断る項目が、gkill が外側の値で置き換える項目と同じことを見る
// （MCP は api/find を import できない）。食い違うと、書いた指定が警告も出ずに無視されるか、使えるはずの項目が断られる。
func TestOuterOnlyFieldsMatchMCP(t *testing.T) {
	filled := map[string]any{
		"update_cache": true, "include_deleted_data": true, "include_create_mi": true, "include_check_mi": true, "include_limit_mi": true,
		"include_start_mi": true, "include_end_mi": true, "include_end_timeis": true, "for_mi": true, "mi_sort_type": "limit_time", "sort_type": "create_time_desc",
		"is_image_only": true, "words_and": true, "tags_and": true, "timeis_words_and": true, "timeis_tags_and": true,
		"words": []string{"a"}, "tags": []string{"a"}, "hide_tags": []string{"a"}, "reps": []string{"a"}, "rep_types": []string{"a"}, "ids": []string{"a"},
		"mi_board_name": "a", "mi_check_state": "checked", "semantic_text": "a",
	}
	for key, value := range filled {
		raw, err := json.Marshal(map[string]any{key: value})
		if err != nil {
			t.Fatal(err)
		}
		child := find.FindQuery{}
		if err := json.Unmarshal(raw, &child); err != nil {
			t.Fatal(err)
		}
		isDropped := reflect.DeepEqual(*(&find.FindQuery{}).ConditionInside(&child), find.FindQuery{})
		if isDropped != mcp.KyousQueryOuterOnlyFields.Has(key) {
			t.Errorf("%s: gkill が外側の値で置き換える = %t, MCP が断る = %t", key, isDropped, !isDropped)
		}
	}
	for _, key := range mcp.KyousQueryOuterOnlyFields.Values() {
		if _, exist := filled[key]; !exist {
			t.Errorf("%s を確かめていない", key)
		}
	}
}
