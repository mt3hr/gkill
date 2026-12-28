package external_tools

// 外部ツールを入れる・探す・消す処理のテスト。
//
// 配布元へはつながない。テスト内で起動したモックの配布サーバから、ダミーの zip をダウンロードさせる。
// 「入れたツールが動くか」の確認もモックに差し替える（ダミーの実行ファイルなので動かない）。

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

func TestMain(m *testing.M) {
	restore := cli_lang.SetJapaneseForTest(true)
	code := m.Run()
	restore()
	os.Exit(code)
}

// fakeSite はモックの配布サーバ。パスごとに、返す中身と動きを決める。
type fakeSite struct {
	server *httptest.Server
	mu     sync.Mutex
	// handlers はパス → 応答の作り方。無いパスは 404
	handlers map[string]http.HandlerFunc
	requests []string
}

func newFakeSite(t *testing.T) *fakeSite {
	t.Helper()
	site := &fakeSite{handlers: map[string]http.HandlerFunc{}}
	site.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		site.mu.Lock()
		site.requests = append(site.requests, r.URL.Path)
		handler := site.handlers[r.URL.Path]
		site.mu.Unlock()
		if handler == nil {
			http.NotFound(w, r)
			return
		}
		handler(w, r)
	}))
	t.Cleanup(site.server.Close)
	return site
}

func (s *fakeSite) requestCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.requests)
}

func (s *fakeSite) serve(path string, content []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[path] = func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(content) }
}

