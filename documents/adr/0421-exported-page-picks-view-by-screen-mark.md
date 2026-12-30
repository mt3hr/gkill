# ADR-0421: 出力 HTML は埋め込んだ画面種別でマウント先を選び、mi のサイドバーは絞れる節だけ残す

| | |
|---|---|
| Status | Accepted |
| Date | 2026-11-24 |
| Sources | [ADR-0420](0420-split-mi-views-by-mode.md)（mi をモードごとに分けた決定） / [ADR-0415](0415-exported-view-is-a-separate-flag.md)（出力モードと通信の1点止め） / [ADR-0417](0417-exported-sidebar-narrows-only.md)（出力のサイドバーは絞り込み専用） / `src/client/classes/exported-kyou-payload.ts` の `ExportedScreen` / `src/client/pages/shared-page.vue` の `view_type` の出し分け |
| Supersedes | なし |
| Superseded-by | なし |
| Anchors | `src/client/classes/exported-kyou-payload.ts` の `screen` の doc コメント、`src/server/gkill/api/req_res/export_kyou_html_request.go` の `Screen` |

## Context

利用者の判断で、タスク画面（mi）からも「HTML で出力」できるようにする。
ADR-0420 で mi をモードごとのビューへ分け、出力のラッパー（`exported-mi-view.vue`）も用意した。
残っているのは「出力したファイルを開いたとき、どちらのビューとしてマウントするか」。

収集はどちらも列の検索条件で動くので共通で、外枠（`embed/export/template.html`）も1つ。
違うのは**開くときのビュー**と、**サイドバーで何が絞れるか**だけ。

出力先のサイドバーは「埋め込んだ記録を絞ることしかできない」（ADR-0417）。
判定は `kyou-local-insert.ts` の `does_kyou_match_query` をそのまま使うので、
Kyou 単体では判定できない条件（ワード・TimeIs・地図・playing）は見ない。
rykv のサイドバーはその節を `v-show` で隠している。

mi のサイドバーには rykv に無い節が2つある ——「並び順」（`mi_sort_type`）と
「ボード」（ボードツリー）。並び順は**サーバ側の処理**（`apply_mi_projection`）で、
出力先には無い。ボードツリーのクリックはボードの列を開く操作で、埋め込んでいないボードを開ける。

## Decision

**埋め込みに画面種別の項目を1つ足し、出力ページがそれを見てマウント先を選ぶ。**

- 埋め込みの `screen`（`rykv` / `mi`）。要求（`ExportKyouHTMLRequest.Screen`）に載り、
  サーバがそのまま埋め込みへコピーする
- **選ぶのは `exported-kyou-page.vue` の1箇所だけ。** ビューの中にモードのフラグを戻さない
  （ADR-0418 / ADR-0420）。先例は共有ページ（`shared-page.vue` の `view_type` の出し分け）
- **未定義の値と、値が無いときは `rykv` として扱う。** だからこの項目を足す前に出力したファイルもそのまま読める。
  **`schema_version` は上げない**（世代を上げると、上げる前の出力が読めなくなるほうの事故になる）
- ただし**サーバは未定義の `screen` を 400 で拒否する**（`InvalidExportKyouHTMLOptionError`）。
  出力先が未定義の値を rykv として扱うので、通すと「mi を出したのに rykv として開く」が気づかないうちに起きる

**列の題名は埋め込まない。** 埋め込んだ列の検索条件に `mi_board_name` が入っているので、
ボード名はそこから出す（null なら `MI_ALL_TITLE`）。足すとボード名が条件と題名の2箇所に載り、
片方だけ直すとずれる。

**出力した mi のサイドバーは、絞れる節だけ残す。**

