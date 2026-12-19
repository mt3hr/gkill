package gkill_cache

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	_ "modernc.org/sqlite"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

const CURRENT_SCHEMA_VERSION_LATEST_DATA_REPOSITORY_ADDRESS_DAO = "1.0.0"

type latestDataRepositoryAddressSQLite3Impl struct {
	db        *sql.DB
	m         *sync.RWMutex
	userID    string
	tableName string
}

func NewLatestDataRepositoryAddressSQLite3Impl(userID string, db *sql.DB, mutex *sync.RWMutex) (LatestDataRepositoryAddressDAO, error) {
	var err error

	latestDataRepositoryAddress := &latestDataRepositoryAddressSQLite3Impl{
		m:         mutex,
		userID:    userID,
		tableName: fmt.Sprintf("LATEST_DATA_REPOSITORY_ADDRESS_%s", userID),
		db:        db,
	}

	ctx := context.Background()

	if isOld, oldVerDAO, err := checkAndResolveDataSchemaLatestDataRepositoryAddressDAO(ctx, db); err != nil {
		return nil, err
	} else if isOld {
		if oldVerDAO != nil {
			return oldVerDAO, nil
		} else {
			err = fmt.Errorf("error at load database schema latest data repository address dao")
			return nil, err
		}
	}

	sql := `
CREATE TABLE IF NOT EXISTS ` + sqlite3impl.QuoteIdent(latestDataRepositoryAddress.tableName) + ` (
  IS_DELETED NOT NULL,
  TARGET_ID_IN_DATA,
  TARGET_ID NOT NULL,
  LATEST_DATA_REPOSITORY_NAME NOT NULL,
  DATA_UPDATE_TIME_UNIX NOT NULL,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX NOT NULL,
  PRIMARY KEY(TARGET_ID)
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := latestDataRepositoryAddress.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at CREATE TABLE LATEST_DATA_REPOSITORY_ADDRESS statement: %w", err)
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
		err = fmt.Errorf("error at create LATEST_DATA_REPOSITORY_ADDRESS table: %w", err)
		return nil, err
	}

	gkill_log.LogSQL(ctx, sql)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create %s table: %w", latestDataRepositoryAddress.tableName, err)
		return nil, err
	}

	// TARGET_ID には索引を付けない。
	// この表は rowid表 で PRIMARY KEY(TARGET_ID) を持つため、
	// SQLiteが sqlite_autoindex_..._1 を自動生成しており完全に重複する。
	// 以前はここで (TARGET_ID) の索引を付けており、書き込み時のB-tree更新が二重にかかっていた。

	// LATEST_DATA_REPOSITORY_NAME はrep単位の取得・削除で引く。
	// GetLatestDataRepositoryAddressesByRepName は検索のたびにrep数ぶんループで呼ばれる。
	repNameIndexSQL := "CREATE INDEX IF NOT EXISTS " +
		sqlite3impl.QuoteIdent("INDEX_"+latestDataRepositoryAddress.tableName+"_REP_NAME") +
		" ON " + sqlite3impl.QuoteIdent(latestDataRepositoryAddress.tableName) +
		" (LATEST_DATA_REPOSITORY_NAME);"
	gkill_log.LogIndexSQL(ctx, repNameIndexSQL)
	if _, err := latestDataRepositoryAddress.db.ExecContext(ctx, repNameIndexSQL); err != nil {
		err = fmt.Errorf("error at create %s rep name index: %w", latestDataRepositoryAddress.tableName, err)
		return nil, err
	}

	// 差分同期(GetLatestDataRepositoryAddressByUpdateTimeAfter)が
	// この列で絞る。LIMIT が実質無制限なので索引が無いと全表スキャンになる。
	if err := sqlite3impl.EnsureUnixColumnIndex(ctx, latestDataRepositoryAddress.db, latestDataRepositoryAddress.tableName, "LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX"); err != nil {
		return nil, err
	}

	return latestDataRepositoryAddress, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) GetAllLatestDataRepositoryAddresses(ctx context.Context) (map[string]LatestDataRepositoryAddress, error) {
	l.m.RLock()
	defer l.m.RUnlock()
	sql := `
SELECT
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all latest data repository addresses sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, sql)
	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	latestDataRepositoryAddresses := map[string]LatestDataRepositoryAddress{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			latestDataRepositoryAddress := LatestDataRepositoryAddress{}
			dataUpdateTimeUnix := int64(0)
			latestDataRepositoryAddressUpdatedTimeUnix := int64(0)
			err = rows.Scan(
				&latestDataRepositoryAddress.IsDeleted,
				&latestDataRepositoryAddress.TargetID,
				&latestDataRepositoryAddress.TargetIDInData,
				&latestDataRepositoryAddress.LatestDataRepositoryName,
				&dataUpdateTimeUnix,
				&latestDataRepositoryAddressUpdatedTimeUnix,
			)
			if err != nil {
				err = fmt.Errorf("error at scan latest data repository address: %w", err)
				return nil, err
			}

			latestDataRepositoryAddress.DataUpdateTime = time.Unix(dataUpdateTimeUnix, int64(0))
			latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime = time.Unix(latestDataRepositoryAddressUpdatedTimeUnix, int64(0))

			latestDataRepositoryAddresses[latestDataRepositoryAddress.TargetID] = latestDataRepositoryAddress
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return latestDataRepositoryAddresses, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) GetLatestDataRepositoryAddressesByRepName(ctx context.Context, repName string) (map[string]LatestDataRepositoryAddress, error) {
	l.m.RLock()
	defer l.m.RUnlock()
	sql := `
SELECT
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE LATEST_DATA_REPOSITORY_NAME = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all data repository by rep name addresses sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		repName,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	latestDataRepositoryAddresses := map[string]LatestDataRepositoryAddress{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			latestDataRepositoryAddress := LatestDataRepositoryAddress{}
			dataUpdateTimeUnix := int64(0)
			latestDataRepositoryAddressUpdatedTimeUnix := int64(0)
			err = rows.Scan(
				&latestDataRepositoryAddress.IsDeleted,
				&latestDataRepositoryAddress.TargetID,
				&latestDataRepositoryAddress.TargetIDInData,
				&latestDataRepositoryAddress.LatestDataRepositoryName,
				&dataUpdateTimeUnix,
				&latestDataRepositoryAddressUpdatedTimeUnix,
			)
			if err != nil {
				err = fmt.Errorf("error at scan latest data repository address: %w", err)
				return nil, err
			}

			latestDataRepositoryAddress.DataUpdateTime = time.Unix(dataUpdateTimeUnix, int64(0))
			latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime = time.Unix(latestDataRepositoryAddressUpdatedTimeUnix, int64(0))

			latestDataRepositoryAddresses[latestDataRepositoryAddress.TargetID] = latestDataRepositoryAddress
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return latestDataRepositoryAddresses, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, targetID string) (*LatestDataRepositoryAddress, error) {
	l.m.RLock()
	defer l.m.RUnlock()
	sql := `
SELECT
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE TARGET_ID = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get latest data repository addresses sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		targetID,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	latestDataRepositoryAddresses := []*LatestDataRepositoryAddress{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			latestDataRepositoryAddress := &LatestDataRepositoryAddress{}
			dataUpdateTimeUnix := int64(0)
			latestDataRepositoryAddressUpdatedTimeUnix := int64(0)
			err = rows.Scan(
				&latestDataRepositoryAddress.IsDeleted,
				&latestDataRepositoryAddress.TargetID,
				&latestDataRepositoryAddress.TargetIDInData,
				&latestDataRepositoryAddress.LatestDataRepositoryName,
				&dataUpdateTimeUnix,
				&latestDataRepositoryAddressUpdatedTimeUnix,
			)
			if err != nil {
				err = fmt.Errorf("error at scan latest data repository address: %w", err)
				return nil, err
			}

			latestDataRepositoryAddress.DataUpdateTime = time.Unix(dataUpdateTimeUnix, int64(0))
			latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime = time.Unix(latestDataRepositoryAddressUpdatedTimeUnix, int64(0))

			latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, latestDataRepositoryAddress)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	if len(latestDataRepositoryAddresses) == 0 {
		return nil, nil
	}
	return latestDataRepositoryAddresses[0], nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) GetLatestDataRepositoryAddressByUpdateTimeAfter(ctx context.Context, updateTime time.Time, limit int64) (map[string]LatestDataRepositoryAddress, error) {
	l.m.RLock()
	defer l.m.RUnlock()
	sql := `
SELECT
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX >= ?
LIMIT ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get all latest data repository addresses sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		updateTime.Unix(),
		limit,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	latestDataRepositoryAddresses := map[string]LatestDataRepositoryAddress{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			latestDataRepositoryAddress := LatestDataRepositoryAddress{}
			dataUpdateTimeUnix := int64(0)
			latestDataRepositoryAddressUpdatedTimeUnix := int64(0)
			err = rows.Scan(
				&latestDataRepositoryAddress.IsDeleted,
				&latestDataRepositoryAddress.TargetID,
				&latestDataRepositoryAddress.TargetIDInData,
				&latestDataRepositoryAddress.LatestDataRepositoryName,
				&dataUpdateTimeUnix,
				&latestDataRepositoryAddressUpdatedTimeUnix,
			)
			if err != nil {
				return nil, err
			}

			latestDataRepositoryAddress.DataUpdateTime = time.Unix(dataUpdateTimeUnix, int64(0))
			latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime = time.Unix(latestDataRepositoryAddressUpdatedTimeUnix, int64(0))

			latestDataRepositoryAddresses[latestDataRepositoryAddress.TargetID] = latestDataRepositoryAddress
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return latestDataRepositoryAddresses, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) AddOrUpdateLatestDataRepositoryAddress(ctx context.Context, latestDataRepositoryAddress LatestDataRepositoryAddress) (bool, error) {
	l.m.Lock()
	defer l.m.Unlock()
	deleteSQL := `
DELETE FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE TARGET_ID = ?`

	insertSQL := `
INSERT INTO ` + sqlite3impl.QuoteIdent(l.tableName) + ` (
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
) VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)
`

	gkill_log.LogSQL(ctx, deleteSQL)
	deleteStmt, err := l.db.PrepareContext(ctx, deleteSQL)
	if err != nil {
		err = fmt.Errorf("error at add or update latest data repoisitory address delete sql: %w", err)
		return false, err
	}
	defer func() {
		err := deleteStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	deleteQueryArgs := []any{
		latestDataRepositoryAddress.TargetID,
	}
	gkill_log.LogSQLQuery(ctx, deleteSQL, deleteQueryArgs)
	_, err = deleteStmt.ExecContext(ctx, deleteQueryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}

	gkill_log.LogSQL(ctx, insertSQL)
	insertStmt, err := l.db.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add or update latest data repoisitory insert address sql: %w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	insertQueryArgs := []any{
		latestDataRepositoryAddress.IsDeleted,
		latestDataRepositoryAddress.TargetID,
		latestDataRepositoryAddress.TargetIDInData,
		latestDataRepositoryAddress.LatestDataRepositoryName,
		latestDataRepositoryAddress.DataUpdateTime.Unix(),
		latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime.Unix(),
	}
	gkill_log.LogSQLQuery(ctx, insertSQL, insertQueryArgs)
	_, err = insertStmt.ExecContext(ctx, insertQueryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) AddOrUpdateLatestDataRepositoryAddresses(ctx context.Context, latestDataRepositoryAddresses []LatestDataRepositoryAddress) (bool, error) {
	l.m.Lock()
	defer l.m.Unlock()

	tx, err := l.db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return false, err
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

	deleteSQL := `
