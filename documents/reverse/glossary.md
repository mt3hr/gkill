# gkill 用語集

gkill で使われる独自用語・略称・概念の定義集。コードベース・ロケールファイル・開発者からの情報に基づく。

## 1. アプリケーション名・基本概念

| 用語 | 説明 | 由来 |
|------|------|------|
| **gkill** | ライフログアプリケーション。人生の出来事（メモ、ブックマーク、タスク、気分、支出、打刻、ファイル、Gitコミット等）を記録・閲覧する | "gkill is not a lifelogging application" / gyou to kyou infinity lifelogger |
| **Kyou** | 全データ型の集約ビュー表現。`DataType` フィールドで具体的な型を識別する。API レスポンスで統一的に返却される基底エンティティ | 今日、共、況、狂 |
| **Append-Only** | gkill のデータ更新方式。レコードの UPDATE/DELETE を行わず、同一 ID で新しいレコードを INSERT する。`UPDATE_TIME` が最新のレコードが有効データとなり、過去のバージョンは履歴として保持される | — |

## 2. データ型（Kyou サブタイプ）

### 主要データ型

| 用語 | UI表示名 | 説明 | 由来 |
|------|---------|------|------|
| **Kmemo** | メモ帳 | テキストメモ。内容（`Content`）を自由記述で記録する | — |
| **KC** | 数値記録 | タイトル付き実数値（`NumValue`）を記録する汎用数値型。体重・回数・温度など任意の数値を追跡可能 | Super Kintore Counter（筋トレカウンター）の汎化 |
| **Lantana** | 気分 | 気分値（`Mood`）を 0〜10 のスケールで記録する | 日本語名「七変化」。花の色の変化が気分の変化を連想させることから。旧気分記録アプリ Lantana に由来 |
| **Mi** | タスク | タスク管理。ボード名（`BoardName`）でグルーピングし、期限（`LimitTime`）・開始/終了予定・チェック状態（`IsChecked`）を持つ | 未、みー |
| **Nlog** | 支出 | 支出記録。店名（`Shop`）・タイトル（`Title`）・金額（`Amount`）を記録する | yeNlog（日本円を記録する型） |
| **URLog** | ブックマーク | URL 記録。URL・タイトル・説明・ファビコン画像・サムネイル画像を保持する | URL + Log |
| **TimeIs** | 打刻 | 時間記録（打刻）。タイトル・開始時刻（`StartTime`）・終了時刻（`EndTime`）で状況を記録する。`EndTime` が null の場合は「実行中」状態 | Time is ??? |
| **IDFKyou** | ファイル | ファイル参照。対象リポジトリ名・ファイルパスを持ち、画像/動画/音声のフラグを保持する。`IsZip` フラグでZIPファイルかどうかを識別し、ZIPの場合はコンテキストメニューから内容閲覧が可能 | gkill ID allocate to File |
| **ReKyou** | リポスト | 既存 Kyou の再投稿。`TargetID` で参照先の Kyou を指定する | Re（再）+ Kyou |
| **MiReKyou** | リポストタスク | 既存 Kyou をタスク化したもの。`TargetID` で参照先の Kyou を指定し、Mi と同じボード名・期限・開始/終了予定・チェック状態を持つ。タイトルは持たず、表示は参照先 Kyou をそのまま描画する | Mi + ReKyou |

### 外部データ取り込み型

| 用語 | 説明 |
|------|------|
| **GitCommitLog** | ローカル Git リポジトリからコミットログを読み取ってキャッシュする型。コミットメッセージ・追加行数（`Addition`）・削除行数（`Deletion`）を含む |
| **GPSLog** | GPX ファイルから GPS 位置情報を読み取る型 |
| **PluginKyou** | 外部プラグインバイナリが提供する Kyou。`DataType` はプラグイン定義による（例: `chatgpt_conversation`, `claude_conversation`, `claude_code_turn`, `codex_turn`）。コンテンツ表示は `GetContentHTML` が返す HTML を iframe (srcdoc) で描画する |
| **PluginRepository** | プラグインバイナリをサブプロセスとして起動し stdio 改行区切り JSON で通信するリポジトリ実装（`src/server/gkill/dao/reps/plugin_repository_impl.go`）。`RepType` を持たず4層パターンにも属さない |
| **PluginManager** | ユーザごとにプラグインディレクトリをスキャンし、`manifest.json` を持つものを `PluginRepository` として登録する（`src/server/gkill/dao/plugin_manager.go`） |
| **PluginManifest** | プラグインのメタデータ（`protocol_version`, `name`, `version`, `description`, `data_type`, `rep_name`, `executable`, `min_gkill_version`, `provides`, `emits_kyou` の10フィールド）。`name` はディレクトリ名と一致させる。同梱プラグイン11本（antigravity / archived_git_commit_log / chatgpt / claudeai / claudecode / codex / fitbit / gemini / google_locationhistory / healthconnect / vrchat）はバイナリに `//go:embed` しており `--gkill-print-manifest` で出力できる（`--gkill-print-config` でデフォルトの `config.json` も出せる）。`gkill_example` は埋め込みもフラグも持たない |
| **プラグインディレクトリ** | `$GKILL_HOME/plugins/{userID}/{pluginName}/` — manifest.json・実行ファイル・`config.json` を格納するディレクトリ |
| **plugin_cache** | プラグインの SQLite3 キャッシュの保存先。`$GKILL_HOME/caches/plugin_cache/{userID}/{pluginName}/cache.db`。プラグインディレクトリではなく gkill のキャッシュディレクトリ配下にあるため `clear_cache plugin` で削除でき、`generate_plugin_cache` で稼働中サーバ無しに同期構築できる（プラグインを `--gkill-build-cache` で単独起動）。外したプラグインの分は30日後に自動で消える（ADR-0232） |
| **source_dirs** | プラグインの `config.json` で取り込み元フォルダを指定するキー。グロブ・`~`・環境変数を展開し、検索のたびに読み直される |

