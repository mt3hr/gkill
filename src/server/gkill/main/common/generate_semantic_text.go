package common

// generate_semantic_cache のうち、文（記録の文・ファイルの中の文・プラグインの本文）のベクトルを計算する部分。
//
// CPU では gkill の中（semantic.Model）で、GPU では llama-server で計算する。同じモデルの同じ重みなので、混ざっても検索結果は変わらない。
// GPU は、初めてのときに数分の測定が、毎回の起動に数秒がかかるので、CPU でしばらく計算しても終わらないときだけ使う。
//
// documents/adr/0136-compute-texts-on-the-fastest-device.md

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

const (
	// semanticTextGPUAfter は、文を CPU で計算した時間の合計がこれを超えたら GPU を使う（毎日の少しの追加分では、測定も GPU の起動もしない）
	semanticTextGPUAfter = 30 * time.Second
	// semanticTextGPUAgain は、GPU で計算する途中で画像に譲って止めた後に、また GPU を使うまでの時間。測定は済んでいて、起動の数秒だけで済む
	semanticTextGPUAgain = 5 * time.Second
	// semanticMaxTextRejections 回続けて GPU が文を断ったら、残りは CPU で計算する
	semanticMaxTextRejections = 3
)

// textEngine は動いている文用の llama-server（semantic_engine.Engine）。
type textEngine interface {
	EmbedTokens(ctx context.Context, texts [][]int32) ([][]float32, error)
	Close() error
}

// textEmbedder は文のベクトルを、この端末で一番速い装置で計算する。GPU が動かなくなったら、同じ文から CPU で続ける。
type textEmbedder struct {
	out io.Writer
	// embed は CPU で1つの文を計算する。chooseWorkers は、それをいくつ同時にするか。初めての端末では測るので、計算する文があるときだけ呼ぶ
	embed         func(ctx context.Context, text string) ([]float32, error)
	chooseWorkers func() int
	// tokenize は、GPU に渡す番号の列にする
	tokenize func(text string) []int32
	// chooseDevice は一番速い装置を選ぶ。nil なら CPU だけを使う
	chooseDevice func(ctx context.Context) external_tools.ImageDevice
	start        func(ctx context.Context, device external_tools.ImageDevice) (textEngine, error)
	// releaseOther は、GPU のメモリーを空けるために、画像用のモデルを止める。nil なら何もしない
	releaseOther func()
	// gpuAfter は semanticTextGPUAfter、gpuAgain は semanticTextGPUAgain
	gpuAfter, gpuAgain time.Duration

	isDeviceChosen bool
	device         external_tools.ImageDevice
	engine         textEngine
	// cpuSpent は、GPU を最後に止めてから、CPU で計算した時間
	cpuSpent   time.Duration
	rejections int
	// setupSpent は、装置を測るのと llama-server の起動にかかった時間。残り時間の目安に混ぜないために数える
	setupSpent time.Duration
}

// newTextEmbedder は文を計算する部品を作る。program は llama-server の場所で、空なら CPU だけを使う。
func newTextEmbedder(ctx context.Context, out io.Writer, installed external_tools.SemanticModel, model *semantic.Model, program string, gkillVersion string) *textEmbedder {
	e := &textEmbedder{
		out: out, embed: model.EmbedDocument, tokenize: model.DocumentTokens, gpuAfter: semanticTextGPUAfter, gpuAgain: semanticTextGPUAgain,
		chooseWorkers: sync.OnceValue(func() int { return installed.ChooseTextThreads(ctx, out, model, gkillVersion) }),
	}
	if program == "" {
		return e
	}
	e.chooseDevice = func(ctx context.Context) external_tools.ImageDevice {
		return installed.ChooseTextDevice(ctx, out, model, program, e.chooseWorkers(), gkillVersion)
	}
	e.start = func(ctx context.Context, device external_tools.ImageDevice) (textEngine, error) {
		if err := installed.PrepareTextEngine(ctx, model); err != nil {
			return nil, err
		}
		return semantic_engine.Start(ctx, installed.TextEngineConfig(program, device))
	}
	return e
}

// compute は texts を計算し、できたものから onResult を呼ぶ（順番は変わることがある。同時には呼ばない）。
// ctx が終わるか isStopped が true になったら、新しい文には進まずに戻る。
func (e *textEmbedder) compute(ctx context.Context, texts []string, isStopped func() bool, onResult func(i int, vector []float32, err error)) {
	for from := 0; from < len(texts) && ctx.Err() == nil && !isStopped(); {
		report := func(i int, vector []float32, err error) { onResult(from+i, vector, err) }
		rest := texts[from:]
		if !e.useGPU(ctx) {
			from += e.computeOnCPU(ctx, rest, isStopped, report)
			continue
		}
		rest = rest[:min(len(rest), external_tools.TextBatch)]
		vectors, err := e.computeOnGPU(ctx, rest)
		if err != nil {
			// GPU が断った文も、CPU なら計算できる
			from += e.computeOnCPU(ctx, rest, isStopped, report)
			continue
		}
		for i, vector := range vectors {
			report(i, vector, nil)
		}
		from += len(rest)
	}
}

// canUseGPU は、これから GPU を使うことがあるか。
func (e *textEmbedder) canUseGPU() bool {
	return e.chooseDevice != nil && (!e.isDeviceChosen || e.device.ID != "")
}

