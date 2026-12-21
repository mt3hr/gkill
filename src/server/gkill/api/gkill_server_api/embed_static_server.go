package gkill_server_api

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"
)

// embedStaticImmutablePrefix は内容のハッシュがファイル名に入っている（Vite の出力の）ディレクトリです。
// 名前が同じなら中身も同じなので、ブラウザに1年キャッシュさせてよい。
const embedStaticImmutablePrefix = "/assets/"

// embedStaticGzipMinBytes より小さいファイルは圧縮しない（ヘッダのほうが大きくなる）。
const embedStaticGzipMinBytes = 1024

// embedStaticServer は embed した画面のファイル（embed/html・embed/manual）を配信します。
//
// http.FileServer(http.FS(...)) をそのまま使うと、embed のファイルは更新時刻がゼロなので
// Last-Modified が付かず、ETag も Cache-Control も付かない。そのため Service Worker が無いとき
// （初回・Service Worker の更新時・共有ページ・マニュアル）は毎回、数 MB の JS を圧縮もせずに全部送っていた。
// ここでは次の3つを足す。返す中身・パス・リダイレクト・404 は http.FileServer と同じにする
// （ディレクトリの一覧だけは返さず 404 にする。embed の中身を一覧で見せる理由が無い）。
//   - /assets/ はファイル名にハッシュが入るので `public, max-age=31536000, immutable`。それ以外は `no-cache`
//   - 内容の SHA-256 から作る ETag（If-None-Match に 304 を返す）
//   - テキストのファイルは gzip。圧縮は最初に要求されたときに1回だけ行い、結果を覚えておく
//
// 圧縮した中身は Range を扱わない（Range 付きの要求には圧縮しない中身を返す）。gzipMiddleware は /api/ だけが対象なので、
// ここで2重に圧縮されることは無い。
type embedStaticServer struct {
	fsys    fs.FS
	mu      sync.Mutex
	entries map[string]*embedStaticEntry
}

// embedStaticEntry は1ファイルについて覚えておく値です。中身そのものは覚えない（embed からいつでも読める）。
type embedStaticEntry struct {
	etag        string
	contentType string
	gz          []byte // 圧縮しないファイル・圧縮しても小さくならないファイルは nil
}

// newEmbedStaticServer は fsys を配信する embedStaticServer を返します。
func newEmbedStaticServer(fsys fs.FS) *embedStaticServer {
	return &embedStaticServer{fsys: fsys, entries: map[string]*embedStaticEntry{}}
}

// ServeHTTP は http.FileServer と同じ規則でファイルを選び、キャッシュ用のヘッダを付けて返します。
func (s *embedStaticServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	upath := r.URL.Path
	if !strings.HasPrefix(upath, "/") {
		upath = "/" + upath
	}
	// http.FileServer と同じく、.../index.html の要求はディレクトリへリダイレクトする
	if strings.HasSuffix(upath, "/index.html") {
		embedStaticLocalRedirect(w, r, "./")
		return
	}
	name := path.Clean(upath)
	info, err := fs.Stat(s.fsys, embedStaticFSPath(name))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	if !info.IsDir() && strings.HasSuffix(upath, "/") {
		// http.FileServer と同じく、ファイルを末尾の / 付きで要求されたら / を外した URL へ移らせる
		embedStaticLocalRedirect(w, r, "../"+path.Base(upath))
		return
	}
	if info.IsDir() {
		// http.FileServer と同じく、末尾の / が無ければ付けた URL へリダイレクトする
		if !strings.HasSuffix(upath, "/") {
			embedStaticLocalRedirect(w, r, path.Base(upath)+"/")
			return
		}
		name = path.Join(name, "index.html")
		info, err = fs.Stat(s.fsys, embedStaticFSPath(name))
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
	}
	fsName := embedStaticFSPath(name)

	entry, err := s.entry(fsName)
	if err != nil {
		http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
		return
	}

	header := w.Header()
	if strings.HasPrefix(name, embedStaticImmutablePrefix) {
		header.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		header.Set("Cache-Control", "no-cache")
	}
	header.Set("Content-Type", entry.contentType)
	if entry.gz != nil {
		header.Add("Vary", "Accept-Encoding")
	}

	if entry.gz != nil && r.Header.Get("Range") == "" && acceptsGzip(r) {
		header.Set("Content-Encoding", "gzip")
		// 圧縮した中身は別の表現なので、ETag も別にする
		header.Set("ETag", `"`+entry.etag+`-gz"`)
		http.ServeContent(w, r, name, time.Time{}, bytes.NewReader(entry.gz))
		return
	}

	header.Set("ETag", `"`+entry.etag+`"`)
	file, err := s.fsys.Open(fsName)
	if err != nil {
		http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
		return
	}
	defer file.Close()
	seeker, ok := file.(io.ReadSeeker)
	if !ok {
		// embed.FS のファイルは io.ReadSeeker を満たす。満たさない fs.FS（テストの fstest.MapFS を含む）では読み込んでから返す
		data, readErr := io.ReadAll(file)
		if readErr != nil {
			http.Error(w, "500 Internal Server Error", http.StatusInternalServerError)
			return
		}
		seeker = bytes.NewReader(data)
	}
	http.ServeContent(w, r, name, time.Time{}, seeker)
}

