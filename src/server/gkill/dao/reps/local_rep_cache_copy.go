package reps

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// localRepCacheNeedsCopy は元DBファイルをローカルキャッシュへコピーし直す必要があるかを返します。
//
// 判定は mtime + サイズ です。
// どちらかを stat できないとき（初回・元ファイル消失）は、安全のため「要コピー」として扱います。
//
// この判定は *_local_cached.go の UpdateCache で
// 「閉じる → 消す → コピーし直す → 開き直す」を丸ごと飛ばすために使います。
// os.Remove のあとに呼んではいけません。
// 消してから stat すると cacheStatErr が必ず立つので常に「要コピー」になり、
// 変更のないrepまで LastUpdateCacheChanged() が true を返し、
// 上位のキャッシュrepが毎回フルリビルドします。
// 実データ（数百 rep・数十万行・外付けストレージ上の DB 数百本で GB 級）では
// これで update_cache 1回が分単位になっていました。
//
// 却下案（毎回リビルド／試行時点で基準を進める／ReKyou も変更検知に載せる）:
// documents/adr/0202-rebuild-cache-only-on-db-change.md
func localRepCacheNeedsCopy(originalDBFileName string, localCacheDBFileName string) bool {
	cacheStat, cacheStatErr := os.Stat(localCacheDBFileName)
	originalStat, originalStatErr := os.Stat(originalDBFileName)
	if originalStatErr != nil || cacheStatErr != nil {
		return true
	}
	return !originalStat.ModTime().Equal(cacheStat.ModTime()) || originalStat.Size() != cacheStat.Size()
}

// requireLocalRepCacheOriginal は元DBファイルがあることを確かめます。
//
// *_local_cached.go の UpdateCache は localRepCacheNeedsCopy が true のとき
// 「閉じる → 消す → コピーし直す → 開き直す」へ進みますが、元ファイルが消えていると
// コピーで失敗し、ローカルキャッシュを閉じて消したまま残ります。閉じて消す前にここで止めます。
// documents/adr/0223-never-recreate-a-missing-rep-db.md
func requireLocalRepCacheOriginal(originalDBFileName string) error {
	return sqlite3impl.RequireDBFile(originalDBFileName)
}

// copyLocalRepCacheDB は元DBファイルをローカルキャッシュへコピーします。
//
// コピー後に mtime を元ファイルへ合わせます。
// localRepCacheNeedsCopy はこの mtime を基準に比較するので、
// 合わせ忘れると次回以降も毎回コピーし直すことになります。
func copyLocalRepCacheDB(originalDBFileName string, localCacheDBFileName string) error {
	originalStat, err := os.Stat(originalDBFileName)
	if err != nil {
		return fmt.Errorf("error at stat file %s: %w", originalDBFileName, err)
	}

	originalDBFile, err := os.Open(originalDBFileName)
	if err != nil {
		return fmt.Errorf("error at open file %s: %w", originalDBFileName, err)
	}
	defer func() {
		err := originalDBFile.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close file opened for read", "error", fmt.Sprintf("%q", err))
		}
	}()

	cacheDBFile, err := os.Create(localCacheDBFileName)
	if err != nil {
		return fmt.Errorf("error at open file %s: %w", localCacheDBFileName, err)
	}

	_, copyErr := io.Copy(cacheDBFile, originalDBFile)
	// Chtimesより先に閉じる。開いたままだと、このあとのCloseで書き込み時刻が上書きされ、
	// 次回の localRepCacheNeedsCopy が必ず「要コピー」になる。
	closeErr := cacheDBFile.Close()
	if copyErr != nil {
		return fmt.Errorf("error at copy local cache db %s to %s: %w", originalDBFileName, localCacheDBFileName, copyErr)
	}
	if closeErr != nil {
		return fmt.Errorf("error at close local cache db %s: %w", localCacheDBFileName, closeErr)
	}

	os.Chtimes(localCacheDBFileName, originalStat.ModTime(), originalStat.ModTime())
	return nil
}
