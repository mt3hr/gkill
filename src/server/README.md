# server - Go バックエンド

## 概要

gkill の Go バックエンドサーバ。HTTP API、データアクセス層（SQLite3）、CLI ツール群を提供する。
フロントエンドの Vue 3 SPA をバイナリに埋め込み、単一バイナリで配信可能。

## モジュール情報

- **Go モジュール**: `github.com/mt3hr/gkill/src/server`
- **Go バージョン**: 1.26.12
- **go.mod の場所**: `src/server/go.mod`（このディレクトリがモジュールルート）

## ディレクトリ構造

```
server/
├── go.mod                     # Go モジュール定義
├── go.sum                     # 依存関係チェックサム
└── gkill/
    ├── api/                   # HTTP API 共通基盤 → api/README.md
    │   ├── gkill_server_api/  # HTTP ハンドラ（144 handle_*.go + 認証・ルーティング）
    │   ├── embed/             # ビルド生成物（Vue SPA 埋め込み）
    │   ├── find/              # 検索クエリ型
    │   ├── find_word/         # ワード検索の Go 側判定（プラグイン SDK と共用）
    │   ├── gkill_plugin/      # プラグイン通信プロトコル型（PluginManifest / PluginRequest / PluginResponse / PluginKyou）
    │   ├── gpslogs/           # GPS ログパーサ
    │   ├── kftl/              # KFTL パーサ → api/kftl/README.md
    │   ├── message/           # エラー/メッセージコード
    │   ├── req_res/           # Request/Response 構造体 → api/req_res/README.md
    │   ├── safefetch/         # SSRF 対策の共有フェッチ（利用者入力 URL の取得防御）
    │   └── semantic_search/   # 意味検索（近い記録への絞り込みとベクトルの保存。ADR-0118）
    ├── usecase/               # ユースケース層（HTTP 非依存ビジネスロジック）→ usecase/README.md
    ├── dao/                   # データアクセス層 → dao/README.md
    │   ├── account/           # アカウント
    │   ├── account_state/     # セッション・履歴
    │   ├── gkill_notification/# 通知対象
    │   ├── hide_files/        # ファイル隠蔽
    │   ├── migration/         # データの形の移行の手順（実行するのは migrate サブコマンドだけ。ADR-0224）
    │   ├── reps/              # メインリポジトリ → dao/reps/README.md
    │   ├── server_config/     # サーバ設定
    │   ├── share_kyou_info/   # 共有情報
    │   ├── skills/            # 利用者が AI 向けに書くスキル（SKILL.md）の保存（ADR-0634）
    │   ├── sqlite3impl/       # SQLite3 ユーティリティ
    │   ├── unused_cache/      # 元データが無くなったキャッシュを、猶予を置いて消す（ADR-0232）
    │   └── user_config/       # ユーザ設定
    ├── plugin/                # プラグイン作者向け SDK → plugin/README.md
    │   └── sdk/               # sdk.Run() の stdio ループ・Handler・Config
    ├── mcp/                   # MCP サーバ（read / write / readwrite。`gkill_server mcp`）→ mcp/README.md
    ├── dvnf/                  # データバージョニング → dvnf/README.md
    ├── child_process/         # gkill が終わったら一緒に終わる子プロセスの起動（OS 別）
    ├── cli_lang/              # CLI が端末へ出す文言の言語（日本語か英語）を選ぶ
    ├── content_extractor/     # ファイルの中身とプラグインの本文から、意味検索用の文と画像を取り出す（ADR-0125・ADR-0133）
    ├── external_tools/        # ffmpeg / vips / 意味検索のモデルを探す・入れる（install_tools）
    ├── kyou_cursor/           # MCP のページの続きの位置（cursor）の読み書き。本体と mcp/ の両方が使う
    ├── semantic/              # 意味検索のモデルの計算（文。Go と CPU の命令だけで計算する）
    ├── semantic_engine/       # 画像を意味で探すモデルの計算（llama-server を子プロセスで動かす。ADR-0123）
    └── main/                  # CLI エントリポイント → main/README.md
        ├── common/            # 共有初期化・ログ・オプション
        ├── gkill_server/      # HTTP サーバ
        └── gkill_launcher/    # ウィンドウなしの起動用 exe（Windows のログオン時タスク用）
```

## 設計思想

### Repository パターン（4層実装）

各 Kyou データ型に対して一貫した4層構造:

| 層 | ファイル命名 | 役割 |
|---|---|---|
| インタフェース | `xxx_repository.go` | Go interface 定義 |
| SQLite3 実装 | `xxx_repository_sqlite3_impl.go` | DB 直接操作 |
| キャッシュ付き | `xxx_repository_cached_sqlite3_impl.go` | キャッシュラッパー |
| 一時リポジトリ | `xxx_temp_repository.go` / `xxx_repository_temp_sqlite3_impl.go` | トランザクション用 |

