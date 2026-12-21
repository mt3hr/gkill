package req_res

// ParseKFTLTextRequest はメモ帳（KFTL）のテキストを解析だけする要求。何も書かない。
//
// Web のメモ帳が1文字入力するたびに送って「誤りのある行」のピンク表示に使い、保存の直前にも送って
// 未知タグ・未知ボード名の確認に使う（ADR-0507）。解析は SubmitKFTLTextRequest と同じ
// prepareRequests を通るので、ここで通った入力が送信で弾かれることは無い。
type ParseKFTLTextRequest struct {
	SessionID  string `json:"session_id"`
	KFTLText   string `json:"kftl_text"`
	LocaleName string `json:"locale_name"`
	// TimeZone は書いた日時を読む時間帯の名前（"Asia/Tokyo" など。任意）。Web の画面がブラウザの時間帯を送る。
	// 空か読めない名前ならサーバの時間帯で読む（Wear・MCP は送らないので、今までどおり）。
	TimeZone string `json:"time_zone,omitempty"`
}
