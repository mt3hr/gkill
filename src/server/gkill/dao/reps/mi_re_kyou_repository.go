package reps

import (
	"context"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// MiReKyouRepository はMiReKyou（既存Kyouをタスク化したもの）のリポジトリが実装するインターフェースです。
//
// MiReKyouはタイトルを持たず TargetID の指すKyouを表示に使うため、
// 検索のたびに他のリポジトリ群をたどってターゲットを解決し、ワード検索もターゲットへ委譲します。
// その委譲先からMiReKyou自身を外すのが GetRepositoriesWithoutMiReKyouRep です。
//
// Miと同じく1件のMiReKyouを作成/チェック/期限/開始/終了の5つの時刻それぞれの行に展開するため、
// DataTypeは mirekyou_create / _check / _limit / _start / _end のいずれかになります。
// プレフィックスで判定するときは "mi" より先に "mirekyou" を見てください。
type MiReKyouRepository interface {
	// FindKyous の仕様は Repository.FindKyous を参照。
	//
	// 1件のMiReKyouが最大5件のKyou（5種類）になります。
	// どの種類を含めるかは query.IncludeCreateMi 等で決まり、
	// 対応する時刻がNULLの種類は出ません。
	// 「最新版のみ」の指定が使われるのは作成の行だけで、他の種類は常に最新版だけを返します。
	//
	// MiReKyou固有の絞り込みとして、ターゲットが解決できないものは結果から除外し、
	// ワード条件はMiReKyou自身では判定できないためターゲットKyouへ委譲します。
	// GetRepositoriesWithoutMiReKyouRep がnilを返す構成ではターゲット解決を行わず全件通します。
	FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error)

	// GetKyou の仕様は Repository.GetKyou を参照。
	// 5種類のうち最初に見つかった1件を返すため、DataTypeがどの種類になるかは決まっていません。
	GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error)

	// GetKyouHistories の仕様は Repository.GetKyouHistories を参照。
	// 5種類ぶんすべてをバージョンごとに返すので、1バージョンにつき最大5件になります。
	GetKyouHistories(ctx context.Context, id string) ([]Kyou, error)

	// GetPath の仕様は Repository.GetPath を参照。
	//
	// MiReKyouはファイル実体を持たないため、idを指定してもデータごとのパスにはならず
	// リポジトリ自身を指す値を返します。
	// 集約実装はidを持つリポジトリを探して最初に見つかったものの値を返すので、
	// id空文字で「リポジトリ自身」を取ることはできません（見つからずエラーになります）。
	GetPath(ctx context.Context, id string) (string, error)

	// UpdateCache の仕様は Repository.UpdateCache を参照。
	UpdateCache(ctx context.Context) error
	// LastUpdateCacheChanged は直近のUpdateCacheで下層に変更があったかを返します。
	// キャッシュ実装はこれがfalseならフルリビルドをスキップします。
	// 変更を実際に追跡するのはローカルキャッシュ実装だけで、
	// キャッシュしないsqlite3実装とキャッシュ実装は常にtrueを返します。
	LastUpdateCacheChanged() bool

	// GetLatestDataRepositoryAddress の仕様は Repository.GetLatestDataRepositoryAddress を参照。
	// TargetIDにはMiReKyou自身のIDが入り、リポスト対象のIDは TargetIDInData に入ります。
	GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error)

	// GetRepName の仕様は Repository.GetRepName を参照。
	GetRepName(ctx context.Context) (string, error)

	// Close の仕様は Repository.Close を参照。
	Close(ctx context.Context) error

	// FindMiReKyou は検索条件に一致するMiReKyouを返します。
	//
	// FindKyousのMiReKyou向けで、種類の選択・ターゲット解決・ワード委譲の扱いは同じです。
	// 同じMiReKyouが種類の数だけDataType違いで返ります。
	// 並び順は保証しません。
	FindMiReKyou(ctx context.Context, query *find.FindQuery) ([]MiReKyou, error)

	// GetMiReKyou は id に対応するMiReKyouを1件返します。
	// updateTime が nil なら最新バージョン、非nilならそのバージョンを返します。
	// 見つからない場合は (nil, nil) を返します（エラーではありません）。
	// 作成の行だけを使うためDataTypeは常に "mirekyou_create" です。
	GetMiReKyou(ctx context.Context, id string, updateTime *time.Time) (*MiReKyou, error)

	// GetMiReKyouHistories は id の全バージョンを返します。
	// 作成の行だけを使うので1バージョンにつき1件です。集約実装は UpdateTime の降順で返します。
	GetMiReKyouHistories(ctx context.Context, id string) ([]MiReKyou, error)

	// AddMiReKyouInfo はMiReKyouを1件追記します。
	//
	// 追記専用なので、更新は同一IDで新しいUPDATE_TIMEのバージョンを、
	// 削除は IsDeleted=true のバージョンを追加することで表します。
	// TargetIDが空（空白のみを含む）ならエラーにします。ターゲットのないMiReKyouは表示できないためです。
	// 集約（MiReKyouRepositories）は未実装でエラーを返すため、書き込み先のリポジトリを選んで呼んでください。
	AddMiReKyouInfo(ctx context.Context, mirekyou MiReKyou) error

	// GetMiReKyousAllLatest はターゲット解決を行わないそのままのMiReKyou（ID毎の最新版）を返します。
	// 削除済み（IsDeleted=true）も含みます。除外は呼び出し側の責務です。
	// 集約実装はID単位で UpdateTime が最大のものへまとめ、CreateTime の降順で返します。
	GetMiReKyousAllLatest(ctx context.Context) ([]MiReKyou, error)

	// GetBoardNames はMiReKyouが属するボード名の一覧を返します。
	//
	// 順序は保証せず、ボード名を設定していないMiReKyouぶんの空文字も含みます。
	// キャッシュしないsqlite3実装は表のDISTINCTなので削除済みや古いバージョンのボード名も混ざり、
	// 集約実装は未削除の最新版だけから集めます。
	GetBoardNames(ctx context.Context) ([]string, error)

	// GetRepositoriesWithoutMiReKyouRep はMiReKyou自身を除いたリポジトリ群のクローンを返します。
	//
	// ターゲット解決の無限再帰を防ぐためのものです。ReKyouも含めません
	// （ReKyou側はMiReKyouを含むので、両方向に含めると相互再帰します。この非対称は意図的です）。
	// リポジトリ群を持たない構成（TX中の一時リポジトリなど）では (nil, nil) を返します。
	// エラーではないので、呼び出し側はnilならターゲット解決を行わず全件通してください。
	GetRepositoriesWithoutMiReKyouRep(ctx context.Context) (*GkillRepositories, error)

	// UnWrapTyped の仕様は Repository.UnWrap を参照。MiReKyouRepository型で返します。
	UnWrapTyped() ([]MiReKyouRepository, error)

	// UnWrap の仕様は Repository.UnWrap を参照。
	UnWrap() ([]Repository, error)
}
