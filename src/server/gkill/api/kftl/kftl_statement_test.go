package kftl

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

// helperGenerateLines calls generateKFTLLines with minimal dependencies.
// It does NOT call DoRequest, so no real repositories are needed.
func helperGenerateLines(t *testing.T, text string) []KFTLStatementLine {
	t.Helper()
	stmt := &KFTLStatement{StatementText: text}
	factory := newKFTLFactory()
	factory.reset()
	txID := sqlite3impl.GenerateNewID()
	// 本番の基準時刻はサーバの時間帯（time.Now()）か、画面が送った時間帯。書いた日時はこの時間帯で読む
	baseTime := time.Date(2025, 6, 1, 12, 0, 0, 0, time.Local)

	lines, err := stmt.generateKFTLLines(
		factory,
		txID,
		baseTime,
		&reps.GkillRepositories{},        // not used during line generation
		&user_config.ApplicationConfig{}, // not used during line generation
		"test-user", "test-device", "test-app", "ja",
	)
	if err != nil {
		t.Fatalf("generateKFTLLines error: %v", err)
	}
	return lines
}

// helperApplyToRequestMap generates lines and applies them to a request map.
func helperApplyToRequestMap(t *testing.T, text string) *KFTLRequestMap {
	t.Helper()
	lines := helperGenerateLines(t, text)
	requestMap := NewKFTLRequestMap()
	for _, line := range lines {
		if err := line.ApplyThisLineToRequestMap(context.Background(), requestMap); err != nil {
			t.Fatalf("ApplyThisLineToRequestMap error on line %q: %v",
				line.GetStatementLineText(), err)
		}
	}
	return requestMap
}

func TestStatement_EmptyText(t *testing.T) {
	lines := helperGenerateLines(t, "")
	// An empty string splits into one empty line, which becomes a kmemo line
	if len(lines) != 1 {
		t.Fatalf("expected 1 line for empty text, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kmemo" {
		t.Errorf("expected kmemo label, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_SingleKmemoLine(t *testing.T) {
	lines := helperGenerateLines(t, "hello world")
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kmemo" {
		t.Errorf("expected kmemo, got %s", lines[0].GetLabelName())
	}
	if lines[0].GetStatementLineText() != "hello world" {
		t.Errorf("expected 'hello world', got %q", lines[0].GetStatementLineText())
	}
}

func TestStatement_MultilineKmemo(t *testing.T) {
	text := "line one\nline two\nline three"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	for _, l := range lines {
		if l.GetLabelName() != "kmemo" {
			t.Errorf("expected kmemo, got %s", l.GetLabelName())
		}
	}
	// All lines should share the same target ID (continuation)
	id0 := lines[0].GetContext().ThisStatementLineTargetID
	for i := 1; i < len(lines); i++ {
		if lines[i].GetContext().ThisStatementLineTargetID != id0 {
			t.Errorf("line %d target ID %s != line 0 target ID %s",
				i, lines[i].GetContext().ThisStatementLineTargetID, id0)
		}
	}
}

func TestStatement_KmemoWithTag(t *testing.T) {
	// First line is the kmemo content, tag prefix "。" triggers tag on next line
	text := "。tag1\nhello"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "kmemo" {
		t.Errorf("line 1: expected kmemo, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_SplitSeparatesEntities(t *testing.T) {
	// Two kmemos separated by split character "、"
	text := "first memo\n、\nsecond memo"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kmemo" {
		t.Errorf("line 0: expected kmemo, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "split" {
		t.Errorf("line 1: expected split, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "kmemo" {
		t.Errorf("line 2: expected kmemo, got %s", lines[2].GetLabelName())
	}
	// The two kmemos should have different target IDs
	id0 := lines[0].GetContext().ThisStatementLineTargetID
	id2 := lines[2].GetContext().ThisStatementLineTargetID
	if id0 == id2 {
		t.Error("expected different target IDs after split")
	}
}

func TestStatement_SplitAndNextSecondIncrementsAddSecond(t *testing.T) {
	text := "first\n、、\nsecond"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[1].GetLabelName() != "split+1s" {
		t.Errorf("line 1: expected split+1s, got %s", lines[1].GetLabelName())
	}
	// After a split-and-next-second, the AddSecond on the next line's context should be 1
	if lines[2].GetContext().AddSecond != 1 {
		t.Errorf("expected AddSecond=1 after split+1s, got %d", lines[2].GetContext().AddSecond)
	}
}

func TestStatement_SaveCharacterStopsProcessing(t *testing.T) {
	// "！" on a non-first line should stop processing
	text := "memo content\n！\nthis should be ignored"
	lines := helperGenerateLines(t, text)
	// Should only have the first line (kmemo); the "！" line triggers break
	if len(lines) != 1 {
		t.Fatalf("expected 1 line (stop at save character), got %d", len(lines))
	}
	if lines[0].GetStatementLineText() != "memo content" {
		t.Errorf("expected 'memo content', got %q", lines[0].GetStatementLineText())
	}
}

func TestStatement_SaveCharacterOnFirstLineDoesNotStop(t *testing.T) {
	// "！" on the first line should NOT stop processing
	text := "！"
	lines := helperGenerateLines(t, text)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line, got %d", len(lines))
	}
}

func TestStatement_TagAppliedToRequestMap(t *testing.T) {
	// Tag line + kmemo content: the tag should be inherited by the kmemo request
	text := "。myTag\nhello"
	requestMap := helperApplyToRequestMap(t, text)

	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}

	tags := all[0].GetTags()
	found := false
	for _, tag := range tags {
		if tag == "myTag" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected tag 'myTag' in request, got tags %v", tags)
	}
}

func TestStatement_MultipleTagsParsed(t *testing.T) {
	// Multiple tags separated by "、" on one tag line
	text := "。tagA、tagB、tagC\nhello"
	requestMap := helperApplyToRequestMap(t, text)

	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}

	tags := all[0].GetTags()
	expected := []string{"tagA", "tagB", "tagC"}
	if len(tags) != len(expected) {
		t.Fatalf("expected %d tags, got %d: %v", len(expected), len(tags), tags)
	}
	for i, e := range expected {
		if tags[i] != e {
			t.Errorf("tag[%d]: expected %s, got %s", i, e, tags[i])
		}
	}
}

// TestStatement_TagSeparatorsAreSameEverywhere は、タグの名前を書けるどの行でも、
// 「、」「,」「，」の3文字が同じように区切りになることを確認する（画面のタグ欄 kyou-tags.ts と同じ3文字）。
func TestStatement_TagSeparatorsAreSameEverywhere(t *testing.T) {
	const names = "TagA， TagB、TagC,TagD，"
	want := []string{"TagA", "TagB", "TagC", "TagD"}
	searchTags := func(t *testing.T, requestMap *KFTLRequestMap) []string {
		t.Helper()
		for _, request := range requestMap.All() {
			if endRequest, ok := request.(*kftlTimeIsEndByTagRequest); ok {
				return endRequest.searchTags
			}
		}
		t.Fatal("タグで打刻を終了する要求が無い")
		return nil
	}
	cases := []struct {
		name string
		text string
		tags func(t *testing.T, requestMap *KFTLRequestMap) []string
	}{
		{"タグ行", "。" + names + "\nメモ", func(_ *testing.T, requestMap *KFTLRequestMap) []string {
			return requestMap.All()[0].GetTags()
		}},
		{"リポストタスクの中のタグ行", "メモ\n～～\n。" + names + "\n仕事\n～～", func(t *testing.T, requestMap *KFTLRequestMap) []string {
			return helperMiReKyouRequest(t, requestMap).GetTags()
		}},
		{"タグで打刻を終了", "ーたえ\n" + names, searchTags},
		{"タグで打刻を終了（あれば）", "ーいたえ\n" + names, searchTags},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.tags(t, helperApplyToRequestMap(t, c.text)); !slices.Equal(got, want) {
				t.Errorf("タグ = %q, want %q", got, want)
			}
		})
	}
}

// 同じ名前のタグを2回書いても1件だけ付ける（画面のタグ欄 parse_tag_names と同じく、大文字と小文字を区別せず、先に書いたほうを残す）。
// サーバの重複チェックはタグの ID しか見ないので、ここで除かないと同じ名前のタグが2件保存される。
func TestStatement_SameTagIsAttachedOnce(t *testing.T) {
	firstRequest := func(_ *testing.T, requestMap *KFTLRequestMap) KFTLRequest { return requestMap.All()[0] }
	cases := []struct {
		name    string
		text    string
		request func(t *testing.T, requestMap *KFTLRequestMap) KFTLRequest
		want    []string
	}{
		{"1行の中", "メモ\n。TagA、TagB、TagA", firstRequest, []string{"TagA", "TagB"}},
		{"2行に分けて", "メモ\n。TagA\n。TagB\n。TagA", firstRequest, []string{"TagA", "TagB"}},
		{"大文字と小文字だけの違い", "メモ\n。Work、work", firstRequest, []string{"Work"}},
		{"本文の前と後ろ", "。TagA\nメモ\n。taga、TagB", firstRequest, []string{"TagA", "TagB"}},
		{"リポストタスクの中", "メモ\n。TagA\n～～\n。TagA、TagA\n仕事\n～～", func(t *testing.T, requestMap *KFTLRequestMap) KFTLRequest {
			return helperMiReKyouRequest(t, requestMap)
		}, []string{"TagA"}},
		{"支出の項目", "ーん\n店\n品物\n-500\n。TagA、TagA", func(t *testing.T, requestMap *KFTLRequestMap) KFTLRequest {
			for _, request := range requestMap.All() {
				if nlog, ok := request.(*kftlNlogRequest); ok {
					return nlog
				}
			}
			t.Fatal("支出の要求が無い")
			return nil
		}, []string{"TagA"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := c.request(t, helperApplyToRequestMap(t, c.text)).GetTags(); !slices.Equal(got, c.want) {
				t.Errorf("タグ = %q, want %q", got, c.want)
			}
		})
	}
}

func TestStatement_SplitCreatesMultipleRequests(t *testing.T) {
	text := "first memo\n、\nsecond memo"
	requestMap := helperApplyToRequestMap(t, text)

	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests after split, got %d", len(all))
	}
	if all[0].GetRequestID() == all[1].GetRequestID() {
		t.Error("expected different request IDs for split entities")
	}
}

