# classes テスト仕様

## 概要

フロントエンドのユーティリティクラス群のテスト。汎用ヘルパー関数と、サブディレクトリ（api, datas, dnote, kftl）の各モジュールテストを含む。

## テストフレームワーク

Vitest

## `use-*.ts` にテストを書く／書かない基準

`classes/` には `use-*.ts` が300本以上あるが、**全部にテストは書かない**。
基準は「壊れたときに、コンパイラでも型でも他のテストでも気付けないか」の1点。

**書く**:

- 純関数と、それに近い導出（`kftl-tabs.ts` / `mi-board-names.ts` / `kyou-local-insert.ts`）
- **集約先**。同じ処理が何箇所にも手書きされていたのを1つへ寄せたもの（`abort-error.ts` は20箇所、
  `web-push-key.ts` は6箇所）。壊れると全箇所へ同時に波及するのに、
  規約のソース走査は「手書きが残っていないこと」しか見ていない
- 順序・タイミングが本質のもの（`use-registered-tag-column-filter.ts`、
  `use-rykv-columns.ts` / `use-mi-columns.ts` の列×検索）
- 相手が居るやりとり（`use-plugin-config-dialog.ts` の iframe との postMessage、
  `use-browse-zip-contents-dialog.ts` の階層導出）

**書かない**:

- `useFloatingDialog` を包んで `show()` / `hide()` / `defineExpose` するだけの薄いラッパ。
  ダイアログ本体のロジックを `.vue` から `.ts` へ移した棚卸しで69本増えたが、
  そのうち49本は40行未満のこれで、確認できるのは「型が通ること」だけになる
  （`src/ABOUT_TEST.md` の「型やコンパイラが保証済みのものは書かない」）
