package external_tools

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// 装置の選び方は画像と同じもの（semantic_image_device_test.go）。文で違うのは、値の近さを1文ずつ見ることと、準備が要ること。
func TestChooseDeviceForTexts(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	cpu := []float32{1, 0, 0, 1}
	for name, c := range map[string]struct {
		gpu        fakeMeasurement
		prepareErr error
		wantID     string
		wantTried  int
	}{
		"GPU のほうが速い":      {gpu: fakeMeasurement{seconds: 0.01, vector: cpu}, wantID: "Vulkan0", wantTried: 1 + len(gpuMethods)},
		"CPU のほうが速い":      {gpu: fakeMeasurement{seconds: 2, vector: cpu}, wantTried: 2 + len(gpuMethods)},
		"1つの文だけ値が違う":      {gpu: fakeMeasurement{seconds: 0.01, vector: []float32{1, 0, 1, 0}}, wantTried: 1 + len(gpuMethods)},
		"画像なら許す小さなずれでも違う": {gpu: fakeMeasurement{seconds: 0.01, vector: []float32{1, 0, 0.1, 0.995}}, wantTried: 1 + len(gpuMethods)},
		"文の数が足りない":        {gpu: fakeMeasurement{seconds: 0.01, vector: []float32{1, 0}}, wantTried: 1 + len(gpuMethods)},
		"動かない":            {gpu: fakeMeasurement{err: errors.New("crash")}, wantTried: 1 + len(gpuMethods)},
		"モデルを変換できない":      {gpu: fakeMeasurement{seconds: 0.01, vector: cpu}, prepareErr: errors.New("no space left"), wantTried: 0},
	} {
		tried, out := 0, bytes.Buffer{}
		chooser := &imageDeviceChooser{
			target: textDeviceTarget(2), out: &out, recordPath: filepath.Join(t.TempDir(), textDeviceFileName), devices: []semantic_engine.Device{phoneGPU},
			prepare: func(context.Context) error { return c.prepareErr },
			measure: func(_ context.Context, device ImageDevice) (float64, [][]float32, error) {
				tried++
				if device.ID == "" {
					return 1, [][]float32{cpu}, nil
				}
				return c.gpu.seconds, [][]float32{c.gpu.vector}, c.gpu.err
			},
		}
		if chosen := chooser.choose(t.Context()); chosen.ID != c.wantID || tried != c.wantTried {
			t.Errorf("%s: chosen = %+v、測った数 = %d, want %d\n%s", name, chosen, tried, c.wantTried, out.String())
		}
		if c.prepareErr != nil {
			if !strings.Contains(out.String(), "no space left") {
				t.Errorf("%s: 理由が出ていない: %s", name, out.String())
			}
			// 次の回は、もう一度試す
			c.prepareErr = nil
			if chosen := chooser.choose(t.Context()); chosen.ID != "Vulkan0" {
				t.Errorf("%s: 次の回 = %+v", name, chosen)
			}
		}
	}
}

