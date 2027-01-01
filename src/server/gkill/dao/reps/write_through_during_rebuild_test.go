package reps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// キャッシュ rep の作り直し（元の DB を読む → ロックを取る → 全行を入れ直す）の途中で保存された記録が、
// キャッシュから消えないことを確かめる（write_through_during_rebuild.go）。
//
// 元の DB を全件読む関数が返った直後に保存を割り込ませるために、下の rowsRead〇〇 で元の rep を包む。

type rowsReadKC struct {
	KCRepository
	after func() error
}

func (r rowsReadKC) FindKC(ctx context.Context, query *find.FindQuery) ([]KC, error) {
	rows, err := r.KCRepository.FindKC(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadKmemo struct {
	KmemoRepository
	after func() error
}

func (r rowsReadKmemo) FindKmemo(ctx context.Context, query *find.FindQuery) ([]Kmemo, error) {
	rows, err := r.KmemoRepository.FindKmemo(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadLantana struct {
	LantanaRepository
	after func() error
}

func (r rowsReadLantana) FindLantana(ctx context.Context, query *find.FindQuery) ([]Lantana, error) {
	rows, err := r.LantanaRepository.FindLantana(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadMi struct {
	MiRepository
	after func() error
}

func (r rowsReadMi) FindMi(ctx context.Context, query *find.FindQuery) ([]Mi, error) {
	rows, err := r.MiRepository.FindMi(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadNlog struct {
	NlogRepository
	after func() error
}

func (r rowsReadNlog) FindNlog(ctx context.Context, query *find.FindQuery) ([]Nlog, error) {
	rows, err := r.NlogRepository.FindNlog(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadNotification struct {
	NotificationRepository
	after func() error
}

func (r rowsReadNotification) FindNotifications(ctx context.Context, query *find.FindQuery) ([]Notification, error) {
	rows, err := r.NotificationRepository.FindNotifications(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadText struct {
	TextRepository
	after func() error
}

func (r rowsReadText) FindTexts(ctx context.Context, query *find.FindQuery) ([]Text, error) {
	rows, err := r.TextRepository.FindTexts(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadTimeIs struct {
	TimeIsRepository
	after func() error
}

func (r rowsReadTimeIs) FindTimeIs(ctx context.Context, query *find.FindQuery) ([]TimeIs, error) {
	rows, err := r.TimeIsRepository.FindTimeIs(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadURLog struct {
	URLogRepository
	after func() error
}

func (r rowsReadURLog) FindURLog(ctx context.Context, query *find.FindQuery) ([]URLog, error) {
	rows, err := r.URLogRepository.FindURLog(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadTag struct {
	TagRepository
	after func() error
}

func (r rowsReadTag) FindTags(ctx context.Context, query *find.FindQuery) ([]Tag, error) {
	rows, err := r.TagRepository.FindTags(ctx, query)
	return rows, errors.Join(err, r.after())
}

type rowsReadReKyou struct {
	ReKyouRepository
	after func() error
}

func (r rowsReadReKyou) GetReKyousAllLatest(ctx context.Context) ([]ReKyou, error) {
	rows, err := r.ReKyouRepository.GetReKyousAllLatest(ctx)
	return rows, errors.Join(err, r.after())
}

type rowsReadMiReKyou struct {
	MiReKyouRepository
	after func() error
}

func (r rowsReadMiReKyou) GetMiReKyousAllLatest(ctx context.Context) ([]MiReKyou, error) {
	rows, err := r.MiReKyouRepository.GetMiReKyousAllLatest(ctx)
	return rows, errors.Join(err, r.after())
}

// rebuildCase は1つの型について、元の rep・包み方・キャッシュ実装の作り方・書き方をまとめたもの。
type rebuildCase[E any, R interface{ UpdateCache(context.Context) error }] struct {
	newBase   func(t *testing.T) R
	wrap      func(base R, after func() error) R
	newCached func(ctx context.Context, base R, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (R, error)
	add       func(ctx context.Context, repo R, e E) error
	entity    E
	// sameRowPerDataType は、元の rep の全件読みが1件につき種類の数だけ同じ行を返す型（Mi）。
	// キャッシュ表にも同じ行が並び、読み取りの UNION が1つにまとめるので、続いた同じ行は1行と数える。
	sameRowPerDataType bool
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

func runRebuildCase[E any, R interface{ UpdateCache(context.Context) error }](t *testing.T, c rebuildCase[E, R]) {
	t.Helper()
	ctx := context.Background()

	version := func(id string, updateTime time.Time, updateUser string, isDeleted bool) E {
		e := c.entity
		setDistinctMetaFields(&e)
		v := reflect.ValueOf(&e).Elem()
		v.FieldByName("ID").SetString(id)
		v.FieldByName("UpdateTime").Set(reflect.ValueOf(updateTime))
		v.FieldByName("UpdateUser").SetString(updateUser)
		v.FieldByName("IsDeleted").SetBool(isDeleted)
		return e
	}

	base := c.newBase(t)
	addToBase := func(e E) error { return c.add(ctx, base, e) }
	for _, e := range []E{
		version("untouched", testTime(), "before", false),
		version("deleted-while-rebuilding", testTime(), "before", false),
		version("edited-in-same-second", testTime(), "before", false),
		version("read-and-written-through", testTime(), "before", false),
	} {
		if err := addToBase(e); err != nil {
			t.Fatalf("failed to prepare base rep: %v", err)
		}
	}

	var cached R
	interrupted := 0
	wrapped := c.wrap(base, func() error {
		interrupted++
		// 本番の保存と同じ順（元の DB へ書いてから、キャッシュへも同時に書く）
		for _, e := range []E{
			version("added-while-rebuilding", testTime2(), "after", false),
			version("deleted-while-rebuilding", testTime2(), "after", true),
			version("edited-in-same-second", testTime(), "after", false),
		} {
			if err := errors.Join(addToBase(e), c.add(ctx, cached, e)); err != nil {
				return err
			}
		}
		// 元の DB への書き込みは読み取りに間に合い、キャッシュへの書き込みだけが後になった記録
		return c.add(ctx, cached, version("read-and-written-through", testTime(), "before", false))
	})

	cacheDB := openMemoryDB(t)
	var err error
	cached, err = c.newCached(ctx, wrapped, cacheDB, &sync.RWMutex{}, rebuildCacheTable)
	if err != nil {
		t.Fatalf("failed to create cached rep: %v", err)
	}
	assertLatestDataAddressVersion(t, cached, 0)
	if err := cached.UpdateCache(ctx); err != nil {
		t.Fatalf("UpdateCache failed: %v", err)
	}
	assertLatestDataAddressVersion(t, cached, 1)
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

func TestUpdateCacheKeepsRecordsAddedWhileRebuilding(t *testing.T) {
	t.Run("kc", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[KC, KCRepository]{
			newBase:   newTempKCRepo,
			wrap:      func(base KCRepository, after func() error) KCRepository { return rowsReadKC{base, after} },
			newCached: NewKCRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo KCRepository, e KC) error { return repo.AddKCInfo(ctx, e) },
			entity:    makeKC("", "タイトル", 1),
		})
	})
	t.Run("kmemo", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Kmemo, KmemoRepository]{
			newBase:   newTempKmemoRepo,
			wrap:      func(base KmemoRepository, after func() error) KmemoRepository { return rowsReadKmemo{base, after} },
			newCached: NewKmemoRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo KmemoRepository, e Kmemo) error { return repo.AddKmemoInfo(ctx, e) },
			entity:    makeKmemo("", "本文"),
		})
	})
	t.Run("lantana", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Lantana, LantanaRepository]{
			newBase: newTempLantanaRepo,
			wrap: func(base LantanaRepository, after func() error) LantanaRepository {
				return rowsReadLantana{base, after}
			},
			newCached: NewLantanaRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo LantanaRepository, e Lantana) error { return repo.AddLantanaInfo(ctx, e) },
			entity:    makeLantana("", 5),
		})
	})
	t.Run("mi", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Mi, MiRepository]{
			newBase:            newTempMiRepo,
			wrap:               func(base MiRepository, after func() error) MiRepository { return rowsReadMi{base, after} },
			newCached:          NewMiRepositoryCachedSQLite3Impl,
			add:                func(ctx context.Context, repo MiRepository, e Mi) error { return repo.AddMiInfo(ctx, e) },
			entity:             makeMi("", "タイトル"),
			sameRowPerDataType: true,
		})
	})
	t.Run("nlog", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Nlog, NlogRepository]{
			newBase:   newTempNlogRepo,
			wrap:      func(base NlogRepository, after func() error) NlogRepository { return rowsReadNlog{base, after} },
			newCached: NewNlogRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo NlogRepository, e Nlog) error { return repo.AddNlogInfo(ctx, e) },
			entity:    makeNlog("", "タイトル", "ShopA", 100),
		})
	})
	t.Run("notification", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Notification, NotificationRepository]{
			newBase: newTempNotificationRepo,
			wrap: func(base NotificationRepository, after func() error) NotificationRepository {
				return rowsReadNotification{base, after}
			},
			newCached: NewNotificationRepositoryCachedSQLite3Impl,
			add: func(ctx context.Context, repo NotificationRepository, e Notification) error {
				return repo.AddNotificationInfo(ctx, e)
			},
			entity: makeNotification("", "target", "通知"),
		})
	})
	t.Run("text", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Text, TextRepository]{
			newBase:   newTempTextRepo,
			wrap:      func(base TextRepository, after func() error) TextRepository { return rowsReadText{base, after} },
			newCached: NewTextRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TextRepository, e Text) error { return repo.AddTextInfo(ctx, e) },
			entity:    makeText("", "target", "本文"),
		})
	})
	t.Run("timeis", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[TimeIs, TimeIsRepository]{
			newBase:   newTempTimeIsRepo,
			wrap:      func(base TimeIsRepository, after func() error) TimeIsRepository { return rowsReadTimeIs{base, after} },
			newCached: NewTimeIsRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TimeIsRepository, e TimeIs) error { return repo.AddTimeIsInfo(ctx, e) },
			entity:    makeTimeIs("", "タイトル"),
		})
	})
	t.Run("urlog", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[URLog, URLogRepository]{
			newBase:   newTempURLogRepo,
			wrap:      func(base URLogRepository, after func() error) URLogRepository { return rowsReadURLog{base, after} },
			newCached: NewURLogRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo URLogRepository, e URLog) error { return repo.AddURLogInfo(ctx, e) },
			entity:    makeURLog("", "https://example.com/", "タイトル"),
		})
	})
	t.Run("tag", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[Tag, TagRepository]{
			newBase:   newTempTagRepo,
			wrap:      func(base TagRepository, after func() error) TagRepository { return rowsReadTag{base, after} },
			newCached: NewTagRepositoryCachedSQLite3Impl,
			add:       func(ctx context.Context, repo TagRepository, e Tag) error { return repo.AddTagInfo(ctx, e) },
			entity:    makeTag("", "target", "TagA"),
		})
	})
	t.Run("rekyou", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[ReKyou, ReKyouRepository]{
			newBase: func(t *testing.T) ReKyouRepository { return newTempReKyouRepo(t, nil) },
			wrap:    func(base ReKyouRepository, after func() error) ReKyouRepository { return rowsReadReKyou{base, after} },
			newCached: func(ctx context.Context, base ReKyouRepository, cacheDB *sql.DB, m *sync.RWMutex, dbName string) (ReKyouRepository, error) {
				return NewReKyouRepositoryCachedSQLite3Impl(ctx, base, nil, cacheDB, m, dbName)
			},
			add:    func(ctx context.Context, repo ReKyouRepository, e ReKyou) error { return repo.AddReKyouInfo(ctx, e) },
			entity: makeReKyou("", "target"),
		})
	})
	t.Run("mirekyou", func(t *testing.T) {
		runRebuildCase(t, rebuildCase[MiReKyou, MiReKyouRepository]{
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
		})
	})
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
