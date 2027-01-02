# gkill プラグインシステム仕様

## 1. 概要

プラグインシステムは、外部バイナリをサブプロセスとして起動し、stdio 改行区切り JSON で通信する拡張機構です。ChatGPT の会話履歴や Claude.ai の会話履歴など、gkill 本体が対応していない外部データを Kyou として統合表示できます。

### 主な特徴

| 特徴 | 内容 |
|---|---|
| 実行モデル | 外部バイナリをサブプロセスとして起動し stdin/stdout で通信 |
| 通信プロトコル | 改行区切り JSON（newline-delimited JSON） |
| データ粒度 | プラグインが決める。ChatGPT / Claude.ai は 1 メッセージ = 1 Kyou、Claude Code も 1 発言（人間の発言1つ、またはそれに対する一連の応答）= 1 Kyou で、1 ターンから人間側と応答側の 2 件が出る（`data_type` は歴史的に `claude_code_turn` のまま） |
| コンテンツ表示 | `GetContentHTML`（写真・動画を付けるなら `GetContent`）が返す HTML を iframe (srcdoc) で描画 |
| ダークテーマ | postMessage 経由で親ページからテーマを通知、CSS変数で切り替え |

---

## 2. プラグインディレクトリ構成

```
$GKILL_HOME/plugins/{userID}/{pluginName}/
  manifest.json        — プラグインメタデータ
  config.json          — プラグイン設定（SDK が起動時に自動生成）
  {executable}         — プラグインバイナリ（Linux/macOS）
  {executable}.exe     — プラグインバイナリ（Windows）
```

例:
```
$GKILL_HOME/plugins/admin/gkill_plugin_claudeai/
  manifest.json
  config.json
  gkill_plugin_claudeai        （Linux）
  gkill_plugin_claudeai.exe    （Windows）
```

プラグインが作るキャッシュは、gkill の他の派生キャッシュと同じくキャッシュディレクトリ配下に置く
（「6. SQLite3 キャッシュ」参照）。

---

## 3. manifest.json

プラグインディレクトリ直下に配置するメタデータファイル。

実例（`src/plugins/gkill_plugin_claudeai/manifest.json`）:

```json
{
  "protocol_version": "1",
  "name": "gkill_plugin_claudeai",
  "version": "1.1.15",
  "description": "Claude.ai のチャット履歴をgkillタイムラインに表示する。エクスポートした ZIP を解凍せずにデータソースのフォルダへ置いて使用。",
  "data_type": "claude_conversation",
  "rep_name": "Claude.ai",
  "executable": "gkill_plugin_claudeai",
  "min_gkill_version": "1.1.15"
}
```

定義は `src/server/gkill/api/gkill_plugin/plugin_manifest.go` の `PluginManifest` 構造体（10フィールド）。

| フィールド | 説明 |
|---|---|
| `protocol_version` | プロトコルバージョン。現在は `"1"`（`--gkill-protocol-version` で渡される） |
| `name` | プラグインの識別名。**ディレクトリ名と一致させること**（`rep_name` とは別物） |
| `version` | プラグインのバージョン（例: `"1.0.0"`） |
| `description` | プラグインの説明文 |
| `data_type` | このプラグインが生成する Kyou の `data_type` 値。`provides` を使わないなら既存の `data_type`（kmemo, kc 等）と衝突しない一意な名前にする。**`provides` に型別データを書く場合は逆に、その種別と同じ値（`kc` 等）にしなければならない**（クライアントは `data_type` のプレフィックスで型別ビューを出し分けるため）。振り分けは Kyou ごとの `data_type` で行われるので、1本で複数の種類を返すプラグインは各 Kyou にその種類の値を付け、manifest には代表の1つを書く（[ADR-0317](../adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)） |
| `rep_name` | タイムライン上でのリポジトリ表示名。`GetRepName()` が返す値。`get_rep_name` で `rep_names` を申告するプラグインでは、記録に付くのは申告した名前で、こちらは設定画面が対象を探すのに使う識別子になる |
| `executable` | 実行ファイル名（拡張子なし、OS に応じて `.exe` 等を自動付与） |
| `min_gkill_version` | このプラグインが動作する最低 gkill バージョン |
| `provides` | このプラグインが Kyou のメタ情報以外に提供するデータ種別（省略可）。詳細は「14. 型別データ・付随データの提供」参照 |
| `emits_kyou` | このプラグインが Kyou を返すか（省略時は `true`）。`false` にすると `Repositories.Reps` に入らず `GetAllRepNames` に載らない（GPS 専用プラグイン等。[ADR-0304](../adr/0304-plugin-emits-kyou-false.md)） |

### manifest.json / config.json の自動生成

同梱プラグイン12本（antigravity / archived_git_commit_log / chatgpt / claudeai / claudecode / codex / fitbit / gemini / google_locationhistory / healthconnect / twitter / vrchat）は manifest.json を `//go:embed` でバイナリに埋め込んでおり、
次のフラグで標準出力に書き出せる。サンプルの `gkill_example` は埋め込みもフラグも持たない。

| フラグ | 出力 |
|---|---|
| `--gkill-print-manifest` | 埋め込み済みの `manifest.json` |
| `--gkill-print-config` | デフォルトの `config.json` |
| `--gkill-build-cache` | （SDK 共通）stdio ループに入らず `Handler.BuildCache` を同期で1回実行し、stdout に結果行 `built` / `no_cache` を1行だけ書いて終了する。`gkill_server generate_plugin_cache` が使う（下記「単独モード」） |

また初回起動時に `sdk.EnsureConfig`（`plugin/sdk/config.go:37-54`）が
`Handler.DefaultConfig` の内容で manifest.json の隣に `config.json` を作成する。
**既存ファイルは決して上書きしない**（既に存在する場合・デフォルト値が nil の場合・プラグインディレクトリが空文字の場合は何もしない）。

---

## 4. プラグインプロセスプロトコル

### 起動

`pluginRepositoryImpl.ensureStarted()` がプラグインバイナリをサブプロセスとして起動する。

```go
cmd := exec.CommandContext(context.Background(),
    execPath,
    "--gkill-plugin-dir", p.pluginDir,
    "--gkill-user-id", p.userID,
    "--gkill-protocol-version", p.manifest.ProtocolVersion,
)
```

`context.Background()` を使用するため、HTTP リクエストがキャンセルされてもプロセスは終了しない。
個々の呼び出しの打ち切りについても同様で、詳細は下記「タイムアウトと打ち切り」を参照。

### 単独モード（`--gkill-build-cache`）

`gkill_server generate_plugin_cache <plugin_name|all> <user_id...>`（`main/common/generate_plugin_cache.go`）は
稼働中サーバに頼らず、上と同じ引数に `--gkill-build-cache` を足してプラグインを直接起動し、終わるまで待つ。
`sdk.Run` はこのフラグを見ると stdio ループに入らず `Handler.BuildCache(ctx, cfg)` を同期で1回呼び、
stdout に結果行（`built`、`BuildCache` が nil なら `no_cache`）を1行だけ書いて exit 0、エラーなら stderr（と `logs/gkill_plugin_<name>_error.log`）に出して exit 1 で終わる。
同梱12本は既存の同期構築関数（`build` / `refresh`）を `BuildCache` から呼ぶだけで、常駐ビルダは起動しない
（`plugin/sdk/build_cache_test.go` の `TestBundledPluginsWireBuildCache` がつなぎ込みをソーススキャンで確かめる）。

gkill 側は子プロセスの stdin を繋がず（フラグを知らない旧バイナリが stdio ループへ入っても EOF で終わる）、
stdout 全体が結果行と完全一致するときだけ成功にする。exit 0 で stdout が空（旧 SDK・SDK を使わない独自実装）や
exit 2（Go の `flag` が未知のフラグで異常終了した旧 SDK）は失敗として報告する。プラグインは逐次に起動し、タイムアウトは無い。
実行ファイルの解決は常駐起動と同じ `reps.PluginExecutablePath`。経緯と却下案は
[ADR-1003](../adr/1003-generate-plugin-cache-runs-plugin-standalone.md)。

### 通信フォーマット

- **リクエスト**: 親プロセスが `stdin` に JSON を 1 行（`\n` 終端）書き込む
- **レスポンス**: プラグインプロセスが `stdout` に JSON を 1 行（`\n` 終端）書き込む

```
親 → stdin:  {"id":"uuid","command":"find_kyous","query":{...}}\n
親 ← stdout: {"id":"uuid","kyous":[...]}\n
```

`bufio.Scanner` のバッファサイズは**親子で異なる**。

| 側 | 上限 | 実装 |
|---|---|---|
| 親（gkill 本体） | **32MB** | `dao/reps/plugin_repository_impl.go:174` |
| 子（プラグイン SDK） | **16MB** | `plugin/sdk/sdk.go`（`maxRequestLineBytes`） |

親側が 32MB なのは大きな HTML レスポンスで `bufio.Scanner: token too long` を防ぐため。
SDK 側はリクエストの上限で、`find_query` の `ids`（本体が4000件ずつに分けて送る。数百KB）より十分大きくしてある
（1.1.11 までは 1MB。[ADR-0318](../adr/0318-pass-find-query-to-plugins.md)）。超えるとメッセージループが終わりプロセスが終了する。

### タイムアウトと打ち切り

打ち切りの契機は2つあり、**プロセスに手を出すかどうかが異なる**。

| 契機 | 意味 | 挙動 |
|---|---|---|
| 呼び出し元のキャンセル | HTTPクライアントの切断・サーバ終了。誰も結果を必要としていない | 待つのをやめて即 return。**プロセスには触らない** |
| 順番待ちの打ち切り | 実行スロットが空かない（デフォルト10秒 `maxPluginQueueWait`）。混んでいるだけ | `ErrPluginBusy` を返す。**プロセスには触らない** |
| gkill自身のデッドライン | デフォルト30秒（`IsAlive` は5秒）。応答が返らない＝詰まっている | プロセスを**回収**（`Process.Kill()` して `started=false`） |

順序が要点で、**まず順番待ちをして、スロットを取ってから期限を設定する**。
期限をスロット取得より前に設定すると、順番待ちをしているだけで期限を使い切り、
正常に応答しているプラグインを期限切れとして強制終了してしまう
（一覧の行数ぶんの本文取得が同時に来ると、プロセスの回収と再起動が延々と繰り返され、
順番待ちがまったく減らなくなる）。
呼び出し元が Deadline を持つ場合は、その絶対時刻ではなく**残り時間の長さ**を
実行に使える時間として引き継ぐ。こうすると `IsAlive` の「5秒だけ待つ」という意図を保ったまま、
順番待ちで時間を使い切ることがなくなる。

`callCommand` は呼び出し元の `context` からキャンセルを切り離し（`context.WithoutCancel`）、
実行に使える時間ぶんの `timeoutCtx` をスロット取得後に作る。Deadline が無い場合はデフォルト30秒。
判定はタイミングではなくエラーの種類で行う（`context.DeadlineExceeded` なら回収、
`context.Canceled` なら放置）。呼び出し元が Deadline 付きだと両者がほぼ同時に Done になり、
`select` がどちらを選ぶか決まらないため。

この切り分けが無いと、フロントが `AbortController` で前のリクエストを打ち切るたび
（ダッシュボードの再取得など）にユーザーのプラグインプロセスが終了させられる。

