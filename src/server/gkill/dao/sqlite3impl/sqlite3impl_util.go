// Package sqlite3impl はSQLite3接続とSQL組み立ての共通ユーティリティ。
package sqlite3impl

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"runtime"
	"strings"

	"github.com/google/uuid"
	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl/sqliteuri"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"

	"database/sql"

	_ "modernc.org/sqlite"
)

const TimeLayout = "2006-01-02T15:04:05-07:00"

// sensitiveLogColumns はTraceSQLログで値をマスクする機密カラム名です。
var sensitiveLogColumns = map[string]struct{}{
	"GOOGLE_MAP_API_KEY":             {},
	"GKILL_NOTIFICATION_PRIVATE_KEY": {},
	"PASSWORD_SHA256":                {},
	"PASSWORD_HASH":                  {},
	"PASSWORD_RESET_TOKEN":           {},
}

// MaskSensitiveValueForLog は機密カラムの値をログ用に "***" へ置き換えます。
// SQLの実行引数には使わず、TraceSQLログ出力にのみ使うこと。
func MaskSensitiveValueForLog(key string, value any) any {
	if _, ok := sensitiveLogColumns[key]; ok {
		return "***"
	}
	return value
}

func EscapeSQLite(str string) string {
	return strings.ReplaceAll(str, "'", "''")
}

