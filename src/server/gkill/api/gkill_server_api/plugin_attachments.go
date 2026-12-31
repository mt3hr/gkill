package gkill_server_api

// プラグインの記録に付いた写真・動画（添付）の配信と、本文への埋め込み。
//
// 本文は sandbox の iframe で表示するので、本文の中の <img src="/…"> にはログインの Cookie が付かない（SameSite=Lax）。
// そこで本文には data-gkill-attachment="キー" とだけ書き、中身は iframe の外側の画面が HandlePluginAttachmentServe から取って渡す。
// 却下案（期限付きの URL・sandbox をゆるめる）は documents/adr/0328-plugin-attachments-over-stdio.md

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	nethtml "golang.org/x/net/html"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// pluginAttachmentAttribute は、本文の <img> / <video> が添付のキーを書く属性。
	// 画面（src/client/classes/plugin-attachment.ts）と SDK の chatview も同じ名前を使う。
	pluginAttachmentAttribute = "data-gkill-attachment"

	// maxPluginAttachmentBytes は配信する添付1つの大きさの上限。SDK の MaxAttachmentBytes と同じ値にする。
	// 画面は全部を受け取ってから表示するので、際限なく大きいものは渡さない。
	maxPluginAttachmentBytes = 256 << 20

	// 本文へ埋め込む画像の大きさの上限（1枚・1件の合計）。
	maxInlineAttachmentBytes      = 4 << 20
	maxTotalInlineAttachmentBytes = 8 << 20
)

// pluginAttachmentMimeType は中身の先頭から形式を決める。プラグインが申告した形式と拡張子は信用しない。
// 画面に出してよい画像・動画でなければ空文字。
func pluginAttachmentMimeType(head []byte) string {
	switch mimeType := http.DetectContentType(head); mimeType {
	case "image/png", "image/jpeg", "image/gif", "image/webp", "video/mp4", "video/webm":
		return mimeType
	}
	// http.DetectContentType は、対応するブランドが mp4 の ftyp しか動画とみなさない
	if len(head) >= 12 && string(head[4:8]) == "ftyp" {
		switch brand := string(head[8:12]); {
		case brand == "qt  ":
			return "video/quicktime"
		case strings.HasPrefix(brand, "iso"), strings.HasPrefix(brand, "M4V"), strings.HasPrefix(brand, "mp4"), brand == "avc1", brand == "dash":
			return "video/mp4"
		}
	}
	return ""
}

// readPluginAttachment は添付の全体を頭から順に読み、受け取るたびに write を呼ぶ。
// 最初の write より前に全体の大きさを確かめ、maxBytes を超えていれば errPluginAttachmentTooLarge を返す。
// 途中で大きさが変わったとき（取り込み元のファイルが置き換わったなど）は、つなぎ合わせずにエラーにする。
func readPluginAttachment(ctx context.Context, pluginRepo reps.PluginRepository, kyouID string, key string, maxBytes int64, write func(data []byte, sizeBytes int64) error) error {
	size, offset := int64(-1), int64(0)
	for size < 0 || offset < size {
		chunk, err := pluginRepo.GetAttachmentChunk(ctx, kyouID, key, offset)
		if err != nil {
			return err
		}
		if size < 0 {
			if size = chunk.SizeBytes; size > maxBytes {
				return errPluginAttachmentTooLarge
			}
		}
		read := int64(len(chunk.Data))
		if size < 0 || chunk.SizeBytes != size || offset+read > size || (read == 0 && offset < size) {
			return fmt.Errorf("plugin returned an inconsistent attachment chunk: offset=%d read=%d size=%d expected_size=%d", offset, read, chunk.SizeBytes, size)
		}
		if err := write(chunk.Data, size); err != nil {
			return err
		}
		offset += read
	}
	return nil
}

var errPluginAttachmentTooLarge = errors.New("plugin attachment is too large")

