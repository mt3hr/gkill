// Package find は検索条件(FindQuery)と関連列挙型の型定義。
//
// use_* フラグを廃して null 判定へ一本化した理由と却下案:
// documents/adr/0106-find-query-null-semantics.md
package find

// 編集前に読む: .claude/skills/gkill-find-query/SKILL.md（この領域で必ず守る条件をまとめたもの）

import (
	"strings"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find_word"
)

// FindQuery は Kyou 検索の条件。
//
// フィルタグループの有効/無効は値の null 判定で表す:
//   - nil（JSON では null またはキー欠落）= フィルタ未使用
//   - 非nilの空スライス（JSON では []）= フィルタ有効だが空指定
//     （Tags/Reps/IDs/RepTypes/TimeIsTags は0件、TimeIsWords は「任意のTimeIsに覆われたKyou」）
//
// 複数フィールドで構成されるグループの有効判定は HasXxxFilter ヘルパーを使うこと。
//
// 欄どうしは必ず「かつ」になる。条件を「または」や入れ子で組み合わせるときは And / Or に並べる。
// 結果は「自分の欄の条件 かつ（And の全部）かつ（Or のどれか）」（find_query_combination.go。ADR-0134）。
type FindQuery struct {
	// And / Or は組み合わせる条件。nil は使わない。空の配列は、全部とも0件とも読めるのでエラー（ValidateResultOptions）。
	//
	// for_mi・include_*・sort_type のような検索全体の指定は、いちばん外側の条件のものだけが有効で、中の条件のものは読まない
	// （ConditionInside）。rep とプラグインはこの2つの欄を見ない。組み合わせるのは FindFilter.FindKyous だけなので、
	// rep を直接呼ぶところへ組み合わせた条件を渡すと、外側の欄だけで検索される。
	And []FindQuery `json:"and,omitempty"`
	Or  []FindQuery `json:"or,omitempty"`

	// Not は、And / Or に並べた条件を裏返す（この条件に合わない記録を残す）。いちばん外側の条件には付けられない。
	// 非表示のタグ（HideTags）は「見せない」指定なので裏返さない。
	Not bool `json:"not,omitempty"`

	UpdateCache                 bool         `json:"update_cache"`
	RepTypes                    []string     `json:"rep_types"`
	IDs                         []string     `json:"ids"`
	Words                       []string     `json:"words"`
	WordsAnd                    bool         `json:"words_and"`
	NotWords                    []string     `json:"not_words"`
	SemanticText                *string      `json:"semantic_text"`
	SimilarKyouID               *string      `json:"similar_kyou_id"`
	SemanticMinScore            *float64     `json:"semantic_min_score"`
	SemanticTopK                *int         `json:"semantic_top_k"`
	SemanticMaxPerText          *int         `json:"semantic_max_per_text"`
	SemanticTargets             []string     `json:"semantic_targets"`
	SemanticImageMinScore       *float64     `json:"semantic_image_min_score"`
	SemanticDiversity           *float64     `json:"semantic_diversity"`
	SortType                    KyouSortType `json:"sort_type"`
	Reps                        []string     `json:"reps"`
	Tags                        []string     `json:"tags"`
	HideTags                    []string     `json:"hide_tags"`
	TagsAnd                     bool         `json:"tags_and"`
	TimeIsWords                 []string     `json:"timeis_words"`
	TimeIsNotWords              []string     `json:"timeis_not_words"`
	TimeIsWordsAnd              bool         `json:"timeis_words_and"`
	TimeIsTags                  []string     `json:"timeis_tags"`
	TimeIsTagsAnd               bool         `json:"timeis_tags_and"`
	CalendarStartTime           *time.Time   `json:"calendar_start_time"`
	CalendarEndTime             *time.Time   `json:"calendar_end_time"`
	MapRadius                   *float64     `json:"map_radius"`
	MapLatitude                 *float64     `json:"map_latitude"`
	MapLongitude                *float64     `json:"map_longitude"`
	IncludeCreateMi             bool         `json:"include_create_mi"`
	IncludeCheckMi              bool         `json:"include_check_mi"`
	IncludeLimitMi              bool         `json:"include_limit_mi"`
	IncludeStartMi              bool         `json:"include_start_mi"`
	IncludeEndMi                bool         `json:"include_end_mi"`
	IncludeEndTimeIs            bool         `json:"include_end_timeis"`
	PlayingTime                 *time.Time   `json:"playing_time"`
	UpdateTime                  *time.Time   `json:"update_time"`
	IsImageOnly                 bool         `json:"is_image_only"`
	ForMi                       bool         `json:"for_mi"`
	PeriodOfTimeStartTimeSecond *int64       `json:"period_of_time_start_time_second"`
	PeriodOfTimeEndTimeSecond   *int64       `json:"period_of_time_end_time_second"`
	PeriodOfTimeWeekOfDays      []WeekOfDays `json:"period_of_time_week_of_days"`
	MiBoardName                 *string      `json:"mi_board_name"`
	MiCheckState                MiCheckState `json:"mi_check_state"`
	MiSortType                  MiSortType   `json:"mi_sort_type"`
	OnlyLatestData              bool         `json:"only_latest_data"`
	IncludeDeletedData          bool         `json:"include_deleted_data"`

	// ExcludeURLogThumbnailImage は URLog の THUMBNAIL_IMAGE を取得しないことを指示します。
	//
	// THUMBNAIL_IMAGE は base64 で埋め込まれており、実データでは1行あたり平均数百KB・
	// 大きいものは十MB級で、数百行の合計が数十MBに達します。
	// サムネイルを使わない呼び出し（AIクライアント向けのMCP経路、
	// キャッシュ再構築など）では、DBから読む段階で外すために使います。
	//
	// FAVICON_IMAGE は対象外です。こちらは合計でも1MBに満たず、1行あたり数百バイト程度しかなく、
	// 外す意味がないため常に取得します。
	//
	// JSONには出しません（クライアントから指定させる項目ではないため）。
	ExcludeURLogThumbnailImage bool `json:"-"`

	// WordsSkipIDMatch は肯定語（Words）で ID 列を見ないことを指示します。
	//
	// 通常の肯定語は「対象列に含む OR ID が語で始まる」で、除外語は ID を見ない。
	// 除外語を含む記録を除外するために除外語を**肯定語として**再検索する内部クエリ
	// （find_filter.go の除外語の再検査）では、このフラグが無いと「ID が除外語で始まる記録」まで
	// 除外されて「除外語は ID を見ない」が破れる（`-a` で 1/16 の記録が消える）。
	//
	// SQL 側は sqlite3impl.GenerateFindSQLCommon が、Go 側は find_word.MatchLoweredWords に
	// 空の id を渡すことで従う。
	// JSONには出しません（クライアントから指定させる項目ではないため）。
	WordsSkipIDMatch bool `json:"-"`

	// IsIDsNarrowedByTags は、IDs が ID の指定ではなく、タグの付け先に狭めたもの（api の narrowMainQuery）であることを示します。
	//
	// git を直接読む rep は、IDs が1件ならそのコミットから読み始めるので、どのブランチからもたどれなくなった
	// コミット（amend や rebase の前のもの）も返します。ID を指定した検索ではそれでよいのですが、タグの検索は
	// ブランチからたどれるものだけを返すので、このフラグが立っているときは近道を使いません。
	//
	// JSONには出しません（クライアントから指定させる項目ではないため）。
	IsIDsNarrowedByTags bool `json:"-"`

	// RepSelectionDataTypes は検索するrepを「この data_type を出しうるもの」に絞ることを指示します。
	//
	// MCP の gkill_get_kyous の data_types（エンティティ名を検索結果の data_type へ展開済み）を載せます。
	// data_types は検索結果に後から掛ける絞り込みなので、以前は git の記録だけ欲しくても
	// kmemo・IDF・ReKyou・プラグイン（stdio）まで全部検索していました。
	// 外すのは「出しえない rep」だけで、あとの絞り込み（applyMCPDataTypesFilter）は残すので、結果は変わりません。
	// 判定は api/find_filter_data_types.go。nil は「絞らない」。
	//
	// rep_types（Web の Mi 画面が頼る和集合の指定）とは別物で、そちらの意味は変えません。
	// JSONには出しません（クライアントから指定させる項目ではないため）。
	RepSelectionDataTypes []string `json:"-"`
}

