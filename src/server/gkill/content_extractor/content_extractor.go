// Package content_extractor は、ファイルの中身から「意味で探すための文と画像」を取り出す。
//
// 1つのファイルを、場所の分かる小さな単位（PDF の何ページ、ZIP の中のどのファイル、表のどの範囲）に分ける。
// 破損したファイルや、展開すると巨大になる ZIP で止まらないよう、大きさ・数・深さ・時間に上限を置き、
// 上限に達したら、そこまでの分を「途中まで」として返す。
//
// 取り出すのは generate_semantic_cache のプロセスで、サーバの中では動かさない（ここで止まっても、サーバは止まらない）。
// ZIP の中の名前は場所の表示にだけ使い、書き出し先の名前には使わない。
//
// documents/adr/0125-search-inside-files.md
package content_extractor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// Limits は1つのファイルを調べるときの上限。
type Limits struct {
	// Timeout は、1つのファイルから取り出すのに使う時間
	Timeout time.Duration
	// MaxTexts は取り出す文の数、MaxImages は取り出す画像の数（ZIP の中の画像・PDF のページ・動画の場面・音声の区切り）
	MaxTexts  int
	MaxImages int
	// MaxPlainTextBytes は、テキストファイルを先頭から読む大きさ
	MaxPlainTextBytes int64
	// MaxEntryBytes は、ZIP の中の1つのファイルを展開する大きさ。MaxTotalBytes は、1つの ZIP から展開する合計
	MaxEntryBytes int64
	MaxTotalBytes int64
	// MaxPDFBytes は、PDF を読み込む大きさ（全体をメモリーに読む）
	MaxPDFBytes int64
	// MaxEntries は、ZIP の中のファイルの数。MaxDepth は ZIP の中の ZIP をたどる深さ
	MaxEntries int
	MaxDepth   int
	// VideoFramesAtOnce は、動画のコマを、ffmpeg の1回の起動でいくつまで取るか。1 以下なら1コマずつ。
	// 多いほど速いが、CPU とメモリーを多く使う。取り出すコマは変わらない
	VideoFramesAtOnce int
}

// DefaultLimits は普段の上限。
func DefaultLimits() Limits {
	return Limits{
		Timeout:           3 * time.Minute,
		MaxTexts:          500,
		MaxImages:         60,
		MaxPlainTextBytes: 2 << 20,
		MaxEntryBytes:     64 << 20,
		MaxTotalBytes:     512 << 20,
		MaxPDFBytes:       256 << 20,
		MaxEntries:        10000,
		MaxDepth:          2,
	}
}

// Text は取り出した文の1つ。
type Text struct {
	Locator string
	Content string
}

// Image は取り出した画像の1枚か、音声の1区切り（どちらも画像用のモデルで計算する）。
type Image struct {
	Locator string
	// Key は中身の見分け（semantic_search.KeyOfContent と同じ）
	Key string
	// IsAudio なら、画像ではなく音声（録音や動画の一部。WAV）
	IsAudio bool
	// Load は、計算に渡すもの（縮めた JPEG か、WAV）を返す。時間がかかるので、要るものだけ呼ぶ。Result.Close の後は使えない。
	// 同時に呼んでよい（Extractor と違う）
	Load func(ctx context.Context) ([]byte, error)
}

// Result は1つのファイルを調べた結果。使い終わったら Close する。
type Result struct {
	Status semantic_search.FileStatus
	Texts  []Text
	Images []Image
	// Reason は OK でないときの理由（ログ用。ファイルの中身は含まない）
	Reason string
	// IsIncomplete は、動画・録音・画像の全部か一部を、上限のほかの理由で取り出せなかったか。メモリー不足や時間切れのこともあるので、
	// ほかの処理と同時に調べたときは、1件だけでもう一度調べると取り出せるかもしれない（要るツールが無いだけなら false）
	IsIncomplete bool

	dir string
}

// Close は一時ファイルを消す。
func (r *Result) Close() error {
	if r.dir == "" {
		return nil
	}
	dir := r.dir
	r.dir = ""
	return os.RemoveAll(dir)
}

