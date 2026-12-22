package external_tools

import (
	"context"
	"errors"
	"io"
	"path/filepath"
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
	chosen := chooseImageDevice(t.Context(), io.Discard, recordPath, devices, func(_ context.Context, id string) (float64, []float32, error) {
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
	if _, measured := chooseWith(t, path, []semantic_engine.Device{fast}, results); len(measured) != 2 {
		t.Fatalf("measured = %v", measured)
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

// install_tools が入れたのではないプログラム（Termux のパッケージなど）では、GPU を使わない。
func TestChooseImageDeviceUsesOnlyInstalledProgram(t *testing.T) {
	model := SemanticImageModel{Dir: t.TempDir(), Program: filepath.Join(t.TempDir(), "llama-server")}
	if chosen := model.ChooseImageDevice(t.Context(), io.Discard, 1); chosen != (ImageDevice{}) {
		t.Errorf("chosen = %+v", chosen)
	}
}
