package external_tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

type fakeMeasurement struct {
	seconds float64
	vector  []float32
	err     error
}

var (
	sameVector      = []float32{1, 0}
	differentVector = []float32{0.9, 0.43589}
)

// chooseWith は、決まった測定結果で装置を選び、選んだものと測った装置の ID を返す。
func chooseWith(t *testing.T, recordPath string, devices []semantic_engine.Device, results map[string]fakeMeasurement) (ImageDevice, []string) {
	t.Helper()
	measured := []string{}
	chosen := chooseImageDevice(t.Context(), io.Discard, recordPath, "build 1", devices, func(_ context.Context, id string) (float64, []float32, error) {
		measured = append(measured, id)
		result := results[id]
		return result.seconds, result.vector, result.err
	})
	return chosen, measured
}

func TestChooseImageDevice(t *testing.T) {
	fast, builtIn := semantic_engine.Device{ID: "Vulkan0", Name: "Fast GPU"}, semantic_engine.Device{ID: "Vulkan1", Name: "Built-in GPU"}
	cpu := fakeMeasurement{seconds: 8, vector: sameVector}
	for name, c := range map[string]struct {
		devices []semantic_engine.Device
		results map[string]fakeMeasurement
		wantID  string
	}{
		"一番速い GPU を選ぶ": {[]semantic_engine.Device{builtIn, fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 0.1, vector: sameVector}, "Vulkan1": {seconds: 2, vector: sameVector}}, "Vulkan0"},
		"ちょうど2倍なら GPU":              {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 4, vector: sameVector}}, "Vulkan0"},
		"2倍より遅ければ CPU":              {[]semantic_engine.Device{builtIn}, map[string]fakeMeasurement{"": cpu, "Vulkan1": {seconds: 4.1, vector: sameVector}}, ""},
		"CPU と違う値になる GPU は使わない":     {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 0.1, vector: differentVector}}, ""},
		"測れなかった GPU は使わない":          {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": cpu, "Vulkan0": {err: errors.New("out of memory")}}, ""},
		"CPU を測れなければ、確かめられないので CPU": {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": {err: errors.New("x")}, "Vulkan0": {seconds: 0.1, vector: sameVector}}, ""},
	} {
		if chosen, _ := chooseWith(t, filepath.Join(t.TempDir(), imageDeviceFileName), c.devices, c.results); chosen.ID != c.wantID {
			t.Errorf("%s: %+v", name, chosen)
		}
	}
	if chosen, measured := chooseWith(t, "unused", nil, nil); chosen != (ImageDevice{}) || len(measured) != 0 {
		t.Errorf("GPU が無いのに測っている: %+v %v", chosen, measured)
	}
}

// 測るのは、初めてのときと、GPU の顔ぶれが変わったときだけ。
func TestChooseImageDeviceRemembersMeasurement(t *testing.T) {
	path := filepath.Join(t.TempDir(), imageDeviceFileName)
	fast := semantic_engine.Device{ID: "Vulkan0", Name: "Fast GPU"}
	results := map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {err: errors.New("in use")}}

	// 一時的に使えないだけかもしれないので、失敗した結果は覚えない
	// （GPU が動かなければ、時間のかかる CPU は測らない）
	for range 3 {
		if _, measured := chooseWith(t, path, []semantic_engine.Device{fast}, results); !slices.Equal(measured, []string{"Vulkan0"}) {
			t.Fatalf("measured = %v", measured)
		}
	}
	results["Vulkan0"] = fakeMeasurement{seconds: 0.1, vector: sameVector}
	if chosen, measured := chooseWith(t, path, []semantic_engine.Device{fast}, results); chosen.ID != "Vulkan0" || len(measured) != 2 {
		t.Fatalf("chosen = %+v measured = %v", chosen, measured)
	}

	// 番号は起動のたびに変わりうるので、名前で見分ける
	moved := semantic_engine.Device{ID: "Vulkan1", Name: "Fast GPU"}
	chosen, measured := chooseWith(t, path, []semantic_engine.Device{moved}, results)
	if want := (ImageDevice{ID: "Vulkan1", Name: "Fast GPU", SecondsPerImage: 0.1, CPUSecondsPerImage: 8}); chosen != want || len(measured) != 0 {
		t.Errorf("chosen = %+v measured = %v", chosen, measured)
	}

	results["Vulkan1"] = fakeMeasurement{seconds: 8, vector: sameVector}
	added := []semantic_engine.Device{fast, {ID: "Vulkan1", Name: "Another GPU"}}
	if _, measured := chooseWith(t, path, added, results); len(measured) != 3 {
		t.Errorf("GPU を足したのに測り直していない: %v", measured)
	}
}

