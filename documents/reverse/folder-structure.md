# フォルダ構成説明

## 概要

ソースコードの所在と、ビルド成果物の配置をまとめています。

## プロジェクトルート

```
gkill/
├── src/                    # ソースコード（詳細は後述）
├── documents/              # ドキュメント類（詳細は後述）
├── build/                  # 生成物の保存先（gitignore済み。丸ごと消してよい）
│   ├── web/                # フロントエンドビルド成果物（vite build 出力先。prepare_install が embed/html へコピーする）
│   ├── export_shell/       # HTML 出力用の画面部分のビルド成果物（第2の vite build 出力先）
│   ├── export/             # HTML 出力用の画面テンプレート（template.html。build_export_template.mjs が export_shell を1枚にまとめる。go:embed に載る）
│   ├── manual/             # 生成済みHTMLマニュアル（7言語×27ページ、go:embed対象。build_manuals が manual_src から生成する）
│   ├── test_bin/           # テスト用の gkill_server（build_test_server が go build -o で作る。E2E はこれだけを起動する）
│   ├── playwright/         # Playwright の実行結果（results/）と HTML レポート（report/）
│   └── installer/          # Windows インストーラーの作業場と出力（build_windows_installer）
├── public/                 # 静的アセット（favicon.ico等）
├── release/                # リリースビルド成果物（クロスコンパイル時に生成）
├── resources/              # リソースファイル
│   ├── manual_src/         # マニュアルの原稿（7言語 + _layout.html）。build_manuals.mjs の入力（生成先は build/manual/）
│   ├── pages/              # GitHub Pages の入口ページと読みもの2ページ（images/ は画像、texts/ は日本語以外の文章。言語ごとのページは組み立てるときに作る。公開は .github/workflows/pages.yml）
│   └── gkill_sample_data/  # サンプルデータ
├── .github/                # GitHub Actions ワークフロー
├── node_modules/           # npm依存パッケージ（git管理外）
├── index.html              # Vite のエントリHTML
├── export.html             # HTML 出力用の画面部分のエントリHTML（vite.export.config.ts が使う）
├── package.json            # npm設定・ビルドスクリプト定義
├── tsconfig*.json          # TypeScript設定
├── vite.config.ts          # Viteビルド設定
├── vite.export.config.ts   # HTML 出力用の画面部分のビルド設定（自己完結の単一HTMLを作る第2のビルド）
├── vitest.config.ts        # Vitest（クライアント）設定
├── vitest.config.tools.ts  # Vitest（src/tools/）設定
├── playwright.config.ts    # Playwright E2E設定
├── eslint.config.js        # ESLint flat config
├── env.d.ts                # 環境変数型定義
├── LICENSE                 # MIT ライセンス
├── LICENSES_DEPENDENCE     # 依存パッケージのライセンス一覧
├── AGENTS.md               # AIエージェント共通の規約の核（触る場所→必読スキルのルーティング表つき）
├── CLAUDE.md               # Claude Code の入口（@AGENTS.md を展開するだけの薄いラッパ）
├── .claude/skills/         # 領域別に必ず守る条件を書いた基準の資料（規約スキル14本。git追跡対象）
└── README.md               # プロジェクト説明（日本語）
```

## src/ — ソースコード

```
src/
├── ABOUT_TEST.md # テスト仕様の目次（サブディレクトリの ABOUT_TEST.md へのリンク）
├── client/       # フロントエンド（Vue 3 + TypeScript）
├── server/       # バックエンド（Go）
├── android/      # Android APKラッパー
├── wear_os/      # Wear OSアプリ（phone_companion + watch_app）
├── plugins/      # スタンドアロンプラグインバイナリ（examples/gkill_example, gkill_plugin_antigravity, gkill_plugin_archived_git_commit_log, gkill_plugin_chatgpt, gkill_plugin_claudeai, gkill_plugin_claudecode, gkill_plugin_codex, gkill_plugin_fitbit, gkill_plugin_gemini, gkill_plugin_google_locationhistory, gkill_plugin_vrchat）
├── locales/      # i18nリソース（7言語対応）
├── tools/        # ユーティリティスクリプト
├── installer/    # Windows インストーラー（windows/gkill.iss。Inno Setup の画面と呼び出しだけ。ADR-1004）と、Android の Termux 用の導入スクリプト（termux/）
└── README.md     # 実装資料への導線
```

### src/client/ — フロントエンド

Vue 3 + Vuetify 4 + TypeScript 6 で構成されたPWAフロントエンドです。

