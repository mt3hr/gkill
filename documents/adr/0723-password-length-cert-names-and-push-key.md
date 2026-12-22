# ADR-0723: 新しく決めるパスワードは 8 文字以上、自己署名の証明書は名前の制約付き、通知の登録は今の公開鍵だけ

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | ユーザーレビュー（パスワードの長さの下限なし、自己署名の証明書の範囲が広い、使えない通知の登録、TCP 中継の注意書きなし） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/register-first-account-password.ts`（`MIN_PASSWORD_LENGTH`）/ `src/server/gkill/main/common/setup.go`（`setupMinPasswordLength`）/ `src/installer/windows/gkill.iss`（`AccountErrorPasswordTooShort`）/ `src/server/gkill/api/gkill_server_api/handle_generate_tls_file.go`（`selfSignedCertTemplate`）/ `src/server/gkill/api/gkill_server_api/handle_register_gkill_notification.go` |

## Context

レビューで次の4点が挙がった。

- パスワードに長さの下限が無く、1文字でも決められる。
- 「オレオレTLSファイル生成」の証明書は CA のフラグ付きで、名前の制約が無い。信頼済みのルートに入れたあと鍵が漏れると、どのサイトの証明書でも作れる。
- 通知の登録は、サーバの今の公開鍵と違う鍵でも受け付ける。送信は今の公開鍵の行にしか使わないので、届かない行が増える。
- 同じ PC の上で通信をそのまま中継して外へ公開すると、外からの接続も「この PC から」に見える。そのことがマニュアルに無い。

## Decision

- **新しく決めるパスワードだけ 8 文字以上にする**（初回登録・パスワードの再設定・インストーラー・`setup --account custom`）。サーバは SHA-256 しか受け取らないので、
  決める画面で見る。決めてあるパスワードでのログインは見ない（今の利用者が入れなくなるため）。空欄で「この PC からはパスワードなし」にするのは今までどおり。
  文字数はバイトではなく文字で数える。
- **自己署名の証明書は、名前を `localhost`・`127.0.0.1`・`::1` にし、同じ名前だけを許す名前の制約（critical）を付ける。** CA のフラグは残す
  （Android は CA でない証明書を CA 証明書として入れられない）。鍵のディレクトリは 0700 で作る。
- **通知の登録は、サーバの今の公開鍵と同じ鍵のときだけ受け付ける**（違えば `ERR000482`、409）。
- マニュアルのサーバ設定に、中継で外へ公開するときは「ローカルアクセスのみ許可」と「同じPCならパスワード不要」を外すよう1文書く。

## Rejected alternatives

- **ログインでも長さを見る**: 今の短いパスワードの利用者が入れなくなる。
- **証明書から CA のフラグを外す**: Android で信頼させられなくなる。名前の制約で同じ効果（ほかの名前を署名できない）が得られる。
- **中継を見分けて断る**: 転送ヘッダを付けない中継は見分けられない。設定を外すよう案内する。

## Consequences

- 8 文字より短いパスワードを使っている利用者は、そのまま使える。再設定するときだけ 8 文字以上が要る。
- 名前の制約の決まりで、`sub.localhost` のような `localhost` の下の名前は通る。ブラウザはそれもこの PC へ向けるので、なりすましには使えない。
- E2E のテスト用パスワードを 8 文字以上に変えた（`e2e-credentials.ts`）。

## Evidence

- 変更前の証明書は `IsCA: true`・`KeyUsageCertSign` で、名前の制約が無かった（`handle_generate_tls_file.go`）。

## Related tests

- `src/client/__tests__/unit/classes/register-first-account-password.test.ts` — 7 文字は `too_short`、8 文字と日本語 8 文字は通る
- `src/client/__tests__/unit/composables/register-first-account-view.test.ts` — 短いパスワードは欄の下に出してサーバへ送らない
- `src/server/gkill/main/common/setup_test.go` — `TestCheckSetupPasswordLength`
- `src/tools/__tests__/windows_installer.test.mjs` — インストーラーの長さの確認と7言語の文言
- `src/server/gkill/api/gkill_server_api/tls_self_signed_cert_test.go` — 名前と制約、漏れた鍵でほかの名前を署名しても信頼されない
- `src/server/gkill/api/gkill_server_api/gkill_server_api_test.go` — `TestHandleRegisterGkillNotification_RejectsOtherPublicKey`
