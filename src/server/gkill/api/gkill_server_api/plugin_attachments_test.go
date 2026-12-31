package gkill_server_api

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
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

func (s semanticPluginServer) getAttachment(server *httptest.Server, cookies map[string]string, repName string, kyouID string, key string, thumb ...string) (*http.Response, []byte) {
	s.t.Helper()
	query := url.Values{"rep_name": {repName}, "kyou_id": {kyouID}, "key": {key}}
	for i := 0; i+1 < len(thumb); i += 2 {
		query.Set(thumb[i], thumb[i+1])
	}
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

// noisePNG は、縮まない模様の写真。大きさを決めて作れる。
func noisePNG(t *testing.T, width int, height int) []byte {
	t.Helper()
	img, random := image.NewNRGBA(image.Rect(0, 0, width, height)), rand.New(rand.NewPCG(1, 2))
	for i := 0; i+4 <= len(img.Pix); i += 4 {
		binary.LittleEndian.PutUint32(img.Pix[i:], random.Uint32())
		img.Pix[i+3] = 255
	}
	buffer := bytes.Buffer{}
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&buffer, img); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// TestHandlePluginAttachmentServeThumb は、thumb を付けると縮小した JPEG が届き、縮小できないときは
// 写真なら元のまま、動画なら 500 になることと、一時ファイルが残らないことを見る（/files/ と同じ決まり。ADR-0329）。
func TestHandlePluginAttachmentServeThumb(t *testing.T) {
	record := attachmentRecord()
	photo := noisePNG(t, 2000, 1000)
	if len(photo) <= reps.PluginAttachmentChunkBytes {
		t.Fatalf("分けて受け取る大きさになっていない: %d バイト", len(photo))
	}
	record.Attachments["photo"] = photo
	broken := record.Attachments["large"] // 先頭だけが PNG
	if ffmpeg, err := exec.LookPath("ffmpeg"); err == nil {
		path := filepath.Join(t.TempDir(), "movie.mp4")
		if out, err := exec.Command(ffmpeg, "-loglevel", "error", "-nostdin", "-f", "lavfi", "-i", "color=red:size=320x160:rate=10:duration=1", "-pix_fmt", "yuv420p", path).CombinedOutput(); err == nil {
			if record.Attachments["movie"], err = os.ReadFile(path); err != nil {
				t.Fatal(err)
			}
		} else {
			t.Logf("動画を作れない: %s", out)
		}
	}
	s := newSemanticPluginServer(t, record)
	server := httptest.NewServer(s.gkillAPI.wrapNoAuth(s.gkillAPI.HandlePluginAttachmentServe))
	t.Cleanup(server.Close)
	session := map[string]string{"gkill_session_id": s.sessionID}
	tempDir := t.TempDir()
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, tempDir)
	}

	for _, tc := range []struct {
		name, key     string
		thumb         []string
		width, height int    // 0 なら縮小されない
		original      []byte // 元のまま届くもの
		status        int
	}{
		{"収める", "photo", []string{"thumb", "100x100", "thumb_mode", "fit"}, 100, 50, nil, 200},
		{"切り抜く（デフォルト）", "photo", []string{"thumb", "100x100"}, 100, 100, nil, 200},
		{"大きすぎる指定", "photo", []string{"thumb", "2000x2000"}, 0, 0, photo, 200},
		{"未対応の合わせ方", "photo", []string{"thumb", "100x100", "thumb_mode", "stretch"}, 0, 0, photo, 200},
		{"写真に is_video", "photo", []string{"thumb", "100x100", "is_video", "true"}, 0, 0, photo, 200},
		{"読めない写真", "large", []string{"thumb", "100x100"}, 0, 0, broken, 200},
		{"写真でも動画でもない", "html", []string{"thumb", "100x100"}, 0, 0, record.Attachments["html"], 200},
		{"空", "empty", []string{"thumb", "100x100"}, 0, 0, []byte{}, 200},
		{"動画に is_video が無い", "video", []string{"thumb", "100x100"}, 0, 0, record.Attachments["video"], 200},
		{"読めない動画", "video", []string{"thumb", "100x100", "is_video", "true"}, 0, 0, []byte{}, 500},
		{"動画の1コマ", "movie", []string{"thumb", "100x100", "thumb_mode", "fit", "is_video", "true"}, 100, 50, nil, 200},
		{"無いキー", "unknown", []string{"thumb", "100x100"}, 0, 0, []byte{}, 404},
	} {
		if _, exist := record.Attachments[tc.key]; !exist && tc.status == 200 {
			t.Logf("%s: ffmpeg が無い環境なので飛ばす", tc.name)
			continue
		}
		response, body := s.getAttachment(server, session, semanticPluginRepName, record.ID, tc.key, tc.thumb...)
		if response.StatusCode != tc.status {
			t.Errorf("%s: status = %d, want %d", tc.name, response.StatusCode, tc.status)
			continue
		}
		if tc.width == 0 {
			if !bytes.Equal(body, tc.original) {
				t.Errorf("%s: %d バイト, want 元のままの %d バイト", tc.name, len(body), len(tc.original))
			}
			continue
		}
		config, format, err := image.DecodeConfig(bytes.NewReader(body))
		if err != nil || format != "jpeg" || response.Header.Get("Content-Type") != "image/jpeg" || config.Width != tc.width || config.Height != tc.height {
			t.Errorf("%s: %s %dx%d (%v), want jpeg %dx%d", tc.name, format, config.Width, config.Height, err, tc.width, tc.height)
		}
	}
	if left, err := filepath.Glob(filepath.Join(tempDir, "gkill_attachment_*")); err != nil || len(left) != 0 {
		t.Errorf("一時フォルダが残っている: %v (%v)", left, err)
	}
}

// TestGetPluginContentHTMLAttachments は、本文と一緒に添付の一覧が返り（覚えた本文からでも同じ）、本文はプラグインが書いたままなことを見る。
func TestGetPluginContentHTMLAttachments(t *testing.T) {
	record := attachmentRecord()
	s := newSemanticPluginServer(t, record)
	for _, step := range []string{"1回目", "覚えた本文"} {
		response := req_res.GetPluginContentHTMLResponse{}
		s.postOK("/api/get_plugin_content_html", map[string]any{"rep_name": semanticPluginRepName, "kyou_id": record.ID}, &response)
		if response.HTML != record.HTML || len(response.Attachments) != len(record.Attachments) {
			t.Errorf("%s: 本文 = %q 添付 = %d 個", step, response.HTML, len(response.Attachments))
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
	// 大きすぎる写真・動画・画像でないもの・一覧に無いものは、元のまま残る
	embedded := `<img src="data:image/png;base64,` + base64.StdEncoding.EncodeToString(record.Attachments["photo"]) + `" alt="a&#34;b">`
	want := strings.Replace(record.HTML, `<img data-gkill-attachment="photo" alt="a&quot;b">`, embedded, 1)
	if html := payload.PluginHTML[exportPluginHTMLKey(semanticPluginRepName, record.ID)]; len(warnings) != 0 || html != want {
		t.Errorf("警告 = %v 本文 = %q, want %q", warnings, html, want)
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
