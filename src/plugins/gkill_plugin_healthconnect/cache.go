package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
	_ "modernc.org/sqlite"
)

// キャッシュのバージョンは3種類ある。
//
//	cacheSchemaVersion: 表の形。変えると表を作り直す
//	ingestVersion:      書き出しの読み方。変えると全部の書き出しを読み直す
//	registryVersion:    名前・換算・桁（series.go）。変えると再集計するだけ
const (
	cacheSchemaVersion = "1"
	ingestVersion      = "1"
)

// 書き出しの状態（snapshot.state）。
const (
	snapshotPending  = "pending"
	snapshotIngested = "ingested"
	snapshotError    = "error"
)

// cache は SQLite のキャッシュ。
//
// 書き出しは毎回データ全体を含むので、同じ日が何週ぶんも重なって並ぶ。
// day_value / item / day_offset に「書き出し1つの中での値」を書き出しごとに持ち、
// (系列, 日) ごとに一番新しい書き出しの値だけを record（検索用の表）へまとめる。書き出しをまたいで足さない。
// 採用しなかった行は再集計のあとで消す。消さないと行数が書き出しの数の2乗で増える。
type cache struct {
	// mu は db の遅延初期化だけを守る。**長い処理の間は保持しない。**
	// 読み取りは WAL で構築と並行に走り、取り込めたぶんだけを返す。
	mu sync.Mutex

	// buildMu は構築を同時に1つだけにする。読み取りはこれを待たない。
	buildMu sync.Mutex

	db *sql.DB
}

var globalCache = &cache{}

