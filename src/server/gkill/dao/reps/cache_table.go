package reps

// 編集前に読む: .claude/skills/gkill-go-backend/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"database/sql/driver"
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"

	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// cacheTableReadChunk は、キャッシュ表の今の中身を読むときに、読み取りロックを1回取るあいだに読む行数。
	// 書き込みが待つと、後から来た検索も待つので、1回を短くする。
	cacheTableReadChunk = 2000
	// cacheTableMinDifference は、違う行がこの数までなら、表の大きさによらず違う行だけを書く。
	cacheTableMinDifference = 1000
	// cacheTableDifferenceDivisor は、違う行が「表の行数 / この値」を超えたら全行を入れ直す。違う行を覚えておくメモリの上限にもなる。
	cacheTableDifferenceDivisor = 2
	// cacheTableRemoveWeight は、違う行の数を数えるとき、消す行1つを何行ぶんに数えるか。
	// 1行ずつ確かめて消すのは、表を空にするより遅い。同じに数えると、消す行が多い回に、全行の入れ直しより長く検索を止める。
	cacheTableRemoveWeight = 2
)

// cacheTable は、キャッシュ rep の表1つの中身を、元の DB から読んだ行とそろえる。
//
// 今の中身と比べて、違う行だけを書く。全行を消して入れ直すと、1件増えただけでも表の大きさに応じた時間がかかり、
// そのあいだ書き込みロックを持つので、全種類の検索が止まる。比べるのはロックを短く取り直しながら行い、
// 書き込みロックの中で行うのは、違う行の読み直しと書き込みだけにする。
//
// 書いた後の中身は、全行を入れ直したときと同じ（行の並びだけが違いうる）。それを確かめられないときは、全行を入れ直す:
//   - 表が空（起動した後の最初の1回）・違う行が多い
//   - 比べているあいだに記録が保存された（write_through_during_rebuild.go の足し方に任せる）
//   - 消すはずの行が無い・中身が変わっている、書いた後の行数が合わない（同じ表をほかの更新が書いた）
//   - 足す行と ID も更新時刻も同じで、ほかの中身が違う行が残る（どちらを表示するかが行の並びで決まる）
//   - 前からある行の並びが、全行を入れ直したときと違うかもしれない（isOrderChanged。ファイルの記録だけ）
type cacheTable[T any] struct {
	db *sql.DB
	m  *sync.RWMutex
	// name は引用済みの表名。
	name string
	// columns は表の全部の列。行を足すときにも使うので、書き漏らした列は更新で書かれない。違っていても気付けない。
	columns []string
	// argsOf は1行の値を columns の順で返す。
	argsOf func(row T) []any

	duringRebuild *writeThroughDuringRebuild[T]
	// isOrderChanged は、前からある行の並びが、全行を入れ直したときと違うかもしれないかを返す。書き込みロックを持って呼ぶ。
	// ID も更新時刻も同じ行が、元の DB から2つ以上読まれる型だけで要る。ほかの型は nil でよい。
	isOrderChanged func() bool
	// afterCommit は、書き込みが成功した直後に、書き込みロックを持ったまま呼ぶ。
	// isRowsRemoved は、行を消したかどうか。false なら、残っている行の rowid は前と同じで、足した行の rowid はそれより大きい。
	afterCommit func(isRowsRemoved bool)
}

// update は、表の中身を rows とそろえる。rows は2回読むことがある（2回目は書き込みロックの中で読む）。
func (c cacheTable[T]) update(ctx context.Context, rows iter.Seq2[T, error]) error {
	isWritten, err := c.writeDifference(ctx, rows)
	if err != nil || isWritten {
		return err
	}
	return c.replaceAll(ctx, rows)
}

