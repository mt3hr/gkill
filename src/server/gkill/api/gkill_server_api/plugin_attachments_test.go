package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// testPNGHead は、中身が PNG だと判定される最小の並び。
const testPNGHead = "\x89PNG\r\n\x1a\n"

// attachmentRecord は、写真・大きな写真・動画・画像でないものを1つずつ持つ記録。
func attachmentRecord() semanticPluginRecord {
	return semanticPluginRecord{
		ID: "chat-1", DataType: semanticPluginDataType, UpdateTime: semanticTestNow,
		HTML: `<p>本文 &amp; <b>太字</b></p><img data-gkill-attachment="photo" alt="a&quot;b"><img data-gkill-attachment="large"><video data-gkill-attachment="video"></video><img data-gkill-attachment="html"><img data-gkill-attachment="unknown">`,
		Attachments: map[string][]byte{
			"photo": []byte(testPNGHead + "small"),
			"large": append([]byte(testPNGHead), bytes.Repeat([]byte("0123456789abcdef"), (reps.PluginAttachmentChunkBytes*2+16)/16)...),
			"video": []byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isomavc1"),
			"html":  []byte("<html><script>alert(1)</script></html>"),
			"empty": {},
		},
	}
}

func (s semanticPluginServer) getAttachment(server *httptest.Server, cookies map[string]string, repName string, kyouID string, key string) (*http.Response, []byte) {
	s.t.Helper()
	query := url.Values{"rep_name": {repName}, "kyou_id": {kyouID}, "key": {key}}
	request, err := http.NewRequest(http.MethodGet, server.URL+"/plugin_attachments/?"+query.Encode(), nil)
	if err != nil {
		s.t.Fatal(err)
	}
	for name, value := range cookies {
		request.AddCookie(&http.Cookie{Name: name, Value: value})
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		s.t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		s.t.Fatal(err)
	}
	return response, body
}

// TestHandlePluginAttachmentServe は、本物の手順で起動したプラグインから、分けて受け取った添付が元どおりに届くことと、
// 見せてはいけない相手・無いものを断ることを見る。
func TestHandlePluginAttachmentServe(t *testing.T) {
	record := attachmentRecord()
	s := newSemanticPluginServer(t, record)
	server := httptest.NewServer(withUserContentSecurityHeaders(s.gkillAPI.wrapNoAuth(s.gkillAPI.HandlePluginAttachmentServe)))
	t.Cleanup(server.Close)
	session := map[string]string{"gkill_session_id": s.sessionID}

	for key, wantType := range map[string]string{
		"photo": "image/png", "large": "image/png", "video": "video/mp4", "html": "application/octet-stream", "empty": "application/octet-stream",
	} {
		response, body := s.getAttachment(server, session, semanticPluginRepName, record.ID, key)
		if response.StatusCode != http.StatusOK || !bytes.Equal(body, record.Attachments[key]) || response.ContentLength != int64(len(record.Attachments[key])) {
			t.Errorf("%s: status = %d 大きさ = %d（Content-Length %d）, want %d", key, response.StatusCode, len(body), response.ContentLength, len(record.Attachments[key]))
		}
		header := response.Header
		if header.Get("Content-Type") != wantType || header.Get("X-Content-Type-Options") != "nosniff" || header.Get("Content-Security-Policy") != "sandbox" || !strings.HasPrefix(header.Get("Cache-Control"), "private") {
			t.Errorf("%s: ヘッダ = %v, want Content-Type %s", key, header, wantType)
		}
		// 画面に出す形式でないものは、開いても gkill のページとして動かないようにする
		if isDownload := header.Get("Content-Disposition") == "attachment"; isDownload != (wantType == "application/octet-stream") {
			t.Errorf("%s: ダウンロード扱い = %t", key, isDownload)
		}
	}

	for _, tc := range []struct {
		name                 string
		cookies              map[string]string
		repName, kyouID, key string
		want                 int
	}{
		{"Cookie が無い", nil, semanticPluginRepName, record.ID, "photo", http.StatusForbidden},
		{"共有 ID だけ", map[string]string{"gkill_shared_id": "shared"}, semanticPluginRepName, record.ID, "photo", http.StatusForbidden},
		{"無いセッション", map[string]string{"gkill_session_id": "expired"}, semanticPluginRepName, record.ID, "photo", http.StatusUnauthorized},
		{"無い記録先", session, "Unknown", record.ID, "photo", http.StatusNotFound},
		{"無い記録", session, semanticPluginRepName, "unknown", "photo", http.StatusNotFound},
		{"無いキー", session, semanticPluginRepName, record.ID, "unknown", http.StatusNotFound},
	} {
		response, body := s.getAttachment(server, tc.cookies, tc.repName, tc.kyouID, tc.key)
		if response.StatusCode != tc.want || len(body) != 0 {
			t.Errorf("%s: status = %d body = %d バイト, want %d で空", tc.name, response.StatusCode, len(body), tc.want)
		}
	}
}

