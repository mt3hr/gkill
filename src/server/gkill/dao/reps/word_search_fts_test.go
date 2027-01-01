package reps

// ワード検索の索引（word_search_fts.go。ADR-0231）が検索の結果を変えないことの検査。
//
// 8種類のキャッシュ rep で、同じ合成データ・同じ検索条件を
//   1. 索引なし（今の LIKE だけ）
//   2. メモリの索引
//   3. ディスクの索引
// の3つで流し、返る記録（ID・更新時刻・種類・関連時刻）の集合が同じことを確かめる。
// 索引が実際に使われた（候補の条件を足した）ことも数えて確かめるので、索引が働かずに一致しているだけ、にはならない。

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// wordSearchFTSFixture は種類ごとのテストの組み立て。
type wordSearchFTSFixture struct {
	kind string
	// newRep は空のキャッシュ rep を作る
	newRep func(t *testing.T) any
	// add は1行足す。text を対象列へ入れる（列が複数なら分けて入れる）
	add func(ctx context.Context, rep any, id string, text string, number string, updateTime time.Time) error
}

var wordSearchFTSBaseTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.Local)

func wordSearchFTSFixtures() []wordSearchFTSFixture {
	return []wordSearchFTSFixture{
		{
			kind: "KMEMO",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempKmemoRepo(t), NewKmemoRepositoryCachedSQLite3Impl, "KMEMO_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				kmemo := makeKmemo(id, text)
				kmemo.RelatedTime, kmemo.CreateTime, kmemo.UpdateTime = updateTime, updateTime, updateTime
				return rep.(KmemoRepository).AddKmemoInfo(ctx, kmemo)
			},
		},
		{
			kind: "URLOG",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempURLogRepo(t), NewURLogRepositoryCachedSQLite3Impl, "URLOG_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				first, second, third := splitIntoThree(text)
				urlog := URLog{ID: id, URL: "https://example.com/" + first, Title: second, Description: third, DataType: "urlog",
					RelatedTime: updateTime, CreateTime: updateTime, UpdateTime: updateTime, CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "test_user", UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "test_user"}
				return rep.(URLogRepository).AddURLogInfo(ctx, urlog)
			},
		},
		{
			kind: "NLOG",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempNlogRepo(t), NewNlogRepositoryCachedSQLite3Impl, "NLOG_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				first, second, _ := splitIntoThree(text)
				nlog := Nlog{ID: id, Title: first, Shop: second, Amount: json.Number(number), DataType: "nlog",
					RelatedTime: updateTime, CreateTime: updateTime, UpdateTime: updateTime, CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "test_user", UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "test_user"}
				return rep.(NlogRepository).AddNlogInfo(ctx, nlog)
			},
		},
		{
			kind: "TIMEIS",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempTimeIsRepo(t), NewTimeIsRepositoryCachedSQLite3Impl, "TIMEIS_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				end := updateTime.Add(time.Hour)
				timeis := TimeIs{ID: id, Title: text, StartTime: updateTime, EndTime: &end, DataType: "timeis",
					CreateTime: updateTime, UpdateTime: updateTime, CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "test_user", UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "test_user"}
				return rep.(TimeIsRepository).AddTimeIsInfo(ctx, timeis)
			},
		},
		{
			kind: "KC",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempKCRepo(t), NewKCRepositoryCachedSQLite3Impl, "KC_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				kc := KC{ID: id, Title: text, NumValue: json.Number(number), DataType: "kc",
					RelatedTime: updateTime, CreateTime: updateTime, UpdateTime: updateTime, CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "test_user", UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "test_user"}
				return rep.(KCRepository).AddKCInfo(ctx, kc)
			},
		},
		{
			kind: "MI",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempMiRepo(t), NewMiRepositoryCachedSQLite3Impl, "MI_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				first, second, _ := splitIntoThree(text)
				mi := makeMi(id, first)
				mi.BoardName = second
				mi.CreateTime, mi.UpdateTime = updateTime, updateTime
				start, end := updateTime.Add(time.Hour), updateTime.Add(2*time.Hour)
				mi.EstimateStartTime, mi.EstimateEndTime = &start, &end
				return rep.(MiRepository).AddMiInfo(ctx, mi)
			},
		},
		{
			kind: "TEXT",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempTextRepo(t), NewTextRepositoryCachedSQLite3Impl, "TEXT_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				value := makeText(id, "target-"+id, text)
				value.RelatedTime, value.CreateTime, value.UpdateTime = updateTime, updateTime, updateTime
				return rep.(TextRepository).AddTextInfo(ctx, value)
			},
		},
		{
			kind: "NOTIFICATION",
			newRep: func(t *testing.T) any {
				return newWordSearchFTSCachedRep(t, newTempNotificationRepo(t), NewNotificationRepositoryCachedSQLite3Impl, "NOTIFICATION_CACHE")
			},
			add: func(ctx context.Context, rep any, id, text, number string, updateTime time.Time) error {
				notification := Notification{ID: id, TargetID: "target-" + id, Content: text, NotificationTime: updateTime,
					CreateTime: updateTime, UpdateTime: updateTime, CreateApp: "test_app", CreateDevice: "test_device", CreateUser: "test_user", UpdateApp: "test_app", UpdateDevice: "test_device", UpdateUser: "test_user"}
				return rep.(NotificationRepository).AddNotificationInfo(ctx, notification)
			},
		},
	}
}

var wordSearchFTSTestDBSeq atomic.Int64

// openWordSearchFTSTestCacheDB は本番と同じ形（共有キャッシュのメモリ DB・複数接続）のキャッシュ DB を開く。
// openMemoryDB（:memory:）は接続ごとに別の DB になるので、索引を作る処理が別の接続で読むと表が見えない。
func openWordSearchFTSTestCacheDB(t testing.TB) *sql.DB {
	t.Helper()
	name := fmt.Sprintf("file:word_search_fts_test_cache_%d?mode=memory&cache=shared&_txlock=immediate&_pragma=busy_timeout(6000)", wordSearchFTSTestDBSeq.Add(1))
	db, err := sql.Open("sqlite", name)
	if err != nil {
		t.Fatalf("open cache db: %v", err)
	}
	db.SetMaxIdleConns(4)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	t.Cleanup(func() { db.Close() })
	return db
}

func newWordSearchFTSCachedRep[B any, R any](t testing.TB, base B, construct func(context.Context, B, *sql.DB, *sync.RWMutex, string) (R, error), name string) any {
	t.Helper()
	ctx := context.Background()
	repo, err := construct(ctx, base, openWordSearchFTSTestCacheDB(t), &sync.RWMutex{}, name)
	if err != nil {
		t.Fatalf("new cached %s: %v", name, err)
	}
	if closer, ok := any(repo).(interface{ Close(context.Context) error }); ok {
		t.Cleanup(func() { closer.Close(ctx) })
	}
	return repo
}

func splitIntoThree(text string) (string, string, string) {
	runes := []rune(text)
	a, b := len(runes)/3, 2*len(runes)/3
	return string(runes[:a]), string(runes[a:b]), string(runes[b:])
}

