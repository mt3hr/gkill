# gkill_plugin_claudecode

Claude Code のチャットログ（セッション JSONL）を gkill タイムラインに表示するプラグイン。
**自分の発言で1件、それに対する一連の応答で1件**として扱う。
ChatGPT / Claude.ai プラグインと同じく、タイムラインに「あなた」と「応答」が交互に並ぶ。

Claude の応答はツール実行を挟んで何度も分かれるが、**次に自分が発言するまでをまとめて1件**にする。
応答は**最後のテキストを本文**にし、それより前のテキスト・ツール実行・thinking・システム通知は
「作業の経過」1つにまとめる（Codex プラグインと同じ組み方。1セッションで数百回に及ぶツール実行を並べると会話が読めないため）。
描画は SDK の `chatview` が担い、ChatGPT / Claude.ai / Codex と見た目を揃えている
（[ADR-0315](../../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)）。

## セットアップ

### 1. ビルド

```bash
cd src/plugins/gkill_plugin_claudecode
go build -o gkill_plugin_claudecode .
# Windows の場合
go build -o gkill_plugin_claudecode.exe .
```

### 2. 配置

```
$GKILL_HOME/plugins/{userID}/gkill_plugin_claudecode/
├── manifest.json             # このディレクトリの manifest.json をコピー
├── gkill_plugin_claudecode   # ビルドしたバイナリ（.exe は自動補完）
└── config.json               # データソースのフォルダ指定（初回起動時に自動生成。次項参照）
```

キャッシュは gkill のキャッシュディレクトリに作られる。

```
$GKILL_HOME/caches/plugin_cache/{userID}/gkill_plugin_claudecode/cache.db
```

`manifest.json` はバイナリに埋め込まれているので、配置先で出力させることもできる。
配布スクリプトは
バイナリだけを配り、`manifest.json` が無ければこれで生成する。バイナリと必ず一致する。
デフォルトの `config.json` も同様に出力できる（通常は起動時に自動生成されるので不要）。

```bash
./gkill_plugin_claudecode --gkill-print-manifest > manifest.json
./gkill_plugin_claudecode --gkill-print-config   > config.json
```

### 3. データソースのフォルダを指定する

プラグインの初回起動時に、`manifest.json` と同じフォルダに `config.json` が
**自動生成される**。これを編集してデータソースを指定する。既存ファイルは上書きされない。
デフォルトは Claude Code の書き出し先（`~/.claude/projects`）と `$GKILL_USER_DATA/ClaudeCode`・`$GKILL_USER_DATA/ClaudeCode_*` なので、この場所で足りるなら触らなくてよい。
`$GKILL_USER_DATA` はその利用者のデータのフォルダ（デフォルトでは `$GKILL_HOME/datas/{userID}`）で、`ClaudeCode` のフォルダはプラグインが作る。ほかの端末のログをコピーして置くのに使う。

```json
{
  "_comment": "書式の説明（読み飛ばされるので消してよい）",
  "_example_source_dirs": ["~/.claude/projects", "D:/backup/ClaudeCode_*/**/*.jsonl"],
  "source_dirs": [
    "C:\\Users\\user\\.claude\\projects",
    "~/PC/ClaudeCode_*"
  ]
}
```

`_` で始まるキーは書式の説明用。プラグインは読まないので消してよい。

**複数指定**は配列で書く（1つなら文字列でも可。文字列を改行 `\n` で区切ってもよい）。

**ワイルドカード**が使える。マッチしたフォルダは再帰的にスキャンし、マッチしたファイルはそのまま
対象にする。

| 書き方 | 意味 |
|---|---|
| `C:\Users\user\.claude\projects` | そのフォルダを再帰的にスキャン |
| `~/.claude/projects/C--Users-user-Git-*` | 特定のプロジェクトだけを選ぶ |
| `~/PC/ClaudeCode_*` | dvnf の日付付きフォルダをパターンで取り込む |
| `C:\logs\**\*.jsonl` | `**` で階層をまたいで jsonl だけ取り込む |

先頭の `~` と環境変数（`$HOME` など）も展開される。同じセッションが複数の指定に含まれても、
Kyou の ID が UUID なので重複は自然に統合される。

> **Windows サービスで動かしている場合の注意**
> `GkillServer` は LocalSystem で動くことがある。Go の `os.UserHomeDir()` は Windows では
> `%USERPROFILE%` を見るため、`~` やデフォルト値は実行アカウントのホーム
> （LocalSystem なら `C:\Windows\system32\config\systemprofile`）を指してしまう。
> サービス配下では**絶対パスで書くのが確実**。

