package reps

// GPX フォルダ直読みの rep が、パース結果をファイルのサイズと更新時刻をキーに持つこと（readGPXFile）の確認。
//
// 地図条件の検索は GPX を毎回読み直していて、期間が無いと全ファイルをパースしていた。表を持っても
// 返る点は1つも変わらないこと（書き換え・削除・破損したファイル・上限超え・返した列の書き換え）をここで見る。
// パースの回数はパッケージ変数のフック onGPXFileParsed で数える。パッケージ変数を書き換えるので t.Parallel() は使わない。

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// countGPXParses は、このテストの間だけパースしたファイルを数える。返す関数はパスごとの回数のコピー。
func countGPXParses(t *testing.T) func() map[string]int {
	t.Helper()
	mu := sync.Mutex{}
	counts := map[string]int{}
	previous := onGPXFileParsed
	onGPXFileParsed = func(path string) {
		mu.Lock()
		defer mu.Unlock()
		counts[filepath.Base(path)]++
	}
	t.Cleanup(func() { onGPXFileParsed = previous })
	return func() map[string]int {
		mu.Lock()
		defer mu.Unlock()
		copied := map[string]int{}
		for name, count := range counts {
			copied[name] = count
		}
		return copied
	}
}

// gpxTestFileName は writeTestGPXFile が書くファイル名。
func gpxTestFileName(first time.Time) string {
	return first.Format("20060102") + ".gpx"
}

func getAllGPSLogsForTest(t *testing.T, repo GPSLogRepository) []GPSLog {
	t.Helper()
	logs, err := repo.GetAllGPSLogs(context.Background())
	if err != nil {
		t.Fatalf("GetAllGPSLogs failed: %v", err)
	}
	return logs
}

// 2回目はパースしない。全件読み（GetAllGPSLogs）と期間読み（GetGPSLogs）は同じ表を使う。
func TestGPSLogGPXDirCacheSkipsReparse(t *testing.T) {
	counts := countGPXParses(t)
	dir := t.TempDir()
	first := gpsLogTestBaseTime()
	writeTestGPXFile(t, dir, first, first.Add(30*time.Minute), first.Add(time.Hour))
	repo := NewGPXDirRep(dir)

	firstLogs := getAllGPSLogsForTest(t, repo)
	secondLogs := getAllGPSLogsForTest(t, repo)
	start, end := first, first.Add(time.Hour)
	periodLogs, err := repo.GetGPSLogs(context.Background(), &start, &end)
	if err != nil {
		t.Fatalf("GetGPSLogs failed: %v", err)
	}

	if got := counts()[gpxTestFileName(first)]; got != 1 {
		t.Errorf("パースは1回だけのはず: %d回", got)
	}
	if !slices.Equal(firstLogs, secondLogs) || !slices.Equal(firstLogs, periodLogs) || len(firstLogs) != 3 {
		t.Errorf("表から返した点が最初のパースと違う: %v / %v / %v", firstLogs, secondLogs, periodLogs)
	}
}