var (
	errEncrypted   = errors.New("the file is encrypted")
	errUnsupported = errors.New("the format is not supported")
	errTooLarge    = errors.New("the file is too large")
	// ErrTemporary は、ファイルのせいではない失敗（メモリーやディスクが足りない等）。結果を残さず、次の機会に試す
	ErrTemporary = errors.New("temporary failure")
	// errLimit は上限に達したので途中でやめたことを表す（それまでに取り出した分は使う）
	errLimit = errors.New("limit reached")
)

// Extractor はファイルを調べる。1つを同時に使えるのは1か所だけ。
type Extractor struct {
	limits Limits
	pdf    *pdfReader
	// pdfErr は、PDF を読む部品を用意できなかった理由（用意には数秒かかるので、PDF ごとに試し直さない）
	pdfErr error
}

// New は Extractor を作る。PDF を読む部品は、最初の PDF が来たときに用意する。
func New(limits Limits) *Extractor { return &Extractor{limits: limits} }

// Close は PDF を読む部品を片付ける。
func (e *Extractor) Close() error {
	if e.pdf == nil {
		return nil
	}
	reader := e.pdf
	e.pdf = nil
	return reader.Close()
}

// Extract は path のファイルを調べる。
//
// ファイルの側に原因がある失敗（破損している・暗号化されている等）は Result.Status で返す。
// error を返すのは、ファイルを読めなかったときと、ctx が終わったときだけ（後でもう一度試せばよいもの）。
func (e *Extractor) Extract(ctx context.Context, path string, kind semantic_search.FileKind) (*Result, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("error at open file: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("error at stat file: %w", err)
	}
	dir, err := os.MkdirTemp("", "gkill_semantic_*")
	if err != nil {
		return nil, fmt.Errorf("error at create temporary directory: %w", err)
	}
	w := &walker{extractor: e, limits: e.limits, result: &Result{dir: dir}, seenTexts: map[string]struct{}{}, seenImages: map[string]struct{}{}}
	if name := SearchableFileName(path); name != "" {
		w.addText(semantic_search.LocatorFileName, name)
	}
	fileCtx, cancel := context.WithTimeout(ctx, e.limits.Timeout)
	defer cancel()
	if kind != semantic_search.FileKindDocument {
		err = w.media(fileCtx, path, file)
	} else {
		err = w.safely(func() error { return w.document(fileCtx, filepath.Base(path), file, info.Size(), "", 0) })
	}
	if ctx.Err() != nil {
		return nil, errors.Join(ctx.Err(), w.result.Close())
	}
	if problem := errors.Join(err, w.skipped); problem != nil && !errors.Is(problem, errLimit) {
		if problem = w.asTemporary(problem); errors.Is(problem, ErrTemporary) {
			return nil, errors.Join(problem, w.result.Close())
		}
	}
	w.result.Status = w.status(fileCtx, err)
	if err != nil {
		w.result.Reason = err.Error()
		w.result.IsIncomplete = w.result.IsIncomplete || !errors.Is(err, errLimit)
	}
	if reps.IsMediaToolMissing(err) {
		w.result.IsIncomplete = false
	}
	return w.result, nil
}

// walker は1つのファイルを調べている間の状態。
type walker struct {
	extractor  *Extractor
	limits     Limits
	result     *Result
	seenTexts  map[string]struct{}
	seenImages map[string]struct{}
	// readBytes は ZIP から展開した合計
	readBytes int64
	// skipped は、ZIP の中に調べられなかったもの（大きすぎる・暗号化・破損している）があった
	skipped error
	// attachments は、本文の添付の中身を受け取る関数。seenAttachments は、もう受け取ろうとしたキー（どちらも ExtractHTML だけが使う）
	attachments     AttachmentLoader
	seenAttachments map[string]struct{}
	// tempFile は一時ファイルの番号。Image.Load は同時に呼ばれるので、数え上げを1回の操作で行う
	tempFile atomic.Int64
}