### メタデータ型

| 用語 | UI表示名 | 説明 |
|------|---------|------|
| **Tag** | タグ | 任意の Kyou に紐づくタグ。`TargetID` で対象 Kyou を参照する |
| **Text** | テキスト | 任意の Kyou に紐づくテキスト注釈。`TargetID` で対象 Kyou を参照する |
| **Notification** | 通知 | 任意の Kyou に紐づく通知情報。通知日時（`NotificationTime`）・内容（`Content`）・通知済みフラグ（`IsNotificated`）を持つ |

## 3. 画面・ページ名

| 用語 | UI表示名 | ルート | 説明 | 由来 |
|------|---------|-------|------|------|
| **Login** | ログイン | `/` | ログイン画面。ルート直下に割り当てられている | — |
| **KFTL** | メモ帳 | `/kftl` | テキストベース記録入力画面。KFTL 構文（後述）を使って複数データ型を一括入力できる | Key Fairy Textbase Lifelogger。記録導線を「あける」鍵開けの妖精 |
| **Rykv** | ライフログビュー | `/rykv` | メインの閲覧・検索画面。タイムライン形式でKyouを表示し、Dnote（集計）や Ryuu（関連情報）も統合 | RYuuKyouViewer。流れるように見える（タイムライン無限スクロール）、留める、龍のように（歴史と知を連想） |
| **Mi** | タスク | `/mi` | タスク管理画面。ボード形式で Mi を表示し、チェック状態のフィルタ・ソート・共有機能を提供 | — |
| **Kyou** | 記録 | `/kyou` | 1件の記録の詳細を表示する画面 | — |
| **Mkfl** | 打刻メモ帳 | `/mkfl` | 上半分がメモ帳（KFTL の入力欄）、下半分が実行中の打刻（TimeIs）の一覧になっている画面 | Master Key Fairy Lifelogger。記録導線を「あける」鍵開けの妖精 |
| **Playing** | 実行中 | `/playing` | 稼働中の TimeIs（`EndTime` が null）を一覧表示する画面。状況キーワードやタグで絞り込み可能。**かつて `plaing` と綴っていたが 2026-09-08 に `playing` へリネームした**（下記参照） | 旧綴り `plaing` は Playing と Plain のミックス造語だった <!-- retired-spelling-ok --> |
| **Dashboard** | ダッシュボード | `/dashboard` | 特定日の記録を俯瞰する日次サマリー画面。DnoteView・GPSLogMap・KyouListView（MI一覧）を1画面に集約し、日付ナビゲーションで過去日のデータも確認できる | — |
| **Rudbeckia** | ポート | `/rudbeckia` | 4画面（ライフログ・タスク・ダッシュボード・実行中）をフローティングウィンドウとして並べて開ける単一画面 | 植物ルドベキア |
| **SimpleRecordView** | 記録ビュー | `/simple_record_view` | 1列の一覧とカレンダー、キーワード・記録分類・タグの検索条件だけに絞った閲覧画面。新しいアカウントが最初に開く。デフォルトの画面が記録ビューの状態を「シンプル表示」、それ以外を「詳細表示」と呼ぶ（[ADR-0423](../adr/0423-simple-record-view-is-a-separate-implementation.md)） | — |
| **Saihate** | さいはて | `/saihate` | 記録だけに特化した画面。他画面への遷移ができない。「さいはてでも記録ができる」がコンセプト | 「最果て」。主にスマホのロック画面からアクセスする用途 |

### Rykv 内の機能ビュー

| 用語 | UI表示名 | 説明 | 由来 |
|------|---------|------|------|
| **Dnote** | 集計ビュー | データ集計・分析機能。Predicate（条件）でフィルタし、KeyGetter（集計キー）でグルーピングし、AggregateTarget（集計対象）で集計する | Daily Record summary Notebook |
| **Ryuu** | 関連情報 | 表示中の Kyou と時刻が近い関連 Kyou を表示する機能。検索範囲（n時間）と抽出条件を指定可能。時刻でなく、内容の似た Kyou を出す行も作れる（[ADR-0126](../adr/0126-similar-records-are-a-search-condition.md)） | 流、龍 |
| **HTML 出力** | HTML エクスポート | いまの列（Rykv / Mi）の検索結果・メディア・設定を埋め込んだ単一 HTML（または HTML ＋ 同名フォルダ）を作る機能。共有リンクと違い gkill が動いていなくても開け、通信もしない（地図だけ例外）。入口は共有ダイアログ | — |

### 認証不要ページ

| ルート | 説明 |
|-------|------|
| `/shared_page` | 共有リンクから Kyou / タスクを閲覧する画面（認証不要）。`view_type` に応じて内部で振り分ける |
| `/shared_mi` | 旧・共有タスク閲覧URL。実体は `/shared_page?share_id=…` へのリダイレクタ |
| `/set_new_password` | パスワードリセットリンクから新パスワードを設定する画面 |
| `/register_first_account` | 初回起動時のアカウント登録画面（旧パス `/regist_first_account` は vue-router がリダイレクト） |

> `/shared_rykv` はサーバ側（`serve.go`）では SPA が配信されるが、
> `src/client/router/index.ts` に対応するルート定義が無い。

## 4. KFTL 構文

KFTL（Key Fairy Textbase Lifelogger）は、テキストで複数のデータ型を一括入力するための独自フォーマット。行頭のプレフィックスでデータ型を判別する。

### プレフィックス一覧

プレフィックスは**日本語と ASCII の2系統**があり、サーバ側パーサ（`kftl_factory.go`）と
クライアント側の行ラベルの分類器（`kftl-prefixes.ts`）のどちらも両方を受け付ける。

