package chatview

import (
	"strings"
	"testing"
)

const testPNG = "data:image/png;base64,iVBORw0KGgo="

func renderImages(b Block) string {
	b.Kind = KindImages
	html := Render(Message{Lang: "ja", Role: RoleHuman, Sender: "testuser", Body: []Block{b}})
	return html[strings.Index(html, "<body>"):]
}

func TestImagesWithoutSummaryAreVisible(t *testing.T) {
	html := renderImages(Block{Images: []Image{{DataURI: testPNG, Alt: `a"b`}}})
	if !strings.Contains(html, `src="`+testPNG+`"`) || !strings.Contains(html, `alt="a&#34;b"`) {
		t.Errorf("画像が出ていない:\n%s", html)
	}
	if strings.Contains(html, "<details>") {
		t.Errorf("Summary が無いのに折りたたんでいる:\n%s", html)
	}
}

func TestImagesWithSummaryAreFolded(t *testing.T) {
	html := renderImages(Block{Summary: "画像 <1>", Images: []Image{{DataURI: testPNG}}})
	open := strings.Index(html, "<details><summary>画像 &lt;1&gt;</summary>")
	img, end := strings.Index(html, "<img "), strings.Index(html, "</details>")
	if open < 0 || img < open || end < img {
		t.Errorf("画像が折りたたみの中に無い:\n%s", html)
	}
}

// 外部の URL・svg・属性を閉じる文字列は描かず、説明だけを出す。
func TestImagesRejectAnythingButEmbeddedImages(t *testing.T) {
	for _, uri := range []string{
		"", "https://example.com/a.png", "data:image/svg+xml;base64,AAAA", "data:text/html;base64,AAAA",
		`data:image/png;base64,AAAA" onerror="alert(1)`, "data:image/png;base64,AAAA\n",
	} {
		html := renderImages(Block{Images: []Image{{DataURI: uri, Alt: "sample.png"}}})
		if strings.Contains(html, "<img") || !strings.Contains(html, "sample.png") {
			t.Errorf("%q を描いている:\n%s", uri, html)
		}
	}
}

// 添付は、src を書かずにキーだけを書く。キーと名前は属性を閉じられないこと。動画に data: は使えない。
func TestAttachmentsAreWrittenAsKeys(t *testing.T) {
	attachment := []Image{{AttachmentKey: `a"b.jpg`, Alt: `c"d`, DataURI: testPNG}}
	html := renderImages(Block{Images: attachment})
	if !strings.Contains(html, `<img `) || !strings.Contains(html, `data-gkill-attachment="a&#34;b.jpg" alt="c&#34;d"`) || strings.Contains(html, "src=") {
		t.Errorf("画像の添付:\n%s", html)
	}
	html = Render(Message{Lang: "ja", Role: RoleHuman, Body: []Block{{Kind: KindVideos, Images: append(attachment, Image{DataURI: testPNG, Alt: "sample.png"})}}})
	if strings.Count(html, "<video ") != 1 || !strings.Contains(html, `data-gkill-attachment="a&#34;b.jpg" title="c&#34;d"`) || strings.Contains(html, "<img") {
		t.Errorf("動画の添付:\n%s", html[strings.Index(html, "<body>"):])
	}
}
