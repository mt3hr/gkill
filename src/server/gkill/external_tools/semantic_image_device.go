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
	"runtime"
	"slices"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/cli_lang"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

const (
	// imageDeviceMinCosine は、同じ画像を CPU で計算したベクトルとの近さの下限。正しく動いた GPU では 0.997 以上だった（ADR-0130 のベンチ）。
	// これより遠ければ、ドライバーなどの不具合で違う値になっているので使わない
	imageDeviceMinCosine = 0.99
	// imageDeviceCPUTimeout と imageDeviceGPUTimeout は、1つの方法を測る時間の上限。スマホの CPU は1枚に1分以上かかりうるので、長くしてある。
	// GPU は試す方法が多いので短くする
	imageDeviceCPUTimeout = 10 * time.Minute
	imageDeviceGPUTimeout = 5 * time.Minute
	// imageDeviceMinGain は、後で試した方法が何倍速ければ、そちらに替えるか。速い GPU では、方法による差より測るたびの差のほうが大きい
	imageDeviceMinGain = 1.1
	// imageDeviceTooSlow は、ほかの GPU より何倍遅ければ、残りの方法を試さないか。機能を減らしても、ここまでの差は縮まらない
	imageDeviceTooSlow = 5.0
	// imageDeviceMaxStopped は、測っている途中でプロセスごと止まった回数がこれになったら、残りの方法を試すのをやめる数
	imageDeviceMaxStopped = 2
	// imageDeviceMaxFailedRuns は、どの方法でもエラーになる GPU を試し直す回数の上限（ほかのプログラムがメモリを使っているだけなら、次は動く）
	imageDeviceMaxFailedRuns = 3
	// imageDeviceFileName は、測った結果を置くファイル。モデルのフォルダーに置くので、プログラムを新しくすると測り直しになる
	imageDeviceFileName = "image_device.json"
)

// gpuMethod は、GPU での計算のしかた。GPU の機能のうち、ドライバーの不具合でエラーになったり違う値になったりするものを使わない。
type gpuMethod struct {
	// id は保存する名前。中身を変えるときは id も変える（保存した結果が、別の方法の結果になってしまう）
	id               string
	noFlashAttention bool
	disabledFeatures []string
	labelJa, labelEn string
}

// gpuMethods は試す順。どの機能で困るかは端末ごとに違い、名前からは分からないので、全部試して一番速いものを使う。
// 並びか中身を変えると、どの端末でも測り直しになる。
var gpuMethods = []gpuMethod{
	{id: "default"},
	{id: "no_fa", noFlashAttention: true, labelJa: "flash attention なし", labelEn: "no flash attention"},
	{id: "no_fa_coopmat", noFlashAttention: true, disabledFeatures: []string{"COOPMAT"}, labelJa: "行列の命令なし", labelEn: "no matrix instructions"},
	{id: "no_fa_coopmat_f16", noFlashAttention: true, disabledFeatures: []string{"COOPMAT", "F16"}, labelJa: "行列・16ビットの命令なし", labelEn: "no matrix or 16-bit instructions"},
	{id: "no_fa_coopmat_f16_dot", noFlashAttention: true, disabledFeatures: []string{"COOPMAT", "F16", "INTEGER_DOT_PRODUCT"}, labelJa: "行列・16ビット・整数の命令なし", labelEn: "no matrix, 16-bit or integer instructions"},
}

func findGPUMethod(id string) gpuMethod {
	if i := slices.IndexFunc(gpuMethods, func(m gpuMethod) bool { return m.id == id }); i >= 0 {
		return gpuMethods[i]
	}
	return gpuMethods[0]
}

