package gkill_server_api

import (
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/nicksnyder/go-i18n/v2/i18n"
	"golang.org/x/text/language"
)

// HandleURLogBookmarkletPage は、ブックマークレットの中継用HTMLページを返します。
//
// GET /api/urlog_bookmarklet_page（wrapNoAuth）
// req_res は使わず、埋め込み定数 urlogBookmarkletPageHTML に表示言語の文言を差し込んで返します。
//
// ブックマークレットはこのページをクエリ文字列付きで開くだけで、
// ページ内のスクリプトがそのクエリを /api/urlog_bookmarklet へPOSTします。
// 保存に成功すると1.5秒後に自分のウィンドウを閉じます。
//
// 文言（保存中・保存した・失敗した）は、gkill の画面と同じ言語で出します（urlogBookmarkletPageLocale）。
// ブックマークレットのコードには言語を入れないので、作り済みのブックマークレットもそのまま使えます。
func (g *GkillServerAPI) HandleURLogBookmarkletPage(w http.ResponseWriter, r *http.Request) {
	localeName := urlogBookmarkletPageLocale(r)
	localizer := api.GetLocalizer(localeName)
	text := func(id string) string {
		return localizer.MustLocalizeMessage(&i18n.Message{ID: id})
	}
	page := strings.NewReplacer(
		"{{LANG}}", html.EscapeString(localeName),
		"{{SAVING_HTML}}", html.EscapeString(text("URLOG_BOOKMARKLET_SAVING_MESSAGE")),
		"{{SAVED_JS}}", jsStringLiteral(text("SUCCESS_ADD_URLOG_MESSAGE")),
		"{{FAILED_JS}}", jsStringLiteral(text("FAILED_SAVE_MESSAGE")),
	).Replace(urlogBookmarkletPageHTML)

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	fmt.Fprint(w, page)
}

// urlogBookmarkletPageLocaleCookie は、設定画面で選んだ言語を Web の画面が書いておく Cookie の名前
// （gkill-api.ts の locale_name_cookie_key）。中継ページは gkill のオリジンで開くので、この Cookie が届く。
const urlogBookmarkletPageLocaleCookie = "gkill_locale_name"

// urlogBookmarkletPageLocale は、ブックマークレットの中継ページに出す言語を選ぶ。
// Mirrors: src/client/classes/choose-ui-locale.ts の choose_ui_locale（画面の言語の決め方と揃える）
//
//	設定画面で選んだ言語（Cookie）→ ブラウザの言語の好む順（地域を外した言語名で引く。zh-CN は zh）→ en
func urlogBookmarkletPageLocale(r *http.Request) string {
	if cookie, err := r.Cookie(urlogBookmarkletPageLocaleCookie); err == nil && api.HasLocalizer(cookie.Value) {
		return cookie.Value
	}
	tags, _, err := language.ParseAcceptLanguage(r.Header.Get("Accept-Language"))
	if err == nil {
		for _, tag := range tags {
			base, _ := tag.Base()
			if api.HasLocalizer(base.String()) {
				return base.String()
			}
		}
	}
	return "en"
}

// jsStringLiteral は、s を <script> の中に置ける JavaScript の文字列リテラルにする。
// json.Marshal は < > & を \u003c のようなエスケープにするので、文言に </script> が入っても script を閉じない。
func jsStringLiteral(s string) string {
	b, err := json.Marshal(s)
	if err != nil {
		return `""`
	}
	return string(b)
}

const urlogBookmarkletPageHTML = `<!DOCTYPE html>
<html lang="{{LANG}}">
<head>
<meta charset="UTF-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>URLog</title>
<style>
*{box-sizing:border-box;margin:0;padding:0}
body{font-family:sans-serif;display:flex;align-items:center;justify-content:center;min-height:100vh;background:#f5f5f5}
#msg{text-align:center;padding:20px 28px;background:#fff;border-radius:8px;box-shadow:0 2px 8px rgba(0,0,0,.18);font-size:15px;line-height:1.6}
.saving{color:#1976d2}
.ok{color:#388e3c}
.ng{color:#d32f2f}
</style>
</head>
<body>
<div id="msg" class="saving">{{SAVING_HTML}}</div>
<script>
(function(){
  var sp=new URLSearchParams(location.search);
  fetch('/api/urlog_bookmarklet',{
    method:'POST',
    headers:{'Content-Type':'application/json'},
    body:JSON.stringify({
      url:sp.get('url')||'',
      title:sp.get('title')||'',
      time:sp.get('time')||new Date().toISOString(),
      favicon_url:sp.get('favicon_url')||'',
      description:sp.get('description')||'',
      image_url:sp.get('image_url')||'',
      session_id:sp.get('session_id')||''
    })
  }).then(function(res){
    var m=document.getElementById('msg');
    if(res.ok){
      m.className='ok';
      m.textContent={{SAVED_JS}};
      setTimeout(function(){window.close();},1500);
    }else{
      m.className='ng';
      m.textContent={{FAILED_JS}}+' (HTTP '+res.status+')';
    }
  }).catch(function(e){
    var m=document.getElementById('msg');
    m.className='ng';
    m.textContent={{FAILED_JS}}+': '+e;
  });
})();
</script>
</body>
</html>`
