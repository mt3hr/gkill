---
name: gkill-client-foundation
description: "gkill フロントエンド（src/client/）全域の約束。他の gkill-client-* スキルに該当するかに関わらず src/client を触るなら読む。コンポーザブル規約と CRUD の中継ハンドラのまとまり（kyou-view-relay.ts）、Kyou の再読み込みの手順（kyou-reload.ts）、タグ変更は updated_kyou を出さない、コンテキストメニュー位置・チェックツリー1回の巡回で行う適用・端末種別・自動フォーカス・行高さ・HTML リテラル禁止・設定の適用、Web Share Target の二重保存対策、check_auth のログイン画面ガードを扱う。src/client/ の .vue / classes/*.ts を編集・新規作成するとき必読。「タグを足しても表示が変わらない」「Android 共有が2件保存される」の調査でも必読。"
---

# クライアント全域の約束（src/client/）

対象: `src/client/**` すべて。**他の gkill-client-* スキルに該当する場合も、このファイルの約束はすべて当てはまる。**

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

### Frontend (Vue 3 + TypeScript) — `src/client/`

Stack: Vue 3 + Vuetify 4 + Vue Router 5 + vue-i18n 11 + Vite 8 + TypeScript 6 + PWA (vite-plugin-pwa + Workbox)

- `router/index.ts` — 14 page routes (login, kftl, mi, rykv, kyou, mkfl, playing, saihate, dashboard, rudbeckia, simple_record_view, set_new_password, register_first_account, shared_page) + 2 redirect-only routes（`/regist_first_account` → `/register_first_account`、`/shared_mi` → `/shared_page`。どちらも query を引き継ぐ）。**旧パスからの移動は redirect で行うこと** ―― コンポーネントの setup から `router.replace` すると、`<script setup>` に top-level await があるページでは初回ナビゲーションが完了しなくなる（`/shared_mi` が実際にそうなっていた。share_id 無しで throw して setup ごと失敗していたため、redirect が一度も実行されず、問題が見つかっていなかった）
- **画面は `() => import(...)` で開いたときに読み込む**（[ADR-0905](../../../documents/adr/0905-web-assets-lazy-pages-and-cache-headers.md)）。静的 import に戻すと最初に読む JS が 2.8 MB 級に戻る。サーバのバージョンが入れ替わった直後は古いチャンクが読めないので、`main.ts` の `vite:preloadError` → `classes/chunk-load-recovery.ts` が1回だけ読み込み直す（10秒以内の2回目は読み込み直さず例外を出す。消すと入れ替え直後に画面を移れなくなる）。PWA の precache からは mermaid だけが使うチャンクを `vite.config.ts` の `collect_mermaid_only_chunks` が import のつながりで外す —— 名前のパターンを足して外す形に戻さない（mermaid の更新で名前が増えると漏れる）
- `pages/views/` — 226 view components, `pages/dialogs/` — 125 dialog components (Escape key closes via `useFloatingDialog`), including ZIP contents browser, plugin HTML views (`plugin-html-view.vue`, `plugin-html-context-menu.vue`, `plugin-config-dialog.vue`), and Dnote trend/correlation graph components (client-side aggregation, no server API)
- `classes/api/gkill-api.ts` — Singleton `GkillAPI` class (~4,500 lines), client-side API wrapper
  - **通信をしない派生が2つある。** 共有ページの `GkillAPIForSharedKyou` と、「HTML で出力」したファイルの `GkillAPIForExportedKyou`（前者を継承）。**上書きされていないメソッドは本体の `fetch` を使ってしまう**ので、出力側は `gkill_fetch`（`protected`）を上書きして**1か所で全部の通信を止めている**。メソッドを1本ずつ止める形に戻さないこと —— 本体に API が増えたときに気づかないうちに通信が漏れ、**開いた本人には何も起きず、オフラインの相手の手元でだけ正しく動かなくなる**。出力モードで必ず守る条件は [ADR-0415](../../../documents/adr/0415-exported-view-is-a-separate-flag.md)、テンプレートのビルドは [gkill-build-test](../gkill-build-test/SKILL.md)
- `classes/cascade-delete-kyou.ts` — cascade delete for Kyou. The attached Tag / Text / Notification and the ReKyou / MiReKyou that reference the Kyou are deleted together with it. **The discovery and the transaction live on the server** (`/api/delete_kyou_cascade` → `usecase.DeleteKyouCascade`, ADR-0636) and MCP's `gkill_delete_kyou` uses the same implementation — do not re-implement the traversal here (it used to live in this file and MCP deleted only the one entry). The server stages everything in one transaction, so either everything is deleted or nothing is; the response's `deleted` lists every `{id, data_type}`. The confirm dialog lists what will be deleted by calling `/api/get_delete_kyou_cascade_targets` (same discovery, no write; ADR-0721) through `find_cascade_delete_targets()` — do not add a dry-run flag to the delete API. This file only clears the Service Worker cache for every deleted id and returns the row ids (root, ReKyou, MiReKyou) as `deleted_ids`. On failure the server's error comes back as-is (depth cap exceeded = ERR000451); an unexpected exception becomes ERR900094 `cascade_delete_failed`, i18n key `FAILED_DELETE_KYOU_NOTHING_DELETED_MESSAGE`
- `serviceWorker.ts` — PWA service worker (Workbox precaching, POST caching, push notifications, Web Share Target; `/zip_cache/.*` and `/plugin_attachments/.*` on NavigationRoute denylist. **ファイルを配信する経路をサーバに足したら、ここと `vite.config.ts` の proxy の両方に足す** —— 足さないと、画像の代わりに index.html が返る)

**State management:** Props/Emit only. No Pinia/Vuex. `GkillAPI` singleton for backend communication. Pinia/Vuex を入れない理由と却下案は [ADR-0408](../../../documents/adr/0408-props-emit-only-no-pinia.md)。