// EscapeLikePattern はLIKEパターンに埋め込む検索語の % _ \ をリテラル扱いさせるためにエスケープします。
// 生成側の `LIKE ?` には必ず ` ESCAPE '\'` を併記すること。
// 以前は未エスケープのままで、検索語「100%」が前方一致に変わったり、
// 除外語「%」で全件が消えたり、snake_case の「_」が任意1文字にマッチしたりしていました。
// Go側のワード判定(strings.Contains)はリテラル一致なので、これでrep間の意味も揃います。
func EscapeLikePattern(word string) string {
	word = strings.ReplaceAll(word, `\`, `\\`)
	word = strings.ReplaceAll(word, `%`, `\%`)
	word = strings.ReplaceAll(word, `_`, `\_`)
	return word
}

// sqliteDataDSNParams は実データDBを開くときのPRAGMAです。
//
// journal_mode は DELETE のまま変えないこと。
// WALにすると -wal / -shm のサイドカーができ、.db 単体をコピーしても
// 未チェックポイントの内容が失われる。gkillはrepを端末ごとの .db ファイルとして
// コピーして使う作りで、バックアップも単純なファイルコピーで済ませたいので、
// ここは意図的にWALを使わない。（キャッシュ側は別で、そちらはWALを使っている）
//
// synchronous は FULL にすること。NORMAL へ戻さない。
// 耐久性は journal_mode との**組み合わせ**で決まり、DELETE + NORMAL だけが
// 電源断・I/O断でDBそのものが破損しうる組み合わせになる。
// WAL + NORMAL なら最悪でも最後のトランザクションを失うだけで済むが、
// ここは上のとおり DELETE なので、その保証を synchronous 側で買う必要がある。
// 「WALでもNORMALで平気なのだから」で戻すと、失われるものが「1トランザクション消える」から
// 「DBが開けなくなる」へ変わる。速さと引き換えにしてよい性質ではない。
// documents/adr/0215-data-db-synchronous-full.md
//
// cache_size / temp_store / mmap_size は未設定だったので足した。
//   - cache_size: デフォルトは -2000 (2MB)。接続ごとの上限で、実体ファイル数ぶん
//     積み上がりうるので控えめに 8MB にしてある
//   - temp_store: デフォルトは FILE。ORDER BY の一時ソートがディスクに書かれるのを防ぐ
//   - mmap_size: 大きいDBで効果が大きい。実測(数十MBのURLog.dbを全件スキャン)で
//     数百ms -> 数ms。小さいDBでは差が出ない。
//     ページをOSキャッシュからSQLiteのバッファへ複写しなくて済むため。
const sqliteDataDSNParams = "?_pragma=busy_timeout(6000)" +
	"&_pragma=synchronous(FULL)" +
	"&_pragma=journal_mode(DELETE)" +
	"&_pragma=cache_size(-8000)" +
	"&_pragma=temp_store(MEMORY)" +
	"&_pragma=mmap_size(268435456)"

// ConfigDBDSNParams は設定DB（configs/ 配下の account.db / user_config.db など）を
// 開くときのPRAGMAです。
//
// 実データDBの sqliteDataDSNParams とは別物で、cache_size / temp_store / mmap_size を持たない。
// 設定DBは小さく全件スキャンも起動時だけなので、あちらの実測（数十MBのDBで数百ms -> 数ms）は当てはまらない。
//
// journal_mode と synchronous の組み合わせは実データDB側と同じ理由で DELETE + FULL にすること。
// **設定DBが破損すると rep 定義そのものが読めなくなり、そのユーザの全APIが失敗する。**
// 実データDB1本の破損より影響が広いので、ここを NORMAL に戻す理由はない。
// documents/adr/0215-data-db-synchronous-full.md
//
// この定数を各DAOへコピーして散らさないこと。以前は8ファイルが同じ文字列を直書きしており、
// 片方だけ直すと設定DBと実データDBで耐久性が非対称になることに気付けなかった。
const ConfigDBDSNParams = "?_pragma=busy_timeout(6000)" +
	"&_pragma=synchronous(FULL)" +
	"&_pragma=journal_mode(DELETE)"

// KeepConfigDBConnections は設定DBの接続を、同時に使った本数（CPU 数まで）だけ返却後も開いたままにする。
//
// database/sql のデフォルトでは返却後に残す接続は2本で、3本目以降は返却のたびに閉じる。
// 認証やサーバ設定の読み取りは要求ごとに並行して来るので、閉じた接続を次の要求で開き直し、
// そのたびに上の PRAGMA を実行し直していた。開ける本数の上限（SetMaxOpenConns）は変えない
// （行を読みながら同じ DB へもう1本問い合わせる処理が、上限で待ち続けないように）。
// 設定DBを sql.Open したら必ず呼ぶこと。
func KeepConfigDBConnections(db *sql.DB) {
	db.SetMaxIdleConns(runtime.NumCPU())
}

// SQLiteFileURI はファイルのパス（またはメモリ DB の名前）を SQLite の file: URI にする。
// sql.Open("sqlite", ...) の DSN を "file:" + パスの連結で組まず、必ずこれを通すこと（後ろに "?..." の引数を足してよい）。
//
// パスに `#` があると SQLite はそこから先を捨て、**エラーを出さずに切り詰めた別のパスの DB を開く（無ければ作る）**。
// `%` + 16進2桁は文字にデコードされ、`?` はそこから先が引数になる。パスにはホームと利用者 ID が入り、
// Windows のユーザー名には `#` と `%` が使える。規則の本文は sqliteuri.FileURI（プラグイン SDK と共有する）。
// 守るテストは sqlite_file_uri_test.go（特殊文字を含むパスで、ちょうどそのパスにファイルができて読み書きできること。
// "file:" の連結があれば失敗させるソーススキャンも同じファイル）。
func SQLiteFileURI(path string) string {
	return sqliteuri.FileURI(path)
}

// Preparer は *sql.DB / *sql.Tx / *sql.Conn が共通に持つ PrepareContext だけを切り出したもの。
//
// 各 rep の追記 INSERT（insertXxxRow）はこれを受け取る。rep 自身の接続（AddXxxInfo）にも、
// commit_tx が書き込み rep のファイルを ATTACH した1接続のトランザクションにも同じ SQL を打つため。
// documents/adr/0219-commit-tx-is-one-sqlite-transaction.md
type Preparer interface {
	PrepareContext(ctx context.Context, query string) (*sql.Stmt, error)
}

// openExistingMode と openOrCreateMode は SQLite の URI の mode。
//
// デフォルト（mode なし）は rwc で、ファイルが無ければ空のDBを作る。rep のファイルは端末同期で
// 届くもので、gkill が作ってよいのは書き込み rep を初めて置くときだけ。
// 読むだけの rep のファイルが消えたあとで開き直して空のDBを作ると、その空のDBが
// 「新しいファイル」として同期で全保存側の中身のあるファイルを上書きする。
// documents/adr/0223-never-recreate-a-missing-rep-db.md
const (
	openExistingMode = "&mode=rw"
	openOrCreateMode = "&mode=rwc"
)

// RequireDBFile は filename が既にあることを確かめる。無ければ os.ErrNotExist を包んだエラーを返す。
//
// mode=rw だけでも SQLite は作らないが、エラーが「unable to open database file」になり、
// 「ファイルが無い」のか「開けない」のかを呼び出し元が見分けられない。先に stat して
// errors.Is(err, os.ErrNotExist) で判定できるようにする。
func RequireDBFile(filename string) error {
	if _, err := os.Stat(filename); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("database file %s does not exist. gkill does not recreate it: %w", filename, os.ErrNotExist)
		}
		return fmt.Errorf("error at stat database file %s: %w", filename, err)
	}
	return nil
}

