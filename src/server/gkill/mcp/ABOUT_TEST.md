# mcp テスト仕様

## 概要

MCP (Model Context Protocol) サーバのテスト。1222テスト（51ファイル）で3種のMCPサーバ（Read専用・Write専用・Read/Write統合）の入力バリデーション、データ正規化、定数定義、ツールハンドラ（Read サーバ 14 + プラグイン1 = 15ツール、Write サーバ 40（書き込み31 + Read便利9）+ プラグイン1 = 41ツール、統合サーバ 45 + プラグイン1 = 46ツール。プラグインツールは3サーバ共通）、APIクライアント、サーバライフサイクル、OAuth 2.1認証（RFC 9728/8707/7591対応）、ファイルリンク配信、プラグイン本文の get_kyous へのインライン埋め込みとHTML→テキスト変換、ログ、設定ファイル、旧 Node 実装とのゴールデン一致をカバーする（テスト数は `t.Run` のサブテスト宣言の静的計数）。

2026-09-20 に Node.js 実装（旧 `src/mcp`、vitest 28 ファイル）を Go へ移した。旧テストの `describe` → `TestXxx`、`test` → `t.Run("<原文のタイトル>")` で 1:1 に対応し、タイトルの一覧を比べて、移植漏れが 0 件であることを確認してある（意図した例外は [ADR-0631](../../../../documents/adr/0631-mcp-lives-in-gkill-server.md)）。

## テストフレームワーク

Go `testing` パッケージ（gkill 本体との通信は `mockClient`（`mock_client_test.go`）とモックの gkill（`internal/fakegkill`）で代替。実行中の gkill_server は不要）

## テストファイル一覧

### 共通・Read専用サーバ

