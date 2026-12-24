# main - CLI エントリポイント

## 概要

gkill アプリケーションのエントリポイントと CLI サブコマンド定義。
cobra ライブラリを使用したコマンドライン構造を持つ。配布する実行ファイルは `gkill_server` の1つで、
Windows インストーラー版には、ウィンドウを出さずに起動するための `gkill_launcher` が付く。

## ディレクトリ構造

```
main/
├── common/                    # サブコマンドの定義とサーバの初期化（ファイルの一覧は common/README.md）
│   ├── gkill_log/             # ログシステム（実装8 + テスト5）
│   ├── gkill_options/         # グローバル設定オプション（実装2 + テスト2）
│   └── threads/               # ゴルーチンプール（実装1 + テスト1）
├── gkill_server/
│   └── main.go                # HTTP サーバエントリポイント
└── gkill_launcher/            # ウィンドウを表示しない起動用 exe（Windows のログオン時タスクが起動する。ADR-1004）
    ├── main_windows.go        # gkill_server.exe をウィンドウを表示せずに起動し、ジョブオブジェクトに入れて待つ
    ├── main_other.go          # Windows 以外では「Windows 専用」と出して終わる
    ├── launcher_args.go       # ホーム・ログの場所を引数と環境変数から決める純粋関数
    └── launcher_args_test.go  # launcher_args.go のテスト
```

## `gkill_server/main.go` — HTTP サーバ

ヘッドレスな HTTP サーバとして起動。ブラウザや PWA からアクセスする。
ビルド: `npm run install_server`（フロントエンドの埋め込みから。Go だけなら `npm run go_install`）

起動時のフラグ（サブコマンドにも効く）もここで定義する: `--gkill_home_dir` / `--address` / `--disable_tls` / `--disable_semantic` /
`--cache_in_memory` / `--cache_reps_local` / `--goroutine_pool` / `--cache_clear_count_limit` / `--cache_update_duration` /
`--pre_load_users` / `--log` / `--log_rotate_max_bytes` / `--log_rotate_keep`。

## cobra CLI サブコマンド

サブコマンド（20本）の定義は `common/` にあり、`gkill_server/main.go` が
`AddCommand()` でルートコマンドに登録する:

| サブコマンド | 説明 |
|-------------|------|
| `version` | バージョン情報表示 |
| `idf` | IDF（ファイル）関連操作 |
| `dvnf` | ファイル命名規則・バージョニング → [dvnf/README.md](../dvnf/README.md) 参照 |
| `generate_thumb_cache` | サムネイルキャッシュ生成 |
| `generate_video_cache` | 動画キャッシュ生成 |
| `optimize` | データベース最適化 |
| `update_cache` | キャッシュ更新 |
| `clear_cache` | ディスク上の派生キャッシュ削除 |
| `remove_unused_cache` | 元のデータが無くなって30日たったキャッシュだけを削除 |
| `generate_plugin_cache` | プラグインのキャッシュを稼働中サーバ無しで同期構築（`common/generate_plugin_cache.go`。プラグインバイナリを `--gkill-build-cache` で単独起動） |
| `generate_semantic_cache` | 意味検索用のデータを作る（`common/generate_semantic_cache.go`。稼働中サーバの HTTP クライアントで、計算はこのプロセス。ADR-0118） |
| `reset_password` | パスワードを無効化してリセットURLを再発行（`common/password_admin.go`） |
| `add_tag` | 検索条件 JSON（FindKyouQuery）に一致する Kyou へタグを付与（`common/add_tag.go`。稼働中サーバの HTTP クライアント） |
| `migrate` | データの形を今のバージョンに直す（`common/migrate.go`。サーバを止めてから実行し、先に `$GKILL_HOME/backups/` へバックアップする。`--dry_run` で、行う手順だけを表示。ADR-0224） |
| `install_tools` | 動画のサムネイルと変換に使う ffmpeg / ffprobe、写真のサムネイルを速く作る vips、文用と画像用の意味検索のモデルを `$GKILL_HOME/tools` へ入れる（名前を省くと全部。`common/install_tools.go`。探す・入れるの実装は `gkill/external_tools`） |
| `mcp` | MCP サーバ（`mcp --kind read\|write\|readwrite [--transport stdio\|http] [--config <path>]`、`mcp schema-budget [--update]`）。稼働中サーバの HTTP クライアントで、実装は `gkill/mcp` パッケージ（`common/mcp.go` はコマンドの登録と設定の受け渡しだけ） |
| `setup` | Windows インストーラーが、ファイルをコピーしたあとに呼ぶ手順（移行・自動起動・同梱プラグイン・アカウント。`common/setup.go`。子コマンド `detect`。ADR-1004） |
| `plugin` | 同梱プラグインを利用者のフォルダへ置く・外す・一覧を出す（`install` / `uninstall` / `list`。`common/plugin_install.go`） |
| `autostart` | Windows のログオン時タスクと、意味検索用のデータを毎日作るタスクの登録・解除・起動・停止（`common/autostart.go`） |
| `ai_clients` | AI アプリの設定へ gkill の MCP サーバを登録する・外す（`detect` / `add` / `remove` / `stop`。`common/ai_clients.go`） |

