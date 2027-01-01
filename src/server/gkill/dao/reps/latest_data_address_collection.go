package reps

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"context"
	"maps"
	"sync/atomic"

	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// latestDataAddressVersioner は、最新版アドレスの元になる中身が変わるたびに増える数を返せる rep が実装する任意インタフェースです。
//
// GkillRepositories.UpdateCache は、前に集めて保存し終えたときと数が同じ rep からは、最新版アドレスを集め直しません。
// 実装していない rep（キャッシュを使わない設定の rep・プラグイン）からは、毎回集めます。
//
// 数は「中身が変わった後」に増やすこと。先に増やすと、変わる前の中身から集めたのに、集め終えたことになります。
// AddXxxInfo による追加では増やしません。書き込み先の DB ファイルが変わっているので、
// 次の UpdateCache でキャッシュが作り直され、そのときに増えます。
type latestDataAddressVersioner interface {
	latestDataAddressVersion() uint64
}

// cacheRebuildCounter は、キャッシュ rep が中身を入れ直した回数を数えます。キャッシュ rep の構造体に埋め込んで使います。
type cacheRebuildCounter struct {
	rebuildCount atomic.Uint64
}

// countCacheRebuild は、入れ直しのトランザクションが成功した後に呼びます。
func (c *cacheRebuildCounter) countCacheRebuild() {
	c.rebuildCount.Add(1)
}

func (c *cacheRebuildCounter) latestDataAddressVersion() uint64 {
	return c.rebuildCount.Load()
}

// latestDataAddressCollection は、最新版アドレスをどこまで集めて保存し終えたかを覚えます。
// UpdateCache の排他（updateCacheMutex）の中だけで読み書きします。ゼロ値は「まだ何も集めていない」です。
type latestDataAddressCollection struct {
	// collected は、集めて表へ保存し終えたときの rep ごとの数。
	collected map[latestDataAddressVersioner]uint64
	// isLastSaved は、前の回が、集めたアドレスを表へ保存し終えたかどうか。
	isLastSaved bool
	// needsAnalyze は、キャッシュを入れ直したのに、まだ統計（ANALYZE）を取り直していないかどうか。
	needsAnalyze bool
}

// latestDataAddressCollector は、最新版アドレスを集められるもの（型別の rep の並び）です。
type latestDataAddressCollector interface {
	GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error)
}

// latestDataAddressPlan は、今回の UpdateCache で最新版アドレスを集める rep です。
type latestDataAddressPlan struct {
	// changed は、前に集め終えてから中身が変わった rep。まだ一度も集めていない rep（起動や読み直しの後の最初の1回）も入る。
	changed []latestDataAddressCollector
	// untracked は、中身が変わったかを答えられない rep。毎回集める。
	untracked []latestDataAddressCollector
	// versions は、changed の今の数。集めたアドレスを表へ保存し終えたら collected へ入れる。
	versions map[latestDataAddressVersioner]uint64
}

// planLatestDataAddressCollection は、最新版アドレスを集め直す rep を選びます。
func (g *GkillRepositories) planLatestDataAddressCollection(collected map[latestDataAddressVersioner]uint64) latestDataAddressPlan {
	plan := latestDataAddressPlan{versions: map[latestDataAddressVersioner]uint64{}}
	addTargetsOf(&plan, collected, latestDataAddressSources(g.Reps), func(reps []Repository) latestDataAddressCollector { return Repositories(reps) })
	addTargetsOf(&plan, collected, g.TagReps, func(reps []TagRepository) latestDataAddressCollector { return TagRepositories(reps) })
	addTargetsOf(&plan, collected, g.TextReps, func(reps []TextRepository) latestDataAddressCollector { return TextRepositories(reps) })
	addTargetsOf(&plan, collected, g.NotificationReps, func(reps []NotificationRepository) latestDataAddressCollector { return NotificationRepositories(reps) })
	return plan
}

// addTargetsOf は、同じ型の rep の並びを、中身が変わったものと答えられないものに分けて plan へ足します。
func addTargetsOf[R any](plan *latestDataAddressPlan, collected map[latestDataAddressVersioner]uint64, reps []R, collectorOf func([]R) latestDataAddressCollector) {
	changed, untracked := []R{}, []R{}
	for _, rep := range reps {
		versioner, ok := any(rep).(latestDataAddressVersioner)
		if !ok {
			untracked = append(untracked, rep)
			continue
		}
		version := versioner.latestDataAddressVersion()
		if collectedVersion, exist := collected[versioner]; exist && collectedVersion == version {
			continue
		}
		changed = append(changed, rep)
		plan.versions[versioner] = version
	}
	if len(changed) != 0 {
		plan.changed = append(plan.changed, collectorOf(changed))
	}
	if len(untracked) != 0 {
		plan.untracked = append(plan.untracked, collectorOf(untracked))
	}
}

