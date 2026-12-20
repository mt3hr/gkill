package common

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/content_extractor"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// fakeSemanticFiles は fakeSemanticServer のうち、ファイルと概念の部分。
type fakeSemanticFiles struct {
	files      []fakeFile
	registered map[string]req_res.SemanticFile
	asked      []string // 一覧を求められた順（種類と「最近だけか」）
	builds     []bool   // 概念の作成を求められた順（force か）
}

type fakeFile struct {
	id, path string
	kind     semantic_search.FileKind
	isRecent bool
}

func (f *fakeSemanticServer) isMissing(segment req_res.SemanticFileSegment) bool {
	_, exist := f.stored[segment.Key]
	return !exist
}

func (f *fakeSemanticServer) serveFiles(r *http.Request) any {
	decode := func(request any) {
		if err := json.NewDecoder(r.Body).Decode(request); err != nil {
			panic(err)
		}
	}
	switch r.URL.Path {
	case "/api/get_semantic_pending_files":
		request, response := &req_res.GetSemanticPendingFilesRequest{}, &req_res.GetSemanticPendingFilesResponse{}
		decode(request)
		f.asked = append(f.asked, fmt.Sprintf("%s %t", request.Kind, request.RecentDays > 0))
		for _, file := range f.files {
			registered, exist := f.registered[file.id]
			if string(file.kind) != request.Kind || (request.RecentDays > 0 && !file.isRecent) || (exist && !slices.ContainsFunc(registered.Segments, f.isMissing)) {
				continue
			}
			response.TotalCount++
			response.Files = append(response.Files, req_res.SemanticPendingFile{ID: file.id, Path: file.path})
		}
		return response
	case "/api/add_semantic_files":
		request, response := &req_res.AddSemanticFilesRequest{}, &req_res.AddSemanticFilesResponse{}
		decode(request)
		for _, file := range request.Files {
			f.registered[file.ID] = file
			for _, segment := range file.Segments {
				if f.isMissing(segment) {
					response.MissingKeys = append(response.MissingKeys, segment.Key)
				}
			}
		}
		return response
	default:
		request := &req_res.BuildSemanticClustersRequest{}
		decode(request)
		f.builds = append(f.builds, request.Force)
		return &req_res.BuildSemanticClustersResponse{IsBuilt: true, TextCount: 4, ClusterCount: 2, TopCount: 2}
	}
}

// newFakeFileServer は、文書2つ（1つは最近）・画像2枚（1枚は最近）・壊れた画像1枚を持つサーバを作る。
func newFakeFileServer(t *testing.T) (*fakeSemanticServer, *semanticCacheGenerator, *bytes.Buffer, *int) {
	t.Helper()
	fake, generator, out := newFakeSemanticServer(t, 2, 10)
	fake.registered = map[string]req_res.SemanticFile{}
	dir := t.TempDir()
	write := func(name string, content []byte, kind semantic_search.FileKind, isRecent bool) {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		fake.files = append(fake.files, fakeFile{id: name, path: path, kind: kind, isRecent: isRecent})
	}
	picture := func(size int) []byte {
		buffer := bytes.Buffer{}
		if err := jpeg.Encode(&buffer, image.NewGray(image.Rect(0, 0, size, size)), nil); err != nil {
			t.Fatal(err)
		}
		return buffer.Bytes()
	}
	write("old.txt", []byte("昔の文書の中身です"), semantic_search.FileKindDocument, false)
	write("new.txt", []byte("最近の文書の中身です"), semantic_search.FileKindDocument, true)
	write("old.jpg", picture(8), semantic_search.FileKindImage, false)
	write("new.jpg", picture(16), semantic_search.FileKindImage, true)
	embedded := 0

	generator.files = &semanticFileGenerator{
		imageModelVersion: "v1", limits: content_extractor.DefaultLimits(), done: map[string]struct{}{},
		embedImage: func(context.Context, []byte, bool) ([]float32, error) { embedded++; return []float32{1}, nil },
	}
	return fake, generator, out, &embedded
}

