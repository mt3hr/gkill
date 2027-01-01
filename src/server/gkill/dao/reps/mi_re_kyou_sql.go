package reps

import (
	"context"
	sqllib "database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
)

// MiReKyouのSQL組み立てとスキャンを担う共通処理です。
// 実体(MIREKYOUテーブル)とキャッシュ(インメモリテーブル)で
// 列名・値の形式を揃えているため、テーブル名だけ差し替えて同じSQLを使えます。

// miReKyouColumns はMiReKyouテーブルの列定義です。実体とキャッシュで共通です。
const miReKyouColumns = `
  IS_DELETED NOT NULL,
  ID NOT NULL,
  TARGET_ID NOT NULL,
  IS_CHECKED NOT NULL,
  BOARD_NAME NOT NULL,
  LIMIT_TIME,
  ESTIMATE_START_TIME,
  ESTIMATE_END_TIME,
  CREATE_TIME NOT NULL,
  CREATE_APP NOT NULL,
  CREATE_USER NOT NULL,
  CREATE_DEVICE NOT NULL,
  UPDATE_TIME NOT NULL,
  UPDATE_APP NOT NULL,
  UPDATE_DEVICE NOT NULL,
  UPDATE_USER NOT NULL
`

// miReKyouInsertColumnNames はINSERT対象の列名です。
const miReKyouInsertColumnNames = `
  IS_DELETED,
  ID,
  TARGET_ID,
  IS_CHECKED,
  BOARD_NAME,
  LIMIT_TIME,
  ESTIMATE_START_TIME,
  ESTIMATE_END_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_USER,
  CREATE_DEVICE,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER
`

// miReKyouInsertColumns は miReKyouInsertColumnNames を1列ずつに分けたものです。
func miReKyouInsertColumns() []string {
	columns := strings.Split(miReKyouInsertColumnNames, ",")
	for i, column := range columns {
		columns[i] = strings.TrimSpace(column)
	}
	return columns
}

// miReKyouInsertPlaceHolders はINSERTのプレースホルダです。
const miReKyouInsertPlaceHolders = `?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?`

// miReKyouSelectColumns はMiReKyou取得用のSELECT列です。末尾にDATA_TYPEが続きます。
const miReKyouSelectColumns = `
  IS_DELETED,
  ID,
  TARGET_ID,
  IS_CHECKED,
  BOARD_NAME,
  LIMIT_TIME,
  ESTIMATE_START_TIME,
  ESTIMATE_END_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  ? AS REP_NAME,
`

// miReKyouKyouSelectColumns はKyou取得用のSELECT列です。RELATED_TIMEは種類ごとに差し替えます。
const miReKyouKyouSelectColumns = `
  IS_DELETED,
  ID,
  %s AS RELATED_TIME,
  CREATE_TIME,
  CREATE_APP,
  CREATE_DEVICE,
  CREATE_USER,
  UPDATE_TIME,
  UPDATE_APP,
  UPDATE_DEVICE,
  UPDATE_USER,
  ? AS REP_NAME,
  '%s' AS DATA_TYPE
`

// miReKyouProjection はMiReKyouの5種類の SELECT の定義です。
// Miと同じく、作成/チェック/期限/開始/終了の5つの時刻ごとにKyouの行を作ります。
type miReKyouProjection struct {
	// dataType はKyouのDataTypeです。
	dataType string
	// relatedTimeColumn はRELATED_TIMEに使う列です。
	relatedTimeColumn string
	// notNullColumn は行を作る対象になる条件(列がNULLでないこと)を表す列です。
	notNullColumn string
	// isInclude はFindQueryでその種類が有効かどうかを返します。
	isInclude func(query *find.FindQuery) bool
}

var miReKyouProjections = []miReKyouProjection{
	{
		dataType:          "mirekyou_create",
		relatedTimeColumn: "CREATE_TIME",
		notNullColumn:     "CREATE_TIME",
		isInclude:         func(query *find.FindQuery) bool { return query.IncludeCreateMi },
	},
	{
		dataType:          "mirekyou_check",
		relatedTimeColumn: "UPDATE_TIME",
		notNullColumn:     "IS_CHECKED",
		isInclude:         func(query *find.FindQuery) bool { return query.IncludeCheckMi },
	},
	{
		dataType:          "mirekyou_limit",
		relatedTimeColumn: "LIMIT_TIME",
		notNullColumn:     "LIMIT_TIME",
		isInclude:         func(query *find.FindQuery) bool { return query.IncludeLimitMi },
	},
	{
		dataType:          "mirekyou_start",
		relatedTimeColumn: "ESTIMATE_START_TIME",
		notNullColumn:     "ESTIMATE_START_TIME",
		isInclude:         func(query *find.FindQuery) bool { return query.IncludeStartMi },
	},
	{
		dataType:          "mirekyou_end",
		relatedTimeColumn: "ESTIMATE_END_TIME",
		notNullColumn:     "ESTIMATE_END_TIME",
		isInclude:         func(query *find.FindQuery) bool { return query.IncludeEndMi },
	},
}

