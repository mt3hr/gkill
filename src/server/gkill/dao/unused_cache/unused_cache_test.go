package unused_cache

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// day0 はテストの1日目です。日付は time.Now ではなく Options.Now だけで進めます。
var day0 = time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)

func dayAfter(days int) time.Time { return day0.AddDate(0, 0, days) }

func isTestCacheName(name string) bool { return strings.HasSuffix(name, ".cache") }

// fakeSource は、元データの有無をテストから切り替えるためのものです。
type fakeSource struct {
	states map[string]State
	err    error
	calls  int
	// onCall は、判定の回数ごとに状態を変えたいときに使います。
	onCall func(call int)
}

func (f *fakeSource) judge(_ context.Context, _ []string) (func(string) State, error) {
	f.calls++
	if f.onCall != nil {
		f.onCall(f.calls)
	}
	if f.err != nil {
		return nil, f.err
	}
	return func(name string) State { return f.states[name] }, nil
}

func fileTarget(dir string, source *fakeSource) Target {
	return Target{Dir: dir, IsTarget: isTestCacheName, Judge: source.judge}
}

func writeTestFile(t *testing.T, path string, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), os.ModePerm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func mustSweep(t *testing.T, target Target, now time.Time) Result {
	t.Helper()
	result, err := Sweep(t.Context(), target, Options{Now: now})
	if err != nil {
		t.Fatalf("Sweep: %v", err)
	}
	return result
}

func TestSweepKeepsUntilGraceDaysPass(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "gone.cache"), "12345")
	writeTestFile(t, filepath.Join(dir, "used.cache"), "1")
	source := &fakeSource{states: map[string]State{"gone.cache": Unused, "used.cache": InUse}}
	target := fileTarget(dir, source)

	if got := mustSweep(t, target, day0); got.NewlyUnused != 1 || got.InUse != 1 || got.Deleted != 0 || got.Checked != 2 {
		t.Fatalf("初めて未使用になった日 = %+v", got)
	}
	if got := mustSweep(t, target, dayAfter(29)); got.Waiting != 1 || got.Deleted != 0 {
		t.Fatalf("29日目 = %+v", got)
	}
	if !exists(filepath.Join(dir, "gone.cache")) {
		t.Fatal("29日目に消えている")
	}
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 1 || got.DeletedBytes != 5 {
		t.Fatalf("30日目 = %+v", got)
	}
	if exists(filepath.Join(dir, "gone.cache")) || !exists(filepath.Join(dir, "used.cache")) {
		t.Fatal("30日目に、未使用のものだけが消えていない")
	}
}

func TestSweepRestartsGraceAfterRestored(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cache")
	writeTestFile(t, path, "1")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)

	mustSweep(t, target, day0)
	source.states["a.cache"] = InUse
	if got := mustSweep(t, target, dayAfter(20)); got.Restored != 1 {
		t.Fatalf("戻った日 = %+v", got)
	}
	source.states["a.cache"] = Unused
	if got := mustSweep(t, target, dayAfter(40)); got.NewlyUnused != 1 || got.Deleted != 0 {
		t.Fatalf("再び未使用になった日 = %+v", got)
	}
	if got := mustSweep(t, target, dayAfter(69)); got.Waiting != 1 {
		t.Fatalf("再び未使用になってから29日目 = %+v", got)
	}
	if got := mustSweep(t, target, dayAfter(70)); got.Deleted != 1 || exists(path) {
		t.Fatalf("再び未使用になってから30日目 = %+v", got)
	}
}

func TestSweepDoesNothingWhenIndeterminate(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cache")
	writeTestFile(t, path, "1")
	source := &fakeSource{states: map[string]State{}}
	target := fileTarget(dir, source)

	// 判定不能の間は、日付が付かない
	if got := mustSweep(t, target, day0); got.Indeterminate != 1 || got.NewlyUnused != 0 {
		t.Fatalf("判定不能 = %+v", got)
	}
	source.states["a.cache"] = Unused
	if got := mustSweep(t, target, dayAfter(40)); got.NewlyUnused != 1 || got.Deleted != 0 {
		t.Fatalf("判定不能だった日から数えている = %+v", got)
	}

	// 期限を過ぎていても、判定不能なら消さない。付いていた日付は残る
	source.states["a.cache"] = Indeterminate
	if got := mustSweep(t, target, dayAfter(100)); got.Indeterminate != 1 || !exists(path) {
		t.Fatalf("判定不能なのに消えた = %+v", got)
	}

	// 列挙そのものの失敗でも同じ
	source.err = errors.New("drive is not ready")
	if got, err := Sweep(t.Context(), target, Options{Now: dayAfter(101)}); err == nil || got.Indeterminate != 1 || !exists(path) {
		t.Fatalf("列挙の失敗 = %+v, %v", got, err)
	}
	source.err = nil
	source.states["a.cache"] = Unused
	if got := mustSweep(t, target, dayAfter(102)); got.Deleted != 1 {
		t.Fatalf("判定できるようになった後 = %+v", got)
	}
}

