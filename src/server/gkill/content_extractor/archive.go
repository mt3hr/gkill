package content_extractor

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"golang.org/x/text/encoding/japanese"
)

// maxEntryNameTexts は、ZIP の中のファイルの名前から作る文の数の上限。
const maxEntryNameTexts = 5

// zip は、Office の文書なら文書として、そうでなければ中のファイルを1つずつ調べる。
func (w *walker) zip(ctx context.Context, ext string, r io.ReaderAt, size int64, locator string, depth int) error {
	archive, err := zip.NewReader(r, size)
	if err != nil {
		return fmt.Errorf("error at open zip: %w", err)
	}
	files := make(map[string]*zip.File, len(archive.File))
	for _, file := range archive.File[:min(len(archive.File), w.limits.MaxEntries)] {
		files[file.Name] = file
	}
	for _, office := range []struct {
		part string
		read func(context.Context, map[string]*zip.File, string) error
	}{{"word/document.xml", w.docx}, {"xl/workbook.xml", w.xlsx}, {"ppt/presentation.xml", w.pptx}} {
		if files[office.part] != nil {
			return office.read(ctx, files, locator)
		}
	}
	if depth >= w.limits.MaxDepth {
		w.skipped = errLimit
		return nil
	}

	entries := []*zip.File{}
	encrypted := 0
	for _, file := range archive.File[:min(len(archive.File), w.limits.MaxEntries)] {
		if file.FileInfo().IsDir() || isJunkEntry(file.Name) {
			continue
		}
		if file.Flags&1 != 0 {
			encrypted++
			w.skipped = errEncrypted
			continue
		}
		entries = append(entries, file)
	}
	if len(entries) == 0 && encrypted > 0 {
		return errEncrypted
	}
	if len(archive.File) > w.limits.MaxEntries {
		w.skipped = errLimit
	}
	slices.SortStableFunc(entries, func(a, b *zip.File) int { return cmp.Compare(entryName(a), entryName(b)) })
	if err := w.entryNames(entries, locator); err != nil {
		return err
	}

	images := []*zip.File{}
	for _, file := range entries {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		name := entryName(file)
		if isImageName(name) {
			images = append(images, file)
			continue
		}
		if isMediaName(name) {
			w.skipped = errUnsupported // ZIP の中の動画と音声は調べない
			continue
		}
		content, err := w.readEntry(file)
		if errors.Is(err, errLimit) {
			return err
		}
		if err == nil {
			err = w.safely(func() error {
				return w.document(ctx, name, bytes.NewReader(content), int64(len(content)), joinLocator(locator, "entry:"+name), depth+1)
			})
			if errors.Is(err, errLimit) && len(w.result.Texts) >= w.limits.MaxTexts {
				// 文はもう入らないが、画像はまだ調べられる
				w.skipped = errLimit
				break
			}
		}
		if err != nil && !errors.Is(err, errUnsupported) {
			w.skipped = err
		}
	}
	return w.entryImages(ctx, images, locator)
}

// entryNames は、中のファイルの名前のうち、手がかりになるものを文にする。
func (w *walker) entryNames(entries []*zip.File, locator string) error {
	c := w.chunker(func(first, _ string) string { return joinLocator(locator, first) })
	before := len(w.result.Texts)
	seen := map[string]struct{}{}
	for _, file := range entries {
		name := SearchableFileName(entryName(file))
		if _, exist := seen[name]; name == "" || exist {
			continue
		}
		seen[name] = struct{}{}
		if err := c.add("entry:"+entryName(file), name); err != nil {
			return err
		}
		if len(w.result.Texts)-before >= maxEntryNameTexts {
			return nil
		}
	}
	return c.flush()
}

// entryImages は、多すぎる画像を等間隔に抜いて調べる（CBZ の先頭だけに偏らないように）。
func (w *walker) entryImages(ctx context.Context, images []*zip.File, locator string) error {
	room := w.limits.MaxImages - len(w.result.Images)
	if len(images) > room {
		w.skipped = errLimit
	}
	for _, i := range spread(len(images), room) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		content, err := w.readEntry(images[i])
		if errors.Is(err, errLimit) {
			return err
		}
		if err != nil {
			w.skipped = err
			continue
		}
		if err := w.addImageContent(joinLocator(locator, "entry:"+entryName(images[i])), content); err != nil {
			return err
		}
	}
	return nil
}

// spread は 0 から total-1 までを、count 個まで等間隔に選ぶ。
func spread(total int, count int) []int {
	if count <= 0 {
		return nil
	}
	if total <= count {
		count = total
	}
	indexes := make([]int, count)
	for i := range indexes {
		indexes[i] = i * total / count
	}
	return indexes
}

// readEntry は中のファイルを1つ展開する。書いてある大きさは信用せず、展開しながら数える。
func (w *walker) readEntry(file *zip.File) ([]byte, error) {
	if w.readBytes >= w.limits.MaxTotalBytes {
		return nil, errLimit
	}
	if file.UncompressedSize64 > uint64(w.limits.MaxEntryBytes) {
		return nil, errTooLarge
	}
	reader, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("error at open zip entry: %w", err)
	}
	defer func() { _ = reader.Close() }()
	limit := min(w.limits.MaxEntryBytes, w.limits.MaxTotalBytes-w.readBytes)
	content, err := io.ReadAll(io.LimitReader(reader, limit+1))
	w.readBytes += int64(len(content))
	if err != nil {
		return nil, fmt.Errorf("error at read zip entry: %w", err)
	}
	if int64(len(content)) > limit {
		return nil, errTooLarge
	}
	return content, nil
}

// entryName は表示に使う名前。古い ZIP の Shift_JIS の名前を直す。
func entryName(file *zip.File) string {
	name := file.Name
	if file.NonUTF8 {
		if decoded, err := japanese.ShiftJIS.NewDecoder().String(name); err == nil {
			name = decoded
		}
	}
	return strings.ToValidUTF8(strings.ReplaceAll(name, `\`, "/"), "?")
}

func isJunkEntry(name string) bool {
	base := path.Base(name)
	return strings.HasPrefix(name, "__MACOSX/") || base == ".DS_Store" || base == "Thumbs.db" || strings.HasPrefix(base, "._") ||
		strings.Contains("/"+name, "/.git/") || strings.Contains("/"+name, "/node_modules/")
}

func (w *walker) addImageContent(locator string, content []byte) error {
	return w.addImage(Image{Locator: locator, Key: semantic_search.KeyOfContent(content), Load: w.lazyJPEG(content)})
}