// generateMiReKyouWhere は種類ごとのWHERE句とパラメータを組み立てます。
// MiReKyouはタイトルを持たないためワード検索はSQLでは行いません。
// (検索対象列が空のままワード条件をGenerateFindSQLCommonへ渡すと "1 = 0" になり全件除外されるため、
//
//	ワード条件を除いた（Words/NotWords=nil=未使用の）クエリでSQLを組み立て、
//	ワード判定はターゲットKyou側へ委譲します)
func generateMiReKyouWhere(query *find.FindQuery, projection miReKyouProjection, onlyLatestData bool, repName string, tableName string) (string, []any, error) {
	queryWithoutWords := *query
	queryWithoutWords.Words = nil
	queryWithoutWords.NotWords = nil

	queryArgs := []any{repName}
	whereCounter := 0
	findWordTargetColumns := []string{}
	ignoreFindWord := true
	appendOrderBy := false
	findWordUseLike := true
	ignoreCase := true
	whereSQL, err := sqlite3impl.GenerateFindSQLCommon(&queryWithoutWords, tableName, tableName, &whereCounter, onlyLatestData, projection.relatedTimeColumn, findWordTargetColumns, findWordUseLike, ignoreFindWord, appendOrderBy, ignoreCase, &queryArgs)
	if err != nil {
		return "", nil, err
	}
	whereSQL = projection.notNullColumn + " IS NOT NULL AND " + whereSQL
	if query.MiBoardName != nil {
		whereSQL += " AND "
		whereSQL += " BOARD_NAME = ? "
		queryArgs = append(queryArgs, *query.MiBoardName)
	}
	return whereSQL, queryArgs, nil
}

// resolveMiReKyouOnlyLatest は種類ごとの「最新のみ」指定を決めます。
// onlyLatestOverride が非nilならすべての種類でその値を使い、
// nilなら検索時のデフォルト(作成の行はquery.OnlyLatestData、他は常に最新)に従います。
func resolveMiReKyouOnlyLatest(query *find.FindQuery, projection miReKyouProjection, onlyLatestOverride *bool) bool {
	if onlyLatestOverride != nil {
		return *onlyLatestOverride
	}
	if projection.dataType != "mirekyou_create" {
		return true
	}
	return query.OnlyLatestData
}

// buildMiReKyouKyouSQL は5種類のKyou取得SQLを組み立てます。
// filterProjections がtrueの場合はFindQueryのIncludeXxxMiで種類を絞ります。
func buildMiReKyouKyouSQL(query *find.FindQuery, repName string, tableName string, filterProjections bool, onlyLatestOverride *bool) (string, []any, error) {
	sqlSegments := []string{}
	queryArgs := []any{}
	for _, projection := range miReKyouProjections {
		if filterProjections && !projection.isInclude(query) {
			continue
		}
		onlyLatestData := resolveMiReKyouOnlyLatest(query, projection, onlyLatestOverride)
		whereSQL, args, err := generateMiReKyouWhere(query, projection, onlyLatestData, repName, tableName)
		if err != nil {
			return "", nil, err
		}
		selectSQL := fmt.Sprintf(miReKyouKyouSelectColumns, projection.relatedTimeColumn, projection.dataType)
		sqlSegments = append(sqlSegments, "SELECT "+selectSQL+" FROM "+tableName+" WHERE "+whereSQL)
		queryArgs = append(queryArgs, args...)
	}
	if len(sqlSegments) == 0 {
		return "", nil, nil
	}
	// 種類ごとの SELECT は DATA_TYPE に異なる文字列リテラルを出すので、別の SELECT どうしで同一行になることが原理的に無い。
	// UNIONの重複排除は何も取り除かないのに、SQLiteは結果全体ぶんの一時Btreeを作る
	// (modernc.org/sqlite は SQLITE_TEMP_STORE=1 なので、それがディスクの一時ファイルになる)。
	// 1つの SELECT の中の完全重複も、消費側が必ずIDキーのマップへ入れる(find_filter の kyouEntryKey / filterMiForMi)ので
	// 観測可能な差は出ない。
	return strings.Join(sqlSegments, " UNION ALL "), queryArgs, nil
}

