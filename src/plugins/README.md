# plugins - 外部プラグイン

## 概要

gkill のプラグインシステム。外部データソース（AIチャット履歴など）を Kyou としてタイムラインに表示する。
プラグインは独立した Go バイナリとして実装し、gkill_server と **stdio 改行区切り JSON** で通信する。

## ディレクトリ構造

```
plugins/
├── examples/
│   └── gkill_example/          # サンプルプラグイン（固定Kyouを返す）
│       ├── main.go
│       ├── go.mod
│       ├── manifest.json
│       └── README.md
├── gkill_plugin_claudeai/       # Claude.ai チャット履歴プラグイン
│   ├── main.go
│   ├── loader.go
│   ├── source.go
│   ├── cache.go
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── types.go
│   ├── render.go               # 本文 HTML（SDK の chatview へ変換する）
│   ├── html.go                 # 設定画面（SDK の configview へ変換する）
│   ├── *_test.go               # テストのたびに archive/zip で ZIP を組む
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_chatgpt/        # ChatGPT チャット履歴プラグイン
│   ├── main.go
│   ├── loader.go
│   ├── source.go
│   ├── cache.go
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── types.go
│   ├── render.go               # 本文 HTML（SDK の chatview へ変換する）
│   ├── html.go                 # 設定画面（SDK の configview へ変換する）
│   ├── *_test.go               # テストのたびに archive/zip で ZIP を組む
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_fitbit/        # Fitbit / Google Health 日別集計プラグイン
│   ├── main.go
│   ├── config.go
│   ├── metrics.go
│   ├── loader.go
│   ├── timeparse.go
│   ├── builder.go
│   ├── cache.go
│   ├── data_source.go          # 同じ日に並ぶデータソース（時計 / スマホ）の採り方
│   ├── query.go
│   ├── render.go
│   ├── html.go
│   ├── uuid.go
│   ├── types.go
│   ├── *_test.go
│   ├── testdata/
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_gemini/         # Gemini 会話履歴プラグイン（Google Takeout のマイ アクティビティ）
│   ├── main.go
│   ├── source.go               # 読むエントリの判定（名前ではなく位置で選ぶ）・差分の署名
│   ├── loader.go               # 要素ごとの逐次読み込み・1回のやり取りへの変換・世代をまたぐまとめ
│   ├── htmltext.go             # 返答の HTML を markdown 風の平文へ変換する
│   ├── cache.go
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── uuid.go                 # Kyou ID の導出（書き出しにメッセージ ID が無い）
│   ├── types.go
│   ├── render.go               # 本文 HTML（SDK の chatview へ変換する）
│   ├── html.go                 # 設定画面（SDK の configview へ変換する）
│   ├── *_test.go               # テストのたびに archive/zip で ZIP を組む
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_google_locationhistory/  # Google ロケーション履歴プラグイン
│   ├── main.go
│   ├── formats.go
│   ├── parsers.go
│   ├── source.go
│   ├── cache.go
│   ├── html.go
│   ├── types.go
│   ├── *_test.go
│   ├── testdata/
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_healthconnect/  # Android ヘルスコネクトの書き出し（ZIP の中の SQLite）
│   ├── main.go                 # sdk.Handler の登録、行 → Kyou と型別データ（KC / TimeIs）
│   ├── source.go               # ZIP の中の health_connect_export.db を探し、中身（CRC32:Size）ごとに書き出しをまとめる
│   ├── extract.go              # DB を一時ファイルへ展開して読み、すぐ消す
│   ├── hcdb.go                 # 書き出しの DB を読む（表と列の有無・アプリ名・優先順位・記録）
│   ├── priority.go             # 累積値を優先順位で時間区間ごとにまとめる
│   ├── vitals.go / sessions.go / measurements.go
│   ├── ingest.go               # 書き出し1つ → 日別の値・測定・セッション
│   ├── cache.go                # 書き出しの同期・再集計・不要な行の削除
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── series.go / hcconst.go  # 記録の名前・単位・桁、ヘルスコネクトの定数
│   ├── query.go / html.go / config.go / types.go / uuid.go
│   ├── *_test.go               # テストの中で DB を組み archive/zip で包む
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_claudecode/     # Claude Code チャットログプラグイン
│   ├── main.go
│   ├── loader.go
│   ├── cache.go
│   ├── types.go
│   ├── render.go               # 本文 HTML（SDK の chatview へ変換する）
│   ├── html.go                 # 設定画面（SDK の configview へ変換する）
│   ├── loader_test.go
│   ├── render_test.go
│   ├── testdata/
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_codex/          # Codex CLI セッションログプラグイン
│   ├── main.go
│   ├── types.go
│   ├── reader.go               # 巨大行(実データで数十MB級)に耐えるレコードリーダ
│   ├── scan.go
│   ├── loader.go               # ファイル → 正規化した要素列
│   ├── fold.go                 # 要素列 → Kyou、サブエージェントの集約
│   ├── cache.go
│   ├── query.go                # 読み取り(ロックを取らない)
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── config.go
│   ├── render.go
│   ├── html.go
│   ├── uuid.go
│   ├── *_test.go
│   ├── testdata/
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_antigravity/    # Antigravity のチャットログ
│   ├── main.go
│   ├── types.go
│   ├── config.go
│   ├── scan.go                 # 読むファイルの判定・会話IDを祖先フォルダ名から採る
│   ├── loader.go               # transcript_full.jsonl → 発言の列
│   ├── summaries.go            # conversation_summaries.db から会話タイトルとプロジェクト名
│   ├── cache.go
│   ├── query.go                # 読み取り(ロックを取らない)
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── render.go               # 本文 HTML（SDK の chatview へ変換する）
│   ├── html.go                 # 設定画面（SDK の configview へ変換する）
│   ├── uuid.go
│   ├── *_test.go
│   ├── testdata/               # 合成の会話2件
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_archived_git_commit_log/  # zip に固めた Git リポジトリのコミットログ
│   ├── main.go
│   ├── types.go
│   ├── scan.go                 # zip 内のパスから .git の場所と rep 名を決める・リポジトリごとのハッシュ値
│   ├── gitread.go              # .git のエントリを memfs へ書き込み go-git で読む
│   ├── cache.go
│   ├── query.go                # 読み取り(ロックを取らない)
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── config.go
│   ├── render.go
│   ├── html.go
│   ├── *_test.go               # テストのたびに go-git でリポジトリを作って zip にする
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
├── gkill_plugin_twitter/        # X（Twitter）の「データのアーカイブ」（投稿・Grok の会話・DM・いいね）
│   ├── main.go
│   ├── types.go                # 書き出しの data/*.js の形
│   ├── source.go               # 読むエントリの判定（個人情報のファイルは開かない）・差分の署名
│   ├── loader.go               # data/*.js → 記録、ID の導出、複数の書き出しのまとめ
│   ├── kyous.go                # 記録 → Kyou（いいねは URLog）、応答の大きさの上限
│   ├── cache.go / message_query.go
│   ├── builder.go              # 常駐バックグラウンドビルダ
│   ├── render.go               # 本文 HTML（写真は ZIP から読んで埋め込む）
│   ├── html.go / i18n.go / uuid.go / data_folder.go
│   ├── *_test.go               # テストの中で archive/zip で ZIP を組む
│   ├── go.mod / go.sum
│   ├── manifest.json
│   └── README.md
└── gkill_plugin_vrchat/         # VRChat の出力ログ（TimeIs・URLog・Kmemo を1本で返す）
    ├── main.go                 # sdk.Handler の登録、行 → Kyou と型別データ
    ├── types.go
    ├── parse.go                # 出力ログ1つ → 出来事の列
    ├── records.go              # 出来事の列 → 記録（滞在・同部屋・出来事、ID の導出）
    ├── scan.go
    ├── cache.go                # 起動キーごとの作り直し
    ├── query.go                # 読み取り(ファイルを開かない)
    ├── builder.go              # 常駐バックグラウンドビルダ
    ├── config.go
    ├── html.go                 # 設定画面（本文 HTML は持たない。型別ビューが描く）
    ├── uuid.go
    ├── *_test.go
    ├── testdata/               # 合成のログ
    ├── go.mod / go.sum
    ├── manifest.json
    └── README.md
```

