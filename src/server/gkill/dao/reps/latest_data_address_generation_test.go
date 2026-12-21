package reps

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// 最新版アドレス表の書き込みの世代で RefreshLatestDataRepositoryAddresses の SQL を省く仕組み
// （latest_data_address_generation.go）のテスト。
//
// 省いてよいのは「前回反映してから表への書き込みが1件も無い」ときだけ。
// 書き込みの後に読み直さないと、検索が最新版の判定に古いアドレスを使う。

// addressQueryCountingDAO は表を読む SQL（全件・差分）の回数を数える。
type addressQueryCountingDAO struct {
	gkill_cache.LatestDataRepositoryAddressDAO
	queries atomic.Int64
}

func (d *addressQueryCountingDAO) GetAllLatestDataRepositoryAddresses(ctx context.Context) (map[string]gkill_cache.LatestDataRepositoryAddress, error) {
	d.queries.Add(1)
	return d.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
}

func (d *addressQueryCountingDAO) GetLatestDataRepositoryAddressByUpdateTimeAfter(ctx context.Context, updateTime time.Time, limit int64) (map[string]gkill_cache.LatestDataRepositoryAddress, error) {
	d.queries.Add(1)
	return d.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddressByUpdateTimeAfter(ctx, updateTime, limit)
}

// newGenerationTestRepositories は最新版アドレス DAO だけを持つ GkillRepositories を返す。
// tracked=false なら世代を数えない DAO（ファイルの DB のときと同じ）にする。
// seedRows 件の行を先に表へ入れておく（世代は数えない）。
func newGenerationTestRepositories(tb testing.TB, tracked bool, seedRows int) (*GkillRepositories, *addressQueryCountingDAO) {
	tb.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		tb.Fatalf("failed to open in-memory sqlite: %v", err)
	}
	// ":memory:" は接続ごとに別の DB になるので、並行のテストでも1本にそろえる
	db.SetMaxOpenConns(1)
	tb.Cleanup(func() { _ = db.Close() })
	dao, err := gkill_cache.NewLatestDataRepositoryAddressSQLite3Impl("testuser", db, &sync.RWMutex{})
	if err != nil {
		tb.Fatalf("NewLatestDataRepositoryAddressSQLite3Impl: %v", err)
	}
	if seedRows > 0 {
		base := time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)
		addresses := make([]gkill_cache.LatestDataRepositoryAddress, 0, seedRows)
		for i := range seedRows {
			addresses = append(addresses, gkill_cache.LatestDataRepositoryAddress{TargetID: fmt.Sprintf("seed-%d", i), LatestDataRepositoryName: "kmemo", DataUpdateTime: base, LatestDataRepositoryAddressUpdatedTime: base})
		}
		if _, err := dao.AddOrUpdateLatestDataRepositoryAddresses(context.Background(), addresses); err != nil {
			tb.Fatalf("AddOrUpdateLatestDataRepositoryAddresses: %v", err)
		}
	}
	counting := &addressQueryCountingDAO{LatestDataRepositoryAddressDAO: dao}
	var addressDAO gkill_cache.LatestDataRepositoryAddressDAO = counting
	if tracked {
		addressDAO = newGenerationCountingLatestDataRepositoryAddressDAO(counting, &atomic.Uint64{})
	}
	return &GkillRepositories{
		LatestDataRepositoryAddressDAO:                      addressDAO,
		lastUpdatedLatestDataRepositoryAddressCacheFindTime: time.Unix(0, 0),
	}, counting
}

// writeAddressOnlyToTable はメモリ上の表（SetLatestDataRepositoryAddress）を通さず、DB の表にだけ書く。
// Refresh が読み直さない限り、この行はメモリ上に現れない。
func writeAddressOnlyToTable(t *testing.T, repositories *GkillRepositories, targetID string) {
	t.Helper()
	// 更新時刻を少し先にしておく。差分の読み取りは「前回の読み取りの開始時刻以降」の行を拾うので、
	// 時刻の境目で読み落とすことがない（ここで確かめたいのは世代の判定だけ）
	updatedTime := time.Now().Add(time.Hour)
	_, err := repositories.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(context.Background(), gkill_cache.LatestDataRepositoryAddress{
		TargetID:                               targetID,
		LatestDataRepositoryName:               "kmemo",
		DataUpdateTime:                         updatedTime,
		LatestDataRepositoryAddressUpdatedTime: updatedTime,
	})
	if err != nil {
		t.Errorf("AddOrUpdateLatestDataRepositoryAddress(%s): %v", targetID, err)
	}
}

func TestRefreshLatestDataRepositoryAddresses_SkipsQueryWhenNothingWritten(t *testing.T) {
	ctx := context.Background()
	repositories, counting := newGenerationTestRepositories(t, true, 0)
	writeAddressOnlyToTable(t, repositories, "target-a")

	if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if got := counting.queries.Load(); got != 1 {
		t.Fatalf("初回の読み取り回数 = %d, want 1", got)
	}
	if _, ok := repositories.GetLatestDataRepositoryAddress("target-a"); !ok {
		t.Fatalf("初回の読み取りで target-a が入っていない")
	}

	for range 3 {
		if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
	}
	if got := counting.queries.Load(); got != 1 {
		t.Fatalf("書き込みが無いのに読み直した: 読み取り回数 = %d, want 1", got)
	}

	writeAddressOnlyToTable(t, repositories, "target-b")
	if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	if got := counting.queries.Load(); got != 2 {
		t.Fatalf("書き込みの後に読み直していない: 読み取り回数 = %d, want 2", got)
	}
	if _, ok := repositories.GetLatestDataRepositoryAddress("target-b"); !ok {
		t.Fatalf("書き込みの後の Refresh で target-b が入っていない")
	}
}

