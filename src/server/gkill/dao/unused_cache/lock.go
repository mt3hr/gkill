package unused_cache

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// lockFileName は、キャッシュの整理を同時に1つだけにするためのロックファイルです。中身はありません。
const lockFileName = "unused_cache.lock"

// clearLockWait は、キャッシュを消す側が、整理の終わりを待つ時間です。
const clearLockWait = 5 * time.Second

// ErrLocked は、ほかのプロセス（かこのプロセスの別の処理）がキャッシュを整理している最中であることです。
var ErrLocked = errors.New("another process is removing unused caches")

// Lock は、cacheRootDir（$GKILL_HOME/caches）の整理を始める権利を取ります。取れなければ、待たずに ErrLocked を返します。
//
// ロックは OS が持つので、プロセスが途中で終わっても残りません。返ってきた関数で外します。
func Lock(cacheRootDir string) (unlock func(), err error) {
	if err := os.MkdirAll(cacheRootDir, os.ModePerm); err != nil {
		return nil, fmt.Errorf("error at make cache root dir: %w", err)
	}
	file, err := os.OpenFile(filepath.Join(cacheRootDir, lockFileName), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return nil, fmt.Errorf("error at open unused cache lock file: %w", err)
	}
	if err := tryLockFile(file); err != nil {
		_ = file.Close()
		return nil, err
	}
	return func() {
		// 閉じるとロックも外れる
		if err := file.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at close unused cache lock file", "error", fmt.Sprintf("%q", err))
		}
	}, nil
}

// LockForClear は、キャッシュを丸ごと消す側（clear_cache と画面のキャッシュ削除）が取るロックです。
//
// 整理の途中なら少しだけ待ちます。それでも取れないときは、ロック無しで進めます。
// 整理の側は、消えたフォルダと消えた項目を無かったものとして扱うので、同時に動いても管理ファイルは壊れません。
func LockForClear(cacheRootDir string) (unlock func()) {
	deadline := time.Now().Add(clearLockWait)
	for {
		unlock, err := Lock(cacheRootDir)
		if err == nil {
			return unlock
		}
		if !errors.Is(err, ErrLocked) || time.Now().After(deadline) {
			return func() {}
		}
		time.Sleep(50 * time.Millisecond)
	}
}
