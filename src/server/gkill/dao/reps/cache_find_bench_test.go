package reps

// キャッシュrepの行スキャン(検索の実処理)の割り当て回数を測るベンチマーク。
//
// --cache_in_memory(デフォルトtrue)では型ごとに cached rep が1つへまとめられるので、
// 実データの検索が触るのはこの経路。find_filter のあとの処理(api/find_filter_pipeline_bench_test.go)を
// 削ったあと、1行あたりのコストはここに残る。
//
// 実測(2万行, go test -run '^$' -bench 'BenchmarkCached' -benchmem ./gkill/dao/reps/)
//
//	ベンチ                           B/op        allocs/op   備考
//	-------------------------------  ----------  ----------  --------------------------------
//	CachedKmemoFindKyous             18,830,218     500,209  1行あたり25確保。ほぼ全部が行スキャン
//	CachedKmemoFindKyousCalendar        982,437      25,087  返る1000行ぶん。索引は使われている
//	CachedTimeIsFindKyous             2,046,781      50,144  UNION ALL 化で一時Btreeが消えた
//	CachedTimeIsFindKyousPlaying          15,906         152  返るのは数行
//
// **ns/op はこのマシンでは同一コードで10〜17msまでぶれる**ので判断に使わないこと。
// 索引を足す/外すの判断は dao/sqlite3impl/timeis_range_index_test.go のクエリプランで行う。
//
// 1行25確保の内訳は database/sql の列変換(13列)とスキャン先の文字列。
// 低カーディナリティ列（作成・更新の欄と rep 名）は row_string_interner.go で1つにまとめているが、
// ドライバが文字列を作る時点で確保は済んでいるので、確保の回数は減らない。減るのは結果を持っているあいだのメモリで、
// BenchmarkCachedKmemoFindKyousRetained の retained-B に出る（ADR-0230）。
// 取得する列から定数列(? AS DATA_TYPE)を除く案は未着手。

import (
	"context"
	"database/sql"
	"fmt"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	_ "modernc.org/sqlite"
)

// benchRowCount はベンチの行数。実データは数十万件だがCIで回せる範囲にしてある。
// 1行あたりの割り当ては件数に線形なので、比較目的にはこれで足りる。
const benchRowCount = 20_000

func openBenchMemoryDB(tb testing.TB) *sql.DB {
	tb.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		tb.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	tb.Cleanup(func() { db.Close() })
	return db
}

// analyzeBenchDB は本番の UpdateCache 末尾と同じ統計収集を実行する。
// これをやらないとSQLiteに統計が無く、選択率の低い述語にまで索引を選んでしまうため、
// 索引を足したベンチが本番と逆の結論を出す。
func analyzeBenchDB(tb testing.TB, db *sql.DB) {
	tb.Helper()
	for _, stmt := range []string{"PRAGMA analysis_limit=400;", "ANALYZE;", "PRAGMA optimize;"} {
		if _, err := db.ExecContext(context.Background(), stmt); err != nil {
			tb.Fatalf("failed to run %q: %v", stmt, err)
		}
	}
}

func newBenchCachedKmemoRepo(tb testing.TB, count int) KmemoRepository {
	tb.Helper()
	ctx := context.Background()
	dir := tb.TempDir()
	// 下層repは空のまま。キャッシュ表へ直接書き込むので、
	// ファイルDBへの1行ずつのINSERT(fsync付き)をベンチのセットアップで払わずに済む。
	// 測りたいのはキャッシュ表に対する FindKyous なので、これで足りる。
	baseRepo, err := NewKmemoRepositorySQLite3Impl(ctx, filepath.Join(dir, "kmemo.db"), true)
	if err != nil {
		tb.Fatalf("failed to create kmemo repo: %v", err)
	}
	tb.Cleanup(func() { baseRepo.Close(ctx) })

	cacheDB := openBenchMemoryDB(tb)
	repo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, &sync.RWMutex{}, "KMEMO_CACHE")
	if err != nil {
		tb.Fatalf("failed to create cached kmemo repo: %v", err)
	}
	tb.Cleanup(func() { repo.Close(ctx) })

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	for i := range count {
		kmemo := makeKmemo(fmt.Sprintf("kmemo-%08d", i), fmt.Sprintf("content %d", i))
		kmemo.RepName = "bench_rep"
		kmemo.RelatedTime = base.Add(time.Duration(i) * time.Minute)
		kmemo.CreateTime = kmemo.RelatedTime
		kmemo.UpdateTime = kmemo.RelatedTime
		if err := repo.AddKmemoInfo(ctx, kmemo); err != nil {
			tb.Fatalf("failed to seed kmemo: %v", err)
		}
	}
	analyzeBenchDB(tb, cacheDB)
	return repo
}

