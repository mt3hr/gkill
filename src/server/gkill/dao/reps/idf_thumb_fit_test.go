package reps

// 「収める」サムネイル（?thumb=WxH&thumb_mode=fit）の回帰テスト。ADR-0226。
//
// 確かめたいのは次の4つ。どれも守られなくても、その場ではエラーにならない。
//   - デフォルト（thumb_mode 無し）は今までどおり切り抜きで、キャッシュ名も変わらない。
//     変わると Web の一覧・一括生成・HTML 出力のキーが全部ずれ、利用者ごとに数十万件を作り直す。
//   - 収めるときは縦横比を保ち、拡大しない。
//   - 切り抜きと収めるのキャッシュ名（= ETag）は別。同じだと先に作られた形が両方の要求に返り続ける。
//   - 未対応の thumb_mode は原本を返す（サイズの指定が不正なときと同じ）。

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
)

func TestParseThumbMode(t *testing.T) {
	for _, c := range []struct {
		in   string
		want thumbMode
		ok   bool
	}{
		{"", thumbModeCrop, true},
		{"crop", thumbModeCrop, true},
		{"fit", thumbModeFit, true},
		{"FIT", thumbModeCrop, false},
		{"contain", thumbModeCrop, false},
	} {
		got, ok := parseThumbMode(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("parseThumbMode(%q) = (%v, %v), want (%v, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestThumbCacheNameKeepsCropNameAndSeparatesFit(t *testing.T) {
	srv := &thumbFileServer{}
	crop := srv.ThumbCacheName("a/b.jpg", 123, 400, 400)
	if !strings.HasSuffix(crop, "_123_400x400.jpg") {
		t.Errorf("切り抜きのキャッシュ名が変わっている（既存のキャッシュが全部作り直しになる）: %s", crop)
	}
	if got := thumbCacheNameFor("a/b.jpg", 123, 400, 400, thumbModeCrop); got != crop {
		t.Errorf("thumbCacheNameFor(crop) が ThumbCacheName と違う: %s != %s", got, crop)
	}
	fit := thumbCacheNameFor("a/b.jpg", 123, 400, 400, thumbModeFit)
	if fit == crop || !strings.HasSuffix(fit, "_123_400x400_fit.jpg") {
		t.Errorf("収めるキャッシュ名が切り抜きと分かれていない: %s", fit)
	}
}

func TestFitThumbSize(t *testing.T) {
	for _, c := range []struct {
		srcW, srcH, boxW, boxH int
		wantW, wantH           int
	}{
		{2000, 500, 400, 400, 400, 100}, // 横長は幅で頭打ち
		{300, 1000, 400, 400, 120, 400}, // 縦長は高さで頭打ち
		{300, 100, 400, 400, 300, 100},  // 箱より小さければ拡大しない
		{400, 400, 400, 400, 400, 400},  // ちょうど
		{1, 10000, 400, 400, 1, 400},    // 細すぎても 1 を下回らない
		{1200, 900, 768, 768, 768, 576}, // 4:3 の写真
	} {
		w, h := fitThumbSize(c.srcW, c.srcH, c.boxW, c.boxH)
		if w != c.wantW || h != c.wantH {
			t.Errorf("fitThumbSize(%d,%d,%d,%d) = %dx%d, want %dx%d", c.srcW, c.srcH, c.boxW, c.boxH, w, h, c.wantW, c.wantH)
		}
	}
}

func TestFFmpegThumbArgsFitDoesNotCropOrUpscale(t *testing.T) {
	args := ffmpegThumbArgs("in.heic", "out.tmp", 400, 300, 0, true, thumbModeFit)
	want := "scale=w='min(400,iw)':h='min(300,ih)':force_original_aspect_ratio=decrease"
	if indexOfArgPair(args, "-vf", want) < 0 {
		t.Errorf("収めるフィルタになっていない: %v", args)
	}
	for _, a := range args {
		if strings.Contains(a, "crop") {
			t.Errorf("収めるのに切り抜いている: %v", args)
		}
	}
}

func TestVipsThumbArgsFitDoesNotCropOrUpscale(t *testing.T) {
	tmp := thumbTmpPathExt(filepath.Join(t.TempDir(), "x_1_400x300_fit.jpg"), ".jpg")
	args := vipsThumbArgs("in.heic", tmp, 400, 300, 85, thumbModeFit)
	if slices.Contains(args, "--crop") {
		t.Errorf("収めるのに --crop が付いている: %v", args)
	}
	if indexOfArgPair(args, "--size", "down") < 0 {
		t.Errorf("--size down が無い（箱より小さい画像が拡大される）: %v", args)
	}
	if args[3] != "400" || indexOfArgPair(args, "--height", "300") < 0 {
		t.Errorf("幅・高さが違う: %v", args)
	}
}

// 回転で軸の入れ替わる向き（5〜8）でも、表示の向きで箱に収まり、縦横比が保たれること。
func TestScaleThumbImageFitKeepsAspect(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 300, 100))
	for orient := 1; orient <= 8; orient++ {
		got := scaleThumbImage(src, 80, 30, orient, thumbModeFit).Bounds()
		wantW, wantH := 80, 27 // 3:1 をそのまま 80 幅へ（高さ 26.7 → 27）
		if 5 <= orient && orient <= 8 {
			wantW, wantH = 10, 30 // 表示は 1:3。高さ 30 で頭打ち
		}
		if got.Dx() != wantW || got.Dy() != wantH {
			t.Errorf("orient=%d: 寸法が %dx%d でない: %dx%d", orient, wantW, wantH, got.Dx(), got.Dy())
		}
	}
}

// 配信経路: デフォルトは切り抜き、fit は縦横比を保つ、2つは別のキャッシュ、未対応の値は原本。
func TestThumbServeHTTPFitMode(t *testing.T) {
	withoutExternalTools(t, external_tools.VIPS) // Go 経路で固定する（vips の有無で寸法の丸めが変わらないように）

	contentDir := t.TempDir()
	img := image.NewRGBA(image.Rect(0, 0, 200, 100))
	for y := range 100 {
		for x := range 200 {
			img.Set(x, y, color.RGBA{R: 200, G: 100, B: 50, A: 255})
		}
	}
	buf := &bytes.Buffer{}
	if err := png.Encode(buf, img); err != nil {
		t.Fatalf("png.Encode failed: %v", err)
	}
	original := buf.Bytes()
	if err := os.WriteFile(filepath.Join(contentDir, "wide.png"), original, 0o644); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	cacheDir := t.TempDir()
	srv := &thumbFileServer{
		rootDir:  contentDir,
		cacheDir: cacheDir,
		base:     http.FileServer(http.Dir(contentDir)),
		maxSize:  1024,
		jpegQ:    85,
	}
	get := func(query string) *httptest.ResponseRecorder {
		t.Helper()
		rec := httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/wide.png?"+query, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d", query, rec.Code)
		}
		return rec
	}
	sizeOf := func(t *testing.T, rec *httptest.ResponseRecorder) (int, int) {
		t.Helper()
		cfg, _, err := image.DecodeConfig(bytes.NewReader(rec.Body.Bytes()))
		if err != nil {
			t.Fatalf("DecodeConfig failed: %v", err)
		}
		return cfg.Width, cfg.Height
	}

	crop := get("thumb=64x64")
	if w, h := sizeOf(t, crop); w != 64 || h != 64 {
		t.Errorf("デフォルト（切り抜き）が 64x64 でない: %dx%d", w, h)
	}
	fit := get("thumb=64x64&thumb_mode=fit")
	if w, h := sizeOf(t, fit); w != 64 || h != 32 {
		t.Errorf("fit が縦横比を保った 64x32 でない: %dx%d", w, h)
	}
	if crop.Header().Get("ETag") == fit.Header().Get("ETag") {
		t.Errorf("切り抜きと fit の ETag が同じ（ブラウザが 304 で別の形を使い続ける）: %s", crop.Header().Get("ETag"))
	}
	// 拡大しない: 箱が原寸より大きければ原寸のまま
	big := get("thumb=1000x1000&thumb_mode=fit")
	if w, h := sizeOf(t, big); w != 200 || h != 100 {
		t.Errorf("fit が拡大している: %dx%d", w, h)
	}

	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		t.Fatalf("ReadDir failed: %v", err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	rel := "wide.png"
	for _, want := range []string{
		thumbCacheNameFor(rel, int64(len(original)), 64, 64, thumbModeCrop),
		thumbCacheNameFor(rel, int64(len(original)), 64, 64, thumbModeFit),
	} {
		if !slices.Contains(names, want) {
			t.Errorf("キャッシュ %s が無い: %v", want, names)
		}
	}

	// 未対応の thumb_mode は原本
	unknown := get("thumb=64x64&thumb_mode=contain")
	if !bytes.Equal(unknown.Body.Bytes(), original) {
		t.Errorf("未対応の thumb_mode で原本が返らない（%d バイト）", unknown.Body.Len())
	}
}