**Android共有（Web Share Target）の二重保存対策**（2026-08-16）。`POST /share-target` は `serviceWorker.ts` が
`respondWith` で丸ごと処理する。**ページ遷移で届いた共有は保存しない**（`may_save_shared_request`。ADR-0724）。
OS の共有シートからも、ほかのサイトのフォームからも同じ形のページ遷移で届き見分けられないので、確認待ち（`/__gkill_share_dedup/pending`）に置いて
`/saihate?share_result=confirm` へ送り、利用者が「保存」を押したあと画面の fetch（`force_save_shared_payload`）で送り直したものだけを
`add_urlog` / `add_kmemo` で保存する。`gkill_force` の付いたページ遷移も確認へ回す（ほかのサイトも付けられる）。
**Android はタスク（アプリ履歴）から復帰すると同じ共有インテントを再配送する**ので、初回とビット単位で同じ
multipart POST がもう一度届き、そのまま保存すると2件目ができる。保存済みの履歴を扱うのは `classes/share-target-dedup.ts`。守るべき約束:
- **再配送と意図的な再共有は内容から区別できない。** 見分ける方法は「保存済みの内容を覚えておく」以外に無いので、
  保存済みの履歴（`gkill-share-dedup-cache` の `/__gkill_share_dedup/ledger`、直近100件・24時間）と内容の完全一致で判定する
- **履歴へ載せるのは保存が成功したときだけ。** 応答を見ずに載せると、保存できていないのに次の共有が24時間重複扱いになる
  （`is_successful_gkill_response` で HTTP ok と `errors` 空を確認する）
- **重複は何も出さずに捨てたりせず、最果てで確認を出す**（`confirm-save-duplicated-shared-data-dialog.vue`）。
  何も出さずに捨てると意図的な再共有が理由なく消える
- **「それでも保存する」も `/share-target` を通す**（フォームに `gkill_force` を付け、応答は 303 ではなく JSON）。
  ページ側で `add_urlog` / `add_kmemo` を組み立て直すと保存が2つの実装に分かれる
- **共有由来のクエリ（`is_saved` / `share_result`）は最果てに入った瞬間に取り除く。** 残したままアプリ履歴から
  開き直されると「保存しました」がもう一度出て、保存していないのに二重保存に見える
- 履歴は Kyou キャッシュとは**別のキャッシュ**に置く（`activate` が `KYOU_CACHE_NAME` を丸ごと消すので、
  同じキャッシュに置くとバージョンが上がるたびに履歴が消える）
- 守るテスト: `share-target-dedup.test.ts` / `share-target-cross-site.spec.ts`（E2E。ほかのサイトのフォームから送っても確認するまで保存されない）

**Composable pattern:** ロジックを持つ view/dialog は必ず対応する `classes/use-*.ts` にコンポーネントのロジックを置き、`.vue` の `<script setup>` は「import・`defineProps`・`defineEmits`・コンポーザブル呼び出しの分割代入・`defineExpose`」だけにする（dialogs は **121/121** がこの形）。例外は**ロジックが1行も無いコンポーネント** ―― props と emits を宣言してテンプレートから直接 emit するだけの`sidebar-header.vue` / `manage-share-task-list-view.vue` / `confirm-delete-share-task-list-view.vue` は、空の `return {}` を返すだけのコンポーザブルを置かない（実際に3本そういう使われていないファイルが残っていた）。 Props and emits are defined in `-props.ts` / `-emits.ts` files alongside the `.vue` file (many components share a common props/emits type instead of having their own pair). Template refs to child components use the `ComponentRef` type (`classes/component-ref.ts`). Never hand-write the CRUD relay handler bundle that only forwards child events to the parent: call `build_kyou_view_relay(emits, overrides?)` (view layer, 18 events) or `build_kyou_dialog_relay(emits, overrides?)` (dialog layer, those 18 plus `focused_kyou` / `clicked_kyou` = 20 events) from `classes/kyou-view-relay.ts`, assign it as `const crudRelayHandlers = build_kyou_view_relay(emits)`, and pass it to the template as `v-on="crudRelayHandlers"` (one line replaces the whole `@…` list). Swap out only the events whose behavior differs via `overrides`. Of the 21 events in `KyouViewEmits`, `requested_close_dialog` is not relayed (the dialog wires it to itself with `@requested_close_dialog="hide()"`), and `focused_kyou` / `clicked_kyou` are not relayed by the view layer (a nested view would fire them twice — only the dialog layer relays them). When adding an event, add it to **both** `KyouViewRelayArgs` and `kyou_view_relay_event_names`; adding it to only one breaks the build through the `Exclude` exhaustiveness check. どちらのまとまりを使うかの基準は「ダイアログかどうか」ではなく **「自分がフォーカスのイベントを発生させる側かどうか」**。子が上げてきた `focused_kyou` / `clicked_kyou` をそのまま親へ渡すだけの中間層（`dnote-item-list-view` 等）は自分では発生させないので `build_kyou_dialog_relay` が正しい（名前に `dialog` と付いているせいで誤読されやすい）。ページ最上位の `RykvDialogHost` には `build_kyou_dialog_host_handlers(required, overrides?)` を使う ―― ページには emit 先の親がいないので未指定イベントは何もしない処理で埋まるが、`updated_kyou` / `deleted_kyou` / `requested_reload_kyou` / `requested_open_rykv_dialog` / `closed` の5件は型で必須にしてあり、書き忘れるとコンパイルエラーになる。`__tests__/unit/classes/relay-bundle-source-scan.test.ts` が「`v-on` で渡したハンドラのまとまりと `@中継イベント` を同じ要素に併記していないか（両方登録されて二重に発火する）」をソーススキャンで検査する。

