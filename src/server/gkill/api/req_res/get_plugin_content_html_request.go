package req_res

type GetPluginContentHTMLRequest struct {
	SessionID  string `json:"session_id"`
	LocaleName string `json:"locale_name"`
	// RepName はKyouのrep_name。フロントはKyou.rep_nameをそのまま渡す。
	RepName string `json:"rep_name"`
	KyouID  string `json:"kyou_id"`
	// NoCache なら、画面用に覚えてある本文を使わず、受け取った本文も覚えない。
	// 意味検索用のデータを作るとき（generate_semantic_cache）に使う
	NoCache bool `json:"no_cache"`
}
