package reps

import (
	"context"
	"database/sql"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	_ "modernc.org/sqlite"
)

type idfKyouRepositoryTempSQLite3Impl idfKyouRepositorySQLite3Impl

func NewIDFKyouTempRepositorySQLite3Impl(ctx context.Context, db *sql.DB, m *sync.RWMutex) (IDFKyouTempRepository, error) {
	filename := "temp_db"

	sql := `
CREATE TABLE IF NOT EXISTS "IDF" (
  IS_DELETED NOT NULL,
  ID NOT NULL,
  TARGET_REP_NAME,
  TARGET_FILE NOT NULL,
  RELATED_TIME NOT NULL,
  CREATE_TIME NOT NULL,
  CREATE_APP NOT NULL,
  CREATE_USER NOT NULL,
  CREATE_DEVICE NOT NULL,
  UPDATE_TIME NOT NULL,
  UPDATE_APP NOT NULL,
  UPDATE_DEVICE NOT NULL,
  UPDATE_USER NOT NULL,
  USER_ID NOT NULL,
  DEVICE NOT NULL,
  TX_ID NOT NULL
)
`

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create IDF table statement %s: %w", filename, err)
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
		err = fmt.Errorf("error at create IDF table to %s: %w", filename, err)
		return nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_IDF ON IDF (ID, RELATED_TIME, UPDATE_TIME);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create IDF index statement %s: %w", filename, err)
		return nil, err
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
		err = fmt.Errorf("error at create IDF index to %s: %w", filename, err)
		return nil, err
	}

	// 一時表への問い合わせは WHERE TX_ID = ? AND USER_ID = ? AND DEVICE = ? の形なので、
	// ID先頭の既存索引は使われない。
	if err := sqlite3impl.EnsureTxIDIndex(ctx, db, "IDF"); err != nil {
		return nil, err
	}

	rep := &idfKyouRepositoryTempSQLite3Impl{
		repositoriesRef: &GkillRepositories{},
		// idDBFile:        dbFilename,
		// contentDir:      dir,
		// rootAddress: "/files/" + filepath.Base(dir) + "/",
		// r:         r,
		// autoIDF:   autoIDF,
		// idfIgnore: idfIgnore,
		db: db,
		m:  m,
	}

	//r.PathPrefix(rep.rootAddress).Handler(http.StripPrefix(rep.rootAddress, http.FileServer(http.Dir(dir))))

	return rep, nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.FindKyous(ctx, query)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.GetKyou(ctx, id, updateTime)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.GetKyouHistories(ctx, id)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	return "", fmt.Errorf("not implemented yet, use GetKyouHistories instead")
}

func (i *idfKyouRepositoryTempSQLite3Impl) UpdateCache(ctx context.Context) error {
	i.m.Lock()
	defer i.m.Unlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.UpdateCache(ctx)
}

func (i *idfKyouRepositoryTempSQLite3Impl) LastUpdateCacheChanged() bool {
	return true
}

// idfTempRepName は、一時テーブルの rep の仮の名前。実在する rep ではない。
// 以前のバージョンには、これをファイルのある rep の名前として元の DB へ保存するものがあった。
const idfTempRepName = "IDF_TEMP"

func (i *idfKyouRepositoryTempSQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	return idfTempRepName, nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) Close(ctx context.Context) error {
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.Close(ctx)
}

