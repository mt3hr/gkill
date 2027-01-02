---
name: gkill-client-columns
description: "rykv / mi / dashboard の列と検索で必ず守る条件。列の同一性 query_id、初期化順序、検索を期間で分割しない、追加した記録の一覧への差し込み（kyou-local-insert.ts）、その場で作ったタグを列条件へ足す、ほかの画面への変更の反映（kyou-change-bus.ts）、Mi のボード名の並び順、ツリーのフォルダ・ルートの除外を扱う。rykv と mi はコピー由来の対称実装なので修正は必ず両方へ。use-rykv-columns.ts・use-mi-columns.ts・use-dashboard-page.ts・use-kyou-list-view.ts・kyou-local-insert.ts・use-registered-kyou-local-insert.ts・use-registered-tag-column-filter.ts・kyou-change-bus.ts・mi-board-names.ts・use-foldable-struct.ts を編集するとき必読。「検索結果が別の列に出る」「追加した記録が一覧に出ない・直後に消える」「画面が読み込み中のまま固まる」の調査でも必読。"
---

# rykv / mi / dashboard の列×検索で必ず守る条件

対象: `src/client/classes/use-rykv-columns.ts` / `use-mi-columns.ts`（**対称実装。修正は必ず両方へ**）/ `use-dashboard-page.ts` / `use-kyou-list-view.ts` / `kyou-local-insert.ts` / `use-registered-kyou-local-insert.ts` / `use-registered-tag-column-filter.ts` / `kyou-change-bus.ts` / `mi-board-names.ts` / `use-foldable-struct.ts` / サイドバーの各クエリエディタ

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

**rykv/mi の「列×検索」で必ず守る条件**（2026-08-09 に、検索結果が別の列へ届く不具合を無くしたときに決めた。守らないと「検索結果が別の列に出る」が再発する）: 列の同一性は `query_id`（**列を作ったときだけ ID を発行し、以後変えない**）。`:key`・DOM id・テンプレート ref 逆引き（`get_kyou_list_view`）・`abort_controllers` / `search_seqs`（Map）のキーは全部これ。列リロード・画像トグル・サイドバー clear 系で**ID を発行し直してはいけない**（列が remount され、検索結果がどの列のものか分からなくなる）。検索は列ごとの世代番号 `search_seqs` で「最後の検索だけが書き戻せる」。`focused_query` を更新してよいのはフォーカス列の検索だけ（無条件更新するとサイドバーが別の列の条件に置き換わり、query_id が重複して結果が別の列へ届く）。サイドバー編集の宛先は `focused_column_index` ではなく `querys.findIndex(query_id)` で解決する。検索ボタンはサイドバーの `generate_query(列のquery_id)` で「今見えている条件」から検索する（`rykv_hot_reload` OFF 時は編集が列に保存されないため。なおデフォルトは **ON**、サーバデフォルト値 true）。サイドバーの `emits_current_query` は**再生成結果が同期済みクエリと同値なら emit しない**（フォーカス切替で子ビューのprops同期で余分なイベントが自動的に届くのを検索にしないための値比較ガード。これが働かないと「検索中の列をクリック→実行中の検索がabortされ最初からやり直し」が再発する。`generate_query` は同期済みクエリを渡すと同じ内容を返すこと —— とくに `include_*_mi` をtrue固定にして食い違わせない。`rykv-sidebar-mechanical-emission.test.ts` が守る）。`use-rykv-columns.ts` と `use-mi-columns.ts` はコピー由来の対称実装なので**修正は必ず両方へ**（`rykv-view-search-routing.test.ts` / `mi-view-search-routing.test.ts` が対で確かめる）。フォーカス切替時の検索を止める処理は**コールバック式 `run_with_sidebar_search_suppressed(fn)` だけ**を使う（`skip=true → fn()でリアクティブ書き込み → nextTick(解除)` の順が本質。書き込みより先に nextTick を登録すると、Vue の nextTick が resolvedPromise へ直結して解除がウォッチャ flush より先に走り、抑止が一度も働かない — 2026-08-10 のタブフリーズが再発した原因）。サイドバーの子クエリビュー（Rep/Tag/TimeIs/Map/Calendar）は **props 同期では emit しない**：TimeIs は同期経路に `disable_emits=true` + `pre_uncheck_all=true`（累積させない）、Map は同期時 emit なし + radius ウォッチャの値ガード、Calendar は `clicked_date` の同じ値なら emit しないガード（`sidebar-child-query-sync-emission.test.ts` が守る）。`use-kyou-list-view.ts` の `scroll_to` は世代カウンタ + 上限（2秒）つきで、打ち切り時は scrollTop を直接代入する（無限リトライに戻すと 0 件列への 50ms 周期の強制レイアウトが増え続ける）。 別の列へ届いた経緯と却下案は [ADR-0405](../../../documents/adr/0405-column-identity-query-id.md)。

**共有ページ（`/shared_page`）はこの列の機構を一切使わない。** rykv も mi も専用のビューに分かれている（`shared-rykv-view.vue` + `use-shared-rykv-view.ts` / `shared-mi-view.vue` + `use-shared-mi-view.ts`）。列の ID 発行・`search_seqs`・列状態の localStorage・サイドバー連携を持たない —— 共有は「渡された検索結果を1列で見せるだけ」で、何を見せるかはサーバ側（共有リンクに紐づく検索条件）が決めている。**モードのフラグを持たず、読み取り専用であることは子へ渡すリテラルで表す**のが共有側の書き方。ここの条件を直すとき共有側を探しても何も無いのが正しく、逆に共有側へモードのフラグを戻してはいけない（以前は rykv のビューを共用していて、列の機構が共有では一度も動かない、使われないコードだった）。

