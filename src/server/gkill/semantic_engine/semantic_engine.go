// Package semantic_engine は、画像を意味で探すためのモデル（EmbeddingGemma 2）と、GPU で計算するときの文用のモデル（ruri-v3）を、
// llama.cpp の llama-server を子プロセスとして動かして計算する。
//
// 待ち受けるのはこの PC の中だけで、起動のたびに作るキーが必要。通信を切った状態で動く。
//
// 経緯と却下案: documents/adr/0123-image-search-with-a-second-model.md / documents/adr/0136-compute-texts-on-the-fastest-device.md
package semantic_engine

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/child_process"
)

const (
	// Dim は使うベクトルの長さ。モデルは 768 で返すが、先頭の 512 だけでも公開画像での当たり方は変わらず、容量が3分の2になる
	Dim = 512
	// VectorFormat は、モデルのほかにベクトルを左右するもの（長さ・画像の渡し方・検索文の形）のバージョン。
	// どれかを変えたら上げる（違うバージョンのベクトルどうしは比べられない）
	VectorFormat = "512/i2"
	// ImageBoxPixels は、渡す画像を収める大きさ（長い辺）。大きいほど細かく分けて見るので時間がかかるが、
	// 1024 にしても探しやすさは変わらず、時間だけ約2倍になった（ADR-0123 のベンチ）。変えたら VectorFormat を上げる
	ImageBoxPixels = 640

	startTimeout   = 3 * time.Minute
	requestTimeout = 10 * time.Minute
	stopTimeout    = 5 * time.Second
	// listDevicesTimeout は、GPU の一覧を待つ時間。ふだんは数秒だが、端末がほかの処理で混んでいると、30秒でも終わらないことがある
	listDevicesTimeout = 2 * time.Minute
	// maxTextRunes を超える文は、後ろを使わない（モデルに渡せる長さを超えないように）
	maxTextRunes = 1500
	// MaxTextTokens は、EmbedTokens に渡せる1つの文の長さ（semantic.Model.DocumentTokens の上限と同じ）
	MaxTextTokens = 512
	logTailBytes  = 4096
)

// Config は起動のしかた。
type Config struct {
	// Program は llama-server の場所
	Program string
	// Model と Projector はモデルのファイル。Projector（画像の部品。約500MB）は、画像を計算するときだけ渡す
	Model     string
	Projector string
	Threads   int
	// TextBatch は、EmbedTokens で同時に計算する文の数。0 なら、画像用の設定で動かす（1つずつ計算する）
	TextBatch int
	// Device は使う GPU（Device.ID）。空なら CPU だけで計算し、GPU のメモリも使わない
	Device string
	// GPULibraryDir は、GPU を使うときだけ、部品（.so）をほかより先に探すフォルダー。空なら指定しない
	GPULibraryDir string
	// DisabledGPUFeatures は、GPU で計算するときに使わない機能（GGML_VK_DISABLE_ に続く名前）。NoFlashAttention は、
	// attention をまとめて計算する命令を使わない。どちらも、ドライバーの不具合を避けるためのもので、CPU のときは無視する
	DisabledGPUFeatures []string
	NoFlashAttention    bool
}

// Engine は動いている llama-server。
type Engine struct {
	baseURL   string
	key       string
	cmd       *exec.Cmd
	exited    chan struct{}
	exitErr   error
	log       *tailWriter
	client    *http.Client
	closeOnce sync.Once
}

