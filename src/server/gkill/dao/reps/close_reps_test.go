package reps

// rep を閉じる処理が、並列処理の枠（threads.Go）を使わないことの確認（ADR-0206）。
//
// キャッシュ rep の Close は、共有のロックを取ったまま下の rep を閉じる。そこで枠を待つと、枠を持ってそのロックを待つ検索と
// 互いに待ち合い、枠の待ち時間の上限（30秒）まで、全部の利用者の検索が止まる。

import (
	"context"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

// closeRecorder は、閉じた順番を記録するだけの rep。
type closeRecorder struct {
	name   string
	err    error
	closed *[]string
}

func (c closeRecorder) Close(context.Context) error {
	*c.closed = append(*c.closed, c.name)
	return c.err
}

func TestCloseAllRepsClosesEveryRepInOrder(t *testing.T) {
	errFirst, errThird := errors.New("first"), errors.New("third")
	closed := []string{}
	// 呼び出し元が待つのをやめていても、開いたままの DB を残さない
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	err := closeAllReps(ctx, []closeRecorder{{"a", errFirst, &closed}, {"b", nil, &closed}, {"c", errThird, &closed}})
	if !slices.Equal(closed, []string{"a", "b", "c"}) {
		t.Errorf("閉じた rep = %v, want 全部を先頭から順に", closed)
	}
	if !errors.Is(err, errFirst) || !errors.Is(err, errThird) {
		t.Errorf("エラー = %v, want 失敗した2つの両方", err)
	}
	if err := closeAllReps(t.Context(), []closeRecorder{{"a", nil, &closed}}); err != nil {
		t.Errorf("全部閉じられたのにエラー = %v", err)
	}
}

// 枠が1つも空いていなくても、MiReKyou のキャッシュ rep を閉じ終えること。
func TestMiReKyouCachedCloseDoesNotWaitForPoolSlot(t *testing.T) {
	impl := newCachedMiReKyouForPoolTest(t, t.Context(), &stubMiReKyouRep{}, &stubMiReKyouRep{})
	fillThreadPoolLeavingOneSlot(t, t.Context())
	release, err := threads.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	defer cancel()
	if err := impl.Close(ctx); err != nil {
		t.Errorf("閉じるときに並列処理の枠を待っている: %v", err)
	}
}

// 新しく足した rep の Close も、並列処理の枠を使わないこと。
func TestCloseDoesNotUseThreadPool(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	usesPool := func(body ast.Node) bool {
		found := false
		ast.Inspect(body, func(node ast.Node) bool {
			switch node := node.(type) {
			case *ast.SelectorExpr:
				if pkg, ok := node.X.(*ast.Ident); ok && pkg.Name == "threads" {
					found = true
				}
			case *ast.Ident:
				found = found || node.Name == "goForRep"
			}
			return !found
		})
		return found
	}
	aggregates := 0
	hasHelper := false
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			isClose := fn.Recv != nil && fn.Name.Name == "Close"
			isHelper := fn.Recv == nil && fn.Name.Name == "closeAllReps"
			if !isClose && !isHelper {
				continue
			}
			hasHelper = hasHelper || isHelper
			if isClose && strings.HasSuffix(path, "repositories.go") {
				aggregates++
			}
			if usesPool(fn.Body) {
				t.Errorf("%s の %s が並列処理の枠を使っている", path, fn.Name.Name)
			}
		}
	}
	// 集約15個と GkillRepositories（コード由来）。スキャンの対象が減って、何も確かめずに成功するのを防ぐ
	if aggregates < 16 || !hasHelper {
		t.Errorf("まとめ役の Close が %d 個しか見つからない（closeAllReps = %v）", aggregates, hasHelper)
	}
}