func TestSweepStopsWhenCanceled(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.cache"), "1")
	ctx, cancel := context.WithCancel(t.Context())
	source := &fakeSource{states: map[string]State{"a.cache": Unused}, onCall: func(int) { cancel() }}
	got, err := Sweep(ctx, fileTarget(dir, source), Options{Now: day0})
	if !errors.Is(err, context.Canceled) || got.NewlyUnused != 0 {
		t.Fatalf("途中で止めた列挙の結果を使っている = %+v, %v", got, err)
	}
	if exists(filepath.Join(dir, ledgerFileName)) {
		t.Fatal("途中で止めたのに管理ファイルを書いている")
	}
}

func TestSweepJudgesAgainJustBeforeDelete(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cache")
	writeTestFile(t, path, "1")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)
	mustSweep(t, target, day0)

	source.calls = 0
	source.onCall = func(call int) {
		if call == 2 {
			source.states["a.cache"] = InUse // 1回目の判定の後に、元データが戻った
		}
	}
	if got := mustSweep(t, target, dayAfter(30)); got.Restored != 1 || got.Deleted != 0 || !exists(path) {
		t.Fatalf("戻った元データのキャッシュを消した = %+v", got)
	}
}

func TestSweepKeepsEntryRewrittenAfterStart(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cache")
	writeTestFile(t, path, "1")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)
	mustSweep(t, target, day0)

	source.onCall = func(int) {
		future := time.Now().Add(time.Hour)
		if err := os.Chtimes(path, future, future); err != nil {
			t.Error(err)
		}
	}
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 0 || got.Waiting != 1 || !exists(path) {
		t.Fatalf("判定の間に作り直されたキャッシュを消した = %+v", got)
	}
}

func TestSweepDryRunWritesNothing(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.cache"), "123")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)

	if got, err := Sweep(t.Context(), target, Options{Now: day0, DryRun: true}); err != nil || got.NewlyUnused != 1 {
		t.Fatalf("dry run = %+v, %v", got, err)
	}
	if exists(filepath.Join(dir, ledgerFileName)) {
		t.Fatal("dry run なのに管理ファイルを書いた")
	}
	mustSweep(t, target, day0)
	if got, err := Sweep(t.Context(), target, Options{Now: dayAfter(30), DryRun: true}); err != nil || got.Deleted != 1 || got.DeletedBytes != 3 {
		t.Fatalf("期限後の dry run = %+v, %v", got, err)
	}
	if !exists(filepath.Join(dir, "a.cache")) {
		t.Fatal("dry run なのに消した")
	}
}

func TestSweepSkipsWhenCheckedToday(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.cache"), "1")
	source := &fakeSource{states: map[string]State{"a.cache": InUse}}
	target := fileTarget(dir, source)
	mustSweep(t, target, day0)
	source.calls = 0

	if got, err := Sweep(t.Context(), target, Options{Now: day0, SkipIfCheckedToday: true}); err != nil || got.SkippedDirs != 1 || source.calls != 0 {
		t.Fatalf("同じ日 = %+v, %v, calls = %d", got, err, source.calls)
	}
	if got, err := Sweep(t.Context(), target, Options{Now: dayAfter(1), SkipIfCheckedToday: true}); err != nil || got.Checked != 1 {
		t.Fatalf("次の日 = %+v, %v", got, err)
	}
}

func TestSweepRestartsGraceWhenLedgerIsBroken(t *testing.T) {
	for name, breakLedger := range map[string]func(data []byte) []byte{
		"空":        func([]byte) []byte { return nil },
		"途中で切れている": func(data []byte) []byte { return data[:len(data)-5] },
		"日付が書き換わっている": func(data []byte) []byte {
			return []byte(strings.Replace(string(data), `"a.cache":2`, `"a.cache":1`, 1))
		},
		"別の形式": func([]byte) []byte { return []byte("{}\n{}") },
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeTestFile(t, filepath.Join(dir, "a.cache"), "1")
			source := &fakeSource{states: map[string]State{"a.cache": Unused}}
			target := fileTarget(dir, source)
			mustSweep(t, target, day0)

			ledgerPath := filepath.Join(dir, ledgerFileName)
			data, err := os.ReadFile(ledgerPath)
			if err != nil {
				t.Fatal(err)
			}
			broken := breakLedger(data)
			if string(broken) == string(data) {
				t.Fatal("管理ファイルを壊せていない")
			}
			if err := os.WriteFile(ledgerPath, broken, 0o644); err != nil {
				t.Fatal(err)
			}
			if got := mustSweep(t, target, dayAfter(40)); got.NewlyUnused != 1 || got.Deleted != 0 {
				t.Fatalf("壊れた記録で消した = %+v", got)
			}
			if got := mustSweep(t, target, dayAfter(70)); got.Deleted != 1 {
				t.Fatalf("作り直した記録が使われていない = %+v", got)
			}
		})
	}
}

