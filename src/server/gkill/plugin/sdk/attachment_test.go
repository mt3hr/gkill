package sdk

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
)

// attachmentHandler は、キー photo の添付を1つ持つハンドラ。isSeekable なら途中から読める Body を返す。
func attachmentHandler(body string, isSeekable bool, closed *int) Handler {
	return Handler{
		GetContentHTML: func(context.Context, string, Config) (string, error) { return "使われない", nil },
		GetContent: func(context.Context, string, Config) (Content, error) {
			return Content{HTML: "<p>本文</p>", Attachments: []Attachment{{Key: "photo", Name: "a.jpg", MimeType: "image/jpeg", SizeBytes: int64(len(body)), Folded: true}}}, nil
		},
		OpenAttachment: func(_ context.Context, _ string, key string, _ Config) (AttachmentBody, error) {
			if key != "photo" {
				return AttachmentBody{}, ErrAttachmentNotFound
			}
			return AttachmentBody{Body: newTestBody(body, isSeekable, closed), SizeBytes: int64(len(body))}, nil
		},
	}
}

type testBody struct {
	io.Reader
	closed *int
}

func (b testBody) Close() error { *b.closed++; return nil }

type seekableTestBody struct {
	testBody
	io.Seeker
}

func newTestBody(body string, isSeekable bool, closed *int) io.ReadCloser {
	reader := bytes.NewReader([]byte(body))
	if isSeekable {
		return seekableTestBody{testBody{reader, closed}, reader}
	}
	return testBody{reader, closed}
}

func TestRunLoop_GetContentReturnsAttachments(t *testing.T) {
	resp := runLoopOnce(t, attachmentHandler("0123456789", false, new(int)), pluginRequest{ID: "req-1", Command: "get_content_html", KyouID: "kyou-1"})
	if resp.HTML != "<p>本文</p>" || len(resp.Attachments) != 1 || resp.Attachments[0].Key != "photo" || !resp.Attachments[0].Folded {
		t.Errorf("resp = %+v", resp)
	}
}

func TestRunLoop_GetAttachmentReadsRange(t *testing.T) {
	const body = "0123456789"
	for _, tc := range []struct {
		name          string
		body          string
		offset, limit int64
		want          string
	}{
		{"先頭", body, 0, 4, "0123"},
		{"途中", body, 4, 4, "4567"},
		{"末尾の端数", body, 8, 4, "89"},
		{"ちょうど終わり", body, 10, 4, ""},
		{"終わりより後ろ", body, 11, 4, ""},
		{"空のファイル", "", 0, 4, ""},
	} {
		for _, isSeekable := range []bool{true, false} {
			closed := 0
			resp := runLoopOnce(t, attachmentHandler(tc.body, isSeekable, &closed), pluginRequest{
				ID: "req-1", Command: "get_attachment", KyouID: "kyou-1",
				AttachmentQuery: &pluginAttachmentQuery{Key: "photo", Offset: tc.offset, Limit: tc.limit},
			})
			if len(resp.Errors) != 0 || resp.Attachment == nil || string(resp.Attachment.Data) != tc.want || resp.Attachment.SizeBytes != int64(len(tc.body)) {
				t.Errorf("%s (seekable=%t): %+v %v", tc.name, isSeekable, resp.Attachment, resp.Errors)
			}
			if closed != 1 {
				t.Errorf("%s (seekable=%t): 閉じた回数 = %d, want 1", tc.name, isSeekable, closed)
			}
		}
	}
}

// 1応答の上限より大きく頼まれても、上限で止めること（超えると gkill がその行を読めない）。
func TestRunLoop_GetAttachmentClampsLimit(t *testing.T) {
	resp := runLoopOnce(t, attachmentHandler(strings.Repeat("a", maxAttachmentChunkBytes+1), false, new(int)), pluginRequest{
		ID: "req-1", Command: "get_attachment", AttachmentQuery: &pluginAttachmentQuery{Key: "photo", Limit: 1 << 40},
	})
	if resp.Attachment == nil || len(resp.Attachment.Data) != maxAttachmentChunkBytes {
		t.Fatalf("上限で止まっていない: %v", resp.Errors)
	}
}

func TestRunLoop_GetAttachmentFailures(t *testing.T) {
	handler := attachmentHandler("0123456789", false, new(int))
	lying := handler
	lying.OpenAttachment = func(context.Context, string, string, Config) (AttachmentBody, error) {
		return AttachmentBody{Body: newTestBody("短い", false, new(int)), SizeBytes: 100}, nil
	}
	for _, tc := range []struct {
		name      string
		handler   Handler
		query     *pluginAttachmentQuery
		wantError bool // false なら、エラーは無く添付も無い（見つからない）
	}{
		{"未対応のプラグイン", Handler{}, &pluginAttachmentQuery{Key: "photo", Limit: 1}, true},
		{"条件が無い", handler, nil, true},
		{"範囲が負", handler, &pluginAttachmentQuery{Key: "photo", Offset: -1, Limit: 1}, true},
		{"大きさが0", handler, &pluginAttachmentQuery{Key: "photo"}, true},
		{"中身が申告より短い", lying, &pluginAttachmentQuery{Key: "photo", Limit: 100}, true},
		{"一覧に無いキー", handler, &pluginAttachmentQuery{Key: "../secret", Limit: 1}, false},
	} {
		resp := runLoopOnce(t, tc.handler, pluginRequest{ID: "req-1", Command: "get_attachment", AttachmentQuery: tc.query})
		if resp.Attachment != nil || (len(resp.Errors) != 0) != tc.wantError {
			t.Errorf("%s: attachment = %v errors = %v, want エラー = %t", tc.name, resp.Attachment, resp.Errors, tc.wantError)
		}
	}
}
