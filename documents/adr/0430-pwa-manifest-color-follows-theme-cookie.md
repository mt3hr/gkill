# ADR-0430: PWA の manifest は URL を変えずに、テーマの Cookie に合った色の中身を返す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-23 |
| Sources | `src/client/classes/theme-color.ts` / `src/server/gkill/api/gkill_server_api/web_manifest_theme.go` |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `vite.config.ts` / `src/server/gkill/api/gkill_server_api/web_manifest_theme.go` / `src/client/classes/theme-color.ts` |

## Context

新しい Android の Chrome は、インストールした PWA の画面の一番下（ナビゲーションバーの部分）を、manifest の `theme_color` で塗る。
ページの CSS や `<meta name="theme-color">` で変わるのは上の通知バーだけで、一番下は変わらない。
manifest の色は1つだけなので、ダークテーマの利用者では、上のバーと一番下の色がそろわなかった。

## Decision

- ビルドで、ライト用の `manifest.webmanifest` と、`theme_color` だけが違うダーク用の `manifest-dark.webmanifest` を作る。
- ページが読む URL は `/manifest.webmanifest` の1つのままにする。サーバが Cookie の `use_dark_theme` を見て、どちらの中身を返すかを選ぶ（`withThemedWebManifest`）。
- 応答に `Vary: Cookie` を付ける。中身ごとに `ETag` が違うので、テーマを切り替えたあとの確認で古い色のまま 304 になることは無い。
- manifest の取得に Cookie が付くようにする（`useCredentials`）。

## Rejected alternatives

- **`theme_color` を書かない** — 一度これにした。端末のライト・ダークの設定に合わせた色になり、gkill のテーマで選んだ上のバーの色とそろわなかった。
- **ページの CSS や meta で変える** — Chrome は PWA の一番下の色をページから受け取らない。
- **ダークテーマのときだけ別の URL の manifest を指す** — インストール済みの PWA から見ると別のアプリの manifest になり、色の更新が届かなくなる恐れがある。

## Consequences

- インストール済みの PWA の色は、すぐには変わらない。Chrome が次に manifest の更新を確認して、PWA を更新したときに変わる。
- 上のバーの色を変えるときは、画面（`plugins/vuetify.ts`）とビルド（`vite.config.ts`）の両方を直す。食い違うとテストが失敗する。

## Evidence

Chrome のソースコードで、一番下の色を manifest の `theme_color` から決めていることと、更新の要否を manifest の中身（色・名前・アイコン）で決めていることを確かめた。
エミュレータで、`theme_color` を変えた manifest を返すと「色が違う」という理由で更新の対象になり、同じ中身なら対象にならないことを確かめた。

## Related tests

- `src/server/gkill/api/gkill_server_api/web_manifest_theme_test.go`
- `src/client/__tests__/unit/classes/theme-color.test.ts`
