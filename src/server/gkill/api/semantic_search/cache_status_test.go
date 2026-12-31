package semantic_search

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

func TestWorkCountsAndReloads(t *testing.T) {
	dir := t.TempDir()
	state := &userState{dir: dir}
	state.countWork(WorkDocument, Count{All: 5, Pending: 3})
	state.addWork(WorkDocument, 0)
	if work := state.work(WorkDocument); work.Remaining() != 3 || !work.LastDoneAt.IsZero() {
		t.Errorf("0件を足した後 = %+v, want 残り3件のまま", *work)
	}
	state.addWork(WorkDocument, 2)
	first := *state.work(WorkDocument)
	if first.Remaining() != 1 || first.FirstDoneAt.IsZero() || !first.IsRunning(time.Now()) {
		t.Errorf("2件終わった後 = %+v", first)
	}
	// 数えた後に増えたファイルの分まで終わっても、残りはマイナスにならない
	state.addWork(WorkDocument, 2)
	last := *state.work(WorkDocument)
	if last.Remaining() != 0 || !last.FirstDoneAt.Equal(first.FirstDoneAt) {
		t.Errorf("4件終わった後 = %+v", last)
	}

	// 残りが無くなったときは間を空けずに保存するので、別のプロセスからも見える
	reloaded := (&userState{dir: dir}).work(WorkDocument)
	if reloaded.Done != 4 || reloaded.Pending != 3 || reloaded.Total != 5 || !reloaded.LastDoneAt.Equal(last.LastDoneAt) {
		t.Errorf("読み直した進み具合 = %+v, want %+v", *reloaded, last)
	}

	// 数え直すと終わった数は0に戻り、速さと最後に終わった日時は残る
	state.work(WorkDocument).SecondsPerItem = 2
	state.countWork(WorkDocument, Count{All: 9, Pending: 7})
	if work := state.work(WorkDocument); work.Remaining() != 7 || work.Done != 0 || !work.FirstDoneAt.IsZero() || work.SecondsPerItem != 2 || !work.LastDoneAt.Equal(last.LastDoneAt) {
		t.Errorf("数え直した後 = %+v", *work)
	}
}

// 同じファイルの結果が何度届いても、終わった数は1つ。数え直した後は、また数える。
func TestFileWorkCountsEachFileOnce(t *testing.T) {
	state := &userState{dir: t.TempDir()}
	state.countWork(WorkImage, Count{All: 10, Pending: 10})
	state.addFileWork(WorkImage, []string{"a", "b"})
	state.addFileWork(WorkImage, []string{"b"}) // 開けなかった画像を外して、登録し直した
	if got := state.work(WorkImage).Remaining(); got != 8 {
		t.Errorf("残り = %d, want 8", got)
	}
	state.countWork(WorkImage, Count{All: 10, Pending: 8})
	state.addFileWork(WorkImage, []string{"b"})
	if got := state.work(WorkImage).Remaining(); got != 7 {
		t.Errorf("数え直した後の残り = %d, want 7", got)
	}
}

func TestWorkSpeed(t *testing.T) {
	for name, tc := range map[string]struct {
		before float64
		gap    time.Duration
		done   int
		// counted は、数え直してからの時間（0 なら数え直していない）
		counted time.Duration
		want    float64
	}{
		"初めて":          {before: 0, gap: 60 * time.Second, done: 6, want: 10},
		"前の速さからならす":    {before: 20, gap: 60 * time.Second, done: 6, want: 19},
		"止まっていた分は数えない": {before: 20, gap: maxWorkGap + time.Minute, done: 1, want: 20},
		// 始めるときに必ず数え直すので、数え直す前は動いていなかった時間
		"2分止めて再開した":     {before: 2, gap: 2 * time.Minute, counted: 2 * time.Second, done: 1, want: 2},
		"長く止めて再開した":     {before: 20, gap: 24 * time.Hour, counted: 10 * time.Second, done: 1, want: 19},
		"数え直した後に1件終わった": {before: 20, gap: 10 * time.Second, counted: time.Minute, done: 1, want: 19},
	} {
		t.Run(name, func(t *testing.T) {
			state := &userState{dir: t.TempDir()}
			*state.work(WorkImage) = Work{Pending: 100, SecondsPerItem: tc.before, LastDoneAt: time.Now().Add(-tc.gap)}
			if tc.counted != 0 {
				state.work(WorkImage).CountedAt = time.Now().Add(-tc.counted)
			}
			state.addWork(WorkImage, tc.done)
			if got := state.work(WorkImage).SecondsPerItem; math.Abs(got-tc.want) > 0.5 {
				t.Errorf("1件あたり = %v 秒, want およそ %v 秒", got, tc.want)
			}
		})
	}
}