// GetSQLiteDBConnection は既にある rep のDBファイルを開く。**ファイルが無ければ作らずにエラーを返す。**
//
// 読むだけの rep は呼ばれるたびにここで開き直すので、ここで作ると、利用者が消したファイルが
// 次の検索やキャッシュ更新で空のDBとして復活する。新しく作ってよいのは
// OpenRepositoryDBConnection(allowCreate=true) / CreateSQLiteDBConnection を通したときだけ。
func GetSQLiteDBConnection(ctx context.Context, filename string) (*sql.DB, error) {
	if err := RequireDBFile(filename); err != nil {
		return nil, err
	}
	return openSQLiteDBConnection(filename, openExistingMode)
}

// CreateSQLiteDBConnection は rep のDBファイルを開き、無ければ空のDBを作る。
// 書き込み rep を初めて置くときと、gkill 自身が持つファイル（ローカルキャッシュ等）だけに使うこと。
func CreateSQLiteDBConnection(ctx context.Context, filename string) (*sql.DB, error) {
	return openSQLiteDBConnection(filename, openOrCreateMode)
}

// OpenRepositoryDBConnection は rep のコンストラクタ用。allowCreate が true のときだけ無いファイルを作る。
// rep のコンストラクタは fullConnect（= 書き込み rep）をそのまま渡す。
func OpenRepositoryDBConnection(ctx context.Context, filename string, allowCreate bool) (*sql.DB, error) {
	if allowCreate {
		return CreateSQLiteDBConnection(ctx, filename)
	}
	return GetSQLiteDBConnection(ctx, filename)
}

func openSQLiteDBConnection(filename string, mode string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", SQLiteFileURI(filename)+sqliteDataDSNParams+mode)
	if err != nil {
		err = fmt.Errorf("error at open database %s: %w", filename, err)
		return nil, err
	}
	// デフォルトの MaxIdleConns は2しかなく、同時2本を超えた接続は使い終わると即閉じられる。
	// そのたびにSQLiteのページキャッシュが捨てられるので、
	// 同時に開ける本数と同じだけ保持させる。
	db.SetMaxOpenConns(runtime.NumCPU())
	db.SetMaxIdleConns(runtime.NumCPU())
	db.SetConnMaxLifetime(0)
	return db, err
}

