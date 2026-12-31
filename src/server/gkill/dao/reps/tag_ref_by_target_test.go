package reps

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// 決まった記録に付いたタグだけを読む処理が、全部のタグを読んだときと同じ答えになることのテスト。
// ずれてもエラーは出ず、タグの付いた記録が「タグなし」に見えたり、変える前の名前で見つかったりする。

func newCachedTagRepoForTargetTest(t *testing.T, dbName string) *tagRepositoryCachedSQLite3Impl {
	t.Helper()
	cacheDB := openBenchMemoryDB(t)
	// ":memory:" は接続ごとに別の DB になるので1本にそろえる
	cacheDB.SetMaxOpenConns(1)
	rep, err := NewTagRepositoryCachedSQLite3Impl(context.Background(), newTempTagRepo(t), cacheDB, &sync.RWMutex{}, dbName)
	if err != nil {
		t.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
	}
	return rep.(*tagRepositoryCachedSQLite3Impl)
}

// liveNamesByTarget は、受け取る側（api の collectTagsForFilter）と同じ決め方で最新版を選び、
// 削除済みを除いたタグの名前を、付け先ごとに並べて返す。targets に無い付け先は返さない。
func liveNamesByTarget(refs []TagRef, targets []string) string {
	latest := map[string]TagRef{}
	for _, ref := range refs {
		if exist, ok := latest[ref.ID]; ok && !ref.UpdateTime.After(exist.UpdateTime) {
			continue
		}
		latest[ref.ID] = ref
	}
	lines := []string{}
	for id, ref := range latest {
		if !ref.IsDeleted && slices.Contains(targets, ref.TargetID) {
			lines = append(lines, ref.TargetID+" "+id+" "+ref.Tag)
		}
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func allLatestTagRefsOf(t *testing.T, tagReps TagRepositories) []TagRef {
	t.Helper()
	all := []TagRef{}
	for _, rep := range tagReps {
		refs, err := FindLatestTagRefs(context.Background(), rep)
		if err != nil {
			t.Fatalf("FindLatestTagRefs: %v", err)
		}
		all = append(all, refs...)
	}
	return all
}

// 名前の変更・付け先の変更・削除・同じ秒の2つのバージョンを混ぜ、2つの rep に分けて入れても、
// 全部読んだときと同じタグが見つかる（乱数の種は固定）。
func TestFindLatestTagRefsOfTargets_SameAsReadingAllTags(t *testing.T) {
	ctx := context.Background()
	random := rand.New(rand.NewPCG(4, 1))
	first, second := newCachedTagRepoForTargetTest(t, "TAG_TARGET_TEST_1"), newCachedTagRepoForTargetTest(t, "TAG_TARGET_TEST_2")
	for i := range 400 {
		for version := range 1 + random.IntN(4) {
			tag := makeTag(fmt.Sprintf("tag-%03d", i), fmt.Sprintf("target-%02d", random.IntN(60)), fmt.Sprintf("Tag%02d-%d", random.IntN(10), version))
			tag.IsDeleted = random.IntN(5) == 0
			tag.RelatedTime = testTime().Add(time.Duration(random.IntN(2)) * time.Hour)
			// rep ごとに偶数と奇数の秒へ分け、rep をまたいで同じ秒にはしない（どちらが残るかは以前から決まっていない）
			secondOffset := 2 * random.IntN(3)
			rep := first
			if random.IntN(3) == 0 {
				rep, secondOffset = second, secondOffset+1
			}
			tag.UpdateTime = testTime().Add(time.Duration(secondOffset) * time.Second)
			if err := rep.AddTagInfo(ctx, tag); err != nil {
				t.Fatalf("AddTagInfo: %v", err)
			}
		}
	}

	for name, tagReps := range map[string]TagRepositories{"1つの rep": {first}, "2つの rep": {first, second}} {
		all := allLatestTagRefsOf(t, tagReps)
		// 1つの ID につき1件だけ返り、それが全部読んだときに先に来るほうであること
		firstRowByID := map[string]TagRef{}
		tied := 0
		firstRepRefs := allLatestTagRefsOf(t, TagRepositories{first})
		for _, ref := range firstRepRefs {
			if _, exist := firstRowByID[ref.ID]; exist {
				tied++
				continue
			}
			firstRowByID[ref.ID] = ref
		}
		if tied == 0 {
			t.Fatal("同じ秒の2つのバージョンを持つタグが無い（テストの前提が崩れている）")
		}
		ids := []string{}
		for id := range firstRowByID {
			ids = append(ids, id)
		}
		byID, err := first.latestTagRefsByIDs(ctx, ids)
		if err != nil {
			t.Fatalf("latestTagRefsByIDs: %v", err)
		}
		if len(byID) != len(firstRowByID) {
			t.Errorf("ID で引いた件数 = %d, want %d", len(byID), len(firstRowByID))
		}
		for _, ref := range byID {
			if ref != firstRowByID[ref.ID] {
				t.Errorf("ID で引いたタグが、全部読んだときに先に来るものと違う\n got = %+v\nwant = %+v", ref, firstRowByID[ref.ID])
			}
		}

		for range 200 {
			targets := []string{"記録に付いていない"}
			for range random.IntN(30) {
				targets = append(targets, fmt.Sprintf("target-%02d", random.IntN(60)))
			}
			got, ok, err := tagReps.FindLatestTagRefsOfTargets(ctx, targets)
			if err != nil || !ok {
				t.Fatalf("%s: FindLatestTagRefsOfTargets: ok = %v, err = %v", name, ok, err)
			}
			if got, want := liveNamesByTarget(got, targets), liveNamesByTarget(all, targets); got != want {
				t.Fatalf("%s: 全部読んだときと違う targets = %v\n got = %s\nwant = %s", name, targets, got, want)
			}
		}
	}
}

// プラグインが付けたタグを gkill で書き換えると、同じ ID の新しいバージョンがキャッシュ rep にできる。
// 付け先を変えたり削除したりしたバージョンは付け先からは見つからないので、ID で聞き直して見つける。
func TestFindLatestTagRefsOfTargets_PluginTagsEditedInGkill(t *testing.T) {
	ctx := context.Background()
	fake := newFakePluginRepositoryWithProvides(t, behaviorTypedMixed, mixedProvides)
	plugin := NewPluginTypedRepositories(fake.rep).Tag
	if err := fake.rep.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	pluginRefs := allLatestTagRefsOf(t, TagRepositories{plugin})
	if len(pluginRefs) == 0 {
		t.Fatal("プラグインのタグが無い（テストの前提が崩れている）")
	}
	slices.SortFunc(pluginRefs, func(a, b TagRef) int { return cmp.Compare(a.ID, b.ID) })
	target := pluginRefs[0]

	const otherTargetID = "ほかの記録"
	for _, tt := range []struct {
		name string
		edit func(tag *Tag)
	}{
		{"書き換えていない", nil},
		{"名前を変えた", func(tag *Tag) { tag.Tag = "変えた名前" }},
		{"付け先を変えた", func(tag *Tag) { tag.TargetID = otherTargetID }},
		{"削除した", func(tag *Tag) { tag.IsDeleted = true }},
		// gkill の側だけを見ると「ほかの記録」に付いているが、最新はプラグインの側
		{"付け先を変えた後に、プラグインのタグが新しくなった", func(tag *Tag) {
			tag.TargetID = otherTargetID
			tag.UpdateTime = target.UpdateTime.Add(-time.Hour)
		}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cached := newCachedTagRepoForTargetTest(t, "TAG_TARGET_PLUGIN_TEST")
			for i := range 40 {
				if err := cached.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-%02d", i), "関係の無い記録", "TagA")); err != nil {
					t.Fatalf("AddTagInfo: %v", err)
				}
			}
			if tt.edit != nil {
				edited := makeTag(target.ID, target.TargetID, target.Tag)
				edited.UpdateTime = target.UpdateTime.Add(time.Hour)
				tt.edit(&edited)
				if err := cached.AddTagInfo(ctx, edited); err != nil {
					t.Fatalf("AddTagInfo: %v", err)
				}
			}
			tagReps := TagRepositories{cached, plugin}
			for _, targets := range [][]string{{target.TargetID}, {otherTargetID}, {target.TargetID, otherTargetID}} {
				got, ok, err := tagReps.FindLatestTagRefsOfTargets(ctx, targets)
				if err != nil || !ok {
					t.Fatalf("FindLatestTagRefsOfTargets: ok = %v, err = %v", ok, err)
				}
				if got, want := liveNamesByTarget(got, targets), liveNamesByTarget(allLatestTagRefsOf(t, tagReps), targets); got != want {
					t.Errorf("%v: 全部読んだときと違う\n got = %s\nwant = %s", targets, got, want)
				}
			}
		})
	}
}

