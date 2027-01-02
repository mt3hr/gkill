package kftl

import (
	"context"
	"testing"
	"time"
)

// helperApplyReturningError は行を適用し、最初に返った失敗をそのまま返す。
// helperApplyToRequestMap は失敗で t.Fatalf するので、失敗そのものを検査したいときはこちら。
func helperApplyReturningError(t *testing.T, text string) error {
	t.Helper()
	lines := helperGenerateLines(t, text)
	requestMap := NewKFTLRequestMap()
	for _, line := range lines {
		if err := line.ApplyThisLineToRequestMap(context.Background(), requestMap); err != nil {
			return err
		}
	}
	return nil
}

// TestParseScheduleFieldTime は Mi / MiReKyou の予定日時欄1行の読み方を固定する。
// クライアント側 src/client/__tests__/unit/kftl/kftl-schedule-field-time.test.ts と対。
func TestParseScheduleFieldTime(t *testing.T) {
	base := time.Date(2026, 8, 20, 21, 30, 0, 0, time.Local)

	t.Run("完全な日時はそのまま読む", func(t *testing.T) {
		got, ok, err := parseScheduleFieldTime("2026-03-15 10:20", base, scheduleFieldStart)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !ok {
			t.Fatal("設定されていること")
		}
		want := time.Date(2026, 3, 15, 10, 20, 0, 0, time.Local)
		if !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("年月日だけは、開始ならその日の 0:00、終了と期限なら 23:59", func(t *testing.T) {
		for _, in := range []string{"2026-03-15", "2026/03/15"} {
			start, ok, err := parseScheduleFieldTime(in, base, scheduleFieldStart)
			if err != nil || !ok {
				t.Fatalf("%q: err=%v ok=%v", in, err, ok)
			}
			if want := time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local); !start.Equal(want) {
				t.Errorf("%q 開始: got %v, want %v", in, start, want)
			}
			end, ok, err := parseScheduleFieldTime(in, base, scheduleFieldEndOrLimit)
			if err != nil || !ok {
				t.Fatalf("%q: err=%v ok=%v", in, err, ok)
			}
			if want := time.Date(2026, 3, 15, 23, 59, 0, 0, time.Local); !end.Equal(want) {
				t.Errorf("%q 終了・期限: got %v, want %v", in, end, want)
			}
		}
	})

	t.Run("時刻を書いたら、終了と期限でも書いたとおり（0:00 も 23:59 に変えない）", func(t *testing.T) {
		for in, want := range map[string]time.Time{
			"2026-03-15 00:00": time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local),
			"2026-03-15 10:20": time.Date(2026, 3, 15, 10, 20, 0, 0, time.Local),
			"18:00":            time.Date(2026, 8, 20, 18, 0, 0, 0, time.Local),
		} {
			got, ok, err := parseScheduleFieldTime(in, base, scheduleFieldEndOrLimit)
			if err != nil || !ok {
				t.Fatalf("%q: err=%v ok=%v", in, err, ok)
			}
			if !got.Equal(want) {
				t.Errorf("%q: got %v, want %v", in, got, want)
			}
		}
	})

	t.Run("時刻のみは base の年月日に載る", func(t *testing.T) {
		got, ok, err := parseScheduleFieldTime("18:00", base, scheduleFieldStart)
		if err != nil || !ok {
			t.Fatalf("err=%v ok=%v", err, ok)
		}
		want := time.Date(2026, 8, 20, 18, 0, 0, 0, time.Local)
		if !got.Equal(want) {
			t.Errorf("got %v, want %v", got, want)
		}
	})

	t.Run("空行と空白のみは未設定でエラーにしない", func(t *testing.T) {
		for _, in := range []string{"", "   ", "\t"} {
			_, ok, err := parseScheduleFieldTime(in, base, scheduleFieldStart)
			if err != nil {
				t.Errorf("%q: unexpected error: %v", in, err)
			}
			if ok {
				t.Errorf("%q: 未設定であること", in)
			}
		}
	})

	// 2026-09-15 まで「未設定」として無視していた（ADR-0505 で変えなかった動作）。`abc` の打ち間違いも、
	// 6行を埋めずに `、` で次の記録へ移ろうとした `、` も、日付だけ入らず後ろの本文まで欄として読まれていた。
	// 空でないのに読めない行は入力エラー（ADR-0508）。空行だけが「未設定」。
	t.Run("読めない行は入力エラーにする", func(t *testing.T) {
		for _, in := range []string{"not a time", "abc", "、", "，", "2/29 10:00"} {
			_, ok, err := parseScheduleFieldTime(in, base, scheduleFieldStart)
			if ok {
				t.Errorf("%q: 設定済みになってはいけない", in)
			}
			if err == nil {
				t.Errorf("%q: エラーになること", in)
				continue
			}
			inputErrors := CollectKFTLInputErrors(err)
			if len(inputErrors) != 1 || inputErrors[0].MessageID != "KFTL_TIMEIS_INVALID_PARSE_TIME_ERROR_MESSAGE_TITLE" {
				t.Errorf("%q: 入力エラー KFTL_TIMEIS_INVALID_PARSE_TIME_ERROR_MESSAGE_TITLE 1件であること, got %+v", in, inputErrors)
			}
		}
	})

	// 以前はプレフィックスとして取り除いたうえ、残りのパース失敗を未設定として無視していた。
	// 「？？」(繰り返しブロック)の書き損じが無音で消えるのはこの経路。
	t.Run("関連時刻のプレフィックスは入力エラーにする", func(t *testing.T) {
		for _, in := range []string{"？18:00", "?18:00", "？", "?", "？？"} {
			_, _, err := parseScheduleFieldTime(in, base, scheduleFieldStart)
			if err == nil {
				t.Errorf("%q: エラーになること", in)
				continue
			}
			inputErrors := CollectKFTLInputErrors(err)
			if len(inputErrors) != 1 {
				t.Errorf("%q: 入力エラー1件であること, got %d", in, len(inputErrors))
				continue
			}
			if inputErrors[0].MessageID != "KFTL_SCHEDULE_TIME_PREFIX_NOT_ALLOWED_MESSAGE_TITLE" {
				t.Errorf("%q: MessageID = %q", in, inputErrors[0].MessageID)
			}
		}
	})
}

