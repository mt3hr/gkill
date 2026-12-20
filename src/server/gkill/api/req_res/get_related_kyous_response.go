package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// RelatedKyou は、元の記録と関わりのある記録。
type RelatedKyou struct {
	ID string `json:"id"`

	DataType string `json:"data_type"`

	RelatedTime time.Time `json:"related_time"`

	// Relation は関わり方。explicit では repost_of / reposted_by / timeis（その時刻に打刻していたもの）
	Relation string `json:"relation,omitempty"`

	// SecondsApart は元の記録との時刻の差（後なら正）
	SecondsApart *int64 `json:"seconds_apart,omitempty"`

	// SemanticScore は意味の近さ。SemanticTarget は比べたもの（text / file / image）
	SemanticScore *float64 `json:"semantic_score,omitempty"`

	SemanticTarget string `json:"semantic_target,omitempty"`

	// SameTextCount は、同じ文（同じ画像）の記録の数。2以上のときだけ載る
	SameTextCount int `json:"same_text_count,omitempty"`

	// Text は中身の分かる文（長ければ途中まで）
	Text string `json:"text,omitempty"`

	Locator string `json:"locator,omitempty"`
}

// RelatedKyouGroup は、1つの関わり方で見つかった記録。
type RelatedKyouGroup struct {
	// TotalCount は見つかった数（Kyous に入りきらなかった分も含む）
	TotalCount int `json:"total_count"`

	Kyous []RelatedKyou `json:"kyous"`
}

// RelatedSemanticCluster は、元の記録の属する概念。
type RelatedSemanticCluster struct {
	ID string `json:"id"`

	ParentID string `json:"parent_id,omitempty"`

	Name string `json:"name"`

	// Path は、いちばん上の概念から親までの名前
	Path []string `json:"path,omitempty"`

	CenterDistance float64 `json:"center_distance"`

	IsUnassigned bool `json:"is_unassigned,omitempty"`
}

type GetRelatedKyousResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// Kyou は元の記録
	Kyou *RelatedKyou `json:"kyou"`

	// 関わり方の強さは Explicit（記録どうしの明らかなつながり）だけが事実で、ほかは手がかり。
	// 同じ記録が、いくつもの関わり方に入ることがある
	Explicit RelatedKyouGroup `json:"explicit"`

	// NearbyInTime は前後の時刻にある記録（近い順）
	NearbyInTime RelatedKyouGroup `json:"nearby_in_time"`

	// NearbyInPlace は近い場所にいた時刻の記録（元の記録の時刻に近い順。NearbyInTime にあるものは除く）
	NearbyInPlace RelatedKyouGroup `json:"nearby_in_place"`

	// HasPosition は、元の記録の時刻の位置の記録があったか
	HasPosition bool `json:"has_position"`

	// SimilarInMeaning は意味の近い記録（文どうし・画像どうし）
	SimilarInMeaning RelatedKyouGroup `json:"similar_in_meaning"`

	// SemanticStatus は意味の近さを比べられたか（semantic_search.Status）
	SemanticStatus string `json:"semantic_status"`

	// Clusters は元の記録の属する概念。gkill_get_semantic_clusters や query.semantic_cluster_ids に使える
	Clusters []RelatedSemanticCluster `json:"clusters"`
}