// WithNormalizedWords は Words / NotWords / TimeIsWords / TimeIsNotWords の各語から前後の空白を取り除き、
// 空になった語を捨てた浅いコピーを返します（find_word.NormalizeWords。nil は nil のまま、非nil は空でも非nil のまま）。
//
// Kyou 検索の入口（FindFilter.FindKyous）で1回だけ通します。空文字の語を通すと SQL の LIKE '%%' が
// 全件に一致し、除外語なら全件が消える。画面のパーサは空語を作らないが、MCP や API を直接呼び出すと届く。
//
// 呼び出し元の FindQuery とそのスライスは書き換えません（query は共有されるため。
// dao/reps/shared_find_query_mutation_test.go で確認している）。
func (q *FindQuery) WithNormalizedWords() *FindQuery {
	copied := *q
	copied.Words = find_word.NormalizeWords(q.Words)
	copied.NotWords = find_word.NormalizeWords(q.NotWords)
	copied.TimeIsWords = find_word.NormalizeWords(q.TimeIsWords)
	copied.TimeIsNotWords = find_word.NormalizeWords(q.TimeIsNotWords)
	copied.SemanticText = nil
	if q.HasSemanticText() {
		semanticText := strings.TrimSpace(*q.SemanticText)
		copied.SemanticText = &semanticText
	}
	if q.SimilarKyouID != nil {
		similarKyouID := strings.TrimSpace(*q.SimilarKyouID)
		copied.SimilarKyouID = &similarKyouID
	}
	copied.And, copied.Or = withNormalizedWordsInAll(q.And), withNormalizedWordsInAll(q.Or)
	return &copied
}

