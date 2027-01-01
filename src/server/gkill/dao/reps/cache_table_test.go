package reps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// cacheTableTestRow は、cacheTable だけを確かめるための小さい表の1行。
type cacheTableTestRow struct {
	id         string
	updateTime int64
	title      string
}

const cacheTableTestName = `"CACHE_TABLE_TEST"`

type cacheTableTest struct {
	t       *testing.T
	db      *sql.DB
	m       *sync.RWMutex
	during  writeThroughDuringRebuild[cacheTableTestRow]
	commits []bool // afterCommit に渡された isRowsRemoved
	// isOrderChanged は、cacheTable の isOrderChanged が返す値
	isOrderChanged bool
}

func newCacheTableTest(t *testing.T, rows ...cacheTableTestRow) *cacheTableTest {
	t.Helper()
	c := &cacheTableTest{t: t, db: openSharedMemoryDB(t), m: &sync.RWMutex{}}
	// 中断された書き込みの接続は閉じられることがある。接続が0本になるとメモリの DB が消えるので、1本を開いたままにする
	conn, err := c.db.Conn(context.Background())
	if err != nil {
		t.Fatalf("failed to keep a connection: %v", err)
	}
	t.Cleanup(func() { conn.Close() })
	c.exec(`CREATE TABLE ` + cacheTableTestName + ` (ID NOT NULL, UPDATE_TIME_UNIX NOT NULL, TITLE)`)
	c.exec(`CREATE TABLE WRITES (KIND, ID)`)
	for _, row := range rows {
		c.insert(row)
	}
	c.exec(`CREATE TRIGGER RECORD_INSERT AFTER INSERT ON ` + cacheTableTestName + ` BEGIN INSERT INTO WRITES VALUES ('insert', NEW.ID); END`)
	c.exec(`CREATE TRIGGER RECORD_DELETE AFTER DELETE ON ` + cacheTableTestName + ` BEGIN INSERT INTO WRITES VALUES ('delete', OLD.ID); END`)
	return c
}

func (c *cacheTableTest) exec(query string, args ...any) {
	c.t.Helper()
	if _, err := c.db.Exec(query, args...); err != nil {
		c.t.Fatalf("failed to exec %s: %v", query, err)
	}
}

func (c *cacheTableTest) insert(row cacheTableTestRow) {
	c.t.Helper()
	c.exec(`INSERT INTO `+cacheTableTestName+` VALUES (?, ?, ?)`, row.id, row.updateTime, row.title)
}

func (c *cacheTableTest) update(ctx context.Context, rows iter.Seq2[cacheTableTestRow, error]) error {
	return cacheTable[cacheTableTestRow]{
		db:            c.db,
		m:             c.m,
		name:          cacheTableTestName,
		columns:       []string{"ID", "UPDATE_TIME_UNIX", "TITLE"},
		argsOf:        func(row cacheTableTestRow) []any { return []any{row.id, row.updateTime, row.title} },
		duringRebuild: &c.during,
		isOrderChanged: func() bool {
			if c.m.TryRLock() {
				c.m.RUnlock()
				c.t.Error("isOrderChanged を呼ぶときに書き込みロックを持っていない")
			}
			return c.isOrderChanged
		},
		afterCommit: func(isRowsRemoved bool) {
			if c.m.TryRLock() {
				c.m.RUnlock()
				c.t.Error("afterCommit を呼ぶときに書き込みロックを持っていない")
			}
			c.commits = append(c.commits, isRowsRemoved)
		},
	}.update(ctx, rows)
}

func cacheTableTestVersionOf(row cacheTableTestRow) (string, time.Time) {
	return row.id, time.Unix(row.updateTime, 0)
}

// rowsThen は、rows を渡し終えた後（違う行が決まった後・書き込みロックを取る前）に、1度だけ after を呼ぶ。
func (c *cacheTableTest) rowsThen(rows []cacheTableTestRow, after func()) iter.Seq2[cacheTableTestRow, error] {
	called := false
	return func(yield func(cacheTableTestRow, error) bool) {
		for row, err := range c.during.withAdded(rows, cacheTableTestVersionOf) {
			if !yield(row, err) {
				return
			}
		}
		if after != nil && !called {
			called = true
			after()
		}
	}
}

