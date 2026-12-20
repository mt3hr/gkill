# APIエンドポイント一覧

## 概要

gkill サーバーは gorilla/mux ベースの HTTP API を提供する。全エンドポイントは **POST メソッド**（一部 GET あり）で、`/api/` プレフィックス配下に配置される。

- **エンドポイント定義:** `src/server/gkill/api/gkill_server_api/gkill_server_api_address.go`（パス・メソッド定義）
- **ハンドラ実装:** `src/server/gkill/api/gkill_server_api/handle_*.go`（1ハンドラ1ファイル、139ファイル。テスト24ファイルを含み、実装は100ファイル）
- **認証ミドルウェア:** `src/server/gkill/api/gkill_server_api/auth_middleware.go`（`wrapNoAuth`/`wrapAuth`/`wrapAuthRepos`でハンドラ登録）
- **リクエスト/レスポンス型:** `src/server/gkill/api/req_res/`（228ファイル）
- **ビジネスロジック:** `src/server/gkill/usecase/`（HTTP非依存のユースケース関数、19ファイル）

## 共通仕様

### 認証ラッパーの分類

各エンドポイントは `serve.go` で3つのラッパー関数のいずれかに包まれて登録される。

| ラッパー | 件数 | ミドルウェアが行うこと | 対象 |
|---|---|---|---|
| `wrapNoAuth` | 15 | `filterLocalOnly` のみ | `login`, `logout`, `reset_password`, `set_new_password`, `get_shared_kyous`, `urlog_bookmarklet`, `urlog_bookmarklet_page`, `get_kyous_mcp`, `get_rep_infos_mcp`, `upload_files`, `upload_gpslog_files`, `upload_skill`, `browse_zip_contents`, `get_idf_kyou_by_relative_path` |
| `wrapAuth` | 26 | セッション検証 → Account / UserID / Device を `AuthContext` に設定 | `get_application_config`, `update_server_configs`, `add_user`, `generate_tls_file`, `update_cache`, `parse_kftl_text`, プラグイン4本, スキル5本（`upload_skill` 以外） 等 |
| `wrapAuthRepos` | 69 | 上記に加えて `GkillRepositories` を解決 | データCRUD系（追加12 + 更新13 + 取得24 + 共有4 + 削除1 + 出力1 + リポジトリ/TX 5 + 意味検索8） |

> **`wrapNoAuth` = 認証なし、ではない。** 上表の `wrapNoAuth` のうち
> `upload_files` / `upload_gpslog_files` / `upload_skill` / `browse_zip_contents` /
> `get_idf_kyou_by_relative_path` / `get_kyous_mcp` / `get_rep_infos_mcp` の7本は、
> **ハンドラ内部で `getAccountFromSessionID` を呼んでセッションを検証**する
> （MCP 用の2本は、アカウント→端末→リポジトリの3段をまとめた `resolveSelfAuthContext` 経由）。
> ミドルウェアを通さないのは、これらがマルチパート相当の大きなボディや
> 独自のリクエスト形式を扱うため。無認証経路の本文上限はルート表の `Body` 列で経路別に掛ける
> （`bodyAuth` = 認証付き経路と同じ 32MB・読み取り5分、`bodyUpload` = 1GB・読み取り30分。
> `bodyUpload` は `upload_files` / `upload_gpslog_files` / `upload_skill` の3本だけ）。
>
> `logout` / `reset_password` / `set_new_password` も `wrapNoAuth` に含まれる。
> `update_cache` は `wrapAuth` + ハンドラ内 `IsAdmin` チェックの組み合わせ。

### リクエスト共通フィールド

多くのエンドポイントは以下のフィールドを含む：

| フィールド | 型 | 説明 |
|---|---|---|
| `session_id` | string | ログインセッションID（login 以外の全エンドポイントで必須） |
| `locale_name` | string | ロケール名（`ja`, `en`, `zh`, `ko`, `es`, `fr`, `de`） |

### レスポンス共通構造

```json
{
  "messages": [
    { "message_code": "string", "message": "string" }
  ],
  "errors": [
    { "error_code": "string", "error_message": "string" }
  ],
  // ... エンドポイント固有のデータフィールド
}
```

- **正常:** HTTP 200 + `errors` が `[]`（要素なし）
- **失敗:** `error_code` に応じた 400/401/403/404/409/413/429/500 + `errors` に詳細あり
- 対応表の正本は `src/server/gkill/api/message/http_status.go`
- **ボディの形はステータスによらず同じ。** `error_code` は本文にしか入っていないので、
  ステータスで打ち切らずに本文を読むこと

> **`errors` / `messages` は成功時 `[]` で返る**（2026-09-15、[ADR-0710](../adr/0710-error-kind-and-reason-on-the-wire.md)。それ以前は `null`）。各エラーには `error_kind`（誰の問題か）が必ず、`reason`（何が起きたか）が分類できたときに載る。各メッセージには `level`（`info` / `warning`）が載る。クライアントの `res.errors ?? []` のガードは古い応答（SW キャッシュ・古いサーバ）のために残してある。

### 代表的なリクエスト/レスポンス例

#### `/api/get_kyous` — 記録一覧取得

リクエストは `GetKyousRequest`（`session_id` + `query` + `locale_name`）。**検索条件は `query` オブジェクト（`FindQuery`）で包む**。出典: `src/server/gkill/api/req_res/get_kyous_request.go`, `src/server/gkill/api/find/find_query.go`。

`FindQuery` の主要フィールド。**フィルタの有効/無効は値の null 判定で表す**（`null`/キー欠落=未使用、非nullの空配列 `[]`=有効だが空指定=0件。例外として `timeis_words: []` は「任意のTimeIsに覆われたKyouのみ」）：

| フィールド | 型 | 説明 |
|---|---|---|
| `words` | []string \| null | 検索キーワード（`words`/`not_words` のどちらかが非nullでテキスト検索有効。`[]` は「語なし」で素通し。照合規則は下記の「`words` / `not_words` の照合規則」） |
| `words_and` | bool | `words` をAND条件にするか（false=OR） |
| `not_words` | []string \| null | 除外キーワード（対象列と付随テキストに含む記録を落とす。ID は見ない） |
| `semantic_text` | string \| null | 意味検索の検索文（null=使わない。空文字は「条件なし」と同じ）。ほかの条件で残った記録を、近さが下限以上のものへ絞る。`words` と同時に指定すると両方が効く。`add_tag` と共有では受け付けない（[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)） |
| `semantic_min_score` | number \| null | 意味検索の近さの下限（-1〜1。この値を含む。`-1` で下限なし。null=利用者の設定、それも無ければ標準の値）（[ADR-0120](../adr/0120-semantic-search-threshold-and-visibility.md)） |
| `semantic_top_k` | number \| null | 意味検索で残す数の上限（違う文で数える。1以上。null=無制限） |
| `semantic_max_per_text` | number \| null | 同じ文の記録を残す数の上限（1以上。null=無制限） |
| `semantic_targets` | []string \| null | 意味検索で探す対象。`text`（記録の文）/ `file`（ファイルの中の文）/ `image`（画像・動画・録音）。null=使えるもの全部（[ADR-0123](../adr/0123-image-search-with-a-second-model.md)・[ADR-0125](../adr/0125-search-inside-files.md)） |
| `semantic_image_min_score` | number \| null | `image` の近さの下限（文とはモデルが違い、目盛りも違う。null=標準の値） |
| `semantic_diversity` | number \| null | 似た記録を減らす強さ（0〜1。0=近さだけ、1=違いだけ。null=使わない）。使うときは件数を指定しなければ50件まで |
| `semantic_cluster_ids` | []string \| null | 概念での絞り込み（どれかに入る記録。`[]` は0件）。ID は `/api/get_semantic_clusters` が返し、分類を作り直しても変わらない。無くなった概念は除いて検索し、1つも残らなければ0件（[ADR-0124](../adr/0124-concept-clusters.md)） |
| `semantic_clusters_and` | bool | `semantic_cluster_ids` の全部に当てはまる記録だけにする（どれか1つに入り、残りの全部にも近いもの）。無くなった概念が1つでもあれば0件 |
| `sort_type` | string | 並び順。`cluster_center_near` / `cluster_center_far`（概念の中心に近い順・遠い順。`semantic_cluster_ids` があるときだけ）/ `related_time_desc`（省略時）/ `related_time_asc` / `create_time_desc` / `create_time_asc` / `update_time_desc` / `update_time_asc` / `semantic_score`（近い順。`semantic_text` が無ければ省略時と同じ）。同じ値どうしは関連日時の新しい順 → ID → 種類（[ADR-0121](../adr/0121-kyou-sort-type-in-find-query.md)）。範囲外の値は `ERR000474`（400） |
| `tags` | []string \| null | タグ名一覧（非nullでタグフィルタ有効） |
| `tags_and` | bool | `tags` をAND条件にするか |
| `reps` | []string \| null | リポジトリ名一覧（非nullでリポジトリフィルタ有効。下記の注を参照） |
| `timeis_words` | []string \| null | TimeIs検索キーワード（`timeis_words`/`timeis_not_words` のどちらかが非nullでTimeIsフィルタ有効） |
| `include_end_timeis` | bool | 終了済みTimeIsを含めるか |
| `calendar_start_time` | string \| null | 検索開始日時（RFC3339。開始/終了のどちらかが非nullで日付範囲フィルタ有効） |
| `calendar_end_time` | string \| null | 検索終了日時（RFC3339） |
| `playing_time` | string \| null | 非nullならその時刻に実行中のTimeIsを検索 |
| `mi_board_name` | string \| null | 非nullならそのMi板だけに絞る（null=すべて） |
| `only_latest_data` | bool | 最新データのみ取得するか |
| `include_deleted_data` | bool | 削除済みデータを含めるか |

