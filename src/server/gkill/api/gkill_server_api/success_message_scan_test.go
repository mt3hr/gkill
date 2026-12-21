package gkill_server_api

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestSuccessMessagesDoNotUseFailureTexts は、成功の通知（message.GkillMessage）に
// 失敗の文言（FAILED_ で始まるキー）を入れていないことを、ソースを読んで確かめる。
//
// 共有リンクの作成が成功したのに「共有情報追加後取得に失敗しました」と出ていた。
// 隣の失敗の分岐からコピーして直し忘れても、コンパイルも通り、処理も成功するので気づけない。
func TestSuccessMessagesDoNotUseFailureTexts(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("Glob failed: %v", err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		parsed, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		ast.Inspect(parsed, func(node ast.Node) bool {
			literal, ok := node.(*ast.CompositeLit)
			if !ok || !isSelectorNamed(literal.Type, "GkillMessage") {
				return true
			}
			checked++
			ast.Inspect(literal, func(inner ast.Node) bool {
				basic, ok := inner.(*ast.BasicLit)
				if !ok || basic.Kind != token.STRING {
					return true
				}
				if text, err := strconv.Unquote(basic.Value); err == nil && strings.HasPrefix(text, "FAILED_") {
					t.Errorf("%s: 成功の通知に失敗の文言 %s を使っている", fset.Position(basic.Pos()), text)
				}
				return true
			})
			return false
		})
	}
	// 名前の変更などでスキャンが何も見つけなくなったら、成功ではなく失敗にする
	if checked < 50 {
		t.Errorf("調べた成功の通知が %d 個しか無い（スキャンが壊れている）", checked)
	}
}

func isSelectorNamed(expr ast.Expr, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	return ok && selector.Sel.Name == name
}