| ファイル | テスト内容 |
|---------|-----------|
| `validation_test.go` | MCP ツール入力のバリデーション |
| `normalization_test.go` | クエリデータの正規化処理。`count_only` / `group_by` と `cursor` の併用、および `count_only` と `group_by` の併用をMCP層で弾くこと（GPS と同じ文言であることも含む）、`gkill_get_rep_infos` の `data_kinds` 絞り込みと行絞り込み（`writable_only` / `rep_types` / `rep_names` / `contains`。古スキーマ経由の文字列復元も）、古スキーマ救済表 `StaleSchemaArgKindsByTool` の全エントリを表駆動で回す検出網羅 |
| `constants_test.go` | 定数定義の検証 |
| `tool_handlers_test.go` | Read 14ツール分のハンドラ実行ロジック（`read_tools.go` のツール名一覧・エンドポイント対応表・summarize）。`gkill_get_kyous` の Description が `partial=false` と独立に `warnings` を確認し、読み込めない保管場所を `query.reps` へ指定し直さないようAIへ伝えることも固定する |
| `read_handlers_test.go` | 読み取りツールの振り分け処理の本体 `read_handlers.go`（get_kyous v2 パラメータの転送と応答をそのまま返すこと、トップレベル `plugins[]` の条件付きコピー、application_config の fields による項目の絞り込み + UI状態キー strip、GPS の MCP 側ページング（複合カーソル・count_only・日別バケット・count_only×group_by の拒否）、rep_infos の行絞り込み、idf_file の `/files/` クエリ組み立て・thumb エコー・サイズ上限超過の案内） |
| `client_test.go` | GkillClient（httptest のスタブ、ログイン・認証リトライ等） |
| `server_test.go` | Server のセットアップとトランスポート管理、セッションオーバーライド、プラグインツール振り分け、IDF base64 の text/structuredContent 分離と `image_content_attached`、`warnings` / `partial` の1行要約への昇格 |
| `access_log_test.go` | Logger（レベルフィルタリング・JSON形式・source。未知レベルは拒否・nil Logger は無害） |
| `pkce_test.go` | PKCE (S256/plain) のコード検証、バリデーション |
| `oauth_store_test.go` | OAuthストア（認可コード、アクセストークン、リフレッシュトークン、クライアント登録、TTL期限切れ、定期クリーンアップ、JSONファイルへの保存。旧 Node 実装が書いた状態ファイルをそのまま読めること。登録の上限と、登録から10分以内のものは満杯でも消さないこと。ADR-0717） |
| `oauth_register_limit_test.go` | 動的クライアント登録の回数制限（接続元ごと・全体・時間が過ぎれば戻る・全体の上限が登録の表より小さい）、接続元の数え方（ループバックからの要求だけ `X-Forwarded-For` の最後の値で分ける）、超えたときの 429 と `Retry-After`、待受がループバックのとき警告が出ないこと（ADR-0717） |
| `oauth_server_test.go` | OAuth 2.1サーバ（メタデータ、認可フロー、トークン交換、PKCE検証、リフレッシュトークンローテーション、動的クライアント登録、E2Eフロー）。scope の1値強制、同意画面の3 scope 表示と DCR 由来 `client_name` の HTML エスケープ、redirect_uri の scheme 制限（`javascript:` などを登録でも認可でも拒み、http / https とカスタム scheme は通す。`https:example.com` のようにホストの読めない http / https は拒否する） |
| `file_link_test.go` | FileLinkStore（HTTPモード用の期限付きファイルリンクトークンの発行・解決・失効、`GET /files/{token}` 配信） |
| `forwarded_for_test.go` | OAuth のログインを gkill へ中継するときだけ `X-Forwarded-For` を付けること（2テスト。ADR-0715）。`GkillClient.Post` が ctx に載った中継元をヘッダへコピーすること、実際のポートの `/oauth/authorize` への POST が外部の接続元を載せた ctx で利用者認証を呼ぶこと。付かないと、外へ開いたログイン画面から来た資格情報が gkill から同じ PC の要求に見えうる |
| `upload_session_header_test.go` | アップロードの3経路にだけ、本文の `session_id` をヘッダ `X-Gkill-Session-ID` にも載せること（1テスト。ADR-0722）。載せないと 32MB を超えるアップロードが gkill に断られる |
| `http_transport_test.go` | HttpTransport の `/mcp` 経路の統合・回帰（実ポートで OAuth→Bearer→tools を通す。Bearer 401、並行リクエストの user/session 分離、公開ファイル配信の nosniff / CSP sandbox、ボディ上限 413・明示タイムアウト・アクセスログのクエリ除去、scope 境界と `token_scope_rejected` のログ、ハンドラが panic しても -32603 を返して中身は応答に出さずログへ残し、次の要求は通ること） |
| `caller_session_test.go` | トークンにひも付く gkill のセッションが切れたら、3サーバの `/mcp` が 401 `invalid_token` を返し、同じセッションのアクセストークンと更新トークンを破棄すること（更新は `invalid_grant`、別のセッションのトークンは残る）。`CallApi` / `FetchFile` が呼び出し側のセッションのときだけ、その記録を付けること（ADR-0639） |
| `readme_examples_test.go` | README の ```json 例を実際の正規化処理（`NormalizeKyouArgs`）へ通し、README と実装が一致することを確かめる |
| `status_tool_test.go` | ツール一覧の世代 `schema_revision`（`status_tool.go`）の計算と `gkill_status` への埋め込み |
| `help_topics_test.go` | `gkill_get_mcp_help`（`help_topics.go`）: 全 topic に本文があること、本文に出てくるツール名が実在すること、3サーバすべてに載ること、未知の topic の拒否 |
| `skill_handlers_test.go` | スキルの4ツール（`skill_handlers.go`。ADR-0634）: gkill の `/api/get_skill_list` / `/api/get_skill` / `/api/write_skill_file` へ送る要求の形（`path` 指定時だけ `max_bytes`、add は `revision` を送らない、SKILL.md の frontmatter は JSON 文字列で書く、`body` / `content` は trim しない、add の `description` は trim して空なら gkill へ送らずに拒否する）、画像は `gkill_get_idf_file` と同じ image ブロックで届きテキスト表現に base64 を載せないこと、PDF 等の非画像バイナリは image ブロックを作らず `structuredContent` の `file_content_base64` を残すこと、`mime_type` / `is_image` の拡張子表（大小無視・`.pdf`・未知は `application/octet-stream`）、上限超過で中身を省いたときの `warnings`、一覧が空のときの要約、409（revision の食い違い）がそのまま AI へ返ること、read サーバでは書けないこと、削除ツール `gkill_delete_skill` がどのサーバの一覧にも載らず呼んでも `Unknown tool` になること、`gkill_status` の `skills[]` と取得失敗時の `skills_error` |
| `semantic_tools_test.go` | 関わりのある記録のツール（`semantic_tools.go`。ADR-0127）: gkill へ送る要求の形・引数の範囲・応答から空の欄を除くこと、意味検索と `include_plugin_content` を同時に使ったときの続きのページ |
| `modern_protocol_test.go` | 新しいバージョン（2026-07-28）の入口（`modern_protocol.go`。ADR-0640）: バージョンの判定（`initialize` は何が付いていても旧バージョン、`_meta` に progressToken だけなら旧バージョン）、`tools/list` と `tools/call` が旧バージョンと同じ中身を返すこと、`server/discover` の宣言、メッセージの形式・ヘッダ・バージョンの誤りのエラー番号と HTTP ステータス、実ポートの `/mcp` で新旧が同じサーバで動くこと、切れた gkill のセッションの 401、並行要求で利用者が混ざらないこと |
| `skill_resources_test.go` | Skills 拡張（`skill_resources.go`。ADR-0640）: `skills/list` / `skills/get` / `resources/list` / `resources/read` の形と gkill へ送る要求、配らないスキルとその理由のログ、「配っていない」（`-32602`）と「gkill の障害」（`-32603`）の区別、上限で中身が省かれたファイルを空として返さないこと、mimeType の固定表 |
| `schema_contract_test.go` | 「tools/list どおりに呼ぶと失敗しない」という仕様: スキーマのキー集合 = 正規化処理が受け付けるキーの集合 − 廃止済み、全ツールをスキーマの全プロパティ指定で呼んで未定義のキーで拒否されないこと、3サーバの同名ツールが同じ JSON、`initialize` の version・説明文に埋め込んだ値・応答の `schema_revision` の一致 |
| `tool_schema_budget_test.go` | tools/list のバイト量が上限のファイル `tool_schema_budget.json` の範囲内であること（超過で失敗、1024 バイト以上減ったときも上限の更新を求める）、計測が毎回同じ結果になること、over / under / missing の判定と文言 |
| `start_spec_test.go` | 3サーバの `StartSpec` の宣言値を固定するテスト。scope / デフォルトのポート / file-link 可否・3サーバ間の重複禁止・bootstrap が `spec.Scope` を OAuthServer へ渡すこと。`server_start` ログの世代情報 `startInfo` と、stdio・http の両トランスポートがそれを出すこと |
| `config_test.go` | 設定ファイル `gkill_mcp.json` の生成（デフォルト値・0600・既存は書き換えない・内容が不正なら起動を止める）と、フラグ > 環境変数 > ファイル > デフォルト値の優先順位（`ResolveSettings`） |
| `import_graph_test.go` | package `mcp` が `gkill/api` / `dao` / `usecase` / `main/common` を import しないこと（MCP は起動中サーバの HTTP クライアント） |
| `payload_test.go` | `StripFilePaths`（応答から `file_path` を再帰的に取り除く。リモートクライアントへ絶対パスを渡さないための最後の処理）と `NormalizeMimeType`（Content-Type のパラメータと空白を取り除く） |
| `errors_test.go` | `InvalidArgument` の detail（`actualType` / `actualValue` の形。長い文字列は 120 文字で切り、配列は `array(n)`・オブジェクトは `object` に要約。ゴールデンは `detail.cause` をマスクするのでここで直接固定する） |
| `gps_cursor_test.go` | GPS ログのカーソルを作って読み戻すこと（発行側 `EncodeGpsCursor` と検証側 `IsValidGpsCursor` が同じ実装）、パディングの有無のどちらも受け付けること、不正なカーソルの拒否 |
| `find_query_schema_test.go` | `query` スキーマの全プロパティに type（か enum）と description があり配列は items を持つこと、廃止済みキーを載せないこと（キー集合そのものは `schema_contract_test.go`） |
| `oauth_html_test.go` | 認可成功ページの redirect_uri が script 文脈でエスケープされること（`</script>` / U+2028 で script 要素から抜け出せない）、ログインページの利用者由来の値の HTML エスケープ、同意画面の戻り先の表示（http は `http://` 付き・ASCII でないホストは Punycode） |
| `jsonobj/jsonobj_test.go` | 順序つき JSON（`JSON.stringify` 互換のシリアライズ・undefined の判定用の特別な値・キー順・`\b` `\f` の短い表記）。`func Test` 10本で `t.Run` を使わないので、上の件数には入らない |
| `stdio_transport_test.go` | stdio のメッセージの区切り方の判定を、データの届き方を固定して確かめる。NDJSON の行のうしろに Content-Length 枠が続き**同じチャンクで届いた**ときに両方処理されること（先に `\r\n\r\n` を探す実装だと行ごと1つのヘッダと見なして両方とも失われる）、区切り方の混在、JSON でもヘッダでもない行を捨てて警告すること、不正な Content-Length の警告 |
| `stdio_e2e_test.go` | stdio の全体を通したテスト。テストバイナリ自身を子プロセスにして NDJSON と Content-Length の両方の区切り方で initialize → tools/call → ping を通し、stdout に JSON-RPC 以外の行が無いこと・不正な行が stderr に警告されることを固定する |
| `golden_test.go` | 旧 Node 実装から記録したゴールデン（`testdata/golden/`。要求の一覧 378 件）との**バイト一致**: tools/list（3サーバ）と `schema_revision`、tools/call の応答（stdio / http × 3サーバ）、gkill へ送った要求（パス・クエリ・Cookie・本文）。時刻・UUID・トークンは記録したときと同じ固定値の並び。ゴールデン自身が `jsonobj` で読んで書き直してもバイト単位で変わらないことも固定。ツールを意図して変えたときは `GKILL_MCP_UPDATE_GOLDEN=1 go test ./gkill/mcp/ -run Golden` で Go の出力へ書き直し、`git diff testdata/golden` を読んでからコミットする（Node 実装はもう無いので、以後は前回コミットした Go の出力との回帰検査になる） |

