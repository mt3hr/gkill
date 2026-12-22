package reps

// ワード検索の索引（word_search_fts.go）を、利用者のキャッシュ rep に付ける（ADR-0231）。

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

// wordSearchFTSCacheName は、索引をディスクに置くときのキャッシュの保存先の名前（caches/word_search_fts/<利用者>）。
const wordSearchFTSCacheName = "word_search_fts"

// wordSearchFTSTarget は、ワード検索の索引を付けられるキャッシュ rep。
type wordSearchFTSTarget interface {
	// wordSearchFTSSource は、キャッシュの DB・表の名前・表を守るロック・ワード検索の対象列を返す。
	// 対象列は、その rep の検索関数が GenerateFindSQLCommon に渡す列と同じにすること
	// （違うと whereWithCandidates が何もしない。word_search_fts_test.go が全種類で検査する）
	wordSearchFTSSource() (*sql.DB, string, *sync.RWMutex, []string)
	setWordSearchFTS(f *wordSearchFTS)
}

// 8種類のキャッシュ rep が wordSearchFTSTarget を満たすこと（AttachWordSearchIndexes は満たさない rep を何も言わずに飛ばすので、
// メソッドを消したり名前を変えたりしたらここでコンパイルエラーにする）。
var (
	_ wordSearchFTSTarget = (*kmemoRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*urlogRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*nlogRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*timeIsRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*kcRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*miRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*textRepositoryCachedSQLite3Impl)(nil)
	_ wordSearchFTSTarget = (*notificationRepositoryCachedSQLite3Impl)(nil)
)

// wordSearchFTSInMemory は、サーバ設定 is_fts_cache_in_memory（索引をメモリに置くか）。
// プロセスで最初に渡された値だけを使う（設定の変更は再起動後に反映する。それまでに初めて開いた利用者でだけ
// 先に反映される、ということを起こさない）。一度も渡されなければメモリに置く（サーバ設定のデフォルトと同じ）。
var wordSearchFTSInMemory atomic.Pointer[bool]

// SetWordSearchFTSInMemory は、サーバ設定の is_fts_cache_in_memory を渡す。最初の1回だけが効く。
func SetWordSearchFTSInMemory(inMemory bool) {
	wordSearchFTSInMemory.CompareAndSwap(nil, &inMemory)
}

func isWordSearchFTSInMemory() bool {
	inMemory := wordSearchFTSInMemory.Load()
	return inMemory == nil || *inMemory
}

// wordSearchFTSHandle は、付けた索引と、その DB。Close で両方を閉じる。
type wordSearchFTSHandle struct {
	fts *wordSearchFTS
	db  *sql.DB
}

// AttachWordSearchIndexes は、キャッシュ rep（CachedReps）にワード検索の索引を付けて、裏で作り始める。
// 索引を作れなかった種類は、索引なしの今の検索のまま（警告をログに出す）。キャッシュ rep が無い構成
// （--cache_in_memory=false）では何もしない。
func (g *GkillRepositories) AttachWordSearchIndexes(ctx context.Context) {
	targets := []struct {
		kind string
		rep  any
	}{
		{"KMEMO", g.CachedReps.Kmemo},
		{"URLOG", g.CachedReps.URLog},
		{"NLOG", g.CachedReps.Nlog},
		{"TIMEIS", g.CachedReps.TimeIs},
		{"KC", g.CachedReps.KC},
		{"MI", g.CachedReps.Mi},
		{"TEXT", g.CachedReps.Text},
		{"NOTIFICATION", g.CachedReps.Notification},
	}
	inMemory := isWordSearchFTSInMemory()
	for _, target := range targets {
		rep, ok := target.rep.(wordSearchFTSTarget)
		if !ok {
			continue
		}
		handle, err := openWordSearchFTS(ctx, g.userID, target.kind, inMemory, rep)
		if err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at open word search index. word search uses the plain LIKE", "kind", target.kind, "in_memory", inMemory, "error", fmt.Sprintf("%q", err))
			continue
		}
		rep.setWordSearchFTS(handle.fts)
		g.wordSearchIndexes = append(g.wordSearchIndexes, handle)
		handle.fts.startCatchUp()
	}
}