## 提供プラグイン

| プラグイン | data_type | 概要 |
|---|---|---|
| [`gkill_example`](examples/gkill_example/README.md) | `example_kyou` | サンプル実装。固定Kyouを2件返す |
| [`gkill_plugin_antigravity`](gkill_plugin_antigravity/README.md) | `antigravity_turn` | Google Antigravity のチャットログを、自分の発言と一連の応答に分けてタイムライン表示 |
| [`gkill_plugin_claudeai`](gkill_plugin_claudeai/README.md) | `claude_conversation` | Claude.ai のチャット履歴をタイムライン表示 |
| [`gkill_plugin_chatgpt`](gkill_plugin_chatgpt/README.md) | `chatgpt_conversation` | ChatGPT のチャット履歴をタイムライン表示 |
| [`gkill_plugin_claudecode`](gkill_plugin_claudecode/README.md) | `claude_code_turn` | Claude Code のチャットログを、自分の発言と一連の応答に分けてタイムライン表示 |
| [`gkill_plugin_codex`](gkill_plugin_codex/README.md) | `codex_turn` | Codex CLI のセッションログを、自分の発言と一連の応答に分けてタイムライン表示（サブエージェントは親にまとめる） |
| [`gkill_plugin_fitbit`](gkill_plugin_fitbit/README.md) | `kc` | Google Takeout の Fitbit / Google Health を日別集計し、数値記録として返す（推移グラフで集計できる） |
| [`gkill_plugin_gemini`](gkill_plugin_gemini/README.md) | `gemini_conversation` | Gemini の会話履歴（Google Takeout の「マイ アクティビティ」→「Gemini アプリ」）をタイムライン表示。1回のやり取りが自分のプロンプトと返答の2件になる |
| [`gkill_plugin_google_locationhistory`](gkill_plugin_google_locationhistory/README.md) | `google_location_visit` | Google Takeout のロケーション履歴を位置情報ログとして読み込む（記録は作らない） |
| [`gkill_plugin_healthconnect`](gkill_plugin_healthconnect/README.md) | `kc`（代表。各記録は `kc` / `timeis_start`） | Android ヘルスコネクトの書き出しから、歩数・睡眠・心拍などの日別の数値・体重や血圧の測定ごとの数値・睡眠と運動の時間帯を返す。複数のアプリの重なりはヘルスコネクトの優先順位でまとめる |
| [`gkill_plugin_archived_git_commit_log`](gkill_plugin_archived_git_commit_log/README.md) | `git_commit_log` | zip に固めて保管した Git リポジトリのコミットログを、稼働中の Git リポジトリと同じ形（rep 名はリポジトリ名・ID はコミットハッシュ）で返す。zip は展開しない |
| [`gkill_plugin_twitter`](gkill_plugin_twitter/README.md) | `urlog`（代表。各記録は `twitter_tweet` / `twitter_grok` / `twitter_dm` / `urlog`） | X（Twitter）の「データのアーカイブ」から、自分の投稿・Grok との会話・DM と、オンにしたときは「いいね」を返す。写真は本文に埋め込み、外部へは取りに行かない |
| [`gkill_plugin_vrchat`](gkill_plugin_vrchat/README.md) | `timeis_start`（代表。各記録は `timeis_start` / `urlog` / `kmemo`） | VRChat の出力ログから、ワールドの滞在（TimeIs と URLog）・同じ部屋にいた人（TimeIs）・自分のアバターの切り替え（Kmemo）・動画の URL（URLog）を返す。1本で複数の型別の種類を返す最初のプラグイン（gkill 1.1.12 以降） |

---

## プラグインの配置・セットアップ

### 配置先

```
$GKILL_HOME/plugins/{userID}/{プラグイン名}/
  manifest.json
  {実行ファイル}          # Linux/macOS: gkill_plugin_xxx
                          # Windows:      gkill_plugin_xxx.exe
  config.json             # データソース設定（初回起動時に自動生成される）
  <エクスポート>.zip       # データファイル（プラグインフォルダに直接置く場合のみ。ZIP は解凍しない）
  source_archive/         # ログを読む4本がコピーした取り込み元のログ（archive_sources。プラグインを外しても残る）
```

### データを置くフォルダ（全部の同梱プラグインに共通）

取り込み元のデフォルトは、利用者ごとのデータのフォルダの下にある（[ADR-0327](../../documents/adr/0327-plugin-data-folder-per-user.md)）。

```
$GKILL_USER_DATA/Twitter/      ← プラグインの起動時とインストーラーが、無ければ作る
$GKILL_USER_DATA/Twitter_*/    ← 日付などを付けて分けたいときに、自分で作る（無くてもよい）
```

`$GKILL_USER_DATA` は、その利用者の記録があるフォルダ（デフォルトでは `$GKILL_HOME/datas/{userID}`）。gkill がプラグインを起動するときに環境変数で渡す。

