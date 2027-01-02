# ADR-0720: 渡す位置情報は、期間の指定が無ければ記録の期間に絞り、HTML 出力では最初はオフにする

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `src/server/gkill/api/gkill_server_api/kyou_bundle_collector.go`（`findBundleGPSLogs`） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/kyou_bundle_collector.go` / `src/client/classes/use-export-kyou-html-view.ts` |

## Context

共有ページと HTML 出力は、同じ処理（`collectKyouBundle`）で位置情報を集める。検索条件に期間が無いと、
`GetGPSLogs` へ開始も終了も渡さず、「全部」の意味になっていた。記録を数件だけ渡したつもりでも、
持っている位置情報の全期間分が相手に渡る。HTML 出力では、位置情報のチェックが最初から入っていた。

位置情報からは住んでいる場所や通っている場所が分かり、渡したファイルは取り戻せない。

## Decision

- 期間の指定が無いときは、渡す記録の関連日時のいちばん古い日の始まりから、新しい日の終わりまでに絞る。
  記録が0件なら位置情報も0件にする。
- 開始か終了のどちらかがあるときは、その指定に従う（今までどおり）。
- HTML 出力の「位置情報」は、最初はオフにする。

この期間の中でも、時間帯・状況・場所の条件に合わない位置は渡さない（[ADR-0436](0436-narrow-map-positions-by-find-query.md)）。
開始か終了の片方だけが決まっているときは、無い側を渡す記録の日で決める。

## Rejected alternatives

- **期間が無いときは位置情報を渡さない** — チェックを入れたのに出ない理由が分からない。
- **記録の時刻の前後だけに絞る** — その日の移動が途切れ途切れになり、地図の軌跡として読めない。
- **期間を `GetGPSLogs` へ渡して絞る** — 期間つきの読み方は1日ずつファイルを探す。関連日時の年が 1 年の記録が
  1件あるだけで、2000 年分の日付を探しに行く。全部読んでから絞れば、日付に左右されない。

## Consequences

- 記録の日付が離れていれば、そのあいだの日の位置情報も入る（1月と12月の記録だけでも、その1年分）。
- 期間の無い条件で作ってあった共有は、このバージョンから位置情報の範囲が狭くなる。

## Evidence

実装の前に `TestHandleGetSharedKyous_LocationsWithoutPeriodStayInKyouPeriod` を実行し、期間の無い共有で
記録の無い日の位置情報まで返ることを確かめた（テスト）。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_shared_kyous_time_only_test.go`
- `src/client/__tests__/unit/composables/export-kyou-html-view.test.ts`
