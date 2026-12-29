# ADR-0428: 詳細画面の Markdown のリンクは1クリックで開き、一覧の行ではダブルクリックのままにする

| | |
|---|---|
| Status | Superseded |
| Date | 2026-12-22 |
| Sources | `src/client/classes/use-idf-kyou-view.ts` の `onMarkdownContentClick`・`onMarkdownContentDblclick` / `documents/reverse/usecase.md` の「Markdown ファイル内の相対リンクから対象記録を開く」 |
| Supersedes | なし |
| Superseded-by | [ADR-0432](0432-list-rows-open-their-own-record.md) |
| Anchors | `src/client/classes/use-idf-kyou-view.ts` の `onMarkdownContentClick` の処理コメント |

## Context

Markdown ファイルの本文に出るリンクは、ダブルクリックでしか開かなかった。
シングルクリックは「ダブルクリックの1回目で新しいタブが開くのを防ぐ」ために止めていて、押しても何も起きない。
Enter キーで押したときも同じで、キーボードだけでは開けなかった。
見た目はふつうのリンクなので、利用者からは「リンクが壊れている」ように見える。

一覧の行では、1回のクリックが「その行を選ぶ」操作になっている。行のファイル本文は縮小して出していて、
リンクの文字が行の広い範囲を占めることがある。

## Decision

- **詳細画面（縮小していない表示）では、1クリックで開く。** ダブルクリックの2回目（`detail` が2以上）は無視し、二重に開かない
- **一覧の行（`is_image_request_to_thumb_size`）では今までどおりダブルクリックで開く。** 1クリックは行を選ぶだけにする
- **Enter キーで押したとき（`detail` が 0）は、行でも詳細画面でも開く**
- 修飾キーを押しながらのクリックは、今までどおりブラウザの動作（新しいタブで開くなど）に任せる

## Rejected alternatives

- **一覧の行でも1クリックで開く** — 行を選ぼうとして別の画面が開く。リンクだらけのファイルでは行を選べる場所が無くなる。
- **一覧の行ではリンクを無効にする** — 行からリンク先へ直接進む今の使い方ができなくなる。
- **ダブルクリックのまま、案内の文だけを足す** — ふつうのリンクと違う操作を覚えてもらうことになり、キーボードで開けないことも残る。

## Consequences

- 詳細画面では、リンクの文字を選ぼうとしてクリックすると開く。ふつうの Web ページと同じ
- 同じリンクでも、一覧の行と詳細画面で開き方が違う。違いはマニュアルの「記録の詳細」に書いた

## Evidence

実測なし — 画面での再現と、利用者の使い方からの判断。

## Related tests

- `src/client/__tests__/unit/composables/idf-kyou-view.test.ts`（詳細画面は1クリック、行はダブルクリック、Enter キー、二重に開かないこと）
