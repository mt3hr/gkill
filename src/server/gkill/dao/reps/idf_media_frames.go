package reps

// 意味検索とプラグインの添付のために、画像と動画を「縮めた JPEG」にする入口。
// 復号の手順と、ffmpeg に渡してよい形式の制限は、サムネイルと同じもの（idf_thumb_file_server.go）を使う。

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"strings"
)

const mediaFrameJPEGQuality = 90

// IsImageFileName / IsVideoFileName / IsAudioFileName は、名前から見た種類（記録の is_image などと同じ判定）。
func IsImageFileName(name string) bool { return isImage(name) }

// IsVideoFileName は動画の名前か。
func IsVideoFileName(name string) bool { return isVideo(name) }

// IsAudioFileName は音声の名前か。
func IsAudioFileName(name string) bool { return isAudio(name) }

// IsMediaToolMissing は、ffmpeg などの外部ツールが無いので開けなかったのか（入れれば開けるかもしれない）。
func IsMediaToolMissing(err error) bool { return errors.Is(err, errFFToolsNotAvailable) }

// WriteFittedJPEG は、画像を長辺 side 以下に縮め、JPEG にして dst へ書く（小さい画像は拡大しない）。
func WriteFittedJPEG(ctx context.Context, src string, dst string, side int) error {
	return generateThumbJpeg(ctx, src, dst, side, side, mediaFrameJPEGQuality, thumbModeFit)
}

// ThumbRequest は、URL のクエリで頼まれた縮小（?thumb=WxH&thumb_mode=…&is_video=true）。/files/ と同じ形。
type ThumbRequest struct {
	// IsVideo なら、動画から1コマを取る。
	IsVideo bool

	width, height int
	mode          thumbMode
}

// ParseThumbRequest は、クエリから縮小の指定を読む。指定が無いか正しくなければ ok=false で、呼び出し元は元のまま返す（/files/ と同じ）。
func ParseThumbRequest(query url.Values) (request ThumbRequest, ok bool) {
	width, height, isSize := parseThumb(query.Get("thumb"))
	mode, isMode := parseThumbMode(query.Get(thumbModeQueryKey))
	if !isSize || !isMode || width <= 0 || height <= 0 || width > thumbMaxSize || height > thumbMaxSize {
		return ThumbRequest{}, false
	}
	return ThumbRequest{IsVideo: query.Get("is_video") == "true", width: width, height: height, mode: mode}, true
}

// WriteJPEG は、src を頼まれた大きさに縮め、JPEG にして dst へ書く。/files/ のサムネイルと同じ手順で作り、
// 同時に動かす数の制限も共有する。結果も失敗のマークも保存しない。
func (t ThumbRequest) WriteJPEG(ctx context.Context, src string, dst string) error {
	thumbSem <- struct{}{}
	defer func() { <-thumbSem }()

	logThumbBackends(ctx)
	if !t.IsVideo {
		return generateThumbJpeg(ctx, src, dst, t.width, t.height, thumbJPEGQuality, t.mode)
	}
	if !hasFFTools() {
		return errFFToolsNotAvailable
	}
	return generateVideoThumbJpeg(ctx, src, dst, t.width, t.height, t.mode)
}

// VideoDurationSeconds は動画の長さ。
func VideoDurationSeconds(ctx context.Context, src string) (float64, error) {
	return ffprobeDurationSeconds(ctx, src)
}

// WriteVideoFrameJPEG は、動画の seconds 秒目の1コマを長辺 side 以下の JPEG にして dst へ書く。
func WriteVideoFrameJPEG(ctx context.Context, src string, dst string, seconds float64, side int) error {
	if err := runFFmpegThumb(ctx, src, dst, side, side, seconds, true, thumbModeFit); err != nil {
		return fmt.Errorf("error at write video frame: %w", err)
	}
	return nil
}

// WriteVideoFramesJPEG は、動画の seconds の各時刻のコマを、ffmpeg の1回の起動でまとめて取り、長辺 side 以下の JPEG にして dsts へ書く。
// 1コマずつより速いが、コマの数だけ同時に復号するので、CPU とメモリーを多く使う。書く画像は WriteVideoFrameJPEG と同じ。
// 取れなかったコマは、1コマずつ取り直す。返すのは、それぞれのコマの失敗（取れていれば nil）。
func WriteVideoFramesJPEG(ctx context.Context, src string, dsts []string, seconds []float64, side int) []error {
	errs := make([]error, len(dsts))
	isWritten := make([]bool, len(dsts))
	if len(dsts) > 1 {
		isWritten = runFFmpegFrames(ctx, src, dsts, seconds, side)
	}
	for i, dst := range dsts {
		if !isWritten[i] {
			errs[i] = WriteVideoFrameJPEG(ctx, src, dst, seconds[i], side)
		}
	}
	return errs
}