| 節 | 出力先 | 理由 |
|---|---|---|
| ワード | 隠す | Kyou 単体では判定できない。TS でワード検索の判定の4つ目の実装を書かない（ADR-0417） |
| 並び順 | 隠す | 並べ替えはサーバ側の処理で出力先に無い。出したままだと触っても何も起きない |
| 保存済み検索条件の FAB | 隠す | 出力先で開いても意味が無い（rykv と同じ） |
| 完了状態 / ボード / タグ / 期間 | 残す | `does_kyou_match_query` が判定できる |

**隠すのは `v-show`。** `generate_query()` が各節の template ref から値を集めるので、
`v-if` で消すと null 参照になる。

**ボードツリーのクリックは、埋め込んだボードへフォーカスを移すことしかできない**（`enable_open_board_column=false`）。
開いていないボードを開けると、埋め込んでいない `query_id` の列ができて `get_kyous` が空を返し、
**空のボードが開く**（エラーも警告も出ない）。

出力用 API（`GkillAPIForExportedKyou`）に2本足す。どちらも共有用のクラスのままでは使えない ——
`get_saved_mi_find_kyou_querys` はデフォルトクエリ1本を返してボード構成が復元されず、
`get_mi_board_list` は throw する（rykv では使わないので共有用のクラスに実装が無い）。

**ボードツリーは埋め込む前に絞り込む**（`pruneExportApplicationConfigStructs`）。
絞り込まないと、出力に含めなかったボード名が渡した相手に読まれる。ボード名は利用者が付けた名前で、
それ自身が知られたくない情報になりうる。許可集合は列の `MiBoardName` から作り、
`null`（「すべて」）の列が1本でもあれば絞らない。

## Rejected alternatives

- **埋め込みに列の題名も足す** — ボード名が「埋め込んだ列の条件」と「埋め込んだ題名」の2箇所に載る。片方だけ直したときに題名と中身が食い違い、しかも食い違っても例外は出ない。条件から出せるものを二重に持たない。
- **画面ごとに別の出力ページを作る** — 外枠のビルド（`vite.export.config.ts`）がエントリ2本になり、`codeSplitting: false` で1チャンクへまとめる前提が崩れる。外枠は記録0件でも必ず含まれる分なので、2本に増やすと出力の大きさが倍になる。
- **ビューの中で `application_config.for_export_kyou` を見て出し分ける** — ADR-0418 / ADR-0420 の逆行。あのフラグは「深い子へ props が届かない」サイドバーの各節のための別経路で、列の機構には持ち込まない。
- **`schema_version` を上げる** — 値が無いときはデフォルトとして扱えるので、上げる必要が無い。上げると「上げる前の出力が読めない」ほうの事故になる（出力は利用者の手元と相手の手元に残り続ける）。
- **未知の `screen` をサーバで通し、出力先で rykv として扱う** — 「mi を出したのに rykv として開く」が気づかないうちに起きる。クライアントのこの扱いは**古い出力を読むため**のもので、新しい要求の誤りを見逃すためではない。
- **出力先でも並べ替えられるようにする** — 並べ替えを出力用 API へ渡せば（絞り込みの `narrow_column_kyous` と同じ方法で）できるが、`apply_mi_projection` の並びの2実装目になる。利用者の判断で「節を隠す」に決めた。
- **`collectKyouBundle` の `ViewType` を mi のとき `"mi"` にする** — あの値は `collectTypedDatas` を丸ごと飛ばし、そこには `MiReKyous` の収集も入っている。mi のボードには「すでにある記録をタスクにしたもの」が並ぶので、**その行だけが中身なしで出る**（エラーは出ない）。型別データは列の `IDs` で絞って引くので、`"kyou"` のままでも mi のボードに無い型が増えることはない。
- **mi 用の「対象」の文言を rykv と使い回す** — mi の画面では列がボードなので「表示中のすべての列」と出る。利用者の判断で2キー足した。

## Consequences

