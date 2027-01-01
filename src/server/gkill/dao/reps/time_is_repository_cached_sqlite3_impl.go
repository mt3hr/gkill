package reps

import (
	"context"
	"fmt"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"log/slog"
	"slices"
	"sync"
	"time"

	sqllib "database/sql"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

type timeIsRepositoryCachedSQLite3Impl struct {
	// cacheRebuildCounter は中身を入れ直した回数を数える（latest_data_address_collection.go）
	cacheRebuildCounter

	dbName    string
	timeisRep TimeIsRepository
	cachedDB  *sqllib.DB
	m         *sync.RWMutex

	addTimeIsInfoSQL  string
	addTimeIsInfoStmt *sqllib.Stmt
	// wordFTS はワード検索の候補を絞る索引（無ければ nil。word_search_fts.go）
	wordFTS *wordSearchFTS
	// duringRebuild は作り直しているあいだに足された行を覚える（write_through_during_rebuild.go）
	duringRebuild writeThroughDuringRebuild[TimeIs]
}

func NewTimeIsRepositoryCachedSQLite3Impl(ctx context.Context, timeisRep TimeIsRepository, cacheDB *sqllib.DB, m *sync.RWMutex, dbName string) (TimeIsRepository, error) {
	if m == nil {
		m = &sync.RWMutex{}
	}
	var err error

	sql := `
CREATE TABLE IF NOT EXISTS ` + sqlite3impl.QuoteIdent(dbName) + ` (
  IS_DELETED NOT NULL,
  ID NOT NULL,
  TITLE NOT NULL,
  CREATE_APP NOT NULL,
  CREATE_USER NOT NULL,
  CREATE_DEVICE NOT NULL,
  UPDATE_APP NOT NULL,
  UPDATE_DEVICE NOT NULL,
  UPDATE_USER NOT NULL,
  REP_NAME NOT NULL,
  START_TIME_UNIX NOT NULL,
  END_TIME_UNIX,
  CREATE_TIME_UNIX NOT NULL,
  UPDATE_TIME_UNIX NOT NULL
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := cacheDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create TIMEIS table statement %s: %w", dbName, err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create TIMEIS table to %s: %w", dbName, err)
		return nil, err
	}

	indexUnixSQL := `CREATE INDEX IF NOT EXISTS ` + sqlite3impl.QuoteIdent("INDEX_"+dbName+"_UNIX") + ` ON ` + sqlite3impl.QuoteIdent(dbName) + `(ID, UPDATE_TIME_UNIX);`
	gkill_log.LogSQL(ctx, indexUnixSQL)
	indexUnixStmt, err := cacheDB.PrepareContext(ctx, indexUnixSQL)
	if err != nil {
		err = fmt.Errorf("error at create timeis index unix statement %s: %w", dbName, err)
		return nil, err
	}
	defer func() {
		err := indexUnixStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, indexUnixSQL)
	_, err = indexUnixStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create timeis index unix to %s: %w", dbName, err)
		return nil, err
	}

	// 期間で絞る述語が触るのは START_TIME_UNIX / END_TIME_UNIX。
	// FindKyous はこの2列に RELATED_TIME_UNIX という**別名**を付けてから
	// GenerateFindSQLCommon に `RELATED_TIME_UNIX >= ?` を出させるので、
	// 列名だけ見ていると索引が要ることに気づけない。
	// この索引は2つの経路に逆の影響を与えるので、判断の根拠は
	// dao/sqlite3impl/timeis_range_index_test.go にクエリプランの確認として残してある。
	//   期間絞り込み(検索のたび)       SCAN T -> SEARCH T USING INDEX (START>? AND START<?)  改善
	//   playing判定(ダイアログを開く時)  SCAN T -> SEARCH T USING INDEX (START<?)              悪化
	// playing判定の `? >= START_TIME_UNIX` は開いた範囲(表の半分に当たる)なので、
	// 索引をたどってから表を引く形になり全表スキャンより不利になる。
	// それでも索引を採るのは、期間絞り込みが**すべての検索**で走るのに対し、
	// playing判定は show_attached_timeis が true の画面でしか実行されないため(一覧の行では実行されない)。
	// 覆すときはベンチ(dao/reps/cache_find_bench_test.go)ではなくプランを見ること
	// ―― 計測環境によってはns/opが同一コードで10〜17msまでぶれて判断にならない。
	if err := sqlite3impl.EnsureUnixColumnIndex(ctx, cacheDB, dbName, "START_TIME_UNIX", "END_TIME_UNIX"); err != nil {
		return nil, err
	}

	addTimeIsInfoSQL := `
INSERT INTO ` + sqlite3impl.QuoteIdent(dbName) + `(
  IS_DELETED,
  ID,
  TITLE,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  START_TIME_UNIX,
  END_TIME_UNIX,
  CREATE_TIME_UNIX,
  UPDATE_TIME_UNIX
) VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)`
	gkill_log.LogSQL(ctx, addTimeIsInfoSQL)
	addTimeIsInfoStmt, err := cacheDB.PrepareContext(ctx, addTimeIsInfoSQL)
	if err != nil {
		err = fmt.Errorf("error at add timeis info sql: %w", err)
		return nil, err
	}

	return &timeIsRepositoryCachedSQLite3Impl{
		timeisRep:         timeisRep,
		dbName:            dbName,
		cachedDB:          cacheDB,
		m:                 m,
		addTimeIsInfoSQL:  addTimeIsInfoSQL,
		addTimeIsInfoStmt: addTimeIsInfoStmt,
	}, nil
}
func (t *timeIsRepositoryCachedSQLite3Impl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	var err error

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = t.UpdateCache(ctx)
		if err != nil {
			repName, _ := t.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}

	}
	t.m.RLock()
	defer t.m.RUnlock()

	sqlStartTimeIs := `
SELECT
  IS_DELETED,
  ID,
  START_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_start' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
`
	sqlEndTimeIs := `
SELECT
  IS_DELETED,
  ID,
  END_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_end' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
`

	sqlWhereFilterEndTimeIs := ""
	if query.IncludeEndTimeIs {
		sqlWhereFilterEndTimeIs = "DATA_TYPE IN ('timeis_start', 'timeis_end') AND END_TIME_UNIX IS NOT NULL"
	} else {
		sqlWhereFilterEndTimeIs = "DATA_TYPE IN ('timeis_start')"
	}

	queryArgsForStart := []any{}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	if query.PlayingTime != nil {
		onlyLatestData = true
	}
	queryArgsForPlayingStart := []any{}
	sqlWhereFilterPlayingTimeisStart := ""
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisStart += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	tableName = sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(t.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	// start分岐と同じくquery依存にする(以前はend分岐だけtrue固定で非対称だった)
	onlyLatestData = query.OnlyLatestData
	if query.PlayingTime != nil {
		onlyLatestData = true
	}
	relatedTimeColumnName = "RELATED_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	queryArgsForPlayingEnd := []any{}
	sqlWhereFilterPlayingTimeisEnd := ""
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisEnd += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingEnd = append(queryArgsForPlayingEnd, (query.PlayingTime).Unix())
		queryArgsForPlayingEnd = append(queryArgsForPlayingEnd, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	// 開始の SELECT と終了の SELECT は DATA_TYPE に異なるリテラル(timeis_start / timeis_end)を出すので、
	// 2つの SELECT の間で同一行になることが原理的に無い。UNIONの重複排除は何も取り除かないのに、
	// SQLiteは結果全体ぶんの一時Btreeを作る(しかもmodernc.org/sqliteは SQLITE_TEMP_STORE=1 なので
	// それがディスクの一時ファイルになる)。UNION ALL にして重複排除をなくす。
	//
	// ORDER BY も外した。両方の SELECT とも appendOrderBy=false なのにここで手動で足していたが、
	// 戻り値は map[string][]Kyou なので順序は捨てられる。
	// インターフェースの仕様(time_is_repository.go)も「単一リポジトリはUNIONで組み立てるため
	// 順序を保証しません」と明記しており、最終的な並びは find_filter が決める。
	sql := fmt.Sprintf("%s WHERE %s %s UNION ALL %s WHERE %s %s AND %s", sqlStartTimeIs, sqlWhereForStart, sqlWhereFilterPlayingTimeisStart, sqlEndTimeIs, sqlWhereForEnd, sqlWhereFilterPlayingTimeisEnd, sqlWhereFilterEndTimeIs)

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at find kyous sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	if gkill_log.TraceSQLEnabled(ctx) {
		slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", sql), "params_start", fmt.Sprintf("%q", fmt.Sprint(queryArgsForStart)), "params_playing_start", fmt.Sprintf("%q", fmt.Sprint(queryArgsForPlayingStart)), "params_end", fmt.Sprintf("%q", fmt.Sprint(queryArgsForEnd)), "params_playing_end", fmt.Sprintf("%q", fmt.Sprint(queryArgsForPlayingEnd)))
	}
	rows, err := stmt.QueryContext(ctx, append(queryArgsForStart, append(queryArgsForPlayingStart, append(queryArgsForEnd, queryArgsForPlayingEnd...)...)...)...)
	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	kyous := map[string][]Kyou{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			kyou := Kyou{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)

			err = rows.Scan(
				&kyou.IsDeleted,
				&kyou.ID,
				&relatedTimeUnix,
				&createTimeUnix,
				&kyou.CreateApp,
				&kyou.CreateDevice,
				&kyou.CreateUser,
				&updateTimeUnix,
				&kyou.UpdateApp,
				&kyou.UpdateDevice,
				&kyou.UpdateUser,
				&kyou.RepName,
				&kyou.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan kyou: %w", err)
				return nil, err
			}
			interner.internAuditFields(&kyou.CreateApp, &kyou.CreateDevice, &kyou.CreateUser, &kyou.UpdateApp, &kyou.UpdateDevice, &kyou.UpdateUser, &kyou.RepName)

			kyou.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			kyou.CreateTime = time.Unix(createTimeUnix, 0).Local()
			kyou.UpdateTime = time.Unix(updateTimeUnix, 0).Local()

			// 空スライスの事前確保はしない。存在しないキーへのappendはnilスライスに対して働くので
			// 結果は同じで、レコード1件につき1回の無駄な確保(実データで数十万回)が消える。
			// 同じ整理は dao/reps/repositories.go の集約側では既に済んでいる。
			kyous[kyou.ID] = append(kyous[kyou.ID], kyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return kyous, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	repName, err := t.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at TIMEIS: %w", err)
		return nil, err
	}

	// startのみ
	sql := `
SELECT
  IS_DELETED,
  ID,
  START_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_start' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
WHERE
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs:            ids,
		OnlyLatestData: updateTime == nil,
		UpdateTime:     updateTime,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	queryArgs := []any{}
	whereCounter := 0
	// GenerateFindSQLCommon は query.OnlyLatestData を読まず、この引数しか見ない。
	// false のままだと updateTime 未指定のときに **そのIDの全バージョンを無順序・無制限に読み**、
	// 下の kyous[0] が格納順の先頭(多くの場合いちばん古いバージョン)を返してしまう。
	// バージョンの数だけスキャンするので遅くもある。Tag / Text では既に同じ修正が入っている。
	onlyLatestData := updateTime == nil
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	commonWhereSQL = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, commonWhereSQL, &queryArgs)

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get kyou histories sql %s: %w", id, err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS %s: %w", id, err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	kyous := []Kyou{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			kyou := Kyou{}
			kyou.RepName = repName
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)

			err = rows.Scan(
				&kyou.IsDeleted,
				&kyou.ID,
				&relatedTimeUnix,
				&createTimeUnix,
				&kyou.CreateApp,
				&kyou.CreateDevice,
				&kyou.CreateUser,
				&updateTimeUnix,
				&kyou.UpdateApp,
				&kyou.UpdateDevice,
				&kyou.UpdateUser,
				&kyou.RepName,
				&kyou.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan kyou: %w", err)
				return nil, err
			}

			kyou.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			kyou.CreateTime = time.Unix(createTimeUnix, 0).Local()
			kyou.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			kyous = append(kyous, kyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(kyous) == 0 {
		return nil, nil
	}
	// 最新版に絞ってもrepをまたいだ同じバージョンが複数返りうるので、UpdateTimeが最大のものを選ぶ。
	// 格納順の先頭を返すと、どれが返るかがSQLiteの都合で決まってしまう。
	latestKyou := slices.MaxFunc(kyous, func(a Kyou, b Kyou) int {
		return a.UpdateTime.Compare(b.UpdateTime)
	})
	return &latestKyou, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	repName, err := t.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at TIMEIS: %w", err)
		return nil, err
	}

	// startのみ
	sql := `
SELECT
  IS_DELETED,
  ID,
  START_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_start' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
WHERE
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	queryArgs := []any{}
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	commonWhereSQL = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, commonWhereSQL, &queryArgs)

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get kyou histories sql %s: %w", id, err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS %s: %w", id, err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	kyous := []Kyou{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			kyou := Kyou{}
			kyou.RepName = repName
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)

			err = rows.Scan(
				&kyou.IsDeleted,
				&kyou.ID,
				&relatedTimeUnix,
				&createTimeUnix,
				&kyou.CreateApp,
				&kyou.CreateDevice,
				&kyou.CreateUser,
				&updateTimeUnix,
				&kyou.UpdateApp,
				&kyou.UpdateDevice,
				&kyou.UpdateUser,
				&kyou.RepName,
				&kyou.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan kyou: %w", err)
				return nil, err
			}

			kyou.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			kyou.CreateTime = time.Unix(createTimeUnix, 0).Local()
			kyou.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			kyous = append(kyous, kyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return kyous, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	return t.timeisRep.GetPath(ctx, id)
}

func (t *timeIsRepositoryCachedSQLite3Impl) UpdateCache(ctx context.Context) error {

	err := t.timeisRep.UpdateCache(ctx)
	if err != nil {
		return fmt.Errorf("error at update underlying timeis rep cache: %w", err)
	}

	// 下層リポジトリに変更がなければフルリビルドをスキップ
	if !t.timeisRep.LastUpdateCacheChanged() {
		return nil
	}

	// ここから入れ直しが終わるまでに保存された記録は、下で読む行に入らないことがあるので覚えておく
	defer t.duringRebuild.begin()()

	query := &find.FindQuery{
		UpdateCache:    false,
		OnlyLatestData: false,
	}

	allTimeiss, err := t.timeisRep.FindTimeIs(ctx, query)
	if err != nil {
		err = fmt.Errorf("error at get all timeis at update cache: %w", err)
		return err
	}

	t.m.Lock()
	defer t.m.Unlock()

	allTimeiss = t.duringRebuild.merge(allTimeiss, func(timeis TimeIs) (string, time.Time) { return timeis.ID, timeis.UpdateTime })

	tx, err := t.cachedDB.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin transaction for add timeis: %w", err)
		return err
	}

	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback at update cache", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	sql := `DELETE FROM ` + sqlite3impl.QuoteIdent(t.dbName)
	stmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create TIMEIS table statement %s: %w", "memory", err)
		return err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at delete TIMEIS table: %w", err)
		return err
	}

	sql = `
