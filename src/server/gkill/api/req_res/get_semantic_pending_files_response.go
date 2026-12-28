package req_res

import (
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/message"
)

// SemanticPendingFile は、意味検索のために中身を調べる必要のあるファイル。
type SemanticPendingFile struct {
	ID string `json:"id"`

	// Path はファイルの場所。同じ PC から直接来た要求にだけ返す
	Path string `json:"path"`

	Size int64 `json:"size"`

	ModTime time.Time `json:"mod_time"`
}

type GetSemanticPendingFilesResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// Files は新しい記録のものから並ぶ
	Files []SemanticPendingFile `json:"files"`

	// TotalCount は調べる必要のあるファイルの総数（Files に入りきらなかった分も含む）
	TotalCount int `json:"total_count"`

	// AllCount は、調べ終えたものも含めた数
	AllCount int `json:"all_count"`

	// ImageModelVersion は入っている画像用のモデルのバージョン。無ければ空で、画像は調べない
	ImageModelVersion string `json:"image_model_version"`
}
