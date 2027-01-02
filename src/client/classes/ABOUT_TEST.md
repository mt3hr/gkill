# classes テスト仕様

## 概要

フロントエンドのユーティリティクラス群のテスト。汎用ヘルパー関数と、サブディレクトリ（api, datas, dnote, kftl）の各モジュールテストを含む。

## テストフレームワーク

Vitest

## `use-*.ts` にテストを書く／書かない基準

`classes/` には `use-*.ts` が300本以上あるが、**全部にテストは書かない**。
基準は「正しく動かなくなったときに、コンパイラでも型でも他のテストでも気付けないか」の1点。

**書く**:

- 純関数と、それに近い導出（`kftl-tabs.ts` / `mi-board-names.ts` / `kyou-local-insert.ts`）
- **集約先**。同じ処理が何箇所にも重複して書かれていたのを1つへまとめたもの（`abort-error.ts` は20箇所、
  `web-push-key.ts` は6箇所）。誤りがあると全箇所へ同時に影響するのに、
  規約のソーススキャンは「手書きが残っていないこと」しか見ていない
- 順序・タイミングが本質のもの（`use-registered-tag-column-filter.ts`、
  `use-rykv-columns.ts` / `use-mi-columns.ts` の列×検索）
- 相手が居るやりとり（`use-plugin-config-dialog.ts` の iframe との postMessage、
  `use-browse-zip-contents-dialog.ts` の階層導出）

**書かない**:

- `useFloatingDialog` を包んで `show()` / `hide()` / `defineExpose` するだけの薄い部品。
  ダイアログ本体のロジックを `.vue` から `.ts` へ移した棚卸しで69本増えたが、
  そのうち49本は40行未満のこれで、確認できるのは「型が通ること」だけになる
  （`src/ABOUT_TEST.md` の「型やコンパイラが保証済みのものは書かない」）
- 抽出そのものが維持されていることは `convention-source-scan.test.ts` が
  「ダイアログの `<script setup>` にロジックを残していない」で検査する

