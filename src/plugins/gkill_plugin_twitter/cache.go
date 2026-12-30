package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	_ "modernc.org/sqlite"
)

// pluginCache は書き出しの ZIP から作った記録を SQLite3 にキャッシュする（保存先は sdk.CacheDBPath）。
//
// ロックを2つに分けているのが要点。
//   - mu は db の遅延初期化だけを守る
//   - buildMu は構築どうしだけを1つずつ順に実行する
//   - 読み取りはどちらも取らない（構築中でも、そこまで取り込めたぶんを返す）
//
// 設計と却下案: documents/adr/0305-plugin-background-builder-wal.md
type pluginCache struct {
	mu      sync.Mutex
	buildMu sync.Mutex
	db      *sql.DB
	// trimmedLikes は、応答の上限に合わせて前回の全件の検索から省いた「いいね」の数。設定画面に出す。
	trimmedLikes atomic.Int64
}

var globalCache = &pluginCache{}

// cacheSchemaVersion はキャッシュのスキーマのバージョン。構造だけでなく、
// **取り込み時の変換のしかた（本文の作り方・Kyou ID の作り方・関連時刻）を変えたときも上げること。**
// 差分は ZIP の署名で見るので、上げないと古い変換結果のまま残る。
const cacheSchemaVersion = "1"

// openDB はキャッシュDBを開く。何度呼んでも1回しか開かない。
func (c *pluginCache) openDB(pluginDir string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db != nil {
		return nil
	}
	dbPath := sdk.CacheDBPath(pluginDir)
	// sqlite3impl.GetSQLiteDBConnection は使わない（journal_mode が DELETE に固定され、構築中に読み手が待たされる）
	db, err := sql.Open("sqlite", sdk.SQLiteFileURI(dbPath)+
		"?_txlock=immediate"+
		"&_pragma=busy_timeout(6000)"+
		"&_pragma=journal_mode(WAL)"+
		"&_pragma=synchronous(NORMAL)"+
		"&_pragma=cache_size(-16000)"+
		"&_pragma=temp_store(MEMORY)")
	if err != nil {
		return fmt.Errorf("error at open cache db %s: %w", dbPath, err)
	}
	if err := initSchema(db); err != nil {
		_ = db.Close()
		return err
	}
	c.db = db
	return nil
}

func (c *pluginCache) conn() *sql.DB {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.db
}

func initSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cache_meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
)`); err != nil {
		return fmt.Errorf("error at init cache_meta: %w", err)
	}
	version := ""
	_ = db.QueryRow(`SELECT value FROM cache_meta WHERE key = 'schema_version'`).Scan(&version)
	if version != cacheSchemaVersion {
		for _, statement := range []string{`DROP TABLE IF EXISTS record`, `DELETE FROM cache_meta`} {
			if _, err := db.Exec(statement); err != nil {
				return fmt.Errorf("error at drop old schema: %w", err)
			}
		}
	}
	for _, statement := range []string{
		`CREATE TABLE IF NOT EXISTS record (
  kyou_id      TEXT PRIMARY KEY,
  kind         TEXT NOT NULL,
  related_unix INTEGER NOT NULL,
  text         TEXT NOT NULL,
  url          TEXT NOT NULL,
  extra        TEXT NOT NULL,
  details      TEXT NOT NULL,
  gen          INTEGER NOT NULL DEFAULT 0
)`,
		`CREATE INDEX IF NOT EXISTS idx_record_time ON record(related_unix)`,
	} {
		if _, err := db.Exec(statement); err != nil {
			return fmt.Errorf("error at init schema: %w", err)
		}
	}
	if _, err := db.Exec(`INSERT OR REPLACE INTO cache_meta(key, value) VALUES('schema_version', ?)`, cacheSchemaVersion); err != nil {
		return fmt.Errorf("error at record schema version: %w", err)
	}
	return nil
}

func (c *pluginCache) setMeta(key, value string) {
	if db := c.conn(); db != nil {
		_, _ = db.Exec(`INSERT OR REPLACE INTO cache_meta(key, value) VALUES(?, ?)`, key, value)
	}
}

func (c *pluginCache) getMeta(key string) string {
	db := c.conn()
	if db == nil {
		return ""
	}
	value := ""
	_ = db.QueryRow(`SELECT value FROM cache_meta WHERE key = ?`, key).Scan(&value)
	return value
}

// sourceProblemRow は設定画面に出すスキャンの問題。cache_meta に JSON で置く。
type sourceProblemRow struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

// storeSourceProblems はスキャンの問題を保存する。0件でも書いて前回の問題を消す。
func (c *pluginCache) storeSourceProblems(problems []sdk.SourceProblem) {
	rows := make([]sourceProblemRow, 0, len(problems))
	for _, problem := range problems {
		rows = append(rows, sourceProblemRow{Path: problem.Path, Message: problem.Message})
	}
	if encoded, err := json.Marshal(rows); err == nil {
		c.setMeta("source_problems", string(encoded))
	}
}

// GetRecords は FindKyous 用に記録を新しい順に返す。期間と ID は SQL で絞る。
//
// 「いいね」の本文は Kyou に載せるので、語の無い検索でも読む。それ以外の本文は語があるときだけ読む。
// 最終の判定は kyousOfRecords（Go）が行う。
func (c *pluginCache) GetRecords(pluginDir string, mq messageQuery) ([]record, error) {
	if mq.matchesNothing() {
		return nil, nil
	}
	if err := c.openDB(pluginDir); err != nil {
		return nil, err
	}
	text, extra := `text`, `extra`
	if mq.skipText {
		text, extra = `CASE WHEN kind = '`+kindLike+`' THEN text ELSE '' END`, `''`
	}
	where, args := mq.where("related_unix", "kyou_id")
	rows, err := c.conn().Query(`SELECT kyou_id, kind, related_unix, `+text+`, url, `+extra+` FROM record`+where+`
