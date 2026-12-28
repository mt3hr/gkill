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
	second  []float32 // nil でなければ、2回目に計算した値
	err     error
}

var (
	sameVector      = []float32{1, 0}
	differentVector = []float32{0.9, 0.43589}
	phoneGPU        = semantic_engine.Device{ID: "Vulkan0", Name: "Phone GPU"}
)

// deviceTester は、決まった測定結果で装置を選ぶ。結果のキーは「装置の ID/方法」で、無ければ「装置の ID」（CPU は空文字）。
type deviceTester struct {
	path     string
	program  string
	devices  []semantic_engine.Device
	results  map[string]fakeMeasurement
	onTry    func(device ImageDevice) // nil でなければ、測る前に呼ぶ
	measured []string                 // 最後の choose で測ったもの
	out      string
}

func (d *deviceTester) choose(ctx context.Context) ImageDevice {
	d.measured = []string{}
	out := bytes.Buffer{}
	defer func() { d.out = out.String() }()
	chooser := &imageDeviceChooser{out: &out, recordPath: d.path, program: d.program, devices: d.devices,
		measure: func(ctx context.Context, device ImageDevice) (float64, [][]float32, error) {
			key := device.ID
			if device.ID != "" {
				key += "/" + device.Method
			}
			d.measured = append(d.measured, key)
			if d.onTry != nil {
				d.onTry(device)
			}
			if err := ctx.Err(); err != nil {
				return 0, nil, err
			}
			result, ok := d.results[key]
			if !ok {
				result = d.results[device.ID]
			}
			vectors := [][]float32{result.vector}
			if result.second != nil {
				vectors = append(vectors, result.second)
			}
			return result.seconds, vectors, result.err
		}}
	return chooser.choose(ctx)
}

func newDeviceTester(t *testing.T, devices []semantic_engine.Device, results map[string]fakeMeasurement) *deviceTester {
	t.Helper()
	return &deviceTester{path: filepath.Join(t.TempDir(), imageDeviceFileName), program: "build 1", devices: devices, results: results}
}