```
src/client/
├── App.vue                 # ルートコンポーネント
├── main.ts                 # エントリーポイント（Vuetify, Router, i18n登録）
├── export-main.ts          # HTML 出力の中で動く第2のエントリ（ルータ無し・1言語のみ）
├── export-i18n.ts          # 出力用の i18n（埋め込んだ1言語だけを持つ）
├── export-router-stub.ts   # 出力用の router の代わり（本体の router は file:// で開けなくする）
├── serviceWorker.ts        # PWAサービスワーカー（Workbox, Push通知, Web Share Target）
├── router/
│   └── index.ts            # ルーター定義（14ルート）
├── pages/                  # ルートページコンポーネント
│   ├── login-page.vue
│   ├── kftl-page.vue
│   ├── mi-page.vue
│   ├── rykv-page.vue
│   ├── kyou-page.vue
│   ├── mkfl-page.vue
│   ├── playing-time-is-page.vue
│   ├── dashboard-page.vue
│   ├── rudbeckia-page.vue
│   ├── simple-record-view-page.vue  # 記録ビュー（ADR-0423）
│   ├── saihate-page.vue
│   ├── set-new-password-page.vue
│   ├── register-first-account-page.vue
│   ├── shared-page.vue
│   ├── shared-mi-page.vue
│   ├── shared-rykv-page.vue
│   ├── exported-kyou-page.vue   # HTML 出力したファイルの中で開く画面
│   ├── views/              # ビューコンポーネント（226ファイル）
│   └── dialogs/            # ダイアログコンポーネント（125ファイル、browse-zip-contents-dialog.vue 含む）
├── i18n.ts                 # i18n設定（ja のみ静的、他6言語は動的import）
├── assets/                 # 画像等の静的アセット
├── classes/
│   ├── api/
│   │   ├── gkill-api.ts    # GkillAPI シングルトン（~4,500行、全API呼び出しを集約）
│   │   ├── hydrate.ts      # JSON→クラスインスタンスへの変換（any を使わない共通ヘルパー）
│   │   ├── find_query/     # 検索クエリビルダー
│   │   └── req_res/        # リクエスト/レスポンス型（202ファイル）
│   ├── datas/              # TypeScriptデータモデル（Go構造体のミラー）
│   ├── dnote/              # Dnote集計ユーティリティ（dnote-trend-aggregator.ts, dnote-predicate/ 等）
│   ├── dto/                # データ転送オブジェクト
│   ├── lantana/            # 気分値関連クラス
│   ├── kftl/               # KFTLパーサー（53ステートメント型）。行ラベル専用の分類器、解釈と書き込みはサーバ（ADR-0507）
│   ├── component-ref.ts    # ComponentRef 型（any を使うのはここだけにする）
│   ├── kyou-content-text.ts # Kyou の内容/IDのクリップボードコピー
│   └── use-*.ts            # Composition関数群（364ファイル）
├── __tests__/              # テスト
│   ├── e2e/                # Playwright E2E（run-e2e.mjs, free-port.mjs, auth.setup.ts 等）
│   ├── helpers/            # テストヘルパー
│   └── unit/               # Vitest ユニットテスト（api / classes / composables / datas / dnote / kftl）
└── plugins/
    └── vuetify.ts          # Vuetify設定（ライト/ダークテーマ）
```

### src/server/ — バックエンド

Go言語で実装されたHTTPサーバーです。`go.mod`はこのディレクトリに配置されています。

