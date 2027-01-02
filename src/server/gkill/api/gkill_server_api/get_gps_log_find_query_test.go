package gkill_server_api

// /api/get_gps_log の find_query（検索条件で位置情報の点を絞る。ADR-0436）。
// ファイル名を handle_ で始めていない理由は get_kyous_map_filter_test.go と同じ。時刻・座標・名前は合成値。

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// positionTestServer は、位置情報を絞るテストのサーバ。
type positionTestServer struct {
	t         *testing.T
	tsURL     string
	sessionID string
}

// positionAt は 2026年9月の day 日の時刻（ローカル時刻）。9月1日は火曜日。
func positionAt(day int, hour int, minute int) time.Time {
	return time.Date(2026, 9, day, hour, minute, 0, 0, time.Local)
}

// writeHourlyPoints は、from から to までの日の、毎時0分と20分に点を書く。
// GPX のファイルは UTC の日付ごとなので、まとめてから日付で分ける。
func writeHourlyPoints(t *testing.T, from int, to int) {
	t.Helper()
	byUTCDay := map[string][]mapFilterTestPoint{}
	for day := from; day <= to; day++ {
		for hour := range 24 {
			for _, minute := range []int{0, 20} {
				at := positionAt(day, hour, minute)
				key := at.UTC().Format("20060102")
				byUTCDay[key] = append(byUTCDay[key], mapFilterTestPoint{at: at, latitude: 35.0, longitude: 139.0})
			}
		}
	}
	for _, points := range byUTCDay {
		writeMapFilterTestGPX(t, points)
	}
}

func (s *positionTestServer) request(findQuery string, edit func(*req_res.GetGPSLogRequest)) (*req_res.GetGPSLogResponse, int) {
	s.t.Helper()
	request := &req_res.GetGPSLogRequest{SessionID: s.sessionID, LocaleName: "ja", IsAllPeriod: true}
	if findQuery != "" {
		request.FindQuery = json.RawMessage(findQuery)
	}
	if edit != nil {
		edit(request)
	}
	resp := postJSON(s.t, s.tsURL+"/api/get_gps_log", request)
	defer resp.Body.Close()
	result := &req_res.GetGPSLogResponse{}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		s.t.Fatalf("decode: %v", err)
	}
	return result, resp.StatusCode
}

// times は、条件に合った点の時刻を "日 時:分" で、古い順に返す。
func (s *positionTestServer) times(findQuery string, edit func(*req_res.GetGPSLogRequest)) []string {
	s.t.Helper()
	result, _ := s.request(findQuery, edit)
	if len(result.Errors) != 0 {
		s.t.Fatalf("errors: %+v", result.Errors)
	}
	times := []string{}
	for _, gpsLog := range result.GPSLogs {
		times = append(times, gpsLog.RelatedTime.In(time.Local).Format("2 15:04"))
	}
	slices.Reverse(times)
	return times
}

// ranges は、応答の範囲を "日 時:分-日 時:分" で返す。
func (s *positionTestServer) ranges(findQuery string, edit func(*req_res.GetGPSLogRequest)) []string {
	s.t.Helper()
	result, _ := s.request(findQuery, edit)
	ranges := []string{}
	for _, r := range result.MatchedRanges {
		ranges = append(ranges, r.StartTime.In(time.Local).Format("2 15:04")+"-"+r.EndTime.In(time.Local).Format("2 15:04"))
	}
	return ranges
}

func newPositionTestServer(t *testing.T) *positionTestServer {
	t.Helper()
	tsURL, gkillAPI, cleanup := setupTestRouterWithRepos(t)
	t.Cleanup(cleanup)
	return &positionTestServer{t: t, tsURL: tsURL, sessionID: loginAndGetSession(t, tsURL, gkillAPI, "admin", regressionTestPasswordHash)}
}

// positionQuery は、画面の列と同じ形の条件（語は keywords にだけ入る）を作る。
func positionQuery(fields string) string {
	query := `{"keywords": "", "words": null, "tags": ["no tags", "TagA"], "reps": null, "hide_tags": [], "include_end_timeis": true`
	if fields != "" {
		query += ", " + fields
	}
	return query + "}"
}

func periodField(from time.Time, to time.Time) string {
	return fmt.Sprintf(`"calendar_start_time": %q, "calendar_end_time": %q`, from.Format(time.RFC3339), to.Format(time.RFC3339))
}

