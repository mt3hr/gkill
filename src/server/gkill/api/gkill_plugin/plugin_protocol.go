package gkill_plugin

import (
	"encoding/json"
	"time"

	"github.com/mt3hr/gkill/src/server/gkill/api/find"
)

// PluginRequest はgkill本体からプラグインプロセスに送るリクエスト（改行区切りJSON）。
type PluginRequest struct {
	// ID はリクエストとレスポンスを対応付けるUUID。
	ID string `json:"id"`

	// Command は実行するコマンド名。
	// find_kyous / get_kyou / get_rep_name / get_content_html / get_config_html / post_config / get_gps_logs / get_attachment / ping / close
	Command string `json:"command"`

	// Query は find_kyous コマンドで使用する検索条件。
	Query *PluginQuery `json:"query,omitempty"`

	// KyouID は get_kyou / get_content_html / get_attachment コマンドで使用するKyouのID。
	KyouID string `json:"kyou_id,omitempty"`

	// UpdateTime は get_kyou コマンドで特定バージョンを取得する場合に使用。
	UpdateTime *time.Time `json:"update_time,omitempty"`

	// FormData は post_config コマンドで使用するフォームデータ（key→value）。
	FormData map[string]string `json:"form_data,omitempty"`

	// GPSLogQuery は get_gps_logs コマンドで使用する取得条件。
	GPSLogQuery *PluginGPSLogQuery `json:"gps_log_query,omitempty"`

	// AttachmentQuery は get_attachment コマンドで使用する取得条件。
	AttachmentQuery *PluginAttachmentQuery `json:"attachment_query,omitempty"`
}

// PluginAttachmentQuery は添付1つのうち、受け取る範囲。
type PluginAttachmentQuery struct {
	// Key は get_content_html の attachments にあったキー。
	Key string `json:"key"`

	// Offset は受け取り始める位置（バイト、0起点）。
	Offset int64 `json:"offset"`

	// Limit は1回の応答で受け取る最大のバイト数。1応答（1行）は32MiB までなので、gkill は必ず分けて頼む。
	Limit int64 `json:"limit"`
}

// PluginAttachment は記録の本文に付いた写真・動画など1つの説明。中身は get_attachment で受け取る。
//
// 本文の HTML では `<img data-gkill-attachment="キー" alt="…">` か `<video data-gkill-attachment="キー" title="…">` と書く。
// src に URL は書けない（本文は sandbox の iframe で表示し、ログインの Cookie が届かない。ADR-0328）。
type PluginAttachment struct {
	// Key はその記録の中で添付を見分ける文字列。同じ中身には、いつも同じキーを付けること。
	Key string `json:"key"`

	// Name は利用者に見せる名前（ファイル名など）。
	Name string `json:"name"`

	// MimeType は中身の形式（"image/jpeg" など）。gkill が配信するときは、これではなく中身を見て決める。
	MimeType string `json:"mime_type"`

	// SizeBytes は全体の大きさ。
	SizeBytes int64 `json:"size_bytes"`

	// Folded は、本文の中で、利用者が開くまで見えない所にあるか。
	Folded bool `json:"folded,omitempty"`
}

// PluginAttachmentChunk は get_attachment コマンドの応答。Offset から Limit バイトまでの中身。
type PluginAttachmentChunk struct {
	// Data は中身（JSON では base64）。
	Data []byte `json:"data"`

	// SizeBytes は添付全体の大きさ。
	SizeBytes int64 `json:"size_bytes"`
}

// PluginGPSLogQuery はプラグインへのGPSログ取得条件。
// 期間の意味は GPSLogRepository.GetGPSLogs と同じで、両端を含む。
// gkillは呼ぶ前にnil解決と入れ替えを済ませてから渡す。
type PluginGPSLogQuery struct {
	// StartTime は取得期間の開始時刻。nilなら下限なし。
	StartTime *time.Time `json:"start_time,omitempty"`

	// EndTime は取得期間の終了時刻。nilなら上限なし。
	EndTime *time.Time `json:"end_time,omitempty"`

	// Offset は返し始める位置（0起点）。ページングに使う。
	Offset int `json:"offset"`

	// Limit は1レスポンスで返す最大点数。0のときはプラグイン側のデフォルトに任せる。
	// 親の bufio.Scanner が1レスポンス32MBまでなので、必ず有限にすること。
	Limit int `json:"limit"`
}

