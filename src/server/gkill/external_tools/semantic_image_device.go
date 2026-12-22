package external_tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

const (
	// imageDeviceMinSpeedup は、CPU の何倍速ければ GPU を使うか。内蔵の GPU には CPU とほとんど変わらないものがあり、
	// そのときはメモリの使用量が少ない CPU にする
	imageDeviceMinSpeedup = 2.0
	// imageDeviceMinCosine は、同じ画像を CPU で計算したベクトルとの近さの下限。正しく動いた GPU では 0.997 以上だった（ADR-0130 のベンチ）。
	// これより遠ければ、ドライバーなどの不具合で違う値になっているので使わない
	imageDeviceMinCosine = 0.99
	// imageDeviceTimeout は、1つの装置を測る時間の上限。スマホの CPU は1枚に1分以上かかりうるので、長くしてある
	imageDeviceTimeout = 10 * time.Minute
	// imageDeviceMaxInterrupted は、測っている途中でプロセスごと止まった回数がこれになったら、GPU を試すのをやめる数
	imageDeviceMaxInterrupted = 2
	// imageDeviceFileName は、測った結果を置くファイル。モデルのフォルダーに置くので、プログラムを新しくすると測り直しになる
	imageDeviceFileName = "image_device.json"
)

// ImageDevice は、画像と音声のベクトルを計算する装置。ゼロ値は CPU。
type ImageDevice struct {
	// ID は semantic_engine.Config.Device に渡す値。空なら CPU
	ID string
	// Name は GPU の名前。CPU なら空
	Name string
	// SecondsPerImage と CPUSecondsPerImage は、測ったときの1枚の時間。測っていなければ 0
	SecondsPerImage    float64
	CPUSecondsPerImage float64
}

// imageDeviceRecord は、測った結果の保存の形。
type imageDeviceRecord struct {
	// GPUs は測ったときにあった GPU の名前。今と違えば測り直す
	GPUs []string `json:"gpus"`
	// Program は測ったときのプログラム（programBuild）。今と違えば測り直す
	Program string `json:"program"`
	// Interrupted は、測り始めたまま終わらなかった回数。0 なら測り終えている
	Interrupted int `json:"interrupted,omitempty"`
	// Device は選んだ GPU の名前。CPU なら空
	Device             string  `json:"device"`
	SecondsPerImage    float64 `json:"seconds_per_image"`
	CPUSecondsPerImage float64 `json:"cpu_seconds_per_image"`
}

// ChooseImageDevice は、この端末で一番速い装置を返す。GPU があれば、初めてのときに CPU と GPU の速さを測る（1〜2分。スマホでは数分）。
// 分からなければ CPU を返す（CPU はいつでも使える）。
func (m SemanticImageModel) ChooseImageDevice(ctx context.Context, out io.Writer, threads int) ImageDevice {
	devices, err := m.ListGPUs(ctx)
	if err != nil {
		_, _ = fmt.Fprintf(out, cli_lang.Text("GPU を調べられなかったので使いません: %s\n", "the GPU could not be checked, so it is not used: %s\n"), semantic_engine.ErrorSummary(err))
		slog.Log(ctx, gkill_log.Warn, "error at list devices for image search", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}
	}
	return chooseImageDevice(ctx, out, filepath.Join(m.Dir, imageDeviceFileName), programBuild(m.Program), devices, func(ctx context.Context, deviceID string) (float64, []float32, error) {
		return measureImageDevice(ctx, m.ImageEngineConfig(threads, deviceID))
	})
}

// programBuild は、プログラムが新しくなったことを見分ける文字列。Termux では、モデルのフォルダーを変えずに pkg がプログラムだけを新しくする。
func programBuild(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d|%d", info.Size(), info.ModTime().UnixNano())
}

type measureFunc func(ctx context.Context, deviceID string) (secondsPerImage float64, vector []float32, err error)

