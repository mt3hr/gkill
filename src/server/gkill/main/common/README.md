# common - CLI 共通基盤

## 概要

gkill の CLI 共有初期化ロジック、ログシステム、グローバル設定オプション、ゴルーチンプール管理を提供する。
`gkill_server` と `gkill`（デスクトップアプリ）の両方から共通で使用される。

## ディレクトリ構造

```
common/
├── common.go              # cobra CLI コマンド定義・サーバ初期化
├── common_test.go         # common.go のテスト
├── add_tag.go             # add_tag サブコマンド（稼働中サーバの HTTP クライアント）
├── mcp.go                 # mcp サブコマンド（gkill_server mcp。稼働中サーバの HTTP クライアント。実装は gkill/mcp）
├── mcp_test.go            # mcp.go のテスト
├── add_tag_test.go        # add_tag のテスト
├── setup.go                      # setup サブコマンド（Windows インストーラーが呼ぶ。移行・自動起動・プラグイン・アカウントをこの順で）
├── setup_test.go                 # setup のテスト（account.db を書き換えるモックのサーバで手順の順序と、2回実行しても同じ結果になること）
├── autostart.go                  # autostart サブコマンド（ログオン時タスクと、意味検索用のデータを毎日作るタスクの登録・解除・起動・停止。Windows 専用）
├── autostart_test.go             # autostart のテスト（タスクの XML・schtasks の呼び方）
├── plugin_install.go             # plugin サブコマンド（同梱プラグインを利用者のフォルダへ置く・外す。config.json は残す）
├── plugin_install_test.go        # plugin のテスト
├── generate_plugin_cache.go      # generate_plugin_cache サブコマンド（プラグインを単独起動して同期構築）
├── generate_plugin_cache_test.go # generate_plugin_cache のテスト（ダミープラグインをヘルパープロセスで起動）
├── generate_semantic_cache.go    # generate_semantic_cache サブコマンド（意味検索用のデータを計算してサーバへ送る）
├── generate_semantic_cache_test.go # generate_semantic_cache のテスト（モックのサーバを相手にする）
├── install_tools.go              # install_tools サブコマンド（ffmpeg / ffprobe と意味検索のモデルを入れる。中身は gkill/external_tools）
├── install_tools_test.go         # install_tools のテスト（引数・ホームの決まり方。取得と展開のテストは external_tools 側）
├── password_admin.go      # reset_password サブコマンド／ローカル管理者セッションの発行
├── password_admin_test.go # password_admin.go のテスト
├── fix_timezone.go        # Android で libc（SQLite の localtime）へ端末のゾーンを教える（ADR-0220）
├── fix_timezone_test.go   # fix_timezone.go のテスト（合成 tzdata・TZ の組み立て・不一致時の Error 1行）
├── gkill_log/             # ログシステム（13ファイル）
│   ├── gkill_log.go       # ロガー初期化・レベルルーティング
│   ├── level.go           # カスタム slog.Level 定義（8レベル）
│   ├── router.go          # ログルーター（分割/統合ファイル）
│   ├── routing_handler.go # slog.Record 処理ハンドラ
│   ├── sinks.go           # FileSink（ファイル出力・サイズ上限での世代回転）
│   ├── switch_writer.go   # スレッドセーフなライター切り替え
│   ├── sql_log.go         # TRACE_SQL の唯一の入口（引数の先行評価を避ける）
│   ├── child_env.go       # 子プロセス（プラグイン）へ継ぐログ設定の環境変数（ADR-0313）
│   ├── gkill_log_test.go  # ログシステムのテスト
│   ├── gkill_log_named_test.go # InitNamed（別名ファイル群）のテスト
│   ├── child_env_test.go  # 環境変数での受け渡し・ParseLevel・panic しない InitNamedWith
│   ├── no_eager_sql_format_test.go     # TRACE_SQL の引数を先行評価していないか
│   └── log_level_source_scan_test.go   # ログレベルが内容と合っているか
├── gkill_options/         # グローバル設定オプション（2ファイル）
│   ├── option.go          # 全 CLI フラグ定義（70+ パラメータ）
│   └── option_test.go     # オプションのテスト
└── threads/               # ゴルーチンプール管理（2ファイル）
    ├── threads.go         # セマフォベースのゴルーチン制限
    └── threads_test.go    # スレッド管理のテスト
```

**合計: 31ファイル**（実装17 + テスト14）

## サブパッケージ

### `gkill_log/` — ログシステム

`log/slog` をベースにしたカスタムマルチレベルログシステム。

#### ログレベル（低→高）

| レベル | slog.Level 値 | 用途 |
|--------|-------------|------|
| `TraceSQL` | 最低 | SQL クエリトレース |
| `Trace` | | 詳細トレース |
| `Debug` | | 開発時の詳細。**エラーをここへ出さない**（呼び出し元へ返し、最も外側の処理が1行出すものだけ） |
| `Access` | | HTTP アクセスログ |
| `Info` | | 起動・終了・構築完了などの節目。1事象1行で流れ続けない |
| `Warn` | | 動き続けるが結果の一部が欠ける。記録に残すべき利用者由来の事象（認証失敗・認可拒否・レート制限） |
| `Error` | | 運用者がいま知るべきサーバ側の障害。利用者の操作では起こらない |
| `None` | 最高 | ログ無効化 |

