package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

type GetGPSLogResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	GPSLogs []reps.GPSLog `json:"gps_logs"`

	// MatchedRanges は、続けて検索条件に合った時刻の範囲（古い順）。地図の線は、1つの範囲の中だけをつなぐ。
	// リクエストに FindQuery があるときだけ返る（合う点が無ければ空の配列）。間引く前の点から作る。
	MatchedRanges []reps.GPSLogRange `json:"matched_ranges,omitzero"`
}