// TestGetPluginContentHTMLAttachments は、本文と一緒に添付の一覧が返り（覚えた本文からでも同じ）、
// inline_attachments なら写真だけが本文に埋め込まれることを見る。
func TestGetPluginContentHTMLAttachments(t *testing.T) {
	record := attachmentRecord()
	s := newSemanticPluginServer(t, record)
	get := func(isInline bool) req_res.GetPluginContentHTMLResponse {
		t.Helper()
		response := req_res.GetPluginContentHTMLResponse{}
		s.postOK("/api/get_plugin_content_html", map[string]any{"rep_name": semanticPluginRepName, "kyou_id": record.ID, "inline_attachments": isInline}, &response)
		return response
	}
	embedded := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(record.Attachments["photo"]) + `" alt="a&#34;b">`
	want := strings.Replace(record.HTML, `<img data-gkill-attachment="photo" alt="a&quot;b">`, embedded, 1)
	for _, step := range []string{"1回目", "覚えた本文"} {
		if plain := get(false); plain.HTML != record.HTML || len(plain.Attachments) != len(record.Attachments) {
			t.Errorf("%s: 本文 = %q 添付 = %d 個", step, plain.HTML, len(plain.Attachments))
		}
		if inline := get(true); inline.HTML != want {
			t.Errorf("%s: 埋め込んだ本文 = %q, want %q", step, inline.HTML, want)
		}
	}
}

// TestExportPluginHTMLEmbedsImages は、出力したファイルの本文に写真が埋め込まれることを見る。
func TestExportPluginHTMLEmbedsImages(t *testing.T) {
	record := attachmentRecord()
	s := newSemanticPluginServer(t, record)
	payload := minimalExportPayload("attachments")
	payload.Kyous = []reps.Kyou{{ID: record.ID, RepName: semanticPluginRepName, DataType: semanticPluginDataType}}
	warnings := s.gkillAPI.collectExportPluginHTML(context.Background(), &req_res.ExportKyouHTMLRequest{LocaleName: "ja", IncludePluginContent: true}, "admin", payload)
	if html := payload.PluginHTML[exportPluginHTMLKey(semanticPluginRepName, record.ID)]; len(warnings) != 0 || strings.Count(html, "data:image/png;base64,") != 1 {
		t.Errorf("警告 = %v 本文 = %q", warnings, html)
	}
}

// fakeAttachmentRepository は、決めた順に部分を返す PluginRepository。
type fakeAttachmentRepository struct {
	reps.PluginRepository
	chunks []gkill_plugin.PluginAttachmentChunk
}

func (f *fakeAttachmentRepository) GetAttachmentChunk(context.Context, string, string, int64) (*gkill_plugin.PluginAttachmentChunk, error) {
	if len(f.chunks) == 0 {
		return nil, errors.New("the plugin stopped")
	}
	chunk := f.chunks[0]
	f.chunks = f.chunks[1:]
	return &chunk, nil
}

// TestReadPluginAttachmentRejectsBrokenChunks は、途中で失敗・変化した中身を、最後まで読めたことにしないのを見る。
func TestReadPluginAttachmentRejectsBrokenChunks(t *testing.T) {
	chunk := func(data string, size int64) gkill_plugin.PluginAttachmentChunk {
		return gkill_plugin.PluginAttachmentChunk{Data: []byte(data), SizeBytes: size}
	}
	for _, tc := range []struct {
		name   string
		chunks []gkill_plugin.PluginAttachmentChunk
		want   string // 空なら失敗
	}{
		{"最後まで読める", []gkill_plugin.PluginAttachmentChunk{chunk("abc", 5), chunk("de", 5)}, "abcde"},
		{"途中で止まる", []gkill_plugin.PluginAttachmentChunk{chunk("abc", 5)}, ""},
		{"途中で大きさが変わる", []gkill_plugin.PluginAttachmentChunk{chunk("abc", 5), chunk("defg", 7)}, ""},
		{"進まない", []gkill_plugin.PluginAttachmentChunk{chunk("abc", 5), chunk("", 5)}, ""},
		{"申告より長い", []gkill_plugin.PluginAttachmentChunk{chunk("abcdef", 5)}, ""},
		{"大きさが負", []gkill_plugin.PluginAttachmentChunk{chunk("", -1)}, ""},
		{"上限を超える", []gkill_plugin.PluginAttachmentChunk{chunk("abc", 11)}, ""},
	} {
		got := ""
		err := readPluginAttachment(t.Context(), &fakeAttachmentRepository{chunks: tc.chunks}, "chat-1", "photo", 10, func(data []byte, _ int64) error {
			got += string(data)
			return nil
		})
		if (err == nil) != (tc.want != "") || (err == nil && got != tc.want) {
			t.Errorf("%s: got = %q err = %v, want %q", tc.name, got, err, tc.want)
		}
	}
}

func TestPluginAttachmentMimeType(t *testing.T) {
	for head, want := range map[string]string{
		testPNGHead: "image/png", "\xff\xd8\xff\xe0": "image/jpeg", "GIF89a": "image/gif", "RIFF\x00\x00\x00\x00WEBPVP8 ": "image/webp",
		"\x00\x00\x00\x14ftypqt  \x00\x00\x00\x00": "video/quicktime", "\x00\x00\x00\x14ftypM4V \x00\x00\x00\x00": "video/mp4",
		"\x1aE\xdf\xa3": "video/webm", "\x00\x00\x00\x14ftypheic\x00\x00\x00\x00": "",
		`<svg xmlns="http://www.w3.org/2000/svg">`: "", "%PDF-1.7": "", "": "",
	} {
		if got := pluginAttachmentMimeType([]byte(head)); got != want {
			t.Errorf("%q: %q, want %q", head, got, want)
		}
	}
}