**Kyou の再読込:** `classes/kyou-reload.ts` の `refresh_kyou(kyou, query?)` / `refresh_kyou_in_list(list, kyou, options?)` を使い、**手順を手書きしない**。正しい手順は「SWキャッシュ削除 → `reload(true, query)` → `is_typed_data_loaded = false` → `load_all(query, true)`」の4つで、1つでも欠けると取得し直しに失敗する。とくに `load_all` の第2引数(`force_attached`)を省くと、`Kyou.clone()` が `is_attached_tags_loaded` を引き継ぐせいで `InfoBase.load_attached_tags(false)` が早期returnし、**添付タグを一度も取得し直さない**（「タグを足しても表示が変わらない」の原因）。書き戻し方は呼び出し元が選ぶ。**デフォルトの in-place splice を使うこと** ―― `model_value` が親の配列そのものになるダイアログで必須なだけでなく、rykv/mi の列でも必須。列の配列を作り直すと `focused_kyous_list`（= `match_kyous_list[focused_column_index]` へのエイリアス）がエラーも出ずに切れ、件数カレンダーと Dnote がフォーカス列に追随しなくなる（2026-08-18 に rykv/mi を `replace` から in-place へ戻した。守るテストは `rykv-view-search-routing.test.ts` の「reload_kyouは列の配列を作り直さない」）。`replace` による copy-on-write が正しいのは、配列そのものを `Ref` に持ち他からエイリアスされない dashboard / playing / shared-mi だけ。書き戻す位置は `refresh_kyou_in_list` が **await のあとに id で取り直す**（待っている間に一覧への差し込みや削除でリストが動くため、待つ前のインデックスで splice すると別の行を上書きする）。

取得のやり直しを**1回にまとめるには `new_reload_batch()` の値を渡す**。1回の更新でリスト・focused・開いているダイアログが独立に取得し直すので、`reload_kyou` の先頭で1回だけ取って全部に同じ値を渡すと通信が1回で済む（`refresh_kyou` の第3引数 / `refresh_kyou_in_list` の `options.requested_at`）。渡さないと呼び出し時刻が使われ、実行中の取得には合流しない。**無条件に合流させてはいけない**: 先に始まって実行中の取得（かつては `open_rykv_dialog` がダイアログを開くたびに送っていた）に保存後の取得を合流させると、更新前の Kyou を受け取って列・focused・ダイアログを一斉に古い内容へ戻す（「ダイアログを閉じたら一覧が更新されない」の原因）。**ダイアログを開いたときには取得し直さない**（2026-09-14）―― アプリ内の編集は `updated_kyou` / `requested_reload_kyou` で行が既に最新化されており、id キーの「読み込み直し中」の表示が同じ Kyou を出している一覧の行にも点いて「ダイアログを開くと親の一覧が読み込み中になる」ように見えていた。守るテストは `use-kyou-list-view-dialog.test.ts` の「開いた直後には取得し直さない」。 **列とダイアログのループは同期で全部呼び出してから `Promise.all` で待つ**（`use-rykv-columns.ts` / `use-mi-columns.ts` の `reload_kyou`）。`refresh_kyou` は最初の await より前に、実行中の取得の一覧へ自分を登録するので、同じ tick で呼べば2本目以降が合流する。1本ずつ `await` すると先の取得が終わって一覧から消えたあとに次が始まり、例外もエラーも出ないまま対象が載っている列の数だけ通信が丸ごと増える（`rykv-view-search-routing.test.ts` / `mi-view-search-routing.test.ts` の「同じtickで全部呼び出す」が守る）。

**実行中 TimeIs は発生元が読み込み済みのときだけ取得し直す**（`fetch_refreshed_kyou` の `load_all(query, true, { include_timeis })`）。付随データの中で唯一「検索」（`/api/get_kyous`、SW キャッシュ対象外）で、一覧の行は表示しない（`show_attached_timeis=false`）のに、以前は行を取得し直すたびに送っていた。読んでいなければ `is_attached_timeis_loaded=false` のまま返り、詳細ペイン・ダイアログの KyouView の遅延読み込みが必要なときに取る。タグ/テキスト/通知は従来どおり無条件に強制的に取得し直す（ここを条件付きにすると「タグを足しても表示が変わらない」が戻る）。経緯は [ADR-0218](../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md)。 **バージョン履歴（`Kyou.load_attached_histories`）は `load_attached_datas` / `load_all`  / 取得のやり直しで先読みしない**（2026-09-14）。`attached_histories` を読むのは履歴ダイアログ（`use-kyou-histories-view.ts`）だけで、そこは開いたときに自分で取得する。先読みしていたころは取得のやり直し1回につき `/api/get_kyou`（バージョン履歴を集める、この処理の通信でいちばん重い API）が `reload()` と合わせて2回飛んでいた。

取得のやり直しは**呼び出し元のダイアログや行が消えても続けさせる**。`fetch_refreshed_kyou` は作業用クローンに専用の `AbortController` を入れ直しており、`KyouView` の `onUnmounted` abort で保存直後の取得まで中断されることはない。取得し直している間は `is_kyou_reloading(id)` が true になり、`KyouView` が**中身を残したまま**右上にスピナーを重ねる（`.kyou_reloading`。中身を差し替える `show_loading_indicator` とは別物で、消すと行がちらつき詳細ビューでは高さが急に変わる）。状態は id キーのモジュールレベルに置く ―― `KyouView` は id が同じなら再マウントされず props が差し替わるだけなので、コンポーネントローカルに持つと false に戻せない。

**エラー / メッセージの表示は `useGkillMessageFeed()` の1つのフィードに集める**（2026-09-15、[ADR-0411](../../../documents/adr/0411-error-feed-stays-until-closed.md)）。
`classes/use-gkill-message-feed.ts` がモジュール単位のシングルトンで一覧を持ち、`pages/views/gkill-message-feed-view.vue` が描く。
ページや hosted view に `write_errors` / `write_messages` / `messages` の配列を**新しく書かない**（以前は 16+15 箇所に同じ形のコピーがあり、
サーバ由来のエラーは `show_keep` が無くて undefined → 「閉じられない・2.5秒で消える」で、本物の障害ほど早く消えていた）。
`received_errors` → ページの emit 連鎖はそのままで、ページの `write_errors` は `push_errors` に委譲するだけ。
- **エラーと warning（`GkillMessage.level === 'warning'`）は閉じるまで残す。自動で消えるのは info（2.5秒）だけ。**
  同じ code + 本文の連続は1枚にまとめて `×N`。中断（`reason: canceled`）は出さない