### Append-Only DAO

データ更新は既存レコードの上書きではなく、新レコードの追加で表現。
変更履歴が自然に保持される設計。

### 単一バイナリ配信

`api/embed.go` の `//go:embed` ディレクティブで、`api/embed/` の下の Vue SPA（`html/`）・HTML 出力テンプレート（`export/`）・
翻訳（`i18n/`）・マニュアル（`manual/`）・`version.json` をバイナリに埋め込む。どれもビルドが作るファイルで、
`npm run install_server` が全部を作ってコピーしてから `go install` する（順序は [src/README.md](../README.md) のビルドパイプライン）。

## 主要依存ライブラリ

| ライブラリ | 用途 |
|-----------|------|
| `gorilla/mux` | HTTP ルーティング |
| `modernc.org/sqlite` | SQLite3 ドライバ（pure Go） |
| `spf13/cobra` | CLI コマンド構造 |
| `spf13/viper` | `dvnf` サブコマンドの設定ファイルの読み取り |
| `go-git/go-git/v5` | Git コミットログ読み取り |
| `google/uuid` | UUID 生成 |
| `SherClockHolmes/webpush-go` | Web Push 通知 |
| `PuerkitoBio/goquery` | HTML パース（URLog サムネイル取得等） |
| `twpayne/go-gpx` | GPX ファイルパース |
| `rwcarlsen/goexif` | EXIF 情報読み取り |
| `fsnotify/fsnotify` | ファイル変更監視 |
| `nicksnyder/go-i18n/v2` | サーバ側 i18n |
| `golang.org/x/text`（`golang.org/x/net/html/charset` 経由） | 文字コード変換（URLog の題名取得で UTF-8 でないページを読む） |

## ビルド方法

```bash
# フロントエンドのビルドと埋め込みから go install まで（リポジトリ直下で実行する）
npm run install_server

# 埋め込み済みのとき、Go だけを入れ直す
npm run go_install

# 全パッケージのビルド確認
cd src/server
go build ./...
```

**前提条件:**
- Go 1.26.12+（`src/server/go.mod` が `go 1.26.12` を宣言）
- Go だけをビルドするときは、`api/embed/` へのコピーが済んでいること（済んでいないと、コンパイルは通るが起動直後に終了する）

## コード規約

### ファイル命名

- snake_case（例: `gkill_server_api.go`, `kmemo_repository_sqlite3_impl.go`）
- OS 別実装: `*_windows.go`, `*_other.go`
- テスト: `*_test.go`（`api/find_filter_test.go`, `api/gkill_server_api/` 内等）

### パッケージ構成

- `api/` — HTTP API 共通基盤（FindFilter、エラー/メッセージ型、リクエスト/レスポンス型、KFTL パーサ）と HTTP ハンドラ（`gkill_server_api/`）
- `usecase/` — HTTP 非依存のビジネスロジック。ハンドラから呼び出される共通処理（追加・更新・取得）
- `dao/` — データアクセス。SQL クエリとエンティティ定義
- `main/` — エントリポイントと CLI。初期化ロジック
- `dvnf/` — 独立したユーティリティ機能

### ハンドラパターン

全ハンドラは `gkill_server_api/` パッケージ内の `GkillServerAPI` 構造体のメソッドとして実装。
リクエストの JSON デコード → バリデーション → ユースケース層呼び出し → レスポンス返却の流れ。

## 関連ドキュメント

- [api/README.md](gkill/api/README.md) — HTTP API 共通基盤・ハンドラ層（全111エンドポイント一覧）
- [api/gkill_server_api/README.md](gkill/api/gkill_server_api/README.md) — HTTP ハンドラ（255ファイル）
- [api/kftl/README.md](gkill/api/kftl/README.md) — KFTL パーサ
- [api/req_res/README.md](gkill/api/req_res/README.md) — Request/Response 構造体
- [api/message/README.md](gkill/api/message/README.md) — エラーコード・メッセージコード
- [api/find/README.md](gkill/api/find/README.md) — 検索クエリ型定義
- [usecase/README.md](gkill/usecase/README.md) — ユースケース層（HTTP 非依存ビジネスロジック）
- [dao/README.md](gkill/dao/README.md) — データアクセス層
- [dao/reps/README.md](gkill/dao/reps/README.md) — メインリポジトリ
- [main/README.md](gkill/main/README.md) — CLI エントリポイント
- [main/common/README.md](gkill/main/common/README.md) — CLI 共通基盤（ログ、オプション、スレッド管理）
- [dvnf/README.md](gkill/dvnf/README.md) — データバージョニング
- [plugin/README.md](gkill/plugin/README.md) — プラグインシステム（SDK・通信プロトコル）
- [mcp/README.md](gkill/mcp/README.md) — MCP サーバ