> ページング用の `page` / `page_size` フィールドは存在しない。`FindQuery` にページング機構はない。
> かつての `use_*` 有効化フラグ群は全廃された（値のnull判定に一本化）。

**`words` / `not_words` の照合規則**（部分一致・大小無視。SQL の `GenerateFindSQLCommon`、Go の `find_word.MatchLoweredWords`、プラグイン SDK の `Query.MatchText` が同じ規則。正本は [ADR-0113](../adr/0113-word-filter-columns-and-id-prefix.md)、ID の語長は [ADR-0114](../adr/0114-word-filter-id-prefix-needs-seven-chars.md)）:

| 型 | 語を照合する列 |
|---|---|
| kmemo | CONTENT |
| urlog | URL / TITLE / DESCRIPTION |
| nlog | TITLE / SHOP / AMOUNT（金額を文字列として） |
| timeis | TITLE |
| kc | TITLE / NUM_VALUE（数値を文字列として） |
| mi | TITLE / BOARD_NAME |
| lantana | MOOD（気分値を文字列として。`7` で気分7） |
| idf | ファイル名＋rep内相対パス＋ `.md` / `.txt` の本文 |
| rekyou / mirekyou | 参照先の記録で判定 |
| git_commit_log | コミットメッセージ（コミットハッシュは ID として前方一致。語が7文字以上のとき） |
| プラグイン | プラグインが決める（gkill 側は再判定しない）。型別リポジトリ経由（`rep_types` 指定）では上表と同じ列 |
| 付随テキスト | TEXT（当たった記録を結果に合流させる） |

- 肯定語（`words`）は「対象列に含む **OR** ID が語で**始まる**」。ID は前方一致だけで、しかも語が **7文字以上**のときだけ見る。UUID 丸ごとの貼り付けや git の短縮ハッシュ（既定7文字）は引けるが、`8` / `a` のような短い語が ID の先頭に偶然当たって無関係な記録（git のコミットなど）が出ることはない（前方一致だけのころは1文字の語が 1/16 の ID に当たっていた）
- 除外語（`not_words`）は「対象列と付随テキストに含まない」。**ID は見ない**
- `words` が空で `not_words` だけのときは「素通しした全体から除外語のヒットを引く」（参照先に除外語がある rekyou も消える）
- 空文字・空白だけの語はサーバ入口で捨てられる（`[""]` は `[]` と同じ）

**`reps` の意味論**（ここを取り違えると、エラーも警告も出ないまま結果だけが変わる）:

| 送った値 | 意味 |
|---|---|
| キー欠落 / `null` | 未指定。リポジトリでは絞らない |
| `[]`（非nullの空配列） | 候補0件。**必ず0件が返る** |
| `["rep-a", "rep-b"]` | その名前のリポジトリの記録だけ |

絞り込みは「どのリポジトリを検索するか」ではなく「どの結果を残すか」で行う
（サーバ内部で `Kyou.rep_name` を見る）。**`rep_name` が空の記録は残る** —— 追加直後の記録は
キャッシュ表の `REP_NAME` がまだ空で、落とすと最大1分間その記録が一覧から消えるため。
仕組みの詳細は [sequence-diagrams.md](sequence-diagrams.md) の「7. Kyou 検索」を参照。

なお **GUI（ライフログビュー / タスク）は常に非nullの `reps` を送る**（既定クエリが
記録保管場所のチェック状態を配列として物質化するため）。「絞っていないつもり」でも
この経路を通っている。

```json
// リクエスト例
{
  "session_id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "query": {
    "words": ["今日", "作業"],
    "words_and": true,
    "calendar_start_time": "2026-06-01T00:00:00+09:00",
    "calendar_end_time":   "2026-06-30T23:59:59+09:00"
  },
  "locale_name": "ja"
}

// レスポンス例（GetKyousResponse。messages / errors / kyous と、意味検索の4つだけ）
{
  "kyous": [
    {
      "id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "create_time": "2026-06-21T10:00:00+09:00",
      "create_app": "gkill",
      "create_device": "desktop",
      "create_user": "admin",
      "update_time": "2026-06-21T10:00:00+09:00",
      "is_deleted": false,
      "rep_name": "kmemo_desktop",
      "data_type": "kmemo"
    }
  ],
  "messages": [
    { "message_code": "MSG000025", "message": "検索完了" }
  ],
  "errors": [],
  "semantic_pending_count": 0,
  "semantic_scores": null,
  "semantic_center_distances": null,
  "semantic_locations": null
}
```

> `semantic_pending_count` は、`semantic_text` で検索したときに、まだ意味検索用のデータが作られていない文を持つ記録の数（それ以外の検索では 0）。作るのは CLI の `generate_semantic_cache` だけ。`semantic_scores` は、意味検索のときだけ、記録の ID → 検索文との近さ（大きいほど近い。確率ではない）。画面が検索し直さずに近い順へ並べ替えるために使う。2つ以上の対象を同時に探したときは、対象ごとの順位から作った値（RRF）で、そのままの近さではない。`semantic_center_distances` は概念で絞ったときだけの、概念の中心との遠さ。`semantic_locations` は、ファイルの中で見つかった記録だけの、記録の ID → `{locator, text}`（何ページか、と始めのほうの文）。
>
> `Kyou` の実体（`typed_kmemo` など `typed_*` フィールド）はサーバーの `get_kyous` レスポンスには含まれない。クライアントが必要に応じて後から個別ロードする値。

#### `/api/submit_kftl_text` — KFTLテキスト送信

プレフィックスは**日本語と ASCII の2系統**があり、どちらも常に受理される（`kftl_factory.go:8-45`）。