func (s *fakeSite) handle(path string, handler http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handlers[path] = handler
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func makeZip(t *testing.T, files map[string]string) []byte {
	t.Helper()
	buf := &bytes.Buffer{}
	writer := zip.NewWriter(buf)
	for name, content := range files {
		w, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(w, content); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// publish は、モックの配布サーバにバージョンを1つ置き、その表を返す。
func (s *fakeSite) publish(t *testing.T, version string) distribution {
	t.Helper()
	content := makeZip(t, map[string]string{
		"build/bin/" + exeName("ffmpeg"):  "fake ffmpeg " + version,
		"build/bin/" + exeName("ffprobe"): "fake ffprobe " + version,
		"build/LICENSE":                   "license",
		"build/doc/manual.html":           "not extracted",
		"../evil.txt":                     "not extracted",
	})
	path := "/" + version + "/ffmpeg.zip"
	s.serve(path, content)
	sum := sha256.Sum256(content)
	return distribution{
		Version: version,
		Origin:  "https://example.invalid",
		Archives: []archive{{
			URL:    s.server.URL + path,
			Size:   int64(len(content)),
			SHA256: hex.EncodeToString(sum[:]),
			Files: []archiveFile{
				{Entry: "build/bin/" + exeName("ffmpeg"), Name: exeName("ffmpeg"), Tool: FFMPEG},
				{Entry: "build/bin/" + exeName("ffprobe"), Name: exeName("ffprobe"), Tool: FFPROBE},
				{Entry: "build/LICENSE", Name: "LICENSE", Optional: true},
				{Entry: "build/README.txt", Name: "README.txt", Optional: true},
			},
		}},
	}
}

// newTestInstaller は、保存先も PATH も一時フォルダーの installer を作る。
func newTestInstaller(t *testing.T, site *fakeSite, dist distribution) (*installer, *bytes.Buffer) {
	t.Helper()
	originalToolsDir := gkill_options.ToolsDir
	gkill_options.ToolsDir = filepath.Join(t.TempDir(), "tools")
	t.Cleanup(func() {
		gkill_options.ToolsDir = originalToolsDir
		forgetLookups()
	})
	t.Setenv("PATH", t.TempDir())
	forgetLookups()

	client := site.server.Client()
	client.CheckRedirect = checkDownloadRedirect
	out := &bytes.Buffer{}
	return &installer{
		toolsDir:      ToolsDir(),
		platform:      "test/arch",
		glibcVersion:  func() string { return "" },
		distributions: map[string]map[string]distribution{PackageFFMPEG: {"test/arch": dist}},
		client:        client,
		stallTimeout:  10 * time.Second,
		retryWait:     time.Millisecond,
		verify:        func(context.Context, string, string) error { return nil },
		runCommand: func(context.Context, io.Writer, string, ...string) error {
			return errors.New("runCommand must not be called")
		},
		listGPUs: func(context.Context, SemanticImageModel) ([]semantic_engine.Device, error) {
			return []semantic_engine.Device{{ID: "Vulkan0", Name: "Test GPU"}}, nil
		},
		hasGPUDevice: func() bool { return false },
		out:          out,
	}, out
}

func putToolsOnPath(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, exeName(name)), []byte("from path"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", dir)
	return dir
}

func mustLookup(t *testing.T, name string) Tool {
	t.Helper()
	tool, ok := Lookup(name)
	if !ok {
		t.Fatalf("%s が見つからない", name)
	}
	return tool
}

func assertNoToolsDir(t *testing.T, i *installer) {
	t.Helper()
	if _, err := os.Stat(i.toolsDir); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("保存先に何か残っている: %v", err)
	}
}

// 入れると、その場で（再起動なしに）見つかる。2回目は通信しない。
func TestInstallMakesToolsAvailableAndIsIdempotent(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstaller(t, site, site.publish(t, "9.1"))
	if _, ok := Lookup(FFMPEG); ok {
		t.Fatal("入れる前から見つかっている")
	}

	before := time.Now()
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	for _, name := range []string{FFMPEG, FFPROBE} {
		tool := mustLookup(t, name)
		if tool.Source != SourceGkill || !strings.HasPrefix(tool.Path, i.toolsDir) || !filepath.IsAbs(tool.Path) {
			t.Errorf("%s: 入れたものが使われていない: %+v", name, tool)
		}
		if tool.InstalledAt.Before(before) || tool.InstalledAt.After(time.Now()) {
			t.Errorf("%s: 入れた日時がおかしい: %v", name, tool.InstalledAt)
		}
		if content, err := os.ReadFile(tool.Path); err != nil || string(content) != "fake "+name+" 9.1" {
			t.Errorf("%s: 中身が違う: %q %v", name, content, err)
		}
	}
	versionDir := filepath.Dir(mustLookup(t, FFMPEG).Path)
	names := []string{}
	entries, err := os.ReadDir(versionDir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if want := []string{"LICENSE", exeName("ffmpeg"), exeName("ffprobe")}; !slices.Equal(names, want) {
		t.Errorf("取り出したもの = %v, want %v（zip 本体や使わないファイルを残さない）", names, want)
	}
	if status := i.status(PackageFFMPEG); !status.Installed || status.Source != SourceGkill || status.Version != "9.1" || status.UpdateAvailable {
		t.Errorf("status = %+v", status)
	}

	requests := site.requestCount()
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatalf("2回目の install: %v", err)
	}
	if site.requestCount() != requests {
		t.Error("入っているのに、もう一度通信している")
	}
}

// 中身が表と違うものは使わず、やり直しもせず、今まで使っていたバージョンを残す。
func TestInstallRejectsUnexpectedContentAndKeepsCurrentVersion(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	current := mustLookup(t, FFMPEG)

	next := site.publish(t, "9.2")
	next.Archives[0].SHA256 = strings.Repeat("0", 64)
	i.distributions[PackageFFMPEG]["test/arch"] = next
	requests := site.requestCount()
	err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "ハッシュが一致しない") {
		t.Fatalf("違う中身を受け入れている: %v", err)
	}
	if got := site.requestCount() - requests; got != 1 {
		t.Errorf("やり直しても同じなのに %d 回取っている", got)
	}
	if got := mustLookup(t, FFMPEG); got.Path != current.Path {
		t.Errorf("今までのバージョンが使われなくなっている: %q → %q", current.Path, got.Path)
	}
	entries, err := os.ReadDir(i.packageDir(PackageFFMPEG))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 2 { // インストール記録と今までのバージョン
		t.Errorf("途中のファイルが残っている: %v", entries)
	}
}

// 表の大きさより長い応答は、最後まで取らずに拒む。
func TestInstallStopsReadingOversizedContent(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	dist.Archives[0].Size -= 10
	i, _ := newTestInstaller(t, site, dist)
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err == nil {
		t.Fatal("表より大きいファイルを受け入れている")
	}
	assertNoToolsDir(t, i)
}

// tar.gz の中のリンクは、同じフォルダーの中のファイル名を指すものだけを受け入れる。
// 外を指すリンクを作ると、その名前を開いたときに、保存先の外のファイルを読み書きしてしまう。
func TestExtractFolderOfTarRejectsLinksPointingOutside(t *testing.T) {
	for _, linkname := range []string{"../outside.so", "sub/inside.so", "/etc/passwd", "..", ".", ""} {
		t.Run(linkname, func(t *testing.T) {
			buf := &bytes.Buffer{}
			zipped := gzip.NewWriter(buf)
			writer := tar.NewWriter(zipped)
			if err := writer.WriteHeader(&tar.Header{Name: "tool/libtool.so", Typeflag: tar.TypeSymlink, Linkname: linkname}); err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(writer.Close(), zipped.Close()); err != nil {
				t.Fatal(err)
			}
			archivePath := filepath.Join(t.TempDir(), "tool.tar.gz")
			if err := os.WriteFile(archivePath, buf.Bytes(), 0o600); err != nil {
				t.Fatal(err)
			}

			destDir := t.TempDir()
			folder := &archiveFolder{Path: "tool", IsTar: true, Wanted: regexp.MustCompile(`^libtool\.so$`), ToolFile: "libtool.so"}
			err := extractFolder(archivePath, folder, destDir)
			if err == nil || !strings.Contains(err.Error(), "unexpected link") {
				t.Errorf("%q を指すリンクを拒んでいない: %v", linkname, err)
			}
			if _, err := os.Lstat(filepath.Join(destDir, "libtool.so")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("リンクが作られている: %v", err)
			}
		})
	}
}

// 途中で切れたら取り直す。切れ続けたら、何も残さずに失敗する。
func TestInstallRetriesWhenDownloadIsCutOff(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	complete := site.handlers["/9.1/ffmpeg.zip"]
	failures := 2
	cut := func(w http.ResponseWriter, r *http.Request) {
		if failures > 0 {
			failures--
			w.Header().Set("Content-Length", "1000000")
			_, _ = w.Write([]byte("short"))
			return // 宣言した長さに届かないまま切る
		}
		complete(w, r)
	}
	site.handle("/9.1/ffmpeg.zip", cut)

	i, out := newTestInstaller(t, site, dist)
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatalf("取り直しても入らない: %v\n%s", err, out)
	}
	if got := site.requestCount(); got != 3 {
		t.Errorf("取りに行った回数 = %d, want 3", got)
	}

	if err := i.remove(PackageFFMPEG); err != nil {
		t.Fatal(err)
	}
	failures = 100
	err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
	if err == nil {
		t.Fatal("切れ続けているのに成功している")
	}
	if got := site.requestCount(); got != 3+downloadAttempts {
		t.Errorf("取りに行った回数 = %d, want %d", got, 3+downloadAttempts)
	}
	assertNoToolsDir(t, i)
}