func newBenchCachedTimeIsRepo(tb testing.TB, count int) TimeIsRepository {
	tb.Helper()
	ctx := context.Background()
	dir := tb.TempDir()
	baseRepo, err := NewTimeIsRepositorySQLite3Impl(ctx, filepath.Join(dir, "timeis.db"), true)
	if err != nil {
		tb.Fatalf("failed to create timeis repo: %v", err)
	}
	tb.Cleanup(func() { baseRepo.Close(ctx) })

	cacheDB := openBenchMemoryDB(tb)
	repo, err := NewTimeIsRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, &sync.RWMutex{}, "TIMEIS_CACHE")
	if err != nil {
		tb.Fatalf("failed to create cached timeis repo: %v", err)
	}
	tb.Cleanup(func() { repo.Close(ctx) })

	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	for i := range count {
		timeIs := makeTimeIs(fmt.Sprintf("timeis-%08d", i), fmt.Sprintf("title %d", i))
		start := base.Add(time.Duration(i) * time.Minute)
		end := start.Add(30 * time.Second)
		timeIs.RepName = "bench_rep"
		timeIs.StartTime = start
		timeIs.EndTime = &end
		timeIs.CreateTime = start
		timeIs.UpdateTime = start
		if err := repo.AddTimeIsInfo(ctx, timeIs); err != nil {
			tb.Fatalf("failed to seed timeis: %v", err)
		}
	}
	analyzeBenchDB(tb, cacheDB)
	return repo
}

// BenchmarkCachedKmemoFindKyous は絞り込みのない全件検索(デフォルトのrykv相当の形)。
func BenchmarkCachedKmemoFindKyous(b *testing.B) {
	repo := newBenchCachedKmemoRepo(b, benchRowCount)
	query := &find.FindQuery{OnlyLatestData: true}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		kyous, err := repo.FindKyous(ctx, query)
		if err != nil {
			b.Fatal(err)
		}
		if len(kyous) != benchRowCount {
			b.Fatalf("unexpected count: %d", len(kyous))
		}
	}
}

// BenchmarkCachedKmemoFindKyousRetained は、検索結果を持っているあいだのメモリ（retained-B）を測る。
// 作成・更新の欄と rep 名を行ごとに1つへまとめる処理（row_string_interner.go）の効果はここにだけ出る
// （allocs/op・B/op は変わらない）。GC の後の HeapAlloc の差なので、ns/op と違って実行のたびにほぼ同じ値になる。
func BenchmarkCachedKmemoFindKyousRetained(b *testing.B) {
	repo := newBenchCachedKmemoRepo(b, benchRowCount)
	query := &find.FindQuery{OnlyLatestData: true}
	ctx := context.Background()
	var retained uint64
	for b.Loop() {
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		kyous, err := repo.FindKyous(ctx, query)
		if err != nil {
			b.Fatal(err)
		}
		runtime.GC()
		runtime.ReadMemStats(&after)
		runtime.KeepAlive(kyous)
		retained = after.HeapAlloc - before.HeapAlloc
	}
	b.ReportMetric(float64(retained), "retained-B")
}

