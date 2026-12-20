package external_tools

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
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

// findLlamaServer は、モデルと一緒に入れたプログラムを探し、無ければ PATH（Termux のパッケージ）を見る。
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

// EngineConfig は、このモデルを動かす設定を返す。withImages なら画像の部品も読む（メモリが 500MB ほど増える）。
func (m SemanticImageModel) EngineConfig(threads int, withImages bool) semantic_engine.Config {
	config := semantic_engine.Config{Program: m.Program, Model: filepath.Join(m.Dir, semanticImageModelFile), Threads: threads}
	if withImages {
		config.Projector = filepath.Join(m.Dir, semanticImageProjectorFile)
	}
	if gkill_options.SemanticGPULayers > 0 {
		// 一緒に入れたプログラムは CPU だけで動くバージョンなので、利用者が PATH に入れた GPU 対応のものを使う
		if program, ok := findInPath(LlamaServer); ok {
			config.Program, config.GPULayers = program, gkill_options.SemanticGPULayers
		}
	}
	return config
}

// verifySemanticImageModel は、画像のベクトルを計算できるかを確かめる。違う画像から違うベクトルができることまで見る
// （渡し方が合っていないと、画像を無視した同じベクトルが成功として返る）。
func verifySemanticImageModel(ctx context.Context, dir string) (err error) {
	program, ok := findLlamaServer(dir)
	if !ok {
		return fmt.Errorf("%s was not found", LlamaServer)
	}
	model := SemanticImageModel{Dir: dir, Program: program}
	engine, err := semantic_engine.Start(ctx, semantic_engine.Config{
		Program: program, Model: filepath.Join(model.Dir, semanticImageModelFile),
		Projector: filepath.Join(model.Dir, semanticImageProjectorFile), Threads: max(1, runtime.NumCPU()/2),
	})
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, engine.Close()) }()
	vectors := [][]float32{}
	for _, isCircle := range []bool{true, false} {
		content, err := verificationImage(isCircle)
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
func verificationImage(isCircle bool) ([]byte, error) {
	const size = 256
	picture := image.NewRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			c := color.RGBA{255, 255, 255, 255}
			dx, dy := x-size/2, y-size/2
			switch {
			case isCircle && dx*dx+dy*dy < size*size/9:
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