// 途中で何も届かなくなったら、待ち続けずに打ち切る。
func TestInstallGivesUpWhenDownloadStalls(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	site.handle("/9.1/ffmpeg.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("PK"))
		w.(http.Flusher).Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	})
	i, _ := newTestInstaller(t, site, dist)
	i.stallTimeout = 200 * time.Millisecond
	err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "何も届きませんでした") {
		t.Fatalf("止まった通信を打ち切れていない: %v", err)
	}
	assertNoToolsDir(t, i)
}

// 配布元に無いときは、やり直さずに手動でインストールする方法を添えて失敗する。
func TestInstallDoesNotRetryNotFound(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	dist.Archives[0].URL = site.server.URL + "/missing.zip"
	i, _ := newTestInstaller(t, site, dist)
	i.platform = "linux/amd64"
	i.distributions[PackageFFMPEG] = map[string]distribution{"linux/amd64": dist}
	err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "404") || !strings.Contains(err.Error(), "apt install ffmpeg") {
		t.Fatalf("理由と案内が出ていない: %v", err)
	}
	if got := site.requestCount(); got != 1 {
		t.Errorf("無いものを %d 回取りに行っている", got)
	}
	assertNoToolsDir(t, i)
}

// https でない URL からは、転送された先であっても取らない。
func TestInstallRefusesPlainHTTP(t *testing.T) {
	plainRequests := 0
	plain := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { plainRequests++ }))
	t.Cleanup(plain.Close)

	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	site.handle("/redirect.zip", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, plain.URL, http.StatusFound) })
	for name, url := range map[string]string{"直接": plain.URL, "転送": site.server.URL + "/redirect.zip"} {
		t.Run(name, func(t *testing.T) {
			dist.Archives[0].URL = url
			i, _ := newTestInstaller(t, site, dist)
			if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err == nil {
				t.Error("https でない場所から取っている")
			}
		})
	}
	if plainRequests != 0 {
		t.Errorf("https でない場所へ %d 回つないでいる", plainRequests)
	}
}

