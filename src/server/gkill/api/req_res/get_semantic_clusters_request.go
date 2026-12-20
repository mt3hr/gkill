package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/find"

type GetSemanticClustersRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// Query は対象の記録の検索条件。null なら全部の記録。件数・語・例は、これに合う記録だけから作る
	Query *find.FindQuery `json:"query"`

	// ParentID は、この概念の中の概念だけを返す
	ParentID string `json:"parent_id"`

	// ClusterIDs は、この概念だけを返す
	ClusterIDs []string `json:"cluster_ids"`

	// Flat は、階層にせず、いちばん細かい概念の全部を並べる
	Flat bool `json:"flat"`

	// Depth は、返す概念の中の概念を何階層まで children に付けるか。0 なら付けない
	Depth int `json:"depth"`

	// Detail は、特徴語・タグ・期間・例なども返す。false なら名前と件数だけ
	Detail bool `json:"detail"`

	// Sort は semantic_search.ClusterSorts のどれか。既定は count_desc
	Sort string `json:"sort"`

	// RelatedTo は、この概念との関わりを relation に載せる
	RelatedTo string `json:"related_to"`

	// Contains は、名前か特徴語かタグにこの文字を含む概念を、どの階層からでも探す
	Contains string `json:"contains"`

	Offset int `json:"offset"`

	// Limit は返す概念の数。0 以下なら既定値
	Limit int `json:"limit"`

	// Terms・Representatives・Peripherals は、概念1つについて返す数。null なら既定値（Detail のときだけ 0 より大きい）
	Terms *int `json:"terms"`

	Representatives *int `json:"representatives"`

	// Peripherals は、その概念の中では中心から遠い記録の例の数
	Peripherals *int `json:"peripherals"`

	// WithFileURL は、ファイルの記録の例に file_url を載せる（画面が見本の画像を出すため）
	WithFileURL bool `json:"with_file_url"`
}