// runFFmpegFrames は、取れたコマを true にして返す。1つの時刻だけの失敗でも ffmpeg 全体が失敗で終わることがあり、
// そのときは書きかけの画像かもしれないので、全部を取れなかったことにする。
func runFFmpegFrames(ctx context.Context, src string, dsts []string, seconds []float64, side int) []bool {
	isWritten := make([]bool, len(dsts))
	ffmpeg, ok := lookupFFMPEG()
	if !ok {
		return isWritten
	}
	args, outputs, tmps := append([]string{}, ffmpegBaseArgs...), []string{}, []string{}
	for i, dst := range dsts {
		tmp := thumbTmpPath(dst)
		tmps = append(tmps, tmp)
		args = append(args, "-ss", fmt.Sprintf("%.3f", seconds[i]), "-threads", "1",
			"-protocol_whitelist", ffmpegInputProtocols, "-format_whitelist", ffmpegInputFormats, "-i", src)
		outputs = append(outputs, "-map", fmt.Sprintf("%d:v:0", i), "-frames:v", "1", "-filter_threads", "1",
			"-vf", ffmpegThumbFilter(side, side, thumbModeFit), "-threads", "1", "-q:v", "2", "-f", "image2", tmp)
	}
	out := bytes.Buffer{}
	cmd := exec.CommandContext(ctx, ffmpeg.Path, append(args, outputs...)...)
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	for i, tmp := range tmps {
		if err != nil {
			_ = os.Remove(tmp)
			continue
		}
		isWritten[i] = finalizeExternalThumbOutput("ffmpeg", src, tmp, dsts[i], out.String()) == nil
	}
	return isWritten
}

// ffmpegAudioInputFormats は、音声を取り出すときに開いてよい形式。ffmpegInputFormats と同じく、
// 中身が1つのファイルで閉じている形式だけを並べる（ADR-0717）。
const ffmpegAudioInputFormats = ffmpegInputFormats + ",mp3,aac,flac,wav,w64,ape,wv,tta,amr,aiff,caf,au"

// errNoAudio は、音の入っていない動画だったことを表す。
var errNoAudio = errors.New("the file has no audio")

// IsNoAudioError は、WriteAudioClipWAV の失敗が、音の入っていない動画だからか（メモリー不足などの失敗と見分ける）。
func IsNoAudioError(err error) bool { return errors.Is(err, errNoAudio) }

// WriteAudioClipWAV は、録音や動画の start 秒目から seconds 秒間の音を、16kHz・モノラルの WAV にして dst へ書く。
// 音の無い動画では失敗する。
func WriteAudioClipWAV(ctx context.Context, src string, dst string, start float64, seconds float64) error {
	ffmpeg, ok := lookupFFMPEG()
	if !ok {
		return errFFToolsNotAvailable
	}
	args := append([]string{}, ffmpegBaseArgs...)
	args = append(args, "-ss", fmt.Sprintf("%.3f", start), "-threads", "1",
		"-protocol_whitelist", ffmpegInputProtocols, "-format_whitelist", ffmpegAudioInputFormats, "-i", src,
		"-t", fmt.Sprintf("%.3f", seconds), "-vn", "-sn", "-dn", "-ac", "1", "-ar", "16000", "-map_metadata", "-1", "-f", "wav", "-bitexact", dst)
	out := bytes.Buffer{}
	cmd := exec.CommandContext(ctx, ffmpeg.Path, args...)
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		if isToolMissingError(err) {
			return fmt.Errorf("%w: %w", errFFToolsNotAvailable, err)
		}
		if strings.Contains(out.String(), "does not contain any stream") {
			return errNoAudio
		}
		return fmt.Errorf("error at write audio clip: %w: %s", err, out.String())
	}
	if info, err := os.Stat(dst); err != nil || info.Size() == 0 {
		return fmt.Errorf("error at write audio clip: ffmpeg wrote no output: %s", out.String())
	}
	return nil
}
