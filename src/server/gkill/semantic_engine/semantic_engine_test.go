package semantic_engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// このテストの exe を、llama-server の代わりに起動する。モデルを入れていない環境でも、起動・止め方・やり取りの形を確かめるため。
const fakeEngineEnvironment = "GKILL_TEST_FAKE_ENGINE"

func TestMain(m *testing.M) {
	if os.Getenv(fakeEngineEnvironment) != "" {
		fakeEngine(os.Args[1:])
		return
	}
	os.Exit(m.Run())
}

func fakeEngine(args []string) {
	option := func(name string) string {
		if i := slices.Index(args, name); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	if slices.Contains(args, "--list-devices") {
		fmt.Print("Available devices:\r\n  Vulkan0: Test GPU (TM) 100 (8220 MiB, 7448 MiB free)\r\n  Vulkan1: Test: built-in (1 MiB, 0 MiB free)\r\n")
		return
	}
	// GPU を指定しないときは、GPU に何も載せない引数が付く
	if device := option("--device"); device == "broken" || (device == "none") != (option("-ngl") == "0") {
		fmt.Fprintln(os.Stderr, "no usable GPU found")
		os.Exit(1)
	}
	if !slices.Contains(args, "--offline") || os.Getenv("LLAMA_ARG_HOST") != "" || os.Getenv("MTMD_BACKEND_DEVICE") != "" {
		fmt.Fprintln(os.Stderr, "started with unexpected settings")
		os.Exit(1)
	}
	key := os.Getenv("LLAMA_API_KEY")
	http.HandleFunc("/health", func(http.ResponseWriter, *http.Request) {})
	http.HandleFunc("/v1/embeddings", func(w http.ResponseWriter, r *http.Request) {
		if key == "" || r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		request := struct{ Input []any }{}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || strconv.Itoa(len(request.Input)) > option("-np") {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if _, isTokens := request.Input[0].([]any); isTokens {
			answerTokens(w, request.Input)
			return
		}
		vector := make([]float32, 768)
		switch input := request.Input[0].(type) {
		case string:
			if strings.Contains(input, "終了") {
				os.Exit(3)
			}
			vector[len(input)%Dim] = 3
		case map[string]any:
			if slices.Contains(args, "--no-mmproj") {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
			vector[Dim-1], vector[767] = 2, 9 // 使わない後ろの値が、長さの計算に混ざらないことも見る
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"data": []any{map[string]any{"embedding": vector}}})
	})
	if err := http.ListenAndServe(option("--host")+":"+option("--port"), nil); err != nil {
		os.Exit(1)
	}
}

// answerTokens は、番号の列ごとに「最初の番号の向き」のベクトルを、逆の順で返す（順番は index で決まる）。番号が 99 なら1つ足りなく返す。
func answerTokens(w http.ResponseWriter, inputs []any) {
	data := []any{}
	for i, input := range slices.Backward(inputs) {
		first := int(input.([]any)[0].(float64))
		if first == 99 {
			continue
		}
		vector := make([]float32, 8)
		if first < len(vector) {
			vector[first] = 3
		}
		data = append(data, map[string]any{"index": i, "embedding": vector})
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"data": data})
}

func startFake(t *testing.T, config Config) *Engine {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEngineEnvironment, "1")
	t.Setenv("LLAMA_ARG_HOST", "0.0.0.0")
	t.Setenv("MTMD_BACKEND_DEVICE", "Vulkan0")
	config.Program, config.Model, config.Threads = program, "model.gguf", 1
	engine, err := Start(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return engine
}

func TestEngineEmbeds(t *testing.T) {
	engine := startFake(t, Config{Projector: "projector.gguf"})
	ctx := context.Background()
	query, err := engine.EmbedQuery(ctx, "海")
	if err != nil {
		t.Fatal(err)
	}
	if len(query) != Dim {
		t.Errorf("検索文のベクトルの長さ = %d", len(query))
	}
	image, err := engine.EmbedImage(ctx, []byte("jpeg"))
	if err != nil {
		t.Fatal(err)
	}
	if len(image) != Dim || image[Dim-1] != 1 {
		t.Errorf("縮めた後に長さ1へ揃っていない: %d, %v", len(image), image[len(image)-1])
	}
	if err := engine.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := engine.EmbedQuery(ctx, "海"); err == nil {
		t.Error("止めた後も答えている")
	}
}

// 文は、まとめて渡して、渡した順に受け取る。1つでも値がおかしければ、ほかの文の値として使わない。
func TestEngineEmbedsTokens(t *testing.T) {
	engine := startFake(t, Config{TextBatch: 4})
	for _, option := range []string{"-c", "-b", "-ub"} {
		if i := slices.Index(engine.cmd.Args, option); engine.cmd.Args[i+1] != "2048" {
			t.Errorf("%s = %s, want 4 × 512", option, engine.cmd.Args[i+1])
		}
	}
	vectors, err := engine.EmbedTokens(t.Context(), [][]int32{{1, 2}, {5}, {3, 2, 1}})
	if err != nil || len(vectors) != 3 {
		t.Fatalf("vectors = %v, %v", vectors, err)
	}
	for i, direction := range []int{1, 5, 3} {
		if len(vectors[i]) != 8 || vectors[i][direction] != 1 {
			t.Errorf("%d 番目 = %v", i, vectors[i])
		}
	}
	if _, err := engine.EmbedTokens(t.Context(), [][]int32{{1}, {99}}); err == nil {
		t.Error("足りないのに成功になっている")
	}
	if _, err := engine.EmbedTokens(t.Context(), [][]int32{{1}, {50}}); !errors.Is(err, ErrRejected) { // 0 だけのベクトル
		t.Errorf("err = %v", err)
	}
}

func TestListDevices(t *testing.T) {
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEngineEnvironment, "1")
	devices, err := ListDevices(t.Context(), program, "")
	if want := []Device{{"Vulkan0", "Test GPU (TM) 100"}, {"Vulkan1", "Test: built-in"}}; err != nil || !slices.Equal(devices, want) {
		t.Errorf("devices = %+v, %v", devices, err)
	}
	if _, err := ListDevices(t.Context(), program+".missing", ""); err == nil {
		t.Error("無いプログラムの一覧が取れたことになっている")
	}
}

