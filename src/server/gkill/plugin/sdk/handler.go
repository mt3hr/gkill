package sdk

import "context"

// Handler はプラグインが実装するハンドラ定義。
// 不要なメソッドはnilのままで可（デフォルト実装が使われる）。
type Handler struct {
	// FindKyous は検索クエリに合致するKyouを返す。必須。
	FindKyous func(ctx context.Context, q Query, cfg Config) ([]Kyou, error)

	// GetKyou はIDでKyouを1件返す。nilの場合はFindKyousで代替する。
	GetKyou func(ctx context.Context, id string, cfg Config) (*Kyou, error)

	// GetContentHTML はKyouIDに対応する詳細ビューのHTMLを返す。
	// nilの場合はデフォルトのシンプルなHTMLが使われる。
	GetContentHTML func(ctx context.Context, kyouID string, cfg Config) (string, error)

	// GetContent は、本文が写真・動画などの添付を使うプラグインが、GetContentHTML の代わりに実装する。
	// 両方あればこちらを使う。添付の一覧は本文と一緒に返す（中身は OpenAttachment で1つずつ読まれる）。
	GetContent func(ctx context.Context, kyouID string, cfg Config) (Content, error)

	// OpenAttachment は GetContent の Attachments にあるキーの中身を開く。Body は SDK が閉じる。
	//
	// **key をファイルや ZIP の中のパスとして使わず、その記録の添付の一覧から探すこと。**
	// 一覧に無いキーには ErrAttachmentNotFound を返す。
	//
	// 大きな添付は分けて送るので、同じ添付に何度も呼ばれる。Body が io.Seeker なら途中から読み、
	// そうでなければ（ZIP のエントリなど）SDK が頭から読み飛ばす。
	OpenAttachment func(ctx context.Context, kyouID string, key string, cfg Config) (AttachmentBody, error)

	// GetConfigHTML はプラグイン設定画面のHTMLを返す。
	// nilの場合はデフォルトのHTMLが使われる。
	GetConfigHTML func(ctx context.Context, cfg Config) (string, error)

	// PostConfig はフォームデータを受けて設定を更新する。
	// nilの場合はデフォルトの保存処理（Config をJSON保存）が使われる。
	PostConfig func(ctx context.Context, form map[string]string, cfg Config) (Config, error)

	// ConfigSaved は post_config で config.json を書き終えた後に呼ばれる。待たずに返ること。
	// 保存した設定での取り込みはここで頼む（BackgroundBuilder.RunNow）。PostConfig の中で頼むと、
	// まだ書いていない config.json（古い設定）で1周することがある。
	ConfigSaved func()

	// GetGPSLogs は期間に含まれるGPSログを返す。
	// manifest.jsonのprovidesに"gpslog"を書いたプラグインでは必須。
	// nilのままだと get_gps_logs は「未実装」エラーを返す。
	//
	// q.Limit を必ず守ること。無視して全件返すと、
	// gkill側の bufio.Scanner（32MB）が token too long で読めなくなる。
	GetGPSLogs func(ctx context.Context, q GPSLogQuery, cfg Config) (GPSLogPage, error)

	// RepName はリポジトリ表示名（manifest.jsonのrep_nameと一致させること）。
	RepName string

	// RepNames はこのプラグインの記録に付く rep 名の全部を返す。
	// 1本のプラグインが複数のリポジトリを代表し、Kyou.RepName ごとに別の名前を出すときに実装する。
	// nil のままなら gkill は manifest の rep_name 1つだけとみなす（従来どおり）。
	//
	// 実装するなら、まだ1件も取り込んでいない間は nil ではなく**空スライス**を返すこと。
	// gkill は「実装していない(null)」と「いまは0個([])」を区別する。
	// 返した名前は get_all_rep_names に載り、query.reps の絞り込みと本文取得の引き当てに使われるので、
	// FindKyous が返す Kyou.RepName はこの集合のどれかに一致させること。
	RepNames func(ctx context.Context, cfg Config) ([]string, error)

	// DefaultConfig はconfig.jsonが無いときに書き出すデフォルト設定。
	// nilなら生成しない。既存のconfig.jsonは上書きされない。
	// 説明（`_comment` など）を訳すプラグインは、こちらではなく NewDefaultConfig を使うこと
	// （この値は Run がフラグを読む前に作られるので、--gkill-language の言語で書けない）。
	DefaultConfig Config

	// NewDefaultConfig は config.json が無いときに書き出すデフォルト設定を作る。Run がフラグを読んだ後に呼ぶので、
	// 中で TemplateLanguage() を使えば、インストーラーが --gkill-language で渡した言語で説明を書ける。
	// nil でなければ DefaultConfig より優先する。同梱プラグインは全部こちら（TestBundledPluginsBuildDefaultConfigAfterFlags）。
	NewDefaultConfig func() Config

	// DataFolder は取り込み元のデフォルトのフォルダの名前（"Twitter" など）。空ならフォルダを作らない。
	// 書いておくと、通常の起動・--gkill-build-cache・--gkill-prepare-data-folder のとき、
	// config.json の source_dirs がこのフォルダを指していれば $GKILL_USER_DATA/〈名前〉 を作る。
	// source_dirs のデフォルトは UserDataSourceDirs(名前) にすること。
	DataFolder string

	// DataGuide はデータの入れ方の説明を lang で返す。インストーラーが最後の画面に出す（--gkill-prepare-data-folder）。
	// フォルダのパスは SDK が付けるので、書かなくてよい。
	DataGuide func(lang string) string

	// BuildCache は `--gkill-build-cache` 付きで起動されたとき、stdio ループに入らずに
	// 同期で1回だけ呼ばれる（gkill_server generate_plugin_cache の実体）。
	// キャッシュを最新にしてから返ること。常駐ビルダ（EnsureStarted / Kick）は起動せず、
	// 構築関数（build / refresh）を直接呼ぶ。stdio のハンドラ期限（数十ミリ秒）はここには無い。
	//
	// nil のプラグインは「キャッシュを持たない」とみなされ、SDK が stdout に no_cache を出して
	// exit 0 で終わる（generate_plugin_cache の all 指定でそのプラグインが失敗にならない）。
	// os.Stdout には書かないこと。結果行（built / no_cache）は SDK が書き、gkill 側はその行だけで
	// 成否を判定する。診断は LogWarn / LogError（stderr）。
	// エラーを返すと SDK は stderr にそれを出して exit 1 で終わる。
	BuildCache func(ctx context.Context, cfg Config) error
}
