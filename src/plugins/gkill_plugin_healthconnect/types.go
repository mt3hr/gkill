package main

const (
	// repName は gkill 上のリポジトリ表示名。manifest.json の rep_name と一致させること。
	repName = "HealthConnect"

	// dataTypeKC は日別・測定ごとの数値記録の data_type。
	//
	// "kc" ちょうどにしてあるのは意図的。クライアントは data_type のプレフィックスで型別ビューを出し分けるので、
	// 独自の値にすると KC の値を取りに行く経路が一度も走らず、推移グラフで集計できなくなる。
	dataTypeKC = "kc"
	// dataTypeTimeIs は睡眠・運動の時間帯の記録。
	dataTypeTimeIs = "timeis_start"
	// dataTypeTimeIsEnd は TimeIs の終了の Kyou。Query.IncludeEndTimeIs のときだけ返す（native と同じ。ADR-0318）。
	dataTypeTimeIsEnd = "timeis_end"

	// appName は Kyou の CreateApp / UpdateApp に入れる名前。
	appName = "gkill_plugin_healthconnect"

	// tagHealthConnect は全記録に付けるタグ。もう1つは指標のタグ（Fitbit と同じ書き方の series.go の Tag、時間帯は Title から titleSuffix を外したもの。tagOfTitle）。
	tagHealthConnect = "HealthConnect"

	// 全記録の名前の末尾（titleSuffix。i18n.go）は Fitbit プラグインの同じ指標と推移グラフで混ざらないようにする。

	// exportDBName は書き出し ZIP の中の SQLite のファイル名。ZIP の名前（「ヘルスコネクト.zip」）は
	// 端末の言語で変わるので見ない。
	exportDBName = "health_connect_export.db"
)

// 設定キー。
const (
	configKeySourceDirs = "source_dirs"

	// JSONにはコメントが書けないので、読み飛ばされるキーで書式を書き残す。
	configKeyComment           = "_comment"
	configKeyExampleSourceDirs = "_example_source_dirs"
)

// record の kind 列。
const (
	recordKindKC     = "kc"
	recordKindTimeIs = "timeis"
)

// recordRow は検索用の表 record の1行。Kyou 1件（TimeIs は開始と終了の2件）になる。
type recordRow struct {
	KyouID      string
	Kind        string // recordKindKC / recordKindTimeIs
	GroupKey    string
	DateLocal   string
	Title       string // 日本語の名前（言語に依らないキー。表示の言語へは kyouOf で訳す）
	NumValue    string // json.Number に入れる文字列表現（KC だけ）
	StartUnix   int64  // TimeIs だけ
	EndUnix     int64  // TimeIs だけ
	RelatedUnix int64
	UpdateUnix  int64
	Devices     string // 寄与したアプリ名。"\n" 区切り
	SearchText  string // 日本語の名前で作った検索対象のテキスト（表示の言語へは localizedSearchText で直す）
}