打ち切った呼び出しの応答は遅れて届くので、`sendRequest` はレスポンスIDを
`req.ID` と比べ、一致しないものを読み捨てる。ID が空のものは SDK の
パースエラー応答なので自分宛てとして扱う。

### コマンド一覧

| コマンド（`PluginRequest.Command`） | 説明 |
|---|---|
| `find_kyous` | 検索クエリに合致する Kyou 一覧を返す。`query` には個別の欄（words〜limit）に加えて、gkill が受けた検索条件の全体 `find_query` と `words_skip_id_match` が入る（1.1.12 から。[ADR-0318](../adr/0318-pass-find-query-to-plugins.md)）。型別索引を作る問い合わせ（`indexFetchAll`）だけは `include_end_timeis` だけを true にした絞り込みなしの `find_query` を送る。**ワード条件（`words` / `not_words` / `words_and`）の判定はプラグインの責任** — gkill 側は本文を持たないので再判定しない（`plugin_repository_impl.go` の `pluginKyouMatchesQuery` は Calendar・IDs・IncludeEndTimeIs だけ。`timeis_end` の Kyou は IncludeEndTimeIs のときだけ残す）。判定は SDK の `sdk.Query.MatchText`（本体と同じ規則: 大小無視の部分一致、ID は前方一致、しかも 7 文字以上の語だけ、除外語は ID を見ない）を使う。型別リポジトリ経由（`rep_types` 指定・Mi 画面）では索引の型別データを本体と同じ列で判定するので、プラグインが独自に検索対象へ足した語はそこでは一致しない |
| `get_kyou` | 指定 ID の Kyou 1 件を返す |
| `get_rep_name` | gkill 上のリポジトリ表示名を返す。応答の `rep_name` は manifest と同じ代表名。**`rep_names[]` を載せると、1本のプラグインが複数の rep 名（zip にまとめた Git リポジトリごとの名前など）を持てる**（SDK は `Handler.RepNames`）。gkill はその名前を `get_all_rep_names`・`query.reps` の絞り込み・本文取得の対象探し・MCP の `get_rep_infos.plugins[]` / `get_plugin_list.rep_names` に使い、**TTL 60 秒**でキャッシュする（rep 名の列挙のたびに送る）。null（欄なし）は「未対応 → manifest の1つ」、`[]` は「いまは0個」で意味が違う。失敗しても前回値か manifest 名にフォールバックしてエラーにしない（[ADR-0308](../adr/0308-plugin-multiple-rep-names.md)） |
| `get_content_html` | 指定 ID の Kyou のコンテンツ HTML を返す。写真・動画を付けるプラグインは `attachments[]`（key / name / mime_type / size_bytes / folded）も返す |
| `get_attachment` | 本文に付いた写真・動画の中身を返す。`attachment_query` の `key`・`offset`・`limit` で一部分ずつ頼み、応答の `attachment` に `data`（base64）と全体の `size_bytes` が入る。`attachment` が無ければ、そのキーの添付は無い（[ADR-0328](../adr/0328-plugin-attachments-over-stdio.md)） |
| `get_config_html` | プラグイン設定画面の HTML を返す |
| `post_config` | 設定フォームの送信データを受け取る |
| `get_gps_logs` | 期間内の GPS ログを返す（`provides` に `gpslog` があるプラグインのみ）。1レスポンス32MBの上限があるためページングする |
| `ping` | 疎通確認 |
| `close` | プロセス終了要求 |

### 型定義

| パス | 内容 |
|---|---|
| `src/server/gkill/api/gkill_plugin/` | `PluginRequest`, `PluginResponse`, `PluginKyou`, `PluginQuery`, `PluginManifest` |
| `src/server/gkill/plugin/sdk/` | プラグイン側 SDK（`sdk.Run()`, `sdk.Handler`, `sdk.Kyou`, `sdk.Query`） |

### 設定ファイル（config.json）

プラグインの設定は `manifest.json` と同じフォルダ（`--gkill-plugin-dir` で渡される
`$GKILL_HOME/plugins/{userID}/{プラグイン名}/`）の `config.json` に置く。

`sdk.Run()` は起動時に `sdk.EnsureConfig()` を呼び、`Handler.DefaultConfig` が設定されていて
`config.json` が無ければデフォルト値で生成する。**既存ファイルは決して上書きしない**。
`DefaultConfig` が nil（`gkill_example` など）なら何も生成しない。

**設定は アカウント管理画面の利用者の行「プラグイン設定」から編集できる（管理者だけ。ADR-0714）。**
`manage-account-view.vue` の行のボタンが `manage-plugin-list-dialog.vue` を開き、
`get_plugin_list`（`target_user_id` にその利用者）でその利用者のプラグインを並べる。
行の「設定」が `plugin-config-dialog.vue` を `show(target_user_id, rep_name)` で開き、
ダイアログは `get_plugin_config_html` で設定 HTML を取得して iframe に表示する。

設定の中身は `source_dirs`＝gkill のプロセスが読めるフォルダの指定なので、
`get_plugin_config_html` と `post_plugin_config` は**サーバ側でも管理者でなければ弾く**
（`resolvePluginTargetUser`。画面を隠すだけでは API を直接呼び出せば通る）。
`get_plugin_list` は一般利用者も呼ぶ（プラグイン記録の編集・削除メニューの抑止）ので、
`target_user_id` が空なら通し、他人を指したときだけ弾く。
入口をプラグイン Kyou のコンテキストメニューに置かないのは、**そのプラグインの記録が1件も検索に
出ていないと開けない**ため（取り込み元の指定を間違えて0件になったときこそ直したいのに、
そのときだけ入口が消える）。

iframe は `sandbox="allow-scripts allow-forms"`（`allow-same-origin` なし）なので、
**iframe 自身は gkill の API を呼び出せない**。保存は親（ダイアログ）が postMessage を受けて代わりに行う。

| 向き | メッセージ |
|---|---|
| iframe → 親 | `{ gkill_plugin_config: { <キー>: <値>, ... } }` |
| 親 → iframe | `{ gkill_plugin_config_result: { ok: boolean, error?: string } }` |
| 親 → iframe | `{ gkill_theme: "dark" | "light" }`（テーマ通知） |

親は受け取ったフォームを `post_plugin_config` に送り、成功したら設定 HTML を取り直して
読み込み件数などの表示を更新する。生成された `config.json` を手動で編集する経路も従来どおり使える。

**同梱プラグイン12本の設定画面 HTML は SDK の `plugin/sdk/configview` が1か所で描く**（[ADR-0316](../adr/0316-plugin-config-screens-render-through-sdk-configview.md)）。
各プラグインの `html.go` は自分の文言と統計を `configview.Page` へ入れるだけで、次の体裁は SDK 側にある。

| 欄 | 描くもの |
|---|---|
| head | CSS 変数（明暗の2組）と規則。明暗は OS の配色（`prefers-color-scheme`）に追従し、親からの `gkill_theme` が届けば `data-theme` が優先される |
| `Status` | 読み込み状況のバー（読み込み済みなら緑に ✓、未読み込みなら橙に手順の番号付き一覧） |
| `Progress` | 取り込みの進捗。状態（scanning / ingesting / folding）ごとの文言と、件数があれば割合と棒 |
| `Stats` | 統計表（ラベル・値）。件数は3桁区切り（`Count`）、時刻は `FormatUnix` / `FormatTime`、未実行は `-`、空は `—` |
| `Notices` | 警告のバー。`MissingPatterns` / `ErrorNotice` が条件付きの警告を空で返し、空は飛ばす |
| `Patterns` / `Expanded` | 「設定されている指定」（ワイルドカードに「パターン」のラベル）と「展開結果」（デフォルト 20 件で「ほか N 件」） |
| `Sections` | 追加の節（箇条書きか表。折りたたみ可） |
| `Form` | 編集フォーム。`Field{Key, Kind, Label, Value}` から要素 id `gkill_<Key>`・postMessage のキー・保存スクリプトを生成する。チェックボックスは `'1'` / `''` |
| `ConfigFile` | config.json を直接編集する案内（折りたたみ）。source_dirs の説明文は `SourceDirsNote` が組む |

文言の欄は全部 `configview.Prose` を通し、描くのは `` `code` `` と `**強調**` だけ（他はエスケープ）。HTML を直接受け取る欄は無い。

`/api/get_plugin_list` は MCP サーバの `gkill_get_plugin_list` ツール（`src/server/gkill/mcp/plugin_tools.go`）と、Web UI（管理者向け「アカウント管理」→「プラグイン設定」の `manage-plugin-list-dialog.vue` および読み取り専用ガードの `use-plugin-rep-names.ts`）が使う。`/api/get_plugin_content_html` は画面（`plugin-html-view.vue`）と MCP の本文インライン埋め込み（`inlinePluginContents`）の両方が使う。

---

## 5. 並行制御

### 問題

複数の HTTP リクエストが同時に `stdin`/`stdout` を操作すると、送受信データが混在し「unexpected end of JSON input」などのエラーが発生する。

### 解決策

`pluginRepositoryImpl` が容量1のチャネル `callSlot chan struct{}` を保持し、`callCommand()` 全体を1件ずつ順に実行する（`sync.Mutex` と違い、コンテキストや待ち時間上限で待つのをやめられる）。

```go
type pluginRepositoryImpl struct {
    // 容量1のチャネル。ミューテックスと違い「待つのをやめられる」
    callSlot  chan struct{}
    userID    string
    pluginDir string
    manifest  gkill_plugin.PluginManifest
    proc      *pluginProcess
}

func (p *pluginRepositoryImpl) callCommand(ctx context.Context, req gkill_plugin.PluginRequest) (*gkill_plugin.PluginResponse, error) {
    // 1. 順番を待つ（待ちきれなければ ErrPluginBusy。プロセスには手を出さない）
    release, err := p.acquireCallSlot(ctx, queueWait)
    defer release()
    // 2. スロットを取ってから期限を設定する
    // 3. ensureStarted → sendRequest（クラッシュ時のみ1回リトライ）
}
```

`pluginProcess` 構造体（プロセスハンドル側）には排他スロットを置かない。

stdout の読み取りは**プロセスごとに常駐する1本の goroutine**（リーダー）が担当し、
`bufio.Scanner` に触れるのはリーダーだけにしている（`bufio.Scanner` は並行安全ではない）。
リクエスト側はバッファ1の `respCh` 経由で応答を受け取る。誰も読んでいなくても
リーダーが残らないよう、送信は `retired` チャネルとの `select` で行う。

### 設計判断まとめ

