package req_res

type GetSkillRequest struct {
	SessionID  string `json:"session_id"`
	LocaleName string `json:"locale_name"`
	Name       string `json:"name"`
	// Path を省くと SKILL.md の全文とファイル一覧、指定するとそのファイルの中身を返す。
	Path string `json:"path"`
	// MaxBytes が正でファイルがそれより大きいときは中身を返さない（AI へ渡す量を抑えるため）。
	MaxBytes int64 `json:"max_bytes"`
	// IncludeManifest が true なら、frontmatter の全項目と各ファイルの digest も返す（MCP の Skills 拡張用）。
	// デフォルトで返さないのは、MCP の gkill_get_skill が応答をそのまま AI へ渡しているため。
	IncludeManifest bool `json:"include_manifest"`
}
