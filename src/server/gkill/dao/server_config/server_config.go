// Package server_config はサーバ設定のDAO。
package server_config

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/dao/account"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

// 待受のデフォルト値。初回起動ブロック（gkill_server_api.go）と DAO のデフォルトマップ
// （server_config_dao_sqlite3_impl.go の serverConfigDefaultValue）が両方ここを引く。
//
// デフォルトはループバック限定にする。人生記録を保存するアプリなので、何も知らない利用者が
// 起動しただけで LAN の第三者から届く状態にしない。他の端末から使うときは
// サーバ設定画面でアドレスと「ローカルアクセスのみ許可」を明示的に開く。
// 2026-09-14 まで初回起動ブロックは ":9999"（全インターフェース）+ IsLocalOnlyAccess=false を
// リテラルで書いており、DAO 側のデフォルト（IsLocalOnlyAccess=true）と食い違っていた。
// デフォルトを2箇所に書くとこうなるので、ここ以外にデフォルト値を書かないこと。
const (
	// DefaultListenAddress は待受アドレスのデフォルト。ホスト部を空（":9999"）にすると全インターフェースで待つ。
	DefaultListenAddress = "127.0.0.1:9999"
	// DefaultIsLocalOnlyAccess は「ローカルアクセスのみ許可」のデフォルト。
	// 待受をループバックに限定していても、--address で bind を広げたときの2枚目の防御線になる。
	DefaultIsLocalOnlyAccess = true
)

type ServerConfig struct {
	EnableThisDevice bool `json:"enable_this_device"`

	Device string `json:"device"`

	IsLocalOnlyAccess bool `json:"is_local_only_access"`

	Address string `json:"address"`

	EnableTLS bool `json:"enable_tls"`

	TLSCertFile string `json:"tls_cert_file"`

	TLSKeyFile string `json:"tls_key_file"`

	OpenDirectoryCommand string `json:"open_directory_command"`

	OpenFileCommand string `json:"open_file_command"`

	URLogTimeout time.Duration `json:"urlog_timeout"`

	URLogUserAgent string `json:"urlog_useragent"`

	UploadSizeLimitMonth int `json:"upload_size_limit_month"`

	UserDataDirectory string `json:"user_data_directory"`

	GkillNotificationPublicKey string `json:"gkill_notification_public_key"`

	GkillNotificationPrivateKey string `json:"gkill_notification_private_key"`

	UseGkillNotification bool `json:"use_gkill_notification"`

	GoogleMapAPIKey string `json:"google_map_api_key"`

	LanHostname string `json:"lan_hostname"`

	GlobalHostname string `json:"global_hostname"`

	// DisableSemantic は意味検索（文・画像・ファイルの中身）を使わない。
	// 「使う」ではなく「使わない」で持つのは、この項目を知らない既存の DB・古い画面からの保存・
	// 初回起動のどれでも、値が無ければ false（使う）になるようにするため。
	// 起動オプション --disable_semantic があれば、この値に関わらず使わない（semantic_search.IsEnabled）。
	DisableSemantic bool `json:"disable_semantic"`

	// IsSemanticDisabledByOption は、起動オプション --disable_semantic で無効になっているか。
	// 設定画面へ返すだけで、保存しない（/api/get_server_configs が入れる）。
	IsSemanticDisabledByOption bool `json:"is_semantic_disabled_by_option"`

	// IsFTSCacheInMemory は、ワード検索の索引（FTS5）をメモリに置くか。false ならキャッシュの保存先
	// （caches/word_search_fts/<利用者>）のファイルに置く。項目が無い DB では true（デフォルト）。
	// プロセスで最初に読んだ値だけを使うので、変更はサーバの再起動後に反映する（reps.SetWordSearchFTSInMemory。ADR-0231）。
	IsFTSCacheInMemory bool `json:"is_fts_cache_in_memory"`

	// FetchURLogFavicon は、ブックマークのアイコンを外部の favicon サービス（ホスト名を送る）から取るか。
	// false なら取らない（ページ本文からの題名・説明・画像の取得は別で、これでは止めない）。項目が無い DB では true。
	FetchURLogFavicon bool `json:"fetch_urlog_favicon"`

	Repositories []*user_config.Repository `json:"repositories"`

	Accounts []*account.Account `json:"accounts"`
}
