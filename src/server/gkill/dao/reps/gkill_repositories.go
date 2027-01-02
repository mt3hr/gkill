package reps

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
	gkill_cache "github.com/mt3hr/gkill/src/server/gkill/dao/reps/cache"

	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/threads"
)

var (
	// 全体で1つだけ起動されるように考慮。
	updateCacheThreadPool = make(chan any, 1)
)

func init() {
	updateCacheThreadPool <- struct{}{}
}

type GkillRepositories struct {
	userID string

	// wordSearchIndexes はキャッシュ rep に付けたワード検索の索引（word_search_fts_attach.go）
	wordSearchIndexes []*wordSearchFTSHandle

	Reps Repositories

	TagReps            TagRepositories
	TagRepsWatchTarget TagRepositories // 監視解除用

	TextReps            TextRepositories
	TextRepsWatchTarget TextRepositories // 監視解除用

	NotificationReps NotificationRepositories

	KmemoReps KmemoRepositories

	KCReps KCRepositories

	URLogReps URLogRepositories

	NlogReps NlogRepositories

	TimeIsReps TimeIsRepositories

	MiReps MiRepositories

	LantanaReps LantanaRepositories

	IDFKyouReps IDFKyouRepositories

	ReKyouReps ReKyouRepositories

	MiReKyouReps MiReKyouRepositories

	GitCommitLogReps GitCommitLogRepositories

	GPSLogReps GPSLogRepositories

	// PluginReps はプラグインリポジトリ一覧。Repsにも含まれる。
	// APIハンドラがGetContentHTML等を呼ぶ際に使用する。
	PluginReps []PluginRepository

	WriteTagRep TagRepository

	WriteTextRep TextRepository

	WriteNotificationRep NotificationRepository

	WriteKmemoRep KmemoRepository

	WriteKCRep KCRepository

	WriteURLogRep URLogRepository

	WriteNlogRep NlogRepository

	WriteTimeIsRep TimeIsRepository

	WriteMiRep MiRepository

	WriteLantanaRep LantanaRepository

	WriteIDFKyouRep IDFKyouRepository

	WriteReKyouRep ReKyouRepository

	WriteMiReKyouRep MiReKyouRepository

	WriteGPSLogRep GPSLogRepository

	// CachedReps はキャッシュrepが有効なときの、その実体を型別に保持したもの。
	// 書き込み後にキャッシュへ反映する経路は、必ずここを見ること
	// (WriteThroughXxxCacheを使う)。
	CachedReps CachedReps

	// loadFailuresは構築時に読み込めなかったrepの記録。
	// 直接触らず AppendLoadFailure / LoadFailures 経由で読み書きすること
	// (rep_load_failures.go)。
	loadFailures []RepLoadFailure

	LatestDataRepositoryAddressDAO gkill_cache.LatestDataRepositoryAddressDAO
	TempReps                       *TempReps

	// latestDataRepositoryAddressesはユーザ+デバイス単位で共有されるGkillRepositoriesが持つ。
	// 検索(FindKyous)と追加/更新(usecase, handle_commit_tx)の両方から触られるので、
	// ロックなしのmapのまま公開すると concurrent map read and map write でプロセスごと異常終了する
	// (この種のfatal errorはrecoverできない)。
	// 直接触らず、syncStateのlatestDataAddressesMutexで保護したアクセサ経由で読み書きすること。
	// 非公開にしているのは、新しいアクセス箇所が増えたときにコンパイルエラーで気づけるようにするため。
	latestDataRepositoryAddresses                       map[string]gkill_cache.LatestDataRepositoryAddress
	lastUpdatedLatestDataRepositoryAddressCacheFindTime time.Time

	updateCacheTicker *time.Ticker

	cancelPreFunc context.CancelFunc // 一回前で実行されたコンテキスト。キャンセル用

	// 値コピーしてはいけない同期状態。cloneRepositoriesWithoutReKyouがGkillRepositoriesを
	// 値コピーするため、ポインタで保持して複製ではなく共有されるようにしている。
	syncStateRef *gkillRepositoriesSync

	CacheMemoryDBMutex *sync.RWMutex
	CacheMemoryDB      *sql.DB
	TempMemoryDBMutex  *sync.RWMutex
	TempMemoryDB       *sql.DB

	SkipUpdateCache *atomic.Int64 // fsnotifyによるUpdateCacheの再帰トリガーを防止するための参照カウンタ。GkillDAOManagerのskipUpdateCacheと同じポインタを共有する。カウント>0のあいだ監視側はキャッシュ更新を止める。
}

// CachedRepsはキャッシュrepが有効なときの、その実体を型別に保持したもの。
// キャッシュ無効時(--cache_xxx_reps=false)はnilのままになる。
//
// 「XxxRepsの長さが1ならそれがキャッシュrepである」という個数判定をしてはいけない。
// GkillDAOManagerはキャッシュrepでXxxRepsを差し替えたあとに、
// プラグインの型別アダプタ(NewPluginTypedRepositories)をappendする。
// providesを持つプラグインが1つ入るだけで長さが2になり、判定が常にfalseになって
// 書き込みがキャッシュへ反映されなくなる。
// 読み取りはキャッシュrepしか見ない(下層repへフォールバックしない)ので、
// 反映されないと次のUpdateCacheまで古い値が返り続ける。
type CachedReps struct {
	IDFKyou      IDFKyouRepository
	MiReKyou     MiReKyouRepository
	ReKyou       ReKyouRepository
	KC           KCRepository
	Kmemo        KmemoRepository
	Lantana      LantanaRepository
	Mi           MiRepository
	Nlog         NlogRepository
	Notification NotificationRepository
	Tag          TagRepository
	Text         TextRepository
	TimeIs       TimeIsRepository
	URLog        URLogRepository
}

// writeRepNameOrEmptyは書き込み先repの実名を返します。取れなければ空を返します。
//
// **キャッシュrepのREP_NAME列は「実体を書いたrep」に合わせること。**
// 呼び出し側が渡すRepNameはクライアントがエコーしたもので、
// MCPの更新経路は取得元repの名前をそのまま返してくるし、追加経路は空文字を送ってくる。
// leaf repはREP_NAME列を持たず読むときにGo側が自分の名前を入れるので実害が出ないが、
// キャッシュrepはREP_NAME列を持ちここで渡した値をそのままINSERTする。
// --cache_in_memory(デフォルトtrue)では検索がキャッシュrepしか見ないため、
// 空文字や取得元repの名前がそのまま検索結果に出て、
// **次のUpdateCacheまで rep絞り込みが働かない**(デフォルトでは自動で実行されない。UpdateCacheNextTickを参照)。
//
// 取れなければ空にする ―― 空はfilterKyousByRepNameが残すので安全側。
// 実在しないrep名を入れるほうが重大な不具合(記録がエラーも出ずに検索結果から消える)になる。
//
// Write*Repは必ずleaf rep(gkill_dao_managerのUseToWrite分岐がSQLite3Implを代入する)なので、
// 返る名前は必ずGetAllRepNamesに載る。集約repの合成名は返らない。
// WriteTargetRepNames は「書き込み先として設定されている rep」の名前を集める。
//
// rep が一覧にあることと、そこへ書けることは別物で、user_config の use_to_write が
// 立っていない rep は一覧に出るのに書き込み先にならない。この差は
// 「メモ帳の ~~ が毎回失敗するのに、rep 一覧には mirekyou がある」という形で
// 表に出た(実利用レビュー)。書く前に判別できるようにする。
func (g *GkillRepositories) WriteTargetRepNames(ctx context.Context) map[string]struct{} {
	names := map[string]struct{}{}
	writeReps := []interface {
		GetRepName(ctx context.Context) (string, error)
	}{
		g.WriteTagRep,
		g.WriteTextRep,
		g.WriteNotificationRep,
		g.WriteKmemoRep,
		g.WriteKCRep,
		g.WriteURLogRep,
		g.WriteNlogRep,
		g.WriteTimeIsRep,
		g.WriteMiRep,
		g.WriteLantanaRep,
		g.WriteIDFKyouRep,
		g.WriteReKyouRep,
		g.WriteMiReKyouRep,
		g.WriteGPSLogRep,
	}
	for _, rep := range writeReps {
		if name := writeRepNameOrEmpty(ctx, rep); name != "" {
			names[name] = struct{}{}
		}
	}
	return names
}

func writeRepNameOrEmpty(ctx context.Context, rep interface {
	GetRepName(ctx context.Context) (string, error)
}) string {
	if rep == nil {
		return ""
	}
	name, err := rep.GetRepName(ctx)
	if err != nil {
		return ""
	}
	return name
}

// WriteThroughReKyouCacheは書き込み済みのReKyouをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughReKyouCache(ctx context.Context, rekyou ReKyou) error {
	if g.CachedReps.ReKyou == nil {
		return nil
	}
	rekyou.RepName = writeRepNameOrEmpty(ctx, g.WriteReKyouRep)
	return g.CachedReps.ReKyou.AddReKyouInfo(ctx, rekyou)
}

// WriteThroughMiReKyouCacheは書き込み済みのMiReKyouをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughMiReKyouCache(ctx context.Context, mirekyou MiReKyou) error {
	if g.CachedReps.MiReKyou == nil {
		return nil
	}
	mirekyou.RepName = writeRepNameOrEmpty(ctx, g.WriteMiReKyouRep)
	return g.CachedReps.MiReKyou.AddMiReKyouInfo(ctx, mirekyou)
}

