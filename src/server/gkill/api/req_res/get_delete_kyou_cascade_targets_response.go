package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// GetDeleteKyouCascadeTargetsResponse は、いっしょに消えるものの一覧です。
type GetDeleteKyouCascadeTargetsResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// Targets は削除しようとしている記録以外で、いっしょに消えるものです。無ければ空です。
	Targets []*DeleteTargetRecord `json:"targets"`
}

// DeleteTargetRecord はいっしょに消えるものの1件です。DataType はエンティティ名（tag / text / notification / rekyou / mirekyou）です。
type DeleteTargetRecord struct {
	ID string `json:"id"`

	DataType string `json:"data_type"`

	// Label は利用者に見せる中身です（タグ名・テキストの本文・通知の本文・リポストタスクのボード名）。リポストでは空です。
	Label string `json:"label"`
}
