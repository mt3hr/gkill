# src - gkill ソースコード

## 概要

gkill はライフログアプリケーション。テキストメモ、ブックマーク、タスク、気分値、支出、タイムスタンプ、ファイル、Git コミットログなど、
日常のあらゆる記録を一元管理する。Go バックエンド + Vue 3 フロントエンドを1つのバイナリにコンパイルし、
クライアント・サーバ一体型で動作する。

## アーキテクチャ

### 配布する実行ファイル

| バイナリ | 説明 |
|---------|------|
| `gkill_server` | HTTP サーバ。ブラウザ / PWA からアクセス |
| `gkill_launcher` | Windows インストーラーが使う、ウィンドウを出さずに `gkill_server` を起動する exe |


### 技術構成

```
┌─────────────────────────────────────────┐
│  フロントエンド (Vue 3 + Vuetify 4 + TS) │  ← src/client/
│  ・PWA 対応                              │
│  ・vue-i18n (7言語)                      │  ← src/locales/
├─────────────────────────────────────────┤
│  //go:embed  (1バイナリに埋め込み)         │
├─────────────────────────────────────────┤
│  バックエンド (Go + gorilla/mux)         │  ← src/server/
│  ・110 POST + 1 GET API エンドポイント    │
│  ・SQLite3 (pure Go)                      │
│  ・cobra CLI                             │
├─────────────────────────────────────────┤
│  モバイル                                │
│  ・Android APK ラッパー                  │  ← src/android/
│  ・Wear OS (Pixel Watch) KFTL 入力       │  ← src/wear_os/
├─────────────────────────────────────────┤
│  AI 連携                                 │
│  ・MCP Server (Read/Write/ReadWrite)     │  ← src/server/gkill/mcp/
└─────────────────────────────────────────┘
```

## 中核概念「Kyou」

「Kyou（きょう）」は gkill の基本データ単位。全データ型は Kyou を基底として共通フィールド（ID, 作成日時, 更新日時等）を持つ。

### データ型一覧

| データ型 | 説明 | 例 |
|---------|------|---|
| **Kmemo** | テキストメモ | 「今日は天気が良かった」 |
| **KC** | 数値記録 | 体重: 65.5, 歩数: 8000 |
| **Lantana** | 気分値（0-10） | 気分: 7 |
| **Mi** | タスク | 「レポート提出」（チェック状態、期限付き） |
| **Nlog** | 支出記録 | 「コンビニ ¥500」 |
| **URLog** | ブックマーク | URL + タイトル + サムネイル |
| **TimeIs** | タイムスタンプ | 「作業中」（開始〜終了時刻） |
| **IDFKyou** | ファイル | 画像、動画、ドキュメント等 |
| **ReKyou** | リポスト | 既存 Kyou の再投稿 |
| **MiReKyou** | リポストタスク | 既存 Kyou をそのままタスク化（タイトルを持たず `target_id` で元の Kyou を指す） |
| **GitCommitLog** | Git コミットログ | リポジトリの自動収集 |
| **GPSLog** | GPS ログ | 位置情報記録 |
| **PluginKyou** | プラグイン記録 | 外部プラグインが提供する記録（本文は gkill に保存せず、都度プラグインから取得） |

### メタ情報

各 Kyou には以下のメタ情報を添付可能:
- **Tag**: タグ付け
- **Text**: テキスト注釈
- **Notification**: 通知設定

## ディレクトリ構造

