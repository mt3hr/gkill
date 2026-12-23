# ADR-0715: 同じ PC からのアクセスは、許可のフラグがあるアカウントに限りパスワードなしでログインできる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-29 |
| Sources | [ADR-0708](0708-local-only-listen-by-default.md) / [ADR-0606](0606-idf-file-reaches-ai-through-payload.md) / [ADR-1004](1004-windows-installer-is-inno-setup-over-subcommands.md) / [ADR-0224](0224-data-migration-runs-only-by-explicit-migrate.md) |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/same_pc_request.go`（`isSamePCRequest`）/ `src/server/gkill/api/gkill_server_api/handle_local_auto_login.go` / `src/server/gkill/mcp/forwarded_for.go` / `src/client/classes/explicit-logout-mark.ts` |

## Context

Windows 用インストーラー（ADR-1004）の「クイックインストール」は、パスワードを決めずにすぐ使い始められることを目指す。
開発ボードにも「初回ログイン不要化」がある。自分の PC で動かしている個人の記録帳に、毎回パスワードを打たせるのは、初めての人にとって大きな負担になる。

一方、gkill は人生の記録を持つ。「同じ PC からならパスワードなし」を単純に「ループバックからのリクエストなら通す」で作ると、次の経路が同じ PC からのリクエストに見えてしまう。

| 経路 | なぜループバックに見えるか |
|---|---|
| MCP の HTTP OAuth | ログイン画面はデフォルトで全インターフェースに開くが、パスワードの確認は MCP プロセス自身が 127.0.0.1 から gkill の `/api/login` へ送る（`src/server/gkill/mcp/server_base.go`・`src/server/gkill/mcp/oauth_server.go`）。単純に作ると、LAN やトンネル越しの OAuth ログイン画面から任意の利用者 ID が通る |
| 同じ PC の上のリバースプロキシ・トンネル | 外からのリクエストを 127.0.0.1 から中継する |
| Vite の開発用プロキシ | 転送ヘッダを付けずにループバックから中継し、Host も書き換えない（`vite.config.ts`。`changeOrigin` を付けていない） |
| Android | 同じ端末の別のアプリも 127.0.0.1 に届く。「ループバック＝本人」が成り立たない |
| ブラウザで開いた別のサイト | 外部のページが `localhost` へリクエストを送れる。Host の検査が無いので、DNS リバインディングで同一オリジンになると応答も読める |

今の gkill には、Host・Origin の検査はどこにも無い。本文の Content-Type も見ていない（`text/plain` の単純リクエストでも JSON として読む）。

既存の「同じ PC」の判定は3つあり、少しずつ違う。

| 判定 | 中身 | 使う場所 |
|---|---|---|
| ローカル限定の判定 | `RemoteAddr` のホスト部の完全一致 | 待受をローカル限定にしたときの拒否（`src/server/gkill/api/gkill_server_api/filter_local_only.go`）、ADR-0606 のファイル実パス |
| ループバックの判定 | `RemoteAddr` がループバック（転送ヘッダは見ない） | ログイン時のセッションのフラグ `IsLocalAppUser`（`open_file` / `open_directory` のゲート） |
| 信頼できるローカルの判定 | ループバック かつ 転送ヘッダが無い | 初回登録画面への誘導だけ（`src/server/gkill/api/gkill_server_api/gkill_server_api_rate_limit.go`） |

## Decision

**アカウントごとに「同じ PC ならパスワード不要」のフラグを持たせ、フラグのある利用者に限り、同じ PC からのログインをパスワード空で通す。**

- **フラグはアカウントに持たせる。** account.db の列を足すので、スキーマのバージョンを上げる。上げる手段は ADR-0224 の `migrate`。管理者にも付けられる。
  インストーラーのクイックインストールは、作るデフォルトの利用者と管理者の両方に付ける。詳細設定では選ばせる。
  一般の利用者がもういるときは、クイックは作らず、今のアカウントにもフラグを付けない（2026-12-23 追記。ADR-1004）
- **「同じ PC」は次のすべてを満たすリクエストに限る。**
  - `RemoteAddr` がループバック
  - 転送ヘッダ（`X-Forwarded-For` / `X-Real-Ip` / `Forwarded` / `X-Forwarded-Host`）が付いていない。既存の「信頼できるローカルの判定」と同じ
  - `Host` がループバックの名前（`localhost` / `127.0.0.1` / `[::1]`）
  - ブラウザからの同一オリジンのリクエスト（`Sec-Fetch-Site: same-origin`、Origin が付いていれば一致すること）。
    MCP プロセスの Go の HTTP クライアントや他のプロセスは、この形を作らないので通らない
- **MCP の HTTP OAuth はフラグがあってもパスワードを要る。** MCP が gkill へ確認を中継するときは、元の接続元を転送ヘッダで添え、同じ PC と見なされないようにする
- **自動ログイン**: 同じ PC からログイン画面を開いたとき、フラグのある**管理者でない**利用者がちょうど1人なら、その利用者で自動的に入る。
  0人または2人以上ならログイン画面を出す。そのログイン画面では、フラグのある利用者はパスワード欄が空でも入れる
- **明示的にログアウトしたブラウザでは、自動ログインしない。** しないとログアウトした直後にまた入ってしまい、管理者などの別の利用者へ切り替えられない

## Rejected alternatives

- **サーバ全体の設定（ServerConfig）で切り替える** — 既存の設定を変えずに済む利点はあった。採らなかったのは、利用者が選ばなかったため。
  アカウントごとに持てば「一般の利用者だけパスワードなし、管理者は必須」のような分け方ができる

- **常に有効にする（設定もフラグも持たない）** — Android のように「ループバック＝本人」が成り立たない環境や、同じ PC を複数人で使う環境でも外せなくなる

- **自動ログインだけにする（ログイン画面ではパスワードを要る）** — 自動ログインの対象にならない管理者は、毎回パスワードが要る。
  クイックインストールはパスワードを決めないので、管理者だけのプラグイン設定（ADR-0714）へ入れなくなる

- **ログイン画面で空欄を許すだけにする（自動ログインしない）** — 「初回ログイン不要化」にならない。毎回 ID を打つ手間が残る

- **フラグのある利用者のうち最初の1人で自動ログインする** — フラグのある一般の利用者が2人いる PC で、どちらで入るかが並び順で決まる。
  何も知らせずに別人の記録を開く

- **`RemoteAddr` がループバックなら同じ PC と見なす（転送ヘッダも Host も見ない）** — Context の表の経路がすべて通る。
  とくに MCP の HTTP OAuth は、外へ開いたログイン画面から任意の利用者 ID でログインできる抜け道になる

- **`X-Forwarded-For` などを信用して、中継の向こうの本当の接続元で判定する** — 転送ヘッダはリクエストを送る側が自由に書ける。信用すると偽装で同じ PC になれる。
  転送ヘッダは「付いていたら同じ PC ではない」の向きにだけ使う

- **セッションの期限を長くしてパスワードの入力回数を減らす** — 初回のログインは残るので、「初回ログイン不要化」にならない。
  セッションは既に30日あり、ログアウトや別のブラウザで結局パスワードが要る

## Consequences

**フラグのあるアカウントには、同じ PC の誰でも入れる。** 同じ PC の別の Windows 利用者も、同じ利用者として動く他のプロセスも入れる（ブラウザを操作できれば）。
フラグは利用者が自分で付けるもの、という前提で受け入れる。

**管理者にフラグを付けると、管理者の操作もすべて同じ PC から誰でもできる。** 対象は待受の LAN 公開・TLS の設定、アカウントの追加・無効化、プラグイン設定。
クイックインストールはこれを受け入れて、パスワードを決めない手軽さを取る。気になる人は詳細設定で管理者にフラグを付けない。

**Android の同梱サーバにはフラグを付けない。** 同じ端末の別アプリがループバックに届くので、この ADR の前提が成り立たない。
仕組みとしては動いてしまうので、フラグを付ける入口（インストーラー・設定画面）の側で Android を対象にしない。

**開発中の画面と E2E は「同じ PC」に見える。** Vite の開発用プロキシは転送ヘッダを付けず Host も書き換えないので、開発中の画面からの要求は同じ PC の条件を満たす。
E2E はブラウザが gkill_server へ直接つながる（`playwright.config.ts` の baseURL。Vite の URL は疎通確認にしか使わない）ので、これも満たす。
E2E の利用者にはフラグが付かないので、ログインの挙動は変わらない。フラグを付けた E2E を足すときは、自動ログインが走ることを意識する。

**自動ログインの問い合わせはログインと別のレート制限の枠を使う。** ログイン画面を開くたびに1回走るので、ログインと同じ枠（15分に10回）に入れると、
ログイン画面を数回開くだけで手動でのログインまで止まる（E2E は1周でこの枠に当たる）。

**ログイン画面は、パスワード欄が空なら空文字のまま送る。** 以前は空欄を SHA-256("") にして送っており、サーバからは「パスワードなし」と区別できなかった。
空欄の送信を画面で止める検査も外した（フラグが無ければサーバが「ユーザIDかパスワードが違う」と答える）。

**クイックインストールの利用者は、パスワード未設定ではなく「誰も知らないパスワード」を持つ。**
今のログインは、リセット待ち（リセットトークンが付いた状態）の利用者を拒否する。パスワードなしの入口にリセット待ちの例外を足すより、
`setup`（ADR-1004）が乱数のパスワードを設定して捨てるほうが、ログインの必ず守る条件を崩さない。後でパスワードが要るようになったら、既存の再発行で決め直す。

**アカウントの欄を足すと、エラーも出ずに値が消える箇所が5つある。** `account.Account{...}` を項目ごとに組み直している箇所（初期の admin 作成・add_user・reset_password・set_new_password・update_account_status）で、
新しい欄をコピー忘れると、フラグが保存のたびに消える。例外もエラーも出ない。実装時に、コピー忘れがあれば失敗するテストを入れる。

**`session_is_local`（`IsLocalAppUser`）とは別物として扱う。** あれは「ログインした瞬間の接続元がループバックか」で、
サーバ上でファイルやフォルダを開く操作のゲートに使っている。パスワードなしの判定は、それより厳しい上の条件で行う。

**この ADR はまだテストで守られていない（未実装）。** 実装時に、上の「同じ PC」の条件の1つずつが欠けたリクエストで、パスワードなしが通らないことをテストで固定する。
対象は MCP の中継・転送ヘッダ付き・Host 違い・Sec-Fetch-Site 違い。あわせて、自動ログインの対象が0人・1人・2人のとき、ログアウト後のブラウザでの挙動も固定する。

## Evidence

実測なし — 脅威モデルからの判断（未実装）。

今の認証の形（コード由来）:
- `/api/login` はレート制限 → アカウント取得 → 無効化の拒否 → リセット待ちの拒否 → パスワードの確認の順で、セッションの期限は30日固定（`src/server/gkill/api/gkill_server_api/handle_login.go`）
- サーバは Cookie を発行しない。セッション ID は応答の本文で返し、クライアントの JS が `gkill_session_id` の Cookie（`SameSite=Lax`、HttpOnly なし）に書く
- CLI の `update_cache` / `add_tag` は、configs を直接書いて最小権限・5分の短命セッションを作る（`src/server/gkill/main/common/password_admin.go`）。このセッションは `IsLocalAppUser` を立てない（`src/server/gkill/main/common/password_admin_test.go` が固定）
- 初回登録画面への誘導は、信頼できるローカルの判定に加えて `Sec-Fetch-*` でブラウザのページ遷移だけに絞っている。スクリプトの fetch からはリセットトークンを取れない。この ADR の「ブラウザからの同一オリジンの要求」はこの前例に揃える

## Related tests

- `src/server/gkill/api/gkill_server_api/same_pc_login_test.go` — 「同じ PC」の条件を1つずつ欠いたリクエストが通らないこと、フラグのある利用者だけが同じ PC から空のパスワードで入れること（MCP の中継と同じ形のリクエストでは入れないこと）、リセット待ちは入れないこと、自動ログインが0人・1人・2人・同じ PC でないときに正しく振る舞うこと
- `src/server/gkill/api/gkill_server_api/handle_update_account_passwordless_local_login_test.go` — フラグの付け外しは管理者だけで、有効・無効の切り替えでフラグが消えないこと
- `src/server/gkill/api/gkill_server_api/account_flag_preserved_test.go` — `account.Account{...}` を組み直す箇所がすべてフラグをコピーすること（ソーススキャン）
- `src/server/gkill/mcp/forwarded_for_test.go` — MCP の OAuth がログインを中継するときに `X-Forwarded-For` を付けること
- `src/client/__tests__/unit/classes/explicit-logout-mark.test.ts` — ログアウトのフラグが `clear_browser_datas` でも残ること、ログアウトの全経路がフラグを書くこと、フラグがあれば自動ログインしないこと、問い合わせ中は入力欄とボタンを止めるフラグ（`is_logging_in`）が立ち、成功したら画面を移るまで下りないこと
- `src/server/gkill/dao/migration/migration_test.go` / `src/server/gkill/dao/account/account_schema_migration_test.go` — フラグの列を足す移行（account.db 1.1.0→1.2.0）
- `src/server/gkill/main/common/password_admin_test.go` — CLI のセッションが `IsLocalAppUser` を立てないこと
