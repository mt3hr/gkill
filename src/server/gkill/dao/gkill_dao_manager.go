package dao

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/gorilla/mux"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account_state"
	"github.com/mt3hr/gkill/src/server/gkill/dao/gkill_notification"
	"github.com/mt3hr/gkill/src/server/gkill/dao/hide_files"

	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps/rep_cache_updater"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/share_kyou_info"
	"github.com/mt3hr/gkill/src/server/gkill/dao/skills"
	"github.com/mt3hr/gkill/src/server/gkill/dao/sqlite3impl"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
)

// ErrGkillDAOManagerClosed は、閉じ始めた GkillDAOManager に、利用者の DB を開くように頼んだことを表す。
var ErrGkillDAOManagerClosed = errors.New("gkill dao manager is closed")

// maxBuildWaitOnClose は、Close が、組み立ての途中の DB の後始末を待つ時間の上限。
// ふつうは中止を伝えるとすぐに終わる。上限は、応答しないドライブなどで、サーバを起動し直せなくなるのを防ぐためのもの。
const maxBuildWaitOnClose = 30 * time.Second

type GkillDAOManager struct {
	// stateMutex は下記4マップ自体と isClosed へのアクセスを保護する。
	// 同時リクエストでマップの読み書きが競合すると
	// concurrent map read and map write でプロセスがすぐに異常終了するため必須。
	// 時間のかかるリポジトリ構築中は保持しない。構築の排他は initializingMutex が担う。
	stateMutex               sync.Mutex
	initializingMutex        map[string]map[string]*sync.RWMutex
	gkillRepositories        map[string]map[string]*reps.GkillRepositories
	gkillNotificators        map[string]map[string]*GkillNotificator
	fileRepWatchCacheUpdater rep_cache_updater.FileRepCacheUpdater

	// isClosed は Close を始めたら true になる。true なら、利用者の DB を開かない（beginBuild）。
	// サーバ設定の「適用」は、Close が終わってから要求を止めるので、閉じている途中にも要求が届く。
	// そこで開いた DB は誰にも閉じられず、一緒に始まる通知の定期更新は、nil になった設定 DAO を参照して
	// サーバごと異常終了する。
	isClosed bool

	// building は、利用者の DB と通知の、組み立て中のものと、利用者ごとに閉じている途中のものの数。
	// Close は、buildCtx で組み立ての中止を伝え、0 になるまで待つ。待たずに閉じると、後から終わった後始末が、起動し直したサーバの使っているキャッシュの表を消す
	// （メモリ上のキャッシュ DB は、利用者の ID で名前が決まり、プロセスの中で共有される）。
	building    sync.WaitGroup
	buildCtx    context.Context
	cancelBuild context.CancelCauseFunc

	// watchedRepFiles は GkillRepositories ごとに、構築中にファイル監視へ登録したパスを記録する。
	// 監視を外すとき（CloseUserRepositories・構築に失敗したときの後始末）はこの記録だけを見る。
	// registerWatchFileRep / unregisterWatchFileReps 以外から触らない。
	watchedRepFilesMutex sync.Mutex
	watchedRepFiles      map[*reps.GkillRepositories][]string

	// pluginManagers はユーザID別のPluginManager。
	// GetRepositories 時に遅延初期化される。
	pluginManagers map[string]*PluginManager

	ConfigDAOs *ConfigDAOs

	// SkillStore は利用者が AI 向けに書くスキル（$GKILL_HOME/skills/<user_id>/<name>/）のストア。
	// ファイルを触るのは gkill_server だけで、MCP も画面も HTTP API 経由で使う（ADR-0634）。
	SkillStore *skills.Store

	router    *mux.Router
	IDFIgnore []string

	// skipUpdateCache は「いまキャッシュ更新を止めているか」を表す参照カウンタ。
	// アップロード処理(SetSkipIDF)とGkillRepositories.UpdateCacheが同じカウンタを共有し、
	// カウント>0のあいだ監視側(fsnotify)はキャッシュ更新を止める。
	// 単一の*boolだと重なるPause/Resumeの先に終わった方がフラグを下ろし、
	// 別のPauseが生きているのに監視が走って変更を取りこぼすため、参照カウントにしてある。
	skipUpdateCache *atomic.Int64
}

func NewGkillDAOManager() (*GkillDAOManager, error) {
	skipUpdateCache := &atomic.Int64{}

	fileRepWatchCacheUpdater, err := rep_cache_updater.NewFileRepCacheUpdater(skipUpdateCache)
	if err != nil {
		err = fmt.Errorf("error at new file rep cache updater: %w", err)
		return nil, err
	}

	ctx := context.Background()
	buildCtx, cancelBuild := context.WithCancelCause(context.Background())
	gkillDAOManager := &GkillDAOManager{
		buildCtx:                 buildCtx,
		cancelBuild:              cancelBuild,
		router:                   &mux.Router{},
		IDFIgnore:                gkill_options.IDFIgnore,
		fileRepWatchCacheUpdater: fileRepWatchCacheUpdater,
		skipUpdateCache:          skipUpdateCache,
		SkillStore:               skills.NewStore(filepath.Clean(os.ExpandEnv(gkill_options.SkillsDir))),
	}

	configDBRootDir := os.ExpandEnv(gkill_options.ConfigDir)
	err = os.MkdirAll(os.ExpandEnv(configDBRootDir), fs.ModePerm)
	if err != nil {
		err = fmt.Errorf("error at create directory %s: %w", os.ExpandEnv(configDBRootDir), err)
		return nil, err
	}

	gkillDAOManager.ConfigDAOs = &ConfigDAOs{}
	// サーバ設定の DAO は、書き込みの世代とファイル名を返す包みで作る。
	// 「ローカルアクセスのみ許可」の値を覚えて使い回してよいかの判定に使う（server_config_write_generation.go）
	serverConfigDBFileName := filepath.Join(configDBRootDir, "server_config.db")
	serverConfigDAO, err := server_config.NewServerConfigDAOSQLite3Impl(ctx, serverConfigDBFileName)
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.ServerConfigDAO = newWriteCountingServerConfigDAO(serverConfigDAO, serverConfigDBFileName)
	// アカウントとログインセッションの DAO は、書き込みの世代とファイル名を返す包みで作る。
	// 認証が結果を覚えて使い回してよいかの判定に使う（auth_write_generation.go）
	authWriteGeneration := newAuthWriteGeneration()
	accountDBFileName := filepath.Join(configDBRootDir, "account.db")
	accountDAO, err := account.NewAccountDAOSQLite3Impl(ctx, accountDBFileName)
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.AccountDAO = newAuthWriteCountingAccountDAO(accountDAO, authWriteGeneration, accountDBFileName)
	loginSessionDBFileName := filepath.Join(configDBRootDir, "account_state.db")
	loginSessionDAO, err := account_state.NewLoginSessionDAOSQLite3Impl(ctx, loginSessionDBFileName)
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.LoginSessionDAO = newAuthWriteCountingLoginSessionDAO(loginSessionDAO, authWriteGeneration, loginSessionDBFileName)
	gkillDAOManager.ConfigDAOs.FileUploadHistoryDAO, err = account_state.NewFileUploadHistoryDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "account_state.db"))
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.ShareKyouInfoDAO, err = share_kyou_info.NewShareKyouInfoDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "share_kyou_info.db"))
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.ApplicationConfigDAO, err = user_config.NewApplicationConfigDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "user_config.db"))
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.RepositoryDAO, err = user_config.NewRepositoryDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "user_config.db"))
	if err != nil {
		return nil, err
	}
	gkillDAOManager.ConfigDAOs.GkillNotificationTargetDAO, err = gkill_notification.NewGkillNotificateTargetDAOSQLite3Impl(ctx, filepath.Join(configDBRootDir, "gkill_notification_target.db"))
	if err != nil {
		return nil, err
	}

	// plugins/ ベースディレクトリを作成する
	pluginsBaseDir := filepath.Join(os.ExpandEnv(gkill_options.GkillHomeDir), "plugins")
	if err := os.MkdirAll(pluginsBaseDir, fs.ModePerm); err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "plugins base dir create failed", "error", fmt.Sprintf("%q", err))
	}

	// 全ユーザの plugins/{userID}/ ディレクトリを作成する
	accounts, err := gkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		slog.Log(context.Background(), gkill_log.Warn, "get all accounts failed (plugin dir creation skipped)", "error", fmt.Sprintf("%q", err))
	} else {
		for _, acc := range accounts {
			userPluginsDir := filepath.Join(pluginsBaseDir, acc.UserID)
			if err := os.MkdirAll(userPluginsDir, fs.ModePerm); err != nil {
				slog.Log(context.Background(), gkill_log.Warn, "plugin user dir create failed", "user_id", fmt.Sprintf("%q", acc.UserID), "error", fmt.Sprintf("%q", err))
				continue
			}
		}
	}

	return gkillDAOManager, nil
}

