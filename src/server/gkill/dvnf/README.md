# dvnf - ファイル命名規則・バージョニング

## 概要

DVNF（DeVice Name Folder Naming Framework）は、デバイス名フォルダの命名規則に基づいてファイルのバージョン管理とコピー・移動を行うユーティリティ。
gkill の CLI サブコマンドとして提供され、`gkill_server dvnf` コマンドで呼び出される。

## ディレクトリ構造

```
dvnf/
├── dvnf.go          # コアロジック（バージョニング・ファイル操作）
└── cmd/             # cobra CLIサブコマンド
    ├── dvnf_cmd.go  # dvnf ルートコマンド定義
    ├── copy.go      # dvnf copy サブコマンド
    ├── get.go       # dvnf get サブコマンド
    └── move.go      # dvnf move サブコマンド
```

## ファイル一覧（5ファイル）

| ファイル | 役割 |
|---------|------|
| `dvnf.go` | DVNF のコアロジック。ファイルのバージョン管理、コピー・移動の実装 |
| `cmd/dvnf_cmd.go` | cobra による `dvnf` ルートコマンドの定義。サブコマンドの登録 |
| `cmd/copy.go` | `dvnf copy` サブコマンド — ファイルのバージョン付きコピー |
| `cmd/get.go` | `dvnf get` サブコマンド — バージョン情報の取得 |
| `cmd/move.go` | `dvnf move` サブコマンド — ファイルのバージョン付き移動 |

## CLI コマンド

```
gkill_server dvnf copy <src> <dst>   # バージョン付きファイルコピー
gkill_server dvnf get <path>         # ファイルのバージョン情報取得
gkill_server dvnf move <src> <dst>   # バージョン付きファイル移動
```

### 除外フラグ

`copy` / `move` は2種類の除外を持つ。**別々に保持**しており、`--ignore` に
パターンを足す形にはしないこと（pflag の `StringArray` は最初の指定でデフォルト値を
置き換えるので、`.gkill` や `Thumbs.db` の除外が消える）。

| フラグ | 一致の判定 | 用途 |
|---|---|---|
| `--ignore` / `-i` | ファイル名の完全一致 | デフォルトは `gkill_options.IDFIgnore`（`.gkill` など） |
| `--ignore_pattern` | `filepath.Match` のパターン | 拡張子で弾く（`*.tmp` / `*.crdownload` / `*.part` など） |

書き方が正しくないパターンは、エラーも出ずに「何にも一致しない」扱いになり、除外されないままコピー・移動してしまう。
`validateIgnorePatterns` が動き出す前に弾く。フラグの全一覧は
[dvnf-rep-type-spec.md](../../../../documents/reverse/dvnf-rep-type-spec.md)。

## 設計思想

- cobra のサブコマンドパターンに従い、`cmd/` 配下にコマンド定義を配置
- コアロジック（`dvnf.go`）と CLI 定義（`cmd/`）を分離
- `src/server/gkill/main/common/` から cobra ルートコマンドに登録される