**記録ビュー（`/simple_record_view`）も列の機構を一切使わない。** 新しいアカウントのデフォルト画面（`simple-record-view.vue` + `use-simple-record-view.ts`、サイドバーは `simple-record-view-query-sidebar.vue`）で、列は1本・条件はワード・記録分類・タグ（OR）だけ・毎回組み立てて保存しない（`classes/simple-record-view-query.ts`。記録分類の `null` は「設定の初期チェックのまま」）。列の機構が守っている約束のうち要るもの —— 古い検索を捨てる世代番号と中断、ApplicationConfig の読み込み後に初期化、追加した記録の差し込み（`useRegisteredKyouLocalInsert` を列1本の配列で使う）、一覧の配列を in-place で直す —— は**自前で守り直している**ので、列の側を直したら記録ビューに同じ問題が無いかを見ること（自動では反映されない）。サイドバーの見出し（キーワード・記録分類・タグ）は**デフォルトで3つとも外れていて、外れている節では絞らない**（タグは `tags = null` なので、見出しを付けるまでは ADR-0404 の消え方をしない。付けると rykv と同じく初期チェックのタグで絞る）。rykv へは条件を引き継がず、ポート（rudbeckia）にも画面切替メニューにも載せない。シンプル表示 / 詳細表示はデフォルトの画面だけで表す（`classes/display-mode.ts`）。経緯と却下案は [ADR-0423](../../../documents/adr/0423-simple-record-view-is-a-separate-implementation.md)。

**rykv も mi も通常画面と HTML 出力でビューが分かれていて、モードのフラグは1つも無い。** 普段使う画面（`rykv-view.vue` + `use-rykv-view.ts` / `mi-view.vue` + `use-mi-view.ts`。アプリバーの中身・編集系のダイアログ・FAB・ヘルプ）と HTML 出力（`exported-rykv-view.vue` / `exported-mi-view.vue`。題名だけ）が、**同じ列の子**（`rykv-columns-view.vue` + `use-rykv-columns.ts` / `mi-columns-view.vue` + `use-mi-columns.ts`）をホストする。何ができるかは子へリテラルで渡す（`:enable_context_menu="false"` など）ので、**子の中で「出力かどうか」を判定してはいけない** ―― `application_config.for_export_kyou` を列の機構から読むのも禁止（あれは深い子へ props が届かないサイドバーの各節のための別経路）。ラッパの持ち物はスロット（`app_bar_title` / `app_bar_actions` / `dialogs` / `fab`）で差し込み、**`dialogs` スロットには中継ハンドラのまとまりと列の状態をスロット props で渡す** —— 保存した記録は再検索せず列へ差し込むので、ダイアログの emit が列の中継ハンドラへ渡っていないと「追加した記録が一覧に出ない」になる。**mi の `dialogs` スロットは rykv より1つ多い**（`sub_view_focus_relay`。mi の打刻追加ダイアログだけがダイアログの中のフォーカス移動を上げてくるので、無くすとフォーカス列が追従しなくなる。型検査でもテストでも検出できない）。**「何ができるか」の props は rykv と mi で集合が違う** ―― mi には集計・マップ・列の「＋」が無く、代わりにボードの D&D（`enable_board_drag_drop`。書き込みなので出力では false。判定はテンプレートと `move_board_task()` の2か所）とボードの列を開く可否（`enable_open_board_column`。出力で true にするとHTML に埋め込んでいない `query_id` の列ができて**空のボードが開く**）がある。**通常画面と HTML 出力で同じ値になるものは props にしない**（意味の無いフラグを作らない）。経緯と却下案は [ADR-0418](../../../documents/adr/0418-split-rykv-views-by-mode.md)（rykv）と [ADR-0420](../../../documents/adr/0420-split-mi-views-by-mode.md)（mi）。**どの画面として開くかを選ぶのは出力ページ（`exported-kyou-page.vue`）がHTML に埋め込んだ画面の種類（`screen`）を見て 1 回だけ**で、ビューへモードのフラグを戻さない。出力した mi のサイドバーは絞り込める節だけを残し（ワードと並び順は `v-show` で隠す。並び順はサーバ側の処理なので出力先に無い）、ボードツリーのクリックはHTML に埋め込んだボードへフォーカスを移すことしかできない。経緯は [ADR-0421](../../../documents/adr/0421-exported-page-picks-view-by-screen-mark.md)。**`does_kyou_match_query` が見るものは、`build_exported_api`（`exported-kyou-payload.ts`）で画面を描く前に記録へ付ける**（タグ・`typed_mi` / `typed_mirekyou`。保管場所の木は mi でも組む）。欠けていても、開いた直後は判定を通らないので正しく見え、条件を1つ変えた瞬間に全部の記録が消える（[ADR-0417](../../../documents/adr/0417-exported-sidebar-narrows-only.md)）。「タグ」を含めない出力ではタグの条件を外してから判定する（Not で裏返る条件は `null` ではなく `[]`。[ADR-0422](../../../documents/adr/0422-exported-html-keeps-only-what-was-chosen.md)）。

**サイドバーの子クエリビューは rykv と mi の共有コンポーネント**（`calendar-query.vue` ほか）。片方の画面でしか試さずに出荷してはいけない。「期間」の開始時刻・終了時刻を足したときも、`use-rykv-query-editor-side-bar.ts` と `use-mi-query-editor-sidebar.ts` が同じ getter（`get_start_time` / `get_end_time`）を呼ぶだけなのでサイドバー2本は変更なしで動いたが、**デフォルト期間の再計算だけは2実装に分かれている**ので、期間まわりを触るときは両方を見ること。E2E も両方を見る（`rykv-calendar-period.spec.ts` が rykv と mi の節を1本で検査する）。時刻の丸めとデフォルト値の基準は [gkill-find-query](../gkill-find-query/SKILL.md) と [ADR-0414](../../../documents/adr/0414-period-filter-time-of-day-in-sidebar.md)。