// サイズが変われば読み直す。サイズが同じでも更新時刻が変われば読み直す。
func TestGPSLogGPXDirCacheRereadsChangedFile(t *testing.T) {
	counts := countGPXParses(t)
	dir := t.TempDir()
	first := gpsLogTestBaseTime()
	name := gpxTestFileName(first)
	path := filepath.Join(dir, name)
	writeTestGPXFile(t, dir, first, first.Add(30*time.Minute))
	repo := NewGPXDirRep(dir)
	getAllGPSLogsForTest(t, repo)

	t.Run("点を足してサイズが変わる", func(t *testing.T) {
		writeTestGPXFile(t, dir, first, first.Add(30*time.Minute), first.Add(time.Hour))
		logs := getAllGPSLogsForTest(t, repo)
		if len(logs) != 3 {
			t.Errorf("書き換え後の3点が返るはず: %v", logs)
		}
		if got := counts()[name]; got != 2 {
			t.Errorf("書き換え後は読み直すはず: パース %d回", got)
		}
	})

	t.Run("同じサイズで中身と更新時刻が変わる", func(t *testing.T) {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("ReadFile failed: %v", err)
		}
		// 最初の点の緯度 35.0 を 35.9 にする（同じ長さ）
		replaced := strings.Replace(string(content), `lat="35.0"`, `lat="35.9"`, 1)
		if replaced == string(content) {
			t.Fatalf("置換の対象が無い: %s", content)
		}
		before, err := os.Stat(path)
		if err != nil {
			t.Fatalf("Stat failed: %v", err)
		}
		if err := os.WriteFile(path, []byte(replaced), 0o600); err != nil {
			t.Fatalf("WriteFile failed: %v", err)
		}
		// 書き込みの時刻の刻みが粗い環境でも「更新時刻が変わった」状態にする
		newModTime := before.ModTime().Add(time.Hour)
		if err := os.Chtimes(path, newModTime, newModTime); err != nil {
			t.Fatalf("Chtimes failed: %v", err)
		}

		logs := getAllGPSLogsForTest(t, repo)
		if len(logs) != 3 || logs[0].Latitude != 35.9 {
			t.Errorf("書き換えた中身が返るはず: %v", logs)
		}
		if got := counts()[name]; got != 3 {
			t.Errorf("更新時刻が変われば読み直すはず: パース %d回", got)
		}
	})

	t.Run("表の点数は今のファイルの分だけ", func(t *testing.T) {
		impl := repo.(*gpsLogRepositoryDirectoryImpl)
		if impl.gpxCachedPoints != 3 || len(impl.gpxCache) != 1 {
			t.Errorf("読み直した古い分が数に残っている: points=%d entries=%d", impl.gpxCachedPoints, len(impl.gpxCache))
		}
	})
}

// 消したファイルの点は出ない。表からも捨てる（置いておくと上限の枠を使い続ける）。
func TestGPSLogGPXDirCacheForgetsDeletedFile(t *testing.T) {
	countGPXParses(t)
	dir := t.TempDir()
	day1 := gpsLogTestBaseTime()
	day2 := day1.Add(24 * time.Hour)
	writeTestGPXFile(t, dir, day1, day1.Add(time.Hour))
	writeTestGPXFile(t, dir, day2)
	repo := NewGPXDirRep(dir)
	if logs := getAllGPSLogsForTest(t, repo); len(logs) != 3 {
		t.Fatalf("2ファイル3点のはず: %v", logs)
	}

	if err := os.Remove(filepath.Join(dir, gpxTestFileName(day1))); err != nil {
		t.Fatalf("Remove failed: %v", err)
	}
	logs := getAllGPSLogsForTest(t, repo)
	if len(logs) != 1 || !logs[0].RelatedTime.Equal(day2) {
		t.Errorf("消したファイルの点が出ている: %v", logs)
	}
	start, end := day1, day1.Add(time.Hour)
	periodLogs, err := repo.GetGPSLogs(context.Background(), &start, &end)
	if err != nil {
		t.Fatalf("GetGPSLogs failed: %v", err)
	}
	if len(periodLogs) != 0 {
		t.Errorf("消したファイルの日を期間で読んでも点は出ないはず: %v", periodLogs)
	}
	impl := repo.(*gpsLogRepositoryDirectoryImpl)
	if _, ok := impl.gpxCache[filepath.Join(dir, gpxTestFileName(day1))]; ok || impl.gpxCachedPoints != 1 {
		t.Errorf("消したファイルの分が表に残っている: points=%d entries=%d", impl.gpxCachedPoints, len(impl.gpxCache))
	}
}

// 正しく読めていたファイルが破損したら、表の古い点を返さずに読み飛ばす（GetAllGPSLogs の今までの扱い）。
func TestGPSLogGPXDirCacheDoesNotServeStaleAfterBreak(t *testing.T) {
	countGPXParses(t)
	dir := t.TempDir()
	first := gpsLogTestBaseTime()
	writeTestGPXFile(t, dir, first, first.Add(time.Hour))
	repo := NewGPXDirRep(dir)
	getAllGPSLogsForTest(t, repo)

	if err := os.WriteFile(filepath.Join(dir, gpxTestFileName(first)), []byte("<gpx>壊れている"), 0o600); err != nil {
		t.Fatalf("WriteFile failed: %v", err)
	}
	if logs := getAllGPSLogsForTest(t, repo); len(logs) != 0 {
		t.Errorf("破損したファイルの古い点を返している: %v", logs)
	}
	if impl := repo.(*gpsLogRepositoryDirectoryImpl); impl.gpxCachedPoints != 0 || len(impl.gpxCache) != 0 {
		t.Errorf("破損したファイルの分が表に残っている: points=%d entries=%d", impl.gpxCachedPoints, len(impl.gpxCache))
	}
}