// WriteThroughIDFKyouCacheは書き込み済みのIDFKyouをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
//
// **他の12メソッドと違い、ここではRepNameを書き込み先repで上書きしない。**
// handle_upload_files.goがrequest.TargetRepNameでリクエストごとに書き込み先repを選ぶので、
// g.WriteIDFKyouRepとは別のrepになりうる。呼び出し側が既に正しい値を入れている。
//
// ContentPathが空なら、ファイルのあるrepのフォルダから組み立てる。ContentPathはjson:"-"で、一時テーブルにも列が無いので、
// 要求から来た記録もcommit_txで確定した記録も空になっている。空の行は検索で読み飛ばされ、FindIDFKyouは1行でもあると
// 全体をエラーにする（意味検索・共有ページ）。documents/adr/0209-write-through-normalizes-rep-name.md
func (g *GkillRepositories) WriteThroughIDFKyouCache(ctx context.Context, idfKyou IDFKyou) error {
	if g.CachedReps.IDFKyou == nil {
		return nil
	}
	if idfKyou.ContentPath == "" {
		// 読み込んでいないrepの名前なら、元のDBを読むときと同じく、記録の入っているrepにあるものとして扱う
		for _, fileRepName := range []string{fileRepNameOf(idfKyou), idfKyou.RepName} {
			contentDir, isLoaded, err := g.findIDFContentDir(ctx, fileRepName)
			if err != nil {
				// 実DBへの書き込みは済んでいるので失敗にしない（次の UpdateCache で直る）
				slog.Log(ctx, gkill_log.Warn, "error at find idf content dir at write through cache", "id", fmt.Sprintf("%q", idfKyou.ID), "error", fmt.Sprintf("%q", err))
				break
			}
			if isLoaded {
				idfKyou.TargetRepName = fileRepName
				idfKyou.ContentPath = filepath.Join(contentDir, idfKyou.TargetFile)
				break
			}
		}
		if idfKyou.ContentPath == "" {
			slog.Log(ctx, gkill_log.Warn, "content path of idf kyou is unknown at write through cache", "id", fmt.Sprintf("%q", idfKyou.ID))
		}
	}
	return g.CachedReps.IDFKyou.AddIDFKyouInfo(ctx, idfKyou)
}

// findIDFContentDirは、名前がrepNameのファイルrepの、ファイルの置いてあるフォルダを返します。
// 読み込んでいるrepに無ければisLoadedはfalseです。
//
// IDFKyouRepsは、キャッシュが有効だと集約のキャッシュrep1個に差し替わり、その名前は個々のrepの名前と一致しません。
// 名前で探すときは、必ず元のrepまで開くこと。
func (g *GkillRepositories) findIDFContentDir(ctx context.Context, repName string) (contentDir string, isLoaded bool, err error) {
	if g == nil || repName == "" {
		return "", false, nil
	}
	idfReps, err := g.IDFKyouReps.UnWrapTyped()
	if err != nil {
		return "", false, fmt.Errorf("error at unwrap idf kyou reps: %w", err)
	}
	for _, idfRep := range idfReps {
		name, err := idfRep.GetRepName(ctx)
		if err != nil {
			return "", false, fmt.Errorf("error at get rep name: %w", err)
		}
		if name != repName {
			continue
		}
		if rep, ok := idfRep.(interface{ derivedCacheContentDir() string }); ok {
			return rep.derivedCacheContentDir(), true, nil
		}
	}
	return "", false, nil
}

// FindUnloadedIDFFileRepNameは、書き込み先のrepに入っているバージョンが、読み込んでいないrepのファイルを指しているときに、
// DBに保存されているそのrepの名前を返します。指していなければ空文字です。
//
// 読み取りの結果（TargetRepName）は、読み込んでいないrepを「記録と同じrepにある」と読み替えます。それをそのまま保存すると、
// 外付けドライブを外している間に編集しただけで、ファイルの場所を失います。一時テーブルの仮の名前は、場所を表さないので返しません。
func (g *GkillRepositories) FindUnloadedIDFFileRepName(ctx context.Context, version IDFKyou) (string, error) {
	if g.WriteIDFKyouRep == nil {
		return "", nil
	}
	writeRepName, err := g.WriteIDFKyouRep.GetRepName(ctx)
	if err != nil {
		return "", fmt.Errorf("error at get rep name: %w", err)
	}
	if version.RepName != writeRepName || version.TargetRepName != writeRepName {
		return "", nil
	}
	writeReps, err := g.WriteIDFKyouRep.UnWrapTyped()
	if err != nil {
		return "", fmt.Errorf("error at unwrap write idf kyou rep: %w", err)
	}
	for _, writeRep := range writeReps {
		rep, ok := writeRep.(*idfKyouRepositorySQLite3Impl)
		if !ok {
			continue
		}
		name, err := rep.storedTargetRepNameOf(ctx, version.ID, version.UpdateTime)
		if err != nil {
			return "", err
		}
		if name != "" && name != "." && name != writeRepName && name != idfTempRepName {
			return name, nil
		}
	}
	return "", nil
}

// WriteThroughKCCacheは書き込み済みのKCをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughKCCache(ctx context.Context, kc KC) error {
	if g.CachedReps.KC == nil {
		return nil
	}
	kc.RepName = writeRepNameOrEmpty(ctx, g.WriteKCRep)
	return g.CachedReps.KC.AddKCInfo(ctx, kc)
}

// WriteThroughKmemoCacheは書き込み済みのKmemoをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughKmemoCache(ctx context.Context, kmemo Kmemo) error {
	if g.CachedReps.Kmemo == nil {
		return nil
	}
	kmemo.RepName = writeRepNameOrEmpty(ctx, g.WriteKmemoRep)
	return g.CachedReps.Kmemo.AddKmemoInfo(ctx, kmemo)
}

// WriteThroughLantanaCacheは書き込み済みのLantanaをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughLantanaCache(ctx context.Context, lantana Lantana) error {
	if g.CachedReps.Lantana == nil {
		return nil
	}
	lantana.RepName = writeRepNameOrEmpty(ctx, g.WriteLantanaRep)
	return g.CachedReps.Lantana.AddLantanaInfo(ctx, lantana)
}

// WriteThroughMiCacheは書き込み済みのMiをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughMiCache(ctx context.Context, mi Mi) error {
	if g.CachedReps.Mi == nil {
		return nil
	}
	mi.RepName = writeRepNameOrEmpty(ctx, g.WriteMiRep)
	return g.CachedReps.Mi.AddMiInfo(ctx, mi)
}

// WriteThroughNlogCacheは書き込み済みのNlogをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughNlogCache(ctx context.Context, nlog Nlog) error {
	if g.CachedReps.Nlog == nil {
		return nil
	}
	nlog.RepName = writeRepNameOrEmpty(ctx, g.WriteNlogRep)
	return g.CachedReps.Nlog.AddNlogInfo(ctx, nlog)
}

// WriteThroughNotificationCacheは書き込み済みの通知をキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughNotificationCache(ctx context.Context, notification Notification) error {
	if g.CachedReps.Notification == nil {
		return nil
	}
	notification.RepName = writeRepNameOrEmpty(ctx, g.WriteNotificationRep)
	return g.CachedReps.Notification.AddNotificationInfo(ctx, notification)
}

// WriteThroughTagCacheは書き込み済みのタグをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughTagCache(ctx context.Context, tag Tag) error {
	if g.CachedReps.Tag == nil {
		return nil
	}
	tag.RepName = writeRepNameOrEmpty(ctx, g.WriteTagRep)
	return g.CachedReps.Tag.AddTagInfo(ctx, tag)
}

// WriteThroughTextCacheは書き込み済みのテキストをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughTextCache(ctx context.Context, text Text) error {
	if g.CachedReps.Text == nil {
		return nil
	}
	text.RepName = writeRepNameOrEmpty(ctx, g.WriteTextRep)
	return g.CachedReps.Text.AddTextInfo(ctx, text)
}

// WriteThroughTimeIsCacheは書き込み済みのTimeIsをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughTimeIsCache(ctx context.Context, timeis TimeIs) error {
	if g.CachedReps.TimeIs == nil {
		return nil
	}
	timeis.RepName = writeRepNameOrEmpty(ctx, g.WriteTimeIsRep)
	return g.CachedReps.TimeIs.AddTimeIsInfo(ctx, timeis)
}

// WriteThroughURLogCacheは書き込み済みのURLogをキャッシュrepにも反映します。
// キャッシュrepが無いときは何もせずnilを返します。
func (g *GkillRepositories) WriteThroughURLogCache(ctx context.Context, urlog URLog) error {
	if g.CachedReps.URLog == nil {
		return nil
	}
	urlog.RepName = writeRepNameOrEmpty(ctx, g.WriteURLogRep)
	return g.CachedReps.URLog.AddURLogInfo(ctx, urlog)
}

// gkillRepositoriesSyncはGkillRepositoriesの同期状態。
// sync.RWMutexとatomic.Uint64は値コピーしてはいけないため、この構造体にまとめて
// GkillRepositoriesからはポインタで参照する。
type gkillRepositoriesSync struct {
	updateCacheMutex sync.RWMutex

	// latestDataAddressCollection は updateCacheMutex の中だけで触る。latest_data_address_collection.go を参照。
	latestDataAddressCollection latestDataAddressCollection

	// isLatestDataAddressSavedByAPI は、前の UpdateCache より後に、記録の保存がメモリの最新版アドレスを更新したかどうか。
	// 保存はメモリを先に更新するので、表への書き込みだけが失敗すると、メモリにあって表に無いアドレスが残る。
	isLatestDataAddressSavedByAPI atomic.Bool

	// latestDataAddressesMutexはlatestDataRepositoryAddressesと
	// lastUpdatedLatestDataRepositoryAddressCacheFindTimeを保護する。
	latestDataAddressesMutex sync.RWMutex

	// latestDataAddressesRefreshedGeneration は RefreshLatestDataRepositoryAddresses が最後に反映した
	// 書き込みの世代 + 1（0 はまだ一度も反映していない）。latest_data_address_generation.go を参照。
	latestDataAddressesRefreshedGeneration atomic.Uint64

	// loadFailuresMutexはloadFailuresを保護する。
	// 書くのは構築中(GetRepositories)だけだが、読むのは検索のたびなので、
	// ロックなしのスライスのまま公開しない。latestDataRepositoryAddressesと同じ理由。
	loadFailuresMutex sync.RWMutex

	// isClosedとisUpdateCacheNextTickはCloseや各ハンドラと
	// キャッシュ更新tickerのgoroutineの間で共有されるためatomicで持つ。
	isClosed              atomic.Bool
	isUpdateCacheNextTick atomic.Bool

	// closeChはCloseを検知してtickerのgoroutineを即座に終わらせるためのもの。
	// 停止したtickerは二度と発火しないので、<-ticker.C だけで待っていると
	// Close後にgoroutineが永久にブロックして残り続ける。
	closeCh chan struct{}

	updateReqGen atomic.Uint64
	lastHandled  atomic.Uint64
}

