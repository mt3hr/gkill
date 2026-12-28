package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/find"

type GetSemanticPendingFilesRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// Kind は document（文として読むファイル）か image（画像と動画）か audio（録音）
	Kind string `json:"kind"`

	// RecentDays が 1 以上なら、その日数より新しい記録だけ
	RecentDays int `json:"recent_days"`

	// RetryFailed は、前に開けなかったファイルも含める
	RetryFailed bool `json:"retry_failed"`

	// Query は対象の記録の検索条件。null なら全部の記録
	Query *find.FindQuery `json:"query"`

	// Limit は返す数の上限。0 以下ならデフォルト値
	Limit int `json:"limit"`

	// CountOnly なら、数えるだけでファイルは返さない
	CountOnly bool `json:"count_only"`
}