| 用途 | 日本語 | ASCII |
|---|---|---|
| タグ | `。` | `#` |
| テキスト開始/終了 | `ーー` | `--` |
| 関連時刻 | `？` | `?` |
| 区切り | `、` | `,` |
| 区切り（+1秒） | `、、` | `,,` |
| 数値（KC） | `ーか` | `/num` |
| タスク（Mi） | `ーみ` | `/mi` |
| 既存の記録をタスク化（MiReKyou） | `～～` | `~~` |
| 気分（Lantana） | `ーら` | `/mood` |
| 支出（Nlog） | `ーん` | `/expense` |
| ブックマーク（URLog） | `ーう` | `/url` |
| 打刻開始 | `ーた` | `/start` |
| 打刻終了 | `ーえ` | `/end` |
| 打刻終了（存在時のみ） | `ーいえ` | `/end?` |
| 打刻終了（タグ指定） | `ーたえ` | `/endt` |
| 打刻終了（タグ指定・存在時のみ） | `ーいたえ` | `/endt?` |
| 打刻（開始+終了） | `ーち` | `/timeis` |
| 保存 | `！` | `!` |

`/`系プレフィックスは**行全体が完全一致**する必要があり、値は**次の行**に書く。`/mood 8` のようなインライン記法は無効。値付きの例: `/mood`＋改行＋`8`、`/num`＋改行＋`体重`＋改行＋`65.5`。例外として `#`(タグ) と `?`(関連時刻) のみ行内に内容を続けられる。出典: `src/server/gkill/api/kftl/kftl_factory.go`。

```json
// リクエスト例（\n は改行。/mood と /num の値は次行に置く）
{
  "session_id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "kftl_text": "今日の朝食\n#食事\n/mood\n8\n/num\n体重\n65.5",
  "locale_name": "ja",
  "create_app": "gkill_wear"
}

// レスポンス例（成功時。created は実際に書けた記録の一覧）
{
  "messages": [
    { "message_code": "MSG000076", "message": "メモ帳のテキストを記録しました" }
  ],
  "errors": [],
  "created": [
    { "id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", "data_type": "kmemo", "updated": false, "related_time": "2026-09-15T08:00:00+09:00" },
    { "id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", "data_type": "lantana", "updated": false, "related_time": "2026-09-15T08:00:00+09:00" },
    { "id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx", "data_type": "kc", "updated": false, "related_time": "2026-09-15T08:00:00+09:00" }
  ]
}
```

`create_app` は任意で、生成される記録の `create_app` / `update_app` に載る（省略時は `gkill_kftl` = メモ帳と同じ）。Wear companion は `gkill_wear` を送り、MCP の `gkill_submit_kftl` は送らない。`idempotency_key` も任意（同じキーの再送を1回の登録に畳む。Wear のワーカー再送と MCP が使う）。サーバは成功した送信の本文の指紋（本文と `create_app` の SHA-256）と `created[]` を利用者ごとに10分間控え、同じキー・同じ本文なら元の `created[]` を `replayed: true` で返し、同じキーで別の本文なら `ERR000423`（409）で何も書かない（[ADR-0510](../adr/0510-kftl-idempotency-key-carries-fingerprint-and-result.md)。2026-09-19 まで本文を見ず「成功・`created` 空」で返していた）。

`created[]` の要素は `{id, data_type, updated, related_time}`。記録本体（kmemo / mi / timeis 等）だけが載り、行から作られたタグ・テキストは載らない。`related_time` は書いた記録の関連時刻（打刻の終了は終了時刻。Web が実行中画面の引き直し基準に使う。2026-09-15 追加）。`updated: true` は新規作成ではなく既存レコードの更新（`/end` 系の打刻終了）を表す。確定は temp rep → `CommitTx` の1つの SQLite トランザクション（[ADR-0219](../adr/0219-commit-tx-is-one-sqlite-transaction.md)）なので、**途中で失敗すると何も残らず `created` は `[]`**になる（`null` ではない。2026-09-15 までは実 rep へ直書きで、そこまでに書けたぶんが載っていた）。冪等キーで畳まれた再送は実行されないが、`created` には元の送信の控えが `replayed: true` とともに載る（2026-09-19 まで空だった）。`related_time` は保存層と同じ秒精度。

失敗の返し方は2系統に分かれる（経緯は `documents/adr/0502-kftl-errors-are-per-line.md`）:

| 失敗 | 応答 |
|---|---|
| 入力ミス（気分値が0-10の範囲外、終了対象の打刻が無い等） | **行ごとに** `ERR000416` を1件ずつ立て、行番号・行テキスト付きで HTTP 400。書き込み前の検査は全行を評価してから返すので、不正行が複数あっても1往復で全部分かる |
| サーバ側の失敗 | 従来どおり `ERR000351` 1件で HTTP 500 |

#### `/api/parse_kftl_text` — KFTLテキストの解析だけ（書かない）

Web のメモ帳が打鍵のたび（止まって300ms後）に投げて「おかしな行」をピンクにし、保存の直前にも投げて未知タグ・未知板名の確認に使う（`documents/adr/0507-kftl-single-implementation-on-server.md`）。解析は `submit_kftl_text` と同じ `kftl.KFTLStatement.prepareRequests`（行の解釈 → 全行の適用 → 繰り返しの展開）を通るので、ここで通った入力が送信で弾かれることは無い。内容の無い記録（種別だけ・空の本文・店名だけの支出）、付け先の無いタグ・関連時刻、読めない予定日時も `invalid_lines` に載る（[ADR-0508](../adr/0508-kftl-blank-records-are-input-errors.md)。保存マーカー「！」の行は値の行に数えない）。DB を読まないので `wrapAuth`（repositories 不要）。

```json
// リクエスト例（\n は改行）
{
  "session_id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "kftl_text": "今日の朝食\n#食事\n#朝",
  "locale_name": "ja"
}

// レスポンス例（書き間違いが無いとき。HTTP 200。messages / errors は成功時 []）
{
  "messages": [],
  "errors": [],
  "invalid_lines": [],
  "tags": ["食事", "朝"],
  "tag_groups": [["食事", "朝"]],
  "mi_board_names": [],
  "record_count": 1
}

// レスポンス例（3行目に "/mood 8" と書いたとき。書き間違いは errors ではなく invalid_lines。HTTP 200 のまま）
{
  "messages": [],
  "errors": [],
  "invalid_lines": [
    { "line_number": 3, "line_text": "/mood 8", "message": "おかしな行があります (line 3: \"/mood 8\"): 記号は行に単独で書き、値は次の行に書いてください" }
  ],
  "tags": [],
  "tag_groups": [],
  "mi_board_names": [],
  "record_count": 0
}
```

| フィールド | 説明 |
|---|---|
| `invalid_lines[]` | `{line_number（1始まり。0は行不明）, line_text, message（ローカライズ済。submit の `errors[].error_message` と同じ文面）}`。空なら送信してよい（null ではなく `[]`） |
| `tags[]` | 送信すると付くタグ名（重複なし・出現順）。ブロックの中のタグも含む |
| `tag_groups[]` | 記録ごとのタグの組（`[["食事", "朝"], ["昼"]]` の形の二重配列。組の中は重複なし・出現順、組は記録の登録順。タグの無い記録は入れず、繰り返し（`？？`）の展開で同じ組が続くときは1つにまとめる）。Web のメモ帳が**保存に成功したあと**に組ごとにタグ履歴（追加画面のタグ欄の候補）へ積む。1件も無ければ `[]` |
| `mi_board_names[]` | Mi / MiReKyou に書かれた板名（空欄は含めない。既定板へは解決しない） |
| `record_count` | 繰り返しを展開したあとの、書き込みの候補になる件数 |

書き間違いが1行でもあると `tags` / `tag_groups` / `mi_board_names` は `[]`、`record_count` は 0 になる（行の適用で止まり、候補が確定しないため）。

