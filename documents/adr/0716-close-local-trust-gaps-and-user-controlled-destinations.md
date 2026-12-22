# ADR-0716: 「この PC の利用者」のフラグは転送ヘッダも見て付け、利用者が決められる送り先・URL・待受はデフォルトで制限する

| | |
|---|---|
| Status | Superseded |
| Date | 2026-12-15 |
| Sources | [ADR-0708](0708-local-only-listen-by-default.md) / [ADR-0715](0715-passwordless-login-from-the-same-pc.md) / [ADR-0704](0704-safefetch-for-user-urls.md) / [ADR-0633](0633-oauth-redirect-uri-rejects-script-capable-schemes.md) / [ADR-0901](0901-release-requires-tested-attestation.md) |
| Supersedes | なし |
| Superseded-by | 「ローカルアクセスのみ許可」の判定と ffmpeg の入力の絞り方のみ [ADR-0717](0717-local-only-rejects-relayed-requests-except-login.md) |
| Anchors | `src/server/gkill/api/gkill_server_api/handle_login.go`（`issueLoginSession`）/ `src/server/gkill/dao/reps/ur_log.go`（`IsAllowedURLogURL`）/ `src/server/gkill/dao/gkill_notification/web_push_endpoint.go` / `src/server/gkill/mcp/config.go`（`DefaultBindAddr`）/ `src/server/gkill/mcp/oauth_store.go`（`MaxOAuthClients`）|

## Context

コードの静的な見直しの指摘を取り込んだ。どれも「利用者・別のプログラム・外のページが値を決められる所で、受け取る側が中身を確かめていない」という同じ形をしていた。

| 箇所 | 確かめていなかったこと | 起きうること |
|---|---|---|
| ログイン時のセッションのフラグ `IsLocalAppUser` | 接続元がループバックかだけを見て、転送ヘッダを見ていなかった | 同じ PC の上のトンネル（cloudflared など）越しに外からログインした人にもフラグが付き、`open_file` / `open_directory` でサーバの PC のファイルを開ける |
| MCP の HTTP モードの待受 | デフォルトが `0.0.0.0` だった | トンネルの背後で使うつもりで HTTP モードにすると、LAN に OAuth のログイン画面と Bearer トークンが平文で出る |
| ブックマーク（URLog）の URL | スキームを見ていなかった | `javascript:` / `data:` の URL が MCP・メモ帳・ブックマークレットから入り、画面のリンク（`<a href>` と `window.open`）を押した利用者のセッションでスクリプトが動く |
| Web Push の送り先 | 送り先を見ず、登録のたびに1行足していた | ログインできる人がサーバの PC の中や LAN を送り先に登録すれば、通知のたびにサーバからそこへ POST させられる。登録の数にも上限が無い |
| pprof（`GKILL_PPROF_ADDR`） | 待受のアドレスを見ていなかった | `:6060` と書くと、認証の無い pprof でヒープの中身（セッション ID・記録の本文）が LAN から読める |
| MCP の動的クライアント登録（DCR） | 登録の数に上限が無く、ファイルに書かれて消えない | 認証なしの登録を繰り返すだけで、ファイルとメモリを際限なく大きくできる。同意画面はアプリ名だけを出し、名前は登録した側が自由に決められる |
| ffmpeg / ffprobe の入力 | 入力が使ってよいプロトコルを絞っていなかった | 利用者が置いたファイルの中身が HLS のプレイリストなら、サムネイルを作るだけで ffmpeg が中に書かれた URL へ取りに行く |
| CI | govulncheck は本体のモジュールだけで、checkout はトークンを `.git/config` に残していた | 配布物に入るプラグインの依存の既知の脆弱性を見落とす。依存のスクリプトからトークンが読める |

## Decision

**受け取る側で確かめ、デフォルトでは開かない。既存のデータと設定ファイルは書き換えない。**

