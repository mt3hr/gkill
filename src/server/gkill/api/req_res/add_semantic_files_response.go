package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/message"

type AddSemanticFilesResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	// MissingKeys は、渡された場所のうち、ベクトルがまだ無いものの見分け。計算して add_semantic_vectors で送る
	MissingKeys []string `json:"missing_keys"`
}