- 1枚に本文・ヒント・`コード · reason` のフッター・「詳細をコピー」を出す。ヒントは `classes/api/message/error-hints.ts` が
  `reason`（優先）→ クライアント生成コード → `error_kind` の順で i18n キーに変換する。使う値の定義元は Go 側（`error_kind.go` /
  `error_reason.go`）で、`error-hints.test.ts` がソースどうしを比べて検査する。トークンを足したら 7言語の `ERROR_HINT_*` も足す
- **E2E は `.v-alert[role="alert"]` でエラーを探す**（6 spec）。エラーだけ `role="alert"` の形を変えないこと
- どこにも捕まえられなかった例外は `main.ts`（`unhandledrejection`・`window.onerror`・`app.config.errorHandler`。登録するのは
  `classes/global-exception-feed.ts`）が `push_client_exception` で同じフィードへ出す（ERR900101）。**中断（`is_abort_error`）は
  3つの入口すべてで出さない**（2026-09-16）―― `unhandledrejection` だけで受けていたころ、KyouListView を速くスクロールすると
  ERR900101（AbortError）が右上に積み上がった。v-virtual-scroll の行の使い回しで `props.kyou` が差し替わるたびに `use-kyou-view.ts` の
  watcher が実行中の `reload()` を自分で `abort()` しており、**async な watcher / lifecycle hook の reject は `unhandledrejection`
  ではなく Vue の `errorHandler` に渡る**。watcher 側も中断だけ受けて抜け、中断以外は投げ直す（表示しないのは中断だけ）。
  `app.config.errorHandler` を置くと Vue のコンソール出力が止まるので、ハンドラ内で `console.error` を出し直している。`gkill_fetch` は Content-Type が JSON でない応答を `bad_response`（ERR900100）の
  合成応答にする（`res.json()` の SyntaxError が途中で捕まえられて画面に何も出ないのを防ぐ）
- **地図を読み込めない失敗はエラー表示のバーに出さない**（`classes/google-map-load-failure.ts` が見分けてフラグを立てる。コンソールには残る）。
  `vue3-google-map` は失敗を自分で処理せずに投げるので、ほかの例外と同じ扱いだと「予期しないエラー」だけが出て原因が分からない。
  案内は地図の場所に出す。地図を置く部品を足したら、`gps-log-map.vue` / `map-query.vue` と同じ案内も置く。
  API キーが無いときの案内は `google-map-api-key-blank-icon.vue`（警告アイコンとツールチップ）を置く。共有ページと出力 HTML では出さない（見ている人には設定できない）
- エラー表示のバーの z-index は 2300（フローティングダイアログとポートの FAB より前、Vuetify のメニュー 2400 より後ろ）。99 のころは、
  ダイアログを開いたまま起きたエラーがダイアログの後ろに隠れて読めなかった
- 守るテスト: `use-gkill-message-feed.test.ts` / `error-hints.test.ts` / `gkill-api-bad-response.test.ts`

**タグ/テキスト/通知の変更は `updated_kyou` を出さない。** 変更を伝えるイベントは `requested_reload_kyou` だけなので、Kyou を保持して表示するコンポーネントは必ずこれを処理すること。

**ログイン画面ではセッション無効時の画面遷移を止める**（`is_on_login_page`、`gkill-api.ts` の `check_auth`）。
`check_auth` はセッション無効系のエラーコード（`ERR000013` / `ERR000002` / `ERR000238` / `ERR000373`）を見つけると
`clear_browser_datas()` してから `location.replace("/")` する。ところが**ログイン失敗も同じ範囲のコードになる**
（存在しないユーザIDは `ERR000002` `AccountNotFoundError`、無効化されたアカウントは `ERR000238`）。
そのまま遷移させるとページごと作り直され、`login-page.vue` がいま出したばかりのエラー表示が消える。
利用者からは「画面が一瞬光って、理由も出ないまま元のまま」に見える。
- **行き先は同じ `/` なので、遷移させなくても困ることは無い。** セッションIDのクリアだけは行う
- 判定は `pathname === '/'`（と空文字）だけ。**共有ページを足してはいけない** ―― 共有ページは
  セッションではなく `share_id` で認証するので、そもそもこの範囲のコードにならない
- ガードは `location.replace` の**手前**に置く。順序は `check-auth-login-page.test.ts` がソーススキャンで確かめる
  （`check_auth` の本体を切り出し、ガードの位置が replace より前であることを文字位置で比べる）
- 守るテスト: `check-auth-login-page.test.ts` / `e2e/login.spec.ts` の
  「login with invalid credentials shows error」

**`Text` / `Notification` は必ず `@/classes/datas/text` / `notification` から import する。** DOM にも同じ名前の型（テキストノードと Web Notification）があるので、import を忘れても型検査は通り、中継の引数がエラーも出ずに DOM の型になる（1.1.12 の見直しで emits と composable の9本がそうなっていた）。`convention-source-scan.test.ts` がスキャンで検査する。

### UI 実装の共通規約

**Context menus:** never compute the popup position by hand. Call `useContextMenuPosition()` (`classes/use-context-menu-position.ts`) for `is_show` / `menu_target` / `open_at(e)`, and bind the template as `<v-menu v-model="is_show" :target="menu_target" location="bottom start">`. Vuetify's connected location strategy measures the rendered menu and flips/shifts it to stay inside the viewport. The previous approach copy-pasted `left: min(innerWidth - 130, x); top: min(max(50, innerHeight - (8 + 48 * N)), y)` into all 25 context-menu composables — the 130px width was unrelated to the real list width, and `N` had to be hand-synced with the template's item count (the struct-family menus sat at `N=2` while actually having 5 items). `.gkill_context_menu_list { max-height: 70vh; overflow-y: scroll }` in `App.vue` still caps very long menus. 手計算をやめた経緯（実測しない限り正しい定数は書けない）は [ADR-0409](../../../documents/adr/0409-context-menu-position-by-vuetify.md)。

