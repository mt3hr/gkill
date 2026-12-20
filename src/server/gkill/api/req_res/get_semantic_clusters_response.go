package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// SemanticClusterSample は概念に属する記録の例。
type SemanticClusterSample struct {
	ID string `json:"id"`

	DataType string `json:"data_type"`

	RelatedTime time.Time `json:"related_time"`

	// Text は近さを比べた文（長ければ途中まで）。画像には無い
	Text string `json:"text,omitempty"`

	// Field と Locator は、Text が記録のどこの文か（ファイルなら場所も）
	Field string `json:"field,omitempty"`

	Locator string `json:"locator,omitempty"`

	// FileName は、記録がファイルのときの名前。FileURL は、要求の WithFileURL が true のときだけ載る
	FileName string `json:"file_name,omitempty"`

	FileURL string `json:"file_url,omitempty"`

	// SameTextCount は、同じ文（同じ画像）の記録の数。2以上のときだけ載る
	SameTextCount int `json:"same_text_count,omitempty"`

	CenterDistance float64 `json:"center_distance"`
}

// SemanticClusterRelation は、RelatedTo の概念との関わり。根拠ごとに分けてあり、時間が近いことは関係があることの証明ではない。
type SemanticClusterRelation struct {
	// SemanticSimilarity は意味の近さ。比べるためのデータが無ければ載らない
	SemanticSimilarity *float64 `json:"semantic_similarity,omitempty"`

	// IsSimilarityFromSamples は、文の概念と画像の概念を、代表の文を画像のモデルで計算して比べたか（文どうしの近さとは目盛りが違う）
	IsSimilarityFromSamples bool `json:"similarity_from_samples,omitempty"`

	// SharedRecords は両方に属する記録の数（同じ記録の文と画像など）
	SharedRecords int `json:"shared_records"`

	// NearbyRecords は、もう一方の概念の記録の前後1時間にある記録の数、NearbyDays はその日数
	NearbyRecords int `json:"nearby_records"`

	NearbyDays int `json:"nearby_days"`

	// NearbyLift は、近くにある割合が、ほかの記録と比べて何倍か。1 なら偶然と同じ
	NearbyLift *float64 `json:"nearby_lift,omitempty"`
}

// SemanticCluster は1つの概念。Terms から後ろは、要求の Detail が true のときだけ載る。
type SemanticCluster struct {
	// ID は作り直しても変わらない（中身が大きく変わった概念には、別の ID が付く）
	ID string `json:"id"`

	// Name は概念の名前。付けられる名前が無ければ空
	Name string `json:"name"`

	ParentID string `json:"parent_id,omitempty"`

	// Path は、いちばん上の概念から親までの名前
	Path []string `json:"path,omitempty"`

	RecordCount int `json:"record_count"`

	// ChildCount はすぐ下の概念の数、Children はその中身（要求の Depth が 1 以上のときだけ）
	ChildCount int `json:"child_count,omitempty"`

	Children []SemanticCluster `json:"children,omitempty"`

	// Terms は、この概念の記録に多く、ほかには少ない語
	Terms []string `json:"terms,omitempty"`

	Tags []string `json:"tags,omitempty"`

	// DistinctCount は違う文（違う画像）の数。RecordCount よりずっと少なければ、同じ内容のくり返し
	DistinctCount int `json:"distinct_count,omitempty"`

	// ImageRecordCount は、画像・動画・録音でこの概念に入った記録の数
	ImageRecordCount int `json:"image_record_count,omitempty"`

	FirstTime *time.Time `json:"first_time,omitempty"`

	LastTime *time.Time `json:"last_time,omitempty"`

	// MainFrom と MainTo は、両端の1割ずつを除いた、主な期間
	MainFrom *time.Time `json:"main_from,omitempty"`

	MainTo *time.Time `json:"main_to,omitempty"`

	// Lift は、期間の条件を外したときと比べて、何倍の割合で出てくるか（sort が distinctive のときだけ）
	Lift *float64 `json:"lift,omitempty"`

	Relation *SemanticClusterRelation `json:"relation,omitempty"`

	Representatives []SemanticClusterSample `json:"representatives,omitempty"`

	Peripherals []SemanticClusterSample `json:"peripherals,omitempty"`
}

type GetSemanticClustersResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// Status は ok / disabled / model_unavailable / clusters_not_built / cluster_not_found / no_cluster_member
	Status string `json:"status"`

	Generation string `json:"generation,omitempty"`

	BuiltAt *time.Time `json:"built_at,omitempty"`

	// TotalClusters は、絞り込んだ後の概念の数（Offset と Limit で切る前）
	TotalClusters int `json:"total_clusters"`

	Clusters []SemanticCluster `json:"clusters"`

	// Unassigned は、どの概念からも遠い記録のまとまり
	Unassigned *SemanticCluster `json:"unassigned,omitempty"`

	// Replaced は、指定された ID のうち今は無いもの → 中身の多くが移った先の概念の ID（散らばって無くなったなら空）
	Replaced map[string][]string `json:"replaced,omitempty"`

	// CandidateRecords は条件に合う記録の数、AssignedRecords は概念か未分類に入ったもの、PendingRecords はデータが未作成のもの
	CandidateRecords int `json:"candidate_records"`

	AssignedRecords int `json:"assigned_records"`

	PendingRecords int `json:"pending_records"`

	// AddedRecords は、分類を作った後に足された記録の数
	AddedRecords int `json:"added_records"`
}
