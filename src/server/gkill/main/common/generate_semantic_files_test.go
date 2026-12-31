package common

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/gkill_plugin"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/api/req_res"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// fakeSemanticFiles は fakeSemanticServer のうち、ファイルの部分。
type fakeSemanticFiles struct {
	files      []fakeFile
	registered map[string]req_res.SemanticFile
	asked      []string // 一覧を求められた順（種類と「最近だけか」）
	fileLimit  int      // 1回に渡すファイルの数。0 なら全部
	added      []string // 調べた結果を受け取った順
	// contents は、プラグインの記録の ID → 本文。無ければ、受け取れない
	contents map[string]string
	// contentAsked は、本文を求められた記録
	contentAsked []string
	// attachments は、本文の写真のキー → 中身。attachmentStatus にあるキーは、そのステータスで断る
	attachments      map[string][]byte
	attachmentStatus map[string]int
	attachmentAsked  []string
}

type fakeFile struct {
	id, path string
	repName  string // プラグインの記録だけ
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
			if string(file.kind) == request.Kind && (request.RecentDays == 0 || file.isRecent) {
				response.AllCount++
			}
			registered, exist := f.registered[file.id]
			if string(file.kind) != request.Kind || (request.RecentDays > 0 && !file.isRecent) || (exist && !slices.ContainsFunc(registered.Segments, f.isMissing)) {
				continue
			}
			response.TotalCount++
			if f.fileLimit > 0 && len(response.Files) >= f.fileLimit {
				continue
			}
			response.Files = append(response.Files, req_res.SemanticPendingFile{ID: file.id, Path: file.path, RepName: file.repName})
		}
		return response
	case "/api/get_plugin_content_html":
		request, response := &req_res.GetPluginContentHTMLRequest{}, &req_res.GetPluginContentHTMLResponse{}
		decode(request)
		f.contentAsked = append(f.contentAsked, request.KyouID)
		content, exist := f.contents[request.KyouID]
		if !exist || !request.NoCache || request.RepName == "" {
			response.Errors = append(response.Errors, &message.GkillError{ErrorCode: message.GetPluginContentHTMLError, ErrorMessage: "failed"})
		}
		response.HTML = content
		for key, attachment := range f.attachments {
			response.Attachments = append(response.Attachments, gkill_plugin.PluginAttachment{Key: key, SizeBytes: int64(len(attachment))})
		}
		return response
	case "/api/add_semantic_files":
		request, response := &req_res.AddSemanticFilesRequest{}, &req_res.AddSemanticFilesResponse{}
		decode(request)
		for _, file := range request.Files {
			f.registered[file.ID] = file
			f.added = append(f.added, file.ID)
			for _, segment := range file.Segments {
				if f.isMissing(segment) {
					response.MissingKeys = append(response.MissingKeys, segment.Key)
				}
			}
		}
		return response
	}
	panic(r.URL.Path)
}

func (f *fakeSemanticServer) serveAttachment(w http.ResponseWriter, r *http.Request) {
	query := r.URL.Query()
	key := query.Get("key")
	f.attachmentAsked = append(f.attachmentAsked, key)
	cookie, err := r.Cookie("gkill_session_id")
	if err != nil || cookie.Value == "" || query.Get("rep_name") == "" || f.contents[query.Get("kyou_id")] == "" {
		w.WriteHeader(http.StatusForbidden)
		return
	}
	if status := f.attachmentStatus[key]; status != 0 {
		w.WriteHeader(status)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(f.attachments[key]))
	_, _ = w.Write(f.attachments[key])
}

