package gkill_server_api

import (
	"compress/gzip"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"

	"github.com/gorilla/mux"
)

// gzipWriterPool は使い終わった圧縮器を次の応答で使い回すための保存先です。
//
// 圧縮器は1個作るたびに内部の表へ1MB級を確保します。応答ごとに作ると、小さい応答では圧縮そのものより
// この確保のほうが時間がかかります（BenchmarkGzipSmallResponse）。
var gzipWriterPool = sync.Pool{
	New: func() any {
		gzipWriter, err := gzip.NewWriterLevel(io.Discard, gzip.BestSpeed)
		if err != nil {
			// BestSpeedは有効値なのでここへは来ない
			panic(err)
		}
		return gzipWriter
	},
}

// errGzipResponseFinished は、応答を返し終えたあとに書き込もうとしたことを表します。
var errGzipResponseFinished = errors.New("gzip response is already finished")

// gzipMiddleware は /api/ 配下の応答をgzip圧縮するミドルウェアを返します。
//
// 検索応答(get_kyousなど)は数十万件で100MB級になり、WAN越しでは転送時間が支配的になるため。
// 対象を /api/ に限定しているのは、/files/ と /zip_cache/ が動画のRange配信・
// 既圧縮メディアを扱うためです(圧縮するとRangeが正しく働かず、メディアは小さくならない)。
// 静的アセット(embed配信)はブラウザがキャッシュするので対象にしていません。
// 圧縮レベルはBestSpeed。ストリーミング圧縮なので転送と重なり、
// サーバ側の追加レイテンシは実測で転送短縮に対して十分小さいです。
func gzipMiddleware() mux.MiddlewareFunc {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasPrefix(r.URL.Path, "/api/") ||
				!strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
				next.ServeHTTP(w, r)
				return
			}

			// 圧縮後のサイズは書き込み時点で不明なのでContent-Lengthは付けられない
			w.Header().Set("Content-Encoding", "gzip")
			w.Header().Add("Vary", "Accept-Encoding")

			gzipWriter := gzipWriterPool.Get().(*gzip.Writer)
			gzipWriter.Reset(w)
			gzipResponse := &gzipResponseWriter{ResponseWriter: w, gzipWriter: gzipWriter}
			// ハンドラがpanicしても、圧縮器を元の状態に戻してから返す
			defer gzipResponse.finish()

			next.ServeHTTP(gzipResponse, r)
		})
	}
}

// gzipResponseWriter はWriteをgzip圧縮に通すResponseWriterラッパです。
type gzipResponseWriter struct {
	http.ResponseWriter
	// gzipWriter は応答を返し終えると nil になる（finish）
	gzipWriter *gzip.Writer
}

// finish は圧縮の残りを書き出し、圧縮器を次の応答で使えるように返します。
//
// 順番に意味があります。先にこの応答から圧縮器への参照を外すので、ハンドラが持っていた ResponseWriter へ
// 後から書いてもエラーになり、同じ圧縮器を使う別の応答には混ざりません。ただし排他はしていないので、
// 別の goroutine からの書き込みは防げません。応答を別の goroutine から書くなら、ハンドラから戻る前に終わらせること。
// 出力先を io.Discard に替えてから返すのは、返し終えた応答を保存先に残さないためです。
func (g *gzipResponseWriter) finish() {
	gzipWriter := g.gzipWriter
	// 相手が接続を切っていると失敗するが、応答はもう届けられないので何もしない
	_ = gzipWriter.Close()
	g.gzipWriter = nil
	gzipWriter.Reset(io.Discard)
	gzipWriterPool.Put(gzipWriter)
}

// Write は応答ボディをgzipライタへ書きます。
func (g *gzipResponseWriter) Write(data []byte) (int, error) {
	if g.gzipWriter == nil {
		return 0, errGzipResponseFinished
	}
	return g.gzipWriter.Write(data)
}

// Unwrap は http.ResponseController がラッパ越しに SetReadDeadline 等へ届くためのメソッドです。
// これが無いと wrapNoAuthCapped の読み取り期限が gzip 対象の /api/ 経路でだけ
// エラーも出ずに働かなくなります(auth_middleware_capped_test.go が検査)。
func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

// Flush はgzipの内部バッファを掃き出してから下位のFlusherへ委譲します。
// ストリーミング応答(json.NewEncoderの逐次書き込み)を途中で送出できるようにするためのものです。
func (g *gzipResponseWriter) Flush() {
	if g.gzipWriter == nil {
		return
	}
	g.gzipWriter.Flush()
	if flusher, ok := g.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// 静的検査用: Flusher・Writerと、http.ResponseController がラッパ越しに
// 底の *http.response へ届くための Unwrap を満たしていること。
// Unwrap が欠けると読み取り期限が本番経路でだけ、エラーも出ずに無効になる。
var (
	_ http.ResponseWriter                       = (*gzipResponseWriter)(nil)
	_ http.Flusher                              = (*gzipResponseWriter)(nil)
	_ io.Writer                                 = (*gzipResponseWriter)(nil)
	_ interface{ Unwrap() http.ResponseWriter } = (*gzipResponseWriter)(nil)
)
