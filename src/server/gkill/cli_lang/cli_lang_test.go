package cli_lang

import (
	"errors"
	"testing"
)

// 表示言語の判定: いちばん好む言語だけを見る。日本語の地域違いも日本語、ja で始まる別の言語名は日本語にしない
func TestIsJapaneseLanguages(t *testing.T) {
	cases := []struct {
		name      string
		languages []string
		want      bool
	}{
		{"Windows の日本語", []string{"ja-JP"}, true},
		{"POSIX の日本語", []string{"ja_JP.UTF-8"}, true},
		{"言語だけ", []string{"ja"}, true},
		{"大文字", []string{"JA-JP"}, true},
		{"英語", []string{"en-US"}, false},
		{"POSIX の C", []string{"C.UTF-8"}, false},
		{"日本語は2番目", []string{"en-US", "ja-JP"}, false},
		{"空を飛ばす", []string{"", "ja-JP"}, true},
		{"ja で始まるだけの別の名前", []string{"jab"}, false},
		{"何も無い", nil, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := isJapaneseLanguages(c.languages); got != c.want {
				t.Fatalf("isJapaneseLanguages(%q) = %v, want %v", c.languages, got, c.want)
			}
		})
	}
}

// 判定は最初の1回だけで、Text はその結果で選ぶ
func TestTextDetectsOnce(t *testing.T) {
	restore := resetForTest(t)
	defer restore()
	calls := 0
	uiLanguagesFunc = func() []string {
		calls++
		return []string{"en-US"}
	}
	if got := Text("日本語", "English"); got != "English" {
		t.Fatalf("Text = %q, want English", got)
	}
	if got := Text("日本語", "English"); got != "English" {
		t.Fatalf("Text = %q, want English", got)
	}
	if calls != 1 {
		t.Fatalf("表示言語を %d 回調べた（1回だけのはず）", calls)
	}
}

// 判定用のエラーは、作った後で表示言語が決まっても、Error() のときの言語で出る。errors.Is でも比べられる
func TestErrorChoosesTextWhenFormatted(t *testing.T) {
	sentinel := Error("移行が済んでいない", "migration is pending")
	restoreJa := SetJapaneseForTest(true)
	if got := sentinel.Error(); got != "移行が済んでいない" {
		t.Fatalf("ja: %q", got)
	}
	restoreJa()
	restoreEn := SetJapaneseForTest(false)
	defer restoreEn()
	if got := sentinel.Error(); got != "migration is pending" {
		t.Fatalf("en: %q", got)
	}
	wrapped := errors.Join(errors.New("x"), sentinel)
	if !errors.Is(wrapped, sentinel) {
		t.Fatal("errors.Is で判定用のエラーと比べられない")
	}
}

// resetForTest は判定の結果と判定の関数を空に戻し、テストの後で元に戻す関数を返す。
func resetForTest(t *testing.T) func() {
	t.Helper()
	mu.Lock()
	previous := japanese
	previousFunc := uiLanguagesFunc
	japanese = nil
	mu.Unlock()
	return func() {
		mu.Lock()
		japanese = previous
		uiLanguagesFunc = previousFunc
		mu.Unlock()
	}
}
