# ADR-0121: 記録の並び順は検索条件（FindQuery）に持ち、画面の切り替えは手元で並べ替える

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-19 |
| Sources | [ADR-0106](0106-find-query-null-semantics.md) / [ADR-0120](0120-semantic-search-threshold-and-visibility.md) / [ADR-0402](0402-insert-registered-kyou-locally.md) / [ADR-0621](0621-cursor-pages-revalidate-mi-against-original-window.md) / `.claude/skills/gkill-client-columns/SKILL.md` / `.claude/skills/gkill-find-query/SKILL.md` / `.claude/skills/gkill-mcp/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/find/kyou_sort_type.go`（値）/ `src/server/gkill/api/kyou_sort.go`（比べ方）/ `src/server/gkill/kyou_cursor/kyou_cursor.go`（ページの続きの位置）/ `src/client/classes/kyou-sort.ts`（画面の比べ方）/ `src/client/classes/use-rykv-columns.ts`（アイコン） |

## Context

検索結果は関連日時の新しい順だけだった。最近書いた記録・最近直した記録・意味の近い記録から見たいときに、API でも MCP でも画面でも並べ替えられない。

画面には、日時順を前提にした処理がいくつもある（記録の挿入・日付への移動・集計の期間・関連情報の「直前・直後」）。ADR-0118 はこれを理由に、意味検索でも日時順のままにしていた。

## Decision

[ADR-0118](0118-semantic-search-runs-in-process.md) の「並びは日時順のまま」を、次のように置き換える。

### `FindQuery` に `sort_type` を足す

- 値は `related_time_desc`（省略時）/ `related_time_asc` / `create_time_desc` / `create_time_asc` / `update_time_desc` / `update_time_asc` / `semantic_score`
- 同じ値どうしは、関連日時の新しい順 → ID → 種類で決める。1件ごとに必ず順番が決まるので、ページをまたいで重複も抜けも起きない
- 省略したときの並びは今までと1件も変えない。タスク画面の検索（`for_mi`）も、省略なら `mi_sort_type` の順のまま
- `semantic_text` が無いのに `semantic_score` を指定したら、MCP は断り、Web の API は関連日時順で返す（画面が「意味」をやめた直後の条件で検索を失敗にしない）
- 重複した行の除去は関連日時順が前提なので、除去してから並べ替える

### MCP のページの続き（cursor）は、並び順ごとに作る

- 省略時の並びは今までの形（RFC3339 | ID）のまま。発行済みの cursor も使える
- ほかの並び順では、並び順・条件から作ったハッシュ値（検索文・実際に使ったしきい値・件数の指定・モデルのバージョン）・並べ替えの値・ID を入れた形にする。条件を変えて使うと、先頭へ戻さずエラー（ERR000475）にする
- 作り方と読み方は `kyou_cursor` の1か所に置く。ページを縮める MCP 側の処理（`EnforceKyousSizeBudget`）も同じものを使う

### 画面は、一覧の下のアイコン1つで切り替える

- 押すたびに、関連日時 → 作成日時 → 更新日時 → 近さ（意味検索の列だけ）→ 最初、と切り替わる。どれも新しい順（近さは近い順）。アイコンを押していない列の並び順は、条件から自動で決める（[ADR-0128](0128-choose-sort-type-automatically.md)）
- **検索し直さず、手元の記録を並べ替えて先頭へ戻す。** 比べ方は Go と TypeScript の2か所にあるので、同じ表（`testdata/kyou_sort.json`）で両方を検査する
- 配列はその場で並べ替え、差し替えない。集計・カレンダーと、通信中の記録の再取得が、同じ配列を持っている
- 並び順は列の条件として保存する。開き直しても残り、共有ページと HTML 出力でも同じ並びになる。サイドバーには欄が無いので、条件を組み立て直すときは `inherit_result_options` で引き継ぐ
- 作成日時順・更新日時順のときは、その日時を行に出す。関連日時だけだと、並びの理由が分からない
- 出すのは rykv の列だけ（`is_show_sort_button`）。タスク画面とダッシュボードには出さない

### 日時順を前提にしていた処理

| 処理 | 直し方 |
|---|---|
| 日付への移動（`scroll_to_time`） | 指定の日時以前でいちばん近い行を、全部の行から探す |
| 記録の挿入（`compare_kyou_for_query`） | 列の `sort_type` の位置に入れる |
| 集計（Dnote） | 関連日時順に並べたコピーを渡す |
| 関連情報の「直前・直後」（`use-ryuu-item-view.ts`） | 選ぶ前に関連日時順へ並べる |
| 件数カレンダー | 日ごとに数えるだけなので直さない（並びに頼らないことをテストで固定） |

## Rejected alternatives

- **並び順を API の引数にして、検索条件に入れない** — 列・保存した検索条件・共有・HTML 出力のそれぞれに、並び順の保存先を別に作ることになる

- **アイコンを押すたびに検索し直す** — 同じ記録を並べ替えるだけに、数秒の検索を待たせる

- **画面の並べ替えをやめ、近さの表も持たない** — 上と同じく検索し直しが要る

- **画面で選べる値に古い順も入れる** — 1つのアイコンで切り替えるには多すぎる。古い順は API と MCP だけにした

- **Dnote・関連情報の側を、どの順でも動くように書き換える** — 集計の部品は数が多く、「先頭が最新」を前提にしたものが混ざっている。渡す前に並べるほうが、直す場所が1つで済む

- **並び順ごとのカーソルを作らず、件数で飛ばす（offset）** — ページの間に記録が増えると、重複や抜けが起きる

## Consequences

**省略時以外の並びの2ページ目は、期間への絞り込みで速くできない。** 関連日時順では、カーソルの日時より後を検索しないことで2ページ目以降が速い（ADR-0621）。作成日時順などでは毎回全体を検索して並べ替える。

**比べ方が2か所にある。** 片方だけ変えると、アイコンで並べ替えた一覧と、開き直した一覧の並びが変わる。共通の表のテストが失敗する。

**画面の関連日時順は、秒で比べる。** サーバの省略時の並びが秒までで比べて ID 順にしているため。

## Evidence

テスト由来: 共通の表は 8 行・7 通りの並び順で、同じ ID の行（打刻の開始と終了・タスクの作成と完了）と、値の同じ行を含む。

## Related tests

- `src/server/gkill/api/kyou_sort_test.go` / `src/client/__tests__/unit/classes/kyou-sort.test.ts` — 共通の表との一致
- `src/server/gkill/kyou_cursor/kyou_cursor_test.go` — cursor の読み書きと、条件が違うときに断ること
- `src/client/__tests__/unit/composables/rykv-column-sort.test.ts` — 検索し直さないこと、配列を差し替えないこと、検索中に押したとき、集計・日付への移動・カレンダー
- `src/client/__tests__/unit/composables/rykv-sidebar-mechanical-emission.test.ts` — 並び順を変えても機械的な再検索が起きないこと（rykv・mi の両方）
- `src/client/__tests__/unit/classes/exported-kyou-payload.test.ts` — HTML 出力で並べ替えても記録が欠けないこと
- `src/client/__tests__/e2e/rykv-columns.spec.ts` — 画面での切り替えと、開き直し
