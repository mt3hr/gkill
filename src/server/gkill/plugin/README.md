# gkill/plugin

gkill プラグインシステムのサーバー側実装。プラグインプロセスのライフサイクル管理と通信制御を担う。

## ディレクトリ構造

```
plugin/
└── sdk/                # プラグイン作者向け Go SDK（36ファイルが直下、サブパッケージ含め53ファイル。うちテスト25）
    ├── types.go        # 公開型定義（Query, Kyou, Config）。Query は gkill の検索条件の全体（FindQuery）と、よく使う項目のコピー（IDs / Reps / IncludeEndTimeIs）も持つ。MatchID / IDMatcher / MatchRep
    ├── match_words.go  # Query.MatchText / Matcher — ワード判定（gkill 本体と同じ規則。本体は再判定しないので FindKyous で必ず通す）
    ├── handler.go      # Handler struct（プラグイン作者が実装するインターフェース）
    ├── sdk.go          # Run() — メインループ（stdin/stdout 改行区切りJSONループ）と --gkill-build-cache の単独モード
    ├── config.go       # LoadConfig / SaveConfig / EnsureConfig（config.json 読み書き）
    ├── source.go       # ParseSourceDirs / ExpandSourceDirs（source_dirs のグロブ・`~`・環境変数展開の共通実装）
    ├── background_builder.go # BackgroundBuilder（取り込みを裏で1本だけ動かし、検索が続いても間隔を空ける。ADR-0330）
    ├── source_archive.go # PrepareSources（取り込み元のログを source_archive/ へコピーし、元が消えたらコピーを読ませる。ADR-0324）
    ├── source_presence.go # SplitMissing / MarkUnreadable（見つからない取り込み元が、消えたのか今は確かめられないのかを分ける。ADR-0325）
    ├── cache_path.go   # CacheDBPath（$GKILL_HOME/caches/plugin_cache/<user>/<plugin>/cache.db の解決）
    ├── sqlite_uri.go   # SQLiteFileURI（DB のパスを SQLite の file: URI にする。`#`・`%`・`?` をエスケープする。本体と同じ sqliteuri の規則）
    ├── i18n.go         # プラグインの多言語対応。言語は config.json の `language`、空なら OS の言語、対応する7言語でなければ英語
    ├── i18n_windows.go / i18n_other.go # OS の言語の取得（OS 別）
    ├── locales/        # SDK 自身の文言（設定画面・会話表示・スキャンの警告）の7言語の JSON
    ├── log.go          # LogWarn / LogError（stderr のプレフィックス行 + gkill_log）と LogInfo / LogDebug（gkill_log だけ）
    ├── plugin_log.go   # Run() が開く $GKILL_HOME/logs/gkill_plugin_<name>*.log（レベル・回転は本体から環境変数で継ぐ。ADR-0313）
    ├── sdk_test.go     # Run() ループのテスト（TestRunLoop_* 22本 + 型別データの受け渡し）
    ├── build_cache_test.go # 単独モード（runBuildCache）と同梱プラグインが BuildCache を設定しているかのスキャン
    ├── match_words_test.go # Query.MatchText のテスト
    ├── find_query_test.go # find_query・words_skip_id_match の受け取りと MatchID / IDMatcher / MatchRep（ADR-0318）
    ├── source_test.go  # ParseSourceDirs / ExpandSourceDirs のテスト
    ├── user_data.go    # 取り込み元のデフォルトの場所（$GKILL_USER_DATA の下）と、そのフォルダの作成（ADR-0327）
    ├── user_data_test.go # その展開・作成と、同梱プラグインがそろっていること
    ├── source_glob_test.go # ワイルドカードの展開が go-zglob と同じ結果になり、必要なフォルダだけを読むこと
    ├── background_builder_test.go # 取り込みの間隔と、設定を保存した後の取り込み
    ├── source_archive_test.go # PrepareSources のテスト
    ├── source_presence_test.go # SplitMissing のテスト
    ├── cache_path_test.go # CacheDBPath のテスト
    ├── timezone.go     # Android で time.Local を端末のゾーンへ直す（Run の最初。ADR-0319）
    ├── timezone_test.go # その差し替えと、直せないときに UTC のまま続けること
    ├── plugin_log_test.go # gkill_log へのログ（保存先・静的フィールド・stderr だけへの退避・stdout に余計な出力が無いこと）
    ├── config_test.go  # EnsureConfig のテスト（4本）
    ├── i18n_test.go    # 多言語対応のテスト
    ├── i18n_testmain_test.go # テストのあいだ OS の言語を日本語に固定する（chatview/ と configview/ にも同じ名前のファイルがある）
    ├── ABOUT_TEST.md   # テスト仕様
    ├── sdktest/drive.go # プラグインのテスト用（抜き差しできるドライブの代わり）。本体からは import しない
    ├── attachment.go   # 写真・動画の添付（Content / Attachment / AttachmentBody と、頼まれた範囲の切り出し。ADR-0328）
    ├── attachment_test.go
    ├── chatview/       # 会話形式の Kyou 本文 HTML（AI チャット系6本と Twitter が使う。ADR-0315）
    │   ├── chatview.go # Message / Block の共通モデルと Render / RenderNotFound / FormatDuration / SummaryLine
    │   ├── head.go     # head（CSS 変数・テーマ追従・gkill_iframe_size のサイズ通知）の唯一の実装
    │   ├── text.go     # RenderText — コードフェンスとインラインコードだけを描き、他はエスケープ
    │   ├── images.go   # 画像と動画（添付か data:。折りたたみも。ADR-0326・ADR-0328）
    │   ├── chatview_test.go
    │   ├── images_test.go
    │   ├── i18n_testmain_test.go
    │   └── text_test.go
    └── configview/     # 設定画面 HTML（同梱プラグイン12本が使う。ADR-0316）
        ├── configview.go # Page / Status / Progress / Row / Notice / Item / Section / Table / ConfigFile のモデルと Render / MissingPatterns / ErrorNotice
        ├── head.go     # head（CSS 変数の明暗2組・OS 配色への追従・gkill_theme の受信）の唯一の実装
        ├── form.go     # Form / Field と保存スクリプト（gkill_plugin_config / gkill_plugin_config_result）の生成
        ├── text.go     # Prose（`code` と **強調** だけ描く）/ Count / FormatUnix / FormatTime / SampleJSON / SourceDirsNote
        ├── configview_test.go
        ├── form_test.go
        ├── i18n_testmain_test.go
        └── text_test.go