// Start は llama-server を起動し、使えるようになるまで待つ。
func Start(ctx context.Context, config Config) (*Engine, error) {
	port, err := freePort()
	if err != nil {
		return nil, err
	}
	key := make([]byte, 24)
	if _, err := rand.Read(key); err != nil {
		return nil, fmt.Errorf("error at create semantic engine key: %w", err)
	}
	e := &Engine{
		baseURL: "http://127.0.0.1:" + strconv.Itoa(port), key: hex.EncodeToString(key),
		exited: make(chan struct{}), log: &tailWriter{},
		// 中継の設定（HTTP_PROXY）を見ない。この PC の中の通信が外へ出ないように
		client: &http.Client{Transport: &http.Transport{MaxIdleConnsPerHost: 1}},
	}
	threads := strconv.Itoa(max(1, config.Threads))
	tokens, parallel := 2048, 1
	if config.TextBatch > 0 {
		tokens, parallel = config.TextBatch*MaxTextTokens, config.TextBatch
	}
	size := strconv.Itoa(tokens)
	args := []string{
		"-m", config.Model, "--embeddings", "--host", "127.0.0.1", "--port", strconv.Itoa(port),
		"-t", threads, "-tb", threads, "-c", size, "-b", size, "-ub", size, "-np", strconv.Itoa(parallel),
		"--offline", "--no-webui",
	}
	if config.Device != "" {
		args = append(args, "--device", config.Device, "-ngl", "99") // 99 は「全部の層」
		if config.NoFlashAttention {
			args = append(args, "-fa", "off")
		}
	} else {
		// -ngl 0 だけでは、画像の部品が GPU に載る
		args = append(args, "--device", "none", "-ngl", "0")
	}
	if config.Projector != "" {
		args = append(args, "--mmproj", config.Projector)
	} else {
		args = append(args, "--no-mmproj")
	}
	// 終わらせるのは Close。ctx は起動を待つあいだだけのもの（検索の要求が終わっても動かし続ける）
	e.cmd = exec.Command(config.Program, args...)
	environment := environmentForEngine(os.Environ())
	if config.Device != "" {
		environment = withLibraryDir(environment, config.GPULibraryDir)
		for _, feature := range config.DisabledGPUFeatures {
			environment = append(environment, "GGML_VK_DISABLE_"+feature+"=1")
		}
	}
	e.cmd.Env = append(environment, "LLAMA_API_KEY="+e.key)
	e.cmd.Stdout, e.cmd.Stderr = e.log, e.log
	done, err := child_process.Start(e.cmd)
	if err != nil {
		return nil, fmt.Errorf("error at start semantic engine: %w", err)
	}
	go func() {
		e.exitErr = <-done
		close(e.exited)
	}()
	if err := e.waitReady(ctx); err != nil {
		return nil, errors.Join(err, e.Close())
	}
	return e, nil
}

// Device は llama-server から使える GPU。
type Device struct {
	// ID は起動するときに渡す名前（Vulkan0 など）。GPU の並びが変わると別のものを指すので、保存しない
	ID string
	// Name は GPU の名前
	Name string
}

var deviceLine = regexp.MustCompile(`^\s+([^\s:]+): (.+) \(\d+ MiB, \d+ MiB free\)$`)

// ListDevices は program から使える GPU を返す。GPU が無いか、CPU だけのプログラムなら空。gpuLibraryDir は Config.GPULibraryDir と同じ。
func ListDevices(ctx context.Context, program string, gpuLibraryDir string) ([]Device, error) {
	ctx, cancel := context.WithTimeout(ctx, listDevicesTimeout)
	defer cancel()
	output := &bytes.Buffer{}
	cmd := exec.Command(program, "--list-devices")
	cmd.Env = withLibraryDir(environmentForEngine(os.Environ()), gpuLibraryDir)
	cmd.Stdout = output
	done, err := child_process.Start(cmd) // Windows でウィンドウを出さない
	if err != nil {
		return nil, fmt.Errorf("error at list devices of semantic engine: %w", err)
	}
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = cmd.Process.Kill()
		<-done
		err = ctx.Err()
	}
	if err != nil {
		return nil, fmt.Errorf("error at list devices of semantic engine: %w", err)
	}
	devices := []Device{}
	for line := range strings.Lines(output.String()) {
		if m := deviceLine.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil {
			devices = append(devices, Device{ID: m[1], Name: m[2]})
		}
	}
	return devices, nil
}