// BenchmarkCachedKmemoFindKyousCalendar は期間で絞る形。索引が使われるかがここに出る。
func BenchmarkCachedKmemoFindKyousCalendar(b *testing.B) {
	repo := newBenchCachedKmemoRepo(b, benchRowCount)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	start := base.Add(time.Duration(benchRowCount-1000) * time.Minute)
	end := base.Add(time.Duration(benchRowCount) * time.Minute)
	query := &find.FindQuery{OnlyLatestData: true, CalendarStartTime: &start, CalendarEndTime: &end}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := repo.FindKyous(ctx, query); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCachedTimeIsFindKyous は2つの SELECT の UNIONと、START/END_TIME_UNIX への絞り込み。
func BenchmarkCachedTimeIsFindKyous(b *testing.B) {
	repo := newBenchCachedTimeIsRepo(b, benchRowCount)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	start := base.Add(time.Duration(benchRowCount-1000) * time.Minute)
	end := base.Add(time.Duration(benchRowCount) * time.Minute)
	query := &find.FindQuery{OnlyLatestData: true, CalendarStartTime: &start, CalendarEndTime: &end, IncludeEndTimeIs: true}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := repo.FindKyous(ctx, query); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCachedTimeIsFindKyousPlaying はKyou 1件ごとの「実行中」判定と同じ形。
// 一覧の行数ぶん飛ぶ経路なので、1回のコストがそのまま体感になる。
func BenchmarkCachedTimeIsFindKyousPlaying(b *testing.B) {
	repo := newBenchCachedTimeIsRepo(b, benchRowCount)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	playingTime := base.Add(time.Duration(benchRowCount/2) * time.Minute).Add(10 * time.Second)
	query := &find.FindQuery{OnlyLatestData: true, PlayingTime: &playingTime, IncludeEndTimeIs: true}
	ctx := context.Background()
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := repo.FindKyous(ctx, query); err != nil {
			b.Fatal(err)
		}
	}
}

// BenchmarkCachedTimeIsOverlapping は、記録に付ける「その時刻に動いていた打刻」の読み方を比べる。
// all は以前の形（全期間を、開始と終了の2行ずつ読む）、overlapping は期間に重なるものだけ（ADR-0131）。
// 期間が最近か、途中か、全部かで、読む量がどう変わるかを見る。
func BenchmarkCachedTimeIsOverlapping(b *testing.B) {
	timeIsReps := TimeIsRepositories{newBenchCachedTimeIsRepo(b, benchRowCount)}
	ctx := context.Background()
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)
	at := func(minute int) time.Time { return base.Add(time.Duration(minute) * time.Minute) }
	b.Run("all", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := timeIsReps.FindTimeIs(ctx, &find.FindQuery{OnlyLatestData: true, IncludeEndTimeIs: true}); err != nil {
				b.Fatal(err)
			}
		}
	})
	for _, c := range []struct {
		name     string
		from, to int
	}{
		{"overlapping=最近", benchRowCount - 100, benchRowCount},
		{"overlapping=途中の1時刻", benchRowCount / 2, benchRowCount / 2},
		{"overlapping=全期間", 0, benchRowCount},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := timeIsReps.FindLatestTimeIsOverlapping(ctx, at(c.from), at(c.to)); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkCachedTimeIsStatusInPeriod は、「状況」と「期間」を一緒に使った検索が打刻を選ぶ時間を、過去の1日で比べる。
// before は以前の形（期間の中で始まるか終わる打刻だけ。期間の前から後まで続く打刻が抜ける）、after は今の形
// （語があれば期間を渡さずに探し、語が無ければ期間に重なるものだけを読む。ADR-0131 の追記）。
func BenchmarkCachedTimeIsStatusInPeriod(b *testing.B) {
	timeIsReps := TimeIsRepositories{newBenchCachedTimeIsRepo(b, benchRowCount)}
	ctx := context.Background()
	from := time.Date(2026, 1, 2, 0, 0, 0, 0, time.Local)
	to := from.Add(24*time.Hour - time.Second)
	run := func(name string, search func() error) {
		b.Run(name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if err := search(); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
	for _, c := range []struct {
		name            string
		words, notWords []string
	}{
		{"少しの打刻に当たる語", []string{"title 19"}, nil},
		{"除外語だけ", nil, []string{"title 19"}},
		{"語なし", []string{}, nil},
	} {
		run(c.name+"/before", func() error {
			_, err := timeIsReps.FindTimeIs(ctx, &find.FindQuery{Words: c.words, NotWords: c.notWords, CalendarStartTime: &from, CalendarEndTime: &to, IncludeEndTimeIs: true, OnlyLatestData: true})
			return err
		})
		run(c.name+"/after", func() error {
			if len(c.words)+len(c.notWords) == 0 {
				_, err := timeIsReps.FindLatestTimeIsOverlapping(ctx, from, to)
				return err
			}
			_, err := timeIsReps.FindTimeIs(ctx, &find.FindQuery{Words: c.words, NotWords: c.notWords, OnlyLatestData: true})
			return err
		})
	}
}
