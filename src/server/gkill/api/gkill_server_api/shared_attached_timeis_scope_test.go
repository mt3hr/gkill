package gkill_server_api

// 共有ページと HTML 出力に付ける打刻の範囲を確かめる（ADR-0727）。

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
)

// TestSharedAndExportedTimeIs_OnlyMatched は、条件に合わない打刻の題名が、応答のどこにも入らないことを見る。
// 画面に出ないだけでは足りない。共有の応答は、共有 ID を知っていれば誰でも読める。
func TestSharedAndExportedTimeIs_OnlyMatched(t *testing.T) {
	s := newPositionTestServer(t)
	noon := positionAt(2, 13, 0)
	midnight := positionAt(2, 0, 30)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "昼のメモ", positionAt(2, 12, 0))
	for _, timeis := range []struct {
		title    string
		tag      string
		fromPrev bool
		endsSoon bool
	}{
		{title: "途中から・タグなし"},
		{title: "途中から・選んでいないタグ", tag: "TagB"},
		{title: "途中から・非表示のタグ", tag: "TagHidden"},
		{title: "前日から・タグなし", fromPrev: true},
		{title: "前日から・選んだタグ", tag: "TagA", fromPrev: true},
		{title: "前日から・選んでいないタグ", tag: "TagB", fromPrev: true},
		{title: "前日から・非表示のタグ", tag: "TagHidden", fromPrev: true},
		{title: "前日から・どの記録とも重ならない", fromPrev: true, endsSoon: true},
	} {
		start, end := positionAt(2, 11, 0), noon
		if timeis.fromPrev {
			start = positionAt(1, 22, 0)
		}
		if timeis.endsSoon {
			end = midnight
		}
		id := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, timeis.title, start, &end)
		if timeis.tag != "" {
			addTestTagTo(t, s.tsURL, s.sessionID, id, timeis.tag)
		}
	}
	forbidden := []string{"選んでいないタグ", "非表示のタグ", "どの記録とも重ならない"}
	want := []string{"前日から・タグなし", "前日から・選んだタグ", "途中から・タグなし"}

	period := periodField(positionAt(2, 0, 0), positionAt(2, 23, 59))
	const tags = `"keywords": "", "words": null, "reps": null, "tags": ["no tags", "TagA"], "hide_tags": ["TagHidden"]`
	for name, query := range map[string]string{
		"1つの条件":   `{` + tags + `, ` + period + `}`,
		"組み合わせ":   `{"tags": null, "reps": null, "or": [{` + tags + `, ` + period + `}, {` + tags + `, ` + periodField(positionAt(20, 0, 0), positionAt(20, 23, 59)) + `}]}`,
		"Not で除く": `{"tags": null, "reps": null, "and": [{"tags": null, "reps": null, "hide_tags": ["TagHidden"], ` + period + `}, {"not": true, "tags": ["TagB"], "reps": null}]}`,
		// 画面で足した条件には、今の期間もコピーされる
		"期間のある Not で除く": `{"tags": null, "reps": null, "and": [{"tags": null, "reps": null, "hide_tags": ["TagHidden"], ` + period + `}, {"not": true, "tags": ["TagB"], "reps": null, ` + period + `}]}`,
		// 20日の条件だけが選んでいるタグは、2日の記録には効かない
		"期間ごとに違うタグ":  `{"tags": null, "reps": null, "or": [{` + tags + `, ` + period + `}, {"tags": ["TagA", "TagB", "TagHidden"], "reps": null, ` + periodField(positionAt(20, 0, 0), positionAt(20, 23, 59)) + `}]}`,
		"時間帯だけの Not": `{"tags": null, "reps": null, "and": [{` + tags + `, ` + period + `}, {"not": true, "tags": null, "reps": null, "period_of_time_start_time_second": 0, "period_of_time_end_time_second": 3600}]}`,
	} {
		check := func(t *testing.T, body string, titles []string) {
			for _, title := range forbidden {
				if strings.Contains(body, title) {
					t.Errorf("「%s」の打刻の題名が渡っている", title)
				}
			}
			slices.Sort(titles)
			if !slices.Equal(titles, slices.Sorted(slices.Values(want))) {
				t.Errorf("付ける打刻 = %v want %v", titles, want)
			}
		}
		t.Run("共有/"+name, func(t *testing.T) {
			info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithTimeIss = true })
			shared := getSharedKyous(t, s.tsURL, info.ShareID)
			body, err := json.Marshal(shared)
			if err != nil || len(shared.Errors) != 0 {
				t.Fatalf("errors = %+v err = %v", shared.Errors, err)
			}
			titles := []string{}
			for _, timeis := range shared.AttachedTimeIss {
				titles = append(titles, timeis.Title)
			}
			check(t, string(body), titles)
			// 画面は、記録と打刻の両方がそろったものだけを出す
			if len(shared.AttachedTimeIsKyous) != len(shared.AttachedTimeIss) {
				t.Errorf("打刻の記録 = %d 件 打刻 = %d 件", len(shared.AttachedTimeIsKyous), len(shared.AttachedTimeIss))
			}
		})
		t.Run("出力/"+name, func(t *testing.T) {
			if _, err := readExportTemplate(); err != nil {
				t.Skip("出力用のひな形が embed に無い（npm run prepare_install を通していないビルド）")
			}
			exported := exportKyouHTML(t, s.tsURL, s.sessionID, func(req *req_res.ExportKyouHTMLRequest) {
				req.IncludeAttachedTimeIss = true
				column := req_res.ExportKyouHTMLColumn{}
				if err := json.Unmarshal([]byte(query), &column); err != nil {
					t.Fatalf("unmarshal export column: %v", err)
				}
				req.Columns = []req_res.ExportKyouHTMLColumn{column}
			})
			if len(exported.Errors) != 0 {
				t.Fatalf("errors: %+v", exported.Errors)
			}
			payload := extractExportPayload(t, exported.HTML)
			body, err := json.Marshal(payload)
			if err != nil {
				t.Fatal(err)
			}
			titles := []string{}
			attached, _ := payload["attached_timeiss"].([]any)
			for _, timeis := range attached {
				title, _ := timeis.(map[string]any)["title"].(string)
				titles = append(titles, title)
			}
			check(t, string(body), titles)
		})
	}
}