// buildMiReKyouSQL は5種類のMiReKyou取得SQLを組み立てます。
func buildMiReKyouSQL(query *find.FindQuery, repName string, tableName string, filterProjections bool, onlyLatestOverride *bool) (string, []any, error) {
	sqlSegments := []string{}
	queryArgs := []any{}
	for _, projection := range miReKyouProjections {
		if filterProjections && !projection.isInclude(query) {
			continue
		}
		onlyLatestData := resolveMiReKyouOnlyLatest(query, projection, onlyLatestOverride)
		whereSQL, args, err := generateMiReKyouWhere(query, projection, onlyLatestData, repName, tableName)
		if err != nil {
			return "", nil, err
		}
		selectSQL := "SELECT " + miReKyouSelectColumns + "  '" + projection.dataType + "' AS DATA_TYPE FROM " + tableName
		sqlSegments = append(sqlSegments, selectSQL+" WHERE "+whereSQL)
		queryArgs = append(queryArgs, args...)
	}
	if len(sqlSegments) == 0 {
		return "", nil, nil
	}
	// 種類ごとの SELECT は DATA_TYPE に異なる文字列リテラルを出すので、別の SELECT どうしで同一行になることが原理的に無い。
	// UNIONの重複排除は何も取り除かないのに、SQLiteは結果全体ぶんの一時Btreeを作る
	// (modernc.org/sqlite は SQLITE_TEMP_STORE=1 なので、それがディスクの一時ファイルになる)。
	// 1つの SELECT の中の完全重複も、消費側が必ずIDキーのマップへ入れる(find_filter の kyouEntryKey / filterMiForMi)ので
	// 観測可能な差は出ない。
	return strings.Join(sqlSegments, " UNION ALL "), queryArgs, nil
}

// buildMiReKyouSingleProjectionSQL は作成の行のみでMiReKyouを取得するSQLを組み立てます。
// ID指定の取得など、種類を分ける必要がない場面で使います。
func buildMiReKyouSingleProjectionSQL(query *find.FindQuery, repName string, tableName string, onlyLatestData bool) (string, []any, error) {
	projection := miReKyouProjections[0]
	whereSQL, queryArgs, err := generateMiReKyouWhere(query, projection, onlyLatestData, repName, tableName)
	if err != nil {
		return "", nil, err
	}
	sql := "SELECT " + miReKyouSelectColumns + "  '" + projection.dataType + "' AS DATA_TYPE FROM " + tableName + " WHERE " + whereSQL
	return sql, queryArgs, nil
}

