package gkill_server_api

import "net/http"

const (
	// webManifestPath はページが読む PWA の manifest です。中身はライトテーマの色。
	webManifestPath = "/manifest.webmanifest"
	// darkWebManifestPath はダークテーマの色の manifest です（vite.config.ts の darkWebManifest が作る）。
	darkWebManifestPath = "/manifest-dark.webmanifest"
	// useDarkThemeCookieName は、画面がテーマを覚えておく Cookie です（gkill-api.ts の set_use_dark_theme）。
	useDarkThemeCookieName = "use_dark_theme"
)

// withThemedWebManifest は、ダークテーマの利用者の webManifestPath への要求にだけ、ダークテーマの色の manifest を返します。
//
// 新しい Android Chrome は、インストールした PWA の画面の一番下を manifest の theme_color で塗り、ページからは変えられない。
// URL を変えずに中身だけを変えるのは、インストール済みの PWA が同じアプリの更新として受け取れるようにするため。
func withThemedWebManifest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != webManifestPath {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Add("Vary", "Cookie")
		if cookie, err := r.Cookie(useDarkThemeCookieName); err == nil && cookie.Value == "true" {
			r = r.Clone(r.Context())
			r.URL.Path = darkWebManifestPath
		}
		next.ServeHTTP(w, r)
	})
}
