package reps

import (
	"context"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// LantanaTempRepository は、まだ確定していないLantana（気分値）を置いておく一時リポジトリが実装するインターフェースです。
//
// 行は (txID, userID, device) でスコープされます。トランザクション中の書き込みは
// AddLantanaInfo でここに溜まり、/api/commit_tx が GetLantanasByTXID で取り出して
// 本体のリポジトリへコピーし、/api/discard_tx が DeleteByTXID で捨てます。
// 実体は利用者ごとの一時DB（デフォルトはインメモリ）上のLANTANA表ひとつです。
type LantanaTempRepository interface {
	// FindKyous の仕様は Repository.FindKyous を参照。
	//
	// ただしsqlite3実装は基底のlantana実装へ構造体変換で委譲しており、変換後は
	// 一時DBのハンドルではなく "lantana_temp" というファイル名でDBを開き直すため、
	// 一時表は読めずエラーになります。未確定データの取り出しには GetLantanasByTXID を使ってください。
	FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error)

	// GetKyou の仕様は Repository.GetKyou を参照。
	// FindKyous と同じ理由で、sqlite3実装は一時表を読めずエラーになります。
	GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error)

	// GetKyouHistories の仕様は Repository.GetKyouHistories を参照。
	// FindKyous と同じ理由で、sqlite3実装は一時表を読めずエラーになります。
	GetKyouHistories(ctx context.Context, id string) ([]Kyou, error)

	// GetPath の仕様は Repository.GetPath を参照。
	// 一時repは自分のファイルを持たないため、sqlite3実装は常にエラーを返します。
	GetPath(ctx context.Context, id string) (string, error)

	// UpdateCache の仕様は Repository.UpdateCache を参照。
	// 一時repはキャッシュも変更検知も持たないため、sqlite3実装では何もしません。
	UpdateCache(ctx context.Context) error

	// GetLatestDataRepositoryAddress の仕様は Repository.GetLatestDataRepositoryAddress を参照。
	// 未確定データは最新版の所在に含めないため、sqlite3実装は常にエラーを返します。
	GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error)

	// GetRepName の仕様は Repository.GetRepName を参照。
	// sqlite3実装は固定値 "lantana_temp" を返します。
	GetRepName(ctx context.Context) (string, error)

	// Close の仕様は Repository.Close を参照。
	// 一時DBは全一時repで共有しているため、sqlite3実装はDBを閉じません。
	Close(ctx context.Context) error

	// FindLantana は検索条件に一致するLantanaを気分値込みで返します。
	// FindKyous と同じ理由で、sqlite3実装は一時表を読めずエラーになります。
	FindLantana(ctx context.Context, query *find.FindQuery) ([]Lantana, error)

	// GetLantana は id に対応するLantanaを1件返します。updateTime が nil なら最新版です。
	// FindKyous と同じ理由で、sqlite3実装は一時表を読めずエラーになります。
	GetLantana(ctx context.Context, id string, updateTime *time.Time) (*Lantana, error)

	// GetLantanaHistories は id の全バージョンを返します。
	// FindKyous と同じ理由で、sqlite3実装は一時表を読めずエラーになります。
	GetLantanaHistories(ctx context.Context, id string) ([]Lantana, error)

	// AddLantanaInfo は lantana を (txID, userID, device) 付きで一時表に追記します。
	//
	// 本体のリポジトリと同じ追記専用で、更新は同一IDで新しいUPDATE_TIMEを持つバージョンの追加、
	// 削除は IsDeleted=true のバージョンの追加として表現します。
	// Mood の範囲（0〜10）はここでは検査しません。
	// 一意制約はないので、同じIDを何度追記してもエラーにはなりません。
	AddLantanaInfo(ctx context.Context, lantana Lantana, txID string, userID string, device string) error

	// GetKyousByTXID は未確定LantanaをKyouとして返す想定のメソッドです。
	//
	// ただしsqlite3実装のSQLが一時表に無い TARGET_REP_NAME 列を参照しているため、
	// 現状は必ずエラーになります。コミット処理は GetLantanasByTXID を使っており、
	// 本メソッドの呼び出し元はありません。
	GetKyousByTXID(ctx context.Context, txID string, userID string, device string) ([]Kyou, error)

	// GetLantanasByTXID は txID・userID・device の3つすべてに一致する未確定Lantanaを返します。
	//
	// 一致する行が無ければ空スライスを返します（エラーではありません）。
	// RepName は一時rep名、DataType は "lantana" で埋めます。
	// /api/commit_tx はこれで取り出した結果を本体のリポジトリへコピーします。
	GetLantanasByTXID(ctx context.Context, txID string, userID string, device string) ([]Lantana, error)

	// DeleteByTXID は (txID, userID, device) に一致する行を一時表から物理削除します。
	// 追記専用の本体リポジトリと違い、ここは実際に行を消します。
	// 一致する行が無くてもエラーにはなりません。
	DeleteByTXID(ctx context.Context, txID string, userID string, device string) error

	// UnWrapTyped は UnWrap と同じ処理で、LantanaTempRepository の型のまま末端の実装まで展開します。
	// 一時repはラッパではないので、sqlite3実装は自分自身1件だけを返します。
	UnWrapTyped() ([]LantanaTempRepository, error)

	// UnWrap の仕様は Repository.UnWrap を参照。
	// 一時repはラッパではないので、sqlite3実装は自分自身1件だけを返します。
	UnWrap() ([]Repository, error)
}
