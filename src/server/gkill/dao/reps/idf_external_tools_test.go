package reps

// 外部ツール（ffmpeg / ffprobe / vips）の有無と入れ替わりに対する、サムネイルと互換動画の振る舞いのテスト。
//
// ここが正しく動かなくなっても、その場ではエラーにならない。「後から入れたのにサムネイルが出ない」
// 「一度も作れない動画を毎回やり直す」のどちらかとしてだけ現れる。

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
)

// withExternalTool は、テストの間だけ、その名前のツールとして tool が見つかるようにする。
func withExternalTool(t *testing.T, tool external_tools.Tool) {
	t.Helper()
	original := lookupExternalTool
	lookupExternalTool = func(name string) (external_tools.Tool, bool) {
		if name == tool.Name {
			return tool, true
		}
		return original(name)
	}
	t.Cleanup(func() { lookupExternalTool = original })
}

// withoutExternalTools は、テストの間だけ、その名前のツールが無いことにする。
func withoutExternalTools(t *testing.T, names ...string) {
	t.Helper()
	original := lookupExternalTool
	lookupExternalTool = func(name string) (external_tools.Tool, bool) {
		for _, missing := range names {
			if name == missing {
				return external_tools.Tool{}, false
			}
		}
		return original(name)
	}
	t.Cleanup(func() { lookupExternalTool = original })
}

// installedFFMPEGForTest は、本物の ffmpeg を「installedAt に install_tools で入れたもの」として見せる。
func installedFFMPEGForTest(t *testing.T, installedAt time.Time) {
	t.Helper()
	ffmpeg, ok := lookupFFMPEG()
	if !ok {
		t.Skip("ffmpeg が無い環境なのでスキップする")
	}
	ffmpeg.InstalledAt = installedAt
	withExternalTool(t, ffmpeg)
}

