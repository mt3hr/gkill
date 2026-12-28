package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/content_extractor"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
)

// fakeExtraction は、画像を1枚だけ持つファイルを返す部品を作り、呼ばれ方を記録する。
type fakeExtraction struct {
	mu sync.Mutex
	// extracted と loaded は、ファイルごとの呼ばれた回数
	extracted, loaded map[string]int
	// active は今動いている数、maxActive はその最大
	active, maxActive int
	// onExtract と onLoad は、結果を差し替える（nil ならいつも成功する）。count は、そのファイルで何回目か
	onExtract func(ctx context.Context, path string, count int) (*content_extractor.Result, error)
	onLoad    func(path string, count int) error
}

func (f *fakeExtraction) begin(counts map[string]int, path string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.active++
	f.maxActive = max(f.maxActive, f.active)
	counts[path]++
	return counts[path]
}

func (f *fakeExtraction) end() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.active--
}

func (f *fakeExtraction) extractedCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.extracted)
}

func (f *fakeExtraction) Close() error { return nil }

func (f *fakeExtraction) Extract(ctx context.Context, path string, _ semantic_search.FileKind) (*content_extractor.Result, error) {
	count := f.begin(f.extracted, path)
	defer f.end()
	time.Sleep(time.Millisecond)
	if f.onExtract != nil {
		if result, err := f.onExtract(ctx, path, count); result != nil || err != nil {
			return result, err
		}
	}
	return f.result(path), nil
}

func (f *fakeExtraction) result(path string) *content_extractor.Result {
	load := func(ctx context.Context) ([]byte, error) {
		count := f.begin(f.loaded, path)
		defer f.end()
		time.Sleep(time.Millisecond)
		if f.onLoad != nil {
			if err := f.onLoad(path, count); err != nil {
				return nil, err
			}
		}
		return []byte(path), ctx.Err()
	}
	image := content_extractor.Image{Key: semantic_search.KeyOfText(path), Load: load}
	return &content_extractor.Result{Status: semantic_search.FileStatusOK, Images: []content_extractor.Image{image}}
}

// newFakePreparation は、画像だけを imageCount 枚持つサーバと、計算している間に workers 件を同時に準備する生成器を作る。
func newFakePreparation(t *testing.T, imageCount int, workers int) (*fakeSemanticServer, *semanticCacheGenerator, *fakeExtraction, *bytes.Buffer) {
	t.Helper()
	fake, generator, out, _ := newFakeFileServer(t)
	fake.files = nil
	for i := range imageCount {
		name := fmt.Sprintf("%03d.jpg", i)
		fake.files = append(fake.files, fakeFile{id: name, path: name, kind: semantic_search.FileKindImage})
	}
	extraction := &fakeExtraction{extracted: map[string]int{}, loaded: map[string]int{}}
	generator.files.newExtractor = func(int) fileExtractor { return extraction }
	generator.files.prepareWorkers = func() int { return workers }
	return fake, generator, extraction, out
}

func checkAllRegistered(t *testing.T, fake *fakeSemanticServer, want int) {
	t.Helper()
	if len(fake.registered) != want {
		t.Errorf("登録したファイル = %d, want %d", len(fake.registered), want)
	}
	for id, file := range fake.registered {
		if file.Status != string(semantic_search.FileStatusOK) || len(file.Segments) != 1 || fake.isMissing(file.Segments[0]) {
			t.Errorf("%s = %+v", id, file)
		}
	}
}

