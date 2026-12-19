package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/find"

type GetSemanticPendingTextsRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// ModelVersion は計算に使うモデルのバージョン。サーバに置いてあるものと違えばエラー
	ModelVersion string `json:"model_version"`

	// Query は対象の記録の検索条件。null なら全部の記録
	Query *find.FindQuery `json:"query"`

	// Limit は返す文の数の上限。0 以下ならデフォルト値
	Limit int `json:"limit"`

	// RemoveUnused は、どの記録の文でもなくなって長く経ったデータを消す。Query が null のときだけ有効
	RemoveUnused bool `json:"remove_unused"`
}
