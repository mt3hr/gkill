package external_tools

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// 文を計算する装置を選ぶ部分。選び方は画像と同じ（semantic_image_device.go）。違うのは、CPU では llama-server ではなく
// gkill の中（semantic.Model）で計算することと、GPU で計算するときだけ、モデルを llama.cpp の読む形に変換すること。
//
// documents/adr/0136-compute-texts-on-the-fastest-device.md

const (
	// TextBatch は、GPU で同時に計算する文の数。16 にしても速さはほとんど変わらず、使うメモリーが増える（ADR-0136 のベンチ）
	TextBatch = 8
	// textDeviceFileName は、測った結果を置くファイル。文用のモデルのフォルダーに置く
	textDeviceFileName = "text_device.json"
	// textDeviceMinCosine は、CPU で計算した値との近さの下限。同じ重みで計算するので、正しく動いた GPU では 0.9999 以上だった（ADR-0136 のベンチ）
	textDeviceMinCosine = 0.999
	// ggufFilePrefix は、GPU で計算するために変換したモデルのファイル名の先頭。後ろに semantic.GGUFVersion が付く
	ggufFilePrefix = "gpu_model_v"
)

func textDeviceTarget(vectorSize int) *deviceTarget {
	return &deviceTarget{
		name: "text",
		intro: func() string {
			return cli_lang.Text("文を一番速く計算できる方法を探します。CPU と GPU でいろいろな方法を試すので、数分かかることがあります（結果を保存するので、次からは試しません）\n",
				"looking for the fastest way to compute texts. Several ways are tried on the CPU and GPUs, which can take several minutes (the result is saved, so this is done only once)\n")
		},
		speed:     TextSpeed,
		minCosine: textDeviceMinCosine, vectorSize: vectorSize,
	}
}

// TextSpeed は、文を計算する速さとして画面に出す言葉。
func TextSpeed(secondsPerText float64) string {
	if secondsPerText <= 0 {
		return ""
	}
	return fmt.Sprintf(cli_lang.Text("1秒に約%.1f件", "about %.1f texts per second"), 1/secondsPerText)
}

// ChooseTextDevice は、この端末で文を一番速く計算できる装置と計算のしかたを返す。ゼロ値なら CPU（gkill の中で計算する）。
// program は llama-server の場所、workers は CPU で同時に計算する数（ChooseTextThreads）。
func (m SemanticModel) ChooseTextDevice(ctx context.Context, out io.Writer, model *semantic.Model, program string, workers int, gkillVersion string) ImageDevice {
	devices, err := semantic_engine.ListDevices(ctx, program, gpuLibraryDir())
	if ctx.Err() != nil {
		return ImageDevice{} // 止められただけで、GPU を調べられなかったのではない
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, cli_lang.Text("GPU を調べられなかったので使いません: %s\n", "the GPU could not be checked, so it is not used: %s\n"), semantic_engine.ErrorSummary(err))
		slog.Log(ctx, gkill_log.Warn, "error at list devices for semantic search", "target", "text", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}
	}
	chooser := &imageDeviceChooser{
		target: textDeviceTarget(model.Dim()), out: out, recordPath: filepath.Join(m.Dir, textDeviceFileName), devices: devices,
		// CPU の速さは gkill のバージョンで、GPU の速さと値は変換のしかたでも変わる
		program: fmt.Sprintf("%s|%s|%s%d", programBuild(program), gkillVersion, ggufFilePrefix, semantic.GGUFVersion),
		prepare: func(ctx context.Context) error { return m.PrepareTextEngine(ctx, model) },
		measure: func(ctx context.Context, device ImageDevice) (float64, [][]float32, error) {
			if device.ID == "" {
				ctx, cancel := context.WithTimeout(ctx, imageDeviceCPUTimeout)
				defer cancel()
				return measureTexts(ctx, func(ctx context.Context) ([]float32, error) {
					return embedTextsOnCPU(ctx, model.EmbedDocument, workers)
				})
			}
			ctx, cancel := context.WithTimeout(ctx, imageDeviceGPUTimeout)
			defer cancel()
			return measureTextEngine(ctx, model, m.TextEngineConfig(program, device))
		},
	}
	chosen := chooser.choose(ctx)
	if chosen.ID == "" && chooser.record.IsDone {
		// CPU のほうが速い端末では使わないので、保存容量を空ける。測り直すときは、また作る
		if err := m.removeTextEngineModels(""); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at remove model for gpu", "error", fmt.Sprintf("%q", err))
		}
	}
	return chosen
}

func ggufFileName() string { return fmt.Sprintf("%s%d.gguf", ggufFilePrefix, semantic.GGUFVersion) }

// TextEngineConfig は、文を GPU で計算する設定を返す。先に PrepareTextEngine を呼ぶこと。
func (m SemanticModel) TextEngineConfig(program string, device ImageDevice) semantic_engine.Config {
	// GPU が計算するので、CPU は1つで足りる
	return onDevice(semantic_engine.Config{Program: program, Model: filepath.Join(m.Dir, ggufFileName()), Threads: 1, TextBatch: TextBatch}, device)
}

