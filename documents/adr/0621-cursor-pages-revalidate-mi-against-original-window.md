# ADR-0621: カーソルで続きを読むページでは Mi の代表の行を元の期間で選び直す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-09-18 |
| Sources | MCP 実利用報告（limit 5 → 3 → 3 で読むと `remaining_count` が単調に減らない）。`.claude/skills/gkill-mcp/SKILL.md`「cursor で続きを取るページでは、Mi / MiReKyou の entry を元の期間で選び直す。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp.go`（`batch` の直後の再検証呼び出し）/ `src/server/gkill/api/gkill_server_api/get_kyous_mcp_helpers.go`（`revalidateMiEntriesAgainstOriginalWindow`） |

## Context

ADR-0604 の複合カーソルは「カーソル時刻を `CalendarEndTime` へ押し下げる」ことで
2ページ目以降の検索対象を縮め、1ページのために全期間を検索し直す事故（ADR-0603）を避けている。
その押し下げが **Mi の代表になる行を変える**ことが、実利用報告の非単調な残件数で表に出た。

- Mi rep の `FindKyous` は Include フラグに関係なくdata_type ごとの5行を UNION し、各 SELECT が**自分の時刻列**で期間フィルタされる
  （`mi_create` = CREATE_TIME、`mi_check` = UPDATE_TIME、`mi_limit` / `mi_start` / `mi_end`）
- `for_mi` 無しの検索は `replaceLatestKyouInfos` が `newestKyouEntry` で代表1件にまとめる。優先は `_start` の行 →
  DataType 辞書順なので `mi_check` < `mi_create`
- 1ページ目（期間は全期間）では、すべての Mi が `mi_check`（更新時刻）で出る
- 2ページ目（期間の上限 T < 更新時刻）では `mi_check` の行が期間外になって除外され、`mi_create`（作成時刻 ≤ T）が代表になって
  **カーソルより後ろに再出現**する。`len(batch)` が膨らんで `remaining_count` が減らず、返却にも同じ記録が
  別の `data_type` 名で重複する。カーソルが遡るほど該当 Mi が増えるので、報告でもページを進めるほど膨らんでいた

残件数は副作用で、実害は**同じ記録がページをまたいで重複する**こと（ADR-0604 の「重複ゼロ」の仕様違反）。
TimeIs は start / end が別 entry として両方残るので期間によって変わらない。`for_mi` 時は RelatedTime が`data_type` ごとの時刻へ上書きされ
再判定されるので同じく安定だが、対象には含めた。

## Decision

cursor ページでは、`batch`（カーソルスキャン後）の Mi / MiReKyou の entry を、**押し下げ前の検索条件 + その ID 群**で
`FindFilter.FindKyous` を再実行して選び直す。再実行結果の `(ID, DataType)` に無い entry は「元の期間での代表は
カーソルより上にあった＝返却済み」なので除外する。残件数・次カーソル・候補選定は除外した後の `batch` から計算する。
再実行に失敗したときはページを失敗させず、警告を1行足して `batch` をそのまま返す。

## Rejected alternatives

- **1件にまとめる処理を期間に左右されないようにする（代表を全部の data_type の行から選んでから期間で絞る）** — Web の rykv で「その日に作ったタスク」が
  消える。作成日を検索しても、代表が期間外の更新時刻（`mi_check`）になって出てこなくなる。利用者から見て分かる悪化。
- **押し下げをやめる** — ADR-0603 / 0604 が解消した「1ページのために毎回全期間を検索する」事故（ピーク十数GB、1ページ 2時間近く）へ
  逆戻りする。
- **Node（MCP サーバ）側で ID の重複を除く** — 前ページの ID を知らない（セッションをまたいで状態を持たない設計）。
  仮に持てても `remaining_count` は Go が数えるので直らない。
- **全部の data_type の行を別 entry として出す（1件にまとめる処理を外す）** — ADR-0610 で否決済み。`for_mi` なしの検索で1つの Mi が最大5件に増え、
  全クライアントの件数とページングが変わる。
- **`newestKyouEntry` の規則をハンドラへコピーして元の期間での代表を計算する** — 同じ規則が2か所に書かれる（ADR-0611）。
  `FindKyous` に IDs を渡せば「1ページ目と同じ規則で選んだ代表」がそのまま返る。

## Consequences

- cursor ページで Mi / MiReKyou が `batch` にあるときだけ、ID 群を絞った `FindKyous` が1回増える（Mi が無ければ増えない）。
  ID 群は他条件と AND されるので、元の期間の全件を引き直すことにはならない。
- 押し下げの意味は変わらない。再検証は Mi の ID 群だけが対象。
- 再検証に失敗すると**警告つきで**旧挙動（重複しうる）に戻る。何も知らせずに直らないままになることはない。
- 守れていないこと: TimeIs に `playing_time` を組み合わせた場合は `sortAndTrimKyousMap` が代表1件にまとめるが、
  `_start` 優先で start の行が期間内なら代表は同じ、期間外なら end も期間外なので再出現しない。理屈で安定と判断しており、
  テストでは固定していない。

## Evidence

- 報告値（全期間）: page1 5件で remaining は 5 減る → page2 3件では減らない → page3 3件でも 3 より少なくしか減らない
- 再現テスト（修正前）: kmemo N 件 + 完了済み Mi 数件（CREATE_TIME を古い側、UPDATE_TIME を全メモより新しい側）で
  page2 の remaining が page1 より増え、Mi の ID がページをまたいで2回返り、Σreturned が総件数を Mi の件数ぶん超える
- 修正後: remaining はページごとに limit ぶん単調に減り、Σreturned = 総件数、重複ゼロ。`for_mi` のページ送りでも重複ゼロ

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_v2_test.go`（`TestHandleGetKyousMCP_RemainingCountMonotonicAcrossPages` / `TestHandleGetKyousMCP_ForMiPagingDoesNotRepeatTasks` / `TestHandleGetKyousMCP_RemainingCountSemantics`）
- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_test.go`（`TestHandleGetKyousMCP_PagingDoesNotDropSameRelatedTime`）
