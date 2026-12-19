package api

// 付随テキストに当たった記録の引き直し（matchTextFindByIDQuery）と、その本体側の除外語の再検査（除外語 (B)）に
// 利用者が指定した期間を引き継ぐことの確認（textIDSearchCalendar）。
//
// 引き直しは以前、期間なしで全 rep を全期間で引いていた。期間外のバージョンはあとの sortAndTrimKyousMap が
// 1件ずつ除外するので、期間を掛けても結果は変わらない — それを「期間を見ない rep」と「SQL と同じく秒切り捨てで
// 期間を掛ける rep」の両方で回し、結果が一致することで確かめる。
// 実際の rep（キャッシュ ON/OFF）を通す固定は gkill_server_api/get_kyous_text_id_calendar_test.go。

import (
	"context"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

func TestTextIDSearchCalendar(t *testing.T) {
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC)
	playingTime := time.Date(2026, 9, 15, 12, 0, 0, 0, time.UTC)
	periodStart := int64(9 * 3600)

	cases := []struct {
		name      string
		query     *find.FindQuery
		wantStart *time.Time
		wantEnd   *time.Time
	}{
		{name: "期間をそのまま引き継ぐ", query: &find.FindQuery{CalendarStartTime: &start, CalendarEndTime: &end}, wantStart: &start, wantEnd: &end},
		{name: "開始だけでも引き継ぐ", query: &find.FindQuery{CalendarStartTime: &start}, wantStart: &start},
		{name: "期間が無ければ nil", query: &find.FindQuery{}},
		{name: "時間帯があっても期間だけを引き継ぐ", query: &find.FindQuery{CalendarStartTime: &start, CalendarEndTime: &end, PeriodOfTimeStartTimeSecond: &periodStart}, wantStart: &start, wantEnd: &end},
		{name: "ForMi では引き継がない", query: &find.FindQuery{CalendarStartTime: &start, CalendarEndTime: &end, ForMi: true}},
		{name: "playing_time では引き継がない", query: &find.FindQuery{CalendarStartTime: &start, CalendarEndTime: &end, PlayingTime: &playingTime}},
		{name: "nil の検索条件", query: nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gotStart, gotEnd := textIDSearchCalendar(c.query)
			if gotStart != c.wantStart {
				t.Errorf("開始: got %v, want %v", gotStart, c.wantStart)
			}
			if gotEnd != c.wantEnd {
				t.Errorf("終了: got %v, want %v", gotEnd, c.wantEnd)
			}
		})
	}
}

