# ADR-0128: 画面の列の並び順は条件に合わせて自動で決め、利用者が選んだら変えない

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-20 |
| Sources | [ADR-0121](0121-kyou-sort-type-in-find-query.md) / [ADR-0126](0126-similar-records-are-a-search-condition.md) / `.claude/skills/gkill-client-columns/SKILL.md` / `.claude/skills/gkill-find-query/SKILL.md` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/api/find_query/kyou-sort-type.ts`（決め方）/ `src/client/classes/use-rykv-columns.ts`（アイコンで選んだとき） |

## Context

[ADR-0121](0121-kyou-sort-type-in-find-query.md) では、画面の列はいつも関連日時の新しい順で始まり、近い順で見るにはアイコンを何度か押す必要があった。

意味で探したときに見たいのは、近い記録から先になる。件数の上限が無い（[ADR-0120](0120-semantic-search-threshold-and-visibility.md)）ので、
関連日時順のままだと、近い記録が長い一覧の中に埋もれる。

## Decision

### 利用者が選んでいなければ、条件から決める

| 条件 | 並び順 |
|---|---|
| 「意味」か「類似」で探している | 近い順 |
| それ以外 | 関連日時の新しい順 |
| タスクの画面で、並び順の欄を標準（開始日時）から変えている | 欄で選んだ順。「意味」「類似」でも変えない |

「意味」から「And」へ切り替えれば関連日時順に戻り、もう一度「意味」にすれば近い順になる。

### 利用者が選んだことを、条件に持つ

`FindKyouQuery.is_sort_type_selected`。並び順のアイコンを押したときに立て、それからは条件を変えても並び順を変えない。列の条件と一緒に保存する。

- 近い順を選んだ列で「意味」「類似」をやめたときだけは外す。その順では並べられなくなる
- 並び順を決めるのは `normalize_result_options` の1か所。条件を組み立てる所と、保存した条件を読む所の両方がここを通る
- この項目が無いころに保存した条件は、関連日時順でない並び順が入っていれば、利用者が選んだものとして扱う
- サーバはこの項目を読まない。渡された `sort_type` のとおりに並べる

### API と MCP の、省略したときの並びは変えない

省略時は今までどおり関連日時の新しい順。つないだ AI や自作の道具が頼っている並びと、ページの続きの位置が変わらないようにする。

## Rejected alternatives

- **サーバで、省略時の並びを条件によって変える** — 画面のほかに、MCP のページ送りと既存の利用者の道具の結果が変わる

- **`sort_type` を null にして「自動」を表す** — 並び順を読む所の全部に、null のときの決め方が要る。決めた後の値を持っておけば、読む側は今までと同じでよい

- **近い順に変わったときだけ、前の並び順を覚えておいて戻す** — 利用者が選んだものか自動で変わったものかを、結局は別に持つことになる

## Consequences

**条件を組み立てる処理を足すときは、`inherit_result_options` か `normalize_result_options` を最後に呼ぶ。** 呼び忘れると、探し方を変えても並び順が前のままになる。
機械的な作り直しで並び順だけが変わると、開いただけで検索がもう一度走る。

## Evidence

なし。

## Related tests

- `src/client/__tests__/unit/classes/kyou-sort.test.ts` — 条件ごとの並び順、選んだ後に変えないこと、保存した条件の読み方
- `src/client/__tests__/unit/composables/rykv-sidebar-mechanical-emission.test.ts` — 作り直しても条件が変わらないこと（rykv・mi の両方）、探し方を切り替えたときの並び順
- `src/client/__tests__/unit/composables/rykv-column-sort.test.ts` — アイコンで選んだときの保存
- `src/client/__tests__/e2e/semantic-search.spec.ts` — 意味検索をすると近い順になること
