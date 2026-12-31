package sdk

import (
	"context"
	"errors"
	"fmt"
	"io"
)

// maxAttachmentChunkBytes は get_attachment の1応答に入れる大きさの上限。
// gkill は1応答（1行）を32MiB までしか読まないので、頼まれた大きさがこれを超えていても、ここで止める。
const maxAttachmentChunkBytes = 16 << 20

// ErrAttachmentNotFound は、記録にそのキーの添付が無いことを表す。Handler.OpenAttachment が返す。
var ErrAttachmentNotFound = errors.New("attachment is not found")

// Content は記録1件の本文。
type Content struct {
	// HTML は詳細ビューの HTML。添付は `<img data-gkill-attachment="キー" alt="…">` か
	// `<video data-gkill-attachment="キー" title="…">` と書く（chatview は Image.AttachmentKey から作る）。
	HTML string
	// Attachments は HTML が使う添付の一覧。
	Attachments []Attachment
}

// Attachment は本文に付いた写真・動画など1つの説明。
type Attachment struct {
	// Key はその記録の中で添付を見分ける文字列。同じ中身には、いつも同じキーを付ける。
	Key string `json:"key"`
	// Name は利用者に見せる名前（ファイル名など）。
	Name string `json:"name"`
	// MimeType は中身の形式（"image/jpeg" など）。画面に出せるのは png / jpeg / gif / webp と mp4 / webm / quicktime。
	MimeType string `json:"mime_type"`
	// SizeBytes は全体の大きさ。gkill は 256MiB を超えるものを配信しない（MaxAttachmentBytes）。
	SizeBytes int64 `json:"size_bytes"`
	// Folded は、本文の中で、利用者が開くまで見えない所にあるか。
	Folded bool `json:"folded,omitempty"`
}

// MaxAttachmentBytes は gkill が配信する添付1つの大きさの上限。
const MaxAttachmentBytes = 256 << 20

// AttachmentBody は開いた添付。
type AttachmentBody struct {
	// Body は中身。SDK が読んで閉じる。
	Body io.ReadCloser
	// SizeBytes は全体の大きさ。
	SizeBytes int64
}

// pluginAttachmentChunk は get_attachment の応答に入れる、添付の一部分。
type pluginAttachmentChunk struct {
	Data      []byte `json:"data"`
	SizeBytes int64  `json:"size_bytes"`
}

// readAttachmentChunk は添付を開き、頼まれた範囲だけを読む。
func readAttachmentChunk(ctx context.Context, h Handler, kyouID string, query pluginAttachmentQuery, cfg Config) (chunk *pluginAttachmentChunk, err error) {
	if query.Offset < 0 || query.Limit <= 0 {
		return nil, fmt.Errorf("invalid attachment range: offset=%d limit=%d", query.Offset, query.Limit)
	}
	attachment, err := h.OpenAttachment(ctx, kyouID, query.Key, cfg)
	if err != nil {
		return nil, err
	}
	defer func() { _ = attachment.Body.Close() }()

	chunk = &pluginAttachmentChunk{Data: []byte{}, SizeBytes: attachment.SizeBytes}
	want := min(query.Limit, maxAttachmentChunkBytes, attachment.SizeBytes-query.Offset)
	if want <= 0 {
		return chunk, nil
	}
	if seeker, ok := attachment.Body.(io.Seeker); ok {
		_, err = seeker.Seek(query.Offset, io.SeekStart)
	} else {
		_, err = io.CopyN(io.Discard, attachment.Body, query.Offset)
	}
	if err != nil {
		return nil, fmt.Errorf("error at skip attachment: %w", err)
	}
	chunk.Data = make([]byte, want)
	if _, err := io.ReadFull(attachment.Body, chunk.Data); err != nil {
		return nil, fmt.Errorf("error at read attachment: %w", err)
	}
	return chunk, nil
}
