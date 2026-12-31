package common

// generate_semantic_cache のうち、画像・動画・録音の「準備」（コマや音の取り出しと、縮小）を、計算している間に進める部分。
//
// 速い GPU では、計算より準備のほうが長くかかり、GPU が待つ。計算を待たせないために、次のファイルを何件か同時に準備しておく。
// 遅い GPU（内蔵 GPU やスマホ）では、計算のほうが長いので、1件だけ準備する。CPU で計算するときは、CPU を取り合うだけで速くならないので、
// 計算している間は準備しない。
//
// documents/adr/0132-prepare-media-while-computing.md

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/content_extractor"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// semanticPrepareWorkers は、CPU の多い PC で同時に準備する数の上限。1件ごとに、ffmpeg などが百 MB ほどのメモリーを使う（ベンチ）
	semanticPrepareWorkers = 8
	// semanticVideoFramesAtOnce は、同時に準備するときに、動画のコマを ffmpeg の1回の起動でいくつまで取るか
	semanticVideoFramesAtOnce = 4
	// semanticFastSecondsPerImage は、何件も同時に準備するほど計算が速いとみなす、1枚の時間の上限
	semanticFastSecondsPerImage = 1.0
	// semanticMaxRecovered 回、同時だと失敗し、1件だけなら成功したら、その回の残りは1件ずつにする（メモリーなどが足りていない）
	semanticMaxRecovered = 3
)

// fileExtractor はファイルを調べる部品（content_extractor.Extractor）。同時に使えるのは1か所だけ。
type fileExtractor interface {
	Extract(ctx context.Context, path string, kind semantic_search.FileKind) (*content_extractor.Result, error)
	Close() error
}

// newFileExtractor は、ファイルを調べる部品を作る。videoFramesAtOnce は content_extractor.Limits.VideoFramesAtOnce。
func newFileExtractor(videoFramesAtOnce int) fileExtractor {
	limits := content_extractor.DefaultLimits()
	limits.VideoFramesAtOnce = videoFramesAtOnce
	return content_extractor.New(limits)
}

// maxPrepareWorkers は、CPU が cpus 個ある端末で同時に準備する数。準備のプログラムは CPU を1つより多く使うので、半分までにする。
func maxPrepareWorkers(cpus int) int {
	return max(1, min(semanticPrepareWorkers, cpus/2))
}

// parallelism は、今、計算している間に同時に準備してよい数。0 なら、計算している間は準備しない。
func (g *semanticCacheGenerator) parallelism() int {
	if g.files.prepareWorkers == nil || g.files.recoveredCount >= semanticMaxRecovered {
		return 0
	}
	return g.files.prepareWorkers()
}

// noteRecovered は、同時だと失敗したものが、1件だけなら成功したことを数える。
func (g *semanticCacheGenerator) noteRecovered(ctx context.Context) {
	g.files.recoveredCount++
	if g.files.recoveredCount != semanticMaxRecovered {
		return
	}
	fmt.Fprintf(g.out, cli_lang.Text("%s: 同時に準備すると失敗することがあるので、残りは1件ずつ準備します\n", "%s: preparing several files at once sometimes fails, so the rest is prepared one at a time\n"), g.userID)
	slog.Log(ctx, gkill_log.Warn, "preparing files for semantic search one at a time, because preparing them at once failed", "count", g.files.recoveredCount)
}

// preparedFile は、1つのファイルを調べた結果。
type preparedFile struct {
	file req_res.SemanticPendingFile
	// isPrepared が false なら、まだ調べていない
	isPrepared bool
	// isConcurrent なら、ほかの準備や計算と同時に調べた。失敗していても、ファイルのせいとは限らない
	isConcurrent bool
	result       *content_extractor.Result
	err          error
}

// isSuspicious は、同時に動かしたせいで失敗したかもしれないか。
func (f preparedFile) isSuspicious() bool {
	return f.isPrepared && f.isConcurrent && !f.isComplete()
}

func (f preparedFile) isComplete() bool {
	return f.err == nil && !f.result.IsIncomplete
}