func chooseImageDevice(ctx context.Context, out io.Writer, recordPath string, program string, devices []semantic_engine.Device, measure measureFunc) ImageDevice {
	if len(devices) == 0 {
		return ImageDevice{}
	}
	names := []string{}
	for _, device := range devices {
		names = append(names, device.Name)
	}
	slices.Sort(names)
	record, ok := readImageDeviceRecord(recordPath)
	if !ok || record.Program != program || !slices.Equal(record.GPUs, names) {
		record = imageDeviceRecord{GPUs: names, Program: program}
	} else if record.Interrupted == 0 {
		chosen := ImageDevice{Name: record.Device, SecondsPerImage: record.SecondsPerImage, CPUSecondsPerImage: record.CPUSecondsPerImage}
		if i := slices.IndexFunc(devices, func(d semantic_engine.Device) bool { return d.Name == record.Device }); i >= 0 {
			chosen.ID = devices[i].ID
		}
		return chosen
	} else if record.Interrupted >= imageDeviceMaxInterrupted {
		_, _ = fmt.Fprintf(out, cli_lang.Text("GPU を測っている途中で %d 回止まったので、GPU は使いません\n", "gkill was stopped %d times while measuring the GPU, so the GPU is not used\n"), record.Interrupted)
		return ImageDevice{}
	}

	_, _ = fmt.Fprint(out, cli_lang.Text("画像の計算に使う装置（CPU か GPU）を選ぶため、速さを測ります（1〜2分。スマホでは数分）\n", "measuring the CPU and GPUs to choose the fastest one for images (1 to 2 minutes; several minutes on a phone)\n"))
	// 測っている途中でこのプロセスごと止められると（スマホでメモリが足りないときなど）、この回数だけが残る。
	// 数えておかないと、次の回も同じところで止まり、画像のデータがいつまでも作られない
	record.Interrupted++
	saveImageDeviceRecord(ctx, recordPath, record)
	chosen, isCertain := measureImageDevices(ctx, out, devices, measure)
	if !isCertain || ctx.Err() != nil {
		// ほかのプログラムが GPU のメモリを使っているだけかもしれないので、次の回に測り直す
		if err := os.Remove(recordPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
			slog.Log(ctx, gkill_log.Warn, "error at remove measured device for image search", "error", fmt.Sprintf("%q", err))
		}
		return chosen
	}
	record.Interrupted = 0
	record.Device, record.SecondsPerImage, record.CPUSecondsPerImage = chosen.Name, chosen.SecondsPerImage, chosen.CPUSecondsPerImage
	saveImageDeviceRecord(ctx, recordPath, record)
	return chosen
}