// ImageDevice は、ベクトルを計算する装置と、計算のしかた。画像と録音のほか、文を計算する装置（ChooseTextDevice）にも使う。ゼロ値は CPU。
type ImageDevice struct {
	// ID は semantic_engine.Config.Device に渡す値。空なら CPU
	ID string
	// Name は GPU の名前。CPU なら空
	Name string
	// Method は GPU での計算のしかた（gpuMethod.id）
	Method string
	// SecondsPerImage と CPUSecondsPerImage は、測ったときの1枚（文なら1件）の時間。測っていなければ 0
	SecondsPerImage    float64
	CPUSecondsPerImage float64
}

// Label は、画面に出す GPU の名前と計算のしかた。
func (d ImageDevice) Label() string {
	method := findGPUMethod(d.Method)
	if method.labelJa == "" {
		return d.Name
	}
	return fmt.Sprintf(cli_lang.Text("%s（%s）", "%s (%s)"), d.Name, cli_lang.Text(method.labelJa, method.labelEn))
}

type methodStatus string

const (
	methodOK methodStatus = "ok"
	// methodWrong は、CPU と違う値になったもの
	methodWrong methodStatus = "wrong"
	// methodFailed は、エラーになったもの。一時的なものかもしれない
	methodFailed methodStatus = "failed"
	// methodTimeout は、時間の上限まで終わらなかったもの
	methodTimeout methodStatus = "timeout"
	// methodStopped は、測っている途中で、このプロセスごと止まったもの
	methodStopped methodStatus = "stopped"
)

// methodResult は、1つの GPU と計算のしかたを試した結果。
type methodResult struct {
	GPU             string       `json:"gpu"`
	Method          string       `json:"method"`
	Status          methodStatus `json:"status"`
	SecondsPerImage float64      `json:"seconds_per_image,omitempty"`
}

// imageDeviceRecord は、測った結果の保存の形。1つ試すたびに保存し、途中で終わっても次の回に続きから試す。
type imageDeviceRecord struct {
	// GPUs は測ったときにあった GPU の名前、Program はプログラム（programBuild）、Methods は試す方法。どれかが今と違えば測り直す
	GPUs    []string `json:"gpus"`
	Program string   `json:"program"`
	Methods []string `json:"methods"`
	// CPUs は測ったときの CPU の数。今と違えば測り直す（0 は、数を保存していなかったときの結果で、そのまま使う）
	CPUs int `json:"cpus,omitempty"`
	// IsDone は、使う方法が決まったか
	IsDone  bool           `json:"is_done"`
	Results []methodResult `json:"results"`
	// Trying は今測っているもの（CPU なら GPU の名前が空）。測り終えると消すので、残っていれば、途中でプロセスごと止まった
	Trying     *methodResult `json:"trying,omitempty"`
	Stopped    int           `json:"stopped,omitempty"`
	FailedRuns int           `json:"failed_runs,omitempty"`
	// Device は選んだ GPU の名前。CPU なら空。Method はその計算のしかた
	Device             string  `json:"device"`
	Method             string  `json:"method"`
	SecondsPerImage    float64 `json:"seconds_per_image"`
	CPUSecondsPerImage float64 `json:"cpu_seconds_per_image"`
}

func (r *imageDeviceRecord) find(gpu string, method string) (methodResult, bool) {
	i := slices.IndexFunc(r.Results, func(m methodResult) bool { return m.GPU == gpu && m.Method == method })
	if i < 0 {
		return methodResult{}, false
	}
	return r.Results[i], true
}