// Mi の予定日時3欄すべてで「？」が行エラーになること。
// 欄ごとに実装が分かれているので、1欄だけ直した取りこぼしをここで捕まえる。
func TestStatement_MiScheduleFieldsRejectRelatedTimePrefix(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"見積開始", "ーみ\nタスク\n仕事\n？18:00"},
		{"見積終了", "ーみ\nタスク\n仕事\n\n？18:00"},
		{"期限", "ーみ\nタスク\n仕事\n\n\n？18:00"},
		{"ASCIIプレフィックス", "ーみ\nタスク\n仕事\n?18:00"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := helperApplyReturningError(t, c.text)
			if err == nil {
				t.Fatal("エラーになること")
			}
			inputErrors := CollectKFTLInputErrors(err)
			if len(inputErrors) == 0 {
				t.Fatalf("入力エラーであること: %v", err)
			}
			if inputErrors[0].MessageID != "KFTL_SCHEDULE_TIME_PREFIX_NOT_ALLOWED_MESSAGE_TITLE" {
				t.Errorf("MessageID = %q", inputErrors[0].MessageID)
			}
		})
	}
}

// MiReKyou の予定日時3欄は Go 側では1つの関数を共有しているが、
// 共有をやめたときに気づけるよう3欄とも検査する。
func TestStatement_MiReKyouScheduleFieldsRejectRelatedTimePrefix(t *testing.T) {
	cases := []struct {
		name string
		text string
	}{
		{"見積開始", "メモ\n～～\n仕事\n？18:00\n～～"},
		{"見積終了", "メモ\n～～\n仕事\n\n？18:00\n～～"},
		{"期限", "メモ\n～～\n仕事\n\n\n？18:00\n～～"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := helperApplyReturningError(t, c.text)
			if err == nil {
				t.Fatal("エラーになること")
			}
			inputErrors := CollectKFTLInputErrors(err)
			if len(inputErrors) == 0 {
				t.Fatalf("入力エラーであること: %v", err)
			}
			if inputErrors[0].MessageID != "KFTL_SCHEDULE_TIME_PREFIX_NOT_ALLOWED_MESSAGE_TITLE" {
				t.Errorf("MessageID = %q", inputErrors[0].MessageID)
			}
		})
	}
}