```
src/
├── client/          # Vue 3 フロントエンド (PWA)
│   ├── classes/     #   TypeScript ユーティリティ・Composable
│   │   ├── api/     #     GkillAPI クライアント
│   │   ├── datas/   #     データモデル
│   │   ├── dnote/   #     Dynamic Note (集計・フィルタ)
│   │   └── kftl/    #     KFTL の行の分類（行ラベルの表示用。解釈と書き込みはサーバの api/kftl/）
│   └── pages/       #   Vue ページ・ビュー・ダイアログ
│       ├── views/   #     View コンポーネント (226個)
│       └── dialogs/ #     Dialog コンポーネント (125個)
├── server/          # Go バックエンド
│   └── gkill/
│       ├── api/     #   HTTP API (111エンドポイント)
│       │   ├── kftl/    #   KFTL パーサ
│       │   └── req_res/ #   Request/Response 構造体 (230ファイル)
│       ├── dao/     #   データアクセス層 (SQLite3)
│       │   ├── migration/ # データの形の移行の手順 (実行するのは migrate サブコマンドだけ)
│       │   ├── reps/#   メインリポジトリ (4層実装)
│       │   └── skills/ # 利用者が AI 向けに書くスキルの保存
│       ├── mcp/     #   MCP サーバ (read / write / readwrite。`gkill_server mcp`)
│       ├── plugin/  #   プラグイン作者向け Go SDK (sdk.Run / sdk.Handler)
│       ├── dvnf/    #   データバージョニング
│       ├── usecase/ #   ユースケース層 (HTTP非依存ビジネスロジック)
│       ├── semantic/          # 意味検索のモデルの計算 (文)
│       ├── semantic_engine/   # 画像を意味で探すモデルの計算 (llama-server を子プロセスで動かす)
│       ├── content_extractor/ # ファイルの中身とプラグインの本文から意味検索用の文と画像を取り出す
│       ├── external_tools/    # ffmpeg / vips / 意味検索のモデルを探す・入れる
│       ├── child_process/     # gkill が終わったら一緒に終わる子プロセスの起動
│       ├── kyou_cursor/       # 検索結果の続きの位置 (cursor) の形
│       ├── cli_lang/          # CLI の文言の言語 (日本語か英語)
│       └── main/    #   CLI エントリポイント
├── plugins/         # スタンドアロンプラグイン（各々が独立した go.mod）
│   ├── examples/gkill_example/   # サンプル実装
│   ├── gkill_plugin_antigravity/ # Antigravity チャットログ
│   ├── gkill_plugin_chatgpt/     # ChatGPT 会話履歴
│   ├── gkill_plugin_claudeai/    # Claude.ai 会話履歴
│   ├── gkill_plugin_claudecode/  # Claude Code チャットログ
│   ├── gkill_plugin_codex/       # Codex CLI セッションログ
│   ├── gkill_plugin_fitbit/      # Google Takeout の Fitbit / Google Health
│   ├── gkill_plugin_gemini/      # Gemini 会話履歴（Google Takeout のマイ アクティビティ）
│   ├── gkill_plugin_google_locationhistory/  # Google Takeout のロケーション履歴
│   ├── gkill_plugin_healthconnect/ # Android ヘルスコネクトの書き出し（歩数・睡眠・心拍・体重など）
│   ├── gkill_plugin_archived_git_commit_log/ # zip に固めた Git リポジトリのコミットログ
│   ├── gkill_plugin_twitter/     # X（Twitter）の「データのアーカイブ」（投稿・Grok の会話・DM・いいね）
│   └── gkill_plugin_vrchat/      # VRChat の出力ログ（ワールドの滞在・同じ部屋の人・出来事）
├── android/         # Android APK ラッパー
├── wear_os/         # Wear OS (Pixel Watch) KFTL 入力アプリ
│   ├── phone_companion/  # スマホ側コンパニオン
│   └── watch_app/        # ウォッチ側アプリ
├── installer/       # 導入用のスクリプト
│   ├── windows/          # Windows インストーラー (Inno Setup。gkill.iss と表示文言の languages/)
│   └── termux/           # Android の Termux へ入れるスクリプト (gkill_termux_setup.sh)
├── locales/         # i18n 翻訳ファイル (7言語)
└── tools/           # ユーティリティスクリプト
```

## ビルドパイプライン

```bash
# フロントエンド開発サーバ
npm run dev

# フルビルド（フロントエンド → 埋め込み → Go install）
npm run install_server    # HTTP サーバ版

# フロントエンドのみビルド
npm run build

# Go のみインストール（フロントエンド再ビルドなし）
npm run go_install
```

`install_server` のビルドフロー（`package.json` の `prepare_install` → `go_install`）:
1. `build/web/` と埋め込みディレクトリをクリーン
2. `version.json` 生成（コミットハッシュ + ビルド時刻 + バージョン + 作業ツリーの tree hash。`tools/put_version_info.mjs`）
3. `npm run build`（`vue-tsc` の型チェックと `vite build` を並列に実行）
4. `build/web/` → `server/gkill/api/embed/html/` にコピー
5. HTML 出力テンプレート: `build_export_shell`（`vite.export.config.ts` → `build/export_shell/`）→ `build_export_template`（1枚の `build/export/template.html` にまとめる）→ `server/gkill/api/embed/export/` にコピー
6. `locales/` → `server/gkill/api/embed/i18n/locales/` にコピー
7. `build_manuals`（`resources/manual_src/` → `build/manual/`）
8. `build/manual/` → `server/gkill/api/embed/manual/` にコピー
9. `go install`

**前提条件:**
- Go 1.26.12+（`src/server/go.mod` が `go 1.26.12`）、Node.js 20.19+（24.x推奨）
- `package.json` に `engines` フィールドは無いため、Node のバージョンは強制されない