## テストファイル一覧（ユーティリティクラス）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/classes/deep-equals.test.ts` | オブジェクトの深い等価比較 |
| `src/client/__tests__/unit/classes/format-date-time.test.ts` | 日付・時刻のフォーマット処理 |
| `src/client/__tests__/unit/classes/looks-like-url.test.ts` | URL 判定ユーティリティ |
| `src/client/__tests__/unit/classes/linkify-text.test.ts` | 本文中 URL のセグメント分割（リンク化用） |
| `src/client/__tests__/unit/classes/long-press.test.ts` | `v-long-press` ディレクティブ |
| `src/client/__tests__/unit/classes/save-as.test.ts` | ファイル保存ユーティリティ |
| `src/client/__tests__/unit/classes/delete-gkill-cache.test.ts` | gkill キャッシュ削除処理 |
| `src/client/__tests__/unit/classes/use-dialog-history-stack.test.ts` | ダイアログ＋ブラウザ履歴スタック管理 |
| `src/client/__tests__/unit/classes/dialog-escape-yields-to-menu.test.ts` | ダイアログの中で開いたメニュー（ボード名・タグの候補など）があるときの Escape は、ダイアログを閉じずにメニューだけを閉じること。開いているメニューの判定（ツールチップは数えない）と、判定が Escape の無視より前にあることのソーススキャン（window の履歴スタックと、フローティングダイアログ自身の両方） |
| `src/client/__tests__/unit/classes/dialog-history-own-traversal-hidden.test.ts` | ダイアログ履歴の自前の巻き戻し（閉じる途中に unmount された子ダイアログの go(-1) など）の popstate を vue-router・Vuetify に見せない。見せると読み込み中オーバーレイの closeOnBack が遷移を中止し、vue-router の取り消しの go(-1) で親ダイアログ（打刻メモ帳）まで閉じる。ダイアログを越えて別の画面まで戻ったときは見せる |
| `src/client/__tests__/unit/classes/router-pop-listener-order.test.ts` | ダイアログ履歴の popstate リスナーが vue-router より先に登録されること。ブラウザは `window` のリスナーを登録した順に呼ぶので、後になると上の「見せない」が効かない（jsdom は `capture` を先に呼ぶため、登録の順番を見る） |
| `src/client/__tests__/unit/classes/markdown-to-html.test.ts` | Markdown → HTML 変換（見出し・表・コード・画像、サニタイズ） |
| `src/client/__tests__/unit/classes/mermaid-render.test.ts` | Markdown 内 Mermaid コードブロックの図描画 |
| `src/client/__tests__/unit/classes/foldable-struct-move.test.ts` | Struct ツリーの移動ロジック（上へ/下へ/フォルダへ移動） |
| `src/client/__tests__/unit/classes/kyou-content-text.test.ts` | Kyou の内容 / ID のクリップボードコピー用テキスト生成 |
| `src/client/__tests__/unit/classes/kyou-view-relay.test.ts` | Kyou 系イベントの中継ハンドラ一式（ビュー18件／ダイアログ20件を漏れなく登録すること、`requested_close_dialog`・フォーカス系を登録しないこと） |
| `src/client/__tests__/unit/classes/cascade-delete-kyou.test.ts` | Kyou 削除の連鎖削除（Tag/Text/Notification と参照元 ReKyou/MiReKyou、削除順、深さ上限） |
| `src/client/__tests__/unit/classes/use-confirm-delete-kyou-view.test.ts` | Kyou 削除確認ビュー（一緒に消えるものの一覧、連鎖削除の呼び出し、完了メッセージ、クローズ） |
| `src/client/__tests__/unit/classes/confirm-dialog-close.test.ts` | 確認ダイアログ（Tag/Text/Notification 削除・リポスト作成）が例外時も必ず閉じること、連打で多重リクエストにならないこと |
| `src/client/__tests__/unit/classes/edit-view-no-update-check.test.ts` | 「更新がありません」判定に `related_time` を含めること（日時だけ変更しても保存される）。履歴の古い行から開いたときは、何も変えなくても保存できること（ADR-0435） |
| `src/client/__tests__/unit/classes/delayed-loading.test.ts` | 読み込み中表示の遅延（速く終わった読み込みで明滅させない） |
| `src/client/__tests__/unit/classes/use-device-kind.test.ts` | 端末種別の判定（PC / タブレット / スマートフォン）とシングルトン性・リアクティブ性 |
| `src/client/__tests__/unit/classes/kyou-reload.test.ts` | Kyou の再取得手順（キャッシュ削除→reload→型付きデータ再取得の順、添付タグの強制再取得、同じ更新から発生した再取得を1回にまとめること、失敗時のリトライ、再取得中フラグ） |
| `src/client/__tests__/unit/classes/saved-column-tag-reconcile.test.ts` | 保存済みの列の条件へ、保存した後に増えたタグ（初期チェックあり）だけを足すこと。保存時の一覧にあったタグ・初期チェックの無いタグ・`tags=null`・AND の列・埋め込んだ列（frozen）は変更しないこと、一覧の無い旧データは `["no tags"]` だけの列しか補わないこと |
| `src/client/__tests__/unit/classes/urlog-openable-url.test.ts` | ブックマークの URL を画面でリンクにしてよいか（`openable_urlog_url`）。http / https の絶対 URL だけを前後の空白を除いて返し、`javascript:`・`data:`・スキーム無し・スキームの中のタブなどは null になること（ADR-0716）。ブラウザが開く形に直した URL を返すこと |
| `src/client/__tests__/unit/classes/timeis-row-edge-label.test.ts` | 終了した打刻の行に「開始」「終了」のラベルを出す判定（実行中の打刻と、開始・終了のどちらかを選ばずに開いた打刻には出さない）。完了したタスクの打ち消し線（Mi と MiReKyou）、テンプレートが未登録のときの案内のソーススキャン |
| `src/client/__tests__/unit/classes/kyou-local-insert.test.ts` | 追加した記録を再検索せず列へ挿入する判定と整列（判定できる/できないフィルタの区別、打刻が開始の1行で済むときだけ判定できること、どの行（開始・終了など）が出るかを判定できなくても rep・タグで外れる記録は対象外にすること、タグ・rep・カレンダー・時間帯・mi の一致判定、並び順、同じ記録を二重に挿入しないこと） |
| `src/client/__tests__/unit/classes/kyou-sort.test.ts` | 並び順ごとの並べ替えがサーバと共通の表（`testdata/kyou_sort.json`）と一致すること、配列を差し替えずに並べ替えること（ADR-0121） |
| `src/client/__tests__/unit/classes/semantic-location.test.ts` | 意味検索で見つかったファイルの中の場所（`page:3`・`entry:a.txt/line:12`・`time:12.5`）を、画面に出す文にする（ADR-0125） |
| `src/client/__tests__/unit/classes/dialog-history-on-back.test.ts` | ダイアログの中で1つ戻る操作（`onBack`）。中で戻ったときはダイアログも画面もそのままで履歴が元の位置に戻ること、戻る先が無いときは閉じること、× は途中でも1回で閉じること、手前に開いたダイアログを先に閉じること（ADR-0126） |
| `src/client/__tests__/unit/classes/dialog-history-intercept-close.test.ts` | 閉じる前の確認（`interceptClose`）。最前面のダイアログが確認を出したら戻るでも Escape でも閉じないこと、× など自分から閉じるときは通らないこと、奥のダイアログの確認は手前のダイアログを止めないこと（ADR-0429） |
| `src/client/__tests__/unit/classes/dialog-history-retry-close.test.ts` | 閉じるための戻る操作が iframe の中で使われて届かなかったとき、もう一度閉じる操作（× と Escape）で戻る操作をやり直すこと。1秒以内の連打ではやり直さないこと |
| `src/client/__tests__/unit/classes/mi-schedule-date-time.test.ts` | タスクの予定日時の時刻の補い（`fill_mi_schedule_time`）。日付だけなら開始は 0:00、終了と期限は 23:59、時刻だけ・両方空はそのまま（ADR-0511） |
| `src/client/__tests__/unit/classes/kftl-wrapped-line-count.test.ts` | メモ帳の行ラベルの高さに使う「折り返して何行になるか」（`count_wrapped_lines`）。見えない要素の高さを1行の高さで割ること、測れないときは null で見積もりに任せること |
| `src/client/__tests__/unit/classes/similar-kyous-query.test.ts` | 「類似検索」の列とダイアログの条件（期間・保管場所・タグで絞らず、非表示のタグだけ守る。件数の上限を付けない）、貼り付けた URL から ID を取り出すこと、使える環境の判定（ADR-0126） |
| `src/client/__tests__/unit/api/find-query-tree.test.ts` | 組み合わせた検索条件を作り変える関数。グループが自分では絞らないこと（`tags` / `reps` が `[]` だと0件になる）・条件が1つに戻ると元の形に戻ること・上限・保存して読み戻しても同じこと・全体の期間（ADR-0434）。Not の付け外しと、残る記録。タグの条件の外し方（ふつうの条件は絞らない、Not で裏返る条件は0件指定） |
| `src/client/__tests__/unit/composables/rykv-sidebar-combination.test.ts` | rykv のサイドバーで条件を組み合わせたときの編集。選んだ条件だけが変わる・切り替えで検索しない・入力中の内容が残る・出力した HTML ではそのまま使う。条件の要約と共有の案内（ADR-0434） |
| `src/client/__tests__/unit/classes/similar-kyous-menu-source-scan.test.ts` | 記録の種類ごとのメニューの全部に「類似検索」があること（ソーススキャン） |
| `src/client/__tests__/unit/classes/reload-needed-notice.test.ts` | 追加した記録を列へ挿入できなかったときの再読込を促す通知（ADR-0424）。info の通知を1件作ること、表示中（2.5 秒）は同じ通知を重ねて出さないこと |
| `src/client/__tests__/unit/classes/date-heading.test.ts` | カレンダー（件数・カレンダー）と地図（経路・訪問・記録）の日付の見出し（`date-heading.ts`）。`/` 区切り、範囲は同じ年なら終わりの年を省く、1日だけなら範囲にしない。4つの画面部品が共通のクラス（`date_heading_row`・`date_heading_button`）を使い、自分では文字の大きさを決めないこと、行の高さが CSS と同じ値であること（ソーススキャン） |
| `src/client/__tests__/unit/classes/kyou-calendar-model.test.ts` | rykv の件数カレンダーの「カレンダー表示」の描き分け（`kyou-calendar-model.ts`）。種類の判定（`mirekyou_*` を mi と取り違えない）、TimeIs の2行（開始・終了）を1件にまとめる、表示範囲と画面送り、型付きデータを取得する対象（Mi は全部・TimeIs はさかのぼる期間の範囲まで・月表示は点の記録の本文を取得しない）、TimeIs のブロック（実行中は今まで伸ばす・日またぎ・重なり・不正なデータ）、Mi の予定ブロックと期限のマークと作成日の終日欄、点の記録の時間帯×種類のまとめと月表示の件数バッジ、画像の idf も描くこと、チップの積み方（「+N」へのまとめ）、DTO の読み方（Go のゼロ値の時刻は値なし） |
| `src/client/__tests__/unit/classes/kyou-card-text.test.ts` | 記録のカードの右上に種類の名前を出すこと（git・ファイルのフォルダ・プラグインは保管場所の名前のまま。`kyou-kind-name.ts`）と、行の数と記録の件数が違うときだけ一覧の件数に両方を出すこと（`kyou-count.ts`） |
| `src/client/__tests__/unit/classes/exported-kyou-payload.test.ts` | 「HTML で出力」したファイルへ埋め込まれた JSON からのインスタンス生成。データクラスへ詰め替えて日時を `Date` へ戻すこと、列が `kyou_refs`（ID と行の種類）の参照から本体へ解決されること（列をまたいで同じ記録を指すこと）、項目が欠けていても空で埋めること。タスクの列でタグ・チェック状態・ボード・期間を変えると合うタスクだけが残り、戻すと全部に戻ること、「タグ」を含めない出力ではタグの条件を理由に記録が消えないこと |
| `src/client/__tests__/unit/classes/typed-data-version.test.ts` | 記録の行に合う中身のバージョンの選び方（更新日時が秒単位で同じもの、無ければ最新）。画面の遅延ロードと、出力した HTML の読み込みが同じ関数を使う |
| `src/client/__tests__/unit/classes/export-i18n.test.ts` | 出力 HTML の中のロケール（`export-i18n.ts`）。7言語だけを受け入れ（`is_supported_locale`）、ja・未対応のロケール・不正なメッセージでは埋め込みを適用しない（`apply_baked_locale`）。出力 HTML は通信をしないので、ja 以外のメッセージは埋め込みから読む |
| `src/client/__tests__/unit/classes/kyou-row-refresh.test.ts` | 記録を更新したときの一覧の行の作り直し: 打刻の「終了」の行が「開始」に変わらない・終了すると「終了」の行が増える・非 Mi の列のタスクは再検索したときと同じ1行・条件に合わなくなった行は消さない |
| `src/client/__tests__/unit/classes/kyou-local-insert-mi-parity.test.ts` | 上の mi 部分がサーバ側 `find_filter_mi_test.go` と同じ答えを出すこと（対で維持する） |
| `src/client/__tests__/unit/classes/foldable-struct-check.test.ts` | チェック状態をツリーへ単一スキャンで適用すること（旧実装との等価性） |
| `src/client/__tests__/unit/classes/use-context-menu-position.test.ts` | コンテキストメニューの表示位置（Vuetify の実測配置へ委ねるための状態管理） |
| `src/client/__tests__/unit/classes/dialog-autofocus.test.ts` | ダイアログを開いたときにカーソルを載せる入力欄の選定規則（チェックボックス・読み取り専用・非表示を除く） |
| `src/client/__tests__/unit/classes/use-application-config-view.test.ts` | 設定画面。子ダイアログの適用で props を書き換えないこと、キャンセルで言語・テーマ・期間が開いた時点へ戻ること、閉じて画面が外れるのと同時でも戻ること、「適用」が成功した後は戻らないこと、言語の Cookie は「適用」が成功して変わっていたときだけ書くこと |
| `src/client/__tests__/unit/classes/use-kyou-list-view-dialog.test.ts` | 一覧ダイアログ。20件のイベント中継と、自分で記録詳細ダイアログをホストする経路 |
| `src/client/__tests__/unit/classes/mi-board-struct.test.ts` | ボードツリーへのボードの存在判定と追加（何度実行しても重複しない、空文字スキップ、子配列の初期化） |
| `src/client/__tests__/unit/classes/mi-board-column-layout.test.ts` | ボードの列見出しの高さ定数が CSS と一致すること（2か所で管理している値の食い違いの検出） |
| `src/client/__tests__/unit/classes/gkill-tx.test.ts` | 複数書き込みを tx_id でまとめて commit_tx で確定する共通ヘルパ（ADR-0410）。work の失敗・throw・commit の失敗のどれでも discard_tx すること、commit 後の再取得がキャッシュを捨ててから引くこと |
| `src/client/__tests__/unit/classes/use-gkill-message-feed.test.ts` | 画面右上のエラー / メッセージのフィード。エラーと warning は閉じるまで残り info だけ自動で消えること、同じエラーの連続発生が ×N にまとまること、reason / kind からヒントが付くこと、null と中断は出さないこと、処理されなかった例外がコード付きで出ること、コピー用テキスト |
| `src/client/__tests__/unit/classes/use-gkill-message-feed-view.test.ts` | フィード表示（`gkill-message-feed-view.vue`）のロジック。`role="alert"` はエラーだけ（warning / info に付けると「検索完了」のたびに読み上げが割り込む）、閉じると `has_items` も変わること、「詳細をコピー」がクリップボード不可の環境（http の LAN アクセス等）で `prompt` を代わりに使い「コピーしました」を出さないこと |
| `src/client/__tests__/unit/classes/click-default-action.test.ts` | 記録の中のクリックで、ブラウザの動作を残すかどうか（`click-default-action.ts`。ADR-0431）。子が残すと決めたクリックだけ親が止めないこと |
| `src/client/__tests__/unit/classes/task-check-version.test.ts` | タスクのチェックボックスを続けて押したときの決まり（`task-check-version.ts`）。更新日時を必ず次の秒以降にすること、一覧の取り直しが届くまでは自分が保存した内容を使うこと |
| `src/client/__tests__/unit/classes/copy-text.test.ts` | クリップボードへのコピー（`copy-text.ts`）。コピーできたときだけ通知を返し、できなければ手動でコピーできる入力欄を出すこと |
| `src/client/__tests__/unit/classes/server-link-urls.test.ts` | 共有リンクとパスワード設定リンクのアドレスの作り方（`server-link-urls.ts`）。サーバのポートが付くこと、`https://` から書いたホスト名をそのまま使うこと |
| `src/client/__tests__/unit/classes/share-options-and-scope.test.ts` | 共有の「含める」のチェック欄（`share-include-options.ts`）と、作る前に出す「相手に見えるもの」（`share-scope-lines.ts`） |
| `src/client/__tests__/unit/classes/error-hints.test.ts` | `error_kind` / `reason` → ヒントの i18n キー。語彙が Go 側の `error_kind.go` / `error_reason.go` と一致し、全キーが ja / en に実在すること。メモ帳の書き間違い（`ERR000416`）には、本文に直し方が出ているのでヒントを出さないこと |
| `src/client/__tests__/unit/classes/global-exception-feed.test.ts` | `main.ts` が window / Vue に登録する例外ハンドラ（`global-exception-feed.ts`）。中断（`classes/abort-error.ts` の1実装で判定）はデフォルトの出力ごと無視、リソース読込失敗と ResizeObserver の通知は出さず、地図を読み込めなかった失敗は地図の側のフラグだけを立て、それ以外はフィードへ出すこと。Vue の errorHandler は console に出してからフィードへ |
| `src/client/__tests__/unit/classes/chunk-load-recovery.test.ts` | 画面のチャンクが読めなかったとき（`vite:preloadError`）に1回だけ読み込み直し、直後の2回目は例外をそのまま通すこと（`chunk-load-recovery.ts`。ADR-0905） |
| `src/client/__tests__/unit/classes/drag-drop-indicator.test.ts` | ドラッグ＆ドロップの挿入位置の表示（`drag-drop-indicator.ts`）。`decide_drop_position` の境界の値を表で確かめる（高さ0でも決まる）、線は常に1本で別の要素へ出すと前の線が消えること、子へ移ったあとの親の `dragleave` では消さないこと、ドラッグ中の元の要素の半透明化と `end_drag` / window の `dragend` / `drop` で線と一緒に元へ戻ること、`is_leaving_element` / `has_drag_type` の判定 |