// GPU なら、計算している間に次のまとまりの準備が進む。CPU なら、計算している間は何も動かさず、先のファイルも調べない。
func TestPrepareWhileComputing(t *testing.T) {
	const imageCount = semanticFilesPerBatch * 3
	for _, workers := range []int{1, 3} {
		fake, generator, extraction, _ := newFakePreparation(t, imageCount, workers)
		isFirst := true
		generator.files.embedImage = func(ctx context.Context, _ []byte, _ bool) ([]float32, error) {
			for start := time.Now(); isFirst && extraction.extractedCount() <= semanticFilesPerBatch; time.Sleep(time.Millisecond) {
				if time.Since(start) > 10*time.Second {
					t.Fatal("最初の画像を計算している間に、次のまとまりの準備が進まない")
				}
			}
			isFirst = false
			return []float32{1}, nil
		}
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		checkAllRegistered(t, fake, imageCount)
		// 次のまとまりを調べる分と、今のまとまりを縮める分まで
		if extraction.maxActive > 2*workers || extraction.active != 0 {
			t.Errorf("%d 件ずつ: 同時に動いた数 = %d、残っている数 = %d", workers, extraction.maxActive, extraction.active)
		}
	}

	fake, generator, extraction, _ := newFakePreparation(t, imageCount, 0)
	computed := 0
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		computed++
		if got, want := extraction.extractedCount(), (computed-1)/semanticFilesPerBatch*semanticFilesPerBatch+semanticFilesPerBatch; got != want {
			t.Errorf("%d 枚目を計算しているときに調べ終えたファイル = %d, want %d", computed, got, want)
		}
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	checkAllRegistered(t, fake, imageCount)
	if extraction.maxActive != 1 {
		t.Errorf("1件ずつのはずなのに、同時に %d 件動いた", extraction.maxActive)
	}
}

// 同時に準備しても、計算する順番と登録する内容は、1件ずつのときと同じ。
func TestPrepareKeepsOrderAndResult(t *testing.T) {
	run := func(workers int) (order string, registered string) {
		fake, generator, extraction, _ := newFakePreparation(t, 40, workers)
		extraction.onExtract = func(_ context.Context, path string, _ int) (*content_extractor.Result, error) {
			time.Sleep(time.Duration(path[2]%4) * time.Millisecond) // 終わる順番を入れ替える
			if path == "007.jpg" {
				return &content_extractor.Result{Status: semantic_search.FileStatusBroken}, nil
			}
			return nil, nil
		}
		extraction.onLoad = func(path string, _ int) error {
			time.Sleep(time.Duration(path[2]%3) * time.Millisecond)
			return nil
		}
		computed := []string{}
		generator.files.embedImage = func(_ context.Context, content []byte, _ bool) ([]float32, error) {
			computed = append(computed, string(content))
			return []float32{1}, nil
		}
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		content, err := json.Marshal(fake.registered)
		if err != nil {
			t.Fatal(err)
		}
		return strings.Join(computed, " "), string(content)
	}
	order, registered := run(3)
	wantOrder, wantRegistered := run(0)
	if order != wantOrder {
		t.Errorf("計算した順 = %s\nwant %s", order, wantOrder)
	}
	if registered != wantRegistered {
		t.Errorf("登録した内容 = %s\nwant %s", registered, wantRegistered)
	}
}

// 同時に動かしたときだけの失敗を、ファイルのせいにしない。何度も続いたら、残りは1件ずつにする。
func TestPrepareRetriesAlone(t *testing.T) {
	const imageCount = semanticFilesPerBatch * 4
	failures := map[string]func(extraction *fakeExtraction){
		"調べられない": func(e *fakeExtraction) {
			e.onExtract = func(_ context.Context, _ string, count int) (*content_extractor.Result, error) {
				if count == 1 && e.isBusy() {
					return nil, errors.New("out of memory")
				}
				return nil, nil
			}
		},
		"一部が欠ける": func(e *fakeExtraction) {
			e.onExtract = func(_ context.Context, _ string, count int) (*content_extractor.Result, error) {
				if count == 1 && e.isBusy() {
					return &content_extractor.Result{Status: semantic_search.FileStatusPartial, IsIncomplete: true}, nil
				}
				return nil, nil
			}
		},
		"縮められない": func(e *fakeExtraction) {
			e.onLoad = func(_ string, count int) error {
				if count == 1 && e.isBusy() {
					return errors.New("out of memory")
				}
				return nil
			}
		},
	}
	for name, fail := range failures {
		t.Run(name, func(t *testing.T) {
			fake, generator, extraction, out := newFakePreparation(t, imageCount, 3)
			fail(extraction)
			if err := generator.run(t.Context(), nil); err != nil {
				t.Fatal(err)
			}
			checkAllRegistered(t, fake, imageCount)
			if generator.files.failedCount != 0 {
				t.Errorf("失敗 = %d 件", generator.files.failedCount)
			}
			if generator.files.recoveredCount < semanticMaxRecovered || generator.parallelism() != 0 || strings.Count(out.String(), "残りは1件ずつ準備します") != 1 {
				t.Errorf("やり直して成功 = %d 件、同時に準備する数 = %d\n%s", generator.files.recoveredCount, generator.parallelism(), out)
			}
		})
	}
}