### プラグインツール（3サーバ共通）

| ファイル | テスト内容 |
|---------|-----------|
| `plugin_tools_test.go` | プラグインツール（`gkill_get_plugin_list`）の定義とエンドポイント振り分け、`CollectPluginPayloads` / `RunGroupedWithConcurrency`（同じキーの中は1件ずつ順に・キー間並列・例外がほかへ影響しないこと）、`InlinePluginContents`（format別レスポンス・truncated・重複取得の集約・rep単位の失敗打ち切り・max_kyous・文字数の上限・時間切れでのskip・統計の整合）・summarize関数、`provides` を宣言しないプラグインを warnings に名前を出すこと |
| `html_text_test.go` | `HtmlToText` / `DecodeHtmlEntities`（script/style/コメント破棄、ブロック境界の改行化、エンティティデコード順、maxLength切り詰め） |

### Write専用サーバ

| ファイル | テスト内容 |
|---------|-----------|
| `write_normalization_test.go` | Write入力の正規化（追加・更新・削除・復元・KFTL・アップロード・スキルを含む全28 normalizer関数、mood範囲検証、data_type検証等）。追加と更新が同じ `entityFieldSpecs` から作られること、`idempotency_key` の受け付け、後付けフラグのデフォルト値・addOnly・古スキーマ文字列の復元、delete / restore の対象無指定を 何の操作かが分かる文言で拒否すること |
| `write_client_test.go` | GkillClient の書き込み側（環境変数、login、callApi、認証リトライ） |
| `write_server_test.go` | Write サーバ（JSON-RPC、41ツールディスパッチ、プラグインツール振り分け、エンティティデフォルト値、レスポンス構造、warnings の1行要約昇格） |
| `write_tool_handlers_test.go` | Write 31ツール定義（実物 import）・削除の語彙が enum / `DeleteDataTypes` / 対応表2つで一致すること・`SummarizeWriteToolPayload`・後付け boolean 引数が検出表と型復元の両方に載ることの表駆動メタ検査 |