// 書き込みの種類（1件・まとめて・削除・全削除・rep ごとの削除）のどれでも世代が進むこと。
func TestGenerationCountingDAO_EveryWriteAdvancesGeneration(t *testing.T) {
	ctx := context.Background()
	repositories, _ := newGenerationTestRepositories(t, true, 0)
	dao := repositories.LatestDataRepositoryAddressDAO
	address := gkill_cache.LatestDataRepositoryAddress{TargetID: "target-a", LatestDataRepositoryName: "kmemo", DataUpdateTime: time.Unix(0, 0), LatestDataRepositoryAddressUpdatedTime: time.Unix(0, 0)}

	writes := []struct {
		name  string
		write func() error
	}{
		{"AddOrUpdateLatestDataRepositoryAddress", func() error {
			_, err := dao.AddOrUpdateLatestDataRepositoryAddress(ctx, address)
			return err
		}},
		{"AddOrUpdateLatestDataRepositoryAddresses", func() error {
			_, err := dao.AddOrUpdateLatestDataRepositoryAddresses(ctx, []gkill_cache.LatestDataRepositoryAddress{address})
			return err
		}},
		{"DeleteLatestDataRepositoryAddress", func() error {
			_, err := dao.DeleteLatestDataRepositoryAddress(ctx, &address)
			return err
		}},
		{"DeleteLatestDataRepositoryAddressInRep", func() error {
			_, err := dao.DeleteLatestDataRepositoryAddressInRep(ctx, "kmemo")
			return err
		}},
		{"DeleteAllLatestDataRepositoryAddress", func() error {
			_, err := dao.DeleteAllLatestDataRepositoryAddress(ctx)
			return err
		}},
	}
	for _, w := range writes {
		before, ok := repositories.latestDataAddressWriteGeneration()
		if !ok {
			t.Fatalf("世代を数える DAO なのに ok=false")
		}
		if err := w.write(); err != nil {
			t.Fatalf("%s: %v", w.name, err)
		}
		after, _ := repositories.latestDataAddressWriteGeneration()
		if after <= before {
			t.Errorf("%s の後に世代が進んでいない: %d → %d", w.name, before, after)
		}
	}
}

// 世代を数えない DAO（ファイルの DB のとき・テストの差し替え）では、今までどおり毎回読み直すこと。
func TestRefreshLatestDataRepositoryAddresses_UntrackedDAOQueriesEveryTime(t *testing.T) {
	ctx := context.Background()
	repositories, counting := newGenerationTestRepositories(t, false, 0)
	for range 3 {
		if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
			t.Fatalf("Refresh: %v", err)
		}
	}
	if got := counting.queries.Load(); got != 3 {
		t.Fatalf("読み取り回数 = %d, want 3", got)
	}
}

// 書き込みと Refresh が並行しても、書き込みがすべて終わった後の Refresh で全部の行が見えること。
// 世代を読んでから反映済みと記録するまでのあいだに書き込みが終わった場合に、
// その書き込みを「反映済み」と取り違えないことを確かめる（-race でも回す）。
func TestRefreshLatestDataRepositoryAddresses_ConcurrentWritesAreNotMissed(t *testing.T) {
	ctx := context.Background()
	repositories, _ := newGenerationTestRepositories(t, true, 0)
	writeAddressOnlyToTable(t, repositories, "seed")
	if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}

	const writers = 4
	const writesPerWriter = 25
	stop := make(chan struct{})
	var refreshers sync.WaitGroup
	for range 4 {
		refreshers.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
					t.Errorf("Refresh: %v", err)
					return
				}
			}
		})
	}

	var writeGroup sync.WaitGroup
	for w := range writers {
		writeGroup.Go(func() {
			for i := range writesPerWriter {
				writeAddressOnlyToTable(t, repositories, fmt.Sprintf("target-%d-%d", w, i))
			}
		})
	}
	writeGroup.Wait()
	close(stop)
	refreshers.Wait()

	if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
		t.Fatalf("Refresh: %v", err)
	}
	for w := range writers {
		for i := range writesPerWriter {
			id := fmt.Sprintf("target-%d-%d", w, i)
			if _, ok := repositories.GetLatestDataRepositoryAddress(id); !ok {
				t.Errorf("書き込み後の Refresh で %s が見えない", id)
			}
		}
	}
}

// 書き込みの無いあいだの Refresh（検索のたびに呼ばれる）の費用。
// untracked が今までの動き（毎回、排他ロック＋差分の SQL）、tracked が世代で省いたとき。
// 表の行数は合成データの 1000 件（ベンチの値）。
func BenchmarkRefreshLatestDataRepositoryAddresses_NoWrite(b *testing.B) {
	for _, tracked := range []bool{false, true} {
		name := "untracked"
		if tracked {
			name = "tracked"
		}
		b.Run(name, func(b *testing.B) {
			repositories, _ := newGenerationTestRepositories(b, tracked, 1000)
			ctx := context.Background()
			if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
				b.Fatalf("Refresh: %v", err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			b.RunParallel(func(pb *testing.PB) {
				for pb.Next() {
					if err := repositories.RefreshLatestDataRepositoryAddresses(ctx); err != nil {
						b.Errorf("Refresh: %v", err)
						return
					}
				}
			})
		})
	}
}