// 取ってきたものがこの端末で動かなければ、切り替えずに元のままにする。
func TestInstallRollsBackWhenToolDoesNotRun(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	i.verify = func(_ context.Context, tool string, _ string) error {
		if tool == FFPROBE {
			return errors.New("exec format error")
		}
		return nil
	}
	err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "ffprobe") || !strings.Contains(err.Error(), "exec format error") {
		t.Fatalf("動かないものを入れている: %v", err)
	}
	if _, ok := Lookup(FFMPEG); ok {
		t.Error("動かないバージョンが使われている")
	}
	assertNoToolsDir(t, i)
}

// 入れたものが動かなければ、同じバージョンでも入れ直す。
func TestInstallRepairsBrokenInstallation(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	broken := mustLookup(t, FFMPEG)
	if err := os.WriteFile(broken.Path, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	i.verify = func(_ context.Context, _ string, path string) error {
		if content, err := os.ReadFile(path); err != nil || len(content) == 0 {
			return errors.New("broken")
		}
		return nil
	}
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatalf("入れ直せない: %v", err)
	}
	if got := mustLookup(t, FFMPEG); got.Path == broken.Path || got.ID == broken.ID {
		t.Errorf("動かないものが使われたまま: %+v", got)
	}
}

// PATH にあれば取りに行かない。ignore_path を付けると gkill 専用に入れ、そちらが優先される。
func TestInstallUsesToolsOnPathUnlessIgnored(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstaller(t, site, site.publish(t, "9.1"))
	dir := putToolsOnPath(t, FFMPEG, FFPROBE)

	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if site.requestCount() != 0 {
		t.Error("PATH にあるのに取りに行っている")
	}
	if !strings.Contains(out.String(), dir) || !strings.Contains(out.String(), "--ignore_path") {
		t.Errorf("どれを使うかと、専用に入れる方法が出ていない:\n%s", out)
	}
	tool := mustLookup(t, FFMPEG)
	if tool.Source != SourceSystem || tool.Path != filepath.Join(dir, exeName("ffmpeg")) || !tool.InstalledAt.IsZero() {
		t.Errorf("PATH のもの = %+v", tool)
	}
	if status := i.status(PackageFFMPEG); !status.Installed || status.Source != SourceSystem || status.Path != tool.Path {
		t.Errorf("status = %+v", status)
	}

	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{IgnorePath: true}); err != nil {
		t.Fatal(err)
	}
	if tool := mustLookup(t, FFMPEG); tool.Source != SourceGkill {
		t.Errorf("専用に入れたものが優先されていない: %+v", tool)
	}

	// 消すと PATH のものへ戻る。PATH のものには触らない
	if err := i.remove(PackageFFMPEG); err != nil {
		t.Fatal(err)
	}
	if tool := mustLookup(t, FFMPEG); tool.Source != SourceSystem {
		t.Errorf("消した後に PATH のものへ戻っていない: %+v", tool)
	}
	assertNoToolsDir(t, i)
}

// ffmpeg だけが PATH にあるときは「入っている」と数えない（ffprobe が無いと動画を扱えない）。
func TestInstallDoesNotAcceptHalfOfThePair(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	putToolsOnPath(t, FFMPEG)
	if status := i.status(PackageFFMPEG); status.Installed || status.Source != SourceNone {
		t.Errorf("status = %+v", status)
	}
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if tool := mustLookup(t, FFMPEG); tool.Source != SourceGkill {
		t.Errorf("組で入れたものが使われていない: %+v", tool)
	}
}