- **「この PC の利用者」のフラグは `isTrustedLocalRequest`（ループバック かつ 転送ヘッダが無い）で付ける。** 転送ヘッダの一覧（`forwardingHeaders`）に `CF-Connecting-IP`・`True-Client-IP`・`Via` を足した。パスワードなしログイン（ADR-0715）の前提と同じ判定に揃えた。
- **「ローカルアクセスのみ許可」の判定（`isLocalRequest`）は、接続元だけで決めるまま残す。** HTTP の MCP は OAuth のログインを 127.0.0.1 から `X-Forwarded-For` 付きで中継するので（ADR-0715）、ここで転送ヘッダを拒むと、デフォルトの設定で HTTP の MCP にログインできなくなる。外から来た人に与えてはいけない権限は、上のフラグで別の方法で止める。
- **MCP の HTTP モードのデフォルトの待受は `127.0.0.1`（`DefaultBindAddr`）。** 本体のデフォルト（ADR-0708）と揃えた。既にある `gkill_mcp.json` の `bind_addr` は書き換えない。LAN から直に使う人は `bind_addr` か `MCP_BIND_ADDR` で明示する。
- **ブックマークの URL は、スキームがあれば http / https のときだけ保存する（`IsAllowedURLogURL`、`ERR000463`）。** 経路は3つあり、全部で同じ判定を呼ぶ: Web と MCP の追加・更新（usecase）、メモ帳（`kftl_urlog.go`）、ブックマークレット。スキームの無いものと空は通す。画面の側でも、http / https の絶対 URL だけをリンクにし、それ以外は文字として出す（`urlog-openable-url.ts`）。前に保存された記録にも反映される。
- **Web Push の送り先は、https で、ループバック・プライベート・リンクローカルの IP や localhost でないものだけを受け付ける（`ValidateEndpoint`、`ERR000464`）。** 送るときも同じ検査を通し、接続は safefetch のクライアント（接続の直前に実際の IP を見る）で行う。同じ送り先の登録し直しは置き換え、異なる送り先は1人 20（`MaxTargetsPerUser`）で止める（`ERR000465`、409）。上限に達していても、置き換えになる登録し直しは断らない。
- **pprof はループバックのアドレスのときだけ待ち受ける。** それ以外なら待ち受けず、ログと標準エラーに出す。
- **DCR のクライアントは 500（`MaxOAuthClients`）まで。** 満杯なら、生きているトークンと認可コードを1つも持たない古い登録から消して空ける。全部が使われていれば 503 で断る。同意画面に「ログイン後の戻り先」（redirect_uri のホスト）を出す。
- **ffmpeg / ffprobe の入力は `-protocol_whitelist file,pipe`。**
- **CI:** Nightly の govulncheck をプラグインの全モジュールにも当てる。checkout は `persist-credentials: false`。`.gitignore` に `.env`・`*.key`・`*.pem`・`*.jks` などを足す。

## Rejected alternatives

- **「ローカルアクセスのみ許可」も転送ヘッダで拒む。** 実装して既存のテストが失敗した。HTTP の MCP の OAuth は gkill の `/api/login` を 127.0.0.1 から `X-Forwarded-For` 付きで中継するので、デフォルトの設定（ローカルのみ許可）で HTTP の MCP にログインできなくなる。MCP の中継だけを見分けるフラグを足す案もあるが、外からそのフラグを真似られないことを別に保証する必要があり、今回の範囲を超える。
- **既存の `gkill_mcp.json` の `bind_addr: "0.0.0.0"` を書き換える・起動を拒む。** LAN から使っている環境を締め出す（ADR-0708 と同じ理由）。
- **既に保存されている `javascript:` などの URL を書き換える・消す。** 利用者の記録を何も知らせずに変えることになる。画面がリンクにしないことで防げる。
- **ブックマークの URL もスキームの無いものまで拒む（http / https だけ）。** 手動で `example.com` と打つ人の保存を止めてしまう。スキームの無い URL は gkill の中の相対パスにしかならず、画面はリンクにしない。
- **Web Push の登録に、置き換えなしで上限だけを付ける。** 画面は開くたびに同じ送り先を登録し、サーバは毎回1行足していたので、ふつうに使っているだけで上限に届く。同じブラウザへ同じ通知が何度も届く不具合も、置き換えで一緒に直る。
- **Web Push の送り先の名前を、登録のときに解決して IP を確かめる。** あとで向き先を変えられる（DNS リバインディング）。送るときに接続の直前で見る（ADR-0704 と同じ）。
- **DCR が満杯なら単に断る。** ばらまかれた登録で、正規の AI アプリが新しく接続できなくなる。復旧には保存ファイルを手動で消すしかない。
- **OAuth の redirect_uri を http / https に限る。** ADR-0633 で否決済み（アプリの独自スキームで戻る AI アプリがある）。同意画面に戻り先を出すだけにした。