// ErrorSummary は、画面に出すための1行。失敗には llama-server の出力が何行も付くので、原因の書かれた行だけを選ぶ。
func ErrorSummary(err error) string {
	const maxRunes = 200
	summary := ""
	for line := range strings.Lines(err.Error()) {
		line = strings.TrimSpace(line)
		if summary == "" {
			summary = line
		}
		if strings.Contains(line, "Error") || strings.Contains(line, "error:") {
			summary = line
			break
		}
	}
	if runes := []rune(summary); len(runes) > maxRunes {
		summary = string(runes[:maxRunes]) + "…"
	}
	return summary
}

// environmentForEngine は、llama.cpp の設定として読まれる環境変数を除く（利用者の別の用途の設定で、動き方が変わらないように）。
func environmentForEngine(environment []string) []string {
	kept := []string{}
	for _, variable := range environment {
		name := strings.ToUpper(variable)
		if !strings.HasPrefix(name, "LLAMA_") && !strings.HasPrefix(name, "MTMD_") {
			kept = append(kept, variable)
		}
	}
	return kept
}

// withLibraryDir は、部品を dir から先に探すようにする（Linux と Android）。
func withLibraryDir(environment []string, dir string) []string {
	if dir == "" {
		return environment
	}
	const name = "LD_LIBRARY_PATH="
	value := dir
	for _, variable := range environment {
		if existing, ok := strings.CutPrefix(variable, name); ok && existing != "" {
			value = dir + ":" + existing
		}
	}
	return append(environment, name+value) // 同じ名前なら、後のものが使われる
}

func freePort() (int, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, fmt.Errorf("error at find a port for semantic engine: %w", err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	return port, listener.Close()
}

func (e *Engine) waitReady(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	for {
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, e.baseURL+"/health", nil)
		if err != nil {
			return err
		}
		if response, err := e.client.Do(request); err == nil {
			_ = response.Body.Close()
			if response.StatusCode == http.StatusOK {
				return nil
			}
		}
		select {
		case <-e.exited:
			return e.exitedError()
		case <-ctx.Done():
			return fmt.Errorf("semantic engine did not become ready: %w: %s", ctx.Err(), e.log)
		case <-time.After(100 * time.Millisecond):
		}
	}
}

func (e *Engine) exitedError() error {
	return fmt.Errorf("semantic engine stopped (%v): %s", e.exitErr, e.log)
}

// Close は止めて、終わるまで待つ。
func (e *Engine) Close() error {
	var err error
	e.closeOnce.Do(func() {
		e.client.CloseIdleConnections()
		_ = e.cmd.Process.Kill()
		select {
		case <-e.exited:
		case <-time.After(stopTimeout):
			err = errors.New("semantic engine did not stop")
		}
	})
	return err
}

// EmbedQuery は、画像を探す検索文のベクトルを返す。
func (e *Engine) EmbedQuery(ctx context.Context, text string) ([]float32, error) {
	// 検索文の前に付ける文は、モデルの説明に書かれた形
	return e.embed(ctx, "task: search result | query: "+clip(text))
}