**チェックツリーへの適用は1回の巡回で済ませる:** サイドバーのチェック状態をツリーへ書き戻すときは `classes/foldable-struct-check.ts` の `apply_check_state_to_struct(root, items, state, pre_uncheck_all)` を使い、**「項目1つごとにツリー全体を再帰で調べる処理」を書かない**。旧実装は O(項目数×ノード数) で、全ノード訪問が Vue の deep reactive proxy 越しになるため、rep 数百個の実環境では列フォーカス切替の click が同期で数秒（トレース実測）に達していた（2026-08-10 修正。rep/tag/timeis の3コンポーザブルと `apply_rep_summary_to_detaul` が対象。旧実装との等価性は `foldable-struct-check.test.ts` が担保）。なお `InfoBase` 系データクラスに TS `private` フィールドを足してはいけない —— `ref()` の UnwrapRef が private を取り除き `Ref<Array<Kyou>>` への代入が全所で型エラーになる（ES `#` も reactive Proxy 越しの `this` ではエラーになる）。内部フィールドは underscore 公開 + getter/setter にする。

**右クリック中の記録の枠は `::after` で本文の手前に描く**（`gkill-global.css` の `.kyou_context_menu_target`）。記録そのものの `outline` にすると、本文の `v-card` が手前に描かれて隠し、日時の行だけが囲まれて見える。一覧の行（`.kyou_in_list`）では、はみ出した本文と一緒に下の線が切られないよう、行の高さにそろえる。

**端末種別の判定:** `'ontouchstart' in window || navigator.maxTouchPoints > 0` を手書きしない。`useDeviceKind()`（`classes/use-device-kind.ts`）の `device_kind` / `is_pc` / `is_tablet` / `is_smart_phone` / `has_touch` を使う。**ドラッグ&ドロップの可否は `is_pc`、タッチ端末向けの代わりの操作手段（ロングプレスでの contextmenu 補完など）は `has_touch` と、見る値が違う**。以前は「タッチできるか」の2値を両用途に兼用していたため、タッチパネル搭載 Windows ノートで D&D が無効になっていた。判定は「UAでスマホ確定 → `any-pointer: fine` かつ `any-hover: hover` なら PC → UAでタブレット確定 → 画面短辺600px」の順で、この順序自体が仕様（iPad + トラックパッドは PC 扱い、スタイラス対応スマホはスマホ扱い）。状態はモジュールレベルのシングルトンで、`foldable-struct.vue` のようにノード数ぶん再帰インスタンス化されるコンポーネントから呼んでもイベントの購読は2本のまま。純関数 `classify_device_kind(env)` が判定の実体で、テストはこの関数を確かめる。D&D を無効化してもコンテキストメニューの「上へ / 下へ / フォルダへ移動」（`classes/foldable-struct-move.ts`）で操作できる。

**D&D の挿入位置は線で見せ、線と実際の挿入位置を同じ関数で決める:** 並べ替え（構造ツリー6種・集計ビュー・関連情報の編集画面）は `classes/drag-drop-indicator.ts` の `decide_drop_position()` で dragover の線と drop の挿入先を決める。drop だけに別の判定を書かない（構造ツリーは drop だけが `offsetY` と固定の行の高さ 24px で測っていて、見た目の位置と入る位置がずれていた）。線の状態は「いま出している要素1つ」をモジュールで持ってクラスを直接付け外しする（数百ノードに reactive 状態を配らない）。守るテスト: `drag-drop-indicator.test.ts` / `foldable-struct-drop-position.test.ts`。

**一覧の行のクリックは `v-list-item` に付ける:** `v-list-item-title` は行の中の文字1行ぶん（48px の行に 24px、面積で4割）しか無く、`@click` をそちらに付けると上下12px・左右16pxの余白を押したときにリップルが出てメニューが閉じるだけで何も起きない。画面切替メニュー8画面ぶんが全部この形で、APK（指で押すスマホ）で「メニューを押しても遷移しない」と報告された。`convention-source-scan.test.ts` がスキャンで検査する。画面切替メニューは共通部品 `page-switch-title.vue`（題名と ▾）1つで、8画面は `requested_navigate_page` を受けて自分で移る。

**`window` のイベントを止めるリスナーは、止めたい相手より先に登録する:** ブラウザは、`popstate` のように `window` に直接届くイベントのリスナーを、`capture` の指定に関係なく登録した順に呼ぶ（キーやマウスのように要素から届くイベントでは `capture` が先）。ダイアログの履歴の処理（`use-dialog-history-stack.ts`）は、開閉のための戻るを vue-router に見せないので、`router/index.ts` が `createWebHistory()` より前に `install_dialog_history_pop_listener()` を呼ぶ。この順番を変えると、列の読み込み中にダイアログやポートのウィンドウを1枚閉じただけで、残りまで閉じる。**jsdom は `capture` を先に呼ぶので単体テストでは再現しない**（登録の順番は `router-pop-listener-order.test.ts`、実際の動きは `e2e/rudbeckia.spec.ts` が見る）。

**開いたままの iframe の URL を変えない:** 開いている iframe の `src` を差し替えると、ブラウザの履歴が1つ増える。ダイアログは履歴を1つ戻して閉じるので、戻る操作が iframe の中で使われ、手前のダイアログが × でもキャンセルでも閉じなくなる（エラーは出ない。ヘルプを開いたまま設定でテーマや言語を変えると起きた）。URL が変わる iframe は `:key` に URL を渡して作り直す（`help-dialog.vue`・`tutorial-dialog.vue`）。iframe の中のリンクを押したときの履歴は防げないので、閉じる途中のまま1秒以上たったダイアログは、もう一度閉じる操作をしたときに戻る操作をやり直す（`use-dialog-history-stack.ts` の `is_close_stalled`）。**時間が過ぎただけで自動でやり直さないこと**（画面が重くて遅れているだけのときに2つ戻り、別のダイアログまで閉じる）。守るテストは `dialog-history-retry-close.test.ts` と `e2e/dialog-history.spec.ts`。