// ChooseImageDevice は、この端末で一番速い装置と計算のしかたを返す。GPU があれば、初めてのときに CPU と、GPU のいろいろな計算のしかたを測る
// （数分）。分からなければ CPU を返す（CPU はいつでも使える）。
func (m SemanticImageModel) ChooseImageDevice(ctx context.Context, out io.Writer, threads int) ImageDevice {
	devices, err := m.ListGPUs(ctx)
	if ctx.Err() != nil {
		return ImageDevice{} // 止められただけで、GPU を調べられなかったのではない
	}
	if err != nil {
		_, _ = fmt.Fprintf(out, cli_lang.Text("GPU を調べられなかったので使いません: %s\n", "the GPU could not be checked, so it is not used: %s\n"), semantic_engine.ErrorSummary(err))
		slog.Log(ctx, gkill_log.Warn, "error at list devices for image search", "error", fmt.Sprintf("%q", err))
		return ImageDevice{}
	}
	chooser := &imageDeviceChooser{
		out: out, recordPath: filepath.Join(m.Dir, imageDeviceFileName), program: programBuild(m.Program), devices: devices,
		measure: func(ctx context.Context, device ImageDevice) (float64, [][]float32, error) {
			timeout := imageDeviceCPUTimeout
			if device.ID != "" {
				timeout = imageDeviceGPUTimeout
			}
			ctx, cancel := context.WithTimeout(ctx, timeout)
			defer cancel()
			return measureImageDevice(ctx, m.ImageEngineConfig(threads, device))
		},
	}
	return chooser.choose(ctx)
}

// programBuild は、プログラムが新しくなったことを見分ける文字列。Termux では、モデルのフォルダーを変えずに pkg がプログラムだけを新しくする。
func programBuild(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf("%d|%d", info.Size(), info.ModTime().UnixNano())
}

// deviceTarget は、何を計算する装置を選ぶか（画像か文）で違うところ。
type deviceTarget struct {
	name string // ログに出す名前
	// intro は測り始めるときに、speed は測った速さとして出す言葉
	intro func() string
	speed func(seconds float64) string
	// minCosine は、CPU で計算した値との近さの下限。vectorSize が 0 でなければ、その長さずつに分けて、全部がこれ以上かを見る
	minCosine  float32
	vectorSize int
}

var imageDeviceTarget = deviceTarget{
	name: "image",
	intro: func() string {
		return cli_lang.Text("画像を一番速く計算できる方法を探します。CPU と GPU でいろいろな方法を試すので、数分かかります（結果を保存するので、次からは試しません）\n",
			"looking for the fastest way to compute images. Several ways are tried on the CPU and GPUs, which takes several minutes (the result is saved, so this is done only once)\n")
	},
	speed: func(seconds float64) string {
		return fmt.Sprintf(cli_lang.Text("1枚 約%.1f秒", "about %.1f s per image"), seconds)
	},
	minCosine: imageDeviceMinCosine,
}

// cosine は、CPU で計算した値との近さ。いくつかの値をつなげたものなら、一番遠いもの。
func (t deviceTarget) cosine(cpu []float32, gpu []float32) float32 {
	size := t.vectorSize
	if size == 0 {
		size = len(cpu)
	}
	if size == 0 || len(cpu) != len(gpu) {
		return -1
	}
	lowest := float32(1)
	for from := 0; from < len(cpu); from += size {
		lowest = min(lowest, semantic.Dot(cpu[from:from+size], gpu[from:from+size])) // min は、どちらかが NaN なら NaN
	}
	return lowest
}

type imageDeviceChooser struct {
	// target が nil なら画像
	target *deviceTarget
	// prepare は、測る前に要る準備。失敗したら、測らずに CPU を使い、次の回にもう一度試す。nil なら何もしない
	prepare    func(ctx context.Context) error
	out        io.Writer
	recordPath string
	program    string
	devices    []semantic_engine.Device
	// measure は、同じ画像を何回か計算する。装置がゼロ値なら CPU を測る
	measure func(ctx context.Context, device ImageDevice) (secondsPerImage float64, vectors [][]float32, err error)
	record  imageDeviceRecord
}