func (f preparedFile) close(ctx context.Context) {
	if f.result == nil {
		return
	}
	// 消せなくても、作った結果は使えるので続ける
	if err := f.result.Close(); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at remove temporary directory for semantic search", "error", fmt.Sprintf("%q", err))
	}
}

// filePreparation は、1つのまとまりのファイルの準備。使い終わったら close する。
type filePreparation struct {
	kind   semantic_search.FileKind
	files  []preparedFile
	cancel context.CancelFunc
	// workers は動いている goroutine、allowed はそのうち次のファイルへ進んでよい数、next は次に調べるファイルの番号
	workers sync.WaitGroup
	allowed atomic.Int32
	next    atomic.Int32
}

// startPreparation は、batch の準備を始める。workers が 0 なら、ここでは始めず、finishPreparation が1件ずつ準備する。
func (g *semanticCacheGenerator) startPreparation(ctx context.Context, kind semantic_search.FileKind, batch []req_res.SemanticPendingFile, workers int) *filePreparation {
	ctx, cancel := context.WithCancel(ctx)
	p := &filePreparation{kind: kind, files: make([]preparedFile, len(batch)), cancel: cancel}
	for i, file := range batch {
		p.files[i].file = file
	}
	// 文書は同時に調べない（PDF を読む部品が、1つで数百 MB のメモリーを使う）。
	// プラグインの本文も同時に受け取らない（プラグインは1件ずつしか応答できないので、画面で開いた記録を待たせる）
	if workers < 1 || !kind.NeedsImageModel() {
		return p
	}
	videoFramesAtOnce := semanticVideoFramesAtOnce
	if workers == 1 {
		videoFramesAtOnce = 1 // 急がないので、メモリーを増やさない
	}
	p.allowed.Store(int32(workers))
	for number := range int32(workers) {
		p.workers.Go(func() {
			extractor := g.files.newExtractor(videoFramesAtOnce)
			defer closeExtractor(ctx, extractor)
			for number < p.allowed.Load() && ctx.Err() == nil && !g.isTimeUp() {
				i := int(p.next.Add(1)) - 1
				if i >= len(p.files) {
					return
				}
				prepared := g.extractFile(ctx, extractor, kind, p.files[i].file)
				prepared.isConcurrent = true
				p.files[i] = prepared
			}
		})
	}
	return p
}

func closeExtractor(ctx context.Context, extractor fileExtractor) {
	if err := extractor.Close(); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at close content extractor", "error", fmt.Sprintf("%q", err))
	}
}

// pause は、調べている途中のファイルが終わるのを待ち、次のファイルへは進ませない。残りは finishPreparation が準備する。
func (p *filePreparation) pause() {
	p.allowed.Store(0)
	p.workers.Wait()
}

// close は、準備を止めて一時ファイルを消す。
func (p *filePreparation) close(ctx context.Context) {
	p.cancel()
	p.workers.Wait()
	for i := range p.files {
		p.files[i].close(ctx)
		p.files[i] = preparedFile{}
	}
}

// extractFile は1つのファイルを調べる。途中で止められたら、調べていないものとして返す。
func (g *semanticCacheGenerator) extractFile(ctx context.Context, extractor fileExtractor, kind semantic_search.FileKind, file req_res.SemanticPendingFile) preparedFile {
	var result *content_extractor.Result
	var err error
	if kind == semantic_search.FileKindPlugin {
		result, err = g.fetchPluginContent(ctx, file)
	} else {
		result, err = extractor.Extract(ctx, file.Path, kind)
	}
	prepared := preparedFile{file: file, isPrepared: true, result: result, err: err}
	if ctx.Err() != nil {
		prepared.close(ctx)
		return preparedFile{file: file}
	}
	return prepared
}

// semanticMaxPluginFailures 回続けて本文を受け取れなければ、その記録先はこの回はやめる（応答しないプラグインを、1件ずつ時間切れまで待たない）。
const semanticMaxPluginFailures = 3