```
src/server/
├── go.mod                          # Goモジュール定義（github.com/mt3hr/gkill/src/server）
├── go.sum                          # 依存パッケージのチェックサム
└── gkill/
    ├── api/                        # API共通基盤
    │   ├── embed.go                # go:embed によるSPA埋め込み
    │   ├── embed/                  # 埋め込みリソース（ビルド時生成）
    │   │   ├── html/              # フロントエンドビルド成果物
    │   │   ├── i18n/locales/      # i18nリソース
    │   │   ├── manual/            # マニュアルHTML（7言語×27ページ）
    │   │   ├── export/            # HTML 出力用テンプレート（template.html）
    │   │   └── version.json       # バージョン情報
    │   ├── version.go              # バージョン情報取得
    │   ├── gkill_version_data.go   # バージョンデータ構造体
    │   ├── find_filter.go          # 検索フィルタロジック
    │   ├── find_filter_helpers.go  # 検索フィルタヘルパー
    │   ├── find_kyou_context.go    # 検索コンテキスト
    │   ├── tag_name_matcher.go     # タグ名の比較
    │   ├── tag_collection_plan.go  # タグをいつ・どう読むかの判断
    │   ├── find/                   # 検索クエリ構造体
    │   ├── semantic_search/        # 意味検索（対象の文の取り出し・近い記録への絞り込み・ベクトルの保存・似た記録・関わりのある記録。ADR-0118・0123・0125・0126・0127・0133）
    │   ├── message/                # メッセージ/エラー構造体
    │   ├── req_res/                # リクエスト/レスポンス構造体（230ファイル）
    │   ├── kftl/                   # KFTLパーサー（バックエンド側、50ステートメント型）
    │   │   ├── kftl_factory.go     # ファクトリ（ステートメント生成、日本語/ASCII両プレフィックス）
    │   │   └── *.go                # 各ステートメント型実装
    │   ├── gkill_plugin/           # プラグインプロトコル型
    │   │   ├── plugin_manifest.go  # PluginManifest（10フィールド）
    │   │   └── plugin_protocol.go  # PluginRequest / PluginResponse / PluginKyou
    │   └── gkill_server_api/       # HTTPハンドラ層（261ファイル）
    │       ├── serve.go            # HTTPサーバー起動・停止
    │       ├── close.go            # サーバー終了処理
    │       ├── gkill_server_api_address.go  # ルート表（111エンドポイント: 110 POST + 1 GET。パス・メソッド・認証区分・ハンドラの定義元）
    │       ├── auth.go             # セッション認証ヘルパー
    │       ├── auth_context.go     # AuthContext構造体（認証済みコンテキスト）
    │       ├── auth_middleware.go  # authMiddleware / authWithReposMiddleware
    │       ├── filter_local_only.go # ローカルアクセス制限フィルタ
    │       ├── same_pc_request.go  # 「同じ PC のブラウザから」の判定（パスワードなしログイン。ADR-0715）
    │       ├── gkill_server_api_rate_limit.go  # ログインなどの回数制限
    │       ├── utils.go            # ユーティリティ関数
    │       ├── web_push.go         # WebPush通知
    │       ├── gkill_server_api_access_log.go  # アクセスログミドルウェア
    │       └── handle_*.go         # 個別ハンドラ（1ファイル1ハンドラ、144ファイル）
    ├── plugin/                     # プラグイン作者向けSDK
    │   └── sdk/                    # sdk.Run / sdk.Handler / sdk.EnsureConfig
    │       ├── chatview/           # AI チャット系プラグインの本文 HTML（chatview.Message → HTML。head・チップ・折りたたみを1か所に。ADR-0315）
    │       └── configview/         # 同梱プラグイン12本の設定画面 HTML（configview.Page → HTML。head・保存スクリプト・進捗・フォームを1か所に。ADR-0316）
    ├── dao/                        # データアクセス層
    │   ├── gkill_dao_manager.go    # DAOマネージャ（ConfigDAOs + GkillRepositories管理）
    │   ├── plugin_manager.go       # プラグインディレクトリをスキャンしてPluginRepositoryを登録
    │   ├── config_da_os.go          # ConfigDAOs構造体（8つの設定DAO）
    │   ├── reps/                   # リポジトリインターフェース・実装
    │   │   ├── *_repository.go             # インターフェース定義
    │   │   ├── *_repository_sqlite3_impl.go        # SQLite3実装
    │   │   ├── *_repository_cached_sqlite3_impl.go # キャッシュ付き実装
    │   │   ├── *_repository_temp_sqlite3_impl.go   # テンポラリ実装
    │   │   ├── mi_re_kyou*.go              # MiReKyou（既存記録のタスク化、10ファイル）
    │   │   ├── plugin_repository.go        # プラグインリポジトリ インターフェース
    │   │   ├── plugin_repository_impl.go   # サブプロセス管理・stdio JSON通信
    │   │   ├── cache/              # LatestDataRepositoryAddress 等のキャッシュDAO
    │   │   └── rep_cache_updater/  # キャッシュ更新ロジック
    │   ├── skills/                 # スキル（利用者が AI 向けに書く SKILL.md と付属ファイル）のファイルストア（7ファイル。$HOME/gkill/skills/<user_id>/<name>/ を読み書きするのは gkill_server だけ。rep ではないので reps/ の4層に乗せない。ADR-0634）
    │   │   ├── store.go            # Store（スキルの一覧・読み取り・ファイル書き込み・zip での置き換え・削除）
    │   │   ├── path.go             # スキル名とスキル内パスの規則（先頭は英数字、Windows の予約名を拒否、ルートの外へ出ない joinWithin）
    │   │   ├── frontmatter.go      # SKILL.md の frontmatter（name / description）の解釈
    │   │   ├── inspect.go          # ファイルの revision（内容の SHA-256 の先頭16桁。楽観ロックの比較用）と UTF-8 判定
    │   │   ├── zip.go              # zip 取り込み（Thumbs.db 等 OS の管理ファイルは取り込まず ignored として返す）
    │   │   ├── errors.go           # 保存層の判定用のエラー（ハンドラが errors.Is でエラーコードへ変換する）
    │   │   └── store_test.go
    │   ├── unused_cache/           # 使われなくなったキャッシュを30日後に消す共通処理（日付の記録・削除・ロック。ADR-0232）。何が使用中かは unused_cache_remover.go と reps/unused_derived_cache.go が答える
    │   ├── sqlite3impl/            # SQLite3 接続と SQL 組み立ての共通ユーティリティ（sqlite3impl_util.go）と、SQLite の 'localtime' と Go の time.Local が一致するかの検査（localtime_check.go）
    │   ├── migration/              # データの形の更新の手順（番号つき。gkill_server migrate と setup だけが実行する。ADR-0224）
    │   ├── account/                # アカウントDAO
    │   ├── account_state/          # ログインセッション・アップロード履歴DAO
    │   ├── server_config/          # サーバー設定DAO
    │   ├── user_config/            # ユーザー設定・リポジトリ定義DAO
    │   ├── share_kyou_info/        # 共有設定DAO
    │   ├── gkill_notification/     # 通知ターゲットDAO
    │   └── hide_files/             # ファイル隠蔽ユーティリティ
    ├── usecase/                    # ビジネスロジック層（20ファイル）
    │   └── *.go                    # HTTP非依存のユースケース関数群
    ├── dvnf/                       # DVNF（DeVice Name Folder Naming Framework）
    │   ├── dvnf.go                 # DVNFコア（タイムスタンプベース命名）
    │   └── cmd/                    # DVNFコマンド（get/copy/move）
    ├── external_tools/             # 外部ツール（ffmpeg / ffprobe / vips）と意味検索のモデルを探す・入れる（dao/reps と install_tools サブコマンドの両方が使う。ADR-1006・ADR-1009）
    │   ├── external_tools.go       # 探す（$HOME/gkill/tools/ → PATH）
    │   ├── catalog.go              # 環境ごとの配布物の表（バージョンを固定した URL・大きさ・SHA-256）
    │   ├── download.go             # 取得・検証・展開
    │   ├── install.go              # 入れる・外す・状態
    │   └── semantic_model.go       # 意味検索のモデルを探す・読めるかを確かめる（$HOME/gkill/tools/semantic/）
    │   ├── semantic_image_model.go # 画像検索のモデルと llama-server を探す・入れる（$HOME/gkill/tools/semantic_image/。ADR-0123）
    │   ├── semantic_image_device.go # 画像の計算に使う装置（GPU か CPU）を選ぶ（ADR-0130）
    │   ├── semantic_text_device.go # 文の計算に使う装置を選ぶ。選ぶしくみは画像と共用（ADR-0136）
    │   ├── compute_threads.go      # 使う CPU の数を端末ごとに測って選ぶ（ADR-0132）
    ├── kyou_cursor/                # MCP のページの続きの位置（cursor）の読み書き。本体と mcp/ の両方が使う（ADR-0121）
    ├── semantic/                   # 意味検索のモデルを動かす（重みの読み込み・文の分割・計算。matrix_{amd64,arm64}.s は CPU のまとめ計算の命令。ADR-0118）。gguf.go は llama-server 用の形式への変換（ADR-0136）
    ├── semantic_engine/            # 画像検索のモデルと、GPU で計算するときの文用のモデルを動かす llama-server の起動・停止・呼び出し（ADR-0123・ADR-0136）
    ├── content_extractor/          # ファイルの中身を、場所の分かる部分に分けて取り出す（PDF・Office・ZIP・動画・録音。ADR-0125）。プラグインの本文の HTML から見えている文字と、埋め込まれた画像を取り出すのもここ（html.go。ADR-0133・0135）
    ├── cli_lang/                   # CLI が出す文言を、OS の表示言語に合わせて日本語か英語から選ぶ
    ├── child_process/              # gkill が終わったら一緒に終わる子プロセスの起動（OS ごとに仕組みが違う）
    └── main/                       # エントリーポイント
        ├── common/                 # 共通初期化・CLIコマンド
        │   ├── common.go           # 初期化フロー、サブコマンド定義
        │   ├── add_tag.go          # add_tag サブコマンド（稼働中サーバの HTTP クライアント）
        │   ├── remove_unused_cache.go # remove_unused_cache サブコマンド（使われなくなったキャッシュの整理を今すぐ行う）
        │   ├── generate_plugin_cache.go # generate_plugin_cache サブコマンド（プラグインを単独起動して同期構築）
        │   ├── generate_semantic_cache.go # generate_semantic_cache サブコマンド（意味検索用のデータを計算してサーバへ送る）
        │   ├── generate_semantic_files.go # 同上のうち、ファイルの中・プラグインの本文・画像・動画・録音の分（作る順と中断・再開）
        │   ├── generate_semantic_text.go # 同上のうち、文を CPU と GPU のどちらで計算するかの切り替え（ADR-0136）
        │   ├── generate_semantic_report.go # 同上のうち、動いていることをサーバへ知らせ、画面からの「止める」を受け取る部分（ADR-0137）
        │   ├── generate_semantic_prepare.go # 同上のうち、計算している間に次のファイルを準備する部分（ADR-0132）と、プラグインの本文を受け取る部分（ADR-0133）
        │   ├── password_admin.go   # reset_password サブコマンド、ローカル管理者セッションの発行
        │   ├── migrate.go          # migrate サブコマンド（dao/migration の手順を実行する）
        │   ├── mcp.go              # mcp サブコマンド（MCP サーバー）
        │   ├── mcp_local_session.go # 資格情報なしの stdio の MCP が使う、手元のセッションの発行（ADR-0638）
        │   ├── setup.go            # setup サブコマンド（Windows インストーラーが呼ぶ。移行・自動起動・プラグイン・アカウント）
        │   ├── autostart.go        # autostart サブコマンド（ログオン時タスクと、意味検索用のデータを毎日作るタスク。Windows 専用）
        │   ├── plugin_install.go   # plugin サブコマンド（同梱プラグインを利用者のフォルダへ置く・外す）
        │   ├── ai_clients.go       # ai_clients サブコマンド（AI アプリに MCP を登録する・外す。_files.go が JSON/TOML の編集）
        │   ├── install_tools.go    # install_tools サブコマンド（ffmpeg / ffprobe・vips と意味検索のモデルを $HOME/gkill/tools/ へ入れる。中身は external_tools）
        │   ├── gkill_options/      # CLIフラグ・ディレクトリ構造定義
        │   ├── gkill_log/          # ログ設定
        │   └── threads/            # ゴルーチンプール（セマフォ）
        ├── gkill_server/
        │   └── main.go             # gkill_server エントリーポイント（ヘッドレスHTTP）
        └── gkill_launcher/         # ウィンドウを持たない起動用 exe（2つのタスクが起動し、gkill_server.exe をウィンドウなしで起動する。Windows 専用）
```