// プレフィックスなしの書き方は今までどおり通ること(禁止の影響を受けていないこと)。
func TestStatement_MiScheduleFieldsAcceptPlainDateTime(t *testing.T) {
	text := "ーみ\nタスク\n仕事\n2026-03-20 09:00\n2026-03-20 10:00\n2026-03-21 18:00"
	requestMap := helperApplyToRequestMap(t, text)
	var found *kftlMiRequest
	for _, req := range requestMap.All() {
		if mi, ok := req.(*kftlMiRequest); ok {
			found = mi
		}
	}
	if found == nil {
		t.Fatal("Miリクエストがあること")
	}
	if found.estimateStartTime == nil || found.estimateEndTime == nil || found.limitTime == nil {
		t.Fatalf("3欄とも設定されていること: start=%v end=%v limit=%v",
			found.estimateStartTime, found.estimateEndTime, found.limitTime)
	}
}

// タスクとリポストタスクの予定日時を日付だけで書くと、開始は 0:00、終了と期限は 23:59 になること。
// 画面のタスクの追加・編集（mi-schedule-date-time.test.ts）と同じ時刻にそろえている。
func TestStatement_MiScheduleDateOnlyFields(t *testing.T) {
	requestMap := helperApplyToRequestMap(t, "ーみ\nタスク\n仕事\n2026-03-20\n2026-03-21\n2026-03-22")
	var mi *kftlMiRequest
	for _, req := range requestMap.All() {
		if r, ok := req.(*kftlMiRequest); ok {
			mi = r
		}
	}
	if mi == nil || mi.estimateStartTime == nil || mi.estimateEndTime == nil || mi.limitTime == nil {
		t.Fatalf("3欄とも設定されたタスクがあること: %+v", mi)
	}
	// 時間帯は解析の基準時刻のもの（KFTLStatement.Location）なので、その時間帯での日時で比べる
	loc := mi.estimateStartTime.Location()
	start := time.Date(2026, 3, 20, 0, 0, 0, 0, loc)
	end := time.Date(2026, 3, 21, 23, 59, 0, 0, loc)
	limit := time.Date(2026, 3, 22, 23, 59, 0, 0, loc)
	if !mi.estimateStartTime.Equal(start) || !mi.estimateEndTime.Equal(end) || !mi.limitTime.Equal(limit) {
		t.Errorf("タスク: start=%v end=%v limit=%v", mi.estimateStartTime, mi.estimateEndTime, mi.limitTime)
	}
}

// 書いた日時は、解析の基準時刻の時間帯で読む（画面が送った時間帯。KFTLStatement.Location）。
func TestParseScheduleFieldTime_UsesBaseLocation(t *testing.T) {
	plus9 := time.FixedZone("UTC+9", 9*60*60)
	base := time.Date(2026, 8, 20, 21, 30, 0, 0, plus9)
	got, ok, err := parseScheduleFieldTime("2026-03-15 10:00", base, scheduleFieldStart)
	if err != nil || !ok {
		t.Fatalf("err=%v ok=%v", err, ok)
	}
	if want := time.Date(2026, 3, 15, 1, 0, 0, 0, time.UTC); !got.Equal(want) {
		t.Errorf("got %v, want %v（UTC+9 の 10:00）", got, want)
	}
	timeOnly, _, _ := parseScheduleFieldTime("18:00", base, scheduleFieldStart)
	if want := time.Date(2026, 8, 20, 9, 0, 0, 0, time.UTC); !timeOnly.Equal(want) {
		t.Errorf("時刻だけ: got %v, want %v（UTC+9 の今日の 18:00）", timeOnly, want)
	}
}

func TestLocationByName(t *testing.T) {
	if LocationByName("") != nil || LocationByName("  ") != nil || LocationByName("Not/AZone") != nil {
		t.Error("空・読めない名前は nil（サーバの時間帯で読む）")
	}
	if loc := LocationByName("UTC"); loc == nil || loc.String() != "UTC" {
		t.Errorf("UTC: got %v", loc)
	}
}
