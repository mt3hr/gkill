package gkill_cache

// 最新版アドレス表への書き込みは、1件につき INSERT … ON CONFLICT(TARGET_ID) DO UPDATE の1文で行う。
// 以前は1件につき DELETE と INSERT の2文だった。ここでは以前の2文を参照実装として残し、
// 同じ書き込みを両方へ行って、表の中身（全列の値と型・行数）と読み取りの結果が同じことを確かめる。
//
// 表は起動オプション --cache_in_memory でメモリ DB とファイル DB のどちらにもなるので、両方で確かめる。
//
// 速さは同じプロセスで交互に実行した合計時間の比（upsert/delete-insert）と、1件あたりの確保回数で見る（ADR-0801 の追記）。
//
//	go test -run '^$' -bench BenchmarkAddOrUpdateLatestDataRepositoryAddress -benchtime 6x ./gkill/dao/reps/cache/

import (
	"context"
	"database/sql"
	"fmt"
	"math/rand/v2"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// addressWriteTestDBs は表を置く DB の種類。接続の設定は NewGkillRepositories と同じにする。
var addressWriteTestDBs = []struct {
	name       string
	open       func(tb testing.TB) *sql.DB
	writeCount int // 続けて書く比較の回数（テストの値）。ファイル DB は1文ごとにディスクへ書き終えるのを待つので少なくする
}{
	{"メモリDB", openAddressMemoryDB, 40},
	{"ファイルDB", openAddressFileDB, 12},
}

// addressMemoryDBSerial は、共有キャッシュのメモリ DB の名前がテストどうしで重ならないようにする番号。
var addressMemoryDBSerial atomic.Int64

func openAddressMemoryDB(tb testing.TB) *sql.DB {
	tb.Helper()
	name := fmt.Sprintf("gkill_memory_db_address_write_test_%d", addressMemoryDBSerial.Add(1))
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(name)+"?mode=memory&cache=shared&_txlock=immediate&_pragma=busy_timeout(6000)&_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)")
	if err != nil {
		tb.Fatalf("open memory db: %v", err)
	}
	db.SetMaxOpenConns(runtime.NumCPU())
	db.SetMaxIdleConns(runtime.NumCPU())
	tb.Cleanup(func() { db.Close() })
	return db
}

func openAddressFileDB(tb testing.TB) *sql.DB {
	tb.Helper()
	path := filepath.ToSlash(filepath.Join(tb.TempDir(), "testuser_cache_.db"))
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(path)+"?_pragma=busy_timeout(6000)&_pragma=synchronous(FULL)&_pragma=journal_mode(WAL)")
	if err != nil {
		tb.Fatalf("open file db: %v", err)
	}
	db.SetMaxIdleConns(runtime.NumCPU())
	tb.Cleanup(func() { db.Close() })
	return db
}

func newAddressDAO(tb testing.TB, db *sql.DB, userID string) *latestDataRepositoryAddressSQLite3Impl {
	tb.Helper()
	dao, err := NewLatestDataRepositoryAddressSQLite3Impl(userID, db, &sync.RWMutex{})
	if err != nil {
		tb.Fatalf("NewLatestDataRepositoryAddressSQLite3Impl: %v", err)
	}
	return dao.(*latestDataRepositoryAddressSQLite3Impl)
}

const referenceDeleteAddressSQL = `
DELETE FROM %s
WHERE TARGET_ID = ?`

const referenceInsertAddressSQL = `
INSERT INTO %s (
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
) VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)
`

func referenceInsertAddressArgs(address LatestDataRepositoryAddress) []any {
	return []any{
		address.IsDeleted,
		address.TargetID,
		address.TargetIDInData,
		address.LatestDataRepositoryName,
		address.DataUpdateTime.Unix(),
		address.LatestDataRepositoryAddressUpdatedTime.Unix(),
	}
}

// referenceWriteAddress は、以前の1件ずつ書く関数。DELETE と INSERT をそれぞれ準備して、トランザクション無しで実行する。
func referenceWriteAddress(ctx context.Context, db *sql.DB, tableName string, address LatestDataRepositoryAddress) error {
	deleteStmt, err := db.PrepareContext(ctx, fmt.Sprintf(referenceDeleteAddressSQL, sqlite3impl.QuoteIdent(tableName)))
	if err != nil {
		return err
	}
	defer deleteStmt.Close()
	if _, err := deleteStmt.ExecContext(ctx, []any{address.TargetID}...); err != nil {
		return err
	}
	insertStmt, err := db.PrepareContext(ctx, fmt.Sprintf(referenceInsertAddressSQL, sqlite3impl.QuoteIdent(tableName)))
	if err != nil {
		return err
	}
	defer insertStmt.Close()
	_, err = insertStmt.ExecContext(ctx, referenceInsertAddressArgs(address)...)
	return err
}