// withNormalizedWordsInAll は、組み合わせた条件の語も正規化した、新しいスライスを返す（nil は nil のまま）。
func withNormalizedWordsInAll(queries []FindQuery) []FindQuery {
	if queries == nil {
		return nil
	}
	normalized := make([]FindQuery, len(queries))
	for i := range queries {
		normalized[i] = *queries[i].WithNormalizedWords()
	}
	return normalized
}

// HasSemanticText は検索文による意味検索が有効かを返す。空白だけの検索文は「まだ何も書いていない」で、未使用と同じ
// （画面は「意味」を選んだだけの列を "" で保存する）。
func (q *FindQuery) HasSemanticText() bool {
	return q.SemanticText != nil && strings.TrimSpace(*q.SemanticText) != ""
}

// HasSemanticFilter は、意味で絞る条件（検索文か、起点の記録）が有効かを返す。
//
// どちらも、ほかの条件で残った記録に最後に掛かる（api/semantic_search）。rep の検索には掛からない。
//   - 検索文: 近さがしきい値（SemanticMinScore・画像は SemanticImageMinScore。nil なら利用者の設定かデフォルト）以上なら残る。
//     SemanticTopK（違う文の数）・SemanticMaxPerText（同じ文の記録の数）・SemanticDiversity（似たものを避ける強さ）は、
//     指定したときだけ件数を絞る。SemanticTargets は探す対象で、nil は使えるもの全部、空は0件
//   - 起点の記録: SimilarKyouID の記録に似た記録だけを残す（起点そのものは除く）。しきい値や件数の絞り方は検索文と同じで、
//     検索文とは同時に使えない。起点はほかの条件に合わなくてもよい。見つからない起点（空文字も）は0件で、未使用とは扱わない
//
// **検索条件を内部で使い回すところでは ClearResultOptions を呼ぶこと。**
func (q *FindQuery) HasSemanticFilter() bool {
	return q.HasSemanticText() || q.SimilarKyouID != nil
}

// HasWordFilter はキーワード検索グループが有効かを返す。
// Words / NotWords のどちらかが非nilなら有効（両方空スライスならSQL条件なし=絞り込まない）。
func (q *FindQuery) HasWordFilter() bool {
	return q.Words != nil || q.NotWords != nil
}

// HasTimeIsFilter はTimeIs検索グループが有効かを返す。
// TimeIsWords が空スライスの場合は「任意のTimeIsに覆われたKyouのみ」の意味になる。
func (q *FindQuery) HasTimeIsFilter() bool {
	return q.TimeIsWords != nil || q.TimeIsNotWords != nil
}

// HasCalendarFilter はカレンダー期間フィルタが有効かを返す。
func (q *FindQuery) HasCalendarFilter() bool {
	return q.CalendarStartTime != nil || q.CalendarEndTime != nil
}

// HasMapFilter は地図範囲フィルタが有効かを返す。緯度・経度・半径の3つが揃って初めて有効。
func (q *FindQuery) HasMapFilter() bool {
	return q.MapRadius != nil && q.MapLatitude != nil && q.MapLongitude != nil
}

// HasPeriodOfTimeFilter は時間帯フィルタが有効かを返す。
// PeriodOfTimeWeekOfDays は nil=曜日制限なし / 空スライス=0件 / 全曜日=制限なし。
func (q *FindQuery) HasPeriodOfTimeFilter() bool {
	return q.PeriodOfTimeStartTimeSecond != nil || q.PeriodOfTimeEndTimeSecond != nil ||
		q.PeriodOfTimeWeekOfDays != nil
}