// OpenSQLiteDBConnectionForTx は commit_tx 用に、データ用 DSN + BEGIN IMMEDIATE で1本だけ開く。
//
// ATTACH は接続単位の状態なので、プールから毎回違う接続が出てくる通常の *sql.DB では
// 「ATTACH した接続」と「INSERT を打つ接続」がずれる。MaxOpenConns を 1 にしてそれを防ぐ。
// 呼び出し側は使い終わったら Close すること（rep 自身の接続とは別物で、共有しない）。
//
// 書き込み rep のファイルは読み込み時に作ってあるので、ここでは作らない（GetSQLiteDBConnection と同じ）。
// 起動後に消えていたら、空のDBへ書いて「書けたことにする」のではなくエラーにする。
func OpenSQLiteDBConnectionForTx(ctx context.Context, filename string) (*sql.DB, error) {
	if err := RequireDBFile(filename); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", SQLiteFileURI(filename)+sqliteDataDSNParams+openExistingMode+"&_txlock=immediate")
	if err != nil {
		err = fmt.Errorf("error at open database for tx %s: %w", filename, err)
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	return db, nil
}

// GenerateFindSQLCommon は全リポジトリ共通の検索WHERE句（と必要ならORDER BY）を組み立てます。
//
// SQLの組み立てには strings.Builder を使うこと。
// ここは `ID IN (?, ?, ...)` を検索対象repの全ID数ぶん展開するため、
// `sql += ...` のループだと連結のたびに全体をコピーしてO(n^2)になります。
// 実測で千件=数ms / 数千件=百ms級 / 10万件=数十秒かかっていました。
//
// tableName / tableNameAlias は「最新のレコード判定」の相関サブクエリへそのまま埋める。
// 呼び出し側で QuoteIdent を通した識別子（実 rep の "KMEMO" のような固定の英大文字名はそのままでよい）を渡すこと。
// キャッシュ rep の表名は利用者 ID を含み（"<利用者ID>_KMEMO"）、利用者 ID には `-`・空白・`.`・日本語が入りうる
// （Windows インストーラーは Windows のユーザー名をそのまま利用者 ID にする）。引用せずに渡すと SQL の構文エラーになり、
// 認証ミドルウェアの GetRepositories ごと失敗してその利用者の全 API が 500 になる。
// ここで引用しないのは、既に QuoteIdent 済みの名前を渡している呼び出し側があり、二重に引用すると別の名前になるため。
// これを確かめるテストは dao/reps の table_name_quote_test.go（ソーススキャンと、特殊文字を含む利用者 ID での実行）。
//
// rep名の条件をここへ足さない理由（暫定的に却下。相関サブクエリに足すと最新版判定が正しく働かなくなる）:
// documents/adr/0102-no-rep-name-in-sql.md
// 時刻列を unixepoch の式インデックスで引く理由（生成SQLと索引の式がずれると、エラーも出ずに全件スキャンに戻る）:
// documents/adr/0205-unixepoch-expression-index.md
func GenerateFindSQLCommon(query *find.FindQuery, tableName string, tableNameAlias string, whereCounter *int, onlyLatestData bool, relatedTimeColumnName string, findWordTargetColumns []string, findWordUseLike bool, ignoreFindWord bool, appendOrderBy bool, ignoreCase bool, queryArgs *[]any) (string, error) {
	sqlBuilder := &strings.Builder{}
	// ID列挙とワード条件で膨らむぶんを概算で先に確保しておく
	sqlBuilder.Grow(256 + len(query.IDs)*5 + len(findWordTargetColumns)*(len(query.Words)+len(query.NotWords))*96)

	// CASE無視（大文字小文字無視）の場合は完全一致（=・<>）にだけ LOWER をいれる。
	//
	// LIKE には LOWER を付けない。SQLite の LIKE はもともと ASCII の大文字と小文字を区別せず
	// （PRAGMA case_sensitive_like はどこでも設定していない）、LOWER() も ASCII だけを小文字にする
	// （modernc の SQLite に ICU は入っていない）ので、`LOWER(列) LIKE LOWER(?)` と `列 LIKE ?` は
	// 全角・アクセント付きの文字・数値の列・NULL を含めて同じ行に一致する（like_without_lower_test.go）。
	// LOWER を付けると、行ごとに列の文字列をコピーして小文字にするぶんだけ遅かった（ADR-0129）。
	lower := ""
	if ignoreCase {
		lower = "LOWER"
	}

	// WHERE
	// id検索である場合のSQL追記（IDs=nilは未使用、非nil空は0件指定）
	ids := query.IDs

	if ids != nil {
		if len(ids) != 0 {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(" ID IN (")
			for i, id := range ids {
				sqlBuilder.WriteString(" ? ")
				*queryArgs = append(*queryArgs, id)
				if i != len(ids)-1 {
					sqlBuilder.WriteString(", ")
				}
				*whereCounter++
			}
			sqlBuilder.WriteString(")")
		} else {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(" 0 = 1 ")
			// ここでカウンタを進めないと、直後の「条件が1つも無ければ 0 = 0 」が
			// 区切りなしで続いて " 0 = 1  0 = 0 " という構文エラーになる。
			// 空のrep（最新版アドレスが1件も無いrep）を検索すると必ず起きる。
			*whereCounter++
		}
	}
	if *whereCounter == 0 {
		sqlBuilder.WriteString(" 0 = 0 ")
	}
	*whereCounter++

	// ワード検索のSQL追記。
	//
	// 規則は api/find_word（Go側の判定）と同じで、**片方だけを変えないこと**:
	//   - 肯定語は「対象列のどれかに含む OR ID が語で始まる」。ID は前方一致だけ。
	//     部分一致だったころは `1` / `a` / `cafe` のような hex だけの短い語が UUID に偶然含まれ、
	//     本文と無関係な記録が「ランダムに」出ていた（1文字なら ~86% の UUID が当たる）。
	//     前方一致でも短い語は先頭に一致する（気分の `8` で git のコミットが出た）ので、
	//     ID の前方一致は find_word.IsIDPrefixMatchWord（7文字以上）の語だけ（ADR-0114）。
	//     UUID 全体の貼り付けと git の短縮ハッシュ（デフォルト7文字）はそのまま引ける。
	//     完全一致（findWordUseLike=false）は偶然には一致しないので長さを問わない。
	//   - and検索は「語ごとにAND、列どうしはOR」。外側を列にしてANDで連結すると「全列に含む」に
	//     なってしまい、URLog(URL/TITLE/DESCRIPTION)やNlog(TITLE/SHOP)のように複数列を持つrepで、
	//     片方の列にしか無い語が見つからなくなる。
	//   - 除外語は「対象列のどれにも含まない」。**ID は見ない**（同じ理由で `-1` が無関係な記録を消していた）。
	//     否定側の対象列はIFNULLで包む。SQLの NULL NOT LIKE x はNULL(false 扱い)なので、
	//     そのままだとNULL列を持つ行(urlogのDESCRIPTION等)が除外語と無関係でもすべて消えてしまう。
	//   - query.WordsSkipIDMatch が true なら肯定語でも ID を見ない（除外語を肯定語として再検索する内部クエリ用）。
	if query.HasWordFilter() {
		appendWordSQL := func(word string) {
			sqlBuilder.WriteString(" ( ")
			for i, findWordTargetColumnName := range findWordTargetColumns {
				if i != 0 {
					sqlBuilder.WriteString(" OR ")
				}
				if findWordUseLike {
					fmt.Fprintf(sqlBuilder, "%s LIKE ? ESCAPE '\\'", findWordTargetColumnName)
					*queryArgs = append(*queryArgs, "%"+EscapeLikePattern(word)+"%")
				} else {
					fmt.Fprintf(sqlBuilder, "%s(%s) = %s(?)", lower, findWordTargetColumnName, lower)
					*queryArgs = append(*queryArgs, word)
				}
			}
			if !query.WordsSkipIDMatch && (!findWordUseLike || find_word.IsIDPrefixMatchWord(word)) {
				if len(findWordTargetColumns) != 0 {
					sqlBuilder.WriteString(" OR ")
				}
				if findWordUseLike {
					sqlBuilder.WriteString("ID LIKE ? ESCAPE '\\'")
					*queryArgs = append(*queryArgs, EscapeLikePattern(word)+"%")
				} else {
					fmt.Fprintf(sqlBuilder, "%s(%s) = %s(?)", lower, "ID", lower)
					*queryArgs = append(*queryArgs, word)
				}
			} else if len(findWordTargetColumns) == 0 {
				// 見る列が無く ID も見ない（内部クエリ、または ID の前方一致には短すぎる語）なら、
				// 語に一致しうる文字列が無い
				sqlBuilder.WriteString(" 0 = 1 ")
			}
			sqlBuilder.WriteString(" ) ")
		}
		appendNotWordSQL := func(notWord string) {
			sqlBuilder.WriteString(" ( ")
			for i, findWordTargetColumnName := range findWordTargetColumns {
				if i != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				if findWordUseLike {
					fmt.Fprintf(sqlBuilder, "IFNULL(%s,'') NOT LIKE ? ESCAPE '\\'", findWordTargetColumnName)
					*queryArgs = append(*queryArgs, "%"+EscapeLikePattern(notWord)+"%")
				} else {
					fmt.Fprintf(sqlBuilder, "%s(IFNULL(%s,'')) <> %s(?)", lower, findWordTargetColumnName, lower)
					*queryArgs = append(*queryArgs, notWord)
				}
			}
			sqlBuilder.WriteString(" ) ")
		}

		if ignoreFindWord && len(findWordTargetColumns) != 0 {
			// 検索対象列はあるがSQLでは絞らない。
			// IDFRepのように、ファイル名だけでなくrep内相対パスや
			// .md/.txt の本文まで見てGo側で判定するリポジトリ向け。
			// ここでSQLが先に絞ると、列に無い語がGo側の判定に到達できなくなる。
		} else {
			// 検索対象列が無い呼び出し（ReKyou / Mi / Tag / Notification の Get 系など、ID 指定で1件を引く
			// 内部クエリ）もここを通る。肯定語は ID の前方一致だけ、除外語は ID を見ないので何も出さない。
			// Kyou の検索経路でここへ来る型は無い（Lantana も MOOD 列を見る）。
			// 以前は無条件で 1=0 を出力しており、ID検索が働かないうえ、除外語だけの検索でも全件が消えていた。
			if len(query.Words) != 0 {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				sqlBuilder.WriteString(" ( ")
				for i, word := range query.Words {
					if i != 0 {
						if query.WordsAnd {
							sqlBuilder.WriteString(" AND ")
						} else {
							sqlBuilder.WriteString(" OR ")
						}
					}
					appendWordSQL(word)
					*whereCounter++
				}
				sqlBuilder.WriteString(" ) ")
			}
			if len(query.NotWords) != 0 && len(findWordTargetColumns) != 0 {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				sqlBuilder.WriteString(" ( ")
				for i, notWord := range query.NotWords {
					if i != 0 {
						sqlBuilder.WriteString(" AND ")
					}
					appendNotWordSQL(notWord)
					*whereCounter++
				}
				sqlBuilder.WriteString(" ) ")
			}
		}
	}

	// 日付範囲指定ありの場合
	useCalendar := query.HasCalendarFilter()
	calendarStartTime := query.CalendarStartTime
	calendarEndTime := query.CalendarEndTime

	// UPDATE_TIMEか、Calendarの条件をSQLに追記
	// UpdateTime指定(非nil)が優先で、未指定ならCalendar側を使う
	if query.UpdateTime != nil {
		if strings.HasSuffix(relatedTimeColumnName, "_UNIX") { // UNIXついてればキャッシュでしょ（適当）
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			fmt.Fprintf(sqlBuilder, "%s = ?", "UPDATE_TIME_UNIX")
			*queryArgs = append(*queryArgs, ((query.UpdateTime).Unix()))
			*whereCounter++
		} else {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			fmt.Fprintf(sqlBuilder, "unixepoch(%s) = unixepoch(?)", "UPDATE_TIME")
			*queryArgs = append(*queryArgs, ((query.UpdateTime).Format(TimeLayout)))
			*whereCounter++
		}
	} else if useCalendar {
		// 開始日時を指定するSQLを追記
		if calendarStartTime != nil {
			if strings.HasSuffix(relatedTimeColumnName, "_UNIX") {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				fmt.Fprintf(sqlBuilder, "%s >= ?", relatedTimeColumnName)
				*queryArgs = append(*queryArgs, calendarStartTime.Unix())
				*whereCounter++
			} else {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				fmt.Fprintf(sqlBuilder, "unixepoch(%s) >= unixepoch(?)", relatedTimeColumnName)
				*queryArgs = append(*queryArgs, calendarStartTime.Format(TimeLayout))
				*whereCounter++
			}
		}

		// 終了日時を指定するSQLを追記
		if calendarEndTime != nil {
			if strings.HasSuffix(relatedTimeColumnName, "_UNIX") {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				fmt.Fprintf(sqlBuilder, "%s <= ?", relatedTimeColumnName)
				*queryArgs = append(*queryArgs, calendarEndTime.Unix())
				*whereCounter++
			} else {
				if *whereCounter != 0 {
					sqlBuilder.WriteString(" AND ")
				}
				fmt.Fprintf(sqlBuilder, "unixepoch(%s) <= unixepoch(?)", relatedTimeColumnName)
				*queryArgs = append(*queryArgs, calendarEndTime.Format(TimeLayout))
				*whereCounter++
			}
		}
	}

	// 時間範囲指定ありの場合
	usePeriodOfTime := query.HasPeriodOfTimeFilter()

	// 時間帯比較用。列側はローカル時刻の "HH:MM:SS" 文字列にし、バインド値は
	// 正規化済みの「その日の何秒目か」を同じ書式にした文字列（find.SecondOfDayToHHMMSS）と
	// 文字列比較する。秒の解釈（epoch か、その日の何秒目か）は find パッケージの
	// アクセサが定義元: documents/adr/0108-period-of-time-second-of-day.md
	timeExpr := ""
	if strings.HasSuffix(relatedTimeColumnName, "_UNIX") {
		timeExpr = "strftime('%H:%M:%S', datetime(" + relatedTimeColumnName + ", 'unixepoch', 'localtime'))"
	} else {
		timeExpr = "strftime('%H:%M:%S', datetime(" + relatedTimeColumnName + ", 'localtime'))"
	}

	if usePeriodOfTime {
		stSec, stOK := query.PeriodStartSecondOfDay()
		etSec, etOK := query.PeriodEndSecondOfDay()

		// start/end を両方指定している場合は「ひとかたまり」で付ける
		if stOK && etOK {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}

			sqlBuilder.WriteString(" ( ")
			sqlBuilder.WriteString(timeExpr + " >= ?")
			*queryArgs = append(*queryArgs, find.SecondOfDayToHHMMSS(stSec))

			if stSec > etSec {
				// 日付をまたぐ時間帯
				sqlBuilder.WriteString(" OR ")
			} else {
				// 通常
				sqlBuilder.WriteString(" AND ")
			}

			sqlBuilder.WriteString(timeExpr + " <= ?")
			*queryArgs = append(*queryArgs, find.SecondOfDayToHHMMSS(etSec))
			sqlBuilder.WriteString(" ) ")

			*whereCounter++
		} else if stOK {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(timeExpr + " >= ?")
			*queryArgs = append(*queryArgs, find.SecondOfDayToHHMMSS(stSec))
			*whereCounter++
		} else if etOK {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(timeExpr + " <= ?")
			*queryArgs = append(*queryArgs, find.SecondOfDayToHHMMSS(etSec))
			*whereCounter++
		}

		// 曜日判定（nil=曜日制限なし / 非nil空=0件 / 全7曜日=制限なし）
		// nil を len==0 や len!=7 の分岐へ進めると全件が消えるので、必ず nil を先に外すこと
		if query.PeriodOfTimeWeekOfDays == nil {
			// 曜日制限なし
		} else if len(query.PeriodOfTimeWeekOfDays) == 0 {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(" 0 = 1 ")
			*whereCounter++
		} else if len(query.PeriodOfTimeWeekOfDays) != 7 {
			weekExpr := ""
			if strings.HasSuffix(relatedTimeColumnName, "_UNIX") {
				weekExpr = "strftime('%w', datetime(" + relatedTimeColumnName + ", 'unixepoch', 'localtime'))"
			} else {
				weekExpr = "strftime('%w', datetime(" + relatedTimeColumnName + ", 'localtime'))"
			}

			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			sqlBuilder.WriteString(" " + weekExpr + " IN ( ")
			for i, w := range query.PeriodOfTimeWeekOfDays {
				fmt.Fprintf(sqlBuilder, "'%d'", w)
				if i != len(query.PeriodOfTimeWeekOfDays)-1 {
					sqlBuilder.WriteString(", ")
				}
			}
			sqlBuilder.WriteString(" ) ")
			*whereCounter++
		}
	}

	// 最新のレコード判定
	if onlyLatestData {
		if strings.HasSuffix(relatedTimeColumnName, "_UNIX") { // UNIXついてればキャッシュでしょ（適当）
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			fmt.Fprintf(sqlBuilder, " UPDATE_TIME_UNIX = ( SELECT MAX(UPDATE_TIME_UNIX) FROM %s AS INNER_TABLE WHERE ID = %s.ID )", tableName, tableNameAlias)
			*whereCounter++
		} else {
			if *whereCounter != 0 {
				sqlBuilder.WriteString(" AND ")
			}
			fmt.Fprintf(sqlBuilder, " UPDATE_TIME = ( SELECT UPDATE_TIME FROM %s AS INNER_TABLE WHERE INNER_TABLE.ID = %s.ID ORDER BY datetime(INNER_TABLE.UPDATE_TIME) DESC LIMIT 1 )", tableName, tableNameAlias)
			*whereCounter++
		}
	}

	// 削除済みであるかどうかのSQL追記
	// Repをまたぐことがあるのでここでは判定しない
	// FindFilterで判定する

	if *whereCounter == 0 {
		sqlBuilder.WriteString(" 0 = 0 ")
	}

	// ORDER BY
	//
	// 文字列の時刻列は unixepoch() で並べる。
	// RELATED_TIME はオフセット付きRFC3339で、実データにも +00:00 と +09:00 が
	// 混在しているため、文字列のまま並べると時系列にならない。
	// またWHERE側と式を揃えることで unixepoch(列) の式インデックスが
	// 並び替えにも使われ、一時ソートが不要になる。
	if appendOrderBy {
		if strings.HasSuffix(relatedTimeColumnName, "_UNIX") {
			fmt.Fprintf(sqlBuilder, " ORDER BY %s DESC ", relatedTimeColumnName)
		} else {
			fmt.Fprintf(sqlBuilder, " ORDER BY unixepoch(%s) DESC ", relatedTimeColumnName)
		}
	}

	return sqlBuilder.String(), nil
}