- 抽出そのものが維持されていることは `convention-source-scan.test.ts` が
  「ダイアログの `<script setup>` にロジックを残していない」で見張る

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
| `src/client/__tests__/unit/classes/dialog-escape-yields-to-menu.test.ts` | ダイアログの中で開いたメニュー（板名・タグの候補など）があるときの Escape は、ダイアログを閉じずにメニューへ譲ること。開いているメニューの判定（ツールチップは数えない）と、判定が Escape の握りつぶしより前にあることのソース走査（window の履歴スタックと、フローティングダイアログ自身の両方） |
| `src/client/__tests__/unit/classes/dialog-history-own-traversal-hidden.test.ts` | ダイアログ履歴の自前の巻き戻し（閉じる途中に unmount された子ダイアログの go(-1) など）の popstate を vue-router・Vuetify に見せない。見せると読み込み中オーバーレイの closeOnBack が遷移を中止し、vue-router の取り消しの go(-1) で親ダイアログ（打刻メモ帳）まで閉じる |
| `src/client/__tests__/unit/classes/markdown-to-html.test.ts` | Markdown → HTML 変換（見出し・表・コード・画像、サニタイズ） |
| `src/client/__tests__/unit/classes/mermaid-render.test.ts` | Markdown 内 Mermaid コードブロックの図描画 |
| `src/client/__tests__/unit/classes/foldable-struct-move.test.ts` | Struct ツリーの移動ロジック（上へ/下へ/フォルダへ移動） |
| `src/client/__tests__/unit/classes/kyou-content-text.test.ts` | Kyou の内容 / ID のクリップボードコピー用テキスト生成 |
| `src/client/__tests__/unit/classes/kyou-view-relay.test.ts` | Kyou 系イベント中継束（ビュー18件／ダイアログ20件を漏れなく張ること、`requested_close_dialog`・フォーカス系を張らないこと） |
| `src/client/__tests__/unit/classes/cascade-delete-kyou.test.ts` | Kyou 削除の連鎖削除（Tag/Text/Notification と参照元 ReKyou/MiReKyou、削除順、深さ上限） |
| `src/client/__tests__/unit/classes/use-confirm-delete-kyou-view.test.ts` | Kyou 削除確認ビュー（連鎖削除の呼び出しとクローズ） |
| `src/client/__tests__/unit/classes/confirm-dialog-close.test.ts` | 確認ダイアログ（Tag/Text/Notification 削除・リポスト作成）が例外時も必ず閉じること、連打で多重リクエストにならないこと |
| `src/client/__tests__/unit/classes/edit-view-no-update-check.test.ts` | 「更新がありません」判定に `related_time` を含めること（日時だけ変更しても保存される） |
| `src/client/__tests__/unit/classes/delayed-loading.test.ts` | 読み込み中表示の遅延（速く終わった読み込みで明滅させない） |
| `src/client/__tests__/unit/classes/use-device-kind.test.ts` | 端末種別の判定（PC / タブレット / スマートフォン）とシングルトン性・リアクティブ性 |
| `src/client/__tests__/unit/classes/kyou-reload.test.ts` | Kyou の引き直し手順（キャッシュ削除→reload→型付きデータ再取得の順、添付タグの強制再取得、同一更新由来の合流、失敗時のリトライ、引き直し中フラグ） |
| `src/client/__tests__/unit/classes/saved-column-tag-reconcile.test.ts` | 保存済みの列の条件へ、保存した後に増えたタグ（初期チェックあり）だけを足すこと。保存時の一覧にあったタグ・初期チェックの無いタグ・`tags=null`・AND の列・焼き込んだ列（frozen）は触らないこと、一覧の無い旧データは `["no tags"]` だけの列しか補わないこと |
| `src/client/__tests__/unit/classes/urlog-openable-url.test.ts` | ブックマークの URL を画面でリンクにしてよいか（`openable_urlog_url`）。http / https の絶対 URL だけを前後の空白を除いて返し、`javascript:`・`data:`・スキーム無し・スキームの中のタブなどは null になること（ADR-0716）。ブラウザが開く形に直した URL を返すこと |
| `src/client/__tests__/unit/classes/timeis-row-edge-label.test.ts` | 終了した打刻の行に「開始」「終了」の印を出す判定（実行中の打刻と、端を選ばずに開いた打刻には出さない）。完了したタスクの打ち消し線（Mi と MiReKyou）、テンプレートが未登録のときの案内のソース走査 |
| `src/client/__tests__/unit/classes/kyou-local-insert.test.ts` | 追加した記録を再検索せず列へ差し込む判定と整列（判定できる/できないフィルタの切り分け、打刻が開始の1行で済むときだけ判定できること、射影を判定できなくても rep・タグで外れる記録は対象外にすること、タグ・rep・カレンダー・時間帯・mi の一致判定、並び順、冪等な差し込み） |
| `src/client/__tests__/unit/classes/kyou-sort.test.ts` | 並び順ごとの並べ替えがサーバと共通の表（`testdata/kyou_sort.json`）と一致すること、配列を差し替えずに並べ替えること（ADR-0121） |
| `src/client/__tests__/unit/classes/semantic-location.test.ts` | 意味検索で見つかったファイルの中の場所（`page:3`・`entry:a.txt/line:12`・`time:12.5`）を、画面に出す文にする（ADR-0125） |
| `src/client/__tests__/unit/classes/dialog-history-on-back.test.ts` | ダイアログの中で1つ戻る操作（`onBack`）。中で戻ったときはダイアログも画面もそのままで履歴が元の位置に戻ること、戻る先が無いときは閉じること、× は途中でも1回で閉じること、手前に開いたダイアログを先に閉じること（ADR-0126） |
| `src/client/__tests__/unit/classes/similar-kyous-query.test.ts` | 「類似検索」の列とダイアログの条件（期間・保管場所・タグで絞らず、非表示のタグだけ守る。件数の上限を付けない）、貼り付けた URL から ID を取り出すこと、使える環境の判定（ADR-0126） |
| `src/client/__tests__/unit/classes/similar-kyous-menu-source-scan.test.ts` | 記録の種類ごとのメニューの全部に「類似検索」があること（ソース走査） |
| `src/client/__tests__/unit/classes/reload-needed-notice.test.ts` | 追加した記録を差し込めなかったときの再読込を促す知らせ（ADR-0424）。info の知らせを1件作ること、表示中（2.5 秒）は同じ知らせを積まないこと |
| `src/client/__tests__/unit/classes/kyou-calendar-model.test.ts` | rykv の件数カレンダーの「カレンダー表示」の描き分け（`kyou-calendar-model.ts`）。種類の判定（`mirekyou_*` を mi と取り違えない）、TimeIs の2射影を1件に畳む、表示範囲と画面送り、型付きデータを引く対象（Mi は全部・TimeIs は遡りの窓まで・月表示は点の記録の本文を引かない）、TimeIs のブロック（実行中は今まで伸ばす・日またぎ・重なり・壊れたデータ）、Mi の予定ブロックと期限の印と作成日の終日欄、点の記録の時間帯×種類のまとめと月表示の件数バッジ、画像の idf も描くこと、チップの積み方（「+N」へのまとめ）、DTO の読み方（Go のゼロ値の時刻は値なし） |
| `src/client/__tests__/unit/classes/exported-kyou-payload.test.ts` | 「HTML で出力」したファイルへ焼き込まれた JSON の実体化。データクラスへ詰め替えて日時を `Date` へ戻すこと、列が `kyou_ids` の参照から本体へ解決されること（列をまたいで同じ記録を指すこと）、欄が欠けていても空で埋めること |
| `src/client/__tests__/unit/classes/export-i18n.test.ts` | 出力 HTML の中のロケール（`export-i18n.ts`）。7言語だけを受け入れ（`is_supported_locale`）、ja・未対応のロケール・壊れたメッセージでは焼き込みを当てない（`apply_baked_locale`）。出力 HTML は通信をしないので、ja 以外のメッセージは焼き込みから読む |
| `src/client/__tests__/unit/classes/kyou-local-insert-mi-parity.test.ts` | 上の mi 部分がサーバ側 `find_filter_mi_test.go` と同じ答えを出すこと（対で維持する） |
| `src/client/__tests__/unit/classes/foldable-struct-check.test.ts` | チェック状態をツリーへ単一走査で適用すること（旧実装との等価性） |
| `src/client/__tests__/unit/classes/use-context-menu-position.test.ts` | コンテキストメニューの表示位置（Vuetify の実測配置へ委ねるための状態管理） |
| `src/client/__tests__/unit/classes/dialog-autofocus.test.ts` | ダイアログを開いたときにカーソルを載せる入力欄の選定規則（チェックボックス・読み取り専用・非表示を除く） |
| `src/client/__tests__/unit/classes/use-application-config-view.test.ts` | 設定画面。子ダイアログの適用で props を書き換えないこと、キャンセルで言語・テーマ・期間が開いた時点へ戻ること |
| `src/client/__tests__/unit/classes/use-kyou-list-view-dialog.test.ts` | 一覧ダイアログ。20件のイベント中継と、自分で記録詳細ダイアログをホストする経路 |
| `src/client/__tests__/unit/classes/mi-board-struct.test.ts` | 板ツリーへの板の存在判定と追加（冪等、空文字スキップ、子配列の初期化） |
| `src/client/__tests__/unit/classes/mi-board-column-layout.test.ts` | 板の列見出しの高さ定数が CSS と一致すること（二重管理のズレ検出） |
| `src/client/__tests__/unit/classes/gkill-tx.test.ts` | 複数書き込みを tx_id で束ねて commit_tx で確定する共通ヘルパ（ADR-0410）。work の失敗・throw・commit の失敗のどれでも discard_tx すること、commit 後の引き直しがキャッシュを捨ててから引くこと |
| `src/client/__tests__/unit/classes/use-gkill-message-feed.test.ts` | 画面右上のエラー / メッセージのフィード。エラーと warning は閉じるまで残り info だけ自動で消えること、同じエラーの連打が ×N にまとまること、reason / kind からヒントが付くこと、null と中断は出さないこと、握られなかった例外がコード付きで出ること、コピー用テキスト |
| `src/client/__tests__/unit/classes/use-gkill-message-feed-view.test.ts` | フィード表示（`gkill-message-feed-view.vue`）のロジック。`role="alert"` はエラーだけ（warning / info に付けると「検索完了」のたびに読み上げが割り込む）、閉じると `has_items` が追随すること、「詳細をコピー」がクリップボード不可の環境（http の LAN アクセス等）で `prompt` へ落ち「コピーしました」を出さないこと |
| `src/client/__tests__/unit/classes/error-hints.test.ts` | `error_kind` / `reason` → ヒントの i18n キー。語彙が Go 側の `error_kind.go` / `error_reason.go` と一致し、全キーが ja / en に実在すること |
| `src/client/__tests__/unit/classes/global-exception-feed.test.ts` | `main.ts` が window / Vue に登録する例外の配線（`global-exception-feed.ts`）。中断（`classes/abort-error.ts` の1実装で判定）は既定の出力ごと握りつぶし、リソース読込失敗と ResizeObserver の通知は出さず、地図を読み込めなかった失敗は地図の側の印だけを立て、それ以外はフィードへ流すこと。Vue の errorHandler は console に出し直してからフィードへ |
| `src/client/__tests__/unit/classes/drag-drop-indicator.test.ts` | ドラッグ＆ドロップの挿入位置の表示（`drag-drop-indicator.ts`）。`decide_drop_position` の境界を表で固定（高さ0でも決まる）、線は常に1本で別の要素へ出すと前の線が消えること、子へ移ったあとの親の `dragleave` では消さないこと、掴んだ元の半透明化と `end_drag` / window の `dragend` / `drop` で線ごと戻ること、`is_leaving_element` / `has_drag_type` の判定 |

