package mcp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// アップロードの要求には、本文の session_id をヘッダ X-Gkill-Session-ID にも載せること。
// この送り手は session_id を本文の末尾に置くので、載せないと gkill は大きい本文の先頭でログインを
// 確かめられず、32MB を超えるアップロードを断る（gkill_server_api/auth_middleware.go の readUploadBody）。
// ほかの要求には載せない。
func TestPostAddsSessionHeaderOnlyForUploads(t *testing.T) {
	seen := map[string]string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen[r.URL.Path] = r.Header.Get("X-Gkill-Session-ID")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"messages":[],"errors":[]}`))
	}))
	defer server.Close()
	client := NewGkillClient(ClientConfig{BaseURL: server.URL, UserID: "testuser", Locale: "ja"})

	for _, path := range []string{"/api/upload_files", "/api/get_kyous"} {
		if _, err := client.Post(context.Background(), path, jsonobj.Obj("files", []any{}, "session_id", "sid-test")); err != nil {
			t.Fatalf("%s: Post failed: %v", path, err)
		}
	}
	for _, path := range []string{"/api/upload_files"} {
		if seen[path] != "sid-test" {
			t.Errorf("%s の X-Gkill-Session-ID = %q, want sid-test", path, seen[path])
		}
	}
	if seen["/api/get_kyous"] != "" {
		t.Errorf("アップロード以外にセッションのヘッダを載せている: %q", seen["/api/get_kyous"])
	}
}