**編集は次の検索から反映される**（gkill の再起動は不要）。SDK は `config.json` をプロセス起動時に
一度しか読まない（無ければそこでデフォルト値を書き出す）ため、このプラグインは毎回 `sdk.LoadConfig` で
読み直している。

現在の設定・パターンの展開結果・読み込み状況（対象ファイル数・Kyou数・最終スキャン時刻）は、
gkill のプラグイン設定画面（`get_config_html`）で確認できる。何にもマッチしなかった指定もそこに出る。
設定画面の保存ボタンは `postMessage` 経由で gkill 本体の設定ダイアログが代わりに行い、`post_plugin_config` として保存される（`config.json` の直接編集も可）。

ファイル種別はパスではなく中身で判定する。そのため次のどちらの配置でも読める。

- Claude Code が書く入れ子の配置: `~/.claude/projects/<プロジェクト>/<セッションID>.jsonl`
- 平置きにコピーした配置: 同じフォルダに `<セッションID>.jsonl` と `agent-<ID>.jsonl` が並ぶ形

### 4. 取り込み元のログを保管する（`archive_sources`）

`config.json` の `archive_sources` が `true` なら、キャッシュを作るたびに取り込み元のログをプラグインフォルダの `source_archive/` へコピーする（元の絶対パスをそのまま階層にする。例: `C:\a\b.jsonl` → `source_archive\C\a\b.jsonl`）。Claude Codeがログを消しても、コピーから記録が残る（記録の ID は変わらない）。コピーは**元が消えたものだけ**読み、元と並べては読まない。

- `*.jsonl`（会話ログ）は追記だけのログとして、元が大きくなったときだけコピーし直し、コピーを縮めない
- `*.meta.json`（サブエージェントの説明）は、更新時刻か大きさが違えばコピーし直す

新しく作る雛形は `true`、キーの無い既存の `config.json` はオフとして扱う。設定画面のチェックとインストーラーのチェックでも変えられる。**オフにしても、コピー済みの分は読み続ける**（要らなければ `source_archive/` を消す）。プラグインを外しても `source_archive/` は残る。設定画面に保管先・コピーしたファイルの数・コピーから読んでいるファイルの数が出る。設計は [ADR-0324](../../../documents/adr/0324-plugins-keep-source-logs-in-plugin-folder.md)。

## 取り込む内容

| ファイル | 用途 |
|---|---|
| `<セッションID>.jsonl` | メインのトランスクリプト。ここから発言を切り出す |
| `agent-<ID>.jsonl` | サブエージェントの会話。Agent ツールを実行した発言に折りたたんで表示 |
| `agent-<ID>.meta.json` | サブエージェントの種別・説明・`toolUseId`。親との紐付けに使う |
| `history.jsonl` | 対象外（プロンプト履歴のみで会話の文脈がない） |

Kyou になるのは次の2種類。

| 種類 | 内容 |
|---|---|
| 自分の発言 | プロンプト本文。青背景で「あなた」と表示 |
| 一連の応答 | 次に自分が発言するまでの Claude の応答すべて。グレー背景で「Claude Code」と表示 |

応答の本文は**最後のテキスト応答**。それより前のものは「🛠 作業の経過」1つの折りたたみに時系列で入る。

- それより前のテキスト応答（途中報告）
- ツール実行（ツール名と**入力の1行要約**のみ。実行結果は保持しない）
- thinking
- サブエージェントの会話（起動したツール実行の中にさらに折りたたむ）
- `task-notification` などシステム発の入力（1行の注記）
- `AskUserQuestion` への回答（「あなたの回答: 質問: 回答」の1行の注記。回答は JSONL では人間の発言レコードではなく
  `tool_result` の `toolUseResult.answers` に入るので、「あなた」の Kyou には分けない）

本文の上にはセッション名と、チップとして**プロジェクト名・ブランチ名・モデル名**（assistant レコードの `message.model`）・
**所要時間**（応答の最初のレコードから最後に触ったレコードまで。バックグラウンドの待ちや通知も含む）が出る。
本文のコードフェンス（三連のバッククォート）とインラインコードはコードとして描き、それ以外はプレーンテキストのまま。

応答の**開始時刻**でタイムラインに並び、`UpdateTime` には最後のレコードの時刻が入る。

## 動作の要点

- **Kyou の ID** は、自分の発言ならそのレコードの `uuid`、応答なら最初のレコードの `uuid`。
  同じセッションが複数フォルダにあっても重複しない
