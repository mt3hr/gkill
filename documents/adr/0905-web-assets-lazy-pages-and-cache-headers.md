# ADR-0905: 画面は開いたときに読み込み、mermaid だけが使うチャンクは precache から外し、embed のファイルにはキャッシュ用のヘッダと圧縮を付ける

| | |
|---|---|
| Status | Accepted |
| Date | 2026-12-21 |
| Sources | `src/client/router/index.ts` / `vite.config.ts` の `collect_mermaid_only_chunks` / `src/client/classes/chunk-load-recovery.ts` / `src/server/gkill/api/gkill_server_api/embed_static_server.go` / [ADR-0203](0203-write-through-cache-not-reps-count.md)（Service Worker の `activate` で Kyou のキャッシュを捨てる） / [ADR-0706](0706-http-status-from-error-code.md)（gzip と panic の順序） |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `vite.config.ts` の `mermaidOnlyChunksOutOfPrecache` のコメント、`embed_static_server.go` の `embedStaticServer` のコメント、`chunk-load-recovery.ts` の冒頭コメント |

## Context

配布しているバイナリを調べると、画面のファイルの配り方に次の3つの無駄があった。

- `router/index.ts` が14画面をすべて静的に import していて、最初に読む JS が1本で 2.8 MB 級になっていた（ビルドの出力の値）。
  ログイン画面を出すだけでも全画面ぶんを読み、解釈していた。
- PWA の precache（Service Worker を入れたときに全部取っておくファイル）から mermaid を外すつもりで、`vite.config.ts` に
  チャンク名のパターンを並べていた。mermaid は図の種類ごとに小さいチャンクを作り、バージョンが上がるたびに名前が増えるので、
  パターンから漏れたもの（ELK のレイアウトの 1.5 MB 級、`gitGraph`・`radar` など20本ほど）が全員のインストール時と更新時に読まれていた。
- サーバは embed したファイルを `http.FileServer` でそのまま返していた。embed のファイルは更新時刻がゼロなので
  `Last-Modified` が付かず、`ETag` も `Cache-Control` も付かない。gzip は `/api/` だけ。Service Worker が答えないとき
  （初回・Service Worker の更新時・共有ページ・マニュアル）は、毎回数 MB を圧縮せずに全部送っていた。

## Decision

1. **14画面を `() => import(...)` にする。** サーバのバージョンが入れ替わった直後は、前のバージョンのチャンクがサーバからも
   precache からも消えているので、入れ替え前から開いていたタブで、まだ開いていない画面へ移ると読み込みに失敗する。
   Vite がそのとき出す `vite:preloadError` を `main.ts` で受け、**1回だけ**読み込み直す（`chunk-load-recovery.ts`）。
   読み込み直してから10秒のうちにもう一度失敗したら何もせず、例外をそのまま画面のエラー表示に出す（繰り返さない）。
2. **mermaid だけが使うチャンクを、名前ではなく import のつながりで判定して precache から外す。** 入口のチャンクから
   import と動的 import をたどり、mermaid 本体への動的 import の先だけはたどらない。たどり着かなかったチャンクを
   vite-plugin-pwa の `manifestTransforms` で一覧から除く。外したチャンクは Service Worker の `gkill-lazy-chunk-cache` が
   初めて使ったときに保存するので、オフラインでも一度開いた図は描ける。画面からも使うチャンク（d3 の一部など）は残る。
   以前からの名前の一覧（ロケールなど）はそのまま残す。
3. **embed のファイルは `embedStaticServer` で返す。** 返す中身・状態コード・リダイレクト先は `http.FileServer` と同じ
   （`embed_static_server_test.go` が `http.FileServer` と比べて確かめる）。違いは次の4つだけ。
   - `/assets/`（ファイル名に内容のハッシュが入る）は `Cache-Control: public, max-age=31536000, immutable`。それ以外は `no-cache`
   - 内容の SHA-256 から作る `ETag`。`If-None-Match` に 304 を返す
   - テキストのファイル（js・css・html・svg・json など、1 KB 以上）は gzip。圧縮は最初の要求で1回だけ行い、結果を覚える。
     `Range` 付きの要求には圧縮しない中身を返す。圧縮した中身には別の `ETag`（`-gz` 付き）を付ける
   - index.html の無いディレクトリは一覧を返さず 404

## Rejected alternatives

- **precache から外すチャンクを名前のパターンで足し続ける** — 今回の漏れそのもの。mermaid の更新のたびに見直しが要り、
  漏れても画面は普通に動くので気付けない。
- **precache に入れるものを名前で列挙する（許可リスト）** — 画面を遅延読み込みにすると画面ごとのチャンクの名前が増え、
  列挙から漏れた画面はオフラインで開けなくなる。こちらは漏れの害が大きい。
- **gzip を `gzipMiddleware` の対象に静的ファイルまで広げる** — 毎回ストリームで圧縮し直すので CPU を使ううえ、
  `defer gzipWriter.Close()` が panic の巻き戻しで先に走る問題（ADR-0706）の範囲が広がる。embed の中身は変わらないので、
  一度圧縮した結果を覚えておけば足りる。
- **ビルド時に `.gz` を作って embed する** — バイナリが圧縮版のぶん大きくなり、ビルドの手順も増える。最初の要求で圧縮する
  費用は1ファイル1回だけ。
- **`/assets/` 以外にも長い期間のキャッシュを許す** — index.html と serviceWorker.js が古いまま残ると、新しいバージョンへ
  移れなくなる。`no-cache` + `ETag` なら、変わっていないときは 304 だけで済む。

## Consequences

- 最初に読む JS が小さくなる（数値は下の Evidence）。画面のチャンクは precache に入るので、オフラインで開ける画面は変わらない。
- 新しいバージョンへ入れ替えた直後に、開きっぱなしのタブで別の画面へ移ると、ページが1回読み込み直されることがある。
- サーバは、要求されたテキストのファイルの圧縮版をメモリに持つ（画面のファイル全体を圧縮した大きさが上限）。
- Service Worker の `activate` で Kyou のキャッシュを捨てる処理（ADR-0203）と、manifest 専用ルートの登録順は変えていない。

## Evidence

ビルドの出力の値（`npm run build` の `build/web/`。コード由来）:

- 変更前: precache は 38 件・約 5.4 MB。最初に読む JS（`assets/index-*.js`）は 2.8 MB 級、ELK のチャンクは 1.5 MB 級で precache に入っていた
- 画面を遅延読み込みにしただけ（mermaid の判定なし）: precache は 115 件・約 5.2 MB（画面ごとのチャンクに分かれた。ELK は残る）
- 変更後: precache は 85 件・約 3.5 MB。最初に読む JS は 39 KB 級。14画面のチャンクはすべて precache に入り、
  ELK・`grid`・`render`・`gitGraph`・`radar` など mermaid だけが使うチャンクは入らない

## Related tests

- `src/server/gkill/api/gkill_server_api/embed_static_server_test.go`（`http.FileServer` との比較・キャッシュ用のヘッダ・304・gzip・Range・HEAD）
- `src/tools/__tests__/vite_precache.test.mjs`（mermaid だけが使うチャンクの判定）
- `src/client/__tests__/unit/classes/chunk-load-recovery.test.ts`（1回だけ読み込み直す）
- `src/client/__tests__/unit/router.test.ts`
