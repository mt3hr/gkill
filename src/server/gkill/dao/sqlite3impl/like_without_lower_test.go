package sqlite3impl

// ワード検索の LIKE から LOWER() を外しても一致する行が変わらないことを確かめる（ADR-0129）。
//
// SQLite の LIKE は ASCII の大文字と小文字だけを区別しない。LOWER() も ASCII だけを小文字にする。
// なので `LOWER(列) LIKE LOWER(?)` と `列 LIKE ?` は同じ行に一致するはず、という前提を、
// 全角・アクセント付きの文字・合字・ギリシャ文字・ワイルドカードの文字・数値の列・NULL について総当たりで比べる。
// どれかが食い違ったら、その前提が崩れている（ICU 入りの SQLite に替えた、case_sensitive_like を設定した など）。

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	_ "modernc.org/sqlite"
)

// likeEquivalenceValues は列に入れる値。文字列・整数・小数・NULL を混ぜる。
var likeEquivalenceValues = []any{
	"SQLite と Go", "sqlite", "SQLITE", "Ｓｑｌｉｔｅ", "ｓｑｌｉｔｅ", "ÉCOLE", "école", "Ecole",
	"ΑΒΓΔ", "αβγδ", "ﬁle", "file", "FILE", "MiXeD Case", "100% 達成", "50%_off", `C:\path\to`,
	"改行\nあり", "タブ\tあり", "珈琲と紅茶", "ＡＢＣ", "abc", "İstanbul", "ß", "SS", "",
	int64(-500), int64(1200), 3.5, nil,
}

// likeEquivalenceWords は検索語。EscapeLikePattern を通してから LIKE のパターンに埋め込む（本番と同じ）。
var likeEquivalenceWords = []string{
	"sqlite", "SQLITE", "SqLiTe", "ｓｑｌｉｔｅ", "Ｓｑｌｉｔｅ", "école", "ÉCOLE", "ecole", "αβγ", "ΑΒΓ",
	"file", "ﬁle", "FI", "mixed", "100%", "%", "_", "50%_", `\`, `C:\PATH`, "\n", "\t", "珈琲",
	"ａｂｃ", "ABC", "istanbul", "İ", "ss", "ß", "-500", "1200", "3.5", "00", "",
}

func openLikeEquivalenceDB(t testing.TB) *sql.DB {
	t.Helper()
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		t.Fatalf("failed to open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE T (ID TEXT, V)`); err != nil {
		t.Fatalf("failed to create table: %v", err)
	}
	return db
}

func likeMatches(t *testing.T, db *sql.DB, where string, arg string) map[int64]bool {
	t.Helper()
	rows, err := db.Query(`SELECT rowid FROM T WHERE `+where, arg)
	if err != nil {
		t.Fatalf("query %q: %v", where, err)
	}
	defer rows.Close()
	result := map[int64]bool{}
	for rows.Next() {
		var rowid int64
		if err := rows.Scan(&rowid); err != nil {
			t.Fatalf("scan: %v", err)
		}
		result[rowid] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("rows: %v", err)
	}
	return result
}

func TestLikeWithoutLower_SameRowsAsLowerLike(t *testing.T) {
	db := openLikeEquivalenceDB(t)
	for i, value := range likeEquivalenceValues {
		id := fmt.Sprintf("Id-%02d", i)
		if s, ok := value.(string); ok {
			id = s // ID の前方一致も、大小や全角が混ざった値で比べる
		}
		if _, err := db.Exec(`INSERT INTO T (ID, V) VALUES (?, ?)`, id, value); err != nil {
			t.Fatalf("insert %v: %v", value, err)
		}
	}

	forms := []struct {
		name      string
		withLower string
		plain     string
		pattern   func(word string) string
	}{
		{"含む", `LOWER(V) LIKE LOWER(?) ESCAPE '\'`, `V LIKE ? ESCAPE '\'`, func(w string) string { return "%" + EscapeLikePattern(w) + "%" }},
		{"含まない", `LOWER(IFNULL(V,'')) NOT LIKE LOWER(?) ESCAPE '\'`, `IFNULL(V,'') NOT LIKE ? ESCAPE '\'`, func(w string) string { return "%" + EscapeLikePattern(w) + "%" }},
		{"ID の前方一致", `LOWER(ID) LIKE LOWER(?) ESCAPE '\'`, `ID LIKE ? ESCAPE '\'`, func(w string) string { return EscapeLikePattern(w) + "%" }},
	}
	for _, form := range forms {
		for _, word := range likeEquivalenceWords {
			pattern := form.pattern(word)
			want := likeMatches(t, db, form.withLower, pattern)
			got := likeMatches(t, db, form.plain, pattern)
			if len(want) != len(got) {
				t.Errorf("%s %q: LOWER あり %d 行 / なし %d 行", form.name, word, len(want), len(got))
				continue
			}
			for rowid := range want {
				if !got[rowid] {
					t.Errorf("%s %q: rowid %d が LOWER ありでだけ一致した", form.name, word, rowid)
				}
			}
		}
	}
}