| 日本語 | ASCII | データ型 | 説明 |
|---|---|---------|------|
| （なし） | （なし） | Kmemo | デフォルト。プレフィックスなしの行はテキストメモとして扱われる |
| `。` | `#` | Tag | タグを追加する。`。タグ名` の形式 |
| `ーー` | `--` | Text | テキスト注釈の開始/終了。`ーー` で囲まれた範囲がテキスト |
| `？` | `?` | RelatedTime | 関連時刻を指定する。`？時刻` の形式 |
| `？？` | `??` | Repeat | 繰り返し。同じ記号で開いて閉じるブロックで、中に [条件（毎週・毎月など）] → [回数か終了日] → [すでに同じ記録がある回も作るか] → [起点の日時] を1行ずつ書く。書いた記録を、その回数ぶんまとめて作る |
| `、` | `,` | Split | 区切り。現在のステートメントを終了し、次のステートメントを開始する |
| `、、` | `,,` | SplitNextSecond | 区切り＋時刻の `AddSecond` を +1 する |
| `ーか` | `/num` | KC | 数値記録の開始。後続行でタイトル → 数値を入力 |
| `ーみ` | `/mi` | Mi | タスクの開始。後続行でタイトル → [ボード名] → [開始予定] → [終了予定] → [期限] を入力 |
| `～～` | `~~` | MiReKyou | 既存の記録をタスク化。同じ記号で開いて閉じるブロックで、中に [ボード名] → [開始予定] → [終了予定] → [期限] とタグを書く（タイトル行は無い） |
| `ーら` | `/mood` | Lantana | 気分値の開始。後続行で気分値（0〜10）を入力 |
| `ーん` | `/expense` | Nlog | 支出の開始。後続行で店名 → タイトル → 金額を入力 |
| `ーう` | `/url` | URLog | ブックマークの開始。後続行でタイトル → URL を入力 |
| `ーた` | `/start` | TimeIs Start | TimeIs 開始のみ（`StartTime` を設定、`EndTime` = null） |
| `ーえ` | `/end` | TimeIs End | タイトル指定で実行中の TimeIs を終了する |
| `ーいえ` | `/end?` | TimeIs End If Exist | 存在する場合のみ TimeIs を終了する |
| `ーたえ` | `/endt` | TimeIs End By Tag | タグ名指定で実行中の TimeIs を終了する |
| `ーいたえ` | `/endt?` | TimeIs End By Tag If Exist | タグ名指定で、存在する場合のみ TimeIs を終了する |
| `ーち` | `/timeis` | TimeIs | 開始と終了を同時に設定する（`StartTime` + `EndTime` 両方を記録） |
| `！` | `!` | Save | 保存実行。パースを終了してリクエストを実行する |

> クライアント側では日本語プレフィックスは**固定リテラルではなく i18n キー経由**で解決される
> （`kftl-prefixes.ts` の `matches_exact(line_text, i18n_key, ascii_prefix)`）。
> つまりロケールによって変わりうる。ASCII 側は固定。

### KFTL パーサの主要コンポーネント

| コンポーネント | 説明 |
|---------------|------|
| **kftlFactory** | 行頭プレフィックスから `KFTLStatementLine` の種別を決定するファクトリ。`prevLineIsMetaInfo` フラグで行の文脈を管理する |
| **KFTLStatement** | KFTL テキスト全体をパースし、リクエストを生成・実行する（Go）。`prepareRequests`（行の解釈 → 全行の適用 → 繰り返しの展開）を `Analyze`（`/api/parse_kftl_text`。書かない）と `GenerateAndExecuteRequests`（`/api/submit_kftl_text`）が共有する。TS 側の同名クラスは行ラベルの分類器だけ（[ADR-0507](../adr/0507-kftl-single-implementation-on-server.md)）。保存マーカー「！」の行は値の行に数えず、内容の無い記録・付ける相手の無いメタ情報・読めない予定日時は `ValidateContent` で書く前に行別エラーにする（[ADR-0508](../adr/0508-kftl-blank-records-are-input-errors.md)） |
| **KFTLStatementLine** | 各行の処理を担当するインタフェース。データ型ごとに実装がある |
| **KFTLRequest / KFTLRequestMap** | パース結果のリクエスト（Go のみ）。ID ベースでグルーピングされ、`DoRequest()` で temp rep へ積み、最後に `CommitTx` で確定する |

## 5. アーキテクチャ用語

| 用語 | 説明 |
|------|------|
| **Repository 4層パターン** | 各データ型のデータアクセスを4層で実装するパターン: (1) `*_repository.go`（インタフェース定義） → (2) `*_repository_sqlite3_impl.go`（SQLite3 直接アクセス） → (3) `*_repository_cached_sqlite3_impl.go`（キャッシュ付きラッパー） → (4) `*_repository_temp_sqlite3_impl.go`（トランザクション用一時リポジトリ） |
| **GkillRepositories** | ユーザ別の全リポジトリ集約構造体。読み取り用（`XxxReps` = 複数リポジトリの集約）と書き込み用（`WriteXxxRep` = 単一リポジトリ）を保持する |
| **GkillDAOManager** | 全 DAO の中央管理。`GetRepositories()` でユーザ別リポジトリを取得し、`GetTempReps()` でトランザクション用一時リポジトリを管理する |
| **GkillServerAPI** | HTTP API ハンドラ。gorilla/mux で全エンドポイント（108件）を提供する。`gkill_server_api/` パッケージ（handle_*.go 140ファイル）に分割実装 |
| **TempReps** | KFTL パース時のトランザクション用一時リポジトリ。`CommitTX` で本リポジトリに反映、`DiscardTX` で破棄する |
| **Rep / 記録保管場所** | データ保存先の SQLite3 ファイル。ユーザ・デバイス・データ型ごとに割り当てられる |
| **RepType / 記録タイプ** | リポジトリの分類。メモ、打刻、支出、数値記録、タスク、気分、ブックマーク、リポスト等 |
| **LatestDataRepositoryAddress** | 各 ID の最新レコードがどのリポジトリに格納されているかを示すキャッシュ。検索時の `OnlyLatestData` フィルタで使用 |
| **DVNF** | DeVice Name Folder Naming Framework。ファイルのバージョン管理とコピー・移動を行う CLI ユーティリティ。`gkill_server dvnf copy/get/move` コマンドで呼び出す |

