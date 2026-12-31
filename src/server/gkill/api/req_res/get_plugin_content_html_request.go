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
	// InlineAttachments なら、添付の画像を data: の URL にして本文へ埋め込んで返す（大きいものは埋め込まない）。
	// 意味検索用のデータのように、本文だけで画像まで読みたいときに使う。画面は添付を1つずつ取るので使わない
	InlineAttachments bool `json:"inline_attachments"`
}
