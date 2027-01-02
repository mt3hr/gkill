# gkill_server_api - HTTP ハンドラ

## 概要

gorilla/mux を使用した HTTP API ハンドラ層。`GkillServerAPI` 構造体に全ハンドラメソッドを集約し、
認証ミドルウェア、レートリミット、アクセスログ、ローカルアクセス制御を提供する。
ビジネスロジックは `usecase/` 層に委譲し、本パッケージは HTTP リクエスト/レスポンスの変換に専念する。

## ディレクトリ構造

```
gkill_server_api/
├── gkill_server_api.go              # GkillServerAPI 構造体・初期化
├── gkill_server_api_address.go      # ルート表 apiRoutes()（パス・メソッド・認証区分・ハンドラの定義元）と registerAPIRoutes
├── serve.go                         # gorilla/mux ルーター設定（ミドルウェア・PathPrefix 配信。API はルート表を登録するだけ）
├── close.go                         # グレースフルシャットダウン
├── auth.go                          # セッション・アカウント検証
├── auth_session_cache.go            # 認証の結果を DB が変わるまで覚えて使い回す（ADR-0718）
├── auth_context.go                  # AuthContext 構造体・コンテキストキー
├── auth_middleware.go               # 認証ミドルウェアラッパー
├── recover_middleware.go            # リカバリミドルウェア
├── gzip_middleware.go               # /api/ 配下の応答を gzip 圧縮するミドルウェア（圧縮器は使い回す）
├── embed_static_server.go           # 埋め込んだ画面とマニュアルのファイルを、キャッシュ用のヘッダと gzip 付きで返す（ADR-0905）
├── web_manifest_theme.go            # PWA の manifest を、利用者のテーマ（Cookie）に合った色のもので返す
├── unused_cache_schedule.go         # 使われなくなったキャッシュの整理を1日に1回行う（ADR-0232）
├── filter_local_only.go             # ローカルアクセス制限
├── local_only_access_cache.go       # 「ローカルアクセスのみ許可」の値を、サーバ設定の DB が変わるまで覚えて使い回す（ADR-0726）
├── write_response_status.go         # errors 配列から HTTP ステータスを決めて書く（エンコードより前に呼ぶ）
├── shared_file_authz.go             # 共有経路のファイル配信の認可（共有クエリ結果の許可一覧と比較）
├── shared_task_times.go             # 「タスク時間のみ」の共有から、タスクの日時だけの応答を作る
├── skill_errors.go                  # スキル API の判定用のエラー（dao/skills）→ エラーコード・HTTP ステータスへの変換（6ハンドラ共通）
├── kftl_idempotency.go              # KFTL 送信の再送の重複を防ぐキーの処理済み一覧（TTL 付きインメモリ）
├── get_kyous_mcp_helpers.go         # get_kyous_mcp v2 の補助（複合カーソル・フィルタ・group_by）
├── utils.go                         # ユーティリティ関数（約600行）
├── private_ipv4.go                  # 共有のリンクに使う、この PC の LAN のアドレス
├── private_ipv4_windows.go          # 同上（Windows。全部のアダプタを1回の問い合わせで調べる）
├── private_ipv4_other.go            # 同上（Windows 以外。標準ライブラリで調べる）
├── web_push.go                      # Web Push 通知送信
├── gkill_server_api_access_log.go   # アクセスログ
├── gkill_server_api_rate_limit.go   # ログインなどの試行回数の制限
├── same_pc_request.go               # 同じ PC の画面から直接来た要求かの判定（ADR-0715）と、自動ログインの問い合わせの回数の制限
├── new_account_dnote.go             # 新しいアカウントの集計ビュー（Dnote）の最初の定義
├── open_command_exec.go             # 「フォルダを開く」「ファイルを開く」のコマンドの起動（_windows.go / _other.go は OS 別の部分）
├── open_command_exec_windows.go / open_command_exec_other.go
├── semantic_handler_helper.go       # 意味検索の API に共通の処理
├── upload_photo_taken_time.go       # アップロードした写真の撮影日時（EXIF）の読み取り
├── urlog_page_not_fetched.go        # ブックマークのページを取得できなかったことを伝える警告
├── plugin_content_html_cache.go     # プラグイン本文HTMLのキャッシュ（TTL・件数上限・singleflight）
├── plugin_attachments.go            # プラグインの写真・動画の配信と、本文への埋め込み（ADR-0328）
├── plugin_target_user.go            # プラグイン設定・一覧の対象利用者の決定（他人の指定と設定画面は管理者だけ。実在確認）
├── kyou_bundle_collector.go         # 共有ページと「HTML で出力」の共通の収集（記録・型別データ・付随データ。リポストは列の記録の ID で絞る）
├── export_bundle_merge.go           # 出力: 列ごとの収集を種別ごとに和集合へまとめる（同じ記録を1回だけ持つ）
├── export_rekyou_targets.go         # 出力: リポストの参照先を最大3段階までたどって埋め込みへ足す
├── export_config_struct.go          # 出力: 埋め込む設定ツリーから、チェックされていなかった名前を取り除く
├── export_media.go                  # 出力: メディアと IDF の本文を埋め込む（配信ハンドラと同じ実装を使う。容量の上限・警告）
├── export_plugin_html.go            # 出力: プラグイン固有の記録の本文を埋め込む（上限・警告 MSG000096）
├── export_sidecar.go                # 出力: 同名フォルダの中身（名前は内容ハッシュ）と ZIP
├── export_html_render.go            # 出力: 埋め込みの JSON の型とひな形への差し込み
├── handle_*.go                      # 各エンドポイントのハンドラ（実装112ファイル + テスト33ファイル）
└── *_test.go                        # テスト全106ファイル（handle_*_test.go 33本を含む。一覧は ABOUT_TEST.md）
```