// EnsureUnixepochIndex は文字列の時刻列に対する式インデックスを作成します。
//
// 時刻列はRFC3339の文字列で入っており、実データでもオフセットが混在しています
// (TAG.RELATED_TIME は +00:00 が数千行 / +09:00 が数百行)。
// そのため範囲比較も並び替えも unixepoch() を通す必要がありますが、
// 列に関数を適用すると通常のインデックスは一切使われません。
// 式そのものにインデックスを付けることで SCAN が SEARCH になります。
//
// GenerateFindSQLCommon が生成する式と完全に一致していなければ使われません。
// CAST を挟む・'auto' を足す・strftime('%s',...) で書くといった些細な違いでも
// エラーにならず全件スキャンに戻るので、SQL側を変えるときは必ず
// EXPLAIN QUERY PLAN に SEARCH が出ることを確認してください。
//
// なお 'localtime' 修飾子は実行のたびに結果が変わりうるとみなされ、式インデックスには使えません。
func EnsureUnixepochIndex(ctx context.Context, db *sql.DB, tableName string, timeColumnNames ...string) error {
	for _, timeColumnName := range timeColumnNames {
		indexName := "INDEX_" + tableName + "_" + timeColumnName + "_UNIXEPOCH"
		indexSQL := fmt.Sprintf(
			"CREATE INDEX IF NOT EXISTS %s ON %s (unixepoch(%s) DESC);",
			QuoteIdent(indexName), QuoteIdent(tableName), timeColumnName,
		)
		gkill_log.LogIndexSQL(ctx, indexSQL)
		if _, err := db.ExecContext(ctx, indexSQL); err != nil {
			return fmt.Errorf("error at create unixepoch index %s on %s: %w", indexName, tableName, err)
		}
	}
	return nil
}

