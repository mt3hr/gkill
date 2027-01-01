package reps

// ワード検索の候補を全文検索（SQLite FTS5 の trigram）で絞る（ADR-0231）。
//
// 使い方は「今のワード検索の SQL に、候補の条件を AND で足す」だけ。元の LIKE・除外語・ID の前方一致・
// 最新版・期間などの条件は一切変えずに残すので、正しさの条件は「候補 ⊇ 今の検索で一致する行」だけになる:
//   - trigram は語の3文字ずつの並びがすべて含まれる行を返す。LIKE で一致する行は必ずそれを含む
//     （大小の扱いは trigram の case_sensitive=0 が ASCII 以外も畳み、LIKE は ASCII だけを畳むので、候補は多めになる）
//   - 索引に入れたのは rowid が「索引済みの上限」以下の行だけ。それより新しい行は `rowid > 上限` で
//     候補に必ず入れるので、書き込みのたびに索引を足さなくても取りこぼさない（キャッシュ表は行を足すだけで、
//     書き換えない。足した行の rowid は必ず今の最大より大きい）
//   - キャッシュ表の行を消す処理（UpdateCache。違う行だけを書く回も、行を消したら含む）は rowid が使い回されるので、
//     invalidate で索引を捨てる。作り直しが終わるまでは今の検索のまま。git のキャッシュは対象外（ADR-0231）
//   - 7文字以上の語は ID の前方一致でも見つかり、ID は索引に入れていない。なので、索引に入れた行の ID に出てくる
//     文字の集まりを持ち、語にその外の文字が1つでもあるとき（ID では一致しないと分かるとき）だけ索引で絞る
//   - 候補が多すぎる語（よく出てくる語）・3文字未満の語・NUL 文字を含む語・ID で一致しうる7文字以上の語・失敗したときは使わない
//
// 索引の DB はキャッシュの DB とは別に持つ（メモリかディスクかはサーバ設定 is_fts_cache_in_memory）。
// 候補の rowid は JSON の配列1つで SQL に渡すので、件数でプレースホルダの上限に当たらない（ADR-0105 の問題が起きない）。

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
)

const (
	// wordSearchFTSBuildChunk は索引を作るときに1回で読むキャッシュの行数。
	// 読むあいだはキャッシュの読み取りロックを持つので、書き込みを長く待たせない大きさにする
	wordSearchFTSBuildChunk = 500
	// wordSearchFTSMinCandidateCap は候補の上限の下限。行が少ないうちは割合で決めると小さすぎる
	wordSearchFTSMinCandidateCap = 1000
	// wordSearchFTSCandidateDivisor は候補の上限を「索引にある行数 / この値」にする。
	// 候補がこれより多い語は、行を1件ずつ引くより全部を順に読むほうが速い（ベンチで決めた値）
	wordSearchFTSCandidateDivisor = 4
	// trigram の長さ（文字数）。これより短い語は索引で引けない
	wordSearchFTSMinWordRunes = 3
	// wordSearchFTSMaxTrigramsPerWord は、1語から取り出す3文字の並びの数の上限。索引を引く時間は並びの数に比例するので、
	// 長い文章を語にすると、上限が無ければ今の検索より遅くなる（ベンチで決めた値）
	wordSearchFTSMaxTrigramsPerWord = 16
	// wordSearchFTSMaxTrigramsOfAnd は、AND の検索で全部の語を合わせて使う並びの数の上限。語が多いとき
	// （空白の多い文章を貼り付けたとき）は、1語から使う数を減らす。それでも超えるときは、先のほうの語だけで絞る
	wordSearchFTSMaxTrigramsOfAnd = 64
	// wordSearchFTSQueryTimeout は索引を引くのを待つ上限。超えたら今の検索にする
	wordSearchFTSQueryTimeout = 200 * time.Millisecond
)

// wordSearchFTSState は索引の状態。読むときは1回だけ Load して、同じ値を使い続ける。
type wordSearchFTSState struct {
	// generation はキャッシュ表の行を消すたびに進む。古い世代の索引を使わない・作り直しを途中でやめるのに使う
	generation uint64
	// indexedUpTo は「この rowid 以下のキャッシュの行は全部索引にある」。0 なら索引を使わない
	indexedUpTo int64
	// idChars は、索引にある行（rowid が indexedUpTo 以下の行）の ID に出てくる文字の集まり。
	// indexedUpTo と必ず同じ state から読む（別々に読むと、あとから索引に入った行の ID を見ずに絞ることがある）
	idChars wordSearchFTSIDChars
	// cleared は、この世代になってから索引の表を作り直したか（古い世代の文書が残っていないか）
	cleared bool
}

