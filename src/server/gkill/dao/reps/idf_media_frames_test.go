package reps

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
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