**rykv/mi/dashboard の初期化順序**（2026-08-17 に「初期取得の完了まで全画面を隠す」段階を外して確立）。順序は **列の枠を確定 → 可視化 → 検索**で、`inited` / `is_loading` は初期検索の完了に依存しない。守るべき約束:
- **`init()` の起動条件は `props.application_config.is_loaded` の watch**。サイドバーの `@inited` へ戻してはいけない ―― あれは「その節が描けた」の集約でしかなく、節を1つ画面から外すだけで画面ごとスピナーで固まる（経緯は ADR-0407）
- **サイドバーの `inited` 集約は無い**が、`inited_*_for_query_sidebar` の各フラグは**残す**。子へ `:inited` prop として渡り、子が「初回同期か再同期か」を判定している（消すと props 同期のたびにチェックが列をまたいで累積する）
- **`init()` は hot reload の ON/OFF で分岐せず、列の枠（`querys` / `querys_backup` / `match_kyous_list`）を検索より前に確定させる**。1本ずつ足すと「列が確定した瞬間」が定義できず、復元中にユーザが列を足したとき `search(i, ...)` の固定 index と衝突する。`querys_backup` を先に埋めるのは、自動で届く余分なイベントが `search()` の `deep_equals` 早期returnで確実に無視されるようにするため
- **`init()` で `skip_search_this_tick` を true のままにしない。** あれは「直後の1tickに届く余分なイベントを無視する」一時的なフラグで、初期化中かどうかの判定に流用すると、自動で届く emit が1つ届いただけで `onSidebarUpdatedQuery` が消費し、複数列のとき1列目の完了で抑止が途中で解ける。抑止は `run_with_sidebar_search_suppressed` だけを使う
- **復元の検索は `preserve_scroll=true`** で呼ぶ。`inited` が早い段階で true になるので、指定しないと `search()` が `scroll_to(0)` を呼び出し、保存済みのスクロール位置を上書きする
- **復元の検索の後ろに、列のスピナーやスクロールを触る後始末をつながない。** それらは `search()` の世代番号の確認が受け持つ。世代番号を見ない `set_loading(false)` をつないでいたころは、初期検索の途中で検索し直すと、中断されてすぐ戻った復元の検索が新しい検索のスピナーを消していた（`rykv-view-initial-load.test.ts` / `mi-view-initial-load.test.ts` の「新しい検索のスピナーを消さない」）
- **`onSidebarUpdatedQuery` に「初期化が終わるまで捨てる」早期returnを置かない。** 初期検索の実行中でもユーザの編集は通す。同じ `query_id` を共有するので `abort_controllers` が復元を中断し、`search_seqs` の世代番号の確認が遅れて届いた復元結果を捨てる（＝ユーザの編集が優先される）
- **`onColumnScrollList` は検索中の列の通知を捨てる。** リストを空にした副作用のスクロール通知を取り込むと `preserve_scroll` の復元先が0で上書きされ、保存位置にも0が残る
- **E2E の準備完了の判定はルート要素の `data-gkill-view-ready`**（`is_view_ready` = `inited && !is_restoring_columns && running_search_count === 0`）。全画面オーバーレイが初期検索を待たなくなったので、`.v-overlay .v-progress-circular` の `.first()` は列のスピナーを見つけてしまい「出る前に `toBeHidden` が通る」時間ができる。`crud-helpers.ts` の `waitForColumnViewReady` がこの属性を待つ。**真偽値をそのまま bind してはいけない**（Vue は false のとき属性ごと消すので「属性の有無」で判定するセレクタが正しく働かなくなる）
- **①（ApplicationConfig 待ち）は残す。** 未ロードでデフォルトクエリを作るとデフォルト期間と強制非表示タグがエラーも出ずに抜ける（`generate_default_query_for_rykv` が設定を読むため。初回起動のユーザだけに起きる）
- **設定取得の失敗で、スピナーを出し続けない。** `application_config_load_failed` を true にしてオーバーレイの中身をエラー＋再試行ボタンへ差し替える（文言は既存の `FAILED_GET_APPLICATION_CONFIG_MESSAGE` / `RELOAD_TITLE`）
- dashboard は列を持たないが同じ方針。初回ロードは日付変更時と同じ `fetch_for_date()` に統一し、パネル単位のローディングで進行を見せる
- 守るテスト: `rykv-view-initial-load.test.ts` / `mi-view-initial-load.test.ts`（対）/ `column-view-init-source-scan.test.ts`（ソーススキャン）/ `dashboard-page-reload.test.ts` の「ApplicationConfig 取得の失敗」節 / `e2e/column-view-initial-load.spec.ts` 却下案と、@inited が偶然機能していた理由（→ ADR-0407）は [ADR-0406](../../../documents/adr/0406-visualize-before-initial-search.md)。

**検索を期間で分割して複数回 `get_kyous` を送ってはいけない**（2026-08-18 に入れて 08-19 に撤去）。
総時間が伸び、スピナーが回り続けているように見え、**境界のレコードがどちらの範囲にも入らず、気づかないうちに抜ける**
（SQL は `.Unix()` の秒切り捨て、`passesPeriodFilter` はナノ秒で、精度が違う）。
狙いどおりにならなかった理由の内訳は [ADR-0401](../../../documents/adr/0401-do-not-split-search-window-in-client.md)。

ピークメモリのために分割するなら、固定費を1回で済ませられる**サーバの中**でやること。
**列に部分的な結果を出さないこと** ―― 件数カレンダー・Dnote・Ryuu・フッタの件数はどれも
「列が全件を持っている」前提で書かれていて、一部しか無い状態ではエラーも出さずに間違える
（Ryuu は列の配列をサーバ検索の代わりに使うので、間違った「近くの記録」を返す）。
フッタの件数は `has_loaded` が true になるまで出さない。守るテストは
`rykv-view-search-routing.test.ts` の「検索は期間が広くても1回で取得する」「検索中の列に部分的な結果を出さない」。

**意味検索の「未作成の件数」は列ごとに持つ。** 応答の `semantic_pending_count` を `use-rykv-columns.ts` / `use-mi-columns.ts` の `semantic_pending_counts`（query_id → 件数）へ入れ、フォーカス中の列の分だけをサイドバーへ渡す。検索を始めたとき・列を閉じたときに消す。1つの変数で持つと、同時に検索している別の列の応答で、見ている列と違う件数が出る。rykv と mi は同じ作り。
見つかったファイルの中の場所（`semantic_locations`。query_id → 記録の ID → 場所）も同じ3か所で入れ・消す。行に渡すのは `KyouListView` の prop だけで、`Kyou` に書き込まない（同じ記録が別の検索で別の場所になる）。
似た記録（`similar_kyou_id`）の列も、意味検索の列と同じに扱う（近さはサーバでしか計算できないので、追加した記録をその場で挿入しない。`kyou-local-insert.ts`。[ADR-0126](../../../documents/adr/0126-similar-records-are-a-search-condition.md)）。

