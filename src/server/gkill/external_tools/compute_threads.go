package external_tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

const (
	// computeThreadsFileName は、使う CPU の数を測った結果を置くファイル。モデルのフォルダーに置く
	computeThreadsFileName = "compute_threads.json"
	// computeThreadsMinGain は、一番速い数より何倍まで遅くてよいか。その中で一番少ない数を使う（空いた CPU を、次のファイルの準備とほかのプログラムに回す）
	computeThreadsMinGain = 1.1
	// textThreadsMeasureTime は、文の計算を同時に進める数を1つ試す時間
	textThreadsMeasureTime = 2 * time.Second
	// textThreadsKey は、文の計算の結果を保存する名前
	textThreadsKey = "text"
)

// defaultComputeThreads は、測れなかったときに使う CPU の数。
func defaultComputeThreads() int { return max(1, runtime.NumCPU()/2) }

// computeThreadsRecord は、測った結果の保存の形。CPUs か Program が今と違えば測り直す。
type computeThreadsRecord struct {
	CPUs    int    `json:"cpus"`
	Program string `json:"program"`
	// Threads は「計算する装置と方法」→ 使う CPU の数
	Threads map[string]int `json:"threads"`
	// Trying は今測っているもの。測り終えると消すので、残っていれば、途中でプロセスごと止まった
	Trying string `json:"trying,omitempty"`
}

// threadsChooser は、CPU をいくつ使うと一番速いかを、この端末で1回だけ測る。
//
// コアの数だけでは決められない。速いコアと遅いコアが混ざった端末では、全部使うとかえって遅くなることがある。
type threadsChooser struct {
	out io.Writer
	// label は、何の計算かを画面に出す言葉
	label      string
	recordPath string
	cpus       int
	program    string
	// measure は、CPU を threads 個使ったときの、1件にかかる時間を返す
	measure func(ctx context.Context, threads int) (secondsPerItem float64, err error)
}

// choose は key の計算に使う数を返す。候補が1つか、測れなければ fallback。
func (c *threadsChooser) choose(ctx context.Context, key string, fallback int, candidates ...int) int {
	// 小さい順に、同じ数は1回だけ試す
	candidates = append(candidates, fallback)
	slices.Sort(candidates)
	candidates = slices.DeleteFunc(slices.Compact(candidates), func(n int) bool { return n < 1 })
	if len(candidates) <= 1 {
		return fallback
	}
	record := computeThreadsRecord{}
	content, err := os.ReadFile(c.recordPath)
	if err != nil || json.Unmarshal(content, &record) != nil || record.CPUs != c.cpus || record.Program != c.program || record.Threads == nil {
		record = computeThreadsRecord{CPUs: c.cpus, Program: c.program, Threads: map[string]int{}}
	}
	if stopped := record.Trying; stopped != "" {
		// 前の回に、測っている途中でこのプロセスごと止められた（メモリが足りないときなど）。測り直すと、また止まる
		record.Trying = ""
		record.Threads[stopped] = fallback
		c.save(ctx, record)
	}
	if threads := record.Threads[key]; threads > 0 {
		return threads
	}

	_, _ = fmt.Fprintf(c.out, cli_lang.Text("%sの計算で、CPU をいくつ使うと一番速いかを測ります（結果を保存するので、次からは測りません）\n", "measuring how many CPU cores to use for %s (the result is saved, so this is done only once)\n"), c.label)
	record.Trying = key
	c.save(ctx, record)
	seconds := map[int]float64{}
	fastest := 0.0
	for _, threads := range candidates {
		measured, err := c.measure(ctx, threads)
		if ctx.Err() != nil {
			break
		}
		slog.Log(ctx, gkill_log.Info, "measured cpu threads for semantic search", "key", fmt.Sprintf("%q", key), "threads", threads, "seconds", measured, "error", fmt.Sprintf("%v", err))
		if err != nil || !(measured > 0) {
			continue
		}
		seconds[threads] = measured
		if fastest == 0 || measured < fastest {
			fastest = measured
		}
	}
	record.Trying = ""
	chosen := fallback
	if ctx.Err() == nil && fastest > 0 {
		chosen = candidates[slices.IndexFunc(candidates, func(n int) bool { return seconds[n] > 0 && seconds[n] <= fastest*computeThreadsMinGain })]
		record.Threads[key] = chosen
	}
	c.save(ctx, record) // 止められたか、1つも測れなかったときは、次の回にもう一度測る
	return chosen
}