// errPluginSkipped は、続けて失敗したので、本文を受け取らずに飛ばしたことを表す。
var errPluginSkipped = errors.New("skipped because the plugin does not respond")

// fetchPluginContent は、プラグインの記録の本文をサーバから受け取り、見えている文と、埋め込まれた画像・添付の写真を取り出す。
func (g *semanticCacheGenerator) fetchPluginContent(ctx context.Context, file req_res.SemanticPendingFile) (*content_extractor.Result, error) {
	if g.files.pluginFailures[file.RepName] >= semanticMaxPluginFailures {
		return nil, errPluginSkipped
	}
	const path = "/api/get_plugin_content_html"
	response := &req_res.GetPluginContentHTMLResponse{}
	err := g.client.post(ctx, path, &req_res.GetPluginContentHTMLRequest{
		SessionID: g.client.SessionID, LocaleName: addTagLocaleName, RepName: file.RepName, KyouID: file.ID, NoCache: true,
	}, response)
	if err == nil {
		err = addTagResponseError(path, response.Errors)
	}
	if err == nil {
		var result *content_extractor.Result
		if result, err = content_extractor.ExtractHTML(ctx, response.HTML, g.pluginAttachmentLoader(file, response.Attachments)); err == nil {
			delete(g.files.pluginFailures, file.RepName)
			return result, nil
		}
	}
	if ctx.Err() != nil {
		return nil, err
	}
	if g.files.pluginFailures == nil {
		g.files.pluginFailures = map[string]int{}
	}
	g.files.pluginFailures[file.RepName]++
	if g.files.pluginFailures[file.RepName] == semanticMaxPluginFailures {
		fmt.Fprintf(g.out, cli_lang.Text("%s: %s の本文を %d 回続けて受け取れなかったので、残りは次の実行で作ります: %v\n", "%s: could not get the contents of %s %d times in a row, so the rest is left for the next run: %v\n"),
			g.userID, file.RepName, semanticMaxPluginFailures, err)
	}
	return nil, err
}

// pluginAttachmentLoader は、記録の添付の写真をサーバから受け取る関数を作る。
//
// 一覧に無いものと大きすぎるものは、頼む前に断る（受け取り始めてから接続を切ると、プラグインのプロセスが終了させられることがある）。
func (g *semanticCacheGenerator) pluginAttachmentLoader(file req_res.SemanticPendingFile, attachments []gkill_plugin.PluginAttachment) content_extractor.AttachmentLoader {
	sizes := map[string]int64{}
	for _, attachment := range attachments {
		sizes[attachment.Key] = attachment.SizeBytes
	}
	return func(ctx context.Context, key string, maxBytes int64) ([]byte, error) {
		if size, isListed := sizes[key]; !isListed || size > maxBytes {
			return nil, content_extractor.ErrAttachmentUnavailable
		}
		query := url.Values{"rep_name": {file.RepName}, "kyou_id": {file.ID}, "key": {key}}
		return g.client.getPluginImage(ctx, "/plugin_attachments/?"+query.Encode(), maxBytes)
	}
}

// getPluginImage は、添付の写真を1枚受け取る。エラーの分け方は content_extractor.AttachmentLoader を参照。
func (c *addTagAPIClient) getPluginImage(ctx context.Context, path string, maxBytes int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint.BaseURL+path, nil)
	if err != nil {
		return nil, fmt.Errorf("error at new request for plugin attachment: %w", err)
	}
	// この経路は JSON を受け取らないので、セッションは Cookie で渡す
	request.AddCookie(&http.Cookie{Name: "gkill_session_id", Value: c.SessionID})
	response, err := c.Endpoint.Client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("%w: error at get plugin attachment: %w", content_extractor.ErrTemporary, err)
	}
	defer func() { _ = response.Body.Close() }()
	switch response.StatusCode {
	case http.StatusOK:
	case http.StatusNotFound, http.StatusRequestEntityTooLarge:
		return nil, fmt.Errorf("%w: status = %d", content_extractor.ErrAttachmentUnavailable, response.StatusCode)
	case http.StatusUnauthorized, http.StatusForbidden, http.StatusServiceUnavailable:
		return nil, fmt.Errorf("%w: error at get plugin attachment: status = %d", content_extractor.ErrTemporary, response.StatusCode)
	default:
		return nil, fmt.Errorf("error at get plugin attachment: status = %d", response.StatusCode)
	}
	// 形式と大きさは、一覧（プラグインの申告）ではなく、サーバが中身から決めたもので確かめる
	if !strings.HasPrefix(response.Header.Get("Content-Type"), "image/") || response.ContentLength > maxBytes {
		return nil, content_extractor.ErrAttachmentUnavailable
	}
	content, err := io.ReadAll(io.LimitReader(response.Body, maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("error at read plugin attachment: %w", err)
	}
	return content, nil
}