// titles は、表の行の題名を rowid の順に返す。
func (c *cacheTableTest) titles() []string {
	c.t.Helper()
	titles, err := queryStrings(c.db, `SELECT TITLE FROM `+cacheTableTestName+` ORDER BY rowid`)
	if err != nil {
		c.t.Fatalf("failed to read titles: %v", err)
	}
	return titles
}

// takeWrites は、前に呼んだときから足した行の数と消した行の数を返す。
func (c *cacheTableTest) takeWrites() (inserted int, removed int) {
	c.t.Helper()
	if err := c.db.QueryRow(`SELECT COUNT(*) FILTER (WHERE KIND = 'insert'), COUNT(*) FILTER (WHERE KIND = 'delete') FROM WRITES`).Scan(&inserted, &removed); err != nil {
		c.t.Fatalf("failed to count writes: %v", err)
	}
	c.exec(`DELETE FROM WRITES`)
	return inserted, removed
}

// TestCacheTableUpdate は、違う行だけを書く場合と、全行を入れ直す場合の分かれ方を確かめる。
func TestCacheTableUpdate(t *testing.T) {
	a, b, d := cacheTableTestRow{"a", 1, "A"}, cacheTableTestRow{"b", 1, "B"}, cacheTableTestRow{"d", 1, "D"}
	editedA := cacheTableTestRow{"a", 1, "A2"}
	newA := cacheTableTestRow{"a", 2, "A3"}
	for _, test := range []struct {
		name         string
		before       []cacheTableTestRow
		want         []cacheTableTestRow
		during       func(c *cacheTableTest) // 違う行が決まった後、書く前に起きること
		wantTitles   []string                // rowid の順
		wantInserted int
		wantRemoved  int
		wantCommit   bool // afterCommit に渡す isRowsRemoved
	}{
		{name: "表が空なら全行を入れる", want: []cacheTableTestRow{a, b}, wantTitles: []string{"A", "B"}, wantInserted: 2, wantCommit: true},
		{name: "同じなら何も書かない", before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{b, a}, wantTitles: []string{"A", "B"}},
		{name: "増えた行だけを足す", before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{d, newA, a, b}, wantTitles: []string{"A", "B", "D", "A3"}, wantInserted: 2},
		{name: "無くなった行だけを消す", before: []cacheTableTestRow{a, b, d}, want: []cacheTableTestRow{a, d}, wantTitles: []string{"A", "D"}, wantRemoved: 1, wantCommit: true},
		{name: "元の DB が空になったら全部消す", before: []cacheTableTestRow{a, b}, wantRemoved: 2, wantCommit: true},
		{name: "中身が変わった行を入れ替える", before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{editedA, b}, wantTitles: []string{"B", "A2"}, wantInserted: 1, wantRemoved: 1, wantCommit: true},
		{name: "中身が同じ行は数も合わせる", before: []cacheTableTestRow{a, a, a, b}, want: []cacheTableTestRow{a, b, b}, wantTitles: []string{"A", "B", "B"}, wantInserted: 1, wantRemoved: 2, wantCommit: true},
		{
			name:   "足す行と同じバージョンで中身の違う行があれば、並びをそろえるために全行を入れ直す",
			before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{editedA, a, b},
			wantTitles: []string{"A2", "A", "B"}, wantInserted: 3, wantRemoved: 2, wantCommit: true,
		},
		{
			name:   "足す行どうしが同じバージョンでも、並びは同じなので足すだけでよい",
			before: []cacheTableTestRow{b}, want: []cacheTableTestRow{editedA, a, b},
			wantTitles: []string{"B", "A2", "A"}, wantInserted: 2,
		},
		{
			name:   "比べているあいだに保存された行があれば、その行も入れて全行を入れ直す",
			before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{a, b},
			during:     func(c *cacheTableTest) { c.insert(d); c.during.add(d) },
			wantTitles: []string{"A", "B", "D"}, wantInserted: 1 + 3, wantRemoved: 3, wantCommit: true,
		},
		{
			name:   "比べているあいだにほかの更新が行を足していたら、全行を入れ直す",
			before: []cacheTableTestRow{a, b}, want: []cacheTableTestRow{a, b},
			during:     func(c *cacheTableTest) { c.insert(d) },
			wantTitles: []string{"A", "B"}, wantInserted: 1 + 2, wantRemoved: 3, wantCommit: true,
		},
		{
			name:   "前からある行の並びが違うかもしれなければ、同じ中身でも全行を入れ直す",
			before: []cacheTableTestRow{a, editedA}, want: []cacheTableTestRow{editedA, a},
			during:     func(c *cacheTableTest) { c.isOrderChanged = true },
			wantTitles: []string{"A2", "A"}, wantInserted: 2, wantRemoved: 2, wantCommit: true,
		},
		{
			name:   "消すはずの行が無くなっていたら、全行を入れ直す",
			before: []cacheTableTestRow{a, b, d}, want: []cacheTableTestRow{a, b},
			during:     func(c *cacheTableTest) { c.exec(`DELETE FROM ` + cacheTableTestName + ` WHERE ID = 'd'`) },
			wantTitles: []string{"A", "B"}, wantInserted: 2, wantRemoved: 1 + 2, wantCommit: true,
		},
		{
			name:   "消すはずの rowid に別の行が入っていたら、全行を入れ直す",
			before: []cacheTableTestRow{b, a, d}, want: []cacheTableTestRow{b, a},
			during: func(c *cacheTableTest) {
				c.exec(`DELETE FROM ` + cacheTableTestName + ` WHERE ID IN ('a', 'd')`)
				c.insert(d)
				c.insert(a)
			},
			wantTitles: []string{"B", "A"}, wantInserted: 2 + 2, wantRemoved: 2 + 3, wantCommit: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := newCacheTableTest(t, test.before...)
			defer c.during.begin()()
			var during func()
			if test.during != nil {
				during = func() { test.during(c) }
			}
			if err := c.update(context.Background(), c.rowsThen(test.want, during)); err != nil {
				t.Fatalf("update failed: %v", err)
			}
			if got := c.titles(); !slices.Equal(got, test.wantTitles) {
				t.Errorf("表の中身 = %v, want %v", got, test.wantTitles)
			}
			if inserted, removed := c.takeWrites(); inserted != test.wantInserted || removed != test.wantRemoved {
				t.Errorf("足した行 %d・消した行 %d, want %d・%d", inserted, removed, test.wantInserted, test.wantRemoved)
			}
			if !slices.Equal(c.commits, []bool{test.wantCommit}) {
				t.Errorf("afterCommit に渡した「行を消したか」 = %v, want %v を1回", c.commits, test.wantCommit)
			}
		})
	}
}