| 設計判断 | 内容 | 理由 |
|---|---|---|
| 排他スロットの位置 | `pluginRepositoryImpl` struct（`callSlot chan struct{}`） | プロセス再起動後も同じスロットを使い続けられ、待ち時間上限やキャンセルで待つのをやめられる |
| プロセス起動 | `context.Background()` を使用 | HTTP リクエストキャンセルでプロセスが終了するのを防ぐ |
| 呼び出し元のキャンセル | 待つのをやめるだけで、プロセスには触らない | フロントは全リクエストに `AbortController` を付けている。切断でプロセスを終了させると、画面を操作しただけでプラグインが止まる |
| 呼び出しタイムアウト | 期限が無ければデフォルトの 30 秒を設定し、超過時は `Process.Kill()` | 応答しないプラグインが gkill 全体を止めるのを防ぐ。回収しないと以降の呼び出しも詰まったままになる |
| レスポンスの確認 | `resp.ID` と `req.ID` を比べ、不一致なら読み捨てる | 打ち切った呼び出しの応答が遅れて届いても、別の記録の中身を返さないようにする |
| stdout の読み取り | プロセスごとに常駐リーダー1本 | `bufio.Scanner` を複数 goroutine で共有しない。打ち切りのたびに goroutine が増えない |
| クラッシュ復旧 | 失敗時に回収 → `ensureStarted()` → 再送信を1回リトライ。ただし**打ち切り時はリトライしない** | プロセスが予期せず終了した場合の自動復旧。打ち切りの再試行で待ち時間が倍増するのを避ける |
| Scanner バッファ | 親 32MB / SDK 16MB | 親は大きなHTMLレスポンスで `bufio.Scanner: token too long` を防ぐ。SDK は `find_query` の `ids` に備える |

実装: `src/server/gkill/dao/reps/plugin_repository_impl.go`

---

## 6. SQLite3 キャッシュ（同梱プラグイン12本）

同梱プラグイン12本（AI チャット系6本・Google Takeout 系2本・ヘルスコネクト・アーカイブ Git・VRChat・Twitter）はデータファイルをパースして SQLite3 にキャッシュする。

### キャッシュ位置

```
$GKILL_HOME/caches/plugin_cache/{userID}/{pluginName}/cache.db
```

thumb_cache / video_cache / git_commit_log_cache と同じく `gkill_options.CacheDir` 配下に置く。
gkill 本体は起動時に環境変数 `GKILL_HOME` を設定し（`common.InitGkillOptions`）、プラグインの
サブプロセスはその環境を引き継ぐため、プラグインは環境変数からキャッシュルートを解決できる。
環境変数が無い場合は `--gkill-plugin-dir`（`$GKILL_HOME/plugins/{userID}/{pluginName}`）から遡って
推定し、それも解けなければプラグインフォルダ直下にフォールバックする
（実装: `src/server/gkill/plugin/sdk/cache_path.go` の `sdk.CacheDBPath`。
6プラグインが1文字違わず同じものを持っていたので SDK へ集約した。
パス要素として使える値かの検証は `sdk.IsSafePathElement`）。

キャッシュは `clear_cache plugin <all|user_id...>` で削除できる（`clear_cache all` にも含まれる）。
外した（またはフォルダの名前を変えた）プラグインのキャッシュのフォルダは、30日たつと本体が自動で消す（[ADR-0232](../adr/0232-remove-unused-caches-after-30-days.md)）。
見るのは `plugins/{userID}/{pluginName}/manifest.json` があるかだけで、`cache.db` の中の行と、`plugins/` 以下の `source_archive/`・`config.json` には触らない。

`cache.db` の中の行は、プラグイン自身が構築のたびに取り込み元と比べて消す。差分キャッシュの7本（antigravity・claudecode・codex・vrchat・fitbit・google_locationhistory・archived_git_commit_log）は、
見つからなくなったファイルを SDK の `SplitMissing`（`plugin/sdk/source_presence.go`）で分け、本当に消えたものと設定から外したものの行だけを消す。
外付けのドライブを外している・読めないなど、今は確かめられないものの行は残す（[ADR-0325](../adr/0325-plugins-keep-rows-of-unreachable-sources.md)）。
`generate_plugin_cache <plugin_name|all> <user_id...>` で稼働中サーバ無しに同期構築できる（4章「単独モード」）。

### テーブル構成

**スキーマは ChatGPT / Claude.ai と Claude Code で別物**なので分けて示す。

#### ChatGPT / Claude.ai（`gkill_plugin_{chatgpt,claudeai}/cache.go`）

**cache_meta（キャッシュ管理テーブル）**

| カラム | 型 | 説明 |
|---|---|---|
| `key` | TEXT PRIMARY KEY | メタ情報のキー（`schema_version`・`source_signature`（ZIP エントリの `Path:CRC32:Size` を並べたもの）・`source_problems`（スキャンの問題。JSON）・`file_count`・構築状態） |
| `value` | TEXT NOT NULL | 値 |

**conv_cache（会話テーブル）**

| カラム | 型 | 説明 |
|---|---|---|
| `conv_id` | TEXT PRIMARY KEY | 会話 ID |
| `title` | TEXT NOT NULL | 会話タイトル |
| `create_time_unix` | INTEGER NOT NULL | 作成時刻（Unix秒） |

**msg_cache（メッセージテーブル）**

| カラム | 型 | 説明 | ChatGPT | Claude.ai |
|---|---|---|---|---|
| `msg_id` | TEXT PRIMARY KEY | メッセージ ID | ○ | ○ |
| `conv_id` | TEXT NOT NULL | 所属会話 ID | ○ | ○ |
| `sender` | TEXT NOT NULL | 送信者（`user`/`assistant` or `human`/`assistant`） | ○ | ○ |
| `text` | TEXT NOT NULL | メッセージテキスト | ○ | ○ |
| `related_time_unix` | INTEGER NOT NULL | 関連時刻（Unix秒） | ○ | ○ |
| `create_time_unix` | INTEGER NOT NULL | 作成時刻（Unix秒） | ○ | ○ |
| `update_time_unix` | INTEGER | 更新時刻（Unix秒） | — | ○ |

インデックス: `idx_msg_conv(conv_id)`, `idx_msg_time(related_time_unix)`

#### Claude Code（`gkill_plugin_claudecode/cache.go`）

`cache_meta` に加えて以下の2テーブルを持つ。`schema_version` によるマイグレーション付き。

**file_cache（取り込み済みファイル）**

| カラム | 型 | 説明 |
|---|---|---|
| `path` | TEXT PRIMARY KEY | ソースファイルパス |
| `mtime_unix` | INTEGER NOT NULL | 最終更新時刻（Unix秒） |
| `size` | INTEGER NOT NULL | ファイルサイズ |
| `kind` | TEXT NOT NULL | ファイル種別 |
| `session_id` | TEXT NOT NULL | 所属セッション ID |

**message_cache（メッセージ）**

| カラム | 型 | 説明 |
|---|---|---|
| `message_id` | TEXT PRIMARY KEY | メッセージ ID |
| `role` | TEXT NOT NULL | `human` / `assistant` 等 |
| `source_path` | TEXT NOT NULL | 取り込み元ファイル |
| `session_id` | TEXT NOT NULL | セッション ID |
| `session_title` | TEXT NOT NULL | セッションタイトル |
| `project` | TEXT NOT NULL | プロジェクト名 |
| `branch` | TEXT NOT NULL | git ブランチ名 |
| `message_text` | TEXT NOT NULL | 表示用テキスト |
| `search_text` | TEXT NOT NULL | 検索用テキスト |
| `body_json` | TEXT NOT NULL | 元データの JSON |
| `related_time_unix` | INTEGER NOT NULL | 関連時刻（Unix秒） |
| `update_time_unix` | INTEGER NOT NULL | 更新時刻（Unix秒） |

インデックス: `idx_msg_time(related_time_unix)`, `idx_msg_session(session_id)`, `idx_msg_src(source_path)`

#### Codex（`gkill_plugin_codex/cache.go`）

Claude Code と似ているが**2段階の構成**になっている点が違う。

| テーブル | 役割 |
|---|---|
| `file_cache` | スキャン結果。差分判定は `(mtime_unix, size)`。素性（スレッドID・親・cwd・ブランチ）もここ |
| `thread_item` | 1段階目。1ファイルを正規化した要素列。`(thread_id, seq)` が主キーで、ファイル単位で丸ごと差し替える |
| `dirty_thread` | まとめ直しが要るスレッド。ルートの解決はまとめ直しのときに行う |
| `thread_title` | `session_index.jsonl` 由来のスレッド名。ロールアウトとは独立した無効化単位 |
| `kyou_cache` | 2段階目。Kyou 1件。`body_json` に詳細ビュー用の本体が入る |

**スレッドIDは `session_meta.session_id` ではなくファイル名の uuid。** 実データ数十ファイルのうち
半数近くに `session_id` が無く、あってもサブエージェントでは親のIDが入っているため
（ファイル数より少ない種類しかない）、これをキーにすると親子の Kyou ID が衝突する。

#### VRChat（`gkill_plugin_vrchat/cache.go`）

| テーブル | 役割 |
|---|---|
| `file_cache` | スキャン結果。差分判定は `(mtime_unix, size)`。`session_key`（起動キー）と、長すぎて読み捨てた行の数もここ |
| `record` | 記録1件（`kind` は world_timeis / world_urlog / player / event）。TimeIs の開始・終了、URLog の URL と説明、Kmemo の本文、タグ、検索対象のテキストを持つ |

**起動キーはファイルの最初の時刻付きの行の時刻。** ファイル名や置き場所が変わっても同じ起動なら同じ値になるので、
元のログと同期で転送したコピーが両方あっても1回の起動として数える。記録は起動キーごとに、その起動のファイルのうち
**一番大きいもの**から作る（ログは追記しかされないので大きいほうが新しい）。

#### ヘルスコネクト（`gkill_plugin_healthconnect/cache.go`）

| テーブル | 役割 |
|---|---|
| `snapshot` | 書き出し1つ（主キーは DB エントリの `CRC32:Size`）。新しさの順位・状態（未処理 / 取り込み済み / エラー）・古い行を消したかどうかのフラグ・注記 |
| `snapshot_source` | 書き出しが見つかった場所（同じ ZIP が何か所にあっても書き出しは1つ） |
| `day_value` | (書き出し, 系列, 日) ごとの値。ヘルスコネクトの単位のまま持つ |
| `item` | (書き出し, 種類, 日) ごとの測定とセッション |
| `day_offset` | (書き出し, 日) ごとの最頻のオフセット（日別の記録を置く正午を決める） |
| `dirty_key` | まとめ直しが要る (系列か種類, 日) |
| `record` | まとめた結果。検索はここだけを読み、ZIP を開かない |

**(系列, 日) ごとに一番新しい書き出しの値だけを `record` に出し、古いほうの行は消す**（毎週全量が増えるので、消さないと行数が書き出しの数の2乗で増える）。
書き出しが1つでも消えたら古い行を消した書き出しを全部読み直す。DB は ZIP の中で開けないので、
読むときだけキャッシュフォルダの `extract/<pid>/` へ展開してすぐ消す（[ADR-0322](../adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md)）。

### 元データを見に行くタイミング

取り込みは裏で1本だけ動く（SDK の `BackgroundBuilder`）。検索のハンドラは「見に行って」と頼むだけで待たず、今キャッシュにあるものを返す。

| きっかけ | 始まるとき |
|---|---|
| プロセスの起動後の最初の要求 | すぐに始まる |
| 検索・本文・設定画面の表示 | 前の1周が終わってから10秒（`builderRescanInterval`）たつまで待つ。続けて検索しても、頼まれた分はまとめて1回になる |
| 設定画面での保存 | 待たずに始まる（`Handler.ConfigSaved` → `RunNow`） |
| 何も無いとき | 5分（`builderIdleInterval`）ごと |

fitbit とヘルスコネクトは、検索では頼まない（起動後の最初の1周・設定の保存・5分ごとだけ）。位置情報は `BackgroundBuilder` を使わず、地図の要求と設定画面で自分の取り込みを始める。

