package reps

// 互換動画の「変換不要」のマーク（noCompatMarkerSuffix）の回帰テスト。
//
// 「原本のまま配信してよい」の判定はプロセス内のメモリにしか残っていなかったので、
// 毎回新しいプロセスで走る generate_video_cache は、実行のたびに再生できる動画すべてへ
// ffprobe を起動し直していた。ディスクにマークを残して、次のプロセスでは probe しない（ADR-0227）。
//
// ffprobe は probeVideoStreamsForCompat を差し替えて数える。本物の ffmpeg / ffprobe は使わない。

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/mt3hr/gkill/src/server/gkill/external_tools"
)

// playableProbeResultForTest は videoNeedsCompat が「変換不要」と答える .mp4 の probe 結果。
var playableProbeResultForTest = ffprobeResult{Streams: []ffprobeStream{
	{CodecType: "video", CodecName: "h264", Profile: "High", PixFmt: "yuv420p"},
	{CodecType: "audio", CodecName: "aac"},
}}

// useFakeVideoProbeForTest は ffprobe を「変換不要」と答えるモックへ差し替え、呼ばれた回数を返す。
// ffmpeg / ffprobe があることにし、プロセス内の判定（noCompatVideos）も空から始める。
func useFakeVideoProbeForTest(t *testing.T) *atomic.Int64 {
	t.Helper()
	calls := &atomic.Int64{}

	origProbe := probeVideoStreamsForCompat
	probeVideoStreamsForCompat = func(ctx context.Context, srcPath string) (ffprobeResult, error) {
		calls.Add(1)
		return playableProbeResultForTest, nil
	}
	withExternalTool(t, external_tools.Tool{Name: external_tools.FFMPEG, Path: "gkill-test-nonexistent-ffmpeg", ID: "fake ffmpeg"})
	withExternalTool(t, external_tools.Tool{Name: external_tools.FFPROBE, Path: "gkill-test-nonexistent-ffprobe", ID: "fake ffprobe"})
	forgetNoCompatVideosForTest()
	t.Cleanup(func() {
		probeVideoStreamsForCompat = origProbe
		forgetNoCompatVideosForTest()
	})
	return calls
}

// forgetNoCompatVideosForTest はプロセス内の判定を捨てる。別のプロセスで走ったのと同じ状態にする。
func forgetNoCompatVideosForTest() {
	noCompatVideosMu.Lock()
	defer noCompatVideosMu.Unlock()
	noCompatVideos = map[string]struct{}{}
}

func writeTestVideo(t *testing.T, filePath string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(filePath), os.ModePerm); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.WriteFile(filePath, make([]byte, size), os.ModePerm); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
}