func (c *threadsChooser) save(ctx context.Context, record computeThreadsRecord) {
	content, err := json.Marshal(record)
	if err == nil {
		err = os.WriteFile(c.recordPath, content, 0o644)
	}
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at save measured cpu threads", "error", fmt.Sprintf("%q", err))
	}
}

// ForgetFastestWay は、測って保存した「一番速い計算のしかた」を消す。次に計算するときに測り直す。
func ForgetFastestWay(text SemanticModel, image SemanticImageModel) error {
	paths := []string{filepath.Join(text.Dir, computeThreadsFileName), filepath.Join(text.Dir, textDeviceFileName)}
	if image.Dir != "" {
		paths = append(paths, filepath.Join(image.Dir, computeThreadsFileName), filepath.Join(image.Dir, imageDeviceFileName))
	}
	var errs []error
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// ChooseImageThreads は、画像と音声を device で計算するときに使う CPU の数を返す。初めてのときに測る（GPU なら数秒、CPU なら1分ほど）。
func (m SemanticImageModel) ChooseImageThreads(ctx context.Context, out io.Writer, device ImageDevice) int {
	cpus := runtime.NumCPU()
	key, candidates := "cpu", []int{cpus / 4, cpus}
	if device.ID != "" {
		// GPU が計算するので、CPU は1つで足りることが多い
		key, candidates = "gpu|"+device.Name+"|"+device.Method, []int{1}
	}
	chooser := &threadsChooser{
		out: out, label: cli_lang.Text("画像と録音", "images and recordings"), recordPath: filepath.Join(m.Dir, computeThreadsFileName), cpus: cpus, program: programBuild(m.Program),
		measure: func(ctx context.Context, threads int) (float64, error) {
			timeout := imageDeviceCPUTimeout
			if device.ID != "" {
				timeout = imageDeviceGPUTimeout
			}
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			seconds, _, err := measureImageDevice(ctx, m.ImageEngineConfig(threads, device))
			return seconds, err
		},
	}
	return chooser.choose(ctx, key, defaultComputeThreads(), candidates...)
}

// ChooseTextThreads は、いくつの文を同時に計算すると一番速いかを返す（1つの文は CPU を1つ使う）。初めてのときに測る（数秒）。
// 文は gkill が計算するので、gkill のバージョンが変わったときも測り直す。
func (m SemanticModel) ChooseTextThreads(ctx context.Context, out io.Writer, model *semantic.Model, gkillVersion string) int {
	cpus := runtime.NumCPU()
	chooser := &threadsChooser{
		out: out, label: cli_lang.Text("文", "texts"), recordPath: filepath.Join(m.Dir, computeThreadsFileName), cpus: cpus, program: m.Version + "|" + gkillVersion,
		measure: func(ctx context.Context, threads int) (float64, error) {
			return measureTextThreads(ctx, model.EmbedDocument, threads)
		},
	}
	return chooser.choose(ctx, textThreadsKey, defaultComputeThreads(), cpus/4, cpus)
}

// measureTextThreads は、threads 個の文を同時に計算し続けたときの、1件あたりの時間を返す。
func measureTextThreads(ctx context.Context, embed func(ctx context.Context, text string) ([]float32, error), threads int) (float64, error) {
	const text = "今日は近所の公園まで散歩して、帰りに本屋で新しい小説を買った。夕方は雨だったので、家で料理をして早めに休んだ。"
	counts, errs := make([]int, threads), make([]error, threads)
	workers := sync.WaitGroup{}
	startedAt := time.Now()
	for i := range threads {
		workers.Go(func() {
			for errs[i] == nil && time.Since(startedAt) < textThreadsMeasureTime {
				if _, errs[i] = embed(ctx, text); errs[i] == nil {
					counts[i]++
				}
			}
		})
	}
	workers.Wait()
	total := 0
	for i, count := range counts {
		if errs[i] != nil {
			return 0, errs[i]
		}
		total += count
	}
	return time.Since(startedAt).Seconds() / float64(total), nil
}
