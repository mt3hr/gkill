package reps

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// ffmpeg / ffprobe に渡す入力の制限（プロトコルと形式）を確かめる（ADR-0717）。

// 入力ファイルを読む呼び出しには、プロトコルと形式の制限が必ず対で付く。
// 片方だけだと、外への通信か、記録保管場所の外のファイルの読み出しが残る。
func TestFFmpegInputRestrictionsAreAlwaysPaired(t *testing.T) {
	ffprobeCall := regexp.MustCompile(`CommandContext\(\w+, ffprobe\.Path,`)
	// どこかが名前のまま起動していたり、ほかの書き方で起動していたりすると、下の数え方から漏れる
	anyCall := regexp.MustCompile(`exec\.Command(?:Context)?\([^\n]*`)
	knownCall := regexp.MustCompile(`^exec\.CommandContext\(\w+, (?:ffmpeg|ffprobe|vips)\.Path, ?`)
	// formats は、音声のときだけ ffmpegAudioInputFormats になる変数（ffprobeDurationSeconds）
	formatLimit := regexp.MustCompile(`"-format_whitelist", (?:ffmpegInputFormats|ffmpegAudioInputFormats|formats),`)
	foundProbeCalls := 0
	for _, name := range []string{"idf_thumb_file_server.go", "idf_video_file_server.go", "idf_media_frames.go"} {
		source, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("ReadFile failed: %v", err)
		}
		for _, call := range anyCall.FindAllString(string(source), -1) {
			if !knownCall.MatchString(call) {
				t.Errorf("%s: 探した場所（Tool.Path）以外を起動している: %s", name, call)
			}
		}
		foundProbeCalls += len(ffprobeCall.FindAllString(string(source), -1))
		protocols := strings.Count(string(source), `"-protocol_whitelist", ffmpegInputProtocols,`)
		formats := len(formatLimit.FindAllString(string(source), -1))
		inputs := strings.Count(string(source), `"-i", src`) + len(ffprobeCall.FindAllString(string(source), -1))
		if protocols != inputs || formats != inputs {
			t.Errorf("%s: 入力 %d 箇所に対して、プロトコルの制限 %d・形式の制限 %d", name, inputs, protocols, formats)
		}
	}
	if foundProbeCalls == 0 {
		t.Error("ffprobe の呼び出しが1つも見つからず、何も数えられていない（書き方が変わった）")
	}
	for _, format := range []string{"hls", "dash", "concat", "concatf", "imf", "avisynth", "vapoursynth", "vobsub", "lavfi", "rtsp", "sdp", "dvdvideo", "webm_dash_manifest", "image2pipe"} {
		// 音声の一覧は、ふつうの一覧に足したもの
		if slices.Contains(strings.Split(ffmpegAudioInputFormats, ","), format) {
			t.Errorf("別の場所を指す形式 %s を開くことになっている", format)
		}
	}
}

func ffmpegPathForTest(t *testing.T) string {
	t.Helper()
	ffmpeg, ok := lookupFFMPEG()
	if !ok {
		t.Fatal("ffmpeg が無い（先に requireFFMPEG を呼ぶこと）")
	}
	return ffmpeg.Path
}

// makeVideoForTest は ffmpeg で小さな動画を作る。その ffmpeg で作れない組み合わせなら false。
func makeVideoForTest(t *testing.T, dstPath string, args ...string) bool {
	t.Helper()
	full := append([]string{"-hide_banner", "-loglevel", "error", "-nostdin", "-y",
		"-f", "lavfi", "-i", "testsrc=size=176x144:rate=25:duration=1"}, args...)
	out, err := exec.Command(ffmpegPathForTest(t), append(full, dstPath)...).CombinedOutput()
	if err != nil {
		t.Logf("%s を作れない: %s", filepath.Base(dstPath), strings.TrimSpace(string(out)))
		return false
	}
	return true
}

// 動画として扱う拡張子のどれも、形式の制限を掛けたままサムネイルを作れる。
// 一覧から漏れた形式はエラーが画面に出ず、サムネイルが作れなくなるだけなので、実ファイルで確かめる。
func TestFFmpegInputFormatsCoverVideoExtensions(t *testing.T) {
	requireFFMPEG(t)
	encoderArgs := map[string][]string{
		".mp4": {"-c:v", "mpeg4"}, ".m4v": {"-c:v", "mpeg4", "-f", "mp4"}, ".mov": {"-c:v", "mpeg4"}, ".f4v": {"-c:v", "libx264", "-f", "f4v"},
		".3gp": {"-c:v", "h263"}, ".3g2": {"-c:v", "h263"}, ".3gp2": {"-c:v", "h263", "-f", "3g2"}, ".3gpp": {"-c:v", "h263", "-f", "3gp"},
		".webm": {"-c:v", "libvpx"}, ".mkv": {"-c:v", "mpeg4"}, ".mk3d": {"-c:v", "mpeg4", "-f", "matroska"},
		".avi": {"-c:v", "mpeg4"}, ".mpg": {"-c:v", "mpeg1video"}, ".mpeg": {"-c:v", "mpeg1video"}, ".vob": {"-c:v", "mpeg2video", "-f", "vob"},
		".ts": {"-c:v", "mpeg2video"}, ".flv": {"-c:v", "flv"},
		".asf": {"-c:v", "wmv2"}, ".wmv": {"-c:v", "wmv2"}, ".ogv": {"-c:v", "libtheora"}, ".ogm": {"-c:v", "libtheora", "-f", "ogg"},
		".rm": {"-c:v", "rv10"}, ".rmvb": {"-c:v", "rv10", "-f", "rm"},
	}
	made := 0
	for ext, args := range encoderArgs {
		t.Run(ext, func(t *testing.T) {
			if !isVideo("a" + ext) {
				t.Fatalf("%s は動画として扱われていない", ext)
			}
			dir := t.TempDir()
			src := filepath.Join(dir, "source"+ext)
			if !makeVideoForTest(t, src, args...) {
				t.Skip("この ffmpeg では作れない形式")
			}
			made++
			if err := generateVideoThumbJpeg(context.Background(), src, filepath.Join(dir, "thumb.jpg"), 64, 64, thumbModeCrop); err != nil {
				t.Errorf("サムネイルが作れない: %v", err)
			}
			if _, ok := lookupFFPROBE(); ok {
				if _, err := probeVideoStreams(context.Background(), src); err != nil {
					t.Errorf("ストリームを読めない: %v", err)
				}
			}
		})
	}
	if made == 0 {
		t.Error("1つも動画を作れず、何も確かめられていない")
	}
}

