# ADR-0425: 保存済みの列の条件へ、保存した後に増えたタグを足す — 保存時のタグ一覧を隣のキーに持つ

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-15 |
| Sources | `.claude/skills/gkill-client-columns/SKILL.md`「保存済みの列の条件へ、保存した後に増えたタグを足す」 / [ADR-0404](0404-add-unknown-tag-to-column-filter.md)（その場で作ったタグだけを足す対症療法と、残った問題） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/saved-column-tag-reconcile.ts` の doc コメント / `src/client/classes/api/gkill-api.ts` の `set_saved_column_known_tag_names` / `submit_kftl_text` / `delete_updated_gkill_caches` |

## Context

rykv / mi のデフォルトの条件は「タグで絞らない」を `tags = null` ではなく、**その時点の初期チェック済みタグの列挙**として作る（`generate_default_query_for_rykv` / `_for_mi`）。列の条件は localStorage にそのまま残るので、**保存した後に増えたタグの付いた記録は、その列に1件も出ない**。タグが1つも無い時期に作った列は `["no tags"]` だけのまま固定され、エラーも警告も出ない。

ADR-0404 はこのうち「利用者がその場で作ったタグ」だけを救い、他の端末・MCP・メモ帳で作ったタグと過去に作ったタグを「保存データに区別できる情報が無い」として残していた。

ユーザテストで、新しいアカウントの詳細表示が `["no tags"]` だけのまま固定され、「クリア」して再読込しても戻る、と報告された。調べると原因がもう1つあった。**タグ名一覧（`/api/get_all_tag_names`）は Service Worker のキャッシュから読み、そのキャッシュを捨てるのは `add_tag` だけだった。** メモ帳の「。タグ」はサーバ側で付くので捨てられず、タグツリーが古いまま残る。「クリア」が作り直すデフォルトの条件もそのツリーから作るので、`["no tags"]` に戻る。

## Decision

2つとも直す。

1. **タグ名一覧のキャッシュを、タグが増えうる経路で捨てる。** `submit_kftl_text` は成功したら捨てる。`delete_updated_gkill_caches`（検索の前に毎回走り、前回以降に更新された ID をサーバに聞く）は、更新があれば捨てる。他の端末・MCP・CLI で増えたタグも、次の読み込みでツリーに載る。
2. **列の条件と一緒に「保存した時点のタグ名の一覧」を保存し、復元するとき保存後に増えたタグだけを足す。** 一覧は列の条件の隣のキー（`rykv_find_kyou_querys_known_tag_names` / `mi_…`、枝番の規則も同じ）に置く。足すのは「今のツリーで初期チェックが付いていて、保存時の一覧に無かったタグ」だけで、保存時の一覧にあったタグは利用者が外したのかもしれないので足さない。これで ADR-0404 が「区別できない」とした2つが区別できる。
   - `tags === null`・`tags_and === true` の列は触らない（ADR-0404 と同じ理由。AND に足すと列が丸ごと消える）。
   - 一覧をまだ持たない旧データは、`tags` がちょうど `["no tags"]` の列だけを固定されたものとみなして補う。それ以外は長く使っている利用者の絞り込みかもしれないので触らない。
   - HTML 出力（共有用の API を継ぐ）は `frozen` を返し、埋め込んだ列を書き換えさせない。

## Rejected alternatives

- **デフォルトを `tags = null` にする（本命）** — 強制非表示タグの意味が `query.tags` の中身に依存しているので（その場で差し込む処理の「チェックされていなければ隠す」）、Go とクライアントで同じ規則になるように作り直す大きな変更になる。ADR-0404 と同じ判断で今回は採らない。プラグインの Kyou のタグはこの方式でも救えない。
- **一覧を FindKyouQuery のフィールドに入れる** — サイドバーの `generate_query` は同期済みのクエリを何も変えずに返さなければならず（`rykv-sidebar-mechanical-emission.test.ts`）、新しいフィールドを通す負担が要る。列の条件の外に置けば、検索・サイドバー・サーバへ一切渡らない。
- **旧データの列も全部補う** — 長く使っている利用者が外したタグまで戻ってしまう。区別がつかない旧データでは、明らかに固定された形（`["no tags"]` だけ）しか触らない。
- **起動時にタグ名一覧を毎回 `force_reget` で取る** — 更新が無いときも通信が1回増える。更新の有無はすでに `delete_updated_gkill_caches` が聞いているので、その仕組みを使う。

## Consequences

ADR-0404 の「この修正では直らないもの」のうち、他の端末で作られたタグと過去に作ったタグは、次の読み込みで列に足される。タグが増えたことをキャッシュの破棄で知るのは**次の検索の前**なので、他の端末で増えたタグがツリーと列に載るのは、増えた後の2回目の読み込みになることがある。

プラグインの Kyou のタグ（ツリーに載らないもの）は救えない。保存時の一覧を書く前に保存された列で、`["no tags"]` 以外の形で固定されているものも救えない（利用者がクリアすれば直る。クリアで作り直すデフォルトの条件は、もう古いツリーから作られない）。

## Evidence

実測なし — 決定可能性からの判断（保存時の一覧があれば「増えた」と「外した」は区別できる）。症状はユーザテストの報告と、dev での再現による。

## Related tests

- `src/client/__tests__/unit/classes/saved-column-tag-reconcile.test.ts`
- `src/client/__tests__/unit/composables/rykv-view-initial-load.test.ts` / `mi-view-initial-load.test.ts`（復元時の補正。rykv と mi の対）
- `src/client/__tests__/unit/api/delete-updated-gkill-caches.test.ts`（更新があればタグ名一覧のキャッシュも捨てる）
- `src/client/__tests__/unit/api/gkill-api.test.ts`（`submit_kftl_text` のキャッシュ破棄・保存時の一覧の読み書き）
- `src/client/__tests__/unit/api/exported-kyou-api.test.ts`（出力 HTML は `frozen`）
