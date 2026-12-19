package reps

import (
	"context"
	sqllib "database/sql"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// git の永続キャッシュ（本番が使うコンストラクタ）にも期間の単独索引があることを確かめる。
//
// ディスクに保存しない実装にだけ EnsureUnixColumnIndex を足してディスクに保存する実装が抜けたままだったので、
// 期間付きの git 検索が「ID 先頭の複合索引しか無い表」を全件スキャンして COMMIT_MESSAGE に LOWER() LIKE を掛けていた。
// 2つのコンストラクタの索引の集合を比較し、片方にだけ足す形の再発を止める。
func TestGitPersistentCacheHasSameIndexesAsSharedCache(t *testing.T) {
	ctx := context.Background()
	dbName := "TESTUSER_GIT_COMMIT_LOG"

	persistentPath := filepath.Join(t.TempDir(), "git_cache.db")
	persistentRep, err := NewGitRepCachedSQLite3ImplPersistent(ctx, &stubGitCommitLogRep{}, persistentPath, dbName, false)
	if err != nil {
		t.Fatalf("ディスクに保存する実装を開けない: %v", err)
	}
	t.Cleanup(func() { persistentRep.Close(ctx) })

	sharedDB, err := sqllib.Open("sqlite", filepath.Join(t.TempDir(), "git_shared.db"))
	if err != nil {
		t.Fatalf("open shared db: %v", err)
	}
	t.Cleanup(func() { sharedDB.Close() })
	if _, err := NewGitRepCachedSQLite3Impl(ctx, &stubGitCommitLogRep{}, sharedDB, &sync.RWMutex{}, dbName); err != nil {
		t.Fatalf("共有DBの実装を開けない: %v", err)
	}

	persistentDB, err := sqllib.Open("sqlite", persistentPath)
	if err != nil {
		t.Fatalf("open persistent db: %v", err)
	}
	t.Cleanup(func() { persistentDB.Close() })

	persistentIndexes := listIndexNames(t, persistentDB, dbName)
	sharedIndexes := listIndexNames(t, sharedDB, dbName)
	if !slices.Equal(persistentIndexes, sharedIndexes) {
		t.Fatalf("索引の集合が食い違う\n ディスクに保存する実装: %v\n共有DBの実装: %v", persistentIndexes, sharedIndexes)
	}
	periodIndex := "INDEX_" + dbName + "_RELATED_TIME_UNIX_ONLY"
	if !slices.Contains(persistentIndexes, periodIndex) {
		t.Fatalf("ディスクに保存する実装に期間の索引 %s が無い: %v", periodIndex, persistentIndexes)
	}

	// FindKyous と同じ組み立てで、期間 + 語の検索が期間の索引を使うこと
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
	end := time.Date(2026, 11, 30, 23, 59, 59, 0, time.Local)
	query := &find.FindQuery{Words: []string{"fix"}, CalendarStartTime: &start, CalendarEndTime: &end}
	queryArgs := []any{}
	whereCounter := 0
	whereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, dbName, dbName, &whereCounter, false, "RELATED_TIME_UNIX", []string{"COMMIT_MESSAGE"}, true, false, false, true, &queryArgs)
	if err != nil {
		t.Fatalf("GenerateFindSQLCommon: %v", err)
	}
	plan := explainQueryPlan(t, persistentDB, `SELECT ID FROM `+sqlite3impl.QuoteIdent(dbName)+` WHERE `+whereSQL, queryArgs...)
	if !strings.Contains(plan, periodIndex) {
		t.Fatalf("期間付きの検索が期間の索引を使っていない: %s", plan)
	}
}

func listIndexNames(t *testing.T, db *sqllib.DB, tableName string) []string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), `SELECT name FROM sqlite_master WHERE type = 'index' AND tbl_name = ? AND sql IS NOT NULL ORDER BY name`, tableName)
	if err != nil {
		t.Fatalf("list indexes: %v", err)
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatalf("scan index name: %v", err)
		}
		names = append(names, name)
	}
	return names
}

func explainQueryPlan(t *testing.T, db *sqllib.DB, query string, args ...any) string {
	t.Helper()
	rows, err := db.QueryContext(context.Background(), "EXPLAIN QUERY PLAN "+query, args...)
	if err != nil {
		t.Fatalf("explain: %v", err)
	}
	defer rows.Close()
	details := []string{}
	for rows.Next() {
		var selectID, order, from int
		var detail string
		if err := rows.Scan(&selectID, &order, &from, &detail); err != nil {
			t.Fatalf("scan plan: %v", err)
		}
		details = append(details, detail)
	}
	return strings.Join(details, " | ")
}