func TestChooseImageDevice(t *testing.T) {
	fast, builtIn := semantic_engine.Device{ID: "Vulkan0", Name: "Fast GPU"}, semantic_engine.Device{ID: "Vulkan1", Name: "Built-in GPU"}
	cpu := fakeMeasurement{seconds: 8, vector: sameVector}
	crash, wrong := fakeMeasurement{err: errors.New("crash")}, fakeMeasurement{seconds: 0.1, vector: differentVector}
	for name, c := range map[string]struct {
		devices            []semantic_engine.Device
		results            map[string]fakeMeasurement
		wantID, wantMethod string
	}{
		"一番速い GPU を選ぶ": {[]semantic_engine.Device{builtIn, fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 0.1, vector: sameVector}, "Vulkan1": {seconds: 2, vector: sameVector}}, "Vulkan0", "default"},
		"一番速い方法を選ぶ": {[]semantic_engine.Device{fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 6, vector: sameVector}, "Vulkan0/no_fa_coopmat": {seconds: 5, vector: sameVector}}, "Vulkan0", "no_fa_coopmat"},
		"差が小さければ、機能を減らさない方法のまま": {[]semantic_engine.Device{fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 5, vector: sameVector}, "Vulkan0/default": {seconds: 5.2, vector: sameVector}}, "Vulkan0", "default"},
		"そのままでは動かない・違う値になる GPU でも、正しく動く方法で使う": {[]semantic_engine.Device{fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": wrong, "Vulkan0/default": crash, "Vulkan0/no_fa_coopmat_f16_dot": {seconds: 7, vector: sameVector}}, "Vulkan0", "no_fa_coopmat_f16_dot"},
		"CPU より遅ければ CPU":         {[]semantic_engine.Device{builtIn}, map[string]fakeMeasurement{"": cpu, "Vulkan1": {seconds: 8.1, vector: sameVector}}, "", ""},
		"どの方法でも違う値になる GPU は使わない": {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": cpu, "Vulkan0": wrong}, "", ""},
		"計算するたびに値が変わる GPU は使わない": {[]semantic_engine.Device{fast},
			map[string]fakeMeasurement{"": cpu, "Vulkan0": {seconds: 0.1, vector: sameVector, second: differentVector}}, "", ""},
		"測れなかった GPU は使わない":          {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": cpu, "Vulkan0": crash}, "", ""},
		"CPU を測れなければ、確かめられないので CPU": {[]semantic_engine.Device{fast}, map[string]fakeMeasurement{"": crash, "Vulkan0": {seconds: 0.1, vector: sameVector}}, "", ""},
	} {
		if chosen := newDeviceTester(t, c.devices, c.results).choose(t.Context()); chosen.ID != c.wantID || chosen.Method != c.wantMethod {
			t.Errorf("%s: %+v", name, chosen)
		}
	}
	tester := newDeviceTester(t, nil, nil)
	if chosen := tester.choose(t.Context()); chosen != (ImageDevice{}) || len(tester.measured) != 0 {
		t.Errorf("GPU が無いのに測っている: %+v %v", chosen, tester.measured)
	}
}

// CPU は、熱くなると何倍も遅くなることがある。初めの CPU のほうが速かったときは、GPU の後にもう一度測って比べる。
func TestChooseImageDeviceMeasuresHotCPU(t *testing.T) {
	tester := newDeviceTester(t, []semantic_engine.Device{phoneGPU}, map[string]fakeMeasurement{"": {seconds: 6, vector: sameVector}, "Vulkan0": {seconds: 8, vector: sameVector}})
	tester.onTry = func(device ImageDevice) {
		if device.ID != "" {
			tester.results[""] = fakeMeasurement{seconds: 20, vector: sameVector}
		}
	}
	if chosen := tester.choose(t.Context()); chosen.ID != "Vulkan0" || chosen.CPUSecondsPerImage != 20 {
		t.Errorf("chosen = %+v", chosen)
	}
}

// 測るのは、初めてのときと、GPU の顔ぶれ・プログラム・試す方法が変わったときだけ。
func TestChooseImageDeviceRemembersMeasurement(t *testing.T) {
	fast := semantic_engine.Device{ID: "Vulkan0", Name: "Fast GPU"}
	tester := newDeviceTester(t, []semantic_engine.Device{fast}, map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {err: errors.New("in use")}})
	all := 1 + len(gpuMethods)

	// 一時的に使えないだけかもしれないので、どの方法でも失敗したら次の回に試し直す
	if tester.choose(t.Context()); len(tester.measured) != all {
		t.Fatalf("measured = %v", tester.measured)
	}
	tester.results["Vulkan0"] = fakeMeasurement{seconds: 0.1, vector: sameVector}
	tester.results["Vulkan0/default"] = fakeMeasurement{err: errors.New("crash")}
	if chosen := tester.choose(t.Context()); chosen.Method != "no_fa" || len(tester.measured) != all {
		t.Fatalf("chosen = %+v measured = %v", chosen, tester.measured)
	}

	// 1つでも動いた方法があれば、ほかの方法の失敗は試し直さない。番号は起動のたびに変わりうるので、名前で見分ける
	tester.devices = []semantic_engine.Device{{ID: "Vulkan1", Name: "Fast GPU"}}
	want := ImageDevice{ID: "Vulkan1", Name: "Fast GPU", Method: "no_fa", SecondsPerImage: 0.1, CPUSecondsPerImage: 8}
	if chosen := tester.choose(t.Context()); chosen != want || len(tester.measured) != 0 {
		t.Errorf("chosen = %+v measured = %v", chosen, tester.measured)
	}

	tester.results["Vulkan1"] = fakeMeasurement{seconds: 8, vector: sameVector}
	tester.devices = []semantic_engine.Device{fast, {ID: "Vulkan1", Name: "Another GPU"}}
	// ほかの GPU よりずっと遅い GPU では、1つの方法だけを試す
	if tester.choose(t.Context()); len(tester.measured) != 1+len(gpuMethods)+1 {
		t.Errorf("GPU を足したのに測り直していない: %v", tester.measured)
	}
	tester.program = "build 2"
	if tester.choose(t.Context()); len(tester.measured) == 0 {
		t.Error("プログラムが新しくなったのに測り直していない")
	}
	for cpus, isMeasured := range map[int]bool{0: false, runtime.NumCPU(): false, runtime.NumCPU() + 1: true} { // 0 は、CPU の数を保存していなかったときの記録
		record, ok := readImageDeviceRecord(tester.path)
		if record.CPUs = cpus; !ok || writeImageDeviceRecord(tester.path, record) != nil {
			t.Fatal("記録を書き換えられない")
		}
		if tester.choose(t.Context()); (len(tester.measured) != 0) != isMeasured {
			t.Errorf("測ったときの CPU の数が %d のとき、測ったもの = %v", cpus, tester.measured)
		}
	}
	// 方法を増やす前の形の記録（is_done も methods も無い）は使わない
	if err := os.WriteFile(tester.path, []byte(`{"gpus":["Another GPU","Fast GPU"],"program":"build 2","device":"","seconds_per_image":8,"cpu_seconds_per_image":8}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if tester.choose(t.Context()); len(tester.measured) == 0 {
		t.Error("試す方法が増えたのに測り直していない")
	}
}

// どの方法でもずっと動かない GPU は、何回か試したらあきらめる（毎回、全部の方法を試すのを待つことになる）。
func TestChooseImageDeviceGivesUpBrokenGPU(t *testing.T) {
	tester := newDeviceTester(t, []semantic_engine.Device{phoneGPU}, map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {err: errors.New("crash")}})
	for run := range imageDeviceMaxFailedRuns + 1 {
		tester.choose(t.Context())
		if isMeasured := len(tester.measured) != 0; isMeasured != (run < imageDeviceMaxFailedRuns) {
			t.Errorf("%d 回目: measured = %v", run+1, tester.measured)
		}
	}
}

// 時間の上限まで終わらない GPU は、ほかの方法も試さず、次の回も試さない（毎回その時間だけ待つことになる）。
func TestChooseImageDeviceRemembersTooSlowGPU(t *testing.T) {
	tester := newDeviceTester(t, []semantic_engine.Device{phoneGPU}, map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {err: fmt.Errorf("not ready: %w", context.DeadlineExceeded)}})
	for _, want := range [][]string{{"", "Vulkan0/default"}, {}} {
		if chosen := tester.choose(t.Context()); chosen.ID != "" || !slices.Equal(tester.measured, want) {
			t.Errorf("chosen = %+v measured = %q, want %q", chosen, tester.measured, want)
		}
	}
}

// 測っている途中でプロセスごと止められたら（スマホでメモリが足りないときなど）、次の回は、止まった方法を飛ばして続きから試す。
// 2回止まったら残りは試さず、それまでに測れた中から選ぶ。飛ばさないと、毎回同じところで止まり、画像のデータがいつまでも作られない。
func TestChooseImageDeviceResumesAfterStopped(t *testing.T) {
	tester := newDeviceTester(t, []semantic_engine.Device{phoneGPU}, map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {seconds: 7, vector: sameVector}})
	chooseAndStopAt := func(method string) {
		t.Helper()
		tester.onTry = func(device ImageDevice) {
			if device.Method == method {
				panic("killed")
			}
		}
		defer func() {
			tester.onTry = nil
			if recover() == nil {
				t.Errorf("%s を測っていない", method)
			}
		}()
		tester.choose(t.Context())
	}
	chooseAndStopAt("no_fa")
	chooseAndStopAt("no_fa_coopmat")
	if want := []string{"", "Vulkan0/no_fa_coopmat"}; !slices.Equal(tester.measured, want) {
		t.Errorf("続きから試していない: %q", tester.measured)
	}
	if chosen := tester.choose(t.Context()); chosen.Method != "default" || chosen.ID != "Vulkan0" || len(tester.measured) != 0 || !strings.Contains(tester.out, "残りの方法は試しません") {
		t.Errorf("chosen = %+v measured = %q out = %s", chosen, tester.measured, tester.out)
	}
	// プログラムが新しくなったら（Termux では pkg upgrade）、もう一度全部試す
	tester.program = "build 2"
	if tester.choose(t.Context()); len(tester.measured) != 1+len(gpuMethods) {
		t.Errorf("measured = %q", tester.measured)
	}
}

// 利用者が止めたとき（Ctrl+C）は、止まった回数に数えない。測れた分は残し、次の回は続きから試す。
func TestChooseImageDeviceResumesAfterCancel(t *testing.T) {
	tester := newDeviceTester(t, []semantic_engine.Device{phoneGPU}, map[string]fakeMeasurement{"": {seconds: 8, vector: sameVector}, "Vulkan0": {seconds: 7, vector: sameVector}})
	for range imageDeviceMaxStopped + 1 {
		ctx, cancel := context.WithCancel(t.Context())
		tester.onTry = func(device ImageDevice) {
			if device.Method == "no_fa" {
				cancel()
			}
		}
		if chosen := tester.choose(ctx); chosen != (ImageDevice{}) {
			t.Errorf("chosen = %+v", chosen)
		}
		cancel()
	}
	tester.onTry = nil
	if chosen := tester.choose(t.Context()); chosen.ID != "Vulkan0" || len(tester.measured) != len(gpuMethods) || slices.Contains(tester.measured, "Vulkan0/default") {
		t.Errorf("chosen = %+v measured = %q", chosen, tester.measured)
	}
}

// 選んだ方法は、実際に計算するときの設定に入る。保存した結果が別の方法の結果にならないよう、id は重ならない。
func TestImageEngineConfigUsesMethod(t *testing.T) {
	model := SemanticImageModel{Dir: t.TempDir(), Program: "llama-server"}
	ids := map[string]struct{}{}
	for _, method := range gpuMethods {
		ids[method.id] = struct{}{}
		config := model.ImageEngineConfig(1, ImageDevice{ID: "Vulkan0", Method: method.id})
		if config.Device != "Vulkan0" || config.NoFlashAttention != method.noFlashAttention || !slices.Equal(config.DisabledGPUFeatures, method.disabledFeatures) {
			t.Errorf("%s: %+v", method.id, config)
		}
	}
	if len(ids) != len(gpuMethods) {
		t.Errorf("同じ id の方法がある: %v", ids)
	}
	if config := model.ImageEngineConfig(1, ImageDevice{Method: "no_fa"}); config.Device != "" || config.NoFlashAttention {
		t.Errorf("CPU: %+v", config)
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
	record := imageDeviceRecord{GPUs: []string{"Phone GPU"}, Program: programBuild(program), IsDone: true, Device: "Phone GPU", Method: "no_fa", SecondsPerImage: 1, CPUSecondsPerImage: 8}
	for _, method := range gpuMethods {
		record.Methods = append(record.Methods, method.id)
	}
	if err := writeImageDeviceRecord(filepath.Join(model.Dir, imageDeviceFileName), record); err != nil {
		t.Fatal(err)
	}
	if chosen := model.ChooseImageDevice(t.Context(), io.Discard, 1); chosen.ID != "Vulkan0" || chosen.Method != "no_fa" {
		t.Errorf("chosen = %+v", chosen)
	}
}