`errors` に載るのはリクエスト JSON の不正（`ERR000420`、400）と設定の取得失敗・解析のサーバ側失敗（`ERR000421`、500）だけ。

#### `/api/upload_files` — ファイルアップロード

**JSON で送信する（multipart/form-data ではない）**。ファイル本体は base64（データURI）文字列として JSON に含める。出典: `handle_upload_files.go`, `upload_files_request.go`, `file_data.go`, `file_upload_conflict_behavior.go`, `upload_files_response.go`。

| フィールド | 型 | 説明 |
|---|---|---|
| `session_id` | string | セッションID |
| `target_rep_name` | string | アップロード先リポジトリ名 |
| `conflict_behavior` | string | 衝突時の挙動: `"override"` / `"rename"` / `"merge"` |
| `files` | FileData[] | アップロードファイル（複数可） |
| `create_app` | string | 登録する記録の create_app / update_app。省略（空）なら `"gkill"`。Web は送らず、MCP の `gkill_upload_files` が自分のアプリ名を送る（ADR-0635） |
| `locale_name` | string | ロケール名 |

`FileData`: `file_name` / `data_base64` / `last_modified`(RFC3339)。

```json
// リクエスト例
{
  "session_id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
  "target_rep_name": "files_desktop",
  "conflict_behavior": "rename",
  "files": [
    {
      "file_name": "photo.jpg",
      "data_base64": "data:image/jpeg;base64,/9j/4AAQ...",
      "last_modified": "2026-06-21T10:00:00+09:00"
    }
  ],
  "locale_name": "ja"
}

// レスポンス例（UploadFilesResponse。uploaded_kyous を返す）
{
  "uploaded_kyous": [
    {
      "id": "xxxxxxxx-xxxx-xxxx-xxxx-xxxxxxxxxxxx",
      "data_type": "idf_kyou",
      "rep_name": "files_desktop"
    }
  ],
  "messages": [
    { "message_code": "MSG000043", "message": "ファイルアップロードが完了しました" }
  ],
  "errors": []
}
```

### 主要エラーコード

| エラーコード | 説明 |
|---|---|
| `AccountNotFoundError` | アカウントが存在しない |
| `AccountInvalidPasswordError` | パスワード不一致 |
| `AccountIsNotEnableError` | アカウントが無効化されている |
| `AccountPasswordResetTokenIsNotNilError` | パスワードリセット中 |
| `AccountInvalidLoginResponseDataError` | ログインレスポンスデータ不正 |
| `GetDeviceError` | デバイス情報取得失敗 |

---

## 認証・アカウント管理（6件）

| パス | 説明 |
|---|---|
| `/api/login` | ログイン（user_id + password_sha256 → session_id）。サーバは受け取った64桁hexを資格情報としてArgon2idで照合する。パスワード未設定のアカウントは常に不一致（fail-closed） |
| `/api/logout` | ログアウト。**セッションを解決できたときだけ削除**する（未認証で任意の session_id を投げても他人のセッションは消えない）。解決できなくても応答は成功のまま返す（べき等性を保ち、session_id が有効だったかを応答から読み取れないようにするため） |
| `/api/reset_password` | パスワードリセット要求（管理者のみ）。対象アカウントのパスワードを無効化し、有効期限72時間のリセットトークンを発行する |
| `/api/set_new_password` | 新パスワード設定（リセットトークン使用）。①IP単位のレート制限（ログインとは**別カウンタ**で15分10回）②`new_password_sha256` は64桁小文字hexでなければ拒否 ③トークンは constant-time 照合し期限も検証 ④成功時に**当該ユーザーの全ログインセッションを削除**する |
| `/api/add_user` | アカウント追加。`user_id` は `^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$` かつ `..` を含まないことを検証する（利用者IDがキャッシュディレクトリ名になるため）。応答の Account にパスワードは含まれない |
| `/api/update_account_status` | アカウント状態更新（有効/無効） |

## Kyouデータ追加（12件）

各データ型の新規レコードを作成する。Append-Only DAOのため、既存データを変更せず常にINSERTされる。

| パス | 対象データ型 | 説明 |
|---|---|---|
| `/api/add_kmemo` | Kmemo | テキストメモ追加 |
| `/api/add_kc` | KC | 数値記録追加 |
| `/api/add_urlog` | URLog | ブックマーク追加。サーバが対象URLと favicon サービスへ外向き取得して空欄を補完する（`skip_fetch_metadata` / `skip_fetch_favicon`、いずれも既定 false = 取得する、で項目別に抑止可能。ID・関連時刻は抑止と無関係に必ず補完される） |
| `/api/add_nlog` | Nlog | 支出記録追加 |
| `/api/add_timeis` | TimeIs | 打刻（タイムスタンプ）追加 |
| `/api/add_mi` | Mi | タスク追加 |
| `/api/add_lantana` | Lantana | 気分値（0-10）追加 |
| `/api/add_rekyou` | ReKyou | リポスト追加 |
| `/api/add_mirekyou` | MiReKyou | リポストタスク追加 |
| `/api/add_tag` | Tag | タグ追加（対象KyouのIDを指定） |
| `/api/add_text` | Text | テキスト注釈追加（対象KyouのIDを指定） |
| `/api/add_gkill_notification` | Notification | 通知追加（対象KyouのIDを指定） |

## Kyouデータ更新（13件）

Append-Only DAOのため「更新」は同一IDで新しいレコードをINSERTする。最新レコードが有効データとなる。

| パス | 対象データ型 | 説明 |
|---|---|---|
| `/api/update_kmemo` | Kmemo | テキストメモ更新 |
| `/api/update_kc` | KC | 数値記録更新 |
| `/api/update_urlog` | URLog | ブックマーク更新 |
| `/api/update_nlog` | Nlog | 支出記録更新 |
| `/api/update_timeis` | TimeIs | 打刻更新 |
| `/api/update_mi` | Mi | タスク更新 |
| `/api/update_lantana` | Lantana | 気分値更新 |
| `/api/update_idf_kyou` | IDFKyou | ファイル参照更新 |
| `/api/update_rekyou` | ReKyou | リポスト更新 |
| `/api/update_mirekyou` | MiReKyou | リポストタスク更新 |
| `/api/update_tag` | Tag | タグ更新 |
| `/api/update_text` | Text | テキスト注釈更新 |
| `/api/update_gkill_notification` | Notification | 通知更新 |

## Kyouデータ削除（1件）

Append-Only DAO なので「削除」も INSERT で、`is_deleted` を立てた新しいレコードを積む。
本体だけを消すと、付いていたタグ・テキスト・通知が対象の無い付随データとして残る。

| パス | 説明 |
|---|---|
| `/api/delete_kyou_cascade` | 記録とその付随データ（タグ・テキスト・通知・リポスト）をまとめて消す。クライアントは個別の削除 API を持たず、この1本を通る |

## Kyouデータ取得（16件）

| パス | 説明 |
|---|---|
| `/api/get_kyous` | 複数レコード取得（フィルタリング。ページングは無く、条件に合う全件を返す） |
| `/api/get_kyou` | 単一レコード取得（ID指定） |
| `/api/get_kmemo` | Kmemo取得 |
| `/api/get_kc` | KC取得 |
| `/api/get_urlog` | URLog取得 |
| `/api/get_nlog` | Nlog取得 |
| `/api/get_timeis` | TimeIs取得 |
| `/api/get_mi` | Mi取得 |
| `/api/get_lantana` | Lantana取得 |
| `/api/get_rekyou` | ReKyou取得 |
| `/api/get_mirekyou` | MiReKyou取得 |
| `/api/get_git_commit_log` | Gitコミットログ取得 |
| `/api/get_idf_kyou` | IDFKyou（ファイル参照）取得 |
| `/api/get_updated_datas_by_time` | 指定時刻以降に更新されたデータ取得 |
| `/api/get_rekyous_by_target_id` | 対象Kyouを参照しているReKyou一覧取得（逆引き。参照先の削除状態は見ない） |
| `/api/get_mirekyous_by_target_id` | 対象Kyouを参照しているMiReKyou一覧取得（逆引き。参照先の削除状態は見ない） |

