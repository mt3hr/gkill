package reps

import (
	"context"
	"fmt"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	sqllib "database/sql"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

type miRepositoryCachedSQLite3Impl struct {
	// cacheRebuildCounter は中身を入れ直した回数を数える（latest_data_address_collection.go）
	cacheRebuildCounter

	dbName            string
	miRep             MiRepository
	cachedDB          *sqllib.DB
	m                 *sync.RWMutex
	addMiInfoSQL      string
	addMiInfoStmt     *sqllib.Stmt
	getBoardNamesSQL  string
	getBoardNamesStmt *sqllib.Stmt
	// wordFTS はワード検索の候補を絞る索引（無ければ nil。word_search_fts.go）
	wordFTS *wordSearchFTS
	// duringRebuild は作り直しているあいだに足された行を覚える（write_through_during_rebuild.go）
	duringRebuild writeThroughDuringRebuild[Mi]
}

func NewMiRepositoryCachedSQLite3Impl(ctx context.Context, miRep MiRepository, cacheDB *sqllib.DB, m *sync.RWMutex, dbName string) (MiRepository, error) {
	if m == nil {
		m = &sync.RWMutex{}
	}
	var err error

	sql := `
CREATE TABLE IF NOT EXISTS ` + sqlite3impl.QuoteIdent(dbName) + ` (
  IS_DELETED NOT NULL,
  ID NOT NULL,
  TITLE NOT NULL,
  IS_CHECKED NOT NULL,
  BOARD_NAME NOT NULL,
  CREATE_APP NOT NULL,
  CREATE_USER NOT NULL,
  CREATE_DEVICE NOT NULL,
  UPDATE_APP NOT NULL,
  UPDATE_DEVICE NOT NULL,
  UPDATE_USER NOT NULL,
  REP_NAME NOT NULL,
  LIMIT_TIME_UNIX,
  ESTIMATE_START_TIME_UNIX,
  ESTIMATE_END_TIME_UNIX,
  CREATE_TIME_UNIX NOT NULL,
  UPDATE_TIME_UNIX NOT NULL
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := cacheDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create MI table statement %s: %w", dbName, err)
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
		err = fmt.Errorf("error at create MI table to %s: %w", dbName, err)
		return nil, err
	}

	indexUnixSQL := `CREATE INDEX IF NOT EXISTS ` + sqlite3impl.QuoteIdent("INDEX_"+dbName+"_UNIX") + ` ON ` + sqlite3impl.QuoteIdent(dbName) + `(ID, UPDATE_TIME_UNIX);`
	gkill_log.LogSQL(ctx, indexUnixSQL)
	indexUnixStmt, err := cacheDB.PrepareContext(ctx, indexUnixSQL)
	if err != nil {
		err = fmt.Errorf("error at create mi index unix statement %s: %w", dbName, err)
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
		err = fmt.Errorf("error at create mi index unix to %s: %w", dbName, err)
		return nil, err
	}

	// 既存索引は先頭が ID なので時刻範囲にも ORDER BY にも使えない。
	// MIは種類ごとに別の時刻列で絞るので、使う列すべてに索引を付ける。
	// (他のcached repは EnsureUnixColumnIndex を呼んでいるのに MI だけ抜けていた)
	if err := sqlite3impl.EnsureUnixColumnIndex(ctx, cacheDB, dbName,
		"CREATE_TIME_UNIX", "LIMIT_TIME_UNIX", "ESTIMATE_START_TIME_UNIX", "ESTIMATE_END_TIME_UNIX"); err != nil {
		return nil, err
	}

	// miボードの絞り込みで使う
	boardNameIndexSQL := `CREATE INDEX IF NOT EXISTS ` +
		sqlite3impl.QuoteIdent("INDEX_"+dbName+"_BOARD_NAME") +
		` ON ` + sqlite3impl.QuoteIdent(dbName) + ` (BOARD_NAME);`
	gkill_log.LogSQL(ctx, boardNameIndexSQL)
	if _, err := cacheDB.ExecContext(ctx, boardNameIndexSQL); err != nil {
		err = fmt.Errorf("error at create mi board name index to %s: %w", dbName, err)
		return nil, err
	}

	addMiInfoSQL := `
INSERT INTO ` + sqlite3impl.QuoteIdent(dbName) + ` (
  IS_DELETED,
  ID,
  TITLE,
  IS_CHECKED,
  BOARD_NAME,
  CREATE_APP,
  CREATE_USER,
  CREATE_DEVICE,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  LIMIT_TIME_UNIX,
  ESTIMATE_START_TIME_UNIX,
  ESTIMATE_END_TIME_UNIX,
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
  ?,
  ?,
  ?,
  ?
)`
	gkill_log.LogSQL(ctx, addMiInfoSQL)
	addMiInfoStmt, err := cacheDB.PrepareContext(ctx, addMiInfoSQL)
	if err != nil {
		err = fmt.Errorf("error at add mi info sql: %w", err)
		return nil, err
	}

	// ボード名は「最新版かつ未削除」のレコードからだけ集める。
	// 削除済みを含めると、タスクを全部消したボードがボード一覧に残り続ける
	getBoardNamesSQL := `
SELECT
  DISTINCT BOARD_NAME
FROM ` + sqlite3impl.QuoteIdent(dbName) + `
` + fmt.Sprintf(" WHERE IS_DELETED = 0 AND UPDATE_TIME_UNIX = ( SELECT MAX(UPDATE_TIME_UNIX) FROM %s AS INNER_TABLE WHERE ID = %s.ID )", sqlite3impl.QuoteIdent(dbName), sqlite3impl.QuoteIdent(dbName)) + " GROUP BY BOARD_NAME"
	gkill_log.LogSQL(ctx, getBoardNamesSQL)
	getBoardNamesStmt, err := cacheDB.PrepareContext(ctx, getBoardNamesSQL)
	if err != nil {
		err = fmt.Errorf("error at get board names sql: %w", err)
		return nil, err
	}

	return &miRepositoryCachedSQLite3Impl{
		dbName:            dbName,
		miRep:             miRep,
		cachedDB:          cacheDB,
		m:                 m,
		addMiInfoSQL:      addMiInfoSQL,
		addMiInfoStmt:     addMiInfoStmt,
		getBoardNamesSQL:  getBoardNamesSQL,
		getBoardNamesStmt: getBoardNamesStmt,
	}, nil
}
func (m *miRepositoryCachedSQLite3Impl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	var err error
	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	m.m.RLock()
	defer m.m.RUnlock()

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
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
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  UPDATE_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  LIMIT_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_START_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_END_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	// 他の4分岐・非cached実装と同じく大文字小文字を無視する(以前はcreate分岐だけfalseだった)
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	relatedTimeColumnName = "RELATED_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	// ここは UNION のままにすること。
	// 種類ごとに DATA_TYPE のリテラルが違うので「別の SELECT どうしの重複は無い」のは正しいが、
	// **1つの SELECT の中で**同じ種類が複数行になることが実際にある。キャッシュ表の最新版判定は
	// UPDATE_TIME_UNIX(秒)なので、同じ秒に複数のバージョンがあると全部が最新版と判定されるため。
	// UNION ALL にすると cached だけ行数が増え、mi_find_kyous_parity_test.go が失敗する。
	sql := fmt.Sprintf("%s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s",
		sqlCreateMi, sqlWhereForCreate,
		sqlCheckMi, sqlWhereForCheck,
		sqlLimitMi, sqlWhereForLimit,
		sqlStartMi, sqlWhereForStart,
		sqlEndMi, sqlWhereForEnd)
	queryArgs := []any{}
	queryArgs = append(queryArgs, queryArgsForCreate...)
	queryArgs = append(queryArgs, queryArgsForCheck...)
	queryArgs = append(queryArgs, queryArgsForLimit...)
	queryArgs = append(queryArgs, queryArgsForStart...)
	queryArgs = append(queryArgs, queryArgsForEnd...)

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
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
				err = fmt.Errorf("error at scan mi: %w", err)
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

func (m *miRepositoryCachedSQLite3Impl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var err error

	query := &find.FindQuery{
		IDs:             []string{id},
		IncludeCreateMi: true,
		IncludeStartMi:  true,
		IncludeCheckMi:  true,
		OnlyLatestData:  updateTime == nil,
		UpdateTime:      updateTime,
	}

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	m.m.RLock()
	defer m.m.RUnlock()

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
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
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  UPDATE_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  LIMIT_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_START_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_END_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	// 他の4分岐・非cached実装と同じく大文字小文字を無視する(以前はcreate分岐だけfalseだった)
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	relatedTimeColumnName = "RELATED_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	sql := fmt.Sprintf("%s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s",
		sqlCreateMi, sqlWhereForCreate,
		sqlCheckMi, sqlWhereForCheck,
		sqlLimitMi, sqlWhereForLimit,
		sqlStartMi, sqlWhereForStart,
		sqlEndMi, sqlWhereForEnd)
	queryArgs := []any{}
	queryArgs = append(queryArgs, queryArgsForCreate...)
	queryArgs = append(queryArgs, queryArgsForCheck...)
	queryArgs = append(queryArgs, queryArgsForLimit...)
	queryArgs = append(queryArgs, queryArgsForStart...)
	queryArgs = append(queryArgs, queryArgsForEnd...)

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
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
				err = fmt.Errorf("error at scan mi: %w", err)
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
		if c := a.UpdateTime.Compare(b.UpdateTime); c != 0 {
			return c
		}
		// 5種類は同着なので、どの種類を返すかを UNION の出力順に決めさせない
		return compareMiProjectionPreference(a.DataType, b.DataType)
	})
	return &latestKyou, nil
}

func (m *miRepositoryCachedSQLite3Impl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	var err error

	query := &find.FindQuery{
		IDs:             []string{id},
		IncludeCreateMi: true,
		IncludeStartMi:  true,
		IncludeCheckMi:  true,
	}

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	m.m.RLock()
	defer m.m.RUnlock()

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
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
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  UPDATE_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  LIMIT_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_START_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  ESTIMATE_END_TIME_UNIX AS RELATED_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	// 他の4分岐・非cached実装と同じく大文字小文字を無視する(以前はcreate分岐だけfalseだった)
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	relatedTimeColumnName = "RELATED_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	sql := fmt.Sprintf("%s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s UNION %s WHERE %s",
		sqlCreateMi, sqlWhereForCreate,
		sqlCheckMi, sqlWhereForCheck,
		sqlLimitMi, sqlWhereForLimit,
		sqlStartMi, sqlWhereForStart,
		sqlEndMi, sqlWhereForEnd)
	queryArgs := []any{}
	queryArgs = append(queryArgs, queryArgsForCreate...)
	queryArgs = append(queryArgs, queryArgsForCheck...)
	queryArgs = append(queryArgs, queryArgsForLimit...)
	queryArgs = append(queryArgs, queryArgsForStart...)
	queryArgs = append(queryArgs, queryArgsForEnd...)

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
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
				err = fmt.Errorf("error at scan mi: %w", err)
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

func (m *miRepositoryCachedSQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	return m.miRep.GetPath(ctx, id)
}

func (m *miRepositoryCachedSQLite3Impl) UpdateCache(ctx context.Context) error {

	err := m.miRep.UpdateCache(ctx)
	if err != nil {
		return fmt.Errorf("error at update underlying mi rep cache: %w", err)
	}

	// 下層リポジトリに変更がなければフルリビルドをスキップ
	if !m.miRep.LastUpdateCacheChanged() {
		return nil
	}

	// ここから入れ直しが終わるまでに保存された記録は、下で読む行に入らないことがあるので覚えておく
	defer m.duringRebuild.begin()()

	query := &find.FindQuery{
		UpdateCache:     false,
		OnlyLatestData:  false,
		IncludeCreateMi: true,
		IncludeCheckMi:  true,
		IncludeLimitMi:  true,
		IncludeStartMi:  true,
		IncludeEndMi:    true,
	}

	allMis, err := m.miRep.FindMi(ctx, query)
	if err != nil {
		err = fmt.Errorf("error at get all mis at update cache: %w", err)
		return err
	}

	m.m.Lock()
	defer m.m.Unlock()

	allMis = m.duringRebuild.merge(allMis, func(mi Mi) (string, time.Time) { return mi.ID, mi.UpdateTime })

	tx, err := m.cachedDB.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin transaction for add mi: %w", err)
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

	sql := `DELETE FROM ` + sqlite3impl.QuoteIdent(m.dbName)
	stmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create MI table statement %s: %w", "memory", err)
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
		err = fmt.Errorf("error at delete MI table: %w", err)
		return err
	}

	sql = `
INSERT INTO ` + sqlite3impl.QuoteIdent(m.dbName) + ` (
  IS_DELETED,
  ID,
  TITLE,
  IS_CHECKED,
  BOARD_NAME,
  CREATE_APP,
  CREATE_USER,
  CREATE_DEVICE,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  LIMIT_TIME_UNIX,
  ESTIMATE_START_TIME_UNIX,
  ESTIMATE_END_TIME_UNIX,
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
  ?,
  ?,
  ?,
  ?
)`

	gkill_log.LogSQL(ctx, sql)
	insertStmt, err := tx.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add mi sql: %w", err)
		return err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, mi := range allMis {
		select {
		case <-ctx.Done():
			err = ctx.Err()
			return err
		default:
		}
		err = func() error {
			var limitTimeUnix any
			if mi.LimitTime == nil {
				limitTimeUnix = nil
			} else {
				limitTimeUnix = mi.LimitTime.Unix()
			}
			var startTimeUnix any
			if mi.EstimateStartTime == nil {
				startTimeUnix = nil
			} else {
				startTimeUnix = mi.EstimateStartTime.Unix()
			}
			var endTimeUnix any
			if mi.EstimateEndTime == nil {
				endTimeUnix = nil
			} else {
				endTimeUnix = mi.EstimateEndTime.Unix()
			}

			queryArgs := []any{
				mi.IsDeleted,
				mi.ID,
				mi.Title,
				mi.IsChecked,
				mi.BoardName,
				mi.CreateApp,
				mi.CreateUser,
				mi.CreateDevice,
				mi.UpdateApp,
				mi.UpdateDevice,
				mi.UpdateUser,
				mi.RepName,
				limitTimeUnix,
				startTimeUnix,
				endTimeUnix,
				mi.CreateTime.Unix(),
				mi.UpdateTime.Unix(),
			}
			gkill_log.LogSQLParams(ctx, sql, queryArgs)
			_, err = insertStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at insert in to mi %s: %w", mi.ID, err)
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
		err = fmt.Errorf("error at commit transaction for add mis: %w", err)
		return err
	}
	isCommitted = true
	// 表を入れ直したので rowid が変わった。ワード検索の索引を作り直す（書き込みロックを持ったまま呼ぶ）
	m.wordFTS.invalidate()
	// ここまで来て初めて「取り込み済み」とみなす。
	// 途中で失敗した場合は基準を進めないので、次回も再構築される。
	m.countCacheRebuild()
	commitCacheRebuildIfSupported(m.miRep)
	return nil
}

func (m *miRepositoryCachedSQLite3Impl) LastUpdateCacheChanged() bool {
	return true
}

func (m *miRepositoryCachedSQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	return m.miRep.GetRepName(ctx)
}

func (m *miRepositoryCachedSQLite3Impl) Close(ctx context.Context) error {
	m.m.Lock()
	defer m.m.Unlock()
	if m.addMiInfoStmt != nil {
		m.addMiInfoStmt.Close()
	}
	if m.getBoardNamesStmt != nil {
		m.getBoardNamesStmt.Close()
	}
	err := m.miRep.Close(ctx)
	if err != nil {
		return err
	}
	if gkill_options.CacheMiReps == nil || !*gkill_options.CacheMiReps {
		err = m.cachedDB.Close()
		if err != nil {
			return err
		}
	} else {
		_, err = m.cachedDB.ExecContext(ctx, "DROP TABLE IF EXISTS "+sqlite3impl.QuoteIdent(m.dbName))
		if err != nil {
			return err
		}
	}
	return nil
}

func (m *miRepositoryCachedSQLite3Impl) FindMi(ctx context.Context, query *find.FindQuery) ([]Mi, error) {
	var err error
	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	m.m.RLock()
	defer m.m.RUnlock()

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	// 他の4分岐・非cached実装と同じく大文字小文字を無視する(以前はcreate分岐だけfalseだった)
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	relatedTimeColumnName = "UPDATE_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true

	onlyLatestData = query.OnlyLatestData
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	sqlSegments := []string{}
	queryArgs := []any{}
	if query.IncludeCreateMi {
		sqlSegments = append(sqlSegments, sqlCreateMi+" WHERE "+sqlWhereForCreate)
		queryArgs = append(queryArgs, queryArgsForCreate...)
	}
	if query.IncludeCheckMi {
		sqlSegments = append(sqlSegments, sqlCheckMi+" WHERE "+sqlWhereForCheck)
		queryArgs = append(queryArgs, queryArgsForCheck...)
	}
	if query.IncludeLimitMi {
		sqlSegments = append(sqlSegments, sqlLimitMi+" WHERE "+sqlWhereForLimit)
		queryArgs = append(queryArgs, queryArgsForLimit...)
	}
	if query.IncludeStartMi {
		sqlSegments = append(sqlSegments, sqlStartMi+" WHERE "+sqlWhereForStart)
		queryArgs = append(queryArgs, queryArgsForStart...)
	}
	if query.IncludeEndMi {
		sqlSegments = append(sqlSegments, sqlEndMi+" WHERE "+sqlWhereForEnd)
		queryArgs = append(queryArgs, queryArgsForEnd...)
	}
	if len(sqlSegments) == 0 {
		return []Mi{}, nil
	}
	// ここは UNION のままにすること。
	// 種類ごとに DATA_TYPE のリテラルが違うので「別の SELECT どうしの重複は無い」のは正しいが、
	// **1つの SELECT の中で**同じ種類が複数行になることが実際にある。キャッシュ表の最新版判定は
	// UPDATE_TIME_UNIX(秒)なので、同じ秒に複数のバージョンがあると全部が最新版と判定されるため。
	// UNION ALL にすると cached だけ行数が増え、mi_find_kyous_parity_test.go が失敗する。
	sql := strings.Join(sqlSegments, " UNION ")

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	mis := []Mi{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			mi := Mi{}
			createTimeUnix, updateTimeUnix := int64(0), int64(0)
			limitTime, estimateStartTime, estimateEndTime := sqllib.NullInt64{}, sqllib.NullInt64{}, sqllib.NullInt64{}

			err = rows.Scan(
				&mi.IsDeleted,
				&mi.ID,
				&mi.Title,
				&mi.IsChecked,
				&mi.BoardName,
				&limitTime,
				&estimateStartTime,
				&estimateEndTime,
				&createTimeUnix,
				&mi.CreateApp,
				&mi.CreateDevice,
				&mi.CreateUser,
				&updateTimeUnix,
				&mi.UpdateApp,
				&mi.UpdateDevice,
				&mi.UpdateUser,
				&mi.RepName,
				&mi.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan mi: %w", err)
				return nil, err
			}
			interner.internAuditFields(&mi.CreateApp, &mi.CreateDevice, &mi.CreateUser, &mi.UpdateApp, &mi.UpdateDevice, &mi.UpdateUser, &mi.RepName)

			mi.CreateTime = time.Unix(createTimeUnix, 0).Local()
			mi.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			if limitTime.Valid {
				parsedLimitTime := time.Unix(limitTime.Int64, 0)
				mi.LimitTime = &parsedLimitTime
			}
			if estimateStartTime.Valid {
				parsedEstimateStartTime := time.Unix(estimateStartTime.Int64, 0).Local()
				mi.EstimateStartTime = &parsedEstimateStartTime
			}
			if estimateEndTime.Valid {
				parsedEstimateEndTime := time.Unix(estimateEndTime.Int64, 0).Local()
				mi.EstimateEndTime = &parsedEstimateEndTime
			}
			mis = append(mis, mi)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return mis, nil
}

func (m *miRepositoryCachedSQLite3Impl) GetMi(ctx context.Context, id string, updateTime *time.Time) (*Mi, error) {
	m.m.RLock()
	defer m.m.RUnlock()
	var err error

	query := &find.FindQuery{
		IDs:             []string{id},
		IncludeCreateMi: true,
		IncludeStartMi:  true,
		IncludeCheckMi:  true,
		OnlyLatestData:  updateTime == nil,
		UpdateTime:      updateTime,
	}

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	// GenerateFindSQLCommon は query.OnlyLatestData を読まず、この引数しか見ない（デフォルト false のままだと最も古いバージョンを返す）。
	onlyLatestData := query.OnlyLatestData
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := false
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	onlyLatestData = query.OnlyLatestData
	relatedTimeColumnName = "CREATE_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	onlyLatestData = query.OnlyLatestData
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	onlyLatestData = query.OnlyLatestData
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	onlyLatestData = query.OnlyLatestData
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	sqlSegments := []string{}
	queryArgs := []any{}
	if query.IncludeCreateMi {
		sqlSegments = append(sqlSegments, sqlCreateMi+" WHERE "+sqlWhereForCreate)
		queryArgs = append(queryArgs, queryArgsForCreate...)
	}
	if query.IncludeCheckMi {
		sqlSegments = append(sqlSegments, sqlCheckMi+" WHERE "+sqlWhereForCheck)
		queryArgs = append(queryArgs, queryArgsForCheck...)
	}
	if query.IncludeLimitMi {
		sqlSegments = append(sqlSegments, sqlLimitMi+" WHERE "+sqlWhereForLimit)
		queryArgs = append(queryArgs, queryArgsForLimit...)
	}
	if query.IncludeStartMi {
		sqlSegments = append(sqlSegments, sqlStartMi+" WHERE "+sqlWhereForStart)
		queryArgs = append(queryArgs, queryArgsForStart...)
	}
	if query.IncludeEndMi {
		sqlSegments = append(sqlSegments, sqlEndMi+" WHERE "+sqlWhereForEnd)
		queryArgs = append(queryArgs, queryArgsForEnd...)
	}
	if len(sqlSegments) == 0 {
		return nil, nil
	}
	sql := strings.Join(sqlSegments, " UNION ")

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	mis := []Mi{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			mi := Mi{}
			createTimeUnix, updateTimeUnix := int64(0), int64(0)
			limitTime, estimateStartTime, estimateEndTime := sqllib.NullInt64{}, sqllib.NullInt64{}, sqllib.NullInt64{}

			err = rows.Scan(
				&mi.IsDeleted,
				&mi.ID,
				&mi.Title,
				&mi.IsChecked,
				&mi.BoardName,
				&limitTime,
				&estimateStartTime,
				&estimateEndTime,
				&createTimeUnix,
				&mi.CreateApp,
				&mi.CreateDevice,
				&mi.CreateUser,
				&updateTimeUnix,
				&mi.UpdateApp,
				&mi.UpdateDevice,
				&mi.UpdateUser,
				&mi.RepName,
				&mi.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan mi: %w", err)
				return nil, err
			}

			mi.CreateTime = time.Unix(createTimeUnix, 0).Local()
			mi.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			if limitTime.Valid {
				parsedLimitTime := time.Unix(limitTime.Int64, 0)
				mi.LimitTime = &parsedLimitTime
			}
			if estimateStartTime.Valid {
				parsedEstimateStartTime := time.Unix(estimateStartTime.Int64, 0).Local()
				mi.EstimateStartTime = &parsedEstimateStartTime
			}
			if estimateEndTime.Valid {
				parsedEstimateEndTime := time.Unix(estimateEndTime.Int64, 0).Local()
				mi.EstimateEndTime = &parsedEstimateEndTime
			}
			mis = append(mis, mi)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(mis) == 0 {
		return nil, nil
	}
	// 最新版に絞ってもrepをまたいだ同じバージョンが複数返りうるので、UpdateTimeが最大のものを選ぶ。
	// 格納順の先頭を返すと、どれが返るかがSQLiteの都合で決まってしまう。
	latestMi := slices.MaxFunc(mis, func(a Mi, b Mi) int {
		if c := a.UpdateTime.Compare(b.UpdateTime); c != 0 {
			return c
		}
		// 5種類は同着なので、どの種類を返すかを UNION の出力順に決めさせない
		return compareMiProjectionPreference(a.DataType, b.DataType)
	})
	return &latestMi, nil

}

func (m *miRepositoryCachedSQLite3Impl) GetMiHistories(ctx context.Context, id string) ([]Mi, error) {
	m.m.RLock()
	defer m.m.RUnlock()
	var err error

	query := &find.FindQuery{
		IDs:             []string{id},
		IncludeCreateMi: true,
		IncludeStartMi:  true,
		IncludeCheckMi:  true,
		OnlyLatestData:  false,
	}

	sqlCreateMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_create' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlCheckMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_check' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlLimitMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_limit' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`
	sqlStartMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_start' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	sqlEndMi := `
		SELECT
		  IS_DELETED,
		  ID,
		  TITLE,
  	      IS_CHECKED,
          BOARD_NAME,
          LIMIT_TIME_UNIX,
          ESTIMATE_START_TIME_UNIX,
          ESTIMATE_END_TIME_UNIX,
		  CREATE_TIME_UNIX,
		  CREATE_APP,
		  CREATE_DEVICE,
		  CREATE_USER,
		  UPDATE_TIME_UNIX,
		  UPDATE_APP,
		  UPDATE_DEVICE,
		  UPDATE_USER,
		  REP_NAME,
		  'mi_end' AS DATA_TYPE
		FROM ` + sqlite3impl.QuoteIdent(m.dbName) + `
		`

	tableName := sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCreate := []any{}
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "CREATE_TIME_UNIX"
	findWordTargetColumns := []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := false
	sqlWhereForCreate, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCreate)
	if err != nil {
		return nil, err
	}
	sqlWhereForCreate = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCreate, &queryArgsForCreate)
	sqlWhereForCreate = "CREATE_TIME_UNIX IS NOT NULL AND " + sqlWhereForCreate
	if query.MiBoardName != nil {
		sqlWhereForCreate += " AND "
		sqlWhereForCreate += " BOARD_NAME = ? "
		queryArgsForCreate = append(queryArgsForCreate, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForCheck := []any{}
	whereCounter = 0
	onlyLatestData = false
	relatedTimeColumnName = "CREATE_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForCheck, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForCheck)
	if err != nil {
		return nil, err
	}
	sqlWhereForCheck = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForCheck, &queryArgsForCheck)
	sqlWhereForCheck = " IS_CHECKED IS NOT NULL AND " + sqlWhereForCheck
	if query.MiBoardName != nil {
		sqlWhereForCheck += " AND "
		sqlWhereForCheck += " BOARD_NAME = ? "
		queryArgsForCheck = append(queryArgsForCheck, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForLimit := []any{}
	whereCounter = 0
	onlyLatestData = false
	relatedTimeColumnName = "LIMIT_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForLimit, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForLimit)
	if err != nil {
		return nil, err
	}
	sqlWhereForLimit = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForLimit, &queryArgsForLimit)
	sqlWhereForLimit = "LIMIT_TIME_UNIX IS NOT NULL AND " + sqlWhereForLimit
	if query.MiBoardName != nil {
		sqlWhereForLimit += " AND "
		sqlWhereForLimit += " BOARD_NAME = ? "
		queryArgsForLimit = append(queryArgsForLimit, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForStart := []any{}
	whereCounter = 0
	onlyLatestData = false
	relatedTimeColumnName = "ESTIMATE_START_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForStart, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForStart)
	if err != nil {
		return nil, err
	}
	sqlWhereForStart = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForStart, &queryArgsForStart)
	sqlWhereForStart = "ESTIMATE_START_TIME_UNIX IS NOT NULL AND " + sqlWhereForStart
	if query.MiBoardName != nil {
		sqlWhereForStart += " AND "
		sqlWhereForStart += " BOARD_NAME = ? "
		queryArgsForStart = append(queryArgsForStart, *query.MiBoardName)
	}

	tableName = sqlite3impl.QuoteIdent(m.dbName)
	tableNameAlias = sqlite3impl.QuoteIdent(m.dbName)
	queryArgsForEnd := []any{}
	whereCounter = 0
	onlyLatestData = false
	relatedTimeColumnName = "ESTIMATE_END_TIME_UNIX"
	findWordTargetColumns = []string{"TITLE", "BOARD_NAME"}
	ignoreFindWord = false
	appendOrderBy = false
	findWordUseLike = true
	ignoreCase = true
	sqlWhereForEnd, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgsForEnd)
	if err != nil {
		return nil, err
	}
	sqlWhereForEnd = m.wordFTS.whereWithCandidates(ctx, query, tableNameAlias, findWordTargetColumns, findWordUseLike, ignoreFindWord, sqlWhereForEnd, &queryArgsForEnd)
	sqlWhereForEnd = "ESTIMATE_END_TIME_UNIX IS NOT NULL AND " + sqlWhereForEnd
	if query.MiBoardName != nil {
		sqlWhereForEnd += " AND "
		sqlWhereForEnd += " BOARD_NAME = ? "
		queryArgsForEnd = append(queryArgsForEnd, *query.MiBoardName)
	}

	sqlSegments := []string{}
	queryArgs := []any{}
	if query.IncludeCreateMi {
		sqlSegments = append(sqlSegments, sqlCreateMi+" WHERE "+sqlWhereForCreate)
		queryArgs = append(queryArgs, queryArgsForCreate...)
	}
	if query.IncludeCheckMi {
		sqlSegments = append(sqlSegments, sqlCheckMi+" WHERE "+sqlWhereForCheck)
		queryArgs = append(queryArgs, queryArgsForCheck...)
	}
	if query.IncludeLimitMi {
		sqlSegments = append(sqlSegments, sqlLimitMi+" WHERE "+sqlWhereForLimit)
		queryArgs = append(queryArgs, queryArgsForLimit...)
	}
	if query.IncludeStartMi {
		sqlSegments = append(sqlSegments, sqlStartMi+" WHERE "+sqlWhereForStart)
		queryArgs = append(queryArgs, queryArgsForStart...)
	}
	if query.IncludeEndMi {
		sqlSegments = append(sqlSegments, sqlEndMi+" WHERE "+sqlWhereForEnd)
		queryArgs = append(queryArgs, queryArgsForEnd...)
	}
	if len(sqlSegments) == 0 {
		return []Mi{}, nil
	}
	sql := strings.Join(sqlSegments, " UNION ")

	gkill_log.LogSQL(ctx, sql)
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find kyous sql: %w", err)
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
		err = fmt.Errorf("error at select from MI: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	mis := []Mi{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			mi := Mi{}
			createTimeUnix, updateTimeUnix := int64(0), int64(0)
			limitTime, estimateStartTime, estimateEndTime := sqllib.NullInt64{}, sqllib.NullInt64{}, sqllib.NullInt64{}

			err = rows.Scan(
				&mi.IsDeleted,
				&mi.ID,
				&mi.Title,
				&mi.IsChecked,
				&mi.BoardName,
				&limitTime,
				&estimateStartTime,
				&estimateEndTime,
				&createTimeUnix,
				&mi.CreateApp,
				&mi.CreateDevice,
				&mi.CreateUser,
				&updateTimeUnix,
				&mi.UpdateApp,
				&mi.UpdateDevice,
				&mi.UpdateUser,
				&mi.RepName,
				&mi.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan mi: %w", err)
				return nil, err
			}

			mi.CreateTime = time.Unix(createTimeUnix, 0).Local()
			mi.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			if limitTime.Valid {
				parsedLimitTime := time.Unix(limitTime.Int64, 0)
				mi.LimitTime = &parsedLimitTime
			}
			if estimateStartTime.Valid {
				parsedEstimateStartTime := time.Unix(estimateStartTime.Int64, 0).Local()
				mi.EstimateStartTime = &parsedEstimateStartTime
			}
			if estimateEndTime.Valid {
				parsedEstimateEndTime := time.Unix(estimateEndTime.Int64, 0).Local()
				mi.EstimateEndTime = &parsedEstimateEndTime
			}
			mis = append(mis, mi)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return mis, nil

}

func (m *miRepositoryCachedSQLite3Impl) AddMiInfo(ctx context.Context, mi Mi) error {
	m.m.Lock()
	defer m.m.Unlock()

	var limitTimeUnix any
	if mi.LimitTime == nil {
		limitTimeUnix = nil
	} else {
		limitTimeUnix = mi.LimitTime.Unix()
	}
	var startTimeUnix any
	if mi.EstimateStartTime == nil {
		startTimeUnix = nil
	} else {
		startTimeUnix = mi.EstimateStartTime.Unix()
	}
	var endTimeUnix any
	if mi.EstimateEndTime == nil {
		endTimeUnix = nil
	} else {
		endTimeUnix = mi.EstimateEndTime.Unix()
	}

	queryArgs := []any{
		mi.IsDeleted,
		mi.ID,
		mi.Title,
		mi.IsChecked,
		mi.BoardName,
		mi.CreateApp,
		mi.CreateUser,
		mi.CreateDevice,
		mi.UpdateApp,
		mi.UpdateDevice,
		mi.UpdateUser,
		mi.RepName,
		limitTimeUnix,
		startTimeUnix,
		endTimeUnix,
		mi.CreateTime.Unix(),
		mi.UpdateTime.Unix(),
	}
	gkill_log.LogSQLParams(ctx, m.addMiInfoSQL, queryArgs)
	_, err := m.addMiInfoStmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at insert in to mi %s: %w", mi.ID, err)
		return err
	}
	m.duringRebuild.add(mi)
	return nil
}

func (m *miRepositoryCachedSQLite3Impl) GetBoardNames(ctx context.Context) ([]string, error) {
	m.m.RLock()
	defer m.m.RUnlock()
	var err error

	gkill_log.LogSQL(ctx, m.getBoardNamesSQL)
	rows, err := m.getBoardNamesStmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at select board names from MI: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	boardNamesMap := map[string]struct{}{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			boardName := ""
			err = rows.Scan(
				&boardName,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get board names: %w", err)
				return nil, err
			}

			boardNamesMap[boardName] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	boardNames := []string{}
	for boardName := range boardNamesMap {
		boardNames = append(boardNames, boardName)
	}
	return boardNames, nil
}

func (m *miRepositoryCachedSQLite3Impl) UnWrapTyped() ([]MiRepository, error) {
	return m.miRep.UnWrapTyped()
}

func (m *miRepositoryCachedSQLite3Impl) UnWrap() ([]Repository, error) {
	return m.miRep.UnWrap()
}

func (m *miRepositoryCachedSQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	// rep名は行の REP_NAME 列から読む。GetRepName() の値を埋め込んではいけない
	// （包んでいるのは集約なので "MiReps" という実在しない名前が返る）。ADR-0210。
	sql := `
SELECT IS_DELETED, ID AS TARGET_ID, NULL AS TARGET_ID_IN_DATA,
       REP_NAME AS LATEST_DATA_REPOSITORY_NAME, UPDATE_TIME_UNIX AS DATA_UPDATE_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(m.dbName) + ` AS T
WHERE T.UPDATE_TIME_UNIX = (SELECT MAX(UPDATE_TIME_UNIX) FROM ` + sqlite3impl.QuoteIdent(m.dbName) + ` AS INNER_TABLE WHERE INNER_TABLE.ID = T.ID)
`
	stmt, err := m.cachedDB.PrepareContext(ctx, sql)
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
func (m *miRepositoryCachedSQLite3Impl) wordSearchFTSSource() (*sqllib.DB, string, *sync.RWMutex, []string) {
	return m.cachedDB, m.dbName, m.m, []string{"TITLE", "BOARD_NAME"}
}

// setWordSearchFTS は、ワード検索の索引を付ける。
func (m *miRepositoryCachedSQLite3Impl) setWordSearchFTS(f *wordSearchFTS) {
	m.m.Lock()
	defer m.m.Unlock()
	m.wordFTS = f
}
