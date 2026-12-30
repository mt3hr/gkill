package req_res

import "github.com/mt3hr/gkill/src/server/gkill/api/message"

// GetKyousMCPResponse は /api/get_kyous_mcp のレスポンス。
// 仕様の全体は documents/adr/0604-mcp-composite-cursor-strict-limits.md を参照。
type GetKyousMCPResponse struct {
	Messages message.GkillMessages `json:"messages"`
	Errors   message.GkillErrors   `json:"errors"`
	Kyous    []KyouMCPDTO          `json:"kyous,omitempty"`
	// TotalCount は「条件に合う全件数」。**cursor 無しの応答(1ページ目・count_only・group_by)にのみ**入る。
	// カーソルは検索期間の終わりとして使われるため、2ページ目以降のハンドラは全件数を知らない
	// (知ろうとすると毎ページ全期間を検索し直すことになる。ADR-0603 の事故の教訓)。
	TotalCount *int `json:"total_count,omitempty"`
	// ReturnedCount はこの応答に載せた件数。
	ReturnedCount int `json:"returned_count"`
	// RemainingCount はこの応答の続き（カーソル以降）に残っている件数。全データ応答に入る。
	// 旧 v1 は TotalCount がカーソルの有無で「全件数/残件数」と意味を変えており、
	// 進捗率の分母に使うと気づかないうちに誤った値になっていた（指摘 S3）。
	RemainingCount int    `json:"remaining_count"`
	HasMore        bool   `json:"has_more"`
	NextCursor     string `json:"next_cursor,omitempty"`
	// EntryCursors は、kyous[] の同じ位置の記録まで返したことを表すカーソル。include_entry_cursors のときだけ載る
	EntryCursors []string `json:"entry_cursors,omitempty"`
	// Buckets は group_by 指定時のバケット集計結果。
	Buckets []KyouCountBucketMCPDTO `json:"buckets,omitempty"`
	// SemanticSearch は意味検索の様子（0件の理由・使ったしきい値・件数）。query.semantic_text を指定したときだけ載る
	SemanticSearch *SemanticSearchMCPDTO `json:"semantic_search,omitempty"`
	// Plugins はこの応答に出てきたプラグインの説明。rep_name ごとに1回だけ。
	// payload 側へ埋め込むと同じ130〜150字が Kyou の件数ぶん並ぶ。
	Plugins []PluginDescriptionMCPDTO `json:"plugins,omitempty"`
	// Partial は付随データ(タグ/テキスト/通知/TimeIs)の一部取得に失敗し、
	// 返した Kyou の付随データが不完全なことを表す。AIクライアントが「欠落のない完全な結果」と
	// 誤解しないためのフラグ。true のとき Warnings に失敗の内訳が入る。
	Partial bool `json:"partial,omitempty"`
	// Warnings は英語ベタ書きの警告列。付随データの欠落(Partial)に加え、
	// 未知のフィルタ値(rep_types/tags/reps/data_types の綴り違い等)や、読み込めなかった
	// rep の欠落も指摘する。rep の欠落だけなら Partial は false のままなので、呼び出し側は
	// Partial の値にかかわらず Warnings を確認すること。
	// （エラーを出さずに0件を返すと「該当なし」と区別が付かない。指摘 S7）。
	Warnings []string `json:"warnings,omitempty"`
}

// SemanticSearchMCPDTO は意味検索の様子。数は、ほかの条件を全部掛けた後の「記録の ID」の数（ページではなく検索全体）。
type SemanticSearchMCPDTO struct {
	// Status は ok / no_candidates / no_searchable_text / not_indexed / below_min_score / model_unavailable / disabled
	// （semantic_search.Status）
	Status string `json:"status"`
	// Model は近さを計算したモデル。違うモデルの近さは比べられない
	Model            string `json:"model,omitempty"`
	CandidateRecords int    `json:"candidate_records"`
	PreparedRecords  int    `json:"prepared_records"`
	PendingRecords   int    `json:"pending_records"`
	NoTextRecords    int    `json:"no_text_records"`
	MatchedTexts     int    `json:"matched_texts"`
	MatchedRecords   int    `json:"matched_records"`
	// BestScore は、しきい値に届かなかったものも含めていちばん高かった近さ
	BestScore *float64 `json:"best_score,omitempty"`
	// MinScore は、使ったしきい値。組み合わせた条件では条件ごとに違うので、Conditions のほうにだけ載る
	MinScore *float64 `json:"min_score,omitempty"`
	// TopK / MaxPerText は指定したときだけ載る
	TopK       int `json:"top_k,omitempty"`
	MaxPerText int `json:"max_per_text,omitempty"`
	// Diversity は似たものを避けて選んだ強さ。指定したときだけ載る
	Diversity float64 `json:"diversity,omitempty"`
	// IsFused は、違う対象（文・ファイル・画像）の順位を合わせて並べたか
	IsFused bool `json:"is_fused,omitempty"`
	// Targets は対象ごとの様子。文のほかに探すものがあったときだけ載る
	Targets []SemanticTargetMCPDTO `json:"targets,omitempty"`
	// Conditions は、条件を組み合わせた（query.and / or）ときの、意味検索を使った条件ごとの様子
	Conditions []SemanticConditionMCPDTO `json:"conditions,omitempty"`
}

// SemanticConditionMCPDTO は、組み合わせた条件の1つの、意味検索の様子。
type SemanticConditionMCPDTO struct {
	// Path は条件の場所（"query.or[0]" など）
	Path string `json:"path"`
	SemanticSearchMCPDTO
}

// SemanticTargetMCPDTO は、意味検索の対象1つの様子。
type SemanticTargetMCPDTO struct {
	Target          string   `json:"target"`
	Status          string   `json:"status"`
	Model           string   `json:"model,omitempty"`
	MinScore        float64  `json:"min_score"`
	PreparedRecords int      `json:"prepared_records"`
	PendingRecords  int      `json:"pending_records"`
	MatchedRecords  int      `json:"matched_records"`
	BestScore       *float64 `json:"best_score,omitempty"`
}

// KyouCountBucketMCPDTO は group_by 集計の1バケット。
type KyouCountBucketMCPDTO struct {
	Key   string `json:"key"`
	Count int    `json:"count"`
}