// openDB はキャッシュ DB を開く。fitbit と同じく WAL で開く（gkill 本体の接続ヘルパは journal_mode が DELETE 固定）。
func (c *cache) openDB(pluginDir string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.db != nil {
		return nil
	}
	dbPath := sdk.CacheDBPath(pluginDir)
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

// conn は開いた DB を返す。openDB の前なら nil。
func (c *cache) conn() *sql.DB {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.db
}

// initSchema は表を作る。schema_version が変わっていたら作り直す。
func initSchema(db *sql.DB) error {
	if _, err := db.Exec(`CREATE TABLE IF NOT EXISTS cache_meta (key TEXT PRIMARY KEY, value TEXT NOT NULL);`); err != nil {
		return fmt.Errorf("error at create cache_meta: %w", err)
	}
	var version string
	_ = db.QueryRow(`SELECT value FROM cache_meta WHERE key = 'schema_version'`).Scan(&version)
	if version != cacheSchemaVersion {
		if _, err := db.Exec(`
DROP TABLE IF EXISTS snapshot;
DROP TABLE IF EXISTS snapshot_source;
DROP TABLE IF EXISTS day_value;
DROP TABLE IF EXISTS item;
DROP TABLE IF EXISTS day_offset;
DROP TABLE IF EXISTS dirty_key;
DROP TABLE IF EXISTS record;
DELETE FROM cache_meta;
`); err != nil {
			return fmt.Errorf("error at drop old cache tables: %w", err)
		}
		if _, err := db.Exec(`INSERT OR REPLACE INTO cache_meta(key, value) VALUES('schema_version', ?)`, cacheSchemaVersion); err != nil {
			return fmt.Errorf("error at write schema_version: %w", err)
		}
	}
	_, err := db.Exec(`
-- 書き出し1つにつき1行。snapshot_id は DB エントリの "CRC32:Size"。
CREATE TABLE IF NOT EXISTS snapshot (
  snapshot_id      TEXT PRIMARY KEY,
  entry_mtime_unix INTEGER NOT NULL,           -- 新しさの1番目の基準
  data_newest_unix INTEGER NOT NULL DEFAULT 0, -- 新しさの2番目の基準（last_modified_time の最大）
  size             INTEGER NOT NULL,
  state            TEXT    NOT NULL DEFAULT 'pending',
  pruned           INTEGER NOT NULL DEFAULT 0, -- 使わない行を消した。採用していた書き出しが消えたら読み直す
  error            TEXT    NOT NULL DEFAULT '',
  notes            TEXT    NOT NULL DEFAULT '',
  day_count        INTEGER NOT NULL DEFAULT 0,
  rank             INTEGER NOT NULL DEFAULT 0, -- 0 が最新
  default_offset   INTEGER NOT NULL DEFAULT 0,
  ingested_unix    INTEGER NOT NULL DEFAULT 0
) WITHOUT ROWID;
-- 書き出しが見つかった場所。同じ中身が何か所にあっても書き出しは1つ。
CREATE TABLE IF NOT EXISTS snapshot_source (
  path             TEXT PRIMARY KEY,
  snapshot_id      TEXT    NOT NULL,
  entry_mtime_unix INTEGER NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_snapshot_source_snapshot ON snapshot_source(snapshot_id);
-- 書き出し1つの中での (系列, 日) の値。ヘルスコネクトの単位のまま。
CREATE TABLE IF NOT EXISTS day_value (
  series_key   TEXT    NOT NULL,
  date_local   TEXT    NOT NULL,
  snapshot_id  TEXT    NOT NULL,
  value        REAL    NOT NULL,
  sample_count INTEGER NOT NULL,
  apps         TEXT    NOT NULL, -- "\n" 区切り
  update_unix  INTEGER NOT NULL,
  PRIMARY KEY (series_key, date_local, snapshot_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_day_value_snapshot ON day_value(snapshot_id, date_local);
-- 書き出し1つの中の測定・セッション。
CREATE TABLE IF NOT EXISTS item (
  kind         TEXT    NOT NULL,
  date_local   TEXT    NOT NULL,
  snapshot_id  TEXT    NOT NULL,
  hc_uuid      TEXT    NOT NULL,
  start_unix   INTEGER NOT NULL,
  end_unix     INTEGER NOT NULL,
  value        REAL    NOT NULL,
  value2       REAL    NOT NULL,
  title        TEXT    NOT NULL,
  app_name     TEXT    NOT NULL,
  search_extra TEXT    NOT NULL,
  update_unix  INTEGER NOT NULL,
  PRIMARY KEY (kind, date_local, snapshot_id, hc_uuid)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_item_snapshot ON item(snapshot_id, date_local);
-- 書き出し1つの中での日ごとの最頻のオフセット。日別の記録の時刻（現地の正午）に使う。
CREATE TABLE IF NOT EXISTS day_offset (
  date_local  TEXT    NOT NULL,
  snapshot_id TEXT    NOT NULL,
  offset_sec  INTEGER NOT NULL,
  PRIMARY KEY (date_local, snapshot_id)
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_day_offset_snapshot ON day_offset(snapshot_id);
-- 再集計の待ち。group_key は系列のキーか、測定・セッションの種類。
CREATE TABLE IF NOT EXISTS dirty_key (
  group_key  TEXT NOT NULL,
  date_local TEXT NOT NULL,
  PRIMARY KEY (group_key, date_local)
) WITHOUT ROWID;
-- 検索用。1行が Kyou 1件（TimeIs は終了の Kyou も同じ行から作る）。
CREATE TABLE IF NOT EXISTS record (
  kyou_id      TEXT PRIMARY KEY,
  kind         TEXT    NOT NULL,
  group_key    TEXT    NOT NULL,
  date_local   TEXT    NOT NULL,
  title        TEXT    NOT NULL,
  num_value    TEXT    NOT NULL,
  start_unix   INTEGER NOT NULL,
  end_unix     INTEGER NOT NULL,
  related_unix INTEGER NOT NULL,
  update_unix  INTEGER NOT NULL,
  devices      TEXT    NOT NULL,
  search_text  TEXT    NOT NULL
) WITHOUT ROWID;
CREATE INDEX IF NOT EXISTS idx_record_related ON record(related_unix DESC);
CREATE INDEX IF NOT EXISTS idx_record_group ON record(group_key, date_local);
CREATE INDEX IF NOT EXISTS idx_record_end ON record(end_unix);
`)
	if err != nil {
		return fmt.Errorf("error at create cache tables: %w", err)
	}
	return nil
}

func (c *cache) meta(key string) string {
	db := c.conn()
	if db == nil {
		return ""
	}
	value := ""
	_ = db.QueryRow(`SELECT value FROM cache_meta WHERE key = ?`, key).Scan(&value)
	return value
}

func (c *cache) setMeta(key string, value string) {
	db := c.conn()
	if db == nil {
		return
	}
	_, _ = db.Exec(`INSERT OR REPLACE INTO cache_meta(key, value) VALUES(?, ?)`, key, value)
}

// resetIfIngestVersionChanged は読み方が変わっていたら、全部の書き出しを読み直させる。
func (c *cache) resetIfIngestVersionChanged() error {
	if c.meta("ingest_version") == ingestVersion {
		return nil
	}
	if err := c.inTx(func(tx *sql.Tx) error {
		for _, statement := range []string{
			`DELETE FROM day_value`, `DELETE FROM item`, `DELETE FROM day_offset`, `DELETE FROM dirty_key`, `DELETE FROM record`,
			`UPDATE snapshot SET state = 'pending', pruned = 0, error = '', notes = ''`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("error at reset for ingest version: %w", err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	c.setMeta("ingest_version", ingestVersion)
	return nil
}

// refoldIfRegistryChanged は名前・換算・桁が変わっていたら全部を再集計させる（読み直しはしない）。
func (c *cache) refoldIfRegistryChanged() error {
	if c.meta("registry_version") == registryVersion {
		return nil
	}
	if err := c.inTx(func(tx *sql.Tx) error {
		for _, statement := range []string{
			`DELETE FROM record`,
			`INSERT OR IGNORE INTO dirty_key(group_key, date_local) SELECT DISTINCT series_key, date_local FROM day_value`,
			`INSERT OR IGNORE INTO dirty_key(group_key, date_local) SELECT DISTINCT kind, date_local FROM item`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("error at refold for registry version: %w", err)
			}
		}
		return nil
	}); err != nil {
		return err
	}
	c.setMeta("registry_version", registryVersion)
	return nil
}

// inTx は tx の中で fn を走らせる。fn がエラーを返したらロールバックする。
func (c *cache) inTx(fn func(tx *sql.Tx) error) error {
	db := c.conn()
	if db == nil {
		return errors.New("cache db is not opened")
	}
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("error at begin tx: %w", err)
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit tx: %w", err)
	}
	return nil
}

// markDirtyOfSnapshot は書き出しの持つ (系列, 日) と (種類, 日) を再集計の待ちに入れる。
func markDirtyOfSnapshot(tx *sql.Tx, snapshotID string) error {
	if _, err := tx.Exec(`INSERT OR IGNORE INTO dirty_key(group_key, date_local)
 SELECT series_key, date_local FROM day_value WHERE snapshot_id = ?`, snapshotID); err != nil {
		return fmt.Errorf("error at mark dirty day_value of %s: %w", snapshotID, err)
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO dirty_key(group_key, date_local)
 SELECT DISTINCT kind, date_local FROM item WHERE snapshot_id = ?`, snapshotID); err != nil {
		return fmt.Errorf("error at mark dirty item of %s: %w", snapshotID, err)
	}
	return nil
}

// deleteRowsOfSnapshot は書き出しの値を消す（書き出しの行そのものは残す）。
func deleteRowsOfSnapshot(tx *sql.Tx, snapshotID string) error {
	for _, table := range []string{"day_value", "item", "day_offset"} {
		if _, err := tx.Exec(`DELETE FROM `+table+` WHERE snapshot_id = ?`, snapshotID); err != nil {
			return fmt.Errorf("error at delete %s of %s: %w", table, snapshotID, err)
		}
	}
	return nil
}

// syncSnapshots は見つかった書き出しを snapshot に反映する。
//
//   - 新しい書き出しは pending で足す
//   - 見つからなくなった書き出しは値ごと消し、その (系列, 日) を再集計させる
//   - 1つでも消えたら、不要な行を削除した書き出し（pruned）を読み直させる。消えた書き出しのほうを優先したために消した行が要りうるため
//   - retryErrors なら、読めなかった書き出しをもう一度読ませる（設定の保存と generate_plugin_cache のとき）
//   - allowRemoval が false なら、見つからなくなった書き出しを消さない（スキャンに失敗した回・外付けのドライブが
//     外れていて何も見つからない回）。消すと、戻ってきたときに全部の書き出しを読み直すことになる
func (c *cache) syncSnapshots(snapshots []snapshotSource, retryErrors bool, allowRemoval bool) error {
	return c.inTx(func(tx *sql.Tx) error {
		current := map[string]bool{}
		for _, snapshot := range snapshots {
			current[snapshot.ID] = true
		}
		rows, err := tx.Query(`SELECT snapshot_id FROM snapshot`)
		if err != nil {
			return fmt.Errorf("error at read snapshots: %w", err)
		}
		removed := []string{}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return fmt.Errorf("error at scan snapshot: %w", err)
			}
			if !current[id] && allowRemoval {
				removed = append(removed, id)
			}
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("error at read snapshots: %w", err)
		}

		for _, id := range removed {
			if err := markDirtyOfSnapshot(tx, id); err != nil {
				return err
			}
			if err := deleteRowsOfSnapshot(tx, id); err != nil {
				return err
			}
			if _, err := tx.Exec(`DELETE FROM snapshot WHERE snapshot_id = ?`, id); err != nil {
				return fmt.Errorf("error at delete snapshot %s: %w", id, err)
			}
		}
		if len(removed) != 0 {
			prunedIDs, err := queryStrings(tx, `SELECT snapshot_id FROM snapshot WHERE pruned = 1`)
			if err != nil {
				return err
			}
			for _, id := range prunedIDs {
				if err := markDirtyOfSnapshot(tx, id); err != nil {
					return err
				}
				if err := deleteRowsOfSnapshot(tx, id); err != nil {
					return err
				}
				if _, err := tx.Exec(`UPDATE snapshot SET state = 'pending', pruned = 0 WHERE snapshot_id = ?`, id); err != nil {
					return fmt.Errorf("error at reset pruned snapshot %s: %w", id, err)
				}
			}
		}

		for _, snapshot := range snapshots {
			if _, err := tx.Exec(`INSERT INTO snapshot(snapshot_id, entry_mtime_unix, size, state) VALUES(?, ?, ?, 'pending')
 ON CONFLICT(snapshot_id) DO UPDATE SET entry_mtime_unix = excluded.entry_mtime_unix`,
				snapshot.ID, snapshot.MtimeUnix, snapshot.Size); err != nil {
				return fmt.Errorf("error at upsert snapshot %s: %w", snapshot.ID, err)
			}
		}
		if retryErrors {
			if _, err := tx.Exec(`UPDATE snapshot SET state = 'pending', error = '' WHERE state = 'error'`); err != nil {
				return fmt.Errorf("error at retry error snapshots: %w", err)
			}
		}

		if _, err := tx.Exec(`DELETE FROM snapshot_source`); err != nil {
			return fmt.Errorf("error at clear snapshot_source: %w", err)
		}
		for _, snapshot := range snapshots {
			for _, entry := range snapshot.Entries {
				if _, err := tx.Exec(`INSERT OR REPLACE INTO snapshot_source(path, snapshot_id, entry_mtime_unix) VALUES(?, ?, ?)`,
					entry.Path, snapshot.ID, entry.MtimeUnix); err != nil {
					return fmt.Errorf("error at insert snapshot_source: %w", err)
				}
			}
		}
		return nil
	})
}

// queryStrings は1列の文字列を全部読む。
func queryStrings(tx *sql.Tx, query string, args ...any) ([]string, error) {
	rows, err := tx.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("error at query %q: %w", query, err)
	}
	defer func() { _ = rows.Close() }()
	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, fmt.Errorf("error at scan %q: %w", query, err)
		}
		values = append(values, value)
	}
	return values, rows.Err()
}

// updateRanks は書き出しの順位を付け直す。エントリの時刻の新しい順 → データの新しい順 → ID。
func (c *cache) updateRanks() error {
	return c.inTx(func(tx *sql.Tx) error {
		ids, err := queryStrings(tx, `SELECT snapshot_id FROM snapshot ORDER BY entry_mtime_unix DESC, data_newest_unix DESC, snapshot_id`)
		if err != nil {
			return err
		}
		for rank, id := range ids {
			if _, err := tx.Exec(`UPDATE snapshot SET rank = ? WHERE snapshot_id = ? AND rank <> ?`, rank, id, rank); err != nil {
				return fmt.Errorf("error at update rank of %s: %w", id, err)
			}
		}
		return nil
	})
}

// pendingSnapshotIDs は読む書き出しの ID。エントリの時刻の新しい順（直近の値が先に見えるように）。
func (c *cache) pendingSnapshotIDs() ([]string, error) {
	var ids []string
	err := c.inTx(func(tx *sql.Tx) error {
		var err error
		ids, err = queryStrings(tx, `SELECT snapshot_id FROM snapshot WHERE state = 'pending' ORDER BY entry_mtime_unix DESC, snapshot_id`)
		return err
	})
	return ids, err
}

// storeIngest は書き出し1つを読んだ結果を書き込み、その (系列, 日) を再集計させる。
func (c *cache) storeIngest(snapshotID string, result *ingestResult) error {
	return c.inTx(func(tx *sql.Tx) error {
		if err := markDirtyOfSnapshot(tx, snapshotID); err != nil {
			return err
		}
		if err := deleteRowsOfSnapshot(tx, snapshotID); err != nil {
			return err
		}
		insertDay, err := tx.Prepare(`INSERT OR REPLACE INTO day_value(series_key, date_local, snapshot_id, value, sample_count, apps, update_unix)
 VALUES(?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("error at prepare insert day_value: %w", err)
		}
		defer func() { _ = insertDay.Close() }()
		insertItem, err := tx.Prepare(`INSERT OR REPLACE INTO item(kind, date_local, snapshot_id, hc_uuid, start_unix, end_unix, value, value2,
 title, app_name, search_extra, update_unix) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return fmt.Errorf("error at prepare insert item: %w", err)
		}
		defer func() { _ = insertItem.Close() }()
		insertDirty, err := tx.Prepare(`INSERT OR IGNORE INTO dirty_key(group_key, date_local) VALUES(?, ?)`)
		if err != nil {
			return fmt.Errorf("error at prepare insert dirty_key: %w", err)
		}
		defer func() { _ = insertDirty.Close() }()

		days := map[int64]struct{}{}
		for _, value := range result.Days {
			date := dateOfDay(value.Day)
			days[value.Day] = struct{}{}
			if _, err := insertDay.Exec(value.SeriesKey, date, snapshotID, value.Value, value.Count,
				strings.Join(value.Apps, "\n"), value.UpdateUnix); err != nil {
				return fmt.Errorf("error at insert day_value: %w", err)
			}
			if _, err := insertDirty.Exec(value.SeriesKey, date); err != nil {
				return fmt.Errorf("error at insert dirty_key: %w", err)
			}
		}
		for _, item := range result.Items {
			date := dateOfDay(item.Day)
			days[item.Day] = struct{}{}
			if _, err := insertItem.Exec(item.Kind, date, snapshotID, item.UUID, item.StartUnix, item.EndUnix, item.Value, item.Value2,
				item.Title, item.AppName, item.SearchExtra, item.UpdateUnix); err != nil {
				return fmt.Errorf("error at insert item: %w", err)
			}
			if _, err := insertDirty.Exec(item.Kind, date); err != nil {
				return fmt.Errorf("error at insert dirty_key: %w", err)
			}
		}
		for day := range days {
			offset, ok := result.Offsets[day]
			if !ok {
				offset = result.DefaultOffset
			}
			if _, err := tx.Exec(`INSERT OR REPLACE INTO day_offset(date_local, snapshot_id, offset_sec) VALUES(?, ?, ?)`,
				dateOfDay(day), snapshotID, offset); err != nil {
				return fmt.Errorf("error at insert day_offset: %w", err)
			}
		}
		if _, err := tx.Exec(`UPDATE snapshot SET state = 'ingested', error = '', notes = ?, data_newest_unix = ?, default_offset = ?,
 day_count = ?, ingested_unix = ?, pruned = 0 WHERE snapshot_id = ?`,
			strings.Join(result.Notes, "\n"), result.DataNewestUnix, result.DefaultOffset, len(days), time.Now().Unix(), snapshotID); err != nil {
			return fmt.Errorf("error at update snapshot %s: %w", snapshotID, err)
		}
		return nil
	})
}

// markSnapshotError は読めなかった書き出しにエラーの状態を記録する。5分ごとの定期確認では読み直さない
// （数百 MB の展開を5分ごとに繰り返さないため）。設定を保存したときと generate_plugin_cache のときだけ読み直す。
func (c *cache) markSnapshotError(snapshotID string, cause error) {
	db := c.conn()
	if db == nil {
		return
	}
	_, _ = db.Exec(`UPDATE snapshot SET state = 'error', error = ? WHERE snapshot_id = ?`, cause.Error(), snapshotID)
}

// foldDirty は再集計の待ちを limit 件まで処理し、処理した件数を返す。
func (c *cache) foldDirty(limit int) (int, error) {
	processed := 0
	err := c.inTx(func(tx *sql.Tx) error {
		rows, err := tx.Query(`SELECT group_key, date_local FROM dirty_key LIMIT ?`, limit)
		if err != nil {
			return fmt.Errorf("error at read dirty_key: %w", err)
		}
		type key struct{ group, date string }
		keys := []key{}
		for rows.Next() {
			var k key
			if err := rows.Scan(&k.group, &k.date); err != nil {
				_ = rows.Close()
				return fmt.Errorf("error at scan dirty_key: %w", err)
			}
			keys = append(keys, k)
		}
		_ = rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("error at read dirty_key: %w", err)
		}
		for _, k := range keys {
			if _, err := tx.Exec(`DELETE FROM record WHERE group_key = ? AND date_local = ?`, k.group, k.date); err != nil {
				return fmt.Errorf("error at delete record: %w", err)
			}
			var foldErr error
			if isItemKind(k.group) {
				foldErr = foldItems(tx, k.group, k.date)
			} else {
				foldErr = foldSeries(tx, k.group, k.date)
			}
			if foldErr != nil {
				return foldErr
			}
			if _, err := tx.Exec(`DELETE FROM dirty_key WHERE group_key = ? AND date_local = ?`, k.group, k.date); err != nil {
				return fmt.Errorf("error at delete dirty_key: %w", err)
			}
		}
		processed = len(keys)
		return nil
	})
	return processed, err
}

// foldSeries は (系列, 日) の値を、一番新しい書き出しのものだけ record に書く。
func foldSeries(tx *sql.Tx, seriesKey string, date string) error {
	def, ok := seriesByKey[seriesKey]
	if !ok {
		// 表から消した系列。record から消えたままにする
		return nil
	}
	var snapshotID, apps string
	var value float64
	var updateUnix int64
	var offset int32
	err := tx.QueryRow(`SELECT d.snapshot_id, d.value, d.apps, d.update_unix, COALESCE(o.offset_sec, s.default_offset)
 FROM day_value d
 JOIN snapshot s ON s.snapshot_id = d.snapshot_id
 LEFT JOIN day_offset o ON o.date_local = d.date_local AND o.snapshot_id = d.snapshot_id
 WHERE d.series_key = ? AND d.date_local = ? AND s.state = 'ingested'
 ORDER BY s.rank, s.snapshot_id LIMIT 1`, seriesKey, date).Scan(&snapshotID, &value, &apps, &updateUnix, &offset)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("error at select day_value %s %s: %w", seriesKey, date, err)
	}
	day, err := epochDayOfDate(date)
	if err != nil {
		return err
	}
	numValue := formatValue(value, def.Scale, def.Decimals)
	relatedUnix := noonUnixOf(day, offset)
	if updateUnix == 0 {
		updateUnix = relatedUnix
	}
	searchText := strings.Join([]string{def.Title, def.Key, numValue, strings.ReplaceAll(apps, "\n", " "), date}, " ")
	return insertRecord(tx, recordRow{
		KyouID: dailyKyouIDOf(seriesKey, date), Kind: recordKindKC, GroupKey: seriesKey, DateLocal: date,
		Title: def.Title, NumValue: numValue, RelatedUnix: relatedUnix, UpdateUnix: updateUnix,
		Devices: apps, SearchText: searchText,
	})
}

// foldItems は (種類, 日) の測定・セッションを、一番新しい書き出しのものだけ record に書く。
func foldItems(tx *sql.Tx, kind string, date string) error {
	var snapshotID string
	err := tx.QueryRow(`SELECT i.snapshot_id FROM item i JOIN snapshot s ON s.snapshot_id = i.snapshot_id
 WHERE i.kind = ? AND i.date_local = ? AND s.state = 'ingested'
 ORDER BY s.rank, s.snapshot_id LIMIT 1`, kind, date).Scan(&snapshotID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("error at select item %s %s: %w", kind, date, err)
	}
	rows, err := tx.Query(`SELECT hc_uuid, start_unix, end_unix, value, value2, title, app_name, search_extra, update_unix
 FROM item WHERE kind = ? AND date_local = ? AND snapshot_id = ? ORDER BY start_unix, hc_uuid`, kind, date, snapshotID)
	if err != nil {
		return fmt.Errorf("error at read item %s %s: %w", kind, date, err)
	}
	items := []itemRow{}
	for rows.Next() {
		item := itemRow{Kind: kind}
		if err := rows.Scan(&item.UUID, &item.StartUnix, &item.EndUnix, &item.Value, &item.Value2, &item.Title,
			&item.AppName, &item.SearchExtra, &item.UpdateUnix); err != nil {
			_ = rows.Close()
			return fmt.Errorf("error at scan item: %w", err)
		}
		items = append(items, item)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("error at read item %s %s: %w", kind, date, err)
	}
	for _, item := range items {
		for _, row := range recordsOfItem(item, date) {
			if err := insertRecord(tx, row); err != nil {
				return err
			}
		}
	}
	return nil
}

// recordsOfItem は測定・セッション1件を record の行にする。血圧は上と下の2行になる。
func recordsOfItem(item itemRow, date string) []recordRow {
	updateUnix := item.UpdateUnix
	if updateUnix == 0 {
		updateUnix = item.StartUnix
	}
	switch item.Kind {
	case itemSleep, itemExercise:
		return []recordRow{{
			KyouID: sessionKyouIDOf(item.Kind, item.UUID), Kind: recordKindTimeIs, GroupKey: item.Kind, DateLocal: date,
			Title: item.Title, StartUnix: item.StartUnix, EndUnix: item.EndUnix, RelatedUnix: item.StartUnix,
			UpdateUnix: updateUnix, Devices: item.AppName,
			SearchText: strings.Join([]string{item.Title, item.SearchExtra, date}, " "),
		}}
	}
	measure := func(def measureDef, value float64) recordRow {
		numValue := formatValue(value, def.Scale, def.Decimals)
		return recordRow{
			KyouID: measureKyouIDOf(def, item.UUID), Kind: recordKindKC, GroupKey: item.Kind, DateLocal: date,
			Title: def.Title, NumValue: numValue, RelatedUnix: item.StartUnix, UpdateUnix: updateUnix,
			Devices: item.AppName, SearchText: strings.Join([]string{def.Title, def.Key, numValue, item.SearchExtra, date}, " "),
		}
	}
	switch item.Kind {
	case itemWeight:
		return []recordRow{measure(measureWeight, item.Value)}
	case itemBodyFat:
		return []recordRow{measure(measureBodyFat, item.Value)}
	case itemBloodPressure:
		return []recordRow{measure(measureSystolic, item.Value), measure(measureDiastolic, item.Value2)}
	}
	return nil
}

// insertRecord は record に1行書く。
func insertRecord(tx *sql.Tx, row recordRow) error {
	if _, err := tx.Exec(`INSERT OR REPLACE INTO record(kyou_id, kind, group_key, date_local, title, num_value,
 start_unix, end_unix, related_unix, update_unix, devices, search_text) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		row.KyouID, row.Kind, row.GroupKey, row.DateLocal, row.Title, row.NumValue,
		row.StartUnix, row.EndUnix, row.RelatedUnix, row.UpdateUnix, row.Devices, row.SearchText); err != nil {
		return fmt.Errorf("error at insert record %s: %w", row.KyouID, err)
	}
	return nil
}

// prune は使わない行を消す。上位（rank の小さい）の書き出しに同じ (系列, 日)・(種類, 日) があれば、
// 下位の行は二度と使われないので消し、その書き出しに pruned のフラグを立てる。
func (c *cache) prune() error {
	return c.inTx(func(tx *sql.Tx) error {
		const dayLoses = `EXISTS (SELECT 1 FROM day_value d2
 JOIN snapshot s2 ON s2.snapshot_id = d2.snapshot_id
 JOIN snapshot s1 ON s1.snapshot_id = day_value.snapshot_id
 WHERE d2.series_key = day_value.series_key AND d2.date_local = day_value.date_local
 AND d2.snapshot_id <> day_value.snapshot_id
 AND s2.state = 'ingested' AND s1.state = 'ingested' AND s2.rank < s1.rank)`
		const itemLoses = `EXISTS (SELECT 1 FROM item i2
 JOIN snapshot s2 ON s2.snapshot_id = i2.snapshot_id
 JOIN snapshot s1 ON s1.snapshot_id = item.snapshot_id
 WHERE i2.kind = item.kind AND i2.date_local = item.date_local
 AND i2.snapshot_id <> item.snapshot_id
 AND s2.state = 'ingested' AND s1.state = 'ingested' AND s2.rank < s1.rank)`
		for _, statement := range []string{
			`UPDATE snapshot SET pruned = 1 WHERE pruned = 0 AND snapshot_id IN (SELECT DISTINCT snapshot_id FROM day_value WHERE ` + dayLoses + `)`,
			`UPDATE snapshot SET pruned = 1 WHERE pruned = 0 AND snapshot_id IN (SELECT DISTINCT snapshot_id FROM item WHERE ` + itemLoses + `)`,
			`DELETE FROM day_value WHERE ` + dayLoses,
			`DELETE FROM item WHERE ` + itemLoses,
			`DELETE FROM day_offset WHERE NOT EXISTS (SELECT 1 FROM day_value d WHERE d.snapshot_id = day_offset.snapshot_id AND d.date_local = day_offset.date_local)
 AND NOT EXISTS (SELECT 1 FROM item i WHERE i.snapshot_id = day_offset.snapshot_id AND i.date_local = day_offset.date_local)`,
		} {
			if _, err := tx.Exec(statement); err != nil {
				return fmt.Errorf("error at prune: %w", err)
			}
		}
		return nil
	})
}

// storeSourceProblems はスキャンで見つかった問題を設定画面のために保存する。lang は問題の文（Message）の言語。
func (c *cache) storeSourceProblems(lang string, problems []sdk.SourceProblem) {
	rows := make([]sourceProblemRow, 0, len(problems))
	for _, problem := range problems {
		rows = append(rows, sourceProblemRow{Path: problem.Path, Message: problem.Message})
	}
	encoded, err := json.Marshal(rows)
	if err != nil {
		return
	}
	c.setMeta("source_problems", string(encoded))
	c.setMeta("source_problems_language", lang)
}

// sourceProblemRow はスキャンで見つかった問題1件（設定画面用）。
type sourceProblemRow struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func (c *cache) loadSourceProblems() []sourceProblemRow {
	rows := []sourceProblemRow{}
	if value := c.meta("source_problems"); value != "" {
		_ = json.Unmarshal([]byte(value), &rows)
	}
	return rows
}

// epochDayOfDate は YYYY-MM-DD を現地の日（1970-01-01 からの日数）にする。
func epochDayOfDate(date string) (int64, error) {
	parsed, err := time.Parse("2006-01-02", date)
	if err != nil {
		return 0, fmt.Errorf("error at parse date %q: %w", date, err)
	}
	return floorDiv(parsed.Unix(), 86400), nil
}

// KyouID の種。**値・オフセット・書き出しを入れない。** 優先順位や書き出しが変わっても同じ日・同じ測定の
// ID は変わらず、利用者が付けたタグやテキストが外れない。

func dailyKyouIDOf(seriesKey string, date string) string {
	return uuidV5(healthConnectNamespace, appName+"|"+seriesKey+"|"+date)
}

func measureKyouIDOf(def measureDef, hcUUID string) string {
	return uuidV5(healthConnectNamespace, appName+"|measure|"+def.Key+"|"+hcUUID)
}

func sessionKyouIDOf(kind string, hcUUID string) string {
	label := "sleep"
	if kind == itemExercise {
		label = "exercise"
	}
	return uuidV5(healthConnectNamespace, appName+"|session|"+label+"|"+hcUUID)
}

// atoiOrZero は数字でなければ 0。
func atoiOrZero(value string) int {
	parsed, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return parsed
}
