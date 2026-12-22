# ADR-0724: 共有の入口は、ページ遷移では保存せず、画面で確認してから保存する

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-22 |
| Sources | ユーザーレビュー（ほかのサイトから共有の入口で記録を足される恐れ） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/serviceWorker.ts`（`/share-target` のハンドラ）/ `src/client/classes/share-target-dedup.ts`（`may_save_shared_request`・`SHARE_PENDING_CACHE_KEY`）/ `src/client/classes/use-saihate-page.ts`（`share_result=confirm`） |

## Context

Android の共有（Web Share Target）は `POST /share-target` のページ遷移として届き、Service Worker がその場でセッションの
Cookie を読んで `add_urlog` / `add_kmemo` を呼んでいた。ほかのサイトのページも、フォームで `/share-target` へページ遷移の POST を
送れる。E2E で、ほかのサイト（同じサーバの別のオリジン）のフォームから送ると、利用者が何もしなくても記録が保存されることを確かめた
（`gkill_force` を付けると応答は `{"is_saved":true}`）。

Service Worker からは、OS の共有シートからの遷移と、ほかのサイトのフォームからの遷移を見分けられない
（`referrer` は送り手が消せる。`Sec-Fetch-Site` は Service Worker からは読めない）。

## Decision

**ページ遷移（`mode: navigate`）で届いた共有は保存しない。** 確認待ち（`gkill-share-dedup-cache` の `/__gkill_share_dedup/pending`）に置き、
`/saihate?share_result=confirm` へ送る。最果ての画面は中身を見せて「保存」「キャンセル」を選ばせ、「保存」なら画面の fetch
（`force_save_shared_payload`、`mode` は navigate でない）で `/share-target` へ送り直す。Service Worker はこれだけを保存する。

- ほかのサイトのページの fetch は、そのサイトの Service Worker へ行き、こちらの Service Worker には届かない。
- `gkill_force` の付いたページ遷移も確認へ回す（ほかのサイトも付けられる）。
- 二重保存の対策は変えない。保存済みの内容がまた届いたら、今までどおり「重複しています」の確認を出す。
  同じ内容が既に確認を待っていれば、その1件を使う（再配送で確認待ちを増やさない）。

## Rejected alternatives

- **`referrer` で見分ける**: 送り手が `no-referrer` にすれば空になり、OS の共有と同じに見える。
- **共有の入口にトークンを付ける**: OS の共有シートはトークンを付けられない。
- **サーバ側で `Origin` を見る**: 保存の要求は Service Worker が自分のオリジンから出すので、元のページの `Origin` はサーバに届かない。

## Consequences

- Android の共有は、保存するのに1回の操作（「保存」）が増える。
- ほかのサイトのフォームから届いた内容は、利用者が中身を見て「保存」を押さない限り保存されない。

## Evidence

- 変更前のビルドで、ほかのオリジンのフォームから `gkill_force=1` 付きで送ると、Service Worker が `{"is_saved":true}` を返した。

## Related tests

- `src/client/__tests__/e2e/share-target-cross-site.spec.ts` — ほかのサイトのフォームから送っても確認するまで保存されず、「保存」で保存される
- `src/client/__tests__/unit/classes/share-target-dedup.test.ts` — `may_save_shared_request`、確認待ちの読み出し、Service Worker のハンドラが保存の前に確認待ちへ回すこと
