package external_tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/semantic"
	"github.com/mt3hr/gkill/src/server/gkill/semantic_engine"
)

// SemanticImageModel は見つかった、画像を意味で探すためのモデルと、それを動かすプログラム。
type SemanticImageModel struct {
	// Dir はモデルのファイルが入っているフォルダー
	Dir string
	// Version はベクトルのバージョン（モデルのバージョンと、ベクトルの形のバージョン）。SemanticModel.Version と同じく、キャッシュと一緒に保存する
	Version string
	Program string
}

// LookupSemanticImageModel は、画像用のモデルを探す。モデルかプログラムのどちらかが無ければ false。
func LookupSemanticImageModel() (SemanticImageModel, bool) {
	return findSemanticImageModel(ToolsDir())
}

func findSemanticImageModel(toolsDir string) (SemanticImageModel, bool) {
	packageDir := filepath.Join(toolsDir, PackageSemanticImage)
	record, err := readInstallRecord(packageDir)
	if err != nil || record.Source != SourceGkill || record.Version == "" || !isPlainFileName(record.Dir) {
		return SemanticImageModel{}, false
	}
	dir := filepath.Join(packageDir, record.Dir)
	for _, fileName := range []string{semanticImageModelFile, semanticImageProjectorFile} {
		if info, err := os.Stat(filepath.Join(dir, fileName)); err != nil || !info.Mode().IsRegular() {
			return SemanticImageModel{}, false
		}
	}
	program, ok := findLlamaServer(dir)
	if !ok {
		return SemanticImageModel{}, false
	}
	modelVersion, _, _ := strings.Cut(record.Version, engineVersionSeparator)
	return SemanticImageModel{Dir: dir, Version: modelVersion + "/" + semantic_engine.VectorFormat, Program: program}, true
}

// findLlamaServer は、dir に入れたプログラムを探し、無ければ PATH（Termux のパッケージか、利用者が用意したもの）を見る。
func findLlamaServer(dir string) (string, bool) {
	name := LlamaServer
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	path := filepath.Join(dir, name)
	if info, err := os.Stat(path); err == nil && isExecutableFile(info) {
		return path, true
	}
	return findInPath(LlamaServer)
}

// LookupLlamaServer は、文を GPU で計算するためのプログラムを探す。画像用のモデルと一緒に入れたもの、文の意味検索と一緒に入れたもの、PATH の順。
func LookupLlamaServer() (string, bool) {
	toolsDir := ToolsDir()
	if model, ok := findSemanticImageModel(toolsDir); ok {
		return model.Program, true
	}
	record, err := readInstallRecord(filepath.Join(toolsDir, packageLlamaServer))
	if err != nil || record.Source != SourceGkill || !isPlainFileName(record.Dir) {
		return findInPath(LlamaServer)
	}
	return findLlamaServer(filepath.Join(toolsDir, packageLlamaServer, record.Dir))
}

// EngineConfig は、このモデルを CPU だけで動かす設定を返す。withImages なら画像の部品も読む（メモリが 500MB ほど増える）。
func (m SemanticImageModel) EngineConfig(threads int, withImages bool) semantic_engine.Config {
	config := semantic_engine.Config{Program: m.Program, Model: filepath.Join(m.Dir, semanticImageModelFile), Threads: threads}
	if withImages {
		config.Projector = filepath.Join(m.Dir, semanticImageProjectorFile)
	}
	return config
}

// ImageEngineConfig は、画像と音声を device で計算する設定を返す。
func (m SemanticImageModel) ImageEngineConfig(threads int, device ImageDevice) semantic_engine.Config {
	return onDevice(m.EngineConfig(threads, true), device)
}

// onDevice は、config を device で計算する設定にする。
func onDevice(config semantic_engine.Config, device ImageDevice) semantic_engine.Config {
	if device.ID != "" {
		config.Device, config.GPULibraryDir = device.ID, gpuLibraryDir()
		method := findGPUMethod(device.Method)
		config.DisabledGPUFeatures, config.NoFlashAttention = method.disabledFeatures, method.noFlashAttention
	}
	return config
}