**記録の中でブラウザの動作が要る部品は `keep_click_default(e)` を呼ぶ:** 記録の親（`kyou-view.vue`・`kyou-list-view.vue`）は、中のクリックに `prevent_click_default(e)`（`classes/click-default-action.ts`）を呼ぶ。入力欄・ブラウザに任せるリンク・ダウンロードは、クリックの処理の先頭（`await` より前。何もしないで返る場合も）で `keep_click_default(e)` を呼ぶ。呼ばないと、エラーも出ずに、チェックボックスは見た目だけ変わって `input` の `checked` が古いまま残り（読み上げソフトに逆の状態が伝わる）、リンクは開かない。親を `@click.prevent` に戻さない（`convention-source-scan.test.ts` が検査する）。止めるのをやめてもいけない（自分で `window.open` するリンクが2つ開く）。行と列の選択を止める `@click.stop` で代わりにしない。**要素の `click()` を呼ぶだけのテストでは再現しない**ので、E2E の本物のクリックで確かめる（[ADR-0431](../../../documents/adr/0431-children-decide-to-keep-click-default.md)）。

**一覧のチェックボックスは、最後に保存した内容を基準に次の保存を作る**（`classes/task-check-version.ts`。タスクとリポストタスクの両方）。更新日時は秒単位で保存されるので、`new Date()` をそのまま入れると、同じ秒に2回押したときにどちらが最新版か決まらず、開き直すと古い値が出る。更新日時は `next_update_time()` で必ず1秒以上後にする。`props` は取り直しが届くまで古いので、`newer_task_version()` で自分が保存した内容と比べて新しいほうを使う。

**文字のコピーは `copy_text`（`classes/copy-text.ts`）を使う:** `navigator.clipboard` は https か localhost でしか使えない。直接呼んで結果を待たないと、コピーできていないのに「コピーしました」と出る（`convention-source-scan.test.ts` が検査する）。リンクのアドレスは `build_server_link_urls`（`classes/server-link-urls.ts`）で作る。待ち受けアドレスをそのままつなぐと、`127.0.0.1:9999` のときに開けないリンクになる。

**ダイアログのヘッダのタイトル欄は空:** `.gkill-floating-dialog__title` は全ダイアログで空にそろえる（利用者の指定）。見せたい名前は本文の先頭に置く。`convention-source-scan.test.ts` がスキャンで検査する。

**ダイアログの自動フォーカス:** ダイアログを開いたら本文の最初のテキスト入力欄にカーソルが入る。実装は `useFloatingDialog` の `autofocus` オプション（デフォルト true）1箇所で、候補選びは `classes/dialog-autofocus.ts` の純関数 `find_autofocus_target()`。**view 側のあちこちに `autofocus` を書いてはいけない** ―― 入力欄を持つ view はサイドバーやページ直下でも使われるので、ページ読込時にフォーカスを奪う。探索は `.gkill-floating-dialog__body` の中だけ（ヘッダには透過トグルの `v-checkbox` と×が必ず先頭にあり、ルートから探すと必ずそれを選んでしまう）。既に `autofocus` を書いた要素があるダイアログでは何もせず Vuetify に任せる。`readonly`（読み込み中・見せるだけの欄）・`disabled`・非表示・`.v-selection-control` 配下・`inputmode="none"` の `v-select` は候補から外す（`v-autocomplete` / `v-combobox` は打ち込めるので対象）。日付欄・時刻欄（`.date_text_field` / `.time_text_field`）はスマートフォンで `inputmode="none"` になるが**候補に残す** ―― 外すと次のタグ欄へフォーカスが移り、ダイアログを開いただけで画面のキーボードが出る。入力欄が内側の `v-if` で遅れて現れるダイアログのために `MutationObserver` で2秒だけ見張り、一度フォーカスしたら止める。自前でフォーカス先を決めているダイアログ（`save-clipboard-to-file-dialog` は保存ボタン）は `autofocus: false` で無効にする。

**日付・時刻の入力欄は共通部品 `DateTextField`（`date-text-field.vue`）と `TimeTextField`（`time-text-field.vue`）で置く。**
`v-menu` + `v-text-field` + `v-date-picker` を画面ごとに組み立てない（`convention-source-scan.test.ts` が検査する）。守るべき約束:
- 欄はキーボードでも打てる（`typed-date.ts` / `typed-time.ts`）。読むのは欄を離れたときと Enter だけで、読めなければ値を変えずに理由を出す。
  **同じ日・同じ時刻なら `update:modelValue` を出さない**（出すと、欄を離れただけで元の値が持っている時刻や秒が消える）
- **スマートフォンとタブレットでは、欄に触れてもピッカーだけを開き、画面のキーボードを出さない**（`use-picker-text-field.ts`。
  `is_pc` でないとき `inputmode="none"`）。打つときはピッカーの中の「キーボードで入力」を押す。欄を離れると元に戻る。
  `readonly` で止めない（外付けのキーボードでも打てなくなる）
- **欄に入ったとき・最初に押したときは全体を選ぶ**（`use-picker-text-field.ts` の `select_on_focus` / `select_on_first_click`。スマートフォンは「キーボードで入力」のときだけ）。選ばないと、打った文字が今の値の後ろに足される。入ったあとにもう一度押したときは選び直さない（途中の1文字を直せなくなる）
- **時計から届いた時刻が今と同じ「時:分」なら何もしない**（`time-text-field.vue` の `onPick`）。時計は開いただけで値を返すので、そのまま入れると秒が消え、触っていないのに「変更あり」になって Esc で閉じられない
- 必須の日付（`Ref<Date>`）は文字を全部消しても値を変えない。`null` を渡すのは `clearable` を付けた欄だけ
- 守るテスト: `date-text-field.test.ts` / `time-text-field.test.ts` / `e2e/date-text-field.spec.ts`

