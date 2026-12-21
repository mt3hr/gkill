package gkill_server_api

import (
	"bytes"
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// embedStaticTestFS は embed/html の形を真似たテスト用のファイル群です（中身はテスト用の文字列）。
func embedStaticTestFS() fstest.MapFS {
	bigJS := strings.Repeat("console.log('gkill test chunk');\n", 200)
	return fstest.MapFS{
		"index.html":          {Data: []byte("<!doctype html><html><body>" + strings.Repeat("x", 2000) + "</body></html>")},
		"serviceWorker.js":    {Data: []byte(bigJS)},
		"favicon.png":         {Data: append([]byte("\x89PNG\r\n\x1a\n"), bytes.Repeat([]byte{0}, 4000)...)},
		"assets/index-AB.js":  {Data: []byte(bigJS)},
		"assets/small-CD.js":  {Data: []byte("export{}")},
		"sub/index.html":      {Data: []byte("<html>sub</html>")},
		"noindex/readme.json": {Data: []byte(`{"a":1}`)},
	}
}

func serveEmbedStatic(t *testing.T, h http.Handler, method, target string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestEmbedStaticServerMatchesFileServer は、返す中身・状態コード・リダイレクト先が http.FileServer と同じであることを確かめる。
// 違ってよいのは、index.html の無いディレクトリの一覧（http.FileServer は 200 で一覧を返す。こちらは 404）だけ。
func TestEmbedStaticServerMatchesFileServer(t *testing.T) {
	fsys := embedStaticTestFS()
	ours := newEmbedStaticServer(fsys)
	theirs := http.FileServer(http.FS(fsys))
	paths := []string{
		"/", "/index.html", "/serviceWorker.js", "/favicon.png",
		"/assets/index-AB.js", "/assets/index-AB.js/", "/assets/small-CD.js",
		"/sub", "/sub/", "/sub/index.html", "/missing.js", "/assets/missing.js",
		"/sub?x=1", "/../index.html",
	}
	for _, p := range paths {
		t.Run(p, func(t *testing.T) {
			got := serveEmbedStatic(t, ours, http.MethodGet, p, nil)
			want := serveEmbedStatic(t, theirs, http.MethodGet, p, nil)
			if got.Code != want.Code {
				t.Fatalf("状態コードが http.FileServer と違う: got %d, want %d", got.Code, want.Code)
			}
			if got.Header().Get("Location") != want.Header().Get("Location") {
				t.Fatalf("リダイレクト先が違う: got %q, want %q", got.Header().Get("Location"), want.Header().Get("Location"))
			}
			if want.Code == http.StatusOK && got.Body.String() != want.Body.String() {
				t.Fatalf("中身が違う")
			}
			if want.Code == http.StatusOK && got.Header().Get("Content-Type") != want.Header().Get("Content-Type") {
				t.Fatalf("Content-Type が違う: got %q, want %q", got.Header().Get("Content-Type"), want.Header().Get("Content-Type"))
			}
		})
	}

	// ディレクトリの一覧は返さない
	if rec := serveEmbedStatic(t, ours, http.MethodGet, "/noindex/", nil); rec.Code != http.StatusNotFound {
		t.Fatalf("index.html の無いディレクトリは 404 にする: got %d", rec.Code)
	}
}

// TestEmbedStaticServerCacheHeaders は、ハッシュ付きの /assets/ だけを長くキャッシュさせ、ほかは毎回確かめさせることを確かめる。
func TestEmbedStaticServerCacheHeaders(t *testing.T) {
	h := newEmbedStaticServer(embedStaticTestFS())
	cases := map[string]string{
		"/assets/index-AB.js": "public, max-age=31536000, immutable",
		"/":                   "no-cache",
		"/serviceWorker.js":   "no-cache",
		"/favicon.png":        "no-cache",
	}
	for p, want := range cases {
		rec := serveEmbedStatic(t, h, http.MethodGet, p, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: 状態コード %d", p, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != want {
			t.Fatalf("%s: Cache-Control = %q, want %q", p, got, want)
		}
		if rec.Header().Get("ETag") == "" {
			t.Fatalf("%s: ETag が無い", p)
		}
	}
}

// TestEmbedStaticServerConditionalGet は、ETag を送り返すと 304 で中身を送らないことを確かめる（圧縮あり・なしの両方）。
func TestEmbedStaticServerConditionalGet(t *testing.T) {
	h := newEmbedStaticServer(embedStaticTestFS())
	for _, enc := range []string{"", "gzip, deflate, br"} {
		first := serveEmbedStatic(t, h, http.MethodGet, "/", map[string]string{"Accept-Encoding": enc})
		etag := first.Header().Get("ETag")
		second := serveEmbedStatic(t, h, http.MethodGet, "/", map[string]string{"Accept-Encoding": enc, "If-None-Match": etag})
		if second.Code != http.StatusNotModified {
			t.Fatalf("Accept-Encoding=%q: If-None-Match に 304 を返さない: %d", enc, second.Code)
		}
		if second.Body.Len() != 0 {
			t.Fatalf("Accept-Encoding=%q: 304 に中身がある", enc)
		}
	}
}

// TestEmbedStaticServerGzip は、テキストのファイルを gzip で返し、展開すると元と同じであることを確かめる。
// 画像・小さいファイル・gzip を受け付けない要求・Range 付きの要求は圧縮しない。
func TestEmbedStaticServerGzip(t *testing.T) {
	fsys := embedStaticTestFS()
	h := newEmbedStaticServer(fsys)

	rec := serveEmbedStatic(t, h, http.MethodGet, "/assets/index-AB.js", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("JS を圧縮していない")
	}
	if !strings.Contains(rec.Header().Get("Vary"), "Accept-Encoding") {
		t.Fatalf("Vary: Accept-Encoding が無い")
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/javascript") {
		t.Fatalf("圧縮しても Content-Type は元のファイルの種類: got %q", rec.Header().Get("Content-Type"))
	}
	reader, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	unzipped, err := io.ReadAll(reader)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(unzipped, fsys["assets/index-AB.js"].Data) {
		t.Fatalf("展開した中身が元と違う")
	}
	plain := serveEmbedStatic(t, h, http.MethodGet, "/assets/index-AB.js", nil)
	if plain.Header().Get("ETag") == rec.Header().Get("ETag") {
		t.Fatalf("圧縮した中身と元の中身で ETag が同じ")
	}

	for name, header := range map[string]map[string]string{
		"/favicon.png":         {"Accept-Encoding": "gzip"},
		"/assets/small-CD.js":  {"Accept-Encoding": "gzip"},
		"/assets/index-AB.js":  {"Accept-Encoding": "identity"},
		"/assets/index-AB.js#": {"Accept-Encoding": "gzip", "Range": "bytes=0-9"},
	} {
		target := strings.TrimSuffix(name, "#")
		rec := serveEmbedStatic(t, h, http.MethodGet, target, header)
		if rec.Header().Get("Content-Encoding") != "" {
			t.Fatalf("%s %v: 圧縮してはいけない", target, header)
		}
	}
	ranged := serveEmbedStatic(t, h, http.MethodGet, "/assets/index-AB.js", map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-9"})
	if ranged.Code != http.StatusPartialContent || ranged.Body.String() != string(fsys["assets/index-AB.js"].Data[:10]) {
		t.Fatalf("Range が効いていない: %d %q", ranged.Code, ranged.Body.String())
	}
}

// TestEmbedStaticServerHead は、HEAD に中身を返さないことを確かめる。
func TestEmbedStaticServerHead(t *testing.T) {
	h := newEmbedStaticServer(embedStaticTestFS())
	rec := serveEmbedStatic(t, h, http.MethodHead, "/assets/index-AB.js", map[string]string{"Accept-Encoding": "gzip"})
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 {
		t.Fatalf("HEAD: %d, body %d bytes", rec.Code, rec.Body.Len())
	}
}
