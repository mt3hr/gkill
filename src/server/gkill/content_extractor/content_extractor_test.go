package content_extractor

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"golang.org/x/text/encoding/japanese"
)

// zipOf は、名前と中身を並べて ZIP を作る。
func zipOf(t *testing.T, pairs ...string) string {
	t.Helper()
	buffer := bytes.Buffer{}
	w := zip.NewWriter(&buffer)
	for i := 0; i < len(pairs); i += 2 {
		f, err := w.Create(pairs[i])
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.Write([]byte(pairs[i+1])); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

// pdfOf は、ページごとの文（英字だけ）から小さな PDF を作る。空のページは文字の無いページになる。
func pdfOf(pages ...string) string {
	objects := []string{"<</Type/Catalog/Pages 2 0 R>>", "", "<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>"}
	kids := ""
	for _, text := range pages {
		stream := ""
		if text != "" {
			stream = "BT /F1 12 Tf 40 700 Td (" + text + ") Tj ET"
		}
		kids += fmt.Sprintf("%d 0 R ", len(objects)+1)
		objects = append(objects,
			fmt.Sprintf("<</Type/Page/Parent 2 0 R/MediaBox[0 0 600 800]/Resources<</Font<</F1 3 0 R>>>>/Contents %d 0 R>>", len(objects)+2),
			fmt.Sprintf("<</Length %d>>stream\n%s\nendstream", len(stream), stream))
	}
	objects[1] = fmt.Sprintf("<</Type/Pages/Kids[%s]/Count %d>>", kids, len(pages))
	out := "%PDF-1.4\n"
	offsets := []int{}
	for i, object := range objects {
		offsets = append(offsets, len(out))
		out += fmt.Sprintf("%d 0 obj%s endobj\n", i+1, object)
	}
	xref := len(out)
	out += fmt.Sprintf("xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, offset := range offsets {
		out += fmt.Sprintf("%010d 00000 n \n", offset)
	}
	return out + fmt.Sprintf("trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF", len(objects)+1, xref)
}

func jpegOf(t *testing.T, c color.Color, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, c)
		}
	}
	buffer := bytes.Buffer{}
	if err := jpeg.Encode(&buffer, img, nil); err != nil {
		t.Fatal(err)
	}
	return buffer.String()
}

// extract は、ファイルを置いて調べ、「場所 → 文」と状態を返す。
func extract(t *testing.T, limits Limits, name string, content string) (map[string]string, *Result) {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(limits)
	t.Cleanup(func() {
		if err := e.Close(); err != nil {
			t.Error(err)
		}
	})
	kind := semantic_search.FileKindDocument
	if isImageName(name) {
		kind = semantic_search.FileKindImage
	}
	result, err := e.Extract(t.Context(), path, kind)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := result.Close(); err != nil {
			t.Error(err)
		}
	})
	texts := map[string]string{}
	for _, text := range result.Texts {
		texts[text.Locator] += text.Content
	}
	return texts, result
}

func wantText(t *testing.T, texts map[string]string, locator string, want string) {
	t.Helper()
	if !strings.Contains(texts[locator], want) {
		t.Errorf("%q = %q, want it to contain %q (all: %v)", locator, texts[locator], want, texts)
	}
}

const (
	docxBody = `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>会議の</w:t></w:r><w:r><w:t>議事録です</w:t></w:r></w:p></w:body></w:document>`
	pptxBody = `<p:sld xmlns:a="a"><a:p><a:r><a:t>来年の計画について</a:t></a:r></a:p></p:sld>`
)