INSERT INTO ` + sqlite3impl.QuoteIdent(t.dbName) + `(
  IS_DELETED,
  ID,
  TITLE,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  START_TIME_UNIX,
  END_TIME_UNIX,
  CREATE_TIME_UNIX,
  UPDATE_TIME_UNIX
) VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)`

	gkill_log.LogSQL(ctx, sql)
	insertStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add timeis sql: %w", err)
		return err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, timeis := range allTimeiss {
		select {
		case <-ctx.Done():
			err = ctx.Err()
			return err
		default:
		}
		err = func() error {
			var endTimeUnix any
			if timeis.EndTime == nil {
				endTimeUnix = nil
			} else {
				endTimeUnix = timeis.EndTime.Unix()
			}

			queryArgs := []any{
				timeis.IsDeleted,
				timeis.ID,
				timeis.Title,
				timeis.CreateApp,
				timeis.CreateDevice,
				timeis.CreateUser,
				timeis.UpdateApp,
				timeis.UpdateDevice,
				timeis.UpdateUser,
				timeis.RepName,
				timeis.StartTime.Unix(),
				endTimeUnix,
				timeis.CreateTime.Unix(),
				timeis.UpdateTime.Unix(),
			}
			gkill_log.LogSQLParams(ctx, sql, queryArgs)
			_, err = insertStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at insert in to timeis %s: %w", timeis.ID, err)
				return err
			}
			return nil
		}()
		if err != nil {
			return err
		}
	}
	err = tx.Commit()
	if err != nil {
		err = fmt.Errorf("error at commit transaction for add timeiss: %w", err)
		return err
	}
	isCommitted = true
	// 表を入れ直したので rowid が変わった。ワード検索の索引を作り直す（書き込みロックを持ったまま呼ぶ）
	t.wordFTS.invalidate()
	// ここまで来て初めて「取り込み済み」とみなす。
	// 途中で失敗した場合は基準を進めないので、次回も再構築される。
	t.countCacheRebuild()
	commitCacheRebuildIfSupported(t.timeisRep)
	return nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) LastUpdateCacheChanged() bool {
	return true
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	return t.timeisRep.GetRepName(ctx)
}

func (t *timeIsRepositoryCachedSQLite3Impl) Close(ctx context.Context) error {
	t.m.Lock()
	defer t.m.Unlock()
	if t.addTimeIsInfoStmt != nil {
		t.addTimeIsInfoStmt.Close()
	}
	err := t.timeisRep.Close(ctx)
	if err != nil {
		return err
	}
	if gkill_options.CacheTimeIsReps == nil || !*gkill_options.CacheTimeIsReps {
		err = t.cachedDB.Close()
		if err != nil {
			return err
		}
	} else {
		_, err = t.cachedDB.ExecContext(ctx, "DROP TABLE IF EXISTS "+sqlite3impl.QuoteIdent(t.dbName))
		if err != nil {
			return err
		}
	}
	return nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) FindTimeIs(ctx context.Context, query *find.FindQuery) ([]TimeIs, error) {
	var err error

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = t.UpdateCache(ctx)
		if err != nil {
			repName, _ := t.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}

	}
	t.m.RLock()
	defer t.m.RUnlock()

	sqlStartTimeIs := `