ORDER BY related_unix DESC, kyou_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("error at query records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var records []record
	for rows.Next() {
		var r record
		if err := rows.Scan(&r.ID, &r.Kind, &r.RelatedUnix, &r.Text, &r.URL, &r.Extra); err != nil {
			return nil, fmt.Errorf("error at scan record: %w", err)
		}
		records = append(records, r)
	}
	return records, rows.Err()
}

// GetRecord は ID で1件を、本文を描くための値も含めて返す。
func (c *pluginCache) GetRecord(pluginDir string, kyouID string) (record, error) {
	if err := c.openDB(pluginDir); err != nil {
		return record{}, err
	}
	var r record
	details := ""
	if err := c.conn().QueryRow(`SELECT kyou_id, kind, related_unix, text, url, extra, details FROM record WHERE kyou_id = ?`, kyouID).
		Scan(&r.ID, &r.Kind, &r.RelatedUnix, &r.Text, &r.URL, &r.Extra, &details); err != nil {
		return record{}, fmt.Errorf("error at select record %s: %w", kyouID, err)
	}
	if err := json.Unmarshal([]byte(details), &r.Details); err != nil {
		return record{}, fmt.Errorf("error at parse details %s: %w", kyouID, err)
	}
	return r, nil
}

// cacheStats は設定画面に出す統計。ファイルは1バイトも開かずに作る。
type cacheStats struct {
	ArchiveCount   int
	Counts         map[string]int
	UndatedLikes   int
	TrimmedLikes   int
	LastScanUnix   int64
	BuildState     string
	BuildError     string
	BuildTotal     int
	BuildDone      int
	SourceProblems []sourceProblemRow
}

// total は全種類の記録の数。
func (s cacheStats) total() int {
	total := 0
	for _, count := range s.Counts {
		total += count
	}
	return total
}

// GetStats は設定画面用の統計を返す。GetConfigHTML から呼ぶので、ここでスキャンしてはいけない
// （IsAlive の5秒を超えるとプロセスが強制終了される）。
func (c *pluginCache) GetStats(pluginDir string) cacheStats {
	stats := cacheStats{Counts: map[string]int{}}
	if err := c.openDB(pluginDir); err != nil {
		stats.BuildError = err.Error()
		return stats
	}
	if rows, err := c.conn().Query(`SELECT kind, COUNT(*) FROM record GROUP BY kind`); err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			kind, count := "", 0
			if rows.Scan(&kind, &count) == nil {
				stats.Counts[kind] = count
			}
		}
	}
	stats.ArchiveCount = atoiOrZero(c.getMeta("archive_count"))
	stats.UndatedLikes = atoiOrZero(c.getMeta("undated_likes"))
	stats.TrimmedLikes = int(c.trimmedLikes.Load())
	stats.LastScanUnix = int64(atoiOrZero(c.getMeta("last_scan_unix")))
	stats.BuildState = c.getMeta("build_state")
	stats.BuildError = c.getMeta("build_error")
	stats.BuildTotal = atoiOrZero(c.getMeta("build_total"))
	stats.BuildDone = atoiOrZero(c.getMeta("build_done"))
	_ = json.Unmarshal([]byte(c.getMeta("source_problems")), &stats.SourceProblems)
	return stats
}

// buildBatchSize は1トランザクションで取り込む記録の数。途中で強制終了されても、このぶんだけやり直せばよい。
// テストが小さくできるよう var。
var buildBatchSize = 1000

// ingestHook はテストが取り込みに割り込むためのフック。本番では nil。
var ingestHook func(kyouID string) error