**合計: 268ファイル**（基盤48 + ハンドラ実装112 + テスト106 + README.md 1 + ABOUT_TEST.md 1）
`.go` だけなら266ファイル。`handle_*.go` という名前のファイルは145あるが、うち33はテスト。

## GkillServerAPI 構造体

```go
type GkillServerAPI struct {
    server           *http.Server
    GkillDAOManager  *dao.GkillDAOManager
    FindFilter       *api.FindFilter
    UsecaseCtx       *usecase.UsecaseContext
    RebootServerCh   chan (struct{})

    deviceOnce sync.Once
    device     string
    deviceErr  error

    loginRateLimiter          *loginRateLimiter
    passwordResetRateLimiter  *loginRateLimiter
    localAutoLoginRateLimiter *loginRateLimiter

    authSessionCacheOnce sync.Once
    authSessionCacheRef  *authSessionCache

    notificationTargetMutex sync.Mutex

    pluginContentHTMLCacheOnce sync.Once
    pluginContentHTMLCacheRef  *pluginContentHTMLCache

    closeOnce sync.Once
    closeErr  error
}
```

`device` は取得元の `GetAllServerConfigs` が重いSQLなので `sync.Once` でキャッシュする。設定更新時は `GkillServerAPI` ごと作り直されるので無効化は不要。

`NewGkillServerAPI()` で初期化。初回起動時に admin アカウント（パスワードなし）を自動作成し、
VAPID 鍵を含むサーバ設定とアプリケーション設定を初期化する。

## 認証・認可

### ミドルウェア3段階

| ラッパー関数 | 認証 | リポジトリ | 用途 |
|-------------|------|-----------|------|
| `wrapNoAuth` | なし | なし | ログイン、ログアウト、パスワードリセット、共有ページ、アップロード系（ハンドラ内で自己認証）等 |
| `wrapAuth` | セッション必須 | なし | 設定取得・更新、アカウント管理、通知登録等 |
| `wrapAuthRepos` | セッション必須 | 読み込み | 全 CRUD 操作（データ追加・更新・取得・削除） |

全ラッパーにローカルアクセスフィルタ（`filter_local_only.go`）が適用される。

### 認証フロー