// isGPUTime は、CPU で計算した時間の合計が spent のとき、GPU を使うころか。
func (e *textEmbedder) isGPUTime(spent time.Duration) bool {
	if e.isDeviceChosen {
		return e.canUseGPU() && spent >= e.gpuAgain
	}
	return e.canUseGPU() && spent >= e.gpuAfter
}

// useGPU は、次の文を GPU で計算するか。使うころになっていたら、装置を選び、llama-server を起動する。
func (e *textEmbedder) useGPU(ctx context.Context) bool {
	if e.engine != nil {
		return true
	}
	if !e.isGPUTime(e.cpuSpent) {
		return false
	}
	startedAt := time.Now()
	defer func() { e.setupSpent += time.Since(startedAt) }()
	if e.releaseOther != nil {
		e.releaseOther()
	}
	if !e.isDeviceChosen {
		device := e.chooseDevice(ctx)
		if ctx.Err() != nil {
			return false // 測っている途中で止められた
		}
		e.isDeviceChosen, e.device = true, device
		if device.ID == "" {
			_, _ = fmt.Fprint(e.out, cli_lang.Text("文は CPU で計算します\n", "texts are computed on the CPU\n"))
			return false
		}
		_, _ = fmt.Fprintf(e.out, cli_lang.Text("文は %s で計算します（%s。CPU では%s）\n", "texts are computed on %s (%s; %s on the CPU)\n"),
			device.Label(), external_tools.TextSpeed(device.SecondsPerImage), external_tools.TextSpeed(device.CPUSecondsPerImage))
	}
	engine, err := e.start(ctx, e.device)
	if err != nil {
		if ctx.Err() == nil {
			e.giveUpGPU(ctx, err)
		}
		return false
	}
	e.engine = engine
	return true
}

// computeOnGPU は、まとめて計算する。失敗したら、この先も GPU を使えるかを見分ける。
func (e *textEmbedder) computeOnGPU(ctx context.Context, texts []string) ([][]float32, error) {
	vectors, err := e.engine.EmbedTokens(ctx, e.tokenizeAll(texts))
	if err == nil {
		e.rejections = 0
		return vectors, nil
	}
	if ctx.Err() != nil {
		return nil, err
	}
	if errors.Is(err, semantic_engine.ErrRejected) {
		// メモリーが足りないときも、文が悪いときと同じ形の失敗になる。計算できるはずの文で見分ける
		e.rejections++
		if e.rejections < semanticMaxTextRejections {
			if _, sampleErr := e.engine.EmbedTokens(ctx, e.tokenizeAll(external_tools.SampleTexts())); sampleErr == nil || ctx.Err() != nil {
				slog.Log(ctx, gkill_log.Warn, "error at embed texts on gpu", "device", fmt.Sprintf("%q", e.device.Name), "error", fmt.Sprintf("%q", err))
				return nil, err
			}
		}
	}
	e.giveUpGPU(ctx, err)
	return nil, err
}

// giveUpGPU は、この回の残りを CPU で計算することにする。次の回は、また GPU を試す。
func (e *textEmbedder) giveUpGPU(ctx context.Context, err error) {
	_, _ = fmt.Fprintf(e.out, cli_lang.Text("%s で文を計算できなかったので、残りは CPU で続けます: %s\n", "%s could not compute texts, so the rest is computed on the CPU: %s\n"), e.device.Name, semantic_engine.ErrorSummary(err))
	slog.Log(ctx, gkill_log.Warn, "error at embed texts on gpu, so the rest is computed on cpu", "device", fmt.Sprintf("%q", e.device.Name), "error", fmt.Sprintf("%q", errors.Join(err, e.Close())))
	e.device = external_tools.ImageDevice{}
}

func (e *textEmbedder) tokenizeAll(texts []string) [][]int32 {
	tokens := make([][]int32, len(texts))
	for i, text := range texts {
		tokens[i] = e.tokenize(text)
	}
	return tokens
}

// computeOnCPU は texts を前から順に計算し、手を付けた数を返す。GPU を使うころになったら、途中でも戻る。
func (e *textEmbedder) computeOnCPU(ctx context.Context, texts []string, isStopped func() bool, onResult func(i int, vector []float32, err error)) int {
	type result struct {
		i      int
		vector []float32
		err    error
	}
	workerCount := e.chooseWorkers() // 測ることがあるので、計算した時間には数えない
	startedAt := time.Now()
	defer func() { e.cpuSpent += time.Since(startedAt) }()
	isGPUTime := func() bool {
		return e.engine == nil && e.isGPUTime(e.cpuSpent+time.Since(startedAt))
	}
	jobs, results := make(chan int), make(chan result)
	started := 0
	go func() {
		defer close(jobs)
		for i := range texts {
			if isStopped() || (i > 0 && isGPUTime()) {
				return
			}
			select {
			case jobs <- i:
				started = i + 1
			case <-ctx.Done():
				return
			}
		}
	}()
	workers := sync.WaitGroup{}
	for range workerCount {
		workers.Go(func() {
			for i := range jobs {
				vector, err := e.embed(ctx, texts[i])
				results <- result{i: i, vector: vector, err: err}
			}
		})
	}
	go func() {
		workers.Wait()
		close(results)
	}()
	for r := range results {
		onResult(r.i, r.vector, r.err)
	}
	return started // 書き終えてから jobs が閉じ、その後に results が閉じるので、ここで読める
}

// Close は llama-server を止める。次に文を計算するときは、CPU から始める。
func (e *textEmbedder) Close() error {
	if e.engine == nil {
		return nil
	}
	engine := e.engine
	e.engine, e.cpuSpent = nil, 0
	return engine.Close()
}
