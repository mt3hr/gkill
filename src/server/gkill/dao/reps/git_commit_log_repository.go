package reps

import (
	"context"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"
)

// GitCommitLogRepository はgitコミットログのリポジトリが実装するインターフェースです。
//
// 実体はローカルのgitリポジトリで、gkillからの書き込みの手段はありません（Add*Infoがありません）。
// コミットは変わらないのでバージョンは常に1つだけで、IsDeletedは常にfalse、
// RelatedTime / CreateTime / UpdateTime はいずれもコミッタ日時、DataTypeは "git_commit_log" 固定です。
//
// キャッシュ実装はキャッシュ構築中だけ下層のgitリポジトリから読みます。
// 集約（GitCommitLogRepositories）にはそのための逐次処理の実装（XxxSequential）があるので、
// threads.Goのスロットを保持したまま呼ぶときはそちらを使ってください。
type GitCommitLogRepository interface {
	// FindKyous の仕様は Repository.FindKyous を参照。
	// git logをスキャンしてKyouを組み立てます。
	// gitコミットに削除の概念が無いため、削除に関する検索条件は一切働きません
	// (IncludeDeletedData を立てても結果は変わりません)。
	FindKyous(ctx context.Context, query *find.FindQuery) (map[string][]Kyou, error)

	// GetKyou の仕様は Repository.GetKyou を参照。id はコミットハッシュです。
	GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error)

	// GetKyouHistories の仕様は Repository.GetKyouHistories を参照。
	// コミットは変わらないので、見つかれば1件、見つからなければ0件です。
	GetKyouHistories(ctx context.Context, id string) ([]Kyou, error)

	// GetPath の仕様は Repository.GetPath を参照。
	// コミットは個別のファイルを持たないため、idの有無にかかわらずgitリポジトリのパスを返します。
	GetPath(ctx context.Context, id string) (string, error)

	// UpdateCache の仕様は Repository.UpdateCache を参照。
	// キャッシュしないgit実装は全refのハッシュを前回と比べ、LastUpdateCacheChanged の判定材料を更新します。
	// キャッシュ実装は変更があったコミットだけを差分でキャッシュDBへ取り込みます。
	UpdateCache(ctx context.Context) error
	// LastUpdateCacheChanged は直近のUpdateCacheでrefが動いたかを返します。
	// キャッシュ実装はこれがfalseなら取り込みをスキップします。
	LastUpdateCacheChanged() bool

	// GetLatestDataRepositoryAddress の仕様は Repository.GetLatestDataRepositoryAddress を参照。
	// TargetIDはコミットハッシュ、DataUpdateTimeはコミッタ日時で、IsDeletedは常にfalseです。
	GetLatestDataRepositoryAddress(ctx context.Context, updateCache bool) ([]gkill_cache.LatestDataRepositoryAddress, error)

	// GetRepName の仕様は Repository.GetRepName を参照。gitリポジトリのディレクトリ名になります。
	GetRepName(ctx context.Context) (string, error)

	// Close の仕様は Repository.Close を参照。
	Close(ctx context.Context) error

	// FindGitCommitLog は検索条件に一致するコミットを、追加・削除行数込みで返します。
	//
	// FindKyousと違って行数集計（go-gitのStatsContext）を伴うぶん重く、
	// キャッシュしないgit実装は集計をワーカープールで並列に回します。
	// 並び順は保証しません。1件も一致しなければ (nil, nil) を返します。
	FindGitCommitLog(ctx context.Context, query *find.FindQuery) ([]GitCommitLog, error)

	// FindGitCommitLogByIDs は指定したコミットハッシュのぶんだけを行数込みで返します。
	//
	// キャッシュの差分更新（増えたコミットだけを取り込む）用です。
	// ids が空なら (nil, nil) を返します。
	// 見つからなかったidは結果に含まれないだけでエラーにはならず、並び順も保証しません。
	FindGitCommitLogByIDs(ctx context.Context, ids []string) ([]GitCommitLog, error)

	// GetGitCommitLog はコミットハッシュ id のGitCommitLogを1件返します。
	// updateTime を指定するとコミッタ日時が一致するものだけに絞ります。
	// 見つからない場合は (nil, nil) を返します（エラーではありません）。
	GetGitCommitLog(ctx context.Context, id string, updateTime *time.Time) (*GitCommitLog, error)

	// UnWrapTyped の仕様は Repository.UnWrap を参照。GitCommitLogRepository型で返します。
	UnWrapTyped() ([]GitCommitLogRepository, error)

	// UnWrap の仕様は Repository.UnWrap を参照。
	UnWrap() ([]Repository, error)
}