## 6. 設定用語

| 用語 | UI表示名 | 説明 |
|------|---------|------|
| **Device / プロファイル** | プロファイル | デバイスや利用環境の設定単位。PC・スマートフォン・Wear OS 等のプロファイルを使い分けられる |
| **ApplicationConfig** | 設定 | ユーザ別のアプリケーション設定。UI テーマ・デフォルト表示日数・テンプレート・構造定義等を含む。`dashboard_json_data` フィールドでダッシュボード設定、`playing_timeis_json_data` フィールドで実行中検索条件、`saved_find_query_json_data` フィールドで保存済み検索条件も保持する |
| **DashboardConfig** | ダッシュボード設定 | ダッシュボード画面の表示設定クラス（`src/client/classes/datas/config/dashboard-config.ts`）。`dashboard_mi_find_kyou_query`（MI一覧の検索条件）と `dashboard_dnote_find_kyou_query`（Dnoteビューの検索条件）の2つの `FindKyouQuery` を保持する。`ApplicationConfig.dashboard_json_data` にJSON文字列として格納される |
| **dashboard_json_data** | — | `APPLICATION_CONFIG` テーブルの KEY として使用されるキー名。`DEVICE='ALL'`（デバイス非依存）で保存され、DashboardConfig の JSON 文字列を VALUE に格納する。`ignoreDeviceNameConfigKey` リストに含まれるため、デバイス固有設定の上書きを受けない |
| **PlayingTimeIsConfig** | 実行中検索条件 | playing検索（Kyou付随の実行中表示・実行中画面・KFTLの/end系終了候補検索）のカスタム検索条件クラス（`src/client/classes/datas/config/playing-time-is-config.ts`）。`playing_timeis_find_kyou_query`（`FindKyouQuery \| null`）を1本保持し、null は「未設定＝従来どおり全リポジトリ対象」を表す。適用の実体は `generate_playing_timeis_query()`（`src/client/classes/api/find_query/generate-playing-timeis-query.ts`）。Wear OS の `buildPlayingFindQuery`（`GkillApiClient.kt`）とサーバ内 KFTL（`kftl_timeis.go`）の playing 検索は別系統のため、この設定は Web クライアントにだけ適用される |
| **playing_timeis_json_data** | — | `APPLICATION_CONFIG` テーブルの KEY（`PLAYING_TIMEIS_JSON_DATA`）として使用されるキー名。`DEVICE='ALL'`（デバイス非依存）で保存され、PlayingTimeIsConfig の JSON 文字列を VALUE に格納する。`ignoreDeviceNameConfigKey` リストに含まれる |
| **SavedFindQueryConfig** | 検索条件 | 保存済み検索条件クラス（`src/client/classes/datas/config/saved-find-query-config.ts`）。`saved_rykv_find_kyou_querys`（ライフログ用）と `saved_mi_find_kyou_querys`（タスク用）の2つの名前付き検索条件リストを保持する。各アイテムは `{id, title, find_kyou_query}`（Ryuu の関連情報クエリと同形式）。設定画面の「検索条件」ボタン → 「検索条件」ダイアログ（`edit-saved-find-query-dialog.vue`）の「検索ショートカット」セクション → 種別別の一覧管理ダイアログ（`edit-saved-find-query-list-dialog.vue`、1コンポーネント2インスタンス）で登録・更新・削除・並べ替えする。rykv/mi サイドバーの呼び出しFAB（0件時非表示）から選択すると `apply_saved_query()` がサイドバーへ適用する（query_id は列側を維持。ホットリロードONなら自動検索、OFFなら検索ボタンで実行） |
| **saved_find_query_json_data** | — | `APPLICATION_CONFIG` テーブルの KEY（`SAVED_FIND_QUERY_JSON_DATA`）として使用されるキー名。`DEVICE='ALL'`（デバイス非依存）で保存され、SavedFindQueryConfig の JSON 文字列を VALUE に格納する。`ignoreDeviceNameConfigKey` リストに含まれる |
| **ServerConfig** | サーバ設定 | サーバ全体の設定。TLS・ポート番号・データディレクトリ・コマンドパス等 |
| **TagStruct** | タグ構造 | タグの階層構造定義。フォルダでグルーピングし、「最初からチェックを入れる」「チェックを外したら、このタグの記録を必ず隠す」等のオプションを持つ。各ノード（フォルダ・葉）は利用者が書く説明（`description`。MCP へ渡す運用メモ）を持てる（ADR-0632。6構造ツリー共通） |
| **RepStruct** | 記録保管場所構造 | リポジトリの構造定義 |
| **RepTypeStruct** | 記録分類構造 | リポジトリ型の分類定義（画面の表記は「記録分類構造」。2026-12-03 に「記録タイプ構造」から統一） |
| **KFTLTemplate** | テンプレート | KFTL 入力のテンプレート定義。テンプレート名と内容を持ち、Wear OS タイルからの入力にも使用される |
| **DeviceStruct** | プロファイル構造 | デバイスプロファイルの定義 |
| **MiBoardStruct** | — | タスクボードの構造定義。設定画面の「ボード構造」から並び順の変更と削除ができる（ボード名は実データ由来なので編集不可。フォルダ分けや表示名の変更もしない。ボードごとの説明だけは編集できる）。ApplicationConfig の `MI_BOARD_STRUCT` として全端末で共有される |