func TestGenerateSemanticFiles(t *testing.T) {
	fake, generator, out, embedded := newFakeFileServer(t)
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.registered) != 4 || *embedded != 2 || len(fake.stored) != 2+2+2 {
		t.Errorf("registered %d files, embedded %d images, stored %d vectors\n%s", len(fake.registered), *embedded, len(fake.stored), out)
	}
	// 最近の文書 → 最近の画像 → 昔の文書 → 昔の画像 → 録音
	if order := slices.Compact(slices.Clone(fake.asked)); !slices.Equal(order, []string{"document true", "image true", "document false", "image false", "audio true", "audio false"}) {
		t.Errorf("order = %v", order)
	}
	if !slices.Equal(fake.builds, []bool{false}) {
		t.Errorf("builds = %v", fake.builds)
	}
	if file := fake.registered["new.txt"]; file.Status != "ok" || file.Segments[0].Locator != "line:1" || file.Segments[0].Excerpt != "最近の文書の中身です" {
		t.Errorf("new.txt = %+v", file)
	}

	// もう一度動かしても、計算し直さない
	fake.asked, generator.files.done = nil, map[string]struct{}{}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if *embedded != 2 {
		t.Errorf("images were embedded again: %d", *embedded)
	}
}

// 1つの種類が時間内に終わらなければ、次の種類へ移る（多い種類が終わるまで、ほかを待たせない）。
func TestGenerateSemanticFilesTakesTurns(t *testing.T) {
	fake, generator, _, _ := newFakeFileServer(t)
	for i := range 3 * semanticFilesPerBatch {
		file := fake.files[1] // new.txt（最近の文書）
		file.id = fmt.Sprintf("%d.txt", i)
		fake.files = append(fake.files, file)
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.registered) != len(fake.files) {
		t.Errorf("registered %d / %d files", len(fake.registered), len(fake.files))
	}
	order := slices.Compact(slices.Clone(fake.asked))
	if len(order) < 8 || order[0] != "document true" || order[1] != "image true" || !slices.Contains(order[6:], "document true") {
		t.Errorf("order = %v", order)
	}
}

func TestGenerateSemanticFilesSelectsKinds(t *testing.T) {
	for _, test := range []struct {
		kinds                  []string
		imageModel             string
		texts, files, embedded int
	}{
		{[]string{"document"}, "v1", 0, 2, 0},
		{[]string{"text"}, "v1", 2, 0, 0},
		{nil, "", 2, 2, 0}, // 画像用のモデルが無くても、文と文書は作る
	} {
		fake, generator, out, embedded := newFakeFileServer(t)
		generator.kinds, generator.files.imageModelVersion = test.kinds, test.imageModel
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if len(fake.registered) != test.files || *embedded != test.embedded || len(fake.stored) != test.texts+test.files {
			t.Errorf("%v: %d files, %d images, %d vectors\n%s", test.kinds, len(fake.registered), *embedded, len(fake.stored), out)
		}
	}
}

// 壊れた画像はその画像だけを、モデルの失敗は画像全体をやめる。どちらも、ほかのものは作る。
func TestGenerateSemanticFilesSeparatesBrokenImagesFromEngineFailures(t *testing.T) {
	fake, generator, _, _ := newFakeFileServer(t)
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		return nil, fmt.Errorf("%w: broken", semantic_engine.ErrRejected)
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if file := fake.registered["new.jpg"]; file.Status != "broken" || len(file.Segments) != 0 {
		t.Errorf("broken image = %+v", file)
	}

	fake, generator, _, _ = newFakeFileServer(t)
	calls := 0
	for i := range 20 {
		fake.files = append(fake.files, fakeFile{id: fmt.Sprint(i), path: fake.files[2+i%2].path, kind: semantic_search.FileKindImage})
	}
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		calls++
		return nil, errors.New("the engine stopped")
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if calls != semanticMaxEngineFailures || fake.registered["new.jpg"].Status != "ok" {
		t.Errorf("%d calls, new.jpg = %+v", calls, fake.registered["new.jpg"])
	}
	if len(fake.stored) != 2+2 {
		t.Errorf("texts and documents were not prepared: %d vectors", len(fake.stored))
	}
}