// PluginQuery はプラグインへの検索条件。
//
// Words〜Limit の欄は FindQuery のサブセットで、古い SDK で作ったプラグインのために残してある。
// ただし期間の欄は 1.1.12 で calendar_start_time / calendar_end_time へリネームし（それまでは「時刻」ではなく
// 「日付」を表すキー名だった）、旧キーは送らない（互換を残さない。ADR-0413）。古い SDK のバイナリは
// 期間で絞れず全件を返すが、本体が返ってきた Kyou を期間で絞り直すので結果は変わらない（読む量が増えるだけ）。
// gkill が受けた検索条件の全体は FindQuery で渡す（ADR-0318）。プラグインはそれを見て
// IncludeEndTimeIs（TimeIs の終了の Kyou）や IDs・Reps（読む量を減らす）を判断してよい。
//
// ワード条件（Words / NotWords / WordsAnd / WordsSkipIDMatch）の判定はプラグインの責任。gkill 本体は本文を持たないので、
// 返ってきた Kyou のワードを再判定しない（plugin_repository_impl.go の pluginKyouMatchesQuery は
// Calendar・IDs・IncludeEndTimeIs しか見ない）。規則は本体の各リポジトリと同じで、SDK の sdk.Query.MatchText が
// 同じ実装（api/find_word）を提供する。プラグインはそれを使い、自前のループを書かないこと。
type PluginQuery struct {
	// Words は全文検索キーワード（AND/OR はWordsAndで制御）。
	// 大小無視の部分一致。Kyou の ID が語で始まる場合も一致（ID は前方一致だけ）。
	Words []string `json:"words"`

	// NotWords は除外キーワード。対象テキストに含む Kyou を除外する（ID は見ない）。
	NotWords []string `json:"not_words"`

	// WordsAnd は true のとき全Words AND 検索、false のとき OR。
	WordsAnd bool `json:"words_and"`

	// Tags は絞り込みタグ。
	Tags []string `json:"tags"`

	// NotTags は除外タグ。
	NotTags []string `json:"not_tags"`

	// TagsAnd は true のとき全Tags AND 検索、false のとき OR。
	TagsAnd bool `json:"tags_and"`

	// CalendarStartTime は期間フィルタの開始日時。
	CalendarStartTime *time.Time `json:"calendar_start_time,omitempty"`

	// CalendarEndTime は期間フィルタの終了日時。
	CalendarEndTime *time.Time `json:"calendar_end_time,omitempty"`

	// IsDeleted は true のとき削除済みデータを対象にする。
	// gkill 本体からは常に false が渡る (FindQuery に対応するフィールドが無いため)。
	IsDeleted bool `json:"is_deleted"`

	// OnlyLatestData は true のとき各IDの最新バージョンのみ返す。
	OnlyLatestData bool `json:"only_latest_data"`

	// Limit は返す最大件数。0 は無制限。
	Limit int `json:"limit"`

	// WordsSkipIDMatch は true のとき、肯定語（Words）で Kyou の ID の前方一致を見ない。
	// gkill が除外語を肯定語として引き直すとき（find_filter.go の excludeQuery）に立つ。
	// FindQuery では json:"-" の内部用の欄なので、ここで明示的に渡す。
	WordsSkipIDMatch bool `json:"words_skip_id_match,omitempty"`

	// FindQuery は gkill が受けた検索条件の全体（ADR-0318）。読むだけにすること。
	//
	// 古い gkill からは来ない（nil）。上の欄と同じ条件も入っているが、プラグインは上の欄を正としてよい。
	// IDs / Reps の「nil は指定なし・[] は0件」は JSON の null / [] でそのまま届く。
	// gkill は IDs・期間・IncludeEndTimeIs を返ってきた Kyou に対しても必ず絞り直すので、
	// プラグインがこれを見ないで全件返しても結果は変わらない（読む量が増えるだけ）。
	// 型別索引を作る問い合わせ（plugin_repository_impl.go の indexFetchAll）は、
	// IncludeEndTimeIs だけを立てた絞り込みなしの FindQuery を送る。
	FindQuery *find.FindQuery `json:"find_query,omitempty"`
}

