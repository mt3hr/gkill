package common

// generate_semantic_cache のうち、ファイルの中身（PDF・Office・ZIP など）と、プラグインの本文と、画像・動画を
// 作る部分。文だけの部分は generate_semantic_cache.go。
//
// 作る順は「記録の文 → 最近の文書とプラグイン → 最近の画像 → 昔の文書とプラグイン → 昔の画像 → 録音」。画像は1枚に数秒かかり、全部が終わるまで
// 何日もかかることがあるので、最近のものから探せるようにし、ときどき新しい記録の文を見直しながら、種類を順番に回す。
//
// documents/adr/0123-image-search-with-a-second-model.md / documents/adr/0125-search-inside-files.md /
// documents/adr/0130-compute-images-on-the-fastest-device.md

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"runtime"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/content_extractor"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

const (
	// semanticRecentDays は「最近」のファイルとして先に作る日数
	semanticRecentDays = 30
	// semanticFileListTime は、サーバから受け取った全期間の一覧を使い回す時間。一覧を作るには、サーバが全部のファイルの大きさと
	// 更新日時を見るので、ファイルが多いと数分かかる。その間に増えた記録は「最近」の一覧で見つかる
	semanticFileListTime = time.Hour
	// semanticFilesPerExtractor 件ごとに、ファイルを調べる部品を片付ける（PDF を読む部品が、数百 MB のメモリーを使う）
	semanticFilesPerExtractor = 500
	// semanticFilesPerBatch は、調べた結果をまとめてサーバへ送るファイルの数
	semanticFilesPerBatch = 16
	// semanticImagesPerSend は、計算した画像をまとめてサーバへ送る数。ページの多い PDF が続くと1つのまとまりに
	// 1時間近くかかるので、まとまりの終わりまで待つと、途中で終わったときに全部失う
	semanticImagesPerSend = 8
	// semanticFileStageTime は、同じ種類のファイルを続けて作る時間。過ぎたら、新しい記録の文を見直してから、次の種類へ移る
	semanticFileStageTime = 15 * time.Minute
	// semanticMaxEngineFailures 回続けて画像を計算できなければ、画像はそこでやめる（1枚ずつの失敗ではなく、動いていない）
	semanticMaxEngineFailures = 3
)

// semanticFileStage は、続けて作るファイルの種類と範囲。recentDays が 0 なら全期間。
type semanticFileStage struct {
	kind       semantic_search.FileKind
	recentDays int
}

func (s semanticFileStage) label() string {
	if s.recentDays > 0 {
		return fmt.Sprintf(cli_lang.Text("最近 %d 日の%s", "%[2]s from the last %[1]d days"), s.recentDays, semanticFileKindLabel(s.kind))
	}
	return semanticFileKindLabel(s.kind)
}

// semanticFileList は、サーバから受け取った、まだ作っていないファイルの一覧のうち、手を付けていない分。
type semanticFileList struct {
	files []req_res.SemanticPendingFile
	// remaining は、一覧に入りきらなかったものも含めた残りの数
	remaining  int
	receivedAt time.Time
}

// semanticFilePace は、ファイルを作るのにかかった時間と、その数。
type semanticFilePace struct {
	spent time.Duration
	files int
}

// semanticFileStages は、ファイルを作る順。1つの種類が多くて時間内に終わらなければ、次の種類へ移り、最後まで行ったら最初へ戻る
// （画像が何万枚もあっても、録音や昔の文書に順番が回るように）。
var semanticFileStages = []semanticFileStage{
	{semantic_search.FileKindDocument, semanticRecentDays},
	{semantic_search.FileKindPlugin, semanticRecentDays},
	{semantic_search.FileKindImage, semanticRecentDays},
	{semantic_search.FileKindDocument, 0},
	{semantic_search.FileKindPlugin, 0},
	{semantic_search.FileKindImage, 0},
	{semantic_search.FileKindAudio, semanticRecentDays},
	{semantic_search.FileKindAudio, 0},
}

// semanticFileKinds はファイルの種類の全部。
var semanticFileKinds = []semantic_search.FileKind{semantic_search.FileKindDocument, semantic_search.FileKindPlugin, semantic_search.FileKindImage, semantic_search.FileKindAudio}

