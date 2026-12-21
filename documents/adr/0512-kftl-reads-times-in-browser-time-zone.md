# ADR-0512: メモ帳に書いた日時は、画面が送った時間帯で読む。送られなければサーバの時間帯

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | `src/server/gkill/api/kftl/README.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/kftl/kftl_statement.go` / `src/server/gkill/api/req_res/submit_kftl_text_request.go` / `src/client/classes/browser-time-zone.ts` |

## Context

メモ帳の解釈はサーバで行う（ADR-0507）。書いた「18:00」や「2026-03-15 10:00」はサーバの時間帯で読まれていたので、
旅行先のスマホや、時間帯の違う場所に置いたサーバへ書くと、画面で書いた時刻とずれた時刻で保存されていた。

## Decision

- 画面はメモ帳の解析と送信の要求に、ブラウザの時間帯の名前（`time_zone`。例 `Asia/Tokyo`）を付ける。
- サーバは解析の基準時刻をその時間帯で表し、書いた日時・日付だけの補い（0:00 / 23:59）・繰り返しの日付もその時間帯で読む。
- 送られない・読めない名前なら、今までどおりサーバの時間帯で読む（時計と MCP は送らない）。

## Rejected alternatives

- **時差（分）を送る** — 夏時間のある時間帯で、書いた日付と今日で時差が違うときに1時間ずれる。
- **画面で日時を UTC に直してから送る** — 解釈はサーバの1実装に寄せた（ADR-0507）。画面にもう1つ日時の読み方を持つことになる。

## Consequences

- 同じ文でも、送った端末の時間帯によって保存される時刻が変わる。書いた人の時計に合わせるための変更なので、そのままにする。

## Evidence

実測なし — 読み方の時間帯を変えただけのため。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_submit_kftl_text_test.go`（`TestHandleSubmitKFTLText_TimeZone`）
- `src/server/gkill/api/kftl/kftl_schedule_field_time_test.go`（`TestParseScheduleFieldTime_UsesBaseLocation`）
