package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

type GetSharedKyousResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	Title string `json:"title"`

	ViewType string `json:"view_type"`

	Kyous []reps.Kyou `json:"kyous"`

	Kmemos []reps.Kmemo `json:"kmemos"`

	KCs []reps.KC `json:"kcs"`

	TimeIss []reps.TimeIs `json:"timeiss"`

	Mis []reps.Mi `json:"mis"`

	Nlogs []reps.Nlog `json:"nlogs"`

	Lantanas []reps.Lantana `json:"lantanas"`

	URLogs []reps.URLog `json:"urlogs"`

	IDFKyous []reps.IDFKyou `json:"idf_kyous"`

	ReKyous []reps.ReKyou `json:"rekyous"`

	// 参照先の記録は、それ自体が共有の条件に合うときだけ Kyous に入る（合わない記録の中身は渡さない）
	MiReKyous []reps.MiReKyou `json:"mirekyous"`

	GitCommitLogs []reps.GitCommitLog `json:"git_commit_logs"`

	GPSLogs []reps.GPSLog `json:"gps_logs"`

	// 続けて検索条件に合った時刻の範囲（古い順）。地図の線は、1つの範囲の中だけをつなぐ
	MatchedGPSRanges []reps.GPSLogRange `json:"matched_gps_ranges"`

	AttachedTags []reps.Tag `json:"attached_tags"`

	AttachedTexts []reps.Text `json:"attached_texts"`

	AttachedTimeIss []reps.TimeIs `json:"attached_timeiss"`

	AttachedTimeIsKyous []reps.Kyou `json:"attached_timeis_kyous"`
}