func (c *imageDeviceChooser) choose(ctx context.Context) ImageDevice {
	if len(c.devices) == 0 {
		return ImageDevice{}
	}
	if c.target == nil {
		c.target = &imageDeviceTarget
	}
	names, methods := []string{}, []string{}
	for _, device := range c.devices {
		names = append(names, device.Name)
	}
	slices.Sort(names)
	for _, method := range gpuMethods {
		methods = append(methods, method.id)
	}
	record, ok := readImageDeviceRecord(c.recordPath)
	if !ok || record.Program != c.program || !slices.Equal(record.GPUs, names) || !slices.Equal(record.Methods, methods) ||
		(record.CPUs != 0 && record.CPUs != runtime.NumCPU()) {
		record = imageDeviceRecord{GPUs: names, Program: c.program, Methods: methods, CPUs: runtime.NumCPU()}
	}
	c.record = record
	if c.record.IsDone {
		return c.recordedDevice()
	}

	if stopped := c.record.Trying; stopped != nil {
		// 前の回に、測っている途中でこのプロセスごと止められた（スマホでメモリが足りないときなど）。同じものを試すと、また止まる
		c.record.Trying = nil
		c.record.Stopped++
		if stopped.GPU != "" {
			stopped.Status = methodStopped
			c.record.Results = append(c.record.Results, *stopped)
		}
	}
	if c.record.Stopped >= imageDeviceMaxStopped {
		_, _ = fmt.Fprintf(c.out, cli_lang.Text("GPU を測っている途中で %d 回止まったので、残りの方法は試しません\n", "gkill was stopped %d times while measuring the GPU, so the remaining methods are not tried\n"), c.record.Stopped)
		return c.finish(ctx, c.record.CPUSecondsPerImage)
	}

	if c.prepare != nil {
		if err := c.prepare(ctx); err != nil {
			if ctx.Err() == nil {
				_, _ = fmt.Fprintf(c.out, cli_lang.Text("GPU で計算する準備ができなかったので、CPU を使います: %v\n", "could not prepare for computing on the GPU, so the CPU is used: %v\n"), err)
				slog.Log(ctx, gkill_log.Warn, "error at prepare to measure device for semantic search", "target", c.target.name, "error", fmt.Sprintf("%q", err))
			}
			return ImageDevice{}
		}
	}
	_, _ = fmt.Fprint(c.out, c.target.intro())
	cpuSeconds, cpuVectors, err := c.try(ctx, ImageDevice{})
	if err != nil {
		if ctx.Err() == nil {
			slog.Log(ctx, gkill_log.Warn, "error at measure cpu for semantic search", "target", c.target.name, "error", fmt.Sprintf("%q", err))
		}
		return ImageDevice{} // 正しい値が分からないので、GPU も確かめられない
	}
	c.record.CPUSecondsPerImage = cpuSeconds
	_, _ = fmt.Fprintf(c.out, "  CPU: %s\n", c.target.speed(cpuSeconds))

	for _, device := range c.uniqueDevices() {
		for _, method := range gpuMethods {
			result, isKnown := c.record.find(device.Name, method.id)
			if !isKnown {
				result = c.tryGPU(ctx, ImageDevice{ID: device.ID, Name: device.Name, Method: method.id}, cpuVectors[0])
				if ctx.Err() != nil {
					return ImageDevice{} // 利用者が止めた。ここまでの結果は保存してあり、次の回は続きから試す
				}
				c.record.Results = append(c.record.Results, result)
				c.save(ctx)
			}
			if result.Status == methodTimeout {
				break
			}
			if best, ok := c.fastest(); ok && result.Status == methodOK && result.SecondsPerImage > best.SecondsPerImage*imageDeviceTooSlow {
				break
			}
		}
	}

	// CPU は、続けて使って熱くなると何倍も遅くなることがある。初めに測った CPU のほうが速かったときは、GPU と同じく熱くなってから比べ直す
	if best, ok := c.fastest(); ok && best.SecondsPerImage >= cpuSeconds {
		if again, _, err := c.try(ctx, ImageDevice{}); err == nil {
			cpuSeconds = again
			_, _ = fmt.Fprintf(c.out, cli_lang.Text("  CPU（もう一度）: %s\n", "  CPU (again): %s\n"), c.target.speed(cpuSeconds))
		} else if ctx.Err() != nil {
			return ImageDevice{}
		}
	}
	return c.finish(ctx, cpuSeconds)
}