// TestCacheTableUpdateManyRows は、1回に読む行数より多い表でも違う行だけを書き、違う行が多いときは全行を入れ直すことを確かめる。
func TestCacheTableUpdateManyRows(t *testing.T) {
	const rowCount = cacheTableReadChunk*2 + 1
	rows := []cacheTableTestRow{}
	for i := range rowCount {
		rows = append(rows, cacheTableTestRow{id: fmt.Sprintf("id-%05d", i), updateTime: 1, title: "before"})
	}
	edited := func(count int) []cacheTableTestRow {
		edited := slices.Clone(rows)
		for i := range count {
			edited[len(edited)-1-i].title = "after"
		}
		return edited
	}
	const maxDifference = rowCount / cacheTableDifferenceDivisor
	const maxRemoves = maxDifference / cacheTableRemoveWeight
	const maxEdits = maxDifference / (1 + cacheTableRemoveWeight)
	c := newCacheTableTest(t, rows...)
	for _, test := range []struct {
		name         string
		want         []cacheTableTestRow
		wantInserted int
		wantRemoved  int
	}{
		{"変更なし", rows, 0, 0},
		{"最後の1件", edited(1), 1, 1},
		{"上限ちょうどの書き換え（消す行は重く数える）", edited(1 + maxEdits), maxEdits, maxEdits},
		{"上限を超える書き換え", rows, rowCount, rowCount},
		{"上限ちょうどの数を消す", rows[maxRemoves:], 0, maxRemoves},
		{"上限ちょうどの数を足す", slices.Concat(rows[maxRemoves:], rows[:maxRemoves]), maxRemoves, 0},
		{"上限を超える数を消す", rows[maxRemoves+1:], rowCount - maxRemoves - 1, rowCount},
	} {
		if err := c.update(context.Background(), c.rowsThen(test.want, nil)); err != nil {
			t.Fatalf("%s: update failed: %v", test.name, err)
		}
		if inserted, removed := c.takeWrites(); inserted != test.wantInserted || removed != test.wantRemoved {
			t.Errorf("%s: 足した行 %d・消した行 %d, want %d・%d", test.name, inserted, removed, test.wantInserted, test.wantRemoved)
		}
		wantAfter, gotAfter := 0, 0
		for _, row := range test.want {
			if row.title == "after" {
				wantAfter++
			}
		}
		if err := c.db.QueryRow(`SELECT COUNT(*) FROM ` + cacheTableTestName + ` WHERE TITLE = 'after'`).Scan(&gotAfter); err != nil || gotAfter != wantAfter {
			t.Errorf("%s: 変わった行 = %d, want %d (%v)", test.name, gotAfter, wantAfter, err)
		}
	}
}

