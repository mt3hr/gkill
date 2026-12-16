package external_tools

import (
	"os"
	"path/filepath"
)

// PackageSemantic は意味検索のモデルの置き場所の名前（$GKILL_HOME/tools/semantic）。
const PackageSemantic = "semantic"

// SemanticModel は見つかった意味検索のモデル。
type SemanticModel struct {
	// Dir はモデルのファイルが入っているフォルダー
	Dir string
	// Version はモデルの版。版が違うモデルの作ったベクトルどうしは比べられないので、
	// ベクトルのキャッシュはこの値と一緒に保存する
	Version string
}

// LookupSemanticModel は意味検索のモデルを探す。fileNames が全部揃っていなければ false。
//
// ffmpeg と同じ目印（installed.json）の指すフォルダーだけを見る。PATH にあたるものは無い。
// 使うたびに探すので、入れた後に gkill を起動し直さなくてよい。
func LookupSemanticModel(fileNames []string) (SemanticModel, bool) {
	packageDir := filepath.Join(ToolsDir(), PackageSemantic)
	record, err := readInstallRecord(packageDir)
	if err != nil || record.Source != SourceGkill || record.Version == "" || !isPlainFileName(record.Dir) {
		return SemanticModel{}, false
	}
	dir := filepath.Join(packageDir, record.Dir)
	for _, fileName := range fileNames {
		if info, err := os.Stat(filepath.Join(dir, fileName)); err != nil || !info.Mode().IsRegular() {
			return SemanticModel{}, false
		}
	}
	return SemanticModel{Dir: dir, Version: record.Version}, true
}