**デフォルトは `error`。** 「`gkill_error.log` に出ていなければ起きていない」と言えることをデフォルトにしてある。
どの事象をどのレベルで出すかの判断基準は [ADR-1001](../../../../../documents/adr/1001-log-level-by-severity.md)、
自動チェックは `log_level_source_scan_test.go`。

#### 特徴

- **レベル別ファイル分割**: 各レベルごとに個別のログファイルに出力
- **統合ログファイル**: 全レベルを1つのファイルにも統合出力
- **ログローテーション**: 統合・レベル別の各ファイルをデフォルト32 MiBで新しいファイルに切り替え、5世代を保持（CLIで変更可能）
- **stdout ミラーリング**: オプションで標準出力にも出力
- **ホットスワップ**: `SwitchWriter` によりログファイルの出力先を無停止で切り替え可能
- **ルーティング**: `Router` が各 `slog.Record` を適切なファイルに振り分け

### `gkill_options/` — グローバル設定オプション

cobra/viper と連携する CLI フラグのグローバル変数群。構造体ではなくパッケージレベル変数として定義。

#### 主要オプション

| 変数 | デフォルト | 説明 |
|------|-----------|------|
| `GkillHomeDir` | `$HOME/gkill` | gkill ホームディレクトリ |
| `CacheDir` | `$GkillHomeDir/cache` | キャッシュディレクトリ |
| `LogDir` | `$GkillHomeDir/log` | ログ出力ディレクトリ |
| `ConfigDir` | `$GkillHomeDir/config` | 設定ファイルディレクトリ |
| `DataDirectory` | `$GkillHomeDir/data` | データ保存ディレクトリ |
| `TLSCertFile` | | TLS 証明書ファイルパス |
| `TLSKeyFile` | | TLS 秘密鍵ファイルパス |
| `GoroutinePool` | `runtime.NumCPU()` | ゴルーチンプールサイズ |
| `CacheClearCountLimit` | `3000` | キャッシュクリアしきい値 |
| `CacheUpdateDuration` | `1m` | キャッシュ更新間隔 |
| `PreLoadUserNames` | （なし） | 起動時プリロード対象ユーザ |
| `CacheXxxReps` | `true` | 各データ型のキャッシュ有効フラグ（Kmemo, TimeIs, Mi 等） |
| `IDFIgnore` | | IDF 無視リスト |

### `threads/` — ゴルーチンプール

セマフォベースのゴルーチン数制限。`gkill_options.GoroutinePool` で設定されたサイズに基づき、
`Acquire()` / `Release()` で並行度を管理する。`sync.Once` パターンで初期化。

## common.go — CLI コマンド

cobra のルートコマンドに登録されるサブコマンド群を定義。サーバ初期化ロジックも含む:
- `version` — バージョン情報表示
- `idf` — IDF 操作
- `dvnf` — データバージョニングファイル操作
- `generate_thumb_cache` — サムネイルキャッシュ生成
- `generate_video_cache` — 動画キャッシュ生成
- `optimize` — データベース最適化
- `update_cache` — キャッシュ手動更新
- `clear_cache` — ディスク上の派生キャッシュ削除
- `remove_unused_cache` — 元のデータが無くなって30日たったキャッシュだけを削除（ADR-0232）
- `setup` / `autostart` / `plugin` — Windows インストーラーが呼ぶ（ADR-1004。`gkill_server` にだけ登録）。`setup` はファイルをコピーしたあとの手順（止める → 移行 → タスクの登録 → 同梱プラグイン → 起動 → 待つ → アカウント）をこの順で行い、アカウントは起動中のサーバの既存 API で作る。`autostart` は意味検索用のデータを毎日作るタスクも扱い、`stop` と `unregister` は両方のタスクに働く（ADR-1007）
- `generate_plugin_cache` — プラグインのキャッシュを稼働中サーバ無しで同期構築（定義は `generate_plugin_cache.go`。各プラグインバイナリを `--gkill-build-cache` で単独起動し、stdout の結果行 `built` / `no_cache` で成否を判定）
- `generate_semantic_cache` — 意味検索用のデータを作る（定義は `generate_semantic_cache.go`。稼働中サーバの HTTP クライアント。ルールの検証は `add_tag` と共有する。ADR-0118）
- `reset_password` — パスワードを無効化してリセットURLを再発行（定義は `password_admin.go`）
- `mcp` — MCP サーバ（`--kind read|write|readwrite`、`--transport`、`--config`。子コマンド `schema-budget`。定義は `mcp.go`、実装は `gkill/mcp` パッケージ）
- `add_tag` — 検索条件 JSON（FindKyouQuery）に一致する Kyou へタグを付与（定義は `add_tag.go`。稼働中サーバの HTTP クライアント）
- `install_tools` — ffmpeg / ffprobe と意味検索のモデルを `$GKILL_HOME/tools` へ入れる（定義は `install_tools.go`、実装は `gkill/external_tools` パッケージ）。サーバには触らず、何度実行してもよい

## 関連ドキュメント

- [main/README.md](../README.md) — CLI エントリポイント
- [dvnf/README.md](../../dvnf/README.md) — DVNF サブコマンド詳細