## タグ・テキスト・通知 メタデータ取得（8件）

| パス | 説明 |
|---|---|
| `/api/get_all_tag_names` | 全タグ名一覧取得。**対象の記録が削除済みのタグは語彙から落とす**（記録を削除してもタグ自体は追記型のため残る。素直に列挙すると0件しか返さない候補が溜まるので、カスケード削除ではなく列挙側で落とす。判定は最新版アドレス表で行い、表に載らない対象＝プラグイン・git などのタグは落とさない。「タグ名が実在するか」の検証には対象の生死を問わない `GetAllTagNamesIncludingDeletedTargets` が別にある。実装は `gkill_repositories.go`、経緯は `documents/adr/0112-tag-vocabulary-drops-dead-targets.md`） |
| `/api/get_all_rep_names` | 全リポジトリ名一覧取得 |
| `/api/get_tags_by_id` | 対象KyouのIDに紐づくタグ一覧取得 |
| `/api/get_tag_histories_by_tag_id` | タグIDの履歴取得（Append-Only全バージョン） |
| `/api/get_texts_by_id` | 対象KyouのIDに紐づくテキスト一覧取得 |
| `/api/get_text_histories_by_text_id` | テキストIDの履歴取得 |
| `/api/get_gkill_notifications_by_id` | 対象KyouのIDに紐づく通知一覧取得 |
| `/api/get_gkill_notification_histories_by_notification_id` | 通知IDの履歴取得 |

## タスク管理（1件）

| パス | 説明 |
|---|---|
| `/api/get_mi_board_list` | Miタスクボード名一覧取得 |

## 設定管理（7件）

| パス | 説明 |
|---|---|
| `/api/get_application_config` | アプリケーション設定取得（KFTLテンプレート含む） |
| `/api/update_application_config` | アプリケーション設定更新 |
| `/api/get_server_configs` | サーバー設定取得（管理者のみ）。応答に含まれる Account から**パスワードハッシュは除かれる**（`Account.PasswordHash` が `json:"-"` のため型レベルで載らない）。`password_reset_token` は管理画面がリセットリンクの生成に使うので残る |
| `/api/update_server_configs` | サーバー設定更新 |
| `/api/get_repositories` | ユーザーのリポジトリ一覧取得 |
| `/api/update_user_reps` | リポジトリパス更新 |
| `/api/reload_repositories` | リポジトリ再読み込み |

## ファイル操作（6件）

| パス | 説明 |
|---|---|
| `/api/upload_files` | ファイルアップロード |
| `/api/upload_gpslog_files` | GPSログファイルアップロード |
| `/api/open_directory` | ディレクトリを開く（OS コマンド実行） |
| `/api/open_file` | ファイルを開く（OS コマンド実行） |
| `/api/browse_zip_contents` | ZIPファイル内容閲覧。IDFKyouのZIPファイルを `$HOME/gkill/caches/zip_cache/{user_id}/{rep_name}/{sha1}/` に展開し、ZipEntry リスト（パス・サイズ・種別フラグ `is_image`/`is_text`/`is_video`/`is_audio`/`is_pdf`・配信URL）を返却する。種別フラグはクライアントの開き方（プレビュー・再生・新タブ・ダウンロード）の分岐に使う。セッション認証必須。パストラバーサル防止、Shift_JISファイル名デコード、アトミック展開に対応 |
| `/api/get_idf_kyou_by_relative_path` | IDFKyou相対パス解決。基準IDFKyou（`target_id`）のファイルからの相対パス（`relative_path`）を同一Rep内で解決し、対象ファイルのIDFKyou IDを返却する（Markdown内相対リンクのKyouDialog表示用）。見つからない場合は `kyou_id` 空文字。セッション認証必須。パストラバーサル防止対応 |

## KFTL（2件）

| パス | 説明 |
|---|---|
| `/api/parse_kftl_text` | KFTLテキストの解析だけ。書き間違いを `invalid_lines`（行番号つき）で、付くタグを `tags`（記録ごとの組は `tag_groups`。保存成功後にタグ履歴へ積む単位）、板名を `mi_board_names` で返す。何も書かない（`wrapAuth`）。Web のメモ帳のピンク表示と未知タグ・板名の確認が使う |
| `/api/submit_kftl_text` | KFTLテキスト送信・パース・保存。応答の `created[]` に確定した記録が載る（失敗時は何も残らず空）。入力ミスは行ごとの `ERR000416`（HTTP 400）、サーバ障害は `ERR000351`（500）で返る。詳細は上の代表例と `documents/adr/0502-kftl-errors-are-per-line.md` |

## トランザクション（2件）

| パス | 説明 |
|---|---|
| `/api/commit_tx` | トランザクションコミット（一時リポジトリ → 本リポジトリに反映）。書き込み rep のファイルを ATTACH した1接続の SQLite トランザクションで全種別を追記し、失敗したら `ERR000419` で何も書かない。成功時は `committed[]`（`{id, data_type, updated}`）に全件が載り、一時リポジトリの行は消える（[ADR-0219](../adr/0219-commit-tx-is-one-sqlite-transaction.md)） |
| `/api/discard_tx` | トランザクション破棄（一時リポジトリを破棄）。commit が失敗したときの後始末 |

## 共有（5件）

| パス | 説明 |
|---|---|
| `/api/get_share_kyou_list_infos` | 共有設定一覧取得 |
| `/api/add_share_kyou_list_info` | 共有設定追加 |
| `/api/update_share_kyou_list_info` | 共有設定更新 |
| `/api/delete_share_kyou_list_infos` | 共有設定削除 |
| `/api/get_shared_kyous` | 共有レコード取得（認証不要） |

## 出力（1件）

| パス | 説明 |
|---|---|
| `/api/export_kyou_html` | いまの検索結果（`screen: "rykv"` または `"mi"`）を単一 HTML（または HTML ＋ 同名フォルダ）へ焼き込んで返す。記録の収集は共有（`get_shared_kyous`）と同じ1実装を通り、焼き込む設定は API キーを空へ潰し、チェックされていないタグ名・記録保管場所名（`mi` のときは出力対象外の板名 `mi_board_struct` も）を刈り取ってから載せる。ファイルそのものは body で返さず JSON に載せる（[ADR-0712](../adr/0712-export-delivery-is-base64-json.md)）。列に出ていないリポストは焼き込まない（型別データを列の記録の ID で絞る。[ADR-0422](../adr/0422-exported-html-keeps-only-what-was-chosen.md)）。予算に収まらないメディア・読めなかったファイル・プラグインの本文を落としたときは `partial: true` にし、何を落としたかを `messages` に warning の `MSG000096` で成功の `MSG000095` と並べて返す（焼き込みには入れない）。ガワ（出力テンプレート）が埋め込まれていないときだけ `ERR000455` で落ちる。エラーは `ERR000452`〜`ERR000456` |

## 通知・プッシュ（2件）

| パス | 説明 |
|---|---|
| `/api/get_gkill_notification_public_key` | VAPID公開鍵取得（Web Push用） |
| `/api/register_gkill_notification` | プッシュ通知登録 |

## GPS（1件）

| パス | 説明 |
|---|---|
| `/api/get_gps_log` | GPSログ取得（日付範囲指定） |

## 意味検索（8件）

初めの5件は CLI の `generate_semantic_cache` だけが使う。ベクトルの計算は CLI の側で行い、サーバは渡すことと保存することだけをする（[ADR-0118](../adr/0118-semantic-search-runs-in-process.md)）。意味検索を使わない設定のサーバでは、この5件は 409（ERR000476。[ADR-0122](../adr/0122-semantic-search-can-be-turned-off.md)）。