| プラグイン | フォルダの名前 | 一緒に読む場所 |
|---|---|---|
| antigravity | `Antigravity` | `~/.gemini/antigravity` |
| claudecode | `ClaudeCode` | `~/.claude/projects` |
| codex | `Codex` | `~/.codex/sessions`・`~/.codex/session_index.jsonl` |
| vrchat | `VRChat` | `~/AppData/LocalLow/VRChat/VRChat` |
| chatgpt / claudeai | `ChatGPT` / `ClaudeAI` | `source_dirs` が空のときだけ、プラグインフォルダ自身 |
| fitbit / gemini / google_locationhistory | `GoogleTakeout` | gemini は、`source_dirs` が空のときだけ、プラグインフォルダ自身 |
| archived_git_commit_log / healthconnect | `ArchivedGit` / `HealthConnect` | — |
| twitter | `Twitter` | `source_dirs` が空のときだけ、プラグインフォルダ自身 |

すでにある `config.json` は書き換えないので、前から使っているプラグインの `source_dirs` は変わらない。
設定画面の欄には書かれたままの値を出す（`sdk.ConfiguredSourceDirs`。[ADR-0331](../../documents/adr/0331-plugin-config-form-shows-source-dirs-as-written.md)）。

### gkill_plugin_claudeai

1. Claude.ai の設定ページからデータをエクスポートし、届いた ZIP（`conversations-000.zip` など）を**解凍せず**そのまま使う
2. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
3. ZIP を `$GKILL_USER_DATA/ClaudeAI` に置く。別の場所に置くなら、自動生成された `config.json` の `source_dirs` に
   そのフォルダ（または ZIP そのもの）を書く。解凍したフォルダや `conversations.json` は読まない

### gkill_plugin_chatgpt

1. ChatGPT の設定ページからデータをエクスポートし、届いた ZIP を**解凍せず**そのまま使う
   - ZIP の中の `conversations-000.json`, `conversations-001.json`, ...（分割ファイル）を読む
   - 無ければ旧形式の `conversations.json`（単一ファイル）を読む
2. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
3. ZIP を `$GKILL_USER_DATA/ChatGPT` に置く。別の場所に置くなら、自動生成された `config.json` の `source_dirs` に、そのフォルダ（または ZIP そのもの）を書く

### gkill_plugin_claudecode

データファイルの配置は不要。読み込むフォルダは `config.json` で指定する。

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. 自動生成される `config.json` の `source_dirs` はデフォルトで `~/.claude/projects` と `$GKILL_USER_DATA/ClaudeCode`。
   他の場所を読ませたい場合は書き換える

### gkill_plugin_codex

データファイルの配置は不要。読み込むフォルダは `config.json` で指定する。

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. 自動生成される `config.json` の `source_dirs` はデフォルトで `~/.codex/sessions` と
   `~/.codex/session_index.jsonl`、`$GKILL_USER_DATA/Codex`。他の場所を読ませたい場合は書き換える
3. 取り込みはバックグラウンドで進むので、**置いた直後の1回目の検索は空が返る**。
   進捗は設定画面に出る（実測でフル構築 数秒 / 数百MB / 数十ファイル）

`session_index.jsonl` はセッションuuid → スレッド名の対応表で、指定すると詳細画面に
スレッド名が出る。無くても取り込みはできる。

### gkill_plugin_antigravity

データファイルの配置は不要。読み込むフォルダは `config.json` で指定する。

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. 自動生成される `config.json` の `source_dirs` はデフォルトで `~/.gemini/antigravity/brain` と
   `~/.gemini/antigravity/conversation_summaries.db`、`$GKILL_USER_DATA/Antigravity`。他の場所を読ませたい場合は書き換える
3. 取り込みはバックグラウンドで進むので、**置いた直後の1回目の検索は空が返る**。進捗は設定画面に出る

読むのは `transcript_full.jsonl` だけで、**会話IDはファイル名ではなくフォルダ名に入っている**。
別の場所へコピーして読ませるときは `<会話ID>/transcript_full.jsonl` の形を保つこと
（保っていないファイルは読まず、設定画面に警告が出る）。
`conversation_summaries.db` は会話タイトルとプロジェクト名の対応表で、指定すると一覧と詳細に出る。無くても取り込みはできる。

### gkill_plugin_fitbit / gkill_plugin_google_locationhistory / gkill_plugin_gemini

Google Takeout を読む3つ。**ZIP を解凍せず、そのままフォルダに置く。**

```
$GKILL_USER_DATA/GoogleTakeout/        ← または GoogleTakeout_<端末>_<日付>/
  takeout-20240310T000000Z-1-001.zip
  takeout-20240310T000000Z-1-002.zip   ← 分割されていればそのまま並べる
```

1. Google Takeout から Fitbit / Google Health / タイムライン を書き出す。**Gemini の会話も要るなら、同じ書き出しで「マイ アクティビティ」にもチェックを入れ、その中で「Gemini アプリ」だけに絞り、「複数の形式」で「アクティビティの記録」を JSON にする**（トップレベルの「Gemini」には会話が入らない。Gem と予定アクションの設定だけ）
2. ダウンロードした ZIP を上のようなフォルダに置く（解凍しない）
3. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
4. 自動生成される `config.json` の `source_dirs` はデフォルトで `$GKILL_USER_DATA/GoogleTakeout` と `$GKILL_USER_DATA/GoogleTakeout_*`

**展開済みのフォルダは読まない**（どの書き出しのものか判別できないため）。
スキャンは `plugin/sdk/source.go` の `sdk.OpenSources` で、3つのプラグインで共通。3つとも別のキャッシュ DB・`config.json`・ログを持つので、同じ ZIP を別々にスキャンしても干渉しない。

新しい書き出しは**別のフォルダ**に置く。fitbit は日が重なったところで新しい書き出しだけを
採用するので、古い書き出しを消さなくても歩数などが二重にならない。
同じ CSV の中で時計とスマホ（`Phone Health Connect`）の行が同じ日に並ぶぶんも合算しない
（時計の行があればそれだけ。無い日だけ `secondary_data_sources` の順で1つ）。
位置情報のほうは読み出し時に同じ点を1つにまとめるので、そもそも重ならない
（むしろ Google は古いデータを間引くので、古い書き出しを残すと消えた期間が保たれる）。

Gemini は会話の取り込みなので世代の順位付けは要らない（同じやり取りは新しい書き出しのほうを1件だけ採る）。
HTML 形式で書き出していると読まないが、設定画面の「スキャンで見つかった問題」に理由が出る。
詳しくは [gkill_plugin_gemini/README.md](gkill_plugin_gemini/README.md) と
[ADR-0321](../../documents/adr/0321-gemini-activity-from-my-activity.md)。

