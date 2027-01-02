package reps

import (
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// ロックを持ったまま、同じロックを取るメソッドを呼ばないことの検査。
//
// sync.RWMutex は、書き込みロックを待つ処理があると、新しい読み取りロックを待たせる。読み取りロックを2回取る間に
// 再読込の Close が待ち始めると、どちらも永久に進まない。再読込は initializingMutex を持ったまま待つので、
// その利用者の API も全部返らなくなる。起きる間はごく短く、ふだんのテストでは見つからないので、ソースを調べる。

// lockScanMethod は、メソッド1つの、ロックの操作と、同じレシーバのメソッドの呼び出し。
type lockScanMethod struct {
	name    string
	locks   []lockScanEvent // RLock / Lock
	unlocks []lockScanEvent // defer ではない RUnlock / Unlock
	calls   []lockScanEvent
}

// lockScanEvent の name は、ロックならフィールドの名前、呼び出しならメソッドの名前。
type lockScanEvent struct {
	name string
	pos  token.Pos
	// end は、ロックを defer で放す位置（それを囲む一番内側の関数の終わり）
	end token.Pos
}

// scanLockMethods は、ソースから、型の名前 → メソッドの名前 → ロックの操作と呼び出しを集める。
func scanLockMethods(files []*ast.File) map[string]map[string]*lockScanMethod {
	methods := map[string]map[string]*lockScanMethod{}
	for _, file := range files {
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Recv == nil || len(fn.Recv.List[0].Names) == 0 {
				continue
			}
			recvType := fn.Recv.List[0].Type
			if star, ok := recvType.(*ast.StarExpr); ok {
				recvType = star.X
			}
			typeName, ok := recvType.(*ast.Ident)
			if !ok {
				continue
			}
			receiver := fn.Recv.List[0].Names[0].Name
			method := &lockScanMethod{name: fn.Name.Name}
			deferred := map[*ast.CallExpr]bool{}
			funcLits := []*ast.FuncLit{}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				switch node := node.(type) {
				case *ast.DeferStmt:
					deferred[node.Call] = true
				case *ast.FuncLit:
					funcLits = append(funcLits, node)
				}
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch target := selector.X.(type) {
				case *ast.Ident: // r.Method()
					if target.Name == receiver {
						method.calls = append(method.calls, lockScanEvent{name: selector.Sel.Name, pos: call.Pos()})
					}
				case *ast.SelectorExpr: // r.field.RLock()
					if owner, ok := target.X.(*ast.Ident); !ok || owner.Name != receiver {
						return true
					}
					switch selector.Sel.Name {
					case "RLock", "Lock":
						end := fn.Body.End()
						for _, funcLit := range funcLits { // 外側から順に並んでいる
							if funcLit.Pos() < call.Pos() && call.Pos() < funcLit.End() {
								end = funcLit.End()
							}
						}
						method.locks = append(method.locks, lockScanEvent{target.Sel.Name, call.Pos(), end})
					case "RUnlock", "Unlock":
						if !deferred[call] {
							method.unlocks = append(method.unlocks, lockScanEvent{name: target.Sel.Name, pos: call.Pos()})
						}
					}
				}
				return true
			})
			if methods[typeName.Name] == nil {
				methods[typeName.Name] = map[string]*lockScanMethod{}
			}
			methods[typeName.Name][method.name] = method
		}
	}
	return methods
}

// takesLock は、メソッドが（同じレシーバの別のメソッドを通す場合も含めて）そのフィールドのロックを取るかを返す。
func takesLock(methods map[string]*lockScanMethod, name string, field string, visited map[string]bool) bool {
	method := methods[name]
	if method == nil || visited[name] {
		return false
	}
	visited[name] = true
	return slices.ContainsFunc(method.locks, func(lock lockScanEvent) bool { return lock.name == field }) ||
		slices.ContainsFunc(method.calls, func(call lockScanEvent) bool { return takesLock(methods, call.name, field, visited) })
}

