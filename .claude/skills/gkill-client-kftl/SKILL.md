---
name: gkill-client-kftl
description: "KFTL（メモ帳）の約束。タブ（kftl-tabs.ts / use-kftl-tabs.ts）、保存マーカーの beforeinput/input 対、複数ウィンドウの二重送信防止と同じタブを同時に送信しない制御、メモ帳ダイアログの複数枚化（KFTLDialogHost・slot 番号の割り当て）、KFTL の解釈と書き込みがサーバの1実装（Go）だけであること（TS は行ラベルの分類器、ピンクと確認は /api/parse_kftl_text の応答）を扱う。src/client/classes/kftl/・kftl-tabs.ts・use-kftl-tabs.ts・use-kftl-view.ts・kftl-view.vue・mkfl-view.vue・kftl-dialog.vue・use-kftl-dialog-host.ts・src/server/gkill/api/kftl/ を編集するとき必読。「メモ帳が二重登録される」「別のタブへ保存された」「行ラベルが消える」「タブをクリックしただけで保存が走る」「Web だけ書き間違いが通る」の調査でも必読。"
---

# KFTL（メモ帳）で必ず守る条件

対象: `src/client/classes/kftl/**` / `kftl-tabs.ts` / `use-kftl-tabs.ts` / `use-kftl-view.ts` / `kftl-view.vue` / `mkfl-view.vue` / `kftl-dialog.vue` / `use-kftl-dialog-host.ts` / `src/server/gkill/api/kftl/**`

**このファイルは全文が、実際に起きた事故の再発防止である。該当作業では飛ばさずに読むこと。**
多くは、守らなくても例外やエラーが出ない種類のもので、その場では問題に気づけない。