### スキャン型テスト（型では検出できない書き間違いをソーススキャンで検出する）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/classes/relay-bundle-source-scan.test.ts` | イベントの中継ハンドラ一式を `v-on` で渡した要素に同じイベントの `@` を併記していないこと（両方登録されて2回発火する） |
| `src/client/__tests__/unit/classes/kyou-view-height-source-scan.test.ts` | 記録ビューの高さにパーセント指定を渡していないこと |
| `src/client/__tests__/unit/classes/application-config-update-fields-scan.test.ts` | 設定保存の詰め替え漏れ（書き忘れたフィールドが保存のたびに初期値へ戻る）。保存するフィールドの一覧がサーバ実装のキーと一致することも検査する |
| `src/client/__tests__/unit/classes/convention-source-scan.test.ts` | **保守で決めた規約をまとめて確かめるテスト。** `autofocus` を view のあちこちに付けていない／`:draggable` が `is_pc` 由来である／`.reload(true)` を手書きしていない／中継ハンドラ一式を `@` で展開していない／ダイアログの `<script setup>` にロジックを残していない／中断判定を手書きしていない／`v-list-item-title` に `@click` を付けていない（行の余白を押すとメニューが閉じるだけで何も起きない）／参照先を中に表示するビュー（ReKyou / MiReKyou）が `is_image_request_to_thumb_size` を固定値にせず引き継いでいる（固定の `false` だと一覧の行の中でも参照先の画像を原寸で読み、動画のメタデータも読みに行く）／日付・時刻欄の × （`clearable`）が表のとおりに付いていて、`v-model` ではなく `:model-value` + `@click:clear` で結ばれ、時刻は `''` を入れている（`v-model` だと日付欄は読み取り専用 computed への書き込みでエラーも出ずに反映されず、時刻欄は `null` が入って保存側の `=== ""` 判定に当たらない。必須の日時欄には付けない。ADR-0419）／入力欄の横に「クリア」ボタンを残していない／And / Or の切り替えを手書きしていない（アイコンは `search-logic-toggle.vue` だけが持つ）／記録の親が `@click.prevent` に戻っていない（チェックボックスの `checked` だけが古い値へ戻る。ADR-0431）、をソーススキャンで検出する。検出用の正規表現自体をテスト内の見本の文字列で確かめているので、何も検出できないスキャンのままテストが成功することがない |
| `src/client/__tests__/unit/classes/column-view-init-source-scan.test.ts` | 列ビュー（rykv / mi）の初期化順序と、新しいタグの既知判定を `emit` より前に行っていることをソーススキャンで確かめる |
| `src/client/__tests__/unit/classes/settings-views-source-scan.test.ts` | 設定画面の `.vue` テンプレートのイベントの接続をソーススキャンで確かめる。ボードのコンテキストメニューの「編集」が `requested_edit_mi_board` を emit し編集ビューのイベント処理とダブルクリックのどちらからも編集ダイアログが開くこと、時間帯の曜日ボタンが選択＝塗りつぶし・未選択＝枠線で `aria-pressed` を持つこと、記録保管場所の追加・編集画面の「最初からチェックを入れる」のラベルが `CHECK_WHEN_INITED_TITLE` であること（i18n キーが実在する取り違えは型検査も lint も通る）。アプリケーション設定の意味検索の2行が最初の表の最後にあること、サーバ設定のチェックボックスと意味検索の状態が2列ぶんの幅を使うこと |
| `src/client/__tests__/unit/classes/check-auth-login-page.test.ts` | ログイン画面ではセッション無効によるログイン画面への移動を止めること。ログイン失敗も `check_auth` と同じエラーコードの範囲を使うので、移動すると出したばかりのエラー表示がページごと作り直されて消える。ガードが `location.replace` より手前にあることもソーススキャンで確かめる |
| `src/client/__tests__/unit/classes/explicit-logout-mark.test.ts` | 「明示的にログアウトした」フラグと同じ PC の自動ログイン（ADR-0715）。`clear_browser_datas` でもフラグだけは残ること、ログアウトを呼ぶ製品コードがすべてフラグを書くこと（ソーススキャン）、フラグが無ければログイン画面が自動ログインを問い合わせてセッションが返れば成功として渡し、フラグがあれば問い合わせないこと。問い合わせ中（自動ログインを含む）は `is_logging_in` が setup の中で同期的に true になり、成功したら画面を移るまで true のままで、対象なし・拒否・通信失敗で false に戻ること、問い合わせ中は手動のログインを重ねて送らないこと。ログイン済みならログイン画面を出さずに起動時の画面へ移り、移れなかったときだけ出すこと |
| `src/client/__tests__/unit/classes/register-first-account-password.test.ts` | 初回登録画面の「同じPCならパスワード不要」（ADR-0715）。チェックを入れたらパスワード欄を両方空欄で進められ、片方だけ空欄やチェックなしの空欄は止めること・チェック欄はこの PC を指すアドレスで開いたときだけ有効になること・チェックの内容はパスワードの設定（リセットトークンを使い切る）より前に保存すること |
| `src/client/__tests__/unit/classes/abort-error.test.ts` | 中断（`AbortController.abort()`）の判定。20箇所の手書きを集約した先なので、誤りがあると全箇所へ同時に影響する。Chrome / Firefox で文言が違うため**メッセージで見るしかない** |
| `src/client/__tests__/unit/classes/nlog-amount.test.ts` | 支出の金額欄の読み取り（`parse_nlog_amount` / `split_nlog_amount`）。「支出」はマイナス、「収入」はプラスになり、負の数を打っても二重に反転しないこと、保存済みの金額を分けて読み直しても同じ値になること、小数・安全に表せない大きさ・空・読めない値を止めること（`Number('')` は 0 なので、空の判定が無いと金額 0 の支出がエラーを出さずに保存される） |
| `src/client/__tests__/unit/classes/kc-num-value.test.ts` | 数値記録の数値欄の読み取り（`parse_kc_num_value`）。`064.2` を 64.2 にして送ること、空・読めない値・表せない大きさを止めること |
| `src/client/__tests__/unit/classes/notification-service-state.test.ts` | 通知サービスがオフのときの画面側。公開鍵が空なら「届かない」と知らせること、通知を登録する6ページがどれも空の公開鍵で登録しないこと（ソーススキャン）。ブラウザが通知を拒否しているときだけ「拒否されている」と判定すること |
| `src/client/__tests__/unit/classes/scoped-enter-for-kftl.test.ts` | 文字を入れる欄の外の Enter でメモ帳を開く対象。リンクの上では開かず `preventDefault` もしないこと（キーボードでリンクを開けるように）、ボタンや `href` の無い `a` では開くこと |
| `src/client/__tests__/unit/classes/web-push-key.test.ts` | VAPID公開鍵（URL-safe base64）→ バイト列。6ページ分の重複を集約した先。パディング補完と `-_`→`+/` 置換 |
| `src/client/__tests__/unit/classes/kyou-change-bus.test.ts` | 画面間の変更を伝えるイベントバス。自分が出した通知は受けないこと、seq 付きの追記ログで同一 tick の複数件を取りこぼさないこと |
| `src/client/__tests__/unit/classes/kyou-tags.test.ts` | Kyou へのタグ付け（区切りは「、」「,」「，」のどれでもよいこと、つなぐ区切りは日本語・中国語が「、」でほかは「, 」、重複の取り除き方、削除マークの扱い） |
| `src/client/__tests__/unit/classes/kftl-tabs.test.ts` | メモ帳のタブの純関数（追加・削除・並び・保存マーカーの行数え） |
| `src/client/__tests__/unit/classes/mi-board-names.test.ts` | ボード名の並び順を設定のボードツリー順に揃えること・ツリーのルート行のクリックでボードを開かないこと |
| `src/client/__tests__/unit/classes/share-target-dedup.test.ts` | Android共有の重複を防ぐための受信履歴。再配送と意図的な再共有は内容から区別できないので、内容の完全一致と24時間以内かどうかで判定する |
| `src/client/__tests__/unit/classes/floating-dialog-z-order.test.ts` | フローティングダイアログの前面化。z-index は開いている枚数から出す（単調増加にすると Vuetify の overlay を超えてダイアログ内のメニューが背面に隠れる）、クリックせずに前面へ出す関数 `bringToFront` |
| `src/client/__tests__/unit/classes/dnote-correlation-matrix-layout.test.ts` | 相関マトリクスのレイアウト計算 |
| `src/client/__tests__/unit/classes/kyou-attached-tags-nowrap-source-scan.test.ts` | 付随タグの折り返し指定をソーススキャンで確かめる |
| `src/client/__tests__/unit/classes/kyou-detail-pane-attached-source-scan.test.ts` | 詳細ペインが付随データを出す処理のつながりをソーススキャンで確かめる |
| `src/client/__tests__/unit/classes/theme-color.test.ts` | PWA の manifest の `theme_color` が、ライト・ダークとも上のバーと同じこと（Android Chrome が画面の一番下をこの色で塗る）。サーバがテーマに合った manifest を選べるように、Cookie の名前とファイル名が Go 側とそろい、manifest の取得に Cookie が付くこと。端末の通知バーの色（`<meta name="theme-color">`）が、画面の上のバーの色と同じになること。テーマの切り替えと、戻したとき。Android アプリが画面の下の部分に使う背景色（`data-background`）も変わること。最初の色（`index.html`）がライトテーマのバーと同じこと、`main.ts` が最初の await より前に色を合わせること |
| `src/client/__tests__/unit/classes/google-map-locale.test.ts` | 地図へ渡す表示言語と地域。言語タグから地域を取ること（`ja-JP` → `JP`、数値の地域は採らない）、ロケールが `Ref` でもただの文字列でも読めること、取れないときに `undefined` ではなく空文字・`ja` になること |
| `src/client/__tests__/unit/classes/choose-ui-locale.test.ts` | 画面の表示言語の決め方。設定で選んだ言語（Cookie）が先、無ければ `en-US` のような地域付きのブラウザの言語から主言語を取り、7言語のどれでも Windows の言語に合う言語で開くこと、繁体字の中国語も zh で開くこと、どれにも当たらなければ英語。Cookie が無いときに `ja` を書き込むと、英語の PC でも必ず日本語で開いてしまう。`set_locale` は、文言の読み込み中に別の言語へ変えたら、最後に選んだ言語になること |
| `src/client/__tests__/unit/classes/google-map-options-source-scan.test.ts` | 地図を描くビューが表示言語と地域をローダへ渡していることをソーススキャンで確かめる。渡さないと読み込み URL に `undefined` が入り、ラベルが表示言語に従わない。ローダは最初の1回だけを採るので、2つの地図が同じ1実装から値を取っていることも確かめる |
| `src/client/__tests__/unit/classes/service-worker-webmanifest-route-source-scan.test.ts` | PWA の manifest 専用ルートが `precacheAndRoute` より先に登録され、ネットワークを先に見る戦略になっていること。後ろにあると precache の古い manifest が返り続け、theme_color やアイコンを変えても端末へ永久に届かない |
| `src/client/__tests__/unit/classes/tx-bundle-source-scan.test.ts` | 複数書き込みの保存経路（`use-add-*-view` / `use-edit-*-view` / リポスト作成 / 連鎖削除）が `run_in_tx` を通し、Kyou の add_*/update_* ごとに `tx_id` を付けていること（ADR-0410）。トランザクションを使わずに Kyou を書くのはチェック切り替え・打刻終了の単発書き込み4本の許可リストに限る。守られていなくても型検査も既存テストも通ったまま「本体だけ書けてタグが無い記録」が残るのでスキャンで検査する |
| `src/client/__tests__/unit/classes/drag-drop-source-scan.test.ts` | 並べ替えの D&D（`drag-drop-indicator.ts`）が前提にするテンプレートの形をソーススキャンで確かめる。`dnote-item-table-view.vue` の列を並べる2つの v-for が `:key="listIndex"`（添字）のままであること（安定 id にすると、列を消したあとにドロップした項目が隣の列へ入る）、`foldable-struct.vue` のドラッグを受ける2つの tr が見出しの `foldable_struct_header` を持ち `@dragleave` / `@dragend` を処理していること（無いと tr 全体で測って3分割の境界がずれる）。検出ロジックの自己検査を含む |
| `src/client/__tests__/unit/classes/use-plugin-rep-names.test.ts` | プラグインが提供する記録保管場所の名前の一覧（右クリックメニューが「編集」「削除」を出すかの判定に使う）。取りに行くのは1回だけで、失敗したら次に使うときに取り直すこと、名前の無い記録をプラグインの記録とみなさないこと |

