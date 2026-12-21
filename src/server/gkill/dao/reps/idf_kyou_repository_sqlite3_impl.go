package reps

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/mux"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

const CURRENT_SCHEMA_VERSION_IDF_KYOU_REPOSITORY_SQLITE3IMPL_DAO = "1.0.0"

type idfKyouRepositorySQLite3Impl struct {
	repositoriesRef *GkillRepositories
	idDBFile        string
	contentDir      string
	rootAddress     string
	r               *mux.Router

	autoIDF   bool
	idfIgnore *[]string

	db          *sql.DB
	m           *sync.RWMutex
	fullConnect bool

	// cacheChange は gkill_id.db が前回のキャッシュ再構築から変わったかを見ます。
	// IDFは全rep種別の中で最も行数が多く（実データで数十万行）、
	// これが無いと update_cache のたびに全件のフルリビルドが走ります。
	cacheChange *dbFileChangeDetector

	fileServer     http.Handler
	thumbServer    http.Handler
	thumbGenerator ThumbGenerator
	videoServer    http.Handler
	videoGenerator VideoCacheGenerator
}

const DUIDLayout = "20060102T150405-0700"

type fileinfo struct {
	Filename string
	Lastmod  time.Time
}

// NewIDFDirRep はID管理DBと関連づいたディレクトリによるIDFKyouRepositoryの実装を返す。
// userID: リポジトリ所有ユーザ。派生キャッシュ(サムネ/動画/ZIP)のユーザ別分離に使う
// dir: 管理対象のディレクトリ
// dbFilename: ディレクトリと関連付けられたID管理DBファイル（通常は dir/.gkill/gkill_id.db。gkill_dao_manager.goが組み立てる）
// fullConnect: trueの場合DB接続を保持し続ける
// r: ファイルサーバーをハンドルするrouter。 /files/filepath.Base(dir)/ でハンドルされる
// autoIDF: trueにするとUpdateCacheのたびにIDF()（ID が未発行のファイルへのID割り当て）を実行する
// idfIgnore: autoIDFが有効なとき、idfの対象にしないファイル名パターン
// repositoriesRef: 全リポジトリ集約への参照（関連データ解決に使う）
func NewIDFDirRep(ctx context.Context, userID string, dir, dbFilename string, fullConnect bool, r *mux.Router, autoIDF bool, idfIgnore *[]string, repositoriesRef *GkillRepositories) (IDFKyouRepository, error) {
	filename := dbFilename

	db, err := sqlite3impl.OpenRepositoryDBConnection(ctx, filename, fullConnect)
	if err != nil {
		return nil, err
	}

	if isOld, oldVerDAO, err := checkAndResolveDataSchemaIDFKyouRepoisitorySQLite3Impl(ctx, db); err != nil {
		return nil, err
	} else if isOld {
		if oldVerDAO != nil {
			return oldVerDAO, nil
		} else {
			err = fmt.Errorf("error at load database schema %s", filename)
			return nil, err
		}
	}

	if gkill_options.Optimize {
		err = sqlite3impl.DeleteAllIndex(db)
		if err != nil {
			err = fmt.Errorf("error at delete all index %w", err)
			return nil, err
		}
	}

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
  UPDATE_USER NOT NULL 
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

	dbName := "IDF"
	latestIndexSQL := fmt.Sprintf(`CREATE INDEX IF NOT EXISTS INDEX_FOR_LATEST_DATA_REPOSITORY_ADDRESS ON %s(ID, UPDATE_TIME);`, sqlite3impl.QuoteIdent(dbName))
	gkill_log.LogSQL(ctx, latestIndexSQL)
	latestIndexStmt, err := db.PrepareContext(ctx, latestIndexSQL)
	if err != nil {
		err = fmt.Errorf("error at create index for latest data repository address at %s index statement %s: %w", dbName, filename, err)
		return nil, err
	}
	defer func() {
		err := latestIndexStmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	gkill_log.LogSQL(ctx, latestIndexSQL)
	_, err = latestIndexStmt.ExecContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at create %s index for latest data repository address to %s: %w", dbName, filename, err)
		return nil, err
	}

	// 時刻範囲検索と並び替えのための式インデックス。
	// GenerateFindSQLCommon が unixepoch(列) で比較・整列するので、
	// 式そのものに索引を付けないと全件スキャンになる。
	if err := sqlite3impl.EnsureUnixepochIndex(ctx, db, "IDF", "RELATED_TIME"); err != nil {
		return nil, err
	}

	if gkill_options.Optimize {
		err = sqlite3impl.Optimize(db)
		if err != nil {
			err = fmt.Errorf("error at optimize db %w", err)
			return nil, err
		}
	}

	if !fullConnect {
		err = db.Close()
		if err != nil {
			return nil, err
		}
		db = nil
	}

	rep := &idfKyouRepositorySQLite3Impl{
		repositoriesRef: repositoriesRef,
		idDBFile:        dbFilename,
		contentDir:      dir,
		rootAddress:     "/files/" + filepath.Base(dir) + "/",
		r:               r,
		autoIDF:         autoIDF,
		idfIgnore:       idfIgnore,
		db:              db,
		m:               &sync.RWMutex{},
		fullConnect:     fullConnect,
		cacheChange:     &dbFileChangeDetector{},
	}

	fs := http.FileServer(noDirFS{http.Dir(dir)})
	rep.fileServer = fs
	// thumb server wraps the base file server
	rep.thumbServer = NewThumbFileServer(userID, dir, fs)
	rep.thumbGenerator = rep.thumbServer.(ThumbGenerator)
	// video server wraps thumb server so that thumb requests keep working
	rep.videoServer = NewVideoFileServer(userID, dir, rep.thumbServer)
	rep.videoGenerator = rep.videoServer.(VideoCacheGenerator)

	return rep, nil
}