**「類似検索」は、ライフログビューでは右端に列を足して開き、ほかの画面（mi を含む）ではダイアログで開く**（**rykv と mi が対称でない、数少ない所**。[ADR-0126](../../../documents/adr/0126-similar-records-are-a-search-condition.md)）。守ること:
- 見分けるのは `similar-kyous-column.ts` の provide / inject だけ。ライフログビューの中にある一覧のダイアログ・記録のダイアログ・打刻メモ帳は、自分で開かずに上へ渡し、列の手前に残らないように先に閉じる。inject は単独で呼び出すと動かないので、テストはコンポーネントの中で動かす（`similar-kyous-open-route.test.ts`）
- 列の条件は `build_similar_kyous_column_query`、ダイアログの条件は `build_similar_kyous_query` だけで作る。列は標準の条件を元にするので、件数の上限・近さの下限のような、サイドバーに欄の無い項目が残りうる。残すと件数が切られ、サイドバーの作り直しで条件が変わって検索がもう一度走る（守るテスト: `rykv-sidebar-mechanical-emission.test.ts`）
- 同じ記録の列がもうあれば、足さずにその列へ移る
- ダイアログは何回たどっても1枚のまま。戻る操作は `useDialogHistoryStack` の `onBack` で前の一覧へ戻る（`use-similar-kyous-dialog.ts`）。たどるたびに履歴を足すと、× で閉じるときに足した数だけ巻き戻すことになる

**rykv のサイドバーは、条件を組み合わせた列では、選んだ条件だけを各節に渡す**（[ADR-0434](../../../documents/adr/0434-combine-conditions-in-sidebar.md)。mi には無い）。守ること:
- `whole_query`（列の条件の全体）と `query`（選んでいる条件）を取り違えない。各節へ渡すのは `query`、比べる・送る・ID を見るのは `whole_query`。組み合わせていなければ同じもの（`use-combined-query.ts`）
- `generate_query()` は、選んだ条件だけを差し替えた**全体**を返す。選んでいない条件が1つでも変わると、列を押しただけで検索し直す
- 「複数検索条件」のチェックは、条件に項目を持たず `has_combination` で決まる。外す前の組み合わせは `use-combined-query.ts` が覚えるだけで、保存しない。条件を作り直す処理（クリア・保存した条件の呼び出し）を足したら `forget_combination()` を呼ぶ
- Not は条件の中身ではない。各節から作った条件には入っていないので、`replace_condition` が元の行から引き継ぐ。並び順・全体の期間・タグを足す処理・追加した記録の判定は、Not の条件を別に扱う（`list_conditions_for_new_tags`・`exclude_rows`）
- 選択の切り替えでは `updated_query` を出さない。切り替える前に、各節に入力中の内容を全体へ入れる（自動で検索しない設定では、入れないと消える）
- 中の条件の `query_id` は条件を見分けるためのもので、列の `query_id` とは別。列を探すのに使わない
- 集計・地図・ヒートマップへ期間を渡すときは、`calendar_start_time` を直接読まず `overall_calendar_range` / `with_overall_calendar_range` を通す
- 地図へ渡す条件（`gps_log_map_query`）は、選択中の列を最後に検索した条件のまま。日を選んでも条件の期間を書き換えない（何日も続く打刻の途中の日が0点になる）。日は `start_time` / `end_time` だけで表す
- 地図の取り直しは `build_gps_log_condition` の `key` で決める。条件の参照や `deep_equals` で決めると、新しいタグを作って列の条件に足されただけで、全部の月を取り直す
- 条件を送るのは「経路」「訪問」だけで、「記録」には送らない。送ると「位置が分からない記録」が増える（[ADR-0436](../../../documents/adr/0436-narrow-map-positions-by-find-query.md)）
- 追加した記録の判定（`decide_combined_rows`）は、判定できない条件が結果を左右するときだけ再読み込みを促す。合わせ方はサーバの `find_filter_combination.go` と同じ
- 守るテスト: `rykv-sidebar-combination.test.ts` / `find-query-tree.test.ts` / `kyou-local-insert.test.ts` / `e2e/rykv-query-combination.spec.ts`

**一覧の下の並び順アイコンは、再検索せずに手元の配列を並べ替える**（rykv の列だけ。`is_show_sort_button` を渡した `KyouListView` に出る。[ADR-0121](../../../documents/adr/0121-kyou-sort-type-in-find-query.md)）。守ること:
- 並べ替えは `kyou-sort.ts` の `sort_kyous_in_place` で**配列を差し替えずに**行う（`focused_kyous_list` と、通信中の `refresh_kyou_in_list` が同じ配列を持っている）
- `querys` / `querys_backup` / `focused_query` の `sort_type` を `run_with_sidebar_search_suppressed` の中でそろえ、`save_column_querys()` で保存する。検索中に押されたら、届いた結果を今の `sort_type` で並べ直してから列へ入れる
- 押していない列の並び順は、条件から自動で決まる（「意味」「類似」は近い順、ほかは関連日時順）。**押したら `is_sort_type_selected` を立てる。** 立てないと、次に条件を変えたときに選んだ順が戻る。決めるのは `normalize_result_options`（`kyou-sort-type.ts`）だけで、条件を組み立てる処理は最後に `inherit_result_options` を通す（[ADR-0128](../../../documents/adr/0128-choose-sort-type-automatically.md)）
- 近い順に要る近さは、応答の `semantic_scores` を query_id ごとに持つ（未作成の件数と同じく、検索を始めたとき・列を閉じたときに消す）
- **列が関連日時の新しい順だと決めつけない。** 集計（Dnote）と関連情報（Ryuu）へは関連日時順に並べたものを渡し、`scroll_to_time` は全部の行から近い行を探す
- 守るテスト: `rykv-column-sort.test.ts` / `kyou-sort.test.ts`