// isBusy は、ほかの準備と同時に動いているか。
func (f *fakeExtraction) isBusy() bool {
	for range 20 {
		f.mu.Lock()
		active := f.active
		f.mu.Unlock()
		if active > 1 {
			return true
		}
		time.Sleep(time.Millisecond)
	}
	return false
}

// 本当に開けないファイルは、1回だけやり直してから、これまでどおり「開けなかった」と記録する。
func TestPrepareRecordsBrokenFiles(t *testing.T) {
	fake, generator, extraction, _ := newFakePreparation(t, semanticFilesPerBatch*2, 3)
	extraction.onExtract = func(_ context.Context, path string, _ int) (*content_extractor.Result, error) {
		if path == "003.jpg" {
			return &content_extractor.Result{Status: semantic_search.FileStatusBroken, IsIncomplete: true}, nil
		}
		return nil, nil
	}
	extraction.onLoad = func(path string, _ int) error {
		if path == "005.jpg" {
			return errors.New("not an image")
		}
		return nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"003.jpg", "005.jpg"} {
		if file := fake.registered[id]; file.Status != string(semantic_search.FileStatusBroken) || len(file.Segments) != 0 {
			t.Errorf("%s = %+v", id, file)
		}
	}
	if generator.files.failedCount != 2 || generator.files.recoveredCount != 0 || extraction.extracted["003.jpg"] != 2 || extraction.loaded["005.jpg"] != 2 {
		t.Errorf("失敗 %d 件、やり直して成功 %d 件、調べた回数 %d、縮めた回数 %d", generator.files.failedCount, generator.files.recoveredCount, extraction.extracted["003.jpg"], extraction.loaded["005.jpg"])
	}
}

// 途中で止めても、動いているものと一時フォルダーを残さず、計算していないまとまりを「調べ終えた」としない。
func TestPrepareStopsCleanly(t *testing.T) {
	temp := t.TempDir()
	for _, name := range []string{"TMP", "TEMP", "TMPDIR"} {
		t.Setenv(name, temp)
	}
	for name, stop := range map[string]func(generator *semanticCacheGenerator, cancel context.CancelFunc) error{
		"中断": func(_ *semanticCacheGenerator, cancel context.CancelFunc) error { cancel(); return context.Canceled },
		"モデルが動かない": func(generator *semanticCacheGenerator, _ context.CancelFunc) error {
			generator.files.engineFailures = semanticMaxEngineFailures
			return nil
		},
		"GPU から CPU に替わった": func(generator *semanticCacheGenerator, _ context.CancelFunc) error {
			generator.files.prepareWorkers = func() int { return 0 }
			return nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			fake, generator, extraction, _ := newFakePreparation(t, 0, 3)
			dir := t.TempDir()
			for i := range semanticFilesPerBatch * 3 {
				path := fmt.Sprintf("%s/%03d.jpg", dir, i)
				if err := os.WriteFile(path, fmt.Appendf(nil, "%d", i), 0o600); err != nil {
					t.Fatal(err)
				}
				fake.files = append(fake.files, fakeFile{id: path, path: path, kind: semantic_search.FileKindImage})
			}
			var running atomic.Int32
			generator.files.newExtractor = func(videoFramesAtOnce int) fileExtractor {
				return countingExtractor{newFileExtractor(videoFramesAtOnce), extraction, &running}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			var want error
			isStopped := false
			generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
				if !isStopped {
					isStopped = true
					want = stop(generator, cancel)
				}
				return []float32{1}, ctx.Err()
			}
			if err := generator.run(ctx, nil); !errors.Is(err, want) {
				t.Errorf("err = %v, want %v", err, want)
			}
			if running.Load() != 0 || extraction.active != 0 {
				t.Errorf("動いたままのもの = %d, %d", running.Load(), extraction.active)
			}
			if left, err := filepath.Glob(filepath.Join(temp, "gkill_semantic_*")); err != nil || len(left) != 0 {
				t.Errorf("一時フォルダーが残っている: %v, %v", left, err)
			}
			if len(generator.files.done) != len(fake.registered) {
				t.Errorf("調べ終えた = %d, 登録した = %d", len(generator.files.done), len(fake.registered))
			}
			if want == nil && name != "モデルが動かない" {
				checkAllRegistered(t, fake, len(fake.files))
			}
		})
	}
}

