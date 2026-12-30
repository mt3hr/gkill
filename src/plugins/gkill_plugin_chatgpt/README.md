# gkill_plugin_chatgpt

ChatGPT のチャット履歴を gkill タイムラインに表示するプラグイン。ChatGPT からエクスポートした ZIP を解凍せずにそのまま読み込み、会話を Kyou として gkill に統合する。

## セットアップ

### 1. データファイルの準備

ChatGPT の設定ページ（Settings → Data controls → Export data）からチャット履歴をエクスポートし、届いた ZIP を**解凍せず**そのまま置く。ZIP の中の `conversations-000.json` などの分割ファイル（無ければ `conversations.json`）を読む。

### 2. ビルド

```bash
cd src/plugins/gkill_plugin_chatgpt
go build -o gkill_plugin_chatgpt .
# Windows の場合
go build -o gkill_plugin_chatgpt.exe .
```

### 3. 配置

```
$GKILL_HOME/plugins/{userID}/gkill_plugin_chatgpt/
├── manifest.json           # このディレクトリの manifest.json をコピー
├── gkill_plugin_chatgpt    # ビルドしたバイナリ（.exe は自動補完）
├── config.json             # データソース設定（初回起動時に自動生成される）
└── <エクスポート>.zip       # ChatGPT からエクスポートした ZIP（解凍しない）
                            # （config.json で別フォルダを指定するなら不要）
```

キャッシュは gkill のキャッシュディレクトリに作られる。
`gkill_server clear_cache plugin <all|user_id...>` で削除でき、次回起動時に作り直される。

```
$GKILL_HOME/caches/plugin_cache/{userID}/gkill_plugin_chatgpt/cache.db
```

以前のバージョンはプラグインフォルダ直下に `cache.db` を作っていた。移行はしないので、
残っている古い `cache.db` `cache.db-wal` `cache.db-shm` は手動で消してよい。

### 4. データソースのフォルダを指定する

プラグインの初回起動時に、`manifest.json` と同じフォルダに `config.json` が
**自動生成される**。これを編集してデータソースを指定する。既存ファイルは上書きされない。

```json
{
  "_comment": "書式の説明（読み飛ばされるので消してよい）",
  "_example_source_dirs": ["$GKILL_USER_DATA/ChatGPT", "~/Downloads/chatgpt_export/*.zip"],
  "source_dirs": [
    "$GKILL_USER_DATA/ChatGPT",
    "$GKILL_USER_DATA/ChatGPT_*"
  ]
}
```

- 配列でも文字列（改行区切り）でも書ける
- **ZIP しか読まない。解凍しないこと。** 解凍したフォルダや取り出した `conversations.json` は読まず、
  設定画面の「スキャンで見つかった問題」に「ZIP ではないので読みません」と出る
- ワイルドカード `*` `**` `?` `[]` が使える。マッチしたフォルダは再帰的にスキャンして
  `*.zip` を探し、ZIP の中の `conversations-000.json` などの分割ファイル（無ければ `conversations.json`）を読む。ZIP を直接指定してもよい
- 先頭の `~` と環境変数（`$HOME` など）を展開する
  （Windows サービスとして動かす場合は実行アカウントのホームになるため、絶対パスが確実）
- デフォルトは上の2つ。`$GKILL_USER_DATA` はその利用者のデータのフォルダ（デフォルトでは `$GKILL_HOME/datas/{userID}`）で、`ChatGPT` のフォルダはプラグインが作る
- `source_dirs` を空にすると、デフォルトの場所と、プラグインフォルダ直下を見る
- `_` で始まるキーは書式の説明用。プラグインは読まないので消してよい
- `language` は設定画面・本文表示の言語（`ja` `en` `zh` `ko` `es` `fr` `de`）。無ければ OS の言語（7言語のどれでもなければ英語）。
  設定画面の言語の欄からも変えられる。訳すのは画面の文言と送り手のラベルだけで、会話の本文とタイトルは書き出しのまま
- 編集は次の検索から反映される（gkill の再起動は不要）

現在の指定・ZIP 内の会話ファイル数・スキャンで見つかった問題は、gkill のプラグイン設定画面で確認できる。新しいエクスポートの ZIP を同じフォルダに足すと、同じ会話は `update_time` が新しいほうだけを使い、古い ZIP にしか無い会話は残る。

### manifest.json / config.json の出力

`manifest.json` はバイナリに埋め込まれている。配置先で出力させることもできる。
デフォルトの `config.json` も同様に出力できる（通常は起動時に自動生成されるので不要）。

```bash
./gkill_plugin_chatgpt --gkill-print-manifest > manifest.json
./gkill_plugin_chatgpt --gkill-print-config   > config.json
```

## プラグイン情報

| 項目 | 値 |
|---|---|
| `rep_name` | `ChatGPT` |
| `data_type` | `chatgpt_conversation` |
| プロトコルバージョン | `1` |
| 最小 gkill バージョン | `1.1.15` |

## ファイル構成

| ファイル | 内容 |
|---|---|
| `main.go` | エントリポイント、SDK ハンドラ登録 |
| `loader.go` | ZIP 内の `conversations*.json` の選別・要素ごとの逐次読み込み・同じ会話 ID のまとめ |
| `cache.go` | SQLite3 キャッシュ（テーブル定義・差分判定。`model` 列は返事のモデル名 `message.metadata.model_slug`） |
| `render.go` | 会話詳細の HTML（SDK の `chatview` へ変換する。ラベルは「あなた」/「ChatGPT」、モデル名をチップに。[ADR-0315](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)） |
| `html.go` | 設定画面の HTML 生成 |
| `types.go` | ChatGPT エクスポート形式の型定義 |
| `manifest.json` | プラグインメタ情報 |
| `go.mod` | 独立 Go モジュール |

## 関連資料

- プラグイン SDK: [`src/server/gkill/plugin/README.md`](../../server/gkill/plugin/README.md)
- プラグインシステム全体: [`src/plugins/README.md`](../README.md)
