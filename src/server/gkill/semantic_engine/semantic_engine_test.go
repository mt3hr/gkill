package semantic_engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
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
	if option("-ngl") != "0" {
		fmt.Fprintln(os.Stderr, "no usable GPU found")
		os.Exit(1)
	}
	if !slices.Contains(args, "--offline") || os.Getenv("LLAMA_ARG_HOST") != "" {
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
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Input) != 1 {
			w.WriteHeader(http.StatusBadRequest)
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

func startFake(t *testing.T, config Config) *Engine {
	t.Helper()
	program, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(fakeEngineEnvironment, "1")
	t.Setenv("LLAMA_ARG_HOST", "0.0.0.0")
	config.Program, config.Model, config.Threads = program, "model.gguf", 1
	engine, err := Start(context.Background(), config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = engine.Close() })
	return engine
}

func TestEngineEmbeds(t *testing.T) {
	// GPU で起動できなければ、CPU でやり直す
	engine := startFake(t, Config{Projector: "projector.gguf", GPULayers: 99})
	ctx := context.Background()
	query, err := engine.EmbedQuery(ctx, "海")
	if err != nil {
		t.Fatal(err)
	}
	document, err := engine.EmbedDocument(ctx, "海")
	if err != nil {
		t.Fatal(err)
	}
	if len(query) != Dim || slices.Equal(query, document) {
		t.Errorf("検索文と文の前に付ける文が同じになっている（長さ %d）", len(query))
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
