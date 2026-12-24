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
	}{
		{"3文字", []string{"abc"}, true, false, `("abc")`, true},
		{"4文字は2つの並び", []string{"abcd"}, true, false, `("abc" AND "bcd")`, true},
		{"引用符は重ねる", []string{`a"b`}, true, false, `("a""b")`, true},
		{"演算子に見える語", []string{"AND"}, true, false, `("AND")`, true},
		{"2文字は使わない", []string{"ab"}, true, false, "", false},
		{"AND は使える語だけ", []string{"ab", "xyz"}, true, false, `("xyz")`, true},
		{"OR は1語でも使えなければ使わない", []string{"ab", "xyz"}, false, false, "", false},
		{"OR", []string{"abc", "xyz"}, false, false, `("abc") OR ("xyz")`, true},
		{"7文字以上は ID を見るので使わない", []string{"abcdefg"}, true, false, "", false},
		{"ID を見ないなら7文字以上も使う", []string{"abcdefg"}, true, true, `("abc" AND "bcd" AND "cde" AND "def" AND "efg")`, true},
		{"同じ並びは1つにまとめる", []string{"aaaa"}, true, false, `("aaa")`, true},
		{"語なし", []string{}, true, false, "", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, ok := wordSearchFTSMatchOfQuery(&find.FindQuery{Words: c.words, WordsAnd: c.and, WordsSkipIDMatch: c.skip})
			if got != c.want || ok != c.ok {
				t.Fatalf("got (%q, %v), want (%q, %v)", got, ok, c.want, c.ok)
			}
		})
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
//   - キャッシュ表の行を消す関数は、索引を無効にする（しないと rowid が使い回されて行を取りこぼす）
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
			if strings.Contains(body, "DELETE FROM") && !strings.Contains(body, ".wordFTS.invalidate()") {
				t.Errorf("%s: %s: キャッシュ表の行を消すのに、ワード検索の索引を無効にしていない", name, header)
			}
		}
	}
}
