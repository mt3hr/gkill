// Package gkill_server_api はHTTPハンドラ層。1エンドポイント1ファイルのHandleXxxメソッドをGkillServerAPIに集約する。
package gkill_server_api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/semantic_search"
	"github.com/mt3hr/gkill/src/server/gkill/dao"
	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/server_config"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_log"
	"github.com/mt3hr/gkill/src/server/gkill/main/common/gkill_options"
	"github.com/mt3hr/gkill/src/server/gkill/usecase"
)

func NewGkillServerAPI() (*GkillServerAPI, error) {
	ctx := context.Background()
	gkillDAOManager, err := dao.NewGkillDAOManager()
	if err != nil {
		err = fmt.Errorf("error at create gkill dao manager: %w", err)
		return nil, err
	}

	// 初回起動の場合、Adminアカウントデータを作成する
	accounts, err := gkillDAOManager.ConfigDAOs.AccountDAO.GetAllAccounts(ctx)
	if err != nil {
		err = fmt.Errorf("error at get all account: %w", err)
		return nil, err
	}
	if len(accounts) == 0 {
		passwordResetToken := GenerateNewID()
		passwordResetTokenExpiration := time.Now().Add(account.PasswordResetTokenTTL)
		adminAccount := &account.Account{
			UserID:                       "admin",
			PasswordHash:                 nil,
			IsAdmin:                      true,
			IsEnable:                     true,
			PasswordResetToken:           &passwordResetToken,
			PasswordResetTokenExpiration: &passwordResetTokenExpiration,
			// 初回起動で作る admin には「パスワード不要」のフラグを付けない（付けるのはインストーラーの setup か管理者。ADR-0715）
			AllowPasswordlessLocalLogin: false,
		}
		_, err := gkillDAOManager.ConfigDAOs.AccountDAO.AddAccount(ctx, adminAccount)
		if err != nil {
			err = fmt.Errorf("error at add admin account: %w", err)
			return nil, err
		}
	}

	serverConfigs, err := gkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(context.Background())
	if err != nil {
		err = fmt.Errorf("error at get all server configs: %w", err)
		slog.Log(ctx, gkill_log.Warn, "error at get all server configs", "error", fmt.Sprintf("%q", err))
	}

	if len(serverConfigs) == 0 {
		// 待受はループバック限定で始める（デフォルト値の定義元は server_config の定数）。
		// LAN の他端末から使うときはサーバ設定画面でアドレスと「ローカルアクセスのみ許可」を開く。
		// 既に server_config.db がある環境（旧デフォルト ":9999" + 許可なし）はこのブロックを通らないので、
		// 既存の設定を、エラーも出さずに書き換えることはない。
		serverConfig := &server_config.ServerConfig{
			EnableThisDevice:     true,
			Device:               "gkill",
			IsLocalOnlyAccess:    server_config.DefaultIsLocalOnlyAccess,
			Address:              server_config.DefaultListenAddress,
			EnableTLS:            false,
			TLSCertFile:          gkill_options.TLSCertFileDefault,
			TLSKeyFile:           gkill_options.TLSKeyFileDefault,
			OpenDirectoryCommand: server_config.DefaultOpenDirectoryCommand(),
			OpenFileCommand:      server_config.DefaultOpenFileCommand(),
			URLogTimeout:         1 * time.Minute,
			URLogUserAgent:       "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/60.0.3112.113 Safari/537.36",
			UploadSizeLimitMonth: -1,
			UserDataDirectory:    gkill_options.DataDirectoryDefault,
			// 書き忘れると Go のゼロ値の false で保存され、記録に付けた通知が一度も送られない
			UseGkillNotification: true,
			// 同じく、書き忘れるとブックマークのアイコンを取らなくなる
			FetchURLogFavicon: true,
		}
		serverConfig.GkillNotificationPrivateKey, serverConfig.GkillNotificationPublicKey, err = webpush.GenerateVAPIDKeys()
		if err != nil {
			err = fmt.Errorf("error at generate vapid keys: %w", err)
			return nil, err
		}

		_, err = gkillDAOManager.ConfigDAOs.ServerConfigDAO.AddServerConfig(ctx, serverConfig)
		if err != nil {
			err = fmt.Errorf("error at add init data to server config db: %w", err)
			return nil, err
		}

		serverConfigs, err = gkillDAOManager.ConfigDAOs.ServerConfigDAO.GetAllServerConfigs(context.Background())
		if err != nil {
			err = fmt.Errorf("error at get all server configs: %w", err)
			slog.Log(ctx, gkill_log.Debug, "error at get all server configs", "error", fmt.Sprintf("%q", err))
			return nil, err
		}
	}

	var device *string
	for _, serverConfig := range serverConfigs {
		if serverConfig.EnableThisDevice {
			if device != nil {
				err = fmt.Errorf("invalid status. enable device count is not 1")
				return nil, err
			}
			device = &serverConfig.Device
			// サーバ設定を変えると GkillServerAPI ごと作り直されるので、ここで読めば変更も反映される
			semantic_search.SetDisabledByConfig(serverConfig.DisableSemantic)
			// ワード検索の索引の置き場所は、プロセスで最初に読んだ値だけを使う（変更は再起動後に反映。ADR-0231）
			reps.SetWordSearchFTSInMemory(serverConfig.IsFTSCacheInMemory)
		}
	}
	if device == nil {
		err = fmt.Errorf("invalid status. enable device count is not 1")
		return nil, err
	}

	applicationConfigs, err := gkillDAOManager.ConfigDAOs.ApplicationConfigDAO.GetAllApplicationConfigs(ctx)
	if err != nil {
		err = fmt.Errorf("error at get all application configs: %w", err)
		return nil, err
	}
	if len(applicationConfigs) == 0 {
		// 初めて起動したときの admin も新しいアカウントなので、集計ビューに最初の定義を入れる（handle_add_account.go と同じ）。
		// 言語はまだ分からないので、サーバの文言のデフォルト（ja）で入れる
		defaultApplicationConfig := user_config.GetDefaultApplicationConfig("admin", *device)
		if dnoteJSONData, dnoteErr := newAccountDnoteJSONData(""); dnoteErr == nil {
			defaultApplicationConfig.DnoteJSONData = dnoteJSONData
		} else {
			slog.Log(ctx, gkill_log.Warn, "error at make new account dnote json data", "error", fmt.Sprintf("%q", dnoteErr))
		}
		_, err = gkillDAOManager.ConfigDAOs.ApplicationConfigDAO.AddApplicationConfig(context.Background(), defaultApplicationConfig)
		if err != nil {
			err = fmt.Errorf("error at add application config admin: %w", err)
			return nil, err
		}
	}

	findFilter := &api.FindFilter{}
	return &GkillServerAPI{
		GkillDAOManager:  gkillDAOManager,
		FindFilter:       findFilter,
		UsecaseCtx:       usecase.NewUsecaseContext(gkillDAOManager, findFilter),
		RebootServerCh:   make(chan struct{}),
		loginRateLimiter: newLoginRateLimiter(),
		// set_new_passwordは未認証で呼び出せるので、ログインとは別枠で試行回数を絞る
		passwordResetRateLimiter:  newLoginRateLimiter(),
		localAutoLoginRateLimiter: newLocalAutoLoginRateLimiter(),
	}, nil
}

