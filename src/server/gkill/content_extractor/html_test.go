package content_extractor

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/png"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
)

// 開いたときに見えている文だけを、1つの文を途中で分けずに取り出す。
func TestExtractHTML(t *testing.T) {
	for _, test := range []struct {
		name, html string
		want       []string // 出た行。空なら1つも出ない
	}{
		{"太字やリンクで文を分けない", `<p>今日は<b>カレー</b>を<a href="x">作りました</a>。</p><p>とても美味しい。</p>`, []string{"今日はカレーを作りました。", "とても美味しい。"}},
		{"改行と空白", "<p>一行目の文\n   の続き<br>二行目の文です</p>", []string{"一行目の文 の続き", "二行目の文です"}},
		{"閉じた details は summary だけ", `<details><summary>道具の使用結果</summary><p>長い記録の中身</p></details><p>本文の文です</p>`, []string{"道具の使用結果", "本文の文です"}},
		{"開いた details は全部", `<details open><summary>見出しの文です</summary><p>開いた中身の文</p></details>`, []string{"見出しの文です", "開いた中身の文"}},
		{"閉じた中の開いた details は出ない", `<details><summary>外側の見出し</summary><details open><summary>内側の見出し</summary>内側の中身</details></details>`, []string{"外側の見出し"}},
		{"開いた中の閉じた details", `<details open><summary>外側の見出し</summary><details><summary>内側の見出し</summary>内側の中身</details></details>`, []string{"外側の見出し", "内側の見出し"}},
		{"summary の無い閉じた details", `<details>見えない中身の文</details>`, nil},
		{"hidden", `<div hidden><p>隠した文です</p></div><p>見える文です</p>`, []string{"見える文です"}},
		{"表示しないタグと、題名・コメント", `<head><title>題名の文です</title><style>.a{color:red}</style></head><body><!-- コメントの文 --><script>const text = 1</script><noscript>無効な文です</noscript><template>ひな形の文</template>本文の文です</body>`, []string{"本文の文です"}},
		{"閉じ忘れたタグ", `<div><p>閉じ忘れた文です<div>次の文です`, []string{"閉じ忘れた文です", "次の文です"}},
		{"文字参照", `<p>A &amp; B の比較です</p>`, []string{"A & B の比較です"}},
		{"文が無い", `<div><img src="x"></div>`, nil},
	} {
		result := extractHTML(t, test.html)
		got := []string{}
		for _, text := range result.Texts {
			got = append(got, strings.Split(text.Content, "\n")...)
		}
		if !slices.Equal(got, test.want) {
			t.Errorf("%s: %q, want %q", test.name, got, test.want)
		}
		wantStatus := semantic_search.FileStatusOK
		if len(test.want) == 0 {
			wantStatus = semantic_search.FileStatusEmpty
		}
		if result.Status != wantStatus {
			t.Errorf("%s: status = %s (%s), want %s", test.name, result.Status, result.Reason, wantStatus)
		}
	}
}

// 長い本文は、ファイルの中と同じ長さに区切り、数の上限で止まる。
func TestExtractHTMLSplitsLongContents(t *testing.T) {
	document := strings.Builder{}
	for i := range 3 * DefaultLimits().MaxTexts {
		document.WriteString("<p>" + strings.Repeat("長い本文の文です。", 30) + strings.Repeat("あ", i%50) + strings.Repeat("い", i/50) + "</p>")
	}
	result := extractHTML(t, document.String())
	if len(result.Texts) != DefaultLimits().MaxTexts || result.Status != semantic_search.FileStatusPartial {
		t.Errorf("%d texts, status = %s", len(result.Texts), result.Status)
	}
	for _, text := range result.Texts {
		if n := len([]rune(text.Content)); n > chunkRunes {
			t.Fatalf("1つの区切りが %d 文字", n)
		}
	}
}

func extractHTML(t *testing.T, document string) *Result {
	t.Helper()
	result, err := ExtractHTML(document)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := result.Close(); err != nil {
			t.Error(err)
		}
	})
	return result
}