// HandlePluginAttachmentServe は、プラグインの記録に付いた写真・動画を配信します。
//
// GET /plugin_attachments/?rep_name=…&kyou_id=…&key=…（PathPrefixルート・wrapNoAuth）
// req_res は使わず、中身をそのまま返します。
//
// 認証はクッキー gkill_session_id だけで行います。無ければ403、期限切れなどセッションの問題なら401です。
// 共有IDでは読めません（共有ページにはプラグインの本文も出ないため）。
// 記録・添付が無ければ404、大きすぎれば413、プラグインが混んでいれば503、そのほかの失敗は500です。
// 途中で失敗したときは Content-Length より短いまま終えて接続を切り、欠けた中身を正常な応答に見せません。
//
// ?thumb=WxH（と thumb_mode・is_video）を付けると、/files/ と同じ決まりで縮小した JPEG を返します（writePluginAttachmentThumb）。
func (g *GkillServerAPI) HandlePluginAttachmentServe(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	sessionIDCookie, err := r.Cookie("gkill_session_id")
	if err != nil {
		w.WriteHeader(http.StatusForbidden)
		slog.Log(r.Context(), gkill_log.Warn, "plugin attachment serve denied: no session cookie", "error", fmt.Sprintf("%q", err))
		return
	}
	account, gkillError, err := g.getAccountFromSessionID(r.Context(), sessionIDCookie.Value, "")
	if account == nil || gkillError != nil || err != nil {
		status := http.StatusForbidden
		if gkillError != nil && message.HTTPStatusOf(gkillError.ErrorCode) == http.StatusUnauthorized {
			status = http.StatusUnauthorized
		}
		w.WriteHeader(status)
		slog.Log(r.Context(), gkill_log.Warn, "plugin attachment serve denied: invalid session", "error", fmt.Sprintf("%q", fmt.Sprint(err)))
		return
	}

	query := r.URL.Query()
	repName, kyouID, key := query.Get("rep_name"), query.Get("kyou_id"), query.Get("key")
	pluginManager := g.GkillDAOManager.GetPluginManager(account.UserID)
	if pluginManager == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	pluginRepo := pluginManager.GetPluginByRepName(r.Context(), repName)
	if pluginRepo == nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	started := false
	write := func(data []byte, sizeBytes int64) error {
		if !started {
			started = true
			header := w.Header()
			if mimeType := pluginAttachmentMimeType(data); mimeType != "" {
				header.Set("Content-Type", mimeType)
			} else {
				header.Set("Content-Type", "application/octet-stream")
				header.Set("Content-Disposition", "attachment")
			}
			header.Set("Content-Length", strconv.FormatInt(sizeBytes, 10))
			// 一覧をスクロールするたびに同じ写真を頼むので、しばらくブラウザに持たせる。利用者を切り替えたら使わせない
			header.Set("Cache-Control", "private, max-age=3600")
			header.Set("Vary", "Cookie")
		}
		_, err := w.Write(data)
		return err
	}
	if thumb, isThumb := reps.ParseThumbRequest(query); isThumb {
		err = writePluginAttachmentThumb(r.Context(), pluginRepo, kyouID, key, thumb, write)
	} else {
		err = readPluginAttachment(r.Context(), pluginRepo, kyouID, key, maxPluginAttachmentBytes, write)
	}
	if err == nil {
		return
	}
	if r.Context().Err() != nil {
		return // 画面が閉じられただけ
	}
	level, status := gkill_log.Warn, http.StatusInternalServerError
	switch {
	case errors.Is(err, reps.ErrPluginAttachmentNotFound):
		level, status = gkill_log.Debug, http.StatusNotFound
	case errors.Is(err, errPluginAttachmentTooLarge):
		status = http.StatusRequestEntityTooLarge
	case errors.Is(err, reps.ErrPluginBusy):
		status = http.StatusServiceUnavailable
	}
	slog.Log(r.Context(), level, "error at plugin attachment serve", "rep_name", fmt.Sprintf("%q", repName), "id", fmt.Sprintf("%q", kyouID), "started", started, "error", fmt.Sprintf("%q", err))
	if !started {
		w.WriteHeader(status)
	}
}

// writePluginAttachmentThumb は、添付を縮小した JPEG にして write へ渡す。write の使い方は readPluginAttachment と同じ。
//
// 縮小の手順と、できなかったときの動きは /files/ と同じ（documents/adr/0329-plugin-attachments-use-idf-thumbnails.md）:
// 写真は元のまま渡し、動画の静止画はエラーにする（写真のつもりの相手に、動画の本体を渡さない）。
// 写真・動画のどちらでもないものと、is_video の付け間違いは、元のまま渡す。
//
// 縮小は1つのファイルに対して行うので、中身は一時フォルダに受け取り、終わったら消す。縮小したものは保存しない。
func writePluginAttachmentThumb(ctx context.Context, pluginRepo reps.PluginRepository, kyouID string, key string, thumb reps.ThumbRequest, write func(data []byte, sizeBytes int64) error) error {
	dir, err := os.MkdirTemp("", "gkill_attachment_*")
	if err != nil {
		return fmt.Errorf("error at create temporary directory: %w", err)
	}
	defer func() {
		if err := os.RemoveAll(dir); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at remove temporary directory for plugin attachment", "error", fmt.Sprintf("%q", err))
		}
	}()

	source, thumbPath := filepath.Join(dir, "source"), filepath.Join(dir, "thumb.jpg")
	mimeType, err := savePluginAttachment(ctx, pluginRepo, kyouID, key, source)
	if err != nil {
		return err
	}
	kind := "image/"
	if thumb.IsVideo {
		kind = "video/"
	}
	if strings.HasPrefix(mimeType, kind) {
		err := thumb.WriteJPEG(ctx, source, thumbPath)
		if err == nil {
			return writeWholeFile(thumbPath, write)
		}
		if thumb.IsVideo || ctx.Err() != nil {
			return fmt.Errorf("error at make thumbnail of plugin attachment: %w", err)
		}
		slog.Log(ctx, gkill_log.Warn, "plugin attachment could not be downscaled, serving the original", "id", fmt.Sprintf("%q", kyouID), "error", fmt.Sprintf("%q", err))
	}
	return writeWholeFile(source, write)
}