func TestStatement_EmptyKmemoApplyProducesOneRequest(t *testing.T) {
	text := ""
	requestMap := helperApplyToRequestMap(t, text)

	all := requestMap.All()
	// Empty text produces one kmemo line with empty content
	if len(all) != 1 {
		t.Fatalf("expected 1 request for empty text, got %d", len(all))
	}
}

func TestStatement_TextBlockApplied(t *testing.T) {
	// Start text "ーー", content lines, end text "ーー"
	text := "ーー\ntext content line 1\ntext content line 2\nーー"
	requestMap := helperApplyToRequestMap(t, text)

	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}

	textsMap := all[0].GetTextsMap()
	if len(textsMap) == 0 {
		t.Fatal("expected text content in request, got empty texts map")
	}

	// Find the text entry and verify content
	found := false
	for _, content := range textsMap {
		if content == "text content line 1\ntext content line 2" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected multiline text content, got texts map: %v", textsMap)
	}
}

func TestStatement_ConstructionOnly(t *testing.T) {
	// Verify that KFTLStatement can be constructed with StatementText
	stmt := &KFTLStatement{StatementText: "test"}
	if stmt.StatementText != "test" {
		t.Errorf("expected StatementText='test', got %q", stmt.StatementText)
	}
}

// ─── Phase 1: Data type KFTL statement tests (項番12-22) ───────────────────