### src/android/ — Android APKラッパー

Androidプロジェクト（Gradle）。WebViewでgkill_serverを内包して起動します。

```
src/android/
├── app/
│   └── src/main/
│       ├── java/.../MainActivity.kt     # WebView + gkill_server起動
│       ├── jniLibs/arm64-v8a/          # gkill_serverバイナリ配置先
│       │   └── libgkill_server.so       #   （nativeLibraryDirから実行するため）
│       └── AndroidManifest.xml
├── build.gradle.kts
├── gradlew / gradlew.bat               # Gradleラッパー（Wear OSへコピーする元）
└── gradle/wrapper/
    └── gradle-wrapper.jar
```

- compileSdk=37, targetSdk=36, minSdk=26（compileSdk だけ 37 なのは androidx 1.19.0 以降の要求。targetSdk は実行時挙動が変わるため 36 のまま）

### src/wear_os/ — Wear OSアプリ

Gradle マルチモジュールプロジェクト。Wearable Data Layerで通信します。

```
src/wear_os/
├── phone_companion/        # スマートフォン側コンパニオンアプリ
│   └── src/main/java/...  # gkill_serverへのKFTL送信中継
├── watch_app/              # 腕時計側アプリ
│   └── src/main/java/...  # KFTL入力UI（テンプレート記録・実行中TimeIs終了・気分記録）
├── settings.gradle.kts
└── build.gradle.kts
```

