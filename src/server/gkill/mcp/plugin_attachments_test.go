package mcp

import (
	"encoding/base64"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/mcp/jsonobj"
)

// attachmentsResponse は、写真・動画・大きな写真を1つずつ持つ記録の本文の応答。
func attachmentsResponse() *jsonobj.Object {
	return obj("errors", arr(), "messages", arr(), "html", "<p>本文</p>", "attachments", arr(
		obj("key", "a b.png", "name", "写真", "mime_type", "image/png", "size_bytes", 5),
		obj("key", "clip.mp4", "name", "clip.mp4", "mime_type", "video/mp4", "size_bytes", 5),
		obj("key", "huge.png", "mime_type", "image/png", "size_bytes", MaxIDFFileBytes+1),
	))
}

func TestGetPluginAttachment(t *testing.T) {
	run := func(key string, file *FileResponse) (*CallContext, *jsonobj.Object, error) {
		ctx := makeCtx(resolving(attachmentsResponse))
		clientOf(ctx).fetchFile = func(string, string) (*FileResponse, error) { return file, nil }
		payload, err := HandleReadToolCall(ctx, "gkill_get_plugin_attachment", obj("rep_name", "Rep & 1", "id", "post-1", "key", key))
		return ctx, payload, err
	}

	t.Run("写真は image ブロックで届き、テキスト表現に base64 を載せない", func(t *testing.T) {
		ctx, payload, err := run("a b.png", &FileResponse{Buffer: []byte("photo"), ContentType: "image/png"})
		expectNoError(t, err)
		// 要求ごとのセッションで取ること（HTTP で他人のセッションを使わない）
		expectFetchCalledWith(t, clientOf(ctx), "/plugin_attachments/?rep_name=Rep%20%26%201&kyou_id=post-1&key=a%20b.png", "sid-1")
		expectEqual(t, payload.Value("name"), "写真")
		result := (&Server{}).BuildToolResult("gkill_get_plugin_attachment", payload, false, nil)
		encoded := base64.StdEncoding.EncodeToString([]byte("photo"))
		if text := jsonobj.MarshalString(result); strings.Count(text, encoded) != 1 || !strings.Contains(text, `"type":"image"`) {
			t.Errorf("image ブロックの1回だけのはず: %s", text)
		}
	})

	t.Run("動画・大きすぎるもの・無いキーは、中身を取りに行く前に断る", func(t *testing.T) {
		for key, pattern := range map[string]string{
			"clip.mp4": `is a video`, "huge.png": `GKILL_MCP_MAX_FILE_BYTES`, "nope.png": `This entry has 3 attachment`,
		} {
			ctx, _, err := run(key, nil)
			expectErrorMatches(t, err, pattern)
			expectEqual(t, len(clientOf(ctx).fetchCalls), 0)
		}
	})

	t.Run("プラグインの申告と中身が違えば、中身で判断する", func(t *testing.T) {
		_, _, err := run("a b.png", &FileResponse{Buffer: []byte("video"), ContentType: "video/mp4"})
		expectErrorMatches(t, err, `is a video`)
		_, _, err = run("a b.png", &FileResponse{Buffer: make([]byte, MaxIDFFileBytes+1), ContentType: "image/png"})
		expectErrorMatches(t, err, `too large`)
	})
}

func TestInlinePluginContentsListsAttachments(t *testing.T) {
	inline := func(response *jsonobj.Object) *jsonobj.Object {
		payload := obj("kind", "plugin")
		InlinePluginContents(func(string, *jsonobj.Object) (*jsonobj.Object, error) { return response, nil },
			arr(obj("id", "post-1", "rep_name", "Rep", "payload", payload)), InlineOptions{})
		return payload
	}
	payload := inline(attachmentsResponse())
	expectEqual(t, payload.Value("content_attachment_count"), int64(3))
	expectEqual(t, jsonobj.MarshalString(arrAt(t, payload, "content_attachments")[0]), `{"key":"a b.png","name":"写真","mime_type":"image/png","size_bytes":5}`)

	many := []any{}
	for range maxListedPluginAttachments + 5 {
		many = append(many, obj("key", "a.png"))
	}
	payload = inline(obj("html", "", "attachments", many))
	expectEqual(t, payload.Value("content_attachment_count"), int64(maxListedPluginAttachments+5))
	expectEqual(t, len(arrAt(t, payload, "content_attachments")), maxListedPluginAttachments)

	// 添付の無い記録の応答は、欄ごと増やさない
	for _, response := range []*jsonobj.Object{obj("html", "x"), obj("html", "x", "attachments", nil), obj("html", "x", "attachments", arr())} {
		expectTrue(t, !inline(response).Defined("content_attachment_count"), "添付が無いのに数が付いている")
	}
}