func newGkillRepositoriesSync() *gkillRepositoriesSync {
	return &gkillRepositoriesSync{
		closeCh: make(chan struct{}),
	}
}

// gkillRepositoriesSyncInitMutexはsyncStateの遅延初期化を保護する。
var gkillRepositoriesSyncInitMutex sync.Mutex

// syncStateは同期状態を返す。
// GkillRepositories{}リテラルで生成された場合に備えて遅延初期化する。
func (g *GkillRepositories) syncState() *gkillRepositoriesSync {
	gkillRepositoriesSyncInitMutex.Lock()
	defer gkillRepositoriesSyncInitMutex.Unlock()
	if g.syncStateRef == nil {
		g.syncStateRef = newGkillRepositoriesSync()
	}
	return g.syncStateRef
}

// GetLatestDataRepositoryAddress はIDに対応する最新版アドレスを返す。
func (g *GkillRepositories) GetLatestDataRepositoryAddress(id string) (gkill_cache.LatestDataRepositoryAddress, bool) {
	sync := g.syncState()
	sync.latestDataAddressesMutex.RLock()
	defer sync.latestDataAddressesMutex.RUnlock()

	addr, exist := g.latestDataRepositoryAddresses[id]
	return addr, exist
}

// LatestDataRepositoryAddressReader は最新版アドレス表をロックを取り直さずに引くための読み取り用オブジェクト。
//
// GetLatestDataRepositoryAddress は1件ごとに syncState()(遅延初期化を守る**プロセス共有の**
// sync.Mutex)と latestDataAddressesMutex.RLock を取る。結果Kyou 1件ごとに呼ばれる経路
// (find_filter の replaceLatestKyouInfos、ReKyou/MiReKyou のターゲット解決)では、
// それが最内ループの頻度で全ユーザ・全リクエストを1件ずつ順に待たせる。
// まとめて引くときは必ずこちらを使うこと。
//
// 戻り値の release を必ず呼ぶこと(deferでよい)。release するまで読み取りロックを保持するので、
// その間アドレス表への書き込みは待たされる。
// **ロックを保持したまま、同じmutexを取る他のメソッドを呼んではいけない**
// (同一goroutineの再帰RLockは、間に書き込み待ちが挟まると恒久デッドロックになる)。
type LatestDataRepositoryAddressReader struct {
	addresses map[string]gkill_cache.LatestDataRepositoryAddress
}

// Get はIDに対応する最新版アドレスを返す。GetLatestDataRepositoryAddress と同じ意味。
func (r LatestDataRepositoryAddressReader) Get(id string) (gkill_cache.LatestDataRepositoryAddress, bool) {
	addr, exist := r.addresses[id]
	return addr, exist
}

// BeginLatestDataRepositoryAddressRead は読み取りロックを1回だけ取り、読み取り用オブジェクトと解放関数を返す。
func (g *GkillRepositories) BeginLatestDataRepositoryAddressRead() (LatestDataRepositoryAddressReader, func()) {
	sync := g.syncState()
	sync.latestDataAddressesMutex.RLock()
	return LatestDataRepositoryAddressReader{addresses: g.latestDataRepositoryAddresses}, sync.latestDataAddressesMutex.RUnlock
}

// SetLatestDataRepositoryAddress はIDに対応する最新版アドレスを1件書き込む。
func (g *GkillRepositories) SetLatestDataRepositoryAddress(id string, addr gkill_cache.LatestDataRepositoryAddress) {
	sync := g.syncState()
	// メモリより先に立てる。後に立てると、そのあいだに UpdateCache が終わったとき、表に無いことに気づけない
	sync.isLatestDataAddressSavedByAPI.Store(true)
	sync.latestDataAddressesMutex.Lock()
	defer sync.latestDataAddressesMutex.Unlock()

	if g.latestDataRepositoryAddresses == nil {
		g.latestDataRepositoryAddresses = map[string]gkill_cache.LatestDataRepositoryAddress{}
	}
	g.latestDataRepositoryAddresses[id] = addr
}

// SetLatestDataRepositoryAddresses は最新版アドレスをまとめて差し替える。
func (g *GkillRepositories) SetLatestDataRepositoryAddresses(addresses map[string]gkill_cache.LatestDataRepositoryAddress) {
	sync := g.syncState()
	sync.latestDataAddressesMutex.Lock()
	defer sync.latestDataAddressesMutex.Unlock()

	g.latestDataRepositoryAddresses = addresses
}

// RefreshLatestDataRepositoryAddresses は最新版アドレスのキャッシュを最新化する。
// 未取得なら全件を読み込み、取得済みなら前回時刻以降の差分だけをマージする。
// 「件数を見て分岐し、読み込んで、書き戻す」までを1つのロックで囲む必要があるため、
// 呼び出し側にmapを渡さずこのメソッドの中で完結させている。
//
// 表への書き込みの世代（latest_data_address_generation.go）が前回反映したときと同じなら、
// ロックも SQL も省いて返る。世代はロックを取る前に読み、その世代を反映済みとして記録する。
// 読んだあとに書き込みが終わった場合は世代が進んでいるので、次の呼び出しで読み直す。
func (g *GkillRepositories) RefreshLatestDataRepositoryAddresses(ctx context.Context) error {
	sync := g.syncState()
	generation, generationTracked := g.latestDataAddressWriteGeneration()
	if generationTracked && sync.latestDataAddressesRefreshedGeneration.Load() == generation+1 {
		return nil
	}

	sync.latestDataAddressesMutex.Lock()
	defer sync.latestDataAddressesMutex.Unlock()

	// ロックを待つあいだに、別の呼び出しが同じ世代を反映し終えていることがある
	if generationTracked && sync.latestDataAddressesRefreshedGeneration.Load() == generation+1 {
		return nil
	}

	// 次回の差分は、この読み取りを始める前の時刻から取る。読み終えた後の時刻にすると、
	// 読み取りの最中に書かれた行を次回の差分から外してしまう（読み直しが少し増えるだけで害は無い）。
	findStartTime := time.Now()
	if len(g.latestDataRepositoryAddresses) == 0 {
		latestDatas, err := g.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
		if err != nil {
			return fmt.Errorf("error at get all latest data repository addresses: %w", err)
		}
		g.latestDataRepositoryAddresses = latestDatas
	} else {
		updatedLatestDatas, err := g.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddressByUpdateTimeAfter(ctx, g.lastUpdatedLatestDataRepositoryAddressCacheFindTime, math.MaxInt)
		if err != nil {
			return fmt.Errorf("error at get updated latest data repository addresses: %w", err)
		}
		for _, latestData := range updatedLatestDatas {
			g.latestDataRepositoryAddresses[latestData.TargetID] = latestData
		}
	}
	g.lastUpdatedLatestDataRepositoryAddressCacheFindTime = findStartTime
	if generationTracked {
		sync.latestDataAddressesRefreshedGeneration.Store(generation + 1)
	}
	return nil
}

// EnsureLatestDataRepositoryAddresses は最新版アドレスのキャッシュが空なら全件読み込む。
//
// 検索経路では find_filter が頭で RefreshLatestDataRepositoryAddresses を呼ぶので
// ここは何もせずに返る。ReKyou/MiReKyouのターゲット解決は
// 検索経路以外(TX中の一時rep・単体テストなど)からも呼ばれるため、
// キャッシュが未取得のまま読まれて「ターゲットが全部消えている」ことにならないようにする。
func (g *GkillRepositories) EnsureLatestDataRepositoryAddresses(ctx context.Context) error {
	sync := g.syncState()
	sync.latestDataAddressesMutex.RLock()
	loaded := len(g.latestDataRepositoryAddresses) != 0
	sync.latestDataAddressesMutex.RUnlock()
	if loaded {
		return nil
	}
	return g.RefreshLatestDataRepositoryAddresses(ctx)
}

// collectTargetDataRepositories はReKyou/MiReKyouのターゲットになりうる
// 実データrepを集める。ReKyouもMiReKyouも含まない。
//
// collectNonReKyouRepositories と GetRepositoriesWithoutMiReKyouRep の
// 共通部分。片方だけにrep種別を足す事故を防ぐため1箇所にまとめてある。
// 「ReKyouの委譲先 == ここ + MiReKyou」という関係は
// ワード委譲検索のメモ(target_resolution_memo.go)が前提にしている。
func (g *GkillRepositories) collectTargetDataRepositories() Repositories {
	if g == nil {
		return nil
	}
	reps := Repositories{}
	for _, rep := range g.KmemoReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.KCReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.URLogReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.NlogReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.TimeIsReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.MiReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.LantanaReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.IDFKyouReps {
		reps = append(reps, rep)
	}
	for _, rep := range g.GitCommitLogReps {
		reps = append(reps, rep)
	}
	return reps
}

// collectMiReKyouRepositories はMiReKyou repだけを集める。
func (g *GkillRepositories) collectMiReKyouRepositories() Repositories {
	if g == nil {
		return nil
	}
	reps := Repositories{}
	for _, rep := range g.MiReKyouReps.MiReKyouRepositories {
		reps = append(reps, rep)
	}
	return reps
}