**補足:** ウォッチアプリの表示名は`gkill wear`、コンパニオンは`gkill wear Companion`です（`res/values/strings.xml`、`translatable="false"`）。UI の文言は両モジュールの`res/values/strings.xml`（デフォルト = 日本語）と`values-{en,zh,ko,es,fr,de}/strings.xml`の7言語セットにあり、デフォルト言語はコンパニオンの`res/resources.properties`（`unqualifiedResLocale=ja`）が機械可読に持っています。記録の`create_app`/`update_app`に載る`gkill_wear`（`GkillApiClient.APP_NAME`）・通知チャンネルID`gkill_wear_sync`・SharedPreferences名`gkill_wear_prefs`・Keystoreエイリアス`gkill_wear_credential_key`は表示名ではなく機械的な識別子なので、表示名を変えても一緒に変えてはいけません。

**補足:** Gradleラッパー（`gradlew` / `gradlew.bat` / `gradle-wrapper.jar` / `gradle-wrapper.properties`）は`src/wear_os/`にコミット済みなので、コピーは通常不要です。`src/android/`側と揃え直したいときだけ`npm run setup_wear_os_gradle`を実行してください。

### src/server/gkill/mcp/ — MCPサーバー

AI連携用のMCP（Model Context Protocol）サーバーです。`gkill_server mcp --kind <kind>` サブコマンド（`src/server/gkill/main/common/mcp.go` が登録）で起動し、起動中の gkill_server への HTTP クライアントとして動きます（[ADR-0631](../adr/0631-mcp-lives-in-gkill-server.md)）。

```
src/server/gkill/mcp/
├── server_read.go             # Read専用MCPサーバー（16ツール = 固有15 + プラグイン1、port 8808）
├── server_write.go            # Write専用MCPサーバー（41ツール = 固有40 + プラグイン1、port 8809）
├── server_readwrite.go        # Read/Write統合MCPサーバー（47ツール = 固有46 + プラグイン1、port 8810）
├── bootstrap.go               # 起動ブロック（Start。stdio / http の選択、server_start ログ）
├── config.go                  # 設定ファイル gkill_mcp.json の生成・読み込み・優先順位
├── jsonobj/                   # 順序つき JSON（JSON.stringify 互換のシリアライズ。応答のバイト一致のため）
├── internal/fakegkill/        # テスト用のモック gkill（ゴールデンの採取と再生が共用）
├── testdata/golden/           # 応答のゴールデン（tools/list・応答・上流要求）
├── tool_schema_budget.go/json # tools/list のバイト量の計測と上限
├── README.md / ABOUT_TEST.md
└── （旧 lib/ 相当。ファイル名は旧 *.mjs と 1:1）
    ├── server_base.go    # 3サーバ共通の JSON-RPC 受信処理
    ├── modern_protocol.go # 新しいバージョン（2026-07-28 以降）の受信処理。バージョンの判定・リクエストの外枠とヘッダの検査・メソッドの振り分け（ADR-0640）
    ├── skill_resources.go # スキルを MCP の Skills 拡張（skills/list・skills/get・resources/read）で配る（ADR-0640）
    ├── stdio_transport.go    # stdio トランスポート
    ├── http_transport.go     # Streamable HTTP トランスポート
    ├── gkill_client.go       # gkill 本体を呼び出す HTTP クライアント（ログイン・認証リトライ・ファイル取得）
    ├── payload.go            # レスポンスのペイロード加工
    ├── read_tools.go         # 読み取りツール定義（read / readwrite が共有。write も選抜した9つだけ取る。選抜集合は server_write.go の WriteServerReadToolNames）
    ├── read_handlers.go      # 読み取りツールのディスパッチと要約（3サーバ共通の実装）
    ├── write_tools.go        # 書き込みツール定義（write / readwrite が共有）
    ├── write_handlers.go     # 書き込みツールのディスパッチと要約（write / readwrite 共通の実装）
    ├── skill_handlers.go     # スキルのツール（gkill_get_skill_list / gkill_get_skill / gkill_add_skill / gkill_update_skill）。/api/get_skill_list・/api/get_skill・/api/write_skill_file を呼ぶ HTTP クライアントで、定義は read_tools.go / write_tools.go 側（ADR-0634）
    ├── skill_delete_tool.go  # gkill_delete_skill（スキル内のファイルを1つ消す）。実装だけして公開していない — スキルは履歴を持たず AI の削除を利用者が戻せないため。公開手順はファイル先頭のコメント
    ├── find_query_schema.go  # gkill_get_kyous の検索条件スキーマ
    ├── access_log.go         # gkill_log 上のロガー（レベルは MCP_LOG / 設定 / --log で制御）
    ├── plugin_tools.go       # 3サーバ共通のプラグインツール（gkill_get_plugin_list）とプラグイン本文のインライン埋め込み
    ├── help_topics.go        # gkill_get_mcp_help の topic 本文（search / semantic / combine / pagination / mi / data_types / plugin / idf / deleted / reference_types / rep / kftl / config / skills の14件）
    ├── status_tool.go        # gkill_status とツール一覧の世代 schema_revision
    ├── gps_cursor.go         # GPS ログのページングカーソル（発行と検証の両方が使う唯一の実装）
    ├── js_date.go / js_util.go # JS の Date・文字列変換と同じ結果を出す互換ヘルパ（応答のバイト一致のため）
    ├── html_text.go          # プラグインコンテンツHTML→プレーンテキスト変換
    ├── file_link_store.go    # HTTPモード用ファイルリンクストア（期限付きトークンで /files/{token} 配信）
    ├── normalization.go      # Read入力正規化
    ├── write_normalization.go # Write入力正規化
    ├── validation.go         # 入力バリデーション
    ├── constants.go          # 共通定数
    ├── errors.go             # エラークラス
    ├── oauth_server.go       # OAuth 2.1サーバー
    ├── oauth_store.go        # トークン/コードの保存
    ├── oauth_html.go         # OAuth ログインページテンプレート
    └── pkce.go               # PKCE検証
```