// Go と vips で読めずに ffmpeg へ回る画像も、形式の制限を掛けたまま読める。
func TestFFmpegInputFormatsCoverStillImages(t *testing.T) {
	requireFFMPEG(t)
	made := 0
	for _, ext := range []string{".png", ".jpg", ".bmp", ".gif", ".apng", ".tiff", ".webp", ".avif", ".jp2", ".tga", ".pcx", ".ppm", ".pgm", ".pbm", ".pam", ".pfm", ".xbm"} {
		t.Run(ext, func(t *testing.T) {
			if !isImage("a" + ext) {
				t.Fatalf("%s は画像として扱われていない", ext)
			}
			dir := t.TempDir()
			src := filepath.Join(dir, "source"+ext)
			if !makeVideoForTest(t, src, "-frames:v", "1") {
				t.Skip("この ffmpeg では作れない形式")
			}
			made++
			if err := runFFmpegThumb(context.Background(), src, filepath.Join(dir, "thumb.jpg"), 64, 64, 0, true, thumbModeCrop); err != nil {
				t.Errorf("サムネイルが作れない: %v", err)
			}
		})
	}
	if made == 0 {
		t.Error("1つも画像を作れず、何も確かめられていない")
	}
}

// 動画の名前を付けたプレイリスト（HLS・DASH・concat）を置いても、それが指す別のファイルの絵は取り出せない。
// プロトコルをファイルだけに絞っても、同じ PC の中の別の場所にあるファイルは読めてしまうので、形式で止める。
// 形式の制限を外した ffmpeg がその絵を読めることも見て、制限のおかげで止まっていることを確かめる
// （HLS は、新しい ffmpeg が拡張子だけを見て自分で拒否するので、制限が無くても読めないことがある）。
func TestFFmpegDoesNotFollowPlaylistsToOtherFiles(t *testing.T) {
	requireFFMPEG(t)
	base := t.TempDir()
	outside := filepath.Join(base, "outside")
	rep := filepath.Join(base, "rep")
	for _, dir := range []string{outside, rep} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if !makeVideoForTest(t, filepath.Join(outside, "secret.ts"), "-c:v", "mpeg2video") ||
		!makeVideoForTest(t, filepath.Join(outside, "secret.mp4"), "-c:v", "mpeg4") {
		t.Skip("この ffmpeg では指される側の動画を作れない")
	}
	readableWithoutFormatLimit := 0
	playlists := map[string]string{
		"hls": "#EXTM3U\n#EXT-X-VERSION:3\n#EXT-X-TARGETDURATION:1\n#EXT-X-MEDIA-SEQUENCE:0\n#EXTINF:1.0,\n../outside/secret.ts\n#EXT-X-ENDLIST\n",
		"dash": `<?xml version="1.0"?><MPD xmlns="urn:mpeg:dash:schema:mpd:2011" type="static" mediaPresentationDuration="PT1S" profiles="urn:mpeg:dash:profile:isoff-on-demand:2011">` +
			`<Period duration="PT1S"><AdaptationSet mimeType="video/mp4" contentType="video"><Representation id="0" bandwidth="1000" codecs="mp4v.20.9" width="176" height="144">` +
			`<BaseURL>../outside/secret.mp4</BaseURL></Representation></AdaptationSet></Period></MPD>`,
		"concat": "ffconcat version 1.0\nfile secret.ts\n",
	}
	for name, content := range playlists {
		t.Run(name, func(t *testing.T) {
			dir := rep
			if name == "concat" {
				dir = outside // concat はデフォルトで自分の隣のファイルしか読まない
			}
			src := filepath.Join(dir, name+".mp4")
			if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
			dst := filepath.Join(t.TempDir(), "thumb.jpg")
			if err := exec.Command(ffmpegPathForTest(t), "-hide_banner", "-loglevel", "error", "-nostdin", "-protocol_whitelist", ffmpegInputProtocols,
				"-i", src, "-frames:v", "1", "-f", "null", "-").Run(); err == nil {
				readableWithoutFormatLimit++
			}
			if err := generateVideoThumbJpeg(context.Background(), src, dst, 64, 64, thumbModeCrop); err == nil {
				t.Error("プレイリストの指すファイルからサムネイルが作れた")
			}
			if _, err := os.Stat(dst); err == nil {
				t.Error("サムネイルが残っている")
			}
			if _, ok := lookupFFPROBE(); ok {
				if result, err := probeVideoStreams(context.Background(), src); err == nil && len(result.Streams) != 0 {
					t.Errorf("プレイリストの指すファイルのストリームを読めた: %+v", result)
				}
			}
		})
	}
	if readableWithoutFormatLimit == 0 {
		t.Error("形式の制限を外しても1つも読めず、制限が働いていることを確かめられていない")
	}
}