// 上限を超える分は表に載せず、読むたびにパースする。返る点は上限が無いときと同じ。
func TestGPSLogGPXDirCacheOverCapKeepsResults(t *testing.T) {
	counts := countGPXParses(t)
	dir := t.TempDir()
	day1 := gpsLogTestBaseTime()
	day2 := day1.Add(24 * time.Hour)
	writeTestGPXFile(t, dir, day1, day1.Add(30*time.Minute), day1.Add(time.Hour))
	writeTestGPXFile(t, dir, day2, day2.Add(30*time.Minute), day2.Add(time.Hour))

	want := getAllGPSLogsForTest(t, NewGPXDirRep(dir))

	previousCap := maxCachedGPXPoints
	maxCachedGPXPoints = 4 // テストの値: 1ファイル3点なので2つ目は載らない
	t.Cleanup(func() { maxCachedGPXPoints = previousCap })

	repo := NewGPXDirRep(dir)
	before := counts()
	for range 3 {
		if got := getAllGPSLogsForTest(t, repo); !slices.Equal(got, want) {
			t.Fatalf("上限を超えても返る点は同じはず: got %v, want %v", got, want)
		}
	}
	after := counts()
	if got := after[gpxTestFileName(day1)] - before[gpxTestFileName(day1)]; got != 1 {
		t.Errorf("上限内のファイルは1回だけパースするはず: %d回", got)
	}
	if got := after[gpxTestFileName(day2)] - before[gpxTestFileName(day2)]; got != 3 {
		t.Errorf("上限を超えたファイルは読むたびにパースするはず: %d回", got)
	}
	if impl := repo.(*gpsLogRepositoryDirectoryImpl); impl.gpxCachedPoints != 3 || len(impl.gpxCache) != 1 {
		t.Errorf("表は上限内の1ファイル分だけのはず: points=%d entries=%d", impl.gpxCachedPoints, len(impl.gpxCache))
	}
}

// 返した列を呼び出し側が書き換えても、次に返る点は変わらない（表の列をそのまま渡さない）。
func TestGPSLogGPXDirCacheReturnedSliceIsNotShared(t *testing.T) {
	countGPXParses(t)
	dir := t.TempDir()
	first := gpsLogTestBaseTime()
	writeTestGPXFile(t, dir, first, first.Add(time.Hour))
	repo := NewGPXDirRep(dir)
	want := getAllGPSLogsForTest(t, repo)
	want = slices.Clone(want)

	allLogs := getAllGPSLogsForTest(t, repo)
	allLogs[0].Latitude = 0
	allLogs[0].RelatedTime = time.Time{}
	start, end := first, first.Add(time.Hour)
	periodLogs, err := repo.GetGPSLogs(context.Background(), &start, &end)
	if err != nil {
		t.Fatalf("GetGPSLogs failed: %v", err)
	}
	periodLogs[1].Longitude = 0

	if got := getAllGPSLogsForTest(t, repo); !slices.Equal(got, want) {
		t.Errorf("返した列の書き換えが表に漏れている: got %v, want %v", got, want)
	}
}

// 同じ rep を並行に読んでも、どれも同じ点を返す（検索は rep を並行に引く）。
func TestGPSLogGPXDirCacheConcurrentReads(t *testing.T) {
	countGPXParses(t)
	dir := t.TempDir()
	day1 := gpsLogTestBaseTime()
	day2 := day1.Add(24 * time.Hour)
	writeTestGPXFile(t, dir, day1, day1.Add(time.Hour))
	writeTestGPXFile(t, dir, day2, day2.Add(time.Hour))
	want := getAllGPSLogsForTest(t, NewGPXDirRep(dir))

	repo := NewGPXDirRep(dir)
	wg := sync.WaitGroup{}
	results := make([][]GPSLog, 8) // テストの値: 並行に読む本数
	errs := make([]error, len(results))
	for i := range results {
		wg.Go(func() {
			results[i], errs[i] = repo.GetAllGPSLogs(context.Background())
		})
	}
	wg.Wait()
	for i := range results {
		if errs[i] != nil {
			t.Fatalf("GetAllGPSLogs failed: %v", errs[i])
		}
		if !slices.Equal(results[i], want) {
			t.Errorf("並行に読んだ結果が違う: got %v, want %v", results[i], want)
		}
	}
}
