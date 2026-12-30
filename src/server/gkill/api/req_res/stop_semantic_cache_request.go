package req_res

type StopSemanticCacheRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`
}