**元データに増えた記録が一覧に出るのは、次に検索してから、長くて10秒＋1周にかかる時間の後に、もう一度検索したとき。**
検索したときに前の1周が動いている途中なら、その残りの時間も加わる（大きな ZIP を初めて取り込んでいる間など）。fitbit とヘルスコネクトは、検索しなくても長くて5分ほどで取り込みが始まる。
型別データやタグを出すプラグインは、本体の索引の作り直しの間隔も加わる。理由と却下案は [ADR-0330](../adr/0330-plugins-rescan-sources-at-intervals.md)。

### キャッシュ無効化

プラグインによって以下の方式がある。

- **ChatGPT / Claude.ai / Gemini（全体再構築）** — `build(pluginDir, patterns)` が `sdk.OpenSources` でエクスポート ZIP を開き、対象エントリの `Path:CRC32:Size` を並べた**署名**を `cache_meta` の前回値と
  比べ、変化していれば全件を読み直して gen 付きでバッチ upsert し、`finalizeBuild` が古い gen を掃除する（**キャッシュ全体を作り直す**）。同じ会話 ID が複数の ZIP にあれば update_time が新しいバージョンだけを採る（ADR-0310 / ADR-0321）。
- **Claude Code（セッション単位の差分更新）** — `refresh`（`cache.go:209`）が `file_cache` の
  `MtimeUnix` / `Size` を比べて（`:236-243`）変化のあったファイルだけを `dirtySessions` として選び、
  そのセッションだけ作り直す。変化が無ければ早期リターンする（`:255-257`）。
- **Codex（ファイル単位の取り込み + スレッドのツリー単位のまとめ直し）** — 変わったファイルだけ
  `thread_item` を差し替え、そのスレッドが属するツリーだけ `kyou_cache` を作り直す。
  セッション単位にしないのは、サブエージェントを含むグループでは1行の追記のために
  十数ファイル・百MB超を読み直すことになるため。子が新しく現れたときも親が消えたときも
  **両方のルート**をまとめ直し対象にする。スレッド名の更新はロールアウトを1バイトも読み直さない。
- **Antigravity（会話単位の取り込み）** — 1ファイル=1会話なので、変わった `transcript_full.jsonl` の
  会話だけ `kyou_cache` を全部消して入れ直す。`conversation_summaries.db`（会話タイトルとプロジェクト名）は
  差分を見ずに毎回読み、値が変わった会話だけ `kyou_cache` の別カラムを1文で更新する（SQLite はページ単位で
  書くので、タイトルが変わってもサイズは動かず秒精度の mtime も同じ秒なら動かない）。
- **VRChat（ファイル単位の取り込み + 起動単位の作り直し）** — 変わったファイルとそれが属する起動キーだけ
  `record` を作り直す。一番大きいファイルが消えたら、残ったファイルから作り直す。

### 主要メソッド

| プラグイン | メソッド | 説明 |
|---|---|---|
| ChatGPT / Claude.ai / Gemini | `GetMessages(pluginDir)` | 全メッセージ一覧取得（`FindKyous` で使用） |
| ChatGPT / Claude.ai / Gemini | `GetMsgByID(pluginDir, msgID)` | `msg_cache LEFT JOIN conv_cache WHERE msg_id = ?` で1件取得 |
| ChatGPT / Claude.ai | `GetConvForMsg(...)` | メッセージが属する会話を取得 |
| Claude Code | `GetMessages(pluginDir, src)` / `GetMessage(pluginDir, src, messageID)` / `GetStats(...)` | Claude Code は `GetMsgByID` ではなく `GetMessage` |

Claude Code のメソッドは第2引数に展開済みソース（`expandedSource`）を取る。ChatGPT / Claude.ai / Gemini の読み取りはキャッシュだけを見る（ZIP を開くのはビルダの `build(pluginDir, patterns)` だけ）。

### source_dirs 設定

同梱プラグイン12本すべてが `config.json` の `source_dirs` キーで取り込み元を指定する（ZIP を読む8本: ChatGPT / Claude.ai / Fitbit / 位置情報 / Gemini / ヘルスコネクト / ArchivedGit / Twitter はエクスポート ZIP を置いたフォルダか ZIP そのもの。展開済み JSON は読まない）。

デフォルトは、どのプラグインも `$GKILL_USER_DATA/〈名前〉` と `$GKILL_USER_DATA/〈名前〉_*`（[ADR-0327](../adr/0327-plugin-data-folder-per-user.md)）。
`$GKILL_USER_DATA` はその利用者のデータのフォルダ（サーバ設定 `USER_DATA_DIRECTORY` の下の利用者 ID のフォルダ。デフォルトでは `$GKILL_HOME/datas/{userID}`）で、
本体がプラグインを起動するときに環境変数で渡す（`dao/reps/plugin_process_env.go`）。`〈名前〉` のフォルダは、プラグインの起動時とインストーラーが、無ければ作る。
ログを読む4本は、アプリの書き出し先（Claude Code なら `~/.claude/projects`）も一緒に読む。

| プラグイン | 〈名前〉 |
|---|---|
| antigravity / chatgpt / claudeai / claudecode / codex | `Antigravity` / `ChatGPT` / `ClaudeAI` / `ClaudeCode` / `Codex` |
| archived_git_commit_log / healthconnect / twitter / vrchat | `ArchivedGit` / `HealthConnect` / `Twitter` / `VRChat` |
| fitbit / gemini / google_locationhistory | `GoogleTakeout`（同じ書き出しを読むので共通） |


- `*` `**` `?` `[]` のグロブ、`~`、環境変数を展開する
- 設定画面の欄には書かれたままの値を出し、展開した値は「設定されている指定」の一覧に出す。保存しても書き方は変わらない（[ADR-0331](../adr/0331-plugin-config-form-shows-source-dirs-as-written.md)）
- **取り込みの1周ごとに読み直される**（起動時に一度読むだけではないので、gkill の再起動なしに反映される）。`config.json` を直接編集したときは、次に検索してから長くて10秒ほどで取り込みが始まる（fitbit・ヘルスコネクト・位置情報は違う。上の「元データを見に行くタイミング」）。設定画面で保存したときはすぐに始まる
- `*` が最後の区切りの中にだけある指定（デフォルトの `〈名前〉_*` など）は、親フォルダだけを読む。`**` などを使うと、その下を全部たどる（[ADR-0211](../adr/0211-expand-rep-patterns-without-walking.md)）
- デフォルトの `config.json` には `_comment` と `_example_source_dirs` の説明キーも書き出される

---

## 7. GetContentHTML — Kyou 1 件分の HTML 生成

1 Kyou = 1 メッセージの粒度で、クリックした件のみを HTML として返す。

### 処理フロー

AI チャット系の6本（ChatGPT / Claude.ai / Claude Code / Codex / Antigravity / Gemini）は同じ形。描画は SDK の `plugin/sdk/chatview` が1か所で行い、
各プラグインの `render.go` は自分のログの形を `chatview.Message` へ変換するだけ
（[ADR-0315](../adr/0315-chat-plugins-render-through-sdk-chatview.md)）。

```
GetContentHTML(kyouID)
  → キャッシュから1件取得（GetMsgByID / GetMessage / QueryBody）
  → renderMessageHTML(...)        // render.go: 共通モデルへ変換する → chatview.Render
  → chatview.RenderNotFound()     // 見つからない場合（head を共有するのでテーマにも追従する）
```

### HTML 構造

上から順に。

- `.conv-title` — 会話 / セッション名（無ければ出さない）
- `.chips` — project・branch・model・所要時間のうち持っているもの。空白1つで区切る（MCP の HTML→テキスト変換は `<span>` を改行にしないので、詰めると1語に連結される）
  - ChatGPT: model（`message.metadata.model_slug`、無ければ会話の `default_model_slug`）。Claude.ai / Gemini: 無し。
    Claude Code: project・branch・model（`message.model`）・所要時間（返事の最初から最後のレコードまで）。Antigravity: project（`workspace_uris`）・model・所要時間（応答の最初から最後のステップまで）。Codex: project・branch・model・所要時間（`task_complete`）
- `.msg.human` / `.msg.assistant` — 吹き出し。`.sender` のラベルは人間側が6本とも「あなた」、応答側は製品名 ChatGPT / Claude / Claude Code / Codex / Antigravity / Gemini
  （Codex の質問への回答は「あなた（質問への回答）」）
  - 本文は `chatview.RenderText`: コードフェンス（三連のバッククォートか `~~~`）を `<pre><code>`、インラインの `` `code` `` を `<code>` にし、
    それ以外はエスケープしたプレーンテキスト（`white-space: pre-wrap`）
  - 前置き（Codex の IDE / ブラウザのコンテキスト、Antigravity の設定の変更）は本文の直後に折りたたみで置く。
    Antigravity は人間の入力を `<USER_REQUEST>` などのブロックで必ず包むので、依頼だけを本文にし、
    現在時刻だけの `<ADDITIONAL_METADATA>` は捨て、`<USER_SETTINGS_CHANGE>` をこの折りたたみへ回す
    （未対応の形はそのまま本文にする。[ADR-0320](../adr/0320-antigravity-read-brain-transcript-and-id-from-uuid-dir.md)）
  - 返事は最終回答（Codex は `phase=final_answer`、Claude Code と Antigravity は最後のテキスト）と質問を本文に、途中報告・thinking・ツール・変更ファイル・計画・通知・
    サブエージェントは `<details class="process">`「🛠 作業の経過 — 途中報告 ×n · ツール名 ×n · thinking ×n · 変更 nファイル」1つに時系列でまとめる
    （[ADR-0314](../adr/0314-codex-conversation-from-item-completed.md)）
  - `.ts` — 関連時刻（`2006-01-02 15:04`、ローカル時刻。Android では SDK の `timezone.go` が `time.Local` を端末のゾーンへ補正する。[ADR-0319](../adr/0319-plugin-sdk-fixes-android-local-timezone.md)）
- 1件の HTML は 4MiB（`chatview.MaxHTMLBytes`）で打ち切り、「(以降は長いため省略しました)」を出す

### CSS 変数（Light / Dark）

| 変数 | ライト値 | ダーク値 | 用途 |
|---|---|---|---|
| `--bg` | `#ffffff` | `#212121` | 背景色 |
| `--text` | `#333333` | `#e0e0e0` | テキスト色 |
| `--msg-human-bg` | `#dbeafe` | `#1a3557` | 人間の発言の背景（AI チャット系6本とも同じ変数名。ChatGPT の `user` も `human` クラスに対応付ける） |
| `--msg-assistant-bg` | `#f3f4f6` | `#2d2d2d` | 応答の背景 |
| `--chip-bg` / `--chip-color` | `#e5e7eb` / `#4b5563` | `#3a3a3a` / `#cccccc` | チップ |
| `--details-bg` / `--details-color` | `#e9eaec` / `#4b5563` | `#383838` / `#cccccc` | 折りたたみ |
| `--code-bg` / `--code-color` | `#e9eaec` / `#1f2937` | `#1e1e1e` / `#d4d4d4` | コードブロック・インラインコード・ツール一覧の等幅部分 |
| `--scrollbar-thumb` | `#2672ed` | `#2672ed` | スクロールバー（gkill primary色） |
| `--scrollbar-track` | `#e5e7eb` | `#424242` | スクロールバーの溝 |
| `--sender-color` | `#6b7280` | `#aaaaaa` | 送信者ラベルの文字色 |
| `--ts-color` | `#9ca3af` | `#888888` | タイムスタンプの文字色 |
| `--title-color` | `#9ca3af` | `#888888` | 会話タイトルの文字色 |

