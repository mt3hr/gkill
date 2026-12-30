package content_extractor

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/net/html"
	"golang.org/x/net/html/atom"
)

// ExtractHTML は、画面に表示する HTML（プラグインの本文）から、開いたときに見えている文を取り出す。
//
// どのプラグインの HTML にも同じ決まりを使い、class 名などは見ない。閉じている <details> は、見えている <summary> だけを使う。
// JavaScript で後から出す文と、画像の中の文は取り出せない。取り出し方を変えたら semantic_search.PluginExtractorVersion を上げる。
//
// ファイルとして保存された HTML は walker.html が読む（決まりが違うのは、変えると全部のファイルを調べ直すことになるため）。
func ExtractHTML(document string) *Result {
	w := &walker{limits: DefaultLimits(), result: &Result{}, seenTexts: map[string]struct{}{}}
	err := w.safely(func() error { return w.visibleText(document) })
	w.result.Status = w.status(context.Background(), err)
	if err != nil {
		w.result.Reason = err.Error()
	}
	return w.result
}

func (w *walker) visibleText(document string) error {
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
	var visit func(node *html.Node) error
	visit = func(node *html.Node) error {
		switch node.Type {
		case html.TextNode:
			line.WriteString(node.Data)
			return nil
		case html.ElementNode:
			if node.DataAtom == atom.Head || isHiddenTag(node.Data) || hasAttribute(node, "hidden") {
				return nil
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
		for child := range node.ChildNodes() {
			if isClosed && child.DataAtom != atom.Summary {
				continue
			}
			if err := visit(child); err != nil {
				return err
			}
			if isClosed {
				break // 見えるのは最初の <summary> だけ
			}
		}
		if !isInline {
			return endLine()
		}
		return nil
	}
	if err := visit(root); err != nil {
		return err
	}
	return c.flush()
}

func hasAttribute(node *html.Node, name string) bool {
	for _, attribute := range node.Attr {
		if attribute.Key == name {
			return true
		}
	}
	return false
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