**記録の追加は再検索せず、その1件を列へ差し込む**（2026-08-15）。追加系ビューは `registered_kyou` だけを出し、`requested_reload_list` は「サーバが Kyou を返さなかった」ときの代替手段だけになった。2026-12-13 からは、差し込めないときも列を再検索しない（ADR-0424）。受け取る処理は `use-registered-kyou-local-insert.ts` 1つで、rykv / mi / dashboard がこれを使う。判定と整列は純関数 `classes/kyou-local-insert.ts` にあり、判定の内容は `server/gkill/api/find_filter.go` と同じものをコピーしている。守るべき約束:
- **`/api/get_kyou` は FindQuery を受けない**ので、「その列の条件に一致するか」はクライアントで判定する。判定できるのは rep / タグ（完全一致・大小無視、`"no tags"` 判定用の特別な値つき）/ カレンダー（両端含む）/ 時間帯 / mi のボード名（大小**区別**）・完了状態・`include_*_mi`。判定できないのは本文検索（チェックだけ入れて語が1つも無いときは、サーバも絞り込まないので判定できる。画面の条件では文字が `keywords` だけに入るので、`words` と `keywords` の両方を見る）・意味検索と似た記録（`semantic_text` / `similar_kyou_id`。近さはサーバでしか計算できない）・TimeIs・地図・playing・画像のみ・`rep_types`（rep_name→rep_type の対応表がクライアントに無い）で、**これらを使う列は再検索せず、再読み込みを促す通知を出す**（下の項目）。判定を足すときは「判定できないものを判定できると誤って宣言しない」ことがすべて —— 誤ると、例外もエラーも出ないまま、条件に合わない行が出る
- **追加をきっかけに列を再検索しない。差し込めないときは再読み込みを促す通知（`MSG9000029`、info・2.5 秒）を出す**（ADR-0424）。差し込めないのは、列の条件を判定できない・記録が何行で出るかを判定できない・取得し直せない、のどれか。`requested_reload_list` と変更バスの `reload_list` を受けたときも同じ。通知は `reload-needed-notice.ts` が、同時に1枚だけ表示するように減らす（列が複数・ポートで並べた画面・KFTL の複数行で同時に届くため。フィードは info をまとめない）。打刻は開始の行と、列が `include_end_timeis` で終了時刻があれば終了の行も組み立て、条件に合う行だけを差し込む（`build_timeis_rows`・`insert_kyou_rows_sorted`。**1行にまとめない** —— サーバの検索結果も2行のまま。2026-12-22、ADR-0424 の追記）。非 Mi の列の Mi・MiReKyou は、リポジトリは日時の種類（作成・期限・開始・終了など）ごとの行を返すが `replaceLatestKyouInfos` が代表の1行に集約する（`_start` → `data_type` の辞書順 → 表示時刻の降順。未完了なら `mi_check`）。型付きデータが読めていれば同じ種類の行を組み立て、条件に合う行から同じ順位で1行を選んで差し込む（`pick_mi_row_for_non_mi_column`。**合う行をすべて差し込まない** —— 再検索と行の数が食い違う）。型付きデータが読めないときだけ判定できない（2026-12-14、ADR-0424 の追記）。何行で出るかを判定できなくても、削除済み・rep・タグで外れると分かれば対象外にする（通知を出さない）。ダッシュボードは Mi リストと `dnote_kyous` の両方へ差し込み、Dnote は手元の記録で集計し直す（取り直さない）。変更バスへの `reload_list` の発行は残す —— playing と打刻メモ帳は今までどおり自分で取り直す
- 並び順は、列の `sort_type` が省略時以外なら `compare_kyous`（`kyou-sort.ts`）の順。省略時は非mi=`RelatedTime` 降順（**`.Unix()` 相当に秒へ切り捨ててから**比較。ミリ秒のままだと同一秒の隣接行で位置がずれる）、mi=ソート基準の時刻の昇順で**未設定は末尾**。mi の「未設定」は `typed_mi` ではなく `data_type` のサフィックスで判定する（一覧の既存行は `typed_mi` が未ロードなので、`typed_mi` を要求する比較子は既存行に対して動かない）
- **更新したときも、打刻とタスクの行は `replace_kyou_rows` で作り直す**（2026-12-24、ADR-0424 の追記）。取り直した Kyou で行をそのまま置き換えない —— サーバの `get_kyou` は打刻を常に `timeis_start` で返すので、「終了」の行が「開始」に変わり、終了した打刻の「終了」の行も出ない。`refresh_kyou_in_list` には列の条件を `column_query` で渡す（渡さないと行の種類を保って中身だけ差し替える）。条件に合わなくなった行は消さない。戻り値が true（行の数か位置が変わった）なら、件数カレンダーと Dnote を更新し直す。詳細・ダイアログ・選択中の1行は `to_refreshed_row`（rykv と mi の両方。`reload_query_of` で列の条件から取り直しの条件を作る）。一覧の中で日付の位置へ送るときは、日時の無い行を `has_mi_sort_key` で除く。ダッシュボードは、編集・削除のときも追加と同じく手元の記録で集計し直す（`reaggregate_dnote_debounce`）。守るテスト: `kyou-row-refresh.test.ts`
- 差し込みは **in-place `splice`**。`focused_kyous_list` は `match_kyous_list[focused_column_index]` へのエイリアスなので、参照ごと差し替えると件数カレンダーや Dnote とのつながりが切れる（数十万件のコピーも避けられる）。ただし Dnote は reload を直接呼ぶ方式なので配列を触るだけでは更新されず、明示的に呼び直すこと
- `add_*` の応答は **クラスに変換していない JSON そのもの**（`related_time` が文字列、`clone()` も無い）。受信時に必ずクラスのインスタンスに変換する
- KFTL は送信全体をサーバの1つの tx で書くので、**`added_kyou` は返らない**。サーバの `submit_kftl_text` が `created[]` に id を返し、クライアントは応答を受けた**あと**に `get_kyou` で取得してから emit する（`use-kftl-view.ts` の `emit_saved_kyous`。取得のやり直しは `gkill-tx.ts` の `fetch_committed_kyou`。2026-09-15 から追加/編集/削除画面も同じ tx の流れ、ADR-0410）。「終了」系は既存 TimeIs の更新なので `updated_kyou`
- 守るテスト: `kyou-local-insert.test.ts` / `kyou-local-insert-mi-parity.test.ts`（Go の `find_filter_mi_test.go` と対）/ `registered-kyou-local-insert.test.ts`（rykv・mi 両方でパラメタライズ）/ `reload-needed-notice.test.ts` / `dashboard-view-reload.test.ts` / `simple-record-view.test.ts` / `kftl-submit-emits.test.ts` 判定できない条件の一覧と却下案は [ADR-0402](../../../documents/adr/0402-insert-registered-kyou-locally.md)、再検索をやめた理由と却下案は [ADR-0424](../../../documents/adr/0424-do-not-research-columns-on-added-kyou.md)。