### 走査型テスト（型では検出できない書き間違いをソース走査で検出する）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/classes/relay-bundle-source-scan.test.ts` | イベント中継束を `v-on` で渡した要素に同じイベントの `@` を併記していないこと（両方登録されて二重に発火する） |
| `src/client/__tests__/unit/classes/kyou-view-height-source-scan.test.ts` | 記録ビューの高さにパーセント指定を渡していないこと |
| `src/client/__tests__/unit/classes/application-config-update-fields-scan.test.ts` | 設定保存の詰め替え漏れ（書き忘れたフィールドが保存のたびに初期値へ巻き戻る）。永続化フィールド一覧がサーバ実装のキーと一致することも検査する |
| `src/client/__tests__/unit/classes/convention-source-scan.test.ts` | **保守棚卸し全体の安全網。** `autofocus` を view に撒いていない／`:draggable` が `is_pc` 由来である／`.reload(true)` を手書きしていない／中継束を `@` で展開していない／ダイアログの `<script setup>` にロジックを残していない／中断判定を手書きしていない／`v-list-item-title` に `@click` を付けていない（行の余白を押すとメニューが閉じるだけで何も起きない）／参照先を埋め込むビュー（ReKyou / MiReKyou）が `is_image_request_to_thumb_size` を固定値にせず引き継いでいる（固定の `false` だと一覧の行の中でも参照先の画像を原寸で読み、動画のメタデータも読みに行く）／日付・時刻欄の × （`clearable`）が表のとおりに付いていて、`v-model` ではなく `:model-value` + `@click:clear` で結ばれ、時刻は `''` を入れている（`v-model` だと日付欄は読み取り専用 computed への書き込みで黙って効かず、時刻欄は `null` が入って保存側の `=== ""` 判定をすり抜ける。必須の日時欄には付けない。ADR-0419）／入力欄の横に「クリア」ボタンを残していない／And / Or の切り替えを手書きしていない（アイコンは `search-logic-toggle.vue` だけが持つ）、をソース走査で検出する。検出用の正規表現自体をインラインの見本で突いてあるので、走査が空振りしたまま緑になることがない |
| `src/client/__tests__/unit/classes/column-view-init-source-scan.test.ts` | 列ビュー（rykv / mi）の初期化順序と、新しいタグの既知判定を `emit` より前に行っていることをソース走査で固定する |
| `src/client/__tests__/unit/classes/settings-views-source-scan.test.ts` | 設定画面の `.vue` テンプレートの配線をソース走査で固定する。板のコンテキストメニューの「編集」が `requested_edit_mi_board` を emit し編集ビューの受け口とダブルクリックが編集ダイアログへ繋がっていること、時間帯の曜日ボタンが選択＝塗り潰し・未選択＝枠線で `aria-pressed` を持つこと、記録保管場所の追加・編集画面の「初期化時チェック」のラベルが `CHECK_WHEN_INITED_TITLE` であること（i18n キーが実在する取り違えは型検査も lint も通る） |
| `src/client/__tests__/unit/classes/check-auth-login-page.test.ts` | ログイン画面ではセッション無効の飛ばしを止めること。ログイン失敗も `check_auth` と同じエラーコード帯を通るので、飛ばすと出したばかりのエラー表示がページごと作り直されて消える。ガードが `location.replace` より手前にあることもソース走査で見る |
| `src/client/__tests__/unit/classes/explicit-logout-mark.test.ts` | 「明示的にログアウトした」印と同じ PC の自動ログイン（ADR-0715）。`clear_browser_datas` でも印だけは残ること、ログアウトを呼ぶ製品コードがすべて印を書くこと（ソース走査）、印が無ければログイン画面が自動ログインを問い合わせてセッションが返れば成功として渡し、印があれば問い合わせないこと。問い合わせ中（自動ログインを含む）は `is_logging_in` が setup の中で同期に立ち、成功したら画面を移るまで倒れず、対象なし・拒否・通信失敗で倒れること、問い合わせ中は手のログインを重ねて送らないこと |
| `src/client/__tests__/unit/classes/register-first-account-password.test.ts` | 初回登録画面の「同じPCならパスワード不要」（ADR-0715）。印を付けたらパスワード欄を両方空欄で進められ、片方だけ空欄や印なしの空欄は止めること・印の欄はこの PC を指すアドレスで開いたときだけ効くこと・印はパスワードの設定（リセットトークンを使い切る）より前に付けること |
| `src/client/__tests__/unit/classes/abort-error.test.ts` | 中断（`AbortController.abort()`）の判定。20箇所の手書きを集約した先なので、壊れると全箇所へ同時に波及する。Chrome / Firefox で文言が違うため**メッセージで見るしかない** |
| `src/client/__tests__/unit/classes/nlog-amount.test.ts` | 支出の金額欄の読み取り（`parse_nlog_amount`）。追加画面と編集画面の両方がこれで「送るか・止めるか」を決める。文字列の整数・負の整数（返金）は数値にして通し、小数・安全に表せない大きさは `nlog_amount_is_not_integer`、空・空白・読めない値は `nlog_amount_is_blank` で止める（`Number('')` は 0 なので、空の判定が無いと金額 0 の支出が黙って保存される） |
| `src/client/__tests__/unit/classes/web-push-key.test.ts` | VAPID公開鍵（URL-safe base64）→ バイト列。6ページ分の重複を集約した先。パディング補完と `-_`→`+/` 置換 |
| `src/client/__tests__/unit/classes/kyou-change-bus.test.ts` | 画面間の変更伝播バス。自分が出した通知は受けないこと、seq 付きの追記ログで同一 tick の複数件を落とさないこと |
| `src/client/__tests__/unit/classes/kyou-tags.test.ts` | Kyou へのタグ付け（区切りは「、」「,」「，」のどれでもよいこと、つなぐ区切りは日本語・中国語が「、」でほかは「, 」、重複の落とし方、削除マークの扱い） |
| `src/client/__tests__/unit/classes/kftl-tabs.test.ts` | メモ帳のタブの純関数（追加・削除・並び・保存マーカーの行数え） |
| `src/client/__tests__/unit/classes/mi-board-names.test.ts` | 板名の並び順を設定の板ツリー順に揃えること・ツリーのルート行のクリックで板を開かないこと |
| `src/client/__tests__/unit/classes/share-target-dedup.test.ts` | Android共有の重複台帳。再配送と意図的な再共有は内容から区別できないので、内容の完全一致と24時間で照会する |
| `src/client/__tests__/unit/classes/floating-dialog-z-order.test.ts` | フローティングダイアログの前面化。z-index は開いている枚数から出す（単調増加にすると Vuetify の overlay を追い越してダイアログ内のメニューが下へ潜る）、触らずに前へ出す口 `bringToFront` |
| `src/client/__tests__/unit/classes/dnote-correlation-matrix-layout.test.ts` | 相関マトリクスのレイアウト計算 |
| `src/client/__tests__/unit/classes/kyou-attached-tags-nowrap-source-scan.test.ts` | 付随タグの折り返し指定をソース走査で固定 |
| `src/client/__tests__/unit/classes/kyou-detail-pane-attached-source-scan.test.ts` | 詳細ペインが付随データを出す配線をソース走査で固定 |
| `src/client/__tests__/unit/classes/google-map-locale.test.ts` | 地図へ渡す表示言語と地域。言語タグから地域を取ること（`ja-JP` → `JP`、数値の地域は採らない）、ロケールが `Ref` でも素の文字列でも読めること、取れないときに `undefined` ではなく空文字・`ja` へ落ちること |
| `src/client/__tests__/unit/classes/choose-ui-locale.test.ts` | 画面の表示言語の決め方。設定で選んだ言語（Cookie）が先、無ければ `en-US` のような地域付きのブラウザの言語から主言語を取り、7言語のどれでも Windows の言語に合う言語で開くこと、繁体字の中国語も zh で開くこと、どれにも当たらなければ英語。以前は Cookie が無いと `ja` を書き込んでいて、英語の PC でも必ず日本語で開いた |
| `src/client/__tests__/unit/classes/google-map-options-source-scan.test.ts` | 地図を描くビューが表示言語と地域をローダへ渡していることをソース走査で固定する。渡さないと読み込み URL に `undefined` が乗り、ラベルが表示言語に従わない。ローダは最初の1回だけを採るので、2つの地図が同じ1実装から値を取っていることも見る |
| `src/client/__tests__/unit/classes/service-worker-webmanifest-route-source-scan.test.ts` | PWA の manifest 専用ルートが `precacheAndRoute` より先に登録され、ネットワークを先に見る戦略になっていること。後ろにあると precache の古い manifest が返り続け、theme_color やアイコンを変えても端末へ永久に届かない |
| `src/client/__tests__/unit/classes/tx-bundle-source-scan.test.ts` | 複数書き込みの保存経路（`use-add-*-view` / `use-edit-*-view` / リポスト作成 / 連鎖削除）が `run_in_tx` を通し、Kyou の add_*/update_* ごとに `tx_id` を積んでいること（ADR-0410）。tx を通さず Kyou を書くのはチェック切り替え・打刻終了の単発書き込み4本の許可リストに限る。外れても型検査も既存テストも通ったまま「本体だけ書けてタグが無い記録」が静かに残るので走査で見張る |
| `src/client/__tests__/unit/classes/drag-drop-source-scan.test.ts` | 並べ替えの D&D（`drag-drop-indicator.ts`）が前提にするテンプレートの形をソース走査で固定。`dnote-item-table-view.vue` の列を並べる2つの v-for が `:key="listIndex"`（添字）のままであること（安定 id にすると、列を消したあとに落とした項目が隣の列へ入る）、`foldable-struct.vue` のドラッグを受ける2つの tr が見出しの `foldable_struct_header` を持ち `@dragleave` / `@dragend` を配線していること（無いと tr 全体で測って3分割の境界が黙ってずれる）。検出ロジックの自己検査を含む |