DELETE FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE TARGET_ID = ?`

	deleteStmt, err := tx.PrepareContext(ctx, deleteSQL)
	if err != nil {
		err = fmt.Errorf("error at add or update latest data repoisitory address delete sql: %w", err)
		return false, err
	}
	defer func() {
		err := deleteStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	insertSQL := `
INSERT INTO ` + sqlite3impl.QuoteIdent(l.tableName) + ` (
  IS_DELETED,
  TARGET_ID,
  TARGET_ID_IN_DATA,
  LATEST_DATA_REPOSITORY_NAME,
  DATA_UPDATE_TIME_UNIX,
  LATEST_DATA_REPOSITORY_ADDRESS_UPDATED_TIME_UNIX
) VALUES (
  ?,
  ?,
  ?,
  ?,
  ?,
  ?
)
`
	insertStmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add or update latest data repoisitory address insert sql: %w", err)
		return false, err
	}
	defer func() {
		err := insertStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, latestDataRepositoryAddress := range latestDataRepositoryAddresses {
		_, err := func() (bool, error) {
			gkill_log.LogSQL(ctx, deleteSQL)
			deleteQueryArgs := []any{
				latestDataRepositoryAddress.TargetID,
			}
			gkill_log.LogSQLQuery(ctx, deleteSQL, deleteQueryArgs)
			_, err = deleteStmt.ExecContext(ctx, deleteQueryArgs...)
			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}

			gkill_log.LogSQL(ctx, insertSQL)
			insertQueryArgs := []any{
				latestDataRepositoryAddress.IsDeleted,
				latestDataRepositoryAddress.TargetID,
				latestDataRepositoryAddress.TargetIDInData,
				latestDataRepositoryAddress.LatestDataRepositoryName,
				latestDataRepositoryAddress.DataUpdateTime.Unix(),
				latestDataRepositoryAddress.LatestDataRepositoryAddressUpdatedTime.Unix(),
			}

			gkill_log.LogSQLQuery(ctx, insertSQL, insertQueryArgs)
			_, err = insertStmt.ExecContext(ctx, insertQueryArgs...)
			if err != nil {
				err = fmt.Errorf("error at query :%w", err)
				return false, err
			}
			return true, nil
		}()
		if err != nil {
			return false, err
		}
	}

	errCommit := tx.Commit()
	if errCommit != nil {
		err = fmt.Errorf("error at commit: %w: %w", err, errCommit)
		return false, err
	}
	isCommitted = true
	return true, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) DeleteLatestDataRepositoryAddress(ctx context.Context, latestDataRepositoryAddress *LatestDataRepositoryAddress) (bool, error) {
	l.m.Lock()
	defer l.m.Unlock()
	sql := `
