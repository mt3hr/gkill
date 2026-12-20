package reps

// 意味検索のために、画像と動画を「縮めた JPEG」にする入口。
// 復号の手順と、ffmpeg に渡してよい形式の制限は、サムネイルと同じもの（idf_thumb_file_server.go）を使う。

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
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

// ffmpegAudioInputFormats は、音声を取り出すときに開いてよい形式。ffmpegInputFormats と同じく、
// 中身が1つのファイルで閉じている形式だけを並べる（ADR-0717）。
const ffmpegAudioInputFormats = ffmpegInputFormats + ",mp3,aac,flac,wav,w64,ape,wv,tta,amr,aiff,caf,au"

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
		return fmt.Errorf("error at write audio clip: %w: %s", err, out.String())
	}
	if info, err := os.Stat(dst); err != nil || info.Size() == 0 {
		return fmt.Errorf("error at write audio clip: ffmpeg wrote no output: %s", out.String())
	}
	return nil
}