| パス | 説明 |
|---|---|
| `/api/get_semantic_pending_texts` | まだベクトルの無い文を、新しい記録のものから返す（1回に既定 2000 件・最大 5000 件。コード由来。`total_count` は全部の数）。`query` を渡すと、その検索条件に一致する記録の文だけ。`model_version` がサーバのモデルの版と違う・サーバにモデルが無いときは 409（ERR000472）。`query` 無しで `remove_unused` を立てると、使われなくなって 30 日過ぎたベクトルを先に消す。`model_version` に `画像用のモデルの版 + "+text1"` を渡すと、画像を文の概念へ入れるために要る、概念ごとの代表の文だけを返す（`query` は使わない。[ADR-0124](../adr/0124-concept-clusters.md)） |
| `/api/add_semantic_vectors` | 計算したベクトルを保存する（`key` は上の応答のもの、`vector` は float32 のリトルエンディアンを base64 にしたもの）。版が違えば 409（ERR000472）、長さや値がおかしければ 400（ERR000469）で、1件も保存しない |
| `/api/get_semantic_pending_files` | 中身を調べていない（または変わった）ファイルを、新しい記録のものから返す。`kind` は `document` / `image` / `audio`。ファイルの場所（`path`）は、この PC からの要求にだけ付ける |
| `/api/add_semantic_files` | 調べた結果（場所ごとの部分と抜粋、読めなかった理由）を保存する。部分のベクトルは `/api/add_semantic_vectors` で別に送る |
| `/api/build_semantic_clusters` | 概念の分類を作る。前に作ってからあまり変わっていなければ作り直さない（`force` で必ず作る） |
| `/api/get_semantic_status` | 入っているモデル・作った数・残り・分類の状態・データの大きさ。最後に数えた値を返し、記録を全部は調べない |
| `/api/get_semantic_clusters` | 概念の木（文と画像で1本）。件数・特徴的な語・例・期間は、`query` に合う記録だけから作る。`parent_id`・`cluster_ids`・`flat`・`depth` で範囲を、`detail` で語や例を付けるかを、`sort` で並びを選ぶ（[ADR-0124](../adr/0124-concept-clusters.md)） |
| `/api/rename_semantic_cluster` | 概念に名前を付ける（30字まで。`name` が空なら外して、自動の名前に戻す）。名前は意味検索のキャッシュに置き、記録やタグは変えない。今の分類に無い ID は 404（ERR000481） |
| `/api/get_related_kyous` | 1つの記録の周辺。意味の近い記録・属する概念・前後の時間・同じタグ・近い場所・参照を、根拠ごとに分けて返す |

## MCP連携（2件 + MCPツール16個）

| パス | 説明 |
|---|---|
| `/api/get_kyous_mcp` | MCP経由でのKyouデータ取得（IDFペイロードに`rep_name`/`is_image`等含む）。リクエストの `create_apps` / `update_apps` は「どのアプリが書いたか / 最後に更新したか」の許可リスト（`gkill_kftl` / `gkill_wear` / `gkill_mcp_readwrite` / `urlog_bookmarklet` など。null=フィルタ未使用、非nullの空配列=0件）。応答の各 `kyous[]` には `create_app` / `update_app` が常時載り、絞り込みの結果を応答から検証できる。並び順は `query.sort_type`。省略時以外の並びの `cursor` は、条件が違う検索に渡すと `ERR000475`（400）。`query.semantic_text` があるときは、ほかの絞り込みを済ませた後に意味検索を行い、記録ごとに `semantic_score` / `semantic_rank` / `semantic_matched_field` / `semantic_matched_text`、応答全体に `semantic_search`（状態・モデル・比べた数・未作成の数・実際に使った条件）を付ける（[ADR-0120](../adr/0120-semantic-search-threshold-and-visibility.md)） |
| `/api/get_rep_infos_mcp` | rep名・rep種別・canonical_rep_types・プラグイン一覧の取得。`rep_infos[].indexed_at` はその rep の索引の最終更新時刻（RFC3339。索引を持つ rep のみ＝現状は IDF）で、**索引が止まっていることを検知できる**（rep に置いただけのファイルは update_cache を通すまで検索に出ず、警告も出ないため）。`attached_data_reps[]`（`{rep_name, data_kind}`。data_kind は tag / text / notification / gpslog）はタグ・テキスト・通知・GPSログの書き込み先 rep の一覧で、「add_tag / add_text がどこへ書かれるか」を書く前に知るためのもの。**`rep_infos` と混ぜてはいけない別リスト** —— `query.reps` へ渡すと Kyou の `rep_name` と一致せず静かに0件になる |

MCPサーバは16個のReadツールを提供する。内訳は固有の15（`gkill_status`, `gkill_get_mcp_help`, `gkill_get_kyous`, `gkill_get_mi_board_list`, `gkill_get_all_tag_names`, `gkill_get_all_rep_names`, `gkill_get_gps_log`, `gkill_get_application_config`, `gkill_get_rep_infos`, `gkill_get_idf_file`, `gkill_get_kyou_history`, `gkill_get_skill_list`, `gkill_get_skill`）と、3サーバ共通のプラグインツール1つ（`gkill_get_plugin_list`。`src/server/gkill/mcp/plugin_tools.go` の `PLUGIN_TOOLS` を各サーバの `TOOLS` 配列に展開している）。`gkill_get_idf_file` はバックエンドの `/files/{repName}/{filePath}` エンドポイントをプロキシしてIDFファイルの実データを返す。`gkill_get_kyou_history` は型別の `/api/get_*`（`/api/get_kmemo` 等）が返す histories をそのまま返す ―― 削除済みの版も含むので、`gkill_get_kyous` からは見えなくなった記録を読み返す唯一の経路になる。`gkill_status` はバックエンドを叩かずに答えられる部分（サーバ種別・ツール一覧の世代 `schema_revision`・起動時刻）と、`/api/get_application_config` から取る接続先アカウントとビルド情報を返す（届かないときは `gkill_reachable:false`）。スキルの2本（と write / readwrite の `gkill_add_skill` / `gkill_update_skill`）は `/api/get_skill_list`・`/api/get_skill`・`/api/write_skill_file` を呼ぶ（ADR-0634。削除ツールは実装だけで公開していない）。

## TLS・セキュリティ（1件）

| パス | 説明 |
|---|---|
| `/api/generate_tls_file` | TLS証明書ファイル生成 |

## その他（3件）

| パス | 説明 |
|---|---|
| `/api/urlog_bookmarklet` | URLogブックマークレット用エンドポイント。ブラウザのブックマークレットから現在のページのURL・タイトルをURLogとして直接追加する。ログイン時にブックマークレット専用セッション（`ApplicationName="urlog_bookmarklet"`）が自動作成され、通常のセッションとは分離される |
| `/api/urlog_bookmarklet_page` | URLogブックマークレット導入ページ配信（GET）。ブックマークレット登録用のHTMLページを返す |
| `/api/update_cache` | キャッシュ更新トリガー。**管理者セッション必須**（`wrapAuth` + `IsAdmin`）。`session_id` と `user_ids` を受け取り、指定ユーザーのインメモリキャッシュを再構築する。CLI `gkill_server update_cache ユーザーID...` は対象ユーザーIDの文字列配列を受け取り、**認証情報の指定は不要**（ローカルの `configs/account.db` から有効な管理者アカウントを自動選択し、その名義で有効期限5分のログインセッションを `configs/account_state.db` へ直接発行して呼び出し、完了後に削除する。パスワードはArgon2idで保存されており DB から復元できないため `/api/login` は経由しない） |

## プラグイン（4件）