func (w *walker) status(ctx context.Context, err error) semantic_search.FileStatus {
	found := len(w.result.Images)
	for _, text := range w.result.Texts {
		if text.Locator != semantic_search.LocatorFileName {
			found++
		}
	}
	if found != 0 {
		if err != nil || w.skipped != nil {
			return semantic_search.FileStatusPartial
		}
		return semantic_search.FileStatusOK
	}
	err = errors.Join(err, w.skipped)
	switch {
	case err == nil, errors.Is(err, errLimit):
		return semantic_search.FileStatusEmpty
	case errors.Is(err, context.DeadlineExceeded), ctx.Err() != nil:
		return semantic_search.FileStatusTimeout
	case errors.Is(err, errEncrypted):
		return semantic_search.FileStatusEncrypted
	case errors.Is(err, errTooLarge):
		return semantic_search.FileStatusTooLarge
	case errors.Is(err, errUnsupported):
		return semantic_search.FileStatusUnsupported
	case reps.IsMediaToolMissing(err):
		return semantic_search.FileStatusMissingTool
	}
	return semantic_search.FileStatusBroken
}

// asTemporary は、一時ファイルを書けないのが原因なら ErrTemporary にする（ディスクがいっぱいのときに、
// 読めるファイルを「破損している」と覚えてしまうと、自動では二度と試されない）。
func (w *walker) asTemporary(err error) error {
	if errors.Is(err, ErrTemporary) {
		return err
	}
	probe := w.tempPath(".probe")
	defer func() { _ = os.Remove(probe) }()
	if writeErr := os.WriteFile(probe, make([]byte, 1<<20), 0o600); writeErr != nil {
		return fmt.Errorf("%w: %w: %w", ErrTemporary, writeErr, err)
	}
	return err
}

// safely は、破損したファイルで読み取りの部品が panic しても、そのファイルの失敗として扱う。
func (w *walker) safely(read func() error) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic while reading the file: %v", r)
		}
	}()
	return read()
}

// document は、中身の種類を見て読み方を決める。locator はファイルの中での今いる場所（一番外なら空）。
func (w *walker) document(ctx context.Context, name string, r io.ReaderAt, size int64, locator string, depth int) error {
	if size == 0 {
		return nil
	}
	head := make([]byte, min(size, 8192))
	if _, err := r.ReadAt(head, 0); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("error at read head: %w", err)
	}
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case strings.HasPrefix(string(head), "%PDF-"), ext == ".pdf":
		return w.pdf(ctx, r, size, locator)
	case strings.HasPrefix(string(head), "PK\x03\x04"), strings.HasPrefix(string(head), "PK\x05\x06"):
		return w.zip(ctx, ext, r, size, locator, depth)
	case strings.HasPrefix(string(head), "\xd0\xcf\x11\xe0"):
		// 古い Office（.doc / .xls）と、パスワード付きの新しい Office は、どちらもこの形
		if ext == ".docx" || ext == ".xlsx" || ext == ".pptx" || ext == ".docm" || ext == ".xlsm" || ext == ".pptm" {
			return errEncrypted
		}
		return errUnsupported
	}
	return w.plainText(ctx, ext, r, size, head, locator)
}

func (w *walker) addText(locator string, content string) bool {
	content = strings.TrimSpace(content)
	if !isSearchableText(content) && locator != semantic_search.LocatorFileName {
		return true
	}
	if _, exist := w.seenTexts[content]; exist {
		return true
	}
	if len(w.result.Texts) >= w.limits.MaxTexts {
		return false
	}
	w.seenTexts[content] = struct{}{}
	w.result.Texts = append(w.result.Texts, Text{Locator: locator, Content: content})
	return true
}

func joinLocator(outer string, inner string) string {
	if outer == "" || inner == "" {
		return outer + inner
	}
	return outer + "/" + inner
}

func (w *walker) tempPath(suffix string) string {
	return filepath.Join(w.result.dir, fmt.Sprintf("%d%s", w.tempFile.Add(1), suffix))
}