## 7. Dnote 集計システム用語

Dnote はデータ集計・分析機能。Predicate → KeyGetter → AggregateTarget の3段階で処理する。集計要素として集計項目・集計リスト・トレンドグラフ・相関グラフの4種類を定義タブ内に配置できる。

### 処理コンポーネント

| 用語 | UI表示名 | 説明 |
|------|---------|------|
| **Predicate / 条件** | 条件 | フィルタリング条件。AND/OR/NOT の論理演算で組み合わせ可能。30+ 種類の具象クラスがある |
| **KeyGetter / 集計キー** | 集計キー | グルーピング基準。関連日・関連年月・関連曜日・タグ・データタイプ・タイトル・店名・気分値等から選択 |
| **AggregateTarget / 集計対象** | 集計対象 | 集計関数。件数・合計・平均・最大値・最小値を、支出額・気分値・作業時間・コード行数等に適用可能 |
| **DnoteTrendGraph / トレンドグラフ** | トレンドグラフ | 時系列集計グラフ。取得済み Kyou を `DnoteTrendAggregator`（`src/client/classes/dnote/dnote-trend-aggregator.ts`）が集計粒度（日/週/月）で時系列集計し、スパークライン（折れ線/棒）で表示する。集計項目・集計リストと並ぶ第3の集計要素。サーバーAPIを持たずクライアント側のみで完結する |
| **DnoteCorrelationGraph / 相関グラフ** | 相関グラフ | 2～10個の独立した指標を同じ粒度で集計し、Pearson／Spearmanの方向付き相関行列と散布図を表示する第4の集計要素。指標ごとに「記録が無い期間を0とみなす」（`missing_as_zero`。件数・合計の集計対象でだけ有効で、平均では保存時に外す）と「日をまたぐ打刻の計上先」（`timeis_span_policy`: `split` / `start` / `end`）を持つ。サーバーAPIを持たずクライアント側のみで完結する |

### Predicate の主なカテゴリ

| カテゴリ | 例 |
|---------|---|
| 論理演算 | AND, OR, NOT |
| データ型 | データタイプ一致 |
| テキスト検索 | メモ内容含む、タスクタイトル含む、支出タイトル含む、店名含む、打刻タイトル含む |
| 数値比較 | 気分値以上/以下、金額以上/以下、コード行数以上/以下 |
| タグ・時刻 | タグ名一致、指定曜日に関連する |

## 8. 共通フィールド用語

全 Kyou サブタイプが持つ共通フィールド。

| 用語 | 型 | 説明 |
|------|---|------|
| **ID** | string (UUID) | レコード識別子。Append-Only 方式のため**主キーではない**（同一 ID が複数行存在する） |
| **RepName** | string | 所属リポジトリ名 |
| **RelatedTime** | time.Time | 関連日時。時系列表示のソート基準として使用される。一部のデータ型（Mi, TimeIs, Notification）ではDBカラムとして存在せず、SQLクエリ内で他カラムから動的に導出される |
| **CreateTime** | time.Time | レコード作成日時 |
| **UpdateTime** | time.Time | レコード更新日時。Append-Only のバージョン識別子として機能する |
| **CreateApp** | string | 作成元アプリケーション名（例: "gkill", "wear_os_app"） |
| **CreateDevice** | string | 作成元デバイス（プロファイル）名 |
| **CreateUser** | string | 作成ユーザ名 |
| **UpdateApp / UpdateDevice / UpdateUser** | string | 更新元のアプリ・デバイス・ユーザ |
| **IsDeleted** | bool | 論理削除フラグ。`true` のレコードが INSERT されることで論理削除を実現する |
| **TargetID** | string | Tag / Text / Notification / ReKyou / MiReKyou が参照する対象 Kyou の ID |

## 9. その他の用語

