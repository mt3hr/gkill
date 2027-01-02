package req_res

import (
	"encoding/json"
	"fmt"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// ExportKyouHTMLColumn は出力する列1本。
//
// **クライアントが送ってきた JSON を捨てないこと。** find.FindQuery には
// query_id / keywords / *_in_sidebar / is_focus_kyou_in_list_view が無く、
// ここで型に変換すると埋め込みから消える。**列を見分けるのは query_id** なので、
// 消えると出力先で列を探せず、2列以上の出力では全列が先頭列に一致する
// （例外もエラーも出ないので、1列で試しているうちは露見しない）。
//
// 収集には型に変換した Query を使い、埋め込みには Raw を使う（渡した相手に見せないものは、埋め込む側が JSON のまま除く）。
// こうすると、収集の途中で Query を触っても埋め込みには影響しない
// （埋め込んだ条件がサイドバーの生成する条件と食い違うと、その列が空になる）。
type ExportKyouHTMLColumn struct {
	// Query は収集に使う検索条件。列の条件は語へ分ける前のものなので、読むときに分ける。
	Query find.FindQuery
	// Raw はクライアントが送ってきた JSON そのまま。埋め込む条件は、これを元に作る。
	Raw json.RawMessage
}

// UnmarshalJSON は元の JSON を取っておいてから型へ変換する。
func (c *ExportKyouHTMLColumn) UnmarshalJSON(data []byte) error {
	c.Raw = append(json.RawMessage(nil), data...)
	query, err := find.ParseClientFindQueryJSON(data)
	if err != nil {
		return fmt.Errorf("error at parse export kyou html column: %w", err)
	}
	c.Query = *query
	return nil
}

// MarshalJSON は取っておいた元の JSON をそのまま返す（無ければ型から組む）。
func (c ExportKyouHTMLColumn) MarshalJSON() ([]byte, error) {
	if len(c.Raw) != 0 {
		return c.Raw, nil
	}
	return json.Marshal(&c.Query)
}

// BakedQueryJSON は、出力 HTML へ埋め込む列の条件の元になる JSON を返す。
// 使っていない検索語などが入ったままなので、このまま埋め込まないこと（buildExportPayload が除く）。
func (c ExportKyouHTMLColumn) BakedQueryJSON() (json.RawMessage, error) {
	baked, err := c.MarshalJSON()
	if err != nil {
		return nil, err
	}
	return json.RawMessage(baked), nil
}

// IsNull は JSON の null が来たかを返す。
func (c ExportKyouHTMLColumn) IsNull() bool {
	return len(c.Raw) == 0 || string(c.Raw) == "null"
}

// メディア（画像・動画・添付ファイル）の埋め込み方。
const (
	// ExportMediaModeThumbnail はサムネイルだけを埋め込む。
	ExportMediaModeThumbnail = "thumbnail"
	// ExportMediaModeFull は原寸も埋め込む。件数しだいで容易に巨大になる。
	ExportMediaModeFull = "full"
	// ExportMediaModeNone はメディアを埋め込まない。
	// このとき ExportOutputFormatSidecar は選べない（フォルダが空になるため）。
	ExportMediaModeNone = "none"
)

// メディアの合計サイズの上限のデフォルト。利用者がダイアログで変えられる。
const (
	// ExportDefaultMediaBudgetBytes はメディアと添付ファイルの合計のデフォルト。
	ExportDefaultMediaBudgetBytes int64 = 500 * 1024 * 1024
	// ExportDefaultMediaItemLimitBytes は1件あたりの上限のデフォルト。
	ExportDefaultMediaItemLimitBytes int64 = 100 * 1024 * 1024
)

// 出力の形。
const (
	// ExportOutputFormatSingle は HTML ファイル1枚。メディアは data: URI で中に入る。
	ExportOutputFormatSingle = "single"
	// ExportOutputFormatSidecar は HTML と同名フォルダの組。ZIP にして返す。
	ExportOutputFormatSidecar = "sidecar"
)

// 出力する画面。
//
// 収集はどちらも列の検索条件で動くので共通で、違うのは
// 「出力先でどのビューとしてマウントするか」と「ボードツリーから不要なノードを取り除くか」だけ。
const (
	// ExportScreenRykv はライフログビュー（rykv）。空文字もこれとして扱う。
	ExportScreenRykv = "rykv"
	// ExportScreenMi はタスク画面（mi）。列はボードで、集計とマップは無い。
	ExportScreenMi = "mi"
)

// ExportKyouHTMLRequest は画面を HTML へ出力する要求。
//
// POST /api/export_kyou_html（wrapAuthRepos）
type ExportKyouHTMLRequest struct {
	SessionID string `json:"session_id"`

	// LocaleName はエラーメッセージの言語であり、出力 HTML へ埋め込む言語でもある。
	LocaleName string `json:"locale_name"`

	// Screen は ExportScreen* のいずれか。空文字は ExportScreenRykv として扱う
	// （この欄を足す前のクライアントが送ってこないため）。
	// 出力 HTML にも埋め込まれ、出力先のページがマウント先を選ぶのに使う。
	Screen string `json:"screen"`

	// Title は出力 HTML の表題。
	Title string `json:"title"`

	// Columns は出力する列の検索条件。画面に出ている順で並べる。
	//
	// **サイドバーが生成するのと同じ形で送ること**（チェック済みの全タグと "no tags"、
	// 全 rep）。tags / reps のデフォルトは非 nil の空配列 = 0件指定であって「絞らない」ではないので、
	// 欠けた条件を埋め込むと、出力先のサイドバーが初めに生成した条件と食い違った瞬間に
	// その列が空になる。
	Columns []ExportKyouHTMLColumn `json:"columns"`

	// 付随データを含めるか。false の項目は埋め込まれない。
	IncludeAttachedTags          bool `json:"include_attached_tags"`
	IncludeAttachedTexts         bool `json:"include_attached_texts"`
	IncludeAttachedNotifications bool `json:"include_attached_notifications"`
	IncludeAttachedTimeIss       bool `json:"include_attached_timeiss"`

	// MediaBudgetBytes はメディアと添付ファイルに使える生バイトの合計。
	// 0 のときは ExportDefaultMediaBudgetBytes。base64 は元のバイト数の 4/3 になるので、
	// 出来上がる HTML はこれより大きくなる。
	MediaBudgetBytes int64 `json:"media_budget_bytes"`

	// MediaItemLimitBytes はメディア・添付ファイル1件あたりの上限。
	// 0 のときは ExportDefaultMediaItemLimitBytes。1件で合計の上限を使い切るのを防ぐ。
	MediaItemLimitBytes int64 `json:"media_item_limit_bytes"`

	// IncludeGPSLog は位置情報を含めるか。
	IncludeGPSLog bool `json:"include_gps_log"`

	// IncludePluginContent はプラグインの本文を含めるか。
	// 同一プラグインへの要求は1件ずつ処理されるので、件数を増やすと待ちが伸びる。
	IncludePluginContent bool `json:"include_plugin_content"`

	// 出力 HTML に出す画面。false にすると、そのボタンごと出ない。
	IncludeDnote   bool `json:"include_dnote"`
	IncludeMap     bool `json:"include_map"`
	IncludeSidebar bool `json:"include_sidebar"`

	// MediaMode は ExportMediaMode* のいずれか。
	MediaMode string `json:"media_mode"`

	// OutputFormat は ExportOutputFormat* のいずれか。
	OutputFormat string `json:"output_format"`
}