| パス | 説明 |
|---|---|
| `/api/get_plugin_list` | インストール済みプラグイン一覧取得（manifest 情報に加え、稼働状態 `is_alive` / `process_running`、直近エラー `last_error`、型別索引の統計 `typed_index`、GPS 索引 `gps_index`）。管理者は `target_user_id` で他アカウントの一覧も取得可（ADR-0714） |
| `/api/get_plugin_content_html` | プラグイン Kyou のコンテンツ HTML 取得 |
| `/api/get_plugin_config_html` | プラグイン設定画面 HTML 取得（**管理者専用**。`target_user_id` を指定して対象アカウントのプラグイン設定画面を取得。ADR-0714） |
| `/api/post_plugin_config` | プラグイン設定フォームのデータ保存（**管理者専用**。`target_user_id` を指定して対象アカウントの設定を保存。ADR-0714） |

### get_plugin_list 詳細

| 項目 | 内容 |
|---|---|
| リクエスト型 | `GetPluginListRequest` |
| 主要フィールド | `session_id`, `locale_name`, `target_user_id`（任意。管理者のみ他アカウント指定可、一般ユーザが指定すると管理者権限不足で拒否） |
| レスポンス型 | `GetPluginListResponse` |
| レスポンスフィールド | `plugins: Array<PluginInfo>`（`name`, `version`, `description`, `data_type`, `rep_name`, `rep_names`, `emits_kyou`, `provides`, `is_alive`, `process_running`, `last_error`, `typed_index`, `gps_index`） |
| 備考 | MCP の `gkill_get_plugin_list` に加え、Web UI のプラグイン一覧管理（`manage-plugin-list-dialog.vue`）および読み取り専用ガード（`use-plugin-rep-names.ts`）がこのエンドポイントを使う |
| 備考 | `is_alive` は「プロセスが起動できて ping に応答したか」。**判定は必要ならプロセスを起動する**。データが取り込めているかは表さない。現に起動済みかを副作用なしで見るのは `process_running` |
| 備考 | `last_error` はプラグイン stderr の末尾（直近約4KB。何も出ていなければ省略）。**索引構築の失敗はここには出ない**（タイムアウトやJSON不正は gkill 側で起きるため）—— そちらは `typed_index.last_build_error` を見る |
| 備考 | `last_error` と `typed_index.last_build_error` は、返す直前に `message.RedactEnvironmentSpecific` を通してホームのユーザー名・メールアドレスをプレースホルダへ置き換える（プラグインは診断のために実パスを書いてよい前提で、伏せるのは gkill 側の責務。パスの形は残るので LocalSystem 起動でホームが化ける事故は診断できる）。MCP はこの2つを**中身ごと返さず** `has_last_error` / `has_last_build_error` だけを返す（[ADR-0707](../adr/0707-redact-environment-specific-strings.md)） |
| 備考 | `typed_index` は provides を宣言した Kyou 提供プラグインの索引統計（宣言が無い・または `gpslog` のみなら省略）。`ok` / `state`（`never_built` / `failed` / `ok`。未構築と構築失敗を区別する）/ `last_build_error` / `last_attempt_at`（直近に構築を試みた時刻。バックオフ中はエラーすら出ないため要る）/ `record_count` / `oldest` / `newest`（related_time の範囲。0件なら省略）/ `truncated`（true なら `record_count` は実数より小さい）/ `built_at`（この統計の鮮度）。GPS の取り込み統計は別枠の `gps_index` |

### get_plugin_content_html 詳細

| 項目 | 内容 |
|---|---|
| リクエスト型 | `GetPluginContentHTMLRequest` |
| 主要フィールド | `session_id`, `rep_name`, `kyou_id` |
| レスポンス型 | `GetPluginContentHTMLResponse` |
| レスポンスフィールド | `html` — iframe srcdoc に直接セット |
| PWAキャッシュキー | `/cache/api/plugin_content_html/{kyou_id}` |
| 備考 | キャッシュ識別子に `kyou_id` を使用（他エンドポイントの `id` / `target_id` とは命名が異なる）。MCPも `gkill_get_kyous` に `include_plugin_content:true` が渡されたときにこのエンドポイントを叩き、既定でHTMLをプレーンテキストに変換して各プラグインペイロードの `content_text` に埋め込む |

### get_plugin_config_html / post_plugin_config 詳細

| 項目 | 内容 |
|---|---|
| リクエスト型 | `GetPluginConfigHTMLRequest` / `PostPluginConfigRequest` |
| 主要フィールド | `session_id`, `locale_name`, `target_user_id`（対象アカウントID、省略時は自分）, `rep_name`（+ `post_plugin_config` は `form_data: Record<string, string>`） |
| レスポンス型 | `GetPluginConfigHTMLResponse` / `PostPluginConfigResponse` |
| 権限 | **管理者専用**（`IsAdmin` チェック。一般ユーザは 403 `AccountNotHasAdminError`）。Web UI では「アカウント管理」→「プラグイン設定」（`manage-plugin-list-dialog.vue` → `plugin-config-dialog.vue`）から呼び出す（ADR-0714） |
| 備考 | `plugin-config-dialog.vue` の iframe srcdoc 内フォームの送信データを受け取り、プラグインプロセスの `post_config` コマンドへ転送する |

## スキル（6件）

利用者が AI 向けに書く手順書（`$GKILL_HOME/skills/<user_id>/<name>/` の `SKILL.md` と付属ファイル）。
ファイルを読み書きするのは gkill_server だけで、MCP と設定画面はこの API を使う（[ADR-0634](../adr/0634-per-user-skills-for-mcp.md)）。
保存量の上限は無く、履歴も持たない。

| パス | 説明 |
|---|---|
| `/api/get_skill_list` | スキル一覧（`name` / `description` / `updated_time` / `file_count` / `invalid_reason`）。SKILL.md が無い・frontmatter が壊れているスキルも理由つきで返す。`include_manifest:true` なら各スキルの `frontmatter`（全項目）と `files[]`（`digest` つき）も載せる（MCP の Skills 拡張用。ADR-0640） |
| `/api/get_skill` | `path` を省くと SKILL.md の全文とファイル一覧（`path` / `size` / `is_text` / `revision` / `updated_time`）、指定するとそのファイル（テキストは `content`、バイナリは `content_base64`。`max_bytes` を超えたら `content_omitted`）。`include_manifest:true` なら `frontmatter` と各ファイルの `digest` も載せる |
| `/api/download_skill` | スキルを zip にして `zip_base64` で返す（スキル名のフォルダ1段で包む。そのまま上げ直せる） |
| `/api/upload_skill` | zip でスキルを丸ごと置き換える（新規なら作る）。`SKILL.md` 単体（md）も受け、既存のスキルなら `SKILL.md` だけを差し替えて付属ファイルを残す。`dry_run:true` は書かずに追加・削除・変更・無視されるファイルだけを返す（画面の確認の1段目）。`wrapNoAuth` + アップロード用の本文上限で、ハンドラ内でセッションを検証する |
| `/api/write_skill_file` | スキル内の1ファイル（テキスト）を書く。`revision` を省くと新規作成だけ、渡すと一致したときだけ上書き（食い違いは 409）。MCP 専用（画面からは呼ばない） |
| `/api/delete_skill` | `path` を省くとスキルを丸ごと削除（画面）、指定するとそのファイルだけ（`revision` を渡せば一致したときだけ。SKILL.md 単独は不可） |

### スキル API の詳細