// writeDifference は、今の中身と違う行だけを書く。全行を入れ直すべきときは、何も書かずに false を返す。
// エラーを返すのは、rows を読めなかったときと、中断されたときだけ。
func (c cacheTable[T]) writeDifference(ctx context.Context, rows iter.Seq2[T, error]) (isWritten bool, err error) {
	current, err := c.readCurrentRows(ctx)
	if err != nil {
		return false, c.giveUpDifference(ctx, err)
	}
	rowCount := current.count
	if rowCount == 0 {
		return false, nil
	}
	maxDifference := max(cacheTableMinDifference, rowCount/cacheTableDifferenceDivisor)

	wantCount := 0
	inserts := []T{}
	buf := []byte{}
	for row, err := range rows {
		if err != nil {
			return false, err
		}
		if err := ctx.Err(); err != nil {
			return false, err
		}
		wantCount++
		var fingerprint cacheRowFingerprint
		fingerprint, buf, err = fingerprintOfCacheRow(buf, c.argsOf(row))
		if err != nil {
			return false, c.giveUpDifference(ctx, err)
		}
		if current.take(fingerprint) {
			continue
		}
		inserts = append(inserts, row)
		if len(inserts) > maxDifference {
			return false, nil
		}
	}
	removes := current.rest()
	if len(inserts)+len(removes)*cacheTableRemoveWeight > maxDifference {
		return false, nil
	}

	isWritten, err = c.applyDifference(ctx, inserts, removes, wantCount)
	if err != nil {
		return false, c.giveUpDifference(ctx, err)
	}
	return isWritten, nil
}

// giveUpDifference は、表を読み書きできなかったことをログに残す。全行の入れ直しを試すので、中断のほかはエラーにしない。
func (c cacheTable[T]) giveUpDifference(ctx context.Context, err error) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	slog.Log(ctx, gkill_log.Warn, "error at write difference of cache table. rewrites all rows", "table", fmt.Sprintf("%q", c.name), "error", fmt.Sprintf("%q", err))
	return nil
}

