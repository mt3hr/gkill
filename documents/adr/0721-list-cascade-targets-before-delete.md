# ADR-0721: 削除の確認画面は、消えるものを専用の読み取り API で調べて見せる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | [ADR-0636](0636-cascade-delete-on-the-server.md)（連鎖削除はサーバの1実装） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/usecase/cascade_delete.go`（`FindDeleteKyouCascadeTargets`）/ `src/server/gkill/api/gkill_server_api/handle_get_delete_kyou_cascade_targets.go` / `src/client/classes/use-confirm-delete-kyou-view.ts` |

## Context

記録を消すと、付けたタグ・テキスト・通知と、その記録を参照しているリポスト・リポストタスクも消える。
確認画面はそれを知らせず、元のメモを消しただけのつもりでタスクまで無くなっていた。
画面から元に戻せないことも、削除が終わったことも表示していなかった。

## Decision

- 消えるもの（起点以外）の一覧だけを返す `/api/get_delete_kyou_cascade_targets` を足す。何も書き込まない。
- 探索は削除と同じ関数（`discoverCascadeDeleteTargets`）を使う。断る条件とエラーコードも同じにする。
- 確認画面は開いたときにこれを呼び、種類・件数・中身（タグ名・テキストの本文・ボード名など）を出す。調べ終わるまで「削除」は押せない。
- 調べるのに失敗したら、そのことを出したうえで削除はできるようにする。
- 「画面からは元に戻せません」を必ず出す。削除のあとは、サーバの完了メッセージを画面に出す。

## Rejected alternatives

- **`/api/delete_kyou_cascade` に「調べるだけ」の引数を足す** — 引数を知らない古いサーバは、無視してそのまま消してしまう。
- **画面側で参照をたどる** — ADR-0636 でサーバの1実装へ移したものを、もう1つ作ることになる。見せたものと消えるものが食い違う。
- **件数だけを出す** — 「1件」では、消えて困るものかどうかを判断できない。
- **画面に「元に戻す」を足す** — 連鎖で消したものをまとめて戻す仕組みが要る。今は消す前に範囲を見せるところまでにする。

## Consequences

- 確認画面を開くたびに、参照元の探索が1回増える。
- 見せてから消すまでの間に足されたタグやリポストは、一覧に無くても消える。削除は押した時点で探し直す。
- MCP の `gkill_delete_kyou` は変えていない。消したものは応答の `deleted` に入る。

## Evidence

実測なし — 探索は削除で毎回行っているものと同じで、確認画面を開いたときに1回増えるだけのため。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_delete_kyou_cascade_test.go`（`TestHandleGetDeleteKyouCascadeTargets_MatchesWhatIsDeleted`）
- `src/client/__tests__/unit/classes/use-confirm-delete-kyou-view.test.ts`
- `src/client/__tests__/unit/classes/cascade-delete-kyou.test.ts`