| 用語 | 説明 |
|------|------|
| **ボード（Board）** | Mi（タスク）のグルーピング単位。UI 上では `ボード名` と表記される |
| **ブックマークレット** | ブラウザから URLog を直接追加するための JavaScript。ログイン時に専用セッションが自動作成される |
| **共有ページ** | 認証不要で Kyou やタスクを閲覧できる公開リンク。`ShareKyouListInfo` で検索条件を含む共有リンクを生成する |
| **同名フォルダ（sidecar）** | HTML 出力の2つめの形式。`foo.html` の隣に `foo/` を作り、メディアをそこへ置く。単一 HTML より軽いが、渡すときは2つを一緒に渡す。中のファイル名は内容ハッシュで、元のファイル名は使わない（[ADR-0713](../adr/0713-sidecar-file-names-are-content-hashes.md)） |
| **出力テンプレート** | HTML 出力の入れ物になる、第2の Vite ビルドで作る自己完結 HTML。`build/export/template.html` に置き（生成物で追跡しない）、Go の embed に載る。埋め込みはこの中の JSON を差し替えて行う（[ADR-0903](../adr/0903-export-shell-is-a-second-vite-build.md)） |
| **オレオレTLS** | 自己署名 TLS 証明書の生成機能。サーバ設定画面から生成できる |
| **ホットリロード** | データの自動再読み込み機能 |
| **FindQuery** | 検索クエリ。キーワード・日時範囲・タグ・データ型・デバイス等の複合条件で Kyou を検索する |
| **意味検索** | キーワード欄の「意味」（`FindQuery.SemanticText`）。言葉が一致しなくても、意味の近い記録を探す。文を数の並び（ベクトル）に変えるモデルを端末の中で動かし、ほかの条件で残った記録を、近さが下限以上のものへ絞る（下限は設定画面で変えられる。[ADR-0120](../adr/0120-semantic-search-threshold-and-visibility.md)）。モデルは `$GKILL_HOME/tools/semantic/`（`install_tools semantic` で入れる）、ベクトルは `$GKILL_HOME/caches/semantic_cache/{user_id}/` に置き、`generate_semantic_cache` だけが作る（[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)）。プラグインの記録では、開いたときに見えている本文も探す（[ADR-0133](../adr/0133-search-plugin-contents-as-displayed.md)） |
| **似た記録（類似検索）** | 1つの記録を起点に、内容の近い記録を探す（`FindQuery.SimilarKyouID`）。キーワード欄の「類似」、記録の右クリックの「類似検索」（ライフログビューでは右端の新しい列、ほかの画面ではダイアログで開く）、関連情報の「内容が似ている」の3か所で使う。作成済みのベクトルどうしを比べるので、モデルを読み込まない。文は文と、画像は画像とだけ比べる（[ADR-0126](../adr/0126-similar-records-are-a-search-condition.md)） |
| **サムネイルキャッシュ / 互換動画キャッシュ** | IDFリポジトリ配下の画像・動画から作る派生ファイル。`$HOME/gkill/caches/{thumb,video}_cache/{user_id}/{rep_name}/` に `{sha1(相対パス)}_{ファイルサイズ}_{W}x{H}.jpg`（縦横比を保つ `thumb_mode=fit` のときは `_fit.jpg` で終わる。動画は `_compat_720p.mp4`）の名前で保存される。専用の配信ルートは無く、`/files/{rep_name}/...?thumb=` 経由でのみ生成・配信される。rep名は利用者間で一意でないため、利用者IDを1階層挟んで混ざらないようにしている |
| **ZIPキャッシュ** | IDFKyouのZIPファイルを展開したキャッシュ。`$HOME/gkill/caches/zip_cache/{user_id}/{rep_name}/{sha1}_{サイズ}_{更新時刻}/` に保存される。利用者ID・リポジトリ名・**ZIPファイルの絶対パス**のSHA1・サイズ・更新時刻をキーとし、同一ファイルの再展開を回避する（差し替えると別のキーになる）。配信時は利用者のディレクトリを起点に固定するので、他人のキャッシュは読めない |
| **ZipEntry** | ZIP内のファイルエントリ情報。ファイル名・サイズ・パス等を含む。`/api/browse_zip_contents` のレスポンスとして返却される |
| **OnlyLatestData** | 検索フィルタ。同一 ID のレコードのうち `UpdateTime` が最新のもののみを返す。Kyou 本体だけでなく**付随するタグ・テキストにも同じ規則が適用される**ため、タグ名を書き換えたあとに旧タグ名で検索してもヒットしない（`find_filter.go` 各所と `find_kyou_context.go` の `isLatestData`） |
| **連鎖削除 (cascade delete)** | Kyou を削除したとき、付随する Tag / Text / Notification と、その Kyou を `TargetID` で参照している ReKyou / MiReKyou を幅優先でたどって一緒に論理削除する処理。サーバの1実装（`/api/delete_kyou_cascade` → `usecase.DeleteKyouCascade`）で、画面（`src/client/classes/cascade-delete-kyou.ts`）と MCP の `gkill_delete_kyou`（デフォルトで連鎖）が使う（ADR-0636）。探索（read）と削除（write）を完全に分け、Kyou 自身は**最後**に追加する。全件を1つの tx に追加し CommitTx で確定するので、全部消えるか何も消えないかのどちらか（ADR-0410）。深さ上限32（超過時 `ERR000451`）、応答の `deleted` に消した全件が返る |
| **セッション** | UUID ベースの認証トークン。有効期限は30日。Cookie に `session_id` を保持する。期限以外に、**パスワードを設定しなおすとそのユーザの全セッションが失効する**（他端末のログインも切れる） |
| **Argon2id** | パスワードの保存に使うメモリハードな鍵導出関数。gkill は `m=65536 KiB, t=3, p=4`、ソルト16バイト、鍵長32バイトで用いる。総当たりに必要な計算資源を引き上げ、`account.db` が流出しても資格情報にならないようにするのが目的 |
| **PHC文字列** | Argon2id の保存形式。`$argon2id$v=19$m=65536,t=3,p=4$<ソルト>$<ハッシュ>` のようにアルゴリズム・パラメータ・ソルトを値自身に含む。パラメータが保存値側にあるので、後からコストを変えても既存の値をそのまま検証できる |
| **パスワードリセットトークン** | パスワードを設定しなおすための単回使用の秘密（UUIDv4）。有効期限は72時間で `ACCOUNT.PASSWORD_RESET_TOKEN_EXPIRATION` に持つ。比較は constant-time。管理者の `/api/reset_password` か CLI の `reset_password` で発行する |
| **MCP サーバ** | AI 統合用 MCP サーバ。3バリアントが存在する。**Read専用**（`gkill_server mcp --kind read`、15ツール）・**Write専用**（`gkill_server mcp --kind write`、41ツール）・**ReadWrite統合**（`gkill_server mcp --kind readwrite`、46ツール）。いずれも共通のプラグインツール1つ（`plugin_tools.go` の `PLUGIN_TOOLS`）を含む。各バリアントは stdio（ローカル）/ HTTP（OAuth 2.1付きリモート）の2モードをサポート |
| **スキル（Skill）** | 利用者ごとに AI へ渡す手順書。Agent Skills と同じ形（フォルダ1つ = スキル1つ。frontmatter に `name` / `description` を持つ `SKILL.md` と、参考資料・スクリプト等の付属ファイル）で、`$GKILL_HOME/skills/<user_id>/<name>/` に置かれる。読み書きするのは gkill_server だけ（`dao/skills/`。API 6本）で、MCP は `gkill_get_skill_list` / `gkill_get_skill`（3サーバ）と `gkill_add_skill` / `gkill_update_skill`（write / readwrite）から、設定画面は一覧・表示・zip のダウンロード / zip か md のアップロード・スキル丸ごとの削除から使う。MCP の Skills 拡張に対応したクライアントへは、ツールを呼ばなくてもアプリのスキルとして並ぶ形でも配る（ADR-0640）。履歴は持たず、スクリプトはサーバで実行しない（ADR-0634） |
| **revision** | スキル内ファイルのバージョン。中身の SHA-256 の先頭16桁で、`gkill_get_skill` がファイルごとに返す。`gkill_update_skill`（`/api/write_skill_file`）で既存のファイルを書き換えるときに必須で、省くと新規作成の意味になり、既にあるファイルなら 409（`ERR000436`）で断られる。渡した revision が今の中身と食い違う（読んだ後に誰かが書き換えた）ときも 409（`ERR000437`）で、応答に今の revision を添える。読み直して差分を取り込んでから出し直す楽観ロック |