func writeMarkerForTest(t *testing.T, markerPath string, modTime time.Time) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(markerPath), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(markerPath, []byte("old failure"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(markerPath, modTime, modTime); err != nil {
		t.Fatal(err)
	}
}

// ffmpeg が無い間に一覧を開いても、ffmpeg なら読める画像（BMP など）に失敗のマークを残さず、
// 後から ffmpeg が使えるようになればサムネイルが作られること。
//
// マークを残していたときは、ffmpeg を入れた後もその画像だけサムネイルが作られなかった。
func TestImageThumbIsCreatedAfterFFmpegBecomesAvailable(t *testing.T) {
	requireFFMPEG(t)
	repo, contentDir, thumbCacheDir := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	writeTestBMP(t, filepath.Join(contentDir, "picture.bmp"))
	if err := repo.IDF(ctx); err != nil {
		t.Fatalf("IDF failed: %v", err)
	}
	thumbPath := filepath.Join(thumbCacheDir, thumbCacheNameForTest(t, repo, contentDir, "picture.bmp"))

	available := lookupExternalTool
	withoutExternalTools(t, external_tools.FFMPEG, external_tools.FFPROBE, external_tools.VIPS)

	// 画面から開いたとき（原本をそのまま返す）と、一括生成
	server, ok := repo.thumbGenerator.(http.Handler)
	if !ok {
		t.Fatalf("%T は http.Handler でない", repo.thumbGenerator)
	}
	recorder := httptest.NewRecorder()
	server.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/picture.bmp?thumb=400x400", nil))
	if recorder.Code != http.StatusOK {
		t.Errorf("ffmpeg が無いとき、原本を返していない: %d", recorder.Code)
	}
	if err := repo.GenerateThumbCache(ctx); err != nil {
		t.Fatalf("GenerateThumbCache failed: %v", err)
	}
	if fileExists(thumbPath + thumbFailedMarkerSuffix) {
		t.Error("ffmpeg が無いだけで失敗のマークが残っている")
	}
	if fileExists(thumbPath) {
		t.Fatal("ffmpeg が無いのにサムネイルができている（このテストは何も確かめていない）")
	}

	lookupExternalTool = available
	if err := repo.GenerateThumbCache(ctx); err != nil {
		t.Fatalf("GenerateThumbCache failed: %v", err)
	}
	if !fileExists(thumbPath) {
		t.Error("ffmpeg が使えるようになっても、サムネイルが作られない")
	}
}

// install_tools で入れる前に付いた失敗のマークは無効になり、入れた後に付いたマークは有効なこと。
func TestThumbFailedMarkerOlderThanInstallationIsRetriedOnce(t *testing.T) {
	requireFFMPEG(t)
	withoutExternalTools(t, external_tools.VIPS)
	installedAt := time.Now().Add(-time.Hour)
	repo, contentDir, thumbCacheDir := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	writeTestBMP(t, filepath.Join(contentDir, "old.bmp"))
	writeTestBMP(t, filepath.Join(contentDir, "new_one.bmp"))
	if err := os.WriteFile(filepath.Join(contentDir, "broken.bmp"), []byte("not an image"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := repo.IDF(ctx); err != nil {
		t.Fatalf("IDF failed: %v", err)
	}
	pathOf := func(rel string) string {
		return filepath.Join(thumbCacheDir, thumbCacheNameForTest(t, repo, contentDir, rel))
	}
	writeMarkerForTest(t, pathOf("old.bmp")+thumbFailedMarkerSuffix, installedAt.Add(-time.Hour))
	writeMarkerForTest(t, pathOf("broken.bmp")+thumbFailedMarkerSuffix, installedAt.Add(-time.Hour))
	writeMarkerForTest(t, pathOf("new_one.bmp")+thumbFailedMarkerSuffix, installedAt.Add(time.Minute))

	// 手動で PATH に置いた ffmpeg（入れた日時が分からない）では、マークはこれまでどおり全部有効
	if err := repo.GenerateThumbCache(ctx); err != nil {
		t.Fatalf("GenerateThumbCache failed: %v", err)
	}
	if fileExists(pathOf("old.bmp")) {
		t.Error("入れた日時が分からないのに、マークを無視している")
	}

	installedFFMPEGForTest(t, installedAt)
	if err := repo.GenerateThumbCache(ctx); err != nil {
		t.Fatalf("GenerateThumbCache failed: %v", err)
	}
	if !fileExists(pathOf("old.bmp")) {
		t.Error("入れる前に付いたマークのせいで、サムネイルが作られないまま")
	}
	if fileExists(pathOf("old.bmp") + thumbFailedMarkerSuffix) {
		t.Error("作れたのに古いマークが残っている")
	}
	if fileExists(pathOf("new_one.bmp")) {
		t.Error("今の ffmpeg で失敗したマークまで無視している")
	}
	marker, err := os.Stat(pathOf("broken.bmp") + thumbFailedMarkerSuffix)
	if err != nil || marker.ModTime().Before(installedAt) {
		t.Errorf("やり直しても作れなかったのに、マークが付け直されていない（毎回やり直すことになる）: %v", err)
	}
}

// 互換動画の失敗のマークも同じ。一括生成が対象を外すための一覧（CachedCompatNames）と、配信のときの両方で見る。
func TestCompatFailedMarkerOlderThanInstallationIsIgnored(t *testing.T) {
	installedAt := time.Now().Add(-time.Hour)
	repo, _, _ := newIDFRepForThumbBatchTest(t)
	video := repo.videoGenerator.(*IDFVideoFileServer)
	oldMarker := filepath.Join(video.cacheDir, "old.mp4"+compatFailedMarkerSuffix)
	newMarker := filepath.Join(video.cacheDir, "new.mp4"+compatFailedMarkerSuffix)
	writeMarkerForTest(t, oldMarker, installedAt.Add(-time.Hour))
	writeMarkerForTest(t, newMarker, installedAt.Add(time.Minute))
	writeMarkerForTest(t, filepath.Join(video.cacheDir, "old.mp4"+noCompatMarkerSuffix), installedAt.Add(-time.Hour))

	listed := func() (oldListed bool, newListed bool, noCompatListed bool) {
		t.Helper()
		names, err := video.CachedCompatNames()
		if err != nil {
			t.Fatal(err)
		}
		_, oldListed = names["old.mp4"+compatFailedMarkerSuffix]
		_, newListed = names["new.mp4"+compatFailedMarkerSuffix]
		_, noCompatListed = names["old.mp4"+noCompatMarkerSuffix]
		return oldListed, newListed, noCompatListed
	}

	tool := external_tools.Tool{Name: external_tools.FFMPEG, Path: "gkill-test-nonexistent-ffmpeg", ID: "fake"}
	withExternalTool(t, tool)
	if oldListed, newListed, noCompatListed := listed(); !oldListed || !newListed || !noCompatListed {
		t.Errorf("入れた日時が分からないのにマークを外している: %v %v %v", oldListed, newListed, noCompatListed)
	}
	if !hasFailedMarker(oldMarker, compatFailedMarkerValidSince()) {
		t.Error("入れた日時が分からないのにマークを無視している")
	}

	tool.InstalledAt = installedAt
	withExternalTool(t, tool)
	if oldListed, newListed, noCompatListed := listed(); oldListed || !newListed || !noCompatListed {
		t.Errorf("外れるのは入れる前に付いた失敗のマークだけのはず: old=%v new=%v noCompat=%v", oldListed, newListed, noCompatListed)
	}
	if hasFailedMarker(oldMarker, compatFailedMarkerValidSince()) || !hasFailedMarker(newMarker, compatFailedMarkerValidSince()) {
		t.Error("配信のときの見方が、一覧と食い違っている")
	}

	// 時計が狂ったまま入れて、入れた日時が未来になっているときは、マークを無視しない（毎回やり直してしまう）
	tool.InstalledAt = time.Now().Add(24 * time.Hour)
	withExternalTool(t, tool)
	if !hasFailedMarker(oldMarker, compatFailedMarkerValidSince()) || !hasFailedMarker(newMarker, compatFailedMarkerValidSince()) {
		t.Error("入れた日時が未来なのに、マークを無視している")
	}
}

// vips を入れた日時は、サムネイルの失敗のマークだけを無効にする（動画の変換には使わないので、重い変換はやり直さない）。
func TestInstallingVIPSRetriesThumbnailsButNotVideos(t *testing.T) {
	ffmpegInstalledAt := time.Now().Add(-2 * time.Hour)
	vipsInstalledAt := time.Now().Add(-time.Hour)
	withExternalTool(t, external_tools.Tool{Name: external_tools.FFMPEG, Path: "fake-ffmpeg", ID: "fake", InstalledAt: ffmpegInstalledAt})
	withExternalTool(t, external_tools.Tool{Name: external_tools.VIPS, Path: "fake-vips", ID: "fake", InstalledAt: vipsInstalledAt})
	if got := thumbFailedMarkerValidSince(); !got.Equal(vipsInstalledAt) {
		t.Errorf("サムネイル = %v, want 新しい方（vips）の %v", got, vipsInstalledAt)
	}
	if got := compatFailedMarkerValidSince(); !got.Equal(ffmpegInstalledAt) {
		t.Errorf("動画の変換 = %v, want ffmpeg の %v", got, ffmpegInstalledAt)
	}

	// PATH の vips（入れた日時が分からない）は、ffmpeg の日時を消さない
	withExternalTool(t, external_tools.Tool{Name: external_tools.VIPS, Path: "fake-vips", ID: "fake"})
	if got := thumbFailedMarkerValidSince(); !got.Equal(ffmpegInstalledAt) {
		t.Errorf("サムネイル = %v, want ffmpeg の %v", got, ffmpegInstalledAt)
	}
}

// 探した直後に実行ファイルが消えたときは、環境の欠落として扱い、動画にも画像にも失敗のマークを残さないこと。
func TestVanishedFFmpegDoesNotLeaveFailedMarkers(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "gkill-test-nonexistent-ffmpeg")
	withoutExternalTools(t, external_tools.VIPS)
	withExternalTool(t, external_tools.Tool{Name: external_tools.FFMPEG, Path: missing, ID: t.Name()})
	withExternalTool(t, external_tools.Tool{Name: external_tools.FFPROBE, Path: missing, ID: t.Name()})
	forgetNoCompatVideosForTest()
	t.Cleanup(forgetNoCompatVideosForTest)

	repo, contentDir, thumbCacheDir := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	writeTestBMP(t, filepath.Join(contentDir, "picture.bmp"))
	writeTestVideo(t, filepath.Join(contentDir, "movie.avi"), 100)
	if err := repo.IDF(ctx); err != nil {
		t.Fatalf("IDF failed: %v", err)
	}
	if err := repo.GenerateThumbCache(ctx); err != nil {
		t.Fatalf("GenerateThumbCache failed: %v", err)
	}
	if err := repo.GenerateVideoCache(ctx); err != nil {
		t.Fatalf("GenerateVideoCache failed: %v", err)
	}
	videoCacheDir := repo.videoGenerator.(*IDFVideoFileServer).cacheDir
	for _, dir := range []string{thumbCacheDir, videoCacheDir} {
		markers, err := filepath.Glob(filepath.Join(dir, "*.failed"))
		if err != nil {
			t.Fatal(err)
		}
		if len(markers) != 0 {
			t.Errorf("実行ファイルが消えていただけで失敗のマークが残っている: %v", markers)
		}
	}
	// 「この ffmpeg では使えない」とも覚えない（戻ってきたときに使われなくなる）
	if _, err := encoderWorks(ctx, external_tools.Tool{Name: external_tools.FFMPEG, Path: missing, ID: t.Name()}, "libx264"); !errors.Is(err, errFFToolsNotAvailable) {
		t.Errorf("err = %v, want errFFToolsNotAvailable", err)
	}
	encHealthMu.RLock()
	defer encHealthMu.RUnlock()
	if _, remembered := encHealth[t.Name()+"|libx264"]; remembered {
		t.Error("実行ファイルが無いことを、エンコーダが使えないと覚えている")
	}
}

// ffmpeg が入れ替わったら、調べてある能力を取り直すこと。
// 取り直さないと、前の ffmpeg に無かったエンコーダが、再起動するまで使われない。
func TestFFmpegCapsAreDetectedAgainForAnotherFFmpeg(t *testing.T) {
	requireFFMPEG(t)
	ffmpeg, _ := lookupFFMPEG()
	ctx := context.Background()

	first := ffmpeg
	first.ID = t.Name() + " first"
	first.Path = filepath.Join(t.TempDir(), "gkill-test-nonexistent-ffmpeg")
	if _, err := getFFMPEGCaps(ctx, first); err == nil {
		t.Fatal("無い ffmpeg の能力が取れている")
	}
	second := ffmpeg
	second.ID = t.Name() + " second"
	if _, err := getFFMPEGCaps(ctx, second); err != nil {
		t.Errorf("入れ替わった後も、前の結果を使っている: %v", err)
	}
}

// install_tools が入れるのは ffmpeg 9 系。そこで無くなったオプションを書くと、サムネイルは出るのに変換だけが全部失敗する。
// 手元の ffmpeg が古いと実物を動かすテストでは気付けないので、引数そのものを見る。
func TestCompatVideoArgsAvoidOptionsRemovedInFFmpeg9(t *testing.T) {
	missing := external_tools.Tool{Name: external_tools.FFMPEG, ID: t.Name(), Path: filepath.Join(t.TempDir(), "gkill-test-nonexistent-ffmpeg")}
	caps := ffmpegCaps{HasLibx264: true, HasScale: true, HasHWAccelAuto: true}
	variants := buildFFMPEGArgsPreferredVariants(context.Background(), missing, "in.avi", "out.mp4", 720, 23, "veryfast", caps, "mpeg4")
	if len(variants) == 0 {
		t.Fatal("変換の引数が1つも作られない")
	}
	variants = append(variants, buildFFMPEGArgsFallback("in.avi", "out.mp4", 720, 23, "veryfast"))
	for i, args := range variants {
		if slices.Contains(args, "-vsync") {
			t.Errorf("%d 番目の引数に、ffmpeg 9 で無くなった -vsync がある: %v", i, args)
		}
	}
}

func TestIsToolMissingError(t *testing.T) {
	missing := exec.Command(filepath.Join(t.TempDir(), "gkill-test-nonexistent")).Run()
	if !isToolMissingError(missing) {
		t.Errorf("実行ファイルが無いのを見分けられない: %v", missing)
	}
	if self, err := os.Executable(); err != nil {
		t.Fatal(err)
	} else if err := exec.Command(self, "-gkill-test-unknown-flag").Run(); err == nil || isToolMissingError(err) {
		t.Errorf("起動して失敗したものを、実行ファイルが無いと言っている: %v", err)
	}
}