// EnsureUnixColumnIndex はキャッシュ側の _UNIX 整数列に索引を作成します。
//
// キャッシュ表の既存索引は (ID, RELATED_TIME_UNIX, UPDATE_TIME_UNIX) と
// ID が先頭なので、時刻範囲の絞り込みにも ORDER BY にも使えません。
// 時刻列を先頭にした索引を別に付けます。
func EnsureUnixColumnIndex(ctx context.Context, db *sql.DB, tableName string, columnNames ...string) error {
	for _, columnName := range columnNames {
		indexName := "INDEX_" + tableName + "_" + columnName + "_ONLY"
		// 列名も識別子としてエスケープする。現在の呼び出し元はすべてリテラルを渡すが、
		// そのまま通すと将来変数を渡されたときに気づけない。
		indexSQL := fmt.Sprintf(
			"CREATE INDEX IF NOT EXISTS %s ON %s (%s DESC);",
			QuoteIdent(indexName), QuoteIdent(tableName), QuoteIdent(columnName),
		)
		gkill_log.LogIndexSQL(ctx, indexSQL)
		if _, err := db.ExecContext(ctx, indexSQL); err != nil {
			return fmt.Errorf("error at create unix column index %s on %s: %w", indexName, tableName, err)
		}
	}
	return nil
}