type GkillServerAPI struct {
	server *http.Server

	GkillDAOManager *dao.GkillDAOManager

	FindFilter *api.FindFilter

	UsecaseCtx *usecase.UsecaseContext

	RebootServerCh chan (struct{})

	// このプロセスが動いているデバイス名。
	//
	// 取得元の GetAllServerConfigs は SERVER_CONFIG への相関サブクエリを18本使う重いSQLで、
	// 認証付きAPI1本につき最低3回(filterLocalOnly で2回 + auth ミドルウェアで1回)、
	// /files/ の画像配信では1枚ごとに走っていた。
	//
	// 設定を更新する handle_update_server_configs は自分でサーバを止めて
	// GkillServerAPI ごと作り直す(common.go の LaunchGkillServerAPI のループ)ので、
	// この構造体に持たせたキャッシュは設定更新時に自然に捨てられる。無効化は要らない。
	deviceOnce sync.Once
	device     string
	deviceErr  error

	loginRateLimiter *loginRateLimiter

	// authSessionCacheRef は認証の結果を覚えておく場所（auth_session_cache.go）。authCache() から使う。
	authSessionCacheOnce sync.Once
	authSessionCacheRef  *authSessionCache

	// localOnlyAccess は「ローカルアクセスのみ許可」の値を覚えておく場所（local_only_access_cache.go）。
	localOnlyAccess localOnlyAccessCache

	passwordResetRateLimiter *loginRateLimiter

	// localAutoLoginRateLimiter は自動ログインの問い合わせ（/api/local_auto_login）の枠。ログインとは別にする
	localAutoLoginRateLimiter *loginRateLimiter

	// notificationTargetMutex は Web Push の送り先の登録（数える → 足す → 古い行を消す）を1件ずつ順に行わせる。
	// 並ぶと、どちらも「まだ上限に達していない」「同じ送り先はまだ無い」と読んで、上限を超えたり重複したりする
	notificationTargetMutex sync.Mutex

	// firstRegistrationTokenMutex は、初回登録の期限切れのリセットトークンの出し直しを1件ずつ順に行わせる
	// （utils.go の renewExpiredFirstRegistrationToken）。
	firstRegistrationTokenMutex sync.Mutex

	// pluginContentHTMLCacheOnce はプラグイン本文HTMLキャッシュの遅延初期化用。
	// GkillServerAPI はリテラルからも組み立てられるのでコンストラクタに頼らない。
	pluginContentHTMLCacheOnce sync.Once
	pluginContentHTMLCacheRef  *pluginContentHTMLCache

	closeOnce sync.Once
	closeErr  error
}

// pluginContentHTMLCacheOf はプラグイン本文HTMLキャッシュを返す。
func (g *GkillServerAPI) pluginContentHTMLCacheOf() *pluginContentHTMLCache {
	g.pluginContentHTMLCacheOnce.Do(func() {
		g.pluginContentHTMLCacheRef = newPluginContentHTMLCache()
	})
	return g.pluginContentHTMLCacheRef
}
