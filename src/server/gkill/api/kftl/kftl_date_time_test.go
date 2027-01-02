package kftl

import (
	"testing"
	"time"
	_ "time/tzdata" // America/Santiago を、ゾーンの情報が無い環境でも読む
)

// TestParseDateTime は時刻のみ/年省略/完全日時の補完を固定 base で検査する。
// クライアント側 src/client/__tests__/unit/kftl/kftl-date-time.test.ts と対。
func TestParseDateTime(t *testing.T) {
	base := time.Date(2026, 8, 20, 21, 30, 0, 0, time.Local)

	cases := []struct {
		name  string
		input string
		want  time.Time
	}{
		{"時刻のみ HH:MM は base の年月日に載る", "15:04", time.Date(2026, 8, 20, 15, 4, 0, 0, time.Local)},
		{"時刻のみ HH:MM:SS", "15:04:05", time.Date(2026, 8, 20, 15, 4, 5, 0, time.Local)},
		{"年省略 M/D HH:MM は月日はそのままで年だけ補完", "1/2 15:04", time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)},
		{"年省略 MM/DD HH:MM", "01/02 15:04", time.Date(2026, 1, 2, 15, 4, 0, 0, time.Local)},
		{"完全日時はそのまま", "2026-03-15 10:20:30", time.Date(2026, 3, 15, 10, 20, 30, 0, time.Local)},
		{"日付のみは 00:00", "2026-03-15", time.Date(2026, 3, 15, 0, 0, 0, 0, time.Local)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := parseDateTime(c.input, base)
			if err != nil {
				t.Fatalf("parseDateTime(%q) unexpected error: %v", c.input, err)
			}
			if !got.Equal(c.want) {
				t.Errorf("parseDateTime(%q) = %v, want %v", c.input, got, c.want)
			}
		})
	}
}

// 年またぎ境界: 時刻のみ入力は「前日」推測をせず base と同じ日に補完する（現仕様の固定）。
func TestParseDateTime_YearBoundaryDoesNotInferPreviousDay(t *testing.T) {
	base := time.Date(2026, 1, 1, 0, 10, 0, 0, time.Local)
	got, err := parseDateTime("23:50", base)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := time.Date(2026, 1, 1, 23, 50, 0, 0, time.Local)
	if !got.Equal(want) {
		t.Errorf("parseDateTime(\"23:50\") = %v, want %v", got, want)
	}
}

// パースできない入力はエラー。
func TestParseDateTime_Invalid(t *testing.T) {
	base := time.Date(2026, 8, 20, 21, 30, 0, 0, time.Local)
	if _, err := parseDateTime("not a time", base); err == nil {
		t.Error("expected error for unparseable input")
	}
}

// 年を省いた月日が今年に無いときはエラーにする。以前は 2/29 が、エラーも出ないまま 3/1 で保存されていた。
func TestParseDateTime_MonthDayMustExistInBaseYear(t *testing.T) {
	commonYear := time.Date(2026, 8, 20, 21, 30, 0, 0, time.Local)
	leapYear := time.Date(2028, 8, 20, 21, 30, 0, 0, time.Local)

	for _, input := range []string{"2/29 10:00", "02/29 10:00", " 2/29 10:00 ", "2/30 10:00", "4/31 10:00"} {
		if got, err := parseDateTime(input, commonYear); err == nil {
			t.Errorf("parseDateTime(%q) = %v, want エラー", input, got)
		}
	}
	for _, c := range []struct {
		input string
		base  time.Time
		want  time.Time
	}{
		{"2/29 10:00", leapYear, time.Date(2028, 2, 29, 10, 0, 0, 0, time.Local)},
		{"2/28 10:00", commonYear, time.Date(2026, 2, 28, 10, 0, 0, 0, time.Local)},
		{"3/1 10:00", commonYear, time.Date(2026, 3, 1, 10, 0, 0, 0, time.Local)},
		{"2028/02/29 10:00", commonYear, time.Date(2028, 2, 29, 10, 0, 0, 0, time.Local)},
	} {
		if got, err := parseDateTime(c.input, c.base); err != nil || !got.Equal(c.want) {
			t.Errorf("parseDateTime(%q) = %v, %v, want %v", c.input, got, err, c.want)
		}
	}

	// 0時に夏時間が始まる日の 0:30 は、その地域には無い時刻なので前日の 23:30 に読まれる。日付はあるので、エラーにはしない。
	santiago, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := parseDateTime("9/5 00:30", time.Date(2027, 1, 2, 10, 0, 0, 0, santiago)); err != nil {
		t.Errorf("夏時間が始まる日をエラーにした: %v", err)
	}
}
