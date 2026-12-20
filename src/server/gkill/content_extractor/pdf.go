package content_extractor

import (
	"context"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/klippa-app/go-pdfium"
	pdfium_errors "github.com/klippa-app/go-pdfium/errors"
	"github.com/klippa-app/go-pdfium/references"
	"github.com/klippa-app/go-pdfium/requests"
	"github.com/klippa-app/go-pdfium/webassembly"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
)

// pdfReader は PDF を読む部品（PDFium を WebAssembly にしたもの）。
//
// WebAssembly の中で動くので、破損した PDF が gkill のメモリーを書き換えることは無く、ファイルにも触れない（FSConfig は空）。
// 用意に数秒と数百 MB のメモリーを使うので、PDF が来てから用意し、終わりまで使い回す。
type pdfReader struct {
	ctx      context.Context
	cancel   context.CancelFunc
	pool     pdfium.Pool
	instance pdfium.Pdfium
}

const (
	// pdfMemoryPages は WebAssembly のメモリーの上限（1ページ 64KB。1GB）
	pdfMemoryPages = 16384
	// scannedPageRunes より文字の少ないページは、紙をスキャンしたものとみなして画像として調べる
	scannedPageRunes = 20
)

func newPDFReader() (*pdfReader, error) {
	ctx, cancel := context.WithCancel(context.Background())
	pool, err := webassembly.Init(webassembly.Config{
		Context: ctx, MinIdle: 0, MaxIdle: 1, MaxTotal: 1, Stdout: io.Discard, Stderr: io.Discard,
		FSConfig: wazero.NewFSConfig(),
		// CloseOnContextDone は、終わらない PDF を途中で止めるため
		RuntimeConfig: wazero.NewRuntimeConfig().
			WithCoreFeatures(api.CoreFeaturesV2 | experimental.CoreFeaturesExceptionHandling).
			WithMemoryLimitPages(pdfMemoryPages).WithCloseOnContextDone(true),
	})
	if err != nil {
		cancel()
		return nil, fmt.Errorf("error at start pdf reader: %w", err)
	}
	instance, err := pool.GetInstance(time.Minute)
	if err != nil {
		cancel()
		return nil, errors.Join(fmt.Errorf("error at get pdf reader instance: %w", err), pool.Close())
	}
	return &pdfReader{ctx: ctx, cancel: cancel, pool: pool, instance: instance}, nil
}

func (p *pdfReader) Close() error {
	p.cancel()
	err := errors.Join(p.instance.Close(), p.pool.Close())
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}

func (w *walker) pdf(ctx context.Context, r io.ReaderAt, size int64, locator string) error {
	if size > w.limits.MaxPDFBytes {
		return errTooLarge
	}
	content := make([]byte, size)
	if _, err := io.ReadFull(io.NewSectionReader(r, 0, size), content); err != nil {
		return fmt.Errorf("error at read pdf: %w", err)
	}
	e := w.extractor
	if e.pdf == nil {
		if e.pdfErr == nil {
			e.pdf, e.pdfErr = newPDFReader()
		}
		if e.pdfErr != nil {
			return fmt.Errorf("%w: %w", ErrTemporary, e.pdfErr)
		}
	}
	// 時間切れなら、部品ごと止める（1つの呼び出しだけを止める方法が無い）。次の PDF で作り直す
	reader := e.pdf
	stop := context.AfterFunc(ctx, reader.cancel)
	err := w.safely(func() error { return w.pdfPages(ctx, reader.instance, content, locator) })
	if !stop() || (err != nil && !errors.Is(err, errLimit) && !errors.Is(err, errEncrypted)) {
		e.pdf = nil
		_ = w.safely(reader.Close)
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}

func (w *walker) pdfPages(ctx context.Context, instance pdfium.Pdfium, content []byte, locator string) error {
	document, err := instance.OpenDocument(&requests.OpenDocument{File: &content})
	if err != nil {
		if errors.Is(err, pdfium_errors.ErrPassword) || errors.Is(err, pdfium_errors.ErrSecurity) {
			return errEncrypted
		}
		return fmt.Errorf("error at open pdf: %w", err)
	}
	defer func() {
		_, _ = instance.FPDF_CloseDocument(&requests.FPDF_CloseDocument{Document: document.Document})
	}()
	count, err := instance.FPDF_GetPageCount(&requests.FPDF_GetPageCount{Document: document.Document})
	if err != nil {
		return fmt.Errorf("error at count pdf pages: %w", err)
	}
	scanned := []int{}
	var limit error
	for i := range count.PageCount {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		text, err := instance.GetPageText(&requests.GetPageText{Page: pdfPage(document.Document, i)})
		if err != nil {
			w.skipped = fmt.Errorf("error at read pdf page: %w", err)
			continue
		}
		if utf8.RuneCountInString(strings.TrimSpace(text.Text)) < scannedPageRunes {
			scanned = append(scanned, i)
		}
		if limit != nil {
			continue
		}
		place := fmt.Sprintf("page:%d", i+1)
		c := w.chunker(func(string, string) string { return joinLocator(locator, place) })
		for part := range strings.Lines(joinWrappedLines(text.Text)) {
			if limit = c.add("", part); limit != nil {
				break
			}
		}
		if limit == nil {
			limit = c.flush()
		}
	}
	room := w.limits.MaxImages - len(w.result.Images)
	if len(scanned) > room {
		w.skipped = errLimit
	}
	for _, i := range spread(len(scanned), room) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err := w.pdfPageImage(instance, document.Document, scanned[i], locator); err != nil {
			if errors.Is(err, errLimit) {
				return err
			}
			w.skipped = err
		}
	}
	return limit
}

func pdfPage(document references.FPDF_DOCUMENT, index int) requests.Page {
	return requests.Page{ByIndex: &requests.PageByIndex{Document: document, Index: index}}
}

func (w *walker) pdfPageImage(instance pdfium.Pdfium, document references.FPDF_DOCUMENT, index int, locator string) error {
	rendered, err := instance.RenderPageInPixels(&requests.RenderPageInPixels{Page: pdfPage(document, index), Width: imageSide, Height: imageSide})
	if err != nil {
		return fmt.Errorf("error at render pdf page: %w", err)
	}
	defer rendered.Cleanup()
	out := w.tempPath(".jpg")
	file, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := errors.Join(jpeg.Encode(file, rendered.Result.Image, &jpeg.Options{Quality: 90}), file.Close()); err != nil {
		return fmt.Errorf("error at write pdf page: %w", err)
	}
	content, err := os.ReadFile(out)
	if err != nil {
		return err
	}
	return w.addImage(Image{
		Locator: joinLocator(locator, fmt.Sprintf("page:%d", index+1)),
		Key:     semantic_search.KeyOfContent(content),
		Load:    func(context.Context) ([]byte, error) { return os.ReadFile(out) },
	})
}
