# common - CLI 共通基盤

## 概要

gkill のサブコマンドの定義、サーバの初期化、ログシステム、グローバル設定オプション、ゴルーチンプール管理を提供する。
`gkill_server` から使用される。

## ディレクトリ構造

```
common/
├── common.go                    # サーバの初期化と起動、基本のサブコマンド（version / idf / dvnf / generate_thumb_cache / generate_video_cache / optimize / update_cache / clear_cache）
├── add_tag.go                   # add_tag サブコマンド（稼働中サーバの HTTP クライアント）
├── ai_clients.go                # ai_clients サブコマンド（AI アプリの設定へ MCP サーバを登録する・外す）
├── ai_clients_files.go          # AI アプリの設定ファイル（JSON / TOML）の、gkill の項目だけを足す・消す
├── ai_clients_windows.go / ai_clients_other.go # 起動中の AI アプリの扱い（OS 別）
├── autostart.go                 # autostart サブコマンド（ログオン時タスクと、意味検索用のデータを毎日作るタスクの登録・解除・起動・停止。Windows 専用）
├── fix_timezone.go              # Android で libc（SQLite の localtime）へ端末のゾーンを教える（ADR-0220）
├── generate_plugin_cache.go     # generate_plugin_cache サブコマンド（プラグインを単独起動して同期構築）
├── generate_semantic_cache.go   # generate_semantic_cache サブコマンド（意味検索用のデータを計算してサーバへ送る）
├── generate_semantic_text.go    # generate_semantic_cache のうち、文を CPU と GPU のどちらで計算するかの切り替え（ADR-0136）
├── generate_semantic_report.go  # generate_semantic_cache のうち、動いていることをサーバへ知らせ、画面からの「止める」を受け取る部分（ADR-0137）
├── generate_semantic_files.go   # generate_semantic_cache のうち、ファイル・プラグインの本文・画像・動画の中身を調べる部分（ADR-0125・ADR-0133）
├── install_tools.go             # install_tools サブコマンド（ffmpeg / ffprobe・vips と意味検索のモデルを入れる。中身は gkill/external_tools）
├── mcp.go                       # mcp サブコマンド（稼働中サーバの HTTP クライアント。実装は gkill/mcp）
├── mcp_local_session.go         # stdio の mcp が、同じ PC の設定 DB に自分用のセッションを作る（ADR-0638）
├── migrate.go                   # migrate サブコマンド（サーバを止めてから、データの形を今のバージョンに直す。先にバックアップする。ADR-0224）
├── password_admin.go            # reset_password サブコマンド／ローカル管理者セッションの発行
├── plugin_install.go            # plugin サブコマンド（同梱プラグインを利用者のフォルダへ置く・外す。config.json は残す）
├── remove_unused_cache.go       # remove_unused_cache サブコマンド（ADR-0232）
├── setup.go                     # setup サブコマンド（Windows インストーラーが呼ぶ。移行・自動起動・プラグイン・アカウントをこの順で）
├── setup_plugin_archive.go      # setup で選んだ、プラグインの取り込み元のコピーを残す設定（ADR-0324）
├── setup_plugin_language.go     # setup で選んだ言語を、プラグインの config.json に書く（項目がもうあれば触らない）
├── warn_outside_home.go         # 記録の書き込み先がホームの外にあるとき、起動時に知らせる（ADR-0233）
├── *_test.go                    # テスト（内容は ../ABOUT_TEST.md）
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
├── gkill_options/         # グローバル設定オプション（4ファイル）
│   ├── option.go          # フラグの値やフォルダーの場所を入れるパッケージ変数
│   ├── home_path.go       # ホームの中のパスを $GKILL_HOME からの書き方にそろえる
│   ├── option_test.go     # オプションのテスト
│   └── home_path_test.go  # home_path.go のテスト
└── threads/               # ゴルーチンプール管理（2ファイル）
    ├── threads.go         # セマフォベースのゴルーチン制限
    └── threads_test.go    # スレッド管理のテスト
```

**合計: 64ファイル**（実装33 + テスト31。サブパッケージを含む）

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

CLI フラグの値とフォルダーの場所を入れるグローバル変数群。構造体ではなくパッケージレベル変数として定義。
フラグの定義は `gkill_server/main.go`。`InitGkillOptions`（`common.go`）が `--gkill_home_dir` の値から、環境変数 `GKILL_HOME` と、
ホームの下のフォルダー（`CacheDir` / `LogDir` / `ConfigDir` / `SkillsDir` / `ToolsDir`）の場所を決める。

#### 主要オプション

