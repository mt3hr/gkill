package reps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	gorilla_mux "github.com/gorilla/mux"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// キャッシュ rep の更新（元の DB を読む → 表と比べる → ロックを取って、違う行か全行を書く）の途中で保存された記録が、
// キャッシュから消えないことを確かめる（write_through_during_rebuild.go）。
//
// 元の DB を全件読む関数が返った直後に保存を割り込ませるために、下の rowsRead〇〇 で元の rep を包む。
// 包んだ rep は、いつも「元の DB が変わった」と答える（同じ元の DB から、キャッシュを2つ作って比べるため）。

type rowsReadKC struct {
	KCRepository
	after func() error
}

func (r rowsReadKC) LastUpdateCacheChanged() bool { return true }

func (r rowsReadKC) FindKC(ctx context.Context, query *find.FindQuery) ([]KC, error) {
	rows, err := r.KCRepository.FindKC(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadKmemo struct {
	KmemoRepository
	after func() error
}

func (r rowsReadKmemo) LastUpdateCacheChanged() bool { return true }

func (r rowsReadKmemo) FindKmemo(ctx context.Context, query *find.FindQuery) ([]Kmemo, error) {
	rows, err := r.KmemoRepository.FindKmemo(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadLantana struct {
	LantanaRepository
	after func() error
}

func (r rowsReadLantana) LastUpdateCacheChanged() bool { return true }

func (r rowsReadLantana) FindLantana(ctx context.Context, query *find.FindQuery) ([]Lantana, error) {
	rows, err := r.LantanaRepository.FindLantana(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadMi struct {
	MiRepository
	after func() error
}

func (r rowsReadMi) LastUpdateCacheChanged() bool { return true }

func (r rowsReadMi) FindMi(ctx context.Context, query *find.FindQuery) ([]Mi, error) {
	rows, err := r.MiRepository.FindMi(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadNlog struct {
	NlogRepository
	after func() error
}

func (r rowsReadNlog) LastUpdateCacheChanged() bool { return true }

func (r rowsReadNlog) FindNlog(ctx context.Context, query *find.FindQuery) ([]Nlog, error) {
	rows, err := r.NlogRepository.FindNlog(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadNotification struct {
	NotificationRepository
	after func() error
}

func (r rowsReadNotification) LastUpdateCacheChanged() bool { return true }

func (r rowsReadNotification) FindNotifications(ctx context.Context, query *find.FindQuery) ([]Notification, error) {
	rows, err := r.NotificationRepository.FindNotifications(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadText struct {
	TextRepository
	after func() error
}

func (r rowsReadText) LastUpdateCacheChanged() bool { return true }

func (r rowsReadText) FindTexts(ctx context.Context, query *find.FindQuery) ([]Text, error) {
	rows, err := r.TextRepository.FindTexts(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadTimeIs struct {
	TimeIsRepository
	after func() error
}

func (r rowsReadTimeIs) LastUpdateCacheChanged() bool { return true }

func (r rowsReadTimeIs) FindTimeIs(ctx context.Context, query *find.FindQuery) ([]TimeIs, error) {
	rows, err := r.TimeIsRepository.FindTimeIs(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadURLog struct {
	URLogRepository
	after func() error
}

func (r rowsReadURLog) LastUpdateCacheChanged() bool { return true }

func (r rowsReadURLog) FindURLog(ctx context.Context, query *find.FindQuery) ([]URLog, error) {
	rows, err := r.URLogRepository.FindURLog(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadTag struct {
	TagRepository
	after func() error
}

func (r rowsReadTag) LastUpdateCacheChanged() bool { return true }

func (r rowsReadTag) FindTags(ctx context.Context, query *find.FindQuery) ([]Tag, error) {
	rows, err := r.TagRepository.FindTags(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadReKyou struct {
	ReKyouRepository
	after func() error
}

func (r rowsReadReKyou) LastUpdateCacheChanged() bool { return true }

func (r rowsReadReKyou) GetReKyousAllLatest(ctx context.Context) ([]ReKyou, error) {
	rows, err := r.ReKyouRepository.GetReKyousAllLatest(ctx)
	return rows, errors.Join(err, r.after())
}

type rowsReadMiReKyou struct {
	MiReKyouRepository
	after func() error
}

func (r rowsReadMiReKyou) LastUpdateCacheChanged() bool { return true }

func (r rowsReadMiReKyou) GetMiReKyousAllLatest(ctx context.Context) ([]MiReKyou, error) {
	rows, err := r.MiReKyouRepository.GetMiReKyousAllLatest(ctx)
	return rows, errors.Join(err, r.after())
}

type rowsReadIDFKyou struct {
	IDFKyouRepository
	after func() error
}

func (r rowsReadIDFKyou) LastUpdateCacheChanged() bool { return true }

func (r rowsReadIDFKyou) FindIDFKyou(ctx context.Context, query *find.FindQuery) ([]IDFKyou, error) {
	rows, err := r.IDFKyouRepository.FindIDFKyou(ctx, query)
	return rows, errors.Join(err, r.after())
}

// rebuildCase は1つの型について、元の rep・包み方・キャッシュ実装の作り方・書き方をまとめたもの。
type rebuildCase[E any, R interface{ UpdateCache(context.Context) error }] struct {
	newBase   func(t *testing.T) R
	wrap      func(base R, after func() error) R
	aggregate func(bases ...R) R
	newCached func(ctx context.Context, base R, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (R, error)
	add       func(ctx context.Context, repo R, e E) error
	entity    E
	// sameRowPerDataType は、元の rep の全件読みが1件につき種類の数だけ同じ行を返す型（Mi）。
	// キャッシュ表にも同じ行が並び、読み取りの UNION が1つにまとめるので、続いた同じ行は1行と数える。
	sameRowPerDataType bool
	// readsWhileLocked は、全行を入れるときに、書き込みロックを持ったまま元の DB を読む型（ファイル）。保存は割り込めない。
	// 元の DB の行をそのまま入れるので、同じ秒に編集した記録は、編集前の行も残る。
	readsWhileLocked bool
	// keepsOnlyLatest は、1つの記録につき最新のバージョンだけをキャッシュに持つ型（リポスト・リポストタスク）。
	keepsOnlyLatest bool
}

// version は entity の1つのバージョンを作る。
func (c rebuildCase[E, R]) version(id string, updateTime time.Time, updateUser string, isDeleted bool) E {
	e := c.entity
	setDistinctMetaFields(&e)
	v := reflect.ValueOf(&e).Elem()
	v.FieldByName("ID").SetString(id)
	v.FieldByName("UpdateTime").Set(reflect.ValueOf(updateTime))
	v.FieldByName("UpdateUser").SetString(updateUser)
	v.FieldByName("IsDeleted").SetBool(isDeleted)
	return e
}

const rebuildCacheTable = "REBUILD_CACHE"

// cachedRow はキャッシュ表の1行のうち、どのバージョンかを見分ける列。
type cachedRow struct {
	isDeleted  bool
	updateUser string
}

// readCachedRows はキャッシュ表を直接読む（読み取り関数は重複や削除を取り除くので、行の数を確かめられない）。
func readCachedRows(t *testing.T, cacheDB *sql.DB) map[string][]cachedRow {
	t.Helper()
	rows, err := cacheDB.Query(`SELECT ID, IS_DELETED, UPDATE_USER FROM ` + sqlite3impl.QuoteIdent(rebuildCacheTable) + ` ORDER BY rowid`)
	if err != nil {
		t.Fatalf("failed to read cache table: %v", err)
	}
	defer rows.Close()
	got := map[string][]cachedRow{}
	for rows.Next() {
		var id string
		var row cachedRow
		if err := rows.Scan(&id, &row.isDeleted, &row.updateUser); err != nil {
			t.Fatalf("failed to scan cache table: %v", err)
		}
		got[id] = append(got[id], row)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("failed to iterate cache table: %v", err)
	}
	return got
}

// keepsRecordsAddedWhileRebuilding は、元の DB を読み終わった直後に保存した記録が、更新の後もキャッシュにあることを確かめる。
// isFirst は、表が空のとき（全行を入れる）か、前の更新の行があるとき（違う行だけを書く）か。
func (c rebuildCase[E, R]) keepsRecordsAddedWhileRebuilding(t *testing.T, isFirst bool) {
	if isFirst && c.readsWhileLocked {
		t.Skip("元の DB を読むあいだも書き込みロックを持つので、保存は割り込まない")
	}
	ctx := context.Background()

	base := c.newBase(t)
	addToBase := func(e E) error { return c.add(ctx, base, e) }
	for _, e := range []E{
		c.version("untouched", testTime(), "before", false),
		c.version("deleted-while-rebuilding", testTime(), "before", false),
		c.version("edited-in-same-second", testTime(), "before", false),
		c.version("read-and-written-through", testTime(), "before", false),
	} {
		if err := addToBase(e); err != nil {
			t.Fatalf("failed to prepare base rep: %v", err)
		}
	}

	var cached R
	isInterrupting, interrupted := false, 0
	wrapped := c.wrap(base, func() error {
		if !isInterrupting {
			return nil
		}
		isInterrupting = false
		interrupted++
		// 本番の保存と同じ順（元の DB へ書いてから、キャッシュへも同時に書く）
		for _, e := range []E{
			c.version("added-while-rebuilding", testTime2(), "after", false),
			c.version("deleted-while-rebuilding", testTime2(), "after", true),
			c.version("edited-in-same-second", testTime(), "after", false),
		} {
			if err := errors.Join(addToBase(e), c.add(ctx, cached, e)); err != nil {
				return err
			}
		}
		// 元の DB への書き込みは読み取りに間に合い、キャッシュへの書き込みだけが後になった記録
		return c.add(ctx, cached, c.version("read-and-written-through", testTime(), "before", false))
	})

	cacheDB := openMemoryDB(t)
	var err error
	cached, err = c.newCached(ctx, wrapped, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
	if err != nil {
		t.Fatalf("failed to create cached rep: %v", err)
	}
	rebuilds := uint64(0)
	assertLatestDataAddressVersion(t, cached, rebuilds)
	if !isFirst {
		if err := cached.UpdateCache(ctx); err != nil {
			t.Fatalf("1回目の UpdateCache failed: %v", err)
		}
		rebuilds++
	}
	isInterrupting = true
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	rebuilds++
	assertLatestDataAddressVersion(t, cached, rebuilds)
	if interrupted != 1 {
		t.Fatalf("元の DB の全件読みに割り込んだ回数 = %d, want 1", interrupted)
	}

	want := map[string][]cachedRow{
		"untouched":                {{false, "before"}},
		"added-while-rebuilding":   {{false, "after"}},
		"deleted-while-rebuilding": {{false, "before"}, {true, "after"}},
		"edited-in-same-second":    {{false, "after"}},
		"read-and-written-through": {{false, "before"}},
	}
	if c.readsWhileLocked {
		want["edited-in-same-second"] = []cachedRow{{false, "before"}, {false, "after"}}
	}
	got := readCachedRows(t, cacheDB)
	if c.sameRowPerDataType {
		for id, rows := range got {
			got[id] = slices.Compact(rows)
		}
	}
	for id, wantRows := range want {
		if !reflect.DeepEqual(got[id], wantRows) {
			t.Errorf("%s のキャッシュの行 = %+v, want %+v", id, got[id], wantRows)
		}
	}
	if len(got) != len(want) {
		t.Errorf("キャッシュの記録の数 = %d, want %d", len(got), len(want))
	}
}

// writesSameRowsAsReplacingAll は、違う行だけを書いた表が、空の表に全行を入れた表と同じ中身になることを確かめる。
func (c rebuildCase[E, R]) writesSameRowsAsReplacingAll(t *testing.T) {
	ctx := context.Background()
	readsNothingElse := func() error { return nil }
	baseA, baseB := c.newBase(t), c.newBase(t)
	source := c.aggregate(c.wrap(baseA, readsNothingElse), c.wrap(baseB, readsNothingElse))
	addTo := func(base R, e E) {
		t.Helper()
		if err := c.add(ctx, base, e); err != nil {
			t.Fatalf("failed to add to base rep: %v", err)
		}
	}
	newCached := func() (R, *sql.DB) {
		t.Helper()
		cacheDB := openMemoryDB(t)
		cached, err := c.newCached(ctx, source, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
		if err != nil {
			t.Fatalf("failed to create cached rep: %v", err)
		}
		return cached, cacheDB
	}

	addTo(baseA, c.version("edited", testTime(), "before", false))
	addTo(baseA, c.version("in-both", testTime(), "same", false))
	addTo(baseB, c.version("in-both", testTime(), "same", false))
	addTo(baseB, c.version("untouched", testTime(), "before", false))
	cached, cacheDB := newCached()
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("1回目の UpdateCache failed: %v", err)
	}
	columns := cacheTableColumns(t, cacheDB)
	writes := recordCacheTableWrites(t, cacheDB)

	assertUpdate := func(step string, wantInserted []string, wantRemoved []string) {
		t.Helper()
		if err := cached.UpdateCache(ctx); err != nil {
			t.Fatalf("%s: UpdateCache failed: %v", step, err)
		}
		inserted, removed := writes()
		if !slices.Equal(inserted, wantInserted) || !slices.Equal(removed, wantRemoved) {
			t.Errorf("%s: 足した行 = %v, 消した行 = %v, want %v, %v", step, inserted, removed, wantInserted, wantRemoved)
		}
		fresh, freshDB := newCached()
		if err := fresh.UpdateCache(ctx); err != nil {
			t.Fatalf("%s: 空の表の UpdateCache failed: %v", step, err)
		}
		if got, want := dumpCacheTable(t, cacheDB, columns), dumpCacheTable(t, freshDB, columns); !slices.Equal(got, want) {
			t.Errorf("%s: キャッシュの中身が、全行を入れたときと違う\n got: %v\nwant: %v", step, got, want)
		}
	}

	// 前のバージョンを持たない型では、編集すると前のバージョンの行が消える
	removedByNewVersion := func(id string) []string {
		if c.keepsOnlyLatest {
			return []string{id}
		}
		return nil
	}

	assertUpdate("変更なし", nil, nil)

	addTo(baseA, c.version("edited", testTime2(), "after", false))
	addTo(baseB, c.version("added", testTime2(), "after", false))
	assertUpdate("編集と追加", []string{"added", "edited"}, removedByNewVersion("edited"))

	addTo(baseB, c.version("added", testTime2().Add(time.Hour), "after", true))
	assertUpdate("削除のバージョン", []string{"added"}, removedByNewVersion("added"))

	if err := c.add(ctx, cached, c.version("only-in-cache", testTime(), "before", false)); err != nil {
		t.Fatalf("failed to add to cached rep: %v", err)
	}
	writes()
	assertUpdate("元の DB に無い行", nil, []string{"only-in-cache"})

	// 比べる列から漏れた列があると、その列だけが違う行に気付けない
	for _, column := range columns {
		wantRemoved := "untouched"
		if column == "ID" {
			wantRemoved = "broken"
		}
		if _, err := cacheDB.Exec(`UPDATE ` + sqlite3impl.QuoteIdent(rebuildCacheTable) + ` SET ` + column + ` = 'broken' WHERE ID = 'untouched'`); err != nil {
			t.Fatalf("failed to break %s: %v", column, err)
		}
		assertUpdate(column+" だけが違う行", []string{"untouched"}, []string{wantRemoved})
	}
}

// cacheTableColumns は、キャッシュ表の全部の列の名前を返す。
func cacheTableColumns(t *testing.T, cacheDB *sql.DB) []string {
	t.Helper()
	columns, err := queryStrings(cacheDB, `SELECT name FROM pragma_table_info('`+rebuildCacheTable+`')`)
	if err != nil || len(columns) == 0 {
		t.Fatalf("failed to read columns of cache table: %v, %v", columns, err)
	}
	return columns
}

// dumpCacheTable は、キャッシュ表の全部の行を、並びによらず比べられる形で返す。
func dumpCacheTable(t *testing.T, cacheDB *sql.DB, columns []string) []string {
	t.Helper()
	values := []string{}
	for _, column := range columns {
		values = append(values, `'`+column+`=' || quote(`+column+`)`)
	}
	rows, err := queryStrings(cacheDB, `SELECT `+strings.Join(values, ` || ' ' || `)+` AS LINE FROM `+sqlite3impl.QuoteIdent(rebuildCacheTable)+` ORDER BY LINE`)
	if err != nil {
		t.Fatalf("failed to dump cache table: %v", err)
	}
	return rows
}

// recordCacheTableWrites は、キャッシュ表に足した行と消した行の ID を記録させ、前に呼んだときからの分を返す関数を返す。
// 1件の記録が同じ中身の行を何行か持つ型（Mi）があるので、同じ ID は1つにまとめる。
func recordCacheTableWrites(t *testing.T, cacheDB *sql.DB) (writes func() (inserted []string, removed []string)) {
	t.Helper()
	table := sqlite3impl.QuoteIdent(rebuildCacheTable)
	for _, query := range []string{
		`CREATE TABLE WRITES (KIND, ID)`,
		`CREATE TRIGGER RECORD_INSERT AFTER INSERT ON ` + table + ` BEGIN INSERT INTO WRITES VALUES ('insert', NEW.ID); END`,
		`CREATE TRIGGER RECORD_DELETE AFTER DELETE ON ` + table + ` BEGIN INSERT INTO WRITES VALUES ('delete', OLD.ID); END`,
	} {
		if _, err := cacheDB.Exec(query); err != nil {
			t.Fatalf("failed to record writes: %v", err)
		}
	}
	return func() (inserted []string, removed []string) {
		t.Helper()
		inserted, err := queryStrings(cacheDB, `SELECT DISTINCT ID FROM WRITES WHERE KIND = 'insert' ORDER BY ID`)
		if err != nil {
			t.Fatalf("failed to read inserted rows: %v", err)
		}
		removed, err = queryStrings(cacheDB, `SELECT DISTINCT ID FROM WRITES WHERE KIND = 'delete' ORDER BY ID`)
		if err != nil {
			t.Fatalf("failed to read removed rows: %v", err)
		}
		if _, err := cacheDB.Exec(`DELETE FROM WRITES`); err != nil {
			t.Fatalf("failed to clear writes: %v", err)
		}
		return inserted, removed
	}
}

// queryStrings は、1列だけの query の結果を返す。
func queryStrings(db *sql.DB, query string) ([]string, error) {
	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []string(nil)
	for rows.Next() {
		value := ""
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// rebuildCaseRunner は、型の違う rebuildCase を1つの一覧に並べるためのもの。
type rebuildCaseRunner interface {
	keepsRecordsAddedWhileRebuilding(t *testing.T, isFirst bool)
	writesSameRowsAsReplacingAll(t *testing.T)
}

// rebuildCases は、キャッシュ表を cacheTable で更新する全部の型（git のほか）。
func rebuildCases() map[string]rebuildCaseRunner {
	return map[string]rebuildCaseRunner{
		"kc": rebuildCase[KC, KCRepository]{
			aggregate: func(bases ...KCRepository) KCRepository { return KCRepositories(bases) },
			newBase:   newTempKCRepo,
			wrap:      func(base KCRepository, after func() error) KCRepository { return rowsReadKC{base, after} },
			newCached: NewKCRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo KCRepository, e KC) error { return repo.AddKCInfo(ctx, e) },
			entity:    makeKC("", "タイトル", 1),
		},
		"kmemo": rebuildCase[Kmemo, KmemoRepository]{
			aggregate: func(bases ...KmemoRepository) KmemoRepository { return KmemoRepositories(bases) },
			newBase:   newTempKmemoRepo,
			wrap:      func(base KmemoRepository, after func() error) KmemoRepository { return rowsReadKmemo{base, after} },
			newCached: NewKmemoRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo KmemoRepository, e Kmemo) error { return repo.AddKmemoInfo(ctx, e) },
			entity:    makeKmemo("", "本文"),
		},
		"lantana": rebuildCase[Lantana, LantanaRepository]{
			aggregate: func(bases ...LantanaRepository) LantanaRepository { return LantanaRepositories(bases) },
			newBase:   newTempLantanaRepo,
			wrap: func(base LantanaRepository, after func() error) LantanaRepository {
				return rowsReadLantana{base, after}
			},
			newCached: NewLantanaRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo LantanaRepository, e Lantana) error { return repo.AddLantanaInfo(ctx, e) },
			entity:    makeLantana("", 5),
		},
		"mi": rebuildCase[Mi, MiRepository]{
			aggregate:          func(bases ...MiRepository) MiRepository { return MiRepositories(bases) },
			newBase:            newTempMiRepo,
			wrap:               func(base MiRepository, after func() error) MiRepository { return rowsReadMi{base, after} },
			newCached:          NewMiRepositoryCachedSQLite3Impl,
			add:                func(ctx context.Context, repo MiRepository, e Mi) error { return repo.AddMiInfo(ctx, e) },
			entity:             makeMi("", "タイトル"),
			sameRowPerDataType: true,
		},
		"nlog": rebuildCase[Nlog, NlogRepository]{
			aggregate: func(bases ...NlogRepository) NlogRepository { return NlogRepositories(bases) },
			newBase:   newTempNlogRepo,
			wrap:      func(base NlogRepository, after func() error) NlogRepository { return rowsReadNlog{base, after} },
			newCached: NewNlogRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo NlogRepository, e Nlog) error { return repo.AddNlogInfo(ctx, e) },
			entity:    makeNlog("", "タイトル", "ShopA", 100),
		},
		"notification": rebuildCase[Notification, NotificationRepository]{
			aggregate: func(bases ...NotificationRepository) NotificationRepository { return NotificationRepositories(bases) },
			newBase:   newTempNotificationRepo,
			wrap: func(base NotificationRepository, after func() error) NotificationRepository {
				return rowsReadNotification{base, after}
			},
			newCached: NewNotificationRepositoryCachedSQLite3Impl,
			add: func(ctx context.Context, repo NotificationRepository, e Notification) error {
				return repo.AddNotificationInfo(ctx, e)
			},
			entity: makeNotification("", "target", "通知"),
		},
		"text": rebuildCase[Text, TextRepository]{
			aggregate: func(bases ...TextRepository) TextRepository { return TextRepositories(bases) },
			newBase:   newTempTextRepo,
			wrap:      func(base TextRepository, after func() error) TextRepository { return rowsReadText{base, after} },
			newCached: NewTextRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TextRepository, e Text) error { return repo.AddTextInfo(ctx, e) },
			entity:    makeText("", "target", "本文"),
		},
		"timeis": rebuildCase[TimeIs, TimeIsRepository]{
			aggregate: func(bases ...TimeIsRepository) TimeIsRepository { return TimeIsRepositories(bases) },
			newBase:   newTempTimeIsRepo,
			wrap:      func(base TimeIsRepository, after func() error) TimeIsRepository { return rowsReadTimeIs{base, after} },
			newCached: NewTimeIsRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TimeIsRepository, e TimeIs) error { return repo.AddTimeIsInfo(ctx, e) },
			entity:    makeTimeIs("", "タイトル"),
		},
		"urlog": rebuildCase[URLog, URLogRepository]{
			aggregate: func(bases ...URLogRepository) URLogRepository { return URLogRepositories(bases) },
			newBase:   newTempURLogRepo,
			wrap:      func(base URLogRepository, after func() error) URLogRepository { return rowsReadURLog{base, after} },
			newCached: NewURLogRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo URLogRepository, e URLog) error { return repo.AddURLogInfo(ctx, e) },
			entity:    makeURLog("", "https://example.com/", "タイトル"),
		},
		"tag": rebuildCase[Tag, TagRepository]{
			aggregate: func(bases ...TagRepository) TagRepository { return TagRepositories(bases) },
			newBase:   newTempTagRepo,
			wrap:      func(base TagRepository, after func() error) TagRepository { return rowsReadTag{base, after} },
			newCached: NewTagRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TagRepository, e Tag) error { return repo.AddTagInfo(ctx, e) },
			entity:    makeTag("", "target", "TagA"),
		},
		"rekyou": rebuildCase[ReKyou, ReKyouRepository]{
			keepsOnlyLatest: true,
			aggregate: func(bases ...ReKyouRepository) ReKyouRepository {
				return &ReKyouRepositories{ReKyouRepositories: bases}
			},
			newBase: func(t *testing.T) ReKyouRepository { return newTempReKyouRepo(t, nil) },
			wrap:    func(base ReKyouRepository, after func() error) ReKyouRepository { return rowsReadReKyou{base, after} },
			newCached: func(ctx context.Context, base ReKyouRepository, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (ReKyouRepository, error) {
				return NewReKyouRepositoryCachedSQLite3Impl(ctx, base, nil, cacheDB, m, dbName)
			},
			add:    func(ctx context.Context, repo ReKyouRepository, e ReKyou) error { return repo.AddReKyouInfo(ctx, e) },
			entity: makeReKyou("", "target"),
		},
		"mirekyou": rebuildCase[MiReKyou, MiReKyouRepository]{
			keepsOnlyLatest: true,
			aggregate: func(bases ...MiReKyouRepository) MiReKyouRepository {
				return &MiReKyouRepositories{MiReKyouRepositories: bases}
			},
			newBase: newTempMiReKyouRepo,
			wrap: func(base MiReKyouRepository, after func() error) MiReKyouRepository {
				return rowsReadMiReKyou{base, after}
			},
			newCached: func(ctx context.Context, base MiReKyouRepository, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (MiReKyouRepository, error) {
				return NewMiReKyouRepositoryCachedSQLite3Impl(ctx, base, nil, cacheDB, m, dbName)
			},
			add: func(ctx context.Context, repo MiReKyouRepository, e MiReKyou) error {
				return repo.AddMiReKyouInfo(ctx, e)
			},
			entity: makeMiReKyou("", "target"),
		},
		"idf": rebuildCase[IDFKyou, IDFKyouRepository]{
			aggregate: func(bases ...IDFKyouRepository) IDFKyouRepository { return IDFKyouRepositories(bases) },
			newBase:   newTempIDFKyouRepo,
			wrap: func(base IDFKyouRepository, after func() error) IDFKyouRepository {
				return rowsReadIDFKyou{base, after}
			},
			newCached:        NewIDFCachedRep,
			add:              func(ctx context.Context, repo IDFKyouRepository, e IDFKyou) error { return repo.AddIDFKyouInfo(ctx, e) },
			entity:           IDFKyou{TargetFile: "file.txt", ContentPath: "/files/file.txt", DataType: "idf"},
			readsWhileLocked: true,
		},
	}
}

// TestUpdateCacheWritesOnlyDifferentRows は、2回目からの更新が違う行だけを書き、表の中身は全行を入れ直したときと同じことを確かめる。
func TestUpdateCacheWritesOnlyDifferentRows(t *testing.T) {
	files, err := filepath.Glob("*_repository_cached_sqlite3_impl.go")
	if err != nil {
		t.Fatalf("failed to list cached reps: %v", err)
	}
	// git のキャッシュだけは作りが違う（rep ごとのファイルに、コミットの ID ごとに入れる）
	if want := len(files) - 1; len(rebuildCases()) != want {
		t.Errorf("rebuildCases の型の数 = %d, want %d（キャッシュ rep の種類を足したら rebuildCases にも足す）", len(rebuildCases()), want)
	}
	for name, c := range rebuildCases() {
		t.Run(name, func(t *testing.T) { c.writesSameRowsAsReplacingAll(t) })
	}
}

func TestUpdateCacheKeepsRecordsAddedWhileRebuilding(t *testing.T) {
	for name, c := range rebuildCases() {
		t.Run(name+"/最初の更新", func(t *testing.T) { c.keepsRecordsAddedWhileRebuilding(t, true) })
		t.Run(name+"/2回目からの更新", func(t *testing.T) { c.keepsRecordsAddedWhileRebuilding(t, false) })
	}
}

// TestIDFUpdateCacheKeepsUploadedFileMissingInLocalCopy は、元の DB のローカルコピーを読む rep（--cache_reps_local=true）へ、
// 更新の途中で上げたファイルの記録が、更新の後もキャッシュにあることを確かめる。全行を入れ直すときに読み直しても、コピーには入っていない。
func TestIDFUpdateCacheKeepsUploadedFileMissingInLocalCopy(t *testing.T) {
	for _, test := range []struct {
		name             string
		isBeforeReadRows bool
	}{
		{"コピーした後・読む前", true},
		{"読み終わった後", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			useTempLocalRepCacheDir(t)
			ctx := context.Background()
			base, dir := newTempIDFKyouRepoWithDir(t)
			if err := base.AddIDFKyouInfo(ctx, makeIDFKyou("before", "before.txt")); err != nil {
				t.Fatalf("failed to prepare base rep: %v", err)
			}
			localCopy, err := NewIDFDirRepLocalCached(ctx, "testuser", dir, filepath.Join(dir, "idf.db"), false, gorilla_mux.NewRouter(), false, &[]string{}, nil)
			if err != nil {
				t.Fatalf("failed to create local cached rep: %v", err)
			}
			t.Cleanup(func() { localCopy.Close(ctx) })

			var cached IDFKyouRepository
			isInterrupting := false
			// 本番のアップロードと同じ順（元の DB へ書いてから、キャッシュへも同時に書く）。同じ秒に2回保存して、後の内容が残ることも見る
			upload := func() error {
				if !isInterrupting {
					return nil
				}
				isInterrupting = false
				renamed := makeIDFKyou("uploaded", "renamed.txt")
				uploaded := makeIDFKyou("uploaded", "uploaded.txt")
				return errors.Join(
					base.AddIDFKyouInfo(ctx, uploaded), cached.AddIDFKyouInfo(ctx, uploaded),
					base.AddIDFKyouInfo(ctx, renamed), cached.AddIDFKyouInfo(ctx, renamed))
			}
			wrapped := rowsReadIDFKyou{localCopy, upload}
			if test.isBeforeReadRows {
				wrapped.after = func() error { return nil }
				wrapped.IDFKyouRepository = updatedIDFKyou{localCopy, upload}
			}
			cacheDB := openMemoryDB(t)
			cached, err = NewIDFCachedRep(ctx, wrapped, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
			if err != nil {
				t.Fatalf("failed to create cached rep: %v", err)
			}
			targetFiles := func() []string {
				files, err := queryStrings(cacheDB, `SELECT TARGET_FILE FROM `+sqlite3impl.QuoteIdent(rebuildCacheTable)+` ORDER BY rowid`)
				if err != nil {
					t.Fatalf("failed to read cache table: %v", err)
				}
				return files
			}
			if err := cached.UpdateCache(ctx); err != nil {
				t.Fatalf("1回目の UpdateCache failed: %v", err)
			}
			isInterrupting = true
			if err := cached.UpdateCache(ctx); err != nil {
				t.Fatalf("UpdateCache failed: %v", err)
			}
			if got, want := targetFiles(), []string{"before.txt", "renamed.txt"}; isInterrupting || !slices.Equal(got, want) {
				t.Errorf("更新の後のキャッシュ = %q, want %q（割り込んだ = %v）", got, want, !isInterrupting)
			}
			// 次の更新では、コピーにも入っている（足した行が2つに増えない）
			if err := cached.UpdateCache(ctx); err != nil {
				t.Fatalf("3回目の UpdateCache failed: %v", err)
			}
			if got, want := targetFiles(), []string{"before.txt", "renamed.txt", "uploaded.txt"}; !slices.Equal(slices.Sorted(slices.Values(got)), want) {
				t.Errorf("次の更新の後のキャッシュ = %q, want %q", got, want)
			}
		})
	}
}

// updatedIDFKyou は、下層の更新（元の DB のコピー）が終わった直後に割り込む。
type updatedIDFKyou struct {
	IDFKyouRepository
	after func() error
}

func (u updatedIDFKyou) UpdateCache(ctx context.Context) error {
	return errors.Join(u.IDFKyouRepository.UpdateCache(ctx), u.after())
}

// TestIDFUpdateCacheOrdersSameVersionRowsLikeOriginalDB は、同じ秒に保存と削除をしたファイルの記録が、
// 更新の後に、全行を入れ直したときと同じ並びになることを確かめる。消した記録かどうかは、先に並ぶほうの行で決まる。
func TestIDFUpdateCacheOrdersSameVersionRowsLikeOriginalDB(t *testing.T) {
	ctx := context.Background()
	base := newTempIDFKyouRepo(t)
	added := makeIDFKyou("id", "file.txt")
	deleted := added
	deleted.IsDeleted = true
	deleted.RelatedTime = added.RelatedTime.Add(time.Hour)

	cacheDB := openMemoryDB(t)
	cached, err := NewIDFCachedRep(ctx, rowsReadIDFKyou{base, func() error { return nil }}, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
	if err != nil {
		t.Fatalf("failed to create cached rep: %v", err)
	}
	save := func(idfKyou IDFKyou) {
		t.Helper()
		if err := base.AddIDFKyouInfo(ctx, idfKyou); err != nil {
			t.Fatalf("failed to add to base rep: %v", err)
		}
		// 元の DB から読むと、保管場所の名前などが入る。本番の保存も、それを入れてからキャッシュへ書く
		rows, err := base.FindIDFKyou(ctx, &find.FindQuery{})
		if err != nil {
			t.Fatalf("FindIDFKyou: %v", err)
		}
		index := slices.IndexFunc(rows, func(row IDFKyou) bool { return row.ID == idfKyou.ID && row.IsDeleted == idfKyou.IsDeleted })
		if err := cached.AddIDFKyouInfo(ctx, rows[index]); err != nil {
			t.Fatalf("failed to add to cached rep: %v", err)
		}
	}
	if err := base.AddIDFKyouInfo(ctx, makeIDFKyou("other", "other.txt")); err != nil {
		t.Fatalf("failed to prepare base rep: %v", err)
	}
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("1回目の UpdateCache failed: %v", err)
	}
	save(added)
	save(deleted)
	if got := readCachedRows(t, cacheDB)["id"]; len(got) != 2 || got[0].isDeleted {
		t.Fatalf("保存した直後のキャッシュ = %+v, want 保存した順（テストの前提）", got)
	}
	writes := recordCacheTableWrites(t, cacheDB)
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	if got := readCachedRows(t, cacheDB)["id"]; len(got) != 2 || !got[0].isDeleted {
		t.Errorf("更新の後のキャッシュ = %+v, want 消した行が先（関連時刻の新しい順）", got)
	}
	// 前に開いていた rep が足した行が表に残っていても、開き直した rep の最初の更新で並びがそろう
	if _, err := cacheDB.Exec(`UPDATE ` + sqlite3impl.QuoteIdent(rebuildCacheTable) + ` SET rowid = rowid + 1000 WHERE ID = 'id' AND IS_DELETED = 1`); err != nil {
		t.Fatalf("failed to change row order: %v", err)
	}
	if got := readCachedRows(t, cacheDB)["id"]; len(got) != 2 || got[0].isDeleted {
		t.Fatalf("並びを変えた後のキャッシュ = %+v, want 消した行が後（テストの前提）", got)
	}
	cached, err = NewIDFCachedRep(ctx, rowsReadIDFKyou{base, func() error { return nil }}, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
	if err != nil {
		t.Fatalf("failed to recreate cached rep: %v", err)
	}
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("開き直した後の UpdateCache failed: %v", err)
	}
	if got := readCachedRows(t, cacheDB)["id"]; len(got) != 2 || !got[0].isDeleted {
		t.Errorf("開き直した後のキャッシュ = %+v, want 消した行が先（関連時刻の新しい順）", got)
	}
	// 並びをそろえたら、次からは違う行だけを書く
	writes()
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("最後の UpdateCache failed: %v", err)
	}
	if inserted, removed := writes(); len(inserted) != 0 || len(removed) != 0 {
		t.Errorf("変わっていないのに書いた行 = %q, 消した行 = %q", inserted, removed)
	}
}

// TestUpdateCacheForgetsAddedRowsWhenRebuildFails は、作り直しが途中で失敗しても、
// 足された行を覚える状態のまま残らない（以後の保存を覚え続けてメモリが増えない）ことを確かめる。
func TestUpdateCacheForgetsAddedRowsWhenRebuildFails(t *testing.T) {
	ctx := context.Background()
	errRead := errors.New("読み取りの失敗")

	tests := []struct {
		name    string
		prepare func(cancel context.CancelFunc, cacheDB *sql.DB) error
	}{
		{"元の DB の読み取りの失敗", func(context.CancelFunc, *sql.DB) error { return errRead }},
		{"読み終わった直後の中断", func(cancel context.CancelFunc, _ *sql.DB) error { cancel(); return nil }},
		{"キャッシュ表への書き込みの失敗", func(_ context.CancelFunc, cacheDB *sql.DB) error {
			_, err := cacheDB.Exec(`DROP TABLE ` + sqlite3impl.QuoteIdent(rebuildCacheTable))
			return err
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			updateCtx, cancel := context.WithCancel(ctx)
			defer cancel()
			cacheDB := openMemoryDB(t)
			base := newTempKmemoRepo(t)
			if err := base.AddKmemoInfo(ctx, makeKmemo("before", "本文")); err != nil {
				t.Fatalf("failed to prepare base rep: %v", err)
			}
			var cached KmemoRepository
			wrapped := rowsReadKmemo{base, func() error {
				if err := cached.AddKmemoInfo(ctx, makeKmemo("added", "本文")); err != nil {
					t.Errorf("failed to add while rebuilding: %v", err)
				}
				return tt.prepare(cancel, cacheDB)
			}}
			cached, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, wrapped, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
			if err != nil {
				t.Fatalf("failed to create cached rep: %v", err)
			}
			if err := cached.UpdateCache(updateCtx); err == nil {
				t.Fatalf("UpdateCache が失敗しない（テストの前提が成り立っていない）")
			}
			during := &cached.(*kmemoRepositoryCachedSQLite3Impl).duringRebuild
			if during.rebuilding != 0 || len(during.added) != 0 {
				t.Errorf("失敗の後も作り直し中のまま: rebuilding=%d added=%d", during.rebuilding, len(during.added))
			}
			// 失敗した回を数えると、変わる前の中身から集めた最新版アドレスを、集め終えたことにしてしまう
			assertLatestDataAddressVersion(t, cached, 0)
		})
	}
}

// TestWriteThroughDuringRebuildOverlapping は、作り直しが重なったとき、先に終わったほうが、
// まだ続いているほうに必要な行を捨てないことを確かめる。
func TestWriteThroughDuringRebuildOverlapping(t *testing.T) {
	versionOf := func(kmemo Kmemo) (string, time.Time) { return kmemo.ID, kmemo.UpdateTime }
	var during writeThroughDuringRebuild[Kmemo]

	during.add(makeKmemo("before-rebuild", ""))
	endFirst := during.begin()
	during.add(makeKmemo("added", ""))
	endSecond := during.begin()
	endFirst()

	got := during.merge(nil, versionOf)
	if len(got) != 1 || got[0].ID != "added" {
		t.Errorf("先に終わった作り直しのあとに残る行 = %+v, want added だけ", got)
	}
	endSecond()
	if got := during.merge(nil, versionOf); len(got) != 0 {
		t.Errorf("全部の作り直しが終わったあとに残る行 = %+v, want 0 件", got)
	}
}

// TestUpdateCacheConcurrentAdds は、保存と作り直しを同時に繰り返しても、保存した記録が1件も欠けないことを確かめる
// （-race で実行すると、ロックの取り忘れも見つかる）。
func TestUpdateCacheConcurrentAdds(t *testing.T) {
	ctx := context.Background()
	const adds = 60
	base := newTempKmemoRepo(t)
	cacheDB := openSharedMemoryDB(t)
	cached, err := NewKmemoRepositoryCachedSQLite3Impl(ctx, base, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
	if err != nil {
		t.Fatalf("failed to create cached rep: %v", err)
	}

	added := make(chan struct{})
	go func() {
		defer close(added)
		for i := range adds {
			kmemo := makeKmemo(fmt.Sprintf("concurrent-%d", i), "本文")
			if err := errors.Join(base.AddKmemoInfo(ctx, kmemo), cached.AddKmemoInfo(ctx, kmemo)); err != nil {
				t.Errorf("failed to add kmemo: %v", err)
				return
			}
		}
	}()
	for done := false; !done; {
		select {
		case <-added:
			done = true
		default:
			if err := cached.UpdateCache(ctx); err != nil {
				t.Errorf("UpdateCache failed: %v", err)
				<-added
				done = true
			}
		}
	}

	got := readCachedRows(t, cacheDB)
	for i := range adds {
		if id := fmt.Sprintf("concurrent-%d", i); len(got[id]) == 0 {
			t.Errorf("%s がキャッシュから消えた", id)
		}
	}
}

// overtakingLatestDataRepositoryAddressDAO は、UpdateCache がアドレスを集め終えたあと（表の全件読みの直後）に
// 別の保存を割り込ませる。
type overtakingLatestDataRepositoryAddressDAO struct {
	gkill_cache.LatestDataRepositoryAddressDAO
	overtake func()
}

func (d *overtakingLatestDataRepositoryAddressDAO) GetAllLatestDataRepositoryAddresses(ctx context.Context) (map[string]gkill_cache.LatestDataRepositoryAddress, error) {
	addresses, err := d.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
	if d.overtake != nil {
		d.overtake()
		d.overtake = nil
	}
	return addresses, err
}

// TestUpdateCacheKeepsNewerLatestDataAddress は、アドレスを集めているあいだに保存された新しいバージョンのアドレスを、
// 集めた古いほうで上書きしないことを確かめる。
func TestUpdateCacheKeepsNewerLatestDataAddress(t *testing.T) {
	ctx := context.Background()
	repositories, err := NewGkillRepositories(sanitizeTestUserID(t.Name()))
	if err != nil {
		t.Fatalf("failed to create repositories: %v", err)
	}
	repositories.ReKyouReps.GkillRepositories = repositories
	t.Cleanup(func() { _ = repositories.Close(context.Background()) })

	kmemoRep := newTempKmemoRepo(t)
	repositories.Reps = Repositories{kmemoRep}
	for _, id := range []string{"edited", "untouched"} {
		if err := kmemoRep.AddKmemoInfo(ctx, makeKmemo(id, "本文")); err != nil {
			t.Fatalf("failed to add kmemo: %v", err)
		}
	}

	newer := testTime().Add(time.Hour)
	addressDAO := repositories.LatestDataRepositoryAddressDAO
	repositories.LatestDataRepositoryAddressDAO = &overtakingLatestDataRepositoryAddressDAO{
		LatestDataRepositoryAddressDAO: addressDAO,
		overtake: func() {
			address := gkill_cache.LatestDataRepositoryAddress{
				TargetID: "edited", LatestDataRepositoryName: "newer", DataUpdateTime: newer, LatestDataRepositoryAddressUpdatedTime: time.Now(),
			}
			repositories.SetLatestDataRepositoryAddress(address.TargetID, address)
			if _, err := addressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, address); err != nil {
				t.Errorf("failed to write newer address: %v", err)
			}
		},
	}
	if err := repositories.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}

	for id, want := range map[string]time.Time{"edited": newer, "untouched": testTime()} {
		inMemory, exist := repositories.GetLatestDataRepositoryAddress(id)
		if !exist || inMemory.DataUpdateTime.Unix() != want.Unix() {
			t.Errorf("%s のメモリ上のアドレスの更新時刻 = %v (exist=%v), want %v", id, inMemory.DataUpdateTime, exist, want)
		}
		inTable, err := addressDAO.GetLatestDataRepositoryAddress(ctx, id)
		if err != nil {
			t.Fatalf("failed to read address table: %v", err)
		}
		if inTable == nil || inTable.DataUpdateTime.Unix() != want.Unix() {
			t.Errorf("%s の表のアドレス = %+v, want 更新時刻 %v", id, inTable, want)
		}
	}
}