| 項目 | 内容 |
|---|---|
| 認証 | `get_skill_list` / `get_skill` / `download_skill` / `write_skill_file` / `delete_skill` は `wrapAuth`（ファイルなので repositories は要らない。本文上限は認証付き経路の 32MB）。`upload_skill` だけ `wrapNoAuth` + `bodyUpload`（1GB・読み取り30分。`upload_files` と同じ枠）で、ハンドラ内で `getAccountFromSessionID` を呼ぶ |
| 対象 | 常にログイン中の利用者自身の `$GKILL_HOME/skills/<user_id>/` 配下。利用者IDはセッションから決まり、リクエストで他の利用者を指名する項目は無い |
| リクエスト型 | `GetSkillListRequest`（`session_id`, `locale_name`, `include_manifest`）/ `GetSkillRequest`（+ `name`, `path`, `max_bytes`）/ `DownloadSkillRequest`（+ `name`）/ `UploadSkillRequest`（+ `zip_base64`（data URI の接頭辞付きでもよい）, `dry_run`）/ `WriteSkillFileRequest`（+ `name`, `path`, `content`, `revision`）/ `DeleteSkillRequest`（+ `name`, `path`, `revision`）。「+」は共通の2項目（`session_id`, `locale_name`）に足す項目。`include_manifest` を持つのは `GetSkillListRequest` と `GetSkillRequest` だけ。`zip_base64` には md も入る（名前は互換のため据え置き） |
| レスポンス型 | `GetSkillListResponse`（`skills[]: SkillInfo`）/ `GetSkillResponse`（`path` 省略時は `skill: SkillDetail`、指定時は `file: SkillFileContent`）/ `DownloadSkillResponse`（`file_name`, `zip_base64`）/ `UploadSkillResponse`（`plan: SkillReplacePlan` = `name`, `is_new`, `added[]`, `removed[]`, `changed[]`, `ignored[]`, `manifest_only`、`applied`（`dry_run` なら false））/ `WriteSkillFileResponse`（`path`, `revision`）/ `DeleteSkillResponse`（messages / errors のみ） |
| `revision` | ファイル中身の SHA-256 の hex 先頭16桁。`get_skill` の `skill.revision`（SKILL.md）・`files[].revision`・`file.revision` で受け取り、`write_skill_file` / `delete_skill` の楽観ロックに渡す |
| `is_text` | 拡張子ではなく中身（UTF-8 で NUL を含まない）で判定。`get_skill` はテキストを `content`、バイナリを `content_base64` に入れ、`max_bytes` を超えたらどちらも空で `content_omitted: true` |
| 400 | `ERR000424`〜`ERR000429`（リクエスト JSON の不正。list / get / download / upload / write / delete の順）、`ERR000432`（スキル名が不正）、`ERR000433`（パスが不正。区切りは `/`、各要素は英数字で始まり `.` `_` `-` のみ、スキル外へ出る・既存ファイルと大文字小文字だけ違う等）、`ERR000434`（SKILL.md の frontmatter が不正。`name` がスキル名と不一致・`description` が空）、`ERR000435`（zip が不正・zip でもテキストでもない）、`ERR000438`（SKILL.md を単独で削除しようとした） |
| 404 | `ERR000430`（スキルが無い）、`ERR000431`（ファイルが無い） |
| 409 | `ERR000436`（`revision` を省いた新規作成だが既にある）、`ERR000437`（`revision` が今の中身と食い違う。文言に今の `revision` を添える） |
| 500 | `ERR000439`〜`ERR000444`（ディスクの失敗など。list / get / download / upload / write / delete の順。補足文は添えない） |
| 備考 | 4xx の文言には `dao/skills` の補足（どのパスが悪いか・今の revision 等）が括弧で付く。写像は `skill_errors.go` の `skillStoreGkillError` に一元化されている |
| 備考 | `upload_skill` の置き換えは一時ディレクトリへ展開してから入れ替えるので、途中で失敗しても既存のスキルは元のまま残る。スキル名は SKILL.md の frontmatter の `name` で決まる。zip はルート直下の SKILL.md（綴りの大文字小文字は問わない）を使い、無ければフォルダ1段を剥がして探し、それでも無ければ直下の md のうち frontmatter が正しいものがちょうど1つのときだけそれを SKILL.md とみなす。別の書き手の変更を上書きする衝突は検出しない（利用者単位で管理しているため） |
| 備考 | MCP の `gkill_get_skill_list` / `gkill_get_skill` は `get_skill_list` / `get_skill` を、write / readwrite の `gkill_add_skill` / `gkill_update_skill` は `write_skill_file` を呼ぶ。削除ツールは実装だけで公開していない（`src/server/gkill/mcp/skill_delete_tool.go`。履歴を持たず戻せないため） |

---

## 非APIルート

`serve.go` に登録される API 以外のルートは21件（`PathPrefix` 20 + `Path` 1）。

| パス | メソッド | 説明 |
|---|---|---|
| `/files/*` | GET | アップロードファイル配信。**cookie**（`gkill_session_id`）で認証する |
| `/zip_cache/*` | GET | ZIP展開済みファイル配信。`/api/browse_zip_contents` で展開されたファイルを配信する。ルータ上は `wrapNoAuth` で、認証はハンドラ内の cookie で行う。**配信の起点はセッションから引いた利用者のディレクトリ `$HOME/gkill/caches/zip_cache/{user_id}/` に固定**され、利用者IDはURLに現れないため他人のディレクトリを指名できない。rep名は利用者間で重複しうるので、rep名の照合ではなくディレクトリの分離で担保している |
| `/serviceWorker.js` | GET | PWA Service Worker 配信 |
| `/resources/manual/*` | GET | HTMLマニュアル配信（7言語）。`filterLocalOnly` によるアクセス制御付き |
| `/` | GET | Vue SPA（embed された index.html）。`router.Path("/")` として個別登録 |
| `/rykv` `/kftl` `/mi` `/mkfl` `/kyou` `/dashboard` `/rudbeckia` `/saihate` `/playing` | GET | 同一SPAを配信（各パスが `PathPrefix` として個別登録される） |
| `/shared_page` `/shared_mi` `/shared_rykv` | GET | 共有ページ用SPA。認証不要 |
| `/set_new_password` `/register_first_account`（+旧 `/regist_first_account`） | GET | SPA。**この2つだけ `ifRedirectResetAdminAccountIsNotFound` を通らない**（`serve.go:262-276`）。管理者アカウント未設定時のリダイレクト先そのものなので、リダイレクト判定を通すとループするため |
| （上記以外） | GET | catch-all の `PathPrefix("/")` が同一SPAを配信 |

> `/shared_rykv` はサーバ側では配信されるが、`src/client/router/index.ts`（13ルート）に
> 対応するルート定義が無い。

---

## 補足

- **合計:** `/api/` エンドポイント 110件（109 POST + 1 GET）+ 非APIルート 21件（PathPrefix 20 + Path 1）
- **ルート表（正本）:** `src/server/gkill/api/gkill_server_api/gkill_server_api_address.go` の `apiRoutes()`。パス・HTTPメソッド・認証区分・無認証ボディ上限・ハンドラを1行1ルートで持ち、本番（`serve.go`）とテストハーネスがそのまま登録する。表に載っている = 実行時に応答する（「定義はあるが未登録」は構造的に起きない。[ADR-0709](../adr/0709-api-route-table-single-source.md)）
- **ハンドラ実装:** `src/server/gkill/api/gkill_server_api/handle_*.go`（1ハンドラ1ファイル）
- **リクエスト/レスポンス型:** `src/server/gkill/api/req_res/` 配下に各エンドポイント対応の構造体（228ファイル）
- **ビジネスロジック:** `src/server/gkill/usecase/` 配下にHTTP非依存のユースケース関数（19ファイル）
- かつて `get_kftl_template` と `get_gkill_info` はアドレス定義だけがあり（ハンドラ未登録で実行時404）、Web クライアントにも同じ残骸が揃っていた。2026-09-14 にルート表を正本化した際に削除した。Web クライアント（`gkill-api.ts`）の `xxx_address` / `xxx_method` は `gkill-api.test.ts` が表と突き合わせる