> 変数も CSS もスクリプトも `plugin/sdk/chatview/head.go` の1か所にある。プラグインごとに head を複製しない。

### 本文を iframe へ渡す2つの経路

`plugin-html-view.vue` は表示先によって渡し方を変える。判定は
`is_list_view = typeof props.height === 'number'`。

| 経路 | 使う画面 | 渡し方 |
|---|---|---|
| srcdoc 直書き | 一覧（`kyou-list-view` は数値の height を渡す） | `:srcdoc="html"` |
| ローダー + postMessage での挿入 | Ryuu（`'fit-content'`）／rykv 詳細ペイン（`'auto'`）／KyouDialog（`'unset'`） | srcdoc は定数ローダー。本文は `{ gkill_plugin_html }` で送り、ローダーが `document.open()`+`write()`+`close()` で差し替える |

ローダー方式は**ダイアログのブラウザバック対策**。srcdoc を直接書き換えると
iframe のナビゲーションがダイアログの `pushState` より後になり、閉じるのに戻る操作が2回要る。
定数ローダーなら iframe のナビゲーションは最初の1回で終わり、以後の差し替えは
replacement ナビゲーション（joint history エントリを増やさない）になる。

**挿入は必ずローダーの合図を待つ。**

```
iframe（ローダー）→ 親:  { gkill_plugin_loader_ready: true }   // リスナー登録の直後
親 → iframe:            { gkill_plugin_html: "<html>…" }
```

`iframe.contentWindow` はローダーが読み込まれる前（about:blank の時点）から null ではないので、
それを見て先に送るとリスナー未登録の iframe にメッセージが届いて**エラーも出ずに失われる**。
親は同じ HTML を送り直さない（`sent_html` で重複した挿入と挿入の無限ループを防いでいる）ため、
一度取りこぼすと本文が二度と入らず、80px の空箱になる。
どちらが先に着くかは `/api/get_plugin_content_html` の応答速度次第で、
ServiceWorker がこのエンドポイントをキャッシュ優先で返すぶん
**2回目以降の表示ほど取りこぼしやすい**（＝「ときどき本文が出ない」）。

ready を受けたら `sent_html` を空に戻して送り直す。`document.open()` はローダーが
`window` に登録したリスナーごと捨てるので、ローダーが読み込み直されたときは
前に送ったぶんが失われているため。
表示する Kyou が変わったときは iframe 自体を作り直す（`:key`）—— 同じ iframe を
使い回すと、本文で上書き済みのローダーには2件目が永久に入らない。

**`@load` では `sent_html` を空に戻してはいけない。** 挿入後の `document.close()` でも
iframe の `load` は発火しうるので、挿入 → load → 挿入…の無限ループになる。

### 写真・動画（添付）を iframe へ渡す

本文は `<img data-gkill-attachment="キー">` とだけ書き、中身は親が取って渡す。iframe には `allow-same-origin` が無く、
中からの要求にはログインの Cookie が付かないため（[ADR-0328](../adr/0328-plugin-attachments-over-stdio.md)）。
スクリプトは `src/client/classes/plugin-attachment.ts` にあり、ダブルクリックの転送と同じく、クライアントが本文の末尾に足す。

```
iframe → 親:  { gkill_attachment_request: { key } }          // 写真は見える位置に来たとき、動画は再生を押したとき
親:           GET /plugin_attachments/?rep_name=…&kyou_id=…&key=…   // 今表示している記録のものだけ
親 → iframe:  { gkill_attachment: { key, blob } }            // 取れなければ { key, error_message }
```

**親は、キー以外（記録の ID・記録先・URL）を iframe から受け取らない。** iframe の中で動くのはプラグインのスクリプトなので、
受け取ると、プラグインがほかの記録やファイルを読めてしまう。

### iframe 内のダブルクリックを親へ返す

プラグイン本文は iframe の中なので、中で起きたダブルクリックは親のDOMへ伝播しない。
gkill の Kyou はどこでもダブルクリックで KyouDialog が開くのに、
プラグイン本文だけ開かない状態になっていた（Ryuu・rykv 詳細ペイン・KyouDialog のすべて。
一覧だけは `pointer-events: none` で iframe が受け取らないため親にそのまま届いて動いていた）。

対策は**クライアント側で本文 HTML の末尾に転送スクリプトを足す**こと。
プラグインは各自で HTML を組み立てる（サードパーティ製もありうる）ので、
プラグイン側には手を入れない。

```
iframe → 親:  { gkill_iframe_dblclick: true }
親:           iframe 要素の上で MouseEvent('dblclick', { bubbles: true }) を発火し直す
```

新しい emit 経路は作らない。本物のDOMイベントとして撃ち直すことで、
`kyou-view.vue` の `@dblclick`（詳細ペイン・KyouDialog）と
`ryuu-item-view.vue` の `@dblclick`（Ryuu）にそのまま届き、
ネイティブの記録種別と完全に同じ経路で KyouDialog が開く。

右クリックは転送しない。iframe 内リンクのブラウザ標準メニュー
（「新しいタブで開く」等）を使えなくしてしまうため。

---

## 8. ダークテーマ通知（postMessage）

iframe は `sandbox="allow-scripts allow-forms"` で動作するため、`allow-same-origin` がなくセッション Cookie にアクセスできない。テーマ情報は postMessage で通知する。

### 通知フロー

```
親（plugin-html-view.vue）→ iframe:
  { gkill_theme: 'dark' | 'light' }

タイミング:
  1. iframe の onload イベント発火時
  2. application_config.use_dark_theme の watch 変更時
  3. iframe から最初の gkill_iframe_size を受け取ったとき（＝本文が描かれた合図）
```

3 が要るのはローダーで本文を挿入する経路のため。ローダーは `gkill_theme` を無視する（本文を差し替えるだけ）ので、
1 の onload だけに頼ると `document.close()` が2度目の `load` を焚かないブラウザで
本文がライトテーマのまま残る。

**3 は「最初の1回」に限る。** 本文側はテーマを受け取ると
`setTimeout(notifySize, 10)` でサイズを測り直して送ってくるので、
サイズを受けるたびにテーマを送り返すと10ms周期のピンポンが止まらなくなる。

### iframe 側の処理

```javascript
window.addEventListener('message', function(e) {
    if (e.data && e.data.gkill_theme) {
        document.documentElement.setAttribute('data-theme', e.data.gkill_theme);
        setTimeout(notifySize, 10);  // レイアウト安定後にサイズ再計測
    }
});
```

`[data-theme="dark"]` セレクタで CSS 変数を上書きし、Light / Dark を切り替える。

---

## 9. コンテンツベース高さ調整（postMessage）

iframe はコンテンツの高さを自分では制御できないため、postMessage で親に高さを伝える。

### iframe 側（送信）

```javascript
function notifySize() {
    window.parent.postMessage({
        gkill_iframe_size: {
            width: document.documentElement.scrollWidth,
            height: document.documentElement.scrollHeight
        }
    }, '*');
}
// トリガー: DOMContentLoaded / ResizeObserver / テーマ変更後
```

### 親側（受信）

```typescript
function onWindowMessage(e: MessageEvent): void {
    // 自分の iframe 以外からのメッセージは無視
    if (!iframe_ref.value || e.source !== iframe_ref.value.contentWindow) return
    if (!e.data) return
    // 他に gkill_plugin_loader_ready（本文を挿入してよい合図）と
    // gkill_iframe_dblclick（ダブルクリック転送）を同じ入口で捌く
    if (e.data.gkill_iframe_size) {
        const h = e.data.gkill_iframe_size.height
        if (typeof h === 'number' && h > 0) iframe_content_height.value = h
        send_theme_to_iframe()
    }
}
```

リスナーは `onMounted` ではなくセットアップ時に登録する。
ローダーが送る `gkill_plugin_loader_ready` を取りこぼすと本文を一度も送れなくなるため。

`iframe_content_height` が 0 の間は 80px をフォールバック高さとして使用する。`scrolling="no"` で iframe 自身のスクロールバーを非表示にし、スクロールは親コンポーネントに委譲する。

実装: `src/client/pages/views/plugin-html-view.vue`

---

## 10. PluginKyou コンテキストメニュー

GitCommitLogContextMenu と同じ項目を持つ。「プラグイン設定」は無い（入口はアカウント管理画面。ADR-0714）。

| メニュー項目 | 表示条件 |
|---|---|
| タグ履歴からタグを追加 | 常時 |
| タグを追加 | 常時 |
| テキストを追加 | 常時 |
| リポスト | 常時 |
| タスク化 | 常時 |
| 通知を追加 | 常時 |
| 内容コピー | 常時 |
| IDをコピー | 常時 |

### 実装ファイル

| ファイル | 役割 |
|---|---|
| `src/client/pages/views/plugin-html-view.vue` | メインViewコンポーネント（iframeでHTML表示） |
| `src/client/pages/views/plugin-html-view-props.ts` | `PluginHtmlViewProps`（`KyouViewPropsBase` を拡張） |
| `src/client/classes/use-plugin-html-view.ts` | Viewレベル Composable（コンテキストメニュー表示・crudRelayHandlers） |
| `src/client/pages/views/plugin-html-context-menu.vue` | コンテキストメニューコンポーネント |
| `src/client/pages/views/plugin-html-context-menu-props.ts` | `PluginHtmlContextMenuProps`（`= KyouViewPropsBase`） |
| `src/client/pages/views/plugin-html-context-menu-emits.ts` | `PluginHtmlContextMenuEmits`（`= KyouViewEmits`。固有イベントは無い） |
| `src/client/classes/use-plugin-html-context-menu.ts` | コンテキストメニュー Composable |
| `src/client/pages/dialogs/manage-plugin-list-dialog.vue` | 対象アカウントのプラグイン一覧（アカウント管理の行から開く） |
| `src/client/pages/views/manage-plugin-list-view.vue` | 一覧の表（名前・バージョン・説明・状態と行ごとの「設定」） |
| `src/client/classes/use-manage-plugin-list-dialog.ts` | 一覧ダイアログ Composable（`target_user_id` を載せて `get_plugin_list`） |
| `src/client/pages/dialogs/plugin-config-dialog.vue` | プラグイン1件の設定（`show(target_user_id, rep_name)`） |
| `src/client/classes/use-plugin-config-dialog.ts` | 設定ダイアログ Composable（iframe への本文の挿入と、iframe の代わりに行う保存） |

---

## 11. PWA キャッシュ

### キャッシュ設定

| 項目 | 内容 |
|---|---|
| エンドポイント | `POST /api/get_plugin_content_html` |
| キャッシュストア | `gkill-post-kyou-cache`（他 Kyou データと共通） |
| キャッシュキー | `/cache/api/plugin_content_html/{kyou_id}` |
| 識別子フィールド | `body.kyou_id`（他エンドポイントの `body.id` / `body.target_id` とは命名が異なる） |

### キャッシュ無効化

`delete_gkill_kyou_cache(id)` の `data_types` 配列に `'plugin_content_html'` が含まれており、タグ追加・削除などの操作時に自動でキャッシュがクリアされる。

実装:
- `src/client/serviceWorker.ts` — キャッシュ保存ロジック
- `src/client/classes/delete-gkill-cache.ts` — キャッシュ削除ロジック