func TestSweepResetsFutureDay(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "a.cache"), "1")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)
	mustSweep(t, target, dayAfter(3650)) // 時計が10年進んでいた
	mustSweep(t, target, day0)
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 1 {
		t.Fatalf("未来の日付のせいで消えない = %+v", got)
	}
}

func TestSweepIgnoresUnknownNamesAndLinks(t *testing.T) {
	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, "keep.txt"), "original")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "note.txt"), "利用者が置いたファイル")
	makeDirLink(t, outside, filepath.Join(dir, "link.cache"))

	for _, isFolder := range []bool{false, true} {
		source := &fakeSource{states: map[string]State{"note.txt": Unused, "link.cache": Unused}}
		target := fileTarget(dir, source)
		target.IsFolder = isFolder
		mustSweep(t, target, day0)
		if got := mustSweep(t, target, dayAfter(60)); got.Checked != 0 || got.Ignored != 2 || got.Deleted != 0 {
			t.Fatalf("isFolder = %v: %+v", isFolder, got)
		}
	}
	if !exists(filepath.Join(dir, "note.txt")) || !exists(filepath.Join(dir, "link.cache")) || !exists(filepath.Join(outside, "keep.txt")) {
		t.Fatal("触ってはいけないものが消えた")
	}
}

func TestSweepDoesNotFollowLinkInsideFolder(t *testing.T) {
	outside := t.TempDir()
	writeTestFile(t, filepath.Join(outside, "keep.txt"), "original")
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "zip.cache", "sub", "page.txt"), "1234")
	makeDirLink(t, outside, filepath.Join(dir, "zip.cache", "link"))
	source := &fakeSource{states: map[string]State{"zip.cache": Unused}}
	target := fileTarget(dir, source)
	target.IsFolder = true

	mustSweep(t, target, day0)
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 1 || got.Failed != 0 || got.DeletedBytes != 4 {
		t.Fatalf("フォルダの削除 = %+v", got)
	}
	if exists(filepath.Join(dir, "zip.cache")) || exists(filepath.Join(dir, removingPrefix+"zip.cache")) {
		t.Fatal("フォルダが残っている")
	}
	if !exists(filepath.Join(outside, "keep.txt")) {
		t.Fatal("リンクの先のファイルまで消えた")
	}
}

func TestSweepAcceptsLinkedCacheDir(t *testing.T) {
	realDir := t.TempDir()
	writeTestFile(t, filepath.Join(realDir, "a.cache"), "1")
	link := filepath.Join(t.TempDir(), "linked")
	makeDirLink(t, realDir, link)
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(link, source)
	mustSweep(t, target, day0)
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 1 || exists(filepath.Join(realDir, "a.cache")) {
		t.Fatalf("別のドライブへ移したキャッシュ = %+v", got)
	}
}

func TestSweepRetriesFailedDelete(t *testing.T) {
	if runtime.GOOS != "windows" {
		t.Skip("開いているファイルを消せないのは Windows だけ")
	}
	dir := t.TempDir()
	page := filepath.Join(dir, "zip.cache", "page.txt")
	writeTestFile(t, page, "1")
	source := &fakeSource{states: map[string]State{"zip.cache": Unused}}
	target := fileTarget(dir, source)
	target.IsFolder = true
	mustSweep(t, target, day0)

	opened, err := os.Open(page)
	if err != nil {
		t.Fatal(err)
	}
	got := mustSweep(t, target, dayAfter(30))
	if closeErr := opened.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if got.Failed != 1 || got.Deleted != 0 || !exists(page) {
		t.Fatalf("配信中のフォルダ = %+v", got)
	}
	if got := mustSweep(t, target, dayAfter(31)); got.Deleted != 1 {
		t.Fatalf("次の実行 = %+v", got)
	}
}

func TestSweepCleansUpInterruptedDelete(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, removingPrefix+"zip.cache", "page.txt"), "1")
	writeTestFile(t, filepath.Join(dir, ledgerTmpPrefix+".1"), "書きかけ")
	source := &fakeSource{}
	target := fileTarget(dir, source)
	target.IsFolder = true
	mustSweep(t, target, day0)
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != ledgerFileName {
		t.Fatalf("前の実行の残りが片付いていない: %v", entries)
	}
}