func semanticFileKindLabel(kind semantic_search.FileKind) string {
	switch kind {
	case semantic_search.FileKindImage:
		return cli_lang.Text("画像と動画", "images and videos")
	case semantic_search.FileKindAudio:
		return cli_lang.Text("録音", "recordings")
	case semantic_search.FileKindPlugin:
		return cli_lang.Text("プラグインの本文", "contents of plugins")
	}
	return cli_lang.Text("文書", "documents")
}

// imageEngine は動いている画像用のモデル（semantic_engine.Engine）。
type imageEngine interface {
	EmbedImage(ctx context.Context, jpeg []byte) ([]float32, error)
	EmbedAudio(ctx context.Context, wav []byte) ([]float32, error)
	Close() error
}

// imageEmbedder は画像と音声のベクトルを計算する。画像用のモデルは大きいので、最初の1枚が来てから、使う装置を選んで読み込む。
//
// CPU と GPU で値は少し違うが、混ざっても検索の当たり方は変わらない（ADR-0130）ので、GPU が失敗したら残りは CPU で続ける。
type imageEmbedder struct {
	out io.Writer
	// chooseDevice は一番速い装置を選ぶ。nil なら CPU だけを使う
	chooseDevice func(ctx context.Context) external_tools.ImageDevice
	start        func(ctx context.Context, device external_tools.ImageDevice) (imageEngine, error)
	// beforeChoose は、装置を測る前に、GPU のメモリーを空けるために文用の llama-server を止める。nil なら何もしない
	beforeChoose func()

	isDeviceChosen bool
	device         external_tools.ImageDevice
	engine         imageEngine
}

func newImageEmbedder(out io.Writer, model external_tools.SemanticImageModel, isCPUOnly bool) *imageEmbedder {
	e := &imageEmbedder{out: out, start: func(ctx context.Context, device external_tools.ImageDevice) (imageEngine, error) {
		return semantic_engine.Start(ctx, model.ImageEngineConfig(model.ChooseImageThreads(ctx, out, device), device))
	}}
	if !isCPUOnly {
		e.chooseDevice = func(ctx context.Context) external_tools.ImageDevice {
			return model.ChooseImageDevice(ctx, out, max(1, runtime.NumCPU()/2))
		}
	}
	return e
}

func (e *imageEmbedder) embed(ctx context.Context, content []byte, isAudio bool) ([]float32, error) {
	if !e.isDeviceChosen {
		if e.chooseDevice != nil {
			if e.beforeChoose != nil {
				e.beforeChoose()
			}
			e.device = e.chooseDevice(ctx)
		}
		if err := ctx.Err(); err != nil {
			return nil, err // 測っている途中で止められた
		}
		e.isDeviceChosen = true
		if e.device.ID != "" {
			_, _ = fmt.Fprintf(e.out, cli_lang.Text("画像と録音は %s で計算します（1枚 約%.1f秒。CPU では約%.1f秒）\n", "images and recordings are computed on %s (about %.1f s per image; %.1f s on the CPU)\n"),
				e.device.Label(), e.device.SecondsPerImage, e.device.CPUSecondsPerImage)
		} else {
			_, _ = fmt.Fprint(e.out, cli_lang.Text("画像と録音は CPU で計算します\n", "images and recordings are computed on the CPU\n"))
		}
	}
	vector, err := e.embedOnDevice(ctx, content, isAudio)
	if err == nil || e.device.ID == "" || ctx.Err() != nil || errors.Is(err, semantic_engine.ErrRejected) {
		return vector, err
	}
	_, _ = fmt.Fprintf(e.out, cli_lang.Text("%s で計算できなかったので、残りは CPU で続けます: %s\n", "%s did not work, so the rest is computed on the CPU: %s\n"), e.device.Name, semantic_engine.ErrorSummary(err))
	slog.Log(ctx, gkill_log.Warn, "error at embed image on gpu", "device", fmt.Sprintf("%q", e.device.Name), "error", fmt.Sprintf("%q", err))
	e.device = external_tools.ImageDevice{}
	return e.embedOnDevice(ctx, content, isAudio)
}