## Consequences

- 同じ PC の上のトンネル越しにログインしたセッションは、`open_file` / `open_directory` が使えなくなる。HTTP の MCP の OAuth を経由したセッションも同じ（中継が `X-Forwarded-For` を付けるため）。
- HTTP モードの MCP を新しく有効にした人は、LAN の他の端末から直には届かない。設定ファイルが既にある人は変わらない。
- `javascript:` などの URL のブックマークは、保存の時点で `ERR000463`（400）になる。前に保存されたものは文字として表示され、押しても開かない。
- **ここで塞いでいないもの（信頼の前提）:**
  - **プラグインには署名もサンドボックスも無い。** gkill と同じ権限で動くふつうのプログラムで、gkill は中身を確かめない。マニュアルのプラグインのページに書いた。
  - **「同じ PC ならパスワード不要」のフラグのあるアカウントには、同じ PC の他の人と、他のプログラムもパスワードなしで入れる。** ADR-0715 の判定は、同じ PC の上のプログラムが付けるヘッダまでは見分けられない。マニュアルのアカウント管理とはじめにのページに書いた。
  - **デスクトップ版（`gkill.exe`）は、初めて起動したときに Electron 22（サポートの終わったバージョン）をインターネットから取ってきて使う**（デスクトップ版の `main.go` の `VersionElectron`・`SkipSetup: false`）。マニュアルではブラウザで `gkill_server` を開く使い方を勧める。Electron のバージョンを上げる・取ってこない形にするのは別の作業として扱う。**→ 2026-12-22 に gkill.exe そのものを廃止した（[ADR-1008](1008-remove-desktop-app-gkill-exe.md)）。**
  - コード署名と SBOM は ADR-0901 のまま付けない。HttpOnly の Cookie、認証の前に本文を最大 1GB 読むこと、favicon・Web Push・地図の外部への送信は、別の作業として扱う。

## Evidence

- 「ローカルアクセスのみ許可」を転送ヘッダで拒む案は、`same_pc_login_test.go` の自動ログインのテストが `ERR000414`（ローカル限定の拒否）で失敗し、MCP の中継と同じ形のリクエストが止まることが分かった（テスト由来）。
- ffmpeg の `-protocol_whitelist file,pipe` は、Windows の絶対パスの動画からサムネイルを作れること、http の URL を書いた HLS のプレイリストでは `Protocol 'http' not on whitelist` で取りに行かないことを、手元の ffmpeg で確かめた。
- プラグインの全モジュール（`src/plugins/` の go.mod を持つディレクトリ 12 個。ファイル由来）に govulncheck を当て、既知の脆弱性が無いことを確かめてから Nightly に入れた。

## Related tests

- `src/server/gkill/api/gkill_server_api/same_pc_login_test.go` — ログインのセッションのフラグが、ループバックから直接のときだけ付き、転送ヘッダ（`X-Forwarded-For`・`Cf-Connecting-Ip`）付きや LAN からでは付かないこと
- `src/server/gkill/mcp/config_test.go` — HTTP モードのデフォルトの待受が `127.0.0.1` であること
- `src/server/gkill/dao/reps/ur_log_url_scheme_test.go` / `src/server/gkill/api/kftl/kftl_urlog_scheme_test.go` / `src/server/gkill/api/gkill_server_api/gkill_server_api_test.go`（`TestHandleAddURLog_RejectsNonHTTPScheme`）— ブックマークの URL の判定と、追加・更新・メモ帳の3経路で止まること
- `src/client/__tests__/unit/classes/urlog-openable-url.test.ts` — 画面が http / https の絶対 URL だけをリンクにすること
- `src/server/gkill/dao/gkill_notification/web_push_endpoint_test.go` / `src/server/gkill/api/gkill_server_api/gkill_server_api_test.go`（`TestHandleRegisterGkillNotification_EndpointRulesAndLimit`）— 送り先の検査、登録し直しの置き換え、上限
- `src/server/gkill/main/common/pprof_addr_test.go` — pprof の待受がループバックのときだけ通ること
- `src/server/gkill/mcp/oauth_store_test.go`（`TestPutClientWithinLimit`）/ `src/server/gkill/mcp/oauth_html_test.go`（`TestRenderLoginPageShowsRedirectTarget`）— DCR の上限と、同意画面の戻り先の表示