func TestSweepRecursiveRemovesEmptyParents(t *testing.T) {
	dir := t.TempDir()
	writeTestFile(t, filepath.Join(dir, "C", "old", "deep", "a.cache"), "1")
	writeTestFile(t, filepath.Join(dir, "C", "new", "b.cache"), "1")
	source := &fakeSource{states: map[string]State{"C/old/deep/a.cache": Unused, "C/new/b.cache": InUse}}
	target := fileTarget(dir, source)
	target.Recursive = true
	target.RemoveDirWhenEmpty = true
	mustSweep(t, target, day0)
	if got := mustSweep(t, target, dayAfter(30)); got.Deleted != 1 || got.InUse != 1 {
		t.Fatalf("階層のあるキャッシュ = %+v", got)
	}
	if exists(filepath.Join(dir, "C", "old")) || !exists(filepath.Join(dir, "C", "new", "b.cache")) {
		t.Fatal("空になったフォルダが残ったか、使用中のものが消えた")
	}

	source.states["C/new/b.cache"] = Unused
	mustSweep(t, target, dayAfter(31))
	mustSweep(t, target, dayAfter(61))
	if exists(dir) {
		t.Fatal("空になったキャッシュフォルダが残っている")
	}
}

func TestSweepForgetsNamesThatNoLongerExist(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.cache")
	writeTestFile(t, path, "1")
	source := &fakeSource{states: map[string]State{"a.cache": Unused}}
	target := fileTarget(dir, source)
	mustSweep(t, target, day0)

	// clear_cache の後に同じ名前で作り直されたものは、日付を引き継がない
	if err := os.RemoveAll(dir); err != nil {
		t.Fatal(err)
	}
	if got := mustSweep(t, target, dayAfter(1)); got != (Result{}) {
		t.Fatalf("フォルダが無いとき = %+v", got)
	}
	writeTestFile(t, path, "1")
	if got := mustSweep(t, target, dayAfter(40)); got.NewlyUnused != 1 || got.Deleted != 0 {
		t.Fatalf("clear_cache の前の日付を引き継いでいる = %+v", got)
	}

	// ファイルだけが消えたときも、記録から除かれる
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	mustSweep(t, target, dayAfter(41))
	data, err := os.ReadFile(filepath.Join(dir, ledgerFileName))
	if err != nil || strings.Contains(string(data), "a.cache") {
		t.Fatalf("無くなった名前が記録に残っている: %s, %v", data, err)
	}
}

func TestLockIsExclusive(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "caches")
	unlock, err := Lock(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Lock(dir); !errors.Is(err, ErrLocked) {
		t.Fatalf("2つ目のロック = %v; want ErrLocked", err)
	}
	unlock()
	again, err := Lock(dir)
	if err != nil {
		t.Fatalf("外した後のロック = %v", err)
	}
	again()
}

// 消している途中に、作る側（一時ファイルへ書いて名前を変える）と clear_cache が同時に動いても、使用中のものは消えず、管理ファイルも壊れない。
func TestSweepWhileGenerating(t *testing.T) {
	dir := t.TempDir()
	states := map[string]State{}
	for _, name := range []string{"a", "b", "c", "d"} {
		writeTestFile(t, filepath.Join(dir, name+".old.cache"), "1")
		states[name+".old.cache"] = Unused
		states[name+".new.cache"] = InUse
	}
	target := fileTarget(dir, &fakeSource{states: states})
	mustSweep(t, target, day0)

	wg := &sync.WaitGroup{}
	wg.Go(func() {
		for range 50 {
			for _, name := range []string{"a", "b", "c", "d"} {
				tmp := filepath.Join(dir, name+".tmp")
				if err := os.WriteFile(tmp, []byte("1"), 0o644); err != nil {
					t.Error(err)
				}
				if err := os.Rename(tmp, filepath.Join(dir, name+".new.cache")); err != nil && !errors.Is(err, fs.ErrPermission) {
					t.Error(err)
				}
			}
		}
	})
	for range 20 {
		if _, err := Sweep(t.Context(), target, Options{Now: dayAfter(30)}); err != nil {
			t.Error(err)
		}
	}
	wg.Wait()
	got := mustSweep(t, target, dayAfter(31))
	if got.InUse != 4 || got.Checked != 4 {
		t.Fatalf("終わった後 = %+v", got)
	}
}

// makeDirLink はフォルダへのリンクを作ります。Windows では、権限の要らないジャンクションにします。
func makeDirLink(t *testing.T, target string, link string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput(); err != nil {
			t.Fatalf("mklink: %v %s", err, out)
		}
		return
	}
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
}

func TestResultAddCoversEveryField(t *testing.T) {
	one := Result{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11}
	sum := one
	sum.Add(one)
	if want := (Result{2, 4, 6, 8, 10, 12, 14, 16, 18, 20, 22}); sum != want {
		t.Fatalf("Add = %+v; want %+v", sum, want)
	}
	if attrs := one.LogAttrs(); len(attrs) != 22 || !slices.Contains(attrs, any("deleted_bytes")) {
		t.Fatalf("LogAttrs = %v", attrs)
	}
}