// repsとLatestDataRepositoryAddressDAOのみ初期化済みのGkillRepositoriesを返す
func NewGkillRepositories(userID string) (*GkillRepositories, error) {
	ctx := context.Background()
	if userID == "" {
		err := fmt.Errorf("error at new gkill repositories. userID is blank")
		return nil, err
	}

	configDBRootDir := os.ExpandEnv(gkill_options.CacheDir)
	err := os.MkdirAll(configDBRootDir, fs.ModePerm)
	if err != nil {
		err = fmt.Errorf("error at create directory: %w", err)
		return nil, err
	}

	// memory_dbの初期化
	var CacheMemoryDBMutex *sync.RWMutex
	var CacheMemoryDB *sql.DB
	var TempMemoryDBMutex *sync.RWMutex
	var TempMemoryDB *sql.DB
	if gkill_options.IsCacheInMemory {
		CacheMemoryDB, err = sql.Open("sqlite", sqlite3impl.SQLiteFileURI("gkill_memory_db_"+userID)+"?mode=memory&cache=shared&_txlock=immediate&_pragma=busy_timeout(6000)&_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)")
		if err != nil {
			// **return を書き忘れないこと。** 失敗時 CacheMemoryDB は nil で、
			// 直後の SetMaxOpenConns が nil ポインタ参照で異常終了する。
			// ログだけ出して続けていたので、原因の行より後ろの panic として現れていた。
			err = fmt.Errorf("error at open cache memory database: %w", err)
			slog.Log(ctx, gkill_log.Error, "error at open cache memory database", "user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", err))
			return nil, err
		}
		CacheMemoryDB.SetMaxOpenConns(runtime.NumCPU()) // 読み取り並列を許可
		// 0にすると最後の接続が閉じてメモリDBごと消える。
		// 1のままだと同時読み取りの2本目以降が返却のたびに閉じられ、
		// その接続のプリペアドステートメントが毎回破棄されるので、MaxOpenConnsに揃える
		// (実データDB側の GetSQLiteDBConnection は既にこの形)。
		CacheMemoryDB.SetMaxIdleConns(runtime.NumCPU())
		CacheMemoryDB.SetConnMaxLifetime(0) // 無限
		CacheMemoryDB.SetConnMaxIdleTime(0) // 無限

		TempMemoryDB, err = sql.Open("sqlite", sqlite3impl.SQLiteFileURI("gkill_temp_db_"+userID)+"?mode=memory&cache=shared&_txlock=immediate&_pragma=busy_timeout(6000)&_pragma=journal_mode(MEMORY)&_pragma=synchronous(OFF)")
		if err != nil {
			// 上の CacheMemoryDB と同じ。nil のまま SetMaxOpenConns を呼ぶと異常終了する。
			err = fmt.Errorf("error at open temp memory database: %w", err)
			slog.Log(ctx, gkill_log.Error, "error at open temp memory database", "user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", err))
			return nil, err
		}
		TempMemoryDB.SetMaxOpenConns(runtime.NumCPU()) // 読み取り並列を許可
		// 0にすると最後の接続が閉じてメモリDBごと消える。
		// 1のままだと同時読み取りの2本目以降が返却のたびに閉じられ、
		// その接続のプリペアドステートメントが毎回破棄されるので、MaxOpenConnsに揃える
		// (実データDB側の GetSQLiteDBConnection は既にこの形)。
		TempMemoryDB.SetMaxIdleConns(runtime.NumCPU())
		TempMemoryDB.SetConnMaxLifetime(0) // 無限
		TempMemoryDB.SetConnMaxIdleTime(0) // 無限

		CacheMemoryDBMutex = &sync.RWMutex{}
		TempMemoryDBMutex = &sync.RWMutex{}
	} else {
		tempCacheSubDir := os.ExpandEnv(filepath.Join(gkill_options.CacheDir, "temp_cache"))
		os.MkdirAll(tempCacheSubDir, os.ModePerm)
		TempMemoryDB, err = sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filepath.ToSlash(filepath.Join(tempCacheSubDir, userID+"_temp_.db")))+"?_pragma=busy_timeout(6000)&_pragma=synchronous(FULL)&_pragma=journal_mode(WAL)")
		if err != nil {
			err = fmt.Errorf("error at open database: %w", err)
			return nil, err
		}
		latestDataRepAddrCacheSubDir := os.ExpandEnv(filepath.Join(gkill_options.CacheDir, "latest_data_repository_address_cache"))
		os.MkdirAll(latestDataRepAddrCacheSubDir, os.ModePerm)
		CacheMemoryDB, err = sql.Open("sqlite", sqlite3impl.SQLiteFileURI(filepath.ToSlash(filepath.Join(latestDataRepAddrCacheSubDir, userID+"_cache_.db")))+"?_pragma=busy_timeout(6000)&_pragma=synchronous(FULL)&_pragma=journal_mode(WAL)")
		if err != nil {
			err = fmt.Errorf("error at open database: %w", err)
			return nil, err
		}

		// ファイルの DB でも、並行の読み取りのたびに接続を閉じて開き直さないよう、返却後も CPU 数まで残す
		// （メモリ DB の側と同じ。開ける本数の上限は変えない）
		CacheMemoryDB.SetMaxIdleConns(runtime.NumCPU())
		TempMemoryDB.SetMaxIdleConns(runtime.NumCPU())
		CacheMemoryDBMutex = &sync.RWMutex{}
		TempMemoryDBMutex = &sync.RWMutex{}
	}

	// メモリ上でやる
	latestDataRepositoryAddressDAO, err := gkill_cache.NewLatestDataRepositoryAddressSQLite3Impl(userID, CacheMemoryDB, CacheMemoryDBMutex)
	if err != nil {
		err = fmt.Errorf("error at get latest data repository address dao. user id = %s: %w", userID, err)
		return nil, err
	}
	if gkill_options.IsCacheInMemory {
		// メモリ DB はこのプロセスの外から書けないので、書き込みの世代で読み直しを省ける。
		// ファイルの DB では包まず、検索のたびに読み直す（latest_data_address_generation.go）。
		latestDataRepositoryAddressDAO = newGenerationCountingLatestDataRepositoryAddressDAO(latestDataRepositoryAddressDAO, latestDataAddressWriteGenerationOf(userID))
	}

	TempReps, err := NewTempReps(TempMemoryDB, TempMemoryDBMutex)
	if err != nil {
		return nil, err
	}

	// UpdateCacheNextTick用のTicker。キャッシュ更新（ファイル監視起動用）。予約が無い回は何もしない
	ticker := time.NewTicker(gkill_options.CacheUpdateDuration)

	repositories := &GkillRepositories{
		Reps:                           Repositories{},
		userID:                         userID,
		LatestDataRepositoryAddressDAO: latestDataRepositoryAddressDAO,

		cancelPreFunc: context.CancelFunc(func() {}),

		TempReps: TempReps,

		syncStateRef: newGkillRepositoriesSync(),

		TempMemoryDB:       TempMemoryDB,
		CacheMemoryDB:      CacheMemoryDB,
		TempMemoryDBMutex:  TempMemoryDBMutex,
		CacheMemoryDBMutex: CacheMemoryDBMutex,

		updateCacheTicker:                                   ticker,
		latestDataRepositoryAddresses:                       nil,
		lastUpdatedLatestDataRepositoryAddressCacheFindTime: time.Unix(0, 0),
	}

	syncState := repositories.syncState()
	go func() {
		defer ticker.Stop()
		for {
			// Closeで停止したtickerは二度と発火しないため、
			// <-ticker.C だけで待つとこのgoroutineが永久に残る。
			// closeChも一緒に待って確実に抜ける。
			select {
			case <-syncState.closeCh:
				return
			case <-ticker.C:
			}
			if syncState.isClosed.Load() {
				return
			}
			currentGen := syncState.updateReqGen.Load()
			lastGen := syncState.lastHandled.Load()
			if currentGen == lastGen {
				continue
			}
			if syncState.isUpdateCacheNextTick.Load() {
				tickCtx, tickCancel := context.WithTimeout(context.Background(), 1*time.Hour)
				err := repositories.UpdateCache(tickCtx)
				tickCancel()
				if err != nil {
					slog.Log(ctx, gkill_log.Error, "error at update cache in background", "error", fmt.Sprintf("%q", err))
					continue
				}
				syncState.isUpdateCacheNextTick.Store(false)
				syncState.lastHandled.Store(currentGen)
			}
		}
	}()
	return repositories, nil
}

func (g *GkillRepositories) GetUserID(ctx context.Context) (string, error) {
	return g.userID, nil
}

func (g *GkillRepositories) Close(ctx context.Context) error {
	syncState := g.syncState()
	// 二重Closeでcloseチャネルを2回閉じてpanicしないよう、CASで1回だけ通す
	if syncState.isClosed.CompareAndSwap(false, true) {
		close(syncState.closeCh)
	}
	if g.updateCacheTicker != nil {
		g.updateCacheTicker.Stop()
	}
	// ワード検索の索引の作り直しはキャッシュの読み取りロックを取るので、rep を閉じる（書き込みロックを取る）より先に止める
	var errs []error
	if err := g.closeWordSearchIndexes(); err != nil {
		slog.Log(ctx, gkill_log.Error, "error at close word search indexes", "error", fmt.Sprintf("%q", err))
		errs = append(errs, err)
	}

	// 全rep種別を漏れなくCloseし、errors.Joinで集約する。1つ失敗しても残りを閉じる。
	// 以前は最初のエラーで早期returnして残りのハンドルをリークし、
	// URLogReps / NotificationReps はそもそもCloseされていなかった。
	// GPSLogRepository は Close を持たない（interfaceに無い）ので対象外。
	closers := []struct {
		name  string
		close func(context.Context) error
	}{
		{"TagReps", g.TagReps.Close},
		{"TextReps", g.TextReps.Close},
		{"KmemoReps", g.KmemoReps.Close},
		{"KCReps", g.KCReps.Close},
		{"NlogReps", g.NlogReps.Close},
		{"TimeIsReps", g.TimeIsReps.Close},
		{"URLogReps", g.URLogReps.Close},
		{"MiReps", g.MiReps.Close},
		{"IDFKyouReps", g.IDFKyouReps.Close},
		{"ReKyouReps", g.ReKyouReps.Close},
		{"MiReKyouReps", g.MiReKyouReps.Close},
		{"GitCommitLogReps", g.GitCommitLogReps.Close},
		{"LantanaReps", g.LantanaReps.Close},
		{"NotificationReps", g.NotificationReps.Close},
		{"LatestDataRepositoryAddressDAO", g.LatestDataRepositoryAddressDAO.Close},
	}
	for _, c := range closers {
		if err := c.close(ctx); err != nil {
			err = fmt.Errorf("error at close %s: %w", c.name, err)
			slog.Log(ctx, gkill_log.Error, "error at close repositories", "rep_group", fmt.Sprintf("%q", c.name), "error", fmt.Sprintf("%q", err))
			errs = append(errs, err)
		}
	}

	g.CacheMemoryDB.Close()
	g.TempMemoryDB.Close()
	g.userID = ""

	return errors.Join(errs...)
}