// 引き直しと除外語 (B) の再検査の条件に、期間が入り、時間帯（PeriodOfTime）は入らないこと。
func TestFindKyous_TextIDSearchQueryCarriesCalendar(t *testing.T) {
	ctx := context.Background()
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)
	end := time.Date(2026, 9, 30, 23, 59, 59, 0, time.UTC)
	periodStart := int64(9 * 3600)
	periodEnd := int64(18 * 3600)

	run := func(t *testing.T, query *find.FindQuery) []*find.FindQuery {
		t.Helper()
		idQueries := []*find.FindQuery{}
		rep := &stubKyouSearchRep{byQuery: func(q *find.FindQuery) map[string][]reps.Kyou {
			if q.IDs != nil {
				copied := *q
				idQueries = append(idQueries, &copied)
			}
			return map[string][]reps.Kyou{}
		}}
		findCtx := &FindKyouContext{
			ParsedFindQuery: query,
			MatchReps:       map[string]reps.Repository{"stub-search-rep": rep},
			MatchTexts:      map[string]reps.Text{"text-1": {ID: "text-1", TargetID: "target-1"}},
		}
		f := &FindFilter{}
		if _, err := f.findKyous(ctx, findCtx); err != nil {
			t.Fatalf("findKyous failed: %v", err)
		}
		return idQueries
	}

	t.Run("引き直しに期間が入り、時間帯は入らない", func(t *testing.T) {
		idQueries := run(t, &find.FindQuery{
			Words:                       []string{"foo"},
			CalendarStartTime:           &start,
			CalendarEndTime:             &end,
			PeriodOfTimeStartTimeSecond: &periodStart,
			PeriodOfTimeEndTimeSecond:   &periodEnd,
			OnlyLatestData:              true,
		})
		if len(idQueries) != 1 {
			t.Fatalf("ID の引き直しが1回のはず: %d回", len(idQueries))
		}
		q := idQueries[0]
		if q.CalendarStartTime == nil || !q.CalendarStartTime.Equal(start) || q.CalendarEndTime == nil || !q.CalendarEndTime.Equal(end) {
			t.Errorf("期間がコピーされていない: start=%v end=%v", q.CalendarStartTime, q.CalendarEndTime)
		}
		if q.HasPeriodOfTimeFilter() {
			t.Errorf("時間帯を引き継いではいけない（SQL の localtime と Go の time.Local が Android でずれる）")
		}
		if q.Words != nil || !q.OnlyLatestData || !slices.Equal(q.IDs, []string{"target-1"}) {
			t.Errorf("期間のほかは今までどおりのはず: words=%v onlyLatest=%v ids=%v", q.Words, q.OnlyLatestData, q.IDs)
		}
	})

	t.Run("除外語 (B) の再検査にも期間が載る", func(t *testing.T) {
		idQueries := run(t, &find.FindQuery{
			Words:             []string{"foo"},
			NotWords:          []string{"bar"},
			CalendarStartTime: &start,
			CalendarEndTime:   &end,
			OnlyLatestData:    true,
		})
		if len(idQueries) != 2 {
			t.Fatalf("引き直しと除外語の再検査の2回のはず: %d回", len(idQueries))
		}
		for i, q := range idQueries {
			if q.CalendarStartTime == nil || q.CalendarEndTime == nil {
				t.Errorf("%d回目に期間がコピーされていない", i+1)
			}
		}
		if !slices.Equal(idQueries[1].Words, []string{"bar"}) || !idQueries[1].WordsSkipIDMatch {
			t.Errorf("再検査は除外語を肯定語として ID を見ずに引くはず: %+v", idQueries[1])
		}
	})

	t.Run("ForMi では引き継がない", func(t *testing.T) {
		idQueries := run(t, &find.FindQuery{
			Words:             []string{"foo"},
			CalendarStartTime: &start,
			CalendarEndTime:   &end,
			ForMi:             true,
			OnlyLatestData:    true,
		})
		if len(idQueries) != 1 {
			t.Fatalf("ID の引き直しが1回のはず: %d回", len(idQueries))
		}
		if idQueries[0].CalendarStartTime != nil || idQueries[0].CalendarEndTime != nil {
			t.Errorf("ForMi の引き直しは今までどおり期間なしのはず")
		}
	})
}