// PluginResponse はプラグインプロセスからgkill本体に返すレスポンス（改行区切りJSON）。
type PluginResponse struct {
	// ID は対応するPluginRequestのID。
	ID string `json:"id"`

	// Kyous は find_kyous コマンドのレスポンス。
	Kyous []PluginKyou `json:"kyous,omitempty"`

	// Kyou は get_kyou コマンドのレスポンス。
	Kyou *PluginKyou `json:"kyou,omitempty"`

	// RepName は get_rep_name コマンドのレスポンス。
	RepName string `json:"rep_name,omitempty"`

	// RepNames は get_rep_name コマンドで、このプラグインの記録が使う rep 名の全部。
	// 1本のプラグインが複数のリポジトリ（zip に固めた Git リポジトリなど）を代表するとき、
	// Kyou.RepName ごとに別の名前を出すために使う。
	//
	// **nil（JSON の null / 欠落）と空配列は意味が違う。** nil は「この応答に対応していない」
	// （古いプラグイン・Handler.RepNames 未設定）で、gkill は manifest の rep_name 1つとみなす。
	// 空配列は「いまは使う名前が無い」（まだ1件も取り込んでいない）で、gkill は 0 個とみなす。
	// そのため omitempty を付けない。ここに並べた名前は get_all_rep_names に載り、
	// query.reps の絞り込みと本文取得（get_plugin_content_html）の引き当てに使われる。
	RepNames []string `json:"rep_names"`

	// HTML は get_content_html / get_config_html コマンドのレスポンス。
	HTML string `json:"html,omitempty"`

	// Attachments は get_content_html コマンドで、本文が使う添付の一覧。無ければ空（古いプラグインも空になる）。
	Attachments []PluginAttachment `json:"attachments,omitempty"`

	// Attachment は get_attachment コマンドのレスポンス。nil なら、その記録にそのキーの添付は無い。
	Attachment *PluginAttachmentChunk `json:"attachment,omitempty"`

	// Pong は ping コマンドのレスポンス。
	Pong bool `json:"pong,omitempty"`

	// GPSLogs は get_gps_logs コマンドのレスポンス。RelatedTimeの昇順で返すこと。
	GPSLogs []PluginGPSLog `json:"gps_logs,omitempty"`

	// HasMoreGPSLogs は get_gps_logs で、Offset+len(GPSLogs) 以降にまだ点があることを表す。
	// gkillはOffsetを進めて続きを取りに行く。
	HasMoreGPSLogs bool `json:"has_more_gps_logs,omitempty"`

	// Errors はエラーメッセージのリスト。空のとき成功。
	Errors []string `json:"errors"`
}

// PluginGPSLog はプラグインが返すGPSログの1点。
// gkill本体の reps.GPSLog に対応する。
// GPSログはKyouではないのでID・更新時刻・削除フラグを持たない。
type PluginGPSLog struct {
	// RelatedTime はこの点を観測した日時。
	RelatedTime time.Time `json:"related_time"`

	// Longitude は経度（度）。
	Longitude float64 `json:"longitude"`

	// Latitude は緯度（度）。
	Latitude float64 `json:"latitude"`
}