### 凍結された綴り

**現在、凍結している綴りは無い。** 綴り誤りを見つけたら互換を気にせず直してよい。
永続データや外部との取り決めに使われていた場合は、併せて旧綴りのデータを直す手順を `gkill_server migrate` に足すこと（[ADR-0224](../adr/0224-data-migration-runs-only-by-explicit-migrate.md)）。

| 綴り | 一般的な綴り | 現在の扱い |
|---|---|---|
| `plaing` / `Plaing` | playing | **リネーム済み**（2026-09-08、[ADR-0806](../adr/0806-fix-spellings-instead-of-freezing.md)）。互換は残していない。旧綴りが追跡ファイルに再び現れると `npm run verify_docs` が失敗する <!-- retired-spelling-ok --> |
| `agregate` | aggregate | **リネーム済み**。読み込み互換も撤去済み |

かつては「永続データまたは外部との取り決めに使われている綴りは凍結する」という判定基準を採っており、
`plaing` はその第1号だった（[ADR-0802](../adr/0802-freeze-plaing-spelling.md)。ADR-0806 が置き換え）。

## 10. 主要ファイルパス相互参照

用語・概念と実装コードの対応表。

### バックエンド（Go）

| 概念 | ファイルパス | 説明 |
|------|-----------|------|
| APIエンドポイント定義 | `src/server/gkill/api/gkill_server_api/gkill_server_api_address.go` | 全108エンドポイントのパス・メソッド・認証区分・ハンドラを1行1ルートで持つルート表（107 POST + 1 GET）。`serve.go` とテストハーネスがそのまま登録する定義元 |
| APIハンドラ（個別） | `src/server/gkill/api/gkill_server_api/handle_*.go` | 個別エンドポイントのハンドラ（handle_*.go 140ファイル、実装109 + テスト31） |
| アクセスログミドルウェア | `src/server/gkill/api/gkill_server_api/gkill_server_api_access_log.go` | gorilla/mux ミドルウェア。全HTTPリクエストのアクセスログを `ACCESS` レベルで記録 |
| リクエスト/レスポンス型 | `src/server/gkill/api/req_res/` | 全エンドポイントの入出力構造体（224ファイル） |
| エラーコード定義 | `src/server/gkill/api/message/error_codes.go` | ERR000001〜ERR000482 の定数定義（計441件。欠番41、うち37は存在しないエンドポイントのコードを削除した跡） |
| GkillError / GkillMessage | `src/server/gkill/api/message/` | エラー・メッセージ構造体 |
| KFTLパーサー | `src/server/gkill/api/kftl/` | KFTL テキストパース・リクエスト生成 |
| Embed（SPA埋め込み） | `src/server/gkill/api/embed.go` | `//go:embed embed` ディレクティブ |
| GkillDAOManager | `src/server/gkill/dao/gkill_dao_manager.go` | 全DAOの中央管理 |
| Repository インタフェース | `src/server/gkill/dao/reps/*_repository.go` | 各データ型のリポジトリインタフェース |
| SQLite3実装 | `src/server/gkill/dao/reps/*_repository_sqlite3_impl.go` | SQLite3直接アクセス層 |
| キャッシュ実装 | `src/server/gkill/dao/reps/*_repository_cached_sqlite3_impl.go` | インメモリキャッシュ層 |
| Temp実装 | `src/server/gkill/dao/reps/*_repository_temp_sqlite3_impl.go` | トランザクション用一時層 |
| パスワードのハッシュ化・検証 | `src/server/gkill/dao/account/password_hash.go` | Argon2id、資格情報とユーザIDの形式検証 |
| CLIコマンド・初期化 | `src/server/gkill/main/common/common.go` | Cobra サブコマンド・サーバー起動処理 |
| パスワード管理CLI | `src/server/gkill/main/common/password_admin.go` | `reset_password` サブコマンド、ローカル管理者セッションの発行 |
| CLIフラグ定義 | `src/server/gkill/main/common/gkill_options/option.go` | --gkill_home_dir 等のフラグとディレクトリ構成 |
| gkill_server エントリ | `src/server/gkill/main/gkill_server/main.go` | サーバーモード main() |
| Go モジュール定義 | `src/server/go.mod` | Go 1.26.12、モジュールパス |

### フロントエンド（TypeScript / Vue 3）