// openWordSearchFTS は、利用者・種類ごとの索引の DB を開いて索引を作る。
// ディスクのときに開けない・作れない（前回のファイルが壊れているなど）なら、ファイルを消して1回だけやり直す。
// 索引は起動のたびに作り直すので、ファイルを消しても失うものは無い。
func openWordSearchFTS(ctx context.Context, userID string, kind string, inMemory bool, rep wordSearchFTSTarget) (*wordSearchFTSHandle, error) {
	cacheDB, cacheTable, cacheMutex, columns := rep.wordSearchFTSSource()
	ftsTable := "WORD_SEARCH_FTS_" + kind

	if inMemory {
		db, err := openWordSearchFTSMemoryDB(userID, kind)
		if err != nil {
			return nil, err
		}
		fts, err := newWordSearchFTS(ctx, db, ftsTable, cacheDB, cacheTable, cacheMutex, columns)
		if err != nil {
			db.Close()
			return nil, err
		}
		return &wordSearchFTSHandle{fts: fts, db: db}, nil
	}

	dir, err := UserCacheDir(wordSearchFTSCacheName, userID)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, os.ModePerm); err != nil {
		return nil, fmt.Errorf("error at create word search index directory: %w", err)
	}
	path := filepath.Join(dir, kind+".db")
	var lastErr error
	for attempt := range 2 {
		if attempt == 1 {
			removeWordSearchFTSFile(path)
		}
		db, err := openWordSearchFTSFileDB(path)
		if err != nil {
			lastErr = err
			continue
		}
		fts, err := newWordSearchFTS(ctx, db, ftsTable, cacheDB, cacheTable, cacheMutex, columns)
		if err != nil {
			db.Close()
			lastErr = err
			continue
		}
		return &wordSearchFTSHandle{fts: fts, db: db}, nil
	}
	return nil, lastErr
}

// openWordSearchFTSMemoryDB は、メモリの索引の DB を開く。接続は1本にする。
// 共有キャッシュのメモリ DB に複数の接続で読み書きすると、書き込み中の読み取りが表のロックで失敗するため
// （失敗しても今の検索に戻るだけだが、作り直しのあいだ索引がほとんど使えなくなる）。
func openWordSearchFTSMemoryDB(userID string, kind string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI("gkill_word_search_fts_"+userID+"_"+kind)+"?mode=memory&cache=shared&_pragma=busy_timeout(6000)&_pragma=journal_mode(MEMORY)")
	if err != nil {
		return nil, fmt.Errorf("error at open word search index memory database: %w", err)
	}
	db.SetMaxOpenConns(1)
	// 0 にすると最後の接続が閉じてメモリ DB ごと消える
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	db.SetConnMaxIdleTime(0)
	return db, nil
}

// openWordSearchFTSFileDB は、ディスクの索引の DB を開く。作り直せる索引なので、書き込みの同期は省く。
// WAL にして、作り直しの書き込み中も検索が索引を読めるようにする。
func openWordSearchFTSFileDB(path string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filepath.ToSlash(path))+"?_pragma=busy_timeout(6000)&_pragma=journal_mode(WAL)&_pragma=synchronous(OFF)")
	if err != nil {
		return nil, fmt.Errorf("error at open word search index file database: %w", err)
	}
	db.SetMaxOpenConns(runtime.NumCPU())
	db.SetMaxIdleConns(runtime.NumCPU())
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("error at open word search index file database: %w", err)
	}
	return db, nil
}

func removeWordSearchFTSFile(path string) {
	for _, suffix := range []string{"", "-wal", "-shm", "-journal"} {
		if err := os.Remove(path + suffix); err != nil && !os.IsNotExist(err) {
			slog.Log(context.Background(), gkill_log.Warn, "error at remove word search index file", "path", fmt.Sprintf("%q", path+suffix), "error", fmt.Sprintf("%q", err))
		}
	}
}

// closeWordSearchIndexes は、付けた索引の作り直しを止めて、DB を閉じる。
// キャッシュ rep を閉じる前に呼ぶこと（作り直しはキャッシュの読み取りロックを取るので、
// rep の Close が書き込みロックを持ったまま待つと止まる）。
func (g *GkillRepositories) closeWordSearchIndexes() error {
	var errs []error
	for _, handle := range g.wordSearchIndexes {
		handle.fts.close()
		if err := handle.db.Close(); err != nil {
			errs = append(errs, fmt.Errorf("error at close word search index %s: %w", handle.fts.ftsTable, err))
		}
	}
	g.wordSearchIndexes = nil
	return errors.Join(errs...)
}