// entry は fsName のファイルについて覚えた値を返します。初めて要求されたファイルは読んで作ります。
// 作るあいだロックを持ち続けるが、1ファイルにつき1回だけで、embed から読むだけなのですぐに終わる。
func (s *embedStaticServer) entry(fsName string) (*embedStaticEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry, ok := s.entries[fsName]; ok {
		return entry, nil
	}
	data, err := fs.ReadFile(s.fsys, fsName)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(data)
	entry := &embedStaticEntry{
		etag:        hex.EncodeToString(sum[:16]),
		contentType: embedStaticContentType(fsName, data),
	}
	if isEmbedStaticCompressible(fsName) && len(data) >= embedStaticGzipMinBytes {
		var buf bytes.Buffer
		gzipWriter, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
		if err != nil {
			return nil, err
		}
		if _, err := gzipWriter.Write(data); err != nil {
			return nil, errors.Join(err, gzipWriter.Close())
		}
		if err := gzipWriter.Close(); err != nil {
			return nil, err
		}
		if buf.Len() < len(data) {
			entry.gz = buf.Bytes()
		}
	}
	s.entries[fsName] = entry
	return entry, nil
}

// embedStaticFSPath は "/" で始まる URL のパスを fs.FS のパス（"/" で始まらない。ルートは "."）に直します。
func embedStaticFSPath(name string) string {
	if name == "/" {
		return "."
	}
	return strings.TrimPrefix(name, "/")
}

// embedStaticContentType は http.ServeContent と同じ規則（拡張子 → 無ければ中身の先頭）で Content-Type を決めます。
// 圧縮した中身を ServeContent に渡すと中身から判定されてしまうので、元の中身で先に決めておく。
func embedStaticContentType(name string, data []byte) string {
	if ctype := mime.TypeByExtension(path.Ext(name)); ctype != "" {
		return ctype
	}
	return http.DetectContentType(data)
}

// isEmbedStaticCompressible は圧縮すると小さくなる種類のファイルかどうかを返します（画像・フォントは圧縮済み）。
func isEmbedStaticCompressible(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".js", ".mjs", ".css", ".html", ".htm", ".svg", ".json", ".webmanifest", ".txt", ".map", ".xml":
		return true
	}
	return false
}

// acceptsGzip は要求が gzip を受け付けるかどうかを返します（gzipMiddleware と同じ判定）。
func acceptsGzip(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept-Encoding"), "gzip")
}

// embedStaticLocalRedirect は http.FileServer の localRedirect と同じく、クエリを残したまま相対の場所へ移らせます。
func embedStaticLocalRedirect(w http.ResponseWriter, r *http.Request, newPath string) {
	if q := r.URL.RawQuery; q != "" {
		newPath += "?" + q
	}
	w.Header().Set("Location", newPath)
	w.WriteHeader(http.StatusMovedPermanently)
}