func TestWorkIsRunning(t *testing.T) {
	now := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
	recent, old := now.Add(-runningWindow+time.Second), now.Add(-runningWindow)
	for name, tc := range map[string]struct {
		work Work
		want bool
	}{
		"まだ何もしていない":       {Work{}, false},
		"さっき1件終わった":       {Work{LastDoneAt: recent}, true},
		"1件の途中でデータが増えている": {Work{LastDoneAt: old, LastActiveAt: recent}, true},
		"しばらく動いていない":      {Work{LastDoneAt: old, LastActiveAt: old}, false},
	} {
		if got := tc.work.IsRunning(now); got != tc.want {
			t.Errorf("%s: IsRunning = %v, want %v", name, got, tc.want)
		}
	}
}

// 進み具合のファイルが壊れていても、空から数え直せる（データの作成は止めない）。
func TestWorkStartsEmptyFromBrokenFile(t *testing.T) {
	for name, content := range map[string]string{
		"途中まで": `{"text":{"pending":5,`,
		// 1つ目を読んだ後で失敗しても、読めた分だけを残さない
		"型が違う": `{"document":{"pending":5},"text":{"pending":"5"}}`,
	} {
		state := &userState{dir: t.TempDir()}
		if err := os.WriteFile(filepath.Join(state.dir, statusFileName), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if state.loadWorks(); len(state.works) != 0 {
			t.Errorf("%s: 進み具合 = %v, want 空", name, state.works)
		}
		state.countWork(WorkText, Count{All: 2, Pending: 2})
		if got := (&userState{dir: state.dir}).work(WorkText).Pending; got != 2 {
			t.Errorf("%s: 数え直した後の残り = %d, want 2", name, got)
		}
	}
}

// サーバを動かしたまま clear_cache で消すと、ファイルだけが無くなる。
// 覚えていた進み具合を出し続けると、データが無いのに「残り 0件」（作り終えた）に見える。
func TestWorksAreForgottenWhenCacheIsCleared(t *testing.T) {
	useTempSemanticDirs(t)
	state, err := stateOfUser("testuser")
	if err != nil {
		t.Fatal(err)
	}
	works := func() map[WorkKind]Work {
		t.Helper()
		status, err := StatusOfUser(t.Context(), "testuser")
		if err != nil {
			t.Fatal(err)
		}
		return status.Works
	}
	clearCache := func() {
		t.Helper()
		if err := os.RemoveAll(state.dir); err != nil {
			t.Fatal(err)
		}
	}

	state.countWork(WorkImage, Count{All: 2, Pending: 2})
	state.addFileWork(WorkImage, []string{"a", "b"})
	if got := works(); got[WorkImage].Total != 2 || got[WorkImage].Remaining() != 0 {
		t.Fatalf("作り終えた後 = %+v", got)
	}
	clearCache()
	if got := works(); len(got) != 0 {
		t.Errorf("消した後 = %+v, want 空", got)
	}

	// 作っている途中で消しても、数え直すまでは件数を出さない（全部の数が分からない）
	state.countWork(WorkImage, Count{All: 3, Pending: 3})
	state.addFileWork(WorkImage, []string{"a"})
	clearCache()
	state.addFileWork(WorkImage, []string{"b"})
	if got := works(); len(got) != 0 {
		t.Errorf("途中で消した後 = %+v, want 空", got)
	}

	// 数え直すと、前に終えたファイルも改めて数える
	state.countWork(WorkImage, Count{All: 3, Pending: 3})
	state.addFileWork(WorkImage, []string{"a"})
	if got := works()[WorkImage]; got.Total != 3 || got.Remaining() != 2 {
		t.Errorf("数え直した後 = %+v, want 全部で3件・残り2件", got)
	}
}

// 保存に一度も成功していない環境では、ファイルが無いのは消されたからではない。
func TestWorksAreKeptWhenTheyCannotBeSaved(t *testing.T) {
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	state := &userState{dir: filepath.Join(notDir, "testuser")}
	state.countWork(WorkText, Count{All: 5, Pending: 5})
	state.addWork(WorkText, 2)
	if got := state.work(WorkText); got.Total != 5 || got.Remaining() != 3 {
		t.Errorf("保存できないとき = %+v, want 全部で5件・残り3件", *got)
	}
}

func useTempSemanticDirs(t *testing.T) {
	t.Helper()
	origCacheDir, origToolsDir, origDisable := gkill_options.CacheDir, gkill_options.ToolsDir, gkill_options.DisableSemantic
	t.Cleanup(func() {
		gkill_options.CacheDir, gkill_options.ToolsDir, gkill_options.DisableSemantic = origCacheDir, origToolsDir, origDisable
		ReleaseMemory()
	})
	gkill_options.CacheDir, gkill_options.ToolsDir, gkill_options.DisableSemantic = t.TempDir(), t.TempDir(), false
}

func TestStatusOfUser(t *testing.T) {
	useTempSemanticDirs(t)

	// データがまだ1つも無くても、エラーにしない
	status, err := StatusOfUser(t.Context(), "testuser")
	if err != nil || len(status.Files) != 0 || status.CacheBytes != 0 {
		t.Fatalf("データが無いとき = %+v, %v", status, err)
	}

	state, err := stateOfUser("testuser")
	if err != nil {
		t.Fatal(err)
	}
	records := map[string]fileRecord{"ok": {status: FileStatusOK}, "encrypted": {status: FileStatusEncrypted}}
	for i := range FailedFilesLimit + 1 {
		records[fmt.Sprintf("broken_%03d", i)] = fileRecord{status: FileStatusBroken}
	}
	if err := openTestFileIndex(t, filepath.Join(state.dir, filesFileName)).put(records); err != nil {
		t.Fatal(err)
	}
	state.countWork(WorkAudio, Count{All: 6, Pending: 4})
	endFirst, endSecond := state.beginCounting(WorkAudio), state.beginCounting(WorkAudio)
	endImage := state.beginCounting(WorkImage)
	endFirst()

	status, err = StatusOfUser(t.Context(), "testuser")
	if err != nil {
		t.Fatal(err)
	}
	if !status.IsEnabled || status.Files[FileStatusOK] != 1 || status.Files[FileStatusEncrypted] != 1 || status.Files[FileStatusBroken] != FailedFilesLimit+1 {
		t.Errorf("状態ごとの数 = %v", status.Files)
	}
	// 開けなかったファイルは ID の順に上限まで。パスワード付きなど、もう一度試しても変わらないものは入れない
	if len(status.FailedFiles) != FailedFilesLimit || status.FailedFiles[0] != (FailedFile{ID: "broken_000", Status: FileStatusBroken}) {
		t.Errorf("開けなかったファイル = %d 件・先頭 %+v", len(status.FailedFiles), status.FailedFiles[0])
	}
	// 数えている間は、前に数えた値のまま「数えている」と分かる。1度も数えていない種類も出す
	if work := status.Works[WorkAudio]; !work.IsCounting || work.Total != 6 || !status.Works[WorkImage].IsCounting {
		t.Errorf("数えている途中 = %+v", status.Works)
	}
	endSecond()
	endImage()
	if after, err := StatusOfUser(t.Context(), "testuser"); err != nil || len(after.Works) != 1 || after.Works[WorkAudio].IsCounting {
		t.Errorf("数え終わった後 = %+v, %v", after, err)
	}
	if status.Works[WorkAudio].Pending != 4 || status.CacheBytes == 0 {
		t.Errorf("進み具合 = %+v・大きさ = %d", status.Works, status.CacheBytes)
	}
	if other, err := StatusOfUser(t.Context(), "testuser2"); err != nil || len(other.Files) != 0 {
		t.Errorf("ほかの利用者に見えている: %+v, %v", other, err)
	}

	gkill_options.DisableSemantic = true
	if status, err = StatusOfUser(t.Context(), "testuser"); err != nil || status.IsEnabled || len(status.Files) != 0 {
		t.Errorf("使わない設定のとき = %+v, %v", status, err)
	}
}

func TestParseFileKind(t *testing.T) {
	for _, kind := range []FileKind{FileKindDocument, FileKindImage, FileKindAudio} {
		if got, err := ParseFileKind(" " + string(kind) + "\n"); err != nil || got != kind {
			t.Errorf("ParseFileKind(%q) = %q, %v", kind, got, err)
		}
	}
	for _, kind := range []string{"", "text", "Document", "video"} {
		if got, err := ParseFileKind(kind); !errors.Is(err, ErrInvalidFile) || got != "" {
			t.Errorf("ParseFileKind(%q) = %q, %v, want ErrInvalidFile", kind, got, err)
		}
	}
}