// TestSharedTimeIs_StatusCoveringWholePeriod は、期間の前から後まで続く打刻を「状況」で選んだ共有に、その間の記録と打刻が入り、
// 「ではない」にした共有には、どちらも入らないことを見る。
func TestSharedTimeIs_StatusCoveringWholePeriod(t *testing.T) {
	s := newPositionTestServer(t)
	tripEnd, otherEnd := positionAt(5, 9, 0), positionAt(3, 13, 0)
	addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "友人Aと旅行", positionAt(2, 9, 0), &tripEnd)
	addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "昼ごはん", positionAt(3, 12, 0), &otherEnd)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "旅行中のメモ", positionAt(3, 12, 30))
	period := periodField(positionAt(3, 0, 0), positionAt(3, 23, 59))

	for _, c := range []struct {
		name      string
		query     string
		wantKyous int
		want      []string
	}{
		{"状況", positionQuery(period + "," + friendField + `, "rep_types": ["kmemo"]`), 1, []string{"友人Aと旅行", "昼ごはん"}},
		{"ではない", `{"and": [` + positionQuery(period) + "," + positionQuery(`"not": true,`+period+","+friendField) + `], "tags": null, "reps": null, "rep_types": ["kmemo"]}`, 0, []string{}},
	} {
		t.Run(c.name, func(t *testing.T) {
			info := addSharedKyouListWith(t, s.tsURL, s.sessionID, "gkill", c.query, func(info *req_res.ShareKyouListInfo) { info.IsShareWithTimeIss = true })
			shared := getSharedKyous(t, s.tsURL, info.ShareID)
			titles := []string{}
			for _, timeis := range shared.AttachedTimeIss {
				titles = append(titles, timeis.Title)
			}
			slices.Sort(titles)
			if len(shared.Errors) != 0 || len(shared.Kyous) != c.wantKyous || !slices.Equal(titles, slices.Sorted(slices.Values(c.want))) {
				t.Errorf("errors = %+v 記録 = %d 件 want %d 件 付いた打刻 = %v want %v", shared.Errors, len(shared.Kyous), c.wantKyous, titles, c.want)
			}
		})
	}
}

// TestExportedTimeIs_ReKyouTargetIsNotAttached は、リポストが指す打刻を、ほかの記録に「実行中」として付けないことを見る。
// 参照先の本体はリポストの行のために埋め込む（ADR-0422）が、非表示のタグの付いた打刻は、付ける打刻にはならない。
func TestExportedTimeIs_ReKyouTargetIsNotAttached(t *testing.T) {
	if _, err := readExportTemplate(); err != nil {
		t.Skip("出力用のひな形が embed に無い（npm run prepare_install を通していないビルド）")
	}
	s := newPositionTestServer(t)
	addTestKmemoWithRelatedTime(t, s.tsURL, s.sessionID, "昼のメモ", positionAt(2, 12, 0))
	end := positionAt(2, 13, 0)
	target := addTestTimeIsWithPeriod(t, s.tsURL, s.sessionID, "参照先の打刻", positionAt(2, 11, 0), &end)
	addTestTagTo(t, s.tsURL, s.sessionID, target, "TagHidden")
	addTestReKyouTo(t, s.tsURL, s.sessionID, target, positionAt(2, 14, 0))

	exported := exportKyouHTML(t, s.tsURL, s.sessionID, func(req *req_res.ExportKyouHTMLRequest) {
		req.IncludeAttachedTimeIss = true
		column := req_res.ExportKyouHTMLColumn{}
		query := `{"tags": null, "reps": null, "hide_tags": ["TagHidden"], ` + periodField(positionAt(2, 0, 0), positionAt(2, 23, 59)) + `}`
		if err := json.Unmarshal([]byte(query), &column); err != nil {
			t.Fatalf("unmarshal export column: %v", err)
		}
		req.Columns = []req_res.ExportKyouHTMLColumn{column}
	})
	if len(exported.Errors) != 0 {
		t.Fatalf("errors: %+v", exported.Errors)
	}
	payload := extractExportPayload(t, exported.HTML)
	if timeiss, _ := payload["timeiss"].([]any); len(timeiss) != 1 {
		t.Errorf("参照先の打刻の本体 = %d 件 want 1 件", len(timeiss))
	}
	for _, key := range []string{"attached_timeiss", "attached_timeis_kyous"} {
		if attached, _ := payload[key].([]any); len(attached) != 0 {
			t.Errorf("%s = %d 件 want 0 件", key, len(attached))
		}
	}
}
