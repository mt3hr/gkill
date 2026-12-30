package common

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// fakeTextEngine は、番号の列をそのままベクトルにする llama-server のモック。
type fakeTextEngine struct {
	embed    func(call int, texts [][]int32) error // nil でなければ、失敗させるかを決める
	calls    int
	closed   int
	maxBatch int
}

func (e *fakeTextEngine) EmbedTokens(_ context.Context, texts [][]int32) ([][]float32, error) {
	e.calls++
	e.maxBatch = max(e.maxBatch, len(texts))
	if e.embed != nil {
		if err := e.embed(e.calls, texts); err != nil {
			return nil, err
		}
	}
	vectors := [][]float32{}
	for _, text := range texts {
		vectors = append(vectors, []float32{float32(text[0])})
	}
	return vectors, nil
}

func (e *fakeTextEngine) Close() error { e.closed++; return nil }

// textEmbedderTester は、CPU と GPU のどちらで計算したかを数える。どちらも、文の長さを値にする。
type textEmbedderTester struct {
	*textEmbedder
	engine   *fakeTextEngine
	out      bytes.Buffer
	onCPU    int
	chosen   int
	started  int
	released int
}

func newTextEmbedderTester(t *testing.T, gpuAfter time.Duration, device external_tools.ImageDevice) *textEmbedderTester {
	t.Helper()
	t.Cleanup(cli_lang.SetJapaneseForTest(true))
	e := &textEmbedderTester{engine: &fakeTextEngine{}}
	e.textEmbedder = &textEmbedder{
		out: &e.out, gpuAfter: gpuAfter, gpuAgain: gpuAfter,
		embed: func(ctx context.Context, text string) ([]float32, error) {
			e.onCPU++ // 同時に1つしか計算しない
			return []float32{float32(len(text))}, ctx.Err()
		},
		chooseWorkers: func() int { return 1 },
		tokenize:      func(text string) []int32 { return []int32{int32(len(text))} },
		chooseDevice:  func(context.Context) external_tools.ImageDevice { e.chosen++; return device },
		start: func(context.Context, external_tools.ImageDevice) (textEngine, error) {
			e.started++
			return e.engine, nil
		},
		releaseOther: func() { e.released++ },
	}
	return e
}

var testTextGPU = external_tools.ImageDevice{ID: "Vulkan0", Name: "Test GPU", SecondsPerImage: 0.01, CPUSecondsPerImage: 1}

func sampleTextsOf(count int) []string {
	texts := []string{}
	for i := range count {
		texts = append(texts, strings.Repeat("a", i+1))
	}
	return texts
}

func never() bool { return false }

// computeAll は、全部の文に1回ずつ、正しい値が返ることを確かめる。
func (e *textEmbedderTester) computeAll(t *testing.T, texts []string) {
	t.Helper()
	counts := make([]int, len(texts))
	e.compute(t.Context(), texts, never, func(i int, vector []float32, err error) {
		counts[i]++
		if err != nil || len(vector) != 1 || vector[0] != float32(len(texts[i])) {
			t.Errorf("%d 番目 = %v, %v", i, vector, err)
		}
	})
	if slices.ContainsFunc(counts, func(count int) bool { return count != 1 }) {
		t.Errorf("文ごとの結果の数 = %v", counts)
	}
}

