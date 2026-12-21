// Package user_config はユーザ設定(アプリ設定・リポジトリ定義)のDAO。
package user_config

import (
	"encoding/json"
	"time"
)

type ApplicationConfig struct {
	UserID string `json:"user_id"`

	Device string `json:"device"`

	UseDarkTheme bool `json:"use_dark_theme"`

	GoogleMapAPIKey string `json:"google_map_api_key"`

	RykvImageListColumnNumber json.Number `json:"rykv_image_list_column_number"`

	RykvHotReload bool `json:"rykv_hot_reload"`

	MiDefaultBoard string `json:"mi_default_board"`

	RykvDefaultPeriod json.Number `json:"rykv_default_period"`

	MiDefaultPeriod json.Number `json:"mi_default_period"`

	IsShowShareFooter bool `json:"is_show_share_footer"`

	DefaultPage string `json:"default_page"`

	KFTLTemplate *json.RawMessage `json:"kftl_template_struct"`

	TagStruct *json.RawMessage `json:"tag_struct"`

	RepStruct *json.RawMessage `json:"rep_struct"`

	DeviceStruct *json.RawMessage `json:"device_struct"`

	RepTypeStruct *json.RawMessage `json:"rep_type_struct"`

	DnoteJSONData *json.RawMessage `json:"dnote_json_data"`

	RyuuJSONData *json.RawMessage `json:"ryuu_json_data"`

	DashboardJSONData *json.RawMessage `json:"dashboard_json_data"`

	PlayingTimeIsJSONData *json.RawMessage `json:"playing_timeis_json_data"`

	SavedFindQueryJSONData *json.RawMessage `json:"saved_find_query_json_data"`

	MiBoardStruct *json.RawMessage `json:"mi_board_struct"`

	AccountIsAdmin bool `json:"account_is_admin"`

	ShowTagsInList bool `json:"show_tags_in_list"`

	ShowTutorialOnStartup bool `json:"show_tutorial_on_startup"`

	SessionIsLocal bool `json:"session_is_local"`

	// IsSemanticSearchAvailable は意味検索のモデルが置いてあるか。応答のたびに調べて入れる（保存しない）
	IsSemanticSearchAvailable bool `json:"is_semantic_search_available"`

	// IsSimilarSearchAvailable は「似た記録」を探せるか（意味検索を使う設定で、意味検索用のデータが1件以上ある）。保存しない
	IsSimilarSearchAvailable bool `json:"is_similar_search_available"`

	// SemanticMinScore は意味検索のしきい値（近さの下限）。nil は「決めていない」で、gkill のデフォルト値を使う
	SemanticMinScore *float64 `json:"semantic_min_score"`

	// DefaultSemanticMinScore は gkill のデフォルトのしきい値。画面に見せるために応答のたびに入れる（保存しない）
	DefaultSemanticMinScore float64 `json:"default_semantic_min_score"`

	URLogBookmarkletSession string `json:"urlog_bookmarklet_session"`

	UserIsAdmin bool `json:"user_is_admin"`

	CacheClearCountLimit int64 `json:"cache_clear_count_limit"`

	GlobalIP string `json:"global_ip"`

	PrivateIP string `json:"private_ip"`

	LanHostname string `json:"lan_hostname"`

	GlobalHostname string `json:"global_hostname"`

	// ServerPortSuffix は待ち受けの ":ポート" の部分。共有リンクのアドレスを作るのに使う。
	// 待ち受けアドレス全体は、サーバ設定を見られない利用者に渡さない
	ServerPortSuffix string `json:"server_port_suffix"`

	ServerEnableTLS bool `json:"server_enable_tls"`

	Version string `json:"version"`

	BuildTime time.Time `json:"build_time"`

	CommitHash string `json:"commit_hash"`
}
