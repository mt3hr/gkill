package req_res

import "time"

// SemanticFileSegment は、ファイルの中の1か所。
type SemanticFileSegment struct {
	// Target は file（文）か image（画像）か text（プラグインの本文）
	Target string `json:"target"`

	// Key は文か画像の中身から作るキー（semantic_search.KeyOfText / KeyOfContent）
	Key string `json:"key"`

	// Locator はファイルの中の場所。ファイルの名前なら "file_name"
	Locator string `json:"locator"`

	// Excerpt は見つかったときに見せる短い文
	Excerpt string `json:"excerpt"`
}

// SemanticFile は、ファイルの中身を調べた結果。
type SemanticFile struct {
	ID string `json:"id"`

	// Kind は get_semantic_pending_files の Kind
	Kind string `json:"kind"`

	// Size と ModTime は get_semantic_pending_files の値をそのまま返す（調べるあいだに変わったら、次に調べ直せるように）
	Size int64 `json:"size"`

	ModTime time.Time `json:"mod_time"`

	// Status は semantic_search.FileStatus
	Status string `json:"status"`

	Segments []SemanticFileSegment `json:"segments"`
}

type AddSemanticFilesRequest struct {
	SessionID string `json:"session_id"`

	LocaleName string `json:"locale_name"`

	Files []SemanticFile `json:"files"`
}