- `gkill/api/kftl/` — KFTL custom text format parser (single package, no sub-packages). Supports both Japanese (。！？、ーー etc.) and ASCII (#!?,-- ~~ /mi /mood /expense /num /url /start /end /timeis /end? /endt /endt?) prefixes. **解釈（何が正しい入力か）と書き込みはここだけが持つ**（ADR-0507）
- `classes/kftl/` — 行ラベルのための行分類器 (53 statement types; the Go side has 50). Accepts the same Japanese/ASCII prefixes as the Go parser; ASCII constants and match/strip helpers centralized in `kftl-prefixes.ts`. 検証・リクエスト組み立て・API 呼び出しは**持たない**

## 解釈と書き込みはサーバの1実装（2026-09-15、[ADR-0507](../../../documents/adr/0507-kftl-single-implementation-on-server.md)）

2026-09-15 まで KFTL は TS（Web: 解析して `add_*` を tx で fan-out）と Go（Wear / MCP: `/api/submit_kftl_text`）の2実装だった。
ADR-0503 の「`/mood` 単独で気分0を書かない」は Go だけに入り、**Web は数週間、気分0を書き続けた**（本番で実測）。
2083 年の打刻・支出の関連時刻がタグに付かない不具合も、「片方だけ直した／片方だけ間違えた」ことが原因。守ること:

- **TS `classes/kftl/` は行ラベルの分類器だけ。** 検証ルール・リクエスト組み立て・`add_*` 呼び出し・繰り返しの展開を**戻さない**。
  ラベルはキー入力と同時に出す（利用者の要件）が、「誤りのある行」のピンクは `/api/parse_kftl_text` の `invalid_lines`
  （キー入力が止まって `KFTL_INVALID_LINE_DEBOUNCE_MS`=300ms 後に1回、世代トークン + AbortController、通信失敗は前回値を保持）
- **`line_label_styles` の watch は `line_label_datas` と `invalid_line_numbers` と `use_dark_theme` の3つを見る。** ピンクはサーバから
  キー入力の後に遅れて届くので、ラベルだけを見ていると次にラベルが変わるまでピンクが出ない。テーマを見ないと、再読み込み直後に
  設定が届く前のデフォルト（ライト）で塗った灰色の背景と文字色が、ダークテーマでも次のキー入力まで残る。不正行の文字色は灰色の背景の有無とテーマで
  `invalid_line_label_color()` が選ぶ（どこでも pink だった頃は、ダークの灰色の背景とライト全体で読めなかった）
- **送信は `do_submit` で「送信対象タブの本文を `parse_kftl_text` → `invalid_lines` があれば止める → `tags` / `mi_board_names` で
  未登録のタグ・未登録のボード名の確認 → `submit_kftl_text`（`idempotency_key` は送信ごとに新しい UUID）→ `created[]` を
  `fetch_committed_kyou` で取得し直して `registered_kyou` / `updated_kyou`」。** 表示用の `invalid_line_numbers` で送信の可否を決めない
  （アクティブタブのもので、しかも遅れて届く）。**`saved_kyou_by_kftl` は `created[].related_time` の最大値と、書いたタグの名前（2つ目の引数。画面が、新しいタグを列の条件へ足すのに使う）で、取得のやり直し（`get_kyou`）の前に出す**
  —— ボード・タグツリーの取り直しがこの通知をきっかけに始まるので、取得のやり直しの後ろへ回すと保存直後に一覧へ移ったとき新しいタグが
  ツリーに無いまま絞られ、記録が見えない（`kftl-submit-emits.test.ts`「再取得（get_kyou）より前に」が確かめる）
- **保存が成功したあと、`parse_kftl_text` の応答 `tag_groups`（記録ごとのタグの組。タグの無い記録は入れず、繰り返しの複製は1つにまとめる）を
  組ごとに `record_added_tag_history`（追加画面のタグ欄の候補になるタグ履歴）へ追加する。失敗したら追加しない**（2026-09-23。`do_submit` の
  `submit_kftl_text` が成功した直後、`saved_kyou_by_kftl` の後ろ・取得のやり直しの前）。追加画面と同じく保存が確定してから追加する —— 追加してから
  失敗すると履歴だけが変わる。組は記録の登録順なので、最後に書いた記録の組が履歴の先頭になる。2026-09-23 までタグ履歴はメモ帳で付けた
  タグを知らなかった。守るテスト: `kftl-submit-emits.test.ts`「付けたタグを記録ごとにタグ履歴へ追加する」「送信に失敗したらタグ履歴に積まない」/
  Go `kftl_analyze_test.go` の `TagGroups`
- **Go の `Analyze`（parse）と `GenerateAndExecuteRequests`（submit）は同じ `prepareRequests` を通す。** 片方の入口にだけ検査を足さない
  （`TestAnalyze_ReportsTheSameInvalidLinesAsExecute` が確かめる）。`Analyze` は repos=nil で `expandRepeats` まで実行する
  （既存判定は `repositoriesOf` が nil を「既存なし」と扱う）ので、件数の上限も解析で分かる
- **ボード名は `miBoardNameProvider`（`MiBoardName()`）で Mi / MiReKyou だけが実装する。** `KFTLRequest` インタフェースに足して
  各型に空の実装を書くと、型を足したときに「返し忘れ」がコンパイルエラーにならず確認がエラーも出ずに抜ける。返すのは**利用者が書いたとおりのボード名**
  （デフォルトボードへ解決しない。確認ダイアログは書いた名前で聞く）
- **`/end` 系の対象の検索は設定の playing 検索条件を通す**（`playingTimeIsQueryFromConfig` + `findPlayingTimeIsEntries`）。
  語の条件は rep の SQL が見るが、**タグ・非表示タグは Kyou 検索の層（`api.FindFilter`）でしか適用されない**ので、ハンドラが
  `KFTLStatement.FindKyous` に関数（クロージャ）で渡す（kftl → api の import は作らない）。関数が渡されない（テスト・直接呼び出し）ときは語だけで絞る。
  2026-09-15 まで Web だけが条件を適用し、Wear / MCP の `/end` は条件外の打刻も終わらせていた
- **終了対象の候補は `findPlayingTimeIsEntries` の最後で「開始時刻の新しい順・同時刻なら ID の昇順」に並べ、削除済みを除外する**
  （`sortPlayingTimeIsEntries`。関数の有無に関わらず通す）。呼び出し側は前方一致の**最新の1件だけ**を終える。
  `TimeIsReps.FindTimeIs` は順序を保証せず（map 由来で毎回変わる）削除済みも除外しないので、並べずに先頭を取ると
  同じタグの終え忘れが N 件あるとき、いま実行中の1件に当たる確率が 1/N になり、削除済みの打刻に終了を書くこともある
  （利用者報告。実データでは検索タグ1つに終え忘れが数件＋削除済み実行中が数件。[ADR-0509](../../../documents/adr/0509-kftl-timeis-end-targets-the-latest-running-record.md)）。
  一致する全件を終えない（数か月前の開始に「今」の終了時刻が入る）
- **検索タグ（`ーたえ` / `ーいたえ` の次の行）は `addSearchTag` で `searchTags` だけに追加する。本体 `Tags`（`KFTLRequestBase.AddTag`）に混ぜない。**
  混ぜると `doBaseRequest` が Kyou の無い `r.RequestID` へ Tag 行を書いて終了のたびに付け先の無い Tag が増え、
  `Analyze().Tags` にも載って Web の未登録タグの確認が余計に出る
- **終了4行（`ーえ` `ーいえ` `ーたえ` `ーいたえ`）も直前のプロトタイプを引き継ぐ**（`endTargetIDInheritingPrototype`。他の型と同じ
  `prevLine.GetContext().ThisIsPrototype` 判定）。常に新しい UUID を発行すると `？18:00` / `ーいたえ` / `X` の関連時刻の付け先が無くなり、
  ADR-0508 の「付け先の無いメタ情報」で行エラーになる（それ以前はエラーも出ずに「今」で終わっていた）
- **プレフィックスを足す・変えるときは Go `kftl_factory.go` と TS `kftl-prefixes.ts` の両方を同じコミットで直す。**
  TS 側がずれても保存には影響しないが、ラベルが実際と食い違う（`kftl-type-detection.test.ts` が確かめる）
- **API の仕様は足すだけ。** `SubmitKFTLTextRequest` / `Response` の既存フィールドを変えると Wear（`GkillApiClient.kt`）と MCP（`write_handlers.go`）が動かなくなる。
  `parse_kftl_text` は wrapAuth（repositories 不要。DB を読まないのでキー入力のたびに呼ばれても軽い）
- 守るテスト: `kftl-submit-emits.test.ts`「サーバが不正行を返したら送信せず…」「誤りのある行の表示」/
  Go `kftl_analyze_test.go` / `handle_parse_kftl_text_test.go`

**Go 側のエラーは行ごとに返し、入力ミスとサーバ障害を分ける**（2026-08-24、[ADR-0502](../../../documents/adr/0502-kftl-errors-are-per-line.md)）。`kftl_statement.go` は3つのフェーズを順に実行し、**行をリクエストへ適用するフェーズまでは1バイトも書かない**。だからそこは最初の1件で止めず**全行を評価して `errors.Join` でまとめる**（利用者が1回の送信で全部直せる。TS 側は元からそうなっていて Go だけが遅れていた）。実行フェーズは書き込みが起きるので最初の失敗で止める。振り分けは `KFTLInputError` と `errors.As` で、入力ミスは `ERR000416`(**400**)・サーバ障害は `ERR000351`(500)。**打ち間違いを 500 で返さないこと** —— ステータスを見る層からサーバ障害と区別できなくなる。応答の `created[]` は**書き込みが成功した直後にリクエスト側が記録した**もので、`requestMap` を事前に列挙して作ってはいけない（支払いの後ろの空行が作る空の Nlog は何も書かずに成功し、打刻の終了は既存レコードの更新なので、実際と食い違う）。失敗したら何も残らない（`CommitTx` の1トランザクション。ADR-0219）。多言語キーは各失敗に1対1で7言語ぶん既にあるので**新設しない**（例外は ADR-0508 の「付け先の無いメタ情報」1件）。`api/kftl/` に .go を足したら `api/README.md` の件数を同じコミットで直す（`verify_docs` がファイル数を数えている）。

**KFTL（メモ帳）のタブ**（2026-08-16）。`kftl-view.vue` がタブのホストで、`/kftl` ページ・各画面のメモ帳ダイアログ（`kftl-dialog.vue`）・打刻メモ帳（`mkfl-view.vue`）の**3系統すべて**に当てはまる。純関数は `classes/kftl-tabs.ts`、状態は `classes/use-kftl-tabs.ts`。守るべき約束:
- **`v-window` を使わず、アクティブなタブ1枚だけを描画する。** 非表示の textarea は `clientWidth` が0になり、`kftl-statement-line.ts` の `1 + parseInt(text_width / 0)` が **`NaN`**（`Infinity` ではない）を返して行ラベルが丸ごと消える
- **タブの一覧と中身はモジュールシングルトン、いま映しているタブはビューごと。** メモ帳ダイアログは複数枚開けるので、インスタンスごとに配列を持つと片方の古い配列で localStorage を丸ごと上書きしてもう片方のタブが消える（単一文字列だった頃は「上書き」で済んでいた）。逆に `active_tab_id` までストアに置くと、全ウィンドウが同じタブを映して並べて見られない。ストアが持つのは `last_active_tab_id`（次に開くウィンドウの初期表示）だけ。単体テストは `reset_kftl_tabs_for_test()` + `localStorage.clear()` を `beforeEach` で呼ぶこと
- **タブが消えたらビューも切り替える。** 別のウィンドウがタブを閉じたり保存で閉じたりすると、そのタブを映していたビューの `active_tab_id` の指す先が無くなる。`watch(() => tabs.map(t => t.id))` で新旧を比べ、旧インデックスへクランプして隣のタブへ移す（放置すると本文が空文字を返し続ける）
- **送信対象タブは `do_submit(target_tab_id, ...)` の引数で渡す。** `do_submit()` は未登録のタグ・ボード名の確認でいったん抜けて応答を待つので、1回の保存で2〜3回呼ばれる。gkill のフローティングダイアログは非モーダル（`App.vue` の `.gkill-float-scrim` が `pointer-events: none`）なので、確認中でも背後のタブバーは押せる。持ち越し用の `submit_target_tab_id` を**引数ではなく直接読ませてはいけない** ―― 確認ダイアログを Escape / ブラウザバックで閉じられると古い値が残り、次の保存が誤って別のタブへ送られる。新しい送信（`submit()`）は必ずアクティブなタブを渡す
- **タブ操作のロックは `is_submitting || show_confirm_unknown_tag_dialog`。** `is_requested_submit` は設定の読み込みが終わるまで `true` なのでロックの条件に使えない（起動直後にタブを追加できなくなる）。ボード名確認をロック条件に入れてもいけない ―― `unknown_mi_boards` はブラウザバックで閉じても空にならないので**永久ロック**になる（タグ確認は `useDialogHistoryStack` がどの閉じ方でも false にするので安全）
- **不正行の判定は送信対象タブで判定し直す。** 表示用の `invalid_line_numbers` はアクティブタブのもので、しかも await をまたいで遅れて届く。これを送信の可否に使うと、タブを切り替えた直後の保存が「書き方に誤りのある行があります」で止まる
- **保存マーカーの判定は `beforeinput` で記録した本文と `input` 時点の本文を比べ、「確定したマーカー行が増えたか」で行う（`count_save_marker_lines`）。watch（本文の変化）に置いてはいけない。** watch は `flush: 'post'` で中間の値を観測しないうえ、**同じ `input` イベントのリスナー間でマイクロタスクが走る**ので `@input` より先に新しい本文を見てしまう（IMEでは必ず起きる）。「末尾がマーカーか」で見るのも不可。理由の詳細と却下案は [ADR-0501](../../../documents/adr/0501-save-marker-beforeinput-input-pair.md)。「確定した」= その行の後ろに改行がある、なので `！` を打った時点では実行されない。守るテストは `kftl-submit-emits.test.ts` の「KFTLの保存マーカー」節と `e2e/kftl-tabs.spec.ts` の「IMEで確定してから改行しても自動で保存される」（**IMEはCDPの `Input.imeSetComposition` でしか再現しない**。`pressSequentially` はキー入力ごとにイベントループが進むので中間の本文を必ず観測してしまい、常に成功する）
- **保存マーカーによる自動送信の入口は「利用者が選んだ操作」の2つだけ ―― textarea の `@input` と、テンプレート貼り付け。** 判定関数（`maybe_submit_by_save_marker`）は1つのまま、入口だけ2つにすること。`text_area_content` はアクティブタブへの computed なので、判定を watch の内容変化そのものに戻すとタブ切替・localStorage からの復元でも発火し、末尾にマーカーが残ったタブを**クリックしただけで保存が実行される**。watch は `@input` が立てたフラグ（`user_input_tab_id`。立てるのは `onTextAreaInput()` **だけ**）が付いているときしか判定しない。**テンプレートはこのフラグを使わず `paste_template()` から直接呼ぶ** ―― watch は `new_value === old_value` で早期returnするので、貼る前のタブの本文がテンプレートと同一文字列だとエラーも出ずに発火しない（タブ化する前も同じ理由で保存が動かないことがあった）。さらに watch は `flush: 'post'` かつ await を挟むので、判定までにタブを切り替えられると「フラグのタブ == アクティブタブ」が false になってこれもエラーも出ずに保存されない
- **同じタブを2枚のウィンドウが同時に保存しても、登録は1回。** `is_submitting` / `is_requested_submit` は**ビューごと**なので、同じタブを映した別ウィンドウの保存ボタンは止められない（KFTLはtxでまとめて送るので二重送信するとKyouが丸ごと重複する）。送信中のタブidは共有ストアが持ち、`do_submit` の冒頭で `tabs_store.try_begin_submit(target_tab_id)`、`finally` で `end_submit(target_tab_id)`。**claim は `is_requested_submit` ガードの「後」かつ `try` の「外」で取る** ―― 前に置くとガードの return が `finally` を通らず永久ロック、`try` の中で取ると取れなかった側の `finally` が**取れたウィンドウの分を解放**する。確認ダイアログで抜けるときは解放し、`confirm_submit` / `confirm_mi_board_submit` からの再入で取り直す（**持ち越すと自己デッドロックする**）。この状態はリアクティブにせず localStorage にも出さない（`is_tab_locked` に混ぜると「送信中のタブから切り替えられない」、保存するとリロード後もロックされたままのタブが二度と保存できなくなる）。テンプレート経路は毎回一意な新しいタブを作り、それをアクティブにするのは貼ったウィンドウだけなので、この排他とは無関係に重複しない
- `update_line_labels()` / `refresh_invalid_lines()` は **await をまたぐので世代番号で最後の1回だけ書き戻す**（前のタブぶんの処理結果が遅れて届き、誤った行ラベルが表示されるのを防ぐ）
- タブのストアは**独立した `effectScope(true)` の中で作る**。setup の中で直接 `watch` を登録すると最初に呼んだコンポーネントのスコープに属し、そのコンポーネントが unmount された時点で**保存まで止まる**（メモ帳ダイアログを閉じる／画面を移るで再現する）
- DOM は id 引きではなく**テンプレート ref** で取得する（`TextAreaInfo.text_area_element`）。textarea の `id` は複数枚で重複しないよう `useId()` で付けるので、**E2E はクラス `.kftl_text_area` で探す**
- タブ列の `×` は `v-btn` ではなく `v-icon` にする（`v-tab` は `<button>` を描画するので `<button>` が入れ子になる）。`@click.stop` が無いと閉じると同時にそのタブがアクティブ化される
- **タブ名のデフォルトは空（テンプレート名 → 本文の最初の非空行 → 空。`derive_kftl_tab_label`）。通し番号に戻さない**（2026-09-23。番号は並びの
  添字なので前のタブを閉じると振り直され、名前として役に立たなかった）。見出しが空でもタブは × アイコンと `min-width`
  （`kftl-view.vue` の `.kftl_tab` の 88px。レイヤー外なので Vuetify デフォルトの `.v-tab` の 90px より優先される。外しても 90px が効く）で
  押せる幅を保つので、見出しで幅を広げる必要は無い。守るテスト: `kftl-tabs.test.ts`「中身が空なら見出しも空（通し番号を出さない）」
  （見出しの文字列だけを見る。タブの幅を見るテストは無い）
- **幅が600px未満のとき（`is_narrow`。画面ではなくビューの幅で見る）は、「テンプレート」をアイコンにし、タブ列の左右の矢印を出さない。** 両方を出すとスマートフォンではタブの場所がほとんど残らず、名前が読めない（指で横に送れるので矢印は要らない）。「＋」はタブ列の外に置く。PC の幅のようにタブ列（`v-tabs`）の中に置くと、名前の長いタブに押し出されて見えなくなる。タブの最大幅はタブ列の幅までにする（`cqw`。名前の先頭と × の両方を見せるため）。タイトル行（`.kftl_title`）の幅は入力欄の幅（`kftl_input_width_px`）にそろえておく。決めておかないと、タブが増えたときにカードごとタブの幅の合計まで広がり、「保存」が画面の右の外へ出る。
- **タブ列はタイトル行の中に置く**（別の行にするとテキストエリアの縦が40px削られる）。`resize()` が引くのは `title_height` だけで、`tab_bar_height` は `v-tabs` の `:height` に渡すためだけの定数。`title_height` の実寸は `.kftl_title` の CSS で固定する（`v-card-title` に `height` prop は無いので、渡すだけでは反映されない）。測った値をフィードバックすると `kftl-dialog.vue` の ResizeObserver が縮小を繰り返す
- 守るテスト: `kftl-tabs.test.ts` / `kftl-tab-store.test.ts` / `kftl-submit-emits.test.ts` の「KFTLのタブ」「KFTLを複数のウィンドウで開く」/ `e2e/kftl-tabs.spec.ts`

**メモ帳ダイアログの複数枚化**（2026-08-16）。5画面（rykv / mi / dashboard / saihate / playing）は `<KFTLDialogHost>` を1個置くだけで、＋メニューを選ぶたびにウィンドウが増える。呼び出し側は従来どおり `kftl_dialog.value?.show()` のまま（`show()` の意味が「開く or 再フォーカス」から「1枚増やす」に変わった）。配列の持ち方は `rykv-dialog-host` と同じ。守るべき約束:
- **`useFloatingDialog` のキーはウィンドウごとに分ける。** キーは `${key}:pos` / `:size` / `:transparent` の保存先そのものなので、同じキーで複数枚出すと位置とサイズを互いに上書きする。スロット番号（空いている最小の番号）で `kftl-dialog` / `kftl-dialog-2` … と分け、`centerOffset` に `slot_index * 28` px を渡してずらす（全ダイアログが `centerMode: "always"` なので、ずらさないとピクセル単位で完全に重なる）
- **z-index は「開いているダイアログの並び順」から出す。単調増加のカウンタにしてはいけない** ―― Vuetify の overlay（メニュー / ツールチップ）が 2400 なので、上へ伸ばし続けるとダイアログの中のメニューがダイアログの下に隠れる。伸びるのは同時に開いている枚数ぶんだけ
- **最前面への移動は、対象とその配下のダイアログをまとめて行う。** 確認ダイアログは `Teleport to="body"` で親と**同じ階層**になるので、対象だけを前面に移動すると親をクリックしただけで確認が後ろへ隠れる。親子は `provide`/`inject` で持つ（コンポーネント木は Teleport をまたいでも保たれる）
- **バックと Escape が閉じるのは「見た目の最前面」。** `use-dialog-history-stack.ts` の `stack` は積んだ順なので、最前面への移動で見た目の順とずれる。ずれたままだと奥のダイアログが閉じる。最前面へ移動するたびに `raise_dialog_history_entries()` で履歴エントリも同じ順へ並べ替える。2つのコンポーザブルは**同じコンポーネントの setup で呼ばれる**ので、`getCurrentInstance()` をキーにして対応付けている（`stack` の長さは変わらないので履歴の深さ計算には影響しない）
- `closed` は `useDialogHistoryStack(is_show_dialog, { onClosed })` から出す。×・Escape・ブラウザバックのどれでも1回だけ上がるので、ホストはこれ1本で一覧から外せる
- ホストは `v-for` でルートが複数になる。呼び出し側が渡してくる Kyou 系の中継ハンドラのうちメモ帳が出さないイベントは行き場が無いので、`defineOptions({ inheritAttrs: false })` で何も出さずに捨てる（従来と同じ挙動）
- E2E で `clickFabButton()` を使ってはいけない ―― 先に `dismissFloatingDialogs()` を呼ぶので、開いているメモ帳ウィンドウを閉じてしまい枚数が増えない
- 守るテスト: `floating-dialog-z-order.test.ts` / `kftl-dialog-host.test.ts` / `e2e/kftl-multi-dialog.spec.ts`

## 書式ミスはエラーを出さずに通さない

プレフィックスの判定は**完全一致**（`kftl_factory.go` の `generateDefaultConstructor`）で、値は次の行に書く。外したときは**書き込みの前に**行別エラーにすること（[ADR-0503](../../../documents/adr/0503-kftl-prefix-misuse-is-an-input-error.md)）。

- **単独プレフィックス**（次に値の行が無い）は `requireNextLineText` でエラーにする。放置すると `/mood` 単独が**気分値 0（最低）の記録をエラーも出さずに1件書き**、`/num` 単独が空の数値記録を書く。他は警告を出さずに0件になる
- **保存マーカー「！」の行は「次の行」に数えない。** `generateKFTLLines` は `strings.Split` の直後に最初のマーカー行（1行目は除く）で本文を切り詰めてから `NextStatementLineText` を組み立てる。ループ末尾の break に戻すと、Web の「！」で保存する経路だけ `ーち`+「！」が `requireNextLineText` を通り抜けてタイトル空のまま `DoRequest` に届く（利用者報告。`ーら`+「！」は気分値0を書き、`ーか`+「！」は 500 だった。[ADR-0508](../../../documents/adr/0508-kftl-blank-records-are-input-errors.md)）
- **内容の無い記録と付け先の無いメタ情報は、書く前に `validateRequestContents` が行別エラーにする。** `KFTLRequest.ValidateContent()` は基底にデフォルト実装を置かない（型を足したら「何を空とみなすか」を書かないとコンパイルが通らない）。`prepareRequests` が全行を適用した後・`expandRepeats` の前に呼ぶので Analyze（ピンク）と送信で同じ結果になる。`DoRequest` の `title == "" → return nil` に戻さない —— 空のメモ・打刻・タスク・ブックマークは旧 Web の `ERR9000xx` と同じ文言で**送信全体が止まる**（`メモ`,`、`,空行 は先頭のメモも書かれない）。kmemo の空は「全行が空白」（`joinLines` は `["",""]` を改行1文字にする）。残ったプロトタイプ（`。タグ` だけ・`？時刻` だけ・`ーー` だけ）は `KFTL_META_INFO_NO_TARGET_MESSAGE_TITLE`。例外は `？時刻` の直後の `ーん` で、関連時刻を取り込んだあと `KFTLRequestMap.Delete` で外す（残すと誤ってエラーになる）
- **予定日時欄（Mi / MiReKyou の見積開始・見積終了・期限）の、空でないのに読めない行は入力エラー**（`parseScheduleFieldTime`。ADR-0505 が据え置いた部分を ADR-0508 で改めた）。空行だけが「未設定」。`、` で6行を埋めずに次の記録へ移ると、以前は `、` が見積開始の値として読まれ、後ろの本文も残りの欄の値として扱われて、エラーも出ずに消えていた
- Web は本文が空白だけなら `parse_kftl_text` を送らずピンクを消す（`fetch_invalid_lines`）。送ると**新しい空のタブの1行目が常にピンク**になる。送信はサーバに聞くので空のタブで保存を押せばエラーが出る
- **プレフィックス＋同じ行の引数**（`/mood 8`）は `prefixWrittenWithArgument` でエラーにする。完全一致判定なので本文として扱われ、気分記録のつもりが本文「/mood 8」のメモ1件になっていた
- 判定は**長いプレフィックスから**見る（短い側からだと `/end?` が「`/end` に引数 `?`」と誤って解釈される）。タグ（`。`/`#`）と関連時刻（`？`/`?`）は**前方一致で受け付ける設計なので対象に入れない** —— 入れると `# 見出し` や `?` 始まりの英文がエラーになる
- 検査は `ApplyThisLineToRequestMap` のフェーズで行う。**まだ1バイトも書いていない**ので全行を評価してまとめられる。`DoRequest` まで持ち越すと前の行は既に書かれている
- 打ち間違いは `newKFTLInputError` を使う。`fmt.Errorf` のままだと ERR000351（HTTP 500）＋英語の文言がそのまま出る。**メッセージIDは既存の i18n キーを探してから足すこと**（キー追加は7言語 + Go の embed コピー + 件数を書いた資料4箇所も直すことになる）
- **Mi / MiReKyou の予定日時欄（見積開始・見積終了・期限）で行頭の `？`/`?` を取り除かない。入力エラーにする。** 取り除くと、残りがパースに失敗しても未設定として無視されるので、`？18:00` の打ち間違いも `？？`（繰り返しブロック）の書き損じも**エラーも警告も出ないまま日付だけが入らない**。Mi 本体は作られるので保存が成功したように見える。判定は Go `parseScheduleFieldTime` / TS `parse_schedule_field_time` の**1箇所ずつに集約**する（6つの欄すべてに同じ不具合があった）。TimeIs（`ーち`）の時刻行は `？` を取り除くままだが、そちらはパース失敗が既に行エラーなので気づかないまま間違うことはない。却下案は [ADR-0505](../../../documents/adr/0505-schedule-time-field-rejects-related-time-prefix.md)
- **`api/kftl/` に .go を足したら、`api/README.md` の件数と `kftl/README.md` の表を同じコミットで直す。** `verify_docs.mjs` がファイル数を数えて比べる（**テストファイルも数に入る**）

**KFTL の実行フェーズの失敗でも、原因が「利用者が直せる状態」なら `newKFTLInputError` に載せる。** `fmt.Errorf` のままだと `kftl_statement.go` の `errors.As` に該当せず、`ERR000351`（HTTP 500）の「メモ帳のテキストの記録に失敗しました」だけが返って**行番号も理由も出ない**。実利用レビューは `~~`（リポストタスク）がこれで何度やっても同じ文言で失敗し、原因を MCP 経路の不具合だと誤って判断した（実際は接続したアカウントに `mirekyou` 型の rep が1件も無く、Web UI からでも同じく失敗する状態だった）。**`MessageID` を空にしないこと** —— 空だと `formatKFTLInputErrorMessage` が `Cause` の英文をそのまま応答へ載せ、利用者IDと端末名が漏れる（[ADR-0707](../../../documents/adr/0707-redact-environment-specific-strings.md)）。境界と却下案は [ADR-0504](../../../documents/adr/0504-kftl-missing-configuration-is-an-input-error.md)。

**`~~` は既存レコードをタスク化できない。** 対象IDは `ctx.ThisStatementLineTargetID` ＝**同じ送信テキストの直前の行が発行したUUID**で、gkill に既にある記録を指す構文は無い。ツール説明にそう書き戻さないこと。

**KFTL 経由で書いた記録は `create_app="gkill_kftl"` / `create_device=<サーバのdevice>`。** MCP から書いたときだけ端末欄が `mcp` になる（`SubmitKFTLTextRequest` の任意項目 `create_device`。記録の欄にだけ反映され、temp rep のキーには使わない。2026-10-19〜）。アプリ欄は MCP からでもメモ帳と同じ `gkill_kftl` なので、`create_apps:["gkill_mcp_readwrite"]` を「MCP で作った記録の探し方」と案内しないこと（`gkill_add_*` は `gkill_mcp_readwrite` / `mcp`）。例外は Wear OS で、companion が `SubmitKFTLTextRequest` の任意項目 `create_app` に `gkill_wear` を載せるので `create_app="gkill_wear"` になる（2026-09-11〜。サーバは空なら `gkill_kftl` にする。詳細は [gkill-mobile](../gkill-mobile/SKILL.md)）。失敗した送信は何も残らない（確定は `CommitTx` の1つのトランザクション、ADR-0219。応答の `created` は `[]` で `null` にしない）のでそのまま送り直せばよいが、**成功した送信の再送**（応答だけ届かなかった等）をまとめるために `idempotency_key` を同じ値で渡す（受け取るのは `SubmitKFTLTextRequest`。渡さないと丸ごと二重登録になる）。**送信の履歴には、キーだけでなく本文のハッシュ値（本文 + `create_app` の SHA-256）と `created[]` も保存する**（`kftl_idempotency.go`、TTL 10分）。同じキー・同じ本文なら元の `created[]` を `replayed:true` で返し（応答を失った側が ID を受け取れる）、同じキーで別の本文なら `ERR000423`（409）で何も書かない。2026-09-19 までキーしか見ておらず、別の本文にも「成功・`created` 空」を返して本文は保存されていなかった。**ハッシュ値を持たない形へ戻さない・本文そのものを履歴に置かない**（[ADR-0510](../../../documents/adr/0510-kftl-idempotency-key-carries-fingerprint-and-result.md)）。守るテスト: `handle_submit_kftl_text_test.go` の `TestHandleSubmitKFTLText_IdempotencyKey` / `TestHandleSubmitKFTLText_CreatedIsEmptyArrayOnFailure`。

## 繰り返し「？？」

`？？` の単独行で開いて同じ記号で閉じる4行ブロック（条件・回数/終了日・既存時・起点）。
**直前に書いた記録を日付を変えて何度も作る。** 設計と却下案は [ADR-0506](../../../documents/adr/0506-kftl-repeat-block-expands-into-records.md)。

- **展開（複製の生成）を行の解釈でやらない。`prepareRequests` の最後（実行ループの直前）だけ。** 行の解釈に置くと
  「？？」をブロックのどこに書くかで結果が変わる。展開は Go だけが持つ（TS には無い。戻さない）
- **複製ではレコードIDと「テキストのID」を発行し直す。** テキストIDを使い回すと同じIDのテキストを回数ぶん書くことになり、
  append-only なので**最後の1件以外がエラーも出ずに消える**
- **`？？` の判定は `？` の前方一致より前に置く。** 後ろだと `？？` が関連時刻行として読まれ、
  「？」を1つ取り除いた残りのパース失敗になる。完全一致だけをブロックの開始にし、
  `？？ 金 3` のように引数を同じ行に書いたものは記号の書き方のエラーにする
- **4行を書き終えたあとの位置は、余った行を受け取る状態にする。行ラベルは「`**********`」を並べ、空行は見逃す。**
  行ラベルの先読み（`generate_line_label_data`）は次の行のコンストラクタがある限り空行を
  上限50行ぶん組み立てるので、ここを「繰り返し↓」にすると**書いてもいない行のラベルが列に並ぶ**
  （`～～` で同じ不具合が起きて `KFTLMiReKyouNoneStatementLine` を足したのと同じ）。
  ラベルが「何も無い行」と言う以上、空行でエラーにもしない。テキストの行は今までどおり
  `KFTL_REPEAT_NOT_CLOSED_MESSAGE_TITLE` でエラーにする（そのまま受け取ると閉じ忘れたときに本文が繰り返し指定として誤って解釈される）。
  エラーは Go、ラベルは TS —— **余った行を受け取る状態を、ラベル（TS）とエラー（Go）で同じ位置に置くこと**。
  ずれると「ピンクなのにラベルは何も無い行」になる。この状態はブロックの中に留まるので、空行のあとの `？？` は今までどおり閉じる
- **リポストタスク（`～～`）の中では付け先を明示する。** ブロックの中の `target_id` は
  「タスク化される元の記録」を指していて、リポストタスク自身は別のIDで登録されている。
  それをそのまま使わせると**元の記録のほうが繰り返される**（タグ行が `req` を引き渡しているのと同じ理由）
- **支出（`ーん`）はブロック全体で1グループ。** 店名・関連時刻と同じ扱いで、
  `kftlNlogRequest.SetRepeatSpec` がブロックへ渡す。複製では**ブロックも複製する** ――
  共有したままだと回ごとにずらした関連時刻を最後の1回が上書きして全レコードが同じ日時になる
- **繰り返せない型を使えるようにしない。** `ーた`（打刻開始のみ）は end_time の無い打刻をN個作り、
  終わりの無いスタンプが、その後の全記録に付く。終了4種（`ーえ` `ーいえ` `ーたえ` `ーいたえ`）は
  「いま走っている1件」しか見ないので繰り返す意味がない。どちらも `SetRepeatSpec` でエラーにする
- **`CloneForRepeat` のデフォルト実装を基底に置かない。** 置くと新しい型で
  実装を忘れても通り、**日時のずれない複製がエラーも出ずに書かれる**。コンパイルエラーで気づく形を保つ
- **既存判定（3行目のデフォルト `no`）の比較キーは書き込みと同じ値を使う。** ボード名はデフォルトボードへの解決を
  同じ関数（`resolvedBoardName`）に通すこと。ずれると毎回重複する
- **存在しない日は飛ばす。丸めない。** `毎月31` の2月、`第5金` の無い月。最も近い日へ丸めると
  `毎月30` や `第4金` と重複して二重に作られる
- **打刻（`ーち`）のアンカーは related_time（基底の `AnchorTimeForRepeat`）。** 2026-09-10 まで TS 側は
  `start_time`（`do_request` まで空）を基準にしていて、1970 からの日数ぶん（約 20,700 日）ずらされ、
  **Web から送った打刻が数件、2083 年の日付で登録された**（エラーも警告も出ない。Go は起きなかった）。
  TS の展開は消えたが、**アンカーの欄・ずらす欄・DoRequest が書く欄は同じ欄を指す**という約束は Go でも同じ。
  8 型を点検した結果: kmemo / lantana / kc / urlog は related_time、支出はブロックの related_time、
  タスク / リポストタスクは予定3欄、打刻は related_time（→ start_time）+ end_time で一致。`ーた` と終了4種は繰り返し自体をエラーにするので起きない。
  新しい型を足すときは **DoRequest が実際に書く値**を `handle_submit_kftl_text_test.go`
  `TestHandleSubmitKFTLText_RepeatWritesShiftedTimes` の表へ足すこと（request オブジェクトの欄だけ見る表では検出できない）。
  守るテスト: Go `TestExpand_TimeIsRepeatShiftsStartAndEndTogether`（年を明示的に見る）
- **Go の `doBaseRequest` へ関連時刻は引数で渡す（`r.GetRelatedTime()`）。基底の中で `b.GetRelatedTime()` を呼ばない。**
  埋め込み基底のメソッドは外側の override を見ない（Go は仮想ディスパッチしない）ので、支出（`ーん`）がブロック共有の時刻を
  override で返していても基底で呼ぶと `？`行の時刻がタグ・テキストに付かず「今」で書かれる（2026-09-10 まで TS 側は届いていたので
  Web と Wear / MCP で結果が違っていた —— 2実装だった頃の典型）。
  守るテスト: Go `TestHandleSubmitKFTLText_RepeatWritesShiftedTimes`「支出の関連時刻がタグにも乗る」

## 関連スキル

- [gkill-client-foundation](../gkill-client-foundation/SKILL.md) — 必ず併読（中継ハンドラのまとまり・ダイアログ規約）
- [gkill-client-rudbeckia](../gkill-client-rudbeckia/SKILL.md) — メモ帳ウィンドウの slot 番号の割り当てはアプリ全体で1つ
- [gkill-client-tags](../gkill-client-tags/SKILL.md) — 未知タグ確認の共有部品と確認の順序

## 詳しい設計と却下案（ADR）

- [ADR-0501 保存マーカーは beforeinput/input の対で](../../../documents/adr/0501-save-marker-beforeinput-input-pair.md)
- [ADR-0502 メモ帳の失敗は行ごとに返す](../../../documents/adr/0502-kftl-errors-are-per-line.md)
- [ADR-0503 引数の書き方を誤ったプレフィックスは行別エラー](../../../documents/adr/0503-kftl-prefix-misuse-is-an-input-error.md)
- [ADR-0504 実行フェーズでも設定不足は行別の入力エラー](../../../documents/adr/0504-kftl-missing-configuration-is-an-input-error.md)
- [ADR-0505 予定日時欄では関連時刻のプレフィックス「？」を入力エラーにする](../../../documents/adr/0505-schedule-time-field-rejects-related-time-prefix.md)
- [ADR-0506 繰り返し「？？」は実体のレコードへ展開し、複製は送信時にだけ作る](../../../documents/adr/0506-kftl-repeat-block-expands-into-records.md)
- [ADR-0507 メモ帳の解釈と書き込みはサーバ側の実装に統一する](../../../documents/adr/0507-kftl-single-implementation-on-server.md)
- [ADR-0508 保存マーカー行は値の行に数えず、内容の無い記録・付け先の無いメタ情報・読めない予定日時は書く前に行別エラーにする](../../../documents/adr/0508-kftl-blank-records-are-input-errors.md)
- [ADR-0509 メモ帳の打刻終了は「開始時刻が最新の実行中1件」を終え、削除済みは候補にしない](../../../documents/adr/0509-kftl-timeis-end-targets-the-latest-running-record.md)
- [ADR-0510 メモ帳の再送キーは本文のハッシュ値と結果を記録し、同じ本文なら元の結果を返し、別の本文は 409 で断る](../../../documents/adr/0510-kftl-idempotency-key-carries-fingerprint-and-result.md)