3つのサーバファイルは**ツールの取捨選択とディスパッチだけ**を持ち、実装は同じパッケージ直下の
`read_handlers.go` / `write_handlers.go` / `server_base.go` にあります。
3ファイルのそれぞれに同じ処理を持たせると、片方だけ直す事故が起きやすくなります。

トランスポート: stdio（デフォルト）またはHTTP（OAuth 2.1認証付き）。

### src/plugins/ — スタンドアロンプラグイン

gkill本体とは独立してビルドされるプラグインバイナリです。各プラグインは自身の `go.mod`・`manifest.json`・実行ファイルを持ち、stdio の改行区切りJSONで gkill サーバーと通信します（プロトコル型は `src/server/gkill/api/gkill_plugin/`、作者向けSDKは `src/server/gkill/plugin/sdk/`）。

```
src/plugins/
├── examples/
│   └── gkill_example/                  # サンプルプラグイン（固定のKyouレスポンスを返す）
├── gkill_plugin_antigravity/           # Antigravity チャットログプラグイン
├── gkill_plugin_archived_git_commit_log/ # zip に固めた Git リポジトリのコミットログ（展開せず .git を go-git で読む）
├── gkill_plugin_chatgpt/               # ChatGPT会話履歴プラグイン
├── gkill_plugin_claudeai/              # Claude.ai会話履歴プラグイン
├── gkill_plugin_claudecode/            # Claude Code チャットログプラグイン
├── gkill_plugin_codex/                 # Codex CLI セッションログプラグイン
├── gkill_plugin_fitbit/                # Google Takeout の Fitbit / Google Health を KC 化
├── gkill_plugin_gemini/                # Google Takeout の「マイ アクティビティ」から Gemini の会話履歴を取り込む（ADR-0321）
├── gkill_plugin_google_locationhistory/ # Google Takeout のロケーション履歴を GPSLog 化（Kyouは出さない）
├── gkill_plugin_healthconnect/         # Android ヘルスコネクトの書き出し（ZIP の中の SQLite）を日別の KC・測定の KC・睡眠と運動の TimeIs 化（ADR-0322）
├── gkill_plugin_twitter/               # X（Twitter）の「データのアーカイブ」から投稿・Grok の会話・DM・「いいね」を取り込む（ADR-0326）
├── gkill_plugin_vrchat/                # VRChat の出力ログを TimeIs・URLog・Kmemo 化（1本で複数の型別の種類を返す。ADR-0317）
├── ABOUT_TEST.md
└── README.md
```

各プラグインは独立した `go.mod` を持つ別モジュール。同梱プラグイン12本（antigravity / archived_git_commit_log / chatgpt / claudeai /
claudecode / codex / fitbit / gemini / google_locationhistory / healthconnect / twitter / vrchat）は
`manifest.json` をバイナリに `//go:embed` しており、`--gkill-print-manifest` / `--gkill-print-config` で
内容を標準出力に書き出せる（`gkill_example` は埋め込みもフラグも `DefaultConfig` も持たない）。
この12本は `config.json` の `source_dirs` で取り込み元（フォルダ・glob・zip の実パス）を指定し、
SQLite3 キャッシュを `$GKILL_HOME/caches/plugin_cache/{userID}/{pluginName}/cache.db` に置く
（解決は SDK の `sdk.CacheDBPath`。先行の6本が同じ実装を持っていたので集約した）。

> `src/plugins/*` の Go テストは別モジュールのため、`npm run test_server`（`cd src/server && go test ./...`）
> では実行されない。`npm run test_plugins` が各モジュールを回し、`npm test` からも呼ばれる。
> 実行方法は `src/plugins/ABOUT_TEST.md` を参照。

### src/locales/ — i18nリソース

```
src/locales/
├── ja.json    # 日本語（プライマリ）
├── en.json    # 英語
├── zh.json    # 中国語
├── ko.json    # 韓国語
├── es.json    # スペイン語
├── fr.json    # フランス語
└── de.json    # ドイツ語
```

1298キー/言語。フラットなキーバリューJSON形式。フロントエンド（import）とバックエンド（go:embed）で共用されます。

### src/tools/ — ユーティリティスクリプト