func (g *GkillDAOManager) GetRouter() *mux.Router {
	return g.router
}

// lookupRepositories は userID/device に対応する初期化用ミューテックスと、
// すでに構築済みならそのリポジトリを返す。
// マップが未初期化なら初期化し、ミューテックスがなければ作って登録する。
func (g *GkillDAOManager) lookupRepositories(userID string, device string) (*sync.RWMutex, *reps.GkillRepositories, bool) {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()

	if g.initializingMutex == nil {
		g.initializingMutex = map[string]map[string]*sync.RWMutex{}
	}
	if g.gkillRepositories == nil {
		g.gkillRepositories = map[string]map[string]*reps.GkillRepositories{}
	}
	if _, exist := g.initializingMutex[userID]; !exist {
		g.initializingMutex[userID] = map[string]*sync.RWMutex{}
	}
	if _, exist := g.initializingMutex[userID][device]; !exist {
		g.initializingMutex[userID][device] = &sync.RWMutex{}
	}
	if _, exist := g.gkillRepositories[userID]; !exist {
		g.gkillRepositories[userID] = map[string]*reps.GkillRepositories{}
	}

	repositories, exist := g.gkillRepositories[userID][device]
	return g.initializingMutex[userID][device], repositories, exist
}

// beginBuild は、利用者の DB や通知を組み立て始めることを記録する。Close を始めていれば ErrGkillDAOManagerClosed を返す。
// 呼び出し元は、登録か後始末が終わってから、返ってきた関数を必ず呼ぶ（Close がそれを待つ）。
func (g *GkillDAOManager) beginBuild() (func(), error) {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()
	if g.isClosed {
		return nil, ErrGkillDAOManagerClosed
	}
	g.building.Add(1)
	return g.building.Done, nil
}

// stopBuilding は、新しい組み立てを断り、途中の組み立てに中止を伝えて、後始末が終わるのを待つ。
func (g *GkillDAOManager) stopBuilding(ctx context.Context) {
	g.stateMutex.Lock()
	g.isClosed = true
	g.stateMutex.Unlock()
	g.cancelBuild(ErrGkillDAOManagerClosed)

	isFinished := make(chan struct{})
	go func() {
		g.building.Wait()
		close(isFinished)
	}()
	select {
	case <-isFinished:
	case <-time.After(maxBuildWaitOnClose):
		slog.Log(ctx, gkill_log.Warn, "close gkill dao manager without waiting for repositories being built", "waited", maxBuildWaitOnClose.String())
	}
}

// storeRepositories は構築済みリポジトリをマップに登録する。
// Close が始まっていたら、登録せずに ErrGkillDAOManagerClosed を返す（呼び出し元が閉じる）。
func (g *GkillDAOManager) storeRepositories(userID string, device string, repositories *reps.GkillRepositories) error {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()

	if g.isClosed {
		return ErrGkillDAOManagerClosed
	}
	if g.gkillRepositories == nil {
		g.gkillRepositories = map[string]map[string]*reps.GkillRepositories{}
	}
	if _, exist := g.gkillRepositories[userID]; !exist {
		g.gkillRepositories[userID] = map[string]*reps.GkillRepositories{}
	}
	g.gkillRepositories[userID][device] = repositories
	return nil
}