### Read/Write統合サーバ

| ファイル | テスト内容 |
|---------|-----------|
| `readwrite_client_test.go` | GkillClient（callApi統合メソッド、fetchFile、認証リトライ） |
| `readwrite_server_test.go` | 統合サーバ（46ツール全ディスパッチ、プラグインツール振り分け、IDF画像ブロック、エンティティデフォルト値） |
| `upload_files_test.go` | ファイルのアップロード（`upload_files.go`。ADR-0635。Write 系だけ）: `target_rep_name` を省くと `/api/get_rep_infos_mcp` の書き込み先 file rep（`use_to_write`）を選び、読み取りだけの file rep は選ばないこと、書き込み先が無いときは upload_files を呼ばずに断ること、ERR000151 を指定できる名前を添えたエラーに作り直すこと、`create_app` に MCP のアプリ名を送ること、base64 の改行を取り除き Strict で末尾の余分なビットを拒否すること、`file_name` の区切り文字を断ること、stdio の `file_path` は中身・基底名・更新日時（関連時刻のデフォルト）を送り、HTTP では gkill へ何も送らずに断ること（`Server.HandleMessage` を通して、書き込み側の文脈にもサーバのトランスポートが渡ること）、存在しない・ディレクトリ・相対パスを断ること、合計の上限は読む前に見積もって断ること、エラー文の rep 名の列挙を 20 件で打ち切ること |
| `write_handlers_test.go` | 書き込みツールの振り分け処理の本体（add/update/delete/restore のエンドポイント、update の patch セマンティクス、create_app がサーバ種別で埋まること、既削除の delete / 未削除の restore を拒否すること（二重に適用しない）、update_time が同一秒でも必ず進むこと、応答がサーバに保存された内容を返すこと、`end_time` を「変えない・null で消す・値を入れる」の3通りで扱うこと、`allow_create_board:false` のときのボード名の確認） |