## テスト内容

- **deep-equals**: ネストされたオブジェクト、配列、プリミティブ値の等価比較
- **format-date-time**: 日付文字列のフォーマット変換、ロケール対応
- **looks-like-url**: URL 形式判定（http/https、相対パス等）
- **linkify-text**: 本文テキストの URL / 非 URL セグメント分割（末尾約物のトリム、括弧対応、和文区切り）
- **long-press**: Vue カスタムディレクティブの登録・発火タイミング
- **save-as**: Blob ダウンロードの処理フロー
- **delete-gkill-cache**: Service Worker キャッシュのクリア処理。Cache API の無いブラウザ（HTTPS でも localhost でもない URL で開いたとき）では、例外を出さず何もせずに終わること
- **markdown-to-html**: Markdown ファイル（.md/.markdown）のリッチ HTML 変換とサニタイズ
- **mermaid-render**: ```mermaid コードブロックの SVG 描画
- **use-dialog-history-stack**: ブラウザバックでダイアログ閉じ、フォワードでダイアログ維持、複数ダイアログの順次閉じ、プログラマティック閉じ、Escape閉じ、Branch C/D ロジック
- **foldable-struct-move**: 同一親内の上下入れ替え、フォルダ/ルートへの移動、自分自身・子孫フォルダ・非フォルダへの移動拒否と失敗時のツリー保全、移動先候補列挙
- **kyou-view-relay**: `build_kyou_view_relay` が18イベントを漏れなく登録すること、`build_kyou_dialog_relay` がそこへフォーカス系2件を足した20イベントを登録すること、`requested_close_dialog` を登録しないこと、引数をそのまま渡すこと、`overrides` で指定したイベントだけ差し替わること
- **cascade-delete-kyou**: 付随する Tag / Text / Notification と参照元 ReKyou / MiReKyou の論理削除、多段参照の再帰探索、循環参照・自己参照での停止、逆引きを全部終えてから削除し Kyou 自身は最後に消すこと、1件失敗しても残りを全部送ってエラーを集約すること、`force_reget` の付与、削除済み ReKyou をたどらないこと、同一 id は `update_time` 最新の1件だけ消すこと、深さ上限での打ち切り、`errors: null` で throw しないこと、共有画面では何もしないこと
- **use-confirm-delete-kyou-view**: 削除成功時に `deleted_kyou` と `requested_close_dialog` を emit すること、例外時もエラーを出したうえで閉じること、削除中の二重押しでリクエストを重ねないこと
- **confirm-dialog-close**: Tag / Text / Notification の削除確認とリポスト作成の各ダイアログが、成功時も例外時も必ず閉じること、連打してもリクエストが1回だけであること
- **edit-view-no-update-check**: 本文を変えずに関連日時だけ変更しても更新リクエストが送られること（kmemo / kc）、本文も日時も変えなければ「更新なし」で閉じないこと
- **delayed-loading**: しきい値未満で終わった読み込みではインジケータを立てないこと、しきい値を超えたら立てて完了で下ろすこと、待ち時間を指定できること
- **use-device-kind**: 実機UAを使った端末種別の判定（タッチ搭載Windowsノートは PC、トラックパッドなしの iPad はタブレット、iPad + トラックパッドは PC、スタイラス対応スマートフォンはスマートフォン、Android WebView のスマホ/タブレット、UA-CH 優先、短辺600pxのフォールバック）、`matchMedia` が無い環境では PC として扱うこと、`useDeviceKind()` を何度呼んでもイベントの登録が増えず同一参照を返すこと、メディアクエリ変化が取得済みの ref に伝わること

## 実行方法

```bash
npm run test_client_unit
```

## 関連ドキュメント

| サブディレクトリ | テスト仕様 |
|----------------|-----------|
| `api/` | [api/ABOUT_TEST.md](api/ABOUT_TEST.md) |
| `datas/` | [datas/ABOUT_TEST.md](datas/ABOUT_TEST.md) |
| `dnote/` | [dnote/ABOUT_TEST.md](dnote/ABOUT_TEST.md) |
| `kftl/` | [kftl/ABOUT_TEST.md](kftl/ABOUT_TEST.md) |
| `lantana/` | 独立テストなし。`LantanaFlowerState` 等の enum 型定義のみ。テストは `datas/lantana.test.ts` でカバー |