// 少しの文では、測定も GPU の起動もしない。CPU で計算した時間が上限を超えたら、その続きから GPU で計算する。
func TestTextEmbedderUsesGPUOnlyForManyTexts(t *testing.T) {
	few := newTextEmbedderTester(t, time.Hour, testTextGPU)
	few.computeAll(t, sampleTextsOf(30))
	if few.onCPU != 30 || few.chosen != 0 || few.started != 0 || few.released != 0 {
		t.Errorf("少しの文なのに GPU を使おうとしている: %+v", few)
	}

	many := newTextEmbedderTester(t, 20*time.Millisecond, testTextGPU)
	embed := many.embed
	many.embed = func(ctx context.Context, text string) ([]float32, error) {
		time.Sleep(5 * time.Millisecond)
		return embed(ctx, text)
	}
	many.computeAll(t, sampleTextsOf(50))
	if many.onCPU == 0 || many.onCPU > 10 || many.chosen != 1 || many.started != 1 || many.released != 1 {
		t.Errorf("途中から GPU に替わっていない: %+v", many)
	}
	if many.engine.maxBatch != external_tools.TextBatch {
		t.Errorf("まとめて渡した数 = %d", many.engine.maxBatch)
	}
	if out := many.out.String(); !strings.Contains(out, "Test GPU") || !strings.Contains(out, "1秒に約100.0件") {
		t.Errorf("出力 = %q", out)
	}

	// 止めた後は、また CPU から始める。装置は選び直さない
	if err := many.Close(); err != nil || many.engine.closed != 1 {
		t.Errorf("止めていない: %v", err)
	}
	many.gpuAgain = 10 * time.Millisecond
	many.onCPU = 0
	many.computeAll(t, sampleTextsOf(1))
	if many.onCPU != 1 || many.started != 1 {
		t.Errorf("1文だけなのに、また起動した: %+v", many)
	}
	many.computeAll(t, sampleTextsOf(50))
	if many.chosen != 1 || many.started != 2 {
		t.Errorf("選んだ回数 = %d、起動した回数 = %d", many.chosen, many.started)
	}
}

// CPU のほうが速い端末と、CPU だけを使う指定では、ずっと CPU で計算する。
func TestTextEmbedderStaysOnCPU(t *testing.T) {
	slowGPU := newTextEmbedderTester(t, 0, external_tools.ImageDevice{})
	cpuOnly := newTextEmbedderTester(t, 0, testTextGPU)
	cpuOnly.chooseDevice = nil
	for name, e := range map[string]*textEmbedderTester{"CPU のほうが速い": slowGPU, "CPU だけ": cpuOnly} {
		for range 2 {
			e.computeAll(t, sampleTextsOf(20))
		}
		if e.onCPU != 40 || e.started != 0 || e.chosen > 1 {
			t.Errorf("%s: %+v", name, e)
		}
	}
}

// GPU が失敗しても、同じ文を CPU で計算するので、文は1つも失われない。
func TestTextEmbedderContinuesOnCPU(t *testing.T) {
	stopped, rejected := errors.New("connection refused"), semantic_engine.ErrRejected
	// 計算できるはずの文は、番号が必ず大きい（モックの番号は文の長さ）
	isSample := func(texts [][]int32) bool { return texts[0][0] > 60 }
	for name, c := range map[string]struct {
		startErr  error
		embed     func(call int, texts [][]int32) error
		wantOnCPU int
		isGivenUp bool
	}{
		"起動できない": {startErr: stopped, wantOnCPU: 40, isGivenUp: true},
		"途中で止まった": {embed: func(call int, _ [][]int32) error {
			if call == 3 {
				return stopped
			}
			return nil
		}, wantOnCPU: 40 - 16, isGivenUp: true},
		"何を渡しても断られる": {embed: func(int, [][]int32) error { return rejected }, wantOnCPU: 40, isGivenUp: true},
		"1つのまとまりだけ断られる": {embed: func(call int, _ [][]int32) error {
			if call == 2 {
				return rejected
			}
			return nil
		}, wantOnCPU: 8},
		"計算できるはずの文のほかは、続けて断られる": {embed: func(_ int, texts [][]int32) error {
			if isSample(texts) {
				return nil
			}
			return rejected
		}, wantOnCPU: 40, isGivenUp: true},
	} {
		e := newTextEmbedderTester(t, 0, testTextGPU)
		e.engine.embed = c.embed
		if c.startErr != nil {
			e.start = func(context.Context, external_tools.ImageDevice) (textEngine, error) { return nil, c.startErr }
		}
		e.computeAll(t, sampleTextsOf(40))
		if isGivenUp := !e.canUseGPU(); e.onCPU != c.wantOnCPU || isGivenUp != c.isGivenUp {
			t.Errorf("%s: CPU で計算した数 = %d, want %d、GPU をやめたか = %v", name, e.onCPU, c.wantOnCPU, isGivenUp)
		}
		if isTold := strings.Contains(e.out.String(), "CPU で続けます"); isTold != c.isGivenUp {
			t.Errorf("%s: 出力 = %q", name, e.out.String())
		}
		if c.isGivenUp && c.startErr == nil && e.engine.closed != 1 {
			t.Errorf("%s: 使わない llama-server が動いたまま", name)
		}
	}
}