---

## 12. 既存プラグイン一覧

| プラグイン名 | Rep名 | DataType | ソースディレクトリ |
|---|---|---|---|
| gkill_plugin_antigravity | Antigravity | `antigravity_turn` | `src/plugins/gkill_plugin_antigravity/` |
| gkill_plugin_chatgpt | ChatGPT | `chatgpt_conversation` | `src/plugins/gkill_plugin_chatgpt/` |
| gkill_plugin_claudeai | Claude.ai | `claude_conversation` | `src/plugins/gkill_plugin_claudeai/` |
| gkill_plugin_claudecode | ClaudeCode | `claude_code_turn` | `src/plugins/gkill_plugin_claudecode/` |
| gkill_plugin_codex | Codex | `codex_turn` | `src/plugins/gkill_plugin_codex/` |
| gkill_plugin_fitbit | Fitbit | `kc` | `src/plugins/gkill_plugin_fitbit/` |
| gkill_plugin_gemini | Gemini | `gemini_conversation` | `src/plugins/gkill_plugin_gemini/` |
| gkill_plugin_google_locationhistory | GoogleLocation | `google_location_visit` | `src/plugins/gkill_plugin_google_locationhistory/` |
| gkill_plugin_healthconnect | HealthConnect | `kc`（代表。各 Kyou は `kc` / `timeis_start`。`provides: ["kc","timeis","tag"]`） | `src/plugins/gkill_plugin_healthconnect/` |
| gkill_plugin_twitter | Twitter | `urlog`（代表。各 Kyou は `twitter_tweet` / `twitter_grok` / `twitter_dm` / `urlog`。`provides: ["urlog","tag"]`） | `src/plugins/gkill_plugin_twitter/` |
| gkill_plugin_vrchat | VRChat | `timeis_start`（代表。各 Kyou は `timeis_start` / `urlog` / `kmemo`。`provides: ["timeis","urlog","kmemo","tag"]`） | `src/plugins/gkill_plugin_vrchat/` |
| gkill_plugin_archived_git_commit_log | ArchivedGit（manifest）。記録にはリポジトリ名が付く（`rep_names`） | `git_commit_log`（`provides: ["git_commit_log"]`） | `src/plugins/gkill_plugin_archived_git_commit_log/` |
| gkill_example | （サンプル） | `example_kyou` | `src/plugins/examples/gkill_example/` |

`gkill_example` は固定の Kyou を返すだけのサンプル実装で、`DefaultConfig` を持たない
（＝ `config.json` を生成しない）。それ以外の12個は `source_dirs` 設定と SQLite3 キャッシュを持つ。

### ビルド手順

```bash
cd src/plugins/gkill_plugin_antigravity
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_antigravity.exe .

cd src/plugins/gkill_plugin_chatgpt
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_chatgpt.exe .

cd src/plugins/gkill_plugin_claudeai
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_claudeai.exe .

cd src/plugins/gkill_plugin_claudecode
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_claudecode.exe .

cd src/plugins/gkill_plugin_codex
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_codex.exe .

cd src/plugins/gkill_plugin_fitbit
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_fitbit.exe .

cd src/plugins/gkill_plugin_gemini
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_gemini.exe .

cd src/plugins/gkill_plugin_google_locationhistory
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_google_locationhistory.exe .

cd src/plugins/gkill_plugin_healthconnect
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_healthconnect.exe .

cd src/plugins/gkill_plugin_archived_git_commit_log
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_archived_git_commit_log.exe .

cd src/plugins/gkill_plugin_twitter
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_twitter.exe .

cd src/plugins/gkill_plugin_vrchat
GOOS=windows GOARCH=amd64 go build -o gkill_plugin_vrchat.exe .
```

デプロイ先: `$GKILL_HOME/plugins/{userID}/{pluginName}/`

---

## 13. MCP からのプラグイン内容取得

AIクライアント（MCP）からもプラグインの記録を読める。プラグインKyouの本文はgkill本体に保存されていない（`convertPluginKyouToKyou` は `Kyou` の形に収まらない Texts / Tags / Typed / Notifications を除き、メタデータだけをKyouにする。除かれたぶんは `provides` を宣言していれば `PluginTypedIndex` が別途組み立てて型別リポジトリのアダプタから返す）ので、AIに本文を届けるには画面と同じく `GetContentHTML` を経由するしかない。

### 提供ツール（read / write / readwrite の3サーバ共通）

| ツール名 | gkill API | 説明 |
|---|---|---|
| `gkill_get_plugin_list` | `/api/get_plugin_list` | プラグイン一覧（name / version / description / data_type / rep_name / rep_names（複数の rep 名を申告するプラグインだけ）/ emits_kyou / provides / is_alive / process_running / has_last_error / typed_index / gps_index。診断用は has_last_error 以降 — 実装は `req_res/get_plugin_list_response.go`） |

APIの `last_error` と `typed_index.last_build_error` は、**MCP では中身を返さない**。どちらもプラグインが動いている端末のディレクトリ構成を含み、AIの文脈へ入れば資料やコミットメッセージへ書き写される経路ができるため、`plugin_tools.go` の `handlePluginToolCall` が取り除いて `has_last_error` / `has_last_build_error` だけを返す（取り除いたときだけ `warnings` に1行）。Go 側も出口で端末固有の情報を伏せる（[ADR-0707](../adr/0707-redact-environment-specific-strings.md)）。

読み取り専用。設定書き換え（`/api/post_plugin_config`）はMCPに公開していない。

記録に付いた写真は、`include_plugin_content` の応答の `content_attachments[]` で分かり、`gkill_get_plugin_attachment`（read / readwrite だけ）が1枚ずつ返す（[ADR-0328](../adr/0328-plugin-attachments-over-stdio.md)）。大きな写真は `thumb` で縮小し、動画は `thumb` と `is_video` で静止画を1枚取れる（[ADR-0329](../adr/0329-plugin-attachments-use-idf-thumbnails.md)）。

本文取得は独立したツールではなく、`gkill_get_kyous` の引数 `include_plugin_content` で行う。1件ずつ取るツールにすると、N件読むのにツール呼び出しがN+1回必要で、そのたびにLLMのターンを消費する（[ADR-0602](../adr/0602-mcp-inline-plugin-content.md)）。

### 取得導線

```
gkill_get_plugin_list        … どのプラグインが入っているか（data_type / rep_name）と、
                               その役割（emits_kyou / provides）を知る
  ↓  emits_kyou=false ならここで分岐する。そのプラグインはKyouを1件も出さないので
     data_type / rep_name は検索値ではなく、provides に対応する経路
     （gpslog なら gkill_get_gps_log）から読む
  ↓
gkill_get_kyous              … include_plugin_content:true を付けて検索する。
   (include_plugin_content)     payload.kind = "plugin" のKyouに本文が入って返る
                               （data_type / rep_name / kyou_id / plugin_name / description
                                 + content_status / content_text）
```

インライン化は MCP 層（`src/server/gkill/mcp/plugin_tools.go` の `inlinePluginContents`）が担当する。`/api/get_kyous_mcp` のレスポンスから `kind:"plugin"` のペイロードを集め、`rep_name` ごとにグループ化して `/api/get_plugin_content_html` を呼び出し、HTML→テキスト変換した結果をペイロードに書き戻す。gkill側には一括取得エンドポイントもプラグインプロトコルの一括コマンドも無く、追加していない。

### 並列度と安全弁

**同一プラグインへ並列に送ってはいけない。** プラグインの stdio は1本しかなく呼び出しは1件ずつ順に実行されるので、同時発行しても速くならず順番待ちが伸びるだけで、待ちきれなかったぶんは `ErrPluginBusy` になる。したがってインライン取得は **rep内は必ず直列・rep間は並列（デフォルト4）** にしてある。

実行中のリクエストを abort しても、いまはプロセスには影響しない（呼び出し元のキャンセルではプロセスを回収しない）。それでも MCP 側は abort せず「新しいリクエストを始めない」だけでデッドラインを実現している。MCPサーバは古い gkill にも接続しうるためである。

そのほかの上限: 1回あたり20件・1件4000文字（`plugin_content_max_text_length` で最大200000）・合計200000文字。あるrepで1件失敗したらそのrepの残りは送らず `content_skipped_reason: "rep_error"` にする（タイムアウトでプロセスが終了している可能性が高く、送り続けてもコールドスタートで待たされるだけのため）。個別の失敗は `content_status` に入り、`gkill_get_kyous` 全体は失敗しない。

`handle_get_kyous_mcp.go` のペイロード構築は、`data_type` そのものではなく `payloadKindOfDataType` でまとめた**ペイロード種別**の switch で分岐する。Mi / MiReKyou / TimeIs の `data_type` はリポジトリのSQLが SELECT ごとの名前を付けるため（`mi_create` / `mi_check` / `mi_limit` / `mi_start` / `mi_end`、`mirekyou_*`、`timeis_start` / `timeis_end`）、型名そのものとの完全一致では判定できないからである。プレフィックス判定は `mirekyou_` を `mi_` より先に見ること。そこにも当てはまらないKyouは `repositories.PluginReps` から `rep_name` で manifest を探して `PluginPayloadMCPDTO`（`kind: "plugin"`）にする。`kyou_id` をペイロードに載せているのは、`include_id` 指定なしでもコンテンツ取得ができるようにするため（idfペイロードが `rep_name` / `file_name` を常に載せているのと同じ考え方）。

> 完全一致の switch で書いていた期間は Mi / TimeIs / MiReKyou / ReKyou の4型が丸ごと `default` の扱いになり、`Payload` が `omitempty` なのでキーごと消えていた（Miのボード名もタイトルもMCPに届かなかった）。加えて、ペイロードの元データを引く `FindMi` / `FindMiReKyou` は5つの `IncludeXxxMi` が実行する SELECT を選ぶスイッチになっており、**全falseだと必ず空を返す**ので、ID指定の一括取得でも作成時刻の SELECT を明示的に有効にする必要がある。回帰は `handle_get_kyous_mcp_test.go` が確かめる。

### HTML → テキスト変換

`plugin_content_format` はデフォルト `text`。プラグインのコンテンツHTMLは `<style>` と `<script>` を含む完結したHTML文書で、バイト数の大半が表示用のボイラープレートになるため、そのまま返すとAIのトークンを浪費するだけになる。MCPサーバ側（`src/server/gkill/mcp/html_text.go`）で正規表現ベースの軽量変換をかける:

- `<script>` / `<style>` / コメントは中身ごと破棄
- `<br>` とブロック要素の境界を改行に変換（タグ隣接だけで空行ができないよう、内部マーカーを使って連続をまとめる）
- `<details>` / `<summary>`（ツール実行・thinkingの折りたたみ）の中身は残す
- HTMLエンティティをデコード（`&amp;` は最後に処理し、エスケープ済みマークアップが復活しないようにする）
- `plugin_content_max_text_length`（デフォルト4000文字）を超えたら切り詰め、`content_status: "truncated"` にする

`plugin_content_format: "html"` で生HTMLを `content_html` に、`"both"` で両方返す。長い記録1件の全文が欲しいときは `query.ids`（非null）でその1件に絞り、`plugin_content_max_text_length` を上げる。

---

## 14. 型別データ・付随データの提供