func (e *imageEmbedder) embedOnDevice(ctx context.Context, content []byte, isAudio bool) ([]float32, error) {
	if e.engine == nil {
		engine, err := e.start(ctx, e.device)
		if err != nil {
			return nil, err
		}
		e.engine = engine
	}
	embed := e.engine.EmbedImage
	if isAudio {
		embed = e.engine.EmbedAudio
	}
	vector, err := embed(ctx, content)
	if errors.Is(err, semantic_engine.ErrRejected) {
		if e.device.ID == "" {
			return nil, err
		}
		// GPU のメモリが足りないときも、画像が破損しているときと同じ形の失敗になる。計算できるはずの画像で見分ける
		sample, sampleErr := external_tools.SampleImage()
		if sampleErr == nil {
			_, sampleErr = e.engine.EmbedImage(ctx, sample)
		}
		if sampleErr == nil {
			return nil, err
		}
		err = fmt.Errorf("the gpu does not work: %v", err) // ErrRejected を引き継がない
	}
	if err != nil {
		// 止まっているかもしれないので、次の1枚で起動し直す
		return nil, errors.Join(err, e.Close())
	}
	return vector, nil
}

// prepareWorkers は、計算している間に、次のファイルをいくつ同時に準備するか。装置を選ぶ前と、CPU で計算しているときは 0。
func (e *imageEmbedder) prepareWorkers() int {
	switch {
	case e.device.ID == "":
		return 0 // 準備と計算で CPU を取り合うので、速くならない
	case e.device.SecondsPerImage > 0 && e.device.SecondsPerImage < semanticFastSecondsPerImage:
		return maxPrepareWorkers(runtime.NumCPU())
	default:
		return 1 // 計算のほうが長いので、1件で足りる
	}
}

func (e *imageEmbedder) Close() error {
	if e.engine == nil {
		return nil
	}
	engine := e.engine
	e.engine = nil
	return engine.Close()
}

// semanticFileGenerator は、ファイルの中身から作るための道具と、作った数。
type semanticFileGenerator struct {
	// imageModelVersion が空なら、画像と音声は作らない
	imageModelVersion string
	embedImage        func(ctx context.Context, content []byte, isAudio bool) ([]float32, error)
	newExtractor      func(videoFramesAtOnce int) fileExtractor
	retryFailed       bool
	// stageTime は semanticFileStageTime。nextStage は、次に作る種類（semanticFileStages の番号）
	stageTime time.Duration
	nextStage int
	// prepareWorkers は imageEmbedder.prepareWorkers。nil なら、計算している間は準備しない
	prepareWorkers func() int
	// releaseTexts は、文用の llama-server を止める（画像と録音を作る間は使わない）。nil なら何もしない
	releaseTexts func()

	// lists は、受け取った一覧の残り。listWaits は、全期間の一覧を受け取るのにかかった時間
	lists     map[semanticFileStage]*semanticFileList
	listWaits map[semantic_search.FileKind]time.Duration

	// done は、この実行で調べ終えた記録（計算に失敗して残ったものを、何度もやり直さない）
	done map[string]struct{}
	// counts は、種類ごとの全部の数と残りの数。「最近のものだけ」を作っている間も、出すのは全体の数にする
	counts         map[semantic_search.FileKind]semantic_search.Count
	fileCount      int
	imageCount     int
	failedCount    int
	engineFailures int
	// recoveredCount は、同時に準備すると失敗し、1件だけでやり直すと成功した数
	recoveredCount int
	// pluginFailures は、プラグインの記録先ごとに、続けて本文を受け取れなかった回数
	pluginFailures map[string]int
}

// pendingFiles は、調べていないファイルの一覧をサーバに聞く。
func (g *semanticCacheGenerator) pendingFiles(ctx context.Context, request *req_res.GetSemanticPendingFilesRequest) (*req_res.GetSemanticPendingFilesResponse, error) {
	g.extendSession(ctx)
	const path = "/api/get_semantic_pending_files"
	request.SessionID, request.LocaleName, request.RetryFailed = g.client.SessionID, addTagLocaleName, g.files.retryFailed
	response := &req_res.GetSemanticPendingFilesResponse{}
	if err := g.client.post(ctx, path, request, response); err != nil {
		return nil, err
	}
	return response, semanticResponseError(path, response.Errors)
}

