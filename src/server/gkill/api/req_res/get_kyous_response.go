package req_res

import (
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
)

// SemanticLocation は、ファイルの中の場所。
type SemanticLocation struct {
	// Locator は場所（page:3・entry:a.txt/line:12・time:12.5 など）
	Locator string `json:"locator"`

	// Text はそこに書いてある文の始めのほう。画像・動画・録音では空
	Text string `json:"text,omitempty"`
}

type GetKyousResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	Kyous []reps.Kyou `json:"kyous"`

	// SemanticPendingCount は、意味検索用のデータが未作成で、探す対象に入らなかった記録の数。意味検索でなければ 0
	SemanticPendingCount int `json:"semantic_pending_count"`

	// SemanticScores は記録の ID → 検索文との近さ（大きいほど近い）。画面が手元で近い順に並べ替えるために使う。
	// 意味検索でなければ null
	SemanticScores map[string]float64 `json:"semantic_scores"`

	// SemanticCenterDistances は記録の ID → 指定した概念の中心からの遠さ。画面が中心に近い順・遠い順に並べ替えるために使う。
	// 概念を指定していなければ null
	SemanticCenterDistances map[string]float64 `json:"semantic_center_distances"`

	// SemanticLocations は記録の ID → 検索文にいちばん近かった、ファイルの中の場所（何ページか、など）。意味検索をしていなければ null
	SemanticLocations map[string]SemanticLocation `json:"semantic_locations"`
}
