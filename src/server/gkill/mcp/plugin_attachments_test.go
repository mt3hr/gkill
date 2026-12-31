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
			"clip.mp4": `is a video`, "huge.png": `too large`, "nope.png": `This entry has 3 attachment`,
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

// 縮小の決まりは gkill_get_idf_file と同じ。縮小できなかったときは、元の写真が届いたことと直し方が分かるようにする。
func TestGetPluginAttachmentThumb(t *testing.T) {
	run := func(args *jsonobj.Object, file *FileResponse, fetchErr error) (*CallContext, *jsonobj.Object, error) {
		ctx := makeCtx(resolving(attachmentsResponse))
		clientOf(ctx).fetchFile = func(string, string) (*FileResponse, error) { return file, fetchErr }
		args.Set("rep_name", "Rep")
		args.Set("id", "post-1")
		payload, err := HandleReadToolCall(ctx, "gkill_get_plugin_attachment", args)
		return ctx, payload, err
	}
	thumb := &FileResponse{Buffer: []byte("small jpeg"), ContentType: "image/jpeg"}

	t.Run("大きな写真と動画の1コマを受け取れる", func(t *testing.T) {
		ctx, payload, err := run(obj("key", "huge.png", "thumb", "1024x1024"), thumb, nil)
		expectNoError(t, err)
		expectFetchCalledWith(t, clientOf(ctx), "/plugin_attachments/?rep_name=Rep&kyou_id=post-1&key=huge.png&thumb=1024x1024&thumb_mode=fit", "sid-1")
		expectEqual(t, payload.Value("thumb"), "1024x1024")
		expectEqual(t, payload.Value("thumb_mode"), "fit")

		// 古いツール一覧を持つ相手は、真偽値を文字列で送ってくる
		ctx, payload, err = run(obj("key", "clip.mp4", "thumb", "400x400", "thumb_mode", "crop", "is_video", "true"), thumb, nil)
		expectNoError(t, err)
		expectFetchCalledWith(t, clientOf(ctx), "/plugin_attachments/?rep_name=Rep&kyou_id=post-1&key=clip.mp4&is_video=true&thumb=400x400&thumb_mode=crop", "sid-1")
		expectEqual(t, payload.Value("is_image"), true)
	})

	t.Run("縮小できず元の写真が届いたら、縮小したことにしない", func(t *testing.T) {
		_, payload, err := run(obj("key", "a b.png", "thumb", "1024x1024"), &FileResponse{Buffer: []byte("photo"), ContentType: "image/jpeg"}, nil)
		expectNoError(t, err)
		expectTrue(t, !payload.Defined("thumb"), "元の写真なのに thumb が付いている")

		_, _, err = run(obj("key", "huge.png", "thumb", "1024x1024"), &FileResponse{Buffer: make([]byte, MaxIDFFileBytes+1), ContentType: "image/png"}, nil)
		expectErrorMatches(t, err, `could not downscale it.*install_tools`)
	})

	t.Run("動画から1コマを取れなければ、理由と直し方を伝える", func(t *testing.T) {
		failure := func(status int) error { return NewGkillApiError("HTTP", obj("status", status)) }
		_, _, err := run(obj("key", "clip.mp4", "thumb", "400x400", "is_video", true), nil, failure(500))
		expectErrorMatches(t, err, `No still frame.*ffmpeg.*install_tools`)
		_, _, err = run(obj("key", "clip.mp4", "thumb", "400x400", "is_video", true), nil, failure(404))
		expectErrorMatches(t, err, `^HTTP$`)
	})

	t.Run("縮小を頼まなければ、頼み方を伝える", func(t *testing.T) {
		_, _, err := run(obj("key", "huge.png"), nil, nil)
		expectErrorMatches(t, err, `Retry with thumb`)
		// is_video を付け忘れると、動画の本体が届いてしまう
		ctx, _, err := run(obj("key", "clip.mp4", "thumb", "400x400"), nil, nil)
		expectErrorMatches(t, err, `is_video:true`)
		expectEqual(t, len(clientOf(ctx).fetchCalls), 0)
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