// PluginKyou はプラグインが返す記録データ。
// gkill本体のKyou構造体に対応するが、プラグインとの疎結合のため独立した型として定義する。
type PluginKyou struct {
	// IsDeleted は削除済みフラグ。
	IsDeleted bool `json:"is_deleted"`

	// ID は記録の一意識別子。UUIDまたはSNSのポストID等。
	ID string `json:"id"`

	// RepName はリポジトリ表示名。manifest.json の rep_name か、get_rep_name で申告した
	// rep_names のどれかに一致させること。空なら gkill が manifest の rep_name で埋める。
	// どちらでもない名前は残るが警告が出て、rep 絞り込みの対象にもならない。
	RepName string `json:"rep_name"`

	// RelatedTime はこの記録が示す日時（ツイート投稿時刻等）。
	RelatedTime time.Time `json:"related_time"`

	// DataType はデータ種別。型別データを返さないKyouはmanifest.jsonのdata_typeと一致させること。
	// 型別データを返すKyouは、その種別の値にすること（PluginTypedData の各欄の説明を参照）。
	// 1本のプラグインが種類の違うKyouを混ぜて返すときは、Kyouごとに値が変わってよい。
	DataType string `json:"data_type"`

	// CreateTime はgkill上でのレコード作成時刻。
	CreateTime time.Time `json:"create_time"`

	// CreateApp はレコードを作成したアプリ名。
	CreateApp string `json:"create_app"`

	// CreateDevice はレコードを作成したデバイス名。
	CreateDevice string `json:"create_device"`

	// CreateUser はレコードを作成したユーザID。
	CreateUser string `json:"create_user"`

	// UpdateTime は最終更新時刻。
	UpdateTime time.Time `json:"update_time"`

	// UpdateApp は最終更新アプリ名。
	UpdateApp string `json:"update_app"`

	// UpdateDevice は最終更新デバイス名。
	UpdateDevice string `json:"update_device"`

	// UpdateUser は最終更新ユーザID。
	UpdateUser string `json:"update_user"`

	// ImageSource は画像のURL（https://...）またはdata URI（data:image/...）。
	ImageSource string `json:"image_source"`

	// Tags はこの記録に付与するタグ名のリスト。
	// manifest.jsonのprovidesに"tag"を書いたときだけgkillのタグとして扱われる。
	Tags []string `json:"tags"`

	// Texts はタイムラインやリストに表示するテキストのリスト。
	// manifest.jsonのprovidesに"text"を書いたときだけgkillのテキストとして扱われる。
	Texts []string `json:"texts"`

	// Typed はこの記録の型別データ。nilなら従来どおりメタ情報だけのKyouになる。
	// manifest.jsonのprovidesに書いた種別だけが採用される。
	Typed *PluginTypedData `json:"typed,omitempty"`

	// Notifications はこの記録に付ける通知。
	// Tags / Texts と違い発火時刻を持つので構造体で受ける。
	// manifest.jsonのprovidesに"notification"を書いたときだけ採用される。
	Notifications []PluginNotification `json:"notifications,omitempty"`
}

// PluginTypedData はPluginKyouに載せる型別データ。
//
// 非nilにしてよいのは高々1つ。2つ以上が非nilのときgkillは
// Kmemo→KC→URLog→Nlog→Lantana→TimeIs→Mi→GitCommitLog の順で最初の1つだけを採用し、
// 残りは警告ログに出す（プラグイン側の実装ミスを見逃さないため）。
//
// 各構造体が持つのはその型固有の列だけで、ID・各種時刻・RepName・DataTypeは持たない。
// これらは親のPluginKyouからそのままコピーする。
// クライアントは「KyouのUpdateTimeと型別データのUpdateTimeが秒精度で一致するバージョン」を
// 選んで表示するため、別々の更新時刻を持たせられるようにすると
// 1秒ずれただけで型別ビューが空になる罠をプラグイン作者に押し付けることになる。
type PluginTypedData struct {
	// Kmemo はテキストメモ。data_typeは"kmemo"にすること。
	Kmemo *PluginKmemo `json:"kmemo,omitempty"`

	// KC は数値記録。data_typeは"kc"にすること。
	KC *PluginKC `json:"kc,omitempty"`

	// URLog はブックマーク。data_typeは"urlog"にすること。
	URLog *PluginURLog `json:"urlog,omitempty"`

	// Nlog は支出記録。data_typeは"nlog"にすること。
	Nlog *PluginNlog `json:"nlog,omitempty"`

	// Lantana は気分値。data_typeは"lantana"にすること。
	Lantana *PluginLantana `json:"lantana,omitempty"`

	// TimeIs は時間計測。data_typeは"timeis_start"にすること。
	// 終了した TimeIs は、FindQuery.IncludeEndTimeIs が true のときだけ、同じ ID・同じ TimeIs で
	// data_type "timeis_end"・related_time を終了時刻にした Kyou も返す（native の TimeIs と同じ。ADR-0318）。
	// 頼まれていない timeis_end は gkill 側で除外する。
	TimeIs *PluginTimeIs `json:"timeis,omitempty"`

	// Mi はタスク。data_typeは"mi_create"/"mi_check"/"mi_limit"/"mi_start"/"mi_end"のいずれかにすること。
	Mi *PluginMi `json:"mi,omitempty"`

	// GitCommitLog は Git のコミット。data_typeは"git_commit_log"にすること。
	// ID はコミットハッシュ、RelatedTime / CreateTime / UpdateTime はコミッタ日時、
	// CreateUser / UpdateUser は author 名にすると native の git rep と同じ形になる。
	GitCommitLog *PluginGitCommitLog `json:"git_commit_log,omitempty"`
}

