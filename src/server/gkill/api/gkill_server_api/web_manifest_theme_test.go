package gkill_server_api

import (
	"net/http"
	"testing"
	"testing/fstest"
)

// TestThemedWebManifest は、同じ URL の manifest が利用者のテーマに合った中身になり、
// テーマを切り替えたあとの確認（If-None-Match）で古い色のまま 304 にならないことを確かめる。
func TestThemedWebManifest(t *testing.T) {
	h := withThemedWebManifest(newEmbedStaticServer(fstest.MapFS{
		"index.html":                {Data: []byte("page")},
		"manifest.webmanifest":      {Data: []byte("light")},
		"manifest-dark.webmanifest": {Data: []byte("dark")},
	}))
	cases := []struct{ name, path, cookie, want string }{
		{"Cookie なし", webManifestPath, "", "light"},
		{"ライトテーマ", webManifestPath, "use_dark_theme=false", "light"},
		{"ダークテーマ", webManifestPath, "a=b; use_dark_theme=true", "dark"},
		{"manifest 以外は変えない", "/", "use_dark_theme=true", "page"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := serveEmbedStatic(t, h, http.MethodGet, c.path, map[string]string{"Cookie": c.cookie})
			if rec.Code != http.StatusOK || rec.Body.String() != c.want {
				t.Fatalf("返した中身が違う: status %d, body %q, want %q", rec.Code, rec.Body.String(), c.want)
			}
		})
	}

	light := serveEmbedStatic(t, h, http.MethodGet, webManifestPath, nil)
	if light.Header().Get("Vary") != "Cookie" || light.Header().Get("Cache-Control") != "no-cache" {
		t.Fatalf("キャッシュ用のヘッダが違う: %v", light.Header())
	}
	switched := serveEmbedStatic(t, h, http.MethodGet, webManifestPath, map[string]string{
		"Cookie":        "use_dark_theme=true",
		"If-None-Match": light.Header().Get("ETag"),
	})
	if switched.Code != http.StatusOK || switched.Body.String() != "dark" {
		t.Fatalf("テーマを切り替えたのに前の manifest のまま: status %d, body %q", switched.Code, switched.Body.String())
	}
}