// 時間の上限まで終わらない GPU は、次も試さない（毎回その時間だけ待つことになる）。
func TestChooseImageDeviceRemembersTooSlowGPU(t *testing.T) {
	path := filepath.Join(t.TempDir(), imageDeviceFileName)
	devices := []semantic_engine.Device{{ID: "Vulkan0", Name: "Slow GPU"}}
	results := map[string]fakeMeasurement{"Vulkan0": {err: fmt.Errorf("not ready: %w", context.DeadlineExceeded)}}
	for _, want := range [][]string{{"Vulkan0"}, {}} {
		if chosen, measured := chooseWith(t, path, devices, results); chosen.ID != "" || !slices.Equal(measured, want) {
			t.Errorf("chosen = %+v measured = %v, want %v", chosen, measured, want)
		}
	}
}

// 測っている途中でプロセスごと止められた端末（スマホでメモリが足りないときなど）では、2回で GPU をあきらめる。
// あきらめないと、毎回同じところで止まり、画像のデータがいつまでも作られない。
func TestChooseImageDeviceGivesUpAfterInterruptions(t *testing.T) {
	path := filepath.Join(t.TempDir(), imageDeviceFileName)
	devices := []semantic_engine.Device{{ID: "Vulkan0", Name: "Phone GPU"}}
	choose := func(program string, measure measureFunc) (ImageDevice, string) {
		out := bytes.Buffer{}
		chosen := chooseImageDevice(t.Context(), &out, path, program, devices, measure)
		return chosen, out.String()
	}
	killed := func(context.Context, string) (float64, []float32, error) { panic("killed") }
	for range imageDeviceMaxInterrupted {
		func() {
			defer func() {
				if recover() == nil {
					t.Error("測っていない")
				}
			}()
			choose("build 1", killed)
		}()
	}
	if chosen, out := choose("build 1", killed); chosen != (ImageDevice{}) || !strings.Contains(out, "GPU は使いません") {
		t.Errorf("chosen = %+v out = %s", chosen, out)
	}

	// プログラムが新しくなったら（Termux では pkg upgrade）、もう一度測る。測り終えたら、止まった回数は残らない
	works := func(_ context.Context, id string) (float64, []float32, error) {
		if id == "" {
			return 8, sameVector, nil
		}
		return 1, sameVector, nil
	}
	for range 2 {
		if chosen, _ := choose("build 2", works); chosen.ID != "Vulkan0" {
			t.Errorf("chosen = %+v", chosen)
		}
	}

	// 利用者が止めたとき（Ctrl+C）は、数えない
	ctx, cancel := context.WithCancel(t.Context())
	chooseImageDevice(ctx, io.Discard, path, "build 3", devices, func(ctx context.Context, _ string) (float64, []float32, error) {
		cancel()
		return 0, nil, ctx.Err()
	})
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("止めただけの記録が残っている: %v", err)
	}
}

// 端末のドライバーを指すリンクは、作り直しても、別のものを指していても、正しいものになる。
func TestLinkFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Android でだけ使う（Windows ではリンクを作る権限が要る）")
	}
	path := filepath.Join(t.TempDir(), "android_gpu", "libvulkan.so")
	for _, source := range []string{"/old/libvulkan.so", androidVulkanLibrary, androidVulkanLibrary} {
		if err := linkFile(source, path); err != nil {
			t.Fatal(err)
		}
		if got, err := os.Readlink(path); err != nil || got != source {
			t.Errorf("link = %q, %v, want %q", got, err, source)
		}
	}
}

// Termux のパッケージのような、install_tools が入れたのではないプログラムでも GPU を探す。
func TestChooseImageDeviceUsesProgramOutsideModelDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("シェルスクリプトをプログラムの代わりにする")
	}
	program := filepath.Join(t.TempDir(), "llama-server")
	script := "#!/bin/sh\necho '  Vulkan0: Phone GPU (7000 MiB, 6000 MiB free)'\n"
	if err := os.WriteFile(program, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	model := SemanticImageModel{Dir: t.TempDir(), Program: program}
	record := imageDeviceRecord{GPUs: []string{"Phone GPU"}, Program: programBuild(program), Device: "Phone GPU", SecondsPerImage: 1, CPUSecondsPerImage: 8}
	if err := writeImageDeviceRecord(filepath.Join(model.Dir, imageDeviceFileName), record); err != nil {
		t.Fatal(err)
	}
	if chosen := model.ChooseImageDevice(t.Context(), io.Discard, 1); chosen.ID != "Vulkan0" {
		t.Errorf("chosen = %+v", chosen)
	}
}