func TestExtractDocuments(t *testing.T) {
	sjis, err := japanese.ShiftJIS.NewEncoder().String("今日は公園を散歩しました。桜がとてもきれいに咲いていました。")
	if err != nil {
		t.Fatal(err)
	}
	xlsx := zipOf(t,
		"xl/workbook.xml", `<workbook xmlns:r="r"><sheets><sheet name="家計簿" r:id="rId1"/></sheets></workbook>`,
		"xl/_rels/workbook.xml.rels", `<Relationships><Relationship Id="rId1" Target="worksheets/sheet1.xml"/></Relationships>`,
		"xl/sharedStrings.xml", `<sst><si><t>食費と日用品</t></si><si><t>スーパーで買い物</t></si></sst>`,
		"xl/worksheets/sheet1.xml", `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1"><v>1200</v></c></row><row><c r="A2" t="s"><v>1</v></c><c r="C2" t="inlineStr"><is><t>合計</t></is></c></row></sheetData></worksheet>`)
	for _, test := range []struct{ name, content, locator, want string }{
		{"memo.txt", "一行目の文です\n二行目の文です", "line:1", "二行目の文です"},
		{"旅行の計画.txt", "x", "file_name", "旅行の計画"},
		{"sjis.txt", sjis, "line:1", "桜がとてもきれい"},
		{"page.html", "<html><script>var hidden = 1</script><body><h1>見出しの文</h1></body></html>", "", "見出しの文"},
		{"a.docx", zipOf(t, "word/document.xml", docxBody), "paragraph:1", "会議の議事録です"},
		{"a.pptx", zipOf(t, "ppt/presentation.xml", "<p/>", "ppt/slides/slide2.xml", pptxBody), "slide:2", "来年の計画"},
		{"a.xlsx", xlsx, "sheet:家計簿!A1:C2", "食費と日用品 1200\nスーパーで買い物 合計"},
		{"a.zip", zipOf(t, "notes/memo.md", "ZIP の中のメモです"), "entry:notes/memo.md/line:1", "ZIP の中のメモです"},
		{"a.zip", zipOf(t, "inner.docx", zipOf(t, "word/document.xml", docxBody)), "entry:inner.docx/paragraph:1", "議事録"},
		{"a.zip", zipOf(t, "夏休みの宿題.bin", "\x00\x01"), "entry:夏休みの宿題.bin", "夏休みの宿題"},
		{"a.pdf", pdfOf("The first page talks about gardens", "The second page talks about trains"), "page:2", "talks about trains"},
	} {
		texts, result := extract(t, DefaultLimits(), test.name, test.content)
		wantText(t, texts, test.locator, test.want)
		if strings.Contains(fmt.Sprint(texts), "hidden") {
			t.Errorf("%s: script text was extracted: %v", test.name, texts)
		}
		if test.name != "旅行の計画.txt" && result.Status != semantic_search.FileStatusOK {
			t.Errorf("%s: status = %s (%s)", test.name, result.Status, result.Reason)
		}
	}
}