**利用者がその場で作ったタグは、開いている列の検索条件へ足す**（2026-08-19）。
直している不具合は **「タグを付けて追加した記録が、追加した直後に一覧から消える」**。
根本原因はデフォルトクエリにその時点の全タグの一覧が保存され、後からタグを追加しても反映されないこと（詳細は ADR-0404）。タグが1つも無い時期に作られた列は
`tags = ["no tags"]` だけになり、**タグの付いた記録が1件も通らない**（サーバ検索と一覧への差し込みの両方で除外され、
**エラーも警告も出ない**）。実装は `classes/use-registered-tag-column-filter.ts` の1つで、
rykv / mi が同じものを使う。守るべき約束:
- **使ってよいのは「そのタグがタグツリーに無かった」という確実に判定できる事実だけ。** 未知だった＝利用者がついさっき
  作った＝「意図的にチェックを外した」ことは原理的にありえない。逆に**既知のタグは触らない**（「保存後に増えたタグ」と
  「利用者が外したタグ」は現状の保存データでは区別できない）。推測しないので新しい保存フィールドは要らない
- **判定は `emits('registered_tag', …)` より前に、同期で行う。** emit 先（`use-rykv-page.ts` / `use-mi-page.ts`）の
  `check_tag_update` がタグツリーへ足したあとでは、「ついさっき作った」ことは二度と分からない。
  順序は `column-view-init-source-scan.test.ts` がソーススキャンで確かめる
- **`tags_and === true` の列には足してはいけない。** AND は `query.tags.every(...)` なので `["no tags", "新タグ"]` の積は
  必ず空になる（新タグ付きの記録は `has_no_tags === false` で除外され、タグ無しの記録は `has_tag_name(新タグ)` で除外される）。
  足しても目当ての記録は残せず、ほかの記録を巻き込んで**列を丸ごと消す**。`tags === null` の列も触らない（元から通る）
- **`querys` と `querys_backup` を同じ tick でそろえ、`run_with_sidebar_search_suppressed` で包む。** `querys_backup` がずれると
  サイドバーの自動で届く余分なイベントが `search()` の `deep_equals` 早期returnで無視されなくなる
- **条件を足した列は再検索しない。代わりに、検索を止めている間に、書き換えと一緒に保存と `focused_query` を揃える**（`onColumnsPatched`、ADR-0424）。
  目当ての記録は、このあと届く `registered_kyou` の差し込みが取り込む。再検索していたころは `search()` の `set_saved_*` が保存していたので、
  自分で保存しないと**次回起動時だけ列の条件が古く戻る**。フォーカス列の `focused_query` を古いまま残すと、次にサイドバーから検索したとき
  古い条件で列が上書きされて、足したタグが消える
- **1tick ぶんためてから1回だけ処理する。** `add_tags_to_target` はタグを1件ずつ登録して1件ずつ emit するので
  （`kyou-tags.ts`）、まとめないと新タグ3つで列の条件の書き換えと保存が3回走る
- **ポート（rudbeckia）へも配る。** タグが検索条件に反映されるようになったので `kyou-change-bus.ts` の
  「タグは配る必要が無い」という前提が崩れた。publish するのは**未知と判定した発生元だけ**で、
  受け手は既知判定を**やり直さない**（届く頃にはツリーに入っているので、必ず判定できない）。`apply_registered_tag` は
  optional（dashboard / playing は列のタグ絞り込みを持たない）。受け取る側では `reload_list` のまとめより**先**に適用する
  （再検索していたころ、逆だと古い条件のまま全件取り直していた）
- **この修正だけでは直らなかったもの**: 他端末で作られたタグ、過去に作ったタグ（2026-12-15 に下の節で補った）、
  プラグインKyouのタグ（今も残る）。根本的な対処（デフォルトクエリにタグの一覧を保存するのをやめる）が別件である理由は ADR-0404
- 守るテスト: `registered-tag-column-filter.test.ts` / `new-tag-column-search.test.ts`（rykv・mi 両方）/
  `column-view-init-source-scan.test.ts` / `kyou-change-bus.test.ts` /
  `e2e/regression-fixes.spec.ts` の「新規タグを付けて追加した記録が、画面遷移せずに一覧へ残る」
  （**画面遷移しないことが本質** ―― 遷移するとデフォルトクエリを作り直すので、この不具合を再現できない） デフォルトクエリにタグの一覧が保存されるという根本原因と、この修正で直らない範囲は [ADR-0404](../../../documents/adr/0404-add-unknown-tag-to-column-filter.md)。

**保存済みの列の条件へ、保存した後に増えたタグを足す**（2026-12-15）。
直している不具合は **「新しいアカウントの列が `["no tags"]` だけのまま変わらず、クリアして再読込しても戻る」**。
純関数は `classes/saved-column-tag-reconcile.ts`、rykv / mi の `init()` が復元の直後に呼ぶ。守るべき約束:
- **列の条件を保存するときは、保存した時点のタグ名の一覧も書く**（`save_column_querys()`。localStorage の隣のキー
  `rykv_find_kyou_querys_known_tag_names` / `mi_…`、末尾に付ける番号の規則も同じ）。条件だけ保存すると、次の復元で
  「利用者が外したタグ」を「後から増えたタグ」と取り違えて足し直す。**FindKyouQuery には入れない**（`generate_query` が同じ内容を返す性質が崩れる）
- **足すのは「今のツリーで初期チェックあり、かつ保存時の一覧に無い」タグだけ。** `tags === null`・`tags_and === true` の列は触らない
  （上の節と同じ理由）。一覧の無い旧データは `["no tags"]` だけの列しか補わない。HTML 出力の API は `frozen` を返し、HTML に埋め込んだ列を書き換えさせない
