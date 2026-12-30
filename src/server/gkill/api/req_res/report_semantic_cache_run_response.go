package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

type ReportSemanticCacheRunResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// IsStopRequested なら、作るのをやめる
	IsStopRequested bool `json:"is_stop_requested"`

	// IsAnotherRunActive なら、同じ利用者の分をほかで作っているので、始めない
	IsAnotherRunActive bool `json:"is_another_run_active"`
}