// scanMiReKyouKyous はKyou取得SQLの結果を読み取ります。
func scanMiReKyouKyous(ctx context.Context, rows *sqllib.Rows, repName string) ([]Kyou, error) {
	kyous := []Kyou{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			kyou := Kyou{}
			kyou.RepName = repName
			relatedTimeStr, createTimeStr, updateTimeStr := "", "", ""

			err := rows.Scan(
				&kyou.IsDeleted,
				&kyou.ID,
				&relatedTimeStr,
				&createTimeStr,
				&kyou.CreateApp,
				&kyou.CreateDevice,
				&kyou.CreateUser,
				&updateTimeStr,
				&kyou.UpdateApp,
				&kyou.UpdateDevice,
				&kyou.UpdateUser,
				&kyou.RepName,
				&kyou.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan mirekyou: %w", err)
				return nil, err
			}

			kyou.RelatedTime, err = time.Parse(sqlite3impl.TimeLayout, relatedTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse related time %s in MIREKYOU: %w", relatedTimeStr, err)
				return nil, err
			}
			kyou.CreateTime, err = time.Parse(sqlite3impl.TimeLayout, createTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse create time %s in MIREKYOU: %w", createTimeStr, err)
				return nil, err
			}
			kyou.UpdateTime, err = time.Parse(sqlite3impl.TimeLayout, updateTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse update time %s in MIREKYOU: %w", updateTimeStr, err)
				return nil, err
			}
			kyous = append(kyous, kyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return kyous, nil
}

// scanMiReKyous はMiReKyou取得SQLの結果を読み取ります。
func scanMiReKyous(ctx context.Context, rows *sqllib.Rows, repName string) ([]MiReKyou, error) {
	mirekyous := []MiReKyou{}
	for rows.Next() {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		default:
			mirekyou := MiReKyou{}
			mirekyou.RepName = repName
			createTimeStr, updateTimeStr := "", ""
			limitTime, estimateStartTime, estimateEndTime := sqllib.NullString{}, sqllib.NullString{}, sqllib.NullString{}

			err := rows.Scan(
				&mirekyou.IsDeleted,
				&mirekyou.ID,
				&mirekyou.TargetID,
				&mirekyou.IsChecked,
				&mirekyou.BoardName,
				&limitTime,
				&estimateStartTime,
				&estimateEndTime,
				&createTimeStr,
				&mirekyou.CreateApp,
				&mirekyou.CreateDevice,
				&mirekyou.CreateUser,
				&updateTimeStr,
				&mirekyou.UpdateApp,
				&mirekyou.UpdateDevice,
				&mirekyou.UpdateUser,
				&mirekyou.RepName,
				&mirekyou.DataType,
			)
			if err != nil {
				err = fmt.Errorf("error at scan mirekyou: %w", err)
				return nil, err
			}

			mirekyou.CreateTime, err = time.Parse(sqlite3impl.TimeLayout, createTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse create time %s in MIREKYOU: %w", createTimeStr, err)
				return nil, err
			}
			mirekyou.UpdateTime, err = time.Parse(sqlite3impl.TimeLayout, updateTimeStr)
			if err != nil {
				err = fmt.Errorf("error at parse update time %s in MIREKYOU: %w", updateTimeStr, err)
				return nil, err
			}
			if limitTime.Valid {
				parsedLimitTime, _ := time.Parse(sqlite3impl.TimeLayout, limitTime.String)
				mirekyou.LimitTime = &parsedLimitTime
			}
			if estimateStartTime.Valid {
				parsedEstimateStartTime, _ := time.Parse(sqlite3impl.TimeLayout, estimateStartTime.String)
				mirekyou.EstimateStartTime = &parsedEstimateStartTime
			}
			if estimateEndTime.Valid {
				parsedEstimateEndTime, _ := time.Parse(sqlite3impl.TimeLayout, estimateEndTime.String)
				mirekyou.EstimateEndTime = &parsedEstimateEndTime
			}
			mirekyous = append(mirekyous, mirekyou)
		}
	}
	if err := rows.Err(); err != nil {
		err = fmt.Errorf("error at iterate rows: %w", err)
		return nil, err
	}
	return mirekyous, nil
}

// miReKyouInsertArgs はINSERTのパラメータを組み立てます。
func miReKyouInsertArgs(mirekyou MiReKyou) []any {
	return []any{
		mirekyou.IsDeleted,
		mirekyou.ID,
		mirekyou.TargetID,
		mirekyou.IsChecked,
		mirekyou.BoardName,
		nullableTimeString(mirekyou.LimitTime),
		nullableTimeString(mirekyou.EstimateStartTime),
		nullableTimeString(mirekyou.EstimateEndTime),
		mirekyou.CreateTime.Format(sqlite3impl.TimeLayout),
		mirekyou.CreateApp,
		mirekyou.CreateUser,
		mirekyou.CreateDevice,
		mirekyou.UpdateTime.Format(sqlite3impl.TimeLayout),
		mirekyou.UpdateApp,
		mirekyou.UpdateDevice,
		mirekyou.UpdateUser,
	}
}

// nullableTimeString はnilならnil、そうでなければSQLite用の時刻文字列を返します。
func nullableTimeString(t *time.Time) any {
	if t == nil {
		return nil
	}
	return t.Format(sqlite3impl.TimeLayout)
}

// miReKyouTargetFilter はターゲットKyouの存在とワード検索の結果です。
type miReKyouTargetFilter struct {
	// allowAll はターゲット解決を行わずすべて通すかどうかです。
	// TX中の一時リポジトリのようにリポジトリ横断の解決ができない場面で使います。
	allowAll bool
	// reps は未削除で実在するターゲットIDを引くためのリポジトリ群です。
	// 全件をmapにコピーしないのは、入れ子になった委譲のたびに
	// アドレス表を全表スキャンすることになるためです。
	reps *GkillRepositories
	// useWordFilter はワード検索を行うかどうかです。
	useWordFilter bool
	// addressReader は最新版アドレス表の読み取り用オブジェクトです。beginTargetAddressRead で入ります。
	// isMatch は行ごとに呼ばれるので、そのまま GetLatestDataRepositoryAddress を呼び出すと
	// 遅延初期化のプロセス共有mutexと読み取りロックを行数ぶん取り直すことになります。
	addressReader *LatestDataRepositoryAddressReader
	// query は利用者の検索条件です。ワード委譲は候補行の参照先が分かってから
	// resolveWordMatches が引きます（参照先IDに絞るため）。
	query *find.FindQuery
	// wordMatchTargetIDs はワード検索にヒットしたターゲットIDです。resolveWordMatches で入ります。
	wordMatchTargetIDs map[string]bool
}

// isMatch はMiReKyouが検索にヒットするかを返します。
// beginTargetAddressRead は最新版アドレスの読み取りロックを1回だけ取ります。
//
// 戻り値の release を必ず呼ぶこと(deferでよい)。releaseするまで読み取りロックを保持するので、
// その間にアドレス表を触る他のメソッドを呼んではいけません(同一goroutineの再帰RLockになります)。
// allowAll のときは何も引かないので、ロックも取りません。
func (f *miReKyouTargetFilter) beginTargetAddressRead() func() {
	if f.allowAll || f.reps == nil {
		return func() {}
	}
	reader, release := f.reps.BeginLatestDataRepositoryAddressRead()
	f.addressReader = &reader
	return func() {
		f.addressReader = nil
		release()
	}
}

// lookupTargetIsDeleted はターゲットIDの最新版が削除済みかを返します。
// 第2戻り値はアドレス表にそのIDがあったかどうかです。
func (f *miReKyouTargetFilter) lookupTargetIsDeleted(targetID string) (bool, bool) {
	if f.addressReader != nil {
		address, exist := f.addressReader.Get(targetID)
		return address.IsDeleted, exist
	}
	address, exist := f.reps.GetLatestDataRepositoryAddress(targetID)
	return address.IsDeleted, exist
}

func (f *miReKyouTargetFilter) isMatch(targetID string) bool {
	if f.allowAll {
		return true
	}
	isDeleted, exist := f.lookupTargetIsDeleted(targetID)
	if !exist || isDeleted {
		return false
	}
	if f.useWordFilter && !f.wordMatchTargetIDs[targetID] {
		return false
	}
	return true
}

// newMiReKyouTargetFilter はターゲットKyouの存在確認の準備をします。
// MiReKyouはタイトルを持たないため、ワード検索はターゲットKyouへ委譲します。
// 委譲は候補行の参照先が分かってから resolveWordMatches で行います（ワード条件があるとき、
// isMatch の前に必ず呼ぶこと。呼ばないとワード条件付きの検索がすべて外れます）。
func newMiReKyouTargetFilter(ctx context.Context, repsWithoutMiReKyou *GkillRepositories, query *find.FindQuery) (*miReKyouTargetFilter, error) {
	if repsWithoutMiReKyou == nil {
		// リポジトリ群をたどれない場合はターゲット解決を行わない
		return &miReKyouTargetFilter{allowAll: true}, nil
	}

	if err := repsWithoutMiReKyou.EnsureLatestDataRepositoryAddresses(ctx); err != nil {
		err = fmt.Errorf("error at get all latest data repository addresses: %w", err)
		return nil, err
	}

	return &miReKyouTargetFilter{
		reps:               repsWithoutMiReKyou,
		query:              query,
		useWordFilter:      isWordFilterEnabled(query),
		wordMatchTargetIDs: map[string]bool{},
	}, nil
}

// resolveWordMatches は候補行の参照先IDについてワード委譲検索を行い、一致した参照先IDを記録します。
//
// 委譲は参照先IDに絞って引きます（target_resolution_memo.go の narrowWordQueryToTargetIDs）。
// 以前は候補行を読む前に利用者の条件のまま実データrep全部を検索していました。
// リポジトリ横断の検索なので、MiReKyou 自身のロックと最新版アドレスの読み取りロック
// （beginTargetAddressRead）の外で呼ぶこと。
func (f *miReKyouTargetFilter) resolveWordMatches(ctx context.Context, targetIDs map[string]struct{}) error {
	if f.allowAll || !f.useWordFilter {
		return nil
	}
	// repsWithoutMiReKyou.Reps は cloneRepositoriesWithoutMiReKyou が
	// collectTargetDataRepositories() の結果を入れたものなので、同じ集合
	wordMatchTargetIDs, err := resolveMiReKyouWordMatchTargetIDs(ctx, f.reps.collectTargetDataRepositories(), f.query, targetIDs)
	if err != nil {
		return err
	}
	f.wordMatchTargetIDs = wordMatchTargetIDs
	return nil
}