// wordSearchFTSTexts は合成データの文（実データではない）。大小・全角・アクセント・ワイルドカードの文字・引用符・改行を混ぜる
var wordSearchFTSTexts = []string{
	"今日は珈琲を飲んだ。SQLite のメモ",
	"散歩して読書した sqlite memo",
	"ＳＱＬｉｔｅ の全角メモ",
	"École で会議 ÉCOLE",
	"進み具合 100% 達成 50%_off",
	`パス C:\path\to と "引用" の文`,
	"改行\nを含む\n文です",
	"珍しい合言葉XYZ を書いた",
	"短い",
	"ﬁle と file と FILE",
	"αβγδ ギリシャ文字 ΑΒΓΔ",
	"同じ語 同じ語 同じ語",
}

var wordSearchFTSNumbers = []string{"1200", "-500", "12.5", "0", "100"}

func wordSearchFTSQueries() map[string]*find.FindQuery {
	words := func(and bool, w ...string) *find.FindQuery {
		q := makeDefaultFindQuery()
		q.Words = w
		q.WordsAnd = and
		return q
	}
	queries := map[string]*find.FindQuery{
		"3文字":           words(true, "合言葉"),
		"よく出る語":         words(true, "メモ"),
		"大小":            words(true, "sqlite"),
		"大小2":           words(true, "SQLITE"),
		"全角":            words(true, "ｓｑｌｉｔｅ"),
		"アクセント":         words(true, "école"),
		"ギリシャ文字":        words(true, "αβγ"),
		"合字":            words(true, "file"),
		"パーセント":         words(true, "100%"),
		"ワイルドカード":       words(true, "50%_"),
		"円記号":           words(true, `C:\path`),
		"引用符":           words(true, `"引用"`),
		"改行":            words(true, "改行\nを"),
		"無い語":           words(true, "存在しない語"),
		"1文字":           words(true, "語"),
		"ID の前方一致を見る長さ": words(true, "fts-0000"),
		"AND":           words(true, "珈琲を", "SQLite"),
		"AND 短い語を含む":    words(true, "珈琲", "SQLite"),
		"OR":            words(false, "合言葉", "ギリシャ"),
		"OR 短い語を含む":     words(false, "合言葉", "語"),
		"数値":            words(true, "1200"),
		"数値マイナス":        words(true, "-500"),
		"小数":            words(true, "12.5"),
		"同じ語の繰り返し":      words(true, "同じ語 同じ語"),
		"空の語の並び（語の条件なし）": words(true),
	}
	skip := words(true, "珍しい合言葉XYZ")
	skip.WordsSkipIDMatch = true
	queries["ID を見ない7文字以上"] = skip
	not := words(true, "SQLite")
	not.NotWords = []string{"珈琲"}
	queries["除外語"] = not
	history := words(true, "版の文")
	history.OnlyLatestData = false
	queries["全バージョン"] = history
	return queries
}

// seedWordSearchFTS は合成データを入れる。1割の記録は古いバージョンも持つ（最新版の判定が効くように）。
func seedWordSearchFTS(t *testing.T, fixture wordSearchFTSFixture, rep any, from int, count int) {
	t.Helper()
	ctx := context.Background()
	for i := from; i < from+count; i++ {
		id := fmt.Sprintf("fts-%08d", i)
		text := wordSearchFTSTexts[i%len(wordSearchFTSTexts)] + fmt.Sprintf(" 番号%d", i)
		number := wordSearchFTSNumbers[i%len(wordSearchFTSNumbers)]
		updateTime := wordSearchFTSBaseTime.Add(time.Duration(i) * time.Minute)
		if i%10 == 3 {
			if err := fixture.add(ctx, rep, id, "古い版の文 "+text, number, updateTime.Add(-30*time.Second)); err != nil {
				t.Fatalf("%s: failed to seed old version: %v", fixture.kind, err)
			}
		}
		if err := fixture.add(ctx, rep, id, text, number, updateTime); err != nil {
			t.Fatalf("%s: failed to seed: %v", fixture.kind, err)
		}
	}
}

// wordSearchFTSResultKeys は FindKyous の結果を、比べられる文字列の並びにする。
func wordSearchFTSResultKeys(t *testing.T, rep any, query *find.FindQuery) []string {
	t.Helper()
	ctx := context.Background()
	keys := []string{}
	switch r := rep.(type) {
	case TextRepository:
		texts, err := r.FindTexts(ctx, query)
		if err != nil {
			t.Fatalf("FindTexts: %v", err)
		}
		for _, text := range texts {
			keys = append(keys, fmt.Sprintf("%s@%d@text@%d", text.ID, text.UpdateTime.Unix(), text.RelatedTime.Unix()))
		}
	case NotificationRepository:
		notifications, err := r.FindNotifications(ctx, query)
		if err != nil {
			t.Fatalf("FindNotifications: %v", err)
		}
		for _, notification := range notifications {
			keys = append(keys, fmt.Sprintf("%s@%d@notification@%d", notification.ID, notification.UpdateTime.Unix(), notification.NotificationTime.Unix()))
		}
	case Repository:
		result, err := r.FindKyous(ctx, query)
		if err != nil {
			t.Fatalf("FindKyous: %v", err)
		}
		for _, kyous := range result {
			for _, kyou := range kyous {
				keys = append(keys, fmt.Sprintf("%s@%d@%s@%d", kyou.ID, kyou.UpdateTime.Unix(), kyou.DataType, kyou.RelatedTime.Unix()))
			}
		}
	default:
		t.Fatalf("未対応の rep: %T", rep)
	}
	slices.Sort(keys)
	return keys
}

// attachTestWordSearchFTS は索引を付けて、作り終わるまで待つ。
func attachTestWordSearchFTS(t testing.TB, rep any, db *sql.DB, kind string) *wordSearchFTS {
	t.Helper()
	target := rep.(wordSearchFTSTarget)
	cacheDB, cacheTable, cacheMutex, columns := target.wordSearchFTSSource()
	fts, err := newWordSearchFTS(context.Background(), db, "WORD_SEARCH_FTS_"+kind, cacheDB, cacheTable, cacheMutex, columns)
	if err != nil {
		t.Fatalf("%s: newWordSearchFTS: %v", kind, err)
	}
	// 索引を引くのが遅れて今の検索に戻ると「索引で絞ったこと」を確かめられないので、CPU が混んでいても戻らない長さにする
	fts.queryTimeout = time.Minute
	t.Cleanup(fts.close)
	target.setWordSearchFTS(fts)
	fts.startCatchUp()
	waitWordSearchFTSBuilt(t, fts)
	return fts
}

// waitWordSearchFTSBuilt は、キャッシュ表の全行が索引に入るまで待つ。
func waitWordSearchFTSBuilt(t testing.TB, fts *wordSearchFTS) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Minute)
	for {
		var maxRowid sql.NullInt64
		fts.cacheMutex.RLock()
		err := fts.cacheDB.QueryRow(`SELECT max(rowid) FROM ` + fts.cacheTable).Scan(&maxRowid)
		fts.cacheMutex.RUnlock()
		if err != nil {
			t.Fatalf("max rowid: %v", err)
		}
		state := fts.state.Load()
		if state.cleared && maxRowid.Valid && state.indexedUpTo >= maxRowid.Int64 && !fts.building.Load() {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: 索引が作り終わらない（state=%+v max=%v）", fts.cacheTable, *state, maxRowid)
		}
		fts.startCatchUp()
		time.Sleep(10 * time.Millisecond)
	}
}