// uniqueDevices は、同じ GPU が2枚あるときに1枚だけにしたもの。
func (c *imageDeviceChooser) uniqueDevices() []semantic_engine.Device {
	devices := []semantic_engine.Device{}
	for _, device := range c.devices {
		if !slices.ContainsFunc(devices, func(d semantic_engine.Device) bool { return d.Name == device.Name }) {
			devices = append(devices, device)
		}
	}
	return devices
}

// try は、測る前に「測っている途中」と保存してから測る。プロセスごと止められると、それだけが残る。
func (c *imageDeviceChooser) try(ctx context.Context, device ImageDevice) (float64, [][]float32, error) {
	c.record.Trying = &methodResult{GPU: device.Name, Method: device.Method}
	c.save(ctx)
	seconds, vectors, err := c.measure(ctx, device)
	c.record.Trying = nil
	c.save(ctx)
	return seconds, vectors, err
}

func (c *imageDeviceChooser) tryGPU(ctx context.Context, device ImageDevice, cpuVector []float32) methodResult {
	result := methodResult{GPU: device.Name, Method: device.Method}
	seconds, vectors, err := c.try(ctx, device)
	if ctx.Err() != nil {
		return result
	}
	// 計算するたびに違う値になる GPU があるので、1回でも遠ければ使わない
	cosine := float32(1)
	for _, vector := range vectors {
		if err == nil {
			cosine = min(cosine, c.target.cosine(cpuVector, vector))
		}
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		result.Status = methodTimeout
		_, _ = fmt.Fprintf(c.out, cli_lang.Text("  %s: 時間がかかりすぎるので使いません\n", "  %s: took too long, so it is not used\n"), device.Label())
	case err != nil:
		result.Status = methodFailed
		_, _ = fmt.Fprintf(c.out, cli_lang.Text("  %s: 動きませんでした: %s\n", "  %s: did not work: %s\n"), device.Label(), semantic_engine.ErrorSummary(err))
	case !(cosine >= c.target.minCosine): // NaN も使わない
		result.Status, result.SecondsPerImage = methodWrong, seconds
		_, _ = fmt.Fprintf(c.out, cli_lang.Text("  %s: 計算の結果が CPU と違うので使いません\n", "  %s: gives different results from the CPU, so it is not used\n"), device.Label())
	default:
		result.Status, result.SecondsPerImage = methodOK, seconds
		_, _ = fmt.Fprintf(c.out, "  %s: %s\n", device.Label(), c.target.speed(seconds))
	}
	slog.Log(ctx, gkill_log.Info, "measured device for semantic search", "target", c.target.name, "device", fmt.Sprintf("%q", device.Name), "method", device.Method,
		"status", string(result.Status), "seconds", seconds, "cosine", cosine, "error", fmt.Sprintf("%v", err))
	return result
}

// fastest は、正しく計算できた GPU の方法のうち、一番速いもの。差が小さければ、先に試したほう（GPU の機能を減らさないほう）にする。
func (c *imageDeviceChooser) fastest() (best methodResult, ok bool) {
	for _, result := range c.record.Results {
		if result.Status == methodOK && (!ok || result.SecondsPerImage*imageDeviceMinGain < best.SecondsPerImage) {
			best, ok = result, true
		}
	}
	return best, ok
}

