package gkill_server_api

// 「HTML で出力」の組み立て。ひな形（embed/export/template.html）へ埋め込みを差し込む。
//
// ひな形は npm run prepare_install が作って embed へコピーする。
// **単独の go build では embed に無い。** そのときはこの API だけが 500 を返し、
// ほかの機能は動く（init() で panic しない）。

import (
	"encoding/json"
	"fmt"
	"html"
	"strings"
	"unicode"

	"github.com/mt3hr/gkill/src/server/gkill/api"
	"github.com/mt3hr/gkill/src/server/gkill/api/message"
	"github.com/mt3hr/gkill/src/server/gkill/dao/reps"
	"github.com/mt3hr/gkill/src/server/gkill/dao/user_config"
)

// exportedPayloadSchemaVersion は埋め込みデータの形式のバージョン。
// クライアント側の exported_payload_schema_version（exported-kyou-payload.ts）と対。
const exportedPayloadSchemaVersion = 1

const (
	// exportTemplatePath はひな形の場所。embed/html/ へ置くと serve.go の FileServer から
	// /export.html として配信されてしまうので、別のディレクトリにしている
	exportTemplatePath = "embed/export/template.html"
	// exportTitlePlaceholder と exportDataMarker は export.html が持つ差し込み先。
	// ひな形のビルド（src/tools/build_export_template.mjs）と合わせる
	exportTitlePlaceholder = "{{GKILL_EXPORT_TITLE}}"
	exportDataMarker       = `<script type="application/json" id="gkill-export-data">{}</script>`
)

// exportedKyouRef は列に出ている行1つの参照。
// ID だけでは行が決まらない（終了した打刻は、同じ ID の「開始」と「終了」の2行になる）ので、行の種類も持つ。
type exportedKyouRef struct {
	ID       string `json:"id"`
	DataType string `json:"data_type"`
}

// exportedColumn は出力する列1本。
//
// 記録の本体は kyou_refs の参照で持つ（列をまたいで同じ記録が出るのは普通で、
// 列ごとに本体を持つと素直に膨らむ）。
// Query はクライアントが送ってきた JSON（req_res.ExportKyouHTMLColumn.Raw）から、渡した相手に見せないもの
// （使っていない検索語と、タグを含めない出力ではタグの条件）だけを除いたもの。
// find.FindQuery の型に変換して再 marshal すると query_id などが消え、
// 出力先が列を引けなくなる（2列以上で全列が先頭列に一致する）。
type exportedColumn struct {
	Query    json.RawMessage   `json:"query"`
	KyouRefs []exportedKyouRef `json:"kyou_refs"`
	// SemanticScores は記録の ID → 検索文との近さ（意味検索の列だけ）。出力先で近い順に並べ替えるために使う
	SemanticScores map[string]float64 `json:"semantic_scores,omitempty"`
	// MatchedGPSRanges は、位置情報がこの列の条件に続けて合った時刻の範囲（古い順）。GPSLogs は全列の分をまとめて持つので、
	// 出力先はこの範囲で列の分を選び、線も範囲ごとに分ける。空でも必ず書く（この欄の無い古い出力は、絞らずに表示するため）
	MatchedGPSRanges []reps.GPSLogRange `json:"matched_gps_ranges"`
}

// exportedMediaEntry の Kind が "dropped" のとき、Src は空で中身は入っていない。
// **含めなかったこと自体を埋め込むのが大事。** キーごと消すと、出力先では
// 「埋め込まれていない」と区別がつかず、読み込めない画像として出るだけになる。
//
// exportedMediaEntry は埋め込んだメディア1件。
// Src は単一 HTML なら data: URI、同名フォルダなら相対パス。
type exportedMediaEntry struct {
	Src  string `json:"src"`
	Kind string `json:"kind"`
}

// exportedIDFTextContent は IDF のテキスト / Markdown の本文。
//
// **バイト列のまま埋め込む。** 文字コードの判定はクライアントの detect_and_decode_text が
// 唯一の判定者で、ここでデコードすると2実装になって必ずずれる（ADR-0416）。
type exportedIDFTextContent struct {
	BytesBase64 string `json:"bytes_base64"`
	Truncated   bool   `json:"truncated"`
}