// fetchFileList は、まだ作っていないファイルの一覧をサーバから受け取り、覚えておく。
func (g *semanticCacheGenerator) fetchFileList(ctx context.Context, stage semanticFileStage, query *find.FindQuery) error {
	startedAt := time.Now()
	response, err := g.pendingFiles(ctx, &req_res.GetSemanticPendingFilesRequest{
		Kind: string(stage.kind), RecentDays: stage.recentDays, Query: query, Limit: semantic_search.MaxPendingFiles,
	})
	if err != nil {
		return err
	}
	list := &semanticFileList{files: response.Files, remaining: response.TotalCount, receivedAt: time.Now()}
	// この回に調べ終えたのに一覧に残っているもの（読めなかったもの）は、残りに数えない
	g.dropDone(list)
	g.files.lists[stage] = list
	if stage.recentDays > 0 {
		g.switchWait += time.Since(startedAt)
		return nil
	}
	g.files.listWaits[stage.kind] = time.Since(startedAt)
	g.files.counts[stage.kind] = semantic_search.Count{All: response.AllCount, Pending: list.remaining}
	return nil
}

// dropDone は、一覧から、この実行で調べ終えたものを除く（最近のものは、全期間の一覧にも入っている）。
func (g *semanticCacheGenerator) dropDone(list *semanticFileList) {
	before := len(list.files)
	list.files = slices.DeleteFunc(list.files, func(file req_res.SemanticPendingFile) bool {
		_, isDone := g.files.done[file.ID]
		return isDone
	})
	list.remaining = max(len(list.files), list.remaining-(before-len(list.files)))
}

// countFiles は、作る種類のファイルを全部数えて出す。受け取った一覧は、そのまま作るのに使う。
func (g *semanticCacheGenerator) countFiles(ctx context.Context, query *find.FindQuery) error {
	if g.files == nil {
		return nil
	}
	g.files.counts = map[semantic_search.FileKind]semantic_search.Count{}
	g.files.lists = map[semanticFileStage]*semanticFileList{}
	g.files.listWaits = map[semantic_search.FileKind]time.Duration{}
	kinds := slices.DeleteFunc(slices.Clone(semanticFileKinds), func(kind semantic_search.FileKind) bool { return !g.wants(kind) })
	if len(kinds) == 0 {
		return nil
	}
	g.printCounting()
	for _, kind := range kinds {
		if err := g.fetchFileList(ctx, semanticFileStage{kind: kind}, query); err != nil {
			return err
		}
		count := g.files.counts[kind]
		g.printCount(semanticFileKindLabel(kind), count.All, count.Pending, 0)
	}
	return nil
}

// remainingTime は、kind の残りを作り終えるまでの時間の目安。計算のほかに、一覧を受け取り直す時間と、
// 種類を切り替えるたびに新しい記録を調べる時間も入れる（ファイルが多いと、計算より長いことがある）。
func (g *semanticCacheGenerator) remainingTime(kind semantic_search.FileKind, pace semanticFilePace) time.Duration {
	if pace.files == 0 {
		return 0
	}
	pending := g.files.counts[kind].Pending
	computing := pace.spent / time.Duration(pace.files) * time.Duration(pending)
	lists := max(time.Duration(pending/semantic_search.MaxPendingFiles), computing/semanticFileListTime)
	switches := computing / semanticFileStageTime
	return computing + lists*g.files.listWaits[kind] + switches*max(g.switchWait, g.lastSwitchWait)
}

// runFiles は、どの種類も残りが無くなるまで作る。文の見直しが要るころになったら isMore = true で戻る。
func (g *semanticCacheGenerator) runFiles(ctx context.Context, query *find.FindQuery) (isMore bool, err error) {
	if g.files == nil {
		return false, nil
	}
	first := g.files.nextStage
	for n := range semanticFileStages {
		i := (first + n) % len(semanticFileStages)
		stage := semanticFileStages[i]
		if !g.wants(stage.kind) {
			continue
		}
		startedAt := time.Now()
		pace := semanticFilePace{}
		for isFirst := true; ; isFirst = false {
			remaining, err := g.runFileStage(ctx, stage, query, startedAt.Add(g.files.stageTime), isFirst, &pace)
			if err != nil {
				return false, err
			}
			if remaining == 0 {
				break
			}
			if time.Since(startedAt) >= g.files.stageTime {
				g.files.nextStage = (i + 1) % len(semanticFileStages)
				return true, nil
			}
		}
	}
	return false, nil
}