// wordSearchFTSIDChars は、索引に入れた行の ID に出てくる文字の集まり。書き換えず、足すときは新しい値を作る。
//
// `ID LIKE '語%'` で一致する ID には、語の文字が全部出てくる。語にこの集まりの外の文字があれば、どの行も ID では一致しない。
// ID はふつう UUID なので、日本語の語や16進数でない英字の入った語は、ほとんどこれで ID を見なくてよいと分かる。
//
// 比べ方は LIKE に合わせる: 大小は ASCII だけを同一視する。ASCII 以外は、どれか1文字でも ID にあれば全部あることにする
// （1バイトずつ見るので、UTF-8 として正しくない ID でも一致する行を落とさない）。
type wordSearchFTSIDChars struct {
	ascii    [2]uint64
	nonASCII bool
}

// with は、ID を1つ足した集まりを返す。
func (c wordSearchFTSIDChars) with(id string) wordSearchFTSIDChars {
	for i := range len(id) {
		if b := lowerASCII(id[i]); b >= utf8.RuneSelf {
			c.nonASCII = true
		} else {
			c.ascii[b/64] |= 1 << (b % 64)
		}
	}
	return c
}

// mayPrefixMatch は、語で始まる ID がありうるかを返す。false なら1つも無い。語は NUL 文字を含まないこと。
func (c wordSearchFTSIDChars) mayPrefixMatch(word string) bool {
	for i := range len(word) {
		b := lowerASCII(word[i])
		if b >= utf8.RuneSelf {
			if !c.nonASCII {
				return false
			}
		} else if c.ascii[b/64]&(1<<(b%64)) == 0 {
			return false
		}
	}
	return true
}