## `tools/` ディレクトリ

主なスクリプトだけを載せる。全部の一覧は [tools/README.md](tools/README.md)。

| ファイル | 説明 |
|---------|------|
| `dev.mjs` | `npm run dev` のラッパー。`--api` を `GKILL_API_PROXY_TARGET` に変換して Vite に渡す |
| `manual_build.mjs` | マニュアル生成の共有ロジック（`manual_src` のフラグメント + `_layout.html`） |
| `build_manuals.mjs` | `resources/manual_src/` → `build/manual/` の書き出し |
| `build_export_template.mjs` | `build/export_shell/` を、HTML 出力用の1枚のテンプレート `build/export/template.html` にまとめる |
| `manual_a11y.mjs` | マニュアル HTML のアクセシビリティ補正（`<caption>` 付与・`th` の `scope` 等） |
| `manual_ascii_fix.mjs` | マニュアル原稿の記号正規化 |
| `extract_manual_src.mjs` | 生成済みマニュアルから `manual_src` フラグメントを抽出（移行用） |
| `verify_docs.mjs` | docs CI。件数・リンク・参照パス・Mermaid・マニュアルを検証 |
| `verify_release_artifacts.mjs` | リリース成果物の存在確認・同梱プラグインの zip の中身・APK 署名検証・リリースゲート記録との一致 |
| `verify_release_gate.mjs` | リリースゲート（`npm run verify_release_gate`。`release` の先頭）。作業ツリーがクリーン・必須10スイートの attestation が HEAD の tree と一致・GitHub の CI / Nightly が成功していなければ止める |
| `run_test_suite.mjs` | `npm run test_*` / `verify_docs` の実体。スイート成功時に `test_attestation.local.json` へ作業ツリーの tree hash を記録する |
| `attestation.mjs` | attestation の共有ライブラリ（git ヘルパ・記録・評価関数・GitHub API） |
| `put_version_info.mjs` | `npm run put_version_info_embed` の実体（`version.json`。`tree_hash` を含む） |
| `test_server_bin.mjs` | テスト用の `gkill_server`（`build/test_bin/`）のビルドと場所。E2E はこれだけを起動する |
| `build_mobile.mjs` | Android 向け `gkill_server` と、Android / Wear OS の APK のビルド |
| `build_windows_installer.mjs` | Windows インストーラー（Inno Setup）のビルド（ADR-1004） |
| `package_release.mjs` | リリースの zip とサンプルデータの zip を作る |
| `setup_gkill_develop_env.mjs` / `setup_gkill_develop_env.sh` / `setup_gkill_develop_env_windows.mjs` | 開発ツールの導入（Ubuntu / WSL・Windows）と、足りないものの確認（`-- --check`） |
| `ai_clients_vm/` | リリース前に、VM で AI 連携とサンプルデータを確かめる（`npm run test_ai_clients_vm`） |
| `intro_video/` | 導入動画の撮影（[intro_video/README.md](tools/intro_video/README.md)） |
| `manual_capture/` | マニュアルの画像の撮影（`npm run manual_capture`） |
| `test_plugins.mjs` | `npm run test_plugins` / `npm run vet_plugins` の実体。`src/plugins/` 配下の各 Go モジュール（独立プラグイン）へ `go test` / `go vet` を回す |
| `gradle_test.mjs` | `npm run test_android` / `npm run test_wear_os` の実体（Gradle ラッパーを OS ごとに使い分ける） |
| `npm_audit_gate.mjs` | Nightly の npm audit 判定ゲート（`npm_audit_allowlist.json` の例外適用） |
| `codeql.mjs` | `npm run codeql` の実体（CI 相当設定でのローカル CodeQL 実行） |
| `license_getter.mjs` | 依存ライブラリのライセンス一覧を生成する（`npm run license_getter`） |

## 開発ガイドライン

### 言語

コードベース（変数名、コメント、コミットメッセージ）は基本的に**日本語**。

### テスト

テストの本数や内訳は実行環境で変わるため、ここでは持たない。各ディレクトリの内容と件数は
[ABOUT_TEST.md](ABOUT_TEST.md)（索引）を参照。静的計数の実測値は `npm run verify_docs -- --list` で確認できる。