```
src/tools/
├── dev.mjs                      # npm run dev のラッパー（--api / --api-target を GKILL_API_PROXY_TARGET に変換）
├── verify_docs.mjs              # docs CI。件数・リンク・参照パス・Mermaid・マニュアルを検証（npm run verify_docs）
├── build_manuals.mjs            # resources/manual_src/ → build/manual/ を生成（npm run build_manuals）
├── build_export_template.mjs    # build/export_shell → build/export/template.html。外部参照ゼロを自動で検査する
├── manual_build.mjs             # マニュアル生成の実体（verify_docs からも import される）
├── manual_a11y.mjs              # マニュアルのアクセシビリティ検査
├── manual_ascii_fix.mjs         # マニュアルのASCII正規化
├── extract_manual_src.mjs       # 既存マニュアルから manual_src を抽出
├── verify_release_artifacts.mjs # リリース成果物の検証（npm run verify_release_artifacts）
├── verify_release_gate.mjs      # リリースゲート。attestation・CI・Nightly を検査（npm run verify_release_gate。release の先頭）
├── run_test_suite.mjs           # npm run test_* / verify_docs の実体。成功時に attestation を記録（GKILL_HOME を消して渡す）
├── test_server_bin.mjs          # テスト用の gkill_server を build/test_bin/ に作る（npm run build_test_server。go install しない）
├── attestation.mjs              # attestation の共有ライブラリ（git ヘルパ・記録・評価・GitHub API）
├── put_version_info.mjs         # version.json の生成（npm run put_version_info_embed）
├── build_windows_installer.mjs  # Windows インストーラーを build/installer/ に作る（npm run build_windows_installer。ADR-1004。release では --release。ADR-0904）
├── __tests__/                   # 上記のテスト（npm run test_tools、vitest.config.tools.ts）
├── test_plugins.mjs             # src/plugins/ 配下の各 Go モジュールを個別に go test（npm run test_plugins）
├── gradle_test.mjs              # Android / Wear OS の Gradle テスト（npm run test_android / test_wear_os）
├── gradle_wrapper.mjs           # gradlew を絶対パスで呼ぶ共有部品（gradle_test.mjs / build_mobile.mjs が使う）
├── build_mobile.mjs             # Android 向け gkill_server と APK（Android・Wear OS）のビルド（npm run build_android_* / build_wear_os_*）
├── package_release.mjs          # release/ の zip 化とサンプルデータの zip（npm run release / prepare_gkill_sample_data）
├── setup_gkill_develop_env.mjs  # 開発ツールの導入の入口と検査（npm run setup_gkill_develop_env。-- --minimal / -- --check。ADR-0907）
├── setup_gkill_develop_env.sh   # 上の Ubuntu / WSL 用（Node.js が無くても直接実行できる）
├── setup_gkill_develop_env_windows.mjs # 上の Windows 用（winget）
├── check_develop_packages.mjs   # npm の依存パッケージと Chromium が、この OS で動くかを確かめる（上の3つが使う）
├── manual_capture/              # マニュアルの画像を撮る（npm run manual_capture / manual_capture_wear）
├── pages/                       # GitHub Pages で公開するサイトを build/pages/ に組み立てる（npm run build_pages）。載せる画面の撮影と、SNS に出る画像の作成もここ
├── intro_video/                 # 導入動画を作る（npm run intro_video_*）
├── ai_clients_vm/               # リリース前に VM で AI 連携を確かめる（npm run test_ai_clients_vm）
├── npm_audit_gate.mjs           # npm audit の結果を許可一覧（npm_audit_allowlist.json）と比べる
├── codeql.mjs                   # CodeQL のローカル実行。CLI が無ければスキップ（npm run codeql）
├── license_getter.mjs           # 依存ライセンス一覧の生成（npm run license_getter）
└── README.md
```

このうち `dev.mjs` / `build_manuals.mjs` / `verify_release_artifacts.mjs` / `verify_release_gate.mjs` / `run_test_suite.mjs` /
`put_version_info.mjs` / `codeql.mjs` / `license_getter.mjs` / `build_mobile.mjs` / `package_release.mjs` /
`setup_gkill_develop_env.mjs` / `test_server_bin.mjs` は `package.json` の npm スクリプトから直接呼ばれる（`package.json` に `node -e` の1行スクリプトは置かない）。
`verify_docs.mjs` / `test_plugins.mjs` / `gradle_test.mjs` は `run_test_suite.mjs` 経由で呼ばれる（成功時に attestation を記録するため）。
`gradle_wrapper.mjs` は `gradle_test.mjs` と `build_mobile.mjs` が import する部品。`test_server_bin.mjs` は `run-e2e.mjs` と `run_test_suite.mjs` も import する（exe の保存先を1か所で決める）。

## documents/ — ドキュメント

```
documents/
├── reverse/                          # リバースエンジニアリング設計資料集
│   ├── README.md                     # 資料集の目次・推奨読み順
│   ├── glossary.md                   # 用語集（105項目）
│   ├── design-philosophy.md          # 設計思想
│   ├── usecase.md                    # ユースケース一覧（95件）
│   ├── er-diagram.md                 # ER図（Mermaid）
│   ├── class-diagrams.md             # クラス図
│   ├── sequence-diagrams.md          # シーケンス図（30本: 正常系25 + 異常系5）
│   ├── activity-diagrams.md          # アクティビティ図
│   ├── state-machines.md             # ステートマシン図
│   ├── screen-transition.md          # 画面遷移図
│   ├── screen-specs.md               # 画面仕様（項目定義）
│   ├── frontend-architecture.md      # フロントエンド設計ガイド
│   ├── api-endpoints.md              # APIエンドポイント一覧（111件）
│   ├── cross-boundary-map.md         # 言語・プロセス境界の対応表（verify_docs がコードと比較する）
│   ├── error-handling-and-security.md # エラー処理・セキュリティ
│   ├── operations-guide.md           # 運用ガイド
│   ├── dvnf-rep-type-spec.md         # DVNF/RepType仕様
│   ├── program-spec.md               # 主要プログラム仕様
│   ├── folder-structure.md           # フォルダ構成説明（本資料）
│   ├── dev-setup.md                  # 環境構築資料
│   ├── testing-guide.md              # テストガイド（実行・構成・トラブルシューティング）
│   ├── mcp-setup-guide.md            # MCPセットアップガイド
│   ├── plugin-system.md              # プラグインシステム仕様
│   ├── scenario.md                   # 利用シナリオ集（チャネル横断のend-to-endフロー）
│   └── user-guide.md                 # ユーザ向け導入資料
├── evidences/                        # 検証結果・エビデンス
├── gkill_model/                      # astah モデルのエクスポート
│   ├── 01_ユースケースモデル/
│   ├── 02_画面遷移モデル/
│   ├── 03_ERモデル/
│   └── 04_クラスモデル/
├── resources/                        # 画像リソース等
├── gkill_model.asta                  # astah モデル
├── gkill_model_latest.asta           # astah モデル
├── gkill_user_document.pdf           # ユーザ利用説明書
├── gkill_user_document.xlsx          # ユーザ利用説明書（編集元）
└── gkill_develop_document.xlsx       # 開発者向け要件書・設計書
```

