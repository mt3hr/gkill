package req_res

// LocalAutoLoginRequest は同じ PC の自動ログインの問い合わせ（ADR-0715）。資格情報は持たない。
type LocalAutoLoginRequest struct {
	LocaleName string `json:"locale_name"`
}