- **人間の発言の判定**は `promptSource` で行う。CLI は `typed`（打った）/ `queued`（待ち行列から配送）。
  デスクトップアプリと Agent SDK 経由（`entrypoint` が `claude-desktop` / `sdk-cli`）は人間の発言も自動入力も
  `sdk` で届くので、`origin.kind` が `human` のものだけを「あなた」にする。`origin` の無い `sdk`
  （他セッションからのメッセージ、定型文の自動実行）と `system`（`task-notification`）は応答の注記にまとめる。
  `sdk` を見ていなかった間、デスクトップのセッションは人間の発言が1件も出ず、セッション全体が「Claude」1件に
  まとまっていた。判定規則を変えたときは `cacheSchemaVersion` を上げて全セッションを作り直させる
  （差分更新はファイルの mtime/サイズしか見ないので、触っていないセッションが旧規則のまま残る）
- **タイトル**は `ai-title` の最後の値。デスクトップアプリのセッションには `ai-title` が無いので、
  無ければ `custom-title`（`customTitle`）の最後の値を使う
- **作業中に送ってターン途中で吸収された発言**（`queue-operation` の `remove`、`reason: absorbed_mid_turn`）は
  新形式では user レコードにならず `queue-operation` の `content` にしか残らないため、Kyou にしていない（旧形式でも同様）
- **タグは付けない**。gkill のタグ一覧（`get_all_tag_names`）にはプラグインが返したタグが載らず、
  タグを付けると rykv のデフォルトの絞り込み「no tags」から漏れて何も表示されなくなるため。
  プロジェクト名・ブランチ名・モデル名は詳細HTMLのチップで表示し、ワード検索の対象にも含めている
- **キャッシュ** は `cache.db`（SQLite3）。ファイル単位で mtime とサイズを見て、
  変化のあったセッションだけ作り直す。百MB 超のソース（数百セッション）で初回十数秒、以降は1秒未満。
  スキーマを変えたときは `cache_meta` の `schema_version` を見て自動で作り直す
- **キャッシュの保存場所** は gkill のキャッシュディレクトリ配下
  `$GKILL_HOME/caches/plugin_cache/{userID}/gkill_plugin_claudecode/cache.db`。
  `gkill_server clear_cache plugin <all|user_id...>` で削除でき、次回起動時に作り直される。
  以前のバージョンはプラグインフォルダ直下に `cache.db` を作っていた。移行はしないので、
  残っている古い `cache.db` `cache.db-wal` `cache.db-shm` は手動で消してよい
- **長い行**への対応: トランスクリプトには100万文字を超える行が実在するため、
  `bufio.Scanner` ではなく `bufio.Reader.ReadString` で読む

## プラグイン情報

| 項目 | 値 |
|---|---|
| `rep_name` | `ClaudeCode` |
| `data_type` | `claude_code_turn` |
| プロトコルバージョン | `1` |
| 最小 gkill バージョン | `1.1.15` |

## ファイル構成

| ファイル | 内容 |
|---|---|
| `main.go` | エントリポイント、SDK ハンドラ登録、検索フィルタ |
| `loader.go` | 指定のパターン展開・フォルダスキャン・JSONL パース・Kyou の切り出し・サブエージェント紐付け |
| `cache.go` | SQLite3 キャッシュ（ファイル単位の差分更新。解析規則やモデル名の取り出し方を変えたら `cacheSchemaVersion` を上げる） |
| `render.go` | 詳細 HTML（最後のテキストを本文、残りを作業の経過に分けて SDK の `chatview` へ変換する） |
| `html.go` | 設定画面の HTML 生成 |
| `types.go` | JSONL レコードと Kyou の型定義 |
| `loader_test.go` | Kyou の切り出し・種別判定・要約・モデル名のユニットテスト |
| `render_test.go` | 詳細 HTML（ラベル・本文と経過の分け方・チップ・エスケープ）のユニットテスト |
| `source_archive_test.go` | 取り込み元のログの保管（元が消えてもコピーから記録が残る・保管しないと消える・デフォルト値）のテスト |
| `unreachable_source_test.go` | 取り込み元のドライブを外しても記録が残り、本当に消えたら消えることのテスト |
| `testdata/` | テスト用の合成トランスクリプト（`session-main.jsonl` が CLI 形式、`session-desktop.jsonl` がデスクトップアプリ形式） |
| `manifest.json` | プラグインメタ情報 |
| `go.mod` | 独立 Go モジュール |

## テスト

```bash
cd src/plugins/gkill_plugin_claudecode
go test ./...
```

`npm test` は `npm run test_plugins`（`src/tools/test_plugins.mjs`）を含むため、このテストも自動実行される。単独で回す場合は上記コマンドを使う。

## 関連資料

- プラグイン SDK: [`src/server/gkill/plugin/README.md`](../../server/gkill/plugin/README.md)
- プラグインシステム全体: [`src/plugins/README.md`](../README.md)