- **タグ名一覧の SW キャッシュは、タグが増えうる処理で捨てる。** `add_tag` に加えて `submit_kftl_text`（「。タグ」はサーバ側で付く）と
  `delete_updated_gkill_caches`（更新があれば）。捨てないとタグツリーが古いまま残り、「クリア」が作り直すデフォルトの条件まで `["no tags"]` に戻る
- 守るテスト: `saved-column-tag-reconcile.test.ts` / `rykv-view-initial-load.test.ts`・`mi-view-initial-load.test.ts`（対）/
  `delete-updated-gkill-caches.test.ts` / `gkill-api.test.ts` / `exported-kyou-api.test.ts` 却下案は [ADR-0425](../../../documents/adr/0425-reconcile-saved-column-tags-with-snapshot.md)。

**ほかの画面への変更の反映（`classes/kyou-change-bus.ts`）**
- **購読側へ渡してよいのは emit を含まない適用関数だけ。** 中継ハンドラ（`crudRelayHandlers`）を渡すと適用のたびに `emits(...)` が走ってホストが再 publish し、通知が無限に繰り返される。そのために `onDeletedKyou` は `apply_deleted_kyou`（適用のみ）と `onDeletedKyou`（適用＋emit）に分けてある
- **通知は seq 付きの追記ログ。** スカラー（最新の1件）だと同じ tick に複数件起きたとき最後の1件しか見えず、残りがエラーも出ずに失われる（KFTLの複数行保存が典型）
- **`KyouChangeBus.last_seq` は Ref ではなくメソッド。** Ref をそのまま公開すると、チャネルのオブジェクトが `reactive()` に包まれたとき Vue が自動アンラップして `.value` が `undefined` になり、**エラーも出ずに変更が伝わらなくなる**（テストのハーネスで実際に起きた）
- **バスは props で配る。`provide`/`inject` にしない。** 既存のテストは `useRykvView({props, emits})` をコンポーネントインスタンスの外から直接呼び出すので、`inject()` は警告を出してデフォルト値を返す ＝ 変更が伝わっていなくてもテストが成功する
- **`new_reload_batch()` は発生元のビューが発行**し、自分のローカル適用と通知の両方に同じ値を使う。ホスト側で発行すると `kyou-reload.ts:226` の合流条件（`started_at >= requested_at`）に間に合わず、同じ Kyou を画面の枚数ぶん取りに行く
- **自分が出した通知は受けない**（`origin_id`）。受けると発生元が二重適用する。追加は `insert_kyou_sorted` の id 重複判定で二重にならないが、削除と取得のやり直しは防げない
- **`reload_list` はたまった通知を処理するたびに1回へまとめる。** まとめないと1回の KFTL 保存で開いている画面ぶんの全件検索が走る
- **後から開いたウィンドウは購読開始時点の最大 seq から始める。** 0 から始めると過去の変更を全部再生する
- **`requested_reload_kyou` を破棄しない。** タグ・テキスト・通知の変更はこれしか出さないので、配らないと付随データの変更が他の画面に一切届かない
- **`requested_update_check_kyous` は配らない。** 列ごとの選択状態であり、rykv/mi では未実装（throw する）
- ポートのFABから追加した記録も配る（発生元 `rudbeckia-page`）。配らないと「＋から足したのに並べている一覧に出ない」になる
- 守るテスト: `e2e/rudbeckia.spec.ts` / `kyou-change-bus.test.ts` / `kyou-change-propagation.test.ts` / `dashboard-view-reload.test.ts` / `dashboard-page-reload.test.ts` / `column-view-init-source-scan.test.ts` / `kftl-dialog-host.test.ts` / `rykv・mi-view-initial-load.test.ts`（対）

**Mi のボード名の並び順とボードツリーのクリック**（2026-08-16）。純関数は `classes/mi-board-names.ts`、守るテストは `mi-board-names.test.ts` / `mi-board-query.test.ts`。
- **ボード名プルダウンの並び順は ApplicationConfig のボードツリーを基準にする。** `get_mi_board_list` は Go の map を順に読んで集めているので**順序を保証しない**（`dao/reps/mi_repositories.go` / `mi_re_kyou_repositories.go`。interface の doc コメントにも明記）。並べ替えずに `:items` に渡すと読み込むたびに並びが入れ替わるので、5箇所の `v-select`（add/edit Mi・add/edit MiReKyou・設定のデフォルトのボード）はどれも `sort_mi_board_names_by_config_order()` を通す
- 並べ替えは **`computed`** で表現する。`use-edit-mi-view.ts` / `use-mi-re-kyou-schedule-fields.ts` には `application_config` の watch が無く、ある側の watch も**参照同一性**しか見ないので（設定ダイアログでの並べ替えのような deep な変更では発火しない）、代入時に1回ソートするとボードを並べ替えても更新されない。API の生の一覧は `mi_board_names_source` に持ち、`update_board_name()` の push 先もそちら
- 設定画面だけは並べ替えの基準が **`cloned_application_config`**。子のボード構成ダイアログの「適用」は clone にだけ書くので、props を見ると並べ替え直後にデフォルトボードのプルダウンだけ古い順で取り残される
- **設定にしか無いボードも候補に出す**（2026-12-22 から）。ボード構造の「ボード名追加」で作ったボードにはまだタスクが無く、`get_mi_board_list` に出てこないので、足さないと作ったのに選べない。**ただし「すべて」は除く。** `append_all_mi_board()` が入れる仮想ノードで実在のボードではないので、Mi/MiReKyou のボード名候補に混ぜてはいけない
- **サイドバーのボードツリーのルート行では何も開かない**（`resolve_clicked_mi_board_names()`）。ルートは `folder_name=''` で描いていて見た目は空白だが `.tree_item { min-width: 200px }` のクリック領域が残っており、クリックすると `click_group_by_user()` が**自分自身の key（`__root__`）を含めて**サブツリー全部の key を上げてくる。そのまま通すと `__root__` という名前の列 + ボードの数だけの列が一度に開く。判定は「フォルダ扱いのノード（`is_dir` か `board_name` が空）の key が混ざっていたらグループ行のクリック → 何も開かない」。**ツリーに無い key は開く** ―― 作った直後で `append_not_found_mi_boards()` がまだ取り込めていないだけかもしれず、除外すると「ボードをクリックしても何も起きない」（エラーも出ない）になる
- 共有の `use-foldable-struct.ts` の `click_group_by_user` は**触らない**。自分の key を含める挙動は tag/rep/timeis のチェックボックスの処理も使っており、そちらは「フォルダ行クリックで配下を一括チェック」が意図された機能（`foldable-struct-check.test.ts` が同じ結果になることを確かめている）。直すのは読み取り側（下記）