// GenerateFindSQLCommon は LIKE に LOWER を付けず、完全一致（=・<>）にだけ付ける。
func TestGenerateFindSQLCommon_LowerOnlyOnExactMatch(t *testing.T) {
	query := &find.FindQuery{Words: []string{"abcdefgh"}, NotWords: []string{"xyz"}, WordsAnd: true}
	build := func(useLike bool) string {
		whereCounter := 0
		args := []any{}
		sql, err := GenerateFindSQLCommon(query, "T", "T", &whereCounter, false, "RELATED_TIME_UNIX", []string{"CONTENT"}, useLike, false, false, true, &args)
		if err != nil {
			t.Fatalf("GenerateFindSQLCommon: %v", err)
		}
		return sql
	}
	likeSQL := build(true)
	if strings.Contains(likeSQL, "LOWER(") {
		t.Errorf("LIKE の条件に LOWER が付いている: %s", likeSQL)
	}
	for _, want := range []string{"CONTENT LIKE ? ESCAPE", "ID LIKE ? ESCAPE", "IFNULL(CONTENT,'') NOT LIKE ? ESCAPE"} {
		if !strings.Contains(likeSQL, want) {
			t.Errorf("%q が無い: %s", want, likeSQL)
		}
	}
	exactSQL := build(false)
	for _, want := range []string{"LOWER(CONTENT) = LOWER(?)", "LOWER(ID) = LOWER(?)", "LOWER(IFNULL(CONTENT,'')) <> LOWER(?)"} {
		if !strings.Contains(exactSQL, want) {
			t.Errorf("完全一致に %q が無い: %s", want, exactSQL)
		}
	}
}

// LIKE の大小の扱いを変える設定（case_sensitive_like）を本体のどこでも使っていないこと。
// 使うと LOWER を外した LIKE が大小を区別するようになり、検索の結果が変わる。
func TestNoCaseSensitiveLikePragma(t *testing.T) {
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for i, line := range strings.Split(string(content), "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "//") {
				continue // 説明のコメントは対象にしない
			}
			if strings.Contains(strings.ToLower(line), "case_sensitive_like") {
				t.Errorf("%s:%d が case_sensitive_like を使っている（ワード検索の LIKE が大小を区別するようになる）", path, i+1)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
}

// BenchmarkLikeWithoutLower は同じ表に2つの形の SQL を交互に流し、時間の比を出す。
// 差は SQLite の中の計算（行ごとに列をコピーして小文字にする）なので allocs/op には出ない。
// ns/op はこのマシンでぶれる（ADR-0801）ので、同じプロセスで交互に流した合計の比（plain/lower）で見る。
//
// ベンチの値（2万行・1行あたり日本語と英字の混ざった数百文字、go test -run '^$' -bench LikeWithoutLower ./gkill/dao/sqlite3impl/）:
// plain/lower はおよそ 0.7（ベンチ）
func BenchmarkLikeWithoutLower(b *testing.B) {
	db, err := sql.Open("sqlite", ":memory:")
	if err != nil {
		b.Fatalf("failed to open sqlite: %v", err)
	}
	db.SetMaxOpenConns(1)
	b.Cleanup(func() { db.Close() })
	if _, err := db.Exec(`CREATE TABLE T (ID TEXT, CONTENT TEXT)`); err != nil {
		b.Fatalf("failed to create table: %v", err)
	}
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		b.Fatalf("begin: %v", err)
	}
	const rows = 20_000
	words := []string{"日記", "SQLite", "散歩", "買物", "gkill", "会議", "Memo", "珈琲", "読書", "TODO"}
	for i := range rows {
		var content strings.Builder
		for j := range 40 {
			content.WriteString(words[(i*7+j*3)%len(words)])
			content.WriteString(" ")
		}
		if _, err := tx.Exec(`INSERT INTO T (ID, CONTENT) VALUES (?, ?)`, fmt.Sprintf("id-%08d", i), content.String()); err != nil {
			b.Fatalf("insert: %v", err)
		}
	}
	if err := tx.Commit(); err != nil {
		b.Fatalf("commit: %v", err)
	}
	count := func(where string) {
		var n int
		if err := db.QueryRow(`SELECT count(*) FROM T WHERE `+where, "%存在しない語%").Scan(&n); err != nil {
			b.Fatalf("query: %v", err)
		}
	}
	var lowerTotal, plainTotal time.Duration
	for b.Loop() {
		start := time.Now()
		count(`LOWER(CONTENT) LIKE LOWER(?) ESCAPE '\'`)
		lowerTotal += time.Since(start)
		start = time.Now()
		count(`CONTENT LIKE ? ESCAPE '\'`)
		plainTotal += time.Since(start)
	}
	b.ReportMetric(float64(plainTotal)/float64(lowerTotal), "plain/lower")
}
