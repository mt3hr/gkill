package req_res

import (
	"encoding/json"
	"time"
)

type GetGPSLogRequest struct {
	SessionID string `json:"session_id"`

	StartDate time.Time `json:"start_date"`

	EndDate time.Time `json:"end_date"`

	// IsAllPeriod が true なら StartDate / EndDate を見ずに、位置情報の全期間を返す。
	IsAllPeriod bool `json:"is_all_period"`

	// MaxPoints は返す点の数の上限。超えるときは近い点どうしを省いて収める（最初と最後の点は必ず残す）。
	// 0（省略）なら減らさない。
	MaxPoints int `json:"max_points"`

	// FindQuery は、点を絞る検索条件（画面の列の条件そのまま）。省略か null なら絞らない。
	// 画面の条件は、語が keywords にだけ入っているので、find.ParseClientFindQueryJSON で読む。
	// 条件の期間は書き換えず、読む日や月は StartDate / EndDate で渡すこと（find_filter_position.go の NewPositionFilter）。
	FindQuery json.RawMessage `json:"find_query,omitempty"`

	// IgnoresCalendar が true なら、FindQuery の期間だけを見ない（期間の外の日を地図で選んだとき）。
	IgnoresCalendar bool `json:"ignores_calendar"`

	LocaleName string `json:"locale_name"`
}
