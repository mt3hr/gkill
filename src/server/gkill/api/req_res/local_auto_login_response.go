package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/message"

// LocalAutoLoginResponse は自動ログインの結果。対象がいなければ SessionID と UserID は空で、errors も空（失敗ではない）。
type LocalAutoLoginResponse struct {
	Messages message.GkillMessages `json:"messages"`

	Errors message.GkillErrors `json:"errors"`

	SessionID string `json:"session_id"`

	UserID string `json:"user_id"`
}