1. リクエスト JSON から `session_id` と `locale_name` を抽出
2. セッション検証: 有効期限チェック、アプリケーション名確認（"gkill"）
3. アカウント検証: 存在チェック、有効状態チェック
4. デバイス情報取得
5. `wrapAuthRepos` の場合: `GkillDAOManager.GetRepositories(userID, device)` でリポジトリ読み込み
6. `AuthContext` を `context.Context` に格納

書き込み先ではないリポジトリを1本だけ読み込めない場合、利用可能なリポジトリで処理を続ける。
Web検索は既存の警告メッセージ、MCP検索は `warnings` で欠落を通知する。書き込み先または全体の取得失敗は
`ERR000018`、HTTP 500、Error ログへ伝播し、認証失敗や検索0件に見せない。

## セキュリティ機能

### ローカルアクセス制限（`filter_local_only.go`）

`ServerConfig.IsLocalOnlyAccess` が有効な場合、この PC から直接のアクセス（ループバック かつ 転送ヘッダが無い。`isTrustedLocalRequest`）のみ許可。
例外は HTTP の MCP が中継する `POST /api/login` だけ（`isRelayedLoginRequest`。ADR-0717）。
それ以外のリクエストには HTTP 403 を返す。**デフォルトで有効**（初回起動ブロック `gkill_server_api.go` が
`server_config.DefaultIsLocalOnlyAccess` を引く。待受も `server_config.DefaultListenAddress` = `127.0.0.1:9999` で
ループバック限定）。LAN 公開はサーバ設定画面で両方を開く明示操作。既存の設定は移行しない（ADR-0708）。

### ログインレートリミット（`gkill_server_api_rate_limit.go`）

IP アドレス単位で 15 分間に 10 回までのログイン試行を許可。超過時はエラーを返す。
レートリミッタは、ログイン用（`loginRateLimiter`）・パスワードリセット用（`passwordResetRateLimiter`。`handle_set_new_password.go` が使う）・
自動ログインの問い合わせ用（`localAutoLoginRateLimiter`。`handle_local_auto_login.go` が使う。15分に120回まで）の3本を持つ。
ログインに成功した分は数えず、転送ヘッダの付いたログインは直接のログインと別の枠で数える（`refund`・`loginRateLimitKey`）。

### プラグイン本文HTMLキャッシュ（`plugin_content_html_cache.go`）

プラグインKyouの本文はgkillに保存されておらず、要求のたびにプラグインプロセスへ問い合わせる。プラグインの stdio は1本で呼び出しが1件ずつ処理されるため、仮想スクロールで同じKyouのHTMLが繰り返し要求されると待ち行列ができる。`pluginContentHTMLCache` が userID + rep_name + kyou_id をキーに TTL 10分・最大2000件（挿入順に古いものから破棄）でキャッシュし、`singleflight` で同時要求を1回の問い合わせにまとめる。

### アクセスログ（`gkill_server_api_access_log.go`）

全リクエストのリモートアドレス、メソッド、パス、ステータスコード、処理時間、ユーザ ID を記録。
ポインタパターンにより、認証後にユーザ ID を後から設定可能。

## ハンドラパターン

`HandleXxx` は114本（ルート表の111 + PathPrefix 配信の `HandleFileServe` / `HandleZipCacheFileServe` / `HandlePluginAttachmentServe`）。JSON を返すハンドラは共通のパターンに従う。`handle_add_kmemo.go` を例に:

```
1. Content-Type: application/json 設定
2. req_res パッケージから Request/Response 構造体を生成
3. defer で Request Body のクローズと Response の JSON エンコードを設定
4. JSON リクエストをデコード
5. AuthFromContext(r.Context()) で認証情報を取得
6. UsecaseCtx.AddKmemo(...) でユースケース層を呼び出し
7. レスポンスに Messages と Errors を設定して返却
```

### 特殊ハンドラ

