package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/message"

type BuildSemanticClustersResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// IsBuilt が false なら、作り直す必要が無かった（か、記録が少なすぎる）
	IsBuilt bool `json:"is_built"`

	// ClusterCount は概念の数（広い概念も含む）、TopCount はそのうちいちばん上の数
	ClusterCount int `json:"cluster_count"`

	TopCount int `json:"top_count"`

	// TextCount と ImageCount は、分けた文と画像の数
	TextCount int `json:"text_count"`

	ImageCount int `json:"image_count"`
}
