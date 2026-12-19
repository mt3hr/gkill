package sqlite3impl

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestMetaInfoInsertsTolerateConcurrentWriters は、dao 配下で GKILL_META_INFO へ行を書く SQL が
// すべて衝突時の扱い（ON CONFLICT / INSERT OR ...）を持つことをソーススキャンで確かめる。
//
// 各 DAO のコンストラクタは「バージョンの行を読む → 無ければ書く」の順で、同じ新規の DB を別の接続が同時に開くと
// どちらも「無い」と読んで書きに来る。衝突時の扱いがない INSERT だと後から来た側が UNIQUE 違反で失敗し、
// 新規のホームでは起動中のサーバが、起動を待つ setup と競合して失敗したまま起動しなかった（ADR-0225）。
// 振る舞いは server_config の TestNewServerConfigDAOToleratesSchemaVersionRowWrittenConcurrently が確かめる。
// コンストラクタは DAO ごとにコピーされているので、新しい DAO が衝突時の扱いがない INSERT を書いたらここで失敗させる。
func TestMetaInfoInsertsTolerateConcurrentWriters(t *testing.T) {
	fset := token.NewFileSet()
	found := map[string]int{}
	violations := []string{}
	err := filepath.WalkDir("..", func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			literal, ok := node.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				return true
			}
			value, err := strconv.Unquote(literal.Value)
			if err != nil {
				return true
			}
			normalized := strings.ToUpper(strings.Join(strings.Fields(value), " "))
			if !strings.Contains(normalized, "INSERT ") || !strings.Contains(normalized, "GKILL_META_INFO") {
				return true
			}
			found[filepath.ToSlash(path)]++
			if !strings.Contains(normalized, "ON CONFLICT") && !strings.Contains(normalized, "INSERT OR ") {
				violations = append(violations, fset.Position(literal.Pos()).String())
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatalf("failed to walk dao: %v", err)
	}
	// スキャンで1件も見つからない状態になっていないこと（ディレクトリの移動で何も見ずに通るのを防ぐ）。事故の起きた DAO は必ず見ている
	if found["../server_config/server_config_dao_sqlite3_impl.go"] == 0 {
		t.Fatalf("server_config のバージョンの行の INSERT が見つからない（スキャンが正しく働いていない）。見つかったファイル: %d", len(found))
	}
	for _, violation := range violations {
		t.Errorf("%s: GKILL_META_INFO への INSERT に ON CONFLICT が無い（同じ新規の DB を同時に開いた別の接続と競合すると UNIQUE 違反で失敗する）", violation)
	}
}