// exportedKyouPayload は HTML へ埋め込む JSON。
// クライアント側の読み手は exported-kyou-payload.ts の build_exported_api。
type exportedKyouPayload struct {
	SchemaVersion int `json:"schema_version"`

	// Screen はどの画面として出力したか（req_res.ExportScreen* のいずれか）。
	// 出力ページがマウント先を選ぶのはこれ1つだけで、ビューの中へ
	// モードのフラグを戻さない（ADR-0420）。
	// **これだけのために SchemaVersion は上げない** —— クライアントは
	// 未対応の値と値なしを rykv として扱うので、この欄を足す前の出力も読める。
	Screen string `json:"screen"`

	Title       string `json:"title"`
	LocaleName  string `json:"locale_name"`
	WithDnote   bool   `json:"with_dnote"`
	WithMap     bool   `json:"with_map"`
	WithSidebar bool   `json:"with_sidebar"`
	// WithTags は記録に付いたタグを含めたか。false のとき、出力先はタグの条件を使わない
	// （記録側にタグが無いので、タグで絞ると全部の記録が消える）。
	// クライアントは欠損を true として扱うので、SchemaVersion は上げない
	WithTags bool `json:"with_tags"`

	// Warnings は出力しきれなかったものの警告。**埋め込まない**（出力した本人への通知で、
	// 渡した相手に見せるものではない）。応答の messages へ warning として載せる。
	Warnings []*message.GkillMessage `json:"-"`

	// ApplicationConfig は埋め込む設定。**google_map_api_key は必ず空にする**
	// （忘れると利用者のキーが共有先へ漏れる）
	ApplicationConfig *user_config.ApplicationConfig `json:"application_config"`

	Columns []exportedColumn `json:"columns"`

	Kyous         []reps.Kyou         `json:"kyous"`
	Kmemos        []reps.Kmemo        `json:"kmemos"`
	KCs           []reps.KC           `json:"kcs"`
	TimeIss       []reps.TimeIs       `json:"timeiss"`
	Mis           []reps.Mi           `json:"mis"`
	Nlogs         []reps.Nlog         `json:"nlogs"`
	Lantanas      []reps.Lantana      `json:"lantanas"`
	URLogs        []reps.URLog        `json:"urlogs"`
	IDFKyous      []reps.IDFKyou      `json:"idf_kyous"`
	ReKyous       []reps.ReKyou       `json:"rekyous"`
	MiReKyous     []reps.MiReKyou     `json:"mirekyous"`
	GitCommitLogs []reps.GitCommitLog `json:"git_commit_logs"`
	GPSLogs       []reps.GPSLog       `json:"gps_logs"`

	AttachedTags          []reps.Tag          `json:"attached_tags"`
	AttachedTexts         []reps.Text         `json:"attached_texts"`
	AttachedNotifications []reps.Notification `json:"attached_notifications"`
	AttachedTimeIss       []reps.TimeIs       `json:"attached_timeiss"`
	AttachedTimeIsKyous   []reps.Kyou         `json:"attached_timeis_kyous"`

	PluginHTML      map[string]string                 `json:"plugin_html"`
	Media           map[string]exportedMediaEntry     `json:"media"`
	IDFTextContents map[string]exportedIDFTextContent `json:"idf_text_contents"`
}

// readExportTemplate はひな形を読む。embed に無ければエラー（単独の go build）。
func readExportTemplate() ([]byte, error) {
	template, err := api.EmbedFS.ReadFile(exportTemplatePath)
	if err != nil {
		return nil, fmt.Errorf("error at read export template %s: %w", exportTemplatePath, err)
	}
	return template, nil
}

// renderExportHTML はひな形へ埋め込みを差し込んだ HTML を返す。
//
// localeMessages は ja 以外で出力するときの i18n（nil なら差し込まない。ひな形は ja を内蔵している）。
func renderExportHTML(template []byte, payload *exportedKyouPayload, localeMessages map[string]string) (string, error) {
	// **json.Marshal のデフォルトの HTML エスケープに依存している。**
	// 記録の本文に </script> が1つあるだけで、ブラウザがそこから先を HTML として
	// 解釈して画面が全く表示されなくなる。encoding/json はデフォルトで < > & を < > & に
	// するので割れない。SetEscapeHTML(false) に書き換えないこと
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("error at marshal export payload: %w", err)
	}

	rendered := string(template)
	if !strings.Contains(rendered, exportDataMarker) {
		return "", fmt.Errorf("error at find export data marker in template %s", exportTemplatePath)
	}

	elements := `<script type="application/json" id="gkill-export-data">` + string(encoded) + `</script>`
	if len(localeMessages) != 0 {
		// i18n も同じ理由で json.Marshal を通す（生の JSON をそのまま挟まない）
		encodedLocale, err := json.Marshal(localeMessages)
		if err != nil {
			return "", fmt.Errorf("error at marshal export locale messages: %w", err)
		}
		elements += `<script type="application/json" id="gkill-export-i18n">` + string(encodedLocale) + `</script>`
	}

	// **表題を先に差し込む。** 逆にすると、記録の本文に表題の差し込み位置と同じ文字列があったとき、
	// 本文のほうまで表題に置き換わる（表題は HTML エスケープするので、データの差し込み位置の文字列にはならない）
	rendered = strings.ReplaceAll(rendered, exportTitlePlaceholder, html.EscapeString(payload.Title))
	rendered = strings.Replace(rendered, exportDataMarker, elements, 1)
	return rendered, nil
}

// exportFileNameBase は出力ファイルの名前を表題から作る。
//
// 制御文字・パス区切り・Windows で使えない文字を取り除く。
// 同名フォルダの名前にもなるので、ここが通らない文字を残すと保存できない。
func exportFileNameBase(title string) string {
	const fallback = "gkill_export"
	var builder strings.Builder
	for _, r := range title {
		switch {
		case unicode.IsControl(r):
			continue
		case strings.ContainsRune(`\/:*?"<>|`, r):
			continue
		case r == '.' && builder.Len() == 0:
			// 先頭のドットは隠しファイルになるので取り除く
			continue
		default:
			builder.WriteRune(r)
		}
	}
	name := strings.TrimSpace(builder.String())
	name = strings.TrimRight(name, ". ")
	if name == "" {
		return fallback
	}
	// 長すぎる名前は保存に失敗する（Windows の MAX_PATH）。字数で切る
	runes := []rune(name)
	if len(runes) > 60 {
		name = strings.TrimSpace(string(runes[:60]))
	}
	if name == "" {
		return fallback
	}
	return name
}
