# ADR-0234: 新しく作ったアカウントの集計ビューには、支出・収入・気分の定義を最初から入れる

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | `src/server/gkill/api/gkill_server_api/new_account_dnote.go` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/server/gkill/api/gkill_server_api/new_account_dnote.go` / `src/server/gkill/api/gkill_server_api/handle_add_account.go` |

## Context

集計ビューの定義（`DNOTE_JSON_DATA`）は最初は空で、新しいアカウントで開くと空のタブが1つあるだけだった。
何を集計できるのかが分からず、自分で条件を組むまで何も表示されない。

## Decision

- アカウントを作るとき（`/api/add_user`。インストーラーもこれを使う）と、初めて起動したときの admin に、
  支出・収入・気分の集計項目と、支出の店ごとの内訳を入れる。題名はアカウントを作った人の言語で入れる（admin は ja）。
- デフォルト値（`null`）は変えない。今いる利用者の集計は変わらない。

## Rejected alternatives

- **デフォルト値を変える** — デフォルト値は「その端末の設定がまだ無い」ときにも使われるので、今いる利用者にも入る（ADR-0423 と同じ理由）。
- **画面で、定義が空なら例を出す** — 定義を空にした利用者にも、消したはずの例が出続ける。

## Consequences

- 題名は保存される文字列なので、あとから言語を変えても変わらない。利用者が名前を変えたり消したりしてよい。
- 初めて起動したときの admin は言語が分からないので日本語で入る。

## Evidence

実測なし — 新しいアカウントの設定の初期値だけの変更のため。

## Related tests

- `src/server/gkill/api/gkill_server_api/new_account_dnote_test.go`