// 表のバージョンが上がったら入れ替える。前のバージョンのフォルダーは、その場では消さず、後の実行で消す。
func TestInstallSwitchesToNewVersionAndCleansUpLater(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	oldTool := mustLookup(t, FFMPEG)

	i.distributions[PackageFFMPEG]["test/arch"] = site.publish(t, "9.2")
	if status := i.status(PackageFFMPEG); !status.UpdateAvailable {
		t.Errorf("新しいバージョンがあると出ていない: %+v", status)
	}
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	newTool := mustLookup(t, FFMPEG)
	if newTool.Path == oldTool.Path || newTool.ID == oldTool.ID {
		t.Fatalf("入れ替わっていない: %+v", newTool)
	}
	if _, err := os.Stat(oldTool.Path); err != nil {
		t.Errorf("使用中かもしれない前のバージョンをその場で消している: %v", err)
	}

	old := time.Now().Add(-unusedDirMaxAge - time.Hour)
	for _, dir := range []string{filepath.Dir(oldTool.Path), filepath.Dir(newTool.Path)} {
		if err := os.Chtimes(dir, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(oldTool.Path)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("前のバージョンのフォルダーが残り続ける: %v", err)
	}
	if got := mustLookup(t, FFMPEG); got.Path != newTool.Path {
		t.Errorf("今のバージョンまで消している: %+v", got)
	}
}

// 途中で止めたら、何も残さない。
func TestInstallLeavesNothingWhenCancelled(t *testing.T) {
	site := newFakeSite(t)
	dist := site.publish(t, "9.1")
	ctx, cancel := context.WithCancel(t.Context())
	site.handle("/9.1/ffmpeg.zip", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("PK"))
		w.(http.Flusher).Flush()
		cancel()
		<-r.Context().Done()
	})
	i, _ := newTestInstaller(t, site, dist)
	err := i.install(ctx, PackageFFMPEG, InstallOptions{})
	if err == nil || !strings.Contains(err.Error(), "中止しました") {
		t.Fatalf("中止が伝わっていない: %v", err)
	}
	if got := site.requestCount(); got != 1 {
		t.Errorf("中止した後に %d 回取りに行っている", got-1)
	}
	assertNoToolsDir(t, i)
}

// 表に無い環境では、何も作らずに手動でインストールする方法を出す。
func TestInstallExplainsUnsupportedPlatform(t *testing.T) {
	site := newFakeSite(t)
	for platform, want := range map[string]string{"linux/arm": "apt install ffmpeg", "darwin/arm64": "brew install ffmpeg", "windows/arm64": "winget install Gyan.FFmpeg --source winget", "android/arm64": "ffmpeg を使えません"} {
		t.Run(platform, func(t *testing.T) {
			i, _ := newTestInstaller(t, site, distribution{})
			i.platform = platform
			if status := i.status(PackageFFMPEG); status.Installable || status.Installed {
				t.Errorf("status = %+v", status)
			}
			err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
			if err == nil || !strings.Contains(err.Error(), platform) || !strings.Contains(err.Error(), want) {
				t.Errorf("案内が出ていない: %v", err)
			}
			assertNoToolsDir(t, i)
		})
	}
}

