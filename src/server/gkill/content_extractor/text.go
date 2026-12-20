package content_extractor

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/saintfish/chardet"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
)

// chunkRunes は1つにまとめる文の長さの目安。短いほど場所が細かく分かり、長いほど前後の文脈が残る。
const chunkRunes = 400

// SearchableFileName は、意味で探す手がかりになるファイル名（拡張子を除く）を返す。手がかりにならなければ空。
//
// IMG_0001 や 2024-01-01 のような機械が付けた名前は、どの検索文にも少しずつ近くなって邪魔になる。
// 漢字・かなを2文字以上含むか、4文字以上の英単語が2つ以上あるものだけを使う。
func SearchableFileName(path string) string {
	base := filepath.Base(path)
	name := strings.TrimSpace(strings.NewReplacer("_", " ", "-", " ").Replace(strings.TrimSuffix(base, filepath.Ext(base))))
	japanese, words, letters := 0, 0, 0
	for _, r := range name + " " {
		if unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul) {
			japanese++
		}
		if r < utf8.RuneSelf && unicode.IsLetter(r) {
			letters++
			continue
		}
		if letters >= 4 {
			words++
		}
		letters = 0
	}
	if japanese >= 2 || words >= 2 {
		return name
	}
	return ""
}

// isSearchableText は、意味で探せる文か。数字と記号ばかりのもの（座標の列・罫線）は除く。
func isSearchableText(text string) bool {
	letters, others := 0, 0
	for _, r := range text {
		switch {
		case unicode.IsLetter(r):
			letters++
		case !unicode.IsSpace(r):
			others++
		}
	}
	return letters >= 4 && letters*4 >= others
}

// chunker は、細かい文（行・段落・セル）を chunkRunes 文字ほどずつにまとめる。
type chunker struct {
	w *walker
	// locatorOf は、まとまりの最初と最後の文の場所から、まとまりの場所を作る
	locatorOf func(first, last string) string
	buffer    strings.Builder
	runes     int
	first     string
	last      string
}

func (w *walker) chunker(locatorOf func(first, last string) string) *chunker {
	return &chunker{w: w, locatorOf: locatorOf}
}

// at は、始まりの場所だけを使う locatorOf。
func at(outer string) func(first, last string) string {
	return func(first, _ string) string { return joinLocator(outer, first) }
}

func (c *chunker) add(locator string, text string) error {
	text = strings.TrimSpace(strings.Map(func(r rune) rune {
		if r == utf8.RuneError || (unicode.IsControl(r) && r != '\n' && r != '\t') {
			return -1
		}
		return r
	}, text))
	if text == "" {
		return nil
	}
	n := utf8.RuneCountInString(text)
	if c.runes != 0 && c.runes+n > chunkRunes {
		if err := c.flush(); err != nil {
			return err
		}
	}
	for n > chunkRunes {
		head, rest := splitText(text)
		c.first, c.last = locator, locator
		c.buffer.WriteString(head)
		if err := c.flush(); err != nil {
			return err
		}
		// 毎回全部を数え直すと、長い段落では長さの2乗の時間がかかる
		text = strings.TrimLeftFunc(rest, unicode.IsSpace)
		n -= utf8.RuneCountInString(head) + utf8.RuneCountInString(rest[:len(rest)-len(text)])
	}
	if n == 0 {
		return nil
	}
	if c.runes == 0 {
		c.first = locator
	} else {
		c.buffer.WriteByte('\n')
	}
	c.last = locator
	c.buffer.WriteString(text)
	c.runes += n + 1
	return nil
}

func (c *chunker) flush() error {
	text := c.buffer.String()
	c.buffer.Reset()
	c.runes = 0
	if strings.TrimSpace(text) == "" {
		return nil
	}
	if !c.w.addText(c.locatorOf(c.first, c.last), text) {
		return errLimit
	}
	return nil
}

// splitText は、長い文を chunkRunes 文字以内の切れ目のよいところで2つに分ける。
func splitText(text string) (string, string) {
	end, best, count := len(text), 0, 0
	for i, r := range text {
		if count == chunkRunes {
			end = i
			break
		}
		count++
		if count > chunkRunes/2 && (strings.ContainsRune("。．！？!?\n", r) || (r == '.' && strings.HasPrefix(text[i+1:], " "))) {
			best = i + utf8.RuneLen(r)
		}
	}
	if best == 0 {
		best = end
	}
	return text[:best], text[best:]
}

