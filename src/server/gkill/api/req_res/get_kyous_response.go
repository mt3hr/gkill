package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

type GetKyousResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	Kyous []reps.Kyou `json:"kyous"`

	// SemanticPendingCount は、意味検索用のデータが未作成で、探す対象に入らなかった記録の数。意味検索でなければ 0
	SemanticPendingCount int `json:"semantic_pending_count"`
}
