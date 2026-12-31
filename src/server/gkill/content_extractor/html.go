package content_extractor

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// attachmentAttribute は、本文の <img> が添付のキーを書く属性（gkill_server_api/plugin_attachments.go と同じ名前）。
const attachmentAttribute = "data-gkill-attachment"

// AttachmentLoader は、本文の添付の中身を受け取る。maxBytes を超えるものは、受け取らずに ErrAttachmentUnavailable を返す。
//
// 返すエラーで、写真だけを外すか、本文ごと後で試すかが決まる:
//   - ErrAttachmentUnavailable: 何度試しても受け取れない（無い・大きすぎる・画像ではない）。その写真だけを外す
//   - ErrTemporary: 後で試せば受け取れるかもしれない（混んでいる・通信できない）。本文ごと、次の実行で試す
//   - そのほか: 写真のせいかもしれないし、同時に動かしたせいかもしれない。その写真を外し、Result.IsIncomplete にする
type AttachmentLoader func(ctx context.Context, key string, maxBytes int64) ([]byte, error)

// ErrAttachmentUnavailable は、その添付を受け取れないこと（AttachmentLoader を参照）。
var ErrAttachmentUnavailable = errors.New("the attachment is not available")

// ExtractHTML は、画面に表示する HTML（プラグインの本文）から、開いたときに見えている文と、埋め込まれた画像を取り出す。使い終わったら Result.Close する。
//
// どのプラグインの HTML にも同じ決まりを使い、class 名などは見ない。閉じている <details> の文は、見えている <summary> だけを使う。
// 画像は、閉じている <details> の中のものも使う（見たくない画像を折りたたんでおいても、探せるようにするため）。
// 使うのは、data: で埋め込まれた画像と、添付の写真（<img data-gkill-attachment="キー">。中身は attachments で受け取る。nil なら使わない）だけで、
// https:// などの画像は取りに行かない（documents/adr/0135-search-images-embedded-in-plugin-contents.md）。
// 添付の大きさと数の上限は、ZIP の中の画像と同じ（documents/adr/0329-plugin-attachments-use-idf-thumbnails.md）。
//
// JavaScript で後から出すものは取り出せない。取り出し方を変えたら semantic_search.PluginExtractorVersion を上げる。
//
// ファイルとして保存された HTML は walker.html が読む（決まりが違うのは、変えると全部のファイルを調べ直すことになるため）。
//
// error を返すのは、一時フォルダを作れないなど、本文のせいではない失敗（ErrTemporary）と、ctx が終わったときだけ。
func ExtractHTML(ctx context.Context, document string, attachments AttachmentLoader) (*Result, error) {
	return extractHTMLWithin(ctx, DefaultLimits(), document, attachments)
}

func extractHTMLWithin(ctx context.Context, limits Limits, document string, attachments AttachmentLoader) (*Result, error) {
	w := &walker{limits: limits, result: &Result{}, seenTexts: map[string]struct{}{}, seenImages: map[string]struct{}{}, attachments: attachments, seenAttachments: map[string]struct{}{}}
	fileCtx, cancel := context.WithTimeout(ctx, limits.Timeout)
	defer cancel()
	err := w.safely(func() error { return w.visibleContents(fileCtx, document) })
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), w.result.Close())
	}
	if errors.Is(err, ErrTemporary) {
		return nil, errors.Join(err, w.result.Close())
	}
	w.result.Status = w.status(fileCtx, err)
	if err != nil {
		w.result.Reason = err.Error()
	}
	return w.result, nil
}

