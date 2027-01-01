package reps

import (
	"context"
	sqllib "database/sql"
	"errors"
	"fmt"
	"log/slog"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	_ "modernc.org/sqlite"
)

// miReKyouTableName はMiReKyou実体テーブルの名前です。
const miReKyouTableName = "MIREKYOU"

const CURRENT_SCHEMA_VERSION_MIREKYOU_REPOSITORY_SQLITE3IMPL_DAO = "1.0.0"

type miReKyouRepositorySQLite3Impl struct {
	filename          string
	db                *sqllib.DB
	m                 *sync.RWMutex
	gkillRepositories *GkillRepositories
	fullConnect       bool

	// cacheChange は DB ファイルが前回のキャッシュ再構築から変わったかを見ます。
	// temp rep では nil のままで、常に「変更あり」になります。
	cacheChange *dbFileChangeDetector
}

func NewMiReKyouRepositorySQLite3Impl(ctx context.Context, filename string, fullConnect bool, reps *GkillRepositories) (MiReKyouRepository, error) {
	db, err := sqlite3impl.OpenRepositoryDBConnection(ctx, filename, fullConnect)
	if err != nil {
		return nil, err
	}
	if isOld, oldVerDAO, err := checkAndResolveDataSchemaMiReKyouRepositorySQLite3Impl(ctx, db); err != nil {
		return nil, err
	} else if isOld {
		if oldVerDAO != nil {
			return oldVerDAO, nil
		} else {
			return nil, fmt.Errorf("error at load database schema %s", filename)
		}
	}
	if gkill_options.Optimize {
		err = sqlite3impl.DeleteAllIndex(db)
		if err != nil {
			err = fmt.Errorf("error at delete all index %w", err)
			return nil, err
		}
	}

	sql := `CREATE TABLE IF NOT EXISTS "` + miReKyouTableName + `" (` + miReKyouColumns + `);`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at create MIREKYOU table statement %s: %w", filename, err)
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
		err = fmt.Errorf("error at create MIREKYOU table to %s: %w", filename, err)
		return nil, err
	}

	indexSQL := `CREATE INDEX IF NOT EXISTS INDEX_MIREKYOU ON ` + miReKyouTableName + ` (ID, UPDATE_TIME);`
	gkill_log.LogIndexSQL(ctx, indexSQL)
	indexStmt, err := db.PrepareContext(ctx, indexSQL)
	if err != nil {
		err = fmt.Errorf("error at create MIREKYOU index statement %s: %w", filename, err)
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
		err = fmt.Errorf("error at create MIREKYOU index to %s: %w", filename, err)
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

	return &miReKyouRepositorySQLite3Impl{
		filename:          filename,
		db:                db,
		m:                 &sync.RWMutex{},
		gkillRepositories: reps,
		fullConnect:       fullConnect,
		cacheChange:       &dbFileChangeDetector{},
	}, nil
}

// getDBConnection は接続方式に応じたDBコネクションと、後始末用の関数を返します。
func (m *miReKyouRepositorySQLite3Impl) getDBConnection(ctx context.Context) (*sqllib.DB, func(), error) {
	if m.fullConnect {
		return m.db, func() {}, nil
	}
	db, err := sqlite3impl.GetSQLiteDBConnection(ctx, m.filename)
	if err != nil {
		return nil, nil, err
	}
	return db, func() {
		err := db.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at defer close database", "error", fmt.Sprintf("%q", err))
		}
	}, nil
}