// pngDataURI は、一辺が size の画像を埋め込む形にする。
func pngDataURI(t *testing.T, size int) (uri string, content []byte) {
	t.Helper()
	buffer := bytes.Buffer{}
	if err := png.Encode(&buffer, image.NewGray(image.Rect(0, 0, size, size))); err != nil {
		t.Fatal(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()), buffer.Bytes()
}

// 埋め込まれた画像を取り出す。文と違い、閉じた details の中のものも使う。ほかの場所を指す画像は取りに行かない。
func TestExtractHTMLImages(t *testing.T) {
	a, contentA := pngDataURI(t, 8)
	b, contentB := pngDataURI(t, 16)
	keyA, keyB := semantic_search.KeyOfContent(contentA), semantic_search.KeyOfContent(contentB)
	for _, test := range []struct {
		name, html string
		want       []string
		wantTexts  int
		wantStatus semantic_search.FileStatus
	}{
		{"本文の画像", `<p>本文の文です</p><img src="` + a + `"><img src="` + b + `">`, []string{keyA, keyB}, 1, semantic_search.FileStatusOK},
		{"画像だけ", `<img src="` + a + `">`, []string{keyA}, 0, semantic_search.FileStatusOK},
		{"閉じた details の中", `<details><summary>画像の見出し</summary><p>見えない文です</p><img src="` + a + `"></details>`, []string{keyA}, 1, semantic_search.FileStatusOK},
		{"同じ画像は1つ", `<img src="` + a + `"><img src="` + a + `">`, []string{keyA}, 0, semantic_search.FileStatusOK},
		{"hidden と script の中", `<div hidden><img src="` + a + `"></div><script>"<img src='` + a + `'>"</script><img hidden src="` + b + `">`, nil, 0, semantic_search.FileStatusEmpty},
		{"ほかの場所の画像", `<img src="https://example.com/a.png"><img src="//example.com/a.png"><img src="file:///a.png"><img src="a.png"><img>`, nil, 0, semantic_search.FileStatusEmpty},
		{"SVG と画像でないもの", `<img src="data:image/svg+xml;base64,PHN2Zy8+"><img src="data:text/plain;base64,QQ==">`, nil, 0, semantic_search.FileStatusEmpty},
		{"読めない画像があっても文は使う", `<p>本文の文です</p><img src="data:image/png;base64,***">`, nil, 1, semantic_search.FileStatusPartial},
	} {
		result := extractHTML(t, test.html)
		var keys []string
		for _, image := range result.Images {
			keys = append(keys, image.Key)
			if jpeg, err := image.Load(t.Context()); err != nil || !bytes.HasPrefix(jpeg, []byte("\xff\xd8")) {
				t.Errorf("%s: 計算に渡す画像を作れない: %d バイト, %v", test.name, len(jpeg), err)
			}
		}
		if !slices.Equal(keys, test.want) || len(result.Texts) != test.wantTexts || result.Status != test.wantStatus {
			t.Errorf("%s: 画像 %d 枚 (want %d), 文 %d (want %d), status = %s (want %s)", test.name, len(keys), len(test.want), len(result.Texts), test.wantTexts, result.Status, test.wantStatus)
		}
	}
}

// 画像が上限より多くても、後ろにある文は取り出す。
func TestExtractHTMLKeepsTextsAfterTooManyImages(t *testing.T) {
	document := strings.Builder{}
	for i := range DefaultLimits().MaxImages + 1 {
		uri, _ := pngDataURI(t, i+1)
		document.WriteString(`<img src="` + uri + `">`)
	}
	document.WriteString("<p>最後の文です</p>")
	result := extractHTML(t, document.String())
	if len(result.Images) != DefaultLimits().MaxImages || len(result.Texts) != 1 || result.Status != semantic_search.FileStatusPartial {
		t.Errorf("画像 %d 枚, 文 %d, status = %s", len(result.Images), len(result.Texts), result.Status)
	}
}