**日付・時刻欄を空に戻すのは欄の中の ×（`clearable`）だけ**（[ADR-0419](../../../documents/adr/0419-clear-date-time-fields-with-in-field-x.md)）。
欄の横に「クリア」ボタンを足さない（「リセット」「現在日時」は横のまま）。守るべき約束:
- **× は押した欄だけを空にする。** 日付の × は日付だけ、時刻の × は時刻だけ。日付と時刻は「両方空 or 両方入力」でないと
  保存時にエラーになるが、その半端な状態は日付だけ選んでも作れるので、検証がそれを検出する
- **日付・時刻の `v-text-field` に直接 `clearable` を付けない。** 空にする処理は共通部品の中にあり、日付は `null`、**時刻は `''`** を渡す。
  Vuetify の `clearable` は `null` を書くので、直接つなぐと時刻の `Ref<string>` に `null` が入り、保存側の `=== ""`（未指定）判定を
  エラーも出ないまま全部通り抜けてしまう
- **必須の日時欄には付けない**（関連日時・通知日時・TimeIs の開始日時）。元の値が `Ref<Date>` で表示 computed に
  null ガードが無く、空にすると保存時に `*_time_is_blank` になるだけ
- 例外は `calendar-query.vue`（「期間」）だけで、時刻 ref が最初から `Ref<string | null>` なので `v-model` のままでよい
- `:clearable` には隣の `v-menu` の `:disabled` と同じ式の否定を渡す（送信中に × だけ押せる状態を作らない）
- **欄の幅は、日付が `min-width="160"`、追加/編集ダイアログの時刻が `140`**（× の有無によらず揃える）。
  120 だと末尾が切れる ―― 日付は `YYYY-MM-DD`、時刻は「現在日時」が入れる `HH:mm:ss`（ピッカーの `HH:mm` では
  起きないので気づきにくい）。サイドバーの検索条件の時刻欄だけ 120 のまま（`HH:mm` しか入らない）。
  あわせて `.v-field__clearable .v-icon` を 18px に、`.gkill-field-side-buttons .v-btn` の左右余白を詰めてある
  ―― 戻すと欄の値が切れるか、ボタン行が折り返す（ダイアログ本体は `width: min(500px, 85vw)` 固定）
- 付ける欄・付けない欄は `convention-source-scan.test.ts` の表（`clearable_date_time_fields`）で定義している。
  同じ ref 名が「付ける画面」と「付けない画面」の両方にある（`timeis_end_*`）ので名前では決まらない
- 守るテスト: `convention-source-scan.test.ts` / `query-composables.test.ts` /
  `e2e/rykv-period-of-time.spec.ts` / `e2e/mi-operations.spec.ts`

**行判定の高さにパーセントを渡さない:** `classes/kyou-row-height.ts` の `is_row_height()` は高さを `Number.parseFloat` して 120 未満なら一覧の行とみなす。`parseFloat('80%')` は **80** なので、詳細ペインやダイアログでパーセントを渡すと行扱いになり、`mi-re-kyou-view.vue` の参照先ブロック（`v-if="!is_compact"`）が丸ごと消える。行ではない場所は `'unset'` か `'auto'` を渡すこと。例外は画像一覧（`kyou-list-view.vue` の `is_image_only`）だけで、200pxのセルに詰めるため意図的に `'100%'` を渡している。`__tests__/unit/classes/kyou-view-height-source-scan.test.ts` がソーススキャンで検査する。

**表示用の文字列に HTML タグのリテラルを埋め込まない**（2026-08-21）。表示側は `{{ }}` 補間で Vue がエスケープするので、取り除き忘れた画面では**タグが文字としてそのまま見える**。実例: `classes/format-date-time.ts` の `format_duration()` が `"23時間 6分 <br>（23.1時間）"` を返し、3つの表示箇所がそれぞれ `.replace("<br>", …)` で取り除く一方、**Dnote の集計リスト（`aggregated-list-item.vue`）と相関グラフ（`dnote-correlation-graph-view.vue` の `point_description`）は取り除いておらず `<br>` が見えていた**。
- 区切りが要るなら**本物の改行**（`format-date-time.ts` の `DURATION_LINE_SEPARATOR`）を使う。`white-space` がデフォルトのままの場所では空白1個にまとめられるので、**取り除き忘れても「今までどおり1行で出る」だけで済む**のが要点
- 改行として見せたい場所**だけ**が `white-space: pre-line` を指定する（今は `aggregated-list-item.vue` の値 span1つだけ）。値が2行になると `<td>` デフォルトの `vertical-align: middle` で前後の prefix/suffix が中間の高さにずれるので、同じ scoped style で `top` に揃えてある
- 1行で見せる場所は `to_single_line()` に通す。**`.replace(文字列, …)` を手書きしない**（最初の1個しか置換しないので区切りが増えるとエラーも出ずに取り除き漏れになる）。相関グラフの SVG `<title>` は**ネイティブのツールチップとして改行を実際に描画する**ので、ここだけは CSS 任せにできずまとめる処理が必須
- 守るテスト: `format-date-time.test.ts` / `aggregate-targets.test.ts`（TimeIs の合計・平均）/ `convention-source-scan.test.ts` の「表示文字列に HTML タグのリテラルを埋めていない」「集計リストの値が pre-line で改行を見せている」。スキャンの対象は `classes/**/*.ts` だけ（`.vue` のテンプレートには `time-is-view.vue` の `<br />` のような正当な用例がある）

