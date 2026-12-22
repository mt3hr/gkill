package reps

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// 期間に重なる打刻だけを読む処理が、全部読んでから絞ったのと同じ打刻を返すことのテスト。
// ずれてもエラーは出ず、記録に付く打刻が増えたり減ったりするだけなので、以前の読み方と結果を比べる。

const timeIsOverlapTestTable = "TIMEIS_OVERLAP_TEST"

func newCachedTimeIsRepoForOverlap(t *testing.T) TimeIsRepository {
	t.Helper()
	cacheDB := openBenchMemoryDB(t)
	// ":memory:" は接続ごとに別の DB になるので1本にそろえる
	cacheDB.SetMaxOpenConns(1)
	cached, err := NewTimeIsRepositoryCachedSQLite3Impl(context.Background(), newTempTimeIsRepo(t), cacheDB, &sync.RWMutex{}, timeIsOverlapTestTable)
	if err != nil {
		t.Fatalf("NewTimeIsRepositoryCachedSQLite3Impl: %v", err)
	}
	if _, ok := cached.(timeIsOverlapFinder); !ok {
		t.Fatal("キャッシュ rep が期間に重なる打刻だけを読む処理を実装していない")
	}
	return cached
}

func addTimeIsForOverlap(t *testing.T, rep TimeIsRepository, timeis TimeIs) {
	t.Helper()
	if err := rep.AddTimeIsInfo(context.Background(), timeis); err != nil {
		t.Fatalf("AddTimeIsInfo: %v", err)
	}
}

func sortedTimeIs(timeiss []TimeIs) []TimeIs {
	slices.SortFunc(timeiss, func(a, b TimeIs) int { return cmp.Compare(a.ID, b.ID) })
	return timeiss
}

// allTimeIsThenFilter は以前の読み方（全期間を、開始と終了の2行ずつ読む）で読んでから、期間で絞る。
func allTimeIsThenFilter(t *testing.T, timeIsReps TimeIsRepositories, from, to time.Time) []TimeIs {
	t.Helper()
	all, err := timeIsReps.FindTimeIs(context.Background(), &find.FindQuery{OnlyLatestData: true, IncludeEndTimeIs: true})
	if err != nil {
		t.Fatalf("FindTimeIs: %v", err)
	}
	return sortedTimeIs(slices.DeleteFunc(all, func(timeis TimeIs) bool { return !timeIsOverlaps(timeis, from, to) }))
}

func assertSameAsReadingAll(t *testing.T, name string, timeIsReps TimeIsRepositories, from, to time.Time) []TimeIs {
	t.Helper()
	got, err := timeIsReps.FindLatestTimeIsOverlapping(context.Background(), from, to)
	if err != nil {
		t.Fatalf("%s: FindLatestTimeIsOverlapping: %v", name, err)
	}
	want := allTimeIsThenFilter(t, timeIsReps, from, to)
	if !reflect.DeepEqual(sortedTimeIs(got), want) {
		t.Errorf("%s: %v 〜 %v で、全部読んでから絞った結果と違う\n got = %+v\nwant = %+v", name, from, to, got, want)
	}
	return want
}

// 終了していない打刻・削除・時刻の編集・同じ秒の2つのバージョンを混ぜ（乱数の種は固定）、
// いろいろな期間で以前の読み方と比べる。
func TestFindLatestTimeIsOverlapping_SameAsReadingAll(t *testing.T) {
	cached, raw := newCachedTimeIsRepoForOverlap(t), newTempTimeIsRepo(t)
	random := rand.New(rand.NewPCG(1, 2))
	for i := range 120 {
		for version := range 1 + random.IntN(3) {
			timeis := makeTimeIs(fmt.Sprintf("timeis-%03d", i), fmt.Sprintf("打刻 %d", version))
			timeis.StartTime = testTime().Add(time.Duration(random.IntN(48)) * time.Hour)
			if random.IntN(4) != 0 {
				end := timeis.StartTime.Add(time.Duration(random.IntN(12)) * time.Hour)
				timeis.EndTime = &end
			}
			timeis.IsDeleted = random.IntN(6) == 0
			// 同じ秒の2つのバージョンは同じ rep の中だけに作る（rep をまたぐ場合にどちらが残るかは、以前から決まっていない）
			second := 2 * random.IntN(3)
			rep := cached
			if random.IntN(3) == 0 {
				rep, second = raw, second+1
			}
			timeis.UpdateTime = testTime().Add(time.Duration(second) * time.Second)
			addTimeIsForOverlap(t, rep, timeis)
		}
	}
	hits := 0
	for name, timeIsReps := range map[string]TimeIsRepositories{
		"キャッシュ rep だけ":      {cached},
		"キャッシュを使わない rep だけ": {raw},
		"両方": {cached, raw},
	} {
		for hour := -2; hour < 62; hour++ {
			from := testTime().Add(time.Duration(hour) * time.Hour)
			for _, length := range []time.Duration{0, 30 * time.Minute, time.Hour, 10 * time.Hour, 100 * time.Hour} {
				hits += len(assertSameAsReadingAll(t, name, timeIsReps, from, from.Add(length)))
			}
		}
	}
	if hits == 0 {
		t.Error("1件も重なっていない（テストの前提が崩れている）")
	}
}