func TestStatement_LantanaLine(t *testing.T) {
	// "ーら" triggers lantana, next line is mood value (項番13)
	text := "ーら\n5"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "lantana" {
		t.Errorf("line 0: expected lantana, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "lantanaMood" {
		t.Errorf("line 1: expected lantanaMood, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_LantanaWithTag(t *testing.T) {
	// Tag + lantana with mood (項番13 variant with tag)
	text := "。myTag\nーら\n7"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "lantana" {
		t.Errorf("line 1: expected lantana, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "lantanaMood" {
		t.Errorf("line 2: expected lantanaMood, got %s", lines[2].GetLabelName())
	}
}

func TestStatement_LantanaWithRelatedTime(t *testing.T) {
	// Related time + lantana (項番13 variant with time)
	text := "？2025-06-01T10:00:00+09:00\nーら\n3"
	lines := helperGenerateLines(t, text)
	if len(lines) < 3 {
		t.Fatalf("expected at least 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "relatedTime" {
		t.Errorf("line 0: expected relatedTime, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "lantana" {
		t.Errorf("line 1: expected lantana, got %s", lines[1].GetLabelName())
	}
}

// TestStatement_LantanaFromWearOS は Wear OS のウォッチアプリが実際に送る文字列を固定する。
//
// 対の実装: src/wear_os/watch_app/.../data/LantanaKftl.kt の buildLantanaKftlText。
// ここが守るのは次の3点で、どれが崩れてもサーバは 200 を返し、エラーも出ずに記録だけが変わる:
//   - ASCII プレフィックス "?" / "/mood" が日本語版と同じ行として解釈されること
//     （外れると気分値ではなく Kmemo が2件書かれる）
//   - 関連時刻が "yyyy-MM-dd HH:mm:ss" で読めること
//     （dateFormats にオフセット付き ISO8601 は無い。付けると行エラーで送信全体が失敗する）
//   - 関連時刻の行が Lantana へ引き継がれ、余分なリクエストが残らないこと
func TestStatement_LantanaFromWearOS(t *testing.T) {
	text := "?2026-09-10 14:32:05\n/mood\n7"

	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	wantLabels := []string{"relatedTime", "lantana", "lantanaMood"}
	for i, want := range wantLabels {
		if got := lines[i].GetLabelName(); got != want {
			t.Errorf("line %d: expected %s, got %s", i, want, got)
		}
	}

	requestMap := helperApplyToRequestMap(t, text)
	requests := requestMap.All()
	if len(requests) != 1 {
		t.Fatalf("expected exactly 1 request (a leftover prototype would become a stray record), got %d", len(requests))
	}
	lantanaReq, ok := requests[0].(*kftlLantanaRequest)
	if !ok {
		t.Fatalf("expected *kftlLantanaRequest, got %T", requests[0])
	}
	if lantanaReq.mood != 7 {
		t.Errorf("expected mood 7, got %d", lantanaReq.mood)
	}
	wantTime := time.Date(2026, 9, 10, 14, 32, 5, 0, time.Local)
	if got := lantanaReq.GetRelatedTime(); !got.Equal(wantTime) {
		t.Errorf("expected related time %s, got %s", wantTime, got)
	}
}

// TestStatement_LantanaFromWearOSRejectsOutOfRangeMood は、ウォッチ側の検査をすり抜けた
// 範囲外の気分値をサーバが行エラーにすることを確かめる（エラーを出さずに保存しない）。
func TestStatement_LantanaFromWearOSRejectsOutOfRangeMood(t *testing.T) {
	lines := helperGenerateLines(t, "?2026-09-10 14:32:05\n/mood\n11")
	requestMap := NewKFTLRequestMap()
	var lastErr error
	for _, line := range lines {
		if err := line.ApplyThisLineToRequestMap(context.Background(), requestMap); err != nil {
			lastErr = err
		}
	}
	if lastErr == nil {
		t.Fatal("expected an input error for mood 11, got nil")
	}
	var inputErr *KFTLInputError
	if !errors.As(lastErr, &inputErr) {
		t.Fatalf("expected *KFTLInputError, got %T", lastErr)
	}
	if inputErr.MessageID != "KFTL_LANTANA_OUT_OF_RANGE_MOOD_VALUE_MESSAGE_TITLE" {
		t.Errorf("unexpected message id: %s", inputErr.MessageID)
	}
}

func TestStatement_MiLine(t *testing.T) {
	// "ーみ" triggers mi, next line is title (項番14)
	text := "ーみ\nテストタスク"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "mi" {
		t.Errorf("line 0: expected mi, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "miTitle" {
		t.Errorf("line 1: expected miTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_MiWithTag(t *testing.T) {
	// Tag + mi (項番14 variant with tag)
	text := "。taskTag\nーみ\nマイタスク"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "mi" {
		t.Errorf("line 1: expected mi, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "miTitle" {
		t.Errorf("line 2: expected miTitle, got %s", lines[2].GetLabelName())
	}
}

func TestStatement_MiLineOrder(t *testing.T) {
	// The Mi line order must match the AddMi screen (add-mi-view.vue):
	// title -> board name -> estimate start -> estimate end -> limit.
	// Nothing else pins this order down, so a chain edit would go unnoticed.
	text := "ーみ\nテストタスク\n仕事\n2025-03-20\n2025-03-21\n2025-03-22"
	lines := helperGenerateLines(t, text)
	expected := []string{"mi", "miTitle", "miBoardName", "miEstimateStartTime", "miEstimateEndTime", "miLimitTime"}
	if len(lines) != len(expected) {
		t.Fatalf("expected %d lines, got %d", len(expected), len(lines))
	}
	for i, want := range expected {
		if lines[i].GetLabelName() != want {
			t.Errorf("line %d: expected %s, got %s", i, want, lines[i].GetLabelName())
		}
	}
}

func TestStatement_NlogLine(t *testing.T) {
	// "ーん" triggers nlog, next lines are shop name then amount (項番15)
	text := "ーん\n500\nテスト店"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "nlog" {
		t.Errorf("line 0: expected nlog, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_TimeIsLine(t *testing.T) {
	// "ーち" triggers timeis (start+end), next line is title (項番16)
	text := "ーち\n作業テスト"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIs" {
		t.Errorf("line 0: expected timeIs, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsTitle" {
		t.Errorf("line 1: expected timeIsTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_TimeIsStartLine(t *testing.T) {
	// "ーた" triggers timeis start (項番17)
	text := "ーた\n開始作業"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsStart" {
		t.Errorf("line 0: expected timeIsStart, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsStartTitle" {
		t.Errorf("line 1: expected timeIsStartTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_TimeIsEndLine(t *testing.T) {
	// "ーえ" triggers timeis end by title (項番18)
	text := "ーえ\n終了作業"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEnd" {
		t.Errorf("line 0: expected timeIsEnd, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsEndTitle" {
		t.Errorf("line 1: expected timeIsEndTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_TimeIsEndIfExistLine(t *testing.T) {
	// "ーいえ" triggers timeis end if exist by title (項番19)
	text := "ーいえ\n終了作業"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndIfExist" {
		t.Errorf("line 0: expected timeIsEndIfExist, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_TimeIsEndByTagLine(t *testing.T) {
	// "ーたえ" triggers timeis end by tag (項番20)
	text := "ーたえ\nテストタグ"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndByTag" {
		t.Errorf("line 0: expected timeIsEndByTag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsEndByTagTag" {
		t.Errorf("line 1: expected timeIsEndByTagTag, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_TimeIsEndByTagIfExistLine(t *testing.T) {
	// "ーいたえ" triggers timeis end by tag if exist (項番21)
	text := "ーいたえ\nテストタグ"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndByTagIfExist" {
		t.Errorf("line 0: expected timeIsEndByTagIfExist, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_URLogLine(t *testing.T) {
	// "ーう" triggers urlog, next line is URL (項番22)
	text := "ーう\nhttps://example.com"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "urlog" {
		t.Errorf("line 0: expected urlog, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "urlogURL" {
		t.Errorf("line 1: expected urlogURL, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_URLogWithTagAndTitle(t *testing.T) {
	// Tag + urlog with title (項番22 variant)
	text := "。linkTag\nーう\nhttps://example.com\nリンクタイトル"
	lines := helperGenerateLines(t, text)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "urlog" {
		t.Errorf("line 1: expected urlog, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "urlogURL" {
		t.Errorf("line 2: expected urlogURL, got %s", lines[2].GetLabelName())
	}
	if lines[3].GetLabelName() != "urlogTitle" {
		t.Errorf("line 3: expected urlogTitle, got %s", lines[3].GetLabelName())
	}
}

func TestStatement_KCLine(t *testing.T) {
	// "ーか" triggers KC, next lines are title then num value
	text := "ーか\nカウンター\n42"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kc" {
		t.Errorf("line 0: expected kc, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "kcTitle" {
		t.Errorf("line 1: expected kcTitle, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "kcNumValue" {
		t.Errorf("line 2: expected kcNumValue, got %s", lines[2].GetLabelName())
	}
}

func TestStatement_KmemoWithTextBlock(t *testing.T) {
	// Kmemo content + text block attachment (項番12 variant)
	text := "メモ内容\nーー\nテキスト本文\nーー"
	lines := helperGenerateLines(t, text)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kmemo" {
		t.Errorf("line 0: expected kmemo, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "startText" {
		t.Errorf("line 1: expected startText, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "text" {
		t.Errorf("line 2: expected text, got %s", lines[2].GetLabelName())
	}
	if lines[3].GetLabelName() != "endText" {
		t.Errorf("line 3: expected endText, got %s", lines[3].GetLabelName())
	}
}

// ─── Request map tests for data types ───────────────────────────────────────

func TestStatement_LantanaAppliedToRequestMap(t *testing.T) {
	text := "ーら\n5"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

func TestStatement_MiAppliedToRequestMap(t *testing.T) {
	text := "ーみ\nテストタスク"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

func TestStatement_NlogAppliedToRequestMap(t *testing.T) {
	text := "ーん\n500\nテスト店"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

func TestStatement_TimeIsStartAppliedToRequestMap(t *testing.T) {
	text := "ーた\n開始作業"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

func TestStatement_URLogAppliedToRequestMap(t *testing.T) {
	text := "ーう\nhttps://example.com"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

// 数値は JSON の数値として正しいものだけ。strconv.ParseFloat が読める NaN や 064.2 を通すと、
// 記録を返すときの JSON への変換が失敗する。
func TestStatement_KCNumValueMustBeJSONNumber(t *testing.T) {
	for _, value := range []string{"NaN", "Inf", "-Infinity", "0x10", "064.2", "+5", ".5", "5.", "1e999", "多い", "1,28", "480円"} {
		t.Run("reject "+value, func(t *testing.T) {
			inputErrors := helperSubmitExpectingInputErrors(t, "ーか\n体重\n"+value)
			if inputErrors[0].MessageID != "KFTL_KC_INVALID_NUM_VALUE_MESSAGE_TITLE" {
				t.Errorf("message id = %q", inputErrors[0].MessageID)
			}
			if inputErrors[0].LineNumber != 3 {
				t.Errorf("line = %d, want 3", inputErrors[0].LineNumber)
			}
		})
	}
	for _, value := range []string{"64.2", "0", "-3", "0.5", "1e3"} {
		if got, err := parseKFTLKCNumValue(value); err != nil || got.String() != value {
			t.Errorf("parseKFTLKCNumValue(%q) = %q, %v", value, got, err)
		}
	}
	// 全角・桁区切り・前後の空白は、数値として読める形にそろえてから読む
	for value, want := range map[string]string{"６４．２": "64.2", "－３": "-3", "1,280": "1280", "１，２８０": "1280", " 1 ": "1"} {
		if got, err := parseKFTLKCNumValue(value); err != nil || got.String() != want {
			t.Errorf("parseKFTLKCNumValue(%q) = %q, %v, want %q", value, got, err, want)
		}
	}
}

func TestStatement_KCAppliedToRequestMap(t *testing.T) {
	text := "ーか\nカウンター\n42"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
}

func TestStatement_LantanaWithTagAppliedToRequestMap(t *testing.T) {
	// Tag should be inherited by the lantana request
	text := "。moodTag\nーら\n8"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	tags := all[0].GetTags()
	found := false
	for _, tag := range tags {
		if tag == "moodTag" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected tag 'moodTag' in lantana request, got tags %v", tags)
	}
}

// ─── Phase 2: ASCII prefix tests (P23) ─────────────────────────────────────

func TestStatement_AsciiSaveCharacter(t *testing.T) {
	// ASCII "!" on a non-first line should stop processing
	text := "memo content\n!\nthis should be ignored"
	lines := helperGenerateLines(t, text)
	if len(lines) != 1 {
		t.Fatalf("expected 1 line (stop at ASCII save character), got %d", len(lines))
	}
	if lines[0].GetStatementLineText() != "memo content" {
		t.Errorf("expected 'memo content', got %q", lines[0].GetStatementLineText())
	}
}

func TestStatement_AsciiTag(t *testing.T) {
	text := "#tag1\nhello"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "kmemo" {
		t.Errorf("line 1: expected kmemo, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiSplit(t *testing.T) {
	text := "first memo\n,\nsecond memo"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[1].GetLabelName() != "split" {
		t.Errorf("line 1: expected split, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiSplitNextSecond(t *testing.T) {
	text := "first\n,,\nsecond"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[1].GetLabelName() != "split+1s" {
		t.Errorf("line 1: expected split+1s, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetContext().AddSecond != 1 {
		t.Errorf("expected AddSecond=1 after split+1s, got %d", lines[2].GetContext().AddSecond)
	}
}

func TestStatement_AsciiStartText(t *testing.T) {
	text := "memo\n--\nblock content\n--"
	lines := helperGenerateLines(t, text)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kmemo" {
		t.Errorf("line 0: expected kmemo, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "startText" {
		t.Errorf("line 1: expected startText, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "text" {
		t.Errorf("line 2: expected text, got %s", lines[2].GetLabelName())
	}
	if lines[3].GetLabelName() != "endText" {
		t.Errorf("line 3: expected endText, got %s", lines[3].GetLabelName())
	}
}

func TestStatement_AsciiRelatedTime(t *testing.T) {
	text := "?2025-06-01T10:00:00+09:00\nhello"
	lines := helperGenerateLines(t, text)
	if len(lines) < 2 {
		t.Fatalf("expected at least 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "relatedTime" {
		t.Errorf("line 0: expected relatedTime, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_AsciiMi(t *testing.T) {
	text := "/mi\nTask title"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "mi" {
		t.Errorf("line 0: expected mi, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "miTitle" {
		t.Errorf("line 1: expected miTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiLantana(t *testing.T) {
	text := "/mood\n7"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "lantana" {
		t.Errorf("line 0: expected lantana, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "lantanaMood" {
		t.Errorf("line 1: expected lantanaMood, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiNlog(t *testing.T) {
	text := "/expense\n500\nShop"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "nlog" {
		t.Errorf("line 0: expected nlog, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_AsciiKC(t *testing.T) {
	text := "/num\nTitle\n42"
	lines := helperGenerateLines(t, text)
	if len(lines) != 3 {
		t.Fatalf("expected 3 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "kc" {
		t.Errorf("line 0: expected kc, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "kcTitle" {
		t.Errorf("line 1: expected kcTitle, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "kcNumValue" {
		t.Errorf("line 2: expected kcNumValue, got %s", lines[2].GetLabelName())
	}
}

func TestStatement_AsciiURLog(t *testing.T) {
	text := "/url\nhttps://example.com"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "urlog" {
		t.Errorf("line 0: expected urlog, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "urlogURL" {
		t.Errorf("line 1: expected urlogURL, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiTimeIsStart(t *testing.T) {
	text := "/start\nWork"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsStart" {
		t.Errorf("line 0: expected timeIsStart, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsStartTitle" {
		t.Errorf("line 1: expected timeIsStartTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiTimeIsEnd(t *testing.T) {
	text := "/end\nWork"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEnd" {
		t.Errorf("line 0: expected timeIsEnd, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsEndTitle" {
		t.Errorf("line 1: expected timeIsEndTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiTimeIs(t *testing.T) {
	text := "/timeis\nMeeting"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIs" {
		t.Errorf("line 0: expected timeIs, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsTitle" {
		t.Errorf("line 1: expected timeIsTitle, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiTimeIsEndIfExist(t *testing.T) {
	text := "/end?\nWork"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndIfExist" {
		t.Errorf("line 0: expected timeIsEndIfExist, got %s", lines[0].GetLabelName())
	}
}

func TestStatement_AsciiTimeIsEndByTag(t *testing.T) {
	text := "/endt\n#work"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndByTag" {
		t.Errorf("line 0: expected timeIsEndByTag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "timeIsEndByTagTag" {
		t.Errorf("line 1: expected timeIsEndByTagTag, got %s", lines[1].GetLabelName())
	}
}

func TestStatement_AsciiTimeIsEndByTagIfExist(t *testing.T) {
	text := "/endt?\n#work"
	lines := helperGenerateLines(t, text)
	if len(lines) != 2 {
		t.Fatalf("expected 2 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "timeIsEndByTagIfExist" {
		t.Errorf("line 0: expected timeIsEndByTagIfExist, got %s", lines[0].GetLabelName())
	}
}

// helperApplyToRequestMapAllowError is like helperApplyToRequestMap but returns
// the first error from ApplyThisLineToRequestMap instead of calling t.Fatal.
func helperApplyToRequestMapAllowError(t *testing.T, text string) (*KFTLRequestMap, error) {
	t.Helper()
	lines := helperGenerateLines(t, text)
	requestMap := NewKFTLRequestMap()
	for _, line := range lines {
		if err := line.ApplyThisLineToRequestMap(context.Background(), requestMap); err != nil {
			return requestMap, err
		}
	}
	return requestMap, nil
}

// ─── H4: Mi ASCII splitter + time fields ─────────────────────────────────────────────

func TestApply_AsciiMiLimitTime(t *testing.T) {
	// /mi + title + board(empty) + start(empty) + end(empty) + 2025-01-01 → limitTime should be parsed
	text := "/mi\nTest Task\n\n\n\n2025-01-01"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.limitTime == nil {
		t.Fatal("expected limitTime to be set, got nil")
	}
}

func TestApply_AsciiMiEstimateStartTime(t *testing.T) {
	// /mi + title + board(empty) + 2025-06-01 10:00
	text := "/mi\nTest Task\n\n2025-06-01 10:00"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.estimateStartTime == nil {
		t.Fatal("expected estimateStartTime to be set, got nil")
	}
}

func TestApply_AsciiMiEstimateEndTime(t *testing.T) {
	// /mi + title + board(empty) + estimateStartTime(empty) + 2025-06-01 18:00
	text := "/mi\nTest Task\n\n\n2025-06-01 18:00"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.estimateEndTime == nil {
		t.Fatal("expected estimateEndTime to be set, got nil")
	}
}

// ─── M10: Nlog title/amount mismatch ────────────────────────────────────────

func TestApply_NlogTitleAmountMismatch(t *testing.T) {
	// 2 titles + 1 amount。支払いは1組ずつ別リクエストになるので行の解釈は2件通り、
	// 金額の無い支払いは DoRequest でエラーになる(エラーを出さずに切り詰めると取りこぼしになる)
	text := "ーん\nTestShop\nTitle1\n100\nTitle2"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(all))
	}
	incomplete, ok := all[1].(*kftlNlogRequest)
	if !ok {
		t.Fatalf("expected *kftlNlogRequest, got %T", all[1])
	}
	if incomplete.title != "Title2" {
		t.Fatalf("expected Title2, got %q", incomplete.title)
	}
	if err := incomplete.DoRequest(context.Background()); err == nil {
		t.Fatal("expected an error for a title with no amount, got nil")
	}
}

// ─── M11: Lantana mood range validation ─────────────────────────────────────

func TestApply_LantanaMood0(t *testing.T) {
	text := "ーら\n0"
	_, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("mood 0 should be valid, got error: %v", err)
	}
}

func TestApply_LantanaMood10(t *testing.T) {
	text := "ーら\n10"
	_, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("mood 10 should be valid, got error: %v", err)
	}
}

func TestApply_LantanaMood5(t *testing.T) {
	text := "ーら\n5"
	_, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("mood 5 should be valid, got error: %v", err)
	}
}

func TestApply_LantanaMood11(t *testing.T) {
	text := "ーら\n11"
	_, err := helperApplyToRequestMapAllowError(t, text)
	if err == nil {
		t.Fatal("mood 11 should be rejected, got no error")
	}
}

func TestApply_LantanaMoodNeg1(t *testing.T) {
	text := "ーら\n-1"
	_, err := helperApplyToRequestMapAllowError(t, text)
	if err == nil {
		t.Fatal("mood -1 should be rejected, got no error")
	}
}

func TestStatement_AsciiMixed(t *testing.T) {
	// Japanese tag + ASCII split + ASCII save character
	text := "。myTag\nhello\n,\nworld\n!\nignored"
	lines := helperGenerateLines(t, text)
	// tag + kmemo("hello") + split + kmemo("world") = 4 lines, "!" stops processing
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines (mixed Japanese+ASCII), got %d", len(lines))
	}
	if lines[0].GetLabelName() != "tag" {
		t.Errorf("line 0: expected tag, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "kmemo" {
		t.Errorf("line 1: expected kmemo, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "split" {
		t.Errorf("line 2: expected split, got %s", lines[2].GetLabelName())
	}
	if lines[3].GetLabelName() != "kmemo" {
		t.Errorf("line 3: expected kmemo, got %s", lines[3].GetLabelName())
	}
}

// ─── M12: Nlog followed by separator then another record ─────────────────────

func TestApply_NlogThenSeparatorThenKmemo(t *testing.T) {
	// nlog + separator + kmemo — previously caused ERR000351 because
	// generateNlogConstructor did not check nextLineText for separators.
	text := "ーん\n店\nお菓子\n-100\n、\nメモです"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("nlog + separator + kmemo should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests (nlog + kmemo), got %d", len(all))
	}
}

func TestApply_NlogThenSeparatorThenMi(t *testing.T) {
	text := "ーん\n店\nお菓子\n-100\n、\nーみ\nタスク"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("nlog + separator + mi should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests (nlog + mi), got %d", len(all))
	}
}

func TestStatement_NlogThenSeparatorThenKmemo(t *testing.T) {
	// Verify statement line types: nlog lines + split + kmemo
	text := "ーん\n店\nお菓子\n-100\n、\nメモです"
	lines := helperGenerateLines(t, text)
	// nlogStart + shop + title + amount + split + kmemo = 6 lines
	if len(lines) != 6 {
		t.Fatalf("expected 6 lines, got %d", len(lines))
	}
	if lines[4].GetLabelName() != "split" {
		t.Errorf("line 4: expected split, got %s", lines[4].GetLabelName())
	}
	if lines[5].GetLabelName() != "kmemo" {
		t.Errorf("line 5: expected kmemo, got %s", lines[5].GetLabelName())
	}
}

// ─── M13: URLog followed by separator — separator should break, not become title ─

func TestApply_URLogThenSeparatorThenKmemo(t *testing.T) {
	// 「、」がタイトルに紛れ込まず、セパレータとして認識されること
	text := "ーう\nhttps://example.com\n、\nメモです"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("urlog + separator + kmemo should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests (urlog + kmemo), got %d", len(all))
	}
}

func TestApply_URLogThenSplitNextSecondThenKmemo(t *testing.T) {
	// 「、、」もセパレータとして認識されること
	text := "ーう\nhttps://example.com\n、、\nメモです"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("urlog + split-next-second + kmemo should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests (urlog + kmemo), got %d", len(all))
	}
}

func TestStatement_URLogThenSeparator(t *testing.T) {
	// 行タイプ検証: urlog + url + split + kmemo (titleはスキップされる)
	text := "ーう\nhttps://example.com\n、\nメモです"
	lines := helperGenerateLines(t, text)
	if len(lines) != 4 {
		t.Fatalf("expected 4 lines, got %d", len(lines))
	}
	if lines[0].GetLabelName() != "urlog" {
		t.Errorf("line 0: expected urlog, got %s", lines[0].GetLabelName())
	}
	if lines[1].GetLabelName() != "urlogURL" {
		t.Errorf("line 1: expected urlogURL, got %s", lines[1].GetLabelName())
	}
	if lines[2].GetLabelName() != "split" {
		t.Errorf("line 2: expected split, got %s", lines[2].GetLabelName())
	}
	if lines[3].GetLabelName() != "kmemo" {
		t.Errorf("line 3: expected kmemo, got %s", lines[3].GetLabelName())
	}
}

func TestApply_URLogWithNormalTitle(t *testing.T) {
	// セパレータでない普通のタイトルは従来通りタイトルとして扱われること
	text := "ーう\nhttps://example.com\nExample Title"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("urlog with normal title should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request (urlog), got %d", len(all))
	}
}

func TestApply_AsciiExpenseThenSeparatorThenKmemo(t *testing.T) {
	// Same bug with ASCII prefix /expense
	text := "/expense\nshop\ntitle\n500\n,\nmemo"
	requestMap, err := helperApplyToRequestMapAllowError(t, text)
	if err != nil {
		t.Fatalf("/expense + separator + kmemo should not error, got: %v", err)
	}
	all := requestMap.All()
	if len(all) != 2 {
		t.Fatalf("expected 2 requests, got %d", len(all))
	}
}

// ─── ASCIIプレフィックスの内容パース(プレフィックス除去・区切り文字) ────────

func TestApply_AsciiTagContent(t *testing.T) {
	// "#" が除去され、"," で分割されること
	text := "#foo,bar\nmemo"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	tags := all[0].GetTags()
	if len(tags) != 2 || tags[0] != "foo" || tags[1] != "bar" {
		t.Errorf("expected tags [foo bar], got %v", tags)
	}
}

func TestApply_AsciiTagContentMixedSeparator(t *testing.T) {
	// ASCIIプレフィックス + 全角区切りの交差ケース
	text := "#foo、bar\nmemo"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	tags := all[0].GetTags()
	if len(tags) != 2 || tags[0] != "foo" || tags[1] != "bar" {
		t.Errorf("expected tags [foo bar], got %v", tags)
	}
}

func TestApply_JapaneseTagContentRegression(t *testing.T) {
	// 従来の "。" + "、" の挙動が変わらないこと
	text := "。foo、bar\nmemo"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	tags := all[0].GetTags()
	if len(tags) != 2 || tags[0] != "foo" || tags[1] != "bar" {
		t.Errorf("expected tags [foo bar], got %v", tags)
	}
}

func TestApply_AsciiRelatedTimeValue(t *testing.T) {
	// "?" が除去され日時としてパースされること
	text := "?2025-06-01 10:00:00\nhello"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	rt := all[0].GetRelatedTime()
	if rt.Year() != 2025 || rt.Month() != time.June || rt.Day() != 1 || rt.Hour() != 10 || rt.Minute() != 0 {
		t.Errorf("expected related time 2025-06-01 10:00, got %v", rt)
	}
}

func TestApply_AsciiEndByTagTagNames(t *testing.T) {
	// /endt のタグ名行が "," で分割されて**検索タグ**に積まれること。
	// 本体の Tags には混ぜない —— 混ぜると doBaseRequest が Kyou の無い ID へ Tag 行を書き、
	// Analyze の Tags（未知タグ確認）にも載る（2026-09-16 まで AddTag の override が両方に積んでいた）。
	text := "/endt\nwork,home"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	req, ok := all[0].(*kftlTimeIsEndByTagRequest)
	if !ok {
		t.Fatalf("expected *kftlTimeIsEndByTagRequest, got %T", all[0])
	}
	if got := strings.Join(req.searchTags, ","); got != "work,home" {
		t.Errorf("searchTags = %q, want work,home", got)
	}
	if tags := req.GetTags(); len(tags) != 0 {
		t.Errorf("検索タグが本体の Tags に混ざっている: %v（付け先の無い Tag 行が書かれる）", tags)
	}
}

func TestApply_AsciiTimeIsTimes(t *testing.T) {
	// /timeis の開始・終了時刻行の "?" プレフィックスが除去されてパースされること
	text := "/timeis\nWork\n?2025-06-01 10:00:00\n?2025-06-01 11:00:00"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	timeIsReq, ok := all[0].(*kftlTimeIsRequest)
	if !ok {
		t.Fatalf("expected *kftlTimeIsRequest, got %T", all[0])
	}
	if timeIsReq.startTime.Hour() != 10 {
		t.Errorf("expected start time hour 10, got %v", timeIsReq.startTime)
	}
	if timeIsReq.endTime == nil || timeIsReq.endTime.Hour() != 11 {
		t.Errorf("expected end time hour 11, got %v", timeIsReq.endTime)
	}
}

func TestApply_JapaneseTimeIsTimes(t *testing.T) {
	// "？" プレフィックス付きの時刻行もパースされること
	text := "ーち\nWork\n？2025-06-01 10:00:00\n？2025-06-01 11:00:00"
	requestMap := helperApplyToRequestMap(t, text)
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	timeIsReq, ok := all[0].(*kftlTimeIsRequest)
	if !ok {
		t.Fatalf("expected *kftlTimeIsRequest, got %T", all[0])
	}
	if timeIsReq.startTime.Hour() != 10 {
		t.Errorf("expected start time hour 10, got %v", timeIsReq.startTime)
	}
	if timeIsReq.endTime == nil || timeIsReq.endTime.Hour() != 11 {
		t.Errorf("expected end time hour 11, got %v", timeIsReq.endTime)
	}
}

// ─── /mi ブロックの中のタグ・テキスト ─────────────────────────────────────────

// TestStatement_MiTagDoesNotConsumeFieldPosition は
// `ーみ` ブロックの中のタグ行が項目の位置を消費しないことを固定する。
//
// 以前は `/mi` の後の5行が無条件に位置で消費されており、
// `#tag` と書くと丸ごとボード名になってタグは付かなかった（指摘で実測）。
// エラーも警告も出ないので、読み返して初めて気付く。
func TestStatement_MiTagDoesNotConsumeFieldPosition(t *testing.T) {
	lines := helperGenerateLines(t, "ーみ\n。仕事\nレポートを書く\n。急ぎ\n開発ボード")
	want := []string{"mi", "tag", "miTitle", "tag", "miBoardName"}
	if len(lines) != len(want) {
		t.Fatalf("expected %d lines, got %d", len(want), len(lines))
	}
	for i, label := range want {
		if lines[i].GetLabelName() != label {
			t.Errorf("line %d: expected %s, got %s", i, label, lines[i].GetLabelName())
		}
	}
}

// TestApply_MiTagsGoToMi はブロックの中のタグが Mi 自身に付くことを固定する。
//
// Mi のリクエストは ThisStatementLineTargetID をキーに request_map へ入っているので、
// MiReKyou と違って専用のタグ行は要らず、汎用のタグ行がそのまま Mi へ付く。
func TestApply_MiTagsGoToMi(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "ーみ\n。仕事\nレポートを書く\n。急ぎ\n開発ボード")
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.title != "レポートを書く" {
		t.Errorf("title: expected レポートを書く, got %q", miReq.title)
	}
	if miReq.boardName != "開発ボード" {
		t.Errorf("boardName: expected 開発ボード, got %q", miReq.boardName)
	}
	tags := miReq.GetTags()
	if len(tags) != 2 || tags[0] != "仕事" || tags[1] != "急ぎ" {
		t.Errorf("tags: expected [仕事 急ぎ], got %v", tags)
	}
}

// TestApply_AsciiMiTagsGoToMi は ASCII 記法(`/mi` と `#`)でも同じことを固定する。
func TestApply_AsciiMiTagsGoToMi(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "/mi\n#work\nWrite report\n#urgent\ndev board")
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.title != "Write report" {
		t.Errorf("title: expected Write report, got %q", miReq.title)
	}
	if miReq.boardName != "dev board" {
		t.Errorf("boardName: expected dev board, got %q", miReq.boardName)
	}
	if tags := miReq.GetTags(); len(tags) != 2 {
		t.Errorf("tags: expected 2, got %v", tags)
	}
}

// TestStatement_MiTextBlockDoesNotConsumeFieldPosition はテキストブロックも同様に
// 項目の位置を消費しないことを固定する。
func TestStatement_MiTextBlockDoesNotConsumeFieldPosition(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "ーみ\nタスク\nーー\n詳細のメモ\nーー\n開発ボード")
	all := requestMap.All()
	if len(all) != 1 {
		t.Fatalf("expected 1 request, got %d", len(all))
	}
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.title != "タスク" {
		t.Errorf("title: expected タスク, got %q", miReq.title)
	}
	if miReq.boardName != "開発ボード" {
		t.Errorf("boardName: expected 開発ボード, got %q", miReq.boardName)
	}
}

// TestApply_MiEmptyLineStillConsumesPosition は空行の扱いが変わっていないことを固定する。
// 空行で項目を送る書き方は既存のテスト(TestApply_AsciiMiLimitTime ほか)が前提にしている。
func TestApply_MiEmptyLineStillConsumesPosition(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "/mi\nTest Task\n\n\n\n2025-01-01")
	all := requestMap.All()
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.boardName != "" {
		t.Errorf("空行はボード名の位置を消費して空のままのはず: got %q", miReq.boardName)
	}
	if miReq.limitTime == nil {
		t.Error("空行3つの後の 2025-01-01 が期限として読まれていない")
	}
}

// TestApply_MiRelatedTimePrefixStillPositional は `？` を先読みで処理しないという決定を確かめる。
//
// `？` は予定日時の欄では入力エラーだが、それは「その位置に来たら弾く」であって
// 「関連時刻行へ回す」ではない。ブロックの先読みで回してしまうと、ボード名のような
// 日時でない欄が `？` で始まる文字列を受け取れなくなる
// （reps.Mi に RelatedTime 列は無いので、そもそも関連時刻の付け先が無い）。
func TestApply_MiRelatedTimePrefixStillPositional(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "/mi\nTest\n?2025-01-01")
	all := requestMap.All()
	miReq, ok := all[0].(*kftlMiRequest)
	if !ok {
		t.Fatalf("expected *kftlMiRequest, got %T", all[0])
	}
	if miReq.boardName != "?2025-01-01" {
		t.Errorf("? はボード名の位置を消費するはず: got %q", miReq.boardName)
	}
}

// ---------------------------------------------------------------------------
// 2巡目の指摘: メモ帳の失敗がどれも ERR000351 の1文にまとめられ、
// 何行目の何が悪いのか応答から一切分からなかった。
// ---------------------------------------------------------------------------

func TestGenerateAndExecuteRequests_InputErrorCarriesLineNumber(t *testing.T) {
	stmt := &KFTLStatement{StatementText: "/mood\n99"}
	created, err := stmt.GenerateAndExecuteRequests(
		context.Background(),
		&reps.GkillRepositories{},
		&user_config.ApplicationConfig{},
		"test-user", "test-device", "test-app", "ja",
	)
	if err == nil {
		t.Fatal("範囲外の気分値がエラーにならなかった")
	}
	// 行をリクエストへ適用するフェーズはまだ1バイトも書いていない
	if len(created) != 0 {
		t.Errorf("書き込み前に失敗したのに created = %v", created)
	}

	inputErrors := CollectKFTLInputErrors(err)
	if len(inputErrors) != 1 {
		t.Fatalf("入力エラーの件数 = %d, want 1 (err = %v)", len(inputErrors), err)
	}
	if inputErrors[0].LineNumber != 2 {
		t.Errorf("行番号 = %d, want 2", inputErrors[0].LineNumber)
	}
	if inputErrors[0].LineText != "99" {
		t.Errorf("行テキスト = %q, want %q", inputErrors[0].LineText, "99")
	}
	if inputErrors[0].MessageID != "KFTL_LANTANA_OUT_OF_RANGE_MOOD_VALUE_MESSAGE_TITLE" {
		t.Errorf("メッセージID = %q, want KFTL_LANTANA_OUT_OF_RANGE_MOOD_VALUE_MESSAGE_TITLE", inputErrors[0].MessageID)
	}
}

func TestGenerateAndExecuteRequests_CollectsEveryBadLine(t *testing.T) {
	// 書き込み前のフェーズなので全行を評価してよい。利用者は1回の送信で全部直せる
	// （TS 側は元から複数集める設計で、Go だけが最初の1件で止まっていた）
	stmt := &KFTLStatement{StatementText: "/mood\n99\n、\n/mood\nabc"}
	_, err := stmt.GenerateAndExecuteRequests(
		context.Background(),
		&reps.GkillRepositories{},
		&user_config.ApplicationConfig{},
		"test-user", "test-device", "test-app", "ja",
	)
	if err == nil {
		t.Fatal("2行とも不正なのにエラーにならなかった")
	}

	inputErrors := CollectKFTLInputErrors(err)
	if len(inputErrors) != 2 {
		t.Fatalf("入力エラーの件数 = %d, want 2 (err = %v)", len(inputErrors), err)
	}
	if inputErrors[0].LineNumber != 2 || inputErrors[1].LineNumber != 5 {
		t.Errorf("行番号 = %d, %d, want 2, 5", inputErrors[0].LineNumber, inputErrors[1].LineNumber)
	}
}

func TestGenerateAndExecuteRequests_LineIndexMatchesSourceLine(t *testing.T) {
	// エラーへ行番号を添えられるのは、行の文脈が元テキストでの位置を持っているから
	lines := helperGenerateLines(t, "1行目\n、\n3行目")
	for i, line := range lines {
		lineCtx := line.GetContext()
		if lineCtx == nil {
			t.Fatalf("lines[%d] に文脈が無い", i)
		}
		if lineCtx.LineIndex != i {
			t.Errorf("lines[%d].LineIndex = %d, want %d", i, lineCtx.LineIndex, i)
		}
	}
}

func TestCollectKFTLInputErrors_FlattensJoinedErrors(t *testing.T) {
	// errors.Join でまとめたものへ errors.As を直接使うと最初の1件しか見つけられない
	joined := errors.Join(
		&KFTLInputError{LineNumber: 1, Cause: errors.New("first")},
		fmt.Errorf("wrapped: %w", &KFTLInputError{LineNumber: 3, Cause: errors.New("third")}),
	)
	collected := CollectKFTLInputErrors(joined)
	if len(collected) != 2 {
		t.Fatalf("件数 = %d, want 2", len(collected))
	}
	if collected[0].LineNumber != 1 || collected[1].LineNumber != 3 {
		t.Errorf("行番号 = %d, %d, want 1, 3", collected[0].LineNumber, collected[1].LineNumber)
	}
}

func TestCollectKFTLInputErrors_ReturnsNilForServerFailure(t *testing.T) {
	// 入力エラーが1件も無ければサーバ障害として 500 で返してよい、の判定に使う
	if collected := CollectKFTLInputErrors(errors.New("db is down")); collected != nil {
		t.Errorf("サーバ障害なのに入力エラーとして扱った: %v", collected)
	}
}

func TestCollectKFTLInputErrors_SeesThroughASingleWrap(t *testing.T) {
	// **本番で実際に取りこぼした形。** ハンドラは文脈を足すために
	// fmt.Errorf("...: %w", err) でまとめたエラーをもう一度包む。
	// 1件を返す Unwrap もたどらないと errors.As が最初の1件しか見つけず、
	// 「全行ぶん集める」が、気づかないうちに1件に戻る（単体テストは包む前の値を渡していたので通っていた）。
	joined := errors.Join(
		&KFTLInputError{LineNumber: 2, Cause: errors.New("out of range")},
		&KFTLInputError{LineNumber: 5, Cause: errors.New("not a number")},
	)
	wrapped := fmt.Errorf("error at submit kftl text user id = %s device = %s: %w", "u", "d", joined)

	collected := CollectKFTLInputErrors(wrapped)
	if len(collected) != 2 {
		t.Fatalf("包んだあとの件数 = %d, want 2", len(collected))
	}
	if collected[0].LineNumber != 2 || collected[1].LineNumber != 5 {
		t.Errorf("行番号 = %d, %d, want 2, 5", collected[0].LineNumber, collected[1].LineNumber)
	}
}

func TestCollectKFTLInputErrors_DoesNotDoubleCountNestedInputErrors(t *testing.T) {
	// 入力エラーが入力エラーを包んでいるとき、二重に数えない
	inner := &KFTLInputError{LineNumber: 3, Cause: errors.New("inner")}
	outer := &KFTLInputError{LineNumber: 3, Cause: inner}
	if collected := CollectKFTLInputErrors(outer); len(collected) != 1 {
		t.Errorf("件数 = %d, want 1", len(collected))
	}
}

func TestGenerateAndExecuteRequests_ReportsEveryBadLineThroughTheHandlerPath(t *testing.T) {
	// 実行 → 包む → 集める、という本番と同じ順でたどれること
	stmt := &KFTLStatement{StatementText: "/mood\n99\n、\n/mood\nabc"}
	_, err := stmt.GenerateAndExecuteRequests(
		context.Background(),
		&reps.GkillRepositories{},
		&user_config.ApplicationConfig{},
		"test-user", "test-device", "test-app", "ja",
	)
	if err == nil {
		t.Fatal("2行とも不正なのにエラーにならなかった")
	}
	wrapped := fmt.Errorf("error at submit kftl text user id = %s device = %s: %w", "u", "d", err)
	if collected := CollectKFTLInputErrors(wrapped); len(collected) != 2 {
		t.Fatalf("ハンドラと同じ包み方で件数 = %d, want 2", len(collected))
	}
}

// ─── 引数の書き方の間違いを、書き込む前に行別エラーにする ─────────────────────
//
// 実利用レビューで、書式を間違えても何も言われないまま
// 「誤ったデータが書かれる」「警告も出さずに0件になる」の2通りに分かれることが分かった。
// どちらも利用者からは原因が見えない。ADR-0502 の行別エラーとして扱う。

// helperSubmitExpectingInputErrors は入力エラーを期待して1回実行する。
// 行をリクエストへ適用するフェーズで失敗するので、リポジトリは空で足りる。
func helperSubmitExpectingInputErrors(t *testing.T, text string) []*KFTLInputError {
	t.Helper()
	stmt := &KFTLStatement{StatementText: text}
	created, err := stmt.GenerateAndExecuteRequests(
		context.Background(),
		&reps.GkillRepositories{},
		&user_config.ApplicationConfig{},
		"test-user", "test-device", "test-app", "ja",
	)
	if err == nil {
		t.Fatalf("エラーにならなかった: %q", text)
	}
	// 適用フェーズで失敗する＝まだ1バイトも書いていない
	if len(created) != 0 {
		t.Errorf("書き込み前に失敗したのに created = %v", created)
	}
	inputErrors := CollectKFTLInputErrors(err)
	if len(inputErrors) == 0 {
		t.Fatalf("入力エラーとして返らなかった（サーバ障害扱いになる）: %v", err)
	}
	return inputErrors
}

// 値の行が無いまま終わったら、ゼロ値を書かずにエラーにする。
//
// **これを外すと `/mood` 単独で気分値0(最低)の記録が、エラーも出ずに1件書かれる。**
// `/num` 単独はタイトルも数値も空の数値記録を書く。他は警告も出さずに0件だった。
func TestStatement_PrefixWithoutValueLineIsInputError(t *testing.T) {
	for _, text := range []string{"/mood", "/num", "/expense", "/url", "/mi", "/start", "/timeis"} {
		t.Run(text, func(t *testing.T) {
			inputErrors := helperSubmitExpectingInputErrors(t, text)
			if inputErrors[0].MessageID != "KFTL_REQUIRE_VALUE_LINE_MESSAGE_TITLE" {
				t.Errorf("メッセージID = %q, want KFTL_REQUIRE_VALUE_LINE_MESSAGE_TITLE", inputErrors[0].MessageID)
			}
			if inputErrors[0].LineNumber != 1 {
				t.Errorf("行番号 = %d, want 1", inputErrors[0].LineNumber)
			}
		})
	}
}

// 日本語プレフィックスも同じ扱いにする（ASCIIだけ直すと打った言語で挙動が割れる）。
func TestStatement_JapanesePrefixWithoutValueLineIsInputError(t *testing.T) {
	inputErrors := helperSubmitExpectingInputErrors(t, "ーら")
	if inputErrors[0].MessageID != "KFTL_REQUIRE_VALUE_LINE_MESSAGE_TITLE" {
		t.Errorf("メッセージID = %q, want KFTL_REQUIRE_VALUE_LINE_MESSAGE_TITLE", inputErrors[0].MessageID)
	}
}

// 内容が空の記録は、送信全体を書く前に止める（ADR-0508）。
//
// 旧 Web（TS）は「内容がないメモの保存がスキップされました」で tx を捨てていたので、
// `メモ`,`、`,空行 のように前に正しい記録があっても1件も書かれなかった。Go でも同じ ——
// validateRequestContents は prepareRequests の中（1バイトも書く前）なので created は空。
// 2026-09-15 までは DoRequest が空の kmemo だけを、エラーも出さずに飛ばし、先頭のメモは書かれていた。
func TestStatement_BlankRecordAbortsWholeSubmissionBeforeWriting(t *testing.T) {
	cases := []struct {
		text      string
		line      int
		messageID string
	}{
		{"メモ\n、\n\n！\n", 3, "KFTL_KMEMO_BLANK_SKIP_SAVE_MESSAGE_TITLE"},
		{"メモ\n、\nーち\n！\n", 3, "KFTL_REQUIRE_VALUE_LINE_MESSAGE_TITLE"},
		{"メモ\n、\n。タグ\n！\n", 3, "KFTL_META_INFO_NO_TARGET_MESSAGE_TITLE"},
	}
	for _, c := range cases {
		t.Run(strings.ReplaceAll(c.text, "\n", "|"), func(t *testing.T) {
			// helperSubmitExpectingInputErrors が created == 0（書き込み前の失敗）も見る
			inputErrors := helperSubmitExpectingInputErrors(t, c.text)
			if len(inputErrors) != 1 || inputErrors[0].LineNumber != c.line || inputErrors[0].MessageID != c.messageID {
				t.Errorf("inputErrors = %+v, want line %d %s 1件", inputErrors, c.line, c.messageID)
			}
		})
	}
}

// プレフィックスと値を同じ行に書いたらエラーにする。
//
// プレフィックスの判定は完全一致なので `/mood 8` は「/mood ではない行」として
// 本文として扱われ、**気分記録のつもりが本文「/mood 8」のメモ1件**になっていた。
func TestStatement_PrefixWithArgumentOnSameLineIsInputError(t *testing.T) {
	for _, text := range []string{"/mood 8", "/num 42", "/mi 買い物", "ーら 8"} {
		t.Run(text, func(t *testing.T) {
			inputErrors := helperSubmitExpectingInputErrors(t, text)
			if inputErrors[0].MessageID != "KFTL_PREFIX_MUST_BE_ALONE_ON_LINE_MESSAGE_TITLE" {
				t.Errorf("メッセージID = %q, want KFTL_PREFIX_MUST_BE_ALONE_ON_LINE_MESSAGE_TITLE", inputErrors[0].MessageID)
			}
		})
	}
}

// 正しい2行の書き方は今までどおり通る（過検出していないことの確認）。
func TestStatement_PrefixOnOwnLineStillWorks(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "/mood\n8")
	found := false
	for _, req := range requestMap.All() {
		if lantana, ok := req.(*kftlLantanaRequest); ok {
			found = true
			if lantana.mood != 8 {
				t.Errorf("mood = %d, want 8", lantana.mood)
			}
		}
	}
	if !found {
		t.Error("正しい書き方の気分記録が作られていない")
	}
}

// 本文として正当な行まで誤ってエラーにしないこと。
//
// タグ(#)と関連時刻(?)は**前方一致**で受け付ける設計なので、
// 「# 見出し」や「? を含む英文」をここで弾くと既存の書き方が使えなくなる。
// 空白を挟まない別の語（/mine）も本文のまま通す。
func TestStatement_PrefixDetectionDoesNotCatchOrdinaryText(t *testing.T) {
	for _, lineText := range []string{
		"/mine is better",  // プレフィックスではない語
		"/moodiness",       // 空白が無い
		"# 見出し",            // タグは前方一致で受け付ける
		"? what happened",  // 関連時刻も前方一致
		"see /mood for it", // 行頭ではない
		"/mood",            // 単独は別の検査の担当（ここでは咎めない）
	} {
		if prefix, ok := prefixWrittenWithArgument(lineText); ok {
			t.Errorf("%q を %q として誤検出した", lineText, prefix)
		}
	}
}

// 長いプレフィックスを先に見ること。短い側から見ると `/end?` が
// 「/end に引数 ? を付けた行」と誤って解釈される。
func TestStatement_PrefixDetectionPrefersLongestPrefix(t *testing.T) {
	if _, ok := prefixWrittenWithArgument("/end?"); ok {
		t.Error("/end? を「/end + 引数」と誤検出した")
	}
	if prefix, ok := prefixWrittenWithArgument("/endt タグ名"); !ok || prefix != "/endt" {
		t.Errorf("prefixWrittenWithArgument(\"/endt タグ名\") = %q, %v; want \"/endt\", true", prefix, ok)
	}
}