// 変換したモデルは1回だけ作り、前のバージョンと書きかけは消す。元のモデルには触らない。
func TestPrepareTextEngine(t *testing.T) {
	installed := SemanticModel{Dir: t.TempDir()}
	for _, name := range semantic.FileNames {
		if err := copyFile(filepath.Join("..", "semantic", "testdata", "tiny", name), filepath.Join(installed.Dir, name)); err != nil {
			t.Fatal(err)
		}
	}
	model, err := semantic.Load(installed.Dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = model.Close() }()
	for _, old := range []string{ggufFilePrefix + "0.gguf", ggufFileName() + ".123.tmp"} {
		if err := os.WriteFile(filepath.Join(installed.Dir, old), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := func() []string {
		entries, err := os.ReadDir(installed.Dir)
		if err != nil {
			t.Fatal(err)
		}
		names := []string{}
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		return names
	}
	path := installed.TextEngineConfig("llama-server", phoneDevice).Model
	times := []int64{}
	for range 2 {
		if err := installed.PrepareTextEngine(t.Context(), model); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		times = append(times, info.ModTime().UnixNano())
	}
	if want := slices.Sorted(slices.Values(append([]string{ggufFileName()}, semantic.FileNames...))); !slices.Equal(names(), want) || times[0] != times[1] {
		t.Errorf("残ったもの = %v, want %v、作った時刻 = %v", names(), want, times)
	}
	if err := installed.removeTextEngineModels(""); err != nil {
		t.Fatal(err)
	}
	if want := slices.Sorted(slices.Values(semantic.FileNames)); !slices.Equal(names(), want) {
		t.Errorf("消した後 = %v, want %v", names(), want)
	}
}

var phoneDevice = ImageDevice{ID: "Vulkan0", Name: "Phone GPU", Method: "no_fa"}

func TestTextEngineConfigUsesMethod(t *testing.T) {
	config := SemanticModel{Dir: "model"}.TextEngineConfig("llama-server", phoneDevice)
	if config.Device != "Vulkan0" || !config.NoFlashAttention || config.TextBatch != TextBatch || config.Projector != "" {
		t.Errorf("config = %+v", config)
	}
}

// llama-server が動かなければ、CPU を使う（失敗にしない）。
func TestChooseTextDeviceWithoutProgram(t *testing.T) {
	model, err := semantic.Load(filepath.Join("..", "semantic", "testdata", "tiny"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = model.Close() }()
	installed := SemanticModel{Dir: t.TempDir()}
	if chosen := installed.ChooseTextDevice(t.Context(), io.Discard, model, filepath.Join(t.TempDir(), "missing"), 1, "1.0"); chosen != (ImageDevice{}) {
		t.Errorf("chosen = %+v", chosen)
	}
	if entries, err := os.ReadDir(installed.Dir); err != nil || len(entries) != 0 {
		t.Errorf("使えないのに、モデルを変換した: %v %v", entries, err)
	}
}

// 測る文は、まとめて渡せる数だけあり、上限まで長い文も入っている。
func TestSampleTexts(t *testing.T) {
	model, err := semantic.Load(filepath.Join("..", "semantic", "testdata", "tiny"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = model.Close() }()
	lengths := []int{}
	for _, text := range SampleTexts() {
		lengths = append(lengths, len(model.DocumentTokens(text)))
	}
	if len(lengths) != TextBatch || slices.Max(lengths) != semantic_engine.MaxTextTokens || slices.Min(lengths) == slices.Max(lengths) {
		t.Errorf("語の数 = %v", lengths)
	}
	embed := func(_ context.Context, text string) ([]float32, error) { return []float32{float32(len(text))}, nil }
	joined, err := embedTextsOnCPU(t.Context(), embed, 3)
	for i, text := range SampleTexts() {
		if err != nil || len(joined) != TextBatch || joined[i] != float32(len(text)) {
			t.Fatalf("順番どおりに返っていない: %v %v", joined, err)
		}
	}
	if _, err := embedTextsOnCPU(t.Context(), func(context.Context, string) ([]float32, error) { return nil, errors.New("did not work") }, 3); err == nil {
		t.Error("計算できないのに、測れたことになった")
	}
}

// publishLlamaServer は、文の意味検索と一緒に入れるプログラムを置く。
func (s *fakeSite) publishLlamaServer(t *testing.T, version string) distribution {
	t.Helper()
	dist := s.publishImageModel(t, version)
	return distribution{Version: version, Origin: "https://example.invalid", Archives: dist.Archives[:1]}
}

// 文の意味検索だけを入れた環境にも、GPU で計算するためのプログラムが入る。一緒に消える。
func TestInstallLlamaServerForTexts(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstallerOfAll(t, site)
	i.distributions[packageLlamaServer] = map[string]distribution{"test/arch": site.publishLlamaServer(t, "engine1")}
	install := func(names ...string) {
		t.Helper()
		if err := i.installSelected(t.Context(), mustParse(t, names...), InstallOptions{}); err != nil {
			t.Fatalf("%v\n%s", err, out())
		}
	}
	install(PackageFFMPEG)
	if _, ok := LookupLlamaServer(); ok {
		t.Error("意味検索を選んでいないのに入った")
	}
	onPath := filepath.Join(putToolsOnPath(t, LlamaServer), exeName(LlamaServer))
	if program, ok := LookupLlamaServer(); !ok || program != onPath {
		t.Errorf("PATH のものを見つけていない: %s", program)
	}
	install(PackageSemantic)
	first, ok := LookupLlamaServer()
	if !ok || !strings.HasPrefix(first, i.packageDir(packageLlamaServer)) || !strings.Contains(out(), "初めて文を計算するとき") {
		t.Fatalf("入っていない: %s\n%s", first, out())
	}
	requests := site.requestCount()
	if install(PackageSemantic); site.requestCount() != requests {
		t.Error("入っているのに取り直した")
	}
	// 新しいバージョンになったら入れ直す。ファイルが消えていても入れ直す
	i.distributions[packageLlamaServer]["test/arch"] = site.publishLlamaServer(t, "engine2")
	install(PackageSemantic)
	second, _ := LookupLlamaServer()
	if second == first {
		t.Error("新しいバージョンになっていない")
	}
	if err := os.Remove(second); err != nil {
		t.Fatal(err)
	}
	install(PackageSemantic)
	if program, _ := LookupLlamaServer(); !strings.HasPrefix(program, i.toolsDir) {
		t.Errorf("消えたのに入れ直していない: %s", program)
	}
	if err := i.remove(PackageSemantic); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(i.packageDir(packageLlamaServer)); !os.IsNotExist(err) {
		t.Errorf("一緒に消えていない: %v", err)
	}

	// 画像用のモデルを入れたら、一緒に入ったほうを使い、前のものは消す
	install(PackageSemantic)
	install("all")
	if program, ok := LookupLlamaServer(); !ok || !strings.HasPrefix(program, i.packageDir(PackageSemanticImage)) {
		t.Errorf("program = %s", program)
	}
	if _, err := os.Stat(i.packageDir(packageLlamaServer)); !os.IsNotExist(err) {
		t.Errorf("使わないものが残っている: %v", err)
	}
	if err := i.each(PackageNames, i.remove); err != nil {
		t.Fatal(err)
	}
	assertNoToolsDir(t, i)
}

// 入れられなくても、文の意味検索は CPU で使えるので、失敗にしない。
func TestInstallLlamaServerFailureIsNotFatal(t *testing.T) {
	for name, c := range map[string]struct {
		breakIt func(i *installer)
		want    string
	}{
		"配布物が無い": {func(i *installer) { delete(i.distributions, packageLlamaServer) }, ""},
		"glibc が古い": {func(i *installer) {
			dist := i.distributions[packageLlamaServer]["test/arch"]
			dist.MinGlibc = "2.34"
			i.distributions[packageLlamaServer]["test/arch"] = dist
			i.glibcVersion = func() string { return "2.31" }
		}, ""},
		"ダウンロードできない": {func(i *installer) {
			i.distributions[packageLlamaServer]["test/arch"].Archives[0].URL += ".missing"
		}, "CPU で計算します"},
		"Termux で入れられない": {func(i *installer) {
			i.platform, i.termuxPkg = "android/arm64", filepath.Join(t.TempDir(), "bin", "pkg")
		}, "CPU で計算します"},
	} {
		site := newFakeSite(t)
		i, out := newTestInstallerOfAll(t, site)
		i.distributions[packageLlamaServer] = map[string]distribution{"test/arch": site.publishLlamaServer(t, "engine1")}
		c.breakIt(i)
		if err := i.installSelected(t.Context(), mustParse(t, PackageSemantic), InstallOptions{}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if isTold := strings.Contains(out(), "文を GPU で計算するためのプログラムを入れられなかった"); isTold != (c.want != "") || !strings.Contains(out(), c.want) {
			t.Errorf("%s: 出力 = %s", name, out())
		}
		if _, ok := LookupSemanticModel(); !ok {
			t.Errorf("%s: モデルまで入っていない", name)
		}
		if _, ok := LookupLlamaServer(); ok {
			t.Errorf("%s: 入っていないのに見つかる", name)
		}
	}
}

// Termux では、プログラムと GPU の部品を pkg で入れる。
func TestInstallLlamaServerForTextsOnTermux(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstallerOfAll(t, site)
	i.platform, i.termuxPkg = "android/arm64", filepath.Join(t.TempDir(), "bin", "pkg")
	commands := []string{}
	i.runCommand = func(_ context.Context, _ io.Writer, _ string, args ...string) error {
		commands = append(commands, strings.Join(args, " "))
		putToolsOnPath(t, LlamaServer)
		return nil
	}
	if err := i.installSelected(t.Context(), mustParse(t, PackageSemantic), InstallOptions{}); err != nil {
		t.Fatalf("%v\n%s", err, out())
	}
	if want := []string{"install -y llama-cpp", "install -y llama-cpp-backend-vulkan"}; !slices.Equal(commands, want) {
		t.Errorf("実行したもの = %q, want %q", commands, want)
	}
	if _, ok := LookupLlamaServer(); !ok {
		t.Error("見つからない")
	}
	if !strings.Contains(out(), "Test GPU") {
		t.Errorf("GPU が使えるかを知らせていない: %s", out())
	}
}

// 画像用のモデルと一緒に入れるプログラムと、同じものを入れる。
func TestLlamaServerDistributionsMatchImageModel(t *testing.T) {
	for platform, dist := range llamaServerDistributions {
		image := semanticImageDistributions[platform]
		if len(dist.Archives) != 1 || dist.Archives[0].URL != image.Archives[0].URL || dist.MinGlibc != image.MinGlibc ||
			image.Version != SemanticImageModelVersion+engineVersionSeparator+dist.Version {
			t.Errorf("%s: %+v と %+v が一致していない", platform, dist, image)
		}
	}
	if _, isShown := distributionsOfPackages[packageLlamaServer]; isShown || slices.Contains(PackageNames, packageLlamaServer) {
		t.Error("利用者が選ぶものに出ている")
	}
	if len(newInstaller(io.Discard).distributions[packageLlamaServer]) == 0 {
		t.Error("本物の installer が、入れるものを知らない")
	}
}

// 画面や Ctrl+C で止めたのを、GPU を調べられなかったと出さない。
func TestChooseDeviceSaysNothingWhenCanceled(t *testing.T) {
	defer cli_lang.SetJapaneseForTest(true)()
	missing := filepath.Join(t.TempDir(), "llama-server")
	canceled, cancel := context.WithCancel(t.Context())
	cancel()
	for name, c := range map[string]struct {
		ctx      context.Context
		wantText string
	}{
		"止めた":        {ctx: canceled},
		"プログラムが動かない": {ctx: t.Context(), wantText: "GPU を調べられなかった"},
	} {
		t.Run(name, func(t *testing.T) {
			for target, choose := range map[string]func(out io.Writer) ImageDevice{
				"文": func(out io.Writer) ImageDevice {
					return SemanticModel{}.ChooseTextDevice(c.ctx, out, nil, missing, 1, "")
				},
				"画像": func(out io.Writer) ImageDevice {
					return SemanticImageModel{Program: missing}.ChooseImageDevice(c.ctx, out, 1)
				},
			} {
				out := &bytes.Buffer{}
				if device := choose(out); device.ID != "" {
					t.Errorf("%s: device = %q, want CPU", target, device.ID)
				}
				if got := out.String(); (got == "") != (c.wantText == "") || !strings.Contains(got, c.wantText) {
					t.Errorf("%s: output = %q, want %q", target, got, c.wantText)
				}
			}
		})
	}
}
