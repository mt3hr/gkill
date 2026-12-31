package reps

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
)

// まとめて取ったコマは、1コマずつ取ったコマと同じ。動画の終わりより後の時刻が混ざっていても、残りのコマは取れる。
func TestWriteVideoFramesJPEG(t *testing.T) {
	requireFFMPEG(t)
	src := filepath.Join(t.TempDir(), "video.mp4")
	if !makeVideoForTest(t, src, "-f", "lavfi", "-i", "testsrc=duration=4:size=320x240:rate=10", "-map", "1:v") {
		t.Skip("この ffmpeg では作れない形式")
	}
	for name, seconds := range map[string][]float64{
		"全部取れる":    {0.5, 1.5, 2.5, 3.5},
		"1つだけ取れない": {0.5, 60, 2.5},
		"1コマだけ":    {1.5},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			dsts := []string{}
			for i := range seconds {
				dsts = append(dsts, filepath.Join(dir, fmt.Sprintf("%d.jpg", i)))
			}
			for i, err := range WriteVideoFramesJPEG(t.Context(), src, dsts, seconds, 100) {
				single := filepath.Join(t.TempDir(), "single.jpg")
				singleErr := WriteVideoFrameJPEG(t.Context(), src, single, seconds[i], 100)
				if (err == nil) != (singleErr == nil) || (seconds[i] > 4) != (err != nil) {
					t.Errorf("%g 秒: まとめて %v、1コマずつ %v", seconds[i], err, singleErr)
				}
				if err != nil {
					continue
				}
				together, err := os.ReadFile(dsts[i])
				if err != nil {
					t.Fatal(err)
				}
				if want, err := os.ReadFile(single); err != nil || !bytes.Equal(together, want) {
					t.Errorf("%g 秒: 1コマずつ取ったものと違う: %v", seconds[i], err)
				}
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				t.Fatal(err)
			}
			for _, entry := range entries {
				if filepath.Ext(entry.Name()) != ".jpg" {
					t.Errorf("途中のファイルが残っている: %s", entry.Name())
				}
			}
		})
	}
}

// 縮小の指定は /files/ と同じ範囲だけを受け付ける。
func TestParseThumbRequest(t *testing.T) {
	for query, want := range map[string]bool{
		"thumb=1024x1024": true, "thumb=64x32&thumb_mode=fit&is_video=true": true, "thumb=64x32&thumb_mode=crop": true,
		"": false, "thumb=": false, "thumb=0x10": false, "thumb=1025x10": false, "thumb=10": false, "thumb=64x32&thumb_mode=stretch": false, "is_video=true": false,
	} {
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		if _, ok := ParseThumbRequest(values); ok != want {
			t.Errorf("%q: %t, want %t", query, ok, want)
		}
	}
}

// 外部ツールが1つも無くても写真は縮小でき、向きも直る。ツールが要るもの（動く WebP・動画）は、ツールが無いことが分かるエラーになる。
func TestThumbRequestWithoutExternalTools(t *testing.T) {
	withoutExternalTools(t, external_tools.VIPS, external_tools.FFMPEG, external_tools.FFPROBE)
	dir := t.TempDir()
	write := func(query string, src string) (string, error) {
		t.Helper()
		values, err := url.ParseQuery(query)
		if err != nil {
			t.Fatal(err)
		}
		request, ok := ParseThumbRequest(values)
		if !ok {
			t.Fatalf("%q を読めない", query)
		}
		dst := filepath.Join(t.TempDir(), "thumb.jpg")
		return dst, request.WriteJPEG(t.Context(), src, dst)
	}

	// 名前に拡張子が無くても、中身で読む
	photo := filepath.Join(dir, "photo")
	for orient, redSide := range orientationExpectation {
		writeTestJPEGWithOrientation(t, photo, orient)
		dst, err := write("thumb=40x40", photo)
		if err != nil {
			t.Fatalf("orient=%d: %v", orient, err)
		}
		assertThumbOrientation(t, decodeThumbForTest(t, dst), 40, 40, redSide)
	}

	// VP8X の「動く」フラグだけを立てた、コマの無い WebP
	animated := filepath.Join(dir, "animated")
	content := "RIFF\x24\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00\x02\x00\x00\x00\x07\x00\x00\x07\x00\x00ANIM\x06\x00\x00\x00\x00\x00\x00\x00\x00\x00"
	if err := os.WriteFile(animated, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, query := range map[string]string{"動く WebP": "thumb=40x40", "動画": "thumb=40x40&is_video=true"} {
		dst, err := write(query, animated)
		if !errors.Is(err, errFFToolsNotAvailable) || !IsMediaToolMissing(err) {
			t.Errorf("%s: err = %v, want ツールが無い", name, err)
		}
		if fileExists(dst) {
			t.Errorf("%s: 失敗したのにファイルが残っている", name)
		}
	}
}