// countingExtractor は、一時フォルダーを作る本物の部品の結果に、縮めたことにする画像を付ける。
type countingExtractor struct {
	fileExtractor
	fake    *fakeExtraction
	running *atomic.Int32
}

func (e countingExtractor) Extract(ctx context.Context, path string, kind semantic_search.FileKind) (*content_extractor.Result, error) {
	e.running.Add(1)
	defer e.running.Add(-1)
	result, err := e.fileExtractor.Extract(ctx, path, kind)
	if err == nil {
		result.Images = e.fake.result(path).Images
	}
	return result, err
}

// 速い GPU では何件か、遅い GPU では1件だけを、計算している間に準備する。CPU で計算するときは準備しない。
func TestImageEmbedderPrepareWorkers(t *testing.T) {
	for name, c := range map[string]struct {
		device external_tools.ImageDevice
		onGPU  error
		want   int
	}{
		"速い GPU":         {external_tools.ImageDevice{ID: "Vulkan0", SecondsPerImage: 0.1}, nil, maxPrepareWorkers(runtime.NumCPU())},
		"遅い GPU":         {external_tools.ImageDevice{ID: "Vulkan0", SecondsPerImage: 6}, nil, 1},
		"CPU":            {external_tools.ImageDevice{}, nil, 0},
		"途中で動かなくなった GPU": {external_tools.ImageDevice{ID: "Vulkan0", SecondsPerImage: 0.1}, errors.New("stopped"), 0},
	} {
		embedder := &imageEmbedder{
			out:          &bytes.Buffer{},
			chooseDevice: func(context.Context) external_tools.ImageDevice { return c.device },
			start: func(_ context.Context, device external_tools.ImageDevice) (imageEngine, error) {
				return fakeImageEngine{func([]byte) ([]float32, error) {
					if device.ID != "" && c.onGPU != nil {
						return nil, c.onGPU
					}
					return []float32{1}, nil
				}}, nil
			},
		}
		if embedder.prepareWorkers() != 0 {
			t.Errorf("%s: 装置を選ぶ前から、計算している間に準備しようとした", name)
		}
		if _, err := embedder.embed(t.Context(), nil, false); err != nil {
			t.Fatal(err)
		}
		if got := embedder.prepareWorkers(); got != c.want {
			t.Errorf("%s: 同時に準備する数 = %d, want %d", name, got, c.want)
		}
	}
	for cpus, want := range map[int]int{1: 1, 2: 1, 4: 2, 8: 4, 16: 8, 64: semanticPrepareWorkers} {
		if got := maxPrepareWorkers(cpus); got != want {
			t.Errorf("CPU が %d 個: 同時に準備する数 = %d, want %d", cpus, got, want)
		}
	}
}
