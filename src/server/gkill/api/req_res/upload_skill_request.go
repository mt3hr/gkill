package req_res

type UploadSkillRequest struct {
	SessionID  string `json:"session_id"`
	LocaleName string `json:"locale_name"`
	// ZipBase64 は zip か SKILL.md 単体の中身（どちらかは中身で見分ける）。
	// data URI のプレフィックス（data:application/zip;base64,）が付いていてもよい。
	ZipBase64 string `json:"zip_base64"`
	// DryRun が true なら置き換えずに、何が起きるかだけを返す（画面で最初に出す確認）。
	DryRun bool `json:"dry_run"`
}
