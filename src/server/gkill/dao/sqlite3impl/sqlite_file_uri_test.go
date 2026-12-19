package sqlite3impl

// sqlite_file_uri_test.go は、DB のパスを SQLite の file: URI へ埋めるときに SQLiteFileURI を通すことを確かめる。
//
// modernc の driver は "file:" で始まる DSN を URI として開く。"file:" + パスの連結のままだと、パスに `#` があれば
// SQLite はそこから先を捨て、エラーを出さずに切り詰めた別のパスの DB を開く（無ければ作る）。`%41` のような
// `%` + 16進2桁は文字にデコードされて別のパスになり、開けない。パスにはホーム（Windows では C:\Users\〈ユーザー名〉）と
// 利用者 ID が入り、Windows のユーザー名には `#` と `%` が使える。メモリ DB の名前（gkill_memory_db_<利用者ID>）でも、
// `#` から先が捨てられると別の利用者と同じ DB を共有する。

import (
	"context"
	"database/sql"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// uriSpecialDirNames はパスに入ると URI の解釈が変わる名前（と、変わらないことを確かめる名前）。すべて合成値。
func uriSpecialDirNames() []string {
	names := []string{"has#hash", "has%41pct", "has%25pct", "has%zzpct", "a#b%41c", "has space", "has&amp", "テスト"}
	if runtime.GOOS != "windows" {
		// Windows のファイル名には `?` を使えない
		names = append(names, "has?question")
	}
	return names
}

func TestSQLiteFileURIEscapesOnlyURISpecialChars(t *testing.T) {
	cases := map[string]string{
		`C:\Users\testuser\gkill\configs\account.db`: `file:C:\Users\testuser\gkill\configs\account.db`,
		"/home/testuser/gkill/x.db":                  "file:/home/testuser/gkill/x.db",
		"a#b":                                        "file:a%23b",
		"a%41b":                                      "file:a%2541b",
		"a?b":                                        "file:a%3Fb",
		"a%23b":                                      "file:a%2523b", // エスケープした結果を二重にエスケープしない（% は1回だけ）
		"a b&c;テスト":                                  "file:a b&c;テスト",
	}
	for in, want := range cases {
		if got := SQLiteFileURI(in); got != want {
			t.Errorf("SQLiteFileURI(%q) = %q, want %q", in, got, want)
		}
	}
}

// TestSQLiteFileURIOpensExactPath は、特殊文字を含むパスで rep の DB（データ用 DSN）と設定 DB（設定用 DSN）を開いたとき、
// ちょうどそのパスにファイルができ、ほかの場所に何も作らず、開き直して同じ中身が読めることを見る。
func TestSQLiteFileURIOpensExactPath(t *testing.T) {
	ctx := context.Background()
	for _, name := range uriSpecialDirNames() {
		t.Run(name, func(t *testing.T) {
			// SQLite がファイルを開いたままだと Windows で t.TempDir() の自動削除が失敗するので、自前で作って後片付けは best-effort にする
			root, err := os.MkdirTemp("", "gkill_sqlite_file_uri_test_*")
			if err != nil {
				t.Fatalf("MkdirTemp failed: %v", err)
			}
			t.Cleanup(func() { _ = os.RemoveAll(root) })
			dir := filepath.Join(root, name)
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatalf("MkdirAll failed: %v", err)
			}

			repPath := filepath.Join(dir, "Kmemo.db")
			db, err := CreateSQLiteDBConnection(ctx, repPath)
			if err != nil {
				t.Fatalf("CreateSQLiteDBConnection failed: %v", err)
			}
			if _, err := db.ExecContext(ctx, `CREATE TABLE T (V TEXT); INSERT INTO T VALUES ('rep')`); err != nil {
				db.Close()
				t.Fatalf("write to rep db failed: %v", err)
			}
			db.Close()

			configPath := filepath.Join(dir, "account.db")
			configDB, err := sql.Open("sqlite", SQLiteFileURI(configPath)+ConfigDBDSNParams)
			if err != nil {
				t.Fatalf("open config db failed: %v", err)
			}
			if _, err := configDB.ExecContext(ctx, `CREATE TABLE T (V TEXT); INSERT INTO T VALUES ('config')`); err != nil {
				configDB.Close()
				t.Fatalf("write to config db failed: %v", err)
			}
			configDB.Close()

			for path, want := range map[string]string{repPath: "rep", configPath: "config"} {
				if _, err := os.Stat(path); err != nil {
					t.Errorf("%s にファイルができていない: %v", path, err)
					continue
				}
				// 既にあるファイルだけを開く経路（読むだけの rep と同じ）で、同じ中身が読めること
				reopened, err := GetSQLiteDBConnection(ctx, path)
				if err != nil {
					t.Errorf("GetSQLiteDBConnection(%s) failed: %v", path, err)
					continue
				}
				var got string
				if err := reopened.QueryRowContext(ctx, `SELECT V FROM T`).Scan(&got); err != nil || got != want {
					t.Errorf("開き直した %s の中身 = %q, %v; want %q", path, got, err, want)
				}
				reopened.Close()
			}

			// 切り詰めたパスに別の DB を作っていないこと（`#` だと root 直下に "has" のようなファイルができていた）
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatalf("ReadDir failed: %v", err)
			}
			if len(entries) != 1 || entries[0].Name() != name {
				names := []string{}
				for _, e := range entries {
					names = append(names, e.Name())
				}
				t.Errorf("%s の直下 = %v, want [%s] だけ", root, names, name)
			}
		})
	}
}