// findNestedLocks は、ロックを持っている間に、同じロックを取るメソッドを呼ぶ箇所を返す。
func findNestedLocks(files []*ast.File) (nested []string, lockingMethods int) {
	for typeName, methods := range scanLockMethods(files) {
		for _, method := range methods {
			if len(method.locks) != 0 {
				lockingMethods++
			}
			for _, lock := range method.locks {
				for _, call := range method.calls {
					released := slices.ContainsFunc(method.unlocks, func(unlock lockScanEvent) bool {
						return unlock.name == lock.name && lock.pos < unlock.pos && unlock.pos < call.pos
					})
					if lock.pos < call.pos && call.pos < lock.end && !released && takesLock(methods, call.name, lock.name, map[string]bool{}) {
						nested = append(nested, typeName+"."+method.name+" → "+call.name+"（"+lock.name+"）")
					}
				}
			}
		}
	}
	slices.Sort(nested)
	return nested, lockingMethods
}

func TestNoMethodTakesSameLockTwice(t *testing.T) {
	paths, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	fileSet := token.NewFileSet()
	files := []*ast.File{}
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fileSet, path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
	}
	nested, lockingMethods := findNestedLocks(files)
	for _, place := range nested {
		t.Errorf("%s: ロックを持ったまま、同じロックを取るメソッドを呼んでいる", place)
	}
	// スキャンの対象が減って、何も確かめずに成功するのを防ぐ
	if lockingMethods < 300 {
		t.Errorf("ロックを取るメソッドが %d 個しか見つからない", lockingMethods)
	}
}

// 検査そのものが、見つけるべき形を見つけ、問題の無い形を見逃すこと。
func TestFindNestedLocks(t *testing.T) {
	const source = `package sample
func (r *rep) name() string { r.m.RLock(); defer r.m.RUnlock(); return "" }
func (r *rep) viaOther() string { return r.name() }
func (r *rep) direct() { r.m.RLock(); defer r.m.RUnlock(); r.name() }
func (r *rep) indirect() { r.m.RLock(); defer r.m.RUnlock(); r.viaOther() }
func (r *rep) before() { r.name(); r.m.RLock(); defer r.m.RUnlock() }
func (r *rep) after() { r.m.RLock(); r.m.RUnlock(); r.name() }
func (r *rep) afterFunc() { func() { r.m.Lock(); defer r.m.Unlock() }(); r.name() }
func (r *rep) otherLock() { r.other.Lock(); defer r.other.Unlock(); r.name() }
`
	file, err := parser.ParseFile(token.NewFileSet(), "sample.go", source, 0)
	if err != nil {
		t.Fatal(err)
	}
	nested, _ := findNestedLocks([]*ast.File{file})
	if want := []string{"rep.direct → name（m）", "rep.indirect → viaOther（m）"}; !slices.Equal(nested, want) {
		t.Errorf("見つけた箇所 = %q, want %q", nested, want)
	}
}

// 読み取りの途中で Close が待ち始めても、rep の名前を読めること。読めないと、読み取りも Close も終わらない。
func TestMiRepNameDoesNotWaitForClose(t *testing.T) {
	ctx := context.Background()
	rep, err := NewMiRepositorySQLite3Impl(ctx, filepath.Join(t.TempDir(), "mi.db"), true)
	if err != nil {
		t.Fatal(err)
	}
	impl := rep.(*miRepositorySQLite3Impl)
	impl.m.RLock()
	closed := make(chan error, 1)
	go func() { closed <- impl.Close(ctx) }()
	// 書き込みロックを待つ処理があると、新しい読み取りロックは取れなくなる
	for deadline := time.Now().Add(10 * time.Second); impl.m.TryRLock(); time.Sleep(time.Millisecond) {
		impl.m.RUnlock()
		if time.Now().After(deadline) {
			t.Fatal("Close がロックを待ち始めない")
		}
	}
	named := make(chan error, 1)
	go func() {
		_, err := impl.GetRepName(ctx)
		named <- err
	}()
	select {
	case err := <-named:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(5 * time.Second):
		t.Error("Close を待っている間、rep の名前を読めない")
	}
	impl.m.RUnlock()
	if err := <-closed; err != nil {
		t.Error(err)
	}
}