func (m *miReKyouRepositorySQLite3Impl) FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	// update_cacheであればキャッシュを更新する
	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}

	// ターゲット解決はリポジトリ横断で行うためロックの外で先に済ませる
	repsWithoutMiReKyou, err := m.GetRepositoriesWithoutMiReKyouRep(ctx)
	if err != nil {
		return nil, err
	}
	targetFilter, err := newMiReKyouTargetFilter(ctx, repsWithoutMiReKyou, query)
	if err != nil {
		return nil, err
	}

	// 候補行と ID→TARGET_ID の対応だけを自分のロックの中で読む。
	// ワード委譲（リポジトリ横断）はロックの外で、候補行の参照先に絞って行う。
	kyousList, targetIDMap, err := func() ([]Kyou, map[string]string, error) {
		m.m.RLock()
		defer m.m.RUnlock()

		repName, err := m.getRepNameWithoutLock(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name at MIREKYOU: %w", err)
			return nil, nil, err
		}

		// FindKyousは常に5種類すべてを対象にする(Miと同じ)
		sql, queryArgs, err := buildMiReKyouKyouSQL(query, repName, miReKyouTableName, false, nil)
		if err != nil {
			return nil, nil, err
		}

		kyousList, err := m.queryKyous(ctx, db, sql, queryArgs, repName)
		if err != nil {
			return nil, nil, err
		}

		// ターゲット解決をしないなら ID→TARGET_ID の対応も要らない(全表スキャンなので丸ごと無駄)
		targetIDMap := map[string]string{}
		if !targetFilter.allowAll {
			targetIDMap, err = m.getTargetIDMap(ctx, db)
			if err != nil {
				return nil, nil, err
			}
		}
		return kyousList, targetIDMap, nil
	}()
	if err != nil {
		return nil, err
	}

	candidateTargetIDs := make(map[string]struct{}, len(kyousList))
	for _, kyou := range kyousList {
		candidateTargetIDs[targetIDMap[kyou.ID]] = struct{}{}
	}
	if err := targetFilter.resolveWordMatches(ctx, candidateTargetIDs); err != nil {
		return nil, err
	}

	// アドレス表の読み取りロックは行ごとではなく1回だけ取る
	releaseTargetAddressRead := targetFilter.beginTargetAddressRead()
	defer releaseTargetAddressRead()

	kyous := map[string][]Kyou{}
	for _, kyou := range kyousList {
		// ターゲットが存在しない、またはワード検索にヒットしないものは除外する
		if !targetFilter.isMatch(targetIDMap[kyou.ID]) {
			continue
		}
		// 空スライスの事前確保はしない。存在しないキーへのappendはnilスライスに対して働くので
		// 結果は同じで、レコード1件につき1回の無駄な確保(実データで数十万回)が消える。
		// 同じ整理は dao/reps/repositories.go の集約側では既に済んでいる。
		kyous[kyou.ID] = append(kyous[kyou.ID], kyou)
	}
	return kyous, nil
}

