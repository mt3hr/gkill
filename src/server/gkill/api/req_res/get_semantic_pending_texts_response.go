package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/message"

// SemanticPendingText は意味検索用のデータが未作成の文。
type SemanticPendingText struct {
	// Key は文から作るキー。計算した結果を add_semantic_vectors へ返すときに添える
	Key string `json:"key"`

	Text string `json:"text"`
}

type GetSemanticPendingTextsResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// Texts は新しい記録のものから並ぶ
	Texts []SemanticPendingText `json:"texts"`

	// TotalCount は未作成の文の総数（Texts に入りきらなかった分も含む）
	TotalCount int `json:"total_count"`

	// AllCount は、作り終えたものも含めた違う文の数
	AllCount int `json:"all_count"`

	RemovedCount int `json:"removed_count"`
}