func (g *GkillRepositories) GetKyou(ctx context.Context, id string, updateTime *time.Time) (*Kyou, error) {
	var matchKyou *Kyou
	matchKyousInRep := []Kyou{}
	var err error

	latestDataRepositoryAddress, err := g.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddress(ctx, id)
	if err != nil {
		err = fmt.Errorf("error at get latest data repository addresses by id %s: %w", id, err)
		return nil, err
	}

	repImpls, err := g.Reps.UnWrap()
	if err != nil {
		return nil, err
	}

	// アドレス表にこのIDの行が無いと GetLatestDataRepositoryAddress は (nil, nil) を返す。
	// プラグインKyouのIDは表に載らないし、追加直後～次回UpdateCacheまでのネイティブ記録も載らない。
	// そのときは絞り込まず全repに問い合わせる（アドレス表を使わない GetKyouHistories と同じ扱い）。
	// nil を確認せずに参照すると panic して update_time 付き取得が 500 になっていた。
	//
	// 空のrep名でも絞り込まない。ライトスルーは GetRepName に失敗した行を空名で書くので、
	// 空を「一致しない名前」として扱うとその記録が丸ごと引けなくなる
	// （find_filter.go の filterKyousByRepName が「RepName が空の行は残す」のと同じ向き）。
	addressRepName := ""
	if latestDataRepositoryAddress != nil {
		addressRepName = latestDataRepositoryAddress.LatestDataRepositoryName
	}

	matchedAddressRepName := false
	for _, rep := range repImpls {
		repName, err := rep.GetRepName(ctx)
		if err != nil {
			return nil, err
		}

		if addressRepName != "" && repName != addressRepName {
			continue
		}
		matchedAddressRepName = true

		matchKyouInRep, err := rep.GetKyou(ctx, id, updateTime)
		if err != nil {
			continue
		}
		// repository.go:44-45 の仕様どおり、rep.GetKyou は見つからないとき (nil, nil) を返す。
		if matchKyouInRep == nil {
			continue
		}
		matchKyousInRep = append(matchKyousInRep, *matchKyouInRep)
	}

	// 絞り込みが1repも選ばなかったときは、絞り込みを捨てて全repへ問い合わせ直す。
	//
	// アドレス表のrep名と実repの名前が食い違うと、絞り込みは全repを continue して
	// 「エラーも立たず nil」で返る。この nil を呼び出し元（usecase/tag.go・usecase/text.go の
	// 実在検査）は「対象が存在しない」と読むので、実在する記録へのタグ/テキスト追加が
	// ERR000092 で全滅する。実際にそうなった（ADR-0210）。
	//
	// 名前が揃っていればここは発火しないので、全repスキャンが常態になることはない。
	// 発火したら名前の食い違いがまた起きたしるしなので warn を1行残す。
	if addressRepName != "" && !matchedAddressRepName {
		slog.Log(ctx, gkill_log.Warn, "latest data repository address points at a rep name that does not exist",
			"id", fmt.Sprintf("%q", id),
			"address_rep_name", fmt.Sprintf("%q", addressRepName),
			"rep_count", len(repImpls))
		for _, rep := range repImpls {
			matchKyouInRep, err := rep.GetKyou(ctx, id, updateTime)
			if err != nil || matchKyouInRep == nil {
				continue
			}
			matchKyousInRep = append(matchKyousInRep, *matchKyouInRep)
		}
	}

	// Kyou集約。UpdateTimeが最新のものを収める
	for _, matchKyouInRep := range matchKyousInRep {
		if matchKyou != nil {
			if matchKyouInRep.UpdateTime.After(matchKyou.UpdateTime) {
				matchKyou = &matchKyouInRep
			}
		} else {
			matchKyou = &matchKyouInRep
		}
	}
	return matchKyou, nil
}

// GetKyouHistoriesByRepName はIDが一致するKyouの全バージョンを UpdateTime 降順で返します。
// `/api/get_kyou`（update_time 指定なし）の実体で、`Repositories.GetKyouHistoriesByRepName` の前に呼ばれる。
//
// 最新版アドレス表にそのIDが載っていれば、プラグイン以外のrepへ先に聞き、見つかればプラグインへは聞かない。
// プラグインKyouのIDは表に載らない（GetKyou のコメント参照）ので、載っていればほとんどはネイティブの記録で、
// プラグインへ聞いても空で返る。プラグインへの問い合わせは1プラグインずつ順に呼び出すIPCで、
// 実データでは取り直しのたびにプラグイン数本ぶんのサブプロセスとのやり取りが積み上がり、キュー待ちの上限（10秒）を
// 超えると `/api/get_kyou` 全体が ERR000101 で失敗していた（数秒に数十件のバーストとして
// `gkill_error.log` に残っていた）。表に無いID（プラグインKyou・追加直後の記録）は従来どおり全repへ聞く。
//
// 例外は git のコミット。アドレスは ref からたどれる全部のコミットに入るが、一覧用の git のキャッシュに無いことがある（ADR-0235）。
// 同じコミットをプラグイン（保管した git リポジトリを読むものなど）も持っていれば、そちらの記録を開けるように、
// プラグイン以外で1件も見つからなかったときはプラグインにも聞く。
//
// rep名の指定があるときは絞り込まない（一致する leaf だけを回る経路なので元から1本）。
func (g *GkillRepositories) GetKyouHistoriesByRepName(ctx context.Context, id string, repName *string) ([]Kyou, error) {
	targetReps := g.Reps
	// アドレス表を持たない組み立て（テストの直接作った構造体など）では絞り込まず全repへ聞く
	if repName == nil && g.LatestDataRepositoryAddressDAO != nil {
		latestDataRepositoryAddress, err := g.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddress(ctx, id)
		if err != nil {
			err = fmt.Errorf("error at get latest data repository addresses by id %s: %w", id, err)
			return nil, err
		}
		if latestDataRepositoryAddress != nil {
			plugins, withoutPlugins := Repositories{}, make(Repositories, 0, len(g.Reps))
			for _, rep := range g.Reps {
				if _, isPlugin := rep.(PluginRepository); isPlugin {
					plugins = append(plugins, rep)
					continue
				}
				withoutPlugins = append(withoutPlugins, rep)
			}
			kyouHistories, err := withoutPlugins.GetKyouHistoriesByRepName(ctx, id, nil)
			if err != nil || len(kyouHistories) != 0 {
				return kyouHistories, err
			}
			targetReps = plugins
		}
	}
	return targetReps.GetKyouHistoriesByRepName(ctx, id, repName)
}