// 配布物が動かないほど古い Linux では、ダウンロードする前にやめて理由と手動でインストールする方法を出す（呼ぶたびに数十 MB をダウンロードして捨てることがない）。
func TestInstallRefusesTooOldGlibcBeforeDownloading(t *testing.T) {
	for _, tt := range []struct {
		glibc       string
		installable bool
	}{{"2.31", false}, {"2.35", true}, {"2.39", true}, {"3.0", true}, {"", true}, {"unknown", true}} {
		t.Run("glibc "+tt.glibc, func(t *testing.T) {
			site := newFakeSite(t)
			dist := site.publish(t, "1.0")
			dist.MinGlibc = "2.35"
			i, _ := newTestInstaller(t, site, dist)
			i.platform = "linux/test"
			i.distributions[PackageFFMPEG] = map[string]distribution{"linux/test": dist}
			i.glibcVersion = func() string { return tt.glibc }

			if status := i.status(PackageFFMPEG); status.Installable != tt.installable || (status.DownloadBytes > 0) != tt.installable {
				t.Errorf("status = %+v", status)
			}
			err := i.install(t.Context(), PackageFFMPEG, InstallOptions{})
			if tt.installable {
				if err != nil {
					t.Errorf("入れられるはずの環境で失敗: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tt.glibc) || !strings.Contains(err.Error(), "2.35") || !strings.Contains(err.Error(), "apt install ffmpeg") {
				t.Errorf("理由と案内が出ていない: %v", err)
			}
			if count := site.requestCount(); count != 0 {
				t.Errorf("入れられないのに %d 回取りに行った", count)
			}
			assertNoToolsDir(t, i)
		})
	}
}

// Termux では pkg に任せ、入れた日時だけを残す。消すときもパッケージには触らない。
func TestInstallOnTermuxUsesPkg(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstaller(t, site, distribution{})
	i.platform = "android/arm64"
	i.termuxPkg = "/data/data/com.termux/files/usr/bin/pkg"
	commands := [][]string{}
	i.runCommand = func(_ context.Context, _ io.Writer, name string, args ...string) error {
		commands = append(commands, append([]string{name}, args...))
		putToolsOnPath(t, FFMPEG, FFPROBE)
		return nil
	}
	if status := i.status(PackageFFMPEG); !status.Installable || status.Installed {
		t.Errorf("status = %+v", status)
	}

	before := time.Now()
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{IgnorePath: true}); err != nil {
		t.Fatalf("install: %v\n%s", err, out)
	}
	if want := []string{i.termuxPkg, "install", "-y", "ffmpeg"}; len(commands) != 1 || !slices.Equal(commands[0], want) {
		t.Fatalf("実行したもの = %v, want [%v]", commands, want)
	}
	if tool := mustLookup(t, FFMPEG); tool.Source != SourceSystem || tool.InstalledAt.Before(before) {
		t.Errorf("入れた日時が残っていない: %+v", tool)
	}

	// 2回目は pkg を呼ばない（ignore_path を付けても、Termux 向けの配布物は pkg にしか無い）
	if err := i.install(t.Context(), PackageFFMPEG, InstallOptions{IgnorePath: true}); err != nil || len(commands) != 1 {
		t.Errorf("2回目: err=%v commands=%v", err, commands)
	}
	if site.requestCount() != 0 {
		t.Error("Termux で配布元へつないでいる")
	}

	out.Reset()
	if err := i.remove(PackageFFMPEG); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "pkg uninstall ffmpeg") || len(commands) != 1 {
		t.Errorf("パッケージを残したことが伝わっていない: %s %v", out, commands)
	}
	if tool := mustLookup(t, FFMPEG); !tool.InstalledAt.IsZero() {
		t.Errorf("記録が残っている: %+v", tool)
	}
	assertNoToolsDir(t, i)
}

// 入れていないものを消しても失敗にしない。
func TestRemoveWithoutInstallation(t *testing.T) {
	site := newFakeSite(t)
	i, out := newTestInstaller(t, site, site.publish(t, "9.1"))
	if err := i.remove(PackageFFMPEG); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "ありません") {
		t.Errorf("何も無かったことが伝わっていない: %s", out)
	}
	assertNoToolsDir(t, i)
}