**ログアウトの経路は、後片付けのあとに `mark_explicit_logout()` を呼ぶ。`clear_browser_datas` はこのログアウト済みの記録だけを消さない。** 同じ PC から開いたログイン画面は、「同じ PC ならパスワード不要」のフラグのある一般の利用者がちょうど1人なら自動でログインする（`/api/local_auto_login`。ADR-0715）。記録が無いとログアウトした直後にまた入ってしまい、管理者など別の利用者へ切り替えられない。記録は localStorage（`explicit-logout-mark.ts`）に置き、`clear_browser_datas` は退避して戻す（消すと、ログアウト後にブックマークから開いたとき `check_auth` 経由で記録が消え、自動ログインしてしまう）。記録を消すのは手動でログインに成功したときだけ。ログイン画面は**パスワード欄が空なら空文字のまま送る**（SHA-256("") を送るとサーバはパスワードなしの要求だと分からない）。問い合わせ中（自動ログインを含む）は `is_logging_in` で入力欄とボタンを止めて「ログインしています…」を出す。**true にするのは最初の await より前**（setup の中で同期で true になるので、自動ログインの間に入力欄が使える状態で出ない）、**成功したら画面を移るまで false に戻さない**（移る前に入力欄が使えるようになると、入れたのか分からない）。守るテストは `explicit-logout-mark.test.ts`（ログアウトを呼ぶ製品コードが記録を書くことのソーススキャンを含む）。

**ログイン画面は、ログイン済みでないと分かるまで隠しておく**（`login-page.vue` の `is_loading`。その間のアプリバーは「gkill」とだけ出す）。PWA は `/`（ログイン画面）から始まるので、最初から出すと、ログイン済みでも起動時の画面へ移るまでログイン画面が見える。Cookie を見る `use-login-view.ts` の `check_logined` が、ログイン済みでないときと起動時の画面へ移れなかったときだけ `requested_show_login_view` を emit する（後者を忘れるとプログレスのまま止まる）。**起動時の画面の Cookie が無ければ、設定を取得してから移る**（`has_default_page_cookie`。ログインの直後にページが読み直されると無いことがあり、そのまま進むと設定に関係なく rykv が開く）。`LoginView` は `v-show` で隠す（`v-if` だと確かめる処理ごと動かない）。**ログインできてから画面が移るまでは、同じプログレスを出し、右上に「準備中」の通知（info・2.5 秒）を出す**（`enter-after-login.ts` の `build_now_preparing_messages`。アカウント登録画面も同じ）。移れなかったときはプログレスを必ず消して、もう一度押せる状態に戻す。

**設定は「適用」を押すまでサーバへ送らない:** ApplicationConfig の子ダイアログ（tag/rep/rep_type/device/kftl_template/mi_board の struct 系6つ + Dnote / Ryuu / 「検索条件」（検索ショートカット・実行中・ダッシュボードの3セクション。触ったセクションだけ渡す））の「適用」は**組み立てだけ**で、API を1つも呼ばない。送信は `use-application-config-view.ts` の `update_application_config()` の1箇所だけで行う。子の適用先は `cloned_application_config` **だけ**で、`props.application_config` を直接書いてはいけない（書くと設定画面のキャンセルが働かなくなる）。props の差し替え（ボードツリー/タグツリーの更新）で未適用の編集が消えないようにするのは `has_pending_child_edits` の役目（ref。詳細・シンプルの両方の設定画面が、これを見て「適用」の上に未保存の案内を出す）。ロケールとダークテーマは選ばせるために即時プレビューするので、`cancel_pending_changes()` で開いた時点の値へ戻す（`use-application-config-view.ts` の `onBeforeUnmount` から呼ぶ。「戻る」と Escape は `hide()` を通らずに閉じるので、ダイアログの `hide()` に置くと戻らない。同じ瞬間に画面が外れるので、反映する watcher は `flush: 'sync'` にしておく）。言語の Cookie は「適用」が成功したときに、変わっていれば書く。**例外は ServerConfigDialog** ―― 別エンティティ（`update_server_config`）なので自分の「適用」で送る。**構造ツリーのノードに欄を足したら、6 本の `use-edit-*-struct-element-view.ts` の `apply()` 全部へコピーすること** ―― 要素編集ダイアログは既存ノードを in-place で直さず `new XxxStructElementData()` に既知の欄だけを詰め直して splice 差し替えするので、コピーし忘れた欄は「適用」のたびに、エラーも出ずに消える（読み込み・`clone()`・D&D・保存は JSON を丸ごと読み書きするので消えない）。利用者の運用メモ `description`（MCP が読む。[ADR-0632](../../../documents/adr/0632-config-tree-descriptions-for-mcp.md)）で実際にこの問題が起き、`struct-element-description.test.ts` が表の形で並べたケースで確かめる。

**例外は「意味検索の状態」のアイコン（`use-semantic-status-view.ts`）。** データ作成の開始・停止は、設定の値ではなくその場の操作なので、すぐに送る（[ADR-0137](../../../documents/adr/0137-start-and-stop-semantic-cache-from-screen.md)）。値の変更をこの形で足さない。

## 関連スキル

- [gkill-client-columns](../gkill-client-columns/SKILL.md) — rykv/mi/dashboard の列と検索
- [gkill-client-kftl](../gkill-client-kftl/SKILL.md) — KFTL（メモ帳）
- [gkill-client-tags](../gkill-client-tags/SKILL.md) — 追加/編集画面のタグ欄
- [gkill-client-rudbeckia](../gkill-client-rudbeckia/SKILL.md) — ポートとフローティングウィンドウ
- [gkill-plugin](../gkill-plugin/SKILL.md) — プラグイン本文（`plugin-html-view.vue`）の iframe への差し込み方の基準
- [gkill-find-query](../gkill-find-query/SKILL.md) — `FindQuery` の null の意味（TS 側の `undefined` 禁止を含む）

## 詳しい設計と却下案（ADR）

- [ADR-0408 Props/Emit のみ（Pinia を入れない）](../../../documents/adr/0408-props-emit-only-no-pinia.md)
- [ADR-0409 コンテキストメニュー位置は Vuetify に任せる](../../../documents/adr/0409-context-menu-position-by-vuetify.md)
- [ADR-0411 エラー表示は1つのフィードに集約し、閉じるまで残す](../../../documents/adr/0411-error-feed-stays-until-closed.md)
- [ADR-0218 `/api/get_kyou` のバージョン履歴はキャッシュ rep を順に調べて集める（取得のやり直しの通信を減らす）](../../../documents/adr/0218-get-kyou-histories-via-cached-reps.md)