const (
	noonField   = `"period_of_time_start_time_second": 43200, "period_of_time_end_time_second": 46800`
	friendField = `"timeis_keywords": "友人A", "timeis_words": [], "timeis_not_words": [], "timeis_tags": null`
	// 最初の点がある場所だけを含む円
	placeField = `"map_latitude": 35.0, "map_longitude": 139.0, "map_radius": 300`
)

func TestHandleGetGPSLog_FindQuery(t *testing.T) {
	for _, cacheInMemory := range []bool{false, true} {
		t.Run(fmt.Sprintf("cacheInMemory=%v", cacheInMemory), func(t *testing.T) {
			if cacheInMemory {
				useCacheInMemory(t)
			}
			s := newPositionTestServer(t)
			writeHourlyPoints(t, 1, 5)
			// 2日目の 11:30〜12:30 と、3日目の 22:00〜5日目の 1:00
			end := positionAt(2, 12, 30)
			addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "友人Aと散歩", positionAt(2, 11, 30), &end)
			longEnd := positionAt(5, 1, 0)
			tripID := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "友人Aと旅行", positionAt(3, 22, 0), &longEnd)
			addTestTagTo(t, s.tsURL, s.sessionID, tripID, "TagHidden")
			otherEnd := positionAt(1, 13, 0)
			workID := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "仕事", positionAt(1, 9, 0), &otherEnd)
			// タグが打刻よりずっと多いときだけ、打刻に付いたタグだけを読む
			for i := range 20 {
				addTestTagTo(t, s.tsURL, s.sessionID, workID, fmt.Sprintf("TagOther%d", i))
			}

			allDays := periodField(positionAt(1, 0, 0), positionAt(5, 23, 59))
			noonOf := func(days ...int) []string {
				times := []string{}
				for _, day := range days {
					times = append(times, fmt.Sprintf("%d 12:00", day), fmt.Sprintf("%d 12:20", day), fmt.Sprintf("%d 13:00", day))
				}
				return times
			}
			onDay := func(day int) func(*req_res.GetGPSLogRequest) {
				return func(request *req_res.GetGPSLogRequest) {
					request.IsAllPeriod = false
					request.StartDate, request.EndDate = positionAt(day, 0, 0), positionAt(day, 23, 59)
				}
			}

			// SQL に名前を渡して絞る数（maxTagNamesForSQLFilter）を超えるだけの名前
			manyTagNames := `"TagUnused0"`
			for i := range 40 {
				manyTagNames += fmt.Sprintf(`, "TagUnused%d"`, i+1)
			}

			// 名前が実在するタグを全部含む選び方
			allTagNames := `"no tags", "TagA", "TagHidden"`
			for i := range 20 {
				allTagNames += fmt.Sprintf(`, "TagOther%d"`, i)
			}
			// 除く条件1つだけの検索（画面では、この形のグループになる）
			onlyNot := func(fields string) string {
				return `{"and": [{"not": true, "reps": null, ` + fields + `}], "tags": null, "reps": null}`
			}
			notNoon := func(day int) []string {
				times := []string{}
				for hour := range 24 {
					if hour != 12 {
						if hour != 13 {
							times = append(times, fmt.Sprintf("%d %02d:00", day, hour))
						}
						times = append(times, fmt.Sprintf("%d %02d:20", day, hour))
					}
				}
				return times
			}
			wholeDay := func(day int) []string {
				times := []string{}
				for hour := range 24 {
					times = append(times, fmt.Sprintf("%d %02d:00", day, hour), fmt.Sprintf("%d %02d:20", day, hour))
				}
				return times
			}

			cases := []struct {
				name  string
				query string
				edit  func(*req_res.GetGPSLogRequest)
				want  []string
			}{
				{"除く条件だけで、全部のタグを選んでいれば、時間帯が効く", onlyNot(`"tags": [` + allTagNames + `], ` + noonField), onDay(1), notNoon(1)},
				{"除く条件だけで、選んでいないのが非表示のタグだけなら、時間帯が効く", onlyNot(`"hide_tags": ["TagHidden"], "tags": [` + strings.Replace(allTagNames, `, "TagHidden"`, "", 1) + `], ` + noonField), onDay(1), notNoon(1)},
				{"除く条件だけで、タグの無い記録だけを選んでいれば、点を減らさない", onlyNot(`"tags": ["no tags"], ` + noonField), onDay(1), wholeDay(1)},
				{"除く条件だけで、選んでいないタグがあれば、点を減らさない", onlyNot(`"tags": ["no tags", "TagA"], ` + noonField), onDay(1), wholeDay(1)},
				{"全部のタグが付いた記録だけの条件を、時間帯を足して除く", `{"and": [{"tags_and": true, "tags": ["TagA", "TagB"], "reps": null}, {"not": true, "tags_and": true, "tags": ["TagA", "TagB"], "reps": null, ` + noonField + `}], "tags": null, "reps": null}`,
					onDay(1), notNoon(1)},
				{"除く条件のほうがタグを多く求めていれば、点を減らさない", `{"and": [{"tags_and": true, "tags": ["TagA", "TagB"], "reps": null}, {"not": true, "tags_and": true, "tags": ["TagA", "TagB", "TagC"], "reps": null, ` + noonField + `}], "tags": null, "reps": null}`,
					onDay(1), wholeDay(1)},
				{"1日目の昼 または（昼ではない）。隣の条件で選んだタグでは、除く条件を弱めない", `{"or": [{"tags": [` + allTagNames + `], "reps": null, "period_of_time_start_time_second": 43200, "period_of_time_end_time_second": 43200}, {"not": true, "tags": [` + allTagNames + `], "reps": null, ` + noonField + `}], "tags": null, "reps": null}`,
					onDay(1), slices.Concat(notNoon(1)[:24], []string{"1 12:00"}, notNoon(1)[24:])},
				{"状況のタグの名前が多くても、付いた打刻だけ", positionQuery(allDays + "," + noonField + `, "timeis_keywords": "友人A", "timeis_words": [], "timeis_tags": [` + manyTagNames + `, "TagHidden"]`), nil, noonOf(4)},
				{"時間帯", positionQuery(allDays + "," + noonField), nil, noonOf(1, 2, 3, 4, 5)},
				{"状況と時間帯", positionQuery(allDays + "," + friendField + "," + noonField), nil, append([]string{"2 12:00", "2 12:20"}, noonOf(4)...)},
				{"曜日（水曜）と時間帯", positionQuery(noonField + `, "period_of_time_week_of_days": [3]`), nil, noonOf(2)},
				{"何日も続く打刻の途中の日", positionQuery(allDays + "," + friendField + "," + noonField), onDay(4), noonOf(4)},
				{"期間の前から後まで続く打刻", positionQuery(periodField(positionAt(4, 12, 0), positionAt(4, 12, 20)) + "," + friendField), nil, []string{"4 12:00", "4 12:20"}},
				{"期間の前から後まで続く打刻を除く", `{"and": [` + positionQuery(periodField(positionAt(4, 12, 0), positionAt(4, 12, 20))) + "," + positionQuery(`"not": true,`+periodField(positionAt(4, 12, 0), positionAt(4, 12, 20))+","+friendField) + `], "tags": null, "reps": null}`, nil, []string{}},
				{"期間の外の日は0点", positionQuery(periodField(positionAt(1, 0, 0), positionAt(1, 23, 59)) + "," + noonField), onDay(4), []string{}},
				{"期間を見ない指定なら、ほかの条件だけで絞る", positionQuery(periodField(positionAt(1, 0, 0), positionAt(1, 23, 59)) + "," + friendField + "," + noonField),
					func(request *req_res.GetGPSLogRequest) { onDay(4)(request); request.IgnoresCalendar = true }, noonOf(4)},
				{"昼 または 友人A", `{"or": [` + positionQuery(allDays+","+noonField) + "," + positionQuery(allDays+","+friendField) + `], "tags": null, "reps": null}`,
					onDay(2), []string{"2 12:00", "2 12:20", "2 13:00"}},
				{"友人A、ただし昼を除く（画面が条件をコピーした形）", `{"and": [` + positionQuery(allDays+","+friendField) + "," + positionQuery(`"not": true,`+allDays+","+noonField) + `], "tags": null, "reps": null}`,
					onDay(5), []string{"5 00:00", "5 00:20", "5 01:00"}},
				{"昼、ただし友人Aを除く", `{"and": [` + positionQuery(allDays+","+noonField) + "," + positionQuery(`"not": true,`+allDays+","+friendField) + `], "tags": null, "reps": null}`,
					nil, append(append(noonOf(1), "2 13:00"), noonOf(3, 5)...)},
				{"タグAを除く条件では点を減らさない", `{"and": [` + positionQuery(allDays+","+noonField) + `, {"not": true, "tags": ["TagA"], "reps": null}], "tags": null, "reps": null}`,
					nil, noonOf(1, 2, 3, 4, 5)},
				{"語を除く条件では点を減らさない", `{"and": [` + positionQuery(allDays+","+noonField) + `, {"not": true, "keywords": "東京", "words": [], "tags": null, "reps": null}], "tags": null, "reps": null}`,
					nil, noonOf(1, 2, 3, 4, 5)},
				{"期間を見ないとき、除く条件の期間で0点にならない", `{"and": [` + positionQuery(noonField) + `, {"not": true, "tags": null, "reps": null, ` + periodField(positionAt(1, 0, 0), positionAt(1, 23, 59)) + `}], "tags": null, "reps": null}`,
					func(request *req_res.GetGPSLogRequest) { onDay(4)(request); request.IgnoresCalendar = true }, noonOf(4)},
				{"期間を見ないときも、除く条件の時間帯は効く", `{"and": [` + positionQuery(periodField(positionAt(1, 0, 0), positionAt(1, 23, 59))+","+friendField) + "," + positionQuery(`"not": true,`+periodField(positionAt(1, 0, 0), positionAt(1, 23, 59))+`, "period_of_time_start_time_second": 3600, "period_of_time_end_time_second": 86399`) + `], "tags": null, "reps": null}`,
					func(request *req_res.GetGPSLogRequest) { onDay(4)(request); request.IgnoresCalendar = true }, []string{"4 00:00", "4 00:20"}},
				{"除く条件だけが保管場所を絞るなら、点を減らさない", `{"and": [` + positionQuery(allDays+","+noonField) + `, {"not": true, "tags": null, "reps": ["repo-alpha"], ` + noonField + `}], "tags": null, "reps": null}`,
					nil, noonOf(1, 2, 3, 4, 5)},
				{"両方の条件が同じ保管場所を選んでいれば、除く時間帯が効く", `{"and": [{"tags": null, "reps": ["repo-alpha"], ` + friendField + `}, {"not": true, "tags": null, "reps": ["repo-alpha"], ` + noonField + `}], "tags": null, "reps": null}`,
					onDay(2), []string{}},
				{"画像だけの検索でも、除く時間帯が効く", `{"is_image_only": true, "and": [` + positionQuery(friendField) + "," + positionQuery(`"not": true,`+noonField) + `], "tags": null, "reps": null}`,
					onDay(2), []string{}},
				{"非表示タグの付いた打刻は数えない", positionQuery(allDays + "," + friendField + "," + noonField + `, "hide_tags": ["TagHidden"]`), nil, []string{"2 12:00", "2 12:20"}},
				{"非表示タグが多くて、全部のタグと比べるときも同じ", positionQuery(allDays + "," + friendField + "," + noonField + `, "hide_tags": [` + manyTagNames + `, "TagHidden"]`),
					nil, []string{"2 12:00", "2 12:20"}},
				{"タグの無い打刻だけ", positionQuery(allDays + "," + noonField + `, "timeis_keywords": "友人A", "timeis_words": [], "timeis_tags": ["no tags"]`), nil, []string{"2 12:00", "2 12:20"}},
				{"タグの付いた打刻だけ", positionQuery(allDays + "," + noonField + `, "timeis_keywords": "友人A", "timeis_words": [], "timeis_tags": ["TagHidden"]`), nil, noonOf(4)},
				{"合う打刻が無ければ0点", positionQuery(allDays + `, "timeis_keywords": "友人B", "timeis_words": []`), nil, []string{}},
			}
			for _, c := range cases {
				t.Run(c.name, func(t *testing.T) {
					s.t = t
					if got := s.times(c.query, c.edit); !slices.Equal(got, c.want) {
						t.Errorf("got %v\nwant %v", got, c.want)
					}
				})
			}

			t.Run("期間とタグだけなら、点が1時間空いても範囲は1つ", func(t *testing.T) {
				s.t = t
				if got := s.ranges(positionQuery(allDays), nil); !slices.Equal(got, []string{"1 00:00-5 23:20"}) {
					t.Errorf("got %v", got)
				}
			})
			t.Run("時間帯の条件では、日ごとと、点が30分以上空いた所で分かれる", func(t *testing.T) {
				s.t = t
				want := []string{"1 12:00-1 12:20", "1 13:00-1 13:00", "2 12:00-2 12:20", "2 13:00-2 13:00"}
				if got := s.ranges(positionQuery(periodField(positionAt(1, 0, 0), positionAt(2, 23, 59))+","+noonField), nil); !slices.Equal(got, want) {
					t.Errorf("got %v\nwant %v", got, want)
				}
			})
			t.Run("条件が無ければ、点を絞らず範囲も返さない", func(t *testing.T) {
				s.t = t
				for _, query := range []string{"", "null"} {
					result, _ := s.request(query, nil)
					if len(result.GPSLogs) != 5*48 || result.MatchedRanges != nil {
						t.Errorf("%q: 点 = %d 個 範囲 = %v", query, len(result.GPSLogs), result.MatchedRanges)
					}
				}
			})
			t.Run("間引いても範囲は変わらない", func(t *testing.T) {
				s.t = t
				query := positionQuery(allDays + "," + noonField)
				all, thinned := s.ranges(query, nil), s.ranges(query, func(request *req_res.GetGPSLogRequest) { request.MaxPoints = 2 })
				if len(all) != 10 || !slices.Equal(all, thinned) {
					t.Errorf("全部 = %v 間引き = %v", all, thinned)
				}
			})
			t.Run("読めない条件は、絞らずに返さず断る", func(t *testing.T) {
				s.t = t
				for query, wantCode := range map[string]string{
					`{"tags": 1}`: message.InvalidGetGPSLogRequestDataError,
					`{"and": []}`: message.InvalidKyouResultOptionsError,
				} {
					result, status := s.request(query, nil)
					if status != http.StatusBadRequest || len(result.Errors) != 1 || result.Errors[0].ErrorCode != wantCode || len(result.GPSLogs) != 0 {
						t.Errorf("%s: status = %d errors = %+v 点 = %d 個", query, status, result.Errors, len(result.GPSLogs))
					}
				}
			})
		})
	}
}

