# ADR-1106: Android は同梱サーバの標準出力からパスワードが未設定の利用者を読み取り、決め直す画面をアプリが開く

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-30 |
| Sources | `.claude/skills/gkill-mobile/SKILL.md`「パスワードが未設定の利用者がいれば、決め直す画面をアプリが開く」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/android/app/src/main/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/PasswordSetupLines.kt` の `PasswordSetupLineReader` の KDoc / 同じ場所の `MainActivity.kt` の `buildGkillResetPasswordArgs` / `src/server/gkill/api/gkill_server_api/close.go` の `printInitialSetupURLs` のコメント |

## Context

v1.1.6 以前のデータを移行すると、全員のパスワードが無効になる（[operations-guide](../reverse/operations-guide.md) の「データの移行」）。
決め直す画面の URL は、サーバを起動したときに標準出力へ出るだけで、API の応答や画面には出さない（URL を知っている人はパスワードを決められるため）。

APK の利用者は標準出力を見られない。`MainActivity` は起動行を探すために読んでいるが、画面にも logcat にも出さない。
`gkill_server reset_password` を実行する手段も無い。利用者が2人以上（`admin` と自分）いると初回登録の画面へも進まないので、
ログイン画面に「パスワードリセットを完了してください」と出たまま、スマートフォンだけでは先へ進めなかった。記録は消えないが、見る方法が無い。

## Decision

- アプリが標準出力の「パスワードが未設定のアカウントがあります。」から終わりの罫線までを読み取り、利用者を選ぶダイアログを出す。
  選ぶと、その利用者のパスワードを決める画面を WebView で開く。1人ぶんで閉じ、残りは次の起動でもう一度出る。
- 開くのは、起動したサーバと同じオリジン（localhost）の `/set_new_password` で、`reset_token` と `user_id` があるものだけ。
- URL の期限（72時間。仕様の定数 `account.PasswordResetTokenTTL`）が切れた利用者は、アプリが同梱の `gkill_server reset_password -- 〈利用者 ID〉` を実行し、出し直した URL を開く。
- 見出しが違う初回起動（アカウントが `admin` だけ）の区間は読まない。トップを開けば初回登録の画面へ進む。
- 未設定の利用者がいたことを端末に保存し、次に起動したときは、動作中のサーバを使い回さずに起動し直す。
- リセットトークンを含む行は、異常終了のときに logcat へ出す直近の行にも残さない。

## Rejected alternatives

- **ログイン画面や API の応答に URL を出す** — ログインしていない人が URL を受け取れる。LAN に公開しているサーバでは、ほかの端末からほかの人のパスワードを決められる。
- **移行のときに、Android ではパスワードを無効にしない** — 古い形の保存値は、それ自体でログインできる。無効にしている理由は Android でも同じで、`/sdcard/gkill` は権限を持つほかのアプリからも読める。
- **起動したら最初の利用者の画面を自動で開く** — `admin` が先に出ることがあり、どちらのパスワードを決めているのか分からない。
- **標準出力の全行を画面に出す** — 利用者が長い URL を探してコピーすることになる。トークンが画面のコピーやスクリーンショットに残る。
- **サーバに Android 用の出力形式や API を足す** — 起動行（[ADR-1104](1104-android-server-follows-server-config.md)）と同じやり方で足りる。形は両方の言語のテストで固定する。
- **資料に「PC へデータをコピーして `reset_password` を実行する」と書くだけにする** — PC を持っていない人は復旧できない。

## Consequences

- 端末を操作できる人は、期限が切れた後でも、未設定の利用者のパスワードを決められる。`/sdcard/gkill` を読める端末の持ち主を信頼する前提で受け入れた。パスワードを決めた利用者はダイアログに出ない。
- 見出し・利用者の行・期限切れの行・罫線の形を Go 側だけ変えると、**エラーも出ずに** ダイアログが出なくなる。Go と Kotlin の両方のテストが同じ形を固定する。
- 未設定の利用者が残っている間は、起動するたびにダイアログが出て、サーバも毎回起動し直す。使わない利用者でも、パスワードを決めれば出なくなる。
- 初回登録をしないまま期限が過ぎた場合は、アプリでは扱わない（見出しが違うので読まない）。トップを開いたときにサーバが出し直す（[ADR-0725](0725-renew-expired-first-registration-token-on-open.md)）。

## Evidence

コードを読んでの判断と、x86_64 のエミュレータでの確認。架空のホームに、期限内の `admin` と期限切れの `testuser` を用意し、
両方のパスワードを決め直してログインできること、logcat にトークンが出ないこと、未設定の利用者がいなければダイアログが出ないことを見た。
エミュレータでは同梱サーバがアプリの中で動かないので、サーバと `reset_password` は adb のシェルで動かし、アプリにはその実際の出力を渡した。
arm64 の実機と、v1.1.6 のデータからの更新を通した確認は、この ADR を書いた時点ではしていない。

## Related tests

- `src/android/app/src/test/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/PasswordSetupLinesUnitTest.kt`
- `src/android/app/src/test/java/com/gkill_android/mobile_app/src/gkill/mt3hr/gkill/MainActivityUnitTest.kt` — `resetPasswordArgs_putUserIdAfterDoubleDash` / `passwordSetup_doesNotLogResetToken` / `passwordSetup_restartsServerWhilePending`
- `src/server/gkill/main/common/print_started_message_test.go` — `TestPrintStartedMessagePrintsPasswordSetupLinesForAndroid`