| 変数 | デフォルト | 説明 |
|------|-----------|------|
| `GkillHomeDir` | `$HOME/gkill` | gkill ホームディレクトリ |
| `CacheDir` | `$HOME/gkill/caches` | キャッシュディレクトリ |
| `LogDir` | `$HOME/gkill/logs` | ログ出力ディレクトリ |
| `ConfigDir` | `$HOME/gkill/configs` | 設定 DB などのディレクトリ |
| `SkillsDir` | `$HOME/gkill/skills` | 利用者が AI 向けに書くスキルの保存先 |
| `ToolsDir` | `$HOME/gkill/tools` | `install_tools` が入れる ffmpeg / vips / 意味検索のモデルの場所 |
| `DataDirectoryDefault` | `$GKILL_HOME/datas` | 新しい利用者の記録の保存先の初期値 |
| `TLSCertFileDefault` | `$GKILL_HOME/tls/cert.cer` | TLS 証明書ファイルの場所の初期値 |
| `TLSKeyFileDefault` | `$GKILL_HOME/tls/key.pem` | TLS 秘密鍵ファイルの場所の初期値 |
| `GoroutinePool` | `runtime.NumCPU()` | ゴルーチンプールサイズ |
| `CacheClearCountLimit` | `3000` | キャッシュクリアしきい値 |
| `CacheUpdateDuration` | `1m` | 監視を有効にした rep（デフォルトは無効）のファイルが変わったかを確かめて、キャッシュを更新する間隔 |
| `PreLoadUserNames` | （なし） | 起動時プリロード対象ユーザ |
| `IsCacheInMemory` | `true` | 記録のキャッシュをメモリに置く（`--cache_in_memory`） |
| `CacheXxxReps` | `&IsCacheInMemory` | データ型ごとのフラグ。どれも `IsCacheInMemory` を指す（Kmemo, TimeIs, Mi 等） |
| `IDFIgnore` | `.gkill`・`gkill_id.db`・`Thumbs.db`・`.DS_Store` など | ファイルの記録（IDF）に入れない名前 |

### `threads/` — ゴルーチンプール

セマフォベースのゴルーチン数制限。`gkill_options.GoroutinePool` で設定されたサイズに基づき、
`Acquire()` / `Release()` で並行度を管理する。`sync.Once` パターンで初期化。

## サブコマンド（20本）

`gkill_server/main.go` がルートコマンドに登録する。ファイル名を書いていないものは `common.go` にある:
- `version` — バージョン情報表示
- `idf` — IDF 操作
- `dvnf` — ファイル名へのバージョン付けと、コピー・移動（実装は `gkill/dvnf`）
- `generate_thumb_cache` — サムネイルキャッシュ生成
- `generate_video_cache` — 動画キャッシュ生成
- `optimize` — データベース最適化
- `update_cache` — キャッシュ手動更新
- `clear_cache` — ディスク上の派生キャッシュ削除
- `remove_unused_cache` — 元のデータが無くなって30日たったキャッシュだけを削除（定義は `remove_unused_cache.go`。ADR-0232）
- `migrate` — データの形を今のバージョンに直す（定義は `migrate.go`、手順は `dao/migration`）。サーバを止めてから実行する。`$GKILL_HOME/backups/` へバックアップしてから直し、`--dry_run` なら行う手順だけを表示する（ADR-0224）
- `setup` / `autostart` / `plugin` — Windows インストーラーが呼ぶ（ADR-1004）。`setup` はファイルをコピーしたあとの手順（止める → 移行 → タスクの登録 → 同梱プラグイン → 起動 → 待つ → アカウント）をこの順で行い、アカウントは起動中のサーバの既存 API で作る。`autostart` は意味検索用のデータを毎日作るタスクも扱い、`stop` と `unregister` は両方のタスクに働く（ADR-1007）
- `ai_clients` — AI アプリの設定へ gkill の MCP サーバを登録する・外す（定義は `ai_clients.go`。子コマンド `detect` / `add` / `remove` / `stop`）。消すのは gkill が書いたままの項目だけ
- `generate_plugin_cache` — プラグインのキャッシュを稼働中サーバ無しで同期構築（定義は `generate_plugin_cache.go`。各プラグインバイナリを `--gkill-build-cache` で単独起動し、stdout の結果行 `built` / `no_cache` で成否を判定）
- `generate_semantic_cache` — 意味検索用のデータを作る（定義は `generate_semantic_cache.go`。稼働中サーバの HTTP クライアント。ルールの検証は `add_tag` と共有する。ADR-0118）
- `reset_password` — パスワードを無効化してリセットURLを再発行（定義は `password_admin.go`）
- `mcp` — MCP サーバ（`--kind read|write|readwrite`、`--transport`、`--config`。子コマンド `schema-budget`。定義は `mcp.go`、実装は `gkill/mcp` パッケージ）
- `add_tag` — 検索条件 JSON（FindKyouQuery）に一致する Kyou へタグを付与（定義は `add_tag.go`。稼働中サーバの HTTP クライアント）
- `install_tools` — ffmpeg / ffprobe・vips・文用と画像用の意味検索のモデルを `$GKILL_HOME/tools` へ入れる（定義は `install_tools.go`、実装は `gkill/external_tools` パッケージ）。サーバには触らず、何度実行してもよい

## 関連ドキュメント

- [main/README.md](../README.md) — CLI エントリポイント
- [dvnf/README.md](../../dvnf/README.md) — DVNF サブコマンド詳細
