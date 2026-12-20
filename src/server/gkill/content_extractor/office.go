package content_extractor

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"maps"
	"path"
	"slices"
	"strconv"
	"strings"
)

// Word・Excel・PowerPoint（2007 以降の形）は、XML を集めた ZIP。Office 本体は要らない。

// xmlTexts は XML を読み、文を unit の要素（段落など）ごとに渡す。
func xmlTexts(content []byte, unit string, texts string, use func(text string) error) error {
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = false
	text := strings.Builder{}
	inText := 0
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("error at read xml: %w", err)
		}
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case texts:
				inText++
			case "tab", "br", "cr":
				text.WriteByte(' ')
			}
		case xml.EndElement:
			switch token.Name.Local {
			case texts:
				inText--
			case unit:
				if err := use(text.String()); err != nil {
					return err
				}
				text.Reset()
			}
		case xml.CharData:
			if inText > 0 {
				text.Write(token)
			}
		}
	}
}

func (w *walker) docx(ctx context.Context, files map[string]*zip.File, locator string) error {
	c := w.chunker(at(locator))
	paragraph := 0
	for _, part := range []string{"word/document.xml", "word/footnotes.xml", "word/endnotes.xml", "word/comments.xml"} {
		if files[part] == nil || ctx.Err() != nil {
			continue
		}
		content, err := w.readEntry(files[part])
		if err != nil {
			return err
		}
		if err := xmlTexts(content, "p", "t", func(text string) error {
			paragraph++
			return c.add(fmt.Sprintf("paragraph:%d", paragraph), text)
		}); err != nil {
			return errors.Join(err, c.flush())
		}
	}
	return errors.Join(ctx.Err(), c.flush())
}

func (w *walker) pptx(ctx context.Context, files map[string]*zip.File, locator string) error {
	for _, kind := range []struct{ prefix, name string }{{"ppt/slides/slide", "slide"}, {"ppt/notesSlides/notesSlide", "notes"}} {
		for _, number := range numberedParts(files, kind.prefix) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			content, err := w.readEntry(files[fmt.Sprintf("%s%d.xml", kind.prefix, number)])
			if err != nil {
				return err
			}
			place := fmt.Sprintf("%s:%d", kind.name, number)
			c := w.chunker(func(string, string) string { return joinLocator(locator, place) })
			if err := xmlTexts(content, "p", "t", func(text string) error { return c.add("", text) }); err != nil {
				return errors.Join(err, c.flush())
			}
			if err := c.flush(); err != nil {
				return err
			}
		}
	}
	return nil
}

// numberedParts は prefix の後ろに番号の付いた XML の、番号を小さい順に返す。
func numberedParts(files map[string]*zip.File, prefix string) []int {
	numbers := []int{}
	for name := range files {
		if rest, ok := strings.CutPrefix(name, prefix); ok {
			if number, err := strconv.Atoi(strings.TrimSuffix(rest, ".xml")); err == nil && strings.HasSuffix(rest, ".xml") {
				numbers = append(numbers, number)
			}
		}
	}
	slices.Sort(numbers)
	return numbers
}

func (w *walker) xlsx(ctx context.Context, files map[string]*zip.File, locator string) error {
	shared := []string{}
	if file := files["xl/sharedStrings.xml"]; file != nil {
		content, err := w.readEntry(file)
		if err != nil {
			return err
		}
		if err := xmlTexts(content, "si", "t", func(text string) error { shared = append(shared, text); return nil }); err != nil {
			return err
		}
	}
	names, err := w.sheetNames(files)
	if err != nil {
		return err
	}
	for _, part := range slices.SortedFunc(maps.Keys(names), func(a, b string) int {
		return cmp.Or(cmp.Compare(len(a), len(b)), cmp.Compare(a, b))
	}) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		content, err := w.readEntry(files[part])
		if err != nil {
			return err
		}
		if err := w.sheet(content, shared, joinLocator(locator, "sheet:"+names[part])); err != nil {
			return err
		}
	}
	return nil
}

// sheetNames は「シートの XML の場所 → シートの名前」を返す。
func (w *walker) sheetNames(files map[string]*zip.File) (map[string]string, error) {
	names := map[string]string{}
	for _, number := range numberedParts(files, "xl/worksheets/sheet") {
		names[fmt.Sprintf("xl/worksheets/sheet%d.xml", number)] = strconv.Itoa(number)
	}
	relations := files["xl/_rels/workbook.xml.rels"]
	if relations == nil {
		return names, nil
	}
	targets := map[string]string{}
	if err := w.attributes(relations, "Relationship", func(a map[string]string) { targets[a["Id"]] = a["Target"] }); err != nil {
		return nil, err
	}
	err := w.attributes(files["xl/workbook.xml"], "sheet", func(a map[string]string) {
		target := strings.TrimPrefix(targets[a["id"]], "/")
		if !strings.HasPrefix(target, "xl/") {
			target = path.Join("xl", target)
		}
		if _, exist := names[target]; exist && a["name"] != "" {
			names[target] = a["name"]
		}
	})
	return names, err
}

func (w *walker) attributes(file *zip.File, element string, use func(attributes map[string]string)) error {
	content, err := w.readEntry(file)
	if err != nil {
		return err
	}
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = false
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("error at read xml: %w", err)
		}
		if start, ok := token.(xml.StartElement); ok && start.Name.Local == element {
			attributes := map[string]string{}
			for _, attribute := range start.Attr {
				attributes[attribute.Name.Local] = attribute.Value
			}
			use(attributes)
		}
	}
}

// sheet は表を1行ずつ読み、続いた行をまとめて「始まりのセル:終わりのセル」の場所を付ける。
func (w *walker) sheet(content []byte, shared []string, locator string) error {
	c := w.chunker(func(first, last string) string {
		from, _, _ := strings.Cut(first, ":")
		_, to, _ := strings.Cut(last, ":")
		return locator + "!" + from + ":" + to
	})
	decoder := xml.NewDecoder(bytes.NewReader(content))
	decoder.Strict = false
	cells := []string{}
	first, last, ref, kind := "", "", "", ""
	value := strings.Builder{}
	inValue := false
	for {
		token, err := decoder.RawToken()
		if errors.Is(err, io.EOF) {
			return c.flush()
		}
		if err != nil {
			return errors.Join(fmt.Errorf("error at read xml: %w", err), c.flush())
		}
		switch token := token.(type) {
		case xml.StartElement:
			switch token.Name.Local {
			case "c":
				ref, kind = "", ""
				value.Reset()
				for _, attribute := range token.Attr {
					switch attribute.Name.Local {
					case "r":
						ref = attribute.Value
					case "t":
						kind = attribute.Value
					}
				}
			case "v", "t":
				inValue = true
			}
		case xml.CharData:
			if inValue {
				value.Write(token)
			}
		case xml.EndElement:
			switch token.Name.Local {
			case "v", "t":
				inValue = false
			case "c":
				text := strings.TrimSpace(value.String())
				if kind == "s" {
					index, err := strconv.Atoi(text)
					if err != nil || index < 0 || index >= len(shared) {
						continue
					}
					text = strings.TrimSpace(shared[index])
				}
				if text == "" {
					continue
				}
				if len(cells) == 0 {
					first = ref
				}
				last = ref
				cells = append(cells, text)
			case "row":
				if len(cells) != 0 {
					if err := c.add(first+":"+last, strings.Join(cells, " ")); err != nil {
						return err
					}
				}
				cells = cells[:0]
			}
		}
	}
}