func lowerASCII(b byte) byte {
	if 'A' <= b && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

// wordSearchFTS はキャッシュ表1つに対する全文検索の索引。
type wordSearchFTS struct {
	ftsDB      *sql.DB
	ftsTable   string
	cacheDB    *sql.DB
	cacheTable string
	// cacheMutex はキャッシュ表を守るロック（キャッシュ rep と同じもの）。索引を作るときの読み取りに使う
	cacheMutex *sync.RWMutex
	// columns はワード検索の対象列（キャッシュ表の列名）。数値の列も LIKE と同じ文字列にして入れる
	columns []string
	// queryTimeout は索引を引くのを待つ上限（wordSearchFTSQueryTimeout。テストでだけ変える）
	queryTimeout time.Duration

	state atomic.Pointer[wordSearchFTSState]
	// appliedCount は候補の条件を足した回数（テストで、索引が実際に使われたことを確かめる）
	appliedCount atomic.Int64
	building     atomic.Bool
	closed       atomic.Bool
	wg           sync.WaitGroup
}

// newWordSearchFTS は索引の表を作り直して返す。索引は rowid でキャッシュ表と結ぶので、
// 前回の起動の索引（ディスクに置いたとき）は使えない。
func newWordSearchFTS(ctx context.Context, ftsDB *sql.DB, ftsTable string, cacheDB *sql.DB, cacheTable string, cacheMutex *sync.RWMutex, columns []string) (*wordSearchFTS, error) {
	f := &wordSearchFTS{
		ftsDB:        ftsDB,
		ftsTable:     ftsTable,
		cacheDB:      cacheDB,
		cacheTable:   cacheTable,
		cacheMutex:   cacheMutex,
		columns:      columns,
		queryTimeout: wordSearchFTSQueryTimeout,
	}
	if err := f.recreateTable(ctx); err != nil {
		return nil, err
	}
	f.state.Store(&wordSearchFTSState{generation: 1, indexedUpTo: 0, cleared: true})
	return f, nil
}

// recreateTable は索引の表を消して作り直す。
//
// contentless（本文を持たない）にして容量を抑える。detail=none は位置を持たない（語の並びの検査はできないが、
// 元の LIKE が並びまで確かめるので要らない）。contentless_delete=1 は rowid が使い回されたときに
// INSERT OR REPLACE で上書きするのに要る（columnsize=0 とは同時に使えない）。
func (f *wordSearchFTS) recreateTable(ctx context.Context) error {
	quotedColumns := make([]string, len(f.columns))
	for i, column := range f.columns {
		quotedColumns[i] = sqlite3impl.QuoteIdent(column)
	}
	tx, err := f.ftsDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error at begin fts recreate %s: %w", f.ftsTable, err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DROP TABLE IF EXISTS `+sqlite3impl.QuoteIdent(f.ftsTable)); err != nil {
		return fmt.Errorf("error at drop fts table %s: %w", f.ftsTable, err)
	}
	createSQL := `CREATE VIRTUAL TABLE ` + sqlite3impl.QuoteIdent(f.ftsTable) + ` USING fts5(` + strings.Join(quotedColumns, ", ") +
		`, content='', contentless_delete=1, tokenize='trigram', detail=none)`
	if _, err := tx.ExecContext(ctx, createSQL); err != nil {
		return fmt.Errorf("error at create fts table %s: %w", f.ftsTable, err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit fts recreate %s: %w", f.ftsTable, err)
	}
	return nil
}

// invalidate はキャッシュ表の行を消した（rowid が使い回されうる）ときに、キャッシュの書き込みロックを持ったまま呼ぶ。行を足しただけなら呼ばない。
// 索引を使わない状態にして、裏で作り直しを始める。
func (f *wordSearchFTS) invalidate() {
	if f == nil {
		return
	}
	current := f.state.Load()
	f.state.Store(&wordSearchFTSState{generation: current.generation + 1, indexedUpTo: 0, cleared: false})
	f.startCatchUp()
}

// startCatchUp は索引に入っていない行を足す処理を、動いていなければ裏で始める。
func (f *wordSearchFTS) startCatchUp() {
	if f.closed.Load() || !f.building.CompareAndSwap(false, true) {
		return
	}
	f.wg.Add(1)
	go func() {
		defer f.wg.Done()
		defer f.building.Store(false)
		if err := f.catchUp(context.Background()); err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at build word search index. word search uses the plain LIKE until the next rebuild", "table", f.cacheTable, "error", fmt.Sprintf("%q", err))
		}
	}()
}

type wordSearchFTSRow struct {
	rowid  int64
	id     sql.NullString
	values []sql.NullString
}

// catchUp は索引に入っていない行（rowid が索引済みの上限より大きい行）を足す。世代が変われば表から作り直す。
func (f *wordSearchFTS) catchUp(ctx context.Context) error {
	started := time.Now()
	// fromScratch は、この呼び出しで索引を空から作ったか（作り終えたときだけログに出す。新しい行を足しただけなら出さない）
	fromScratch := false
	for !f.closed.Load() {
		state := f.state.Load()
		if !state.cleared {
			if err := f.recreateTable(ctx); err != nil {
				return err
			}
			// 作り直すあいだに世代が変わっていれば、もう一度作り直す
			f.state.CompareAndSwap(state, &wordSearchFTSState{generation: state.generation, indexedUpTo: 0, cleared: true})
			continue
		}
		if state.indexedUpTo == 0 {
			fromScratch = true
		}

		rows, err := f.readCacheRows(ctx, state.indexedUpTo)
		if err != nil {
			return err
		}
		if len(rows) == 0 {
			if fromScratch && state.indexedUpTo > 0 {
				slog.Log(ctx, gkill_log.Info, "word search index built", "table", f.cacheTable, "indexed_up_to_rowid", state.indexedUpTo, "elapsed", time.Since(started).String())
			}
			return nil
		}
		if err := f.insertRows(ctx, rows); err != nil {
			// 索引が欠けたまま上限を進めないよう、作り直しからやり直させる
			f.state.CompareAndSwap(state, &wordSearchFTSState{generation: state.generation + 1, indexedUpTo: 0, cleared: false})
			return err
		}
		idChars := state.idChars
		for _, row := range rows {
			idChars = idChars.with(row.id.String)
		}
		// 読んだあとにキャッシュ表が作り直されていれば（世代が変わっていれば）上限を進めない。
		// 次の周回で表ごと作り直す
		f.state.CompareAndSwap(state, &wordSearchFTSState{generation: state.generation, indexedUpTo: rows[len(rows)-1].rowid, idChars: idChars, cleared: true})
	}
	return nil
}