プラグインは Kyou のメタ情報だけでなく、**その Kyou の型別データ**（数値記録・メモ・ブックマーク等）と
**付随データ**（タグ・テキスト・通知）、および **GPS ログ**も提供できる。

これがあると、プラグインの記録がネイティブの記録と同じように扱われる。
数値記録として返せば Dnote の推移グラフでそのまま集計でき、タグを返せばタグ一覧に載って絞り込みに使える。

### 有効化 — `manifest.json` の `provides`

```json
{
  "data_type": "kc",
  "provides": ["kc", "tag"]
}
```

| 値 | 提供するもの | 登録されるリポジトリ |
|---|---|---|
| `kmemo` / `kc` / `urlog` / `nlog` / `lantana` / `timeis` / `mi` / `git_commit_log` | Kyou の型別データ | `KmemoReps` / `KCReps` / … / `GitCommitLogReps` |
| `tag` / `text` / `notification` | Kyou の付随データ | `TagReps` / `TextReps` / `NotificationReps` |
| `gpslog` | GPS ログ（Kyou ではない） | `GPSLogReps` |

**未指定（省略・空配列）がデフォルトで、このとき gkill はアダプタを一切登録しない。**
既存プラグイン（antigravity / chatgpt / claudeai / claudecode / codex / gemini / example）は manifest.json を書き換えなくても従来どおり動く。

未知の値は警告して読み飛ばす（`dao/plugin_manager.go` の `loadManifest`）。
タイプミスでプラグインごと無効化すると、それまで出ていた記録まで丸ごと消えてしまうため、エラーにはしない。

### プロトコル — `PluginKyou` に載せる

```json
{
  "id": "...", "data_type": "kc", "related_time": "...", "update_time": "...",
  "tags": ["fitbit", "歩数(日計)"],
  "texts": ["メモ"],
  "typed": { "kc": { "title": "歩数(日計)", "num_value": "12345" } },
  "notifications": [{ "content": "通知", "notification_time": "..." }]
}
```

`typed` に非nilにしてよいのは高々1つ。2つ以上あるときは
Kmemo→KC→URLog→Nlog→Lantana→TimeIs→Mi→GitCommitLog の順で最初の1つだけを採用し、残りは警告ログに出す。
`git_commit_log` は `typed.git_commit_log{commit_message, addition, deletion}` で、ID をコミットハッシュ・時刻をコミッタ日時にすると native の git rep と同じ形になり、
稼働中リポジトリと同じハッシュのコミットは検索結果の重複除去（`(ID, data_type, related_time)`）で1件にまとめられる（[ADR-0309](../adr/0309-plugin-provides-git-commit-log.md)）。

型別データは **ID も時刻も持たない**。親の `PluginKyou` からコピーされる。
クライアントは「Kyou の `update_time` と型別データの `update_time` が**秒精度で一致するバージョン**」を選んで表示するので
（`client/classes/datas/kyou.ts`）、別々の更新時刻を持たせられるようにすると
1秒ずれただけで型別ビューが空になる問題を、プラグイン作者が避けなければならなくなる。

タグ・テキスト・通知の ID はサーバ側で**値から計算**し、同じ値なら必ず同じ ID になる（`pluginDerivedID`、UUIDv5）。
添字ではなく値を種にしているので、プラグインが返す並び順が変わっても ID が変わらず、
一度消したタグを付け直すと同じ ID に戻る（gkill 側の削除の記録が有効なままになる）。

### インメモリ索引 — `PluginTypedIndex`

実装: `src/server/gkill/dao/reps/plugin_typed_index.go`

アダプタの読み取りメソッドは**決してプラグインに問い合わせない**。1件ずつ問い合わせると処理が追いつかなくなるため。

- `find_filter` は、タグで絞る検索1回につき、全 `TagReps` からタグを読む（プラグインのタグは、名前で絞るときも全部読むときも `FindTags`）。全部読む検索で残った記録が少なければ、その記録に付いたタグだけを索引から引く（ADR-0138）
- MCP の `handle_get_kyous_mcp` は Kyou 1件ごとに `GetTagsByTargetID` 等を呼ぶ
- ブラウザは画面上の Kyou ごとに `get_kc` / `get_tags_by_target_id` を8並列で投げる

一方プラグインへの呼び出しは容量1のスロットで完全に1件ずつ順に実行される（「5. 並行制御」参照）。
万件規模の一覧を Dnote で全件読むと件数ぶんの直列 stdio 呼び出しになり、プロセスが強制終了され続ける。

| 項目 | 動き |
|---|---|
| 索引を埋めるのは | `pluginRepositoryImpl.FindKyous` の副作用と、`UpdateCache` からの明示的な再構築 |
| 読み取りは | 書き換えないスナップショット（`atomic.Pointer`）から即答。キャッシュが未準備の場合は空の結果を返し、バックグラウンドでキャッシュを再構築するよう予約する |
| 再構築の最短間隔 | 30秒。`UpdateCache` は `Reps` / `TagReps` / `TextReps` / `NotificationReps` から立て続けに呼ばれるため |
| 失敗時 | 既存のスナップショットを**空で上書きしない**。`AppendPluginFindWarning` に記録してメッセージに出す |

**索引の状態は `get_plugin_list` の `typed_index` から観測できる。** `state` は
`never_built`（一度も構築していない）/ `failed`（直近の構築が失敗）/ `ok` の3値 ——
`ok` フラグの false だけでは「未構築」と「構築失敗」の区別が付かず、呼び出し側は
直しようが無かった（2巡目の指摘で分離）。`last_build_error` は直近の構築失敗の
理由（タイムアウト・`ErrPluginBusy`・JSON不正など gkill 側で起きるもの）で、
**プラグインプロセスの stderr 末尾である `last_error` とは別物** —— 索引構築の失敗要因は
stderr には出ない（プラグイン側の全文は `$GKILL_HOME/logs/gkill_plugin_<name>*.log`。[ADR-0313](../adr/0313-plugin-logs-through-gkill-log.md)）。`last_attempt_at` は直近に構築を試みた時刻で、再構築はバックオフ中だと
エラーすら発生しないため、これが無いと「なぜ何も起きていないのか」が分からない
（`PluginTypedIndex.Stats()`）。

**`typed_index` は Kyou の索引**であり、`record_count` はプラグインが返した Kyou の
ユニークID数。`provides` が `gpslog` だけのプラグインには**そもそも作らない**
（`PluginManifest.NeedsTypedIndex()`）—— GPSログはKyouではないので索引の材料が1件も無く、
作ると `never_built` / `0` のまま永久に変わらず「索引が使えない状態＝位置情報が使えない」と
誤読される（実利用報告。→ [ADR-0608](../adr/0608-plugin-role-is-emits-kyou-and-provides.md)）。
GPSの取り込み状況は別枠の `gps_index`（`point_count` / `oldest` / `newest` / `fetched_at`）で、
統計は `gpsLogRepositoryPluginImpl` が取得のたびにプラグインリポジトリへ渡す
（一覧APIは `wrapAuth` でリポジトリ解決を通らないため、アダプタ側から渡す形にしてある）。
GPSが一度も要求されていなければキーごと省略される —— 「故障している」ではなく「まだ読んでいない」。

`FindKyous` で索引を埋めるのは、`Reps` 経由の検索が `goForRep`（`dao/reps/repositories.go`）で
スレッドプールを迂回するので、そこでブロックしても安全なため。
しかも「一覧を出した直後に、その一覧の各件の型別データが引かれる」という実際の順序に一致する。

### アダプタ

実装: `plugin_typed_adapters.go`（型別8種 + 共通ベース）、`plugin_attached_adapters.go`（付随3種）、
`gps_log_repository_plugin_impl.go`（GPS ログ）。

| メソッド群 | 挙動 |
|---|---|
| `Find*` / `Get*` / `Get*ByTargetID` / `FindKyous` | 索引から即答。プラグインへは委譲しない |
| `Add*Info`（書き込み） | 必ずエラー。プラグインの記録は読み取り専用 |
| `Close` | **no-op**。プロセスを閉じるのは `pluginRepositoryImpl.Close` と `PluginManager.CloseAll` だけ |
| `GetLatestDataRepositoryAddress` | **型別は空・付随は実データ**（下記） |

型別アダプタがアドレス表を返さないのは意図的。`KCReps` 等は `UpdateCache` がアドレスを集める rep（`planLatestDataAddressCollection`）に
含まれないのでそもそも呼ばれないが、仮に返すと `replaceLatestKyouInfos` の対象になり、
プラグインが `UpdateTime` をわずかに揺らしただけでレコードごと検索結果から消える。
逆に付随データ（Tag/Text/Notification）はアドレスを集める rep に含まれ、
`find_filter` が `isLatestData` で絞り込むので、返さないと `--cache_in_memory=false` で全部除外される。

`FindKyous` も索引から答える。`KCRepositories.FindKyous` は `threads.Go` でファンアウトするので
（`goForRep` の迂回は `Repositories` にしかない）、ここで委譲すると rep 種別指定の検索が
プールのスロットを使ったままプラグインのロックを待つことになる。

**プラグインが `rep_name` を返さないときは manifest の `rep_name` で埋める**
（`convertPluginKyouToKyou`）。プロトコル上は `manifest.json` の `rep_name` と一致させる決まりだが、
申告をそのままコピーしているだけなので空で返ってくることがある。rep 名での絞り込みは
検索結果の `Kyou.RepName` で行う（GUI は常に `reps` を送る）ので、
ここが空だと**そのプラグインの記録が通常検索から丸ごと消える**。エラーも警告も出ない。
空でない不一致は上書きしない（`Kyou.rep_name` は API 応答にも出ていて、
クライアントのコンテキストメニューや `get_kyou_histories_by_rep_name` が乗っているため）。
代わりに「manifest名 → 申告名」の組み合わせごとに1回だけ警告する
（記録1件ごとに出すと実データで数十万行になる）。

また `findCtx.MatchReps` は rep 名がキーなので、1つのプラグインが2種類以上を提供すると
アダプタが片方しか入らない。そのため rep 種別が指定されているときは
「自分の種別」ではなく「`provides` ∩ 指定された種別」を返す。

**1本のプラグインが複数の型別の種類を返してよい**（[ADR-0317](../adr/0317-plugin-mixed-typed-kinds-and-playing-time.md)）。
振り分けは Kyou ごとの `data_type` と `typed.*` で行われ（索引の `applyTypedData`・クライアントの `kyou.ts`・MCP の payload）、
manifest の `data_type` は見ない。各 Kyou にはその種類の値（`timeis_start` / `urlog` / `kmemo` 等）を付け、manifest には代表の1つを書く。
読み込み時の警告は「manifest の `data_type` が provides のどの種類のプレフィックスとも合わない」ときだけ1回出る（`plugin_manager.go`）。
**種類をまたいで ID を重ねてはいけない**（索引は同じ ID の Kyou を1レコードにまとめるので、両方の型別データが1レコードに入る）。
同梱では `gkill_plugin_vrchat` が TimeIs・URLog・Kmemo を返し、ID の材料に記録の種類を混ぜている。