// measureImageDevices は、GPU と CPU を測って選ぶ。isCertain は、次の回に測り直さなくてよいか。
//
// GPU を先に測る。GPU がどれも動かなければ、時間のかかる CPU は測らずに済む（毎回測り直しても負担にならない）。
func measureImageDevices(ctx context.Context, out io.Writer, devices []semantic_engine.Device, measure measureFunc) (chosen ImageDevice, isCertain bool) {
	type measurement struct {
		device  semantic_engine.Device
		seconds float64
		vector  []float32
	}
	isCertain = true
	measurements := []measurement{}
	seen := map[string]struct{}{}
	for _, device := range devices {
		if _, isSeen := seen[device.Name]; isSeen {
			continue // 同じ GPU が2枚
		}
		seen[device.Name] = struct{}{}
		seconds, vector, err := measure(ctx, device.ID)
		if ctx.Err() != nil {
			return ImageDevice{}, false
		}
		if errors.Is(err, context.DeadlineExceeded) {
			// 時間の上限まで終わらない GPU は、次も使えない
			_, _ = fmt.Fprintf(out, cli_lang.Text("%s は時間がかかりすぎるので使いません\n", "%s took too long, so it is not used\n"), device.Name)
			continue
		}
		if err != nil {
			isCertain = false
			_, _ = fmt.Fprintf(out, cli_lang.Text("%s は動かなかったので使いません: %s\n", "%s did not work, so it is not used: %s\n"), device.Name, semantic_engine.ErrorSummary(err))
			slog.Log(ctx, gkill_log.Warn, "error at measure gpu for image search", "device", fmt.Sprintf("%q", device.Name), "error", fmt.Sprintf("%q", err))
			continue
		}
		measurements = append(measurements, measurement{device, seconds, vector})
	}
	if len(measurements) == 0 {
		return ImageDevice{}, isCertain
	}

	cpuSeconds, cpuVector, err := measure(ctx, "")
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at measure cpu for image search", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}, false
	}
	chosen = ImageDevice{SecondsPerImage: cpuSeconds, CPUSecondsPerImage: cpuSeconds}
	for _, m := range measurements {
		cosine := semantic.Dot(cpuVector, m.vector)
		slog.Log(ctx, gkill_log.Info, "measured device for image search", "device", fmt.Sprintf("%q", m.device.Name), "seconds", m.seconds, "cpu_seconds", cpuSeconds, "cosine", cosine)
		switch {
		case !(cosine >= imageDeviceMinCosine): // NaN も使わない
			_, _ = fmt.Fprintf(out, cli_lang.Text("%s は計算の結果が CPU と違うので使いません\n", "%s gives different results from the CPU, so it is not used\n"), m.device.Name)
		case m.seconds*imageDeviceMinSpeedup > cpuSeconds:
			_, _ = fmt.Fprintf(out, cli_lang.Text("%s は CPU の%.0f倍以上速くはないので使いません（1枚 約%.1f秒。CPU では約%.1f秒）\n", "%s is not at least %.0f times as fast as the CPU, so it is not used (about %.1f s per image; %.1f s on the CPU)\n"),
				m.device.Name, imageDeviceMinSpeedup, m.seconds, cpuSeconds)
		case m.seconds < chosen.SecondsPerImage:
			chosen.ID, chosen.Name, chosen.SecondsPerImage = m.device.ID, m.device.Name, m.seconds
		}
	}
	return chosen, isCertain
}

func saveImageDeviceRecord(ctx context.Context, path string, record imageDeviceRecord) {
	if err := writeImageDeviceRecord(path, record); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at save measured device for image search", "error", fmt.Sprintf("%q", err))
	}
}

func readImageDeviceRecord(path string) (record imageDeviceRecord, ok bool) {
	content, err := os.ReadFile(path)
	return record, err == nil && json.Unmarshal(content, &record) == nil
}

func writeImageDeviceRecord(path string, record imageDeviceRecord) error {
	content, err := json.Marshal(record)
	if err != nil {
		return err
	}
	return os.WriteFile(path, content, 0o644)
}

// measureImageDevice は、1枚にかかる時間と、その画像のベクトルを返す。
func measureImageDevice(ctx context.Context, config semantic_engine.Config) (secondsPerImage float64, vector []float32, err error) {
	ctx, cancel := context.WithTimeout(ctx, imageDeviceTimeout)
	defer cancel()
	content, err := SampleImage()
	if err != nil {
		return 0, nil, err
	}
	engine, err := semantic_engine.Start(ctx, config)
	if err != nil {
		return 0, nil, err
	}
	defer func() { err = errors.Join(err, engine.Close()) }()
	// 1枚目は、GPU 向けの準備の時間が入るので数えない
	if _, err := engine.EmbedImage(ctx, content); err != nil {
		return 0, nil, err
	}
	// 1枚に時間がかかる端末では、1枚だけで決める
	const maxCount, enough = 2, 10 * time.Second
	count := 0
	startedAt := time.Now()
	for ; count == 0 || (count < maxCount && time.Since(startedAt) < enough); count++ {
		if vector, err = engine.EmbedImage(ctx, content); err != nil {
			return 0, nil, err
		}
	}
	return time.Since(startedAt).Seconds() / float64(count), vector, nil
}

// SampleImage は、装置が正しく動くかを見るための画像。実際に渡す画像と同じくらいの大きさにする。
func SampleImage() ([]byte, error) {
	return verificationImage(true, semantic_engine.ImageBoxPixels, semantic_engine.ImageBoxPixels*3/4)
}
