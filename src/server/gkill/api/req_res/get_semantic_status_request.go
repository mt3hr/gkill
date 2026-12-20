package req_res

type GetSemanticStatusRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`
}