func (w *walker) visibleContents(ctx context.Context, document string) error {
	root, err := html.Parse(strings.NewReader(document))
	if err != nil {
		return fmt.Errorf("error at parse html: %w", err)
	}
	c := w.chunker(func(string, string) string { return "" })
	// line は、改行せずに続けて表示される文。<b> や <a> で細かく分かれていても、1つの文として区切る
	line := strings.Builder{}
	endLine := func() error {
		text := strings.Join(strings.Fields(line.String()), " ")
		line.Reset()
		return c.add("", text)
	}
	// imageLimit は、画像の数・大きさ・時間が上限に達したこと。文は最後まで取り出す
	var imageLimit error
	var visit func(node *html.Node, isFolded bool) error
	visit = func(node *html.Node, isFolded bool) error {
		switch node.Type {
		case html.TextNode:
			if !isFolded {
				line.WriteString(node.Data)
			}
			return nil
		case html.ElementNode:
			if node.DataAtom == atom.Head || isHiddenTag(node.Data) || hasAttribute(node, "hidden") {
				return nil
			}
			if node.DataAtom == atom.Img {
				var err error
				if key := attributeOf(node, attachmentAttribute); key != "" {
					err = w.attachedImage(ctx, key)
				} else {
					err = w.embeddedImage(attributeOf(node, "src"))
				}
				if errors.Is(err, errLimit) {
					imageLimit, err = err, nil
				}
				return err
			}
		case html.DocumentNode:
		default:
			return nil // コメントなど
		}
		isInline := node.Type == html.ElementNode && isInlineTag(node.DataAtom)
		if !isInline {
			if err := endLine(); err != nil {
				return err
			}
		}
		isClosed := node.DataAtom == atom.Details && !hasAttribute(node, "open")
		hasSummary := false
		for child := range node.ChildNodes() {
			// 閉じているとき、見えるのは最初の <summary> だけ
			isShownSummary := isClosed && !hasSummary && child.DataAtom == atom.Summary
			hasSummary = hasSummary || isShownSummary
			if err := visit(child, isFolded || (isClosed && !isShownSummary)); err != nil {
				return err
			}
			if isShownSummary {
				if err := endLine(); err != nil {
					return err
				}
			}
		}
		if !isInline {
			return endLine()
		}
		return nil
	}
	if err := visit(root, false); err != nil {
		return err
	}
	return errors.Join(c.flush(), imageLimit)
}

// embeddedImage は、data: で埋め込まれた画像を足す。ほかの場所を指す画像は、無いものとして飛ばす（通信もファイルの読み取りもしない）。
func (w *walker) embeddedImage(src string) error {
	header, encoded, _ := strings.Cut(strings.TrimSpace(src), ",")
	header = strings.ToLower(header)
	// SVG は、ほかのファイルを読み込む指示を書けるので使わない
	if !strings.HasPrefix(header, "data:image/") || !strings.HasSuffix(header, ";base64") || strings.HasPrefix(header, "data:image/svg") {
		return nil
	}
	content, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil || len(content) == 0 {
		w.skipped = errors.Join(w.skipped, errors.New("an embedded image is broken"))
		return nil
	}
	return w.addHTMLImage(content)
}

// attachedImage は、添付の写真を受け取って足す。受け取れなかった写真は外し、文とほかの写真は使う。
func (w *walker) attachedImage(ctx context.Context, key string) error {
	if _, isSeen := w.seenAttachments[key]; isSeen || w.attachments == nil {
		return nil
	}
	// 受け取る前に確かめる（受け取ってから捨てるのは、大きいほど無駄になる）
	if len(w.result.Images) >= w.limits.MaxImages || w.readBytes >= w.limits.MaxTotalBytes || ctx.Err() != nil {
		return errLimit
	}
	w.seenAttachments[key] = struct{}{}
	limit := min(w.limits.MaxEntryBytes, w.limits.MaxTotalBytes-w.readBytes)
	content, err := w.attachments(ctx, key, limit)
	w.readBytes += int64(len(content))
	if err == nil && (len(content) == 0 || int64(len(content)) > limit) {
		err = ErrAttachmentUnavailable
	}
	if err == nil {
		return w.addHTMLImage(content)
	}
	if ctx.Err() != nil {
		// この記録に使う時間を超えた。同時に動かしたせいかもしれない
		w.result.IsIncomplete = true
		return errLimit
	}
	if errors.Is(err, ErrTemporary) {
		return err
	}
	w.result.IsIncomplete = w.result.IsIncomplete || !errors.Is(err, ErrAttachmentUnavailable)
	w.skipped = errors.Join(w.skipped, fmt.Errorf("an attached image could not be received: %w", err))
	return nil
}

func (w *walker) addHTMLImage(content []byte) error {
	if w.result.dir == "" {
		dir, err := os.MkdirTemp("", "gkill_semantic_*")
		if err != nil {
			return fmt.Errorf("%w: error at create temporary directory: %w", ErrTemporary, err)
		}
		w.result.dir = dir
	}
	return w.addImageContent("", content)
}

func hasAttribute(node *html.Node, name string) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return true
		}
	}
	return false
}

func attributeOf(node *html.Node, name string) string {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return attribute.Val
		}
	}
	return ""
}

// isInlineTag は、前後の文と同じ行に続けて表示されるタグか。
func isInlineTag(tag atom.Atom) bool {
	switch tag {
	case atom.A, atom.Abbr, atom.B, atom.Bdi, atom.Bdo, atom.Cite, atom.Code, atom.Data, atom.Del, atom.Dfn, atom.Em, atom.Font,
		atom.I, atom.Ins, atom.Kbd, atom.Label, atom.Mark, atom.Q, atom.S, atom.Samp, atom.Small, atom.Span, atom.Strong,
		atom.Sub, atom.Sup, atom.Time, atom.U, atom.Var, atom.Wbr:
		return true
	}
	return false
}