SELECT
  IS_DELETED,
  ID,
  TITLE,
  START_TIME_UNIX,
  END_TIME_UNIX,
  START_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_start' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
`
	sqlEndTimeIs := `
SELECT
  IS_DELETED,
  ID,
  TITLE,
  START_TIME_UNIX,
  END_TIME_UNIX,
  END_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_end' AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
`

	sqlWhereFilterEndTimeIs := ""
	if query.IncludeEndTimeIs {
		sqlWhereFilterEndTimeIs = "DATA_TYPE IN ('timeis_start', 'timeis_end') AND END_TIME_UNIX IS NOT NULL"
	} else {
		sqlWhereFilterEndTimeIs = "DATA_TYPE IN ('timeis_start')"
	}

	queryArgsForStart := []any{}
	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	if query.PlayingTime != nil {
		onlyLatestData = true
	}
	queryArgsForPlayingStart := []any{}
	sqlWhereFilterPlayingTimeisStart := ""
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisStart += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	queryArgsForEnd := []any{}
	tableName = sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(t.dbName)
	whereCounter = 0
	// start分岐と同じくquery依存にする(以前はend分岐だけtrue固定で非対称だった)
	onlyLatestData = query.OnlyLatestData
	if query.PlayingTime != nil {
		onlyLatestData = true
	}
	relatedTimeColumnName = "RELATED_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	queryArgsForPlayingEnd := []any{}
	sqlWhereFilterPlayingTimeisEnd := ""
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisEnd += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingEnd = append(queryArgsForPlayingEnd, (query.PlayingTime).Unix())
		queryArgsForPlayingEnd = append(queryArgsForPlayingEnd, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	// 開始の SELECT と終了の SELECT は DATA_TYPE のリテラルが異なるので、UNIONの重複排除は何も取り除かない。
	// 一時Btreeぶんだけ損なので UNION ALL にする。
	sql := fmt.Sprintf("%s WHERE %s %s UNION ALL %s WHERE %s %s AND %s", sqlStartTimeIs, sqlWhereForStart, sqlWhereFilterPlayingTimeisStart, sqlEndTimeIs, sqlWhereForEnd, sqlWhereFilterPlayingTimeisEnd, sqlWhereFilterEndTimeIs)

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at find kyous sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	if gkill_log.TraceSQLEnabled(ctx) {
		slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", sql), "params_start", fmt.Sprintf("%q", fmt.Sprint(queryArgsForStart)), "params_playing_start", fmt.Sprintf("%q", fmt.Sprint(queryArgsForPlayingStart)), "params_end", fmt.Sprintf("%q", fmt.Sprint(queryArgsForEnd)), "params_playing_end", fmt.Sprintf("%q", fmt.Sprint(queryArgsForPlayingEnd)))
	}
	rows, err := stmt.QueryContext(ctx, append(queryArgsForStart, append(queryArgsForPlayingStart, append(queryArgsForEnd, queryArgsForPlayingEnd...)...)...)...)
	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	timeiss := []TimeIs{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			timeis := TimeIs{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			startTimeUnix, endTimeUnix := int64(0), sqllib.NullInt64{}

			err = rows.Scan(
				&timeis.IsDeleted,
				&timeis.ID,
				&timeis.Title,
				&startTimeUnix,
				&endTimeUnix,
				&relatedTimeUnix,
				&createTimeUnix,
				&timeis.CreateApp,
				&timeis.CreateDevice,
				&timeis.CreateUser,
				&updateTimeUnix,
				&timeis.UpdateApp,
				&timeis.UpdateDevice,
				&timeis.UpdateUser,
				&timeis.RepName,
				&timeis.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan timeis: %w", err)
				return nil, err
			}
			interner.internAuditFields(&timeis.CreateApp, &timeis.CreateDevice, &timeis.CreateUser, &timeis.UpdateApp, &timeis.UpdateDevice, &timeis.UpdateUser, &timeis.RepName)

			timeis.CreateTime = time.Unix(createTimeUnix, 0).Local()
			timeis.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			timeis.StartTime = time.Unix(startTimeUnix, 0).Local()
			if endTimeUnix.Valid {
				parsedEndTime := time.Unix(endTimeUnix.Int64, 0).Local()
				timeis.EndTime = &parsedEndTime
			}
			timeiss = append(timeiss, timeis)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return timeiss, nil
}

// overlappingTimeIsSQL は findLatestTimeIsOverlapping の SQL。引数は overlappingTimeIsSQLArgs で作る。
func overlappingTimeIsSQL(dbName string) string {
	tableName := sqlite3impl.QuoteIdent(dbName)
	// 終了済みと未終了を UNION ALL で分けるのは、最近の期間で読む行を END_TIME_UNIX の索引で減らすため。
	// OR で1つにまとめると START_TIME_UNIX の索引が選ばれ、過去のほぼ全部の行を調べる。
	// ORDER BY rowid は、同じ秒のバージョンが2つあるときに、先に表へ入れたほうを残すため（FindTimeIs と同じ選び方）。
	return `