### gkill_plugin_healthconnect

Android のヘルスコネクトの設定の「データの書き出し」で作る ZIP を読む。**ZIP は展開せずに置く**（中の SQLite だけを読むときに一時ファイルへ展開してすぐ消す）。

```
$GKILL_USER_DATA/HealthConnect/        ← または HealthConnect_<端末>_<日付>/
  ヘルスコネクト.zip      ← 名前は端末の言語で変わる。中に health_connect_export.db があれば読む
```

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. 自動生成される `config.json` の `source_dirs` はデフォルトで `$GKILL_USER_DATA/HealthConnect` と `$GKILL_USER_DATA/HealthConnect_*`。設定画面からも書ける
3. 書き出しは毎回データ全体を含む。週ごとの書き出しを別のフォルダへ並べて置いてよい（日ごとに一番新しい書き出しの値だけを使うので二重にならない）

歩数・距離・消費カロリーは複数のアプリが同じ時間帯に重ねて書いているので、ヘルスコネクト自身の集計と同じく
優先順位で時間区間ごとに1つだけ採る（**優先順位に載っていないアプリの値は数えない**）。
記録の名前は全部「(ヘルスコネクト)」で終わり、fitbit の記録と推移グラフで混ざらない。
詳しくは [gkill_plugin_healthconnect/README.md](gkill_plugin_healthconnect/README.md) と
[ADR-0322](../../documents/adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md)。

### gkill_plugin_archived_git_commit_log

作業を終えたリポジトリを zip に固めて保管しているとき、その中の `.git` を読んでコミットログをタイムラインに出す。
**zip は展開しない。** 中央ディレクトリを見て `.git/**` のエントリだけをメモリに読み、go-git で開く。

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. zip を `$GKILL_USER_DATA/ArchivedGit` に置く。別の場所に置くなら、初回起動で作られる `config.json` の `source_dirs` に、zip の実パス（1行1つ）か zip を置いたフォルダを書く
   （フォルダは配下の `*.zip` を再帰的に探す。`.git` の無い zip は読み飛ばす）。設定画面からも書ける
3. コミットは稼働中の Git リポジトリと同じ形（`data_type: git_commit_log`・ID はコミットハッシュ・rep 名は
   `.git` を含むディレクトリ名・時刻はコミッタ日時）で出るので、同じコミットが稼働中のリポジトリにもあれば1件にまとめられる。
   同じリポジトリを別の時期に固めた zip が複数あっても、コミットは1件ずつ

1つの zip に複数のリポジトリ（入れ子を含む）が入っていてもよく、それぞれ別の rep 名になる。
ルート直下に `.git/` がある zip は zip のファイル名が rep 名になる。
`.git` がファイル（worktree / submodule の `gitdir:` ポインタ）のものと、分割 zip は読めない。

### gkill_plugin_twitter

X（Twitter）の「データのアーカイブ」の ZIP を読む。**ZIP は解凍せずに置く。**

1. X の「設定とプライバシー」→「アカウント」→「データのアーカイブをダウンロード」で申し込み、用意ができたら ZIP をダウンロードする（1日ほどかかる）
2. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
3. ZIP を `$GKILL_USER_DATA/Twitter` に置く

「いいね」は、いいねした日時が書き出されないので、相手が投稿した日時に並ぶ。デフォルトでは取り込まず、設定画面でオンにできる。
詳しくは [gkill_plugin_twitter/README.md](gkill_plugin_twitter/README.md) と
[ADR-0326](../../documents/adr/0326-twitter-likes-have-no-liked-time.md)。

### gkill_plugin_vrchat

データファイルの配置は不要。読み込むフォルダは `config.json` で指定する。

1. 配置先ディレクトリに `manifest.json`・実行ファイルを置き、gkill_server を再起動する
2. 自動生成される `config.json` の `source_dirs` はデフォルトで `~/AppData/LocalLow/VRChat/VRChat`（VRChat の書き出し先）と `$GKILL_USER_DATA/VRChat`。
   フォルダを指定すると配下の `output_log_*.txt` を再帰的に探す。設定画面からも書ける
3. 取り込みはバックグラウンドで進むので、**置いた直後の1回目の検索は空が返る**。進捗は設定画面に出る