func (g *GkillDAOManager) GetRepositories(userID string, device string) (*reps.GkillRepositories, error) {
	if userID == "" || device == "" {
		err := fmt.Errorf("userID or device is blank. userID=%s device=%s", userID, device)
		return nil, err
	}

	ctx := context.Background()

	// マップの初期化と参照。マップ自体の操作中だけ stateMutex を保持する
	initializingMutex, repositories, existRepsInDevice := g.lookupRepositories(userID, device)

	if !existRepsInDevice {
		// 初期化中だったら終わるまで待つ
		initializingMutex.Lock()
		defer initializingMutex.Unlock()

		// 初期化がおわり、値が入っていればそれを使う
		if _, repositories, exist := g.lookupRepositories(userID, device); exist {
			return repositories, nil
		}

		// 下の後始末より先に defer する（defer は逆の順に動くので、後始末が終わってから finishBuild が呼ばれる）
		finishBuild, err := g.beginBuild()
		if err != nil {
			return nil, fmt.Errorf("error at get repositories user=%s device=%s: %w", userID, device, err)
		}
		defer finishBuild()

		// なかったら作っていれる
		repositories, err = reps.NewGkillRepositories(userID)
		if err != nil {
			err = fmt.Errorf("error at new gkill repositories. user id = %s: %w", userID, err)
			return nil, err
		}
		repositories.SkipUpdateCache = g.skipUpdateCache
		repositories.ReKyouReps.GkillRepositories = repositories
		repositories.MiReKyouReps.GkillRepositories = repositories

		// 構築に失敗したら、そこまでに開いたrepを閉じる。
		//
		// 失敗した結果はキャッシュしない(storeRepositoriesは成功時にしか呼ばれない)ので、
		// 閉じないと**リクエストのたびに** rep のぶんだけ *sql.DB が積み上がる。
		// 1本ごとに接続プール(NumCPU本)と mmap_size 256MB を使い続けるうえ、
		// Windowsでは元の .db を開いたままになるので、**破損したDBを差し替えて直すことすらできなくなる**。
		// Close は空のコレクションでも安全で、二重Closeにも耐える(CASで1回だけ通す)。
		buildSucceeded := false
		defer func() {
			if buildSucceeded {
				return
			}
			// 失敗するまでに登録した監視も外す。残すと閉じた rep のキャッシュ更新を指したままになり、
			// 次に組み立て直した rep の登録は「同じファイル・同じ利用者」の重複とみなされて無視される。
			g.unregisterWatchFileReps(ctx, repositories, userID)
			if closeErr := repositories.Close(ctx); closeErr != nil {
				slog.Log(ctx, gkill_log.Warn, "error at close partially built repositories", "userID", fmt.Sprintf("%q", userID), "device", fmt.Sprintf("%q", device), "error", fmt.Sprintf("%q", closeErr))
			}
		}()

		repositoriesDefine, err := g.ConfigDAOs.RepositoryDAO.GetRepositories(ctx, userID, device)
		if err != nil {
			err = fmt.Errorf("error at get repositories user=%s device=%s: %w", userID, device, err)
			return nil, err
		}

		// disableはあとから除外する
		disableReps := []string{}
		for _, rep := range repositoriesDefine {
			if rep.IsEnable {
				continue
			}
			disableReps = append(disableReps, filepath.Clean(os.ExpandEnv(rep.File)))
		}

		// 同一設定が二重登録されていたりglobどうしが重なっていたりすると、
		// 同じファイルに対するRepositoryが複数生成されてしまう。
		// そうなるとKyouが重複するうえ、ローカルキャッシュ有効時は
		// 同じキャッシュファイルを複数のRepが同時に開いて削除し合い、UpdateCacheが失敗する。
		// 解決後の (Type, ファイルパス) で重複排除する。
		// 書き込み用repが必ず残るよう、先に書き込み用を前に並べておく。
		slices.SortStableFunc(repositoriesDefine, func(a, b *user_config.Repository) int {
			if a.UseToWrite == b.UseToWrite {
				return 0
			}
			if a.UseToWrite {
				return -1
			}
			return 1
		})
		loadedRepKeys := map[string]struct{}{}

		for _, rep := range repositoriesDefine {
			if !rep.IsEnable {
				continue
			}
			// IDFのrepしか要らないなら、ここで除外する。
			// パターンの展開もディレクトリ作成もこの下なので、
			// 各caseの中で除外していたものは、そこへ着くまでのスキャンがすべて無駄になっていた。
			if gkill_options.LoadIDFRepOnly && rep.Type != "directory" {
				continue
			}
			rep.File = os.ExpandEnv(rep.File)

			matchFiles := expandRepFilePattern(ctx, rep.File)
			slices.Sort(matchFiles)
			for _, filename := range matchFiles {
				filename = filepath.Clean(filename)
				isSkipLoop := false
				for _, disableRep := range disableReps {
					if matchDisabledRepFile(disableRep, filename) {
						isSkipLoop = true
						break
					}
				}
				if isSkipLoop {
					continue
				}

				loadedRepKey := rep.Type + "\x00" + filename
				if _, loaded := loadedRepKeys[loadedRepKey]; loaded {
					slog.Log(ctx, gkill_log.Debug, "skip duplicated repository define", "userID", fmt.Sprintf("%q", userID), "device", fmt.Sprintf("%q", device), "type", fmt.Sprintf("%q", rep.Type), "file", fmt.Sprintf("%q", filename))
					continue
				}
				loadedRepKeys[loadedRepKey] = struct{}{}

				// rep を開く処理には buildCtx を渡さない。中止のエラーが「読めない rep」として切り離されるため
				if g.buildCtx.Err() != nil {
					return nil, fmt.Errorf("error at get repositories user=%s device=%s: %w", userID, device, context.Cause(g.buildCtx))
				}
				loadErr := g.loadRepIntoRepositories(ctx, repositories, userID, device, rep, filename)
				if loadErr != nil {
					// git_commit_logのrep設定は `$HOME/Git/*` のようなglobで書かれ、
					// zglobはディレクトリだけでなくファイルも返すため、
					// 展開先にgitリポジトリでないエントリが混ざるのは異常ではない。
					// ここで全体を失敗させると GetRepositories が丸ごと失敗し、
					// そのユーザの全APIがERR000018になって何もできなくなるので、
					// gitリポジトリでないものはそのrepだけスキップする。
					if errors.Is(loadErr, reps.ErrNotGitRepository) {
						slog.Log(ctx, gkill_log.Warn, "skip not a git repository", "userID", fmt.Sprintf("%q", userID), "device", fmt.Sprintf("%q", device), "file", fmt.Sprintf("%q", filename))
						continue
					}
					// どのrepが読めなかったのかをエラーと警告に載せる。
					// 載せないと「error at create gkill meta info table: database disk image is
					// malformed」のようにSQLiteの文言だけが残り、rep名もパスも出ないので、
					// 実機のログからは破損したrepを特定できない(実際にそうなった)。
					repName := repNameFromDefine(rep.Type, filename)

					if !canDetachRepOnLoadFailure(rep) {
						return nil, fmt.Errorf("error at load repository. type = %s rep name = %s file = %s: %w", rep.Type, repName, filename, loadErr)
					}

					// 読み取り専用のrepは、その1本だけ切り離して残りで動かす。
					// 1本の物理障害でそのユーザの全APIがERR000018になると、
					// 設定画面すら開けず自力復旧の手段が残らないため。
					//
					// **何も知らせずに除外しないこと。**切り離しは必ず利用者へ返す
					// (検索の応答に警告として載る)。何も知らせずにスキップするのは
					// ADR-0208が却下した形で、「1件も出ないことに気付けなくなる」。
					// IsEnableも書き換えない。挿し直せば直る障害を恒久的な設定変更にしないため。
					//
					// 失敗の理由では分岐しない。SQLiteのエラーコードで「破損しているときだけ」に
					// 絞ると、ドライバやOSの実装詳細が変わった回にだけ気づかないうちに1本の失敗で全体が使えない状態へ戻る。
					// どんな理由でも切り離し、必ず言う。
					//
					// なお rep によっては、生成に成功して repositories へ足したあとの段階
					// (watch登録など)で失敗しうる。その場合 rep 自体は使えるまま警告だけが出るが、
					// 「何かおかしい」を伝える方が何も知らせないより良いので、そのまま警告する。
					// レベルは Error。gkill_error.log へ振り分けられる。
					// rep が1本消えるのは検索結果がエラーも出ないまま欠ける異常なので、
					// warn では出さない（--log warn 運用だと他の警告に埋もれる）。
					slog.Log(ctx, gkill_log.Error, "detach broken repository",
						"userID", fmt.Sprintf("%q", userID),
						"device", fmt.Sprintf("%q", device),
						"type", fmt.Sprintf("%q", rep.Type),
						"repName", fmt.Sprintf("%q", repName),
						"file", fmt.Sprintf("%q", filename),
						"error", fmt.Sprintf("%q", loadErr))
					repositories.AppendLoadFailure(reps.RepLoadFailure{
						RepName: repName,
						RepType: rep.Type,
						Err:     loadErr,
					})
					continue
				}
			}
		}

		// キャッシュしたRep。
		// XxxRepsをキャッシュrep1個で差し替えると同時に、その実体をCachedRepsへ保持する。
		// 個数判定(len(XxxReps)==1)が破れた経緯と却下案:
		// documents/adr/0203-write-through-cache-not-reps-count.md
		// このあと(プラグイン読み込み時)に型別アダプタがXxxRepsへappendされるので、
		// 「XxxRepsの長さが1ならキャッシュrep」という個数判定は成立しない。
		// 書き込み後の反映はrepositories.WriteThroughXxxCacheを使うこと
		if *gkill_options.CacheKmemoReps {
			cachedKmemoRep, err := reps.NewKmemoRepositoryCachedSQLite3Impl(ctx, repositories.KmemoReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_KMEMO")
			if err != nil {
				err = fmt.Errorf("error at new cached kmemo rep: %w", err)
				return nil, err
			}
			repositories.KmemoReps = []reps.KmemoRepository{cachedKmemoRep}
			repositories.CachedReps.Kmemo = cachedKmemoRep
		}

		if *gkill_options.CacheURLogReps {
			cachedURLogRep, err := reps.NewURLogRepositoryCachedSQLite3Impl(ctx, repositories.URLogReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_URLOG")
			if err != nil {
				err = fmt.Errorf("error at new cached urlog rep: %w", err)
				return nil, err
			}
			repositories.URLogReps = []reps.URLogRepository{cachedURLogRep}
			repositories.CachedReps.URLog = cachedURLogRep
		}

		if *gkill_options.CacheKCReps {
			cachedKCRep, err := reps.NewKCRepositoryCachedSQLite3Impl(ctx, repositories.KCReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_KC")
			if err != nil {
				err = fmt.Errorf("error at new cached kc rep: %w", err)
				return nil, err
			}
			repositories.KCReps = []reps.KCRepository{cachedKCRep}
			repositories.CachedReps.KC = cachedKCRep
		}

		if *gkill_options.CacheIDFKyouReps {
			cachedIDFKyouRep, err := reps.NewIDFCachedRep(ctx, repositories.IDFKyouReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_IDF")
			if err != nil {
				err = fmt.Errorf("error at new cached idf kyou rep: %w", err)
				return nil, err
			}
			repositories.IDFKyouReps = []reps.IDFKyouRepository{cachedIDFKyouRep}
			repositories.CachedReps.IDFKyou = cachedIDFKyouRep
		}

		if *gkill_options.CacheLantanaReps {
			cachedLantanaRep, err := reps.NewLantanaRepositoryCachedSQLite3Impl(ctx, repositories.LantanaReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_LANTANA")
			if err != nil {
				err = fmt.Errorf("error at new cached lantana rep: %w", err)
				return nil, err
			}
			repositories.LantanaReps = []reps.LantanaRepository{cachedLantanaRep}
			repositories.CachedReps.Lantana = cachedLantanaRep
		}

		if *gkill_options.CacheTimeIsReps {
			cachedTimeIsRep, err := reps.NewTimeIsRepositoryCachedSQLite3Impl(ctx, repositories.TimeIsReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_TIMEIS")
			if err != nil {
				err = fmt.Errorf("error at new cached timeis rep: %w", err)
				return nil, err
			}
			repositories.TimeIsReps = []reps.TimeIsRepository{cachedTimeIsRep}
			repositories.CachedReps.TimeIs = cachedTimeIsRep
		}

		if *gkill_options.CacheMiReps {
			cachedMiRep, err := reps.NewMiRepositoryCachedSQLite3Impl(ctx, repositories.MiReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_MI")
			if err != nil {
				err = fmt.Errorf("error at new cached mi rep: %w", err)
				return nil, err
			}
			repositories.MiReps = []reps.MiRepository{cachedMiRep}
			repositories.CachedReps.Mi = cachedMiRep
		}

		if *gkill_options.CacheNlogReps {
			cachedNlogRep, err := reps.NewNlogRepositoryCachedSQLite3Impl(ctx, repositories.NlogReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_NLOG")
			if err != nil {
				err = fmt.Errorf("error at new cached nlog rep: %w", err)
				return nil, err
			}
			repositories.NlogReps = []reps.NlogRepository{cachedNlogRep}
			repositories.CachedReps.Nlog = cachedNlogRep
		}

		if *gkill_options.CacheTagReps {
			cachedTagRep, err := reps.NewTagRepositoryCachedSQLite3Impl(ctx, repositories.TagReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_TAG")
			if err != nil {
				err = fmt.Errorf("error at new cached tag rep: %w", err)
				return nil, err
			}
			repositories.TagReps = []reps.TagRepository{cachedTagRep}
			repositories.CachedReps.Tag = cachedTagRep
		}

		if *gkill_options.CacheTextReps {
			cachedTextRep, err := reps.NewTextRepositoryCachedSQLite3Impl(ctx, repositories.TextReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_TEXT")
			if err != nil {
				err = fmt.Errorf("error at new cached text rep: %w", err)
				return nil, err
			}
			repositories.TextReps = []reps.TextRepository{cachedTextRep}
			repositories.CachedReps.Text = cachedTextRep
		}

		if *gkill_options.CacheNotificationReps {
			cachedNotificationRep, err := reps.NewNotificationRepositoryCachedSQLite3Impl(ctx, repositories.NotificationReps, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_NOTIFICATION")
			if err != nil {
				err = fmt.Errorf("error at new cached notification rep: %w", err)
				return nil, err
			}
			repositories.NotificationReps = []reps.NotificationRepository{cachedNotificationRep}
			repositories.CachedReps.Notification = cachedNotificationRep
		}
		if *gkill_options.CacheReKyouReps {
			// キャッシュ差し替え前の実体を固定化して自己参照を防ぐ
			originalReKyouReps := append([]reps.ReKyouRepository(nil), repositories.ReKyouReps.ReKyouRepositories...)
			rekyouRepositories := reps.ReKyouRepositories{ReKyouRepositories: originalReKyouReps, GkillRepositories: repositories}
			cachedReKyouRep, err := reps.NewReKyouRepositoryCachedSQLite3Impl(ctx, &rekyouRepositories, repositories, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_REKYOU")
			if err != nil {
				err = fmt.Errorf("error at new cached rekyou rep: %w", err)
				return nil, err
			}
			repositories.ReKyouReps = reps.ReKyouRepositories{ReKyouRepositories: []reps.ReKyouRepository{cachedReKyouRep}, GkillRepositories: repositories}
			repositories.CachedReps.ReKyou = cachedReKyouRep
		}
		if *gkill_options.CacheMiReKyouReps {
			// キャッシュ差し替え前の実体を固定化して自己参照を防ぐ
			originalMiReKyouReps := append([]reps.MiReKyouRepository(nil), repositories.MiReKyouReps.MiReKyouRepositories...)
			mirekyouRepositories := reps.MiReKyouRepositories{MiReKyouRepositories: originalMiReKyouReps, GkillRepositories: repositories}
			cachedMiReKyouRep, err := reps.NewMiReKyouRepositoryCachedSQLite3Impl(ctx, &mirekyouRepositories, repositories, repositories.CacheMemoryDB, repositories.CacheMemoryDBMutex, userID+"_MIREKYOU")
			if err != nil {
				err = fmt.Errorf("error at new cached mirekyou rep: %w", err)
				return nil, err
			}
			repositories.MiReKyouReps = reps.MiReKyouRepositories{MiReKyouRepositories: []reps.MiReKyouRepository{cachedMiReKyouRep}, GkillRepositories: repositories}
			repositories.CachedReps.MiReKyou = cachedMiReKyouRep
		}
		if *gkill_options.CacheGitCommitLogReps {
			// Phase 1: GitCommitLog専用の永続ファイルベースSQLite DBを使用
			// Phase 4: 初回フルリビルドはバックグラウンドで実行
			cacheDir := os.ExpandEnv(gkill_options.CacheDir)
			gitCommitLogCacheSubDir := filepath.Join(cacheDir, "git_commit_log_cache")
			os.MkdirAll(gitCommitLogCacheSubDir, os.ModePerm)
			gitCommitLogCacheDBPath := filepath.Join(gitCommitLogCacheSubDir, userID+"_git_commit_log_cache.db")
			cachedGitCommitLogRep, err := reps.NewGitRepCachedSQLite3ImplPersistent(ctx, repositories.GitCommitLogReps, gitCommitLogCacheDBPath, userID+"_GIT_COMMIT_LOG", true)
			if err != nil {
				err = fmt.Errorf("error at new cached git commit log rep: %w", err)
				return nil, err
			}
			repositories.GitCommitLogReps = []reps.GitCommitLogRepository{cachedGitCommitLogRep}
		}

		// キャッシュ rep にワード検索の索引を付ける（裏で作る。作り終わるまでは今の検索のまま。ADR-0231）
		repositories.AttachWordSearchIndexes(ctx)

		// Repsへの追加
		for _, rep := range repositories.KmemoReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.KCReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.URLogReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.TimeIsReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.MiReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.NlogReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.LantanaReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.IDFKyouReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.GitCommitLogReps {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.ReKyouReps.ReKyouRepositories {
			repositories.Reps = append(repositories.Reps, rep)
		}
		for _, rep := range repositories.MiReKyouReps.MiReKyouRepositories {
			repositories.Reps = append(repositories.Reps, rep)
		}

		// プラグインリポジトリを追加（デバイス非依存、ユーザ別）
		//
		// IDFのrepしか要らないなら、プラグインは1つも要らない。
		// プラグインのアダプタが入るのは Kmemo / KC / URLog / Nlog / Lantana / TimeIs /
		// Mi / Tag / Text / Notification / GPSLog の各Repsだけで、IDFKyouRepsには決して入らない。
		//
		// DiscoverPlugins は1プラグインにつき1つサブプロセスを起動してマニフェストを問い合わせる。
		// 実データではここが GetRepositories の大半を占めていて、
		// 派生キャッシュの一括生成のように IDF しか触らない経路でも毎回この処理が走っていた。
		if !gkill_options.LoadIDFRepOnly {
			pm := g.getOrCreatePluginManager(userID)
			if discoverErr := pm.DiscoverPlugins(ctx); discoverErr != nil {
				slog.Log(context.Background(), gkill_log.Warn, "plugin discovery error", "user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", discoverErr))
			}
			for _, pluginRepo := range pm.GetRepositories() {
				pluginRep := pluginRepo.(reps.PluginRepository)
				repositories.PluginReps = append(repositories.PluginReps, pluginRep)

				// manifest.jsonのemits_kyouがfalseのプラグインはRepsに入れない。
				//
				// GPSログだけを提供するプラグインがこれにあたる。Kyouを1件も返さないのに
				// Repsに居ると「記録保管場所」の一覧（GetAllRepNames）に並び、
				// 選んでも0件の項目になる。検索のたびに何も返らない問い合わせも1回発生する。
				//
				// PluginReps（設定・動作確認）とGPSLogReps（下で登録）には入るので、
				// GPSログは rep の選択状態と無関係に常に使われる。
				if pluginRep.GetManifest().EmitsKyouOrDefault() {
					repositories.Reps = append(repositories.Reps, pluginRepo)
				}

				// manifest.jsonのprovidesに応じて型別/付随データのアダプタを登録する。
				//
				// ここが上のRepsへのコピーループより後にあることが要点。
				// 先に足すとKCReps→Repsのコピーでアダプタまで Reps に入り、
				// プラグイン本体と二重に検索されて同じ記録が2回出る。
				//
				// WriteXxxRepには絶対に入れない（プラグインは読み取り専用）。
				// TagRepsWatchTarget / TextRepsWatchTargetにも入れない
				// （ファイル実体が無くfsnotifyの監視対象にならないため）。
				adapters := reps.NewPluginTypedRepositories(pluginRep)
				if adapters.Kmemo != nil {
					repositories.KmemoReps = append(repositories.KmemoReps, adapters.Kmemo)
				}
				if adapters.KC != nil {
					repositories.KCReps = append(repositories.KCReps, adapters.KC)
				}
				if adapters.URLog != nil {
					repositories.URLogReps = append(repositories.URLogReps, adapters.URLog)
				}
				if adapters.Nlog != nil {
					repositories.NlogReps = append(repositories.NlogReps, adapters.Nlog)
				}
				if adapters.Lantana != nil {
					repositories.LantanaReps = append(repositories.LantanaReps, adapters.Lantana)
				}
				if adapters.TimeIs != nil {
					repositories.TimeIsReps = append(repositories.TimeIsReps, adapters.TimeIs)
				}
				if adapters.Mi != nil {
					repositories.MiReps = append(repositories.MiReps, adapters.Mi)
				}
				// GitCommitLogReps はキャッシュ包装（上の CacheGitCommitLogReps）と
				// Reps へのコピーループを既に通っているので、ここで足したアダプタは
				// キャッシュに包まれず、Reps にも二重に入らない。
				if adapters.GitCommitLog != nil {
					repositories.GitCommitLogReps = append(repositories.GitCommitLogReps, adapters.GitCommitLog)
				}
				if adapters.Tag != nil {
					repositories.TagReps = append(repositories.TagReps, adapters.Tag)
				}
				if adapters.Text != nil {
					repositories.TextReps = append(repositories.TextReps, adapters.Text)
				}
				if adapters.Notification != nil {
					repositories.NotificationReps = append(repositories.NotificationReps, adapters.Notification)
				}

				// GPSログを提供するプラグインは GPSLogRepository としても登録する。
				// 書き込みの手段を持たないので WriteGPSLogRep には決してしない。
				if gpsLogRep, ok := reps.NewGPSLogPluginRepIfProvided(pluginRep); ok {
					repositories.GPSLogReps = append(repositories.GPSLogReps, gpsLogRep)
				}
			}
		}

		// IDFのrepしか要らない CLI（generate_thumb_cache / generate_video_cache / clear_cache）では
		// キャッシュの構築を走らせない（ADR-0228）。
		//
		// ここの UpdateCache は、自動IDFの全フォルダスキャンと、メモリ上のキャッシュの全件作り直しをする。
		// ところがこの3つは UnWrapTyped() で leaf の索引DBを直接読み、メモリ上のキャッシュを読まないので、
		// 作り直したぶんは使われずに捨てられる。外付けストレージの rep では、スキャンだけで実行のたびに長く待たされていた。
		// 索引を新しくするのは起動中サーバの update_cache の役目で、同期スクリプトは先にそれを呼ぶ。
		// CLI がサーバと同じ gkill_id.db へ別々に IDF をかけると、DUID でないファイルに ID を二重に発行しうる。
		//
		// 引き換えに、まだ索引に入っていないファイルは、次の update_cache の後まで一括生成の対象にならない。
		if !gkill_options.LoadIDFRepOnly {
			err = repositories.UpdateCache(g.buildCtx)
			if err != nil {
				err = fmt.Errorf("error at update cache in get repositories: %w", errors.Join(context.Cause(g.buildCtx), err))
				return nil, err
			}
		}
		// 切り離したrepがあれば、構築の最後にまとめて1行残す。
		// 個別の "detach broken repository" は起動直後のログに散るので、
		// 「いまどのrepが欠けているか」を1行で見られるようにしておく。
		// レベルは Error（gkill_error.log）。検索結果が気づかないうちに欠けている状態なので。
		if loadFailures := repositories.LoadFailures(); len(loadFailures) != 0 {
			detachedRepNames := make([]string, 0, len(loadFailures))
			for _, failure := range loadFailures {
				detachedRepNames = append(detachedRepNames, failure.RepName)
			}
			slog.Log(ctx, gkill_log.Error, "repositories loaded with detached reps",
				"userID", fmt.Sprintf("%q", userID),
				"device", fmt.Sprintf("%q", device),
				"detachedRepCount", len(loadFailures),
				"detachedReps", fmt.Sprintf("%q", strings.Join(detachedRepNames, ", ")),
				"error", fmt.Sprintf("%q", repositories.LoadFailureError()))
		}

		if err := g.storeRepositories(userID, device, repositories); err != nil {
			return nil, fmt.Errorf("error at store repositories user=%s device=%s: %w", userID, device, err)
		}
		// ここまで来たら構築は成功。上の defer による Close を抑止する
		buildSucceeded = true

		if _, err := g.GetNotificator(userID, device); err != nil {
			slog.Log(context.Background(), gkill_log.Warn, "error at get notificator", "error", fmt.Sprintf("%q", err), "userID", fmt.Sprintf("%q", userID), "device", fmt.Sprintf("%q", device))
		}
	}

	return repositories, nil
}

// canDetachRepOnLoadFailure は、読み込みに失敗したrepを1本だけ切り離してよいかを返す。
//
// **書き込み先repは切り離さない。** WriteXxxRep が nil のまま usecase や
// handle_commit_tx の書き込み経路へ入ると、nilポインタ参照でpanicする。
// commit_tx はDBトランザクションではなく決まった順の逐次書き込みなので、
// 途中で失敗すると「Kyou本体だけ書けてタグと本文が抜けた」状態が残る。
// 500で止まる方がまだましなので、書き込み先が読めないときは従来どおり全体を失敗させる。
//
// ここを外して書き込み先も切り離せるようにするには、先に書き込み経路の
// 取得用の関数（WriteXxxRep の直接参照をやめて nil ならエラーにする形）を通すこと。順序を逆にすると
// 500がpanicに変わるだけになる。
// 経緯と却下案: documents/adr/0216-detach-a-broken-rep-but-never-silently.md
func canDetachRepOnLoadFailure(rep *user_config.Repository) bool {
	return !rep.UseToWrite
}

// repNameFromDefine は rep を生成せずに rep 名を予測する。
//
// 読み込みに失敗した rep は leaf rep にならないので GetRepName を呼べないが、
// エラーと警告には名前が要る。名前が無いと、利用者は「一覧からどれが消えたのか」も、
// 保存済みの検索条件(列のReps)に残った名前をどう直せばよいかも分からない。
//
// **各 leaf の GetRepName と同じ規則にしてあること。**ずれると、警告に出る名前と
// query.reps に渡せる実 rep 名が食い違い、利用者が直しようのない案内になる。
//   - directory / gpslog / git_commit_log … filepath.Base(パス)
//     (idf_kyou_repository_sqlite3_impl.go / gps_log_repository_gpx_dir_impl.go /
//     git_commit_log_repository_local_dir_impl.go の GetRepName)
//   - それ以外(.dbファイル) … 拡張子を除いた filepath.Base
//     (kmemo_repository_sqlite3_impl.go の GetRepName ほか12型)
func repNameFromDefine(repType string, filename string) string {
	base := filepath.Base(filename)
	switch repType {
	case "directory", "gpslog", "git_commit_log":
		return base
	default:
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
}

// loadRepIntoRepositories はrep定義1つ x 展開後ファイル1つを組み立てて repositories へ足す。
//
// **ここで続行/中止を決めないこと。** 「1本を除外して続けるか、全体を失敗させるか」の判定は
// 呼び出し元(GetRepositories)の1箇所に集約してある。ここへ足すと種別ごとに方針がばらつき、
// 次に読み込みに失敗した種別でまた同じ判断を書くことになる。
// 経緯と却下案: documents/adr/0216-detach-a-broken-rep-but-never-silently.md
func (g *GkillDAOManager) loadRepIntoRepositories(ctx context.Context, repositories *reps.GkillRepositories, userID string, device string, rep *user_config.Repository, filename string) error {
	var err error
	// 親ディレクトリを作るのは書き込み rep だけ。読むだけの rep のファイルは端末同期で届くもので、
	// gkill が保存先を作ったり空のDBを作ったりしない（無ければコンストラクタがエラーにし、上で切り離される）。
	// documents/adr/0223-never-recreate-a-missing-rep-db.md
	if rep.UseToWrite {
		parentDir := filepath.Dir(filename)
		err = os.MkdirAll(os.ExpandEnv(parentDir), os.ModePerm)
		if err != nil {
			err = fmt.Errorf("error at make directory %s: %w", parentDir, err)
			return err
		}
	}

	switch rep.Type {
	case "kmemo":
		var kmemoRep reps.KmemoRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			kmemoRep, err = reps.NewKmemoRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			kmemoRep, err = reps.NewKmemoRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.KmemoReps = append(repositories.KmemoReps, kmemoRep)
		if rep.UseToWrite {
			newPath, _ := kmemoRep.GetPath(ctx, "")
			if repositories.WriteKmemoRep != nil {
				existPath, _ := repositories.WriteKmemoRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write kmemo rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteKmemoRep = kmemoRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := kmemoRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "kc":
		var kcRep reps.KCRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			kcRep, err = reps.NewKCRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			kcRep, err = reps.NewKCRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.KCReps = append(repositories.KCReps, kcRep)
		if rep.UseToWrite {
			newPath, _ := kcRep.GetPath(ctx, "")
			if repositories.WriteKCRep != nil {
				existPath, _ := repositories.WriteKCRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write kc rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteKCRep = kcRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := kcRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "urlog":
		var urlogRep reps.URLogRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			urlogRep, err = reps.NewURLogRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			urlogRep, err = reps.NewURLogRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.URLogReps = append(repositories.URLogReps, urlogRep)
		if rep.UseToWrite {
			newPath, _ := urlogRep.GetPath(ctx, "")
			if repositories.WriteURLogRep != nil {
				existPath, _ := repositories.WriteURLogRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write urlog rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteURLogRep = urlogRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := urlogRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "timeis":
		var timeisRep reps.TimeIsRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			timeisRep, err = reps.NewTimeIsRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			timeisRep, err = reps.NewTimeIsRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.TimeIsReps = append(repositories.TimeIsReps, timeisRep)
		if rep.UseToWrite {
			newPath, _ := timeisRep.GetPath(ctx, "")
			if repositories.WriteTimeIsRep != nil {
				existPath, _ := repositories.WriteTimeIsRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write timeis rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteTimeIsRep = timeisRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := timeisRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "mi":
		var miRep reps.MiRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			miRep, err = reps.NewMiRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			miRep, err = reps.NewMiRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.MiReps = append(repositories.MiReps, miRep)
		if rep.UseToWrite {
			newPath, _ := miRep.GetPath(ctx, "")
			if repositories.WriteMiRep != nil {
				existPath, _ := repositories.WriteMiRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write mi rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteMiRep = miRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := miRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "nlog":
		var nlogRep reps.NlogRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			nlogRep, err = reps.NewNlogRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			nlogRep, err = reps.NewNlogRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.NlogReps = append(repositories.NlogReps, nlogRep)
		if rep.UseToWrite {
			newPath, _ := nlogRep.GetPath(ctx, "")
			if repositories.WriteNlogRep != nil {
				existPath, _ := repositories.WriteNlogRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write nlog rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteNlogRep = nlogRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := nlogRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "lantana":
		var lantanaRep reps.LantanaRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			lantanaRep, err = reps.NewLantanaRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			lantanaRep, err = reps.NewLantanaRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.LantanaReps = append(repositories.LantanaReps, lantanaRep)
		if rep.UseToWrite {
			newPath, _ := lantanaRep.GetPath(ctx, "")
			if repositories.WriteLantanaRep != nil {
				existPath, _ := repositories.WriteLantanaRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write lantana rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteLantanaRep = lantanaRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := lantanaRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "tag":
		var tagRep reps.TagRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			tagRep, err = reps.NewTagRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			tagRep, err = reps.NewTagRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.TagReps = append(repositories.TagReps, tagRep)
		// 第1引数は TagRepsWatchTarget であること。
		// TagReps を渡すと、直前の行で足した tagRep が重複するうえ、
		// TagReps と backing array を共有して互いに干渉する。
		repositories.TagRepsWatchTarget = append(repositories.TagRepsWatchTarget, tagRep)
		if rep.UseToWrite {
			newPath, _ := tagRep.GetPath(ctx, "")
			if repositories.WriteTagRep != nil {
				existPath, _ := repositories.WriteTagRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write tag rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteTagRep = tagRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := tagRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "text":
		var textRep reps.TextRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			textRep, err = reps.NewTextRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			textRep, err = reps.NewTextRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.TextReps = append(repositories.TextReps, textRep)
		// 第1引数は TextRepsWatchTarget であること（TagReps側と同じ理由）
		repositories.TextRepsWatchTarget = append(repositories.TextRepsWatchTarget, textRep)
		if rep.UseToWrite {
			newPath, _ := textRep.GetPath(ctx, "")
			if repositories.WriteTextRep != nil {
				existPath, _ := repositories.WriteTextRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write text rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteTextRep = textRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := textRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "notification":
		var notificationRep reps.NotificationRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			notificationRep, err = reps.NewNotificationRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite)
		} else {
			notificationRep, err = reps.NewNotificationRepositorySQLite3Impl(ctx, filename, rep.UseToWrite)
		}
		if err != nil {
			return err
		}
		repositories.NotificationReps = append(repositories.NotificationReps, notificationRep)
		if rep.UseToWrite {
			newPath, _ := notificationRep.GetPath(ctx, "")
			if repositories.WriteNotificationRep != nil {
				existPath, _ := repositories.WriteNotificationRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write notification rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteNotificationRep = notificationRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := notificationRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "rekyou":
		var reKyouRep reps.ReKyouRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			reKyouRep, err = reps.NewReKyouRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite, repositories)
		} else {
			reKyouRep, err = reps.NewReKyouRepositorySQLite3Impl(ctx, filename, rep.UseToWrite, repositories)
		}
		if err != nil {
			return err
		}
		repositories.ReKyouReps.ReKyouRepositories = append(repositories.ReKyouReps.ReKyouRepositories, reKyouRep)
		if rep.UseToWrite {
			newPath, _ := reKyouRep.GetPath(ctx, "")
			if repositories.WriteReKyouRep != nil {
				existPath, _ := repositories.WriteReKyouRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write reKyou rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteReKyouRep = reKyouRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := reKyouRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "mirekyou":
		var miReKyouRep reps.MiReKyouRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			miReKyouRep, err = reps.NewMiReKyouRepositorySQLite3ImplLocalCached(ctx, userID, filename, rep.UseToWrite, repositories)
		} else {
			miReKyouRep, err = reps.NewMiReKyouRepositorySQLite3Impl(ctx, filename, rep.UseToWrite, repositories)
		}
		if err != nil {
			return err
		}
		repositories.MiReKyouReps.MiReKyouRepositories = append(repositories.MiReKyouReps.MiReKyouRepositories, miReKyouRep)
		if rep.UseToWrite {
			newPath, _ := miReKyouRep.GetPath(ctx, "")
			if repositories.WriteMiReKyouRep != nil {
				existPath, _ := repositories.WriteMiReKyouRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write miReKyou rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteMiReKyouRep = miReKyouRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := miReKyouRep
			enableUpdateRepsCache := false
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename, err := rep.GetPath(ctx, "")
			if err != nil {
				repName, _ := rep.GetRepName(ctx)
				err = fmt.Errorf("error at get path. repname = %s: %w", repName, err)
				return err
			}
			repFilename = filepath.ToSlash(repFilename)

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "directory":
		autoIDF := rep.IsExecuteIDFWhenReload
		parentDir := filepath.Join(filename, ".gkill")
		idDBFilename := filepath.Join(parentDir, "gkill_id.db")
		// 読むだけのディレクトリ rep は、対象ディレクトリも .gkill/gkill_id.db も作らない。
		// 作ると、消えたディレクトリが空のID表つきで復活し、同期で全保存側のID表を上書きする
		// （IDが振り直されると、そのファイルに付いたタグやテキストの参照先がなくなる）。
		// documents/adr/0223-never-recreate-a-missing-rep-db.md
		if rep.UseToWrite {
			err := os.MkdirAll(os.ExpandEnv(parentDir), os.ModePerm)
			if err != nil {
				err = fmt.Errorf("error at make directory %s: %w", parentDir, err)
				return err
			}
			hide_files.HideFolder(parentDir)
		} else if err := sqlite3impl.RequireDBFile(os.ExpandEnv(idDBFilename)); err != nil {
			return fmt.Errorf("error at load directory rep %s: %w", filename, err)
		}

		var idfKyouRep reps.IDFKyouRepository
		if !rep.UseToWrite && gkill_options.CacheRepsLocalStorage {
			idfKyouRep, err = reps.NewIDFDirRepLocalCached(ctx, userID, filename, idDBFilename, rep.UseToWrite, g.router, autoIDF, &g.IDFIgnore, repositories)
		} else {
			idfKyouRep, err = reps.NewIDFDirRep(ctx, userID, filename, idDBFilename, rep.UseToWrite, g.router, autoIDF, &g.IDFIgnore, repositories)
		}
		if err != nil {
			return err
		}
		repositories.IDFKyouReps = append(repositories.IDFKyouReps, idfKyouRep)
		if rep.UseToWrite {
			newPath, _ := idfKyouRep.GetPath(ctx, "")
			if repositories.WriteIDFKyouRep != nil {
				existPath, _ := repositories.WriteIDFKyouRep.GetPath(ctx, "")
				err := fmt.Errorf("error conflict write idf kyou rep %s %s", existPath, newPath)
				return err
			}
			repositories.WriteIDFKyouRep = idfKyouRep
		}

		// ファイル更新があったときにキャッシュを更新する
		if rep.IsWatchTargetForUpdateRep {
			rep := idfKyouRep
			enableUpdateRepsCache := true
			enableUpdateLatestDataRepositoryCache := true
			cacheUpdater := rep_cache_updater.NewLatestRepositoryAddressCacheUpdater(rep, repositories, enableUpdateRepsCache, enableUpdateLatestDataRepositoryCache)
			ignoreFileNamePrefixes := []string{}
			repFilename := idDBFilename

			err = g.registerWatchFileRep(repositories, cacheUpdater, repFilename, ignoreFileNamePrefixes, userID)
			if err != nil {
				err = fmt.Errorf("error at register watch file rep. repfilename = %s userID = %s: %w", repFilename, userID, err)
				return err
			}
		}

	case "gpslog":
		err := os.MkdirAll(os.ExpandEnv(filename), os.ModePerm)
		if err != nil {
			err = fmt.Errorf("error at make directory %s: %w", filename, err)
			return err
		}

		gpslogRep := reps.NewGPXDirRep(filename)
		repositories.GPSLogReps = append(repositories.GPSLogReps, gpslogRep)
		if rep.UseToWrite {
			repositories.WriteGPSLogRep = gpslogRep
		}

	case "git_commit_log":
		gitCommitLogRep, err := reps.NewGitRep(filename)
		if err != nil {
			// gitリポジトリでないエントリ(ErrNotGitRepository)を読み飛ばす判定は
			// 呼び出し元(GetRepositories)にある。ここへ書き戻さないこと。
			return err
		}
		repositories.GitCommitLogReps = append(repositories.GitCommitLogReps, gitCommitLogRep)
	}
	return nil
}

// getOrCreatePluginManager はユーザID別のPluginManagerを取得または作成する。
func (g *GkillDAOManager) getOrCreatePluginManager(userID string) *PluginManager {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()

	if g.pluginManagers == nil {
		g.pluginManagers = map[string]*PluginManager{}
	}
	if pm, ok := g.pluginManagers[userID]; ok {
		return pm
	}
	pm := newPluginManager(userID, func() string { return g.UserDataDir(userID) })
	g.pluginManagers[userID] = pm
	return pm
}

// GetPluginManager はユーザID別のPluginManagerを返す。APIハンドラからプラグイン操作時に使用する。
// まだスキャンしていなければスキャンしてから返す。
//
// かつてはリクエストのたびに DiscoverPlugins を呼んでいたが、
// プラグインKyouの本文取得は一覧の行数ぶん飛んでくるため、
// ディレクトリ列挙と manifest.json の読み込みがその回数ぶん繰り返されていた。
// リポジトリ構築時(GetRepositories)には引き続き再スキャンするので、
// プラグインを置き直したあとも再ログインやリロードで反映される。
func (g *GkillDAOManager) GetPluginManager(userID string) *PluginManager {
	pm := g.getOrCreatePluginManager(userID)
	if discoverErr := pm.EnsureDiscovered(context.Background()); discoverErr != nil {
		slog.Log(context.Background(), gkill_log.Warn, "plugin discovery error", "user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", discoverErr))
	}
	return pm
}

func (g *GkillDAOManager) GetNotificator(userID string, device string) (*GkillNotificator, error) {
	// すでに存在していればそれを返す。マップ操作中だけ stateMutex を保持する
	if notificator, exist := g.lookupNotificator(userID, device); exist {
		return notificator, nil
	}

	// Notificatorの初期化
	gkillRepositories, err := g.GetRepositories(userID, device)
	if err != nil {
		err = fmt.Errorf("error at get repositories in get notificator: %w", err)
		return nil, err
	}

	// Close は、ここから登録までを待ってから、登録した通知を閉じる
	finishBuild, err := g.beginBuild()
	if err != nil {
		return nil, fmt.Errorf("error at get notificator: %w", err)
	}
	defer finishBuild()

	gkillNotificator, err := NewGkillNotificator(context.Background(), g, gkillRepositories)
	if err != nil {
		err = fmt.Errorf("error at new gkill notificator: %w", err)
		return nil, err
	}

	registered := g.storeNotificator(userID, device, gkillNotificator)
	if registered == gkillNotificator {
		return gkillNotificator, nil
	}
	// 登録しなかったほうは閉じる。Close は定期更新の goroutine が抜けるまで待つので、stateMutex を放してから閉じる
	if closeErr := gkillNotificator.Close(context.Background()); closeErr != nil {
		slog.Log(context.Background(), gkill_log.Warn, "error at close unused notificator", "error", fmt.Sprintf("%q", closeErr))
	}
	if registered == nil {
		return g.GetNotificator(userID, device)
	}
	return registered, nil
}

// UpdateNotificationTargets は、通知の追加・更新の後に、これから送る通知を読み直す。
func (g *GkillDAOManager) UpdateNotificationTargets(ctx context.Context, userID string, device string) error {
	notificator, err := g.GetNotificator(userID, device)
	if err != nil {
		return fmt.Errorf("error at get notificator: %w", err)
	}
	return g.updateNotificationTargetsWith(ctx, notificator, userID, device)
}

// updateNotificationTargetsWith は、受け取った通知が再読込で閉じられていたら、開き直した側の通知で読み直す。
// 記録は保存済みなので、ここでエラーを返すと、利用者がもう一度足して二重になる。
func (g *GkillDAOManager) updateNotificationTargetsWith(ctx context.Context, notificator *GkillNotificator, userID string, device string) error {
	for {
		err := notificator.UpdateNotificationTargets(ctx)
		if !errors.Is(err, errNotificatorClosed) {
			return err
		}
		reopened, getErr := g.GetNotificator(userID, device)
		if getErr != nil {
			return fmt.Errorf("error at get notificator: %w", getErr)
		}
		// 閉じた通知は、再読込では先に登録から外れる。同じものが返るのは、全体を閉じているときだけ
		if reopened == notificator {
			return err
		}
		notificator = reopened
	}
}

// storeNotificator は通知を登録し、登録されている通知を返す。並行して先に登録されていたら、そちらを返す。
// 作っている間に DB が閉じられていたら、閉じた DB を使う通知になるので、登録せずに nil を返す（呼び出し元が作り直す）。
func (g *GkillDAOManager) storeNotificator(userID string, device string, notificator *GkillNotificator) *GkillNotificator {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()

	if existing, exist := g.gkillNotificators[userID][device]; exist {
		return existing
	}
	if g.gkillRepositories[userID][device] != notificator.gkillReps {
		return nil
	}
	if g.gkillNotificators == nil {
		g.gkillNotificators = map[string]map[string]*GkillNotificator{}
	}
	if _, exist := g.gkillNotificators[userID]; !exist {
		g.gkillNotificators[userID] = map[string]*GkillNotificator{}
	}
	g.gkillNotificators[userID][device] = notificator
	return notificator
}

// lookupNotificator は構築済みNotificatorがあれば返す。
func (g *GkillDAOManager) lookupNotificator(userID string, device string) (*GkillNotificator, bool) {
	g.stateMutex.Lock()
	defer g.stateMutex.Unlock()

	if g.gkillNotificators == nil {
		return nil, false
	}
	notificatorInUser, exist := g.gkillNotificators[userID]
	if !exist {
		return nil, false
	}
	notificator, exist := notificatorInUser[device]
	return notificator, exist
}

func (g *GkillDAOManager) Close() error {
	ctx := context.Background()
	// 全Closeのエラーを漏れなく集約する。以前は集約条件が逆で、既存エラーがあるときに
	// 新しいエラーで上書きして古い方を捨て、最終 return も末尾の err しか返していなかった。
	var errs []error

	g.stopBuilding(ctx)

	if e := g.fileRepWatchCacheUpdater.Close(); e != nil {
		errs = append(errs, fmt.Errorf("error at close file rep watch cache updater: %w", e))
	}

	// マップをいったん切り離してからクローズする。
	// クローズには時間がかかるので stateMutex は保持しない
	g.stateMutex.Lock()
	gkillRepositories := g.gkillRepositories
	gkillNotificators := g.gkillNotificators
	pluginManagers := g.pluginManagers
	g.gkillRepositories = nil
	g.gkillNotificators = nil
	g.pluginManagers = nil
	g.initializingMutex = nil
	g.stateMutex.Unlock()

	for userID, repInDevices := range gkillRepositories {
		for repName, repInDevice := range repInDevices {
			if err := repInDevice.Close(ctx); err != nil {
				errs = append(errs, fmt.Errorf("error at close repository user id = %s rep name %s: %w", userID, repName, err))
			}
		}
	}

	for userID, notificatorInDevices := range gkillNotificators {
		for _, notificator := range notificatorInDevices {
			if err := notificator.Close(ctx); err != nil {
				errs = append(errs, fmt.Errorf("error at close gkill notificator user id = %s: %w", userID, err))
			}
		}
	}

	for userID, pm := range pluginManagers {
		if e := pm.CloseAll(ctx); e != nil {
			errs = append(errs, fmt.Errorf("error at close plugins user id = %s: %w", userID, e))
		}
	}

	if g.ConfigDAOs != nil {
		// 途中で失敗しても残りの Config DAO を閉じ切る（早期returnでハンドルをリークしない）。
		configClosers := []struct {
			name  string
			close func(context.Context) error
		}{
			{"AccountDAO", g.ConfigDAOs.AccountDAO.Close},
			{"LoginSessionDAO", g.ConfigDAOs.LoginSessionDAO.Close},
			{"FileUploadHistoryDAO", g.ConfigDAOs.FileUploadHistoryDAO.Close},
			{"ShareKyouInfoDAO", g.ConfigDAOs.ShareKyouInfoDAO.Close},
			{"ServerConfigDAO", g.ConfigDAOs.ServerConfigDAO.Close},
			{"ApplicationConfigDAO", g.ConfigDAOs.ApplicationConfigDAO.Close},
			{"RepositoryDAO", g.ConfigDAOs.RepositoryDAO.Close},
		}
		for _, c := range configClosers {
			if err := c.close(ctx); err != nil {
				errs = append(errs, fmt.Errorf("error at close %s: %w", c.name, err))
			}
		}
		g.ConfigDAOs.AccountDAO = nil
		g.ConfigDAOs.LoginSessionDAO = nil
		g.ConfigDAOs.FileUploadHistoryDAO = nil
		g.ConfigDAOs.ShareKyouInfoDAO = nil
		g.ConfigDAOs.ServerConfigDAO = nil
		g.ConfigDAOs.ApplicationConfigDAO = nil
		g.ConfigDAOs.RepositoryDAO = nil
	}

	g.ConfigDAOs = nil
	g.router = nil

	return errors.Join(errs...)
}

// SetSkipIDF はキャッシュ更新の一時停止/再開を切り替える。
// APIは従来のboolのままだが、内部は参照カウンタなので重なる呼び出しに耐える。
//   - true  : カウントをインクリメント(Pause)
//   - false : カウントをデクリメント(Resume)。既に0以下なら二重Resumeとみなし何もしない(負数にしない)
//
// カウントが0へ戻ったResume時には、一時停止中に無視したファイル変更を取りこぼさないよう
// 更新スキャンを1回だけキックする(catch-up)。
func (g *GkillDAOManager) SetSkipIDF(skip bool) {
	if skip {
		g.skipUpdateCache.Add(1)
		return
	}

	for {
		cur := g.skipUpdateCache.Load()
		if cur <= 0 {
			// 対応するPauseが無いResume。負数にせず無視する。
			return
		}
		if g.skipUpdateCache.CompareAndSwap(cur, cur-1) {
			if cur-1 == 0 && g.fileRepWatchCacheUpdater != nil {
				g.fileRepWatchCacheUpdater.KickAllPendingUpdates()
			}
			return
		}
	}
}

// CloseUserRepositories は利用者の DB を閉じる。開いていなければ何もせず false を返す。
//
// **閉じ終えるまで initializingMutex を持ち、同じ利用者の組み立て（GetRepositories）を待たせる。** メモリ上のキャッシュ DB は
// 利用者の ID で名前が決まり、プロセスの中で共有されるので、閉じている途中に組み立て直すと、閉じる側が、新しく組み立てた側の表を消す。
// ロックを取る順番は GetRepositories と同じ（initializingMutex → stateMutex）。
//
// 通知も一緒に閉じる。残すと、閉じた DB を使い続け、時刻を過ぎても送られず、通知を足す操作もエラーになる。
// 次の GetRepositories が、開き直した DB で作り直す（30分前までの、まだ送っていない通知も読み直す）。
func (g *GkillDAOManager) CloseUserRepositories(userID string, device string) (bool, error) {
	ctx := context.TODO()

	initializingMutex, _, exist := g.lookupRepositories(userID, device)
	if !exist {
		return false, nil
	}
	initializingMutex.Lock()
	defer initializingMutex.Unlock()

	// 待っている間に、ほかの要求が閉じていることがある
	g.stateMutex.Lock()
	repsInDevices, exist := g.gkillRepositories[userID]
	var repositories *reps.GkillRepositories
	var notificator *GkillNotificator
	if exist {
		repositories, exist = repsInDevices[device]
	}
	// Close が始まっていたら、マップから外さずに任せる
	exist = exist && !g.isClosed
	if exist {
		// Close は、マップから外した DB を知らないので、閉じ終えるのを待ってもらう
		g.building.Add(1)
		defer g.building.Done()
		// 以降のクローズ処理中に他のリクエストが同じRepを使い始めないよう、先にマップから外す
		delete(g.gkillRepositories[userID], device)
		if len(g.gkillRepositories[userID]) == 0 {
			delete(g.gkillRepositories, userID)
		}
		notificator = g.gkillNotificators[userID][device]
		delete(g.gkillNotificators[userID], device)
	}
	g.stateMutex.Unlock()

	if !exist {
		return false, nil
	}

	// **マップから外した後はエラーで戻らない。** 戻ると rep は開いたまま・監視も付いたまま、
	// 誰からも参照されずに残る（次のリクエストは新しい rep を組み立てるので気づけない）。
	//
	// 監視は構築中に登録したパスの記録（registerWatchFileRep）で外す。以前は Reps を UnWrap して
	// leaf ごとに GetPath(ctx, "") を呼び直していたが、キャッシュONの MiReKyou は UnWrap が
	// 集約を包むキャッシュrep自身を返し（ADR-0210 の例外。両辺が同じ名前で自己一貫している）、
	// その GetPath("") は ID 検索になって必ず失敗した。キャッシュONが本番のデフォルトなので、
	// reload_repositories と close_database 付きのログアウトが毎回ここで止まっていた。
	g.unregisterWatchFileReps(ctx, repositories, userID)

	// 通知は DB より先に閉じる。定期更新が抜けるのを待つので、stateMutex を放してから閉じる
	if notificator != nil {
		if err := notificator.Close(ctx); err != nil {
			slog.Log(ctx, gkill_log.Warn, "error at close notificator", "error", fmt.Sprintf("%q", err))
		}
	}

	// 全Repを閉じる
	if err := repositories.Close(ctx); err != nil {
		err = fmt.Errorf("error at close repositories: %w", err)
		slog.Log(ctx, gkill_log.Warn, "error at close repositories", "error", fmt.Sprintf("%q", err))
	}
	return true, nil
}

// registerWatchFileRep はファイル監視に登録し、登録したパスをその GkillRepositories の分として記録する。
//
// 監視を外す側は、rep からパスを求め直さず、この記録だけを使うこと（unregisterWatchFileReps）。
// 求め直すと「登録したパス」と「外すパス」が別の経路で決まり、ずれたときに外し漏れる。
// 外し漏れた監視は閉じた rep のキャッシュ更新を指したまま残り、登録は「同じファイル・同じ利用者」で
// 重複を無視するので、組み直した rep はファイルの変更でキャッシュが更新されなくなる（エラーも出ない）。
func (g *GkillDAOManager) registerWatchFileRep(repositories *reps.GkillRepositories, cacheUpdater rep_cache_updater.CacheUpdatable, filename string, ignoreFileNamePrefixes []string, userID string) error {
	err := g.fileRepWatchCacheUpdater.RegisterWatchFileRep(cacheUpdater, filename, ignoreFileNamePrefixes, userID)
	if err != nil {
		return err
	}
	g.watchedRepFilesMutex.Lock()
	defer g.watchedRepFilesMutex.Unlock()
	if g.watchedRepFiles == nil {
		g.watchedRepFiles = map[*reps.GkillRepositories][]string{}
	}
	g.watchedRepFiles[repositories] = append(g.watchedRepFiles[repositories], filename)
	return nil
}

// unregisterWatchFileReps は registerWatchFileRep で記録したパスの監視を全部外し、記録を捨てる。
// 外せなかったものは警告に残して続ける（rep を閉じる処理を止めない）。
func (g *GkillDAOManager) unregisterWatchFileReps(ctx context.Context, repositories *reps.GkillRepositories, userID string) {
	g.watchedRepFilesMutex.Lock()
	filenames := g.watchedRepFiles[repositories]
	delete(g.watchedRepFiles, repositories)
	g.watchedRepFilesMutex.Unlock()

	for _, filename := range filenames {
		err := g.fileRepWatchCacheUpdater.RemoveWatchFileRep(filename, userID)
		if err != nil {
			err = fmt.Errorf("error at remove watch file rep. filename = %s userID = %s: %w", filename, userID, err)
			slog.Log(ctx, gkill_log.Warn, "error at remove watch file rep", "user_id", fmt.Sprintf("%q", userID), "error", fmt.Sprintf("%q", err))
		}
	}
}