// readCacheRows はキャッシュ表から rowid が afterRowid より大きい行を読む。
// 列は CAST(... AS TEXT) にする（LIKE が数値の列を文字列にするのと同じ変換）。
func (f *wordSearchFTS) readCacheRows(ctx context.Context, afterRowid int64) ([]wordSearchFTSRow, error) {
	selectColumns := make([]string, len(f.columns))
	for i, column := range f.columns {
		selectColumns[i] = `CAST(` + sqlite3impl.QuoteIdent(column) + ` AS TEXT)`
	}
	query := `SELECT rowid, CAST(ID AS TEXT), ` + strings.Join(selectColumns, ", ") + ` FROM ` + sqlite3impl.QuoteIdent(f.cacheTable) +
		` WHERE rowid > ? ORDER BY rowid LIMIT ?`

	f.cacheMutex.RLock()
	defer f.cacheMutex.RUnlock()
	rows, err := f.cacheDB.QueryContext(ctx, query, afterRowid, wordSearchFTSBuildChunk)
	if err != nil {
		return nil, fmt.Errorf("error at read cache rows for word search index %s: %w", f.cacheTable, err)
	}
	defer rows.Close()
	result := []wordSearchFTSRow{}
	for rows.Next() {
		row := wordSearchFTSRow{values: make([]sql.NullString, len(f.columns))}
		scanArgs := make([]any, 0, len(f.columns)+2)
		scanArgs = append(scanArgs, &row.rowid, &row.id)
		for i := range row.values {
			scanArgs = append(scanArgs, &row.values[i])
		}
		if err := rows.Scan(scanArgs...); err != nil {
			return nil, fmt.Errorf("error at scan cache rows for word search index %s: %w", f.cacheTable, err)
		}
		result = append(result, row)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate cache rows for word search index %s: %w", f.cacheTable, err)
	}
	return result, nil
}