// finishPreparation は、始めてあった準備が終わるのを待ち、残っているものと、同時に動かしたせいで失敗したかもしれないものを、1件ずつ準備する。
// ほかに何も動いていないときに呼ぶ。時間切れになったら、そこまでの分だけが準備できている。
func (g *semanticCacheGenerator) finishPreparation(ctx context.Context, extractor fileExtractor, p *filePreparation) error {
	p.workers.Wait()
	for i, before := range p.files {
		if before.isPrepared && !before.isSuspicious() {
			continue
		}
		p.files[i] = preparedFile{file: before.file}
		if !g.isTimeUp() && ctx.Err() == nil {
			p.files[i] = g.extractFile(ctx, extractor, p.kind, before.file)
			if before.isPrepared && p.files[i].isPrepared && p.files[i].isComplete() {
				g.noteRecovered(ctx)
			}
		}
		before.close(ctx)
	}
	return ctx.Err()
}

// loadedImage は、計算に渡せる形にした画像か音声。
type loadedImage struct {
	content []byte
	err     error
}

// imageLoader は、計算に渡す画像を、順番を守って何枚か先まで縮めておく。使い終わったら stop する。
type imageLoader struct {
	images []content_extractor.Image

	// cancel は、先に縮めている間だけ入っている
	cancel  context.CancelFunc
	workers sync.WaitGroup
	loaded  []chan loadedImage
	// slots は、縮めている途中のものと、縮め終えて待っているものの数を抑える
	slots chan struct{}
}

// load は i 番目の画像を返す。i は呼ぶたびに1つずつ増やす。parallel が 0 なら、先には縮めない。
// isConcurrent なら、ほかの画像と同時に縮めた（失敗していても、画像のせいとは限らない）。
func (l *imageLoader) load(ctx context.Context, i int, parallel int) (content []byte, isConcurrent bool, err error) {
	if parallel < 1 {
		l.stop()
		content, err = l.images[i].Load(ctx)
		return content, false, err
	}
	if l.cancel == nil {
		l.start(ctx, i, parallel)
	}
	select {
	case image := <-l.loaded[i]:
		<-l.slots
		return image.content, true, image.err
	case <-ctx.Done():
		return nil, true, ctx.Err()
	}
}

func (l *imageLoader) start(ctx context.Context, first int, parallel int) {
	ctx, l.cancel = context.WithCancel(ctx)
	l.slots = make(chan struct{}, parallel)
	l.loaded = make([]chan loadedImage, len(l.images))
	for i := range l.loaded {
		l.loaded[i] = make(chan loadedImage, 1)
	}
	l.workers.Go(func() {
		for i := first; i < len(l.images); i++ {
			select {
			case l.slots <- struct{}{}:
			case <-ctx.Done():
				return
			}
			l.workers.Go(func() {
				content, err := l.images[i].Load(ctx)
				l.loaded[i] <- loadedImage{content: content, err: err}
			})
		}
	})
}

// stop は、先に縮めるのをやめ、動いているものが終わるのを待つ。
func (l *imageLoader) stop() {
	if l.cancel == nil {
		return
	}
	l.cancel()
	l.workers.Wait()
	l.cancel = nil
}