// 画像の多いまとまりの途中で止められても、それまでに計算した分は残る。
func TestGenerateSemanticFilesSendsImagesLittleByLittle(t *testing.T) {
	fake, generator, _, _ := newFakeFileServer(t)
	fake.files = nil
	for i := range semanticFilesPerBatch {
		path := filepath.Join(t.TempDir(), "a.jpg")
		buffer := bytes.Buffer{}
		if err := jpeg.Encode(&buffer, image.NewGray(image.Rect(0, 0, 8+i, 8)), nil); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, buffer.Bytes(), 0o600); err != nil {
			t.Fatal(err)
		}
		fake.files = append(fake.files, fakeFile{id: fmt.Sprintf("%d.jpg", i), path: path, kind: semantic_search.FileKindImage})
	}
	storedAtFirst, storedAtLast := -1, 0
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		storedAtLast = len(fake.stored)
		if storedAtFirst < 0 {
			storedAtFirst = storedAtLast
		}
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if got := storedAtLast - storedAtFirst; got < semanticImagesPerSend {
		t.Errorf("最後の画像を計算する時点で、保存できていたのは %d 件だけ", got)
	}
}

func TestGenerateSemanticFilesBuildsConceptsAtTimeLimit(t *testing.T) {
	fake, generator, _, _ := newFakeFileServer(t)
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		generator.deadline = time.Now().Add(-time.Second)
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.builds) != 1 || len(fake.registered) != 2 {
		t.Errorf("builds = %v, %d files", fake.builds, len(fake.registered))
	}
}

// 文の概念と画像の概念は違うモデルで作るので、代表の文だけを画像用のモデルでも計算する。時間切れの後でも行う。
func TestGenerateSemanticBridge(t *testing.T) {
	fake, generator, out, _ := newFakeFileServer(t)
	fake.bridgeTexts = []string{"代表1", "代表2"}
	embedded := 0
	generator.files.embedText = func(context.Context, string) ([]float32, error) { embedded++; return []float32{1}, nil }
	generator.deadline = time.Now().Add(-time.Second)
	for range 2 {
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
	}
	if embedded != 2 || fake.versions["代表1"] != semantic_search.BridgeModelVersion("v1") || generator.computedCount != 0 {
		t.Errorf("計算した代表の文 = %d 件 %v", embedded, fake.versions)
	}
	// 計算できない文は飛ばし、ほかの文は作る
	fake.bridgeTexts = []string{"計算できない", "代表4"}
	generator.files.embedText = func(_ context.Context, text string) ([]float32, error) {
		if text == "計算できない" {
			return nil, semantic_engine.ErrRejected
		}
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil || fake.versions["代表4"] == "" {
		t.Errorf("計算できない文のせいで、ほかの文ができていない（%v）", err)
	}
	// モデルが動かなくても、そこまでに作ったものは成功として終わる
	fake.bridgeTexts = []string{"代表5"}
	generator.files.embedText = func(context.Context, string) ([]float32, error) { return nil, errors.New("起動しない") }
	out.Reset()
	if err := generator.run(t.Context(), nil); err != nil || !strings.Contains(out.String(), "起動しない") {
		t.Errorf("比べられないだけで失敗になった、または知らせていない: %v\n%s", err, out.String())
	}
	// 画像用のモデルが無ければ、比べる相手も無いので計算しない
	generator.files.imageModelVersion, fake.bridgeTexts = "", []string{"代表3"}
	if err := generator.run(t.Context(), nil); err != nil || embedded != 2 {
		t.Errorf("画像用のモデルが無いのに計算した（%d 件 %v）", embedded, err)
	}
}