### テスト補助（テスト件数には数えない）

| ファイル | 内容 |
|---------|------|
| `helpers_test.go` | `expectEqual`（`jsonobj.Equal` = vitest の `toEqual`）ほか、旧テストの検証を Go で書くための補助 |
| `mock_client_test.go` | `GkillAPI` のモック（`vi.fn()` 相当。呼び出し記録と Once キュー） |
| `fetch_mock_test.go` | HTTP クライアント検査用の `httptest` スタブ |
| `internal/fakegkill/` | モックの gkill（固定応答・受信要求の記録・セッション切れを1回だけ再現・ファイル配信）。ゴールデンの記録と再生が共用する |

## テスト内容

- **Validation / Normalization / Write Normalization / Constants**: 各ツールの入力パラメータ検証、日付フォーマット、デフォルト値補完、data_type 列挙値、unknown keys 拒否
- **Tool Handlers**: Read 14ツール + Write 31ツール（add系12 + update系13 + submit_kftl + delete_kyou + restore_kyou + upload_files + スキル 2）+ Read便利9ツール + プラグイン1ツール（3サーバ共通）
- **Plugin Tools**: `gkill_get_plugin_list` と `include_plugin_content` によるプラグイン本文のインライン埋め込み（並列度・文字数の上限・制限時間・1件の失敗がほかへ影響しないこと）、コンテンツHTMLのテキスト変換
- **Client / Server / Transport**: gkill との通信（認証、エラーハンドリング、レスポンスパース）、3サーバのディスパッチ、JSON-RPC、stdio のメッセージの区切り方、HTTP の OAuth 2.1 と file-link 配信
- **Config / Log**: 設定ファイルの生成と優先順位、gkill_log 上のロガーのレベル
- **Golden**: コミット済みのゴールデンとのバイト一致（tools/list・応答・上流要求。採取時は旧 Node 実装の出力、以後は前回コミットした Go の出力との回帰検査。`GKILL_MCP_UPDATE_GOLDEN=1` の更新経路の自己検査を含む）

## 実装の場所

ディスパッチと起動処理は3サーバ共通で、各サーバファイル（`server_read.go` / `server_write.go` / `server_readwrite.go`）は
「どのツールを載せ、どの名前とポートで動かすか」の表1行だけを持つ。

- トランスポート: `stdio_transport.go` / `http_transport.go`
- JSON-RPC の入口: `server_base.go`
- ツール定義: `read_tools.go` / `write_tools.go` / `plugin_tools.go`
- gkill 本体との通信: `gkill_client.go`
- サブコマンドの登録と設定の受け渡し: `src/server/gkill/main/common/mcp.go`（テストは `main/common/mcp_test.go`）

ツール数（Read 15 / Write 41 / ReadWrite 46）は `verify_docs` が `composeTools(...)` の連結をたどって実際の数と比べる。

## 実行方法

```bash
npm run test_mcp
```

または:

```bash
cd src/server && go test ./gkill/mcp/...
```