**ツリーの「入れ物」（フォルダとルート）を検索条件へ混ぜない**（2026-08-16）。判定は `pages/views/foldable-struct-model.ts` の **`is_struct_container_node(struct)`**（`is_dir` またはキーが `__root__`）の1つだけ。守るテストは `foldable-struct-selected-items.test.ts` / `collect-inited-tag-names.test.ts`。
- ルートとフォルダは並べ替えのための入れ物でしかないのに、`key` にはフォルダ名が（ルートは `__root__` が）そのまま入る。チェックの入ったノードの key は**そのまま検索条件（`tags` / `reps` / `devices_in_sidebar` / `rep_types_in_sidebar` / `timeis_tags`）として使われる**ので、入れ物を混ぜると実在しない名前の条件が紛れ込む。**OR検索では無害だが AND検索（`tags_and` 等）では必ず0件になる**ため、症状が出るときだけ出る
- ルート行は `folder_name=''` の空白行（`.tree_item { min-width: 200px }`）としてクリックでき、クリックすると `click_group_by_user` が `__root__` を含めてくる。**誤クリックだけで条件に入る**
- 除外する場所は4つ: `use-foldable-struct.ts` の `get_selected_items()`（画面操作の経路。tag/rep/timeis の3コンポーザブルが**唯一この関数から**条件を読む）、`collect-inited-tag-names.ts`、`find-kyou-query.ts` の `device_name_walk` / `rep_type_name_walk`（デフォルトクエリ経路）、同 `apply_rep_summary_to_detaul` の `collect_checked_keys`。**最後のものは `indeterminate=false` のクリアが入れ物にも要るので、walk は打ち切らず集合へ入れないだけにする**
- **フォルダ名と同名のタグが実在しても条件から抜けない。** `apply_check_state_to_struct` が key 一致でツリー全体を調べて末端のほうにもチェックを入れるため。実運用の `TAG_STRUCT` ではフォルダの大半が同名タグを持たないただの入れ物で、しかもその一部は `check_when_inited=true` で保存されている ―― つまり誤クリックしなくてもデフォルトの検索条件に実際には存在しないタグが入りうる
- 入れ物かどうかを `is_dir` だけで見ないこと。保存済みJSONのルートに `is_dir` が無い実例があり（`gkill-api.ts` は `children` が falsy のときしかtrue にしない）、そのときルートは**末端のノードとして描かれて `__root__` がそのまま条件に入る**
- 入れ物のモデル `is_checked` は**表示するかどうかの判定にも使わない**（2026-09-13）。グループ行のチェックボックス表示は `use-foldable-struct.ts` の `update_check()` が**配下の末端だけ**から決める（末端が全部チェック→チェック、一部または indeterminate な末端→indeterminate、末端が0個→未チェック）。フォルダの `is_checked` が true になるのはフォルダ行を直接クリックした経路だけで、末端を1つずつチェックした経路や、クエリからの再同期（`get_selected_items()` は入れ物を返さないので `pre_uncheck_all` でフォルダは false に戻る）では false のまま。それを数えると、フォルダ自身はチェック表示なのにその親だけが**「子が全部チェック済みなのに indeterminate」**になる。守るテストは `foldable-struct-update-check.test.ts`

## 関連スキル

- [gkill-client-foundation](../gkill-client-foundation/SKILL.md) — 必ず併読（中継ハンドラのまとまり・Kyou の再読込・updated_kyou）
- [gkill-client-tags](../gkill-client-tags/SKILL.md) — `add_tag` → `registered_kyou` の順序（一覧への差し込みの前提）
- [gkill-client-rudbeckia](../gkill-client-rudbeckia/SKILL.md) — 複数枚の保存キー分離・ウィンドウホスト
- [gkill-find-query](../gkill-find-query/SKILL.md) — 一覧への差し込みの判定は `find_filter.go` と同じ判定をコピーしたもの

## 詳しい設計と却下案（ADR）

- [ADR-0401 検索を期間で分割しない](../../../documents/adr/0401-do-not-split-search-window-in-client.md)
- [ADR-0402 追加した記録は一覧へ差し込む](../../../documents/adr/0402-insert-registered-kyou-locally.md)
- [ADR-0404 未知タグを列条件へ足す](../../../documents/adr/0404-add-unknown-tag-to-column-filter.md)
- [ADR-0405 列の同一性は query_id](../../../documents/adr/0405-column-identity-query-id.md)
- [ADR-0406 可視化を初期検索より先に](../../../documents/adr/0406-visualize-before-initial-search.md)
- [ADR-0407 init は ApplicationConfig ロード後](../../../documents/adr/0407-init-on-application-config-loaded.md)
- [ADR-0423 記録ビューは列の機構を使わない別実装](../../../documents/adr/0423-simple-record-view-is-a-separate-implementation.md)
- [ADR-0425 保存済みの列の条件へ、保存後に増えたタグを足す](../../../documents/adr/0425-reconcile-saved-column-tags-with-snapshot.md)
- [ADR-0434 条件の組み合わせは、選んだ条件だけを今の各節で編集する](../../../documents/adr/0434-combine-conditions-in-sidebar.md)
- [ADR-0121 記録の並び順は検索条件に持ち、画面の切り替えは手元で並べ替える](../../../documents/adr/0121-kyou-sort-type-in-find-query.md)
- [ADR-0118 意味検索は gkill の中で計算し、ベクトルは文ごとに持つ](../../../documents/adr/0118-semantic-search-runs-in-process.md)