- **出力ダイアログは画面を props で受け取る**（`screen` だけ）。ホストするラッパがリテラルで渡す。
  集計とマップを選べるかは `use-export-kyou-html-view.ts` が `screen` から導く（`can_choose_dnote` / `can_choose_map`）。
  以前は別の props で渡していたが、`screen` と食い違う組み合わせを作れるのでまとめた（ADR-0418 の「見せかけのフラグを作らない」）。選べない区画は**要求の時点で false 固定**にする ——
  欄を `disabled` にするだけだと、選択済みの値が送信まで残って、画面種別と中身が食い違う。
- i18n に「表示中のすべてのボード」「フォーカスされているボード」の2キーが増えた（7言語）。
  `src/server/gkill/api/embed/i18n/locales/` は生成物なので
  `npm run copy_i18n_to_app_embed`（`prepare_install` の一部）で追随する。
  **忘れると `MustLocalizeMessage` が panic する。**
- **mi のサイドバーの共有フッタから「HTML エクスポート」が実際に動くようになった。**
  これまでは `mi-query-editor-sidebar.vue` がそのイベントを中継しておらず、
  ボタンは出ているのに押すとダイアログが閉じて何も起きなかった（バグ修正でもある）。
- ボードツリーは出力先では `append_not_found_mi_boards()` と `append_all_mi_board()` で
  埋め込んだデータから組み直す。利用者の設定した木をそのまま埋め込まないのは、
  含めなかったボード名が残るため（タグ・rep と同じ理由。ADR-0417）。
- **mi でも記録保管場所の木（`rep_struct`）を組む**（2026-12-31 に追加）。mi のサイドバーに保管場所の節は無いが、条件を変えたときの `reps` はこの木から作られる。
  組まずにいると、木が無い利用者の出力は開いた時点で例外になり、木にタスクの保管場所が無い利用者の出力は条件を変えると0件になる。端末と記録種別の木は rykv だけでよい。
- 出力した mi では、記録の追加・編集・完了のチェック・ボードの移動ができない。
  チェックは `is_readonly_mi_check`、ボードの移動は `enable_board_drag_drop` が止める（ADR-0420）。

## Evidence

実測なし —— 「並び順が出力先に無い」ことと「`ViewType: "mi"` が `MiReKyous` の収集も飛ばす」ことは
`kyou_bundle_collector.go` を読んで分かったもの（コード由来）。
出力した HTML を `file://` で開いて、ボードごとに読めること・通信が1本も出ないことを確かめた
（`mi-export-html.spec.ts` が同じことを機械で見る）。

## Related tests

- `src/server/gkill/api/gkill_server_api/handle_export_kyou_html_test.go` — 画面種別が埋め込みに入ること（指定なしは rykv）、未定義の画面を拒否すること。**外枠が embed に無いビルドでは skip する**（CI の Go ジョブはフロントをビルドしない）
- `src/server/gkill/api/gkill_server_api/export_config_struct_test.go` — ボードツリーの絞り込み（出力に含めなかったボード名が残らないこと・「すべて」の判定用の特別な値は常に残ること・`null` の列が1本でもあれば絞り込まないこと）
- `src/client/__tests__/unit/classes/exported-kyou-payload.test.ts` — 画面種別の読み取り（`mi` だけを読み、値が無いときと未定義の値は `rykv` として扱う）
- `src/client/__tests__/unit/api/exported-kyou-api.test.ts` — `get_saved_mi_find_kyou_querys` と `get_mi_board_list`（埋め込んだ Mi / MiReKyou のボード名を返す。共有用のクラスは throw する）
- `src/client/__tests__/unit/composables/exported-kyou-page.test.ts` — 画面種別で、組む木を選ぶこと（mi はボードツリーとタグ、画面種別が無ければ rykv でボードツリーを組まない）、mi でも条件の `reps` にタスクの保管場所が入ること
- `src/client/__tests__/unit/composables/export-kyou-html-view.test.ts` — 要求に `screen` が乗ること、選べない区画が false 固定で送られること、「対象」の文言が画面で変わること
- `src/client/__tests__/e2e/mi-export-html.spec.ts` — 出力した mi を `file://` で開いてボードとして読めるまでの一連の確認