func TestExtractStatus(t *testing.T) {
	encrypted := []byte(zipOf(t, "secret.txt", "秘密の文です"))
	for _, signature := range []string{"PK\x03\x04", "PK\x01\x02"} {
		i := bytes.Index(encrypted, []byte(signature))
		encrypted[i+map[string]int{"PK\x03\x04": 6, "PK\x01\x02": 8}[signature]] |= 1
	}
	for _, test := range []struct {
		name, content string
		want          semantic_search.FileStatus
	}{
		{"empty.txt", "", semantic_search.FileStatusEmpty},
		{"numbers.csv", "1,2,3\n4,5,6", semantic_search.FileStatusEmpty},
		{"program.exe", "MZ\x00\x00\x01", semantic_search.FileStatusUnsupported},
		{"old.doc", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1\x00", semantic_search.FileStatusUnsupported},
		{"locked.docx", "\xd0\xcf\x11\xe0\xa1\xb1\x1a\xe1\x00", semantic_search.FileStatusEncrypted},
		{"locked.zip", string(encrypted), semantic_search.FileStatusEncrypted},
		{"broken.zip", "PK\x03\x04 this is not a zip", semantic_search.FileStatusBroken},
		{"broken.pdf", "%PDF-1.4 this is not a pdf", semantic_search.FileStatusBroken},
		{"broken.docx", zipOf(t, "word/document.xml", "<w:p><w:t"), semantic_search.FileStatusBroken},
	} {
		if _, result := extract(t, DefaultLimits(), test.name, test.content); result.Status != test.want {
			t.Errorf("%s: status = %s (%s), want %s", test.name, result.Status, result.Reason, test.want)
		}
	}
}

// 展開すると巨大になる ZIP・多すぎるファイル・深い入れ子で、上限を超えて読まない。
func TestExtractLimits(t *testing.T) {
	limits := DefaultLimits()
	limits.MaxEntryBytes, limits.MaxTotalBytes, limits.MaxEntries, limits.MaxTexts = 1000, 2500, 5, 3

	bomb := zipOf(t, "a.txt", strings.Repeat("あ", 5000), "b.txt", "小さいファイルの文です")
	texts, result := extract(t, limits, "bomb.zip", bomb)
	wantText(t, texts, "entry:b.txt/line:1", "小さいファイルの文です")
	if result.Status != semantic_search.FileStatusPartial {
		t.Errorf("bomb: status = %s", result.Status)
	}

	// 書いてある大きさが実際と違っても、展開しながら数えて止める
	liar := []byte(zipOf(t, "a.txt", strings.Repeat("a b c d ", 1000)))
	i := bytes.Index(liar, []byte("PK\x01\x02"))
	copy(liar[i+24:], []byte{10, 0, 0, 0})
	if _, result := extract(t, limits, "liar.zip", string(liar)); len(result.Texts) != 0 {
		t.Errorf("liar: %d texts were extracted", len(result.Texts))
	}

	many := []string{}
	for i := range 9 {
		many = append(many, fmt.Sprintf("%d.txt", i), fmt.Sprintf("%d 番目のファイルの文です", i))
	}
	if texts, result := extract(t, limits, "many.zip", zipOf(t, many...)); len(texts) != limits.MaxTexts || result.Status != semantic_search.FileStatusPartial {
		t.Errorf("many: %d texts, status = %s", len(texts), result.Status)
	}

	nested := zipOf(t, "deep.txt", "いちばん奥の文です")
	for i := range 3 {
		nested = zipOf(t, fmt.Sprintf("%d.zip", i), nested)
	}
	if texts, _ := extract(t, limits, "nested.zip", nested); len(texts) != 0 {
		t.Errorf("nested: %v", texts)
	}

	limits = DefaultLimits()
	limits.MaxPlainTextBytes = 100
	if texts, result := extract(t, limits, "long.txt", strings.Repeat("長い文です。", 100)); result.Status != semantic_search.FileStatusPartial || len(texts["line:1"]) > 100 {
		t.Errorf("long: status = %s, %d bytes", result.Status, len(texts["line:1"]))
	}

	limits.Timeout = time.Nanosecond
	if _, result := extract(t, limits, "slow.pdf", pdfOf("This page is never read because of the limit")); result.Status != semantic_search.FileStatusTimeout {
		t.Errorf("slow: status = %s (%s)", result.Status, result.Reason)
	}
}

// 段落が1つだけの巨大な文書でも、長さに比例した時間で終わる（前は長さの2乗で、1段落に何十分もかかった）。
func TestExtractLongParagraph(t *testing.T) {
	for _, paragraph := range []string{strings.Repeat("同じ文の繰り返し。", 2_000_000), strings.Repeat("1234567890 ", 2_000_000)} {
		w := &walker{limits: DefaultLimits(), result: &Result{}, seenTexts: map[string]struct{}{}}
		startedAt := time.Now()
		c := w.chunker(at(""))
		if err := errors.Join(c.add("line:1", paragraph), c.flush()); err != nil && !errors.Is(err, errLimit) {
			t.Fatal(err)
		}
		if elapsed := time.Since(startedAt); elapsed > 20*time.Second {
			t.Errorf("%d 文字の段落に %s かかった", len([]rune(paragraph)), elapsed)
		}
	}
}

// 切り分けた文をつなぐと、空白を除いて元の文に戻る。
func TestChunkerKeepsAllText(t *testing.T) {
	var paragraph strings.Builder
	for i := range 3000 {
		fmt.Fprintf(&paragraph, "%d番目の文です。  ", i)
	}
	w := &walker{limits: DefaultLimits(), result: &Result{}, seenTexts: map[string]struct{}{}}
	c := w.chunker(at(""))
	if err := errors.Join(c.add("line:1", paragraph.String()), c.flush()); err != nil {
		t.Fatal(err)
	}
	joined := ""
	for _, text := range w.result.Texts {
		joined += text.Content
		if n := len([]rune(text.Content)); n > chunkRunes {
			t.Errorf("%d 文字のまとまりができた", n)
		}
	}
	removeSpaces := func(s string) string { return strings.Join(strings.Fields(s), "") }
	if removeSpaces(joined) != removeSpaces(paragraph.String()) {
		t.Error("切り分けた文をつないでも、元の文に戻らない")
	}
}

// 一時ファイルを書けないときは、ファイルが破損しているとは言わない（そう覚えると、二度と調べられない）。
func TestExtractReportsTemporaryFailure(t *testing.T) {
	w := &walker{limits: DefaultLimits(), result: &Result{dir: filepath.Join(t.TempDir(), "なくなったフォルダー")}}
	if err := w.asTemporary(errors.New("読めない")); !errors.Is(err, ErrTemporary) {
		t.Errorf("一時的な失敗と分からない: %v", err)
	}
	w.result.dir = t.TempDir()
	if err := w.asTemporary(errors.New("読めない")); errors.Is(err, ErrTemporary) {
		t.Errorf("ファイルの側の失敗が、一時的な失敗になった: %v", err)
	}
	e := New(DefaultLimits())
	e.pdfErr = errors.New("メモリーが足りない")
	path := filepath.Join(t.TempDir(), "a.pdf")
	if err := os.WriteFile(path, []byte(pdfOf("This page has enough words to search")), 0o600); err != nil {
		t.Fatal(err)
	}
	if result, err := e.Extract(t.Context(), path, semantic_search.FileKindDocument); !errors.Is(err, ErrTemporary) {
		t.Errorf("PDF を読む部品が無いのに結果が返った: %+v %v", result, err)
	}
}

func TestExtractImages(t *testing.T) {
	red, blue := jpegOf(t, color.RGBA{R: 255, A: 255}, 2000, 1000), jpegOf(t, color.RGBA{B: 255, A: 255}, 20, 10)
	_, result := extract(t, DefaultLimits(), "IMG_0001.jpg", red)
	if len(result.Texts) != 0 || len(result.Images) != 1 || result.Images[0].Key != semantic_search.KeyOfContent([]byte(red)) {
		t.Fatalf("image: %+v", result)
	}
	content, err := result.Images[0].Load(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if config, _, err := image.DecodeConfig(bytes.NewReader(content)); err != nil || config.Width != imageSide || config.Height != imageSide/2 {
		t.Errorf("fitted image = %+v, %v", config, err)
	}

	// ZIP の中の画像は、場所の付いた画像になる。同じ絵は1枚にまとまる
	comic := zipOf(t, "01.jpg", red, "02.jpg", blue, "03.jpg", blue)
	_, result = extract(t, DefaultLimits(), "comic.cbz", comic)
	if len(result.Images) != 2 || result.Images[1].Locator != "entry:02.jpg" || result.Status != semantic_search.FileStatusOK {
		t.Errorf("cbz: %+v", result)
	}
	if _, err := result.Images[1].Load(t.Context()); err != nil {
		t.Error(err)
	}

	// 多いときは、先頭だけでなく全体から等間隔に選ぶ
	pages := []string{}
	for i := range 10 {
		pages = append(pages, fmt.Sprintf("%02d.jpg", i), jpegOf(t, color.Gray{Y: uint8(i * 20)}, 10, 10))
	}
	limits := DefaultLimits()
	limits.MaxImages = 2
	_, result = extract(t, limits, "long.cbz", zipOf(t, pages...))
	if len(result.Images) != 2 || result.Images[1].Locator != "entry:05.jpg" || result.Status != semantic_search.FileStatusPartial {
		t.Errorf("long cbz: %+v", result)
	}

	// 文字の無い PDF のページ（紙をスキャンしたもの）は、画像として調べる
	_, result = extract(t, DefaultLimits(), "scan.pdf", pdfOf("", "This page has enough letters to read"))
	if len(result.Images) != 1 || result.Images[0].Locator != "page:1" {
		t.Errorf("scanned pdf: %+v", result)
	}
}

// 画像は何枚か同時に縮めるので、同じファイルから取り出したものを同時に呼んでも、一時ファイルがぶつからない。
func TestLoadImagesConcurrently(t *testing.T) {
	pages := []string{}
	for i := range 12 {
		pages = append(pages, fmt.Sprintf("%02d.jpg", i), jpegOf(t, color.Gray{Y: uint8(i * 20)}, 10+i, 10))
	}
	_, result := extract(t, DefaultLimits(), "comic.cbz", zipOf(t, pages...))
	if len(result.Images) != 12 {
		t.Fatalf("images = %d", len(result.Images))
	}
	loads := sync.WaitGroup{}
	for i, picture := range result.Images {
		loads.Go(func() {
			content, err := picture.Load(t.Context())
			if err != nil {
				t.Errorf("%d: %v", i, err)
				return
			}
			if config, _, err := image.DecodeConfig(bytes.NewReader(content)); err != nil || config.Width != 10+i {
				t.Errorf("%d: 別の画像になった: %+v, %v", i, config, err)
			}
		})
	}
	loads.Wait()
}

// 動画の一部を取り出せなかったことを、上限に達しただけのときや、音の入っていない動画と見分ける。ffmpeg が無い環境では飛ばす。
func TestExtractVideoIncomplete(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	path := filepath.Join(t.TempDir(), "silent.mp4")
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "testsrc=duration=4:size=64x64:rate=10", path).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not make the video: %v: %s", err, out)
	}
	broken := filepath.Join(t.TempDir(), "broken.mp4")
	if err := os.WriteFile(broken, []byte("not a video"), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		path           string
		wantImages     int
		wantIncomplete bool
	}{
		"音の無い動画": {path, 2, false},
		"破損した動画": {broken, 0, true},
	} {
		result, err := New(DefaultLimits()).Extract(t.Context(), c.path, semantic_search.FileKindImage)
		if err != nil {
			t.Fatal(err)
		}
		if len(result.Images) != c.wantImages || result.IsIncomplete != c.wantIncomplete {
			t.Errorf("%s: %d images, IsIncomplete = %t (%s)", name, len(result.Images), result.IsIncomplete, result.Reason)
		}
		if err := result.Close(); err != nil {
			t.Error(err)
		}
	}
}