| ファイル | 説明 |
|---------|------|
| `handle_browse_zip_contents.go` | ZIP ファイル内容のブラウジング。パストラバーサル防止、Shift_JIS→UTF-8 変換、singleflight 重複防止 |
| `handle_file_serve.go` | `/files/` パスでリポジトリ内ファイルを配信 |
| `handle_get_kyous_mcp.go` | MCP サーバ向け専用 Kyou 取得エンドポイント |
| `handle_submit_kftl_text.go` | KFTL テキストのパース・実行（Web / Wear OS / MCP 共通の入口） |
| `handle_parse_kftl_text.go` | KFTL テキストの解析だけ（書かない）。誤りのある行・付くタグ・ボード名を返す。Web のメモ帳のピンク表示と未知タグ・ボード名の確認が使う |
| `handle_upload_skill.go` | zip でスキルを丸ごと置き換える（新規なら作る）。`SKILL.md` 単体も受け、既存のスキルなら `SKILL.md` だけを差し替える（ADR-0640）。ルート表では `wrapNoAuth` + `bodyUpload`（`/api/upload_files` と同じ枠。認証付き経路の 32MB 枠に載せない）で登録し、ハンドラ内で `getAccountFromSessionID` がセッションを検証する。`dry_run` なら書かずに追加・削除・変更・無視の計画だけ返し、本番は一時ディレクトリへ展開してから入れ替える（途中で失敗しても既存は残る）。失敗は `skill_errors.go` で 4xx / 500 へ変換する |

## フロントエンドルーティング

`serve.go` 内で Vue SPA のクライアントサイドルーティングに対応。
`/rykv`、`/kftl`、`/mi`、`/kyou`、`/saihate`、`/playing`、`/mkfl`、`/dashboard`、`/rudbeckia`、`/simple_record_view`、`/shared_*`、`/set_new_password`、`/register_first_account`（旧 `/regist_first_account` も残置）、`/` の各パスに対して、
埋め込み SPA の `index.html` を返す PathPrefix ルートを登録。

## ユーティリティ（`utils.go`）

約600行の汎用関数群:
- ID の発行
- アップロードするファイルの名前の決め方（使えない文字・同じ名前があるとき）
- GPS ログから GPX の中身の組み立て
- 新しい利用者のリポジトリの初期設定
- TLS ファイルの場所、端末名の取得
- 利用者のファイルを配信するときのセキュリティヘッダ
- ハンドラの中で認証する経路（アップロードなど）の共通の処理

## 開発ガイドライン

### 新しいハンドラの追加方法

1. `req_res/` に Request/Response 構造体を追加
2. `handle_xxx.go` を新規作成（1ハンドラ1ファイル）
3. ビジネスロジックは `usecase/` 層に実装し、ハンドラから呼び出す
4. `gkill_server_api_address.go` のルート表 `apiRoutes()` に1行足す。認証区分は `Auth`（`authNone` / `authSession` / `authSessionRepos` = `wrapNoAuth` / `wrapAuth` / `wrapAuthRepos`）で選び、無認証でボディを読む経路は `Body` に上限（`bodyAuth` / `bodyUpload`）を付ける。`serve.go` やテストハーネスに `HandleFunc` を直に書かない（本番とテストで登録がずれる。ADR-0709）
5. `api_routes_test.go` の golden に認証区分を1行足す。表とハンドラ・doc コメントの比較は同じテストが自動でチェックする

### doc コメントの方針

`HandleXxx` は **114/114 で doc コメント 100% を維持**する（`verify_docs` が網羅率を自動でチェックする）。
書式は「1行説明 / 空行 / パス・HTTPメソッド・認証区分 / req_res 型」。
ハンドラを追加したら doc コメントも必ず書くこと（書かないと `npm test` が失敗する）。

### 命名規則

- ハンドラファイル: `handle_xxx.go`（snake_case）
- ハンドラメソッド: `HandleXxx(w, r)` パターン
- ルート表の行: `{Path: "/api/xxx", Method: "POST", Auth: authXxx, Body: bodyXxx, Handler: g.HandleXxx},`

## 関連ドキュメント

- [api/README.md](../README.md) — API 共通基盤
- [usecase/README.md](../../usecase/README.md) — ユースケース層（ビジネスロジック委譲先）
- [req_res/README.md](../req_res/README.md) — Request/Response 構造体
- [message/README.md](../message/README.md) — エラーコード・メッセージコード
- [ABOUT_TEST.md](ABOUT_TEST.md) — テスト仕様