// failingTagRefLookup は、付け先から引く読み取りのどれか1つだけが失敗する rep。
type failingTagRefLookup struct {
	*tagRepositoryCachedSQLite3Impl
	rowCountErr, byTargetErr, byIDErr error
}

func (f failingTagRefLookup) approximateTagRowCount(ctx context.Context) (int, error) {
	if f.rowCountErr != nil {
		return 0, f.rowCountErr
	}
	return f.tagRepositoryCachedSQLite3Impl.approximateTagRowCount(ctx)
}

func (f failingTagRefLookup) latestTagRefsByTargetIDs(ctx context.Context, targetIDs []string) ([]TagRef, error) {
	if f.byTargetErr != nil {
		return nil, f.byTargetErr
	}
	return f.tagRepositoryCachedSQLite3Impl.latestTagRefsByTargetIDs(ctx, targetIDs)
}

func (f failingTagRefLookup) latestTagRefsByIDs(ctx context.Context, ids []string) ([]TagRef, error) {
	if f.byIDErr != nil {
		return nil, f.byIDErr
	}
	return f.tagRepositoryCachedSQLite3Impl.latestTagRefsByIDs(ctx, ids)
}

// 読み取りに失敗したら、エラーを返す。捨てると、タグの付いた記録が「タグなし」として出たり、
// ほかの rep にある新しいバージョンを見ずに答えたりする。
func TestFindLatestTagRefsOfTargets_ReturnsReadErrors(t *testing.T) {
	ctx := context.Background()
	cached := newCachedTagRepoForTargetTest(t, "TAG_TARGET_ERROR_TEST")
	for i := range 40 {
		if err := cached.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-%02d", i), fmt.Sprintf("target-%02d", i), "TagA")); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	empty := newCachedTagRepoForTargetTest(t, "TAG_TARGET_ERROR_TEST_EMPTY")
	readErr := errors.New("テストで失敗させた読み取り")
	for name, failing := range map[string]failingTagRefLookup{
		"行数":       {tagRepositoryCachedSQLite3Impl: empty, rowCountErr: readErr},
		"付け先から引く":  {tagRepositoryCachedSQLite3Impl: empty, byTargetErr: readErr},
		"ID で聞き直す": {tagRepositoryCachedSQLite3Impl: empty, byIDErr: readErr},
	} {
		if _, _, err := (TagRepositories{cached, failing}).FindLatestTagRefsOfTargets(ctx, []string{"target-00"}); !errors.Is(err, readErr) {
			t.Errorf("%s: err = %v, want %v", name, err, readErr)
		}
	}
}

// 記録の数がタグの行数の4分の1を超えたら、全部読むほうに任せる。
func TestFindLatestTagRefsOfTargets_GivesUpForManyTargets(t *testing.T) {
	ctx := context.Background()
	cached := newCachedTagRepoForTargetTest(t, "TAG_TARGET_LIMIT_TEST")
	for i := range 4 * tagRowsPerTargetLookup {
		if err := cached.AddTagInfo(ctx, makeTag(fmt.Sprintf("tag-%02d", i), fmt.Sprintf("target-%02d", i), "TagA")); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	empty := newCachedTagRepoForTargetTest(t, "TAG_TARGET_LIMIT_TEST_EMPTY")
	targets := func(count int) []string {
		ids := []string{}
		for i := range count {
			ids = append(ids, fmt.Sprintf("target-%02d", i))
		}
		return ids
	}
	for _, tt := range []struct {
		name     string
		tagReps  TagRepositories
		targets  []string
		wantOK   bool
		wantRefs int
	}{
		{"0件なら何も読まない", TagRepositories{cached}, nil, true, 0},
		{"上限ちょうど", TagRepositories{cached}, targets(4), true, 4},
		{"上限より1件多い", TagRepositories{cached}, targets(5), false, 0},
		// 行数は全部の rep の合計で比べる
		{"後ろの rep が空で、上限ちょうど", TagRepositories{cached, empty}, targets(4), true, 4},
		{"前の rep が空で、上限ちょうど", TagRepositories{empty, cached}, targets(4), true, 4},
		{"付け先から引けない rep が混ざる", TagRepositories{cached, newTempTagRepo(t)}, targets(1), false, 0},
	} {
		refs, ok, err := tt.tagReps.FindLatestTagRefsOfTargets(ctx, tt.targets)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if ok != tt.wantOK || len(refs) != tt.wantRefs {
			t.Errorf("%s: ok = %v, %d件, want ok = %v, %d件", tt.name, ok, len(refs), tt.wantOK, tt.wantRefs)
		}
	}
	if !(TagRepositories{cached}).CanLookUpByTarget() || (TagRepositories{cached, newTempTagRepo(t)}).CanLookUpByTarget() {
		t.Error("CanLookUpByTarget が rep の種類に合っていない")
	}
}

// 値が maxIDsPerFindQuery を超えても、分けて読む。
func TestLatestTagRefsByTargetIDs_SplitsManyValues(t *testing.T) {
	ctx := context.Background()
	cached := newCachedTagRepoForTargetTest(t, "TAG_TARGET_CHUNK_TEST")
	targets := []string{}
	// 分けずに1つの SQL にすると SQLite の変数の上限（32766個）を超える数にする。少ないと、分けなくても成功してしまう
	const lastIndex = 9 * maxIDsPerFindQuery
	for i := range lastIndex + 1 {
		targets = append(targets, fmt.Sprintf("target-%05d", i))
	}
	want := []string{}
	for _, i := range []int{0, maxIDsPerFindQuery - 1, maxIDsPerFindQuery, lastIndex} {
		want = append(want, targets[i])
		if err := cached.AddTagInfo(ctx, makeTag("tag-"+targets[i], targets[i], "TagA")); err != nil {
			t.Fatalf("AddTagInfo: %v", err)
		}
	}
	refs, err := cached.latestTagRefsByTargetIDs(ctx, targets)
	if err != nil {
		t.Fatalf("latestTagRefsByTargetIDs: %v", err)
	}
	got := []string{}
	for _, ref := range refs {
		got = append(got, ref.TargetID)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("付け先 = %v, want %v", got, want)
	}
}

// どちらの引き方でも索引を使う。使わないと、エラーも出ないまま毎回全行を調べる。
func TestLatestTagRefsInSQL_UsesIndexes(t *testing.T) {
	cached := newCachedTagRepoForTargetTest(t, "TAG_TARGET_PLAN_TEST")
	seedTagTableForBench(t, cached.cachedDB, cached.dbName, 5000)
	for _, isAnalyzed := range []bool{false, true} {
		if isAnalyzed {
			if _, err := cached.cachedDB.Exec("ANALYZE"); err != nil {
				t.Fatalf("ANALYZE: %v", err)
			}
		}
		for columnName, indexName := range map[string]string{"TARGET_ID": "TARGET_ID_UNIX", "ID": "ID_UPDATE_TIME_UNIX"} {
			for _, valueCount := range []int{1, 500} {
				args := make([]any, valueCount)
				for i := range args {
					args[i] = fmt.Sprintf("value-%d", i)
				}
				plan := queryPlanOf(t, cached.cachedDB, latestTagRefsInSQL(cached.dbName, columnName, valueCount), args)
				if strings.Contains(plan, "SCAN") || !strings.Contains(plan, "SEARCH TAG1 USING INDEX INDEX_"+cached.dbName+"_"+indexName) {
					t.Errorf("ANALYZE=%v %s %d個: 索引を使っていない\n%s", isAnalyzed, columnName, valueCount, plan)
				}
			}
		}
	}
}

func queryPlanOf(t *testing.T, db *sql.DB, query string, args []any) string {
	t.Helper()
	rows, err := db.Query("EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("EXPLAIN QUERY PLAN: %v", err)
	}
	defer rows.Close()
	lines := []string{}
	for rows.Next() {
		id, parent, notUsed, detail := 0, 0, 0, ""
		if err := rows.Scan(&id, &parent, &notUsed, &detail); err != nil {
			t.Fatalf("Scan: %v", err)
		}
		lines = append(lines, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows.Err: %v", err)
	}
	return strings.Join(lines, "\n")
}

// seedTagTableForBench は、記録2件につきタグ3つ、名前は200種類の合成データを、キャッシュのタグ表へ直接入れる。
// 付け先は benchTagTargetID、値の並びは実データの UUID と同じくばらばらにする。
func seedTagTableForBench(tb testing.TB, db *sql.DB, dbName string, count int) {
	tb.Helper()
	if _, err := db.Exec(`
WITH RECURSIVE numbers(n) AS (SELECT 0 UNION ALL SELECT n + 1 FROM numbers WHERE n < ? - 1)
INSERT INTO `+sqlite3impl.QuoteIdent(dbName)+` (
  IS_DELETED, ID, TARGET_ID, TAG, CREATE_APP, CREATE_USER, CREATE_DEVICE, UPDATE_APP, UPDATE_DEVICE, UPDATE_USER, REP_NAME,
  RELATED_TIME_UNIX, CREATE_TIME_UNIX, UPDATE_TIME_UNIX
)
SELECT
  0, printf('%08x-tag-%08d', (n * 2654435761) % 4294967296, n), printf('%08x-target-%08d', ((n * 2 / 3) * 2654435761) % 4294967296, n * 2 / 3), printf('タグ%03d', n % 200),
  'test', 'testuser', 'test', 'test', 'test', 'testuser', 'test', 1700000000 + n * 60, 1700000000 + n * 60, 1700000000 + n * 60
FROM numbers`, count); err != nil {
		tb.Fatalf("seed tag table: %v", err)
	}
}

func benchTagTargetID(n int) string {
	return fmt.Sprintf("%08x-target-%08d", (n*2654435761)%4294967296, n)
}

// 記録の数とタグの数を変えて、付け先から引く読み方と全部読む読み方を比べる。tagRowsPerTargetLookup の根拠。
func BenchmarkTagReadOfTargets(b *testing.B) {
	ctx := context.Background()
	for _, tagCount := range []int{20_000, 200_000} {
		cacheDB, err := sql.Open("sqlite", ":memory:")
		if err != nil {
			b.Fatalf("open: %v", err)
		}
		cacheDB.SetMaxOpenConns(1)
		rep, err := NewTagRepositoryCachedSQLite3Impl(ctx, TagRepositories{}, cacheDB, &sync.RWMutex{}, "TAG_TARGET_BENCH")
		if err != nil {
			b.Fatalf("NewTagRepositoryCachedSQLite3Impl: %v", err)
		}
		cached := rep.(*tagRepositoryCachedSQLite3Impl)
		seedTagTableForBench(b, cacheDB, cached.dbName, tagCount)
		if _, err := cacheDB.Exec("ANALYZE"); err != nil {
			b.Fatalf("ANALYZE: %v", err)
		}
		b.Run(fmt.Sprintf("tags=%d/all", tagCount), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := cached.findLatestTagRefs(ctx); err != nil {
					b.Fatal(err)
				}
			}
		})
		for _, targetCount := range []int{100, 1000, tagCount / tagRowsPerTargetLookup} {
			targetIDs := []string{}
			for i := range targetCount {
				targetIDs = append(targetIDs, benchTagTargetID(i*7%(tagCount*2/3)))
			}
			b.Run(fmt.Sprintf("tags=%d/targets=%d", tagCount, targetCount), func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := cached.latestTagRefsByTargetIDs(ctx, targetIDs); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
		_ = cacheDB.Close()
	}
}