// PluginKmemo はKmemoの本文。
type PluginKmemo struct {
	// Content は本文。
	Content string `json:"content"`
}

// PluginKC はKCのタイトルと数値。
type PluginKC struct {
	// Title は表示名。空にはできない。
	Title string `json:"title"`

	// NumValue は数値。JSONの数値でも文字列でも受け付ける。
	NumValue json.Number `json:"num_value"`
}

// PluginURLog はURLogのブックマーク情報。
// FaviconImage / ThumbnailImage はいずれもbase64（data URIのプレフィックスは付けない）。
type PluginURLog struct {
	URL            string `json:"url"`
	Title          string `json:"title"`
	Description    string `json:"description"`
	FaviconImage   string `json:"favicon_image,omitempty"`
	ThumbnailImage string `json:"thumbnail_image,omitempty"`
}

// PluginNlog はNlogの支出情報。
type PluginNlog struct {
	Shop   string      `json:"shop"`
	Title  string      `json:"title"`
	Amount json.Number `json:"amount"`
}

// PluginLantana はLantanaの気分値（0〜10）。
type PluginLantana struct {
	Mood int `json:"mood"`
}

// PluginTimeIs はTimeIsの計測情報。EndTimeがnilなら計測中。
type PluginTimeIs struct {
	Title     string     `json:"title"`
	StartTime time.Time  `json:"start_time"`
	EndTime   *time.Time `json:"end_time,omitempty"`
}

// PluginMi はMiのタスク情報。
type PluginMi struct {
	Title             string     `json:"title"`
	IsChecked         bool       `json:"is_checked"`
	BoardName         string     `json:"board_name"`
	LimitTime         *time.Time `json:"limit_time,omitempty"`
	EstimateStartTime *time.Time `json:"estimate_start_time,omitempty"`
	EstimateEndTime   *time.Time `json:"estimate_end_time,omitempty"`
}

// PluginGitCommitLog は Git のコミット1件の、Kyou のメタ情報以外の部分。
// native の reps.GitCommitLog と同じ列（コミットメッセージ・追加行数・削除行数）。
type PluginGitCommitLog struct {
	// CommitMessage はコミットメッセージ（末尾の改行も含めそのまま）。
	CommitMessage string `json:"commit_message"`
	// Addition は追加行数の合計。
	Addition int `json:"addition"`
	// Deletion は削除行数の合計。
	Deletion int `json:"deletion"`
}

// PluginNotification はKyouに付ける通知。
// ID・作成/更新時刻は親のPluginKyouから導出するのでここには持たない。
type PluginNotification struct {
	// Content は通知本文。
	Content string `json:"content"`

	// NotificationTime は発火予定時刻。
	NotificationTime time.Time `json:"notification_time"`

	// IsNotificated は通知済みフラグ。
	IsNotificated bool `json:"is_notificated"`
}