| コマンド | 対象 |
|---------|------|
| `npm test` | 全テスト（先に `build_test_server` と `verify_docs` を実行する） |
| `npm run verify_docs` | ドキュメント検証（件数・リンク・参照パス・Mermaid・マニュアル） |
| `npm run test_server` | Go バックエンド |
| `npm run test_client_unit` | フロントエンド ユニット（Vitest） |
| `npm run test_client_e2e` | フロントエンド E2E（Playwright。gkill_server と Vite を自動起動・停止） |
| `npm run test_mcp` | MCP サーバ（Go。`test_server` にも含まれる） |
| `npm run test_plugins` | 同梱プラグイン（`src/plugins/` の独立 Go モジュール） |
| `npm run vet_plugins` | 同梱プラグインへ `go vet`（CI の `plugins` ジョブが `test_plugins` の前に回す。`npm test` には入っていない） |
| `npm run test_android` | Android |
| `npm run test_wear_os` | Wear OS |

`src/plugins/` の各プラグインは独立した Go モジュールのため `test_server` では実行されない。
代わりに `npm run test_plugins` が全モジュールを回す（`npm test` からも呼ばれる）。
詳細は [plugins/ABOUT_TEST.md](plugins/ABOUT_TEST.md) を参照。

### 設計パターン

- **バックエンド**: Repository パターン（4層: interface → SQLite3 → cached → temp）、Append-Only DAO
- **フロントエンド**: Vue 3 Composable パターン（`use-*.ts`）、Props/Emits 分離、Page → View → Dialog 階層

### データ型の追加手順

新しいデータ型を追加する場合、以下の全箇所に実装が必要:

1. **サーバ DAO**: `dao/reps/` に8ファイル（エンティティ + 4層リポジトリ）
2. **サーバ API**: `api/req_res/` にリクエスト/レスポンス、`api/gkill_server_api/handle_*.go` にハンドラ（`gkill_server_api_address.go` のルート表 `apiRoutes()` に登録）
3. **クライアント データモデル**: `classes/datas/` にモデル
4. **クライアント API**: `classes/api/req_res/` に型、`gkill-api.ts` にメソッド
5. **クライアント UI**: `pages/views/` と `pages/dialogs/` にコンポーネント
6. **KFTL**: `api/kftl/` に行の解釈と書き込み、`classes/kftl/` に行の分類（KFTL 対応する場合）

## 各サブディレクトリの README

| ディレクトリ | README |
|-------------|--------|
| `client/` | [client/README.md](client/README.md) |
| `client/classes/` | [client/classes/README.md](client/classes/README.md) |
| `client/classes/api/` | [client/classes/api/README.md](client/classes/api/README.md) |
| `client/classes/datas/` | [client/classes/datas/README.md](client/classes/datas/README.md) |
| `client/classes/dnote/` | [client/classes/dnote/README.md](client/classes/dnote/README.md) |
| `client/classes/kftl/` | [client/classes/kftl/README.md](client/classes/kftl/README.md) |
| `client/pages/` | [client/pages/README.md](client/pages/README.md) |
| `server/` | [server/README.md](server/README.md) |
| `server/gkill/api/` | [server/gkill/api/README.md](server/gkill/api/README.md) |
| `server/gkill/api/gkill_server_api/` | [server/gkill/api/gkill_server_api/README.md](server/gkill/api/gkill_server_api/README.md) |
| `server/gkill/api/find/` | [server/gkill/api/find/README.md](server/gkill/api/find/README.md) |
| `server/gkill/api/message/` | [server/gkill/api/message/README.md](server/gkill/api/message/README.md) |
| `server/gkill/api/kftl/` | [server/gkill/api/kftl/README.md](server/gkill/api/kftl/README.md) |
| `server/gkill/api/req_res/` | [server/gkill/api/req_res/README.md](server/gkill/api/req_res/README.md) |
| `server/gkill/dao/` | [server/gkill/dao/README.md](server/gkill/dao/README.md) |
| `server/gkill/dao/reps/` | [server/gkill/dao/reps/README.md](server/gkill/dao/reps/README.md) |
| `server/gkill/main/` | [server/gkill/main/README.md](server/gkill/main/README.md) |
| `server/gkill/main/common/` | [server/gkill/main/common/README.md](server/gkill/main/common/README.md) |
| `server/gkill/usecase/` | [server/gkill/usecase/README.md](server/gkill/usecase/README.md) |
| `server/gkill/plugin/` | [server/gkill/plugin/README.md](server/gkill/plugin/README.md) |
| `server/gkill/dvnf/` | [server/gkill/dvnf/README.md](server/gkill/dvnf/README.md) |
| `android/` | [android/README.md](android/README.md) |
| `wear_os/` | [wear_os/README.md](wear_os/README.md) |
| `locales/` | [locales/README.md](locales/README.md) |
| `server/gkill/mcp/` | [server/gkill/mcp/README.md](server/gkill/mcp/README.md)（MCP Server。`gkill_server mcp` サブコマンド） |
| `plugins/` | [plugins/README.md](plugins/README.md)（各プラグインにも個別の README がある: [gkill_example](plugins/examples/gkill_example/README.md) / [antigravity](plugins/gkill_plugin_antigravity/README.md) / [chatgpt](plugins/gkill_plugin_chatgpt/README.md) / [claudeai](plugins/gkill_plugin_claudeai/README.md) / [claudecode](plugins/gkill_plugin_claudecode/README.md) / [codex](plugins/gkill_plugin_codex/README.md) / [fitbit](plugins/gkill_plugin_fitbit/README.md) / [gemini](plugins/gkill_plugin_gemini/README.md) / [google_locationhistory](plugins/gkill_plugin_google_locationhistory/README.md) / [healthconnect](plugins/gkill_plugin_healthconnect/README.md) / [twitter](plugins/gkill_plugin_twitter/README.md) / [archived_git_commit_log](plugins/gkill_plugin_archived_git_commit_log/README.md) / [vrchat](plugins/gkill_plugin_vrchat/README.md)） |
| `tools/` | [tools/README.md](tools/README.md) |