// EnsureTxIDIndex はトランザクション用一時表に (TX_ID, USER_ID, DEVICE) の索引を作成します。
//
// 一時表への問い合わせは13種すべてが
// `WHERE TX_ID = ? AND USER_ID = ? AND DEVICE = ?` の形をしているのに、
// 既存の索引はどれも ID か TARGET_ID が先頭で TX_ID を含んでいませんでした。
// commit_tx は1コミットにつき13repへ Get...ByTXID と DeleteByTXID を呼ぶので、
// 1コミットあたり最低26回の全表スキャンになります。
//
// 一時表は利用者単位の共有DBで、複数デバイス・複数トランザクションの行が同居するため、
// 行数に比例して劣化します。
func EnsureTxIDIndex(ctx context.Context, db *sql.DB, tableName string) error {
	indexName := "INDEX_" + tableName + "_TX_ID"
	indexSQL := fmt.Sprintf(
		"CREATE INDEX IF NOT EXISTS %s ON %s (TX_ID, USER_ID, DEVICE);",
		QuoteIdent(indexName), QuoteIdent(tableName),
	)
	gkill_log.LogIndexSQL(ctx, indexSQL)
	if _, err := db.ExecContext(ctx, indexSQL); err != nil {
		return fmt.Errorf("error at create tx id index %s on %s: %w", indexName, tableName, err)
	}
	return nil
}