// 利用者が止めたときは、GPU の失敗とは扱わない。時間切れなら、次のまとまりに進まない。
func TestTextEmbedderStops(t *testing.T) {
	for name, stopAt := range map[string]string{"測っている途中": "choose", "起動の途中": "start", "計算の途中": "embed"} {
		e := newTextEmbedderTester(t, 0, testTextGPU)
		ctx, cancel := context.WithCancel(t.Context())
		choose, start := e.chooseDevice, e.start
		e.chooseDevice = func(ctx context.Context) external_tools.ImageDevice {
			if stopAt == "choose" {
				cancel()
				return external_tools.ImageDevice{}
			}
			return choose(ctx)
		}
		e.start = func(ctx context.Context, device external_tools.ImageDevice) (textEngine, error) {
			if stopAt == "start" {
				cancel()
				return nil, ctx.Err()
			}
			return start(ctx, device)
		}
		e.engine.embed = func(int, [][]int32) error { cancel(); return ctx.Err() }
		succeeded := 0
		e.compute(ctx, sampleTextsOf(20), never, func(_ int, _ []float32, err error) {
			if err == nil {
				succeeded++
			}
		})
		cancel()
		if succeeded != 0 || !e.canUseGPU() || strings.Contains(e.out.String(), "CPU で") && stopAt == "choose" || strings.Contains(e.out.String(), "続けます") {
			t.Errorf("%s: 計算した数 = %d、出力 = %q", name, succeeded, e.out.String())
		}
	}

	e := newTextEmbedderTester(t, 0, testTextGPU)
	computed := 0
	e.compute(t.Context(), sampleTextsOf(100), func() bool { return computed >= 16 }, func(int, []float32, error) { computed++ })
	if computed != 16 {
		t.Errorf("時間切れの後も計算した: %d 件", computed)
	}
}

// サーバとのやり取りも通して、途中で GPU が動かなくなっても、全部の文のデータが1回で揃うことを見る。
func TestGenerateSemanticCacheOnGPU(t *testing.T) {
	e := newTextEmbedderTester(t, 0, testTextGPU)
	e.engine.embed = func(call int, _ [][]int32) error {
		if call == 5 {
			return errors.New("stopped")
		}
		return nil
	}
	fake, generator, _ := newFakeSemanticServer(t, 150, 100)
	generator.texts = e.textEmbedder
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.stored) != 150 || generator.computedCount != 150 || generator.rejectedCount != 0 || e.onCPU != 150-4*external_tools.TextBatch {
		t.Errorf("保存 %d 件 計算 %d 件 断られた %d 件 CPU %d 件", len(fake.stored), generator.computedCount, generator.rejectedCount, e.onCPU)
	}
}

// 画像と録音を作る番が来たら、文用の llama-server を止める。文書の番では止めない（文書には画像も入っている）。
func TestGenerateSemanticFilesReleasesTextEngine(t *testing.T) {
	_, generator, _, _ := newFakeFileServer(t)
	released := 0
	generator.files.releaseTexts = func() { released++ }
	generator.kinds = []string{"document"}
	if err := generator.run(t.Context(), nil); err != nil || released != 0 {
		t.Errorf("文書の番で止めた回数 = %d, %v", released, err)
	}
	generator.kinds = []string{"image"}
	if err := generator.run(t.Context(), nil); err != nil || released == 0 {
		t.Errorf("画像の番で止めていない: %v", err)
	}
}
