package req_res

type SubmitKFTLTextRequest struct {
	SessionID  string `json:"session_id"`
	KFTLText   string `json:"kftl_text"`
	LocaleName string `json:"locale_name"`
	// IdempotencyKey は同じ送信の再配送を1回の登録にまとめるための任意キー。
	// 空なら重複の判定をしない（従来どおり毎回登録）。Wear のワーカー再送で
	// 結果だけ届かなかったとき、同じキーで再送しても二重登録にならない（指摘 S3-wear）。
	IdempotencyKey string `json:"idempotency_key,omitempty"`
	// CreateApp は生成される Kyou の create_app / update_app に載せるアプリ名。
	// 空なら "gkill_kftl"（メモ帳と同じ）。Wear companion が "gkill_wear" を入れるために使う。
	// MCP は送らないので従来どおり "gkill_kftl" になる。add_kmemo 等と同じくクライアント申告で、
	// サーバ側の許可リストは無い。
	CreateApp string `json:"create_app,omitempty"`
	// CreateDevice は生成される Kyou の create_device / update_device に載せる端末名。
	// 空ならサーバの端末名（Web・Wear と同じ）。MCP は "mcp" を送る（MCP の書き込みの端末欄は経路によらず "mcp"）。
	// temp rep のキーや再送の重複を防ぐキーの区別には使わない（記録の欄に書くだけ）。
	CreateDevice string `json:"create_device,omitempty"`
	// TimeZone は書いた日時を読む時間帯の名前（"Asia/Tokyo" など。任意）。Web の画面がブラウザの時間帯を送る。
	// 空か読めない名前ならサーバの時間帯で読む（Wear・MCP は送らないので、今までどおり）。
	TimeZone string `json:"time_zone,omitempty"`
}
