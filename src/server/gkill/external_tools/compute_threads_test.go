package external_tools

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// threadsTester は、CPU の数ごとに決めた時間を返して、測った数を記録する。
type threadsTester struct {
	chooser  *threadsChooser
	measured []int
	seconds  map[int]float64
}

func newThreadsTester(t *testing.T, seconds map[int]float64) *threadsTester {
	tester := &threadsTester{seconds: seconds}
	tester.chooser = &threadsChooser{
		out: &bytes.Buffer{}, recordPath: filepath.Join(t.TempDir(), computeThreadsFileName), cpus: 8, program: "build 1",
		measure: func(_ context.Context, threads int) (float64, error) {
			tester.measured = append(tester.measured, threads)
			if tester.seconds[threads] == 0 {
				return 0, errors.New("did not work")
			}
			return tester.seconds[threads], nil
		},
	}
	return tester
}

func TestChooseThreads(t *testing.T) {
	for name, c := range map[string]struct {
		seconds map[int]float64
		want    int
	}{
		"全部使うのが一番速い":        {map[int]float64{2: 10, 4: 7, 8: 5}, 8},
		"差が小さければ少ないほう":      {map[int]float64{2: 10, 4: 7.5, 8: 7.4}, 4},
		"全部使うと遅い（遅いコアが混ざる）": {map[int]float64{2: 6, 4: 8, 8: 12}, 2},
		"動かなかった数は使わない":      {map[int]float64{4: 7}, 4},
		"1つも測れない":           {nil, 4},
	} {
		t.Run(name, func(t *testing.T) {
			tester := newThreadsTester(t, c.seconds)
			if got := tester.chooser.choose(t.Context(), "cpu", 4, 2, 8); got != c.want {
				t.Errorf("CPU の数 = %d, want %d", got, c.want)
			}
			if !slices.Equal(tester.measured, []int{2, 4, 8}) {
				t.Errorf("測った数 = %v", tester.measured)
			}
			if tester.chooser.choose(t.Context(), "cpu", 4, 2, 8); (len(tester.measured) == 3) != (c.seconds != nil) {
				t.Errorf("2回目までに測った数 = %v（測れていれば、2回目は測らない）", tester.measured)
			}
		})
	}
}

// 計算する装置ごとに覚え、プログラムか CPU の数が変わったら測り直す。
func TestChooseThreadsRemembers(t *testing.T) {
	tester := newThreadsTester(t, map[int]float64{1: 0.1, 4: 0.1})
	choose := func(key string) int { return tester.chooser.choose(t.Context(), key, 4, 1) }
	if got := []int{choose("cpu"), choose("gpu|a|default"), choose("cpu")}; !slices.Equal(got, []int{1, 1, 1}) || len(tester.measured) != 4 {
		t.Fatalf("CPU の数 = %v、測った数 = %v", got, tester.measured)
	}
	tester.seconds = map[int]float64{1: 0.4, 4: 0.1}
	for _, change := range []func(){func() { tester.chooser.program = "build 2" }, func() { tester.chooser.cpus = 16 }} {
		change()
		tester.measured = nil
		if got := choose("cpu"); got != 4 || len(tester.measured) != 2 {
			t.Errorf("CPU の数 = %d、測った数 = %v", got, tester.measured)
		}
	}
	tester.measured = nil
	if got := tester.chooser.choose(t.Context(), "one", 1, 1, 0); got != 1 || len(tester.measured) != 0 {
		t.Errorf("候補が1つだけのとき: CPU の数 = %d、測った数 = %v", got, tester.measured)
	}
}

// 利用者が止めたら、次の回に測り直す。プロセスごと止められたら、次の回は測らずに、普段の数を使う。
func TestChooseThreadsStopped(t *testing.T) {
	tester := newThreadsTester(t, map[int]float64{1: 0.1, 4: 0.4})
	ctx, cancel := context.WithCancel(t.Context())
	measure := tester.chooser.measure
	tester.chooser.measure = func(ctx context.Context, threads int) (float64, error) {
		cancel()
		return 0, ctx.Err()
	}
	if got := tester.chooser.choose(ctx, "cpu", 4, 1); got != 4 {
		t.Errorf("止めたとき: CPU の数 = %d", got)
	}
	tester.chooser.measure = measure
	if got := tester.chooser.choose(t.Context(), "cpu", 4, 1); got != 1 {
		t.Errorf("止めた次の回: CPU の数 = %d（測り直していない）", got)
	}

	tester.measured = nil
	tester.chooser.save(t.Context(), computeThreadsRecord{CPUs: 8, Program: "build 1", Threads: map[string]int{}, Trying: "cpu"})
	for range 2 {
		if got := tester.chooser.choose(t.Context(), "cpu", 4, 1); got != 4 || len(tester.measured) != 0 {
			t.Errorf("プロセスごと止められた次の回: CPU の数 = %d、測った数 = %v", got, tester.measured)
		}
	}
}

func TestMeasureTextThreads(t *testing.T) {
	embed := func(context.Context, string) ([]float32, error) { return nil, errors.New("did not work") }
	if _, err := measureTextThreads(t.Context(), embed, 3); err == nil {
		t.Error("計算できないのに、測れたことになった")
	}
}

// --remeasure は、保存した結果だけを消す。無くても失敗にしない。
func TestForgetFastestWay(t *testing.T) {
	text, image := SemanticModel{Dir: t.TempDir()}, SemanticImageModel{Dir: t.TempDir()}
	measured := []string{filepath.Join(text.Dir, computeThreadsFileName), filepath.Join(text.Dir, textDeviceFileName), filepath.Join(image.Dir, computeThreadsFileName), filepath.Join(image.Dir, imageDeviceFileName)}
	model := filepath.Join(image.Dir, semanticImageModelFile)
	for _, path := range append(measured, model) {
		if err := os.WriteFile(path, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := ForgetFastestWay(text, image); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range measured {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Errorf("%s が残っている: %v", filepath.Base(path), err)
		}
	}
	if _, err := os.Stat(model); err != nil {
		t.Errorf("モデルまで消えた: %v", err)
	}
	if err := ForgetFastestWay(text, SemanticImageModel{}); err != nil {
		t.Errorf("画像用のモデルが無いとき: %v", err)
	}
}