**VRChat は古いログを数日で消す。** 消える前に同期スクリプトなどで別の場所へコピーし、その場所も `source_dirs` に書いておく。
同じ起動のログが複数の場所にあっても1回の起動として数える（起動キーはファイルの最初の時刻付きの行の時刻）。
返す記録は TimeIs（ワールドの滞在・同じ部屋にいた人）・URLog（滞在ごとのワールドの起動用ページ・動画の URL）・Kmemo（アバターの切り替え）で、
本文 HTML は持たず native と同じ型別ビューで描かれる。gkill 1.1.12 より前ではプラグインの TimeIs が「その時刻に実行中か」で絞られず、
全件が実行中に見える（[ADR-0317](../../documents/adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）。

---

## config.json（データソース設定）

`manifest.json` と同じフォルダに置く設定ファイル。プラグインの初回起動時にデフォルト値で
**自動生成される**ので、生成されたファイルを手動で編集して使う。既存ファイルは上書きされない。

```json
{
  "_comment": "書式の説明（読み飛ばされるので消してよい）",
  "_example_source_dirs": ["$GKILL_USER_DATA/ClaudeAI", "~/Downloads/claude_export/conversations-*.zip"],
  "source_dirs": ["$GKILL_USER_DATA/ClaudeAI", "$GKILL_USER_DATA/ClaudeAI_*"]
}
```

| キー | 説明 |
|---|---|
| `source_dirs` | データソースの指定。配列で複数指定できる（1つなら文字列でも可） |
| `language` | 表示の言語（`ja` / `en` / `zh` / `ko` / `es` / `fr` / `de`）。設定画面・本文・**記録の値（タイトル・説明）**に使う。無い・対応外なら OS の言語、それも7言語の外なら英語。設定画面の選択欄でも変えられる。インストーラーは、無いときだけインストーラーの言語を書く（ADR-0323） |
| `archive_sources` | ログを読む4本（antigravity / claudecode / codex / vrchat）だけ。`true` なら、キャッシュを作るたびに取り込み元のログをプラグインフォルダの `source_archive/` へコピーする（元のパスをそのまま階層にする）。元のアプリが古いログを消しても、コピーから記録が残る。新しく作る雛形は `true`、キーの無い既存の config.json はオフ。**オフにしても、コピー済みの分は読み続ける**（要らなければ `source_archive/` を消す）。設定画面のチェックと、インストーラーのチェックでも変えられる（ADR-0324） |
| `_` 始まりのキー | 書式の説明用。プラグインは読まないので消してよい |

`source_dirs` の書式:

- **フォルダ** を指定すると再帰的にスキャンし、そのプラグインが読むファイル名（claudecode の
  `*.jsonl`、ZIP を読むプラグインなら `*.zip`）を探す
- **ファイル** を直接指定すると、名前が規則に合わなくてもそのまま読む（ZIP を読むプラグインでは ZIP に限る）
- ワイルドカード `*` `**` `?` `[]` が使える（[go-zglob](https://github.com/mattn/go-zglob)）。
  `[` `]` を含む名前のフォルダやファイルが実在すれば、ワイルドカードとは見なさずそれを使う
- 先頭の `~` と環境変数（`$GKILL_USER_DATA`・`$HOME` など）を展開する。ただし gkill を Windows サービスで動かして
  いる場合は**実行アカウントのホーム**になるため、絶対パスのほうが確実
- 空にすると各プラグインのデフォルト（上の「データを置くフォルダ」の表）を使う
- 編集は**次の検索から反映される**（gkill_server の再起動は不要）。設定画面で保存するとすぐに取り込みが始まり、`config.json` を直接編集したときは、
  次に検索してから長くて10秒ほどで始まる（検索のたびに元データを見に行くと検索が遅くなるので、間隔を空けている。ADR-0330）。
  fitbit とヘルスコネクトは検索では始まらないので、直接編集したときは長くて5分ほどかかる。位置情報は、地図を出したときに始まる
- `〈名前〉_*` のように `*` が最後の区切りの中にだけある指定は、親フォルダだけを読む。`**` を使うと、その下を全部たどるので遅くなる
- 取り込み元のドライブを外している間も、取り込み済みの記録は残る（antigravity / archived_git_commit_log / claudecode / codex / fitbit / 位置情報 / vrchat）。
  取り込み元のファイルを消したときと、`source_dirs` から外したときは、次の構築で記録も消える（ADR-0325）
- **antigravity / claudecode / codex / vrchat 以外の8本（chatgpt / claudeai / fitbit / 位置情報 / gemini / ヘルスコネクト / archived_git_commit_log / twitter）は ZIP しか読まない。** フォルダを指定するとその下の `*.zip` を
  再帰的に探し、ZIP の中をスキャンする。ZIP を直接指定してもよい

---

## manifest.json

各プラグインのルートに置く定義ファイル。

```json
{
  "protocol_version": "1",
  "name": "gkill_plugin_xxx",
  "version": "1.0.0",
  "description": "プラグインの説明",
  "data_type": "xxx_data_type",
  "rep_name": "表示名",
  "executable": "gkill_plugin_xxx",
  "min_gkill_version": "1.1.15"
}
```

| フィールド | 説明 |
|---|---|
| `protocol_version` | プロトコルバージョン（現在は `"1"` 固定） |
| `name` | プラグイン識別子（ディレクトリ名・`executable` と合わせる） |
| `data_type` | このプラグインが返す Kyou の `data_type` 値 |
| `rep_name` | gkill UI 上のリポジトリ表示名 |
| `executable` | 実行ファイル名（拡張子なし。Windows では `.exe` を自動補完） |
| `min_gkill_version` | 動作に必要な最低 gkill バージョン |

**名前は `gkill_plugin_<名前>` にすること。** ディレクトリ名・`name`・`executable`・
配置先のフォルダ名がすべて同じ文字列である必要がある（1つの名前からソース・ビルド出力・配置先を
機械的に組み立てられるようにするため）。

プレフィックスまで規約なのは、運用でプロセス名からプラグインをまとめて見分けられるようにするため
（更新前に起動中のプラグインをまとめて止める、など）。このプレフィックスを持たない名前だと更新時にプロセスが終了せず、
古いバイナリのままプロセスが残り続ける。かつて `gkill_google_locationhistory_plugin` という
名前で作ってしまい、あとからリネームした。

---

## プラグインプロトコル（stdio 改行区切り JSON）

gkill_server はプラグインをサブプロセスとして起動し、stdin/stdout で 1 行 = 1 JSON メッセージを送受信する。

### 起動引数

```
{executable} --gkill-plugin-dir {pluginDir} --gkill-user-id {userID} --gkill-protocol-version 1
```

### manifest.json の出力

提供プラグインは `manifest.json` を `//go:embed` でバイナリに埋め込んでおり、
`--gkill-print-manifest` で標準出力に出力して終了する（stdio ループには入らない）。
配布スクリプトがバイナリだけを配り、配置先で `manifest.json` を作れるようにするため。
バイナリと manifest が必ず一致する。

```bash
./gkill_plugin_xxx --gkill-print-manifest > manifest.json
```

### config.json の出力

同様に `--gkill-print-config` でデフォルトの `config.json` を標準出力に出力して終了する。
通常はプラグインの起動時に自動生成されるので、配置スクリプトで先に用意したいとき以外は不要。

```bash
./gkill_plugin_xxx --gkill-print-config > config.json
```

### キャッシュの単独構築（`--gkill-build-cache`）

SDK 共通のフラグ。通常の起動引数に足すと `sdk.Run` は stdio ループに入らず、`Handler.BuildCache` を同期で1回呼んで終了する。
`gkill_server generate_plugin_cache <plugin_name|all> <user_id...>` がこれを使い、稼働中サーバ無しでキャッシュを作る。
結果は stdout に1行だけ（`built`、`BuildCache` が nil なら `no_cache`）、診断は stderr とログファイル（下の「ログ」）、失敗は exit 1。
`BuildCache` の中では常駐ビルダを起動せず、ビルダが呼ぶのと同じ構築関数をそのまま呼ぶ。

```bash
./gkill_plugin_xxx --gkill-plugin-dir {pluginDir} --gkill-user-id {userID} --gkill-protocol-version 1 --gkill-build-cache
```

### config.json の雛形だけを置く（`--gkill-init-config`）

SDK 共通のフラグ。`sdk.Run` は stdio ループに入らず、config.json が無ければデフォルト値で作り（`EnsureConfig`）、stdout に `config_ready` を1行出して終了する。
`gkill_server setup --plugin_language <言語>`（インストーラー）が、雛形を置かせてから `language` を書き足すのに使う（ADR-0323）。
`--gkill-language <言語>` を添えると、雛形の説明（`_comment` など）をその言語で書く。プラグインは雛形を `NewDefaultConfig`（フラグを読んだ後に呼ばれる関数。値の `DefaultConfig` では言語が反映されない）で渡し、説明を
`sdk.TemplateLanguage()`（`--gkill-language`、無ければ OS の言語）で書くこと（設定画面は config.json をそのまま見せるので、
OS の言語で書くと、日本語の Windows に英語で入れたとき英語の画面に日本語の説明が混ざる）。設定画面の見本（`configview.SampleJSON`）も、画面の言語で作ったデフォルト設定から出すこと（`defaultConfigIn(lang)`）。

```bash
./gkill_plugin_xxx --gkill-plugin-dir {pluginDir} --gkill-user-id {userID} --gkill-init-config --gkill-language en
```

### 取り込み元のフォルダの用意（`--gkill-prepare-data-folder`）

SDK 共通のフラグ。`Handler.DataFolder`（フォルダの名前）と `Handler.DataGuide`（データの入れ方の説明）を設定しておくと、`$GKILL_USER_DATA/〈DataFolder〉` を無ければ作り、
`{"name": …, "folder": …, "guide": …}` を stdout に1つ書いて終了する。`gkill_server setup --plugin_guide_file <ファイル>`（インストーラー）が、
アカウントを作った後に呼び、説明を最後の画面に出す（ADR-0327）。フォルダは、普通に起動したときにも作る。

### ログ

プラグインのログは `sdk.LogWarn` / `sdk.LogError` / `sdk.LogInfo` / `sdk.LogDebug` を通す（`log` / `slog` / `os.Stderr` を直接使わない）。
`sdk.Run` が起動時に `$GKILL_HOME/logs/gkill_plugin_<name>.log`（統合）と `gkill_plugin_<name>_{error,warn,info,access,debug,trace,trace_sql}.log` を開く
（`<name>` は `--gkill-plugin-dir` の末尾＝manifest の `name`。gkill 本体の `gkill*.log`、MCP の `gkill_mcp_*.log` と同じフォルダ・同じ JSON 形式・同じ回転。
静的フィールドは `app=gkill_plugin` / `plugin` / `user_id` / `pid`）。

| 関数 | stderr（`last_error`） | ログファイル | 用途 |
|---|---|---|---|
| `LogError` | `ERROR: …` | Error | その処理が失敗した（取り込み全体の失敗など） |
| `LogWarn` | `WARN: …` | Warn | 続行できるが結果の一部が欠ける（1ファイルのスキップなど） |
| `LogInfo` | 出ない | Info | 節目（構築完了など。1事象1行で流れ続けないもの） |
| `LogDebug` | 出ない | Debug | 開発時の詳細。エラーの出力先ではない |

レベルと回転は gkill 本体の `--log` / `--log_rotate_max_bytes` / `--log_rotate_keep` が環境変数
`GKILL_LOG_LEVEL` / `GKILL_LOG_ROTATE_MAX_BYTES` / `GKILL_LOG_ROTATE_KEEP` で子プロセスへ継がれる（デフォルト `error` / 32MiB / 5世代）。
SDK 自身は `plugin start` / `plugin stop` / `build cache` を Info で、1コマンド1行（command / id / duration_ms / count / error）を Access で残す。
`GKILL_HOME` が無く手起動したときはファイルを開かず stderr だけで続行する（ログの都合でプラグインは止まらない）。
**stdout はプロトコルのチャネルなので、何があっても書かない。** 経緯は [ADR-0313](../../documents/adr/0313-plugin-logs-through-gkill-log.md)。

### コマンド一覧

| コマンド | 方向 | 説明 |
|---|---|---|
| `ping` | gkill → plugin | 動作確認。`pong: true` を返す |
| `close` | gkill → plugin | プロセス終了 |
| `get_rep_name` | gkill → plugin | `rep_name` を返す。`rep_names[]` を添えると、1本のプラグインが複数の rep 名（リポジトリごとの名前など）を返せる（SDK は `Handler.RepNames`）。null と `[]` は別で、null は「未対応 → manifest の1つ」。gkill は rep 名の列挙のたび（TTL 60 秒）に送る |
| `find_kyous` | gkill → plugin | 検索条件付きで Kyou 一覧を返す |
| `get_kyou` | gkill → plugin | ID 指定で 1 件返す |
| `get_content_html` | gkill → plugin | Kyou 詳細表示用 HTML を返す |
| `get_attachment` | gkill → plugin | 本文に付いた写真・動画の中身を、位置と大きさの指定で一部分ずつ返す（SDK は `Handler.OpenAttachment`。[ADR-0328](../../documents/adr/0328-plugin-attachments-over-stdio.md)） |
| `get_gps_logs` | gkill → plugin | 指定期間の位置情報（GPSLog）を返す（`provides` に `gpslog` を持つプラグイン向け） |
| `get_config_html` | gkill → plugin | 設定フォーム HTML を返す |
| `post_config` | gkill → plugin | フォームデータを受けて設定を保存する |

### リクエスト形式

```json
{
  "id": "req-001",
  "command": "find_kyous",
  "query": {
    "words": ["Claude"],
    "not_words": [],
    "words_and": false,
    "tags": [],
    "not_tags": [],
    "tags_and": false,
    "calendar_start_time": "2026-01-01T00:00:00Z",
    "calendar_end_time": "2026-06-01T00:00:00Z",
    "is_deleted": false,
    "only_latest_data": false,
    "limit": 100,
    "words_skip_id_match": false,
    "find_query": {
      "words": ["Claude"],
      "ids": null,
      "reps": null,
      "include_end_timeis": true,
      "...": "gkill が受けた検索条件の全体（find.FindQuery）"
    }
  }
}
```

`find_query` は gkill 1.1.12 から届く（古い gkill からは無い）。words〜limit は古い SDK で作ったプラグインのための欄で、
同じ条件が `find_query` にも入っている。gkill は返ってきた Kyou を期間・`ids`・`include_end_timeis` で必ず絞り直すので、
プラグインが `find_query` を見なくても結果は変わらない（[ADR-0318](../../documents/adr/0318-pass-find-query-to-plugins.md)）。
型別索引を作る問い合わせだけは、`include_end_timeis` だけを立てた絞り込みなしの `find_query` が届く。

### レスポンス形式

```json
{
  "id": "req-001",
  "kyous": [ ... ],
  "errors": []
}
```

---

## プラグイン SDK（`gkill/plugin/sdk`）

プラグイン作者向けに Go SDK を提供。`sdk.Run()` を呼ぶだけでプロトコルのループを自動処理する。

```go
package main

import (
    "context"
    sdk "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk"
)

func main() {
    sdk.Run(sdk.Handler{
        RepName: "MyPlugin",

        FindKyous: func(ctx context.Context, q sdk.Query, cfg sdk.Config) ([]sdk.Kyou, error) {
            // 外部データを取得して Kyou スライスを返す
            return []sdk.Kyou{ ... }, nil
        },

        GetContentHTML: func(ctx context.Context, kyouID string, cfg sdk.Config) (string, error) {
            // Kyou 詳細の HTML 文字列を返す
            return "<html>...</html>", nil
        },

        GetConfigHTML: func(ctx context.Context, cfg sdk.Config) (string, error) {
            // 設定フォームの HTML を返す（不要なら省略可）
            return "<html>...</html>", nil
        },
    })
}
```

### `sdk.Query` フィールド

| フィールド | 型 | 説明 |
|---|---|---|
| `Words` | `[]string` | 含むワード。**判定は `q.MatchText(text, kyouID)`（または `q.Matcher()`）で行う。** gkill 本体はプラグインが返した Kyou のワードを再判定しないので、ここが唯一の判定。規則は本体と同じ（大小無視の部分一致、ID は前方一致で7文字以上の語だけ（`find_word.MinIDPrefixMatchLength`。git の短縮ハッシュのデフォルト長と同じ）、除外語は ID を見ない、空語は無視）。自前のループを書かない |
| `NotWords` | `[]string` | 除外ワード（同上） |
| `WordsAnd` | `bool` | `true` = AND 検索（同上） |
| `Tags` | `[]string` | 含むタグ |
| `NotTags` | `[]string` | 除外タグ |
| `TagsAnd` | `bool` | `true` = AND 検索 |
| `CalendarStartTime` | `*time.Time` | 期間開始（nil = 無制限） |
| `CalendarEndTime` | `*time.Time` | 期間終了（nil = 無制限） |
| `IsDeleted` | `bool` | 削除済みのみ取得。**gkill 本体からは常に `false` が渡る**（`FindQuery` 側に対応するフィールドが無いため） |
| `OnlyLatestData` | `bool` | 最新データのみ |
| `Limit` | `int` | 最大件数（0 = 無制限） |
| `WordsSkipIDMatch` | `bool` | 肯定語で ID の前方一致を見ない（gkill が除外語を肯定語として引き直すとき）。`q.MatchText` / `q.Matcher()` が自動で反映する |
| `IDs` | `[]string` | ID の指定（`FindQuery.IDs` のコピー）。nil = 指定なし、`[]` = 0件。判定は `q.MatchID(id)`、一覧には `q.IDMatcher()`。見れば読む量が減る（gkill も絞り直す） |
| `Reps` | `[]string` | rep 名の指定（`FindQuery.Reps` のコピー）。nil = 指定なし、`[]` = 0件。複数の rep 名を返すプラグインが `q.MatchRep(name)` で使う |
| `IncludeEndTimeIs` | `bool` | TimeIs を返すプラグインは、`true` のとき終了した TimeIs の終了の Kyou（`data_type` `timeis_end`、`RelatedTime` は終了時刻、ID・型別データ・バージョンは開始と同じ）も返す（native と同じ） |
| `FindQuery` | `*find.FindQuery` | gkill が受けた検索条件の全体。読むだけ。古い gkill からは nil（[ADR-0318](../../documents/adr/0318-pass-find-query-to-plugins.md)） |

### `sdk.Kyou` フィールド

| フィールド | 型 | 説明 |
|---|---|---|
| `ID` | `string` | 一意な識別子 |
| `RepName` | `string` | リポジトリ名（manifest の `rep_name` と合わせる） |
| `DataType` | `string` | manifest の `data_type` と合わせる |
| `RelatedTime` | `time.Time` | タイムライン上の時刻 |
| `CreateTime` | `time.Time` | 作成時刻 |
| `UpdateTime` | `time.Time` | 更新時刻 |
| `CreateApp` | `string` | 作成アプリ名 |
| `CreateDevice` | `string` | 作成端末名（記録を作った機器。無ければ空） |
| `CreateUser` | `string` | 作成ユーザ名 |
| `UpdateApp` | `string` | 更新アプリ名 |
| `UpdateDevice` | `string` | 更新端末名（無ければ空） |
| `UpdateUser` | `string` | 更新ユーザ名 |
| `Tags` | `[]string` | タグ一覧（省略可） |
| `Texts` | `[]string` | テキスト注釈一覧（省略可） |
| `ImageSource` | `string` | サムネイル画像 URL（省略可） |

### `sdk.Config`

`map[string]any` のエイリアス。プラグインディレクトリの `config.json` に保存される。

```go
// 設定値取得（デフォルト値付き）
msg := cfg.Get("message", "Hello!")
```

`Handler.DefaultConfig` を設定しておくと、`config.json` が無いときに
その内容で自動生成される（既存ファイルは上書きしない）。nil なら何も生成しない。

```go
sdk.Run(sdk.Handler{
    DefaultConfig: sdk.Config{"source_dirs": []string{}},
    // ...
})
```

### 本文 HTML（`gkill/plugin/sdk/chatview`）

会話形式の記録（AI チャットのログなど）の `GetContentHTML` は、HTML を自分で組まずに `chatview` へ変換する。
head（CSS 変数・テーマ追従・iframe のサイズ通知）・吹き出し・チップ・折りたたみ・「見つかりません」ページ・
コードフェンスの描画・4MiB の打ち切りが1か所に揃う。同梱の antigravity / chatgpt / claudeai / claudecode / codex / gemini の6本と twitter が使う
（[ADR-0315](../../documents/adr/0315-chat-plugins-render-through-sdk-chatview.md)）。

```go
import "github.com/mt3hr/gkill/src/server/gkill/plugin/sdk/chatview"

GetContentHTML: func(ctx context.Context, kyouID string, cfg sdk.Config) (string, error) {
    m, ok := lookup(kyouID)
    if !ok {
        return chatview.RenderNotFound(), nil
    }
    return chatview.Render(chatview.Message{
        Title:  m.ConversationTitle,          // .conv-title（空なら出さない）
        Chips:  []string{m.Project, m.Branch, m.Model, chatview.FormatDuration(m.Duration)}, // 空は飛ばす
        Role:   chatview.RoleAssistant,       // 人間の発言は RoleHuman
        Sender: "MyBot",                      // 人間側は「あなた」
        Text:   m.Text,                       // コードフェンスとインラインコードだけ描き、他はエスケープ
        Body:   []chatview.Block{{Kind: chatview.KindText, Text: m.FinalAnswer}},
        Process: []chatview.Block{            // 「🛠 作業の経過」1つに時系列でまとめる
            {Kind: chatview.KindThinking, Thinking: m.Thoughts},
            {Kind: chatview.KindTools, Tools: []chatview.ToolCall{{Name: "exec", Summary: "go test"}}},
        },
        RelatedTime: m.Time,
    }), nil
},
```

`chatview` が使う postMessage のキーは `gkill_iframe_size` / `gkill_theme` の2つだけ（足すならクライアントと cross-boundary-map §9 も）。
dblclick の転送と添付の読み込みは、クライアントが本文の末尾に足すので書かない。

### 写真・動画を見せる（添付）

本文に写真や動画を出すときは、`GetContentHTML` の代わりに `GetContent` で本文と添付の一覧を返し、`OpenAttachment` で中身を開く。
gkill 1.1.16 から使える（manifest の `min_gkill_version` を合わせる）。動く見本は `examples/gkill_example`。

```go
GetContent: func(ctx context.Context, kyouID string, cfg sdk.Config) (sdk.Content, error) {
    return sdk.Content{
        HTML: `<p>旅行の写真</p><img data-gkill-attachment="a.jpg" alt="a.jpg">`,
        Attachments: []sdk.Attachment{{Key: "a.jpg", Name: "a.jpg", MimeType: "image/jpeg", SizeBytes: size}},
    }, nil
},
OpenAttachment: func(ctx context.Context, kyouID string, key string, cfg sdk.Config) (sdk.AttachmentBody, error) {
    path, ok := attachmentsOf(kyouID)[key] // key は、必ずその記録の一覧から探す
    if !ok {
        return sdk.AttachmentBody{}, sdk.ErrAttachmentNotFound
    }
    file, err := os.Open(path)
    return sdk.AttachmentBody{Body: file, SizeBytes: size}, err
},
```

- 写真は `<img data-gkill-attachment="キー" alt="名前">`、動画は `<video data-gkill-attachment="キー" title="名前" controls>`。`chatview` なら `chatview.Image{AttachmentKey: キー, Alt: 名前}` を `KindImages` / `KindVideos` のブロックに入れる
- **`<img src="/files/…">` のように gkill の URL を書いても表示できない。** 本文は権限を絞った iframe の中にあり、ログインの情報が付かない
- **渡された `key` をファイルのパスとして使わない。** 見せるつもりの無いファイルまで読めてしまう
- 写真は見える位置に来たとき、動画は再生を押したときに読まれる。表示できるのは png / jpeg / gif / webp と mp4 / webm / quicktime、1つ 256MiB まで（コードの定数）
- `Body` が `io.Seeker` なら、大きなファイルを途中から読める。そうでなければ、SDK が毎回先頭から読み飛ばす
- 利用者が開くまで見えない所に置いた添付は、`Folded` を true にする（AI に、隠してある写真だと伝わる）
- 添付の写真は、意味検索（1枚 64MiB・1件で合わせて 512MiB まで。コードの定数）と、HTML 出力（1枚 4MiB・1件で合わせて 8MiB まで。コードの定数）でも使われる。縮小は gkill が行うので、プラグインは元の写真を渡す（[ADR-0329](../../documents/adr/0329-plugin-attachments-use-idf-thumbnails.md)）

### 意味検索の対象になる文字と画像

`GetContentHTML` が返す HTML は、画面に表示するだけでなく、利用者が意味検索のデータを作るときにも使われる。プラグインの側ですることは無い
（[ADR-0133](../../documents/adr/0133-search-plugin-contents-as-displayed.md)）。

- 探せるのは、**開いたときに見えている文字だけ**。閉じた `<details>` は `<summary>` だけが対象になる（`<details open>` なら中身も入る）。`hidden` 属性の中・`<script>`・`<style>` は入らない
- JavaScript で後から出す文字は探せない。探せるようにしたい文は、HTML に書いておく
- `<img src="data:image/…;base64,…">` で埋め込んだ画像と、添付の写真も探せる（閉じた `<details>` の中でもよい）。`https://` などの画像は、取りに行かないので探せない（[ADR-0135](../../documents/adr/0135-search-images-embedded-in-plugin-contents.md)）
- **本文を変えたら `UpdateTime` も変える。** 作り直すのは、更新時刻が変わった記録だけ
- 組み込みの種類（`kc`・`timeis` など）で返す記録は、画面が HTML を使わないので、この対象にならない。タイトルなどが「記録の文」として探せる

---

## ビルド

各プラグインは独立した Go モジュールを持つ。

```bash
# gkill_example
cd src/plugins/examples/gkill_example
go build -o gkill_example .

# gkill_plugin_antigravity
cd src/plugins/gkill_plugin_antigravity
go build -o gkill_plugin_antigravity .

# gkill_plugin_claudeai
cd src/plugins/gkill_plugin_claudeai
go build -o gkill_plugin_claudeai .

# gkill_plugin_chatgpt
cd src/plugins/gkill_plugin_chatgpt
go build -o gkill_plugin_chatgpt .

# gkill_plugin_claudecode
cd src/plugins/gkill_plugin_claudecode
go build -o gkill_plugin_claudecode .

# gkill_plugin_codex
cd src/plugins/gkill_plugin_codex
go build -o gkill_plugin_codex .

# gkill_plugin_fitbit
cd src/plugins/gkill_plugin_fitbit
go build -o gkill_plugin_fitbit .

# gkill_plugin_gemini
cd src/plugins/gkill_plugin_gemini
go build -o gkill_plugin_gemini .

# gkill_plugin_google_locationhistory
cd src/plugins/gkill_plugin_google_locationhistory
go build -o gkill_plugin_google_locationhistory .

# gkill_plugin_healthconnect
cd src/plugins/gkill_plugin_healthconnect
go build -o gkill_plugin_healthconnect .

# gkill_plugin_archived_git_commit_log
cd src/plugins/gkill_plugin_archived_git_commit_log
go build -o gkill_plugin_archived_git_commit_log .

# gkill_plugin_twitter
cd src/plugins/gkill_plugin_twitter
go build -o gkill_plugin_twitter .

# gkill_plugin_vrchat
cd src/plugins/gkill_plugin_vrchat
go build -o gkill_plugin_vrchat .
```

---

## 関連ドキュメント

- [server/gkill/plugin/sdk/](../server/gkill/plugin/sdk/) — プラグイン SDK ソース
- [server/gkill/api/gkill_plugin/](../server/gkill/api/gkill_plugin/) — プラグインプロトコル型定義
- [server/gkill/dao/reps/plugin_repository_impl.go](../server/gkill/dao/reps/plugin_repository_impl.go) — プラグインサブプロセス管理
