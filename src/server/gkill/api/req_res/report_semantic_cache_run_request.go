package req_res

type ReportSemanticCacheRunRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	// RunID は実行の ID。作る側が決める（1つのプロセスの中では、利用者が替わっても同じ）
	RunID string `json:"run_id"`

	// IsExclusive は、同じ利用者の分をほかで作っているなら始めない、という最初の報告
	IsExclusive bool `json:"is_exclusive"`

	// IsFinished は、終わったという報告
	IsFinished bool `json:"is_finished"`
}