// GPU のドライバーのフォルダーは、GPU を使うときだけ渡す。CPU で計算するときにも渡すと、ドライバーの不具合で CPU でも計算できなくなる。
func TestGPULibraryDirIsUsedOnlyOnGPU(t *testing.T) {
	t.Setenv("LD_LIBRARY_PATH", "/existing")
	const want = "LD_LIBRARY_PATH=/driver:/existing"
	if engine := startFake(t, Config{Device: "Vulkan0", GPULibraryDir: "/driver"}); !slices.Contains(engine.cmd.Env, want) {
		t.Errorf("GPU を使うのに渡していない: %q", engine.cmd.Env)
	}
	if engine := startFake(t, Config{GPULibraryDir: "/driver"}); slices.Contains(engine.cmd.Env, want) {
		t.Error("CPU で計算するのに渡している")
	}
	if got := withLibraryDir([]string{"A=1"}, "/driver"); !slices.Equal(got, []string{"A=1", "LD_LIBRARY_PATH=/driver"}) {
		t.Errorf("env = %q", got)
	}
}

// GPU の不具合を避ける設定は、GPU を使うときだけ渡す。
func TestGPUWorkaroundsAreUsedOnlyOnGPU(t *testing.T) {
	const feature = "GGML_VK_DISABLE_F16=1"
	for _, device := range []string{"Vulkan0", ""} {
		engine := startFake(t, Config{Device: device, DisabledGPUFeatures: []string{"COOPMAT", "F16"}, NoFlashAttention: true})
		i := slices.Index(engine.cmd.Args, "-fa")
		if isOff := i >= 0 && engine.cmd.Args[i+1] == "off"; isOff != (device != "") || slices.Contains(engine.cmd.Env, feature) != (device != "") {
			t.Errorf("device = %q: args = %q", device, engine.cmd.Args)
		}
	}
}

func TestErrorSummary(t *testing.T) {
	log := "semantic engine stopped (exit status 1): 0.04 W load: token\nggml_vulkan: allocation of size 1 failed.\r\nggml_vulkan: buffer limit: ErrorOutOfDeviceMemory\r\n0.05 I cleaning up"
	for text, want := range map[string]string{
		log:                      "ggml_vulkan: buffer limit: ErrorOutOfDeviceMemory",
		"stopped\nlast line":     "stopped",
		strings.Repeat("あ", 300): strings.Repeat("あ", 200) + "…",
	} {
		if got := ErrorSummary(errors.New(text)); got != want {
			t.Errorf("ErrorSummary = %q, want %q", got, want)
		}
	}
}

// GPU で起動できないときは失敗を返す。CPU に替えるかどうかは、利用者に知らせる側（generate_semantic_cache）が決める。
func TestStartDoesNotHideGPUFailure(t *testing.T) {
	startFake(t, Config{Device: "Vulkan0"})
	program, _ := os.Executable()
	engine, err := Start(t.Context(), Config{Program: program, Model: "model.gguf", Threads: 1, Device: "broken"})
	if err == nil {
		_ = engine.Close()
		t.Error("GPU で起動できないのに、成功になっている")
	}
}

// 渡したものが悪いときと、エンジンが止まったときを区別する。前者ならそのファイルだけを飛ばし、後者なら起動し直す。
func TestEngineErrors(t *testing.T) {
	engine := startFake(t, Config{})
	ctx := context.Background()
	if _, err := engine.EmbedImage(ctx, []byte("jpeg")); !errors.Is(err, ErrRejected) {
		t.Errorf("渡したものが悪いとき = %v", err)
	}
	if _, err := engine.EmbedQuery(ctx, "終了"); err == nil || errors.Is(err, ErrRejected) {
		t.Errorf("エンジンが止まったとき = %v", err)
	}

	missing, err := Start(ctx, Config{Program: engine.cmd.Path + ".missing", Model: "model.gguf"})
	if err == nil {
		_ = missing.Close()
		t.Error("無いプログラムを起動できたことになっている")
	}
}
