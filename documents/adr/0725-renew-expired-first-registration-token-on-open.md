# ADR-0725: 初回登録のリセットトークンが期限切れなら、同じ端末からトップを開いたときに出し直す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-30 |
| Sources | `.claude/skills/gkill-go-backend/SKILL.md`「初回登録の期限切れのトークンは、同じ端末から開いたときだけ出し直す」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/utils.go` の `ifRedirectResetAdminAccountIsNotFound` と `renewExpiredFirstRegistrationToken` のコメント |

## Context

初回起動で作る `admin` のリセットトークンには期限（72時間。仕様の定数 `account.PasswordResetTokenTTL`）がある。
作るのはアカウントが1件も無いときだけで、再起動しても出し直さない。一方、トップを開いたときに登録画面へ送る処理は期限を見ていなかった。

そのため、初回登録をしないまま期限が過ぎると、登録画面は開くのに、登録ボタンを押すと ERR000408
（有効期限が切れています。管理者に再発行を依頼してください）になる。初めて使う人には、依頼する管理者がいない。
PC なら `gkill_server reset_password admin` で出し直せるが、APK の利用者には実行する手段が無く、先へ進めなかった。

## Decision

初回登録がまだ（アカウントが `admin` だけで、パスワードが未設定）で、トークンが期限切れなら、
**同じ端末から直接トップなどの画面を開いたとき（`isTrustedLocalRequest`）に出し直してから登録画面へ送る。**
期限内のトークンは変えない。出し直しは1件ずつ順に行い、ロックを取ってから読み直す。

## Rejected alternatives

- **起動のときに出し直す** — 起動したまま期限が過ぎた場合に直らない。別の端末から始める人のために標準出力へ出す URL も、起動のたびに新しい期限で有効になる。
- **初回登録のトークンに期限を付けない** — 標準出力やログの保存先に残った URL が、登録が済むまでずっと使える。期限切れの後に使えるのを、同じ端末から開いた人だけに限りたい。
- **Android のアプリが `reset_password` を実行する**（[ADR-1106](1106-android-password-setup-dialog-from-server-output.md) と同じ方法） — PC でも起きる問題なのに Android しか直らない。Go の出力と Kotlin の読み取りの対応も1つ増える。
- **登録の API（`/api/set_new_password`）で期限切れを許す** — ログインしていなくても、別の端末からでも呼べる API なので、期限の意味が無くなる。
- **開くたびに出し直す** — 先に開いた登録画面と、標準出力に出した URL が使えなくなる。

## Consequences

- 登録が済むまでは、gkill を動かしている端末を使える人なら、期限に関わらず `admin` を登録できる。期限内は前から同じだった。登録が済めば（アカウントが増えるか、パスワードが決まれば）出し直さない。
- 別の端末から開いたときと、転送ヘッダの付いた要求では、出し直しも転送もしない。標準出力に出した URL の期限は今までどおりで、切れたら `reset_password` を使う。
- 出し直しは「同じ端末からの直接の要求か」の判定の**後**に置く。前に置くと、画面には何も出ないまま、外からの要求で DB が書き換わる。
- 動作確認のための `GET /` でも、同じ端末からなら出し直す。
- 登録画面を開いたまま期限が過ぎた場合は、登録ボタンで ERR000408 になる。トップを開き直せば進める。
- 出し直しに失敗したときは Error のログを残し、古いトークンのまま登録画面へ送る（登録のときに期限切れだと分かる）。

## Evidence

使い捨てのホームを作り、期限を過去の日時に書き換えて、ブラウザで確かめた。直す前は、再起動しても同じトークンのままで、登録すると ERR000408 になった。
直した後は、登録でき、別のブラウザからそのアカウントでログインできた。出し直したトークンは、ログにも標準出力にも出なかった。
Windows の dev での確認で、Android の実機ではしていない。

## Related tests

- `src/server/gkill/api/gkill_server_api/first_registration_redirect_test.go`
- `src/server/gkill/api/gkill_server_api/handle_set_new_password_test.go` — 期限切れのトークンでは今までどおりパスワードを決められないこと