// applyDifference は、removes を消して inserts を足す。足りない・合わないと分かったら、取り消して false を返す。
func (c cacheTable[T]) applyDifference(ctx context.Context, inserts []T, removes []cacheTableRow, wantCount int) (isWritten bool, err error) {
	c.m.Lock()
	defer c.m.Unlock()
	if c.duringRebuild.hasAdded() || (c.isOrderChanged != nil && c.isOrderChanged()) {
		return false, nil
	}

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("error at begin transaction for difference of %s: %w", c.name, err)
	}
	defer func() {
		if !isWritten {
			c.rollback(tx)
		}
	}()

	if len(removes) != 0 {
		readByRowid, closeReadByRowid, err := c.prepare(ctx, tx, `SELECT rowid, `+strings.Join(c.columns, ", ")+` FROM `+c.name+` WHERE rowid = ?`)
		if err != nil {
			return false, err
		}
		defer closeReadByRowid()
		deleteByRowid, closeDeleteByRowid, err := c.prepare(ctx, tx, `DELETE FROM `+c.name+` WHERE rowid = ?`)
		if err != nil {
			return false, err
		}
		defer closeDeleteByRowid()
		for _, removed := range removes {
			found, err := c.readRows(readByRowid.QueryContext(ctx, removed.rowid))
			if err != nil {
				return false, err
			}
			if len(found) != 1 || found[0].fingerprint != removed.fingerprint {
				return false, nil
			}
			if _, err := deleteByRowid.ExecContext(ctx, removed.rowid); err != nil {
				return false, fmt.Errorf("error at delete from %s: %w", c.name, err)
			}
		}
	}

	if len(inserts) != 0 {
		// 足す行どうしは rows の順に入るので、全行を入れ直したときと同じ並びになる。比べるのは、前からある行とだけでよい
		canAppend, err := c.canAppend(ctx, tx, inserts)
		if err != nil || !canAppend {
			return false, err
		}
		insert, closeInsert, err := c.prepareInsert(ctx, tx)
		if err != nil {
			return false, err
		}
		defer closeInsert()
		for _, row := range inserts {
			if err := insert(c.argsOf(row)); err != nil {
				return false, err
			}
		}
	}

	count := 0
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM `+c.name).Scan(&count); err != nil {
		return false, fmt.Errorf("error at count %s: %w", c.name, err)
	}
	if count != wantCount {
		return false, nil
	}

	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("error at commit difference of %s: %w", c.name, err)
	}
	slog.Log(ctx, gkill_log.Debug, "cache table updated", "table", fmt.Sprintf("%q", c.name), "inserted", len(inserts), "removed", len(removes), "rows", count)
	c.afterCommit(len(removes) != 0)
	return true, nil
}

// canAppend は、inserts を表の後ろに足しても、全行を入れ直したときと同じ結果になるかを返す。
// ID も更新時刻も同じ行は、先に読んだほうを表示するので、中身の違う行が前からあるなら足せない。
func (c cacheTable[T]) canAppend(ctx context.Context, tx *sql.Tx, inserts []T) (bool, error) {
	idIndex := slices.Index(c.columns, "ID")
	// MiReKyou の表だけは、時刻を元の DB と同じ文字列で持つ
	updateTimeIndex := slices.IndexFunc(c.columns, func(column string) bool { return column == "UPDATE_TIME_UNIX" || column == "UPDATE_TIME" })
	if idIndex == -1 || updateTimeIndex == -1 {
		return false, fmt.Errorf("id or update time column is not found in %s", c.name)
	}
	readByVersion, closeReadByVersion, err := c.prepare(ctx, tx, `SELECT rowid, `+strings.Join(c.columns, ", ")+` FROM `+c.name+` WHERE ID = ? AND `+c.columns[updateTimeIndex]+` = ?`)
	if err != nil {
		return false, err
	}
	defer closeReadByVersion()
	for _, row := range inserts {
		args := c.argsOf(row)
		fingerprint, _, err := fingerprintOfCacheRow(nil, args)
		if err != nil {
			return false, err
		}
		sameVersions, err := c.readRows(readByVersion.QueryContext(ctx, args[idIndex], args[updateTimeIndex]))
		if err != nil {
			return false, err
		}
		if slices.ContainsFunc(sameVersions, func(same cacheTableRow) bool { return same.fingerprint != fingerprint }) {
			return false, nil
		}
	}
	return true, nil
}

// replaceAll は、全行を消して rows を入れる。終わるまで書き込みロックを持ち続ける。
func (c cacheTable[T]) replaceAll(ctx context.Context, rows iter.Seq2[T, error]) error {
	c.m.Lock()
	defer c.m.Unlock()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error at begin transaction for rewrite %s: %w", c.name, err)
	}
	isCommitted := false
	defer func() {
		if !isCommitted {
			c.rollback(tx)
		}
	}()

	if _, err := tx.ExecContext(ctx, `DELETE FROM `+c.name); err != nil {
		return fmt.Errorf("error at delete all rows of %s: %w", c.name, err)
	}
	insert, closeInsert, err := c.prepareInsert(ctx, tx)
	if err != nil {
		return err
	}
	defer closeInsert()
	count := 0
	for row, err := range rows {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if err := insert(c.argsOf(row)); err != nil {
			return err
		}
		count++
	}

	if err := tx.Commit(); err != nil {
		// 中断されたときは、database/sql が先に取り消していて、中断とは分からないエラーが返ることがある
		return fmt.Errorf("error at commit rewrite of %s: %w", c.name, errors.Join(ctx.Err(), err))
	}
	isCommitted = true
	slog.Log(ctx, gkill_log.Debug, "cache table rewritten", "table", fmt.Sprintf("%q", c.name), "rows", count)
	c.afterCommit(true)
	return nil
}

func (c cacheTable[T]) rollback(tx *sql.Tx) {
	// 中断されたときは、database/sql が先に取り消している
	if err := tx.Rollback(); err != nil && !errors.Is(err, sql.ErrTxDone) {
		slog.Log(context.Background(), gkill_log.Error, "error at rollback at update cache table", "table", fmt.Sprintf("%q", c.name), "error", fmt.Sprintf("%q", err))
	}
}

// prepareInsert は、1行を足す関数と、使い終わったら呼ぶ後始末の関数を返す。
func (c cacheTable[T]) prepareInsert(ctx context.Context, tx *sql.Tx) (insert func(args []any) error, closeInsert func(), err error) {
	placeholders := strings.TrimSuffix(strings.Repeat("?, ", len(c.columns)), ", ")
	insertSQL := `INSERT INTO ` + c.name + ` (` + strings.Join(c.columns, ", ") + `) VALUES (` + placeholders + `)`
	stmt, closeInsert, err := c.prepare(ctx, tx, insertSQL)
	if err != nil {
		return nil, nil, err
	}
	insert = func(args []any) error {
		gkill_log.LogSQLParams(ctx, insertSQL, args)
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("error at insert into %s: %w", c.name, err)
		}
		return nil
	}
	return insert, closeInsert, nil
}

// prepare は、tx の中でくり返し使う文と、使い終わったら呼ぶ後始末の関数を返す。
func (c cacheTable[T]) prepare(ctx context.Context, tx *sql.Tx, query string) (stmt *sql.Stmt, closeStmt func(), err error) {
	gkill_log.LogSQL(ctx, query)
	stmt, err = tx.PrepareContext(ctx, query)
	if err != nil {
		return nil, nil, fmt.Errorf("error at prepare statement for %s: %w", c.name, err)
	}
	closeStmt = func() {
		if err := stmt.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}
	return stmt, closeStmt, nil
}

// cacheTableRow は、キャッシュ表にある1行。
type cacheTableRow struct {
	rowid       int64
	fingerprint cacheRowFingerprint
}

// cacheTableRows は、キャッシュ表の今の行を、中身から rowid を引ける形で持つ。
// 行の値は持たない（ファイルの記録は件数が多く、全部の値を持つとメモリが大きくなる）。
type cacheTableRows struct {
	count  int
	rowids map[cacheRowFingerprint]int64
	// sameRowids は、中身が全部同じ行が2つ以上あるときの、2つ目からの rowid。
	sameRowids map[cacheRowFingerprint][]int64
}

func (r *cacheTableRows) add(row cacheTableRow) {
	r.count++
	if _, exist := r.rowids[row.fingerprint]; exist {
		r.sameRowids[row.fingerprint] = append(r.sameRowids[row.fingerprint], row.rowid)
		return
	}
	r.rowids[row.fingerprint] = row.rowid
}

// take は、中身が同じ行があれば1つ取り除いて true を返す。
func (r *cacheTableRows) take(fingerprint cacheRowFingerprint) bool {
	if same := r.sameRowids[fingerprint]; len(same) != 0 {
		r.sameRowids[fingerprint] = same[:len(same)-1]
		return true
	}
	if _, exist := r.rowids[fingerprint]; !exist {
		return false
	}
	delete(r.rowids, fingerprint)
	return true
}

// rest は、取り除かれずに残った行を返す。
func (r *cacheTableRows) rest() []cacheTableRow {
	rest := []cacheTableRow{}
	for fingerprint, rowid := range r.rowids {
		rest = append(rest, cacheTableRow{rowid: rowid, fingerprint: fingerprint})
	}
	for fingerprint, rowids := range r.sameRowids {
		for _, rowid := range rowids {
			rest = append(rest, cacheTableRow{rowid: rowid, fingerprint: fingerprint})
		}
	}
	return rest
}

// readCurrentRows は、表の全部の行を、読み取りロックを取り直しながら読む。
func (c cacheTable[T]) readCurrentRows(ctx context.Context) (*cacheTableRows, error) {
	current := &cacheTableRows{rowids: map[cacheRowFingerprint]int64{}, sameRowids: map[cacheRowFingerprint][]int64{}}
	query := `SELECT rowid, ` + strings.Join(c.columns, ", ") + ` FROM ` + c.name + ` WHERE rowid > ? ORDER BY rowid LIMIT ?`
	gkill_log.LogSQL(ctx, query)
	readChunk := func(lastRowid int64) ([]cacheTableRow, error) {
		c.m.RLock()
		defer c.m.RUnlock()
		return c.readRows(c.db.QueryContext(ctx, query, lastRowid, cacheTableReadChunk))
	}
	lastRowid := int64(math.MinInt64)
	for {
		chunk, err := readChunk(lastRowid)
		if err != nil {
			return nil, err
		}
		for _, row := range chunk {
			current.add(row)
		}
		if len(chunk) < cacheTableReadChunk {
			return current, nil
		}
		lastRowid = chunk[len(chunk)-1].rowid
	}
}

// readRows は、rowid と columns を取得する SELECT の結果（QueryContext の戻り値をそのまま渡す）を読んで閉じる。
func (c cacheTable[T]) readRows(rows *sql.Rows, err error) ([]cacheTableRow, error) {
	if err != nil {
		return nil, fmt.Errorf("error at select from %s: %w", c.name, err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	found := []cacheTableRow{}
	row := cacheTableRow{}
	values := make([]any, len(c.columns))
	dests := []any{&row.rowid}
	for i := range values {
		dests = append(dests, &values[i])
	}
	buf := []byte{}
	for rows.Next() {
		if err := rows.Scan(dests...); err != nil {
			return nil, fmt.Errorf("error at scan %s: %w", c.name, err)
		}
		row.fingerprint, buf, err = fingerprintOfCacheRow(buf, values)
		if err != nil {
			return nil, err
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows of %s: %w", c.name, err)
	}
	return found, nil
}

// cacheRowFingerprint は、1行の全部の列の値から作ったハッシュ値。同じなら中身が同じとみなす。
type cacheRowFingerprint [16]byte

// fingerprintOfCacheRow は、1行の値のハッシュ値を返す。表へ渡す値と、表から読んだ値のどちらからも同じ値になる。
// buf は作業用で、返した buf を次に渡すと使い回す。
func fingerprintOfCacheRow(buf []byte, values []any) (cacheRowFingerprint, []byte, error) {
	buf = buf[:0]
	for _, value := range values {
		// SQL の引数と同じ変換（database/sql がドライバへ渡す前に行うもの）
		converted, err := driver.DefaultParameterConverter.ConvertValue(value)
		if err != nil {
			return cacheRowFingerprint{}, buf, fmt.Errorf("error at convert cache table value: %w", err)
		}
		switch v := converted.(type) {
		case nil:
			buf = append(buf, 'n')
		case bool:
			// 表には整数で入る
			number := uint64(0)
			if v {
				number = 1
			}
			buf = binary.BigEndian.AppendUint64(append(buf, 'i'), number)
		case int64:
			buf = binary.BigEndian.AppendUint64(append(buf, 'i'), uint64(v))
		case float64:
			buf = binary.BigEndian.AppendUint64(append(buf, 'f'), math.Float64bits(v))
		case string:
			buf = binary.BigEndian.AppendUint64(append(buf, 's'), uint64(len(v)))
			buf = append(buf, v...)
		case []byte:
			buf = binary.BigEndian.AppendUint64(append(buf, 'b'), uint64(len(v)))
			buf = append(buf, v...)
		default:
			return cacheRowFingerprint{}, buf, fmt.Errorf("unexpected type of cache table value: %T", converted)
		}
	}
	sum := sha256.Sum256(buf)
	return cacheRowFingerprint(sum[:16]), buf, nil
}
