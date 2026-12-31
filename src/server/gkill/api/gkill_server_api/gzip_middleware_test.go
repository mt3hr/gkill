package gkill_server_api

import (
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// /api/ かつ Accept-Encoding: gzip のとき、応答が圧縮されて正しく復元できること
func TestGzipMiddlewareCompressesAPIResponse(t *testing.T) {
	body := strings.Repeat(`{"id":"01234567-89ab-cdef-0123-456789abcdef"}`, 1000)
	handler := gzipMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(body))
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/get_kyous", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if got := recorder.Header().Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if recorder.Body.Len() >= len(body) {
		t.Fatalf("compressed size %d >= original %d", recorder.Body.Len(), len(body))
	}

	gzipReader, err := gzip.NewReader(recorder.Body)
	if err != nil {
		t.Fatalf("error at new gzip reader: %v", err)
	}
	defer gzipReader.Close()
	decoded, err := io.ReadAll(gzipReader)
	if err != nil {
		t.Fatalf("error at read gzip body: %v", err)
	}
	if string(decoded) != body {
		t.Fatalf("decoded body mismatch: len=%d want=%d", len(decoded), len(body))
	}
}

// Accept-Encoding に gzip が無ければ圧縮せずそのまま返すこと
func TestGzipMiddlewareSkipsWhenNotAccepted(t *testing.T) {
	handler := gzipMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"messages":null}`))
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/get_kyous", nil)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)

	if got := recorder.Header().Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty", got)
	}
	if recorder.Body.String() != `{"messages":null}` {
		t.Fatalf("body should be passed through: %q", recorder.Body.String())
	}
}

// /api/ 以外(ファイル配信・ZIP展開物)は圧縮しないこと。
// 動画のRange配信や既圧縮メディアに影響しないために必ず守る条件
func TestGzipMiddlewareSkipsNonAPIPaths(t *testing.T) {
	for _, path := range []string{"/files/rep/movie.mp4", "/zip_cache/rep/x/1.png", "/rykv"} {
		handler := gzipMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Write([]byte("binary"))
		}))

		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, req)

		if got := recorder.Header().Get("Content-Encoding"); got != "" {
			t.Fatalf("path %s: Content-Encoding = %q, want empty", path, got)
		}
		if recorder.Body.String() != "binary" {
			t.Fatalf("path %s: body should be passed through", path)
		}
	}
}

// getGzipResponse は gzip の応答を受け取り、展開した本文を返す。
func getGzipResponse(client *http.Client, url string) (string, error) {
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	// 自分で付けると、クライアントは自動で展開しない
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	gzipReader, err := gzip.NewReader(resp.Body)
	if err != nil {
		return "", err
	}
	defer gzipReader.Close()
	body, err := io.ReadAll(gzipReader)
	return string(body), err
}

// 圧縮器を使い回しても、同時に来た要求の本文が混ざらないこと（-race でも実行する）。
// 途中で panic するハンドラと、本文を読まずに切断する相手も混ぜる。
func TestGzipMiddlewareReusedWriterKeepsResponsesSeparate(t *testing.T) {
	bodyFor := func(id string) string { return strings.Repeat("response-"+id+";", 3000) }
	handler := gzipMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("id")
		body := bodyFor(id)
		if r.URL.Path == "/api/panic" {
			w.Write([]byte(body[:len(body)/2]))
			panic(http.ErrAbortHandler)
		}
		w.Write([]byte(body[:len(body)/2]))
		w.(http.Flusher).Flush()
		w.Write([]byte(body[len(body)/2:]))
	}))
	server := httptest.NewServer(handler)
	defer server.Close()

	var wg sync.WaitGroup
	for worker := range 8 {
		wg.Go(func() {
			for i := range 25 {
				id := fmt.Sprintf("%d-%d", worker, i)
				switch i % 5 {
				case 3:
					// panic した応答は途中で切れる。次の応答に影響しないことだけを見る
					_, _ = getGzipResponse(server.Client(), server.URL+"/api/panic?id="+id)
				case 4:
					req, _ := http.NewRequest(http.MethodGet, server.URL+"/api/ok?id="+id, nil)
					req.Header.Set("Accept-Encoding", "gzip")
					if resp, err := server.Client().Do(req); err == nil {
						resp.Body.Close()
					}
				default:
					got, err := getGzipResponse(server.Client(), server.URL+"/api/ok?id="+id)
					if err != nil {
						t.Errorf("id=%s: %v", id, err)
					} else if got != bodyFor(id) {
						t.Errorf("id=%s: 本文が違う: len=%d want=%d", id, len(got), len(bodyFor(id)))
					}
				}
			}
		})
	}
	wg.Wait()
}

// 応答を返し終えたあとの書き込みは、エラーになり、返した応答も次の応答も変えないこと。
func TestGzipMiddlewareRejectsWriteAfterFinish(t *testing.T) {
	var kept http.ResponseWriter
	handler := gzipMiddleware()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		kept = w
		w.Write([]byte("body"))
	}))
	req := httptest.NewRequest(http.MethodPost, "/api/get_kyous", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	finishedLen := recorder.Body.Len()

	if _, err := kept.Write([]byte("late")); !errors.Is(err, errGzipResponseFinished) {
		t.Errorf("返し終えたあとの Write の err = %v, want errGzipResponseFinished", err)
	}
	kept.(http.Flusher).Flush()
	if recorder.Body.Len() != finishedLen {
		t.Errorf("返し終えた応答に書き足された: %d → %d", finishedLen, recorder.Body.Len())
	}
}

// 応答1本あたりの確保量（B/op）を、圧縮器を毎回作る形と比べる。
// go test ./gkill/api/gkill_server_api/ -run '^$' -bench GzipSmallResponse -benchmem
func BenchmarkGzipSmallResponse(b *testing.B) {
	body := []byte(strings.Repeat(`{"id":"00000000-0000-0000-0000-000000000000"}`, 40))
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write(body) })
	newWriterEachTime := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gzipWriter, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
		if err != nil {
			b.Fatal(err)
		}
		defer gzipWriter.Close()
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, gzipWriter: gzipWriter}, r)
	})
	for name, handler := range map[string]http.Handler{"使い回す": gzipMiddleware()(next), "毎回作る": newWriterEachTime} {
		b.Run(name, func(b *testing.B) {
			req := httptest.NewRequest(http.MethodPost, "/api/get_kyou", nil)
			req.Header.Set("Accept-Encoding", "gzip")
			b.ReportAllocs()
			for b.Loop() {
				handler.ServeHTTP(httptest.NewRecorder(), req)
			}
		})
	}
}
