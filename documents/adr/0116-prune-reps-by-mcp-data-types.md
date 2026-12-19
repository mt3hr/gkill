# ADR-0116: MCP の data_types は、その値を出しえない rep を検索の前に外すのにも使う

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-03 |
| Sources | `.claude/skills/gkill-mcp/SKILL.md`「`data_types` は検索する rep の選択にも使う（出しえない rep だけを外す）。」 |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/find_filter_data_types.go` |

## Context

MCP の `gkill_get_kyous` の `data_types` は、検索結果に後から掛ける絞り込み（`applyMCPDataTypesFilter`）だった。
git の記録だけ欲しい呼び出しでも、kmemo・IDF・ReKyou（→実データrepへのワード委譲）・プラグイン（stdio）まで
全部検索してから捨てていた。

グラスの音声アシスタントは「先週の gkill の修正」のように `query.words` + `data_types` + 期間で引く。
処理ごとの計測（`find_kyous done` の行）では、こうした検索の本検索のほとんどを、結果に1件も残らない
プラグインの rep が数秒ずつ使っていた。

## Decision

MCP のハンドラが展開済みの `data_types` を `FindQuery.RepSelectionDataTypes`（`json:"-"`）に載せ、
`FindFilter.FindKyous` が rep の選択（`selectMatchRepsFromQuery`）の後で、その値を1つも出しえない rep を
`MatchReps` から外す。その後の `applyMCPDataTypesFilter` は残す（返る記録を決めるのはこちら）。

rep が出しうる data_type は、rep 種別の一覧（`RepsOfKyouRepType` の振り分け）ごとの表と、プラグインの
manifest（`data_type` ∪ 型別の `provides`）から作る。data_type の一覧は `find.EntityDataTypeProjections` から引く
（表を2つ持たない。[ADR-0611](0611-one-table-not-two-forms.md)）。判定できないときは外さない。

## Rejected alternatives

- **`data_types` を `rep_types` にコピーする** — `rep_types` は Web の Mi 画面が頼る「タイプ系フィルタの和集合」で、
  `for_mi` などと和をとる。積として使うと意味が変わる。
  プラグインの data_type も `rep_types` の語彙に無い。

- **検索の後の絞り込みをやめて rep の絞り込みだけにする** — 1つの rep が複数の data_type を出す（Mi の5つの data_type、
  TimeIs の開始と終了、複数の種類を返すプラグイン）。rep 単位では絞りきれない。

- **rep の Go の型（インタフェースを満たすか）で種類を判定する** — 構造的型付けなので、`KmemoRepository` を
  埋め込んだ新しい種類の rep が kmemo として判定され、エラーも出ずに外れる。一覧（`KmemoReps` など）に入っていることが
  「その種類の rep」の定義で、`RepsOfKyouRepType` もそれで振り分けている。

- **プラグインは対象から外さない（manifest を信用しない）** — 遅いのはまさにプラグイン（1本ずつ stdio で数秒）で、
  外せなければ効果がほとんど無い。manifest の `data_type` と `provides` は「Kyou の data_type はこの値にすること」と
  作者に約束させている語彙で、守られないとクライアントの型別ビューも出ない。

- **どの rep も出さない値が混ざっても、分かる値だけで rep を絞る** — manifest に無い値を出すプラグインがあれば、
  その値で引いたときにプラグインごと消える。分からない値があるときはrep を絞らない（その要求は検索の後で絞るだけ）。

- **Web の `/api/get_kyous` にも掛ける** — Web には `data_types` が無い。画面は rep 名・`rep_types` で選ぶ。

- **SQL の WHERE に `DATA_TYPE` を足す** — rep ごとに data_type はほぼ固定（バインドした定数）なので、
  rep 単位で外せば同じ効果になる。Mi の各 SELECT の単位で外すのは別の変更で、今回は要らない。

## Consequences

- **`query.ids` があるときは rep を絞らない。** `collectMCPUnmatchedIDWarnings` は `data_types` で絞る**前**の結果と
  ID を比較するので、外した rep にある ID を「一致なし」と誤って警告する。ID 指定の検索は元々 ID の数ぶんしか触らない。
- 外した rep のプラグイン失敗の警告（`FindWarnings`）は出なくなる。その rep はどのみち結果に1件も寄与しない。
- **manifest の宣言と違う動きをするプラグインは気づかないうちに消える。** 宣言していない既知の data_type（例: `provides` に kmemo を書かずに
  `kmemo` の Kyou を出す）を出すプラグインは、その値で引いたときに外れる。テストで守れない（プラグイン作者側の約束）。
- rep 種別を足したら `repTypeEmittableEntities` にも足す。足し忘れは「表に無い rep」として残るだけで除外しすぎにはならないが、
  絞り込みが働かない（`TestRepTypeEmittableEntitiesCoversKyouRepTypes` が検出する）。
- cursor 頁の再検証（`revalidateMiEntriesAgainstOriginalWindow`）にも同じ指定が引き継がれる。外すのは出しえない rep だけなので、
  元の期間での代表の選び方は変わらない。

## Evidence

- 開発用の検証環境（実データのコピー、数十 rep・プラグイン十本ほど）で、語 + `data_types`（git_commit_log / kmemo /
  timeis）+ 期間の検索のサーバ側の所要時間は**数秒 → 1秒未満**（処理ごとの時間の行が Info に出なくなった。閾値は1秒）。
- 同じ環境で、測定用の質問セット（8問・各2回。問数はスクリプト由来）の返す ID 列・`total_count`・`remaining_count` は
  変更の前後で全部一致した（ADR-0115 の委譲の絞り込みと合わせて測った）。
- テスト: `data_types` の有無で結果が順序込みで一致することを、キャッシュ ON/OFF・語・除外語の組み合わせで確かめる。

## Related tests

- `src/server/gkill/api/find_filter_data_types_test.go`
- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_data_types_prune_test.go`
- `src/server/gkill/api/gkill_server_api/handle_get_kyous_mcp_v2_test.go`