// 期間を掛けても、あとの処理（sortAndTrimKyousMap）を通った結果が変わらないこと。
// 「ID の引き直しで期間を見ない rep」（以前の挙動）と「SQL と同じく秒切り捨てで期間を掛ける rep」で比べる。
func TestFindKyous_TextIDSearchCalendarKeepsResults(t *testing.T) {
	ctx := context.Background()
	// 利用者の期間は秒未満を持ちうる（境界の切り捨てが上位集合になることも見る）
	start := time.Date(2026, 9, 1, 10, 0, 0, 500_000_000, time.UTC)
	end := time.Date(2026, 9, 30, 18, 0, 0, 500_000_000, time.UTC)
	at := func(day int, hour int, nsec int) time.Time {
		return time.Date(2026, 9, day, hour, 0, 0, nsec, time.UTC)
	}
	kyou := func(id string, related time.Time, dataType string) reps.Kyou {
		return reps.Kyou{ID: id, RepName: "stub-search-rep", DataType: dataType, RelatedTime: related, UpdateTime: related}
	}

	// rep が持つ行（OnlyLatestData の結果、つまり各 ID の最新版だけ）
	stored := []reps.Kyou{
		kyou("body-hit", at(10, 12, 0), "kmemo"),                                 // 本体が語に当たる（本検索で出る）
		kyou("text-in", at(15, 12, 0), "kmemo"),                                  // 付随テキストで当たる・期間内
		kyou("text-out", time.Date(2026, 8, 20, 12, 0, 0, 0, time.UTC), "kmemo"), // 付随テキストで当たる・期間外
		kyou("text-edge-before", at(1, 10, 200_000_000), "kmemo"),                // 開始と同じ秒だが開始より前（SQL は残し Go が除外する）
		kyou("text-edge-after", at(30, 18, 200_000_000), "kmemo"),                // 終了と同じ秒の内側
		// 1つの ID に行が2つ（Mi の作成と期限のような形）。片方だけ期間内
		kyou("text-multi", at(20, 9, 0), "mi_create"),
		kyou("text-multi", time.Date(2026, 10, 5, 9, 0, 0, 0, time.UTC), "mi_limit"),
	}
	deleted := kyou("text-deleted-out", time.Date(2026, 10, 10, 12, 0, 0, 0, time.UTC), "kmemo")
	deleted.IsDeleted = true
	stored = append(stored, deleted)

	inCalendarLikeSQL := func(q *find.FindQuery, k reps.Kyou) bool {
		if q.CalendarStartTime != nil && k.RelatedTime.Unix() < q.CalendarStartTime.Unix() {
			return false
		}
		if q.CalendarEndTime != nil && k.RelatedTime.Unix() > q.CalendarEndTime.Unix() {
			return false
		}
		return true
	}

	run := func(t *testing.T, idQueryHonorsCalendar bool, notWords []string) []string {
		t.Helper()
		rep := &stubKyouSearchRep{byQuery: func(q *find.FindQuery) map[string][]reps.Kyou {
			out := map[string][]reps.Kyou{}
			for _, k := range stored {
				if q.IDs == nil {
					// 本検索: 本体が語に当たるのは body-hit だけ。期間は SQL と同じく掛かる
					if k.ID != "body-hit" || !inCalendarLikeSQL(q, k) {
						continue
					}
				} else {
					if !slices.Contains(q.IDs, k.ID) {
						continue
					}
					if idQueryHonorsCalendar && !inCalendarLikeSQL(q, k) {
						continue
					}
					// 除外語 (B) の再検査: 本体に除外語を含むのは text-in だけ
					if len(q.Words) != 0 && k.ID != "text-in" {
						continue
					}
				}
				out[k.ID] = append(out[k.ID], k)
			}
			return out
		}}
		matchTexts := map[string]reps.Text{}
		for _, target := range []string{"text-in", "text-out", "text-edge-before", "text-edge-after", "text-multi", "text-deleted-out"} {
			matchTexts["text-of-"+target] = reps.Text{ID: "text-of-" + target, TargetID: target}
		}
		findCtx := &FindKyouContext{
			ParsedFindQuery: &find.FindQuery{
				Words:             []string{"foo"},
				NotWords:          notWords,
				CalendarStartTime: &start,
				CalendarEndTime:   &end,
				OnlyLatestData:    true,
			},
			MatchReps:  map[string]reps.Repository{"stub-search-rep": rep},
			MatchTexts: matchTexts,
		}
		f := &FindFilter{}
		if _, err := f.findKyous(ctx, findCtx); err != nil {
			t.Fatalf("findKyous failed: %v", err)
		}
		if _, err := f.sortAndTrimKyousMap(ctx, findCtx); err != nil {
			t.Fatalf("sortAndTrimKyousMap failed: %v", err)
		}
		got := []string{}
		for id, kyous := range findCtx.MatchKyousCurrent {
			for _, k := range kyous {
				got = append(got, id+"|"+k.DataType+"|"+k.RelatedTime.Format(time.RFC3339Nano))
			}
		}
		sort.Strings(got)
		return got
	}

	for _, c := range []struct {
		name     string
		notWords []string
	}{
		{name: "語だけ"},
		{name: "除外語あり (B)", notWords: []string{"bar"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			before := run(t, false, c.notWords)
			after := run(t, true, c.notWords)
			if !slices.Equal(before, after) {
				t.Errorf("期間を掛けると結果が変わった\n掛けない: %v\n掛ける:   %v", before, after)
			}
			if len(after) == 0 {
				t.Fatalf("比べる結果が空（テストの準備が間違っている）")
			}
		})
	}
}
