package content_extractor

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"image"
	"math"
	"os"

	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

const (
	// imageSide は計算に渡す画像の長辺
	imageSide = semantic_engine.ImageBoxPixels
	// maxPixels を超える画像は開かない（小さなファイルでも、広げると何 GB にもなるものがある）
	maxPixels = 150_000_000
	// secondsPerFrame は動画から1コマを取る間隔の目安
	secondsPerFrame = 30
	minFrames       = 2
	maxFrames       = 12
	// audioClipSeconds は音声の1区切りの長さ。モデルは30秒までを1度に聞く
	audioClipSeconds = 30
	// maxAudioClips と maxVideoAudioClips は、1つの録音・動画から聞く区切りの数。
	// 計算に音声の長さの半分ほどかかるので、長い録音は全部は聞かず、等間隔に選ぶ
	maxAudioClips      = 6
	maxVideoAudioClips = 2
	// silentAmplitude より大きい音が1つも無い区切りは、無音とみなして計算しない（16ビットの最大の約1%）
	silentAmplitude = 330
)

func isImageName(name string) bool { return reps.IsImageFileName(name) }

func isMediaName(name string) bool { return reps.IsVideoFileName(name) || reps.IsAudioFileName(name) }

func (w *walker) addImage(image Image) error {
	if _, exist := w.seenImages[image.Key]; exist {
		return nil
	}
	if len(w.result.Images) >= w.limits.MaxImages {
		return errLimit
	}
	w.seenImages[image.Key] = struct{}{}
	w.result.Images = append(w.result.Images, image)
	return nil
}

// media は画像と動画を調べる。
func (w *walker) media(ctx context.Context, path string, file *os.File) error {
	if reps.IsVideoFileName(path) {
		return w.video(ctx, path)
	}
	if reps.IsAudioFileName(path) {
		duration, err := reps.VideoDurationSeconds(ctx, path)
		if err != nil {
			return err
		}
		return w.audio(ctx, path, duration, maxAudioClips)
	}
	key, err := semantic_search.KeyOfReader(file)
	if err != nil {
		return fmt.Errorf("error at read image: %w", err)
	}
	return w.addImage(Image{Key: key, Load: func(ctx context.Context) ([]byte, error) { return w.fitted(ctx, path) }})
}

// fitted は画像を縮めた JPEG にする。
func (w *walker) fitted(ctx context.Context, path string) ([]byte, error) {
	if err := checkPixels(path); err != nil {
		return nil, err
	}
	out := w.tempPath(".jpg")
	defer func() { _ = os.Remove(out) }()
	ctx, cancel := context.WithTimeout(ctx, w.limits.Timeout)
	defer cancel()
	if err := w.safely(func() error { return reps.WriteFittedJPEG(ctx, path, out, imageSide) }); err != nil {
		return nil, w.asTemporary(err)
	}
	return os.ReadFile(out)
}

func checkPixels(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	// ヘッダを読めない形式（HEIC など）は、vips と ffmpeg に任せる
	if config, _, err := image.DecodeConfig(file); err == nil && int64(config.Width)*int64(config.Height) > maxPixels {
		return errTooLarge
	}
	return nil
}

// lazyJPEG は、ZIP の中の画像を一時ファイルに置き、要るときに縮める。
func (w *walker) lazyJPEG(content []byte) func(ctx context.Context) ([]byte, error) {
	path := w.tempPath(".img")
	writeErr := os.WriteFile(path, content, 0o600)
	return func(ctx context.Context) ([]byte, error) {
		if writeErr != nil {
			return nil, fmt.Errorf("%w: %w", ErrTemporary, writeErr)
		}
		return w.fitted(ctx, path)
	}
}

// video は、動画を等間隔のコマに分ける。長さに関わらず数は maxFrames まで。
//
// 場面の変わり目を探す方法は、動画を全部復号することになり、長い動画で何分もかかるので使わない。
func (w *walker) video(ctx context.Context, path string) error {
	duration, err := reps.VideoDurationSeconds(ctx, path)
	if reps.IsMediaToolMissing(err) {
		return err
	}
	w.result.IsIncomplete = err != nil
	if err != nil || duration <= 0 {
		duration = 0 // 長さが分からない動画は、先頭の1コマだけ
	}
	frames := 1
	if duration >= 2 {
		frames = min(max(int(math.Ceil(duration/secondsPerFrame)), minFrames), maxFrames)
	}
	times, outs := []float64{}, []string{}
	for i := range frames {
		times = append(times, math.Round((float64(i)+0.5)/float64(frames)*duration*10)/10)
		outs = append(outs, w.tempPath(".jpg"))
	}
	var errs []error
	atOnce := max(1, w.limits.VideoFramesAtOnce)
	for first := 0; first < frames; first += atOnce {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		last := min(first+atOnce, frames)
		for i, err := range reps.WriteVideoFramesJPEG(ctx, path, outs[first:last], times[first:last], imageSide) {
			if err != nil {
				errs = append(errs, err)
				w.result.IsIncomplete = true
				continue
			}
			seconds, out := times[first+i], outs[first+i]
			content, err := os.ReadFile(out)
			if err != nil {
				return err
			}
			if err := w.addImage(Image{
				Locator: fmt.Sprintf("time:%g", seconds),
				Key:     semantic_search.KeyOfContent(content),
				Load:    func(context.Context) ([]byte, error) { return os.ReadFile(out) },
			}); err != nil {
				return err
			}
		}
	}
	if err := w.audio(ctx, path, duration, maxVideoAudioClips); errors.Is(err, errLimit) || ctx.Err() != nil {
		return err
	} else if err != nil && !reps.IsNoAudioError(err) {
		w.result.IsIncomplete = true // コマは使えるので、失敗にはしない
	}
	return errors.Join(errs...)
}

// audio は、音声を30秒ずつに区切り、多ければ等間隔に選ぶ。
func (w *walker) audio(ctx context.Context, path string, duration float64, maxClips int) error {
	total := max(int(math.Ceil(duration/audioClipSeconds)), 1)
	if total > maxClips {
		w.skipped = errLimit
	}
	for _, i := range spread(total, maxClips) {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		start := float64(i * audioClipSeconds)
		out := w.tempPath(".wav")
		if err := reps.WriteAudioClipWAV(ctx, path, out, start, audioClipSeconds); err != nil {
			return err
		}
		content, err := os.ReadFile(out)
		if err != nil {
			return err
		}
		if isSilent(content) {
			continue
		}
		if err := w.addImage(Image{
			Locator: fmt.Sprintf("time:%g-%g", start, math.Round(min(start+audioClipSeconds, max(duration, start+1)))),
			Key:     semantic_search.KeyOfContent(content),
			IsAudio: true,
			Load:    func(context.Context) ([]byte, error) { return os.ReadFile(out) },
		}); err != nil {
			return err
		}
	}
	return nil
}

// isSilent は、16ビットの WAV に音が入っていないか。
func isSilent(wav []byte) bool {
	const header = 44
	for i := header; i+1 < len(wav); i += 2 {
		if sample := int(int16(binary.LittleEndian.Uint16(wav[i:]))); sample > silentAmplitude || sample < -silentAmplitude {
			return false
		}
	}
	return true
}