func (g *semanticCacheGenerator) wants(kind semantic_search.FileKind) bool {
	if kind.NeedsImageModel() && (g.files.imageModelVersion == "" || g.files.engineFailures >= semanticMaxEngineFailures) {
		return false
	}
	return len(g.kinds) == 0 || slices.Contains(g.kinds, string(kind))
}

// runFileStage は、サーバから受け取った一覧のファイルを semanticFilesPerExtractor 件まで作り、残っている数を返す。
// 一覧が無いか、古くなったか、使い切ったときは受け取り直す。
func (g *semanticCacheGenerator) runFileStage(ctx context.Context, stage semanticFileStage, query *find.FindQuery, until time.Time, isFirst bool, pace *semanticFilePace) (int, error) {
	kind := stage.kind
	list := g.files.lists[stage]
	if list != nil {
		g.dropDone(list)
	}
	isUsedUp := list != nil && len(list.files) == 0 && list.remaining > 0
	// 最近のものは、新しい記録を見つけるためなので、順番が来るたびに受け取り直す
	if list == nil || isUsedUp || (isFirst && stage.recentDays > 0) || time.Since(list.receivedAt) >= semanticFileListTime {
		fmt.Fprintf(g.out, cli_lang.Text("%s: まだ作っていない%sをサーバに問い合わせています（多いと数分かかります）\n", "%s: asking the server for %s that are not prepared yet (this takes minutes when there are many)\n"), g.userID, stage.label())
		if err := g.fetchFileList(ctx, stage, query); err != nil {
			return 0, err
		}
		list = g.files.lists[stage]
	}
	if len(list.files) == 0 {
		return 0, nil
	}
	if kind.NeedsImageModel() && g.files.releaseTexts != nil {
		g.files.releaseTexts()
	}
	files := list.files[:min(len(list.files), semanticFilesPerExtractor)]
	label := semanticFileKindLabel(kind)
	if isFirst && stage.recentDays > 0 {
		fmt.Fprintf(g.out, cli_lang.Text("%s: %sを、最近 %d 日のものから作ります\n", "%s: preparing %s from the last %d days\n"), g.userID, label, stage.recentDays)
	} else if isFirst {
		fmt.Fprintf(g.out, cli_lang.Text("%s: %sを作ります\n", "%s: preparing %s\n"), g.userID, label)
	}

	extractor := g.files.newExtractor(1)
	defer closeExtractor(ctx, extractor)
	batches := slices.Collect(slices.Chunk(files, semanticFilesPerBatch))
	// next は、計算している間に進めておく、次のまとまりの準備
	next := g.startPreparation(ctx, kind, batches[0], g.parallelism())
	defer func() { next.close(ctx) }()
	for i, batch := range batches {
		doneBefore, startedAt, setupBefore := len(g.files.done), time.Now(), g.texts.setupSpent
		current := next
		err := g.finishPreparation(ctx, extractor, current)
		if err == nil {
			following := []req_res.SemanticPendingFile{}
			if i+1 < len(batches) {
				following = batches[i+1]
			}
			next = g.startPreparation(ctx, kind, following, g.parallelism())
			err = g.computeFiles(ctx, kind, current.files, next)
			current.close(ctx)
		}
		count := g.files.counts[kind]
		count.Pending = max(0, count.Pending-(len(g.files.done)-doneBefore))
		g.files.counts[kind] = count
		if err != nil {
			return list.remaining, err
		}
		list.files = list.files[len(batch):]
		list.remaining -= len(batch)
		pace.spent += time.Since(startedAt) - (g.texts.setupSpent - setupBefore)
		pace.files += len(batch)
		g.printProgress(label, count.All, count.Pending, g.remainingTime(kind, *pace))
		if g.isTimeUp() {
			return list.remaining, errSemanticTimeLimit
		}
		if !g.wants(kind) {
			return 0, nil
		}
		if time.Now().After(until) {
			break
		}
	}
	return list.remaining, nil
}