SELECT
  IS_DELETED,
  ID,
  TITLE,
  START_TIME_UNIX,
  END_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  'timeis_start' AS DATA_TYPE
FROM ` + tableName + ` AS OUTER_TABLE
WHERE ID IN (
    SELECT ID FROM ` + tableName + ` WHERE START_TIME_UNIX <= ? AND END_TIME_UNIX >= ?
    UNION ALL
    SELECT ID FROM ` + tableName + ` WHERE START_TIME_UNIX <= ? AND END_TIME_UNIX IS NULL
  )
  AND UPDATE_TIME_UNIX = ( SELECT MAX(UPDATE_TIME_UNIX) FROM ` + tableName + ` AS INNER_TABLE WHERE INNER_TABLE.ID = OUTER_TABLE.ID )
ORDER BY rowid
`
}

func overlappingTimeIsSQLArgs(from time.Time, to time.Time) []any {
	return []any{to.Unix(), from.Unix(), to.Unix()}
}

// findLatestTimeIsOverlapping は timeIsOverlapFinder の実装（仕様は time_is_overlap.go）。
//
// 時刻は秒の切り捨てで入っているので、from と to も秒に切り捨てて比べる。切り捨てどうしの比較は、
// 切り捨てる前の判定で重なるものを必ず含む。
func (t *timeIsRepositoryCachedSQLite3Impl) findLatestTimeIsOverlapping(ctx context.Context, from time.Time, to time.Time) ([]TimeIs, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	sql := overlappingTimeIsSQL(t.dbName)
	queryArgs := overlappingTimeIsSQLArgs(from, to)
	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := t.cachedDB.QueryContext(ctx, sql, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("error at select overlapping timeis from TIMEIS: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	timeiss := []TimeIs{}
	interner := newRowStringInterner()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		timeis := TimeIs{}
		startTimeUnix, endTimeUnix := int64(0), sqllib.NullInt64{}
		createTimeUnix, updateTimeUnix := int64(0), int64(0)
		err = rows.Scan(
			&timeis.IsDeleted,
			&timeis.ID,
			&timeis.Title,
			&startTimeUnix,
			&endTimeUnix,
			&createTimeUnix,
			&timeis.CreateApp,
			&timeis.CreateDevice,
			&timeis.CreateUser,
			&updateTimeUnix,
			&timeis.UpdateApp,
			&timeis.UpdateDevice,
			&timeis.UpdateUser,
			&timeis.RepName,
			&timeis.DataType,
		)
		if err != nil {
			return nil, fmt.Errorf("error at scan overlapping timeis: %w", err)
		}
		interner.internAuditFields(&timeis.CreateApp, &timeis.CreateDevice, &timeis.CreateUser, &timeis.UpdateApp, &timeis.UpdateDevice, &timeis.UpdateUser, &timeis.RepName)

		timeis.StartTime = time.Unix(startTimeUnix, 0).Local()
		if endTimeUnix.Valid {
			endTime := time.Unix(endTimeUnix.Int64, 0).Local()
			timeis.EndTime = &endTime
		}
		timeis.CreateTime = time.Unix(createTimeUnix, 0).Local()
		timeis.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
		timeiss = append(timeiss, timeis)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows: %w", err)
	}
	return timeiss, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetTimeIs(ctx context.Context, id string, updateTime *time.Time) (*TimeIs, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	sql := `