DELETE FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE TARGET_ID = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete latest data repository address sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		latestDataRepositoryAddress.TargetID,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) DeleteAllLatestDataRepositoryAddress(ctx context.Context) (bool, error) {
	l.m.Lock()
	defer l.m.Unlock()
	sql := `
DELETE FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete all latest data repository address sql: %w", err)
		return false, err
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
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) DeleteLatestDataRepositoryAddressInRep(ctx context.Context, repName string) (bool, error) {
	l.m.Lock()
	defer l.m.Unlock()
	sql := `
DELETE FROM ` + sqlite3impl.QuoteIdent(l.tableName) + `
WHERE LATEST_DATA_REPOSITORY_NAME  = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := l.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete all latest data repository address sql: %w", err)
		return false, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		repName,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at query :%w", err)
		return false, err
	}
	return true, nil
}

func (l *latestDataRepositoryAddressSQLite3Impl) Close(ctx context.Context) error {
	l.m.Lock()
	defer l.m.Unlock()
	if gkill_options.IsCacheInMemory {
		sql := `DROP TABLE ` + sqlite3impl.QuoteIdent(l.tableName) + ` `
		gkill_log.LogSQL(ctx, sql)
		stmt, err := l.db.PrepareContext(ctx, sql)
		if err != nil {
			err = fmt.Errorf("error at DROP TABLE LATEST_DATA_REPOSITORY_ADDRESS statement: %w", err)
			return err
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
			err = fmt.Errorf("error at drop table LATEST_DATA_REPOSITORY_ADDRESS table: %w", err)
			return err
		}
	} else {
		return l.db.Close()
	}
	return nil
}

