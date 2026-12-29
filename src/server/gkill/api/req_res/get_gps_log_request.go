package req_res

import "time"

type GetGPSLogRequest struct {
	SessionID string `json:"session_id"`

	StartDate time.Time `json:"start_date"`

	EndDate time.Time `json:"end_date"`

	// IsAllPeriod が true なら StartDate / EndDate を見ずに、位置情報の全期間を返す。
	IsAllPeriod bool `json:"is_all_period"`

	// MaxPoints は返す点の数の上限。超えるときは近い点どうしを省いて収める（最初と最後の点は必ず残す）。
	// 0（省略）なら減らさない。
	MaxPoints int `json:"max_points"`

	LocaleName string `json:"locale_name"`
}