**プラグインの TimeIs も `playing_time` で絞る。** `query.PlayingTime` があるとき、型別アダプタの `findKyous` は
TimeIs を持ち、その時刻に実行中（両端を含む・終了なしは開始以降ずっと）のレコードだけを返す（`pluginTimeIsPlayingAt`）。
native が SQL で掛ける `START_TIME <= t AND (t <= END_TIME OR END_TIME IS NULL)` と同じ条件。
絞らないとプラグインの TimeIs が全件「実行中」として返り、どの Kyou にもその時刻の TimeIs として付く（例外もエラーも出ない）。
守るテストは `dao/reps/plugin_typed_adapters_test.go` の `TestPluginTypedAdapters_MixedKindsAreRoutedPerKyou` と
`TestPluginTimeIsAdapter_FindKyousFiltersByPlayingTime`。

### 登録

`dao/gkill_dao_manager.go` のプラグイン発見のループで、`provides` に応じて各リストへ append する。
**`KCReps` → `Reps` のコピーループより後**にあることが要点で、
先に足すとアダプタまで `Reps` に入り、プラグイン本体と二重に検索されて同じ記録が2回出る。
`WriteXxxRep` には決して入れない（読み取り専用のため）。

**`XxxReps` の要素数でキャッシュ rep を判定してはいけない。**
アダプタの append は「キャッシュ rep で `XxxReps` を1個に差し替える」処理より**後**なので、
`provides` を持つプラグインが1つ入るだけで `len(XxxReps)` は2になる。
書き込み後のキャッシュ反映を `len(repositories.TagReps) == 1 && *gkill_options.CacheTagReps`
のような個数判定で守ると、Fitbit プラグイン（`provides: ["kc","tag"]`）を入れた環境で
**タグと数値記録の書き込みがキャッシュ rep へ反映されなくなる**（[ADR-0203](../adr/0203-write-through-cache-not-reps-count.md)）。
読み取りはキャッシュ rep しか見ない（下層 rep へフォールバックしない）ので、
付けたタグが次の `UpdateCache` まで見えず（デフォルトでは自動で実行されない）、その間に PWA が古い応答を
キャッシュし直すと更新 ID の再通知が来ないので、ずっと古いままキャッシュに残る。

キャッシュ rep の実体は構築時に `GkillRepositories.CachedReps` へ保存してあり、
書き込み後の反映は `repositories.WriteThroughXxxCache(ctx, ...)` を使う。
個数判定の再発は `usecase/write_through_cache_test.go` の `TestNoRepsCountCacheGuard`
（ソーススキャン）が検出する。

### `emits_kyou` — 記録を返さないプラグイン

`manifest.json` の `emits_kyou` を `false` にすると、そのプラグインは `Reps` に登録されない。
省略時は `true` なので、既存プラグインは書き換えなくても従来どおり動く。

GPS ログだけを提供するプラグインがこれにあたる。記録を1件も返さないのに `Reps` に入っていると
`GetAllRepNames`（`Reps.UnWrap()`）に載り、rykv の「記録保管場所」の絞り込みツリーに
選んでも0件の項目が並ぶ。検索のたびに、何も返らない問い合わせも1回発生する。

| 登録先 | `emits_kyou: false` のとき |
|---|---|
| `Repositories.Reps` | **入れない** |
| `Repositories.PluginReps` | 入れる（設定画面・動作確認・`get_plugin_list` に要る） |
| `Repositories.GPSLogReps` | 入れる |

**GPS ログは rep の選択状態と関係なく常に使われる。** 消費側（`handle_get_gps_log.go` と
`find_filter.go` の地図フィルタ）は `GPSLogReps` を絞り込まずに全部読んでおり、`FindQuery.Reps` を見ない。

`provides` の内容から推測はしない（`provides: ["kc"]` と書いた作者の記録がエラーを出さずに消えると
原因の分からない不具合になるため、明示的に切ってもらう）。

### GPS ログ

GPS ログは Kyou ではない（ID も更新時刻も持たない）ので、Kyou 経路ではなく専用コマンド
`get_gps_logs` で受け渡す。

- **ページングする**。1点は JSON で約95バイト、親の受信バッファは32MBなので1レスポンス約35万点が上限。
  フル `Records.json` は数百万点になる。`offset` を進めて `has_more_gps_logs` が false になるまで繋ぐ
- **アダプタは全件を1回取ってメモリに持つ**（TTL 5分・singleflight）。
  GPS ログは地図の描画1回ごと・地図フィルタの評価1回ごとに引かれるので、
  期間ごとにそのまま問い合わせると、列の数だけ順番待ちが増えて `ErrPluginBusy` になる
- **エラーを返さない**。`GPSLogRepositories.GetGPSLogs` も `find_filter.collectFromRepos` も
  「1つでも rep がエラーを返したら全体を失敗にする」作りなので、
  ここでエラーを返すとプラグインが混んでいるだけで地図も検索も丸ごと失敗する。
  失敗時は空を返して `AppendPluginFindWarning` に記録する
- **アップロード先には選べない**。`ReadOnlyGPSLogRepository` というインターフェースを実装してあり、
  `handle_upload_gps_log_files` が候補から外す（画面の選択肢は端末の rep 設定から作られるので
  元々出てこないが、リクエストを手動で組めば rep 名で指定できてしまうためサーバ側でも拒否する）

### 記録の読み取り専用をどう守るか

型別データを提供すると、その記録はネイティブと同じビューで描かれる。
つまり `data_type: "kc"` の記録には `KCView` が出て、編集・削除メニューが付いてしまう。

クライアントは `/api/get_plugin_list` からプラグインの rep 名の集合を1度だけ取り
（`client/classes/use-plugin-rep-names.ts`）、`kyou.rep_name` がそこに含まれる記録では
編集・削除の項目を出さない。対象は kc / kmemo / ur-log / nlog / lantana / time-is / mi の7つのメニュー。

なお仮に編集されても問題は起きない。`WriteXxxRep` に同一 ID の新しいバージョンが追加され、
追記式の「`UpdateTime` が新しいバージョンを優先する」で上書きされ、
`find_filter` の最後にある ID 単位の重複排除で表示は1件になる。

### 取り込み元の ZIP — `sdk.OpenSources`

Google Takeout を取り込む3つのプラグイン（fitbit / 位置情報 / Gemini）、zip の Git リポジトリ（archived_git_commit_log）、ChatGPT / Claude.ai の会話履歴（ADR-0310 / ADR-0321）は、**ZIP を展開せずそのまま読む**。
スキャンは `plugin/sdk/source.go` に置いてあり、ヘルスコネクトと Twitter を含む8本で共通。
**ヘルスコネクトだけは例外で、見つけた DB を一時ファイルへ展開して読む**（中身が SQLite で、ZIP の中では開けないため。
書き出しの識別子は DB エントリの `CRC32:Size` で、同じ ZIP が2か所にあっても1回だけ読む。[ADR-0322](../adr/0322-healthconnect-export-sqlite-in-zip-and-priority-fold.md)）。

- **展開しない。** 中央ディレクトリを読んでエントリを列挙し、読むときにその場で伸長する。
  本体の `handle_browse_zip_contents.go` は `caches/zip_cache/` へ展開するが、実データは
  展開後 数GB あるうえ、あのキャッシュのキーは `sha1(パス)` だけで中身が変わっても無効化されない
- **展開済みのフォルダは読まない。** どの書き出しのものか判別できないため。
  ZIP が無いフォルダは `extracted_folder` として設定画面に出す
- **差分判定は `(CRC32, Size)`。** Takeout は書き出し時刻を全エントリに同じ値で入れるので、
  **エントリの更新時刻は中身が変わっても動かない**（実データで全エントリ（1万件超）が同一値）。
  CRC32 は中央ディレクトリに入っているので、読むのに伸長は要らない
- **取り込み世代 = 「ZIP を含むフォルダ + ZIP名の書き出し時刻」。** 分割された
  `takeout-...-1-001.zip` / `-1-002.zip` は書き出し時刻が同じなので1つの世代にまとまる。
  **フォルダだけを単位にしてはいけない** ―― 同じフォルダに翌月の書き出しを足したとき
  両方が同じ世代になり、合計する指標（歩数など）が2倍になる
- **並行読み取りは安全。** `zip.File.Open()` は共有の `*os.File` に対する `SectionReader` を作るだけで、
  `os.File.ReadAt` は並行安全。fitbit の取り込みは4並列で回している
- 入れ子の ZIP には潜らない。分割アーカイブ（`.z01` + `.zip`。Go の `archive/zip` では読めない）は
  エラーを出さずに間違った結果になるのではなく、検出して報告する。破損した ZIP 1本でスキャン全体を止めない
- エントリ名のデコードは本体の `decodeZipEntryName` と同じ3段階
  （汎用フラグ bit 11 → `utf8.ValidString` → Shift_JIS）

**世代をまたいで合算しないのは fitbit だけの問題。** ChatGPT / Claude.ai は会話 ID ごとに update_time が新しいバージョンだけを採る（ADR-0310）。位置情報は読み出し時に
`SELECT DISTINCT (時刻, 緯度, 経度)` で重複を除くので、別の書き出しの同じ点は自動的に1つにまとめられる。
むしろ Google は古いデータを間引くので、古い書き出しを残しておくと消えた期間が保たれる。
fitbit 側は `export` 表に順位を持ち、日が重なったときは rank が最小の世代の行だけを合算する。

**同じ CSV の中のデータソースもまたいで合算しない（fitbit）。** 歩数の CSV にはある日から
スマホ（`Phone Health Connect`）の行が時計（機種名が入る）の行と同じ日に並び、Fitbit アプリ自身の
日計は時計の値だけを採る。部分集計 `sample_daily` は (ファイル, 日, データソース) 単位で持ち、
まとめ直し（`chooseDataSources`）で時計の行が1つでもあればそれだけ、無ければ設定
`secondary_data_sources` を書いた順に1つだけ採る（ADR-0312）。

**ヘルスコネクトは1系統に絞らず、時間区間ごとにまとめる。** 歩数・距離・消費カロリーはスマホ本体の歩数計・Fitbit・Google Fit などが
同じ時間帯に重ねて書いているので、ヘルスコネクト自身の集計と同じく、全記録の境界で時間を区切って区間ごとに優先順位の
最も高い記録を1つだけ採り、重なった長さで按分して足す。優先順位の表に無いアプリの値は数えない（ADR-0322）。
書き出しをまたいでは合算せず、(系列, 日) ごとに一番新しい書き出しの値を採る。

### 制限

- 索引は最新版だけを持つので、**プラグインの型別データに履歴は無い**（`Get*Histories` は0件か1件）
- 削除済みデータの取り込みには対応していない（ゴミ箱にプラグインの記録は出ない）
- 型別データを提供するプラグインは、**内容が変わっていない記録の `UpdateTime` を安定させること**。
  毎回 `time.Now()` を入れると、gkill 側で消した記録がプラグインの再構築で復活する

---

## 関連資料

- [program-spec.md](program-spec.md) — `pluginRepositoryImpl` の実装詳細
- [api-endpoints.md](api-endpoints.md) — `get_plugin_content_html` エンドポイント
- [frontend-architecture.md](frontend-architecture.md) — `plugin-html-view.vue` コンポーネント・PWAキャッシュ
- [sequence-diagrams.md](sequence-diagrams.md) — プラグインコンテンツHTML取得シーケンス
- [`src/server/gkill/mcp/README.md`](../../src/server/gkill/mcp/README.md) — MCPのプラグインツール（`gkill_get_plugin_list`）と本文のインライン埋め込み
- [glossary.md](glossary.md) — PluginKyou, PluginRepository 用語定義