func checkAndResolveDataSchemaLatestDataRepositoryAddressDAO(ctx context.Context, db *sql.DB) (isOld bool, oldVerDAO LatestDataRepositoryAddressDAO, err error) {
	schemaVersionKey := "SCHEMA_VERSION_LATEST_DATA_REPOSITORY_ADDRESS"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_LATEST_DATA_REPOSITORY_ADDRESS_DAO

	// テーブルとインデックスがなければ作る
	createTableSQL := `
CREATE TABLE IF NOT EXISTS GKILL_META_INFO (
  KEY NOT NULL,
  VALUE,
  PRIMARY KEY(KEY)
);`
	gkill_log.LogSQL(ctx, createTableSQL)
	stmt, err := db.PrepareContext(ctx, createTableSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, createTableSQL)
	_, err = stmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info table: %w", err)
		return false, nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_GKILL_META_INFO ON GKILL_META_INFO (KEY);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index statement: %w", err)
		return false, nil, err
	}
	defer func() {
		err := indexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogIndexSQL(ctx, indexSQL)
	_, err = indexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create gkill meta info index: %w", err)
		return false, nil, err
	}

	// スキーマのバージョンを取得する
	selectSchemaVersionSQL := `
SELECT 
  VALUE
FROM GKILL_META_INFO
WHERE KEY = ?
`
	gkill_log.LogSQL(ctx, selectSchemaVersionSQL)
	selectSchemaVersionStmt, err := db.PrepareContext(ctx, selectSchemaVersionSQL)
	if err != nil {
		err = fmt.Errorf("error at get schema version sql: %w", err)
		return false, nil, err
	}
	defer func() {
		err := selectSchemaVersionStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()
	dbSchemaVersion := ""
	queryArgs := []any{schemaVersionKey}
	gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
	err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
	if err != nil {
		// データがなかったら今のバージョンをいれる
		if errors.Is(err, sql.ErrNoRows) {
			// 同じ新規の DB を別の接続（起動を待つ setup、同時に起動した別のプロセスなど）が同時に開くと、
			// どちらも「行が無い」と読んで書きに来る。後から来た側を UNIQUE 違反で失敗させず、下で読み直す（ADR-0225）
			insertCurrentVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO NOTHING`
			gkill_log.LogSQL(ctx, insertCurrentVersionSQL)
			insertCurrentVersionStmt, err := db.PrepareContext(ctx, insertCurrentVersionSQL)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				err = fmt.Errorf("error at insert schema version sql: %w", err)
				return false, nil, err
			}
			defer func() {
				err := insertCurrentVersionStmt.Close()
				if err != nil {
					slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
				}
			}()
			queryArgs := []any{schemaVersionKey, currentSchemaVersion}
			gkill_log.LogSQLQuery(ctx, insertCurrentVersionSQL, queryArgs)
			_, err = insertCurrentVersionStmt.ExecContext(ctx, queryArgs...)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				err = fmt.Errorf("error at query :%w", err)
				return false, nil, err
			}

			queryArgs = []any{schemaVersionKey}
			gkill_log.LogSQLQuery(ctx, selectSchemaVersionSQL, queryArgs)
			err = selectSchemaVersionStmt.QueryRowContext(ctx, queryArgs...).Scan(&dbSchemaVersion)
			if err != nil {
				err = fmt.Errorf("error at get schema version sql: %w", err)
				return false, nil, err
			}
		} else {
			err = fmt.Errorf("error at query :%w", err)
			return false, nil, err
		}
	}

	// ここから 過去バージョンのスキーマだった場合の対応
	if currentSchemaVersion != dbSchemaVersion {
		switch dbSchemaVersion {
		case "1.0.0":
			// 過去のDAOを作って返す or 最新のDAOに変換して返す
		}
		err = fmt.Errorf("invalid db schema version %s", dbSchemaVersion)
		return true, nil, err
	}
	// ここまで 過去バージョンのスキーマだった場合の対応

	return false, nil, nil
}
