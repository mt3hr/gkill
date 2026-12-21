# ADR-0427: 支出の画面では「支出 / 収入」を選び、金額の符号はその選択だけで決める

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `src/client/classes/README.md`（`nlog-amount.ts`） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/nlog-amount.ts` / `src/client/pages/views/add-nlog-view.vue` / `src/client/pages/views/edit-nlog-view.vue` |

## Context

支出は、使ったお金をマイナスの金額で保存する。画面の説明は無く、「昼食 800」と入れると収入として保存され、
一覧では「↑」、集計では支出の合計と逆の向きになった。間違いに気づくのは集計を見たときになる。

## Decision

- 追加画面と編集画面に「支出」「収入」の切り替えを置く。追加画面では行ごとに選び、最初は「支出」。
- 保存する符号は切り替えだけで決める。欄に負の数を打っても絶対値として読み、二重に反転しない。
- 編集画面は、保存済みの金額を種類と符号の無い数に分けて出す。プラスだけを「収入」にし、0 は「支出」にする（一覧の ↑↓ と同じ分け方）。
- 保存形式・API・MCP・メモ帳・時計は変えない。使ったお金は今までどおりマイナスで書く。

## Rejected alternatives

- **入れた数の符号を自動で反転する（切り替えを置かない）** — 収入を書く方法が無くなる。
- **負の数を打ったら「収入」に切り替える** — 今まで `-800` と打っていた人の支出が収入になる。
- **保存形式を「金額と種類」に変える** — 保存済みの記録・集計の条件・メモ帳・MCP の全部を移行することになる。画面だけの問題に対して大きすぎる。
- **プラスを入れたら確認を出す** — 毎回の入力に1手増え、押し慣れて読まれなくなる。

## Consequences

- 画面とメモ帳で、同じ支出の書き方が違う。マニュアルのメモ帳の説明はマイナスのまま残す。
- 切り替えは入力欄より後ろに置いた。E2E はダイアログの入力欄を並び順で探している。

## Evidence

実測なし — 画面の入力方法だけの変更で、保存される値の形は変わらないため。

## Related tests

- `src/client/__tests__/unit/classes/nlog-amount.test.ts`
- `src/client/__tests__/unit/composables/add-views.test.ts`
- `src/client/__tests__/unit/composables/edit-views.test.ts`