// build はソースをスキャンし、変化があれば全部を作り直す。ビルダ以外から呼ばないこと。
//
// 書き出しは毎回その時点の全部が入る形なので、差分は「署名が変わったら全部読み直す」。
// 取り込みは分けてコミットし、世代(gen)で古い行を見分けて最後に掃除する。
func (c *pluginCache) build(pluginDir string, config pluginConfig) error {
	c.buildMu.Lock()
	defer c.buildMu.Unlock()

	if err := c.openDB(pluginDir); err != nil {
		return err
	}
	c.setMeta("build_state", "scanning")
	c.setMeta("build_error", "")

	lang := languageOrOS(config.Language)
	sources, scanErr := sdk.OpenSources(lang, config.Patterns, acceptEntry(config))
	defer func() { _ = sources.Close() }()
	if scanErr != nil {
		sdk.LogWarn("%s: source scan: %v", appName, scanErr)
	}
	c.storeSourceProblems(relevantProblems(sources.Problems(), pluginDir))

	entries := sources.Entries()
	archives, err := groupArchives(lang, entries)
	if err != nil {
		return err
	}
	if !hasTwitterData(archives) {
		// 見つからなくても、既に取り込んだ記録は残す（外付けのドライブを外しているときもここに来る）
		return errors.New(tr(lang, "ERROR_NO_SOURCE"))
	}
	c.setMeta("archive_count", strconv.Itoa(len(archives)))

	signature := sourceSignature(config, entries)
	if signature == c.getMeta("source_signature") {
		c.setMeta("build_state", "idle")
		c.setMeta("last_scan_unix", strconv.FormatInt(time.Now().Unix(), 10))
		return nil
	}

	result, err := loadRecords(lang, config, archives)
	if err != nil {
		return err
	}
	// 読み終えたので ZIP はここで閉じる（取り込み中に利用者が ZIP を差し替えられるように）
	_ = sources.Close()

	// 最後の finalizeBuild が成功するまで build_gen は書かないので、途中で終了したら次も同じ番号を使う
	gen := atoiOrZero(c.getMeta("build_gen")) + 1
	c.setMeta("build_total", strconv.Itoa(len(result.records)))
	c.setMeta("build_done", "0")
	c.setMeta("build_state", "ingesting")

	for start := 0; start < len(result.records); start += buildBatchSize {
		end := min(start+buildBatchSize, len(result.records))
		if err := c.ingest(result.records[start:end], gen); err != nil {
			return err
		}
		c.setMeta("build_done", strconv.Itoa(end))
	}
	if err := c.finalizeBuild(gen, map[string]string{
		"build_gen":        strconv.Itoa(gen),
		"source_signature": signature,
		"undated_likes":    strconv.Itoa(result.undatedLikes),
		"last_scan_unix":   strconv.FormatInt(time.Now().Unix(), 10),
	}); err != nil {
		return err
	}
	c.setMeta("build_state", "idle")
	return nil
}

// hasTwitterData は X の書き出しの ZIP が1つでもあるかを返す。
// 中身が0件の書き出し（投稿の無いアカウント）は「見つからない」とは別なので、アカウントの有無で見る。
func hasTwitterData(archives []*archive) bool {
	for _, a := range archives {
		if a.account.Account.AccountID != "" {
			return true
		}
	}
	return false
}

func (c *pluginCache) inTx(work func(tx *sql.Tx) error) error {
	tx, err := c.conn().Begin()
	if err != nil {
		return fmt.Errorf("error at begin tx: %w", err)
	}
	if err := work(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit tx: %w", err)
	}
	return nil
}

func (c *pluginCache) ingest(records []record, gen int) error {
	return c.inTx(func(tx *sql.Tx) error {
		statement, err := tx.Prepare(`INSERT OR REPLACE INTO record(kyou_id, kind, related_unix, text, url, extra, details, gen) VALUES(?,?,?,?,?,?,?,?)`)
		if err != nil {
			return fmt.Errorf("error at prepare insert: %w", err)
		}
		defer func() { _ = statement.Close() }()
		for _, r := range records {
			if ingestHook != nil {
				if err := ingestHook(r.ID); err != nil {
					return err
				}
			}
			details, err := json.Marshal(r.Details)
			if err != nil {
				return fmt.Errorf("error at encode details %s: %w", r.ID, err)
			}
			if _, err := statement.Exec(r.ID, r.Kind, r.RelatedUnix, r.Text, r.URL, r.Extra, string(details), gen); err != nil {
				return fmt.Errorf("error at insert record %s: %w", r.ID, err)
			}
		}
		return nil
	})
}

// finalizeBuild は今回の gen で更新されなかった古い行を削除し、署名と gen を確定する。
func (c *pluginCache) finalizeBuild(gen int, meta map[string]string) error {
	return c.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM record WHERE gen != ?`, gen); err != nil {
			return fmt.Errorf("error at delete stale records: %w", err)
		}
		for key, value := range meta {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO cache_meta(key, value) VALUES(?, ?)`, key, value); err != nil {
				return fmt.Errorf("error at write meta %s: %w", key, err)
			}
		}
		return nil
	})
}

// atoiOrZero は数値でない/空の meta 値を0にする。
func atoiOrZero(s string) int {
	value, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0
	}
	return value
}