// インストール記録が破損していたり、保存先の外を指していたりしても、外のものを起動しない。
func TestLookupIgnoresUntrustworthyRecord(t *testing.T) {
	site := newFakeSite(t)
	for name, content := range map[string]string{
		"不正な JSON":   `{"version":`,
		"上のフォルダー":    `{"source":"gkill","dir":"..","files":{"ffmpeg":"outside.exe"}}`,
		"区切りを含むファイル": `{"source":"gkill","dir":"v","files":{"ffmpeg":"../../outside.exe"}}`,
		"実体が無い":      `{"source":"gkill","dir":"v","files":{"ffmpeg":"missing.exe"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			i, _ := newTestInstaller(t, site, distribution{})
			packageDir := i.packageDir(PackageFFMPEG)
			if err := os.MkdirAll(filepath.Join(packageDir, "v"), 0o755); err != nil {
				t.Fatal(err)
			}
			// 名前を ffmpeg にすると、拡張子の付かない Linux では保存先のフォルダー（tools/ffmpeg）とぶつかる
			if err := os.WriteFile(filepath.Join(i.toolsDir, "outside.exe"), []byte("outside"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(packageDir, installRecordFileName), []byte(content), 0o644); err != nil {
				t.Fatal(err)
			}
			if tool, ok := Lookup(FFMPEG); ok {
				t.Errorf("使ってはいけないものが見つかった: %+v", tool)
			}
			forgetLookups()
			dir := putToolsOnPath(t, FFMPEG)
			if tool := mustLookup(t, FFMPEG); tool.Path != filepath.Join(dir, exeName("ffmpeg")) {
				t.Errorf("PATH のものへ進んでいない: %+v", tool)
			}
		})
	}
}

// 別のプロセスの install_tools が入れたものに、探し直すだけで気付く。
func TestLookupNoticesInstallationByAnotherProcess(t *testing.T) {
	site := newFakeSite(t)
	i, _ := newTestInstaller(t, site, site.publish(t, "9.1"))
	if _, ok := Lookup(FFMPEG); ok {
		t.Fatal("入れる前から見つかっている")
	}
	if err := i.installDistribution(t.Context(), PackageFFMPEG, i.distributions[PackageFFMPEG]["test/arch"]); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(lookupCacheTTL + 10*time.Second)
	for {
		if _, ok := Lookup(FFMPEG); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("入れた後も見つからないまま")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// 相対パスの PATH は見ない（どこから起動したかで、指す先が変わる）。
func TestLookupSkipsRelativePathEntries(t *testing.T) {
	site := newFakeSite(t)
	newTestInstaller(t, site, distribution{})
	dir := putToolsOnPath(t, VIPS)
	t.Chdir(filepath.Dir(dir))
	t.Setenv("PATH", filepath.Base(dir))
	if tool, ok := Lookup(VIPS); ok {
		t.Errorf("相対パスの PATH から見つけている: %+v", tool)
	}
	t.Setenv("PATH", filepath.Base(dir)+string(os.PathListSeparator)+dir)
	if tool := mustLookup(t, VIPS); tool.Path != filepath.Join(dir, exeName("vips")) {
		t.Errorf("後ろの絶対パスを見ていない: %+v", tool)
	}
}

func TestParsePackageNames(t *testing.T) {
	// all は扱うものの全部。1つでも欠けると、入らないものと、アンインストールで消し残すものが出る
	all := []string{"ffmpeg", "vips", "semantic", "semantic_image"}
	for _, tt := range []struct{ args, want, named []string }{
		{nil, all, nil},
		{[]string{"all"}, all, nil},
		{[]string{"vips", "all"}, []string{"vips", "ffmpeg", "semantic", "semantic_image"}, []string{"vips"}},
		{[]string{"all", "semantic_image"}, all, []string{"semantic_image"}},
		{[]string{"ffmpeg", "ffmpeg"}, []string{"ffmpeg"}, []string{"ffmpeg", "ffmpeg"}},
		{[]string{"semantic"}, []string{"semantic"}, []string{"semantic"}},
	} {
		if got, err := ParsePackageNames(tt.args); err != nil || !slices.Equal(got.Names, tt.want) || !slices.Equal(got.Named, tt.named) {
			t.Errorf("ParsePackageNames(%v) = %+v, %v", tt.args, got, err)
		}
	}
	if !slices.Equal(all, PackageNames) {
		t.Errorf("PackageNames = %v, want %v", PackageNames, all)
	}
	if _, err := ParsePackageNames([]string{"ffprobe"}); err == nil {
		t.Error("未対応の名前を受け付けている")
	}
}

// --list の1行はインストーラーが読む。空白を含みうる path は最後。
func TestStatusLine(t *testing.T) {
	got := Status{Name: "ffmpeg", Installed: true, Source: SourceGkill, Version: "9.1", Installable: true, DownloadBytes: 123, Path: "/with space/ffmpeg"}.Line()
	if want := "tool=ffmpeg installed=1 source=gkill version=9.1 installable=1 update=0 download_bytes=123 path=/with space/ffmpeg"; got != want {
		t.Errorf("Line() = %q, want %q", got, want)
	}
	got = Status{Name: "ffmpeg", Source: SourceNone}.Line()
	if want := "tool=ffmpeg installed=0 source=none version= installable=0 update=0 download_bytes=0 path="; got != want {
		t.Errorf("Line() = %q, want %q", got, want)
	}
}

// 配布物の表の形。バージョンを上げるときの書き間違い（片方だけ直す・最新版の URL を書く）を止める。
func TestFFmpegDistributionsAreWellFormed(t *testing.T) {
	sha256Pattern := regexp.MustCompile(`^[0-9a-f]{64}$`)
	seen := map[string]string{}
	for platform, dist := range ffmpegDistributions {
		tools := []string{}
		for _, a := range dist.Archives {
			if !strings.HasPrefix(a.URL, "https://") || !strings.HasSuffix(a.URL, ".zip") || !strings.Contains(a.URL, dist.Version) || strings.Contains(a.URL, "latest") {
				t.Errorf("%s: バージョンを固定した https の zip でない: %s", platform, a.URL)
			}
			if !sha256Pattern.MatchString(a.SHA256) || a.Size <= 0 {
				t.Errorf("%s: 比較する値が無い: %+v", platform, a)
			}
			if previous, exists := seen[a.SHA256]; exists {
				t.Errorf("%s: SHA-256 が %s と同じ（コピー間違い）", a.URL, previous)
			}
			seen[a.SHA256] = a.URL
			for _, file := range a.Files {
				if !isPlainFileName(file.Name) {
					t.Errorf("%s: 置く名前がおかしい: %q", platform, file.Name)
				}
				if file.Tool == "" {
					continue
				}
				tools = append(tools, file.Tool)
				if windows := strings.HasPrefix(platform, "windows/"); windows != strings.HasSuffix(file.Name, ".exe") {
					t.Errorf("%s: 実行ファイルの名前がおかしい: %q", platform, file.Name)
				}
			}
		}
		// Linux の配布物は glibc に動的につながっている。バージョンを書き忘れると、動かない端末で毎回ダウンロードして捨てることになる
		if linux := strings.HasPrefix(platform, "linux/"); linux != (dist.MinGlibc != "") || (linux && !isOlderVersion("1.0", dist.MinGlibc)) {
			t.Errorf("%s: MinGlibc がおかしい: %q", platform, dist.MinGlibc)
		}
		slices.Sort(tools)
		if !slices.Equal(tools, []string{FFMPEG, FFPROBE}) {
			t.Errorf("%s: ffmpeg と ffprobe が揃っていない: %v", platform, tools)
		}
	}
	for _, platform := range []string{"windows/amd64", "linux/amd64", "linux/arm64"} {
		if _, exists := ffmpegDistributions[platform]; !exists {
			t.Errorf("%s の配布物が無い", platform)
		}
	}
}

// verifyTool は、起動できないものと、別のプログラムを見分ける。
func TestVerifyTool(t *testing.T) {
	if err := verifyTool(t.Context(), FFMPEG, filepath.Join(t.TempDir(), exeName("ffmpeg"))); err == nil {
		t.Error("無いファイルを動くと言っている")
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// テストのバイナリは -version に対応していないので失敗する（ffmpeg ではないものの代わり）
	for _, tool := range []string{FFMPEG, VIPS} {
		if err := verifyTool(t.Context(), tool, self); err == nil {
			t.Errorf("%s でないものを %s だと言っている", tool, tool)
		}
	}
	for name := range packageOfTool {
		if _, ok := toolVersionChecks[name]; !ok {
			t.Errorf("%s が動くかを確かめる方法が無い（入れるたびに失敗する）", name)
		}
	}
}

// PATH に本物があれば、バージョンの出し方が思っているとおりかを確かめる（vips は ffmpeg と引数も出力の形も違う）。
func TestVerifyToolAcceptsRealTools(t *testing.T) {
	for name := range toolVersionChecks {
		t.Run(name, func(t *testing.T) {
			path, ok := findInPath(name)
			if !ok {
				t.Skip("この環境に無いのでスキップする")
			}
			if err := verifyTool(t.Context(), name, path); err != nil {
				t.Error(err)
			}
		})
	}
}