// ListGPUs は、画像の計算に使える GPU を返す。
func (m SemanticImageModel) ListGPUs(ctx context.Context) ([]semantic_engine.Device, error) {
	return semantic_engine.ListDevices(ctx, m.Program, gpuLibraryDir())
}

// androidVulkanLibrary は、端末の GPU のドライバーにつながる Android 本体の部品（64 ビット）。
const androidVulkanLibrary = "/system/lib64/libvulkan.so"

// gpuLibraryDir は、GPU を使うときに部品を先に探すフォルダーを返す。Android（Termux）のほかでは空。
//
// Termux では、ffmpeg と一緒に入る vulkan-loader-generic が $PREFIX/lib/libvulkan.so を占めていて、端末の GPU が見えない。
// 端末の GPU につなぐパッケージ（vulkan-loader-android）は、入れるとそれが消えるので使えない。
// そこで、Android 本体の部品だけを指すフォルダーを作り、llama-server にだけ使わせる。
// 場所は $PREFIX の中にする。モデルのフォルダーは共有ストレージにあることが多く、そこにはリンクを作れない。
func gpuLibraryDir() string {
	pkg := findTermuxPkg()
	if pkg == "" || runtime.GOARCH == "arm" || runtime.GOARCH == "386" { // 32 ビットのプログラムは、64 ビットの部品を読めない
		return ""
	}
	if _, err := os.Stat(androidVulkanLibrary); err != nil {
		return ""
	}
	dir := filepath.Join(termuxPrefix(pkg), "var", "lib", "gkill", "android_gpu")
	if err := linkFile(androidVulkanLibrary, filepath.Join(dir, filepath.Base(androidVulkanLibrary))); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at link vulkan library of android", "error", fmt.Sprintf("%q", err))
		return ""
	}
	return dir
}

// linkFile は、source を指すシンボリックリンクを path に作る。もうあれば何もしない。
func linkFile(source string, path string) error {
	if existing, err := os.Readlink(path); err == nil && existing == source {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return os.Symlink(source, path)
}

// verifySemanticImageModel は、画像のベクトルを計算できるかを確かめる。違う画像から違うベクトルができることまで見る
// （渡し方が合っていないと、画像を無視した同じベクトルが成功として返る）。
func verifySemanticImageModel(ctx context.Context, dir string) (err error) {
	program, ok := findLlamaServer(dir)
	if !ok {
		return fmt.Errorf("%s was not found", LlamaServer)
	}
	model := SemanticImageModel{Dir: dir, Program: program}
	engine, err := semantic_engine.Start(ctx, model.EngineConfig(max(1, runtime.NumCPU()/2), true))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, engine.Close()) }()
	vectors := [][]float32{}
	for _, isCircle := range []bool{true, false} {
		content, err := verificationImage(isCircle, 256, 256)
		if err != nil {
			return err
		}
		vector, err := engine.EmbedImage(ctx, content)
		if err != nil {
			return err
		}
		vectors = append(vectors, vector)
	}
	if slices.Equal(vectors[0], vectors[1]) || semantic.Dot(vectors[0], vectors[1]) > 0.999 {
		return errors.New("two different images gave the same vector")
	}
	_, err = engine.EmbedQuery(ctx, "gkill")
	return err
}

// verificationImage は、確かめるための絵（赤い丸か、青と白の縞）を作る。
func verificationImage(isCircle bool, width int, height int) ([]byte, error) {
	picture := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			c := color.RGBA{255, 255, 255, 255}
			dx, dy := x-width/2, y-height/2
			switch {
			case isCircle && dx*dx+dy*dy < height*height/9:
				c = color.RGBA{220, 20, 20, 255}
			case !isCircle && (x/16)%2 == 0:
				c = color.RGBA{20, 40, 200, 255}
			}
			picture.SetRGBA(x, y, c)
		}
	}
	buffer := bytes.Buffer{}
	err := jpeg.Encode(&buffer, picture, nil)
	return buffer.Bytes(), err
}
