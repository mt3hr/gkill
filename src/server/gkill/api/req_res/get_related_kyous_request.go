package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/find"

type GetRelatedKyousRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// ID は元の記録
	ID string `json:"id"`

	// Query は返す記録の検索条件。null なら全部の記録
	Query *find.FindQuery `json:"query"`

	// WindowMinutes は「時間が近い」とみなす前後の分数。null ならデフォルト値
	WindowMinutes *int `json:"window_minutes"`

	// RadiusMeters は「場所が近い」とみなす半径。null ならデフォルト値、0 なら場所では探さない
	RadiusMeters *float64 `json:"radius_meters"`

	// LocationDays は、場所で探す前後の日数。null ならデフォルト値
	LocationDays *int `json:"location_days"`

	// Limit は、関わり方ごとに返す数。0 以下ならデフォルト値
	Limit int `json:"limit"`
}