`documents/reverse/` は全25ファイル（README.md 含む）。

## ランタイムディレクトリ

gkill実行時に`$HOME/gkill/`配下に以下の構造が作成されます。詳細は[operations-guide.md](operations-guide.md)を参照してください。

```
$HOME/gkill/
├── configs/                # 設定データベース群（SQLite3）
│   ├── server_config.db    # サーバー設定（アドレス、TLS、デバイス名）
│   ├── account.db          # アカウント情報
│   ├── account_state.db    # ログインセッション、アップロード履歴
│   ├── user_config.db      # アプリ設定、リポジトリ定義
│   ├── share_kyou_info.db  # 共有設定
│   └── gkill_notification_target.db  # プッシュ通知ターゲット
├── datas/                  # ユーザーデータ（デフォルトデータディレクトリ）
├── caches/                 # キャッシュファイル（thumb_cache/, video_cache/, zip_cache/, local_rep_cache/, git_commit_log_cache/, plugin_cache/, semantic_cache/ 等）
├── skills/                 # スキル（利用者が AI 向けに書く手順書。ADR-0634）
│   └── <user_id>/          # 利用者ごと
│       └── <name>/         # スキル1つ = ディレクトリ1つ（SKILL.md と付属ファイル。読み書きは gkill_server だけで、MCP と設定画面は HTTP API 経由）
├── logs/                   # ログファイル（JSON形式、レベル別分割。gkill_mcp_<kind>*.log と gkill_plugin_<name>*.log も同じ場所）
│   ├── gkill_error.log
│   ├── gkill_warn.log
│   ├── gkill_info.log
│   ├── gkill_access.log    # HTTPアクセスログ（--log access以上で出力）
│   ├── gkill_debug.log
│   ├── gkill_trace.log
│   ├── gkill_trace_sql.log
│   ├── gkill.log           # 統合ログ
│   ├── gkill_mcp_read.log             # Read MCPサーバの統合ログ（gkill_log の別名ファイル群。レベル別の gkill_mcp_read_{error,warn,info,access,debug,trace,trace_sql}.log も同じプレフィックス）
│   ├── gkill_mcp_write.log            # Write MCPサーバ（同上）
│   └── gkill_mcp_readwrite.log        # Read/Write MCPサーバ（同上）
├── tools/                  # install_tools が入れた外部ツール（ffmpeg/・vips/。ADR-1006・ADR-1009）と意味検索のモデル（semantic/・semantic_image/。ADR-0118・ADR-0123）、文を GPU で計算するためのプログラム（llama_server/。ADR-0136）
└── tls/                    # TLS証明書（オプション）
    ├── cert.cer
    └── key.pem
```

## ビルド成果物

`npm run release` を実行すると、`release/` の直下に次の配布物ができます（`〈バージョン〉` は `package.json` の `version`）。

| ファイル | 内容 |
|---|---|
| `gkill_setup_〈バージョン〉.exe` | Windows インストーラー（ADR-1004） |
| `windows_amd64_gkill_plugins_〈バージョン〉.zip` | インストーラーに入れたものと同じ同梱プラグイン |
| `windows_amd64_gkill_server_〈バージョン〉.zip` | Windows 用の `gkill_server.exe` |
| `linux_amd64_gkill_server_〈バージョン〉.zip` / `linux_arm64_…` / `linux_arm_…` | Linux 用の `gkill_server` |
| `android_arm64_gkill_server_〈バージョン〉.zip` / `android_arm_…` | Android（Termux など）用の `gkill_server` |
| `gkill_〈バージョン〉.apk` | Android アプリ |
| `gkill_wear_companion_〈バージョン〉.apk` / `gkill_wear_watch_〈バージョン〉.apk` | Wear OS のスマートフォン側と時計側 |
| `gkill_sample_data_〈バージョン〉.zip` | サンプルデータ一式（Windows 用の `gkill_server.exe` 入り） |

このほか、リリースゲートの記録と `SHA256SUMS_〈バージョン〉.txt` が入ります。一覧の基準は `src/tools/verify_release_artifacts.mjs` です。
`release/windows_amd64/` のような OS ごとのフォルダは作業用で、zip を作ったあとに `clean_release_zip_src` が消します。
amd64 の配布物（インストーラーを含む）は AVX2 の使える CPU が要ります（[ADR-0906](../adr/0906-build-amd64-with-goamd64-v3.md)）。
