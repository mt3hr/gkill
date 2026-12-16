package req_res

// SemanticVector は1つの文のベクトル。
type SemanticVector struct {
	Key string `json:"key"`

	// Vector は float32 を並べたもの（リトルエンディアン。JSON では base64）
	Vector []byte `json:"vector"`
}

type AddSemanticVectorsRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	ModelVersion string `json:"model_version"`

	Vectors []SemanticVector `json:"vectors"`
}