// TestSQLiteFileURIKeepsMemoryDBsApart は、名前に `#` を含むメモリ DB（共有キャッシュ）が、
// `#` から先だけが違う別の名前の DB と混ざらないことを見る。混ざると別の利用者のキャッシュを読む。
func TestSQLiteFileURIKeepsMemoryDBsApart(t *testing.T) {
	ctx := context.Background()
	open := func(name string) *sql.DB {
		t.Helper()
		db, err := sql.Open("sqlite", SQLiteFileURI(name)+"?mode=memory&cache=shared")
		if err != nil {
			t.Fatalf("open %s failed: %v", name, err)
		}
		db.SetMaxOpenConns(1)
		t.Cleanup(func() { db.Close() })
		return db
	}
	first := open("gkill_memory_db_testuser#a")
	second := open("gkill_memory_db_testuser#b")
	if _, err := first.ExecContext(ctx, `CREATE TABLE T (V TEXT)`); err != nil {
		t.Fatalf("create table failed: %v", err)
	}
	var count int
	if err := second.QueryRowContext(ctx, `SELECT COUNT(*) FROM sqlite_master WHERE name = 'T'`).Scan(&count); err != nil {
		t.Fatalf("query failed: %v", err)
	}
	if count != 0 {
		t.Error("名前の `#` から先だけが違うメモリ DB が同じ DB になっている")
	}
}

// TestNoFileURIConcatenationInSources は本体（src/server/gkill）とプラグイン（src/plugins）の本体のコードをソーススキャンし、
// "file:" で始まる文字列リテラルを + で連結していないこと・fmt.Sprintf の書式に使っていないことを確かめる。
// SQLiteFileURI（プラグインは sdk.SQLiteFileURI）を通さない DSN を新しく書いたときにここで失敗させる。
func TestNoFileURIConcatenationInSources(t *testing.T) {
	roots := []string{
		filepath.Join("..", ".."),                        // src/server/gkill
		filepath.Join("..", "..", "..", "..", "plugins"), // src/plugins（プラグインは独立モジュールだが、ソースは同じリポジトリにある）
	}
	isFileURILiteral := func(expr ast.Expr) bool {
		lit, ok := expr.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return false
		}
		value, err := strconv.Unquote(lit.Value)
		return err == nil && strings.HasPrefix(value, "file:")
	}
	fset := token.NewFileSet()
	scanned := 0
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if d.Name() == "node_modules" || d.Name() == "testdata" {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			// 規則の本体
			if filepath.Base(filepath.Dir(path)) == "sqliteuri" {
				return nil
			}
			f, err := parser.ParseFile(fset, path, nil, 0)
			if err != nil {
				return err
			}
			scanned++
			ast.Inspect(f, func(n ast.Node) bool {
				switch node := n.(type) {
				case *ast.BinaryExpr:
					if node.Op == token.ADD && (isFileURILiteral(node.X) || isFileURILiteral(node.Y)) {
						t.Errorf("%s: \"file:\" + パスの連結で DSN を組んでいる（SQLiteFileURI / sdk.SQLiteFileURI を通すこと）", fset.Position(node.Pos()))
					}
				case *ast.CallExpr:
					sel, ok := node.Fun.(*ast.SelectorExpr)
					if !ok || len(node.Args) == 0 {
						return true
					}
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "fmt" && strings.HasSuffix(sel.Sel.Name, "printf") && isFileURILiteral(node.Args[0]) {
						t.Errorf("%s: fmt.%s の書式で \"file:\" の DSN を組んでいる（SQLiteFileURI / sdk.SQLiteFileURI を通すこと）", fset.Position(node.Pos()), sel.Sel.Name)
					}
				}
				return true
			})
			return nil
		})
		if err != nil {
			t.Fatalf("WalkDir %s failed: %v", root, err)
		}
	}
	// 本体とプラグインの両方を読めていること（作業ディレクトリがずれて0本で通るのを防ぐ）
	if scanned < 100 {
		t.Fatalf("スキャンしたファイルが %d 本しかない（作業ディレクトリが dao/sqlite3impl ではない）", scanned)
	}
}