// TestHandleGetGPSLog_FindQueryPlace は、場所の条件で、円の外の点が1つも返らないことを見る。
// 記録の検索は、円の中の点の前後の点までを「そこにいた」と数えるので、同じ判定を使うと円の外の位置が出る。
func TestHandleGetGPSLog_FindQueryPlace(t *testing.T) {
	s := newPositionTestServer(t)
	points := []mapFilterTestPoint{}
	for i, latitude := range []float64{35.1, 35.1, 35.0, 35.0, 35.1, 35.0} {
		points = append(points, mapFilterTestPoint{at: positionAt(1, 12, i*5), latitude: latitude, longitude: 139.0})
	}
	writeMapFilterTestGPX(t, points)

	if got, want := s.times(positionQuery(placeField), nil), []string{"1 12:10", "1 12:15", "1 12:25"}; !slices.Equal(got, want) {
		t.Errorf("場所: got %v want %v", got, want)
	}
	if got, want := s.ranges(positionQuery(placeField), nil), []string{"1 12:10-1 12:15", "1 12:25-1 12:25"}; !slices.Equal(got, want) {
		t.Errorf("範囲: got %v want %v", got, want)
	}
	not := `{"and": [` + positionQuery("") + "," + positionQuery(`"not": true,`+placeField) + `], "tags": null, "reps": null}`
	if got, want := s.times(not, nil), []string{"1 12:00", "1 12:05", "1 12:20"}; !slices.Equal(got, want) {
		t.Errorf("場所を除く: got %v want %v", got, want)
	}
}

