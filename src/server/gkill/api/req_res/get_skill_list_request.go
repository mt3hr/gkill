package req_res

type GetSkillListRequest struct {
	SessionID  string `json:"session_id"`
	LocaleName string `json:"locale_name"`
	// IncludeManifest が true なら、frontmatter の全項目と各ファイルの digest も返す（MCP の Skills 拡張用）。
	// デフォルトで返さないのは、MCP の gkill_get_skill が応答をそのまま AI へ渡しているため。
	IncludeManifest bool `json:"include_manifest"`
}