// queryKyous はKyou取得SQLを実行して結果を返します。
func (m *miReKyouRepositorySQLite3Impl) queryKyous(ctx context.Context, db *sqllib.DB, sql string, queryArgs []any, repName string) ([]Kyou, error) {
	if sql == "" {
		return []Kyou{}, nil
	}
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get mirekyou kyou sql: %w", err)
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
		err = fmt.Errorf("error at select from MIREKYOU: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	return scanMiReKyouKyous(ctx, rows, repName)
}

// queryMiReKyous はMiReKyou取得SQLを実行して結果を返します。
func (m *miReKyouRepositorySQLite3Impl) queryMiReKyous(ctx context.Context, db *sqllib.DB, sql string, queryArgs []any, repName string) ([]MiReKyou, error) {
	if sql == "" {
		return []MiReKyou{}, nil
	}
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at find mirekyou sql: %w", err)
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
		err = fmt.Errorf("error at select from MIREKYOU: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	return scanMiReKyous(ctx, rows, repName)
}

// getTargetIDMap はMiReKyouのIDからTARGET_IDを引くマップを作ります。
func (m *miReKyouRepositorySQLite3Impl) getTargetIDMap(ctx context.Context, db *sqllib.DB) (map[string]string, error) {
	sql := `SELECT ID, TARGET_ID FROM ` + miReKyouTableName
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get target id map sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at select target id from MIREKYOU: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	targetIDMap := map[string]string{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			id, targetID := "", ""
			err = rows.Scan(&id, &targetID)
			if err != nil {
				err = fmt.Errorf("error at scan target id in MIREKYOU: %w", err)
				return nil, err
			}
			targetIDMap[id] = targetID
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return targetIDMap, nil
}

func (m *miReKyouRepositorySQLite3Impl) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	// updateTime未指定なら最新版のみを対象にする
	onlyLatest := updateTime == nil
	kyous, err := m.getKyousByID(ctx, id, updateTime, &onlyLatest)
	if err != nil {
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

func (m *miReKyouRepositorySQLite3Impl) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	// 履歴なのですべてのバージョンを返す
	onlyLatest := false
	return m.getKyousByID(ctx, id, nil, &onlyLatest)
}

// getKyousByID はIDに一致するKyouを取得します。
func (m *miReKyouRepositorySQLite3Impl) getKyousByID(ctx context.Context, id string, updateTime *time.Time, onlyLatest *bool) ([]Kyou, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	m.m.RLock()
	defer m.m.RUnlock()

	repName, err := m.getRepNameWithoutLock(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at MIREKYOU: %w", err)
		return nil, err
	}

	query := &find.FindQuery{
		IDs:        []string{id},
		UpdateTime: updateTime,
	}

	sql, queryArgs, err := buildMiReKyouKyouSQL(query, repName, miReKyouTableName, false, onlyLatest)
	if err != nil {
		return nil, err
	}
	return m.queryKyous(ctx, db, sql, queryArgs, repName)
}

func (m *miReKyouRepositorySQLite3Impl) GetPath(ctx context.Context, id string) (string, error) {
	if id == "" {
		return m.filename, nil
	}
	return filepath.Abs(m.filename)
}

func (m *miReKyouRepositorySQLite3Impl) UpdateCache(ctx context.Context) error {
	// 自身は常に実DBを直接見るのでキャッシュは持たないが、
	// 上位のキャッシュrepが「作り直す必要があるか」を判断できるよう、
	// ここでファイルの更新有無だけ観測しておく。
	m.cacheChange.refresh(m.filename)
	return nil
}

func (m *miReKyouRepositorySQLite3Impl) LastUpdateCacheChanged() bool {
	return m.cacheChange.lastChanged()
}

// CommitCacheRebuild は上位のキャッシュrepが再構築に成功したときに呼ばれます。
func (m *miReKyouRepositorySQLite3Impl) CommitCacheRebuild() {
	m.cacheChange.commit()
}

func (m *miReKyouRepositorySQLite3Impl) isFileChangedSinceCacheRebuild() bool {
	return m.cacheChange.isFileChangedSinceCommit(m.filename)
}

func (m *miReKyouRepositorySQLite3Impl) GetRepName(ctx context.Context) (string, error) {
	m.m.RLock()
	defer m.m.RUnlock()
	return m.getRepNameWithoutLock(ctx)
}

// getRepNameWithoutLock はロックを取らずにリポジトリ名を返します。
// ロック済みの箇所から呼ぶためのものです。
func (m *miReKyouRepositorySQLite3Impl) getRepNameWithoutLock(ctx context.Context) (string, error) {
	path, err := m.GetPath(ctx, "")
	if err != nil {
		err = fmt.Errorf("error at get path mirekyou rep: %w", err)
		return "", err
	}
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	withoutExt := base[:len(base)-len(ext)]
	return withoutExt, nil
}

func (m *miReKyouRepositorySQLite3Impl) Close(ctx context.Context) error {
	m.m.Lock()
	defer m.m.Unlock()
	if m.fullConnect {
		return m.db.Close()
	}
	return nil
}

func (m *miReKyouRepositorySQLite3Impl) FindMiReKyou(ctx context.Context, query *find.FindQuery) ([]MiReKyou, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	if query.UpdateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}

	// ターゲット解決はリポジトリ横断で行うためロックの外で先に済ませる
	repsWithoutMiReKyou, err := m.GetRepositoriesWithoutMiReKyouRep(ctx)
	if err != nil {
		return nil, err
	}
	targetFilter, err := newMiReKyouTargetFilter(ctx, repsWithoutMiReKyou, query)
	if err != nil {
		return nil, err
	}

	// 候補行だけを自分のロックの中で読む。ワード委譲はロックの外で、候補行の参照先に絞って行う。
	mirekyous, err := func() ([]MiReKyou, error) {
		m.m.RLock()
		defer m.m.RUnlock()

		repName, err := m.getRepNameWithoutLock(ctx)
		if err != nil {
			err = fmt.Errorf("error at get rep name at MIREKYOU: %w", err)
			return nil, err
		}

		sql, queryArgs, err := buildMiReKyouSQL(query, repName, miReKyouTableName, true, nil)
		if err != nil {
			return nil, err
		}
		return m.queryMiReKyous(ctx, db, sql, queryArgs, repName)
	}()
	if err != nil {
		return nil, err
	}

	candidateTargetIDs := make(map[string]struct{}, len(mirekyous))
	for _, mirekyou := range mirekyous {
		candidateTargetIDs[mirekyou.TargetID] = struct{}{}
	}
	if err := targetFilter.resolveWordMatches(ctx, candidateTargetIDs); err != nil {
		return nil, err
	}

	filteredMiReKyous := []MiReKyou{}
	for _, mirekyou := range mirekyous {
		// ターゲットが存在しない、またはワード検索にヒットしないものは除外する
		if !targetFilter.isMatch(mirekyou.TargetID) {
			continue
		}
		filteredMiReKyous = append(filteredMiReKyous, mirekyou)
	}
	return filteredMiReKyous, nil
}

func (m *miReKyouRepositorySQLite3Impl) GetMiReKyou(ctx context.Context, id string, updateTime *time.Time) (*MiReKyou, error) {
	// updateTime未指定なら最新版のみを対象にする
	mirekyous, err := m.getMiReKyousByID(ctx, id, updateTime, updateTime == nil)
	if err != nil {
		return nil, err
	}
	if len(mirekyous) == 0 {
		return nil, nil
	}
	// 最新版は UpdateTime で選ぶ。**[0] を返してはいけない** ——
	// 行の並びは SQL の都合で決まるので、複数のバージョンが返ったときに
	// どれが最新かは保証されない（指摘 H-07。他の型別 GetXxx は全て
	// slices.MaxFunc で揃えてあり、ここだけ取り残されていた）。
	latest := slices.MaxFunc(mirekyous, func(a, b MiReKyou) int {
		return a.UpdateTime.Compare(b.UpdateTime)
	})
	return &latest, nil
}

func (m *miReKyouRepositorySQLite3Impl) GetMiReKyouHistories(ctx context.Context, id string) ([]MiReKyou, error) {
	// 履歴なのですべてのバージョンを返す
	return m.getMiReKyousByID(ctx, id, nil, false)
}

// getMiReKyousByID はIDに一致するMiReKyouを取得します。
func (m *miReKyouRepositorySQLite3Impl) getMiReKyousByID(ctx context.Context, id string, updateTime *time.Time, onlyLatest bool) ([]MiReKyou, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	m.m.RLock()
	defer m.m.RUnlock()

	repName, err := m.getRepNameWithoutLock(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at MIREKYOU: %w", err)
		return nil, err
	}

	query := &find.FindQuery{
		IDs:        []string{id},
		UpdateTime: updateTime,
	}

	sql, queryArgs, err := buildMiReKyouSingleProjectionSQL(query, repName, miReKyouTableName, onlyLatest)
	if err != nil {
		return nil, err
	}
	return m.queryMiReKyous(ctx, db, sql, queryArgs, repName)
}

func (m *miReKyouRepositorySQLite3Impl) AddMiReKyouInfo(ctx context.Context, mirekyou MiReKyou) error {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return err
	}
	defer closeDB()

	m.m.Lock()
	defer m.m.Unlock()

	return insertMiReKyouRow(ctx, db, mirekyou)
}

// insertMiReKyouRow は MiReKyou を1行 INSERT する。仕様は AddMiReKyouInfo と同じで、書き込み先だけを引数で受ける。
//
// rep 自身の接続（AddMiReKyouInfo）にも、commit_tx が書き込み rep のファイルを ATTACH した1接続の
// トランザクション（commit_tx.go）にも同じ SQL を打てるようにするための切り出し。
// INSERT の列と検査はここだけに置き、AddXxxInfo 側へ複製しないこと（ずれると tx 経由の追記だけ正しく動かなくなる）。
func insertMiReKyouRow(ctx context.Context, db sqlite3impl.Preparer, mirekyou MiReKyou) error {
	if strings.TrimSpace(mirekyou.TargetID) == "" {
		return fmt.Errorf("mirekyou target id must not be empty")
	}

	sql := `INSERT INTO ` + miReKyouTableName + ` (` + miReKyouInsertColumnNames + `) VALUES (` + miReKyouInsertPlaceHolders + `)`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at add mirekyou sql %s: %w", mirekyou.ID, err)
		return err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	queryArgs := miReKyouInsertArgs(mirekyou)
	gkill_log.LogSQLParams(ctx, sql, queryArgs)
	_, err = stmt.ExecContext(ctx, queryArgs...)
	if err != nil {
		err = fmt.Errorf("error at insert in to mirekyou %s: %w", mirekyou.ID, err)
		return err
	}
	return nil
}

// GetMiReKyousAllLatest はターゲット解決を行わないそのままのMiReKyou(ID毎の最新)を返します。
// ターゲットの存在確認やワード検索はFindMiReKyou/FindKyous側で行います。
func (m *miReKyouRepositorySQLite3Impl) GetMiReKyousAllLatest(ctx context.Context) ([]MiReKyou, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	m.m.RLock()
	defer m.m.RUnlock()

	repName, err := m.getRepNameWithoutLock(ctx)
	if err != nil {
		err = fmt.Errorf("error at get rep name at MIREKYOU: %w", err)
		return nil, err
	}

	sql, queryArgs, err := buildMiReKyouSingleProjectionSQL(&find.FindQuery{}, repName, miReKyouTableName, true)
	if err != nil {
		return nil, err
	}
	return m.queryMiReKyous(ctx, db, sql, queryArgs, repName)
}

func (m *miReKyouRepositorySQLite3Impl) GetBoardNames(ctx context.Context) ([]string, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	m.m.RLock()
	defer m.m.RUnlock()

	return queryMiReKyouBoardNames(ctx, db, miReKyouTableName)
}

func (m *miReKyouRepositorySQLite3Impl) GetRepositoriesWithoutMiReKyouRep(ctx context.Context) (*GkillRepositories, error) {
	mirekyouReps := MiReKyouRepositories{
		MiReKyouRepositories: nil,
		GkillRepositories:    m.gkillRepositories,
	}
	return mirekyouReps.GetRepositoriesWithoutMiReKyouRep(ctx)
}

func (m *miReKyouRepositorySQLite3Impl) UnWrapTyped() ([]MiReKyouRepository, error) {
	return []MiReKyouRepository{m}, nil
}

func (m *miReKyouRepositorySQLite3Impl) UnWrap() ([]Repository, error) {
	return []Repository{m}, nil
}

func (m *miReKyouRepositorySQLite3Impl) GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	db, closeDB, err := m.getDBConnection(ctx)
	if err != nil {
		return nil, err
	}
	defer closeDB()

	if updateCache {
		err = m.UpdateCache(ctx)
		if err != nil {
			repName, _ := m.GetRepName(ctx)
			err = fmt.Errorf("error at update cache %s: %w", repName, err)
			return nil, err
		}
	}
	m.m.RLock()
	defer m.m.RUnlock()

	repName, err := m.getRepNameWithoutLock(ctx)
	if err != nil {
		return nil, err
	}

	return queryMiReKyouLatestDataRepositoryAddress(ctx, db, miReKyouTableName, repName)
}