// TestSharedAndExportedGPSLogs_OnlyMatched は、共有ページと HTML 出力で渡す位置情報が、条件に合う点だけになることを見る。
// 条件の外の点が1つでも混ざると、隠したつもりの位置が相手に渡る。
func TestSharedAndExportedGPSLogs_OnlyMatched(t *testing.T) {
	s := newPositionTestServer(t)
	writeHourlyPoints(t, 1, 3)
	end := positionAt(2, 12, 30)
	addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "友人Aと散歩", positionAt(2, 11, 30), &end)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "昼のメモ", positionAt(2, 12, 10))

	allDays := periodField(positionAt(1, 0, 0), positionAt(3, 23, 59))
	timesOf := func(gpsLogs []reps.GPSLog) []string {
		times := []string{}
		for _, gpsLog := range gpsLogs {
			times = append(times, gpsLog.RelatedTime.In(time.Local).Format("2 15:04"))
		}
		slices.Sort(times)
		return times
	}
	friendNoon := []string{"2 12:00", "2 12:20"}
	cases := []struct {
		name  string
		query string
		want  []string
	}{
		{"状況と時間帯", positionQuery(allDays + "," + friendField + "," + noonField), friendNoon},
		{"期間なしの状況と時間帯", positionQuery(friendField + "," + noonField), friendNoon},
		{"開始だけの期間は、渡す記録の日まで", positionQuery(`"calendar_start_time": "` + positionAt(2, 0, 0).Format(time.RFC3339) + `",` + friendField + "," + noonField), friendNoon},
		{"期間より長い打刻", positionQuery(periodField(positionAt(2, 12, 0), positionAt(2, 12, 20)) + "," + friendField), friendNoon},
		{"昼を除く", `{"and": [` + positionQuery(allDays+","+friendField) + "," + positionQuery(`"not": true,`+allDays+`, "period_of_time_start_time_second": 0, "period_of_time_end_time_second": 43199`) + `], "tags": null, "reps": null}`, friendNoon},
	}
	for _, c := range cases {
		t.Run("共有/"+c.name, func(t *testing.T) {
			info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", c.query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithLocations = true })
			shared := getSharedKyous(t, s.tsURL, info.ShareID)
			if len(shared.Errors) != 0 {
				t.Fatalf("errors: %+v", shared.Errors)
			}
			if got := timesOf(shared.GPSLogs); !slices.Equal(got, c.want) {
				t.Errorf("got %v want %v", got, c.want)
			}
			if len(shared.MatchedGPSRanges) != 1 {
				t.Errorf("範囲 = %v", shared.MatchedGPSRanges)
			}
		})
	}
	t.Run("共有した後に記録保管場所とタグが増えても、除いた位置は渡らない", func(t *testing.T) {
		repNamesResp := postJSON(t, s.tsURL+"/api/get_all_rep_names", &req_res.GetAllRepNamesRequest{SessionID: s.sessionID, LocaleName: "ja"})
		defer repNamesResp.Body.Close()
		repNames := &req_res.GetAllRepNamesResponse{}
		if err := json.NewDecoder(repNamesResp.Body).Decode(repNames); err != nil || len(repNames.RepNames) == 0 {
			t.Fatalf("rep 名 = %v err = %v", repNames.RepNames, err)
		}
		encodedRepNames, err := json.Marshal(repNames.RepNames)
		if err != nil {
			t.Fatal(err)
		}
		query := `{"and": [{"not": true, "tags": ["no tags"], "reps": ` + string(encodedRepNames) + `, "period_of_time_start_time_second": 0, "period_of_time_end_time_second": 43199}], "tags": null, "reps": null, ` + periodField(positionAt(2, 0, 0), positionAt(2, 12, 30)) + `}`
		info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithLocations = true })
		if got := timesOf(getSharedKyous(t, s.tsURL, info.ShareID).GPSLogs); !slices.Equal(got, friendNoon) {
			t.Errorf("共有した直後: got %v want %v", got, friendNoon)
		}
		// 記録保管場所は、保存した条件が「全部」のままになっていることで確かめる
		infosResp := postJSON(t, s.tsURL+"/api/get_share_kyou_list_infos", &req_res.GetShareKyouListInfosRequest{SessionID: s.sessionID, LocaleName: "ja"})
		defer infosResp.Body.Close()
		saved, err := io.ReadAll(infosResp.Body)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(saved), `"not":true`) || strings.Contains(string(saved), `"reps":[`) {
			t.Errorf("保存した条件に、全部の記録保管場所の名前が残っている")
		}
		addTestTagTo(t, s.tsURL, s.sessionID, addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "後から足したメモ", positionAt(3, 12, 10)), "TagAddedLater")
		if got := timesOf(getSharedKyous(t, s.tsURL, info.ShareID).GPSLogs); !slices.Equal(got, friendNoon) {
			t.Errorf("タグが増えた後: got %v want %v", got, friendNoon)
		}
	})
	t.Run("期間より長い打刻を除いた共有には、その間の位置も記録も入らない", func(t *testing.T) {
		noon := periodField(positionAt(2, 12, 0), positionAt(2, 12, 20))
		query := `{"and": [` + positionQuery(noon) + "," + positionQuery(`"not": true,`+noon+","+friendField) + `], "tags": null, "reps": null}`
		info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithLocations = true })
		shared := getSharedKyous(t, s.tsURL, info.ShareID)
		if len(shared.Errors)+len(shared.Kyous)+len(shared.GPSLogs)+len(shared.MatchedGPSRanges) != 0 {
			t.Errorf("errors = %+v 記録 = %d 件 点 = %d 個 範囲 = %v", shared.Errors, len(shared.Kyous), len(shared.GPSLogs), shared.MatchedGPSRanges)
		}
	})
	t.Run("位置情報を含めない共有には、範囲も入らない", func(t *testing.T) {
		info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", cases[0].query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithLocations = false })
		if shared := getSharedKyous(t, s.tsURL, info.ShareID); len(shared.GPSLogs)+len(shared.MatchedGPSRanges) != 0 {
			t.Errorf("点 = %d 個 範囲 = %v", len(shared.GPSLogs), shared.MatchedGPSRanges)
		}
	})

	t.Run("出力は、列ごとの範囲を持つ", func(t *testing.T) {
		if _, err := readExportTemplate(); err != nil {
			t.Skip("出力用のひな形が embed に無い（npm run prepare_install を通していないビルド）")
		}
		exported := exportKyouHTML(t, s.tsURL, s.sessionID, func(req *req_res.ExportKyouHTMLRequest) {
			req.IncludeGPSLog = true
			req.Columns = nil
			for _, query := range []string{cases[0].query, positionQuery(periodField(positionAt(3, 0, 0), positionAt(3, 2, 0)))} {
				column := req_res.ExportKyouHTMLColumn{}
				if err := json.Unmarshal([]byte(query), &column); err != nil {
					t.Fatalf("unmarshal export column: %v", err)
				}
				req.Columns = append(req.Columns, column)
			}
		})
		if len(exported.Errors) != 0 {
			t.Fatalf("errors: %+v", exported.Errors)
		}
		raw, err := json.Marshal(extractExportPayload(t, exported.HTML))
		if err != nil {
			t.Fatal(err)
		}
		payload := struct {
			GPSLogs []reps.GPSLog `json:"gps_logs"`
			Columns []struct {
				MatchedGPSRanges []reps.GPSLogRange `json:"matched_gps_ranges"`
			} `json:"columns"`
		}{}
		if err := json.Unmarshal(raw, &payload); err != nil {
			t.Fatal(err)
		}
		if got, want := timesOf(payload.GPSLogs), append(slices.Clone(friendNoon), "3 00:00", "3 00:20", "3 01:00", "3 01:20", "3 02:00"); !slices.Equal(got, want) {
			t.Errorf("点: got %v want %v", got, want)
		}
		for i, want := range []reps.GPSLogRange{
			{StartTime: positionAt(2, 12, 0), EndTime: positionAt(2, 12, 20)},
			{StartTime: positionAt(3, 0, 0), EndTime: positionAt(3, 2, 0)},
		} {
			ranges := payload.Columns[i].MatchedGPSRanges
			if len(ranges) != 1 || !ranges[0].StartTime.Equal(want.StartTime) || !ranges[0].EndTime.Equal(want.EndTime) {
				t.Errorf("列 %d の範囲 = %v want %v", i, ranges, want)
			}
		}
	})
}

// TestFindBundleGPSLogs_FailsWithoutFilter は、条件の判定を作れないとき、点を返さずエラーにすることを見る。
func TestFindBundleGPSLogs_FailsWithoutFilter(t *testing.T) {
	gpsLogs, ranges, err := findBundleGPSLogs(t.Context(), &reps.GkillRepositories{}, &find.FindQuery{And: []find.FindQuery{}}, nil)
	if err == nil || gpsLogs != nil || ranges != nil {
		t.Errorf("点 = %v 範囲 = %v err = %v", gpsLogs, ranges, err)
	}
}
