package sqlite3impl

// journal_mode を DELETE のまま変えない理由（WAL の補助ファイルのせいで、.db だけのコピーが使えなくなる）:
// documents/adr/0204-keep-journal-mode-delete.md
// synchronous を FULL にした理由（DELETE + NORMAL だけがDBを破損させうる）:
// documents/adr/0215-data-db-synchronous-full.md

// 実データDBの接続設定の回帰テスト。
//
// とくに journal_mode は DELETE から変えてはいけない。
// WALにすると -wal / -shm のサイドカーができ、.db 単体をコピーしても
// 未チェックポイントの内容が失われる。gkillはrepを端末ごとの .db ファイルとして
// コピーして使う作りで、バックアップも単純なファイルコピーで済ませたいため。
//
// journal_mode と synchronous は**対で**見ること。
// 耐久性はどちらか一方ではなく組み合わせで決まり、上の理由で DELETE を選んでいる以上、
// synchronous は FULL でなければ電源断・I/O断でDBそのものが破損しうる。

import (
	"context"
	"path/filepath"
	"testing"
)

func TestGetSQLiteDBConnection_AppliesExpectedPragmas(t *testing.T) {
	ctx := context.Background()
	filename := filepath.Join(t.TempDir(), "pragma.db")

	// GetSQLiteDBConnection は無いファイルを作らない（ADR-0223）ので、作る側で先に置く。
	// PRAGMAはファイルが実在してから確定するものがあるので、表も1つ作っておく
	created, err := CreateSQLiteDBConnection(ctx, filename)
	if err != nil {
		t.Fatalf("CreateSQLiteDBConnection: %v", err)
	}
	if _, err := created.ExecContext(ctx, `CREATE TABLE T(A)`); err != nil {
		t.Fatalf("create table: %v", err)
	}
	_ = created.Close()

	db, err := GetSQLiteDBConnection(ctx, filename)
	if err != nil {
		t.Fatalf("GetSQLiteDBConnection: %v", err)
	}
	defer func() { _ = db.Close() }()

	cases := []struct {
		pragma string
		want   string
		reason string
	}{
		{"journal_mode", "delete", "WALにすると -wal/-shm ができて .db 単体のバックアップが不完全になる"},
		{"synchronous", "2", "FULL(2)。DELETE+NORMAL(1) は電源断・I/O断でDBが破損しうる組み合わせ"},
		{"cache_size", "-8000", "デフォルトの2MBでは大きいDBに足りない"},
		{"temp_store", "2", "MEMORY。ORDER BY の一時ソートがディスクに書かれるのを防ぐ"},
		{"busy_timeout", "6000", ""},
	}
	for _, c := range cases {
		var got string
		if err := db.QueryRowContext(ctx, "PRAGMA "+c.pragma).Scan(&got); err != nil {
			t.Errorf("PRAGMA %s: %v", c.pragma, err)
			continue
		}
		if got != c.want {
			t.Errorf("PRAGMA %s = %q, want %q (%s)", c.pragma, got, c.want, c.reason)
		}
	}

	// mmap_size は 0 でなければよい（実測で数十MBのDB全件スキャンが数百ms -> 数msになる）
	var mmapSize int64
	if err := db.QueryRowContext(ctx, "PRAGMA mmap_size").Scan(&mmapSize); err != nil {
		t.Errorf("PRAGMA mmap_size: %v", err)
	} else if mmapSize <= 0 {
		t.Errorf("mmap_size = %d。大きいDBの読み出しが遅くなる", mmapSize)
	}

	// デフォルトの MaxIdleConns(2) のままだと、超えた接続が使用後に即閉じられ
	// SQLiteのページキャッシュが毎回捨てられる
	stats := db.Stats()
	if stats.MaxOpenConnections <= 1 {
		t.Errorf("MaxOpenConnections = %d。読み取り並列ができない", stats.MaxOpenConnections)
	}
}