// referenceWriteAddresses は、以前の複数件を書く関数。1つのトランザクションの中で、1件ごとに DELETE と INSERT を実行する。
func referenceWriteAddresses(ctx context.Context, db *sql.DB, tableName string, addresses []LatestDataRepositoryAddress) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	deleteStmt, err := tx.PrepareContext(ctx, fmt.Sprintf(referenceDeleteAddressSQL, sqlite3impl.QuoteIdent(tableName)))
	if err != nil {
		return err
	}
	defer deleteStmt.Close()
	insertStmt, err := tx.PrepareContext(ctx, fmt.Sprintf(referenceInsertAddressSQL, sqlite3impl.QuoteIdent(tableName)))
	if err != nil {
		return err
	}
	defer insertStmt.Close()
	for _, address := range addresses {
		if _, err := deleteStmt.ExecContext(ctx, []any{address.TargetID}...); err != nil {
			return err
		}
		if _, err := insertStmt.ExecContext(ctx, referenceInsertAddressArgs(address)...); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// addressWriteMethods は書き込みの2つの関数（1件ずつと複数件）と、それぞれの以前の実装。
var addressWriteMethods = []struct {
	name      string
	write     func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error
	reference func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error
}{
	{
		name: "1件ずつ",
		write: func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error {
			for _, address := range addresses {
				if ok, err := dao.AddOrUpdateLatestDataRepositoryAddress(ctx, address); err != nil {
					return err
				} else if !ok {
					return fmt.Errorf("成功したのに false が返った: %q", address.TargetID)
				}
			}
			return nil
		},
		reference: func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error {
			for _, address := range addresses {
				if err := referenceWriteAddress(ctx, dao.db, dao.tableName, address); err != nil {
					return err
				}
			}
			return nil
		},
	},
	{
		name: "複数件",
		write: func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error {
			if ok, err := dao.AddOrUpdateLatestDataRepositoryAddresses(ctx, addresses); err != nil {
				return err
			} else if !ok {
				return fmt.Errorf("成功したのに false が返った（%d 件）", len(addresses))
			}
			return nil
		},
		reference: func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error {
			return referenceWriteAddresses(ctx, dao.db, dao.tableName, addresses)
		},
	},
}

// dumpAddressRows は表の全行を「IS_DELETED|TARGET_ID|TARGET_ID_IN_DATA|rep名|更新時刻|表の更新時刻」の形で返す。
// 値は SQLite の quote() を通すので、NULL と空文字、整数と文字列の違いも見える。
func dumpAddressRows(tb testing.TB, dao *latestDataRepositoryAddressSQLite3Impl) []string {
	tb.Helper()
	rows, err := dao.db.Query(`
SELECT
  quote(IS_DELETED) || '|' || quote(TARGET_ID) || '|' || quote(TARGET_ID_IN_DATA) || '|' || quote(LATEST_DATA_REPOSITORY_NAME)
  || '|' || quote(DATA_UPDATE_TIME_UNIX) || '|' || quote(LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX)
FROM ` + sqlite3impl.QuoteIdent(dao.tableName) + `
ORDER BY TARGET_ID, 1`)
	if err != nil {
		tb.Fatalf("dump: %v", err)
	}
	defer rows.Close()
	dumped := []string{}
	for rows.Next() {
		var row string
		if err := rows.Scan(&row); err != nil {
			tb.Fatalf("dump scan: %v", err)
		}
		dumped = append(dumped, row)
	}
	if err := rows.Err(); err != nil {
		tb.Fatalf("dump rows: %v", err)
	}
	return dumped
}

// addressTestTime はテストの基準時刻（切りのよい架空の値）。
var addressTestTime = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

func addressStringPointer(s string) *string { return &s }

// 決まった書き込みの後の表の中身を、書いた期待値と以前の実装の両方で確かめる。
func TestAddOrUpdateLatestDataRepositoryAddress_ReplacesEveryColumn(t *testing.T) {
	base := addressTestTime
	unix := base.Unix()
	before := LatestDataRepositoryAddress{
		IsDeleted: false, TargetID: "id-1", TargetIDInData: addressStringPointer("target-1"), LatestDataRepositoryName: "repo-alpha",
		DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base.Add(time.Minute),
	}
	other := LatestDataRepositoryAddress{
		IsDeleted: false, TargetID: "id-2", TargetIDInData: addressStringPointer("target-2"), LatestDataRepositoryName: "repo-alpha",
		DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base.Add(time.Minute),
	}
	otherRow := fmt.Sprintf("0|'id-2'|'target-2'|'repo-alpha'|%d|%d", unix, unix+60)

	scenarios := []struct {
		name   string
		writes [][]LatestDataRepositoryAddress
		want   []string
	}{
		{
			name:   "新しい ID は行が増える",
			writes: [][]LatestDataRepositoryAddress{{before}, {other}},
			want:   []string{fmt.Sprintf("0|'id-1'|'target-1'|'repo-alpha'|%d|%d", unix, unix+60), otherRow},
		},
		{
			name: "同じ ID は全部の列が新しい値になり、行は増えない。付いている先の ID は NULL に戻る",
			writes: [][]LatestDataRepositoryAddress{{before, other}, {{
				IsDeleted: true, TargetID: "id-1", TargetIDInData: nil, LatestDataRepositoryName: "repo-beta",
				DataUpdateTime: base.Add(time.Hour), LatestDataRepositoryAddressUpdatedTime: base.Add(2 * time.Hour),
			}}},
			want: []string{fmt.Sprintf("1|'id-1'|NULL|'repo-beta'|%d|%d", unix+3600, unix+7200), otherRow},
		},
		{
			name: "NULL だった付いている先の ID が値になる。空文字は NULL にならない",
			writes: [][]LatestDataRepositoryAddress{
				{
					{TargetID: "id-1", LatestDataRepositoryName: "repo-alpha", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base},
					{TargetID: "id-2", LatestDataRepositoryName: "repo-alpha", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base},
				},
				{
					{TargetID: "id-1", TargetIDInData: addressStringPointer("target-1"), LatestDataRepositoryName: "repo-alpha", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base},
					{TargetID: "id-2", TargetIDInData: addressStringPointer(""), LatestDataRepositoryName: "repo-alpha", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base},
				},
			},
			want: []string{
				fmt.Sprintf("0|'id-1'|'target-1'|'repo-alpha'|%d|%d", unix, unix),
				fmt.Sprintf("0|'id-2'|''|'repo-alpha'|%d|%d", unix, unix),
			},
		},
		{
			name: "1回の書き込みに同じ ID が2回あるときは、時刻に関わらず最後のものが残る",
			writes: [][]LatestDataRepositoryAddress{{
				{IsDeleted: true, TargetID: "id-1", TargetIDInData: addressStringPointer("target-1"), LatestDataRepositoryName: "repo-beta", DataUpdateTime: base.Add(time.Hour), LatestDataRepositoryAddressUpdatedTime: base.Add(time.Hour)},
				other,
				{TargetID: "id-1", LatestDataRepositoryName: "repo-alpha", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base},
			}},
			want: []string{fmt.Sprintf("0|'id-1'|NULL|'repo-alpha'|%d|%d", unix, unix), otherRow},
		},
		{
			// 新しいものだけを書くかどうかは呼び出し側（GkillRepositories.UpdateCache）が決める。ここでは比べない。
			name: "更新時刻が古い行でも上書きする",
			writes: [][]LatestDataRepositoryAddress{{before}, {{
				IsDeleted: true, TargetID: "id-1", TargetIDInData: addressStringPointer("target-9"), LatestDataRepositoryName: "repo-beta",
				DataUpdateTime: base.Add(-time.Hour), LatestDataRepositoryAddressUpdatedTime: base.Add(-time.Hour),
			}}},
			want: []string{fmt.Sprintf("1|'id-1'|'target-9'|'repo-beta'|%d|%d", unix-3600, unix-3600)},
		},
		{
			name: "大文字と小文字が違う ID は別の行。秒未満は切り捨てる",
			writes: [][]LatestDataRepositoryAddress{{
				{TargetID: "ID-1", LatestDataRepositoryName: "repo-beta", DataUpdateTime: base.Add(500 * time.Millisecond), LatestDataRepositoryAddressUpdatedTime: base.Add(500 * time.Millisecond)},
				before,
			}},
			want: []string{
				fmt.Sprintf("0|'ID-1'|NULL|'repo-beta'|%d|%d", unix, unix),
				fmt.Sprintf("0|'id-1'|'target-1'|'repo-alpha'|%d|%d", unix, unix+60),
			},
		},
	}

	ctx := context.Background()
	for _, dbKind := range addressWriteTestDBs {
		for _, method := range addressWriteMethods {
			for i, scenario := range scenarios {
				t.Run(fmt.Sprintf("%s/%s/%d_%s", dbKind.name, method.name, i, scenario.name), func(t *testing.T) {
					db := dbKind.open(t)
					dao := newAddressDAO(t, db, "testuser")
					referenceDAO := newAddressDAO(t, db, "testuser_reference")
					for _, addresses := range scenario.writes {
						if err := method.write(ctx, dao, addresses); err != nil {
							t.Fatalf("write: %v", err)
						}
						if err := method.reference(ctx, referenceDAO, addresses); err != nil {
							t.Fatalf("reference write: %v", err)
						}
					}
					if got := dumpAddressRows(t, dao); !slices.Equal(got, scenario.want) {
						t.Errorf("表の中身が期待と違う\n got: %s\nwant: %s", strings.Join(got, "\n      "), strings.Join(scenario.want, "\n      "))
					}
					if got := dumpAddressRows(t, referenceDAO); !slices.Equal(got, scenario.want) {
						t.Errorf("以前の実装の表の中身が期待と違う\n got: %s\nwant: %s", strings.Join(got, "\n      "), strings.Join(scenario.want, "\n      "))
					}
				})
			}
		}
	}
}

// 合成した書き込みの列（同じ ID の重なり・NULL と値の行き来・古い時刻を含む）を続けて行い、
// 1回ごとに表の全行と、索引を使う読み取りの結果が以前の実装と同じことを確かめる。
func TestAddOrUpdateLatestDataRepositoryAddress_MatchesDeleteInsert(t *testing.T) {
	ctx := context.Background()
	repNames := []string{"repo-alpha", "repo-beta", "repo-gamma"}

	for _, dbKind := range addressWriteTestDBs {
		for _, method := range addressWriteMethods {
			t.Run(dbKind.name+"/"+method.name, func(t *testing.T) {
				db := dbKind.open(t)
				dao := newAddressDAO(t, db, "testuser")
				referenceDAO := newAddressDAO(t, db, "testuser_reference")
				random := rand.New(rand.NewPCG(1, 2))
				minutes := func() time.Duration { return time.Duration(random.IntN(120)-60) * time.Minute }
				overwritten, resetToNull := 0, 0
				written := map[string]LatestDataRepositoryAddress{}

				for i := range dbKind.writeCount {
					addresses := make([]LatestDataRepositoryAddress, random.IntN(9))
					for j := range addresses {
						address := LatestDataRepositoryAddress{
							IsDeleted:                              random.IntN(4) == 0,
							TargetID:                               fmt.Sprintf("記録'%02d", random.IntN(10)),
							LatestDataRepositoryName:               repNames[random.IntN(len(repNames))],
							DataUpdateTime:                         addressTestTime.Add(minutes()),
							LatestDataRepositoryAddressUpdatedTime: addressTestTime.Add(minutes()),
						}
						switch random.IntN(3) {
						case 0:
							address.TargetIDInData = addressStringPointer(fmt.Sprintf("target-%02d", random.IntN(20)))
						case 1:
							address.TargetIDInData = addressStringPointer("")
						}
						if previous, exist := written[address.TargetID]; exist {
							overwritten++
							if previous.TargetIDInData != nil && address.TargetIDInData == nil {
								resetToNull++
							}
						}
						written[address.TargetID] = address
						addresses[j] = address
					}

					if err := method.write(ctx, dao, addresses); err != nil {
						t.Fatalf("%d 回目の write: %v", i, err)
					}
					if err := method.reference(ctx, referenceDAO, addresses); err != nil {
						t.Fatalf("%d 回目の reference write: %v", i, err)
					}

					got, want := dumpAddressRows(t, dao), dumpAddressRows(t, referenceDAO)
					if !slices.Equal(got, want) {
						t.Fatalf("%d 回目の書き込みの後、表の中身が以前の実装と違う\n got: %s\nwant: %s", i, strings.Join(got, "\n      "), strings.Join(want, "\n      "))
					}
					if len(got) != len(written) {
						t.Fatalf("%d 回目の書き込みの後の行数 = %d、want %d", i, len(got), len(written))
					}
					compareAddressReads(t, dao, referenceDAO, repNames)
				}
				if overwritten == 0 || resetToNull == 0 {
					t.Fatalf("上書き（%d 回）か NULL への戻し（%d 回）が1回も無く、比較になっていない", overwritten, resetToNull)
				}
			})
		}
	}
}

// 書き込みに失敗したら、表の中身は書く前のまま。
// 以前の1件ずつ書く関数は DELETE だけが済んで行が消えたので、ここは以前の実装とは比べない。
func TestAddOrUpdateLatestDataRepositoryAddress_FailureKeepsRows(t *testing.T) {
	ctx := context.Background()
	newAddress := func(targetID string, repName string) LatestDataRepositoryAddress {
		return LatestDataRepositoryAddress{
			TargetID: targetID, LatestDataRepositoryName: repName,
			DataUpdateTime: addressTestTime, LatestDataRepositoryAddressUpdatedTime: addressTestTime,
		}
	}
	for _, dbKind := range addressWriteTestDBs {
		for _, method := range addressWriteMethods {
			t.Run(dbKind.name+"/"+method.name, func(t *testing.T) {
				db := dbKind.open(t)
				dao := newAddressDAO(t, db, "testuser")
				if err := method.write(ctx, dao, []LatestDataRepositoryAddress{newAddress("id-1", "repo-alpha"), newAddress("id-2", "repo-alpha")}); err != nil {
					t.Fatalf("write: %v", err)
				}
				before := dumpAddressRows(t, dao)
				// id-2 の書き込みだけを失敗させる
				if _, err := db.Exec(`CREATE TRIGGER FAIL_ID_2 BEFORE INSERT ON ` + sqlite3impl.QuoteIdent(dao.tableName) + `
WHEN NEW.TARGET_ID = 'id-2' BEGIN SELECT RAISE(ABORT, 'テスト用のエラー'); END`); err != nil {
					t.Fatalf("create trigger: %v", err)
				}

				addresses := []LatestDataRepositoryAddress{newAddress("id-2", "repo-beta")}
				if method.name == "複数件" {
					// 先に書けた id-1 も、同じトランザクションなので元に戻る
					addresses = append([]LatestDataRepositoryAddress{newAddress("id-1", "repo-beta")}, addresses...)
				}
				if err := method.write(ctx, dao, addresses); err == nil || !strings.Contains(err.Error(), "テスト用のエラー") {
					t.Fatalf("失敗させた書き込みのエラー = %v、want テスト用のエラー", err)
				}
				if got := dumpAddressRows(t, dao); !slices.Equal(got, before) {
					t.Errorf("失敗した書き込みの後、表の中身が変わった\n got: %s\nwant: %s", strings.Join(got, "\n      "), strings.Join(before, "\n      "))
				}
			})
		}
	}
}

// compareAddressReads は、全件・rep 名（索引）・更新時刻（索引）の読み取りが同じ結果になることを確かめる。
func compareAddressReads(t *testing.T, dao *latestDataRepositoryAddressSQLite3Impl, referenceDAO *latestDataRepositoryAddressSQLite3Impl, repNames []string) {
	t.Helper()
	ctx := context.Background()
	compare := func(name string, read func(dao *latestDataRepositoryAddressSQLite3Impl) (map[string]LatestDataRepositoryAddress, error)) {
		t.Helper()
		got, err := read(dao)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		want, err := read(referenceDAO)
		if err != nil {
			t.Fatalf("%s（以前の実装の表）: %v", name, err)
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s の結果が以前の実装と違う\n got: %+v\nwant: %+v", name, got, want)
		}
	}
	compare("GetAllLatestDataRepositoryAddresses", func(dao *latestDataRepositoryAddressSQLite3Impl) (map[string]LatestDataRepositoryAddress, error) {
		return dao.GetAllLatestDataRepositoryAddresses(ctx)
	})
	for _, repName := range repNames {
		compare("GetLatestDataRepositoryAddressesByRepName "+repName, func(dao *latestDataRepositoryAddressSQLite3Impl) (map[string]LatestDataRepositoryAddress, error) {
			return dao.GetLatestDataRepositoryAddressesByRepName(ctx, repName)
		})
	}
	compare("GetLatestDataRepositoryAddressByUpdateTimeAfter", func(dao *latestDataRepositoryAddressSQLite3Impl) (map[string]LatestDataRepositoryAddress, error) {
		return dao.GetLatestDataRepositoryAddressByUpdateTimeAfter(ctx, addressTestTime, 1000)
	})
}

// addressBenchRowCount はベンチで1回に書く行数（合成データ）。
const addressBenchRowCount = 5_000

func newAddressBenchRows(count int) []LatestDataRepositoryAddress {
	random := rand.New(rand.NewPCG(3, 4))
	addresses := make([]LatestDataRepositoryAddress, count)
	for i := range addresses {
		addresses[i] = LatestDataRepositoryAddress{
			TargetID:                               fmt.Sprintf("%016x-%016x", random.Uint64(), random.Uint64()),
			LatestDataRepositoryName:               fmt.Sprintf("repo-%02d", i%30),
			DataUpdateTime:                         addressTestTime.Add(time.Duration(i) * time.Minute),
			LatestDataRepositoryAddressUpdatedTime: addressTestTime,
		}
		if i%3 == 0 {
			addresses[i].TargetIDInData = addressStringPointer(fmt.Sprintf("%016x-%016x", random.Uint64(), random.Uint64()))
		}
	}
	return addresses
}

// addressBenchTotal は片方の実装の合計時間と確保回数。
type addressBenchTotal struct {
	elapsed time.Duration
	mallocs uint64
}

func (t *addressBenchTotal) measure(b *testing.B, run func() error) {
	b.Helper()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	started := time.Now()
	err := run()
	t.elapsed += time.Since(started)
	runtime.ReadMemStats(&after)
	t.mallocs += after.Mallocs - before.Mallocs
	if err != nil {
		b.Fatal(err)
	}
}

// benchmarkAddressWrite は、今の実装と以前の実装を交互に（順番も1回ごとに入れ替えて）実行し、時間の比と確保回数を出す。
func benchmarkAddressWrite(b *testing.B, db *sql.DB, isEmptyTable bool, addresses []LatestDataRepositoryAddress,
	write func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error,
	reference func(ctx context.Context, dao *latestDataRepositoryAddressSQLite3Impl, addresses []LatestDataRepositoryAddress) error,
) {
	ctx := context.Background()
	dao := newAddressDAO(b, db, "testuser")
	referenceDAO := newAddressDAO(b, db, "testuser_reference")
	for _, target := range []*latestDataRepositoryAddressSQLite3Impl{dao, referenceDAO} {
		if err := referenceWriteAddresses(ctx, db, target.tableName, addresses); err != nil {
			b.Fatal(err)
		}
	}
	var total, referenceTotal addressBenchTotal
	runs := 0
	for b.Loop() {
		runs++
		for i := range addresses {
			addresses[i].LatestDataRepositoryAddressUpdatedTime = addressTestTime.Add(time.Duration(runs) * time.Minute)
		}
		if isEmptyTable {
			for _, target := range []*latestDataRepositoryAddressSQLite3Impl{dao, referenceDAO} {
				if _, err := target.DeleteAllLatestDataRepositoryAddress(ctx); err != nil {
					b.Fatal(err)
				}
			}
		}
		if runs%2 == 0 {
			total.measure(b, func() error { return write(ctx, dao, addresses) })
			referenceTotal.measure(b, func() error { return reference(ctx, referenceDAO, addresses) })
		} else {
			referenceTotal.measure(b, func() error { return reference(ctx, referenceDAO, addresses) })
			total.measure(b, func() error { return write(ctx, dao, addresses) })
		}
	}
	rowCount := float64(runs * len(addresses))
	b.ReportMetric(float64(total.elapsed)/float64(referenceTotal.elapsed), "upsert/delete-insert")
	b.ReportMetric(float64(total.mallocs)/rowCount, "upsert-allocs/row")
	b.ReportMetric(float64(referenceTotal.mallocs)/rowCount, "delete-insert-allocs/row")
}

func BenchmarkAddOrUpdateLatestDataRepositoryAddresses(b *testing.B) {
	for _, dbKind := range addressWriteTestDBs {
		for _, table := range []struct {
			name    string
			isEmpty bool
		}{{"空の表", true}, {"全件が既にある表", false}} {
			b.Run(dbKind.name+"/"+table.name, func(b *testing.B) {
				method := addressWriteMethods[1]
				benchmarkAddressWrite(b, dbKind.open(b), table.isEmpty, newAddressBenchRows(addressBenchRowCount), method.write, method.reference)
			})
		}
	}
}

func BenchmarkAddOrUpdateLatestDataRepositoryAddress(b *testing.B) {
	for _, dbKind := range addressWriteTestDBs {
		b.Run(dbKind.name, func(b *testing.B) {
			method := addressWriteMethods[0]
			benchmarkAddressWrite(b, dbKind.open(b), false, newAddressBenchRows(20), method.write, method.reference)
		})
	}
}