// finish は、試した結果から使うものを決めて保存する。
func (c *imageDeviceChooser) finish(ctx context.Context, cpuSeconds float64) ImageDevice {
	c.record.Device, c.record.Method, c.record.SecondsPerImage, c.record.CPUSecondsPerImage = "", "", cpuSeconds, cpuSeconds
	if best, ok := c.fastest(); ok && best.SecondsPerImage < cpuSeconds {
		c.record.Device, c.record.Method, c.record.SecondsPerImage = best.GPU, best.Method, best.SecondsPerImage
	}
	c.record.IsDone = true
	if broken := c.brokenGPUs(); len(broken) != 0 && c.record.Stopped < imageDeviceMaxStopped {
		// ほかのプログラムが GPU のメモリを使っているだけかもしれないので、次の回にその GPU だけ試し直す
		if c.record.FailedRuns++; c.record.FailedRuns < imageDeviceMaxFailedRuns {
			c.record.IsDone = false
			c.record.Results = slices.DeleteFunc(c.record.Results, func(r methodResult) bool { return slices.Contains(broken, r.GPU) })
		}
	}
	c.save(ctx)
	return c.recordedDevice()
}

// brokenGPUs は、どの方法でもエラーになった GPU の名前。1つでも最後まで計算できていれば、ほかの方法のエラーは、その方法が合わないだけ。
func (c *imageDeviceChooser) brokenGPUs() []string {
	broken := []string{}
	for _, device := range c.uniqueDevices() {
		if !slices.ContainsFunc(c.record.Results, func(r methodResult) bool { return r.GPU == device.Name && r.Status != methodFailed }) {
			broken = append(broken, device.Name)
		}
	}
	return broken
}

// recordedDevice は、保存した結果を今の GPU の番号に直したもの。番号は起動のたびに変わりうるので、名前で見分ける。
func (c *imageDeviceChooser) recordedDevice() ImageDevice {
	chosen := ImageDevice{SecondsPerImage: c.record.SecondsPerImage, CPUSecondsPerImage: c.record.CPUSecondsPerImage}
	if i := slices.IndexFunc(c.devices, func(d semantic_engine.Device) bool { return d.Name == c.record.Device }); i >= 0 {
		chosen.ID, chosen.Name, chosen.Method = c.devices[i].ID, c.record.Device, c.record.Method
	}
	return chosen
}

func (c *imageDeviceChooser) save(ctx context.Context) {
	if err := writeImageDeviceRecord(c.recordPath, c.record); err != nil {
		slog.Log(ctx, gkill_log.Warn, "error at save measured device for semantic search", "target", c.target.name, "error", fmt.Sprintf("%q", err))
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

// measureImageDevice は、1枚にかかる時間と、同じ画像を計算するたびに返ったベクトルを返す。
func measureImageDevice(ctx context.Context, config semantic_engine.Config) (secondsPerImage float64, vectors [][]float32, err error) {
	content, err := SampleImage()
	if err != nil {
		return 0, nil, err
	}
	engine, err := semantic_engine.Start(ctx, config)
	if err != nil {
		return 0, nil, err
	}
	defer func() { err = errors.Join(err, engine.Close()) }()
	embed := func() error {
		vector, err := engine.EmbedImage(ctx, content)
		vectors = append(vectors, vector)
		return err
	}
	// 1枚目は、GPU 向けの準備の時間が入るので、時間には数えない
	if err := embed(); err != nil {
		return 0, nil, err
	}
	// 1枚に時間がかかる端末では1枚だけで決め、速い GPU では、測るたびの差をならすために1秒ほど続ける
	const slow, enough = 10 * time.Second, time.Second
	count := 0
	startedAt := time.Now()
	for ; count == 0 || (count == 1 && time.Since(startedAt) < slow) || time.Since(startedAt) < enough; count++ {
		if err := embed(); err != nil {
			return 0, nil, err
		}
	}
	return time.Since(startedAt).Seconds() / float64(count), vectors, nil
}

// SampleImage は、装置が正しく動くかを見るための画像。実際に渡す画像と同じくらいの大きさにする。
func SampleImage() ([]byte, error) {
	return verificationImage(true, semantic_engine.ImageBoxPixels, semantic_engine.ImageBoxPixels*3/4)
}