func (i *idfKyouRepositorySQLite3Impl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = i.UpdateCache(ctx)
		if err != nil {
			repName, _ := i.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	i.m.RLock()
	defer i.m.RUnlock()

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
  ? AS REP_NAME
FROM IDF
WHERE
`
	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	// DATA_TYPE はコンパイル時定数なので、SQLで取得する列に入れない。
	// `? AS DATA_TYPE` にすると、既知の値のために**1行ごとに文字列を確保**して
	// スキャンし直すことになる(実データでは数十万行ぶん)。Go側で代入すれば済む。
	dataType := "idf"
	queryArgs := []any{
		repName,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"TARGET_FILE"}
	ignoreFindWord := true
	// 結果は map[string][]Kyou に収めるので、SQL側で並べても順序は捨てられる。
	// 最終的な並び順は find_filter の Go 側ソートで決まる。
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}
	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at find kyou sql: %w", err)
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

	words := find_word.LowerWords(query.Words)
	notWords := find_word.LowerWords(query.NotWords)

	kyous := map[string][]Kyou{}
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
			)
			if err != nil {
				err = fmt.Errorf("error at scan from idf: %w", err)
				return nil, err
			}
			idf.DataType = dataType
			if targetRepName == "" || targetRepName == "." {
				targetRepName = repName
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

			// 判定OKであれば追加する
			// ファイルの内容を取得する
			var filename string
			if targetRepName == "" || targetRepName == repName {
				filename = filepath.Join(i.contentDir, idf.TargetFile)
			} else {
				// TARGET_REP_NAMEが別のIDFRepを指す場合、
				// そのRepのcontentDirとidf.TargetFileからパスを組み立てる。
				// GetPath(ctx, idf.ID)はターゲットRepのDBにidf.IDが存在しないため使えない。
				var targetIDFRep IDFKyouRepository
				for _, idfRep := range i.repositoriesRef.IDFKyouReps {
					idfRepName, err := idfRep.GetRepName(ctx)
					if err != nil {
						return nil, fmt.Errorf("error at get rep name: %w", err)
					}
					if idfRepName == targetRepName {
						targetIDFRep = idfRep
						break
					}
				}
				if targetIDFRep == nil {
					// 対象IDFRepが見つからない場合（ディレクトリリネーム後など）は
					// 自身のcontentDirにフォールバックする。
					// DBファイルはディレクトリと一緒に移動するため、
					// ファイルは現在のcontentDir内に存在する可能性が高い。
					// FileURLも現在のRepNameで構築し直す。
					filename = filepath.Join(i.contentDir, idf.TargetFile)
					targetRepName = repName
				} else {
					// GetPath("") はidDBFileパスを返す。
					// idDBFile = contentDir/.gkill/gkill_id.db なので
					// contentDir = Dir(Dir(idDBFile))
					dbPath, err := targetIDFRep.GetPath(ctx, "")
					if err != nil {
						continue
					}
					targetContentDir := filepath.Dir(filepath.Dir(dbPath))
					filename = filepath.Join(targetContentDir, idf.TargetFile)
				}
			}

			match := true
			if query.HasWordFilter() {
				match = find_word.MatchLoweredWords(findWordTextOfIDFKyou(ctx, idf.TargetFile, filename), findWordIDOf(query, idf.ID), words, notWords, query.WordsAnd)
			}

			if match {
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

				// 空スライスの事前確保はしない。存在しないキーへのappendはnilスライスに対して働くので
				// 結果は同じで、レコード1件につき1回の無駄な確保(実データで数十万回)が消える。
				// 同じ整理は dao/reps/repositories.go の集約側では既に済んでいる。
				kyous[kyou.ID] = append(kyous[kyou.ID], kyou)
			}
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return kyous, nil
}

func (i *idfKyouRepositorySQLite3Impl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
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
WHERE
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
	}

	ids := []string{id}
	query := &find.FindQuery{
		IDs:            ids,
		OnlyLatestData: updateTime == nil,
		UpdateTime:     updateTime,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	// GenerateFindSQLCommon は query.OnlyLatestData を読まず、この引数しか見ない。
	// false のままだと updateTime 未指定のときに **そのIDの全バージョンを無順序・無制限に読み**、
	// 下の kyous[0] が格納順の先頭(多くの場合いちばん古いバージョン)を返してしまう。
	// バージョンの数だけスキャンするので遅くもある。Tag / Text では既に同じ修正が入っている。
	onlyLatestData := updateTime == nil
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"TARGET_FILE"}
	ignoreFindWord := true
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		err = fmt.Errorf("error at generate find sql common: %w", err)
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get kyou sql: %w", err)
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

func (i *idfKyouRepositorySQLite3Impl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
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
WHERE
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
	}

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"TARGET_FILE"}
	ignoreFindWord := true
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		err = fmt.Errorf("error at generate find sql common: %w", err)
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get kyou histories sql: %w", err)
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

func (i *idfKyouRepositorySQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	if id == "" {
		return i.idDBFile, nil
	}
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return "", err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
	sql := `
SELECT 
  IS_DELETED,
  ID,
  TARGET_REP_NAME,
  TARGET_FILE,
  ? AS REP_NAME,
  ? AS DATA_TYPE
FROM IDF
WHERE
`
	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return "", err
	}

	dataType := "idf"

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}
	queryArgs := []any{
		repName,
		dataType,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"ID"}
	ignoreFindWord := false
	appendOrderBy := true
	findWordUseLike := false
	ignoreCase := false
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return "", err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get path sql: %w", err)
		return "", err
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
		return "", err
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
			return "", ctx.Err()
		default:
			idf := IDFKyou{}
			idf.RepName = repName

			err = rows.Scan(&idf.IsDeleted,
				&idf.ID,
				&idf.TargetRepName,
				&idf.TargetFile,
				&idf.RepName,
				&idf.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan from idf: %w", err)
				return "", err
			}

			idf.FileURL = buildIDFFileURL(idf.TargetRepName, idf.TargetFile)

			// 画像であるか判定
			idf.IsImage = isImage(idf.TargetFile)
			idf.IsVideo = isVideo(idf.TargetFile)
			idf.IsAudio = isAudio(idf.TargetFile)
			idf.IsZip = isZip(idf.TargetFile)
			idfKyous = append(idfKyous, idf)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return "", err
	}

	if len(idfKyous) == 0 {
		repName, _ := i.GetRepName(ctx)
		err := fmt.Errorf("not found %s in %s", id, repName)
		return "", err
	}
	slices.SortFunc(idfKyous, func(a, b IDFKyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})
	filename := filepath.Join(i.contentDir, idfKyous[0].TargetFile)
	return filename, nil
}

func (i *idfKyouRepositorySQLite3Impl) UpdateCache(ctx context.Context) error {
	// NOTE: Do not hold i.m while running IDF (long-running + it calls read APIs and per-row writers).
	if i.autoIDF {
		err := i.IDF(ctx)
		if err != nil {
			repName, _ := i.GetRepName(ctx)
			err = fmt.Errorf("error at idf %s: %w", repName, err)
			return err
		}
	}
	// IDFのあとに観測する。autoIDFで新しいファイルを取り込んだ場合も
	// その結果を含めて「変わったかどうか」を判定できる。
	i.cacheChange.refresh(i.idDBFile)
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) LastUpdateCacheChanged() bool {
	return i.cacheChange.lastChanged()
}

// CommitCacheRebuild は上位のキャッシュrepが再構築に成功したときに呼ばれます。
func (i *idfKyouRepositorySQLite3Impl) CommitCacheRebuild() {
	i.cacheChange.commit()
}

// IndexUpdatedAt はファイルごとの ID を記録する索引（gkill_id.db）が最後に更新された時刻を返します。
//
// rep ディレクトリへ置いただけのファイルは、UpdateCache が IDF() を走らせるまで
// 検索に出てきません。それは仕様ですが、**警告も出ないので「0件」が
// 「まだ取り込んでいない」なのか「本当に無い」なのか区別できませんでした**
// （2巡目の指摘）。検索のたびにディレクトリを全件スキャンしてID が未発行のファイルを数えるのは
// 実データの規模（数十万行）では論外なので、いつ更新されたかだけを出して呼び出し側に判断させます。
func (i *idfKyouRepositorySQLite3Impl) IndexUpdatedAt(ctx context.Context) (time.Time, error) {
	info, err := os.Stat(i.idDBFile)
	if err != nil {
		return time.Time{}, fmt.Errorf("error at stat idf index file %s: %w", i.idDBFile, err)
	}
	return info.ModTime(), nil
}

func (i *idfKyouRepositorySQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	return filepath.Base(i.contentDir), nil
}

// resolveTargetRepName はDBから読み出したTARGET_REP_NAMEを有効なRep名に解決する。
// 空または"."の場合は現在のrepNameを返す。
// 現在の各IDFRepに存在しない名前（DVNFリネーム後の旧名など）の場合もrepNameにフォールバックする。
func (i *idfKyouRepositorySQLite3Impl) resolveTargetRepName(ctx context.Context, targetRepName, repName string) (string, error) {
	if targetRepName == "" || targetRepName == "." || targetRepName == repName {
		return repName, nil
	}
	for _, idfRep := range i.repositoriesRef.IDFKyouReps {
		idfRepName, err := idfRep.GetRepName(ctx)
		if err != nil {
			return "", fmt.Errorf("error at get rep name: %w", err)
		}
		if idfRepName == targetRepName {
			return targetRepName, nil
		}
	}
	return repName, nil
}

func (i *idfKyouRepositorySQLite3Impl) Close(ctx context.Context) error {
	i.m.Lock()
	defer i.m.Unlock()
	if i.fullConnect {
		return i.db.Close()
	}
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) FindIDFKyou(ctx context.Context, query *find.FindQuery) ([]IDFKyou, error) {
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = i.UpdateCache(ctx)
		if err != nil {
			repName, _ := i.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	i.m.RLock()
	defer i.m.RUnlock()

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
WHERE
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
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	var onlyLatestData bool
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"TARGET_FILE"}
	ignoreFindWord := true
	appendOrderBy := true
	findWordUseLike := true
	ignoreCase := true

	onlyLatestData = query.OnlyLatestData
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)

	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at find idf kyou sql: %w", err)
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

	words := find_word.LowerWords(query.Words)
	notWords := find_word.LowerWords(query.NotWords)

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

			// targetRepNameを解決（DVNFリネーム後の旧名にフォールバック対応）
			targetRepName, err = i.resolveTargetRepName(ctx, targetRepName, repName)
			if err != nil {
				return nil, err
			}

			// 対象IDFRepsからファイルURLを取得（targetRepName解決後に構築）
			idf.FileURL = buildIDFFileURL(targetRepName, idf.TargetFile)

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

			// 判定OKであれば追加する
			// ファイルの内容を取得する
			if idf.RepName != repName && idf.RepName != "" {
				continue
			}

			idf.ContentPath = filepath.Join(i.contentDir, idf.TargetFile)
			if err != nil {
				err = fmt.Errorf("error at get path %s: %w", idf.ID, err)
				return nil, err
			}

			filename := filepath.Join(i.contentDir, idf.TargetFile)

			match := true
			if query.HasWordFilter() {
				match = find_word.MatchLoweredWords(findWordTextOfIDFKyou(ctx, idf.TargetFile, filename), findWordIDOf(query, idf.ID), words, notWords, query.WordsAnd)
			}

			if match {
				idfKyous = append(idfKyous, idf)
			}
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return idfKyous, nil
}

func (i *idfKyouRepositorySQLite3Impl) GetIDFKyou(ctx context.Context, id string, updateTime *time.Time) (*IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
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
WHERE 
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs:            ids,
		OnlyLatestData: updateTime == nil,
		UpdateTime:     updateTime,
	}

	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	dataType := "idf"
	queryArgs := []any{
		repName,
		dataType,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	// GenerateFindSQLCommon は query.OnlyLatestData を読まず、この引数しか見ない（デフォルト false のままだと最も古いバージョンを返す）。
	onlyLatestData := query.OnlyLatestData
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"ID"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := false
	ignoreCase := false
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get idf kyou sql: %w", err)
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

			// targetRepNameを解決（DVNFリネーム後の旧名にフォールバック対応）
			targetRepName, err = i.resolveTargetRepName(ctx, targetRepName, repName)
			if err != nil {
				return nil, err
			}

			idf.ContentPath = filepath.Join(i.contentDir, idf.TargetFile)
			if err != nil {
				err = fmt.Errorf("error at get path %s: %w", idf.ID, err)
				return nil, err
			}

			// 対象IDFRepsからファイルURLを取得（targetRepName解決後に構築）
			idf.FileURL = buildIDFFileURL(targetRepName, idf.TargetFile)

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
	if len(idfKyous) == 0 {
		return nil, nil
	}
	// 最新版に絞ってもrepをまたいだ同じバージョンが複数返りうるので、UpdateTimeが最大のものを選ぶ。
	// 格納順の先頭を返すと、どれが返るかがSQLiteの都合で決まってしまう。
	latestIDFKyou := slices.MaxFunc(idfKyous, func(a IDFKyou, b IDFKyou) int {
		return a.UpdateTime.Compare(b.UpdateTime)
	})
	return &latestIDFKyou, nil
}

func (i *idfKyouRepositorySQLite3Impl) GetIDFKyouByTargetFile(ctx context.Context, targetFile string) (*IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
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
WHERE TARGET_FILE IN (?, ?)
  AND UPDATE_TIME = ( SELECT UPDATE_TIME FROM IDF AS INNER_TABLE WHERE INNER_TABLE.ID = IDF.ID ORDER BY datetime(INNER_TABLE.UPDATE_TIME) DESC LIMIT 1 )
ORDER BY datetime(UPDATE_TIME) DESC
`

	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	// TARGET_FILEはOS依存の区切り文字で格納されている可能性があるため両方で検索する
	slashPath := filepath.ToSlash(targetFile)
	backslashPath := strings.ReplaceAll(slashPath, "/", "\\")

	dataType := "idf"
	queryArgs := []any{
		repName,
		dataType,
		slashPath,
		backslashPath,
	}

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get idf kyou by target file sql: %w", err)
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

			// 削除済みの最新データは対象外
			if idf.IsDeleted {
				continue
			}

			// targetRepNameを解決（DVNFリネーム後の旧名にフォールバック対応）
			targetRepName, err = i.resolveTargetRepName(ctx, targetRepName, repName)
			if err != nil {
				return nil, err
			}

			idf.ContentPath = filepath.Join(i.contentDir, idf.TargetFile)

			// 対象IDFRepsからファイルURLを取得（targetRepName解決後に構築）
			idf.FileURL = buildIDFFileURL(targetRepName, idf.TargetFile)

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

			return &idf, nil
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return nil, nil
}

func (i *idfKyouRepositorySQLite3Impl) GetIDFKyouHistories(ctx context.Context, id string) ([]IDFKyou, error) {
	i.m.RLock()
	defer i.m.RUnlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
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
WHERE 
`

	ids := []string{id}
	query := &find.FindQuery{
		IDs: ids,
	}

	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at idf : %w", err)
		return nil, err
	}

	dataType := "idf"
	queryArgs := []any{
		repName,
		dataType,
	}

	tableName := "IDF"
	tableNameAlias := "IDF"
	whereCounter := 0
	onlyLatestData := false
	relatedTimeColumnName := "RELATED_TIME"
	findWordTargetColumns := []string{"ID"}
	ignoreFindWord := false
	appendOrderBy := false
	findWordUseLike := false
	ignoreCase := false
	commonWhereSQL, err := sqlite3impl.GenerateFindSQLCommon(query, tableName, tableNameAlias, &whereCounter, onlyLatestData, relatedTimeColumnName, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return nil, err
	}

	sql += commonWhereSQL

	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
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

			// targetRepNameを解決（DVNFリネーム後の旧名にフォールバック対応）
			targetRepName, err = i.resolveTargetRepName(ctx, targetRepName, repName)
			if err != nil {
				return nil, err
			}

			idf.ContentPath = filepath.Join(i.contentDir, idf.TargetFile)
			if err != nil {
				err = fmt.Errorf("error at get path %s: %w", idf.ID, err)
				return nil, err
			}

			// 対象IDFRepsからファイルURLを取得（targetRepName解決後に構築）
			idf.FileURL = buildIDFFileURL(targetRepName, idf.TargetFile)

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

func (i *idfKyouRepositorySQLite3Impl) IDF(ctx context.Context) error {
	// NOTE: IDF internally calls FindIDFKyou (RLock) and per-row writers (Lock).
	// Holding i.m.Lock here would deadlock (Lock -> RLock) and also blocks readers for a long time.
	allIDFKyous, err := i.FindIDFKyou(ctx, &find.FindQuery{})
	if err != nil {
		err = fmt.Errorf("error at find idf kyou: %w", err)
		return err
	}

	contentDirAbs, err := filepath.Abs(i.contentDir)
	if err != nil {
		err = fmt.Errorf("error at get abs path %s: %w", i.contentDir, err)
		return err
	}
	contentDirAbs = filepath.Clean(contentDirAbs)
	contentDirAbs = filepath.ToSlash(contentDirAbs)
	// 対象内のファイルfullPath
	existFileInfos := map[string]fileinfo{}
	err = filepath.WalkDir(contentDirAbs, fs.WalkDirFunc(func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		path = filepath.ToSlash(path)
		path = strings.TrimPrefix(path, contentDirAbs+"/")
		for _, ignore := range *i.idfIgnore {
			if filepath.Base(path) == ignore {
				return nil
			}
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		info.ModTime()
		existFileInfos[path] = fileinfo{
			Filename: path,
			Lastmod:  info.ModTime(),
		}
		return nil
	}))
	if err != nil {
		err = fmt.Errorf("error at walk dir at %s: %w", contentDirAbs, err)
		return err
	}

	// まだidfされていないやつをリストアップする
	existing := map[string]struct{}{}
	for _, idf := range allIDFKyous {
		existing[idf.TargetFile] = struct{}{}
	}

	idfTargetList := map[string]struct{}{}
	for path := range existFileInfos {
		if _, ok := existing[path]; !ok {
			idfTargetList[path] = struct{}{}
		}
	}

	// 対象をidfする
	idfKyous := []IDFKyou{}
	now := time.Now()
	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name: %w", err)
		return err
	}

	for idfTargetFileName := range idfTargetList {
		lastMod := now
		// existFileInfos のキーは fileinfo.Filename と同じ値 (上の WalkDir で
		// path をキーにも Filename にも入れている) なので、キーで直接引ける。
		// idfTargetList は existFileInfos の部分集合であり、
		// 全件スキャンするとファイル数の二乗になる。初回IDFでは配下の全ファイルが対象になる。
		if existFileInfo, ok := existFileInfos[idfTargetFileName]; ok {
			lastMod = existFileInfo.Lastmod
		}

		trimedFileName := filepath.Clean(idfTargetFileName)
		trimedFileName = filepath.ToSlash(trimedFileName)
		trimedFileName = strings.TrimPrefix(trimedFileName, contentDirAbs)
		trimedFileName = strings.TrimPrefix(trimedFileName, "/")
		if trimedFileName == "" {
			continue
		}
		if i.isDUID(trimedFileName) {
			id, time, err := i.parseDUID(trimedFileName)
			if err != nil {
				err = fmt.Errorf("error at parseDUID %s:%w", trimedFileName, err)
				return err
			}
			idfKyous = append(idfKyous, newAutoImportedIDFKyou(id.String(), repName, trimedFileName, time, now))
		} else {
			idfKyous = append(idfKyous, newAutoImportedIDFKyou(sqlite3impl.GenerateNewID(), repName, trimedFileName, lastMod, now))
		}
	}

	err = i.addIDFKyouInfos(ctx, idfKyous)
	if err != nil {
		err = fmt.Errorf("error at add idf kyou infos: %w", err)
		return err
	}
	return nil
}

// newAutoImportedIDFKyou は IDF（ファイルの自動取り込み）が見つけたファイル1つぶんの記録を作る。
// 作成・更新の欄は「アプリ・利用者とも "idf"、端末は空」で両方を揃える。
// 以前は更新の側だけ利用者と端末が逆（利用者が空・端末が "idf"）になっていた。
func newAutoImportedIDFKyou(id string, repName string, targetFile string, relatedTime time.Time, now time.Time) IDFKyou {
	return IDFKyou{
		IsDeleted:    false,
		ID:           id,
		RepName:      repName,
		RelatedTime:  relatedTime,
		DataType:     "idf",
		CreateTime:   now,
		CreateApp:    "idf",
		CreateDevice: "",
		CreateUser:   "idf",
		UpdateTime:   now,
		UpdateApp:    "idf",
		UpdateDevice: "",
		UpdateUser:   "idf",
		TargetFile:   targetFile,
	}
}

// idfBatchChunkSize は addIDFKyouInfos が1トランザクションにまとめる件数。
// 初回IDFでは配下の全ファイルが対象になるので、全件を1トランザクションにすると
// journal_mode=DELETE のジャーナルが大きくなり、その間ずっと読み手を止めてしまう。
const idfBatchChunkSize = 1000

// addIDFKyouInfos は IDF() 専用の一括登録。
//
// AddIDFKyouInfo を1件ずつ呼ぶと、1件ごとに
// 接続確立(PRAGMA)・PrepareContext・Lock/Unlock を払ううえ、
// トランザクション無しのINSERTなので journal_mode=DELETE では
// 1行ごとにジャーナル作成→fsync→削除が走る。
// チャンクごとに1回だけまとめて払う。
//
// IDF() は登録済みを existing マップでスキップし、何度実行しても同じ結果になる作りなので、
// チャンク単位でロールバックしても、次回の IDF() で埋め直される。
func (i *idfKyouRepositorySQLite3Impl) addIDFKyouInfos(ctx context.Context, idfKyous []IDFKyou) error {
	for chunk := range slices.Chunk(idfKyous, idfBatchChunkSize) {
		err := i.addIDFKyouInfoChunk(ctx, chunk)
		if err != nil {
			return err
		}
	}
	return nil
}

// addIDFKyouInfoChunk は idfKyous を1トランザクションで書き込む。
// 途中で失敗したらチャンクごと巻き戻すので、中途半端な行は残らない。
func (i *idfKyouRepositorySQLite3Impl) addIDFKyouInfoChunk(ctx context.Context, idfKyous []IDFKyou) error {
	if len(idfKyous) == 0 {
		return nil
	}

	// ロックを取る前に済ませる。GetRepName はDBを触らない。
	repName, err := i.GetRepName(ctx)
	if err != nil {
		return err
	}

	i.m.Lock()
	defer i.m.Unlock()

	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		err = fmt.Errorf("error at begin: %w", err)
		return err
	}
	isCommitted := false
	defer func() {
		if !isCommitted {
			err := tx.Rollback()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Error, "error at rollback at add idf kyou infos", "error", fmt.Sprintf("%q", err))
			}
		}
	}()

	insertSQL := `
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
  UPDATE_USER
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
  ?
);`
	gkill_log.LogSQL(ctx, insertSQL)
	stmt, err := tx.PrepareContext(ctx, insertSQL)
	if err != nil {
		err = fmt.Errorf("error at add idf sql: %w", err)
		return err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	for _, idfKyou := range idfKyous {
		// ファイルがこのid.dbと同じフォルダにある場合はTARGET_REP_NAMEを空にする。
		// 空にすることでDVNFによるフォルダリネーム後も正しく解決できる。
		targetRepNameForDB := idfKyou.RepName
		if targetRepNameForDB == repName || targetRepNameForDB == "" {
			targetRepNameForDB = ""
		}

		queryArgs := []any{
			idfKyou.IsDeleted,
			idfKyou.ID,
			targetRepNameForDB,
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
		}

		gkill_log.LogSQLQuery(ctx, insertSQL, queryArgs)
		_, err = stmt.ExecContext(ctx, queryArgs...)
		if err != nil {
			err = fmt.Errorf("error at insert in to idf %s: %w", idfKyou.ID, err)
			return err
		}
	}

	errCommit := tx.Commit()
	if errCommit != nil {
		err = fmt.Errorf("error at commit: %w", errCommit)
		return err
	}
	isCommitted = true
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) AddIDFKyouInfo(ctx context.Context, idfKyou IDFKyou) error {
	i.m.Lock()
	defer i.m.Unlock()
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}
	// 自 rep の名前は TARGET_REP_NAME を空にする判定に使う（下の insertIDFKyouRow のコメント）。
	ownRepName, err := i.GetRepName(ctx)
	if err != nil {
		return err
	}
	return insertIDFKyouRow(ctx, db, idfKyou, ownRepName)
}

// insertIDFKyouRow は IDFKyou を1行 INSERT する。仕様は AddIDFKyouInfo と同じで、書き込み先だけを引数で受ける。
//
// rep 自身の接続（AddIDFKyouInfo）にも、commit_tx が書き込み rep のファイルを ATTACH した1接続の
// トランザクション（commit_tx.go）にも同じ SQL を打てるようにするための切り出し。
// INSERT の列と検査はここだけに置き、AddXxxInfo 側へ複製しないこと（ずれると tx 経由の追記だけ正しく動かなくなる）。
func insertIDFKyouRow(ctx context.Context, db sqlite3impl.Preparer, idfKyou IDFKyou, ownRepName string) error {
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
  UPDATE_USER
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
  ?
);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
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

	// ファイルがこのid.dbと同じフォルダにある場合はTARGET_REP_NAMEを空にする。
	// 空にすることでDVNFによるフォルダリネーム後も正しく解決できる。
	// ownRepName は書き込み先 rep 自身の名前（AddIDFKyouInfo / commit_tx が GetRepName で取って渡す）。
	targetRepNameForDB := idfKyou.RepName
	if targetRepNameForDB == ownRepName || targetRepNameForDB == "" {
		targetRepNameForDB = ""
	}

	queryArgs := []any{
		idfKyou.IsDeleted,
		idfKyou.ID,
		targetRepNameForDB,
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
	}

	gkill_log.LogSQLQuery(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at insert in to idf %s: %w", idfKyou.ID, err)
		return err
	}
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) isDUID(filename string) bool {
	base := filepath.Base(filename)
	ext := filepath.Ext(base)
	withoutExt := base[:len(base)-len(ext)]
	_, _, err := i.parseDUID(withoutExt)
	return err == nil
}

func (i *idfKyouRepositorySQLite3Impl) parseDUID(str string) (id uuid.UUID, t time.Time, err error) {
	if len(str) != len(DUIDLayout)+36*len("_") {
		err := fmt.Errorf("%s is not duid", str)
		return uuid.UUID{}, time.Time{}, err
	}
	timestr := str[:len(DUIDLayout)]
	idstr := str[len("_")+len(DUIDLayout):]

	id, err = uuid.Parse(idstr)
	if err != nil {
		err = fmt.Errorf("failed to parse uuid %s: %w", idstr, err)
		return uuid.UUID{}, time.Time{}, err
	}
	t, err = time.Parse(DUIDLayout, timestr)
	if err != nil {
		err = fmt.Errorf("failed to parse time %s: %w", timestr, err)
		return uuid.UUID{}, time.Time{}, err
	}
	return id, t, nil
}

func (i *idfKyouRepositorySQLite3Impl) HandleFileServe(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	thumb := q.Get("thumb")

	// 1) thumb クエリがある場合は必ず thumbServer（画像サムネ/動画poster）
	if thumb != "" && i.thumbServer != nil {
		i.thumbServer.ServeHTTP(w, r)
		return
	}

	// 2) それ以外は videoServer（互換動画キャッシュの生成＆配信）
	if i.videoServer != nil {
		i.videoServer.ServeHTTP(w, r)
		return
	}

	// 3) fallback
	if i.thumbServer != nil {
		i.thumbServer.ServeHTTP(w, r)
		return
	}

	http.FileServer(noDirFS{http.Dir(i.contentDir)}).ServeHTTP(w, r)
}

// noDirFS はディレクトリへのアクセスを拒否する http.FileSystem ラッパー。
// ディレクトリが要求された場合は os.ErrNotExist を返し、
// http.FileServer が 404 を返すようにする。
type noDirFS struct {
	base http.FileSystem
}

func (n noDirFS) Open(name string) (http.File, error) {
	f, err := n.base.Open(name)
	if err != nil {
		return nil, err
	}
	stat, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	if stat.IsDir() {
		f.Close()
		return nil, os.ErrNotExist
	}
	return f, nil
}

func isImage(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".apng",
		".avif",
		".gif",
		".jpg",
		".jpeg",
		".jfif",
		".pjpeg",
		".pjp",
		".png",
		".svg",
		".webp",
		".bmp",
		".ico",
		".cur",
		".tif",
		".tiff",
		".tga",
		".dds",
		".heif",
		".heic",
		".jpe",
		".jif",
		".jfi",
		".jp2",
		".j2k",
		".jpf",
		".jpx",
		".jpm",
		".mj2",
		".xpm",
		".wbmp",
		".xbm",
		".pcx",
		".pnm",
		".pgm",
		".pbm",
		".ppm",
		".pam",
		".pfm":
		return true
	}
	return false
}

func isVideo(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".mp4",
		".webm",
		".avi",
		".mov",
		".mpg",
		".mpeg",
		".mkv",
		".flv",
		".asf",
		".f4v",
		".m4v",
		".3gp",
		".3g2",
		".3gp2",
		".3gpp",
		".ogv",
		".ogm",
		".ts",
		".vob",
		".rm",
		".rmvb",
		".wmv",
		".mks",
		".mk3d":
		return true
	}
	return false
}

func isAudio(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case
		".mp3",
		".aac",
		".m4a",
		".m4b",
		".m4p",
		".m4r",
		".ogg",
		".oga",
		".spx",
		".opus",
		".flac",
		".wav",
		".weba",
		".mka",
		".wma":
		return true
	}
	return false
}

func isZip(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case ".zip",
		".cbz":
		return true
	}
	return false
}

func isText(filename string) bool {
	ext := strings.ToLower(filepath.Ext(filename))
	switch ext {
	case
		".txt", ".text", ".log", ".csv", ".tsv",
		".md", ".markdown", ".rst", ".adoc", ".asciidoc",
		".json", ".jsonc", ".json5", ".yaml", ".yml", ".toml",
		".ini", ".cfg", ".conf", ".env", ".properties",
		".go", ".py", ".js", ".ts", ".jsx", ".tsx",
		".java", ".kt", ".kts", ".c", ".h", ".cpp", ".cc",
		".cxx", ".hpp", ".cs", ".rb", ".php", ".swift", ".rs",
		".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd",
		".html", ".htm", ".xhtml", ".css", ".scss", ".sass", ".less",
		".vue", ".svelte", ".xml", ".tex", ".bib",
		".diff", ".patch", ".sql", ".r", ".lua", ".vim",
		".dockerfile", ".makefile", ".gitignore", ".gitattributes", ".editorconfig":
		return true
	}
	return false
}

// IsTextPublic は外部パッケージからisText判定を利用するための公開関数
func IsTextPublic(filename string) bool {
	return isText(filename)
}

// IsImagePublic は外部パッケージからisImage判定を利用するための公開関数
func IsImagePublic(filename string) bool {
	return isImage(filename)
}

// IsVideoPublic は外部パッケージからisVideo判定を利用するための公開関数
func IsVideoPublic(filename string) bool {
	return isVideo(filename)
}

// IsAudioPublic は外部パッケージからisAudio判定を利用するための公開関数
func IsAudioPublic(filename string) bool {
	return isAudio(filename)
}

// 一括生成でつくるサムネイルの寸法。クライアントが要求する ?thumb=400x400 と揃える。
const (
	batchThumbWidth  = 400
	batchThumbHeight = 400
)

// derivedCacheTarget は派生キャッシュ（サムネイル・互換動画）の生成対象1件。
type derivedCacheTarget struct {
	rel     string
	isVideo bool
}

// derivedCacheBatchSem は一括生成のファイル単位の並列数を抑えます。
//
// threads.Go は使えません。rep単位のファンアウトが既に threads.Go のスロットを
// 保持しており、その内側でさらに取ると入れ子になってプールが枯渇します（ADR-0206）。
// スロットを取らない専用のセマフォなら入れ子にならず、rep数によらず総量も抑えられます。
//
// 実際に重い処理（画像デコード・ffmpeg）は thumbSem / videoSem が別に同時実行数を制限するので、
// ここはその手前まで仕事を並べておくための枠です。逐次にすると、
// 新しいファイルが1つのrepに偏っているとき thumbSem が1件ぶんしか埋まりません。
var derivedCacheBatchSem = make(chan struct{}, max(1, runtime.NumCPU()))

// goForDerivedCacheBatch は派生キャッシュの生成1件を、上限のある並列数で走らせます。
func goForDerivedCacheBatch(wg *sync.WaitGroup, fn func()) {
	derivedCacheBatchSem <- struct{}{}
	wg.Go(func() {
		defer func() { <-derivedCacheBatchSem }()
		fn()
	})
}

// derivedCacheIgnoreNameCase はディレクトリ列挙の結果を大文字小文字を無視して引くかどうか。
//
// 索引に入っている綴りと実ファイル名の大小が食い違っていても、
// os.Stat は Windows / macOS では見つけていた。列挙に置き換えたことで
// 引けなくなると、そのファイルのサムネイルだけがエラーも警告も無く作られなくなる。
//
// テストから切り替えられるよう定数ではなく変数にしている。
var derivedCacheIgnoreNameCase = runtime.GOOS == "windows" || runtime.GOOS == "darwin"

// findTargetFilesForDerivedCache は派生キャッシュの生成対象を集めるためだけの軽い問い合わせです。
//
// FindIDFKyou を使わないのは、あちらが1行ごとに時刻3本を time.Parse し、配信URLを組み立て、
// TARGET_REP_NAME を解決したうえで関連時刻の降順に整列するからです。
// 一括生成が要るのは対象ファイルの相対パスだけで、それ以外は行数ぶん作って捨てることになります。
// 並び順も要りません。
func (i *idfKyouRepositorySQLite3Impl) findTargetFilesForDerivedCache(ctx context.Context) ([]string, error) {
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}

	i.m.RLock()
	defer i.m.RUnlock()

	// 削除済みの行も対象に含める。派生キャッシュは実ファイルがあるかどうかで決まり、
	// 索引の論理削除とは関係が無い（FindIDFKyou に空の検索条件を渡していたときと同じ集合）。
	sql := `SELECT DISTINCT TARGET_FILE FROM IDF`
	gkill_log.LogSQL(ctx, sql)
	rows, err := db.QueryContext(ctx, sql)
	if err != nil {
		return nil, fmt.Errorf("error at select target file from idf: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	targetFiles := []string{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
		}
		targetFile := ""
		if err := rows.Scan(&targetFile); err != nil {
			return nil, fmt.Errorf("error at scan target file from idf: %w", err)
		}
		targetFiles = append(targetFiles, targetFile)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("error at scan target file from idf: %w", err)
	}
	return targetFiles, nil
}

// collectDerivedCacheTargets は IDF の索引から派生キャッシュの生成対象を集めます。
// 同じファイルが複数行に出るので、リポジトリ内の相対パスで重複を排除します。
func (i *idfKyouRepositorySQLite3Impl) collectDerivedCacheTargets(ctx context.Context, want func(rel string) bool) ([]derivedCacheTarget, error) {
	targetFiles, err := i.findTargetFilesForDerivedCache(ctx)
	if err != nil {
		return nil, err
	}

	targets := make([]derivedCacheTarget, 0, len(targetFiles))
	seen := make(map[string]struct{}, len(targetFiles))
	for _, targetFile := range targetFiles {
		rel := strings.TrimPrefix(filepath.ToSlash(targetFile), "/")
		if rel == "" || !want(rel) {
			continue
		}
		if _, exist := seen[rel]; exist {
			continue
		}
		seen[rel] = struct{}{}
		targets = append(targets, derivedCacheTarget{rel: rel, isVideo: isVideo(rel)})
	}
	return targets, nil
}

// eachExistingTargetFile は生成対象を親ディレクトリごとにまとめて列挙し、
// 実体のあるものだけ fn へ渡します。
//
// 1件ずつ os.Stat しないのは、派生キャッシュのファイル名にファイルサイズが要るからといって
// 数十万回の stat を外付けストレージへ投げると、それだけで数十分の待ちになるため。
// Windows の os.ReadDir は列挙の結果からサイズまで返す（DirEntry.Info() が
// 追加の syscall を伴わない）ので、親ディレクトリ1回の列挙で同じ情報が揃う。
// 数万件のリポジトリで数十秒かかっていたものが数十ミリ秒で済む。
func (i *idfKyouRepositorySQLite3Impl) eachExistingTargetFile(ctx context.Context, targets []derivedCacheTarget, fn func(target derivedCacheTarget, st os.FileInfo)) {
	byDir := map[string][]derivedCacheTarget{}
	dirOrder := []string{}
	for _, target := range targets {
		dir := path.Dir(target.rel)
		if _, exist := byDir[dir]; !exist {
			dirOrder = append(dirOrder, dir)
		}
		byDir[dir] = append(byDir[dir], target)
	}

	for _, dir := range dirOrder {
		select {
		case <-ctx.Done():
			return
		default:
		}

		// SecureJoin は rootDir 自身を返さないので、直下は自分で組み立てる
		absDir := i.contentDir
		if dir != "." && dir != "" {
			joined, ok := SecureJoin(i.contentDir, dir)
			if !ok {
				continue
			}
			absDir = joined
		}

		entries, err := os.ReadDir(absDir)
		if err != nil {
			// 索引にあってもディレクトリごと消えていることがある（IDFの索引は追加専用）
			continue
		}

		infoByName := make(map[string]os.FileInfo, len(entries))
		infoByLowerName := map[string]os.FileInfo{}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				continue
			}
			// シンボリックリンクは列挙の情報がリンク自身を指すので、実体を見に行く
			if entry.Type()&fs.ModeSymlink != 0 {
				resolved, err := os.Stat(filepath.Join(absDir, entry.Name()))
				if err != nil || resolved.IsDir() {
					continue
				}
				info = resolved
			}
			infoByName[entry.Name()] = info
			if derivedCacheIgnoreNameCase {
				infoByLowerName[strings.ToLower(entry.Name())] = info
			}
		}

		for _, target := range byDir[dir] {
			base := path.Base(target.rel)
			info, exist := infoByName[base]
			if !exist && derivedCacheIgnoreNameCase {
				info, exist = infoByLowerName[strings.ToLower(base)]
			}
			if !exist {
				// 索引にあって実体が無い行。IDFの索引は追加専用なので必ず出る
				continue
			}
			fn(target, info)
		}
	}
}

func (i *idfKyouRepositorySQLite3Impl) GenerateThumbCache(ctx context.Context) error {
	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at generate thumb cache get rep name: %w", err)
		return err
	}

	targets, err := i.collectDerivedCacheTargets(ctx, func(rel string) bool {
		return isImage(rel) || isVideo(rel)
	})
	if err != nil {
		// 無視して続けるので Debug では残らない。対象が欠けたまま「完了」に見える。
		err = fmt.Errorf("error at generate thumb cache at %s: %w", repName, err)
		slog.Log(ctx, gkill_log.Warn, "error at collect thumb cache targets", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
	}
	if len(targets) == 0 {
		return nil
	}

	cachedNames, failedNames, err := i.thumbGenerator.CachedThumbNames()
	if err != nil {
		err = fmt.Errorf("error at list thumb cache at %s: %w", repName, err)
		slog.Log(ctx, gkill_log.Error, "error at list thumb cache", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
		cachedNames = map[string]struct{}{}
		failedNames = map[string]struct{}{}
	}

	// 1ファイルの失敗は Warn。ffmpeg が正しく動かないと対象ファイル数ぶん積むので、
	// Error に置くと gkill_error.log がそれだけで埋まる。
	// 運用者が見るべきは「何件失敗したか」なので、最後に要約を1行 Error で出す。
	failed := &atomic.Int64{}
	wg := &sync.WaitGroup{}
	i.eachExistingTargetFile(ctx, targets, func(target derivedCacheTarget, st os.FileInfo) {
		name := i.thumbGenerator.ThumbCacheName(target.rel, st.Size(), batchThumbWidth, batchThumbHeight)
		if _, cached := cachedNames[name]; cached {
			return
		}
		// 失敗のマークのある対象も投入しない。GenerateThumbCacheFor の入口でもマークを見るが、
		// そこまで進むと goroutine 1本と os.Stat 2回がマークの数だけ無駄になる
		if _, isFailed := failedNames[name]; isFailed {
			return
		}
		goForDerivedCacheBatch(wg, func() {
			if err := i.thumbGenerator.GenerateThumbCacheFor(ctx, target.rel, st, target.isVideo, batchThumbWidth, batchThumbHeight); err != nil {
				failed.Add(1)
				err = fmt.Errorf("error at generate thumb cache %s %s: %w", repName, target.rel, err)
				slog.Log(ctx, gkill_log.Warn, "error at generate thumb cache for a file", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
			}
		})
	})
	wg.Wait()
	if n := failed.Load(); n != 0 {
		slog.Log(ctx, gkill_log.Error, "thumb cache generation finished with failures", "rep_name", fmt.Sprintf("%q", repName), "failed", n)
	}
	return nil
}

// GenerateVideoCache generates browser-compatible video cache files (e.g., HEVC -> H.264 MP4)
// by delegating the real work to IDFVideoFileServer.
// This is intended for CLI use (batch pre-generation).
func (i *idfKyouRepositorySQLite3Impl) GenerateVideoCache(ctx context.Context) error {
	repName, err := i.GetRepName(ctx)
	if err != nil {
		err = fmt.Errorf("error at generate video cache get rep name: %w", err)
		return err
	}
	if i.videoGenerator == nil {
		// video cache feature not initialized; keep compatibility
		return nil
	}

	targets, err := i.collectDerivedCacheTargets(ctx, isVideo)
	if err != nil {
		// 無視して続けるので Debug では残らない。対象が欠けたまま「完了」に見える。
		err = fmt.Errorf("error at generate video cache at %s: %w", repName, err)
		slog.Log(ctx, gkill_log.Warn, "error at collect video cache targets", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
	}
	if len(targets) == 0 {
		return nil
	}

	cachedNames, err := i.videoGenerator.CachedCompatNames()
	if err != nil {
		err = fmt.Errorf("error at list video cache at %s: %w", repName, err)
		slog.Log(ctx, gkill_log.Error, "error at list video cache", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
		cachedNames = map[string]struct{}{}
	}

	// サムネイル側と同じ。1ファイルの失敗は Warn、要約だけ Error。
	failed := &atomic.Int64{}
	wg := &sync.WaitGroup{}
	i.eachExistingTargetFile(ctx, targets, func(target derivedCacheTarget, st os.FileInfo) {
		name := i.videoGenerator.CompatCacheName(target.rel, st.Size())
		if _, cached := cachedNames[name]; cached {
			return
		}
		// 失敗のマーク・変換不要のマークのある対象も投入しない（サムネイル側の failedNames と同じ）。
		// とくに変換不要のマークを見ないと、再生できる動画すべてへ実行のたびに ffprobe を起動する（ADR-0227）。
		if _, isFailed := cachedNames[name+compatFailedMarkerSuffix]; isFailed {
			return
		}
		if _, isNoCompat := cachedNames[name+noCompatMarkerSuffix]; isNoCompat {
			return
		}
		goForDerivedCacheBatch(wg, func() {
			if err := i.videoGenerator.GenerateVideoCacheFor(ctx, target.rel, st); err != nil {
				failed.Add(1)
				err = fmt.Errorf("error at generate video cache %s %s: %w", repName, target.rel, err)
				slog.Log(ctx, gkill_log.Warn, "error at generate video cache for a file", "rep_name", fmt.Sprintf("%q", repName), "error", fmt.Sprintf("%q", err))
			}
		})
	})
	wg.Wait()
	if n := failed.Load(); n != 0 {
		slog.Log(ctx, gkill_log.Error, "video cache generation finished with failures", "rep_name", fmt.Sprintf("%q", repName), "failed", n)
	}
	return nil
}

// 派生キャッシュは3種とも利用者ID＋rep名(=filepath.Base(contentDir))でキーされる。
// rep名は利用者間で一意でないため、削除側も生成側と同じ構成をたどる必要がある
// (derivedCacheDirForUser を参照)。

func (i *idfKyouRepositorySQLite3Impl) ClearThumbCache(userID string) error {
	os.RemoveAll(derivedCacheDirForUser(ThumbCacheDirName, userID, i.contentDir))
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) ClearVideoCache(userID string) error {
	os.RemoveAll(derivedCacheDirForUser(VideoCacheDirName, userID, i.contentDir))
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) ClearZipCache(userID string) error {
	os.RemoveAll(derivedCacheDirForUser(ZipCacheDirName, userID, i.contentDir))
	return nil
}

func (i *idfKyouRepositorySQLite3Impl) UnWrapTyped() ([]IDFKyouRepository, error) {
	return []IDFKyouRepository{i}, nil
}

func (i *idfKyouRepositorySQLite3Impl) UnWrap() ([]Repository, error) {
	return []Repository{i}, nil
}

func (i *idfKyouRepositorySQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	var err error
	var db *sql.DB
	if i.fullConnect {
		db = i.db
	} else {
		db, err = sqlite3impl.GetSQLiteDBConnection(ctx, i.idDBFile)
		if err != nil {
			return nil, err
		}
		defer func() {
			err := db.Close()
			if err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
			}
		}()
	}

	if updateCache {
		err = i.UpdateCache(ctx)
		if err != nil {
			repName, _ := i.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	i.m.RLock()
	defer i.m.RUnlock()

	repName, err := i.GetRepName(ctx)
	if err != nil {
		return nil, err
	}

	sql := `
SELECT IS_DELETED, ID AS TARGET_ID, NULL AS TARGET_ID_IN_DATA,
       ? AS LATEST_DATA_REPOSITORY_NAME, UPDATE_TIME AS DATA_UPDATE_TIME
FROM IDF
`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()

	rows, err := stmt.QueryContext(ctx, repName)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	latestDataRepositoryAddressMap := map[string]gkill_cache.LatestDataRepositoryAddress{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			addr := gkill_cache.LatestDataRepositoryAddress{}
			var dataUpdateTimeStr string
			var targetIDInData *string
			// IS_DELETEDはboolバインドでINTEGER(0/1)格納なので直接boolへScanする。
			// 以前は文字列に受けて "TRUE" と比較しており(実値は"0"/"1")、常にfalseになって
			// 削除済みターゲットを指すReKyou/MiReKyouが検索結果に残っていた
			err := rows.Scan(&addr.IsDeleted, &addr.TargetID, &targetIDInData, &addr.LatestDataRepositoryName, &dataUpdateTimeStr)
			if err != nil {
				return nil, err
			}
			addr.TargetIDInData = targetIDInData
			addr.DataUpdateTime, err = time.Parse(sqlite3impl.TimeLayout, dataUpdateTimeStr)
			if err != nil {
				return nil, err
			}
			if existing, exist := latestDataRepositoryAddressMap[addr.TargetID]; !exist || existing.DataUpdateTime.Before(addr.DataUpdateTime) {
				latestDataRepositoryAddressMap[addr.TargetID] = addr
			}
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	latestDataRepositoryAddresses := make([]gkill_cache.LatestDataRepositoryAddress, 0, len(latestDataRepositoryAddressMap))
	for _, addr := range latestDataRepositoryAddressMap {
		latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, addr)
	}
	return latestDataRepositoryAddresses, nil
}

func checkAndResolveDataSchemaIDFKyouRepoisitorySQLite3Impl(ctx context.Context, db *sql.DB) (isOld bool, oldVerDAO IDFKyouRepository, err error) {
	schemaVersionKey := "SCHEMA_VERSION_IDF_KYOU"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_IDF_KYOU_REPOSITORY_SQLITE3IMPL_DAO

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
