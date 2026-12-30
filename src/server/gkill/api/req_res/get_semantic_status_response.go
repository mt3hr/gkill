package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// SemanticWork は、意味検索用のデータを作る仕事の進み具合。
type SemanticWork struct {
	// Kind は text（記録の文）・plugin（プラグインの記録の本文）・document（ファイルの中の文）・image（画像と動画）・audio（録音）
	Kind string `json:"kind"`

	// RemainingCount は残りの数（前に数えたときの数から、終わった数を引いたもの）
	RemainingCount int `json:"remaining_count"`

	// TotalCount は、作り終えたものも含めた全部の数。0 なら、まだ数えていない
	TotalCount int `json:"total_count"`

	// IsCounting は、今ちょうど数え直しているところか。数え終わるまで、ほかの値は前に数えたときのもの
	IsCounting bool `json:"is_counting"`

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

type GetSemanticStatusResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	IsEnabled bool `json:"is_enabled"`

	// ModelVersion と ImageModelVersion は入っているモデルのバージョン。無ければ空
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

	CacheBytes int64 `json:"cache_bytes"`

	// RunState は、データを今作っているか（idle・running・stopping）。始め方（画面・毎日のタスク・手動）は問わない
	RunState string `json:"run_state"`

	// CanStart は、今 start_semantic_cache で作り始められるか（ほかの利用者の分を作っているかは見ない）
	CanStart bool `json:"can_start"`

	// IsLastRunFailed は、画面から始めた前回の作成が途中で失敗したか
	IsLastRunFailed bool `json:"is_last_run_failed"`
}
