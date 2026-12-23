# ADR-0402: 記録の追加は列を再検索せず、その1件をクライアントで判定して差し込む

| | |
|---|---|
| Status | Accepted |
| Date | 2026-08-16 |
| Sources | `c1fbc9de` / `6c4bdfd9` / `6ee545b3` / `.claude/skills/gkill-client-columns/SKILL.md`「記録の追加は再検索せず、その1件を列へ差し込む」節 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/kyou-local-insert.ts` |

## Context

記録を1件追加するたびに、開いている全列の再検索が走っていた。実データは数十万件規模なので、メモを1行書くたびに全件検索が列の数だけ飛ぶ。

## Decision

追加系ビューは `registered_kyou` だけを出し、受け取る側（`use-registered-kyou-local-insert.ts`）が**その1件を列の条件に照らしてその場で差し込む**。`requested_reload_list` は「サーバが Kyou を返さなかった」ときの場合だけ使う。

判定と整列は純関数 `classes/kyou-local-insert.ts` にあり、判定の規則は `server/gkill/api/find_filter.go` のコピー。

## Rejected alternatives

- **追加のたびに再検索する（改修前）** — 数十万件規模の検索が列の数ぶん飛ぶ。

- **サーバに「この Kyou はこのクエリに一致するか」を問い合わせる** — 通信が増えるうえ、`/api/get_kyou` は `FindQuery` を受けない。エンドポイントを足すと、判定の実装がサーバ・クライアントの2箇所になる。

- **クライアントで全条件を判定できることにする** — **できない条件がある。** 本文検索・TimeIs・地図・playing・画像のみ・`rep_types`（rep_name→rep_type の対応表がクライアントに無い）。**これらを使う列だけ従来どおり再検索する。** 判定を足すときは「判定できないものを判定できると誤って宣言しない」ことがすべてで、誤ると例外もエラーも出ずに、一致しない行が出る。

- **差し込み先の配列を作り直す（copy-on-write）** — `focused_kyous_list` は `match_kyous_list[focused_column_index]` への**エイリアス**なので、参照ごと差し替えると件数カレンダーや Dnote とつながりが切れる。数十万件のコピーも避けられる。**in-place `splice`** にする。

- **`add_*` の応答をそのまま列へ入れる** — 応答は **クラスのインスタンスに変換していない JSON**（`related_time` が文字列、`clone()` も無い）。受け取る側で必ずインスタンスに変換する。

## Consequences

並び順の規則が2つ要る。非mi は `RelatedTime` 降順（**`.Unix()` 相当に秒へ切り捨ててから**比較。ミリ秒のままだと同一秒の隣接行で位置がずれる）、mi はソート基準の時刻の昇順で未設定は末尾。

mi の「未設定」は `typed_mi` ではなく **`data_type` のサフィックス**で判定する。一覧の既存行は `typed_mi` が未ロードなので、`typed_mi` を要求する比較子は既存行に対して正しく働かない。

Dnote は命令的 reload なので配列を触るだけでは追随しない。明示的に呼び直すこと。

KFTL は送信全体を tx で包むが、**tx 中の `add_*` は `added_kyou` を返せない**。リクエストクラスが id だけ積み（`get_result_kyou_ids()`）、`commit_tx` の**あと**に `get_kyou` で引いてから emit する。

判定の規則が Go 側と**2箇所**になるので、`kyou-local-insert-mi-parity.test.ts` を `find_filter_mi_test.go` と対にしてある。

**2026-12-13 追記:** 判定できない列と、引き直せなかったとき（`requested_reload_list`）の再検索は、[ADR-0424](0424-do-not-research-columns-on-added-kyou.md) でやめた。
いまは再検索せず、再読込を促す通知を出す。その場で差し込む処理そのものはこの ADR のまま。

**2026-12-24 追記:** 記録を**更新**したときも、打刻とタスク（MiReKyou を含む）は同じ組み立て方で一覧の行を作り直す（`replace_kyou_rows`）。
詳しくは [ADR-0424](0424-do-not-research-columns-on-added-kyou.md) の同じ日の追記。

## Evidence

実測なし — 構造からの判断（数十万件規模の再検索を、1件の判定に置き換える）。

## Related tests

- `src/client/__tests__/unit/classes/kyou-local-insert.test.ts`
- `src/client/__tests__/unit/classes/kyou-local-insert-mi-parity.test.ts`（Go の `find_filter_mi_test.go` と対）
- `src/client/__tests__/unit/composables/registered-kyou-local-insert.test.ts`（rykv・mi 両方でパラメタライズ）
- `src/client/__tests__/unit/kftl/kftl-submit-emits.test.ts`
- `src/server/gkill/api/find_filter_mi_test.go`