func openTestWordSearchFTSMemoryDB(t testing.TB, name string) *sql.DB {
	t.Helper()
	db, err := openWordSearchFTSMemoryDB("testuser_"+strings.ReplaceAll(t.Name(), "/", "_"), name)
	if err != nil {
		t.Fatalf("openWordSearchFTSMemoryDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

func openTestWordSearchFTSFileDB(t testing.TB, name string) *sql.DB {
	t.Helper()
	db, err := openWordSearchFTSFileDB(filepath.Join(t.TempDir(), name+".db"))
	if err != nil {
		t.Fatalf("openWordSearchFTSFileDB: %v", err)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// 3つの方式（索引なし・メモリ・ディスク）で、8種類とも同じ結果になること。
func TestWordSearchFTS_SameResultsInThreeModes(t *testing.T) {
	queries := wordSearchFTSQueries()
	names := make([]string, 0, len(queries))
	for name := range queries {
		names = append(names, name)
	}
	slices.Sort(names)

	for _, fixture := range wordSearchFTSFixtures() {
		t.Run(fixture.kind, func(t *testing.T) {
			rep := fixture.newRep(t)
			seedWordSearchFTS(t, fixture, rep, 0, 300)

			want := map[string][]string{}
			for _, name := range names {
				want[name] = wordSearchFTSResultKeys(t, rep, queries[name])
			}
			if len(want["3文字"]) == 0 || len(want["よく出る語"]) == 0 {
				t.Fatalf("合成データが検索に一致していない（テストが意味を持たない）")
			}

			for _, mode := range []struct {
				name string
				db   *sql.DB
			}{
				{"メモリ", openTestWordSearchFTSMemoryDB(t, fixture.kind)},
				{"ディスク", openTestWordSearchFTSFileDB(t, fixture.kind)},
			} {
				fts := attachTestWordSearchFTS(t, rep, mode.db, fixture.kind)
				for _, name := range names {
					if got := wordSearchFTSResultKeys(t, rep, queries[name]); !slices.Equal(got, want[name]) {
						t.Errorf("%s %s: 索引なし %d 件 / 索引あり %d 件\nwant=%v\ngot=%v", mode.name, name, len(want[name]), len(got), want[name], got)
					}
				}
				if fts.appliedCount.Load() == 0 {
					t.Errorf("%s: 索引が一度も使われなかった（対象列が検索関数と違う・語の判定が誤っているなど）", mode.name)
				}
				rep.(wordSearchFTSTarget).setWordSearchFTS(nil)
			}
		})
	}
}

// 索引を作ったあとに足した行も、索引に入る前から検索で見つかること（rowid > 索引済みの上限）。
// キャッシュ表を作り直した（invalidate）直後も結果が変わらないこと。
func TestWordSearchFTS_NewRowsAndInvalidate(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	seedWordSearchFTS(t, fixture, rep, 0, 100)
	fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")

	query := makeDefaultFindQuery()
	query.Words = []string{"足した語"}
	query.WordsAnd = true

	// 裏の追いつきを止めて、索引に入っていない行を作る
	fts.building.Store(true)
	if err := fixture.add(context.Background(), rep, "fts-new", "後から足した語の文", "1", wordSearchFTSBaseTime.Add(time.Hour*1000)); err != nil {
		t.Fatalf("add: %v", err)
	}
	before := fts.appliedCount.Load()
	if got := wordSearchFTSResultKeys(t, rep, query); len(got) != 1 {
		t.Fatalf("索引に入る前の行が見つからない: %v", got)
	}
	if fts.appliedCount.Load() == before {
		t.Fatalf("索引が使われていない（このテストが意味を持たない）")
	}
	fts.building.Store(false)
	waitWordSearchFTSBuilt(t, fts)
	if got := wordSearchFTSResultKeys(t, rep, query); len(got) != 1 {
		t.Fatalf("索引に入ったあとの行が見つからない: %v", got)
	}

	// 作り直しの直後（索引の表を消す前）も、結果は変わらない
	impl := rep.(*kmemoRepositoryCachedSQLite3Impl)
	fts.building.Store(true)
	impl.m.Lock()
	fts.invalidate()
	impl.m.Unlock()
	if got := wordSearchFTSResultKeys(t, rep, query); len(got) != 1 {
		t.Fatalf("作り直しの直後に行が見つからない: %v", got)
	}
	fts.building.Store(false)
	waitWordSearchFTSBuilt(t, fts)
	if got := wordSearchFTSResultKeys(t, rep, query); len(got) != 1 {
		t.Fatalf("作り直しのあとに行が見つからない: %v", got)
	}
}

// UpdateCache でキャッシュ表を入れ直す（rowid が変わる）と索引を作り直し、結果が変わらないこと。
func TestWordSearchFTS_UpdateCacheRebuildsIndex(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempKmemoRepo(t)
	for i := range 50 {
		kmemo := makeKmemo(fmt.Sprintf("base-%04d", i), fmt.Sprintf("下層の文 %d 珈琲豆", i))
		kmemo.UpdateTime = wordSearchFTSBaseTime.Add(time.Duration(i) * time.Minute)
		if err := baseRepo.AddKmemoInfo(ctx, kmemo); err != nil {
			t.Fatalf("add base: %v", err)
		}
	}
	cacheDB := openWordSearchFTSTestCacheDB(t)
	repo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, cacheDB, &sync.RWMutex{}, "KMEMO_CACHE")
	if err != nil {
		t.Fatalf("new cached: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	// キャッシュ表だけにある行（UpdateCache で消える）を先に入れて、索引を作る
	for i := range 50 {
		if err := repo.AddKmemoInfo(ctx, makeKmemo(fmt.Sprintf("cache-only-%04d", i), "キャッシュだけの珈琲豆")); err != nil {
			t.Fatalf("add cache: %v", err)
		}
	}
	fts := attachTestWordSearchFTS(t, repo, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	generation := fts.state.Load().generation

	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	if fts.state.Load().generation == generation {
		t.Fatalf("UpdateCache で索引が無効にならなかった")
	}
	waitWordSearchFTSBuilt(t, fts)

	query := makeDefaultFindQuery()
	query.Words = []string{"珈琲豆"}
	query.WordsAnd = true
	got := wordSearchFTSResultKeys(t, repo, query)
	repo.(wordSearchFTSTarget).setWordSearchFTS(nil)
	want := wordSearchFTSResultKeys(t, repo, query)
	if !slices.Equal(got, want) || len(want) != 50 {
		t.Fatalf("UpdateCache のあと: 索引あり %d 件 / なし %d 件", len(got), len(want))
	}
}

// UpdateCache が行を足しただけなら、索引を作り直さずに使い続け、足した行も見つかること。
func TestWordSearchFTS_UpdateCacheKeepsIndexWhenOnlyAddingRows(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempKmemoRepo(t)
	addToBase := func(id string) {
		t.Helper()
		if err := baseRepo.AddKmemoInfo(ctx, makeKmemo(id, "珈琲豆を買う")); err != nil {
			t.Fatalf("add base: %v", err)
		}
	}
	for i := range 20 {
		addToBase(fmt.Sprintf("before-%04d", i))
	}
	repo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, openWordSearchFTSTestCacheDB(t), &sync.RWMutex{}, "KMEMO_CACHE")
	if err != nil {
		t.Fatalf("new cached: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("1回目の UpdateCache: %v", err)
	}
	fts := attachTestWordSearchFTS(t, repo, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	generation := fts.state.Load().generation

	addToBase("after-0000")
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("2回目の UpdateCache: %v", err)
	}
	if got := fts.state.Load().generation; got != generation {
		t.Errorf("行を足しただけなのに索引を作り直した（世代 %d → %d）", generation, got)
	}
	query := makeDefaultFindQuery()
	query.Words, query.WordsAnd = []string{"珈琲豆"}, true
	for _, step := range []string{"足した行が索引に入る前", "足した行が索引に入った後"} {
		applied := fts.appliedCount.Load()
		if got := wordSearchFTSResultKeys(t, repo, query); len(got) != 21 {
			t.Errorf("%s: %d 件, want 21 件", step, len(got))
		}
		if fts.appliedCount.Load() == applied {
			t.Errorf("%s: 索引が使われていない", step)
		}
		waitWordSearchFTSBuilt(t, fts)
	}
}

// 索引の DB が使えなくなっても、今の検索に戻って結果が変わらないこと。
func TestWordSearchFTS_FallsBackWhenIndexFails(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	seedWordSearchFTS(t, fixture, rep, 0, 60)
	query := wordSearchFTSQueries()["3文字"]
	want := wordSearchFTSResultKeys(t, rep, query)

	db := openTestWordSearchFTSFileDB(t, "KMEMO")
	attachTestWordSearchFTS(t, rep, db, "KMEMO")
	if _, err := db.Exec(`DROP TABLE WORD_SEARCH_FTS_KMEMO`); err != nil {
		t.Fatalf("drop: %v", err)
	}
	if got := wordSearchFTSResultKeys(t, rep, query); !slices.Equal(got, want) {
		t.Fatalf("索引の表が無いとき: %v / want %v", got, want)
	}
	db.Close()
	if got := wordSearchFTSResultKeys(t, rep, query); !slices.Equal(got, want) {
		t.Fatalf("索引の DB を閉じたとき: %v / want %v", got, want)
	}
}

// 索引を引くのを長く待たされるとき（裏の作り直しが接続を使っているとき）は、待つのをやめて元の検索に戻り、結果が変わらないこと。
func TestWordSearchFTS_FallsBackWhenIndexIsBusy(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	seedWordSearchFTS(t, fixture, rep, 0, 60)
	query := wordSearchFTSQueries()["3文字"]
	want := wordSearchFTSResultKeys(t, rep, query)
	fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	fts.queryTimeout = wordSearchFTSQueryTimeout

	// メモリの索引の接続は1本だけなので、使ったままにすると、索引を引く側が待たされる
	conn, err := fts.ftsDB.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	release := sync.OnceFunc(func() { _ = conn.Close() })
	defer release()
	before := fts.appliedCount.Load()
	found := make(chan int, 1)
	go func() {
		result, err := rep.(Repository).FindKyous(context.Background(), query)
		if err != nil {
			t.Errorf("FindKyous: %v", err)
		}
		found <- len(result)
	}()
	select {
	case got := <-found:
		if got != len(want) || got == 0 {
			t.Errorf("索引を引けないとき: %d 件, want %d 件", got, len(want))
		}
	case <-time.After(30 * time.Second):
		t.Fatal("索引の接続が空くまで検索が終わらない")
	}
	if got := fts.appliedCount.Load(); got != before {
		t.Errorf("引けなかった索引で絞ったことになっている: %d 回", got-before)
	}

	// 空けば、また索引を使う
	release()
	if got := wordSearchFTSResultKeys(t, rep, query); !slices.Equal(got, want) || fts.appliedCount.Load() == before {
		t.Errorf("接続が空いた後: %d 件（索引を使った回数 %d）, want %d 件で索引を使う", len(got), fts.appliedCount.Load()-before, len(want))
	}
}

// 候補が多すぎる語（よく出てくる語）では索引で絞らず、元の検索のままにする。境目の前後で結果が欠けないこと。
func TestWordSearchFTS_FallsBackWhenTooManyCandidates(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	add := func(i int) {
		t.Helper()
		if err := fixture.add(context.Background(), rep, fmt.Sprintf("fts-%08d", i), fmt.Sprintf("よく出る語 %d", i), "1", wordSearchFTSBaseTime.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	for i := range wordSearchFTSMinCandidateCap {
		add(i)
	}
	fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	query := makeDefaultFindQuery()
	query.Words, query.WordsAnd = []string{"よく出る語"}, true

	for _, tt := range []struct {
		name        string
		count       int
		wantApplied int64
	}{
		{"上限ちょうど", wordSearchFTSMinCandidateCap, 1},
		{"上限より1件多い", wordSearchFTSMinCandidateCap + 1, 0},
	} {
		if tt.count > wordSearchFTSMinCandidateCap {
			add(wordSearchFTSMinCandidateCap)
			waitWordSearchFTSBuilt(t, fts)
		}
		before := fts.appliedCount.Load()
		if got := wordSearchFTSResultKeys(t, rep, query); len(got) != tt.count {
			t.Errorf("%s: %d 件, want %d 件", tt.name, len(got), tt.count)
		}
		if got := fts.appliedCount.Load() - before; got != tt.wantApplied {
			t.Errorf("%s: 索引で絞った回数 = %d, want %d", tt.name, got, tt.wantApplied)
		}
	}
}

// ディスクの索引のファイルが壊れていても、消して作り直して使えること。
func TestWordSearchFTS_BrokenFileIsRecreated(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t).(wordSearchFTSTarget)

	orig := gkill_options.CacheDir
	gkill_options.CacheDir = t.TempDir()
	t.Cleanup(func() { gkill_options.CacheDir = orig })
	dir, err := UserCacheDir(wordSearchFTSCacheName, "testuser")
	if err != nil {
		t.Fatalf("UserCacheDir: %v", err)
	}
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "KMEMO.db"), []byte("これは SQLite のファイルではない"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	handle, err := openWordSearchFTS(context.Background(), "testuser", "KMEMO", false, rep)
	if err != nil {
		t.Fatalf("壊れたファイルを作り直せなかった: %v", err)
	}
	handle.fts.close()
	handle.db.Close()
}

// 検索・追加・作り直しを同時に走らせても、結果が欠けないこと（-race でも見る）。
func TestWordSearchFTS_ConcurrentSearchAndWrites(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	seedWordSearchFTS(t, fixture, rep, 0, 200)
	query := wordSearchFTSQueries()["3文字"]
	seeded := wordSearchFTSResultKeys(t, rep, query) // 索引を付ける前の、最初からある行の結果
	fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	impl := rep.(*kmemoRepositoryCachedSQLite3Impl)

	var wg sync.WaitGroup
	errs := make(chan string, 100)
	wg.Go(func() {
		for i := range 100 {
			if err := fixture.add(context.Background(), rep, fmt.Sprintf("fts-c-%04d", i), "珍しい合言葉XYZ 同時", "1", wordSearchFTSBaseTime.Add(time.Duration(10000+i)*time.Minute)); err != nil {
				errs <- err.Error()
				return
			}
			if i%25 == 0 {
				impl.m.Lock()
				fts.invalidate()
				impl.m.Unlock()
			}
		}
	})
	for range 4 {
		wg.Go(func() {
			for range 50 {
				result, err := rep.(Repository).FindKyous(context.Background(), query)
				if err != nil {
					errs <- err.Error()
					return
				}
				// 同時に足した行の数は検索の時点で決まらないが、最初からある行は必ず全部含む
				for _, key := range seeded {
					id := strings.SplitN(key, "@", 2)[0]
					if _, exist := result[id]; !exist {
						errs <- "最初からある行が欠けた: " + id
						return
					}
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	waitWordSearchFTSBuilt(t, fts)
	got := wordSearchFTSResultKeys(t, rep, query)
	rep.(wordSearchFTSTarget).setWordSearchFTS(nil)
	if want := wordSearchFTSResultKeys(t, rep, query); !slices.Equal(got, want) || len(want) != len(seeded)+100 {
		t.Fatalf("同時の書き込みのあと: 索引あり %d 件 / なし %d 件（最初からある行 %d 件 + 足した 100 件のはず）", len(got), len(want), len(seeded))
	}
}

// 末尾の ORDER BY の前にだけ条件を入れること（副問い合わせの ORDER BY の中には入れない）。
func TestInsertBeforeTrailingOrderBy(t *testing.T) {
	cases := []struct{ where, want string }{
		{" A = 1 ", " A = 1  AND X "},
		{" A = 1  ORDER BY UPDATE_TIME_UNIX DESC ", " A = 1 AND X   ORDER BY UPDATE_TIME_UNIX DESC "},
		{" A = 1 ORDER BY unixepoch(RELATED_TIME) DESC ", " A = 1 AND X  ORDER BY unixepoch(RELATED_TIME) DESC "},
		{" UPDATE_TIME = ( SELECT UPDATE_TIME FROM T AS I WHERE I.ID = T.ID ORDER BY datetime(I.UPDATE_TIME) DESC LIMIT 1 )", " UPDATE_TIME = ( SELECT UPDATE_TIME FROM T AS I WHERE I.ID = T.ID ORDER BY datetime(I.UPDATE_TIME) DESC LIMIT 1 ) AND X "},
	}
	for _, c := range cases {
		if got := insertBeforeTrailingOrderBy(c.where, " AND X "); got != c.want {
			t.Errorf("insertBeforeTrailingOrderBy(%q) = %q, want %q", c.where, got, c.want)
		}
	}
}

// 候補の条件を足した検索が、キャッシュ表を rowid で引くこと（全行を読まないこと）を、kmemo の検索と同じ SQL のプランで確かめる。
// 索引に入っていない行があるとき（OR rowid > 上限）も同じ。
func TestWordSearchFTS_QueryPlanLooksUpByRowid(t *testing.T) {
	fixture := wordSearchFTSFixtures()[0]
	rep := fixture.newRep(t)
	seedWordSearchFTS(t, fixture, rep, 0, 200)
	fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")
	impl := rep.(*kmemoRepositoryCachedSQLite3Impl)
	for _, onlyLatest := range []bool{true, false} {
		for _, hasNewRows := range []bool{false, true} {
			name := fmt.Sprintf("最新版だけ=%v/索引に無い行=%v", onlyLatest, hasNewRows)
			t.Run(name, func(t *testing.T) {
				if hasNewRows {
					fts.building.Store(true)
					defer func() { fts.building.Store(false); waitWordSearchFTSBuilt(t, fts) }()
					if err := fixture.add(context.Background(), rep, "fts-plan-"+name, "珍しい合言葉XYZ", "1", wordSearchFTSBaseTime.Add(time.Hour*2000)); err != nil {
						t.Fatalf("add: %v", err)
					}
				}
				query := makeDefaultFindQuery()
				query.Words = []string{"合言葉"}
				query.WordsAnd = true
				query.OnlyLatestData = onlyLatest
				table := impl.dbName
				queryArgs := []any{}
				whereCounter := 0
				where, err := sqlite3impl.GenerateFindSQLCommon(query, table, table, &whereCounter, onlyLatest, "RELATED_TIME_UNIX", []string{"CONTENT"}, true, false, false, true, &queryArgs)
				if err != nil {
					t.Fatalf("GenerateFindSQLCommon: %v", err)
				}
				before := fts.appliedCount.Load()
				where = fts.whereWithCandidates(context.Background(), query, table, []string{"CONTENT"}, true, false, where, &queryArgs)
				if fts.appliedCount.Load() == before {
					t.Fatalf("索引が使われていない")
				}
				rows, err := impl.cachedDB.Query(`EXPLAIN QUERY PLAN SELECT ID FROM `+table+` WHERE `+where, queryArgs...)
				if err != nil {
					t.Fatalf("explain: %v", err)
				}
				defer rows.Close()
				plan := []string{}
				for rows.Next() {
					var id, parent, unused int
					var detail string
					if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
						t.Fatalf("scan: %v", err)
					}
					plan = append(plan, detail)
				}
				outer := plan[0]
				if !strings.Contains(outer, "INTEGER PRIMARY KEY") && !strings.Contains(outer, "MULTI-INDEX OR") {
					t.Fatalf("キャッシュ表を rowid で引いていない: %v", plan)
				}
				for _, detail := range plan {
					if strings.HasPrefix(detail, "SCAN "+table) {
						t.Fatalf("キャッシュ表を全部読んでいる: %v", plan)
					}
				}
				t.Logf("%s: %v", name, plan)
			})
		}
	}
}

// MATCH の式の作り方。利用者の入力を FTS5 の検索式として解釈させないこと、使えない語では使わないこと。
func TestWordSearchFTSMatchOfQuery(t *testing.T) {
	cases := []struct {
		name  string
		words []string
		and   bool
		skip  bool
		want  string
		ok    bool
		ids   []string // 索引に入れた行の ID
	}{
		{"3文字", []string{"abc"}, true, false, `("abc")`, true, nil},
		{"4文字は2つの並び", []string{"abcd"}, true, false, `("abc" AND "bcd")`, true, nil},
		{"引用符は重ねる", []string{`a"b`}, true, false, `("a""b")`, true, nil},
		{"演算子に見える語", []string{"AND"}, true, false, `("AND")`, true, nil},
		{"2文字は使わない", []string{"ab"}, true, false, "", false, nil},
		{"AND は使える語だけ", []string{"ab", "xyz"}, true, false, `("xyz")`, true, nil},
		{"OR は1語でも使えなければ使わない", []string{"ab", "xyz"}, false, false, "", false, nil},
		{"OR", []string{"abc", "xyz"}, false, false, `("abc") OR ("xyz")`, true, nil},
		{"7文字以上で ID に当たりうる語は使わない", []string{"abcdefg"}, true, false, "", false, []string{"gfedcba-0123"}},
		{"7文字以上で大小だけ違う ID に当たりうる語は使わない", []string{"ABCDEFG"}, true, false, "", false, []string{"abcd", "EFGH"}},
		{"7文字以上でも ID に無い文字があれば使う", []string{"abcdefg"}, true, false, `("abc" AND "bcd" AND "cde" AND "def" AND "efg")`, true, []string{"abcdef-0123"}},
		{"6文字は ID に出てくる文字だけでも使う", []string{"abcdef"}, true, false, `("abc" AND "bcd" AND "cde" AND "def")`, true, []string{"abcdef-0123"}},
		{"ID を見ないなら7文字以上も使う", []string{"abcdefg"}, true, true, `("abc" AND "bcd" AND "cde" AND "def" AND "efg")`, true, []string{"abcdefg"}},
		{"同じ並びは1つにまとめる", []string{"aaaa"}, true, false, `("aaa")`, true, nil},
		{"語なし", []string{}, true, false, "", false, nil},
		{"NUL 文字を含む語は使わない", []string{wordSearchFTSBeforeNUL + "\x00" + wordSearchFTSAfterNUL}, true, false, "", false, nil},
		{"NUL 文字を含む語は ID を見ないときも使わない", []string{wordSearchFTSBeforeNUL + "\x00" + wordSearchFTSAfterNUL}, true, true, "", false, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var idChars wordSearchFTSIDChars
			for _, id := range c.ids {
				idChars = idChars.with(id)
			}
			got, ok := wordSearchFTSMatchOfQuery(&find.FindQuery{Words: c.words, WordsAnd: c.and, WordsSkipIDMatch: c.skip}, idChars)
			if got != c.want || ok != c.ok {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, ok, c.want, c.ok)
			}
		})
	}
}

// wordSearchFTSLongWordCase は、ID の前方一致も見る長さ（7文字以上）の語の検索条件。
type wordSearchFTSLongWordCase struct {
	name  string
	words []string
	and   bool
	// narrowed は、ID が英数字と「-」だけのときに索引で絞れるか。
	narrowed bool
	// narrowedWithJapaneseID は、日本語の ID が索引に入ったあとも絞れるか。
	narrowedWithJapaneseID bool
}

// wordSearchFTSLongSentence は、3文字の並びの数の上限（wordSearchFTSMaxTrigramsPerWord）をずっと超える長さの文（合成データ）
var wordSearchFTSLongSentence = func() string {
	var builder strings.Builder
	for i := range 40 {
		fmt.Fprintf(&builder, "長い文章の%d番目の節。", i)
	}
	return builder.String()
}()

// wordSearchFTSBeforeNUL と wordSearchFTSAfterNUL は、間に NUL 文字を挟んで1つの語にする（どちらも同じ文字を2回使わない）。
// つなげた語は、等間隔に選んだ並びに NUL 文字が入らない長さになる
const (
	wordSearchFTSBeforeNUL = "いろはにほへとちりぬるをわかよたれそつねならむう"
	wordSearchFTSAfterNUL  = "アイウエオカキクケコサシスセソタチツテトナニヌネノハヒ"
)

func wordSearchFTSLongWordCases() []wordSearchFTSLongWordCase {
	return []wordSearchFTSLongWordCase{
		{"長い文章", []string{wordSearchFTSLongSentence}, true, true, false},
		{"長い文章の1か所だけ違う", []string{strings.Replace(wordSearchFTSLongSentence, "の20番目", "の99番目", 1)}, true, true, false},
		{"日本語", []string{"とても珍しい合言葉"}, true, true, false},
		{"ID に無い英字がある", []string{"合言葉XYZ を"}, true, true, true},
		{"空白がある", []string{"and bead"}, true, true, true},
		{"ID に出てくる文字だけ", []string{"deadbeef"}, true, false, false},
		{"ID の先頭", []string{"abcd-000"}, true, false, false},
		{"大文字の ID を小文字で", []string{"abcd-eff"}, true, false, false},
		{"小文字の ID を大文字で", []string{"ABCD-000"}, true, false, false},
		{"日本語の ID の先頭", []string{"日本語の識別子"}, true, true, false},
		{"ワイルドカードの文字", []string{"abcd_00%"}, true, true, true},
		{"無い語", []string{"どこにも存在しない語"}, true, true, false},
		{"絵文字と結合文字", []string{"か\u3099っこう😀のメモ"}, true, true, false},
		{"AND は絞れる語だけで絞る", []string{"deadbeef", "とても珍しい合言葉"}, true, true, false},
		{"AND どれも ID に当たりうる", []string{"deadbeef", "abcd-000"}, true, false, false},
		{"OR 全部の語で絞れる", []string{"とても珍しい合言葉", "and bead"}, false, true, false},
		{"OR ID に当たりうる語がある", []string{"とても珍しい合言葉", "abcd-000"}, false, false, false},
		{"NUL 文字の前は ID に出てくる文字だけ", []string{"abcd-00\x00珍しい合言葉"}, true, false, false},
		{"NUL 文字の前に ID に無い文字", []string{"合言葉XYZ\x00を書いた"}, true, false, false},
		{"NUL 文字を含む長い語", []string{wordSearchFTSBeforeNUL + "\x00" + wordSearchFTSAfterNUL}, true, false, false},
	}
}

// 7文字以上の語も、索引に入れた行の ID に無い文字を含むなら索引で絞ること。
// ID の前方一致で見つかる行（大文字の ID・日本語の ID・UUID の形でない ID）を、索引に入る前もあとも落とさないこと。
func TestWordSearchFTS_LongWords(t *testing.T) {
	ctx := context.Background()
	cases := wordSearchFTSLongWordCases()
	for _, fixture := range wordSearchFTSFixtures() {
		t.Run(fixture.kind, func(t *testing.T) {
			rep := fixture.newRep(t)
			add := func(id, text string, i int) {
				t.Helper()
				if err := fixture.add(ctx, rep, id, text, "1", wordSearchFTSBaseTime.Add(time.Duration(i)*time.Minute)); err != nil {
					t.Fatalf("add: %v", err)
				}
			}
			// 対象列が複数の種類は本文を3つに分けて入れるので、どの列にも語が丸ごと入るよう3回繰り返す
			text := func(s string) string { return s + s + s }
			for i := range 60 {
				add(fmt.Sprintf("abcd-%08d", i), text([]string{"とても珍しい合言葉XYZ を書いた", "hand bead deadbeef", "か\u3099っこう😀のメモ", wordSearchFTSLongSentence, "本文の終わりが " + wordSearchFTSBeforeNUL}[i%5]), i)
			}
			for i := range 5 {
				add(fmt.Sprintf("ABCD-EFF%05d", i), text("大文字の ID"), 100+i)
				add(fmt.Sprintf("deadbeef-%04d", i), text("ID だけが語で始まる"), 200+i)
			}

			impl := rep.(wordSearchFTSTarget)
			compare := func(step string, fts *wordSearchFTS, wantNarrowed func(wordSearchFTSLongWordCase) bool) map[string]int {
				t.Helper()
				counts := map[string]int{}
				for _, c := range cases {
					query := makeDefaultFindQuery()
					query.Words, query.WordsAnd = c.words, c.and
					impl.setWordSearchFTS(nil)
					want := wordSearchFTSResultKeys(t, rep, query)
					impl.setWordSearchFTS(fts)
					before := fts.appliedCount.Load()
					got := wordSearchFTSResultKeys(t, rep, query)
					if !slices.Equal(got, want) {
						t.Errorf("%s %s: 索引なし %d 件 / 索引あり %d 件\nwant=%v\ngot=%v", step, c.name, len(want), len(got), want, got)
					}
					if narrowed := fts.appliedCount.Load() != before; narrowed != wantNarrowed(c) {
						t.Errorf("%s %s: 索引で絞った = %v, want %v", step, c.name, narrowed, wantNarrowed(c))
					}
					counts[c.name] = len(want)
				}
				return counts
			}
			asciiOnly := func(c wordSearchFTSLongWordCase) bool { return c.narrowed }
			withJapanese := func(c wordSearchFTSLongWordCase) bool { return c.narrowedWithJapaneseID }

			fts := attachTestWordSearchFTS(t, rep, openTestWordSearchFTSMemoryDB(t, fixture.kind), fixture.kind)
			counts := compare("英数字の ID だけ", fts, asciiOnly)
			for _, name := range []string{"長い文章", "NUL 文字を含む長い語", "日本語", "空白がある", "ID に出てくる文字だけ", "ID の先頭", "大文字の ID を小文字で", "小文字の ID を大文字で", "絵文字と結合文字", "OR 全部の語で絞れる"} {
				if counts[name] == 0 {
					t.Errorf("%s: 合成データが検索に一致していない（テストが意味を持たない）", name)
				}
			}

			// 裏の追いつきを止めて、日本語の ID の行が索引に入っていない状態を作る。上限より新しい行として候補に入る。
			// 前の検索が始めた追いつきが残っていると、終わるときに止めるフラグを下ろすので、先に終わりを待つ
			waitWordSearchFTSBuilt(t, fts)
			fts.building.Store(true)
			add("日本語の識別子-0001", text("後から足した行"), 300)
			counts = compare("日本語の ID が索引に入る前", fts, asciiOnly)
			if counts["日本語の ID の先頭"] == 0 {
				t.Errorf("日本語の ID の行が検索に一致していない（テストが意味を持たない）")
			}
			fts.building.Store(false)
			waitWordSearchFTSBuilt(t, fts)
			compare("日本語の ID が索引に入ったあと", fts, withJapanese)
		})
	}
}

// キャッシュ表を入れ直したら、ID の文字の集まりも入れ直した行だけから作り直すこと
// （前の行の文字が残ると絞れる語が減り、新しい行の文字が欠けると ID で見つかる行が消える）。
func TestWordSearchFTS_LongWordsAfterUpdateCache(t *testing.T) {
	ctx := context.Background()
	baseRepo := newTempKmemoRepo(t)
	addTo := func(repo KmemoRepository, id string) {
		t.Helper()
		if err := repo.AddKmemoInfo(ctx, makeKmemo(id, "本文は同じ")); err != nil {
			t.Fatalf("add: %v", err)
		}
	}
	addTo(baseRepo, "全角ＩＤの記録-0001")
	repo, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, baseRepo, openWordSearchFTSTestCacheDB(t), &sync.RWMutex{}, "KMEMO_CACHE")
	if err != nil {
		t.Fatalf("new cached: %v", err)
	}
	t.Cleanup(func() { repo.Close(ctx) })
	// キャッシュ表だけにある行（UpdateCache で消える）。この ID の「z」は、入れ直したあとの集まりに残ってはいけない
	addTo(repo, "zzzz-zzzz")
	fts := attachTestWordSearchFTS(t, repo, openTestWordSearchFTSMemoryDB(t, "KMEMO"), "KMEMO")

	check := func(step, word string, wantCount int, wantNarrowed bool) {
		t.Helper()
		query := makeDefaultFindQuery()
		query.Words, query.WordsAnd = []string{word}, true
		before := fts.appliedCount.Load()
		if got := wordSearchFTSResultKeys(t, repo, query); len(got) != wantCount {
			t.Errorf("%s %s: %d 件, want %d 件", step, word, len(got), wantCount)
		}
		if narrowed := fts.appliedCount.Load() != before; narrowed != wantNarrowed {
			t.Errorf("%s %s: 索引で絞った = %v, want %v", step, word, narrowed, wantNarrowed)
		}
	}
	if err := repo.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache: %v", err)
	}
	waitWordSearchFTSBuilt(t, fts)
	check("入れ直したあと", "全角ＩＤの記録", 1, false)
	check("入れ直したあと", "zzzz-zzzz", 0, true)
}

// ID の文字の集まりが「この語で始まる ID は無い」と答えたら、SQLite の LIKE でも1つも一致しないこと。
// 大小・ワイルドカードの文字・UTF-8 として正しくないバイトも混ぜて、実際の LIKE と比べる（NUL 文字は ID にだけ入れる）。
func TestWordSearchFTSIDChars_NeverMissesLikePrefix(t *testing.T) {
	db := openWordSearchFTSTestCacheDB(t)
	stmt, err := db.Prepare(`SELECT CAST(? AS TEXT) LIKE ? ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	defer stmt.Close()
	pieces := []string{"a", "A", "b", "Z", "z", "0", "-", "_", "%", `\`, " ", "é", "É", "Ａ", "ａ", "日", "😀", "\u3099", "\x00", "\xe3", "\x81", "\xff", "\u0081", "K", "ſ"}
	random := rand.New(rand.NewPCG(5, 6))
	randomText := func(maxPieces int) string {
		var builder strings.Builder
		for range random.IntN(maxPieces + 1) {
			builder.WriteString(pieces[random.IntN(len(pieces))])
		}
		return builder.String()
	}
	matched, excluded := 0, 0
	for i := range 20_000 {
		id := randomText(4)
		word := randomText(3)
		if i%2 == 0 { // 半分は ID の先頭から作る（大小を変える）ので、必ず一致する組も出る
			word = id[:random.IntN(len(id)+1)]
			if i%4 == 0 {
				word = strings.ToUpper(word)
			}
		}
		word = strings.ReplaceAll(word, "\x00", "") // NUL 文字を含む語は、ここまで来ない（wordSearchFTSMatchOfQuery が先に除く）
		var like bool
		if err := stmt.QueryRow(id, sqlite3impl.EscapeLikePattern(word)+"%").Scan(&like); err != nil {
			t.Fatalf("id=%q word=%q: %v", id, word, err)
		}
		mayMatch := wordSearchFTSIDChars{}.with(id).mayPrefixMatch(word)
		if like && !mayMatch {
			t.Fatalf("LIKE では一致するのに、一致しないと答えた: id=%q word=%q", id, word)
		}
		if like {
			matched++
		}
		if !mayMatch {
			excluded++
		}
	}
	if matched < 1000 || excluded < 1000 {
		t.Fatalf("組が偏っていてテストが意味を持たない: 一致 %d / 一致しないと答えた %d", matched, excluded)
	}
}

// 長い語では、語の全体から等間隔に選んだ、決まった数までの並びだけで絞ること。
func TestWordSearchFTSMatchOfWord_LimitsTrigrams(t *testing.T) {
	for _, length := range []int{3, 4, 17, 18, 19, 40, 5000} {
		word := make([]rune, length) // どの並びも1回しか出ない語
		for i := range word {
			word[i] = rune(0x4E00 + i)
		}
		match := wordSearchFTSMatchOfWord(string(word), wordSearchFTSMaxTrigramsPerWord)
		trigrams := strings.Split(strings.Trim(match, "()"), " AND ")
		count := length - wordSearchFTSMinWordRunes + 1
		if want := min(count, wordSearchFTSMaxTrigramsPerWord); len(trigrams) != want {
			t.Errorf("%d 文字: 並びの数 = %d, want %d", length, len(trigrams), want)
		}
		starts := []int{}
		for _, trigram := range trigrams {
			start := strings.Index(string(word), strings.Trim(trigram, `"`))
			if start < 0 {
				t.Fatalf("%d 文字: 語に無い並び %s", length, trigram)
			}
			starts = append(starts, start/len("一"))
		}
		if !slices.IsSorted(starts) || starts[0] != 0 || starts[len(starts)-1] < count-1-count/wordSearchFTSMaxTrigramsPerWord {
			t.Errorf("%d 文字: 並びが語の全体から選ばれていない: %v", length, starts)
		}
	}
}

// AND では、語が多くても並びの数の合計が上限を超えないこと。OR は全部の語を使うこと（1語でも欠けると一致する行を落とす）。
func TestWordSearchFTSMatchOfQuery_LimitsTrigramsOfAnd(t *testing.T) {
	for _, c := range []struct {
		words int
		and   bool
		used  int // 条件に入る語の数
		want  int // 1語から使う並びの数
	}{
		{1, true, 1, 16}, {4, true, 4, 16}, {5, true, 5, 12}, {10, true, 10, 6}, {64, true, 64, 1}, {300, true, 64, 1},
		{5, false, 5, 16}, {300, false, 300, 16},
	} {
		query := &find.FindQuery{WordsAnd: c.and}
		for i := range c.words {
			word := make([]rune, 20) // どの並びもほかの語と重ならない
			for j := range word {
				word[j] = rune(0x4E00 + i*len(word) + j)
			}
			query.Words = append(query.Words, string(word))
		}
		match, ok := wordSearchFTSMatchOfQuery(query, wordSearchFTSIDChars{})
		if !ok {
			t.Fatalf("%d 語: 索引を使わない", c.words)
		}
		groups := strings.Split(strings.Trim(match, "()"), map[bool]string{true: ") AND (", false: ") OR ("}[c.and])
		if len(groups) != c.used {
			t.Fatalf("%d 語 AND=%v: 条件に入った語 = %d, want %d", c.words, c.and, len(groups), c.used)
		}
		for _, group := range groups {
			if got := strings.Count(group, `"`) / 2; got != c.want {
				t.Fatalf("%d 語 AND=%v: 1語から使う並びの数 = %d, want %d", c.words, c.and, got, c.want)
			}
		}
	}
}

// 候補の条件を作るとき、索引の状態を1回だけ読むこと。2回読むと、あいだに索引へ入った行の ID を見ないまま、
// その行まで索引で絞り、ID で見つかるはずの行が消える。起きるのは一瞬なので、ソースで確かめる。
func TestWordSearchFTS_WhereWithCandidatesLoadsStateOnce(t *testing.T) {
	content, err := os.ReadFile("word_search_fts.go")
	if err != nil {
		t.Fatal(err)
	}
	_, body, found := strings.Cut(strings.ReplaceAll(string(content), "\r\n", "\n"), "\nfunc (f *wordSearchFTS) whereWithCandidates(")
	if !found {
		t.Fatal("whereWithCandidates が見つからない")
	}
	body, _, _ = strings.Cut(body, "\n}\n")
	if got := strings.Count(body, "state.Load()"); got != 1 {
		t.Errorf("索引の状態を読む回数 = %d, want 1", got)
	}
}

// サーバ設定は最初に渡された値だけが効く（変更は再起動後に反映する）。渡されなければメモリ。
func TestSetWordSearchFTSInMemory_FirstValueWins(t *testing.T) {
	saved := wordSearchFTSInMemory.Load()
	t.Cleanup(func() { wordSearchFTSInMemory.Store(saved) })
	wordSearchFTSInMemory.Store(nil)
	if !isWordSearchFTSInMemory() {
		t.Fatalf("渡されていないときはメモリ")
	}
	SetWordSearchFTSInMemory(false)
	SetWordSearchFTSInMemory(true)
	if isWordSearchFTSInMemory() {
		t.Fatalf("2回目の値が効いた（再起動前に反映された）")
	}
}

// 8種類のキャッシュ rep の作りの検査（ソースを読む）:
//   - 検索関数の GenerateFindSQLCommon の直後に、候補の条件を足す行がある（抜けると索引が働かない）
//   - キャッシュ表の行を消す関数と、行を消しうる UpdateCache（cacheTable）は、索引を無効にする（しないと rowid が使い回されて行を取りこぼす）
//   - VACUUM しない（rowid が変わる）
func TestWordSearchFTS_SourceScan(t *testing.T) {
	files := []string{
		"kmemo_repository_cached_sqlite3_impl.go", "ur_log_repository_cached_sqlite3_impl.go", "nlog_repository_cached_sqlite3_impl.go",
		"time_is_repository_cached_sqlite3_impl.go", "kc_repository_cached_sqlite3_impl.go", "mi_repository_cached_sqlite3_impl.go",
		"text_repository_cached_sqlite3_impl.go", "notification_repository_cached_sqlite3_impl.go",
	}
	funcRe := regexp.MustCompile(`(?m)^func `)
	for _, name := range files {
		content, err := os.ReadFile(name)
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		source := strings.ReplaceAll(string(content), "\r\n", "\n")
		if strings.Contains(strings.ToUpper(source), "VACUUM") {
			t.Errorf("%s: VACUUM すると rowid が変わり、ワード検索の索引が行を取りこぼす", name)
		}
		bounds := funcRe.FindAllStringIndex(source, -1)
		for i, bound := range bounds {
			end := len(source)
			if i+1 < len(bounds) {
				end = bounds[i+1][0]
			}
			body := source[bound[0]:end]
			header := strings.SplitN(body, "\n", 2)[0]
			if generated := strings.Count(body, "sqlite3impl.GenerateFindSQLCommon("); generated != strings.Count(body, ".wordFTS.whereWithCandidates(") {
				t.Errorf("%s: %s: GenerateFindSQLCommon %d 回に対して whereWithCandidates が %d 回", name, header, generated, strings.Count(body, ".wordFTS.whereWithCandidates("))
			}
			if (strings.Contains(body, "DELETE FROM") || strings.Contains(body, "cacheTable[")) && !strings.Contains(body, ".wordFTS.invalidate()") {
				t.Errorf("%s: %s: キャッシュ表の行を消すのに、ワード検索の索引を無効にしていない", name, header)
			}
		}
	}
}