func (w *walker) plainText(ctx context.Context, ext string, r io.ReaderAt, size int64, head []byte, locator string) error {
	if isBinary(head) {
		return errUnsupported
	}
	content, err := io.ReadAll(io.NewSectionReader(r, 0, min(size, w.limits.MaxPlainTextBytes)))
	if err != nil {
		return fmt.Errorf("error at read text: %w", err)
	}
	text, err := decodeText(content)
	if err != nil {
		return err
	}
	var cut error
	if size > w.limits.MaxPlainTextBytes {
		cut = errLimit
	}
	if ext == ".html" || ext == ".htm" || ext == ".xhtml" || ext == ".mht" {
		return errors.Join(w.html(text, locator), cut)
	}
	c := w.chunker(at(locator))
	line := 0
	for part := range strings.Lines(text) {
		line++
		if ctx.Err() != nil {
			return errors.Join(ctx.Err(), c.flush())
		}
		if err := c.add(fmt.Sprintf("line:%d", line), part); err != nil {
			return err
		}
	}
	return errors.Join(c.flush(), cut)
}

// html は、画面に出る文だけを取り出す。
func (w *walker) html(text string, locator string) error {
	c := w.chunker(func(string, string) string { return locator })
	tokens := html.NewTokenizer(strings.NewReader(text))
	hidden := 0
	for {
		switch tokens.Next() {
		case html.ErrorToken:
			return c.flush()
		case html.StartTagToken:
			if name, _ := tokens.TagName(); isHiddenTag(string(name)) {
				hidden++
			}
		case html.EndTagToken:
			if name, _ := tokens.TagName(); isHiddenTag(string(name)) && hidden > 0 {
				hidden--
			}
		case html.TextToken:
			if hidden == 0 {
				if err := c.add("", strings.Join(strings.Fields(string(tokens.Text())), " ")); err != nil {
					return err
				}
			}
		}
	}
}

func isHiddenTag(name string) bool {
	return name == "script" || name == "style" || name == "noscript" || name == "template"
}

func isBinary(head []byte) bool {
	if bytes.HasPrefix(head, []byte("\xff\xfe")) || bytes.HasPrefix(head, []byte("\xfe\xff")) {
		return false
	}
	return bytes.IndexByte(head, 0) >= 0
}

// decodeText は、文字コードを見分けて UTF-8 にする。文として読めなければ errUnsupported。
func decodeText(content []byte) (string, error) {
	if rest, ok := bytes.CutPrefix(content, []byte("\xef\xbb\xbf")); ok {
		content = rest
	}
	for prefix, order := range map[string]binary.ByteOrder{"\xff\xfe": binary.LittleEndian, "\xfe\xff": binary.BigEndian} {
		if rest, ok := bytes.CutPrefix(content, []byte(prefix)); ok {
			units := make([]uint16, len(rest)/2)
			for i := range units {
				units[i] = order.Uint16(rest[i*2:])
			}
			return string(utf16.Decode(units)), nil
		}
	}
	// 上限で切ったときに、最後の文字が途中で切れていることがある
	for i := 0; i < utf8.UTFMax && i < len(content); i++ {
		if utf8.Valid(content[:len(content)-i]) {
			if bytes.Contains(content, []byte("\x1b$")) {
				break // ISO-2022-JP は ASCII だけなので UTF-8 としても正しい
			}
			return string(content[:len(content)-i]), nil
		}
	}
	detected, err := chardet.NewTextDetector().DetectBest(content[:min(len(content), 64<<10)])
	if err != nil {
		return "", errUnsupported
	}
	encoding, _ := charset.Lookup(detected.Charset)
	if encoding == nil {
		return "", errUnsupported
	}
	decoded, err := encoding.NewDecoder().Bytes(content)
	if err != nil {
		return "", errUnsupported
	}
	text := string(decoded)
	if strings.Count(text, string(utf8.RuneError))*100 > utf8.RuneCountInString(text) {
		return "", errUnsupported
	}
	return text, nil
}

// joinWrappedLines は、紙面の幅で折り返された文をつなぐ（PDF の文は行ごとに切れている）。
func joinWrappedLines(text string) string {
	out := strings.Builder{}
	for part := range strings.Lines(strings.ReplaceAll(text, "\r\n", "\n")) {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if out.Len() != 0 {
			last, _ := utf8.DecodeLastRuneInString(out.String())
			first, _ := utf8.DecodeRuneInString(part)
			switch {
			case strings.ContainsRune("。．！？!?.:：", last):
				out.WriteByte('\n')
			case last < 0x2e80 || first < 0x2e80:
				out.WriteByte(' ')
			}
		}
		out.WriteString(part)
	}
	return out.String()
}