## 各サブディレクトリの ABOUT_TEST.md

テスト仕様書の索引: [ABOUT_TEST.md](ABOUT_TEST.md)

| ディレクトリ | テスト仕様 |
|-------------|-----------|
| `client/` | [client/ABOUT_TEST.md](client/ABOUT_TEST.md) |
| `client/classes/` | [client/classes/ABOUT_TEST.md](client/classes/ABOUT_TEST.md) |
| `client/classes/api/` | [client/classes/api/ABOUT_TEST.md](client/classes/api/ABOUT_TEST.md) |
| `client/classes/datas/` | [client/classes/datas/ABOUT_TEST.md](client/classes/datas/ABOUT_TEST.md) |
| `client/classes/dnote/` | [client/classes/dnote/ABOUT_TEST.md](client/classes/dnote/ABOUT_TEST.md) |
| `client/classes/kftl/` | [client/classes/kftl/ABOUT_TEST.md](client/classes/kftl/ABOUT_TEST.md) |
| `client/pages/` | [client/pages/ABOUT_TEST.md](client/pages/ABOUT_TEST.md) |
| `locales/` | [locales/ABOUT_TEST.md](locales/ABOUT_TEST.md) |
| `server/` | [server/ABOUT_TEST.md](server/ABOUT_TEST.md) |
| `server/gkill/api/` | [server/gkill/api/ABOUT_TEST.md](server/gkill/api/ABOUT_TEST.md) |
| `server/gkill/api/gkill_server_api/` | [server/gkill/api/gkill_server_api/ABOUT_TEST.md](server/gkill/api/gkill_server_api/ABOUT_TEST.md) |
| `server/gkill/api/kftl/` | [server/gkill/api/kftl/ABOUT_TEST.md](server/gkill/api/kftl/ABOUT_TEST.md) |
| `server/gkill/api/req_res/` | [server/gkill/api/req_res/ABOUT_TEST.md](server/gkill/api/req_res/ABOUT_TEST.md) |
| `server/gkill/dao/` | [server/gkill/dao/ABOUT_TEST.md](server/gkill/dao/ABOUT_TEST.md) |
| `server/gkill/dao/reps/` | [server/gkill/dao/reps/ABOUT_TEST.md](server/gkill/dao/reps/ABOUT_TEST.md) |
| `server/gkill/dvnf/` | [server/gkill/dvnf/ABOUT_TEST.md](server/gkill/dvnf/ABOUT_TEST.md) |
| `server/gkill/main/` | [server/gkill/main/ABOUT_TEST.md](server/gkill/main/ABOUT_TEST.md) |
| `server/gkill/usecase/` | [server/gkill/usecase/ABOUT_TEST.md](server/gkill/usecase/ABOUT_TEST.md) |
| `server/gkill/plugin/sdk/` | [server/gkill/plugin/sdk/ABOUT_TEST.md](server/gkill/plugin/sdk/ABOUT_TEST.md) |
| `plugins/` | [plugins/ABOUT_TEST.md](plugins/ABOUT_TEST.md) |
| `tools/` | [tools/ABOUT_TEST.md](tools/ABOUT_TEST.md) |
| `server/gkill/mcp/` | [server/gkill/mcp/ABOUT_TEST.md](server/gkill/mcp/ABOUT_TEST.md) |
| `android/` | [android/ABOUT_TEST.md](android/ABOUT_TEST.md) |
| `wear_os/` | [wear_os/ABOUT_TEST.md](wear_os/ABOUT_TEST.md) |