func GenerateNewID() string {
	return uuid.New().String()
}

func DeleteAllIndex(db *sql.DB) error {
	rows, err := db.Query(`
SELECT name
FROM sqlite_master
WHERE type = 'index'
  AND name NOT LIKE 'sqlite_%'
  AND sql IS NOT NULL
ORDER BY name;
`)
	if err != nil {
		return fmt.Errorf("query indexes: %w", err)
	}
	defer func() {
		err := rows.Close()
		if err != nil {
			slog.Log(context.Background(), gkill_log.Debug, "error at defer close rows", "error", fmt.Sprintf("%q", err))
		}
	}()

	var names []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return fmt.Errorf("scan index name: %w", err)
		}
		names = append(names, n)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate indexes: %w", err)
	}

	if len(names) == 0 {
		return nil
	}

	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("begin: %w", err)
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

	if _, err := tx.Exec(`PRAGMA foreign_keys=OFF;`); err != nil {
		return fmt.Errorf("pragma foreign_keys: %w", err)
	}
	if _, err := tx.Exec(`PRAGMA busy_timeout=5000;`); err != nil {
		return fmt.Errorf("pragma busy_timeout: %w", err)
	}

	for _, n := range names {
		stmt := fmt.Sprintf(`DROP INDEX IF EXISTS %s;`, QuoteIdent(n))
		if _, err := tx.Exec(stmt); err != nil {
			return fmt.Errorf("drop index %q: %w", n, err)
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit: %w", err)
	}
	isCommitted = true
	return nil
}

func Optimize(db *sql.DB) error {
	if _, err := db.Exec(`PRAGMA busy_timeout=5000;`); err != nil {
		return fmt.Errorf("pragma busy_timeout: %w", err)
	}

	// REINDEX and ANALYZE can be run normally
	if _, err := db.Exec(`REINDEX;`); err != nil {
		return fmt.Errorf("REINDEX: %w", err)
	}
	if _, err := db.Exec(`ANALYZE;`); err != nil {
		return fmt.Errorf("ANALYZE: %w", err)
	}
	if _, err := db.Exec(`PRAGMA optimize;`); err != nil {
		return fmt.Errorf("PRAGMA optimize: %w", err)
	}

	// VACUUM should be outside any transaction
	if _, err := db.Exec(`VACUUM;`); err != nil {
		return fmt.Errorf("VACUUM: %w", err)
	}
	return nil
}

func QuoteIdent(s string) string {
	return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
}
