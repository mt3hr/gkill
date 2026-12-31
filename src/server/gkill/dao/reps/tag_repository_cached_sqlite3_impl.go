package reps

import (
	"context"
	sqllib "database/sql"
	"fmt"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

type tagRepositoryCachedSQLite3Impl struct {
	tagRep                TagRepository
	cachedDB              *sqllib.DB
	dbName                string
	getTagsByTargetIDSQL  string
	getTagsByTargetIDStmt *sqllib.Stmt
	addTagInfoSQL         string
	addTagInfoStmt        *sqllib.Stmt
	getAllTagNamesSQL     string
	getAllTagNamesStmt    *sqllib.Stmt
	m                     *sync.RWMutex
	// duringRebuild は作り直しているあいだに足された行を覚える（write_through_during_rebuild.go）
	duringRebuild writeThroughDuringRebuild[Tag]
}

func NewTagRepositoryCachedSQLite3Impl(ctx context.Context, tagRep TagRepository, cacheDB *sqllib.DB, m *sync.RWMutex, dbName string) (TagRepository, error) {
	if m == nil {
		m = &sync.RWMutex{}
	}
	var err error
	sql := `
CREATE TABLE IF NOT EXISTS ` + sqlite3impl.QuoteIdent(dbName) + ` (
  IS_DELETED NOT NULL,
  ID NOT NULL,
  TARGET_ID NOT NULL,
  TAG NOT NULL,
  CREATE_APP NOT NULL,
  CREATE_USER NOT NULL,
  CREATE_DEVICE NOT NULL,
  UPDATE_APP NOT NULL,
  UPDATE_DEVICE NOT NULL,
  UPDATE_USER NOT NULL,
  REP_NAME NOT NULL,
  RELATED_TIME_UNIX NOT NULL,
  CREATE_TIME_UNIX NOT NULL,
  UPDATE_TIME_UNIX NOT NULL
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := cacheDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create TAG table statement %s: %w", dbName, err)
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
		err = fmt.Errorf("error at create TAG table to %s: %w", dbName, err)
		return nil, err
	}

	indexTargetIDUnixSQL := `CREATE INDEX IF NOT EXISTS ` + sqlite3impl.QuoteIdent("INDEX_"+dbName+"_TARGET_ID_UNIX") + ` ON ` + sqlite3impl.QuoteIdent(dbName) + `(TARGET_ID, UPDATE_TIME_UNIX DESC);`
	gkill_log.LogSQL(ctx, indexTargetIDUnixSQL)
	indexTargetIDUnixStmt, err := cacheDB.PrepareContext(ctx, indexTargetIDUnixSQL)
	if err != nil {
		err = fmt.Errorf("error at create TAG_TARGET_ID_UNIX index statement %s: %w", dbName, err)
		return nil, err
	}
	defer func() {
		err := indexTargetIDUnixStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, indexTargetIDUnixSQL)
	_, err = indexTargetIDUnixStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create TAG_TARGET_ID_UNIX index to %s: %w", dbName, err)
		return nil, err
	}

	indexIDUpdateTimeUnixSQL := `CREATE INDEX IF NOT EXISTS ` + sqlite3impl.QuoteIdent("INDEX_"+dbName+"_ID_UPDATE_TIME_UNIX") + ` ON ` + sqlite3impl.QuoteIdent(dbName) + `(ID, UPDATE_TIME_UNIX);`
	gkill_log.LogSQL(ctx, indexIDUpdateTimeUnixSQL)
	indexIDUpdateTimeUnixStmt, err := cacheDB.PrepareContext(ctx, indexIDUpdateTimeUnixSQL)
	if err != nil {
		err = fmt.Errorf("error at create TAG_ID_UPDATE_TIME_UNIX index statement %s: %w", dbName, err)
		return nil, err
	}
	defer func() {
		err := indexIDUpdateTimeUnixStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, indexIDUpdateTimeUnixSQL)
	_, err = indexIDUpdateTimeUnixStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create TAG_ID_UPDATE_TIME_UNIX index to %s: %w", dbName, err)
		return nil, err
	}

	// FindTags は appendOrderBy=true 固定で `ORDER BY RELATED_TIME_UNIX DESC` を出す。
	// 索引が無いと、タグフィルタが有効な検索(rykvのデフォルト)のたびに全最新タグ行の一時Btreeソートになる。
	if err := sqlite3impl.EnsureUnixColumnIndex(ctx, cacheDB, dbName, "RELATED_TIME_UNIX"); err != nil {
		return nil, err
	}

	// タグ名で引く GetTagsByTagName は `LOWER(TAG) = LOWER(?) OR LOWER(ID) = LOWER(?)` を出す
	// （GenerateFindSQLCommon の完全一致・大小無視）。列に関数がかかるので普通の索引は使えず、
	// 名前1つにつき全行へ LOWER() をかけていた。同じ式の索引を張れば、SQL を変えずに索引で引ける。
	// 式は SQL 側とそろえること（式が少しでも違うと、エラーも出ずに全行を調べる形に戻る）。
	// 理由とベンチは documents/adr/0103-tag-filter-threshold-32.md の追記
	for _, lowerIndex := range []struct{ name, column string }{
		{"INDEX_" + dbName + "_LOWER_TAG", "TAG"},
		{"INDEX_" + dbName + "_LOWER_ID", "ID"},
	} {
		indexSQL := `CREATE INDEX IF NOT EXISTS ` + sqlite3impl.QuoteIdent(lowerIndex.name) + ` ON ` + sqlite3impl.QuoteIdent(dbName) + `(LOWER(` + lowerIndex.column + `));`
		gkill_log.LogIndexSQL(ctx, indexSQL)
		if _, err := cacheDB.ExecContext(ctx, indexSQL); err != nil {
			return nil, fmt.Errorf("error at create %s index to %s: %w", lowerIndex.name, dbName, err)
		}
	}

	getTagsByTargetIDSQL := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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
FROM ` + sqlite3impl.QuoteIdent(dbName) + ` AS TAG1
WHERE TAG1.TARGET_ID = ?
  AND NOT EXISTS (
    SELECT 1
    FROM ` + sqlite3impl.QuoteIdent(dbName) + ` AS TAG2
    WHERE TAG2.ID = TAG1.ID
      AND TAG2.UPDATE_TIME_UNIX > TAG1.UPDATE_TIME_UNIX
  )
ORDER BY TAG1.UPDATE_TIME_UNIX DESC
`
	gkill_log.LogSQL(ctx, getTagsByTargetIDSQL)
	getTagsByTargetIDStmt, err := cacheDB.PrepareContext(ctx, getTagsByTargetIDSQL)
	if err != nil {
		err = fmt.Errorf("error at get target id sql: %w", err)
		return nil, err
	}

	addTagInfoSQL := `
INSERT INTO ` + sqlite3impl.QuoteIdent(dbName) + ` (
  IS_DELETED,
  ID,
  TAG,
  TARGET_ID,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  RELATED_TIME_UNIX,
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
	gkill_log.LogSQL(ctx, addTagInfoSQL)
	addTagInfoStmt, err := cacheDB.PrepareContext(ctx, addTagInfoSQL)
	if err != nil {
		err = fmt.Errorf("error at add tag info sql: %w", err)
		return nil, err
	}

	// 編集前のタグ名・削除済みのタグ名を返さないよう、IDごとの最新版かつ未削除の行のみを見る。
	// このrep単体でのスコープ判定なので、最新版が別repにあるケースは集約側(TagRepositories)が解決する
	getAllTagNamesTableName := sqlite3impl.QuoteIdent(dbName)
	getAllTagNamesSQL := `
SELECT
  DISTINCT TAG
FROM ` + getAllTagNamesTableName + ` AS TAG1
WHERE TAG1.IS_DELETED = 0
  AND NOT EXISTS (
    SELECT 1
    FROM ` + getAllTagNamesTableName + ` AS TAG2
    WHERE TAG2.ID = TAG1.ID
      AND TAG2.UPDATE_TIME_UNIX > TAG1.UPDATE_TIME_UNIX
  )
`
	gkill_log.LogSQL(ctx, getAllTagNamesSQL)
	getAllTagNamesStmt, err := cacheDB.PrepareContext(ctx, getAllTagNamesSQL)
	if err != nil {
		err = fmt.Errorf("error at get all tag names sql: %w", err)
		return nil, err
	}

	cachedTagrepository := &tagRepositoryCachedSQLite3Impl{
		tagRep:                tagRep,
		dbName:                dbName,
		cachedDB:              cacheDB,
		getTagsByTargetIDSQL:  getTagsByTargetIDSQL,
		getTagsByTargetIDStmt: getTagsByTargetIDStmt,
		addTagInfoSQL:         addTagInfoSQL,
		addTagInfoStmt:        addTagInfoStmt,
		getAllTagNamesSQL:     getAllTagNamesSQL,
		getAllTagNamesStmt:    getAllTagNamesStmt,
		m:                     m,
	}
	return cachedTagrepository, nil
}
func (t *tagRepositoryCachedSQLite3Impl) FindTags(ctx context.Context, query *find.FindQuery) ([]Tag, error) {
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
	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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
	dataType := "tag"
	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{"TAG"}
	ignoreFindWord := false
	appendOrderBy := true
	findWordUseLike := false
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get find tags sql: %w", err)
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
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at find tags: %w", err)
				return nil, err
			}
			interner.internAuditFields(&tag.CreateApp, &tag.CreateDevice, &tag.CreateUser, &tag.UpdateApp, &tag.UpdateDevice, &tag.UpdateUser, &tag.RepName)

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return tags, nil
}

// findLatestTagRefs は FindTags(OnlyLatestData: true) と同じ行を同じ順で、必要な列だけ読む（tag_ref.go）。
func (t *tagRepositoryCachedSQLite3Impl) findLatestTagRefs(ctx context.Context) ([]TagRef, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	sql := `
SELECT
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  UPDATE_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(t.dbName) + `
WHERE
`
	queryArgs := []any{}
	whereCounter := 0
	tableName := sqlite3impl.QuoteIdent(t.dbName)
	// 並べ替えを外すと、同じ秒に2つのバージョンがあるタグで先に来る行が変わり、選ばれる名前が変わる
	appendOrderBy := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(&find.FindQuery{OnlyLatestData: true}, tableName, tableName, &whereCounter, true, "RELATED_TIME_UNIX", []string{"TAG"}, false, true, appendOrderBy, true, &queryArgs)
	if err != nil {
		return nil, fmt.Errorf("error at generate find latest tag refs sql: %w", err)
	}
	sql += commonWhereSQL

	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	rows, err := t.cachedDB.QueryContext(ctx, sql, queryArgs...)
	if err != nil {
		return nil, fmt.Errorf("error at select latest tag refs from TAG: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	refs := []TagRef{}
	interner := newRowStringInterner()
	for rows.Next() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		ref := TagRef{}
		updateTimeUnix := int64(0)
		if err := rows.Scan(&ref.IsDeleted, &ref.ID, &ref.TargetID, &ref.Tag, &updateTimeUnix); err != nil {
			return nil, fmt.Errorf("error at read rows at find latest tag refs: %w", err)
		}
		// 同じ名前のタグが何行もあるので、名前の文字列を1つにまとめる
		ref.Tag = interner.intern(ref.Tag)
		ref.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
		refs = append(refs, ref)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at iterate rows: %w", err)
	}
	return refs, nil
}

func (t *tagRepositoryCachedSQLite3Impl) Close(ctx context.Context) error {
	t.m.Lock()
	defer t.m.Unlock()
	if t.addTagInfoStmt != nil {
		t.addTagInfoStmt.Close()
	}
	if t.getAllTagNamesStmt != nil {
		t.getAllTagNamesStmt.Close()
	}
	if t.getTagsByTargetIDStmt != nil {
		t.getTagsByTargetIDStmt.Close()
	}
	err := t.tagRep.Close(ctx)
	if err != nil {
		return err
	}
	if gkill_options.CacheTagReps == nil || !*gkill_options.CacheTagReps {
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

func (t *tagRepositoryCachedSQLite3Impl) GetTag(ctx context.Context, id string, updateTime *time.Time) (*Tag, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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

	dataType := "tag"

	ids := []string{id}
	query := &find.FindQuery{
		IDs:            ids,
		OnlyLatestData: updateTime == nil,
		UpdateTime:     updateTime,
	}
	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	// GenerateFindSQLCommonはquery.OnlyLatestDataを見ないので、ローカル変数側でも指定する。
	// UpdateTime未指定なら編集前のバージョンを返さないよう最新版のみを対象にする
	onlyLatestData := updateTime == nil
	relatedTimeColumnName := "UPDATE_TIME_UNIX"
	findWordTargetColumns := []string{"TAG"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := false
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get tag histories sql: %w", err)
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
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get tag histories: %w", err)
				return nil, err
			}

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(tags) == 0 {
		return nil, nil
	}
	// ORDER BYを付けていないので、UpdateTimeが最新の行を明示的に選ぶ
	latestTag := slices.MaxFunc(tags, func(a, b Tag) int {
		return a.UpdateTime.Compare(b.UpdateTime)
	})
	return &latestTag, nil
}

// tagsByTagNameSQL は GetTagsByTagName の SQL と引数を組み立てる。
// tag_lower_index_test.go が、この SQL が LOWER(TAG)・LOWER(ID) の式の索引で引かれることを EXPLAIN で確かめる。
func tagsByTagNameSQL(dbName string, tagname string) (string, []any, error) {
	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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
FROM ` + sqlite3impl.QuoteIdent(dbName) + `
WHERE
`

	dataType := "tag"

	words := []string{tagname}

	query := &find.FindQuery{
		Words: words,
	}
	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(dbName)
	whereCounter := 0
	// 編集前のタグ名でヒットしないよう、IDごとの最新版のみを対象にする
	onlyLatestData := true
	relatedTimeColumnName := "UPDATE_TIME_UNIX"
	findWordTargetColumns := []string{"TAG"}
	ignoreFindWord := false
	appendOrderBy := true
	findWordUseLike := false
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return "", nil, err
	}

	sql += commonWhereSQL
	return sql, queryArgs, nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetTagsByTagName(ctx context.Context, tagname string) ([]Tag, error) {
	t.m.RLock()
	defer t.m.RUnlock()

	sql, queryArgs, err := tagsByTagNameSQL(t.dbName, tagname)
	if err != nil {
		return nil, err
	}

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get tag by name sql %s: %w", tagname, err)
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
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get tag by name %s: %w", tagname, err)
				return nil, err
			}
			interner.internAuditFields(&tag.CreateApp, &tag.CreateDevice, &tag.CreateUser, &tag.UpdateApp, &tag.UpdateDevice, &tag.UpdateUser, &tag.RepName)

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return tags, nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetTagsByTargetID(ctx context.Context, target_id string) ([]Tag, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error
	dataType := "tag"

	queryArgs := []any{
		dataType,
		target_id,
	}

	gkill_log.LogSQLParams(ctx, t.getTagsByTargetIDSQL, queryArgs)
	rows, err := t.getTagsByTargetIDStmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)

			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get target id %s: %w", target_id, err)
				return nil, err
			}

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return tags, nil
}

func (t *tagRepositoryCachedSQLite3Impl) UpdateCache(ctx context.Context) error {
	err := t.tagRep.UpdateCache(ctx)
	if err != nil {
		return fmt.Errorf("error at update underlying tag rep cache: %w", err)
	}

	// 下層リポジトリに変更がなければフルリビルドをスキップ
	if !t.tagRep.LastUpdateCacheChanged() {
		return nil
	}

	// ここから入れ直しが終わるまでに保存された記録は、下で読む行に入らないことがあるので覚えておく
	defer t.duringRebuild.begin()()

	query := &find.FindQuery{
		UpdateCache:        false,
		OnlyLatestData:     false,
		IncludeDeletedData: true,
	}

	allTags, err := t.tagRep.FindTags(ctx, query)
	if err != nil {
		err = fmt.Errorf("error at get all tags at update cache: %w", err)
		return err
	}

	t.m.Lock()
	defer t.m.Unlock()

	allTags = t.duringRebuild.merge(allTags, func(tag Tag) (string, time.Time) { return tag.ID, tag.UpdateTime })

	tx, err := t.cachedDB.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin transaction for add tags: %w", err)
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
		err = fmt.Errorf("error at create TAG table statement %s: %w", "memory", err)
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
		err = fmt.Errorf("error at delete TAG table: %w", err)
		return err
	}

	sql = `
INSERT INTO ` + sqlite3impl.QuoteIdent(t.dbName) + ` (
  IS_DELETED,
  ID,
  TAG,
  TARGET_ID,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  REP_NAME,
  RELATED_TIME_UNIX,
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
		err = fmt.Errorf("error at add tag sql %s: %w", sql, err)
		return err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, tag := range allTags {
		select {
		case <-ctx.Done():
			err = ctx.Err()
			return err
		default:
		}
		func() error {
			queryArgs := []any{
				tag.IsDeleted,
				tag.ID,
				tag.Tag,
				tag.TargetID,
				tag.CreateApp,
				tag.CreateDevice,
				tag.CreateUser,
				tag.UpdateApp,
				tag.UpdateDevice,
				tag.UpdateUser,
				tag.RepName,
				tag.RelatedTime.Unix(),
				tag.CreateTime.Unix(),
				tag.UpdateTime.Unix(),
			}
			gkill_log.LogSQLParams(ctx, sql, queryArgs)
			_, err = insertStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at insert in to TAG %s: %w", tag.ID, err)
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
		err = fmt.Errorf("error at commit transaction for add tags: %w", err)
		return err
	}
	isCommitted = true
	// ここまで来て初めて「取り込み済み」とみなす。
	// 途中で失敗した場合は基準を進めないので、次回も再構築される。
	commitCacheRebuildIfSupported(t.tagRep)
	return nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	return t.tagRep.GetPath(ctx, id)
}

func (t *tagRepositoryCachedSQLite3Impl) LastUpdateCacheChanged() bool {
	return true
}

func (t *tagRepositoryCachedSQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	return t.tagRep.GetRepName(ctx)
}

func (t *tagRepositoryCachedSQLite3Impl) GetTagHistories(ctx context.Context, id string) ([]Tag, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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

	dataType := "tag"

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}
	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "UPDATE_TIME_UNIX"
	findWordTargetColumns := []string{"TAG"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := false
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get tag histories sql: %w", err)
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
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get tag histories: %w", err)
				return nil, err
			}

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return tags, nil
}

func (t *tagRepositoryCachedSQLite3Impl) AddTagInfo(ctx context.Context, tag Tag) error {
	t.m.Lock()
	defer t.m.Unlock()
	queryArgs := []any{
		tag.IsDeleted,
		tag.ID,
		tag.Tag,
		tag.TargetID,
		tag.CreateApp,
		tag.CreateDevice,
		tag.CreateUser,
		tag.UpdateApp,
		tag.UpdateDevice,
		tag.UpdateUser,
		tag.RepName,
		tag.RelatedTime.Unix(),
		tag.CreateTime.Unix(),
		tag.UpdateTime.Unix(),
	}
	gkill_log.LogSQLParams(ctx, t.addTagInfoSQL, queryArgs)
	_, err := t.addTagInfoStmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at insert in to TAG %s: %w", tag.ID, err)
		return err
	}
	t.duringRebuild.add(tag)
	return nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetAllTagNames(ctx context.Context) ([]string, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	gkill_log.LogSQL(ctx, t.getAllTagNamesSQL)
	rows, err := t.getAllTagNamesStmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at select all tag names from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tagNamesMap := map[string]struct{}{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tagName := ""
			err = rows.Scan(
				&tagName,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get all tag names: %w", err)
				return nil, err
			}

			tagNamesMap[tagName] = struct{}{}
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	tagNames := []string{}
	for tagName := range tagNamesMap {
		tagNames = append(tagNames, tagName)
	}
	return tagNames, nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetAllTags(ctx context.Context) ([]Tag, error) {
	t.m.RLock()
	defer t.m.RUnlock()
	var err error

	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_ID,
  TAG,
  RELATED_TIME_UNIX,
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

	dataType := "tag"

	query := &find.FindQuery{}
	queryArgs := []any{
		dataType,
	}

	tableName := sqlite3impl.QuoteIdent(t.dbName)
	tableNameAlias := sqlite3impl.QuoteIdent(t.dbName)
	whereCounter := 0
	// 編集前のタグ名を混ぜないよう、IDごとの最新版のみを対象にする。
	// IS_DELETEDは全repを通して最新版を決めたあとに判定するのでここでは除外しない
	onlyLatestData := true
	relatedTimeColumnName := "RELATED_TIME_UNIX"
	findWordTargetColumns := []string{}
	ignoreFindWord := true
	appendOrderBy := true
	findWordUseLike := false
	ignoreCase := false
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := t.cachedDB.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all tags sql: %w", err)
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
		err = fmt.Errorf("error at select from TAG: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	tags := []Tag{}
	interner := newRowStringInterner()
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			tag := Tag{}
			relatedTimeUnix, createTimeUnix, updateTimeUnix := int64(0), int64(0), int64(0)
			dataType := ""

			err = rows.Scan(&tag.IsDeleted,
				&tag.ID,
				&tag.TargetID,
				&tag.Tag,
				&relatedTimeUnix,
				&createTimeUnix,
				&tag.CreateApp,
				&tag.CreateDevice,
				&tag.CreateUser,
				&updateTimeUnix,
				&tag.UpdateApp,
				&tag.UpdateDevice,
				&tag.UpdateUser,
				&tag.RepName,
				&dataType,
			)
			if err != nil {
				err = fmt.Errorf("error at read rows at get all tags: %w", err)
				return nil, err
			}
			interner.internAuditFields(&tag.CreateApp, &tag.CreateDevice, &tag.CreateUser, &tag.UpdateApp, &tag.UpdateDevice, &tag.UpdateUser, &tag.RepName)

			tag.RelatedTime = time.Unix(relatedTimeUnix, 0).Local()
			tag.CreateTime = time.Unix(createTimeUnix, 0).Local()
			tag.UpdateTime = time.Unix(updateTimeUnix, 0).Local()
			tags = append(tags, tag)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return tags, nil
}

func (t *tagRepositoryCachedSQLite3Impl) UnWrapTyped() ([]TagRepository, error) {
	// 包んでいるのは集約なので、1階層だけ取り除くと集約自身が leaf として返る。
	// その GetRepName() は "TagReps" / "TextReps" という**実在しない名前**を返すので、
	// rep名を列挙する呼び出し側（get_rep_infos_mcp の attached_data_reps）へ
	// 渡せない値が漏れる。ADR-0210 の注意は GetLatestDataRepositoryAddress 側にだけ
	// 書かれていて、ここが守れていなかった（実利用レビュー）。
	// notification 側は元から再帰しており、そちらが正しい形。
	unWraped, err := t.tagRep.UnWrapTyped()
	if err != nil {
		return nil, err
	}
	return unWraped, nil
}

func (t *tagRepositoryCachedSQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	// rep名は行の REP_NAME 列から読む。GetRepName() の値を埋め込んではいけない
	// （包んでいるのは集約なので "TagReps" という実在しない名前が返る）。ADR-0210。
	sql := `
SELECT IS_DELETED, ID AS TARGET_ID, TARGET_ID AS TARGET_ID_IN_DATA,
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
		addr.TargetIDInData = targetIDInData
		latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, addr)
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return latestDataRepositoryAddresses, nil
}