// latestDataAddressSources は、最新版アドレスを実際に持っている rep の並びを返します。
//
// git のキャッシュ rep は、最新版アドレスをキャッシュ表ではなく、下の git リポジトリの全コミットから作ります。
// 1つのまとまりのままだと、どれか1つにコミットが増えただけで、全部の git リポジトリのコミットを読み直すことになるので、
// git リポジトリ1つずつに分けます。
func latestDataAddressSources(reps Repositories) []Repository {
	sources := make([]Repository, 0, len(reps))
	for _, rep := range reps {
		if cachedGitRep, ok := rep.(*gitCommitLogRepositoryCachedSQLite3Impl); ok {
			if gitReps, ok := cachedGitRep.gitRep.(GitCommitLogRepositories); ok {
				for _, gitRep := range gitReps {
					sources = append(sources, gitRep)
				}
				continue
			}
		}
		sources = append(sources, rep)
	}
	return sources
}

// collectLatestDataAddresses は、targets の最新版アドレスを順に集めます。
func collectLatestDataAddresses(ctx context.Context, targets []latestDataAddressCollector) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	collected := []gkill_cache.LatestDataRepositoryAddress{}
	for _, target := range targets {
		addrs, err := target.GetLatestDataRepositoryAddress(ctx, false)
		if err != nil {
			return nil, err
		}
		collected = append(collected, addrs...)
	}
	return collected, nil
}

// withoutKnownLatestDataAddresses は、メモリにある最新版アドレスと同じもの・それより古いものを除きます。
//
// 毎回集める rep（プラグインなど）のアドレスは、ほとんどの回で前と同じです。
// 先に除くと、変更が無い回に最新版アドレス表の全件を読まずに済みます。
//
// **メモリにあって表に無いアドレスがありうる回は、呼んではいけません。** 除いてしまうと、何度更新しても表に入りません。
// 呼び出し元（UpdateCache）は、次の2つの回にはこの関数を使わず、全部を表と比べます。
//   - 前の回が、表への書き込みに失敗した（latestDataAddressCollection.isLastSaved）
//   - 前の回より後に記録の保存があった（gkillRepositoriesSync.isLatestDataAddressSavedByAPI）。
//     保存はメモリを先に更新するので、表への書き込みだけが失敗していることがあります
func (g *GkillRepositories) withoutKnownLatestDataAddresses(addrs []gkill_cache.LatestDataRepositoryAddress) []gkill_cache.LatestDataRepositoryAddress {
	sync := g.syncState()
	sync.latestDataAddressesMutex.RLock()
	defer sync.latestDataAddressesMutex.RUnlock()

	unknown := []gkill_cache.LatestDataRepositoryAddress{}
	for _, addr := range addrs {
		current, exist := g.latestDataRepositoryAddresses[addr.TargetID]
		if exist && (current.DataUpdateTime.Unix() > addr.DataUpdateTime.Unix() || isSameLatestDataAddress(current, addr)) {
			continue
		}
		unknown = append(unknown, addr)
	}
	return unknown
}

// isSameLatestDataAddress は、アドレスを表へ書いた時刻のほかが全部同じかどうかを返します。
// 更新時刻は秒で比べます。表と rep の DB は秒までしか持たないので、1秒未満まで比べると、
// 1秒未満の端数のある記録を保存した後、変わっていないのに毎回「違う」ことになります。
func isSameLatestDataAddress(a gkill_cache.LatestDataRepositoryAddress, b gkill_cache.LatestDataRepositoryAddress) bool {
	targetIDInDataOf := func(addr gkill_cache.LatestDataRepositoryAddress) string {
		if addr.TargetIDInData == nil {
			return ""
		}
		return *addr.TargetIDInData
	}
	return a.IsDeleted == b.IsDeleted &&
		a.TargetID == b.TargetID &&
		targetIDInDataOf(a) == targetIDInDataOf(b) &&
		a.LatestDataRepositoryName == b.LatestDataRepositoryName &&
		a.DataUpdateTime.Unix() == b.DataUpdateTime.Unix()
}

// begin は、今回の収集を始めることを記録し、前の回が保存し終えていたかを返します。
func (c *latestDataAddressCollection) begin() (isLastSaved bool) {
	isLastSaved = c.isLastSaved
	c.isLastSaved = false
	return isLastSaved
}

// finish は、集めたアドレスを表へ保存し終えたことを記録します。
func (c *latestDataAddressCollection) finish(versions map[latestDataAddressVersioner]uint64) {
	if c.collected == nil {
		c.collected = map[latestDataAddressVersioner]uint64{}
	}
	maps.Copy(c.collected, versions)
	c.isLastSaved = true
}
