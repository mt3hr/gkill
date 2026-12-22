package gkill_server_api

// アップロード経路（wrapUploadCapped / readUploadBody）の検査。
//
// アップロードの経路は本文の中の session_id でログインを確かめるので、以前は確かめる前に
// 最大 1GB まで読んでいた。ログインしていない人にもサーバのメモリを 1GB 確保させられた。
// 今は先の上限（本番は maxAuthBodyBytes）までだけ読み、続きはログインが確かめられたときだけ読む。
// テストは上限を小さくして確かめる。

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

const (
	uploadTestPreAuthLimit = 64
	uploadTestLimit        = 4096
)

func newUploadCappedTestServer(t *testing.T, gkillAPI *GkillServerAPI, gotBody *[]byte) *httptest.Server {
	t.Helper()
	h := gkillAPI.wrapUploadCapped(func(w http.ResponseWriter, r *http.Request) {
		buf := new(bytes.Buffer)
		_, _ = buf.ReadFrom(r.Body)
		*gotBody = buf.Bytes()
		w.WriteHeader(http.StatusOK)
	}, uploadTestPreAuthLimit, uploadTestLimit, time.Minute)
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	return server
}

// uploadTestBody は session_id を先頭（first=true）か末尾に置いた、size バイトほどの JSON を作る。
func uploadTestBody(sessionID string, first bool, size int) []byte {
	padding := strings.Repeat("a", size)
	if first {
		return []byte(`{"session_id":"` + sessionID + `","files":[{"file_name":"x","data_base64":"` + padding + `"}]}`)
	}
	return []byte(`{"files":[{"file_name":"x","data_base64":"` + padding + `"}],"session_id":"` + sessionID + `"}`)
}

func postUploadTest(t *testing.T, url string, body []byte, header map[string]string) (*http.Response, []*message.GkillError) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("post: %v", err)
	}
	t.Cleanup(func() { _ = res.Body.Close() })
	var parsed struct {
		Errors []*message.GkillError `json:"errors"`
	}
	if res.StatusCode != http.StatusOK {
		if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
			t.Fatalf("エラーの本文が JSON で読めない: %v", err)
		}
	}
	return res, parsed.Errors
}

// 先の上限までの本文は、ログインを確かめずにそのままハンドラへ渡す（確かめるのはハンドラ）。
func TestUploadCapped_SmallBodyPassesWithoutAuth(t *testing.T) {
	gkillAPI, _, _ := setupAuthCacheTest(t)
	var got []byte
	server := newUploadCappedTestServer(t, gkillAPI, &got)

	body := []byte(`{"session_id":"x"}`)
	res, _ := postUploadTest(t, server.URL, body, nil)
	if res.StatusCode != http.StatusOK || !bytes.Equal(got, body) {
		t.Errorf("status = %d, body = %q, want 200 と元の本文", res.StatusCode, got)
	}
}

// 上限を超える本文は、ログインできないセッションなら続きを読まずに断る。
func TestUploadCapped_LargeBodyWithoutValidSessionIsRejected(t *testing.T) {
	gkillAPI, _, _ := setupAuthCacheTest(t)
	var got []byte
	server := newUploadCappedTestServer(t, gkillAPI, &got)

	for name, body := range map[string][]byte{
		"知らないセッション":         uploadTestBody("no-such-session", true, 1024),
		"session_id が無い":    []byte(`{"files":"` + strings.Repeat("a", 1024) + `"}`),
		"session_id が先頭に無い": uploadTestBody("session-auth-cache-test", false, 1024),
	} {
		res, errs := postUploadTest(t, server.URL, body, nil)
		if res.StatusCode == http.StatusOK || got != nil {
			t.Errorf("%s: ログインを確かめずに大きい本文を受け付けた（status = %d）", name, res.StatusCode)
		}
		if len(errs) == 0 || errs[0].ErrorCode != message.AccountSessionNotFoundError {
			t.Errorf("%s: errors = %+v, want %s", name, errs, message.AccountSessionNotFoundError)
		}
	}
}

// ログインできるセッションなら、本文の先頭の session_id でも、ヘッダ（MCP が本文の末尾に置くため）でも、続きまで読む。
func TestUploadCapped_LargeBodyWithValidSessionPasses(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	var got []byte
	server := newUploadCappedTestServer(t, gkillAPI, &got)

	first := uploadTestBody(sessionID, true, 1024)
	if res, errs := postUploadTest(t, server.URL, first, nil); res.StatusCode != http.StatusOK || !bytes.Equal(got, first) {
		t.Errorf("本文の先頭の session_id: status = %d, errors = %+v", res.StatusCode, errs)
	}

	got = nil
	last := uploadTestBody(sessionID, false, 1024)
	if res, errs := postUploadTest(t, server.URL, last, map[string]string{uploadSessionHeader: sessionID}); res.StatusCode != http.StatusOK || !bytes.Equal(got, last) {
		t.Errorf("ヘッダのセッション: status = %d, errors = %+v", res.StatusCode, errs)
	}
}

// ログインできても、全体の上限を超えれば 413。
func TestUploadCapped_OverTotalLimitReturns413(t *testing.T) {
	gkillAPI, _, sessionID := setupAuthCacheTest(t)
	var got []byte
	server := newUploadCappedTestServer(t, gkillAPI, &got)

	res, errs := postUploadTest(t, server.URL, uploadTestBody(sessionID, true, uploadTestLimit+1), nil)
	if res.StatusCode != http.StatusRequestEntityTooLarge || len(errs) == 0 || errs[0].ErrorCode != message.RequestBodyTooLargeError {
		t.Errorf("status = %d, errors = %+v, want 413", res.StatusCode, errs)
	}
	if got != nil {
		t.Error("上限超過なのにハンドラが呼ばれた")
	}
}

// 最上位のキーだけを見る。ファイル名の中の同じ文字列や、途中で切れた本文では見つからない。
func TestPeekTopLevelString(t *testing.T) {
	cases := map[string]string{
		`{"session_id":"abc","files":[]}`:                       "abc",
		`{"files":[{"session_id":"inner"}],"session_id":"top"}`: "top",
		`{"files":[{"session_id":"inner"}],"session_`:           "",
		`{"files":"aaaa`: "",
		`[]`:             "",
	}
	for input, want := range cases {
		if got := peekTopLevelString([]byte(input), "session_id"); got != want {
			t.Errorf("peekTopLevelString(%q) = %q, want %q", input, got, want)
		}
	}
}
