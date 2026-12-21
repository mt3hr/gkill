package req_res

// GetDeleteKyouCascadeTargetsRequest は、記録を削除するといっしょに消えるものを調べる要求です（ADR-0721）。何も消しません。
type GetDeleteKyouCascadeTargetsRequest struct {
	SessionID string `json:"session_id"`

	// TargetID は削除しようとしている記録の ID です。
	TargetID string `json:"target_id"`

	// DataType はその記録の種別です。検索結果での data_type 名（mi_create / timeis_start / mirekyou_create …）でもかまいません。
	DataType string `json:"data_type"`

	LocaleName string `json:"locale_name"`
}
