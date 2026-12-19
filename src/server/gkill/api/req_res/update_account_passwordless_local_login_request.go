package req_res

// UpdateAccountPasswordlessLocalLoginRequest は「同じ PC ならパスワード不要」のフラグを付け外しする要求（管理者だけ。ADR-0715）。
//
// update_account_status に欄を足さず別の要求にしてあるのは、あちらの Enable がポインタでない bool だから。
// 欄を足すと、フラグだけを変える要求でも有効・無効の現在値を毎回送る必要があり、送り忘れると無効化される。
type UpdateAccountPasswordlessLocalLoginRequest struct {
	SessionID string `json:"session_id"`

	TargetUserID string `json:"target_user_id"`

	Allow bool `json:"allow"`

	LocaleName string `json:"locale_name"`
}