// savePluginAttachment は、添付の中身を path に書き、中身から決めた形式を返す。
func savePluginAttachment(ctx context.Context, pluginRepo reps.PluginRepository, kyouID string, key string, path string) (mimeType string, err error) {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", fmt.Errorf("error at create temporary file: %w", err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	isHead := true
	err = readPluginAttachment(ctx, pluginRepo, kyouID, key, maxPluginAttachmentBytes, func(data []byte, _ int64) error {
		if isHead {
			mimeType, isHead = pluginAttachmentMimeType(data), false
		}
		_, err := file.Write(data)
		return err
	})
	return mimeType, err
}

// writeWholeFile は、path の中身を頭から順に write へ渡す。
func writeWholeFile(path string, write func(data []byte, sizeBytes int64) error) error {
	file, err := os.Open(path)
	if err != nil {
		return fmt.Errorf("error at open temporary file: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return fmt.Errorf("error at stat temporary file: %w", err)
	}
	buffer := make([]byte, min(info.Size(), 1<<20))
	for remain := info.Size(); ; {
		n, err := io.ReadFull(file, buffer[:min(remain, int64(len(buffer)))])
		if err != nil {
			return fmt.Errorf("error at read temporary file: %w", err)
		}
		if err := write(buffer[:n], info.Size()); err != nil {
			return err
		}
		if remain -= int64(n); remain <= 0 {
			return nil
		}
	}
}

// inlinePluginAttachments は、本文の <img data-gkill-attachment> に添付の画像を data: の URL で埋め込んだ HTML を返す。
//
// 出力したファイルだけで写真が見えるように、HTML 出力が使う。読めないもの・大きすぎるもの・画像でないものは
// 元のまま残す（画面では代わりの文になる）。<img> 以外は1バイトも変えない。
func inlinePluginAttachments(ctx context.Context, pluginRepo reps.PluginRepository, kyouID string, content reps.PluginContent) string {
	if len(content.Attachments) == 0 {
		return content.HTML
	}
	sizes := map[string]int64{}
	for _, attachment := range content.Attachments {
		sizes[attachment.Key] = attachment.SizeBytes
	}
	remain := int64(maxTotalInlineAttachmentBytes)
	dataURIOf := func(key string) string {
		limit := min(int64(maxInlineAttachmentBytes), remain)
		if size, isListed := sizes[key]; !isListed || size > limit {
			return ""
		}
		body := bytes.Buffer{}
		err := readPluginAttachment(ctx, pluginRepo, kyouID, key, limit, func(data []byte, _ int64) error {
			_, err := body.Write(data)
			return err
		})
		if err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at inline plugin attachment", "id", fmt.Sprintf("%q", kyouID), "error", fmt.Sprintf("%q", err))
			return ""
		}
		mimeType := pluginAttachmentMimeType(body.Bytes())
		if !strings.HasPrefix(mimeType, "image/") {
			return ""
		}
		remain -= int64(body.Len())
		return "data:" + mimeType + ";base64," + base64.StdEncoding.EncodeToString(body.Bytes())
	}

	out := strings.Builder{}
	tokenizer := nethtml.NewTokenizer(strings.NewReader(content.HTML))
	for {
		tokenType := tokenizer.Next()
		if tokenType == nethtml.ErrorToken {
			// 末尾の、閉じていないタグなどの残り
			out.Write(tokenizer.Raw())
			return out.String()
		}
		raw := string(tokenizer.Raw())
		if tokenType != nethtml.StartTagToken && tokenType != nethtml.SelfClosingTagToken {
			out.WriteString(raw)
			continue
		}
		token := tokenizer.Token()
		dataURI := ""
		if token.Data == "img" {
			for _, attribute := range token.Attr {
				if attribute.Key == pluginAttachmentAttribute {
					dataURI = dataURIOf(attribute.Val)
				}
			}
		}
		if dataURI == "" {
			out.WriteString(raw)
			continue
		}
		out.WriteString(`<img src="` + dataURI + `"`)
		for _, attribute := range token.Attr {
			if attribute.Key != pluginAttachmentAttribute && attribute.Key != "src" {
				out.WriteString(` ` + attribute.Key + `="` + html.EscapeString(attribute.Val) + `"`)
			}
		}
		out.WriteString(`>`)
	}
}