func (g *GkillRepositories) UpdateCache(ctx context.Context) error {
	select {
	case <-updateCacheThreadPool:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { updateCacheThreadPool <- struct{}{} }()
	updateCacheMutex := &g.syncState().updateCacheMutex
	updateCacheMutex.Lock()
	defer updateCacheMutex.Unlock()

	// UpdateCache実行中にfsnotifyがファイル変更を検出してUpdateCacheを再帰的にトリガーするのを防ぐ。
	// アップロード等のSetSkipIDFと同じ参照カウンタを共有するので、単純なbool代入ではなく増減で入れ子に耐える。
	if g.SkipUpdateCache != nil {
		g.SkipUpdateCache.Add(1)
		defer g.SkipUpdateCache.Add(-1)
	}

	var cancelFunc context.CancelFunc

	// 一個前でUpdateCacheしてるやつをキャンセルする
	g.cancelPreFunc()
	ctx, cancelFunc = context.WithCancel(ctx)
	g.cancelPreFunc = cancelFunc

	var err error

	// フェーズ別の所要時間を測る。実データでしか再現しない性能問題を
	// 本番のログだけで切り分けられるようにするため。
	timer := newUpdateCachePhaseTimer()
	defer timer.logUpdateCacheDone(ctx)

	// Phase 1: UpdateCacheは逐次実行する。並列にするとcachedDBのmutexでデッドロックが発生するため、意図的に逐次処理にしている。
	updateCacheTargets := []interface {
		UpdateCache(ctx context.Context) error
	}{}
	updateCacheTargets = append(updateCacheTargets, g.Reps)
	updateCacheTargets = append(updateCacheTargets, g.TagReps)
	updateCacheTargets = append(updateCacheTargets, g.TextReps)
	updateCacheTargets = append(updateCacheTargets, g.NotificationReps)
	for _, rep := range updateCacheTargets {
		err = rep.UpdateCache(ctx)
		if err != nil {
			return err
		}
	}
	timer.mark("phase1")

	// Phase 2: 前に集め終えてから中身が変わった rep だけから、最新版アドレスを集めて表へ保存する。
	// 集め終えたことを記録するのは、保存に成功した後だけ。途中で失敗した回のぶんは、次の回に集め直す。
	collection := &g.syncState().latestDataAddressCollection
	isLastSaved := collection.begin()
	if g.syncState().isLatestDataAddressSavedByAPI.Swap(false) {
		// 記録の保存があった。表への書き込みだけが失敗していることがあるので、集めたものを全部、表と比べる
		isLastSaved = false
	}
	plan := g.planLatestDataAddressCollection(collection.collected)
	if len(plan.changed) != 0 {
		collection.needsAnalyze = true
	}

	latestDataRepositoryAddresses, err := collectLatestDataAddresses(ctx, plan.changed)
	if err != nil {
		return err
	}
	untrackedLatestDataRepositoryAddresses, err := collectLatestDataAddresses(ctx, plan.untracked)
	if err != nil {
		return err
	}
	if isLastSaved {
		untrackedLatestDataRepositoryAddresses = g.withoutKnownLatestDataAddresses(untrackedLatestDataRepositoryAddresses)
	}
	latestDataRepositoryAddresses = append(latestDataRepositoryAddresses, untrackedLatestDataRepositoryAddresses...)

	if err := g.saveLatestDataAddresses(ctx, latestDataRepositoryAddresses); err != nil {
		return err
	}
	collection.finish(plan.versions)
	timer.mark("phase2")

	// オプションなしのANALYZEは、変更のないUpdateCacheでもキャッシュ全体をスキャンするので重い。
	// analysis_limitを付けると1インデックスあたりのスキャン行数が打ち切られ、
	// 統計の精度をほぼ下げずに定数時間で終わる。
	//
	// PRAGMA optimize だけに置き換えてはいけない。optimize が解析するのは
	// 「その接続で実際に参照された表」に限られるが、CacheMemoryDBはコネクションプールで、
	// 再構築直後の接続は書き込みしかしていないことがある。その場合は1表も解析されず
	// 統計ゼロのままになり、狙いと逆にプランナが劣化する。
	// ANALYZEで基本の統計を作ったうえで、optimizeに追加ぶんを任せる（sqlite3impl_util.goと同じ形）。
	//
	// analysis_limit も optimize も接続ごとの設定なので、
	// プールから3回取り直すと効果がない。1本の接続に固定して続けて実行する。
	//
	// キャッシュを1つも入れ直していない回は、統計も変わらないので飛ばす。
	if err := func() error {
		if !collection.needsAnalyze {
			return nil
		}
		conn, err := g.CacheMemoryDB.Conn(ctx)
		if err != nil {
			return fmt.Errorf("get connection for ANALYZE: %w", err)
		}
		defer conn.Close()

		for _, statement := range []string{`PRAGMA analysis_limit=400;`, `ANALYZE;`, `PRAGMA optimize;`} {
			if _, err := conn.ExecContext(ctx, statement); err != nil {
				return fmt.Errorf("%s: %w", statement, err)
			}
		}
		collection.needsAnalyze = false
		return nil
	}(); err != nil {
		return err
	}
	timer.mark("analyze")
	return nil
}

// saveLatestDataAddresses は、rep から集めた最新版アドレスのうち、最新版アドレス表より新しいものだけを、メモリと表へ書きます。
// UpdateCache の排他（updateCacheMutex）の中から呼びます。
//
// 表を読んだ後に、API の保存（usecase・commit_tx・ファイルのアップロード・通知）が同じ表へ1件ずつ書くことはあります。
// その記録を集めた古いアドレスで上書きしないのは、保存が先に更新するメモリのアドレスと比べてから書いているためです。
//
// 保存の要るアドレスを選ぶときに、表の代わりにメモリのアドレスと比べてはいけません。メモリは表への書き込みより先に
// 更新されるので、書き込みに失敗したアドレスも入っています。「更新不要」と判断すると、表に無いままになります。
func (g *GkillRepositories) saveLatestDataAddresses(ctx context.Context, addrs []gkill_cache.LatestDataRepositoryAddress) error {
	// 1件も無ければ、比べるために表の全件を読むこともしない
	if len(addrs) == 0 {
		return nil
	}

	now := time.Now()
	latestDataRepositoryAddresses := map[string]gkill_cache.LatestDataRepositoryAddress{}
	for _, addr := range addrs {
		if existing, exist := latestDataRepositoryAddresses[addr.TargetID]; !exist || existing.DataUpdateTime.Before(addr.DataUpdateTime) {
			addr.LatestDataRepositoryAddressUpdatedTime = now
			latestDataRepositoryAddresses[addr.TargetID] = addr
		}
	}
	savedLatestDataRepositoryAddresses, err := g.LatestDataRepositoryAddressDAO.GetAllLatestDataRepositoryAddresses(ctx)
	if err != nil {
		return fmt.Errorf("error at get all latest data repository addresses: %w", err)
	}

	// 更新すべきものだけを抜き出す。「表に無い」か「表のものより新しい」なら更新対象。
	// 変わっていないものまで書くと、1件ずつ書き込む AddOrUpdate のトランザクションが
	// その件数ぶん長くなり、共有の書き込みロックを持ち続ける。
	updatedLatestDataRepositoryAddresses := make([]gkill_cache.LatestDataRepositoryAddress, 0, len(latestDataRepositoryAddresses))
	for _, addr := range latestDataRepositoryAddresses {
		saved, exist := savedLatestDataRepositoryAddresses[addr.TargetID]
		if !exist || saved.DataUpdateTime.Before(addr.DataUpdateTime) {
			updatedLatestDataRepositoryAddresses = append(updatedLatestDataRepositoryAddresses, addr)
		}
	}

	// メモリ側を先に更新する。読み取り(GetLatestDataRepositoryAddress)が見るのは
	// こちらなので、この後のDB書き込みが失敗しても検索は最新のアドレスを見られる。
	// 書けなかったぶんは次回のUpdateCacheがrepから計算し直して保存する。
	func() {
		sync := g.syncState()
		sync.latestDataAddressesMutex.Lock()
		defer sync.latestDataAddressesMutex.Unlock()

		if len(g.latestDataRepositoryAddresses) == 0 {
			// 開いた後の最初の1回は、表に残っているアドレスを全部入れてから足す。
			// 足すアドレスだけを入れると、RefreshLatestDataRepositoryAddresses が「読み込み済み」とみなして差分しか読まず、
			// 前からある記録のアドレスがメモリに入らない。表が先に埋まっているとき、つまり、表をファイルに置く設定
			// （--cache_in_memory=false）で起動した後や、ログアウトで DB を閉じて開き直した後と、
			// 同じ利用者の GkillRepositories をもう1つ開いたときに起きる（「再読込」は先に表を空にするので、ふつうは起きない）。
			g.latestDataRepositoryAddresses = maps.Clone(savedLatestDataRepositoryAddresses)
		}
		if g.latestDataRepositoryAddresses == nil {
			g.latestDataRepositoryAddresses = map[string]gkill_cache.LatestDataRepositoryAddress{}
		}
		notOvertaken := updatedLatestDataRepositoryAddresses[:0]
		for _, updatedLatestDataRepositoryAddress := range updatedLatestDataRepositoryAddresses {
			// 集めているあいだに新しいバージョンが保存されていたら、集めた古いほうで上書きしない（表にも書かない）。
			// 保存した側が自分でアドレスを書き、次回の UpdateCache でも rep から計算し直される。
			// 比べるのは表の精度に合わせて秒単位。同じ秒なら今までどおり書く
			// （API が書いたアドレスは秒より細かい時刻を持つので、細かく比べると同じ記録を新しいと見なしてしまう）。
			current, exist := g.latestDataRepositoryAddresses[updatedLatestDataRepositoryAddress.TargetID]
			if exist && current.DataUpdateTime.Unix() > updatedLatestDataRepositoryAddress.DataUpdateTime.Unix() {
				continue
			}
			g.latestDataRepositoryAddresses[updatedLatestDataRepositoryAddress.TargetID] = updatedLatestDataRepositoryAddress
			notOvertaken = append(notOvertaken, updatedLatestDataRepositoryAddress)
		}
		updatedLatestDataRepositoryAddresses = notOvertaken
	}()

	if len(updatedLatestDataRepositoryAddresses) > 0 {
		if _, err := g.LatestDataRepositoryAddressDAO.AddOrUpdateLatestDataRepositoryAddresses(ctx, updatedLatestDataRepositoryAddresses); err != nil {
			return fmt.Errorf("error at update latest data repository address cache data: %w", err)
		}
	}

	func() {
		sync := g.syncState()
		sync.latestDataAddressesMutex.Lock()
		defer sync.latestDataAddressesMutex.Unlock()
		g.lastUpdatedLatestDataRepositoryAddressCacheFindTime = time.Now()
	}()
	return nil
}

// UpdateCacheNextTick は、次の確認(--cache_update_duration ごと。デフォルト1分)で UpdateCache を実行するように予約します。
//
// **UpdateCache は定期的には実行されない。** 予約するのは、監視を有効にした rep
// (IsWatchTargetForUpdateRep。デフォルトは無効)の DB ファイルが変わったときだけです(rep_cache_updater)。
// 監視を有効にした rep が無ければ、キャッシュが更新されるのは「検索」の長押し(update_cache 付きの検索)・
// /api/update_cache と、rep の組み直し(/api/reload_repositories・close_database 付きのログアウト・サーバの再起動)のときだけです。
// キャッシュへの反映(WriteThroughXxxCache)を飛ばすと、待っていても直りません。
func (g *GkillRepositories) UpdateCacheNextTick() {
	syncState := g.syncState()
	syncState.updateReqGen.Add(1)
	syncState.isUpdateCacheNextTick.Store(true)
}

func (g *GkillRepositories) GetPath(ctx context.Context, id string) (string, error) {
	// 並列処理
	matchPaths := []string{}

	ids := []string{id}
	for _, rep := range g.Reps {
		query := &find.FindQuery{
			IDs: ids,
		}
		kyous, err := rep.FindKyous(ctx, query)
		if len(kyous) == 0 || err != nil {
			continue
		}
		matchPathInRep, err := rep.GetPath(ctx, id)
		if err != nil {
			continue
		}
		matchPaths = append(matchPaths, matchPathInRep)
	}
	if len(matchPaths) == 0 {
		return "", fmt.Errorf("not found path for id: %s", id)
	}
	return matchPaths[0], nil
}

func (g *GkillRepositories) GetRepName(ctx context.Context) (string, error) {
	return "Reps", nil
}

func (g *GkillRepositories) GetKyouHistories(ctx context.Context, id string) ([]Kyou, error) {
	kyouHistories := map[string]Kyou{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Kyou, len(g.Reps))
	errch := make(chan error, len(g.Reps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.Reps {
		err := threads.Go(ctx, wg, func() {
			matchKyousInRep, err := rep.GetKyouHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchKyousInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get kyou histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Kyou集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchKyousInRep := <-ch:
			if matchKyousInRep == nil {
				continue loop
			}
			for _, kyou := range matchKyousInRep {
				if existKyou, exist := kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if kyou.UpdateTime.After(existKyou.UpdateTime) {
						kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
					}
				} else {
					kyouHistories[kyou.ID+kyou.UpdateTime.Format(sqlite3impl.TimeLayout)] = kyou
				}
			}
		default:
			break loop
		}
	}

	kyouHistoriesList := []Kyou{}
	for _, kyou := range kyouHistories {

		kyouHistoriesList = append(kyouHistoriesList, kyou)
	}

	slices.SortFunc(kyouHistoriesList, func(a, b Kyou) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return kyouHistoriesList, nil
}

func (g *GkillRepositories) FindTags(ctx context.Context, query *find.FindQuery) ([]Tag, error) {
	matchTags := map[string]Tag{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Tag, len(g.TagReps))
	errch := make(chan error, len(g.TagReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TagReps {
		err := threads.Go(ctx, wg, func() {
			// 各repのgoroutineが同じ*FindQueryを書き換えると競合するので、構造体を値コピーする
			clonedQuery := *query
			queryLatest := &clonedQuery

			// idsを指定されていなければ、最新であるもののIDのみを対象とする
			// （IDs=[]（非nil空）は「明示的に0件指定」なのでここでは補完しない）
			if query.IDs == nil {
				repName, err := rep.GetRepName(ctx)
				if err != nil {
					err = fmt.Errorf("error at get rep name: %w", err)
					errch <- err
					return
				}

				latestDataRepositoryAddresses, err := g.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddressesByRepName(ctx, repName)
				if err != nil {
					err = fmt.Errorf("error at get latest data repository addresses by rep name %s: %w", repName, err)
					errch <- err
					return
				}

				ids := []string{}
				for _, latestDataRepositoryAddress := range latestDataRepositoryAddresses {
					ids = append(ids, latestDataRepositoryAddress.TargetID)
				}

				queryLatest.IDs = ids
			}

			// 最新版アドレスから作ったIDリストはrepの件数ぶんになるので、
			// SQLのバインド変数の上限を超えうる。理由はmaxIDsPerFindQueryを参照。
			matchTagsInRep, err := findChunkedByIDs(ctx, queryLatest, rep.FindTags)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTagsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find tag: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Tag集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTagsInRep := <-ch:
			if matchTagsInRep == nil {
				continue loop
			}
			for _, tag := range matchTagsInRep {
				key := tag.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", tag.UpdateTime.Unix())
				}
				if existTag, exist := matchTags[key]; exist {
					if tag.UpdateTime.After(existTag.UpdateTime) {
						matchTags[key] = tag
					}
				} else {
					matchTags[key] = tag
				}
			}
		default:
			break loop
		}
	}

	matchTagsList := []Tag{}
	for _, tag := range matchTags {
		if tag.IsDeleted {
			continue
		}
		matchTagsList = append(matchTagsList, tag)
	}

	slices.SortFunc(matchTagsList, func(a, b Tag) int {
		return b.RelatedTime.Compare(a.RelatedTime)
	})
	return matchTagsList, nil
}

func (g *GkillRepositories) GetTag(ctx context.Context, id string, updateTime *time.Time) (*Tag, error) {
	var matchTag *Tag
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Tag, len(g.TagReps))
	errch := make(chan error, len(g.TagReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TagReps {
		err := threads.Go(ctx, wg, func() {
			matchTagInRep, err := rep.GetTag(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTagInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get tag: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Tag集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTagInRep := <-ch:
			if matchTagInRep == nil {
				continue loop
			}
			if matchTag != nil {
				if matchTagInRep.UpdateTime.After(matchTag.UpdateTime) {
					matchTag = matchTagInRep
				}
			} else {
				matchTag = matchTagInRep
			}
		default:
			break loop
		}
	}

	return matchTag, nil
}

func (g *GkillRepositories) GetTagsByTagName(ctx context.Context, tagname string) ([]Tag, error) {
	matchTags := map[string]Tag{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Tag, len(g.TagReps))
	errch := make(chan error, len(g.TagReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TagReps {
		err := threads.Go(ctx, wg, func() {
			matchTagsInRep, err := rep.GetTagsByTagName(ctx, tagname)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTagsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get tags by tag name: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Tag集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTagsInRep := <-ch:
			if matchTagsInRep == nil {
				continue loop
			}
			for _, tag := range matchTagsInRep {
				if existTag, exist := matchTags[tag.ID]; exist {
					if tag.UpdateTime.After(existTag.UpdateTime) {
						matchTags[tag.ID] = tag
					}
				} else {
					matchTags[tag.ID] = tag
				}
			}
		default:
			break loop
		}
	}

	tagHistoriesList := []Tag{}
	for _, tag := range matchTags {
		if tag.IsDeleted {
			continue
		}
		tagHistoriesList = append(tagHistoriesList, tag)
	}

	slices.SortFunc(tagHistoriesList, func(a, b Tag) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return tagHistoriesList, nil

}

func (g *GkillRepositories) GetTagsByTargetID(ctx context.Context, target_id string) ([]Tag, error) {
	matchTags, err := g.TagReps.GetTagsByTargetID(ctx, target_id)
	if err != nil {
		err = fmt.Errorf("error at get tags by target id: %w", err)
		return nil, err
	}

	tagHistoriesList := []Tag{}
	for _, tag := range matchTags {
		if tag.IsDeleted {
			continue
		}
		tagHistoriesList = append(tagHistoriesList, tag)
	}

	slices.SortFunc(tagHistoriesList, func(a, b Tag) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return tagHistoriesList, nil
}

func (g *GkillRepositories) GetTagHistories(ctx context.Context, id string) ([]Tag, error) {
	tagHistories := map[string]Tag{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Tag, len(g.TagReps))
	errch := make(chan error, len(g.TagReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TagReps {
		err := threads.Go(ctx, wg, func() {
			matchTagsInRep, err := rep.GetTagHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTagsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find get tag histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Tag集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTagsInRep := <-ch:
			if matchTagsInRep == nil {
				continue loop
			}
			for _, tag := range matchTagsInRep {
				if existTag, exist := tagHistories[tag.ID+tag.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if tag.UpdateTime.After(existTag.UpdateTime) {
						tagHistories[tag.ID+tag.UpdateTime.Format(sqlite3impl.TimeLayout)] = tag
					}
				} else {
					tagHistories[tag.ID+tag.UpdateTime.Format(sqlite3impl.TimeLayout)] = tag
				}
			}
		default:
			break loop
		}
	}

	tagHistoriesList := []Tag{}
	for _, tag := range tagHistories {
		if tag.IsDeleted {
			continue
		}
		tagHistoriesList = append(tagHistoriesList, tag)
	}

	slices.SortFunc(tagHistoriesList, func(a, b Tag) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return tagHistoriesList, nil
}

// GetAllTagNames は「生存している対象に付いているタグ」の名前一覧を返します。
//
// 記録を削除してもタグ自体は削除されません（追記型で、復活したときにタグが
// 失われないようにするため）。そのため素直に列挙すると、対象がもう見えない
// タグが語彙に残り続け、検索候補に0件しか返さない項目が溜まっていきます
// （2巡目の指摘で実測。削除は日常操作なので、使うほど汚れる）。
// カスケード削除だと削除した記録の復活が正しくできなくなるので、**列挙する側で除外します**。
//
// 生存判定には最新版アドレス表を使います。タグ行は対象KyouのIDを TargetID に持ち、
// Kyou 行はそのIDをキーに IsDeleted を持っているので、**追加の問い合わせは要りません**
// （liveTagNames が TargetID も読んでいる）。
// アドレス表に載っていない対象（プラグインの記録など）は除外しません
// ―― 除外すると、候補の語がエラーも出ずに欠けます。
//
// 「そのタグ名が存在するか」の検証には対象の生死を問わない一覧が要るので、
// そちらは GetAllTagNamesIncludingDeletedTargets を使ってください。
func (g *GkillRepositories) GetAllTagNames(ctx context.Context) ([]string, error) {
	if err := g.EnsureLatestDataRepositoryAddresses(ctx); err != nil {
		return nil, fmt.Errorf("error at ensure latest data repository addresses: %w", err)
	}
	// ロックは1件ずつ取る。まとめて取ると、タグの表を読むあいだ、記録の保存がアドレスを書くのを待つ
	tagNames, err := g.TagReps.liveTagNames(ctx, func(targetID string) bool {
		addr, exist := g.GetLatestDataRepositoryAddress(targetID)
		return !exist || !addr.IsDeleted
	})
	if err != nil {
		return nil, fmt.Errorf("error at get all tags: %w", err)
	}
	return tagNames, nil
}

// GetAllTagNamesIncludingDeletedTargets は対象が削除済みのタグも含めた名前一覧を返します。
//
// 「そのタグ名は実在するか」の検証専用です。GetAllTagNames を検証に使うと、
// query.include_deleted_data で削除済みを開いてタグ検索したときに
// 「未知のタグ」という誤った警告が出ます。
func (g *GkillRepositories) GetAllTagNamesIncludingDeletedTargets(ctx context.Context) ([]string, error) {
	return g.TagReps.GetAllTagNames(ctx)
}

func (g *GkillRepositories) GetAllRepNames(ctx context.Context) ([]string, error) {
	var err error
	repImpls, err := g.Reps.UnWrap()
	if err != nil {
		err = fmt.Errorf("error at unwrap reps: %w", err)
		return nil, err
	}

	repNames := map[string]struct{}{}
	existErr := false
	wg := &sync.WaitGroup{}
	// 1つの rep が複数の名前を返すことがある（RepNamesProvider。zip の Git リポジトリを
	// まとめるプラグインなど）ので、rep ごとに名前の一覧を1つ送る。容量は rep 数で足りる。
	ch := make(chan []string, len(repImpls))
	errch := make(chan error, len(repImpls))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range repImpls {
		err := goForRep(ctx, wg, rep, func() {
			names, err := RepNamesOf(ctx, rep)
			if err != nil {
				errch <- err
				return
			}
			ch <- names
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get all repnames: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// rep名集約
loop:
	for {
		select {
		case names := <-ch:
			for _, repName := range names {
				repNames[repName] = struct{}{}
			}
		default:
			break loop
		}
	}

	repNamesList := []string{}
	for repName := range repNames {
		repNamesList = append(repNamesList, repName)
	}

	slices.SortFunc(repNamesList, func(a, b string) int {
		return cmp.Compare(a, b)
	})

	return repNamesList, nil
}

func (g *GkillRepositories) FindTexts(ctx context.Context, query *find.FindQuery) ([]Text, error) {
	matchTexts := map[string]Text{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Text, len(g.TextReps))
	errch := make(chan error, len(g.TextReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TextReps {
		err := threads.Go(ctx, wg, func() {
			// jsonからパースする
			// 各repのgoroutineが同じ*FindQueryを書き換えると競合するので、構造体を値コピーする
			clonedQuery := *query
			queryLatest := &clonedQuery
			ids := []string{}
			if query.IDs != nil {
				ids = append([]string{}, query.IDs...)
			}
			// idsを指定されていなければ、最新であるもののIDのみを対象とする
			// （IDs=[]（非nil空）は「明示的に0件指定」なのでここでは補完しない）
			if query.IDs == nil {
				repName, err := rep.GetRepName(ctx)
				if err != nil {
					err = fmt.Errorf("error at get rep name: %w", err)
					errch <- err
					return
				}

				latestDataRepositoryAddresses, err := g.LatestDataRepositoryAddressDAO.GetLatestDataRepositoryAddressesByRepName(ctx, repName)
				if err != nil {
					err = fmt.Errorf("error at get latest data repository addresses by rep name %s: %w", repName, err)
					errch <- err
					return
				}

				for _, latestDataRepositoryAddress := range latestDataRepositoryAddresses {
					ids = append(ids, latestDataRepositoryAddress.TargetID)
				}

				queryLatest.IDs = ids
			}

			// 最新版アドレスから作ったIDリストはrepの件数ぶんになるので、
			// SQLのバインド変数の上限を超えうる。理由はmaxIDsPerFindQueryを参照。
			matchTextsInRep, err := findChunkedByIDs(ctx, queryLatest, rep.FindTexts)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTextsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find text: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Text集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTextsInRep := <-ch:
			if matchTextsInRep == nil {
				continue loop
			}
			for _, text := range matchTextsInRep {
				key := text.ID
				if !query.OnlyLatestData {
					key += fmt.Sprintf("%d", text.UpdateTime.Unix())
				}
				if existText, exist := matchTexts[key]; exist {
					if text.UpdateTime.After(existText.UpdateTime) {
						matchTexts[key] = text
					}
				} else {
					matchTexts[key] = text
				}
			}
		default:
			break loop
		}
	}

	matchTextsList := []Text{}
	for _, text := range matchTexts {
		if text.IsDeleted {
			continue
		}
		matchTextsList = append(matchTextsList, text)
	}

	slices.SortFunc(matchTextsList, func(a, b Text) int {
		return b.RelatedTime.Compare(a.RelatedTime)
	})
	return matchTextsList, nil
}

func (g *GkillRepositories) GetText(ctx context.Context, id string, updateTime *time.Time) (*Text, error) {
	var matchText *Text
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Text, len(g.TextReps))
	errch := make(chan error, len(g.TextReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TextReps {
		err := threads.Go(ctx, wg, func() {
			matchTextInRep, err := rep.GetText(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTextInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get text: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Text集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTextInRep := <-ch:
			if matchTextInRep == nil {
				continue loop
			}
			if matchText != nil {
				if matchTextInRep.UpdateTime.After(matchText.UpdateTime) {
					matchText = matchTextInRep
				}
			} else {
				matchText = matchTextInRep
			}
		default:
			break loop
		}
	}

	return matchText, nil
}

func (g *GkillRepositories) GetNotification(ctx context.Context, id string, updateTime *time.Time) (*Notification, error) {
	var matchNotification *Notification
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan *Notification, len(g.NotificationReps))
	errch := make(chan error, len(g.NotificationReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.NotificationReps {
		err := threads.Go(ctx, wg, func() {
			matchNotificationInRep, err := rep.GetNotification(ctx, id, updateTime)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get notification: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationInRep := <-ch:
			if matchNotificationInRep == nil {
				continue loop
			}
			if matchNotification != nil {
				if matchNotificationInRep.UpdateTime.After(matchNotification.UpdateTime) {
					matchNotification = matchNotificationInRep
				}
			} else {
				matchNotification = matchNotificationInRep
			}
		default:
			break loop
		}
	}

	return matchNotification, nil
}

func (g *GkillRepositories) GetTextsByTargetID(ctx context.Context, target_id string) ([]Text, error) {
	matchTexts := map[string]Text{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Text, len(g.TextReps))
	errch := make(chan error, len(g.TextReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TextReps {
		err := threads.Go(ctx, wg, func() {
			matchTextsInRep, err := rep.GetTextsByTargetID(ctx, target_id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTextsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get texts by target id: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Text集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTextsInRep := <-ch:
			if matchTextsInRep == nil {
				continue loop
			}
			for _, text := range matchTextsInRep {
				if existText, exist := matchTexts[text.ID]; exist {
					if text.UpdateTime.After(existText.UpdateTime) {
						matchTexts[text.ID] = text
					}
				} else {
					// キーはIDだけにする。ID+UpdateTimeにするとバージョンごとに別エントリになり、
					// 上の「UpdateTimeが新しい方で上書き」がいつまでも成立しないため、
					// 編集すると新旧が両方出て、削除しても削除前のバージョンが残っていた。
					matchTexts[text.ID] = text
				}
			}
		default:
			break loop
		}
	}

	textHistoriesList := []Text{}
	for _, text := range matchTexts {
		if text.IsDeleted {
			continue
		}
		textHistoriesList = append(textHistoriesList, text)
	}

	slices.SortFunc(textHistoriesList, func(a, b Text) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return textHistoriesList, nil
}

func (g *GkillRepositories) GetNotificationsByTargetID(ctx context.Context, target_id string) ([]Notification, error) {
	matchNotifications := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(g.NotificationReps))
	errch := make(chan error, len(g.NotificationReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.NotificationReps {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.GetNotificationsByTargetID(ctx, target_id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at get notifications by target id: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := matchNotifications[notification.ID]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						matchNotifications[notification.ID] = notification
					}
				} else {
					// キーはIDだけにする。理由は GetTextsByTargetID と同じ。
					matchNotifications[notification.ID] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range matchNotifications {
		if notification.IsDeleted {
			continue
		}
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}

// GetReKyousByTargetID は target_id のKyouをリポストしている未削除ReKyouを返します。
// 仕様は ReKyouRepositories.GetReKyousByTargetID を参照。
func (g *GkillRepositories) GetReKyousByTargetID(ctx context.Context, target_id string) ([]ReKyou, error) {
	return g.ReKyouReps.GetReKyousByTargetID(ctx, target_id)
}

// GetMiReKyousByTargetID は target_id のKyouをタスク化している未削除MiReKyouを返します。
// 仕様は MiReKyouRepositories.GetMiReKyousByTargetID を参照。
func (g *GkillRepositories) GetMiReKyousByTargetID(ctx context.Context, target_id string) ([]MiReKyou, error) {
	return g.MiReKyouReps.GetMiReKyousByTargetID(ctx, target_id)
}

func (g *GkillRepositories) GetTextHistories(ctx context.Context, id string) ([]Text, error) {
	textHistories := map[string]Text{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Text, len(g.TextReps))
	errch := make(chan error, len(g.TextReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.TextReps {
		err := threads.Go(ctx, wg, func() {
			matchTextsInRep, err := rep.GetTextHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchTextsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find get text histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Text集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchTextsInRep := <-ch:
			if matchTextsInRep == nil {
				continue loop
			}
			for _, text := range matchTextsInRep {
				if existText, exist := textHistories[text.ID+text.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if text.UpdateTime.After(existText.UpdateTime) {
						textHistories[text.ID+text.UpdateTime.Format(sqlite3impl.TimeLayout)] = text
					}
				} else {
					textHistories[text.ID+text.UpdateTime.Format(sqlite3impl.TimeLayout)] = text
				}
			}
		default:
			break loop
		}
	}

	textHistoriesList := []Text{}
	for _, text := range textHistories {
		if text.IsDeleted {
			continue
		}
		textHistoriesList = append(textHistoriesList, text)
	}

	slices.SortFunc(textHistoriesList, func(a, b Text) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return textHistoriesList, nil
}

func (g *GkillRepositories) GetNotificationHistories(ctx context.Context, id string) ([]Notification, error) {
	notificationHistories := map[string]Notification{}
	existErr := false
	var err error
	wg := &sync.WaitGroup{}
	ch := make(chan []Notification, len(g.NotificationReps))
	errch := make(chan error, len(g.NotificationReps))
	defer close(ch)
	defer close(errch)

	// 並列処理
	for _, rep := range g.NotificationReps {
		err := threads.Go(ctx, wg, func() {
			matchNotificationsInRep, err := rep.GetNotificationHistories(ctx, id)
			if err != nil {
				errch <- err
				return
			}
			ch <- matchNotificationsInRep
		})
		if err != nil {
			errch <- err
		}
	}
	wg.Wait()

	// エラー集約
errloop:
	for {
		select {
		case e := <-errch:
			err = errors.Join(err, fmt.Errorf("error at find get notification histories: %w", e))
			existErr = true
		default:
			break errloop
		}
	}
	if existErr {
		return nil, err
	}

	// Notification集約。UpdateTimeが最新のものを収める
loop:
	for {
		select {
		case matchNotificationsInRep := <-ch:
			if matchNotificationsInRep == nil {
				continue loop
			}
			for _, notification := range matchNotificationsInRep {
				if existNotification, exist := notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)]; exist {
					if notification.UpdateTime.After(existNotification.UpdateTime) {
						notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
					}
				} else {
					notificationHistories[notification.ID+notification.UpdateTime.Format(sqlite3impl.TimeLayout)] = notification
				}
			}
		default:
			break loop
		}
	}

	notificationHistoriesList := []Notification{}
	for _, notification := range notificationHistories {
		if notification.IsDeleted {
			continue
		}
		notificationHistoriesList = append(notificationHistoriesList, notification)
	}

	slices.SortFunc(notificationHistoriesList, func(a, b Notification) int {
		return b.UpdateTime.Compare(a.UpdateTime)
	})

	return notificationHistoriesList, nil
}
