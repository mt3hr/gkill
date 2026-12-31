// Package rep_cache_updater は、監視を有効にしたrep(デフォルトは無効)のファイルが変わったときに、キャッシュを更新する処理。
package rep_cache_updater

type FileRepCacheUpdater interface {
	RegisterWatchFileRep(rep CacheUpdatable, filename string, ignoreFilePrefixes []string, userID string) error
	RemoveWatchFileRep(filename string, userID string) error
	// KickAllPendingUpdates は、skip(一時停止)中に無視したファイル変更の更新スキャンを再開時に1回だけキックする。
	// 取りこぼし防止のcatch-up用で、SetSkipIDFがカウント0へ戻ったときに呼ぶ。
	KickAllPendingUpdates()
	Close() error
}
