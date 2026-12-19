package external_tools

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/mt3hr/gkill/src/server/gkill/semantic"
)

// SemanticModel は見つかった意味検索のモデル。
type SemanticModel struct {
	// Dir はモデルのファイルが入っているフォルダー
	Dir string
	// Version はモデルのバージョン。バージョンが違うモデルの作ったベクトルどうしは比べられないので、
	// ベクトルのキャッシュはこの値と一緒に保存する
	Version string
}

// LookupSemanticModel は意味検索のモデルを探す。要るファイルが全部揃っていなければ false。
//
// ffmpeg と同じインストール記録（installed.json）が示すフォルダーだけを見る。PATH にあたるものは無い。
// 使うたびに探すので、入れた後に gkill を起動し直さなくてよい。
func LookupSemanticModel() (SemanticModel, bool) {
	return findSemanticModel(ToolsDir())
}

func findSemanticModel(toolsDir string) (SemanticModel, bool) {
	packageDir := filepath.Join(toolsDir, PackageSemantic)
	record, err := readInstallRecord(packageDir)
	if err != nil || record.Source != SourceGkill || record.Version == "" || !isPlainFileName(record.Dir) {
		return SemanticModel{}, false
	}
	dir := filepath.Join(packageDir, record.Dir)
	for _, fileName := range semantic.FileNames {
		if info, err := os.Stat(filepath.Join(dir, fileName)); err != nil || !info.Mode().IsRegular() {
			return SemanticModel{}, false
		}
	}
	return SemanticModel{Dir: dir, Version: record.Version}, true
}

// verifySemanticModel は、モデルを読み、短い文を1つ計算できるかを確かめる。
func verifySemanticModel(ctx context.Context, dir string) error {
	model, err := semantic.Load(dir)
	if err != nil {
		return err
	}
	_, embedErr := model.EmbedQuery(ctx, "gkill")
	return errors.Join(embedErr, model.Close())
}
