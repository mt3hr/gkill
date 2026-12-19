package gkill_server_api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/nicksnyder/go-i18n/v2/i18n"
)

// ブックマークレットの中継ページは、gkill の画面と同じ順（設定画面で選んだ言語の Cookie → ブラウザの言語 → en）で
// 言語を選び、その言語の文言を出す。以前は日本語の文言が HTML に直書きで、どの言語でも日本語が出ていた。
func TestHandleURLogBookmarkletPage_Locale(t *testing.T) {
	cases := []struct {
		name           string
		cookie         string
		acceptLanguage string
		want           string
	}{
		{name: "設定画面で選んだ言語を使う", cookie: "fr", acceptLanguage: "ja,en;q=0.8", want: "fr"},
		{name: "Cookie が無ければブラウザの言語", acceptLanguage: "de-DE,de;q=0.9,en;q=0.8", want: "de"},
		{name: "地域付きの言語は言語名で引く", acceptLanguage: "zh-CN,zh;q=0.9", want: "zh"},
		{name: "訳の無い言語は飛ばして次の候補", acceptLanguage: "ar,ko;q=0.8", want: "ko"},
		{name: "Cookie が訳の無い言語ならブラウザの言語", cookie: "xx", acceptLanguage: "es", want: "es"},
		{name: "どれも無ければ en", acceptLanguage: "ar", want: "en"},
		{name: "何も無ければ en", want: "en"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/urlog_bookmarklet_page?url=https%3A%2F%2Fexample.com", nil)
			if tc.cookie != "" {
				req.AddCookie(&http.Cookie{Name: "gkill_locale_name", Value: tc.cookie})
			}
			if tc.acceptLanguage != "" {
				req.Header.Set("Accept-Language", tc.acceptLanguage)
			}
			rec := httptest.NewRecorder()
			(&GkillServerAPI{}).HandleURLogBookmarkletPage(rec, req)

			body := rec.Body.String()
			if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
				t.Errorf("Content-Type = %q", got)
			}
			if !strings.Contains(body, `<html lang="`+tc.want+`">`) {
				t.Errorf("lang が %s になっていない:\n%s", tc.want, body)
			}
			localizer := api.GetLocalizer(tc.want)
			for _, id := range []string{"URLOG_BOOKMARKLET_SAVING_MESSAGE", "SUCCESS_ADD_URLOG_MESSAGE", "FAILED_SAVE_MESSAGE"} {
				text := localizer.MustLocalizeMessage(&i18n.Message{ID: id})
				if !strings.Contains(body, text) {
					t.Errorf("%s の %s の文言 %q が無い", tc.want, id, text)
				}
			}
			if strings.Contains(body, "{{") {
				t.Errorf("差し込み忘れた置き換え用の文字列が残っている:\n%s", body)
			}
		})
	}
}

// 日本語を選んだときも日本語の直書きではなくロケールの文言を出す（ja の画面でも訳を直せば追随する）。
func TestHandleURLogBookmarkletPage_JapaneseFromLocale(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/urlog_bookmarklet_page", nil)
	req.AddCookie(&http.Cookie{Name: "gkill_locale_name", Value: "ja"})
	rec := httptest.NewRecorder()
	(&GkillServerAPI{}).HandleURLogBookmarkletPage(rec, req)

	body := rec.Body.String()
	saved := api.GetLocalizer("ja").MustLocalizeMessage(&i18n.Message{ID: "SUCCESS_ADD_URLOG_MESSAGE"})
	if !strings.Contains(body, `m.textContent="`+saved+`";`) {
		t.Errorf("保存できたときの文言が ja のロケールの値（%q）になっていない:\n%s", saved, body)
	}
}

// 文言は script の中へ JavaScript の文字列として置くので、</script> などを含んでも script を閉じない。
func TestJSStringLiteral_EscapesScriptEnd(t *testing.T) {
	got := jsStringLiteral(`a</script><b>"c"`)
	if strings.Contains(got, "</script>") || strings.Contains(got, "<b>") {
		t.Errorf("< > をエスケープしていない: %s", got)
	}
	if !strings.HasPrefix(got, `"`) || !strings.HasSuffix(got, `"`) {
		t.Errorf("文字列リテラルになっていない: %s", got)
	}
}