// TestCacheTableUpdateFails は、途中で失敗した更新が表を変えず、取り込み済みともみなさないことを確かめる。
func TestCacheTableUpdateFails(t *testing.T) {
	a, b := cacheTableTestRow{"a", 1, "A"}, cacheTableTestRow{"b", 1, "B"}
	errRead := errors.New("read failed")
	failingRows := func(yield func(cacheTableTestRow, error) bool) {
		if yield(b, nil) {
			yield(cacheTableTestRow{}, errRead)
		}
	}
	for _, before := range [][]cacheTableTestRow{nil, {a}} {
		t.Run(fmt.Sprintf("元の DB を読めない（表に%d件）", len(before)), func(t *testing.T) {
			c := newCacheTableTest(t, before...)
			if err := c.update(context.Background(), failingRows); !errors.Is(err, errRead) {
				t.Errorf("err = %v, want %v", err, errRead)
			}
			if got := c.titles(); len(got) != len(before) || len(c.commits) != 0 {
				t.Errorf("表の中身 = %v, afterCommit = %v", got, c.commits)
			}
		})
		t.Run(fmt.Sprintf("途中で中断された（表に%d件）", len(before)), func(t *testing.T) {
			c := newCacheTableTest(t, before...)
			ctx, cancel := context.WithCancel(context.Background())
			if err := c.update(ctx, c.rowsThen([]cacheTableTestRow{b}, cancel)); !errors.Is(err, context.Canceled) {
				t.Errorf("err = %v, want %v", err, context.Canceled)
			}
			if got := c.titles(); len(got) != len(before) || len(c.commits) != 0 {
				t.Errorf("表の中身 = %v, afterCommit = %v", got, c.commits)
			}
		})
	}

	t.Run("違う行だけを書けなければ全行を入れ直す", func(t *testing.T) {
		c := newCacheTableTest(t, a)
		// 違う行だけを書くとき（a が残っている）だけ、b を足せないようにする
		c.exec(`CREATE TRIGGER FAIL_FIRST BEFORE INSERT ON ` + cacheTableTestName + ` WHEN (SELECT COUNT(*) FROM ` + cacheTableTestName + `) = 1 AND NEW.ID = 'b' BEGIN SELECT RAISE(ABORT, 'fails'); END`)
		if err := c.update(context.Background(), c.rowsThen([]cacheTableTestRow{b, a}, nil)); err != nil {
			t.Fatalf("update failed: %v", err)
		}
		if got := c.titles(); !slices.Equal(got, []string{"B", "A"}) || !slices.Equal(c.commits, []bool{true}) {
			t.Errorf("表の中身 = %v, afterCommit = %v", got, c.commits)
		}
	})
	t.Run("表が無い", func(t *testing.T) {
		c := newCacheTableTest(t)
		c.exec(`DROP TABLE ` + cacheTableTestName)
		if err := c.update(context.Background(), c.rowsThen([]cacheTableTestRow{a}, nil)); err == nil || len(c.commits) != 0 {
			t.Errorf("err = %v, afterCommit = %v", err, c.commits)
		}
	})
}