func TestExtractRemovesTemporaryFiles(t *testing.T) {
	temp := t.TempDir()
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, temp)
	}
	path := filepath.Join(t.TempDir(), "a.zip")
	if err := os.WriteFile(path, []byte(zipOf(t, "../../evil.jpg", "x", "メモの文.txt", "中身の文です")), 0o600); err != nil {
		t.Fatal(err)
	}
	e := New(DefaultLimits())
	result, err := e.Extract(t.Context(), path, semantic_search.FileKindDocument)
	if err != nil {
		t.Fatal(err)
	}
	if err := result.Close(); err != nil {
		t.Fatal(err)
	}
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := e.Extract(canceled, path, semantic_search.FileKindDocument); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: err = %v", err)
	}
	if left, err := os.ReadDir(temp); err != nil || len(left) != 0 {
		t.Errorf("temporary files are left: %v, %v", left, err)
	}
}

func TestSearchableFileName(t *testing.T) {
	for name, want := range map[string]string{
		"IMG_0001.jpg": "", "20240101_120000.png": "", "Screenshot_2024.png": "", "旅行の写真.jpg": "旅行の写真",
		"garden-party-plan.md": "garden party plan", "a1b2c3d4.pdf": "",
	} {
		if got := SearchableFileName(filepath.Join("dir", name)); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
}

// 音声は30秒ずつに区切り、無音の所は計算しない。ffmpeg が無い環境では飛ばす。
func TestExtractAudio(t *testing.T) {
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		t.Skip("ffmpeg is not installed")
	}
	path := filepath.Join(t.TempDir(), "recording.mp3")
	// 30秒の音のあとに40秒の無音
	if out, err := exec.Command(ffmpeg, "-v", "error", "-f", "lavfi", "-i", "sine=frequency=440:duration=30", "-af", "apad=pad_dur=40", path).CombinedOutput(); err != nil {
		t.Skipf("ffmpeg could not make the recording: %v: %s", err, out)
	}
	e := New(DefaultLimits())
	result, err := e.Extract(t.Context(), path, semantic_search.FileKindAudio)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := result.Close(); err != nil {
			t.Error(err)
		}
	}()
	if result.Status != semantic_search.FileStatusOK || len(result.Images) == 0 || len(result.Images) > 2 || !result.Images[0].IsAudio || result.Images[0].Locator != "time:0-30" {
		t.Fatalf("result = %+v", result)
	}
	if wav, err := result.Images[0].Load(t.Context()); err != nil || !bytes.HasPrefix(wav, []byte("RIFF")) {
		t.Errorf("wav = %d bytes, %v", len(wav), err)
	}
}