// newFakeFileServer は、文書2つ（1つは最近）・画像2枚（1枚は最近）・破損した画像1枚を持つサーバを作る。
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
		imageModelVersion: "v1", newExtractor: newFileExtractor, done: map[string]struct{}{},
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
	// 最近の文書 → 最近の画像 → 昔の文書 → 昔の画像
	if !slices.Equal(fake.added, []string{"new.txt", "new.jpg", "old.txt", "old.jpg"}) {
		t.Errorf("作った順 = %v", fake.added)
	}
	// 全期間の一覧は、最初に数えたときのものを使い、作る番が来ても聞き直さない
	if !slices.Equal(fake.asked, []string{"document false", "plugin false", "image false", "audio false", "document true", "plugin true", "image true", "audio true"}) {
		t.Errorf("一覧を求めた順 = %v", fake.asked)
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

// 出す数は、いつも種類の全部のうちの残り。「最近のものだけ」や、文書の中の文の数を「残り」として出さない。
func TestGenerateSemanticFilesPrintsWholeCounts(t *testing.T) {
	_, generator, out, _ := newFakeFileServer(t)
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		generator.lastProgress = time.Time{} // 次の進み具合を、間を空けずに出させる
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	got := []string{}
	for line := range strings.Lines(out.String()) {
		if strings.Contains(line, "画像と動画") || strings.Contains(line, "数えています") {
			line, _, _ = strings.Cut(strings.TrimSpace(line), "（")
			got = append(got, strings.TrimPrefix(line, "testuser: "))
		}
	}
	want := []string{
		"件数を数えています", "画像と動画 全 2 件のうち、残り 2 件", // ファイルの数
		"件数を数えています", // 記録の文の数
		"まだ作っていない最近 30 日の画像と動画をサーバに問い合わせています",
		"画像と動画を、最近 30 日のものから作ります", "画像と動画 全 2 件のうち、残り 1 件",
		"画像と動画を作ります", "画像と動画 全 2 件のうち、残り 0 件",
	}
	if !slices.Equal(got, want) {
		t.Errorf("出力 = %q\nwant %q\n全部 = %s", got, want, out)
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
	first, last := slices.Index(fake.added, "new.jpg"), len(fake.added)-1
	if first < 0 || first > 2*semanticFilesPerBatch || !strings.HasSuffix(fake.added[last], ".txt") {
		t.Errorf("文書の途中で画像に移っていない: %v", fake.added)
	}
	// 種類を何度切り替えても、全期間の一覧は1回しか求めない。最近の一覧は、番が来るたびに求める
	count := func(want string) (count int) {
		for _, asked := range fake.asked {
			if asked == want {
				count++
			}
		}
		return count
	}
	if whole, recent := count("document false"), count("document true"); whole != 1 || recent < 2 {
		t.Errorf("一覧を求めた回数: 全期間 %d 回, 最近 %d 回\n%v", whole, recent, fake.asked)
	}
}

// 一覧に入りきらない分は受け取り直して全部作り、時間のたった一覧も受け取り直す。
func TestGenerateSemanticFilesAsksForNextList(t *testing.T) {
	for name, c := range map[string]struct {
		fileLimit int
		age       time.Duration
		wantAsked int
	}{
		"一覧に全部入る":    {0, 0, 1},
		"1件ずつしか入らない": {1, 0, 3}, // old.jpg・a.jpg・b.jpg
		"一覧が古くなった":   {0, 2 * semanticFileListTime, 2},
	} {
		fake, generator, _, _ := newFakeFileServer(t)
		picture := fake.files[2] // old.jpg
		fake.files = []fakeFile{picture, {id: "a.jpg", path: picture.path, kind: picture.kind}, {id: "b.jpg", path: picture.path, kind: picture.kind}}
		fake.fileLimit = c.fileLimit
		generator.kinds, generator.files.stageTime = []string{"image"}, time.Minute
		if err := generator.countFiles(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		list := generator.files.lists[semanticFileStage{kind: semantic_search.FileKindImage}]
		list.receivedAt = list.receivedAt.Add(-c.age)
		if _, err := generator.runFiles(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		asked := 0
		for _, a := range fake.asked {
			if a == "image false" {
				asked++
			}
		}
		if asked != c.wantAsked || len(fake.registered) != 3 {
			t.Errorf("%s: 一覧を求めた回数 = %d, want %d。作ったファイル %d 件", name, asked, c.wantAsked, len(fake.registered))
		}
	}
}

// 残り時間には、計算だけでなく、一覧を受け取り直す時間と、種類を切り替えるたびに調べる時間も入れる。
func TestRemainingTimeIncludesWaits(t *testing.T) {
	const kind = semantic_search.FileKindImage
	for name, c := range map[string]struct {
		pending    int
		perFile    time.Duration
		switchWait time.Duration
		want       time.Duration
	}{
		"今の一覧で終わる":          {60, time.Second, time.Minute, time.Minute},
		"一覧に入りきらない（2回受け取る）": {2 * semantic_search.MaxPendingFiles, 10 * time.Millisecond, 0, 400*time.Second + 2*3*time.Minute},
		"一覧が古くなる（2回受け取る）":   {7200, time.Second, 0, 2*time.Hour + 2*3*time.Minute},
		"切り替え8回と一覧2回":       {7200, time.Second, time.Minute, 2*time.Hour + 2*3*time.Minute + 8*time.Minute},
	} {
		generator := &semanticCacheGenerator{lastSwitchWait: c.switchWait, files: &semanticFileGenerator{
			counts:    map[semantic_search.FileKind]semantic_search.Count{kind: {Pending: c.pending}},
			listWaits: map[semantic_search.FileKind]time.Duration{kind: 3 * time.Minute},
		}}
		if got := generator.remainingTime(kind, semanticFilePace{spent: 10 * c.perFile, files: 10}); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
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

// 破損した画像はその画像だけを、モデルの失敗は画像全体をやめる。どちらも、ほかのものは作る。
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

// 時間切れになっても失敗にせず、そこまでに作った分を残して終わる。
func TestGenerateSemanticFilesStopsAtTimeLimit(t *testing.T) {
	fake, generator, _, _ := newFakeFileServer(t)
	generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) {
		generator.deadline = time.Now().Add(-time.Second)
		return []float32{1}, nil
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if len(fake.registered) != 2 {
		t.Errorf("registered %d files", len(fake.registered))
	}
}

// fakeImageEngine は、渡された関数で答える画像用のモデル。
type fakeImageEngine struct {
	embedImage func(jpeg []byte) ([]float32, error)
}

func (e fakeImageEngine) EmbedImage(_ context.Context, jpeg []byte) ([]float32, error) {
	return e.embedImage(jpeg)
}
func (e fakeImageEngine) EmbedAudio(context.Context, []byte) ([]float32, error) {
	return []float32{2}, nil
}
func (e fakeImageEngine) Close() error { return nil }

// GPU が動かなくなっても、画像を飛ばしたり破損したことにしたりせず、同じ画像から CPU で続ける。
func TestImageEmbedderContinuesOnCPU(t *testing.T) {
	broken := []byte("broken")
	answer := func(content []byte) ([]float32, error) {
		if bytes.Equal(content, broken) {
			return nil, fmt.Errorf("%w: broken", semantic_engine.ErrRejected)
		}
		return []float32{1}, nil
	}
	failWith := func(err error) func([]byte) ([]float32, error) {
		return func([]byte) ([]float32, error) { return nil, err }
	}
	for name, c := range map[string]struct {
		startErr    error
		onGPU       func([]byte) ([]float32, error)
		content     []byte
		wantDevices []string
		wantErr     error
	}{
		"GPU で計算できる":          {nil, answer, []byte("jpeg"), []string{"Vulkan0"}, nil},
		"破損した画像なら CPU に替えない":  {nil, answer, broken, []string{"Vulkan0"}, semantic_engine.ErrRejected},
		"GPU で起動できない":         {errors.New("out of memory"), nil, []byte("jpeg"), []string{"Vulkan0", ""}, nil},
		"途中で止まった":             {nil, failWith(errors.New("stopped")), []byte("jpeg"), []string{"Vulkan0", ""}, nil},
		"何を渡しても断られる":          {nil, failWith(semantic_engine.ErrRejected), []byte("jpeg"), []string{"Vulkan0", ""}, nil},
		"断られ、CPU でも破損した画像だった": {nil, failWith(semantic_engine.ErrRejected), broken, []string{"Vulkan0", ""}, semantic_engine.ErrRejected},
	} {
		devices, out := []string{}, bytes.Buffer{}
		embedder := &imageEmbedder{
			out: &out,
			chooseDevice: func(context.Context) external_tools.ImageDevice {
				return external_tools.ImageDevice{ID: "Vulkan0", Name: "Test GPU"}
			},
			start: func(_ context.Context, device external_tools.ImageDevice) (imageEngine, error) {
				devices = append(devices, device.ID)
				if device.ID == "" {
					return fakeImageEngine{answer}, nil
				}
				if c.startErr != nil {
					return nil, c.startErr
				}
				return fakeImageEngine{c.onGPU}, nil
			},
		}
		_, err := embedder.embed(t.Context(), c.content, false)
		if !errors.Is(err, c.wantErr) || (c.wantErr == nil && err != nil) {
			t.Errorf("%s: err = %v", name, err)
		}
		// 次の画像も、替えた後の装置のまま計算する
		if _, err := embedder.embed(t.Context(), []byte("next"), false); err != nil {
			t.Errorf("%s: 次の画像 = %v", name, err)
		}
		if !slices.Equal(devices, c.wantDevices) {
			t.Errorf("%s: devices = %q", name, devices)
		}
		if isTold := bytes.Contains(out.Bytes(), []byte("CPU で続けます")); isTold != (len(c.wantDevices) == 2) {
			t.Errorf("%s: 出力 = %s", name, out.String())
		}
	}
}

// 装置を測るのは、計算する画像が出てきてから1回だけ。--image_device cpu なら測らない。
func TestImageEmbedderChoosesDeviceOnce(t *testing.T) {
	chosen := 0
	embedder := &imageEmbedder{
		out:          io.Discard,
		chooseDevice: func(context.Context) external_tools.ImageDevice { chosen++; return external_tools.ImageDevice{} },
		start: func(context.Context, external_tools.ImageDevice) (imageEngine, error) {
			return fakeImageEngine{func([]byte) ([]float32, error) { return []float32{1}, nil }}, nil
		},
	}
	for _, isAudio := range []bool{false, true, false} {
		if _, err := embedder.embed(t.Context(), nil, isAudio); err != nil {
			t.Fatal(err)
		}
	}
	if chosen != 1 {
		t.Errorf("chosen %d times", chosen)
	}
	if newImageEmbedder(io.Discard, external_tools.SemanticImageModel{}, true).chooseDevice != nil {
		t.Error("CPU だけを使う指定なのに、装置を選ぼうとしている")
	}
}

// プラグインの本文は、画像用のモデルが無くても、見えている文を「記録の文」として登録する。文書と同じ順番で作る。
func TestGenerateSemanticPluginContents(t *testing.T) {
	fake, generator, out, _ := newFakeFileServer(t)
	generator.files.imageModelVersion = ""
	fake.contents = map[string]string{
		"old-chat": "<p>昔の会話の<b>中身</b>です</p>",
		"new-chat": "<p>最近の会話の中身です</p><details><summary>道具の使用結果</summary>見えない記録です</details>",
	}
	fake.files = append(fake.files,
		fakeFile{id: "old-chat", repName: "TestChat", kind: semantic_search.FileKindPlugin},
		fakeFile{id: "new-chat", repName: "TestChat", kind: semantic_search.FileKindPlugin, isRecent: true})
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(fake.added, []string{"new.txt", "new-chat", "old.txt", "old-chat"}) {
		t.Errorf("作った順 = %v\n%s", fake.added, out)
	}
	chat := fake.registered["new-chat"]
	if chat.Kind != "plugin" || chat.Status != "ok" || len(chat.Segments) != 1 || chat.Segments[0].Target != "text" || chat.Segments[0].Locator != "" || chat.Segments[0].Excerpt != "最近の会話の中身です\n道具の使用結果" {
		t.Errorf("new-chat = %+v", chat)
	}
	if fake.registered["old.txt"].Segments[0].Target != "file" {
		t.Errorf("文書の対象 = %+v", fake.registered["old.txt"])
	}
	if len(fake.stored) != 2+2+2 {
		t.Errorf("ベクトル = %d 件", len(fake.stored))
	}

	// 種類を選べる
	fake, generator, _, _ = newFakeFileServer(t)
	fake.contents = map[string]string{"chat": "<p>会話の中身です</p>"}
	fake.files = append(fake.files, fakeFile{id: "chat", repName: "TestChat", kind: semantic_search.FileKindPlugin})
	generator.kinds = []string{"plugin"}
	if err := generator.run(t.Context(), nil); err != nil || !slices.Equal(fake.added, []string{"chat"}) || len(fake.stored) != 1 {
		t.Errorf("--kinds plugin で作ったもの = %v, ベクトル %d 件 (%v)", fake.added, len(fake.stored), err)
	}
}

// 本文を受け取れない記録は登録しない（次の実行で試す）。続けて失敗した記録先だけを飛ばし、ほかは作る。
func TestGenerateSemanticPluginContentsSkipsBrokenPlugin(t *testing.T) {
	fake, generator, out, _ := newFakeFileServer(t)
	fake.files, fake.contents = nil, map[string]string{}
	generator.kinds = []string{"plugin"}
	for i := range 10 {
		id := fmt.Sprintf("working-%d", i)
		fake.contents[id] = fmt.Sprintf("<p>会話の中身です%d</p>", i)
		if i == 5 {
			delete(fake.contents, id) // 1件だけの失敗では、残りを飛ばさない
		}
		fake.files = append(fake.files,
			fakeFile{id: fmt.Sprintf("broken-%d", i), repName: "Broken", kind: semantic_search.FileKindPlugin},
			fakeFile{id: id, repName: "Working", kind: semantic_search.FileKindPlugin})
	}
	if err := generator.run(t.Context(), nil); err != nil {
		t.Fatal(err)
	}
	asked := 0
	for _, id := range fake.contentAsked {
		if strings.HasPrefix(id, "broken-") {
			asked++
		}
	}
	if asked != semanticMaxPluginFailures || len(fake.registered) != 9 {
		t.Errorf("失敗する記録先に聞いた回数 = %d, want %d。登録した記録 = %d, want 9", asked, semanticMaxPluginFailures, len(fake.registered))
	}
	if n := strings.Count(out.String(), "Broken の本文を"); n != 1 || strings.Contains(out.String(), "Working の本文を") {
		t.Errorf("飛ばしたことの表示 = %d 回\n%s", n, out)
	}
}

// プラグインの本文に埋め込まれた画像も計算する。画像用のモデルが無い・動かないときも、文は今までどおり作る。
func TestGenerateSemanticPluginContentsWithImages(t *testing.T) {
	buffer := bytes.Buffer{}
	if err := jpeg.Encode(&buffer, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	content := "<p>画像の付いた投稿です</p><details><summary>画像を見る</summary><img src=\"data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buffer.Bytes()) + "\"></details>"
	for _, test := range []struct {
		name         string
		modelVersion string
		embedErr     error
		wantVectors  int
	}{
		{"画像用のモデルがある", "v1", nil, 2},
		{"画像用のモデルが無い", "", nil, 1},
		{"画像用のモデルが動かない", "v1", errors.New("the engine stopped"), 1},
	} {
		fake, generator, out, _ := newFakeFileServer(t)
		fake.files = []fakeFile{{id: "post", repName: "TestPosts", kind: semantic_search.FileKindPlugin}}
		fake.contents = map[string]string{"post": content}
		generator.kinds = []string{"plugin"}
		generator.files.imageModelVersion = test.modelVersion
		generator.files.embedImage = func(context.Context, []byte, bool) ([]float32, error) { return []float32{1}, test.embedErr }
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		post := fake.registered["post"]
		if post.Status != "ok" || len(post.Segments) != 2 || post.Segments[0].Target != "text" || post.Segments[1].Target != "image" || len(fake.stored) != test.wantVectors {
			t.Errorf("%s: %+v, ベクトル %d 件 (want %d)\n%s", test.name, post, len(fake.stored), test.wantVectors, out)
		}
	}
}

// 添付の写真は、本文に埋め込まれていなくても、大きくても計算する。受け取れない写真があっても文は作り、
// 混んでいるだけなら登録せずに次の実行で試す。
func TestGenerateSemanticPluginContentsWithAttachments(t *testing.T) {
	small, large := bytes.Buffer{}, bytes.Buffer{}
	if err := jpeg.Encode(&small, image.NewGray(image.Rect(0, 0, 8, 8)), nil); err != nil {
		t.Fatal(err)
	}
	encoder := png.Encoder{CompressionLevel: png.NoCompression}
	if err := encoder.Encode(&large, image.NewGray(image.Rect(0, 0, 3000, 2000))); err != nil {
		t.Fatal(err)
	}
	if large.Len() <= 4<<20 {
		t.Fatalf("前の上限（4MiB）より大きくない: %d バイト", large.Len())
	}
	for _, test := range []struct {
		name         string
		failedKey    string
		failedStatus int
		wantStatus   string // 空なら登録しない。一覧に無いキーがあるので、全部受け取れても partial
		wantVectors  int
		wantAsked    int
	}{
		{"どちらも受け取れる", "", 0, "partial", 3, 2},
		{"片方が無い", "small", http.StatusNotFound, "partial", 2, 2},
		{"片方が失敗する", "small", http.StatusInternalServerError, "partial", 2, 2},
		{"混んでいる", "small", http.StatusServiceUnavailable, "", 0, 1},
		{"セッションが切れた", "small", http.StatusUnauthorized, "", 0, 1},
	} {
		fake, generator, out, _ := newFakeFileServer(t)
		fake.files = []fakeFile{{id: "post", repName: "Test & Posts", kind: semantic_search.FileKindPlugin}}
		fake.contents = map[string]string{"post": `<p>写真の付いた投稿です</p><img data-gkill-attachment="small"><img data-gkill-attachment="large"><img data-gkill-attachment="not listed">`}
		fake.attachments = map[string][]byte{"small": small.Bytes(), "large": large.Bytes()}
		fake.attachmentStatus = map[string]int{test.failedKey: test.failedStatus}
		generator.kinds = []string{"plugin"}
		biggest := 0
		generator.files.embedImage = func(_ context.Context, content []byte, _ bool) ([]float32, error) {
			config, format, err := image.DecodeConfig(bytes.NewReader(content))
			if err != nil || format != "jpeg" {
				t.Errorf("%s: モデルに渡した画像 = %s, %v", test.name, format, err)
			}
			biggest = max(biggest, config.Width)
			return []float32{1}, nil
		}
		if err := generator.run(t.Context(), nil); err != nil {
			t.Fatal(err)
		}
		if post := fake.registered["post"]; post.Status != test.wantStatus || len(fake.stored) != test.wantVectors {
			t.Errorf("%s: %+v, ベクトル %d 件 (want %d)\n%s", test.name, post, len(fake.stored), test.wantVectors, out)
		}
		if len(fake.attachmentAsked) != test.wantAsked {
			t.Errorf("%s: 頼んだ写真 = %v, want %d 回", test.name, fake.attachmentAsked, test.wantAsked)
		}
		if test.wantVectors > 1 && biggest != semantic_engine.ImageBoxPixels {
			t.Errorf("%s: 大きな写真の幅 = %d, want %d", test.name, biggest, semantic_engine.ImageBoxPixels)
		}
	}
}