func (f *wordSearchFTS) insertRows(ctx context.Context, rows []wordSearchFTSRow) error {
	quotedColumns := make([]string, len(f.columns))
	placeholders := make([]string, len(f.columns))
	for i, column := range f.columns {
		quotedColumns[i] = sqlite3impl.QuoteIdent(column)
		placeholders[i] = "?"
	}
	tx, err := f.ftsDB.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error at begin word search index insert %s: %w", f.ftsTable, err)
	}
	defer tx.Rollback()
	// 同じ rowid の文書が残っていても上書きする（作り直しの途中で止まった表を読み直したときなど）
	stmt, err := tx.PrepareContext(ctx, `INSERT OR REPLACE INTO `+sqlite3impl.QuoteIdent(f.ftsTable)+` (rowid, `+strings.Join(quotedColumns, ", ")+`) VALUES (?, `+strings.Join(placeholders, ", ")+`)`)
	if err != nil {
		return fmt.Errorf("error at prepare word search index insert %s: %w", f.ftsTable, err)
	}
	defer stmt.Close()
	args := make([]any, len(f.columns)+1)
	for _, row := range rows {
		args[0] = row.rowid
		for i, value := range row.values {
			args[i+1] = value
		}
		if _, err := stmt.ExecContext(ctx, args...); err != nil {
			return fmt.Errorf("error at insert word search index %s: %w", f.ftsTable, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("error at commit word search index insert %s: %w", f.ftsTable, err)
	}
	return nil
}

// close は裏の作り直しを止めて待つ。DB を閉じるのは呼び出し元。
func (f *wordSearchFTS) close() {
	if f == nil {
		return
	}
	f.closed.Store(true)
	f.wg.Wait()
}

// wordSearchFTSMatchOfWord は語の3文字ずつの並びをすべて含む、という MATCH の式を返す。
// 並びが maxTrigrams 個より多い語では、語の全体から等間隔に選んだ並びだけを使う（条件が減るので、候補は多めになるだけ）。
// 利用者の入力を FTS5 の検索式として解釈させないよう、3文字ずつを "" で囲む（中の " は2つ重ねる）。
// detail=none では語の並び（フレーズ）を検査できないので、並びは元の LIKE に任せる。
func wordSearchFTSMatchOfWord(word string, maxTrigrams int) string {
	runes := []rune(word)
	count := len(runes) - wordSearchFTSMinWordRunes + 1
	used := min(count, maxTrigrams)
	seen := map[string]struct{}{}
	parts := make([]string, 0, used)
	for i := range used {
		start := i * count / used
		trigram := string(runes[start : start+wordSearchFTSMinWordRunes])
		if _, exist := seen[trigram]; exist {
			continue
		}
		seen[trigram] = struct{}{}
		parts = append(parts, `"`+strings.ReplaceAll(trigram, `"`, `""`)+`"`)
	}
	return "(" + strings.Join(parts, " AND ") + ")"
}

// wordSearchFTSMatchOfQuery は検索条件から MATCH の式を作る。索引で絞れないときは ok=false。
//   - AND: 3文字以上で、ID では一致しない語だけで絞る（ほかの語は元の SQL が確かめる）。1語も無ければ使わない
//   - OR: 全部の語が索引で引けるときだけ使う（引けない語に一致する行を落とさないため）
//
// idChars は索引に入れた行の ID に出てくる文字の集まり（索引済みの上限と同じ state のもの）。
func wordSearchFTSMatchOfQuery(query *find.FindQuery, idChars wordSearchFTSIDChars) (string, bool) {
	if len(query.Words) == 0 {
		return "", false
	}
	usable := func(word string) bool {
		// SQLite の LIKE は NUL 文字で語を打ち切る。その後ろの並びまで求めると、一致する行が候補から外れる
		if strings.ContainsRune(word, 0) {
			return false
		}
		if utf8.RuneCountInString(word) < wordSearchFTSMinWordRunes {
			return false
		}
		// ID の前方一致も見る語は、本文に無くても ID で一致することがある。その行は索引に無いので絞れない
		if !query.WordsSkipIDMatch && find_word.IsIDPrefixMatchWord(word) && idChars.mayPrefixMatch(word) {
			return false
		}
		return true
	}
	maxTrigrams := wordSearchFTSMaxTrigramsPerWord
	if query.WordsAnd {
		maxTrigrams = max(1, min(maxTrigrams, wordSearchFTSMaxTrigramsOfAnd/len(query.Words)))
	}
	matches := []string{}
	for _, word := range query.Words {
		if !usable(word) {
			if !query.WordsAnd {
				return "", false
			}
			continue
		}
		matches = append(matches, wordSearchFTSMatchOfWord(word, maxTrigrams))
		if query.WordsAnd && len(matches) == wordSearchFTSMaxTrigramsOfAnd {
			break
		}
	}
	if len(matches) == 0 {
		return "", false
	}
	joiner := " OR "
	if query.WordsAnd {
		joiner = " AND "
	}
	return strings.Join(matches, joiner), true
}

// whereWithCandidates は、キャッシュ rep の検索 SQL の WHERE（GenerateFindSQLCommon が作ったもの）の後ろに、
// 索引で絞った候補の条件を足す。キャッシュの読み取りロックを持ったまま呼ぶこと。
// 使えないとき（索引が無い・作り直し中・語が向かない・候補が多い・失敗した）は whereSQL をそのまま返す。
//
// targetColumns・findWordUseLike・ignoreFindWord は GenerateFindSQLCommon に渡したものと同じ値を渡す。
// 対象列が索引の列と違う検索（ID や TARGET_ID で引く・Go 側で語を判定する）では何もしない。
func (f *wordSearchFTS) whereWithCandidates(ctx context.Context, query *find.FindQuery, tableAlias string, targetColumns []string, findWordUseLike bool, ignoreFindWord bool, whereSQL string, queryArgs *[]any) string {
	if f == nil || f.closed.Load() || query == nil || !findWordUseLike || ignoreFindWord || !sameColumns(targetColumns, f.columns) {
		return whereSQL
	}
	state := f.state.Load()
	match, ok := wordSearchFTSMatchOfQuery(query, state.idChars)
	if !ok {
		return whereSQL
	}
	// 新しく足された行を、次の検索に間に合うよう裏で索引へ足す（動いていれば何もしない）
	defer f.startCatchUp()
	if !state.cleared || state.indexedUpTo == 0 {
		return whereSQL
	}

	// 索引より新しい行があるか。無ければ `OR rowid > 上限` を付けない（rowid だけで引くプランになりやすい）
	var maxRowid sql.NullInt64
	if err := f.cacheDB.QueryRowContext(ctx, `SELECT max(rowid) FROM `+sqlite3impl.QuoteIdent(f.cacheTable)).Scan(&maxRowid); err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at query max rowid for word search index. uses the plain LIKE", "table", f.cacheTable, "error", fmt.Sprintf("%q", err))
		return whereSQL
	}
	hasNewRows := maxRowid.Valid && maxRowid.Int64 > state.indexedUpTo

	// メモリの索引は接続が1本なので、裏の作り直しが書き込んでいるあいだは待たされる。
	// 長く待つくらいなら今の検索にする
	ftsCtx, cancel := context.WithTimeout(ctx, f.queryTimeout)
	defer cancel()
	candidateCap := max(wordSearchFTSMinCandidateCap, int(state.indexedUpTo/wordSearchFTSCandidateDivisor))
	rows, err := f.ftsDB.QueryContext(ftsCtx, `SELECT rowid FROM `+sqlite3impl.QuoteIdent(f.ftsTable)+` WHERE `+sqlite3impl.QuoteIdent(f.ftsTable)+` MATCH ? LIMIT ?`, match, candidateCap+1)
	if err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at query word search index. uses the plain LIKE", "table", f.cacheTable, "error", fmt.Sprintf("%q", err))
		return whereSQL
	}
	defer rows.Close()
	candidates := make([]byte, 0, 256)
	candidates = append(candidates, '[')
	count := 0
	for rows.Next() {
		var rowid int64
		if err := rows.Scan(&rowid); err != nil {
			slog.Log(ctx, gkill_log.Debug, "error at scan word search index. uses the plain LIKE", "table", f.cacheTable, "error", fmt.Sprintf("%q", err))
			return whereSQL
		}
		count++
		if count > candidateCap {
			// よく出てくる語。全部を順に読むほうが速い
			return whereSQL
		}
		if count > 1 {
			candidates = append(candidates, ',')
		}
		candidates = strconv.AppendInt(candidates, rowid, 10)
	}
	if err := rows.Err(); err != nil {
		slog.Log(ctx, gkill_log.Debug, "error at iterate word search index. uses the plain LIKE", "table", f.cacheTable, "error", fmt.Sprintf("%q", err))
		return whereSQL
	}
	candidates = append(candidates, ']')

	f.appliedCount.Add(1)
	var fragment string
	if !hasNewRows {
		*queryArgs = append(*queryArgs, string(candidates))
		fragment = ` AND ` + tableAlias + `.rowid IN (SELECT value FROM json_each(?)) `
	} else {
		*queryArgs = append(*queryArgs, string(candidates), state.indexedUpTo)
		fragment = ` AND (` + tableAlias + `.rowid IN (SELECT value FROM json_each(?)) OR ` + tableAlias + `.rowid > ?) `
	}
	return insertBeforeTrailingOrderBy(whereSQL, fragment)
}

// wordSearchFTSTrailingOrderBy は GenerateFindSQLCommon が appendOrderBy のときに末尾へ付ける ORDER BY。
// 最新版の判定の副問い合わせにも ORDER BY があるので、末尾にあるものだけを見る。
var wordSearchFTSTrailingOrderBy = regexp.MustCompile(`\s*ORDER BY (?:unixepoch\([A-Za-z0-9_."]+\)|[A-Za-z0-9_."]+) DESC\s*$`)

// insertBeforeTrailingOrderBy は、WHERE 句に条件を足す。末尾に ORDER BY があればその前に入れる。
func insertBeforeTrailingOrderBy(whereSQL string, fragment string) string {
	if loc := wordSearchFTSTrailingOrderBy.FindStringIndex(whereSQL); loc != nil {
		return whereSQL[:loc[0]] + fragment + whereSQL[loc[0]:]
	}
	return whereSQL + fragment
}

// sameColumns は2つの列名の並びが、順序を問わず同じ集合かを返す。
func sameColumns(a []string, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for _, x := range a {
		found := false
		for _, y := range b {
			if x == y {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