```

## プラグイン SDK の使い方

プラグイン作者は `sdk.Run(sdk.Handler{...})` を呼び出すだけでよい。

```go
import sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"

func main() {
    sdk.Run(sdk.Handler{
        RepName: "MyPlugin",  // manifest.json の rep_name と一致させること

        FindKyous: func(ctx context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
            // 外部データソースから Kyou を取得して返す（必須）
        },

        GetContentHTML: func(ctx context.Context, kyouID string, cfg sdk.Config) (string, error) {
            // Kyou 詳細ビューの HTML を返す（省略可、デフォルト実装あり）
            // 写真・動画を付けるときは、代わりに GetContent と OpenAttachment を書く（src/plugins/README.md）
        },

        GetConfigHTML: func(ctx context.Context, cfg sdk.Config) (string, error) {
            // プラグイン設定フォームの HTML を返す（省略可）
        },

        PostConfig: func(ctx context.Context, form map[string]string, cfg sdk.Config) (sdk.Config, error) {
            // フォームデータを受けて設定を更新する（省略可、デフォルトで JSON 保存）
            // この時点では config.json はまだ書かれていない。保存した設定での取り込みは ConfigSaved で始める
        },

        ConfigSaved: func() {
            // config.json を書き終えた後に呼ばれる（省略可）。BackgroundBuilder なら RunNow を渡す
        },

        GetGPSLogs: func(ctx context.Context, q sdk.GPSLogQuery, cfg sdk.Config) (sdk.GPSLogPage, error) {
            // 期間内の GPS ログを返す（manifest.json の provides に "gpslog" を書いたときのみ必須）
            // q.Limit を必ず守ること。無視するとgkill側の受信バッファ(32MB)を超える
        },
    })
}
```

## 通信プロトコル

gkill サーバーとプラグインプロセスは **stdin/stdout 改行区切り JSON** で通信する。

| コマンド | 方向 | 説明 |
|---|---|---|
| `ping` | gkill → plugin | 動作確認 |
| `close` | gkill → plugin | プロセス終了 |
| `get_rep_name` | gkill → plugin | Rep 表示名取得 |
| `find_kyous` | gkill → plugin | Kyou 検索（クエリ付き） |
| `get_kyou` | gkill → plugin | 特定 Kyou 取得（ID 指定） |
| `get_content_html` | gkill → plugin | 詳細 HTML 取得（kyou_id 指定） |
| `get_attachment` | gkill → plugin | 本文に付いた写真・動画の中身を一部分ずつ取得（kyou_id・key・位置・大きさ指定。ADR-0328） |
| `get_config_html` | gkill → plugin | 設定フォーム HTML 取得 |
| `post_config` | gkill → plugin | 設定フォームデータ保存 |
| `get_gps_logs` | gkill → plugin | 期間内の GPS ログ取得（`provides` に `gpslog` があるプラグインのみ。ページングあり） |

起動引数:
- `--gkill-plugin-dir <path>` — プラグイン専用ディレクトリ（config.json を保存する場所）
- `--gkill-user-id <id>` — リクエスト元ユーザー ID
- `--gkill-protocol-version <version>` — プロトコルバージョン（現在は `"1"`）
- `--gkill-build-cache` — stdio ループに入らず `Handler.BuildCache` を同期で1回呼んで終了する（`gkill_server generate_plugin_cache` が使う）。stdout に結果行 `built` / `no_cache` を1行だけ書く

同梱プラグインは、これとは別に `--gkill-print-config` を受け付ける。デフォルトの `config.json` を stdout に書いて終了する（`gkill_server setup` が使う）。
SDK の機能ではなく、各プラグインの `main` が `sdk.Run` を呼ぶ前に処理する。

## 型別データ・付随データ

`manifest.json` の `provides` に種別を書くと、`sdk.Kyou` の `Typed` / `Tags` / `Texts` /
`Notifications` が gkill 本体の型別リポジトリに載る。

```go
sdk.Kyou{
    ID: "...", DataType: "kc", RelatedTime: t, UpdateTime: t,
    Tags:  []string{"fitbit"},
    Typed: &sdk.TypedData{KC: &sdk.KC{Title: "歩数", NumValue: "12345"}},
}
```

`Typed` に非nilにしてよいのは高々1つ。型別データは ID も時刻も持たず、親の Kyou からコピーされる。
`provides` を書かないプラグインでは何も登録されない（従来どおりの動作）。

詳細は [`documents/reverse/plugin-system.md`](../../../../documents/reverse/plugin-system.md) の14章。

## プラグインの配置場所

```
$GKILL_HOME/
└── plugins/
    └── {userID}/
        └── {plugin_name}/
            ├── manifest.json     # プラグインメタ情報
            ├── {executable}      # ビルド済みバイナリ（OS/アーキテクチャ別）
            └── config.json       # 設定ファイル（自動生成）
```

## 関連資料

- プラグイン実装例: [`src/plugins/`](../../../plugins/README.md)
- プラグインシステム設計: [`documents/reverse/plugin-system.md`](../../../../documents/reverse/plugin-system.md)