// 期間の両端を含む。秒未満を持つ時刻で聞いても、キャッシュの表（秒まで）と食い違わない。
func TestFindLatestTimeIsOverlapping_BoundariesAreInclusive(t *testing.T) {
	cached := newCachedTimeIsRepoForOverlap(t)
	start, end := testTime(), testTime().Add(time.Hour)
	closed := makeTimeIs("closed", "終了した打刻")
	closed.EndTime = &end
	addTimeIsForOverlap(t, cached, closed)
	open := makeTimeIs("open", "終了していない打刻")
	open.StartTime = end.Add(time.Hour)
	addTimeIsForOverlap(t, cached, open)

	// 秒未満は、表の値（秒の切り捨て）との比べ方を見るために必要
	const half = 500 * time.Millisecond
	for _, c := range []struct {
		name     string
		from, to time.Time
		want     []string
	}{
		{"開始の1秒前", start.Add(-time.Second), start.Add(-time.Second), nil},
		{"開始の0.5秒前", start.Add(-half), start.Add(-half), nil},
		{"開始ちょうど", start, start, []string{"closed"}},
		{"終了ちょうど", end, end, []string{"closed"}},
		{"終了の0.5秒後", end.Add(half), end.Add(half), nil},
		{"終了していない打刻の開始ちょうど", open.StartTime, open.StartTime, []string{"open"}},
		{"終了していない打刻のずっと後", open.StartTime.AddDate(1, 0, 0), open.StartTime.AddDate(1, 0, 0), []string{"open"}},
		{"打刻をすっぽり含む期間", start.Add(-time.Hour), open.StartTime.Add(time.Hour), []string{"closed", "open"}},
	} {
		got := []string{}
		for _, timeis := range assertSameAsReadingAll(t, c.name, TimeIsRepositories{cached}, c.from, c.to) {
			got = append(got, timeis.ID)
		}
		if !slices.Equal(got, c.want) && len(got)+len(c.want) != 0 {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
}

// プラグインの打刻を gkill 側で編集して期間の外へ動かしたとき、プラグインにある編集前の打刻を返さない。
// 絞って読んだキャッシュ rep は、期間の外にある編集後のバージョンを返さないので、聞き直さないとここで残る。
func TestFindLatestTimeIsOverlapping_EditedPluginTimeIsDoesNotComeBack(t *testing.T) {
	ctx := context.Background()
	fake := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	adapters := NewPluginTypedRepositories(fake.rep)
	if err := fake.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	cached := newCachedTimeIsRepoForOverlap(t)
	timeIsReps := TimeIsRepositories{cached, adapters.TimeIs}
	inside := fakeMixedBaseTime.Add(30 * time.Minute)
	if got := assertSameAsReadingAll(t, "編集前", timeIsReps, inside, inside); len(got) != 1 || got[0].ID != "mixed-timeis-closed" {
		t.Fatalf("編集前 = %+v", got)
	}

	moved := makeTimeIs("mixed-timeis-closed", "動かした打刻")
	moved.StartTime = fakeMixedBaseTime.AddDate(0, 0, -7)
	end := moved.StartTime.Add(time.Hour)
	moved.EndTime = &end
	moved.UpdateTime = fakeMixedBaseTime.AddDate(0, 0, 1)
	addTimeIsForOverlap(t, cached, moved)

	if got := assertSameAsReadingAll(t, "編集前の時刻", timeIsReps, inside, inside); len(got) != 0 {
		t.Errorf("編集前の打刻が残っている: %+v", got)
	}
	if got := assertSameAsReadingAll(t, "編集後の時刻", timeIsReps, end, end); len(got) != 1 || got[0].Title != "動かした打刻" {
		t.Errorf("編集後の打刻 = %+v", got)
	}
}

type failingTimeIsRepository struct{ TimeIsRepository }

var errOverlapTest = errors.New("読み取りの失敗")

func (failingTimeIsRepository) FindTimeIs(context.Context, *find.FindQuery) ([]TimeIs, error) {
	return nil, errOverlapTest
}

// 1つの rep でも読めなければ、欠けた結果ではなくエラーを返す（MCP は「付随データが不完全」と伝える）。
func TestFindLatestTimeIsOverlapping_ReturnsErrorWhenARepFails(t *testing.T) {
	timeIsReps := TimeIsRepositories{newCachedTimeIsRepoForOverlap(t), failingTimeIsRepository{}}
	if _, err := timeIsReps.FindLatestTimeIsOverlapping(context.Background(), testTime(), testTime()); !errors.Is(err, errOverlapTest) {
		t.Errorf("err = %v, want %v", err, errOverlapTest)
	}
}

// 最近の期間では END_TIME_UNIX の索引で候補を選ぶ。OR で1つの条件にまとめると START_TIME_UNIX の索引が選ばれ、
// 過去のほぼ全部の行を調べる（結果は同じなので、実行計画で確かめる）。
func TestFindLatestTimeIsOverlapping_UsesEndTimeIndex(t *testing.T) {
	const rowCount = 2_000
	cached := newBenchCachedTimeIsRepo(t, rowCount).(*timeIsRepositoryCachedSQLite3Impl)
	at := time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local).Add((rowCount - 1) * time.Minute)
	plan := explainQueryPlan(t, cached.cachedDB, overlappingTimeIsSQL(cached.dbName), overlappingTimeIsSQLArgs(at, at)...)
	t.Logf("plan: %s", plan)
	if strings.Count(plan, "END_TIME_UNIX_ONLY") != 2 {
		t.Errorf("終了済みと未終了の両方が END_TIME_UNIX の索引を使うはず: %s", plan)
	}
	if strings.Contains(plan, "SCAN") {
		t.Errorf("表の全行を調べている: %s", plan)
	}
}