SELECT
  IS_DELETED,
  ID,
  TITLE,
  START_TIME_UNIX,
  END_TIME_UNIX,
  CREATE_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  ? AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
WHERE
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs:            ids,
		OnlyLatestData: updateTime == nil,
		UpdateTime:     updateTime,
	}

	dataType := "timeis"

	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	// GenerateFindSQLCommon は query.OnlyLatestData を読まず、この引数しか見ない（デフォルト false のままだと最も古いバージョンを返す）。
	onlyLatestData := query.OnlyLatestData
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	queryArgsForPlayingStart := []any{}
	sqlWhereFilterPlayingTimeisStart := ""
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	commonWhereSQL = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, commonWhereSQL, &queryArgs)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisStart += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	sql += commonWhereSQL + sqlWhereFilterPlayingTimeisStart
	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get time is histories sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	if gkill_log.TraceSQLEnabled(ctx) {
		slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", sql), "params", fmt.Sprintf("%q", fmt.Sprint(append(queryArgsForPlayingStart, queryArgs...))))
	}
	rows, err := stmt.QueryContext(ctx, append(queryArgsForPlayingStart, queryArgs...)...)

	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	timeiss := []TimeIs{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			timeis := TimeIs{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			startTimeUnix, endTimeUnix := int64(0), sqllib.NullInt64{}

			err = rows.Scan(
				&timeis.IsDeleted,
				&timeis.ID,
				&timeis.Title,
				&startTimeUnix,
				&endTimeUnix,
				&relatedTimeUnix,
				&createTimeUnix,
				&timeis.CreateApp,
				&timeis.CreateDevice,
				&timeis.CreateUser,
				&updateTimeUnix,
				&timeis.UpdateApp,
				&timeis.UpdateDevice,
				&timeis.UpdateUser,
				&timeis.RepName,
				&timeis.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan timeis: %w", err)
				return nil, err
			}

			timeis.CreateTime = time.Unix(createTimeUnix, 0).Local()
			timeis.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			timeis.StartTime = time.Unix(startTimeUnix, 0).Local()
			if endTimeUnix.Valid {
				parsedEndTime := time.Unix(endTimeUnix.Int64, 0).Local()
				timeis.EndTime = &parsedEndTime
			}
			timeiss = append(timeiss, timeis)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(timeiss) == 0 {
		return nil, nil
	}
	// 最新版に絞ってもrepをまたいだ同じバージョンが複数返りうるので、UpdateTimeが最大のものを選ぶ。
	// 格納順の先頭を返すと、どれが返るかがSQLiteの都合で決まってしまう。
	latestTimeIs := slices.MaxFunc(timeiss, func(a TimeIs, b TimeIs) int {
		return a.UpdateTime.Compare(b.UpdateTime)
	})
	return &latestTimeIs, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetTimeIsHistories(ctx context.Context, id string) ([]TimeIs, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	sql := `
SELECT
  IS_DELETED,
  ID,
  TITLE,
  START_TIME_UNIX,
  END_TIME_UNIX,
  CREATE_TIME_UNIX AS RELATED_TIME_UNIX,
  CREATE_TIME_UNIX,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME_UNIX,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  ? AS DATA_TYPE
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
WHERE
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}

	dataType := "timeis"

	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE"}
	ignoreFindWord := false
	appendOrderBy := false
	queryArgsForPlayingStart := []any{}
	sqlWhereFilterPlayingTimeisStart := ""
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	commonWhereSQL = t.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, commonWhereSQL, &queryArgs)
	if query.PlayingTime != nil {
		sqlWhereFilterPlayingTimeisStart += " AND ((? >= START_TIME_UNIX) AND (? <= END_TIME_UNIX OR END_TIME_UNIX IS NULL)) "
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		queryArgsForPlayingStart = append(queryArgsForPlayingStart, (query.PlayingTime).Unix())
		whereCounter++
		whereCounter++
	}

	sql += commonWhereSQL + sqlWhereFilterPlayingTimeisStart
	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get time is histories sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	if gkill_log.TraceSQLEnabled(ctx) {
		slog.Log(ctx, gkill_log.TraceSQL, "sql", "sql", fmt.Sprintf("%q", sql), "params", fmt.Sprintf("%q", fmt.Sprint(append(queryArgsForPlayingStart, queryArgs...))))
	}
	rows, err := stmt.QueryContext(ctx, append(queryArgsForPlayingStart, queryArgs...)...)

	if err != nil {
		err = fmt.Errorf("error at select from TIMEIS: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	timeiss := []TimeIs{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			timeis := TimeIs{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			startTimeUnix, endTimeUnix := int64(0), sqllib.NullInt64{}

			err = rows.Scan(
				&timeis.IsDeleted,
				&timeis.ID,
				&timeis.Title,
				&startTimeUnix,
				&endTimeUnix,
				&relatedTimeUnix,
				&createTimeUnix,
				&timeis.CreateApp,
				&timeis.CreateDevice,
				&timeis.CreateUser,
				&updateTimeUnix,
				&timeis.UpdateApp,
				&timeis.UpdateDevice,
				&timeis.UpdateUser,
				&timeis.RepName,
				&timeis.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan timeis: %w", err)
				return nil, err
			}

			timeis.CreateTime = time.Unix(createTimeUnix, 0).Local()
			timeis.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			timeis.StartTime = time.Unix(startTimeUnix, 0).Local()
			if endTimeUnix.Valid {
				parsedEndTime := time.Unix(endTimeUnix.Int64, 0).Local()
				timeis.EndTime = &parsedEndTime
			}
			timeiss = append(timeiss, timeis)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return timeiss, nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) AddTimeIsInfo(ctx context.Context, timeis TimeIs) error {
	t.m.Lock()
	defer t.m.Unlock()

	var endTimeUnix any
	if timeis.EndTime == nil {
		endTimeUnix = nil
	} else {
		endTimeUnix = timeis.EndTime.Unix()
	}

	queryArgs := []any{
		timeis.IsDeleted,
		timeis.ID,
		timeis.Title,
		timeis.CreateApp,
		timeis.CreateDevice,
		timeis.CreateUser,
		timeis.UpdateApp,
		timeis.UpdateDevice,
		timeis.UpdateUser,
		timeis.RepName,
		timeis.StartTime.Unix(),
		endTimeUnix,
		timeis.CreateTime.Unix(),
		timeis.UpdateTime.Unix(),
	}
	gkill_log.LogSQLParams(ctx, t.addTimeIsInfoSQL, queryArgs)
	_, err := t.addTimeIsInfoStmt.ExecContext(ctx, queryArgs...)

	if err != nil {
		err = fmt.Errorf("error at insert in to timeis %s: %w", timeis.ID, err)
		return err
	}
	t.duringRebuild.add(timeis)
	return nil
}

func (t *timeIsRepositoryCachedSQLite3Impl) UnWrapTyped() ([]TimeIsRepository, error) {
	return t.timeisRep.UnWrapTyped()
}

func (t *timeIsRepositoryCachedSQLite3Impl) UnWrap() ([]Repository, error) {
	return t.timeisRep.UnWrap()
}

func (t *timeIsRepositoryCachedSQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	// rep名は行の REP_NAME 列から読む。GetRepName() の値を埋め込んではいけない
	// （包んでいるのは集約なので "TimeIsReps" という実在しない名前が返る）。ADR-0210。
	sql := `
SELECT IS_DELETED, ID AS TARGET_ID, NULL AS TARGET_ID_IN_DATA,
       REP_NAME AS LATEST_DATA_REPOSITORY_NAME, UPDATE_TIME_UNIX AS DATA_UPDATE_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + ` AS T
WHERE T.UPDATE_TIME_UNIX = (SELECT MAX(UPDATE_TIME_UNIX) FROM ` + sqlite3impl.QuoteIdent(t.dbName) + ` AS INNER_TABLE WHERE INNER_TABLE.ID = T.ID)
`
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	latestDataRepositoryAddresses := []gkill_cache.LatestDataRepositoryAddress{}
	for rows.Next() {
		addr := gkill_cache.LatestDataRepositoryAddress{}
		var isDeletedInt int
		var dataUpdateTimeUnix int64
		var targetIDInData *string
		err := rows.Scan(&isDeletedInt, &addr.TargetID, &targetIDInData, &addr.LatestDataRepositoryName, &dataUpdateTimeUnix)
		if err != nil {
			return nil, err
		}
		addr.IsDeleted = isDeletedInt != 0
		addr.DataUpdateTime = time.Unix(dataUpdateTimeUnix, 0)
		if targetIDInData != nil {
			addr.TargetID = *targetIDInData
		}
		latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, addr)
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return latestDataRepositoryAddresses, nil
}

// wordSearchFTSSource は、ワード検索の索引を作るためのキャッシュの DB・表・ロック・対象列を返す（word_search_fts_attach.go）。
func (t *timeIsRepositoryCachedSQLite3Impl) wordSearchFTSSource() (*sqllib.DB, string, *sync.RWMutex, []string) {
	return t.cachedDB, t.dbName, t.m, []string{"TITLE"}
}

// setWordSearchFTS は、ワード検索の索引を付ける。
func (t *timeIsRepositoryCachedSQLite3Impl) setWordSearchFTS(f *wordSearchFTS) {
	t.m.Lock()
	defer t.m.Unlock()
	t.wordFTS = f
}
