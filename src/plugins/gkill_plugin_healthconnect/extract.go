package main

import (
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

// 書き出しの DB は ZIP の中にある SQLite で、SQLite は ZIP の中を直接は開けない。
// そこでキャッシュフォルダの下へ少しずつ書き出しながら展開し、読み終えたらすぐ消す。
//
// メモリに載せて開く（sqlite3_deserialize）方式は採らない。DB は数百 MB あり、
// 端末（Termux）のメモリに載せたうえ、ドライバの中でさらに複製が作られる。
// 展開したまま残す方式も採らない。週ごとの書き出しの数だけ数百 MB が溜まり続ける。

const (
	// sqliteHeader は SQLite のファイルの先頭16バイト。
	sqliteHeader = "SQLite format 3\x00"

	// staleExtractAge を過ぎた他のプロセスの展開フォルダは、異常終了したプロセスの残りとみなして消す。
	// 常駐ビルダ（gkill_server の中）と generate_plugin_cache（別プロセス）が同時に動きうるので、
	// 他のプロセスのフォルダは、明らかに古いものしか消さない。
	staleExtractAge = 6 * time.Hour
)

// errNotSQLite は ZIP の中の health_connect_export.db が SQLite ではなかった。
// 文はキャッシュ（snapshot.error）に残るので言語に依らない英語にし、設定画面で訳す（localizedSnapshotError）。
var errNotSQLite = errors.New("health_connect_export.db is not an SQLite file")

// extractRoot は展開先の親フォルダ。キャッシュ DB と同じフォルダの extract/。
func extractRoot(pluginDir string) string {
	return filepath.Join(filepath.Dir(sdk.CacheDBPath(pluginDir)), "extract")
}

// ownExtractDir はこのプロセスの展開先。プロセスごとに分ける。
func ownExtractDir(pluginDir string) string {
	return filepath.Join(extractRoot(pluginDir), strconv.Itoa(os.Getpid()))
}

// cleanupExtractDirs は展開の残骸を消す。構築を始めるときに呼ぶ。
// 自分のプロセスのフォルダは無条件に、他のプロセスのフォルダは staleExtractAge を過ぎたものだけ消す。
func cleanupExtractDirs(pluginDir string, now time.Time) {
	root := extractRoot(pluginDir)
	entries, err := os.ReadDir(root)
	if err != nil {
		return
	}
	own := strconv.Itoa(os.Getpid())
	for _, entry := range entries {
		path := filepath.Join(root, entry.Name())
		if entry.Name() != own {
			info, err := entry.Info()
			if err != nil || now.Sub(info.ModTime()) <= staleExtractAge {
				continue
			}
		}
		if err := removeAllWithRetry(path); err != nil {
			sdk.LogWarn("gkill_plugin_healthconnect: 展開の残骸を消せませんでした %s: %v", path, err)
		}
	}
}

// extractSnapshot は書き出しの DB を dir の下の一時ファイルへ展開し、そのパスを返す。
//
// 先に先頭16バイトで SQLite かを確かめる（中身が違えば展開しない）。
// ZIP の CRC32 は archive/zip が読み終わりに確かめるので、破損していれば io.Copy がエラーを返す。
// 失敗したときは途中のファイルを消してから返す（ディスクが足りないときも同じ）。
func extractSnapshot(entry sdk.SourceEntry, dir string) (string, error) {
	head, err := entry.ReadHead(len(sqliteHeader))
	if err != nil {
		return "", fmt.Errorf("error at read head of %s: %w", entry.Path, err)
	}
	if string(head) != sqliteHeader {
		return "", errNotSQLite
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("error at create extract dir %s: %w", dir, err)
	}
	file, err := os.CreateTemp(dir, "export-*.db")
	if err != nil {
		return "", fmt.Errorf("error at create extract file in %s: %w", dir, err)
	}
	path := file.Name()

	source, err := entry.Open()
	if err != nil {
		_ = file.Close()
		_ = removeExtracted(path)
		return "", err
	}
	_, copyErr := io.Copy(file, source)
	closeSourceErr := source.Close()
	closeFileErr := file.Close()
	if err := errors.Join(copyErr, closeSourceErr, closeFileErr); err != nil {
		_ = removeExtracted(path)
		return "", fmt.Errorf("error at extract %s: %w", entry.Path, err)
	}
	return path, nil
}

// openExtracted は展開した DB を読み取り専用で開く。
//
// immutable=1 なので -journal / -wal / -shm は作られず、ロックも取らない（展開したコピーは誰も書かない）。
func openExtracted(path string) (*sql.DB, error) {
	dsn := sdk.SQLiteFileURI(strings.ReplaceAll(path, `\`, "/")) +
		"?mode=ro&immutable=1&_pragma=query_only(1)&_pragma=temp_store(MEMORY)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("error at open extracted db %s: %w", path, err)
	}
	// 1本の接続で順に読む。接続を増やすとそれぞれがページキャッシュを持つ
	db.SetMaxOpenConns(1)
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("error at ping extracted db %s: %w", path, err)
	}
	return db, nil
}

// removeExtracted は展開したファイルと、SQLite が横に作りうるファイルを消す。
// Windows では閉じた直後に消せないことがあるので数回やり直す。
func removeExtracted(path string) error {
	var lastErr error
	for attempt := range 5 {
		if attempt != 0 {
			time.Sleep(200 * time.Millisecond)
		}
		lastErr = nil
		for _, target := range []string{path, path + "-journal", path + "-wal", path + "-shm"} {
			if err := os.Remove(target); err != nil && !errors.Is(err, fs.ErrNotExist) {
				lastErr = err
			}
		}
		if lastErr == nil {
			return nil
		}
	}
	return lastErr
}

// removeAllWithRetry はフォルダを丸ごと消す。removeExtracted と同じ理由で数回やり直す。
func removeAllWithRetry(path string) error {
	var err error
	for attempt := range 5 {
		if attempt != 0 {
			time.Sleep(200 * time.Millisecond)
		}
		if err = os.RemoveAll(path); err == nil {
			return nil
		}
	}
	return err
}
