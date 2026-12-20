package req_res

type BuildSemanticClustersRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// Force は、前に作ってからあまり変わっていなくても作り直す
	Force bool `json:"force"`
}