// EmbedImage は JPEG の画像のベクトルを返す。Config.Projector を渡して起動したときだけ使える。
func (e *Engine) EmbedImage(ctx context.Context, jpeg []byte) ([]float32, error) {
	// この形（content の配列）でしか画像は渡せない。/embedding の image_data は、画像を無視したベクトルが成功として返る
	return e.embed(ctx, map[string]any{"content": []any{map[string]any{
		"type":      "image_url",
		"image_url": map[string]string{"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(jpeg)},
	}}})
}

func clip(text string) string {
	if utf8.RuneCountInString(text) <= maxTextRunes {
		return text
	}
	return string([]rune(text)[:maxTextRunes])
}

// ErrRejected は、渡したもの（破損した画像など）のせいで計算できなかったことを表す。エンジンは動いている。
var ErrRejected = errors.New("semantic engine rejected the input")

// EmbedAudio は音声（WAV。長くても30秒ほど）のベクトルを返す。
func (e *Engine) EmbedAudio(ctx context.Context, wav []byte) ([]float32, error) {
	return e.embed(ctx, map[string]any{"content": []any{map[string]any{
		"type":        "input_audio",
		"input_audio": map[string]string{"data": base64.StdEncoding.EncodeToString(wav), "format": "wav"},
	}}})
}

// EmbedTokens は、番号の列（semantic.Model.DocumentTokens）にした文を、まとめて計算する。Config.TextBatch を付けて起動したときに使う。
// 1つでも計算できなければ、全部を失敗にする。
func (e *Engine) EmbedTokens(ctx context.Context, texts [][]int32) ([][]float32, error) {
	vectors, err := e.request(ctx, texts, len(texts))
	if err != nil {
		return nil, err
	}
	for i := range vectors {
		if vectors[i], err = toUnitLength(vectors[i]); err != nil {
			return nil, err
		}
	}
	return vectors, nil
}

func (e *Engine) embed(ctx context.Context, input any) ([]float32, error) {
	vectors, err := e.request(ctx, []any{input}, 1)
	if err != nil {
		return nil, err
	}
	return shorten(vectors[0])
}

// request は inputs（count 個）のベクトルを、渡した順に返す。
func (e *Engine) request(ctx context.Context, inputs any, count int) ([][]float32, error) {
	body, err := json.Marshal(map[string]any{"model": "gkill", "input": inputs})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, e.baseURL+"/v1/embeddings", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Authorization", "Bearer "+e.key)
	response, err := e.client.Do(request)
	if err != nil {
		select {
		case <-e.exited:
			return nil, e.exitedError()
		default:
			return nil, fmt.Errorf("error at request to semantic engine: %w", err)
		}
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(response.Body, int64(4+count)<<20))
	if err != nil {
		return nil, fmt.Errorf("error at read response of semantic engine: %w", err)
	}
	if response.StatusCode != http.StatusOK {
		err := fmt.Errorf("semantic engine answered %s: %.300s", response.Status, content)
		if response.StatusCode == http.StatusBadRequest || response.StatusCode == http.StatusInternalServerError {
			return nil, errors.Join(ErrRejected, err)
		}
		return nil, err
	}
	answer := struct {
		Data []struct {
			Index     int       `json:"index"`
			Embedding []float32 `json:"embedding"`
		} `json:"data"`
	}{}
	if err := json.Unmarshal(content, &answer); err != nil {
		return nil, fmt.Errorf("error at parse response of semantic engine: %w", err)
	}
	vectors := make([][]float32, count)
	for _, data := range answer.Data {
		if data.Index >= 0 && data.Index < count {
			vectors[data.Index] = data.Embedding
		}
	}
	if len(answer.Data) != count || slices.ContainsFunc(vectors, func(vector []float32) bool { return len(vector) == 0 }) {
		return nil, fmt.Errorf("semantic engine answered %d vectors for %d inputs", len(answer.Data), count)
	}
	return vectors, nil
}

// shorten は先頭の Dim 個を取り、長さ1に揃え直す。
func shorten(vector []float32) ([]float32, error) {
	if len(vector) < Dim {
		return nil, fmt.Errorf("semantic engine answered a vector of %d values", len(vector))
	}
	return toUnitLength(vector[:Dim])
}

// toUnitLength は、長さ1に揃えたものを返す。
func toUnitLength(vector []float32) ([]float32, error) {
	sum := 0.0
	for _, v := range vector {
		sum += float64(v) * float64(v)
	}
	length := math.Sqrt(sum)
	if !(length > 0) || math.IsInf(length, 0) {
		return nil, fmt.Errorf("%w: the vector is zero or not a number", ErrRejected)
	}
	unit := make([]float32, len(vector))
	for i, v := range vector {
		unit[i] = float32(float64(v) / length)
	}
	return unit, nil
}

// tailWriter は、出力の最後だけを覚えておく（起動に失敗したときに理由を残すため）。
type tailWriter struct {
	mu   sync.Mutex
	tail []byte
}

func (w *tailWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.tail = append(w.tail, p...)
	if over := len(w.tail) - logTailBytes; over > 0 {
		w.tail = append([]byte(nil), w.tail[over:]...)
	}
	return len(p), nil
}

func (w *tailWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return string(w.tail)
}
