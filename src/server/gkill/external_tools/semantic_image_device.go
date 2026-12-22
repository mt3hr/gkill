package external_tools

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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
	// imageDeviceTimeout は、1つの装置を測る時間の上限
	imageDeviceTimeout = 3 * time.Minute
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
	// Device は選んだ GPU の名前。CPU なら空
	Device             string  `json:"device"`
	SecondsPerImage    float64 `json:"seconds_per_image"`
	CPUSecondsPerImage float64 `json:"cpu_seconds_per_image"`
}

// ChooseImageDevice は、この PC で一番速い装置を返す。GPU があれば、初めてのときに CPU と GPU の速さを測る（1〜2分）。
// 分からなければ CPU を返す（CPU はいつでも使える）。
func (m SemanticImageModel) ChooseImageDevice(ctx context.Context, out io.Writer, threads int) ImageDevice {
	if filepath.Dir(m.Program) != filepath.Clean(m.Dir) {
		// Termux のパッケージなど、install_tools が入れたのではないプログラム。GPU での動きを確かめていないので使わない
		return ImageDevice{}
	}
	devices, err := semantic_engine.ListDevices(ctx, m.Program)
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at list devices for image search", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}
	}
	return chooseImageDevice(ctx, out, filepath.Join(m.Dir, imageDeviceFileName), devices, func(ctx context.Context, deviceID string) (float64, []float32, error) {
		config := m.EngineConfig(threads, true)
		config.Device = deviceID
		return measureImageDevice(ctx, config)
	})
}

type measureFunc func(ctx context.Context, deviceID string) (secondsPerImage float64, vector []float32, err error)

func chooseImageDevice(ctx context.Context, out io.Writer, recordPath string, devices []semantic_engine.Device, measure measureFunc) ImageDevice {
	if len(devices) == 0 {
		return ImageDevice{}
	}
	names := []string{}
	for _, device := range devices {
		names = append(names, device.Name)
	}
	slices.Sort(names)
	if record, ok := readImageDeviceRecord(recordPath); ok && slices.Equal(record.GPUs, names) {
		chosen := ImageDevice{Name: record.Device, SecondsPerImage: record.SecondsPerImage, CPUSecondsPerImage: record.CPUSecondsPerImage}
		if i := slices.IndexFunc(devices, func(d semantic_engine.Device) bool { return d.Name == record.Device }); i >= 0 {
			chosen.ID = devices[i].ID
		}
		return chosen
	}

	_, _ = fmt.Fprint(out, cli_lang.Text("画像の計算に使う装置（CPU か GPU）を選ぶため、速さを測ります（1〜2分）\n", "measuring the CPU and GPUs to choose the fastest one for images (1 to 2 minutes)\n"))
	cpuSeconds, cpuVector, err := measure(ctx, "")
	if err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at measure cpu for image search", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}
	}
	chosen := ImageDevice{SecondsPerImage: cpuSeconds, CPUSecondsPerImage: cpuSeconds}
	isCertain := true
	measured := map[string]struct{}{}
	for _, device := range devices {
		if _, isMeasured := measured[device.Name]; isMeasured {
			continue // 同じ GPU が2枚
		}
		measured[device.Name] = struct{}{}
		seconds, vector, err := measure(ctx, device.ID)
		if err != nil {
			// ほかのプログラムがメモリを使っているだけかもしれない
			isCertain = false
			_, _ = fmt.Fprintf(out, cli_lang.Text("%s は動かなかったので使いません: %s\n", "%s did not work, so it is not used: %s\n"), device.Name, semantic_engine.ErrorSummary(err))
			slog.Log(ctx, gkill_log.Warn, "error at measure gpu for image search", "device", fmt.Sprintf("%q", device.Name), "error", fmt.Sprintf("%q", err))
			continue
		}
		cosine := semantic.Dot(cpuVector, vector)
		slog.Log(ctx, gkill_log.Info, "measured device for image search", "device", fmt.Sprintf("%q", device.Name), "seconds", seconds, "cpu_seconds", cpuSeconds, "cosine", cosine)
		if !(cosine >= imageDeviceMinCosine) { // NaN も使わない
			continue
		}
		if seconds*imageDeviceMinSpeedup <= cpuSeconds && seconds < chosen.SecondsPerImage {
			chosen.ID, chosen.Name, chosen.SecondsPerImage = device.ID, device.Name, seconds
		}
	}
	if isCertain && ctx.Err() == nil {
		record := imageDeviceRecord{GPUs: names, Device: chosen.Name, SecondsPerImage: chosen.SecondsPerImage, CPUSecondsPerImage: cpuSeconds}
		if err := writeImageDeviceRecord(recordPath, record); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at save measured device for image search", "error", fmt.Sprintf("%q", err))
		}
	}
	return chosen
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
	const count = 2
	startedAt := time.Now()
	for range count {
		if vector, err = engine.EmbedImage(ctx, content); err != nil {
			return 0, nil, err
		}
	}
	return time.Since(startedAt).Seconds() / count, vector, nil
}

// SampleImage は、装置が正しく動くかを見るための画像。実際に渡す画像と同じくらいの大きさにする。
func SampleImage() ([]byte, error) {
	return verificationImage(true, semantic_engine.ImageBoxPixels, semantic_engine.ImageBoxPixels*3/4)
}