// computeFiles は、ファイルを調べた結果を登録し、まだベクトルの無い文と画像だけを計算して送る。
//
// 先に結果を登録するので、同じ中身のファイルや、前に途中まで作ったファイルは、足りない分だけの計算で済む。
// next は、その間に進めている次のまとまりの準備。
func (g *semanticCacheGenerator) computeFiles(ctx context.Context, kind semantic_search.FileKind, prepared []preparedFile, next *filePreparation) error {
	entries := []req_res.SemanticFile{}
	texts := map[string]string{}
	type imageUse struct {
		image content_extractor.Image
		// files は、その画像の入っているファイル（entries の番号）
		files []int
	}
	images := map[string]*imageUse{}
	for _, p := range prepared {
		if !p.isPrepared {
			continue // 時間切れで、調べていない
		}
		file, result, err := p.file, p.result, p.err
		g.files.done[file.ID] = struct{}{}
		if err != nil {
			// 読めないだけかもしれない（使用中・外したディスク）ので、結果は残さず次の実行で試す
			g.files.failedCount++
			if errors.Is(err, errPluginSkipped) {
				continue
			}
			slog.Log(ctx, gkill_log.Warn, "error at extract file for semantic search", "id", fmt.Sprintf("%q", file.ID), "error", fmt.Sprintf("%q", err))
			continue
		}
		if result.Status.IsFailure() {
			g.files.failedCount++
			slog.Log(ctx, gkill_log.Info, "file could not be read for semantic search", "id", fmt.Sprintf("%q", file.ID), "status", string(result.Status), "reason", fmt.Sprintf("%q", result.Reason))
		}
		entry := req_res.SemanticFile{ID: file.ID, Kind: string(kind), Size: file.Size, ModTime: file.ModTime, Status: string(result.Status), Segments: []req_res.SemanticFileSegment{}}
		textTarget := semantic_search.TargetFile
		if kind == semantic_search.FileKindPlugin {
			textTarget = semantic_search.TargetText
		}
		for _, text := range result.Texts {
			key := semantic_search.KeyOfText(text.Content)
			texts[key] = text.Content
			entry.Segments = append(entry.Segments, req_res.SemanticFileSegment{Target: string(textTarget), Key: key, Locator: text.Locator, Excerpt: text.Content})
		}
		for _, image := range result.Images {
			entry.Segments = append(entry.Segments, req_res.SemanticFileSegment{Target: string(semantic_search.TargetImage), Key: image.Key, Locator: image.Locator})
			if images[image.Key] == nil {
				images[image.Key] = &imageUse{image: image}
			}
			images[image.Key].files = append(images[image.Key].files, len(entries))
		}
		entries = append(entries, entry)
	}
	missing, err := g.sendFiles(ctx, entries)
	if err != nil {
		return err
	}
	g.files.fileCount += len(entries)

	pendingTexts := []req_res.SemanticPendingText{}
	pendingImages := []string{}
	for _, key := range missing {
		if text, exist := texts[key]; exist {
			pendingTexts = append(pendingTexts, req_res.SemanticPendingText{Key: key, Text: text})
		} else if images[key] != nil && g.files.imageModelVersion != "" {
			pendingImages = append(pendingImages, key)
		}
	}
	if len(pendingTexts) != 0 {
		if _, err := g.computeAndSend(ctx, pendingTexts, map[string]struct{}{}, func(int) {
			// 文の多い文書では1つのまとまりに何分もかかるので、その間も出す。出すのはファイルの数で、まとまりの中の文の数ではない
			g.printProgress(semanticFileKindLabel(kind), g.files.counts[kind].All, g.files.counts[kind].Pending, 0)
		}); err != nil {
			return err
		}
	}

	vectors := []req_res.SemanticVector{}
	sendImages := func() error {
		if len(vectors) == 0 {
			return nil
		}
		defer func() { vectors = vectors[:0] }()
		return g.sendVectors(ctx, g.files.imageModelVersion, vectors)
	}
	broken := map[int]map[string]struct{}{}
	// compute は、縮めた画像を計算する。loadErr は、縮められなかった理由。error を返すのは、送れなかったときだけ
	compute := func(key string, content []byte, loadErr error) error {
		use, err := images[key], loadErr
		if err == nil {
			var vector []float32
			if vector, err = g.files.embedImage(ctx, content, use.image.IsAudio); err == nil {
				g.files.engineFailures = 0
				g.files.imageCount++
				vectors = append(vectors, req_res.SemanticVector{Key: key, Vector: semantic_search.EncodeVector(vector)})
				if len(vectors) >= semanticImagesPerSend {
					return sendImages()
				}
				return nil
			}
			if ctx.Err() == nil && !errors.Is(err, semantic_engine.ErrRejected) {
				// モデルの側の失敗。ファイルのせいにしない（次の実行でもう一度試す）
				g.files.engineFailures++
				g.files.failedCount++
				slog.Log(ctx, gkill_log.Warn, "error at embed image", "error", fmt.Sprintf("%q", err))
				if g.files.engineFailures >= semanticMaxEngineFailures {
					fmt.Fprintf(g.out, cli_lang.Text("%s: 画像用のモデルが動かないので、画像は作らずに続けます: %v\n", "%s: the image model does not work, so images are skipped: %v\n"), g.userID, err)
				}
				return nil
			}
		}
		if ctx.Err() != nil {
			return nil
		}
		if errors.Is(err, content_extractor.ErrTemporary) {
			g.files.failedCount++
			slog.Log(ctx, gkill_log.Warn, "error at load image for semantic search", "error", fmt.Sprintf("%q", err))
			return nil
		}
		g.files.failedCount++
		slog.Log(ctx, gkill_log.Info, "image could not be read for semantic search", "error", fmt.Sprintf("%q", err))
		for _, i := range use.files {
			if broken[i] == nil {
				broken[i] = map[string]struct{}{}
			}
			broken[i][key] = struct{}{}
		}
		return nil
	}
	isStopped := func() bool {
		return ctx.Err() != nil || g.isTimeUp() || g.files.engineFailures >= semanticMaxEngineFailures
	}
	loader := &imageLoader{}
	for _, key := range pendingImages {
		loader.images = append(loader.images, images[key].image)
	}
	defer loader.stop()
	suspicious := []string{} // 同時に縮めたせいで失敗したかもしれない画像
	for i, key := range pendingImages {
		if isStopped() {
			break
		}
		if g.parallelism() < 1 {
			next.pause() // 途中で CPU に替わったときなど
		}
		content, isConcurrent, err := loader.load(ctx, i, g.parallelism())
		if err != nil && isConcurrent {
			suspicious = append(suspicious, key)
			continue
		}
		if err := compute(key, content, err); err != nil {
			return err
		}
	}
	loader.stop()
	for _, key := range suspicious {
		if isStopped() {
			break // 登録した結果には残っているので、次の実行で作る
		}
		next.pause()
		content, err := images[key].image.Load(ctx)
		if err == nil {
			g.noteRecovered(ctx)
		}
		if err := compute(key, content, err); err != nil {
			return err
		}
	}
	if err := sendImages(); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}

	// 開けなかった画像を外して登録し直す。外さないと、次からも毎回「まだ作っていない」と数えられる
	corrected := []req_res.SemanticFile{}
	for i, keys := range broken {
		entry := entries[i]
		entry.Segments = slices.DeleteFunc(slices.Clone(entry.Segments), func(segment req_res.SemanticFileSegment) bool {
			_, isBroken := keys[segment.Key]
			return isBroken && segment.Target == string(semantic_search.TargetImage)
		})
		entry.Status = string(semantic_search.FileStatusPartial)
		if !slices.ContainsFunc(entry.Segments, func(segment req_res.SemanticFileSegment) bool {
			return segment.Locator != semantic_search.LocatorFileName
		}) {
			entry.Status = string(semantic_search.FileStatusBroken)
		}
		corrected = append(corrected, entry)
	}
	_, err = g.sendFiles(ctx, corrected)
	return err
}

func (g *semanticCacheGenerator) sendFiles(ctx context.Context, files []req_res.SemanticFile) ([]string, error) {
	if len(files) == 0 {
		return nil, nil
	}
	const path = "/api/add_semantic_files"
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), time.Minute)
	defer cancel()
	g.extendSession(ctx)
	response := &req_res.AddSemanticFilesResponse{}
	if err := g.client.post(ctx, path, &req_res.AddSemanticFilesRequest{SessionID: g.client.SessionID, LocaleName: addTagLocaleName, Files: files}, response); err != nil {
		return nil, err
	}
	return response.MissingKeys, semanticResponseError(path, response.Errors)
}