// TestFingerprintOfCacheRow は、表へ渡す値と表から読んだ値が同じハッシュ値になり、違う行は違う値になることを確かめる。
func TestFingerprintOfCacheRow(t *testing.T) {
	db := openMemoryDB(t)
	if _, err := db.Exec(`CREATE TABLE T (A, B)`); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}
	rows := [][]any{
		{"ab", "c"}, {"a", "bc"}, {"as", "b"}, {"a", "sb"}, {"", "abc"}, {"abc", ""}, {nil, ""}, {"", nil}, {nil, nil},
		{1, 2}, {12, 0}, {"1", "2"}, {1.5, 0}, {1, 0}, {1.5, 1}, {true, "x"}, {false, "x"}, {-1, "x"},
		{"日本語", "改行\nと\x00"}, {[]byte("ab"), "c"}, {strings.Repeat("長", 1000), 0},
	}
	seen := map[cacheRowFingerprint]int{}
	table := cacheTable[int]{db: db, name: "T", columns: []string{"A", "B"}}
	for i, args := range rows {
		want, _, err := fingerprintOfCacheRow(nil, args)
		if err != nil {
			t.Fatalf("%q: %v", args, err)
		}
		if same, exist := seen[want]; exist {
			t.Errorf("違う行が同じハッシュ値になった: %q と %q", rows[same], args)
		}
		seen[want] = i
		if _, err := db.Exec(`INSERT INTO T (rowid, A, B) VALUES (?, ?, ?)`, i, args[0], args[1]); err != nil {
			t.Fatalf("failed to insert %q: %v", args, err)
		}
		got, err := table.readRows(db.Query(`SELECT rowid, A, B FROM T WHERE rowid = ?`, i))
		if err != nil || len(got) != 1 || got[0].fingerprint != want {
			t.Errorf("%q: 表から読んだ値のハッシュ値が違う (%v)", args, err)
		}
	}
}

// TestCollectFromReps は、結果を rep の並び順で返すこと（読み終わった順ではないこと）と、失敗を全部返すことを確かめる。
func TestCollectFromReps(t *testing.T) {
	ctx := context.Background()
	for _, isParallel := range []bool{true, false} {
		reps := []int{0, 1, 2}
		lastRead := make(chan struct{})
		var finished atomic.Int32
		got, err := collectFromReps(ctx, reps, isParallel, func(rep int) ([]string, error) {
			defer finished.Add(1)
			if isParallel {
				if rep == 0 {
					<-lastRead // 最初の rep を最後に読み終わらせる
				}
				if rep == 2 {
					close(lastRead)
				}
			} else if before := finished.Load(); int(before) != rep {
				t.Errorf("1つずつ読むはずが、rep%d を読み始めたときに読み終えた数 = %d", rep, before)
			}
			return []string{fmt.Sprintf("rep%d", rep)}, nil
		})
		if want := "[[rep0] [rep1] [rep2]]"; err != nil || fmt.Sprint(got) != want {
			t.Errorf("isParallel=%v: got %v (%v), want %v", isParallel, got, err, want)
		}

		errA, errB := errors.New("a"), errors.New("b")
		_, err = collectFromReps(ctx, reps, isParallel, func(rep int) ([]string, error) { return nil, []error{errA, nil, errB}[rep] })
		if !errors.Is(err, errA) || !errors.Is(err, errB) {
			t.Errorf("isParallel=%v: err = %v, want 両方の失敗", isParallel, err)
		}
	}

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := collectFromReps(canceled, []int{0}, true, func(int) ([]string, error) { return nil, nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("中断された後: err = %v, want %v", err, context.Canceled)
	}
}
