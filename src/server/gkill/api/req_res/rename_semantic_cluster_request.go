package req_res

type RenameSemanticClusterRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	ID string `json:"id"`

	// Name は付ける名前。空なら、付けた名前を外して自動の名前に戻す
	Name string `json:"name"`
}
