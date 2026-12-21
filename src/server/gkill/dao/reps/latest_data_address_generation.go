package reps

import (
	"context"
	"sync"
	"sync/atomic"

	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// 最新版アドレス表（LATEST_DATA_REPOSITORY_ADDRESS）への書き込みの回数（世代）を数える。
//
// RefreshLatestDataRepositoryAddresses は検索のたびに呼ばれ、排他ロックを取って差分の SQL を実行していた。
// 表が変わっていないときはこの2つとも要らないので、書き込みのたびに世代を進め、
// 前回反映した世代と同じならロックも SQL も省く。
//
// 世代を数えるのはメモリ上のキャッシュ DB（--cache_in_memory=true）のときだけ。
// メモリ DB はこのプロセスの外から書けないので、このプロセス内の書き込みを全部数えれば漏れが無い。
// ファイルの DB のときは別のプロセスが書く可能性を否定しきれないので数えず、今までどおり毎回読む。
//
// 同じ利用者のメモリ DB（cache=shared）は、GkillRepositories を作り直しても同じものを共有するので、
// 世代は利用者ごとにプロセス全体で1つにする（作り直した前後の2つのインスタンスが同じ数を見る）。
var latestDataAddressWriteGenerations sync.Map // userID → *atomic.Uint64

func latestDataAddressWriteGenerationOf(userID string) *atomic.Uint64 {
	if gen, ok := latestDataAddressWriteGenerations.Load(userID); ok {
		return gen.(*atomic.Uint64)
	}
	gen, _ := latestDataAddressWriteGenerations.LoadOrStore(userID, &atomic.Uint64{})
	return gen.(*atomic.Uint64)
}

// latestDataAddressWriteGenerationReporter は書き込みの世代を返せる DAO。
// これを満たさない DAO（テストの差し替えなど）では世代を使わず、毎回読み直す。
type latestDataAddressWriteGenerationReporter interface {
	LatestDataAddressWriteGeneration() uint64
}

// generationCountingLatestDataRepositoryAddressDAO は書き込みのたびに世代を進める DAO の包み。
//
// 世代は書き込みが返ったあとで進める。成功・失敗にかかわらず進める（失敗でも一部が書かれている可能性があり、
// 余分に読み直すだけで害は無い）。書き込みの前に進めると、書き込みが終わる前にその世代で読み直して
// 「反映済み」と記録し、書いた行を読み落とす。
type generationCountingLatestDataRepositoryAddressDAO struct {
	gkill_cache.LatestDataRepositoryAddressDAO
	generation *atomic.Uint64
}

func newGenerationCountingLatestDataRepositoryAddressDAO(dao gkill_cache.LatestDataRepositoryAddressDAO, generation *atomic.Uint64) *generationCountingLatestDataRepositoryAddressDAO {
	return &generationCountingLatestDataRepositoryAddressDAO{LatestDataRepositoryAddressDAO: dao, generation: generation}
}

// LatestDataAddressWriteGeneration は今の書き込みの世代を返す。
func (d *generationCountingLatestDataRepositoryAddressDAO) LatestDataAddressWriteGeneration() uint64 {
	return d.generation.Load()
}

func (d *generationCountingLatestDataRepositoryAddressDAO) AddOrUpdateLatestDataRepositoryAddress(ctx context.Context, latestDataRepositoryAddress gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	defer d.generation.Add(1)
	return d.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
}

func (d *generationCountingLatestDataRepositoryAddressDAO) AddOrUpdateLatestDataRepositoryAddresses(ctx context.Context, latestDataRepositoryAddresses []gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	defer d.generation.Add(1)
	return d.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddresses(ctx, latestDataRepositoryAddresses)
}

func (d *generationCountingLatestDataRepositoryAddressDAO) DeleteLatestDataRepositoryAddress(ctx context.Context, latestDataRepositoryAddress *gkill_cache.LatestDataRepositoryAddress) (bool, error) {
	defer d.generation.Add(1)
	return d.LatestDataRepositoryAddressDAO.DeleteLatestDataRepositoryAddress(ctx, latestDataRepositoryAddress)
}

func (d *generationCountingLatestDataRepositoryAddressDAO) DeleteAllLatestDataRepositoryAddress(ctx context.Context) (bool, error) {
	defer d.generation.Add(1)
	return d.LatestDataRepositoryAddressDAO.DeleteAllLatestDataRepositoryAddress(ctx)
}

func (d *generationCountingLatestDataRepositoryAddressDAO) DeleteLatestDataRepositoryAddressInRep(ctx context.Context, repName string) (bool, error) {
	defer d.generation.Add(1)
	return d.LatestDataRepositoryAddressDAO.DeleteLatestDataRepositoryAddressInRep(ctx, repName)
}

// latestDataAddressWriteGeneration は DAO の書き込みの世代を返す。数えていない DAO なら ok=false。
func (g *GkillRepositories) latestDataAddressWriteGeneration() (generation uint64, ok bool) {
	reporter, ok := g.LatestDataRepositoryAddressDAO.(latestDataAddressWriteGenerationReporter)
	if !ok {
		return 0, false
	}
	return reporter.LatestDataAddressWriteGeneration(), true
}