## テスト内容

- **deep-equals**: ネストされたオブジェクト、配列、プリミティブ値の等価比較
- **format-date-time**: 日付文字列のフォーマット変換、ロケール対応
- **looks-like-url**: URL 形式判定（http/https、相対パス等）
- **linkify-text**: 本文テキストの URL / 非 URL セグメント分割（末尾約物のトリム、括弧対応、和文区切り）
- **long-press**: Vue カスタムディレクティブの登録・発火タイミング
- **save-as**: Blob ダウンロードの処理フロー
- **delete-gkill-cache**: Service Worker キャッシュのクリア処理
- **markdown-to-html**: Markdown ファイル（.md/.markdown）のリッチ HTML 変換とサニタイズ
- **mermaid-render**: ```mermaid コードブロックの SVG 描画
- **use-dialog-history-stack**: ブラウザバックでダイアログ閉じ、フォワードでダイアログ維持、複数ダイアログの順次閉じ、プログラマティック閉じ、Escape閉じ、Branch C/D ロジック
- **foldable-struct-move**: 同一親内の上下入れ替え、フォルダ/ルートへの移動、自分自身・子孫フォルダ・非フォルダへの移動拒否と失敗時のツリー保全、移動先候補列挙
- **kyou-view-relay**: `build_kyou_view_relay` が18イベントを漏れなく張ること、`build_kyou_dialog_relay` がそこへフォーカス系2件を足した20イベントを張ること、`requested_close_dialog` を張らないこと、引数の素通し、`overrides` で指定したイベントだけ差し替わること
- **cascade-delete-kyou**: 付随する Tag / Text / Notification と参照元 ReKyou / MiReKyou の論理削除、多段参照の再帰探索、循環参照・自己参照での停止、逆引きを全部終えてから削除し Kyou 自身は最後に消すこと、1本失敗しても投げきってエラーを集約すること、`force_reget` の付与、削除済み ReKyou を辿らないこと、同一 id は `update_time` 最新の1件だけ消すこと、深さ上限での打ち切り、`errors: null` で throw しないこと、共有画面では何もしないこと
- **use-confirm-delete-kyou-view**: 削除成功時に `deleted_kyou` と `requested_close_dialog` を emit すること、例外時もエラーを出したうえで閉じること、削除中の二重押しでリクエストを重ねないこと
- **confirm-dialog-close**: Tag / Text / Notification の削除確認とリポスト作成の各ダイアログが、成功時も例外時も必ず閉じること、連打してもリクエストが1回だけであること
- **edit-view-no-update-check**: 本文を変えずに関連日時だけ変更しても更新リクエストが飛ぶこと（kmemo / kc）、本文も日時も変えなければ「更新なし」で閉じないこと
- **delayed-loading**: しきい値未満で終わった読み込みではインジケータを立てないこと、しきい値を超えたら立てて完了で下ろすこと、待ち時間を指定できること
- **use-device-kind**: 実機UAを使った端末種別の判定（タッチ搭載Windowsノートは PC、素の iPad はタブレット、iPad + トラックパッドは PC、スタイラス対応スマートフォンはスマートフォン、Android WebView のスマホ/タブレット、UA-CH 優先、短辺600pxのフォールバック）、`matchMedia` が無い環境で PC に倒れること、`useDeviceKind()` を何度呼んでも購読が増えず同一参照を返すこと、メディアクエリ変化が取得済みの ref に伝わること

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
