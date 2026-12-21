package sqlite3impl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestConfigDBOpenKeepsConnections は、設定DBを ConfigDBDSNParams で sql.Open しているファイルが、
// 同じ数だけ KeepConfigDBConnections を呼んでいることをソースで確かめる。
//
// 呼び忘れても動きは変わらず、並行の要求が来るたびに接続を閉じて開き直すだけなので、テストでしか気づけない。
// 数で比べるので、1つのファイルで2つ開くなら2回呼ぶこと。
func TestConfigDBOpenKeepsConnections(t *testing.T) {
	root := filepath.Join("..", "..") // src/server/gkill
	const openMarker = "sqlite3impl.ConfigDBDSNParams)"
	const keepMarker = "sqlite3impl.KeepConfigDBConnections("
	opened := 0
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(content)
		opens := strings.Count(src, openMarker)
		if opens == 0 {
			return nil
		}
		opened += opens
		if keeps := strings.Count(src, keepMarker); keeps != opens {
			t.Errorf("%s: 設定DBを %d 回開いているが KeepConfigDBConnections の呼び出しは %d 回", path, opens, keeps)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("WalkDir %s failed: %v", root, err)
	}
	// 作業ディレクトリがずれて0本で通るのを防ぐ（設定DBの DAO は8つある。コード由来の数）
	if opened < 8 {
		t.Fatalf("設定DBを開く箇所が %d 個しか見つからない（作業ディレクトリが dao/sqlite3impl ではない）", opened)
	}
}