func noCompatMarkerPathForTest(t *testing.T, repo *idfKyouRepositorySQLite3Impl, contentDir string, rel string) string {
	t.Helper()
	st, err := os.Stat(filepath.Join(contentDir, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("Stat %s failed: %v", rel, err)
	}
	videoCacheDir := derivedCacheDirForUser("video_cache", thumbBatchTestUserID, contentDir)
	return filepath.Join(videoCacheDir, repo.videoGenerator.CompatCacheName(rel, st.Size())+noCompatMarkerSuffix)
}

// 1回目の一括生成でマークができ、別のプロセス（メモリの判定が空）の2回目では probe しないこと。
func TestGenerateVideoCacheSkipsProbeWhenNoCompatMarkerExists(t *testing.T) {
	repo, contentDir, _ := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	calls := useFakeVideoProbeForTest(t)

	writeTestVideo(t, filepath.Join(contentDir, "movie.mp4"), 100)
	if err := repo.IDF(ctx); err != nil {
		t.Fatalf("IDF failed: %v", err)
	}

	if err := repo.GenerateVideoCache(ctx); err != nil {
		t.Fatalf("GenerateVideoCache failed: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("1回目の probe の回数: got %d, want 1", got)
	}
	markerPath := noCompatMarkerPathForTest(t, repo, contentDir, "movie.mp4")
	if !fileExists(markerPath) {
		t.Fatalf("変換不要のマークができていない: %s", markerPath)
	}
	if fileExists(markerPath[:len(markerPath)-len(noCompatMarkerSuffix)]) {
		t.Error("変換不要の動画に互換キャッシュが作られている")
	}

	forgetNoCompatVideosForTest()
	if err := repo.GenerateVideoCache(ctx); err != nil {
		t.Fatalf("GenerateVideoCache failed: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Errorf("マークがあるのに2回目でも probe している: got %d回, want 1回", got)
	}
}

// 一括生成を通らない経路（画面からの配信・1件の生成）でも、ディスクのマークを見て probe しないこと。
func TestEnsureServePathReadsNoCompatMarkerFromDisk(t *testing.T) {
	repo, contentDir, _ := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	calls := useFakeVideoProbeForTest(t)

	videoPath := filepath.Join(contentDir, "movie.mp4")
	writeTestVideo(t, videoPath, 100)
	markerPath := noCompatMarkerPathForTest(t, repo, contentDir, "movie.mp4")
	if err := os.MkdirAll(filepath.Dir(markerPath), os.ModePerm); err != nil {
		t.Fatalf("MkdirAll failed: %v", err)
	}
	if err := os.WriteFile(markerPath, nil, os.ModePerm); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}

	st, err := os.Stat(videoPath)
	if err != nil {
		t.Fatalf("Stat failed: %v", err)
	}
	if err := repo.videoGenerator.GenerateVideoCacheFor(ctx, "movie.mp4", st); err != nil {
		t.Fatalf("GenerateVideoCacheFor failed: %v", err)
	}
	if got := calls.Load(); got != 0 {
		t.Errorf("ディスクにマークがあるのに probe している: got %d回", got)
	}
}

// マークの名前にはファイルサイズが入るので、差し替わった原本はもう一度判定されること。
// 古い判定を新しい中身に使い回すと、再生できない動画を原本のまま配信しうる。
func TestNoCompatMarkerDoesNotCoverReplacedFile(t *testing.T) {
	repo, contentDir, _ := newIDFRepForThumbBatchTest(t)
	ctx := context.Background()
	calls := useFakeVideoProbeForTest(t)

	videoPath := filepath.Join(contentDir, "movie.mp4")
	writeTestVideo(t, videoPath, 100)
	if err := repo.IDF(ctx); err != nil {
		t.Fatalf("IDF failed: %v", err)
	}
	if err := repo.GenerateVideoCache(ctx); err != nil {
		t.Fatalf("GenerateVideoCache failed: %v", err)
	}

	writeTestVideo(t, videoPath, 200)
	forgetNoCompatVideosForTest()
	if err := repo.GenerateVideoCache(ctx); err != nil {
		t.Fatalf("GenerateVideoCache failed: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Errorf("差し替わった原本を判定し直していない: probe %d回, want 2回", got)
	}
}

// noCompatJudgmentTablesFingerprint は判定の4つの表のハッシュ値。
// 表を変えたらこのテストが失敗する。そのときは noCompatMarkerSuffix の世代（-gN）を上げてから、
// ここへ新しいハッシュ値を書く。上げずに書くと、古い判定で書いたマークが新しい判定をせずに通ってしまう。
const noCompatJudgmentTablesFingerprint = "d5ebe4481bea2c92ab4edd8031900069410a197a8c10ce0ac16f63a57825b2b6"

func TestNoCompatJudgmentTablesFingerprint(t *testing.T) {
	tables := struct {
		VideoCodecs  map[string][]string
		AudioCodecs  map[string][]string
		PixFmts      []string
		H264Profiles []string
	}{
		VideoCodecs:  browserPlayableVideoCodecs,
		AudioCodecs:  browserPlayableAudioCodecs,
		PixFmts:      browserPlayablePixFmts,
		H264Profiles: browserPlayableH264Profiles,
	}
	b, err := json.Marshal(tables)
	if err != nil {
		t.Fatalf("json.Marshal failed: %v", err)
	}
	sum := sha256.Sum256(b)
	got := hex.EncodeToString(sum[:])
	if got != noCompatJudgmentTablesFingerprint {
		t.Errorf("互換判定の表が変わった（ハッシュ値 %s）。noCompatMarkerSuffix（いま %q）の世代を上げてから、"+
			"noCompatJudgmentTablesFingerprint をこの値に書き換えること（ADR-0227）", got, noCompatMarkerSuffix)
	}
}