// queryMiReKyouBoardNames はボード名の一覧を取得します。
//
// ボード名は「最新版かつ未削除」のレコードからだけ集めます。
// 全履歴を見ると、ボード名を打ち間違えて直したあとも旧バージョンの名前がボード一覧に出続け、
// ボードツリーへ足し直されてしまいます（Miのキャッシュ実装は元から最新版に絞っています）。
// 実体テーブルとキャッシュテーブルは列定義が同じ(miReKyouColumns)なのでSQLは共通です。
func queryMiReKyouBoardNames(ctx context.Context, db *sqllib.DB, tableName string) ([]string, error) {
	sql := `SELECT DISTINCT BOARD_NAME FROM ` + tableName + `
WHERE IS_DELETED = 0
  AND UPDATE_TIME = ( SELECT UPDATE_TIME FROM ` + tableName + ` AS INNER_TABLE WHERE INNER_TABLE.ID = ` + tableName + `.ID ORDER BY datetime(INNER_TABLE.UPDATE_TIME) DESC LIMIT 1 )`
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		err = fmt.Errorf("error at get board names sql: %w", err)
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	rows, err := stmt.QueryContext(ctx)
	if err != nil {
		err = fmt.Errorf("error at select board names from MIREKYOU: %w", err)
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	boardNames := []string{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			boardName := ""
			err = rows.Scan(&boardName)
			if err != nil {
				err = fmt.Errorf("error at scan rows at get board names in MIREKYOU: %w", err)
				return nil, err
			}
			boardNames = append(boardNames, boardName)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return boardNames, nil
}

// queryMiReKyouLatestDataRepositoryAddress は最新データ位置キャッシュ用の情報を取得します。
// TARGET_ID_IN_DATAにはリポスト対象のIDを入れます
// (ReKyouはNULLを入れており同様ではない。tag/text/notificationがMiReKyouと同じく対象IDを入れる)。
func queryMiReKyouLatestDataRepositoryAddress(ctx context.Context, db *sqllib.DB, tableName string, repName string) ([]gkill_cache.LatestDataRepositoryAddress, error) {
	sql := `
SELECT IS_DELETED, ID AS TARGET_ID, TARGET_ID AS TARGET_ID_IN_DATA,
       ? AS LATEST_DATA_REPOSITORY_NAME, UPDATE_TIME AS DATA_UPDATE_TIME
FROM ` + tableName
	gkill_log.LogSQL(ctx, sql)
	stmt, err := db.PrepareContext(ctx, sql)
	if err != nil {
		return nil, err
	}
	defer func() {
		err := stmt.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close statement", "error", fmt.Sprintf("%q", err))
		}
	}()

	rows, err := stmt.QueryContext(ctx, repName)
	if err != nil {
		return nil, err
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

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

func checkAndResolveDataSchemaMiReKyouRepositorySQLite3Impl(ctx context.Context, db *sqllib.DB) (isOld bool, oldVerDAO MiReKyouRepository, err error) {
	schemaVersionKey := "SCHEMA_VERSION_MIREKYOU"
	currentSchemaVersion := CURRENT_SCHEMA_VERSION_MIREKYOU_REPOSITORY_SQLITE3IMPL_DAO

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
		if errors.Is(err, sqllib.ErrNoRows) {
			// 同じ新規の DB を別の接続（起動を待つ setup、同時に起動した別のプロセスなど）が同時に開くと、
			// どちらも「行が無い」と読んで書きに来る。後から来た側を UNIQUE 違反で失敗させず、下で読み直す（ADR-0225）
			insertCurrentVersionSQL := `
INSERT INTO GKILL_META_INFO(KEY, VALUE)
VALUES(?, ?)
ON CONFLICT(KEY) DO NOTHING`
			gkill_log.LogSQL(ctx, insertCurrentVersionSQL)
			insertCurrentVersionStmt, err := db.PrepareContext(ctx, insertCurrentVersionSQL)
			if err != nil {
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
				err = fmt.Errorf("error at insert schema version: %w", err)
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
