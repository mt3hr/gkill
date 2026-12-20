package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// SemanticWork は、意味検索用のデータを作る仕事の進み具合。
type SemanticWork struct {
	// Kind は text（記録の文）・document（ファイルの中の文）・image（画像と動画）
	Kind string `json:"kind"`

	// RemainingCount は残りの数（前に数えたときの数から、終わった数を引いたもの）
	RemainingCount int `json:"remaining_count"`

	CountedAt time.Time `json:"counted_at"`

	IsRunning bool `json:"is_running"`

	// RemainingSeconds は残り時間の見積もり。分からなければ 0
	RemainingSeconds int64 `json:"remaining_seconds"`
}

// SemanticFailedFile は中身を調べられなかったファイル。
type SemanticFailedFile struct {
	ID string `json:"id"`

	Status string `json:"status"`
}

// SemanticClusterStatus は今の概念の分類。
type SemanticClusterStatus struct {
	Generation string `json:"generation"`

	BuiltAt time.Time `json:"built_at"`

	// ClusterCount は概念の数（広い概念も含む）、TopCount はそのうちいちばん上の数
	ClusterCount int `json:"cluster_count"`

	TopCount int `json:"top_count"`
}

type GetSemanticStatusResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	IsEnabled bool `json:"is_enabled"`

	// ModelVersion と ImageModelVersion は入っているモデルの版。無ければ空
	ModelVersion string `json:"model_version"`

	ImageModelVersion string `json:"image_model_version"`

	// PreparedTexts と PreparedImages は、探せる違う文・違う画像の数
	PreparedTexts int `json:"prepared_texts"`

	PreparedImages int `json:"prepared_images"`

	// Files は、調べたファイルの数（状態 → 数）
	Files map[string]int `json:"files"`

	// FailedFiles は調べられなかったファイルの記録の ID（上限あり。総数は Files から分かる）
	FailedFiles []SemanticFailedFile `json:"failed_files"`

	Works []SemanticWork `json:"works"`

	// Clusters は今の概念の分類。まだ作っていなければ null
	Clusters *SemanticClusterStatus `json:"clusters"`

	CacheBytes int64 `json:"cache_bytes"`
}