## common/ 配下

詳細は [common/README.md](common/README.md) を参照。

### `common.go`

サーバの初期化ロジック:
- 基本のサブコマンドの定義（`version` / `idf` / `dvnf` / `optimize` / キャッシュ系など。ほかは1コマンド1ファイル）
- ホームの下のフォルダーの場所の決定（`InitGkillOptions`）
- 移行が済んでいないデータでは起動しないことの確認
- `GkillServerAPI` の組み立てと HTTP サーバの起動

### `gkill_log/`（13ファイル）— ログシステム

`log/slog` ベースのカスタムマルチレベルログ（TraceSQL, Trace, Debug, Access, Info, Warn, Error, None の8レベル）。
レベル別ファイル分割、統合ログ、stdout ミラーリング、ホットスワップ、サイズ上限による世代回転に対応。
統合ログとレベル別ログは同時に書かれ、デフォルトでは各32 MiB、旧ログ5世代を保持する。
`--log_rotate_max_bytes` と `--log_rotate_keep` で指定する。

| ファイル | 役割 |
|---------|------|
| `gkill_log.go` | ログシステムの初期化・グローバルロガー設定 |
| `level.go` | ログレベル定義（8レベル） |
| `router.go` | ログメッセージのルーティング（分割/統合ファイル） |
| `routing_handler.go` | ルーティングハンドラ実装 |
| `sinks.go` | FileSink（ファイルベースログ出力） |
| `switch_writer.go` | スレッドセーフな出力先の動的切り替え |
| `sql_log.go` | TRACE_SQL の唯一の入口（引数を先に評価しない） |
| `child_env.go` | 子プロセス（プラグイン）へ渡すログ設定の環境変数（ADR-0313） |
| `*_test.go` | テスト5ファイル（内容は [ABOUT_TEST.md](ABOUT_TEST.md)） |

### `gkill_options/`（4ファイル）— グローバル設定オプション

フラグの値を入れるパッケージ変数（`option.go`）と、ホームのパスの扱い（`home_path.go`）。GkillHomeDir, CacheDir, LogDir, ConfigDir, GoroutinePool, CacheXxxReps など。
フラグの定義は `gkill_server/main.go` にある。

### `threads/`（2ファイル）— ゴルーチンプール

セマフォベースの並行度制限。`gkill_options.GoroutinePool`（デフォルト: `runtime.NumCPU()`）に基づき `Acquire()` / `Release()` で管理。

## 開発ガイドライン

### 新しいサブコマンドの追加

1. `common/` にサブコマンド（cobra.Command）を1ファイルで定義し、`gkill_server/main.go` で `AddCommand()` する
2. サブコマンドのロジックは別パッケージ（例: `dvnf/cmd/`）に分離
3. 共通の初期化ロジックは `common.go` の既存関数を再利用