func (i *idfKyouRepositoryTempSQLite3Impl) FindIDFKyou(ctx context.Context, query *find.FindQuery) ([]IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.FindIDFKyou(ctx, query)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetIDFKyou(ctx context.Context, id string, updateTime *time.Time) (*IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.GetIDFKyou(ctx, id, updateTime)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetIDFKyouHistories(ctx context.Context, id string) ([]IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	impl := idfKyouRepositorySQLite3Impl(*i)
	return impl.GetIDFKyouHistories(ctx, id)
}

func (i *idfKyouRepositoryTempSQLite3Impl) IDF(ctx context.Context) error {
	return fmt.Errorf("not implemented yet, use IDF method of idfKyouRepositorySQLite3Impl instead")
}

func (i *idfKyouRepositoryTempSQLite3Impl) AddIDFKyouInfo(ctx context.Context, idfKyou IDFKyou, txID string, userID string, device string) error {
	i.m.Lock()
	defer i.m.Unlock()
	// INSERT の列順は下の queryArgs の順（CREATE_DEVICE, CREATE_USER）と揃える。表の列順（CREATE_USER, CREATE_DEVICE）に
	// 合わせて書くと、エラーも警告も出ずに作成者と作成端末が入れ替わって実 rep へ確定する（連鎖削除は必ずここを通る）。
	// sql_column_order_scan_test.go と audit_fields_all_layers_test.go が確かめる。
	sql := `
INSERT INTO IDF (
  IS_DELETED,
  ID,
  TARGET_REP_NAME,
  TARGET_FILE,
  RELATED_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  USER_ID,
  DEVICE,
  TX_ID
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
  ?
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := i.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add idf sql %s: %w", idfKyou.ID, err)
		return err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		idfKyou.IsDeleted,
		idfKyou.ID,
		idfKyou.TargetRepName,
		idfKyou.TargetFile,
		idfKyou.RelatedTime.Format(sqlite3impl.TimeLayout),
		idfKyou.CreateTime.Format(sqlite3impl.TimeLayout),
		idfKyou.CreateApp,
		idfKyou.CreateDevice,
		idfKyou.CreateUser,
		idfKyou.UpdateTime.Format(sqlite3impl.TimeLayout),
		idfKyou.UpdateApp,
		idfKyou.UpdateDevice,
		idfKyou.UpdateUser,
		userID,
		device,
		txID,
	}

	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at insert in to idf %s: %w", idfKyou.ID, err)
		return err
	}
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) HandleFileServe(w http.ResponseWriter, r *http.Request) {
	http.Error(w, "not implemented: use HandleFileServe method of idfKyouRepositorySQLite3Impl", http.StatusInternalServerError)
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetKyousByTXID(ctx context.Context, txID string, userID string, device string) ([]Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_REP_NAME,
  TARGET_FILE,
  RELATED_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  ? AS REP_NAME,
  ? AS DATA_TYPE
FROM IDF
WHERE TX_ID = ?
AND USER_ID = ?
AND DEVICE = ?
`

	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	dataType := "idf"
	queryArgs := []any{
		repName,
		dataType,
		txID,
		userID,
		device,
	}

	gkill_log.LogSQL(ctx, sql)
	stmt, err := i.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get kyous by TXID sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at select from idf: %w", err)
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
			idf := IDFKyou{}
			idf.RepName = repName
			relatedTimeStr, createTimeStr, updateTimeStr := "", "", ""
			targetRepName := ""

			err = rows.Scan(
				&idf.IsDeleted,
				&idf.ID,
				&targetRepName,
				&idf.TargetFile,
				&relatedTimeStr,
				&createTimeStr,
				&idf.CreateApp,
				&idf.CreateDevice,
				&idf.CreateUser,
				&updateTimeStr,
				&idf.UpdateApp,
				&idf.UpdateDevice,
				&idf.UpdateUser,
				&idf.RepName,
				&idf.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan from idf: %w", err)
				return nil, err
			}

			// **ファイルの保存先（TARGET_REP_NAME）を捨てないこと。**
			// 空は「レコードと同じrepにファイルがある」の意味なので、空のまま渡す
			idf.TargetRepName = targetRepName
			if idf.TargetRepName == "." {
				idf.TargetRepName = ""
			}

			// 画像であるか判定
			idf.IsImage = isImage(idf.TargetFile)
			idf.IsVideo = isVideo(idf.TargetFile)

			idf.RelatedTime, err = time.Parse(sqlite3impl.TimeLayout, relatedTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse related time %s in idf: %w", relatedTimeStr, err)
				return nil, err
			}
			idf.CreateTime, err = time.Parse(sqlite3impl.TimeLayout, createTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse create time %s in idf: %w", createTimeStr, err)
				return nil, err
			}
			idf.UpdateTime, err = time.Parse(sqlite3impl.TimeLayout, updateTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse update time %s in idf: %w", updateTimeStr, err)
				return nil, err
			}

			kyou := Kyou{}
			kyou.IsDeleted = idf.IsDeleted
			kyou.ID = idf.ID
			kyou.RepName = idf.RepName
			kyou.RelatedTime = idf.RelatedTime
			kyou.DataType = idf.DataType
			kyou.CreateTime = idf.CreateTime
			kyou.CreateApp = idf.CreateApp
			kyou.CreateDevice = idf.CreateDevice
			kyou.CreateUser = idf.CreateUser
			kyou.UpdateTime = idf.UpdateTime
			kyou.UpdateApp = idf.UpdateApp
			kyou.UpdateUser = idf.UpdateUser
			kyou.UpdateDevice = idf.UpdateDevice
			kyou.IsImage = idf.IsImage
			kyou.IsVideo = idf.IsVideo

			kyous = append(kyous, kyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return kyous, nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetIDFKyousByTXID(ctx context.Context, txID string, userID string, device string) ([]IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_REP_NAME,
  TARGET_FILE,
  RELATED_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  ? AS REP_NAME,
  ? AS DATA_TYPE
FROM IDF
WHERE TX_ID = ?
AND USER_ID = ?
AND DEVICE = ?
`

	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	dataType := "idf"
	queryArgs := []any{
		repName,
		dataType,
		txID,
		userID,
		device,
	}

	gkill_log.LogSQL(ctx, sql)
	stmt, err := i.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get idf histories sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	rows, err := stmt.QueryContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at select from idf: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	idfKyous := []IDFKyou{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			idf := IDFKyou{}
			idf.RepName = repName
			relatedTimeStr, createTimeStr, updateTimeStr := "", "", ""
			targetRepName := ""

			err = rows.Scan(
				&idf.IsDeleted,
				&idf.ID,
				&targetRepName,
				&idf.TargetFile,
				&relatedTimeStr,
				&createTimeStr,
				&idf.CreateApp,
				&idf.CreateDevice,
				&idf.CreateUser,
				&updateTimeStr,
				&idf.UpdateApp,
				&idf.UpdateDevice,
				&idf.UpdateUser,
				&idf.RepName,
				&idf.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan from idf: %w", err)
				return nil, err
			}

			// ファイルのある rep の名前を捨てないこと。commit_tx が、これを元の DB へ保存する。
			// 空は「記録と同じ rep にある」の意味なので、空のまま渡す
			idf.TargetRepName = targetRepName
			if idf.TargetRepName == "." {
				idf.TargetRepName = ""
			}
			fileRepName := idf.TargetRepName
			if fileRepName == "" {
				fileRepName = repName
			}
			idf.FileURL = buildIDFFileURL(fileRepName, idf.TargetFile)

			// 画像であるか判定
			idf.IsImage = isImage(idf.TargetFile)
			idf.IsVideo = isVideo(idf.TargetFile)
			idf.IsAudio = isAudio(idf.TargetFile)
			idf.IsZip = isZip(idf.TargetFile)

			idf.RelatedTime, err = time.Parse(sqlite3impl.TimeLayout, relatedTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse related time %s in idf: %w", relatedTimeStr, err)
				return nil, err
			}
			idf.CreateTime, err = time.Parse(sqlite3impl.TimeLayout, createTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse create time %s in idf: %w", createTimeStr, err)
				return nil, err
			}
			idf.UpdateTime, err = time.Parse(sqlite3impl.TimeLayout, updateTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse update time %s in idf: %w", updateTimeStr, err)
				return nil, err
			}

			idfKyous = append(idfKyous, idf)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return idfKyous, nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) DeleteByTXID(ctx context.Context, txID string, userID string, device string) error {
	i.m.Lock()
	defer i.m.Unlock()
	sql := `
DELETE FROM IDF
WHERE TX_ID = ?
AND USER_ID = ?
AND DEVICE = ?
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := i.db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at delete temp idf kyou by TXID sql: %w", err)
		return err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := []any{
		txID,
		userID,
		device,
	}
	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at delete temp idf kyou by TXID sql: %w", err)
		return err
	}
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) GenerateThumbCache(ctx context.Context) error {
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) ClearThumbCache(userID string) error {
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) GenerateVideoCache(ctx context.Context) error {
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) ClearVideoCache(userID string) error {
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) ClearZipCache(userID string) error {
	return nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	return nil, fmt.Errorf("not implements idfKyouRepositoryTempSQLite3Impl.GetLatestDataRepositoryAddress")
}

func (i *idfKyouRepositoryTempSQLite3Impl) UnWrapTyped() ([]IDFKyouTempRepository, error) {
	return []IDFKyouTempRepository{i}, nil
}

func (i *idfKyouRepositoryTempSQLite3Impl) UnWrap() ([]Repository, error) {
	return []Repository{i}, nil
}