// PrepareTextEngine は、モデルを llama.cpp の読む形に変換しておく（1秒ほど。約 143 MB。ベンチ）。もうあれば何もしない。
func (m SemanticModel) PrepareTextEngine(ctx context.Context, model *semantic.Model) error {
	name := ggufFileName()
	path := filepath.Join(m.Dir, name)
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		return nil
	}
	if err := m.removeTextEngineModels(name); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at remove old model for gpu", "error", fmt.Sprintf("%q", err))
	}
	return model.WriteGGUF(ctx, path)
}

// removeTextEngineModels は、変換したモデルのうち、keep でないもの（前のバージョンと、書きかけ）を消す。
func (m SemanticModel) removeTextEngineModels(keep string) error {
	entries, err := os.ReadDir(m.Dir)
	if err != nil {
		return err
	}
	errs := []error{}
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), ggufFilePrefix) || entry.Name() == keep {
			continue
		}
		if err := os.Remove(filepath.Join(m.Dir, entry.Name())); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// SampleTexts は、装置の速さと、正しく動くかを見るための文（TextBatch 個）。記録には短いメモも、上限まで長い文書もあるので、半分ずつにする。
func SampleTexts() []string {
	sentences := []string{
		"今日は近所の公園まで散歩して、帰りに本屋で新しい小説を買った。", "夕方は雨だったので、家で料理をして早めに休んだ。",
		"会議の前に資料を読み直して、質問を3つにまとめておく。", "The train was late, so I walked along the river and took some photos.",
		"来月の旅行は、海の見える宿と、朝の市場を中心に予定を立てる。", "部屋の片付けをしていたら、昔の手紙とノートが出てきた。",
	}
	texts := []string{}
	for i := range TextBatch {
		text := sentences[i%len(sentences)]
		if i%2 == 1 {
			long := strings.Builder{}
			for n := range 40 { // 文の長さの上限（512語）を超える
				long.WriteString(sentences[(i+n)%len(sentences)])
			}
			text = long.String()
		}
		texts = append(texts, text)
	}
	return texts
}

// embedTextsOnCPU は、SampleTexts を workers 個ずつ同時に計算し、ベクトルをつなげて返す。
func embedTextsOnCPU(ctx context.Context, embed func(ctx context.Context, text string) ([]float32, error), workers int) ([]float32, error) {
	texts := SampleTexts()
	vectors, errs := make([][]float32, len(texts)), make([]error, len(texts))
	slots, running := make(chan struct{}, max(1, workers)), sync.WaitGroup{}
	for i, text := range texts {
		slots <- struct{}{}
		running.Go(func() {
			vectors[i], errs[i] = embed(ctx, text)
			<-slots
		})
	}
	running.Wait()
	return joinVectors(vectors), errors.Join(errs...)
}

func joinVectors(vectors [][]float32) []float32 {
	joined := []float32{}
	for _, vector := range vectors {
		joined = append(joined, vector...)
	}
	return joined
}

// measureTextEngine は、config で動かした llama-server で、文1件にかかる時間と、計算するたびに返ったベクトルを返す。
func measureTextEngine(ctx context.Context, model *semantic.Model, config semantic_engine.Config) (secondsPerText float64, vectors [][]float32, err error) {
	engine, err := semantic_engine.Start(ctx, config)
	if err != nil {
		return 0, nil, err
	}
	defer func() { err = errors.Join(err, engine.Close()) }()
	tokens := [][]int32{}
	for _, text := range SampleTexts() {
		tokens = append(tokens, model.DocumentTokens(text))
	}
	embed := func(ctx context.Context) ([]float32, error) {
		vectors, err := engine.EmbedTokens(ctx, tokens)
		return joinVectors(vectors), err
	}
	// 1回目は、GPU 向けの準備の時間が入るので、時間には数えない
	first, err := embed(ctx)
	if err != nil {
		return 0, nil, err
	}
	secondsPerText, vectors, err = measureTexts(ctx, embed)
	return secondsPerText, append(vectors, first), err
}

// measureTexts は、SampleTexts をまとめて計算する embed を繰り返し、1件あたりの時間を返す。
func measureTexts(ctx context.Context, embed func(ctx context.Context) ([]float32, error)) (secondsPerText float64, vectors [][]float32, err error) {
	const enough = 2 * time.Second // 速い GPU では、測るたびの差をならすために続ける
	startedAt := time.Now()
	for len(vectors) == 0 || time.Since(startedAt) < enough {
		vector, err := embed(ctx)
		if err != nil {
			return 0, nil, err
		}
		vectors = append(vectors, vector)
	}
	return time.Since(startedAt).Seconds() / float64(len(vectors)*len(SampleTexts())), vectors, nil
}