| 概念 | ファイルパス | 説明 |
|------|-----------|------|
| エントリポイント | `src/client/main.ts` | アプリ初期化（Vuetify, Router, i18n, v-long-press） |
| ルートコンポーネント | `src/client/App.vue` | テーマ管理・オーバーレイ・グローバルスタイル |
| ルート定義 | `src/client/router/index.ts` | 14ルートの定義 |
| HTML 出力のエントリポイント | `src/client/export-main.ts` | 出力したファイルの中で動く第2のエントリ。ルータは持たない（`export-router-stub.ts`）。i18n も1言語だけの実装（`export-i18n.ts`）へ差し替わる |
| HTML 出力の画面 | `src/client/pages/exported-kyou-page.vue` | 埋め込んだ JSON の `screen` の値に応じて `exported-rykv-view` / `exported-mi-view` を描く。列の中身は通常と同じ `rykv-columns-view.vue` / `mi-columns-view.vue` |
| GkillAPI シングルトン | `src/client/classes/api/gkill-api.ts` | バックエンド通信クライアント（約4,400行） |
| リクエスト/レスポンス型 | `src/client/classes/api/req_res/` | TypeScript 版入出力型（198ファイル） |
| データモデル | `src/client/classes/datas/` | Go構造体のTypeScriptミラー |
| DashboardConfig | `src/client/classes/datas/config/dashboard-config.ts` | ダッシュボード設定クラス（MI検索条件・Dnote検索条件） |
| PlayingTimeIsConfig | `src/client/classes/datas/config/playing-time-is-config.ts` | 実行中検索条件クラス（playing検索のカスタム条件） |
| SavedFindQueryConfig | `src/client/classes/datas/config/saved-find-query-config.ts` | 保存済み検索条件クラス（ライフログ用・タスク用の名前付き検索条件リスト） |
| 記録ビュー | `src/client/pages/simple-record-view-page.vue` | `/simple_record_view` ルートのページコンポーネント。中身は `pages/views/simple-record-view.vue`、検索条件の組み立ては `classes/simple-record-view-query.ts` |
| ダッシュボードページ | `src/client/pages/dashboard-page.vue` | `/dashboard` ルートのページコンポーネント |
| ダッシュボードComposable | `src/client/classes/use-dashboard-page.ts` | ダッシュボードページのComposable |
| EditSavedFindQueryDialog | `src/client/pages/dialogs/edit-saved-find-query-dialog.vue` | 設定の「検索条件」ダイアログ（検索ショートカット・実行中・ダッシュボードの3セクション） |
| EditSavedFindQueryListDialog | `src/client/pages/dialogs/edit-saved-find-query-list-dialog.vue` | 保存済み検索条件の一覧管理ダイアログ（`query_type` prop で rykv/mi の2インスタンス） |
| MiFindQueryEditorView | `src/client/pages/views/mi-find-query-editor-view.vue` | MI専用検索条件エディタビュー |
| MiFindQueryEditorDialog | `src/client/pages/dialogs/mi-find-query-editor-dialog.vue` | MI専用検索条件エディタダイアログ |
| KFTLパーサー（フロント） | `src/client/classes/kftl/` | フロントエンド版KFTL行分類器（53ステートメント型。`kftl_*/` 配下の具象クラス数）。行ラベル専用で、解釈と書き込みはサーバ（ADR-0507） |
| Dnote ユーティリティ | `src/client/classes/dnote/` | 集計機能ユーティリティ |
| Service Worker | `src/client/serviceWorker.ts` | PWA・キャッシュ・Push通知・Web Share Target |
| Vuetify 設定 | `src/client/plugins/vuetify.ts` | テーマカラー定義 |
| i18n 設定 | `src/client/i18n.ts` | 7言語の設定・読み込み |
| ロケールファイル | `src/locales/*.json` | ja, en, zh, ko, es, fr, de（1272キー/言語） |

### その他

| 概念 | ファイルパス | 説明 |
|------|-----------|------|
| MCP サーバー（Read） | `src/server/gkill/mcp/server_read.go` | 読み取り専用MCPサーバー（15ツール = 固有14 + プラグイン1、stdio/HTTP） |
| MCP サーバー（Write） | `src/server/gkill/mcp/server_write.go` | 書き込み専用MCPサーバー（41ツール = 書き込み31 + Read便利9 + プラグイン1、stdio/HTTP） |
| MCP サーバー（ReadWrite） | `src/server/gkill/mcp/server_readwrite.go` | 読み書き統合MCPサーバー（46ツール = 固有45 + プラグイン1、stdio/HTTP） |
| MCP プラグインツール | `src/server/gkill/mcp/plugin_tools.go` | 3サーバ共通の `gkill_get_plugin_list` と、`gkill_get_kyous` へプラグイン本文を埋める `inlinePluginContents`（読み取りのみ。`post_plugin_config` は公開しない） |
| MCP ログ | `src/server/gkill/mcp/access_log.go` | gkill_log 上の MCP のロガー。`logs/gkill_mcp_<kind>*.log` へ出し、レベルは `MCP_LOG` / 設定 / `--log` で制御 |
| MCP ヘルプ | `src/server/gkill/mcp/help_topics.go` | `gkill_get_mcp_help` の topic 本文（12件）。ツール説明は要約にとどめ、詳細はここから取り出す（ADR-0622 / 0632） |
| MCP 設定 | `src/server/gkill/mcp/config.go` | `$HOME/gkill/configs/gkill_mcp.json` の生成・読み込みと、フラグ > 環境変数 > ファイル > デフォルト値の優先順位 |
| Android APK | `src/android/` | WebView ラッパー + gkill_server バイナリ同梱 |
| Wear OS | `src/wear_os/` | phone_companion + watch_app（Gradle マルチモジュール） |
| ビルド設定 | `package.json` | npm scripts、依存関係、バージョン |
| Vite 設定 | `vite.config.ts` | ビルド設定・PWA・エイリアス |
| TypeScript 設定 | `tsconfig.app.json` | フロントエンド TypeScript 設定 |
| ESLint 設定 | `eslint.config.js` | リンター設定（flat config） |
| リバースドキュメント | `documents/reverse/` | 設計・仕様のリバースエンジニアリング文書群 |
| UML モデル | `documents/gkill_model.asta` | Astah UML モデル（ユースケース・クラス・ER等） |
| ユーザードキュメント | `documents/gkill_user_document.pdf` | エンドユーザー向けマニュアル |
