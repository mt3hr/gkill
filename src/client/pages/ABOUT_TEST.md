# pages テスト仕様

## 概要

ページ・ビュー・ダイアログのテスト。Playwright による E2E テスト（14ルート全網羅 + CRUD/設定/回帰テスト、64 specファイル258テスト宣言）、Vue Composable のユニットテスト、ルーターのテストで構成される。

## E2E の書き方の規約

E2Eには「気づかないうちに成功するテスト」を作りやすい落とし穴が2つある。
`eslint.config.js` の `e2e/playwright` ブロックで機械的に防いでいる。

### 条件で本体を包まない（`playwright/no-conditional-in-test`）

```ts
// NG: レコードが見つからないと何も検証せずパスする
const record = findKyouByText(page, label)
if (await record.count() > 0) {
  ...
}

// OK: 見つからなければ失敗する
const record = await waitForKyouByText(page, label)
```

`expect(app).toBeVisible()` や `content.length > 0` で締めるのも同様に避ける。
常に true になるので、テスト名が主張している内容を確認できていない。

### 固定時間のsleepを使わない（`playwright/no-wait-for-timeout`）

`page.waitForTimeout(2000)` は遅いマシンで足りずにフレークし、
速いマシンでは無駄に待つ。`expect(...).toBeVisible()` /
`toBeHidden()` / `toHaveValue()` など、自動リトライする待機に置き換える。
ページ遷移後の読み込み待ちは `crud-helpers.ts` の `navigateToRykv` 等が
読み込み中オーバーレイの消滅を待つ形になっているのでそれを使う。

### 規約の適用範囲

全 spec で `error` が有効で、免除リストは無い。
CI も `npx eslint --max-warnings 0` で回すので、警告のまま溜めることもできない。

### 検査を厳しくしたときに見つかった落とし穴

条件ガードを外して初めて分かったこと。同じ問題に当たらないよう記録しておく。

| 落とし穴 | 対処 |
|---|---|
| `.v-list-item` でメニュー項目を探すと、rykv サイドバーの記録分類ツリー（「気分」「支出」「タスク」…）に当たる | `.v-menu` 配下に限定（`CONTEXT_MENU_ITEM`）。v-menu は `.v-menu > .v-overlay__content` へ teleport される |
| タグ名・テキスト・通知は一覧とサイドバーの両方に出る | `.tag_wrap` / `.text_content` / `.notification_content` で要素を探す（`waitForAttachedTag` 等） |
| 「タグ追加」を部分一致で探すと先に並ぶ「タグ履歴から追加」に当たる | `MENU` 定数は前後の空白だけ許した完全一致にしてある |
| 各Editビューは「値が変わっていない」と `*_IS_NO_UPDATE_MESSAGE` を出して保存しない（リクエストも送らない） | 開いてそのまま保存するテストは書けない。必ず1項目変えてから保存する |
| 新しいタグを含む保存は確認ダイアログを挟む（KFTL送信・タグ追加ダイアログの両方） | `confirmUnknownTagIfShown` が `submitKftlText` と `clickDialogButton` から呼ばれる |
| 通知の時刻欄は最初は空で、時刻を入れないと保存が通らない | `pickNotificationTime` |
| リポストはコンテキストメニューを押しただけでは作られず、確認ダイアログで確定が要る | `clickDialogButton(page, MENU.rekyou)` |
| TimeIs の終了ボタンは通常のライフログ・タスク・実行中画面で利用できるが、共有・HTML出力では表示しない。終了ダイアログの確定ボタンは「保存」ではなく「終了」 | 終了操作のE2Eは Playing へ遷移して対象を絞ってから操作する |
| KFTL の `、、` は以降の行をすべてテキスト本文として取り込む | 記録＋テキストを作りたい場合はコンテキストメニューでテキストを付ける |
| Mi のコンテキストメニューに「共有」は無い。共有はサイドバーのフッタから。しかもフッタは `application_config.is_show_share_footer` がデフォルト false で出ない | 設定画面の「共有フッターを表示」を有効にしてから操作する |
| ダイアログは保存しても閉じるとは限らない（タグ追加など） | 完了の合図は「書き込みAPIの応答」。`clickDialogButton` が待ち、errors が空かも見る |
| 記録に付いたテキストと通知は**一覧に出ない**（`kyou-list-view.vue` が `:show_attached_texts="false"` `:show_attached_notifications="false"` を渡している）。タグだけは出る | `openKyouDetailPane` で Kyou詳細ペインを開き、その配下で確認する |
| ボード名は `v-select` で自由入力できない。新しいボードは隣の ＋ ボタンが開く「ボード名追加」ダイアログで作る | `createAndSelectMiBoard` |
| リポストは元の記録と同じ本文で表示されるので、本文だけで探すと元記録のほうを消してしまう | `searchByKeyword` で本文を絞ってから `waitForKyouRowByRepName(page, 'ReKyou')` でリポジトリ名で特定する |
| `.v-card` の `.first()` は外側のコンテナに当たる | 最も内側を取る `.last()` を使う |
| 一覧は仮想スクロールで数件しか描画しない。並列に走る他テストの記録に押し出されて、作ったはずの記録が見つからなくなる | `searchByKeyword` で本文を絞ってから件数や有無を見る。キーワード入力欄は「キーワード」チェックボックスがONのときだけ `v-show` される |
| E2E は **`build/test_bin/` の `gkill_server`** を起動する（PATH は見ない）。サーバ側（Go）を直しても、ビルドし直さないと古いバイナリで走る | `npm run build_test_server` で作り直してから回す（`go build -o` で `build/test_bin/` に作る。`npm run install_server` は本番サービスの実体を上書きするので、テストのために使わない）。HTML出力のE2Eは、サーバ未起動・APIエラー・出力用テンプレート欠落をスキップせず失敗させる |
| リポストは元の記録を**入れ子で**描画する（`re-kyou-view.vue` が `<KyouView :show_rep_name="true">` で元Kyouを中に出す）。`.kyou_rep_name` の総数は 元1 + リポスト1 + リポスト内の元1 = 3 になる | 総数で数えずリポジトリ名で絞って数える |
| 一覧の行はリポジトリ名などの見出しを種類別のデータの読み込み前から出すが、右クリックでメニューを開く子ビュー（`re-kyou-view.vue` など）は読み込み後に描画される。読み込み中の右クリックはエラーも出ずに無視され、メニューが開かない | `clickContextMenuItemOn` がメニューの項目が出るまで右クリックをやり直す。読み込み中の表示（`.kyou_loading`）は遅れて出るので、消えるのを待っても判断の基準にならない |
| タグ名を変更すると、rykv のタグ絞り込みに**未チェック**で入り、その記録が一覧から消える（チェック状態は `application_config.tag_struct` に保存される。新規追加したタグは自動でチェックされるので非対称） | 絞り込みの影響を受けない Kyou詳細ペインで確認する |
| **ログインは IP ごと15分に10回まで**（`gkill_server_api_rate_limit.go`。判定は資格情報を見る**前**なので失敗も成功も1回と数える）。スイート全体のログインは現在5回で、増やすと上限に当たって「ログインしても画面が変わらない」が**別のテストで**出る | 実際にフォームからログインするテストを増やさない。共有 storageState（`auth.setup.ts`）を使う。`--repeat-each` でログイン系 spec を回すのも同じ理由で不可 |
| ログイン失敗も `check_auth` のセッション無効判定と**同じエラーコード**（存在しないユーザIDは ERR000002）を通る。そのまま移動させると `location.replace("/")` でページごと作り直され、出したばかりのエラー表示が消える | 製品側でログイン画面（`pathname === '/'`）のときは移動しないようにしてある（`is_on_login_page`）。`check-auth-login-page.test.ts` がつながりを確かめる |

## テストフレームワーク

- **E2E**: Playwright
- **ユニット**: Vitest

## テストファイル一覧

### E2E テスト（64 specファイル, 258テスト宣言）

#### ページ表示・ナビゲーション系（17ファイル）

| ファイル | テスト対象ルート |
|---------|----------------|
| `src/client/__tests__/e2e/login.spec.ts` | `/` — 題名の位置がさいはてと同じこと（初回登録・パスワード設定も）、セッションの保持、認証リダイレクト、パスワードマスキング、ログイン済みで開いたときにログイン画面が一度も見えず、アプリバーに gkill と出ること |
| `src/client/__tests__/e2e/kftl-dialog.spec.ts` | `/kftl` — メモ帳の本文に複数行を入力でき、保存ボタンが出ること |
| `src/client/__tests__/e2e/mi-board.spec.ts` | `/mi` — タスクボード。JS エラーが無いこと、画面の幅の変更、列がコンテンツ領域をぴったり埋めること |
| `src/client/__tests__/e2e/rykv.spec.ts` | `/rykv` — JS エラーチェック、モバイルビューポート、URL の保持 |
| `src/client/__tests__/e2e/mkfl.spec.ts` | `/mkfl` — 打刻メモ帳。このページで打刻を始めると下の実行中の一覧に出る。打刻メモ帳ダイアログの中で実行中の打刻を終了しても、打刻メモ帳ダイアログは閉じず履歴にも1件だけ残る。終了の画面を開いてすぐ（同じ秒のうちに）終了しても、実行中の一覧から消える |
| `src/client/__tests__/e2e/playing.spec.ts` | `/playing` — 実行中（アクティブ打刻一覧） |
| `src/client/__tests__/e2e/settings.spec.ts` | `/saihate` — 最果て。JS エラーが無いこと |
| `src/client/__tests__/e2e/kyou-list.spec.ts` | `/kyou` — レコード一覧 |
| `src/client/__tests__/e2e/share-page.spec.ts` | `/shared_page` — 不正な共有IDでエラーが表示され、読み込み中のまま止まらないこと（返る内容をすべて確かめるのはGo側 handle_get_shared_kyous_test.go） |
| `src/client/__tests__/e2e/kyou-export-html.spec.ts` | 「HTML で出力」。出来上がった HTML そのものを見る（**読み込み時に gkill を取りに行く形が残っていないこと**・通信を全部止めても `file://` で画面が出て読み込み中のまま固まらないこと・読み込めない画像が無いこと・チェックを外した検索語が残っていないこと）。組み立ての中身と不正オプションの拒否は Go 側 handle_export_kyou_html_test.go / export_html_render_test.go が見る。テスト用の gkill_server が出力の API を持たないビルドでは飛ばす。サイドバーでタグ・期間を変えたときに残る記録と、「タグ」を含めない出力でタグの節が出ないことも見る（テンプレートに架空の記録を差し込む `exported-html-fixture.ts` を使い、共有のホームに記録を作らない） |
| `src/client/__tests__/e2e/mi-export-html.spec.ts` | タスク画面（mi）の「HTML で出力」。**埋め込みデータのフラグで mi として開けること**（`"screen":"mi"` が入る・`file://` で開いて `.mi_view_wrap` とボードの見出しが出る・読み込み中のまま止まらない・通信を一本もしない）。フラグが抜けると rykv として開き、例外もエラーも出ない。どの画面でも同じ決まりは kyou-export-html.spec.ts が確かめる。サイドバーでタグ・チェック状態・期間を変え、戻したときに残るタスクも見る（開いた直後は判定を通らず、欠けたデータがあっても正しく見えるため） |
| `src/client/__tests__/e2e/shared-mi.spec.ts` | `/shared_mi` — 旧URL。ルータの redirect で `/shared_page` へ引き継がれること（コンポーネントは無い。setup から `router.replace` すると初回ナビゲーションが完了しなくなる）。共有したタスク画面のカレンダーで予定の無い先の日を押してもエラーを出さないこと、「タスク時間のみ」の共有では「予定あり」と日時だけが見え、題名が応答にも入らないこと |
| `src/client/__tests__/e2e/register-first-account.spec.ts` | `/register_first_account` — 初回アカウント登録 |
| `src/client/__tests__/e2e/set-new-password.spec.ts` | `/set_new_password` — パスワード再設定。リンクの利用者が入っていて、確認用のパスワードが違うと送らずに理由を出すこと |
| `src/client/__tests__/e2e/rudbeckia.spec.ts` | `/rudbeckia` — ポート。4画面をウィンドウとして開き、ホストしたビューのアプリバーとサイドバーがウィンドウの中に収まること、集計ビューの一覧が高さ0にならないこと、画面をまたぐ変更の通知、列の読み込み中に Escape・×・戻るで閉じても1枚だけ閉じること |
| `src/client/__tests__/e2e/dashboard.spec.ts` | `/dashboard` — ダッシュボード（ナビゲーション、描画、JSエラーなし） |
| `src/client/__tests__/e2e/simple-record-view.spec.ts` | `/simple_record_view` — 記録ビュー（ADR-0423）。開くと記録が並ぶ、サイドバーのワードとタグ（OR）で絞れる、「詳細表示」でライフログビューへ移る |

#### CRUD 操作フロー系（11ファイル）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/e2e/kftl-crud.spec.ts` | KFTL経由で全データ型記録 + 画面表示確認 |
| `src/client/__tests__/e2e/kftl-timeis-end.spec.ts` | TimeIs終了の全4バリエーション（タイトル/タグ × 指定/存在すれば）。実行中の一覧を最後まで送って、始めた打刻があり、終了した打刻が無いことを確かめる |
| `src/client/__tests__/e2e/add-dialog-crud.spec.ts` | FAB→追加ダイアログ (Mi/Lantana/Nlog/TimeIs/URLog/KC) + コンテキストメニューからのTag/Text追加 |
| `src/client/__tests__/e2e/edit-dialog-crud.spec.ts` | 右クリック→編集 (Kmemo/Mi/TimeIs/Nlog/URLog/Tag/Text) + Playing画面でのTimeIs終了、リポスト |
| `src/client/__tests__/e2e/restore-history.spec.ts` | 履歴の古い行を開いて何も変えずに保存すると、内容も日時もそのバージョンに戻ること（Kmemo/URLog/TimeIs/Mi と、付けたタグ・テキスト・通知。ADR-0435） |
| `src/client/__tests__/e2e/delete-crud.spec.ts` | 右クリック→削除 (Kmemo/Mi/Nlog/URLog/TimeIs/Tag/Text/ReKyou)。作成→一覧に出る→削除→一覧から消える、を通しで確認 |
| `src/client/__tests__/e2e/view-browse.spec.ts` | コンテキストメニューからの履歴、いろいろな種類の記録が混ざった一覧、実行中の一覧に打刻が出ること |
| `src/client/__tests__/e2e/view-history.spec.ts` | Lantana/Mi/Nlog/URLog/ReKyou/Tag/Text の履歴+リポスト+NoImage確認 |
| `src/client/__tests__/e2e/notification-crud.spec.ts` | Notification の追加/編集/削除/閲覧/履歴 |
| `src/client/__tests__/e2e/task-checkbox-state.spec.ts` | タスクとリポストタスクのチェックボックスで、アイコン・打ち消し線・`input` の `checked` が一致すること（ADR-0431）。一覧・ダイアログ・Mi 画面、マウスと Tab＋Space、続けて3回、保存の応答の前と後、開き直した後。保存に失敗したら戻ること、名前で探せること、列を並べたときにその列と詳細が選ばれること |
| `src/client/__tests__/e2e/record-link-click.spec.ts` | 記録の中のリンク（Markdown の外部リンク・Ctrl＋クリック・ファイル名・ブックマークの URL）を押すと、新しいタブがちょうど1つ開くこと（ADR-0431）。一覧の行の Markdown のリンクは、ダブルクリックで行の記録、Enter でリンク先の記録が開くこと（ADR-0432） |
| `src/client/__tests__/e2e/mi-re-kyou.spec.ts` | MiReKyou（既存Kyouのタスク化）: rykvのコンテキストメニュー「タスクにする」→Mi画面に出る。API面はGo側の TestHandleAddMiReKyou_* 系へ移管 |

#### 認証・ユースケース・設定系（33ファイル）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/e2e/auth-flow.spec.ts` | ログアウト、パスワード未設定ログイン不可、Rep全チェック確認 |
| `src/client/__tests__/e2e/search-and-summary.spec.ts` | RYKV/Mi キーワード検索、D-note サマリトグル |
| `src/client/__tests__/e2e/mi-operations.spec.ts` | タスクボード間移動、一覧の行に日時の文字が下まで収まること、完了状態切替、サイドバーからの共有管理ダイアログ、期限の日付・時刻欄の × が押した欄だけを空にすること（横に「クリア」ボタンが無いこと・空の欄には × が出ないこと・時刻の × で日付が消えないこと・× ではピッカーが開かないこと。ADR-0419） |
| `src/client/__tests__/e2e/settings-crud.spec.ts` | 「実行中」の検索条件の欄が検索条件のダイアログにあること、ダークテーマを「キャンセル」すると開く前に戻ること |
| `src/client/__tests__/e2e/settings-operations.spec.ts` | 設定を実際に開いて操作し、読み直しても残ることを見る。アカウントの追加（同じ ID は断る）、タグ構造にフォルダとタグを足して「適用」、サーバ設定（証明書の無い TLS は断り、直すと保存される）。設定で選んだテーマと言語は、×・キャンセル・Escape・「戻る」のどれで閉じても元に戻り、「適用」すると残る。サーバ設定の「適用」はサーバを開き直すので、この spec 専用のサーバを空きポートと一時的なホームで起動する |
| `src/client/__tests__/e2e/regression-fixes.spec.ts` | 修正済みバグ回帰テスト（3件）。新規タグを付けて追加した記録が**画面遷移せずに**一覧へ残ること（遷移するとデフォルトクエリを作り直すので不具合を見逃す）を含む |
| `src/client/__tests__/e2e/misc-operations.spec.ts` | 追加ダイアログからの GPS ログのアップロード、使えない共有リンクで理由が出ること |
| `src/client/__tests__/e2e/clipboard-save.spec.ts` | Ctrl+V でクリップボード保存ダイアログ表示（RYKV/Mi）、テキスト入力中は抑制、ダイアログ閉じ、クリップボードテキストのプレビュー |
| `src/client/__tests__/e2e/share-target-cross-site.spec.ts` | ほかのサイトのフォームから共有の入口（`/share-target`）へ送っても、確認するまで保存されず、最果ての確認で「保存」を押すと保存される（ADR-0724） |
| `src/client/__tests__/e2e/dialog-history.spec.ts` | ダイアログ履歴で必ず守る条件（×/Escape/ブラウザバックで閉じてもバックスタックに使用済みエントリが残らない、複数ダイアログを開いたまま画面遷移可能、別の画面まで一度に戻ると画面も切り替わる、入力した内容があれば ×・Escape・戻るのどれでも閉じる前に確認する、ヘルプを開いたままテーマや言語を変えても設定が1回で閉じる、ヘルプの中のリンクを押した後も × を押し直せば閉じる） |
| `src/client/__tests__/e2e/edit-readonly-loading.spec.ts` | Edit系ダイアログの Loading 中 readonly 化とロード完了後の編集可能復帰（API の応答をわざと遅らせて検証） |
| `src/client/__tests__/e2e/re-kyou.spec.ts` | ReKyou（リポスト）の行を右クリックしたとき、入れ子の参照先ではなくリポスト自身のコンテキストメニューが出ること |
| `src/client/__tests__/e2e/context-menu-viewport.spec.ts` | コンテキストメニューの外接矩形がビューポートに収まること（縦に狭い画面で上向きに反転する経路）。「メニューが出た」だけでは自前クランプ時代でも通るので矩形を測る |
| `src/client/__tests__/e2e/low-height.spec.ts` | 高さの低い画面で、ダイアログが画面に収まって一番下のボタンまで届くこと、最初のアカウントの登録画面をスクロールできること |
| `src/client/__tests__/e2e/manual-pages.spec.ts` | マニュアルの全ページ（全言語）をスマートフォンの幅で開き、ページが横にはみ出さないこと・画像が全部出ること |
| `src/client/__tests__/e2e/rykv-columns.spec.ts` | rykv の複数列×検索: 別列で検索した結果が検索した列だけに反映される、列リロード・列削除で他列の絞り込みが変わらない、並び順アイコンで切り替わり開き直しても残る |
| `src/client/__tests__/e2e/mi-board-columns.spec.ts` | mi のボード列×検索: 各ボードの列に自ボードのタスクだけが出る、ボードクリック後に別列で検索してもボード名表示と検索条件が別の列の内容に変わらない、チェックを付けるとその列が選ばれて追加するタスクのボード名もその列になる |
| `src/client/__tests__/e2e/saved-find-query.spec.ts` | 保存済み検索条件: 設定画面で登録→設定適用→ライフログビューのサイドバーFABから呼び出してサイドバーへ反映、タスク側は未登録なのでFAB非表示 |
| `src/client/__tests__/e2e/rykv-sidebar-defaults.spec.ts` | rykv のデフォルト検索条件と「プロファイル×記録分類→記録先詳細」の算出。列を足すと設定由来のデフォルト条件で検索が送られること、記録分類のチェック変更が記録先詳細と検索条件へ反映されること |
| `src/client/__tests__/e2e/rykv-period-of-time.spec.ts` | rykv サイドバーの「時間帯」の曜日ボタン。チェック直後は全曜日（`[]` の0件指定ではない）で検索して記録が消えないこと、1つ押せばその曜日だけになり今日以外の曜日では今日の記録が消えること、全曜日を指定した条件を読み戻しても、ローカルの未選択が全選択に変わらないこと、選択が塗りつぶし（`v-btn--variant-flat`）・未選択が枠線で `aria-pressed` が付くこと。あわせて時刻欄の × （`clearable`）で開始時刻だけが未指定へ戻ること、空の欄には × が出ないこと、× ではピッカーが開かないこと（ADR-0419） |
| `src/client/__tests__/e2e/rykv-calendar-period.spec.ts` | サイドバーの「期間」（旧「日付」）。メニュー名が「期間」で旧名が残っていないこと、時刻を入れなければ条件が日の境界ちょうど（00:00:00.000 / 23:59:59.999。ここが変わると保存済みの全列の結果がエラーも出ずにずれる）になること、時刻ピッカーで入れた時刻が秒まで条件に入り、変更していない側は動かないこと、クリアで未指定へ戻ること、mi 側にも同じ欄が出ること（`calendar-query.vue` は rykv と共有） |
| `src/client/__tests__/e2e/column-view-initial-load.spec.ts` | 初期検索の完了を待たずに画面を見せること。準備完了の目安はルート要素の `data-gkill-view-ready`（全画面オーバーレイを待つセレクタでは、出る前に `toBeHidden` が成功してしまう時間ができる） |
| `src/client/__tests__/e2e/kftl-tabs.spec.ts` | メモ帳のタブ（追加・切替・閉じる・localStorage への保存・スマートフォンの幅でも「＋」を押せて名前の先頭と × が見えること）と、IMEで確定してから改行したときの保存マーカー。**IME は CDP の `Input.imeSetComposition` でしか再現できない**（`pressSequentially` は中間の本文を必ず観測してしまい常に成功する） |
| `src/client/__tests__/e2e/kftl-multi-dialog.spec.ts` | メモ帳ウィンドウを複数枚開く。タブの一覧と中身は共有シングルトン、「いま映しているタブ」だけがウィンドウごと |
| `src/client/__tests__/e2e/dialog-autofocus.spec.ts` | ダイアログを開いたら最初のテキスト入力欄にカーソルが載ること（選び方の判定そのものは `unit/classes/dialog-autofocus.test.ts`） |
| `src/client/__tests__/e2e/date-text-field.spec.ts` | 日付欄・時刻欄。PC では打った日付が入り、Enter でカレンダーが閉じ、開き直すとその月になること。スマートフォンでは、ダイアログを開いても欄に触れても画面のキーボードが出ず（`inputmode="none"`）、「キーボードで入力」を押したときだけ打てること |
| `src/client/__tests__/e2e/sample-data-smoke.spec.ts` | 配布サンプルデータの起動スモーク。run-e2e.mjs がサンプルデータのコピーを home にした gkill_server を別ポートで起動し（URL は `GKILL_E2E_SAMPLE_URL`）、embed 配信のフロントエンドを開いただけで（入力なしで）`gkill_sample_data` として自動ログインされ（同じ PC からの自動ログイン。ADR-0715）、rykv に記録が出ること |
| `src/client/__tests__/e2e/semantic-search.spec.ts` | 意味検索（ADR-0118）の画面から作成コマンドまでのつながり。モデルの無い本体の環境では「意味」が出ず And / Or の2択だけなこと（「意味」の列が残っていても同じで、同じ文のワード検索になる）、サンプル用のサーバ（run-e2e.mjs が `GKILL_E2E_SAMPLE_HOME` に試験用の小さなモデルを置く）では3択になり、作る前は未作成の件数が出て0件、`generate_semantic_cache` の後は記録が出て、期間の条件で先に絞り込まれること、And へ戻すとワード検索に戻ること、mi でも同じこと。「類似」に URL を貼って探せ、無い ID では0件になること、右クリックの「類似検索」が、ライフログビューでは右端の列、タスクと単独の記録の画面ではダイアログで開き、見つかった記録からもう一度探せること（PC とスマートフォンの幅）、意味・類似の列が自動で近い順になること（ADR-0128）、関連情報の「内容が似ている」が選んだ記録を起点にすること（ADR-0126）。設定画面のアイコンから自分の分の作成を始め、再取得すると作った数が増えていること（ADR-0137）。**モデルの重みは乱数なので「近い記録が出ること」は確かめない** |
| `src/client/__tests__/e2e/search-logic-toggle.spec.ts` | And / Or の切り替え（rykv のキーワード・タグ・状況のワード・状況タグ、mi のキーワード・タグ）。選んだほうが検索条件に入って送られること、同じほうをもう一度押しても外れないこと |
| `src/client/__tests__/e2e/rykv-query-combination.spec.ts` | rykv の「複数検索条件」。チェックを入れて Or / And を切り替える・チェックを外すと1つの条件になり入れ直すと戻る・グループにまとめる・読み直しても残る・消して1つに戻す。切り替えだけでは検索しない。スマートフォンの幅ではみ出さない（ADR-0434）。Not の付け外しと、残る記録 |
| `src/client/__tests__/e2e/stored-query-keywords.spec.ts` | 保存した検索条件のワードで絞り込まれること（ADR-0119）。ダッシュボードのタスクと集計の両方に入ること、ワードで絞った一覧を共有すると、ログインしていない相手にも同じ範囲だけが出ること |
| `src/client/__tests__/e2e/skills.spec.ts` | スキル（ADR-0634）の画面の一巡: 設定 → スキル → zip をアップロード（確認 → 適用）→ 一覧 → 表示 → ダウンロード → 同じ名前で上げ直すと「変わる・消える」が確認に出る → md 単体を上げると `SKILL.md` だけ差し替わり付属ファイルが残る → 削除。zip はテストの中で組み立てる（バイナリのフィクスチャをコミットしない） |
| `src/client/__tests__/e2e/plugin-config.spec.ts` | プラグイン設定の導線（ADR-0714）: 管理者は設定 → サーバ設定 → アカウント管理 → 行の「プラグイン設定」で5枚目のダイアログまで開いて「プラグインはまだありません」が出ること、一般利用者には設定画面に「サーバ設定」ボタンが出ないこと |
| `src/client/__tests__/e2e/plugin-attachment.spec.ts` | プラグインの本文に付いた写真・動画（ADR-0328）: sandbox の iframe の中で、一覧とダイアログの両方に写真が出ること、折りたたみの中と動画は開くまで読まないこと、取れなかった・描けなかったときの代わりの文。プラグインの応答は差し替える |
| `src/client/__tests__/e2e/user-content-sandbox.spec.ts` | 取り込んだ HTML ファイルを `/files/` で開くと、中のスクリプトは動くが `document.cookie` と `localStorage` は例外になること（ADR-0711。CSP は `sandbox allow-scripts allow-downloads allow-modals` で `allow-same-origin` 無し）。合成の HTML を `/api/upload_files` で `Files` rep へ上げて開く。拡張子ごとのヘッダの値は Go の `handle_file_serve_test.go` / `handle_zip_cache_file_serve_test.go` が固定する |

### Composable ユニットテスト（109ファイル）

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/composables/add-views.test.ts` | Mi, Tag, Nlog, URLog, Lantana, TimeIs, KC の追加ビュー Composable。必須の欄のエラーは保存を押したあとだけ欄の下に出し、入力・リセット・行の追加で消えること（Text・Notification も含む8画面） |
| `src/client/__tests__/unit/composables/edit-views.test.ts` | Kmemo, Mi, Nlog, URLog, TimeIs, Lantana, KC の編集ビュー Composable |
| `src/client/__tests__/unit/composables/tx-bundle-views.test.ts` | tx でまとめる保存経路のうち直接テストが無かった5画面（リポスト作成・リポストタスク追加/編集・リポスト編集・ファイル記録の編集）。書き込み（tx_id 付き）→ commit_tx → registered_kyou / updated_kyou の順、失敗時は discard_tx して何も emit しないこと、変更なしは何も書かないこと |
| `src/client/__tests__/unit/composables/shared-mi-view-dialog.test.ts` | 共有ページのダイアログホスト。開いた直後に取り直さないこと（rykv / mi / dashboard と同じ決まり）、closed で該当ダイアログだけ閉じること。最後の予定より後の日・0件・途中の日を押したときの一覧の移動 |
| `src/client/__tests__/unit/composables/shared-rykv-view.test.ts` | 共有された rykv 画面の Composable（通常の rykv とは別実装）。取得は1回だけで検索条件を足さないこと、取得中はスピナーを出し、失敗しても消すこと（無視せず console へ出す）、地図の時間の範囲を幅0にしないこと、件数カレンダーは一覧と地図の両方を動かし地図の軌跡クリックは範囲を変えないこと |
| `src/client/__tests__/unit/composables/context-menus.test.ts` | 10エンティティ型のコンテキストメニュー Composable（ZIPブラウズ項目含む）と、付随データ（テキスト・通知）のメニューの内容コピー・IDコピー |
| `src/client/__tests__/unit/composables/page-composables.test.ts` | ページレベル Composable |
| `src/client/__tests__/unit/composables/query-composables.test.ts` | クエリ操作 Composable パターン。「時間帯」の時刻欄は × が `""` を入れることで未指定（`null`）へ戻る（`null` を入れると `=== ""` 判定に当たらない。ADR-0419）。「場所」はチェックしただけでは絞らず、地図を押すと絞ること。別の列へ移ると未選択に戻ること |
| `src/client/__tests__/unit/composables/save-clipboard-to-file-dialog.test.ts` | クリップボード保存ダイアログ Composable（初期状態、MIME判定、ファイルサイズ表示、load_clipboard エラーパス、save_or_confirm、useScopedCtrlVForClipboard キー処理） |
| `src/client/__tests__/unit/composables/lantana-reset.test.ts` | 気分の追加・編集画面の「リセット」が、押した花を元に戻すこと |
| `src/client/__tests__/unit/composables/struct-element-description.test.ts` | 設定ツリー6種類（タグ / 記録保管場所 / 記録種別 / プロファイル / ボード / メモ帳テンプレート）の要素追加・編集 Composable。同じテストを表の各行で実行し、`apply()` が「説明」を設定し直すこと、ボードの要素編集が説明以外の欄（key / name / children / is_dir / check_when_inited）を保つこと、ボードの編集ダイアログはルート行では開かないこと |
| `src/client/__tests__/unit/composables/edit-mi-board-struct-element-dialog.test.ts` | ボードの要素編集ダイアログ Composable。`show(struct)` が編集対象を設定して開き、`hide()` と Escape が履歴を戻す閉じ方（`close_dialog_via_history`）を使うこと |
| `src/client/__tests__/unit/composables/idf-kyou-view.test.ts` | IDFKyou ビュー Composable（Markdown リッチ表示、拡張子判定、相対リンクの対象記録解決、外部リンクと埋め込んだファイルをブラウザに任せるかどうか、動画の preload: 詳細ペイン・ダイアログは `metadata` で再生前から全体の長さを出し、一覧は `none` のまま。描画した `<video>` の属性まで見る）。テキストと Markdown の全文表示（一覧の行は2,000文字まで、100万文字を超えるファイルは「全文を表示」を押すまで先頭だけ） |
| `src/client/__tests__/unit/composables/kyou-view-full-text-class.test.ts` | ブックマークの説明・タスクのタイトルが、一覧の行（高さが数値か %）でだけ切り詰め用のクラスを持ち、詳細では持たないこと |
| `src/client/__tests__/unit/composables/export-kyou-html-view.test.ts` | 「HTML で出力」ダイアログの中身（デフォルト値、**「埋め込まない」へ変えると選択済みの同名フォルダが単一 HTML へ戻ること**、フォーカス列だけの出力、列の条件を作り直さずそのまま渡すこと、rykv / mi による `screen`・`include_dnote`/`include_map`・対象文言の切り替え、単一 HTML と ZIP の保存、警告の `level=warning` 通知、待機中・出力中の `cancel()`、サイズの上限が 0/NaN のときデフォルト値を使うこと、エラーのときは保存も close もしないこと、出力中に二重に送らないこと） |
| `src/client/__tests__/unit/composables/export-kyou-html-dialog.test.ts` | 「HTML で出力」ダイアログ（`useExportKyouHTMLDialog`）。出力中は `hide()` も履歴の `canClose` も閉じるのを止め、終われば閉じられる |
| `src/client/__tests__/unit/composables/share-kyou-list-dialog.test.ts` | 共有ダイアログ（`useShareKyouListDialog`）。`show()` のたびに入口（`menu`）へ戻ること、「HTML エクスポート」が自分を閉じて `requested_export_kyou_html` を emit すること（出力ダイアログは外側のビューが持つ） |
| `src/client/__tests__/unit/composables/rykv-detail-pane-metrics.test.ts` | rykv の詳細ペインと Ryuu の寸法（`useRykvDetailPaneMetrics`）。Ryuu の定義が空なら高さを全部詳細ペインへ、あれば 20% を Ryuu へ配り、幅 600px 以下では箱の幅いっぱいを使う（100vw を使わない） |
| `src/client/__tests__/unit/composables/mi-columns-export-guards.test.ts` | 出力 Mi（`useMiColumns`）の書き込み・空列防止ガード（`enable_open_board_column: false` で既開のボードへフォーカス移動でき未開のボードは増やさないこと、`enable_board_drag_drop: false` で `onDropBoardTask` が書き込み API を呼ばずドロップの中身も読まないこと） |
| `src/client/__tests__/unit/composables/re-kyou-view.test.ts` | ReKyou ビュー Composable（元の記録の解決、リポスト自身のメニュー表示） |
| `src/client/__tests__/unit/composables/mi-kyou-view.test.ts` | Mi ビュー Composable のチェックの切り替え。保存に失敗したら（エラー・例外・データなし）元へ戻し、「更新がない」ときは戻さないこと、続けて押しても押したとおりに保存すること、記録の親にブラウザの動作を止めさせないこと（ADR-0431） |
| `src/client/__tests__/unit/composables/mi-re-kyou-view.test.ts` | MiReKyou ビュー Composable（既存記録のタスク化。タイトルを持たず target_id 先の内容を表示する）。チェックの切り替えは `mi-kyou-view.test.ts` と同じことを確かめる |
| `src/client/__tests__/unit/composables/gps-log-map.test.ts` | GPSログ地図ビュー Composable。経路・訪問・記録の切り替え、期間の指定が無いときに位置情報の全期間の経路を出すこと、遅れて届いた古い経路を出さないこと（ADR-0433）、検索条件を送って線を範囲ごとに分けること、期間の外の日を選んだときの指定、マーカーを立てる点の選び方、取得に失敗したら前の線を消すこと（ADR-0436） |
| `src/client/__tests__/unit/composables/google-map-api-key-blank.test.ts` | Google Maps の API キーが無いときの案内（地図の表示・場所の検索条件）。文章を画面に出さず、警告アイコンのツールチップと読み上げの名前に入れること。共有ページと出力 HTML では出さないこと |
| `src/client/__tests__/unit/composables/use-gps-heatmap.test.ts` | 地図のヒートマップ（訪問・記録）の取得と集計。1か月ずつの取得、途中で切り替えたときの中断と古い結果を出さないこと、検索条件の期間と一覧からの期間の決め方、期間の指定が無い訪問は位置情報の全期間を数え、一覧が変わっても数え直さないこと、記録の無い月は取らないこと（ADR-0426・ADR-0433）、選んだ日の記録だけを数えること、訪問だけに検索条件が付き、合う時間の無い月は取らず、新しいタグだけでは取り直さないこと（ADR-0436） |
| `src/client/__tests__/unit/classes/gps-heatmap.test.ts` | ヒートマップの数え方。滞在 4分59秒／5分、離脱 29分／30分、通り過ぎただけ、位置情報の途切れ、月またぎ、記録の前後15分、マスの境目、色の濃さ、全画面にしたときの描く範囲 |
| `src/client/__tests__/unit/composables/exported-kyou-page.test.ts` | 「HTML で出力」した画面の入口。HTML 自身へ埋め込まれた JSON（`<script type="application/json">`）から読むこと、`screen` フラグ（rykv / mi）の読み分け（フラグが mi ならボードツリーも組む・フラグが無ければ rykv）、サイドバーのツリーを、埋め込んだ記録とチェック済みの項目だけで組み直すこと、埋め込みが無い・`{}` だけ・不正な JSON のいずれでも例外を投げず「記録が含まれていません」側の表示になること、ロケールの埋め込みが無い／不正でもエラーにならないこと。mi でも条件の記録保管場所にタスクの保管場所が入ること、「タグ」を含めない出力ではタグのツリーに何も足さないこと |
| `src/client/__tests__/unit/composables/kyou-count-calendar.test.ts` | Kyou件数カレンダー Composable。日付のセルに月の名前を付けないこと |
| `src/client/__tests__/unit/composables/kyou-calendar-view.test.ts` | 件数カレンダーの「カレンダー表示」の Composable。表示範囲ぶんを1回でまとめて取得し、同じ記録の複数の行をまとめること、取得済みのものは取り直さず増えた分だけ取得すること、隠れている間は取得せず表示時に追いつくこと、月表示では点の記録の本文を取得しないこと、スマホ幅は日表示から始めること、予定やチップのクリックは列をその記録まで送るだけでダブルクリックで Kyou 詳細ダイアログを開くこと（まとめたチップのメニューはダブルクリックのときだけ閉じる）、取得エラーを emit してキャッシュしないこと |
| `src/client/__tests__/unit/composables/calendar-scroll-to-kyou.test.ts` | 件数カレンダーのカレンダー表示で押した記録まで列をスクロールする処理のつながり（`onCalendarRequestedScrollToKyou`）。rykv・mi の両方の列で、フォーカス列の一覧の既存の `scroll_to_kyou` へ押した記録を渡すこと、フォーカスしていない列は動かさないこと、初期化前は何もしないこと |
| `src/client/__tests__/unit/composables/overlay-and-ur-log-view.test.ts` | オーバーレイ表示と URLog ビュー Composable |
| `src/client/__tests__/unit/composables/kyou-view.test.ts` | Kyou ビュー Composable（ReKyou / MiReKyou の参照先を読み込み中はゼロ値の日時を出さず、読み込み中として扱う） |
| `src/client/__tests__/unit/composables/rykv-view-search-routing.test.ts` | useRykvColumns の列×検索ルーティング（get_kyous を deferred 化し、検索結果が検索した列に届くこと・同一列は最後の検索条件が優先されること・列削除中の応答が破棄されること・reload_kyou が別列を上書きしないことを、順序が競合する状況を再現して確かめる） |
| `src/client/__tests__/unit/composables/mi-view-search-routing.test.ts` | useMiColumns の列(ボード)×検索ルーティング（rykv 用と対。mi 固有の「カレンダーの内容を別の列の結果で書き換えない」ことと open_or_focus_board のボード一致判定を含む）。最後の予定より後の日を押しても一覧の位置を変えず、並び順の日時が未設定のタスクへも移らないこと。検索中の列に途中の結果を出さず、再読込が検索や列を閉じる操作と重なっても別の列を書き換えないこと。詳細とダイアログの打刻の「終了」を「開始」に変えないこと |
| `src/client/__tests__/unit/composables/mi-board-query.test.ts` | mi サイドバーのボード選択がフォーカス列の検索条件に合わせて変わること（変わらないと最後にクリックしたボード名が別列の条件に混ざる） |
| `src/client/__tests__/unit/composables/rykv-sidebar-saved-query-apply.test.ts` | rykv サイドバーの保存済み検索条件適用（query_id は列側維持・updated_query は1回・emit は保存側の clone・0件時は FAB 非表示条件の computed が空） |
| `src/client/__tests__/unit/composables/mi-sidebar-saved-query-apply.test.ts` | mi サイドバーの保存済み検索条件適用（rykv 側と対称＋ボード名は全クリアと違い保存された条件が優先されること） |
| `src/client/__tests__/unit/composables/kyou-list-view-loading.test.ts` | KyouListView のローディング表示（set_loading(true) が has_loaded を false にし、再検索中に「該当なし」と誤表示しない） |
| `src/client/__tests__/unit/composables/plugin-html-view.test.ts` | プラグイン本文の iframe 受け渡し（ローダーが `gkill_plugin_loader_ready` を送ってきてから本文を渡すこと・ready のたびに送り直すこと・`@load` では送り直さない＝本文を渡す処理を繰り返さないこと・`gkill_iframe_dblclick` を本物の bubbling する dblclick として発火し直すこと・一覧は srcdoc 直書きのまま） |
| `src/client/__tests__/unit/composables/ryuu-relay-chain.test.ts` | Ryuu の中継チェーン（`kyou_view_relay_event_names` の18件が RyuuItemView から親まで届くこと・`requested_open_rykv_dialog` は kind と payload ごと通ること・フォーカス2件は通さないこと・二重発火しないこと） |
| `src/client/__tests__/unit/composables/registered-tag-column-filter.test.ts` | 利用者がその場で作ったタグを列の検索条件へ足す判定（`tags_and` の列は結果が必ず空になるので変更しないこと・既知タグでは列も変わらずビューへの通知もしないこと・既知判定は emit 前のその場で行うこと・書き換えた列のビューへの通知を同じ抑止の中で1回だけ呼ぶこと） |
| `src/client/__tests__/unit/composables/new-tag-column-search.test.ts` | 同じ表を useRykvColumns / useMiColumns の**両方**で実行する、処理のつながりのテスト（条件を足した列を再検索しないこと・`query_id` 不変・条件が `set_saved_*` で保存されること・フォーカス列なら `focused_query` も揃うこと・親への `registered_tag` 中継を止めないこと） |
| `src/client/__tests__/unit/composables/browse-zip-contents-dialog.test.ts` | ZIPの中をたどるダイアログの画面に依存しないロジック（フォルダのエントリを持たないZIPでも階層を導出する・画像/テキスト/メディアの巡回が両端で止まる・サイズ表示・テキストビューワーを 512KiB で切ったとき、切れ目が UTF-8 / Shift_JIS の文字の途中でも切れ端だけ捨てて元の文字コードで読むこと）。**E2Eには zip の spec が無いので、確かめているのはここだけ** |
| `src/client/__tests__/unit/composables/plugin-config-dialog.test.ts` | プラグイン設定ダイアログ。iframe は `allow-same-origin` を持たないので保存を親が代わりに行う経路（`e.source` を緩めると無関係なウィンドウから設定を書き換えられる・保存成功後は設定HTMLを取り直す）。開く対象は `show(target_user_id, rep_name)` の引数で決まり、`target_user_id` は読み込みと保存の両方のリクエストに入る（入れ忘れると管理者自身の設定を読み書きする。ADR-0714） |
| `src/client/__tests__/unit/composables/manage-plugin-list-dialog.test.ts` | プラグイン一覧ダイアログ（`use-manage-plugin-list-dialog`。ADR-0714）。アカウント管理の行から開くので、一覧も設定画面も開いた行の `target_user_id` を対象にする。エラーはフィードへ出して一覧を埋めず、読み込み表示は必ず消え、閉じたら一覧と対象アカウントを空に戻す（残すと次に別の行から開いた瞬間、前のアカウントのプラグインが並ぶ） |
| `src/client/__tests__/unit/composables/config-struct-sync.test.ts` | ボードツリー・タグツリーのセッション中の更新。どちらもサーバに独立したデータとして存在せず、一覧APIから起動時に組み立てられる |
| `src/client/__tests__/unit/composables/confirm-unknown-mi-board.test.ts` | 「新しいボードです」確認処理。ボードはサーバ側に独立したデータとして存在しないので、打ち間違いが警告も出ずに新しいボードになる。デフォルトのボード（未設定なら Inbox）は記録が1件も無くても新しいボードとして聞かないこと |
| `src/client/__tests__/unit/composables/add-new-mi-board-struct-element-view.test.ts` | ボード構造の「ボード名追加」。名前の前後の空白を取り除いて渡すこと、空の名前と、もうあるボードの名前は理由を出して足さないこと |
| `src/client/__tests__/unit/composables/register-first-account-view.test.ts` | 初回登録の画面。入力の誤りを直す欄の下に出すこと、登録が終わったら管理者のセッションを捨ててから登録した利用者でログインすること、そのログインに失敗したらユーザ ID を入れたログイン画面を開くこと |
| `src/client/__tests__/unit/composables/upload-file-view-registered-kyou.test.ts` | ファイルのアップロード画面が、アップロードした記録ごとに `registered_kyou` を出すこと（出さないと一覧に出ず、再読込するまで見えない）。失敗したときは出さないこと |
| `src/client/__tests__/unit/composables/dashboard-page-reload.test.ts` | useDashboardPage（設定の取得・テーマ・メッセージ・ツリーの更新・ログアウトだけの薄いページ）。設定取得の失敗が永久スピナーにならないこと |
| `src/client/__tests__/unit/composables/simple-record-view.test.ts` | 記録ビュー（ADR-0423）。条件の組み立て（タグ未選択は絞らない・期間を外す・強制的に隠すタグは隠れたまま・ワードは全部を含む）、設定を読み終えるまで検索しない、後から始めた検索の結果を先に始めた検索が上書きしない、追加した記録の1件だけの挿入（ワードで絞っているときも取り直さず再読込を促す）、削除は in-place、詳細表示は rykv を開くだけ、サイドバーは初期チェックしない |
| `src/client/__tests__/unit/composables/dashboard-view-reload.test.ts` | useDashboardView の再読込（`registered_kyou` は取り直さず Mi リストと Dnote の記録へ挿入し、Dnote の集計し直しはまとめること、挿入できないときは再読込を促すこと、日付変更と初回ロードの共通化。集計に使っている記録の編集・削除で集計し直し、使っていない記録ではし直さないこと。ダイアログの打刻の「終了」を「開始」に変えないこと）と、ダイアログを開いた直後に取り直さないこと（rykv / mi の initial-load テストにも同じテストがある）。設定した検索条件の欄が全部、集計の条件に入り、ワードは語へ分けて送ること（ADR-0119） |
| `src/client/__tests__/unit/composables/dnote-correlation-graph-crud.test.ts` | 相関グラフの CRUD 導線がトレンドグラフと同じ形で端まで繋がっていること |
| `src/client/__tests__/unit/composables/dnote-relay-chain.test.ts` | Dnote の中継チェーンが `requested_reload_kyou` を親まで通すこと（タグ/テキスト/通知の変更はこれしか信号を出さない） |
| `src/client/__tests__/unit/composables/dnote-editable-and-trend-hover.test.ts` | 推移グラフは点が1つなら v-sparkline の代わりに「日付: 値」を文字で出すこと（Vuetify は1点を横線にする）、点が0個のとき v-sparkline を描かないこと（Vuetify は点が無くてもホバーで currentIndex=0 を設定し `points[0].value` でエラーになる。集計前・読み込み中・編集画面で起きていた）、編集画面（editable）の Dnote は読み込み中のオーバーレイを出さず reload でも集計を呼ばないこと（editable でなければ集計する対照つき） |
| `src/client/__tests__/unit/composables/dnote-export-texts.test.ts` | 集計ビューが、付いているテキストを JSON の書き出しのときだけ読むこと（集計では API を増やさない）。保存先を選んでから読むこと、集計の定義を切り替えたあと（記録の `abort_controller` が中断済み）でもテキストが入ること、読めない・書き込めないときはエラーを出し、選んだ時点で空になったファイルを消すこと、書き出している間の二度押しで2つ目を始めないこと |
| `src/client/__tests__/unit/composables/edit-kyou-tags-view.test.ts` | 追加/編集画面に埋め込むタグ欄。値を集めるだけで登録は親の `save()` が行う |
| `src/client/__tests__/unit/composables/edit-mi-board-struct-view.test.ts` | Mi のボード構造の編集（削除のためにツリーをたどる処理が「子で true が返ったら親が splice」の形になっていること） |
| `src/client/__tests__/unit/composables/edit-saved-find-query-dialog.test.ts` | 設定の「検索条件」ダイアログ（実行中の「カスタマイズする」チェックの3状態の扱い、適用で変更したセクションだけを渡すこと） |
| `src/client/__tests__/unit/composables/edit-saved-find-query-list-dialog.test.ts` | 保存済み検索条件の一覧編集。受け取ったリストのクローンを編集し、適用まで元を書き換えないこと |
| `src/client/__tests__/unit/composables/find-query-editor-view.test.ts` | 検索条件エディタ（Dnote/Ryuu が使う）。TimeIsのタグツリーへ渡すのは `timeis_tags` であって `tags` ではないこと。条件の見出し（「条件2: …」）が編集に合わせて変わり、検索の通知は出さないこと |
| `src/client/__tests__/unit/composables/find-query-editor-dialog-default-signal.test.ts` | 検索条件エディタダイアログの初期値規則（`query_id` が空＝未セットであることが分からなくならないこと） |
| `src/client/__tests__/unit/composables/find-time-is-query-editor.test.ts` | 実行中検索のカスタム条件エディタが書き込むフィールドの対応 |
| `src/client/__tests__/unit/composables/foldable-struct-drop-position.test.ts` | ツリーのドロップ位置。挿入位置の線と drop の判定が同じ（見出しの行の矩形で測り、offsetY には頼らない）。ルート行・ドラッグ中の行には線を出さない |
| `src/client/__tests__/unit/composables/foldable-struct-device-gates.test.ts` | ツリーの端末種別による切り替え（D&Dの可否は `is_pc`、ロングプレス補完は `has_touch`。兼用するとタッチ対応PCでD&Dが使えなくなる） |
| `src/client/__tests__/unit/composables/foldable-struct-selected-items.test.ts` | `get_selected_items()` が「まとめ用の項目」（フォルダ・ルート）を返さないこと。返すとAND検索が必ず0件になる |
| `src/client/__tests__/unit/composables/foldable-struct-update-check.test.ts` | フォルダ行のチェック表示を末端の項目だけから決めること。まとめ用の項目の `is_checked` を数えると、子が全部チェック済みでも親が indeterminate になる |
| `src/client/__tests__/unit/composables/kftl-dialog-host.test.ts` | メモ帳ウィンドウの一覧を持つホスト（＋メニューのたびに1枚増える・slot 番号の割り当てと解放） |
| `src/client/__tests__/unit/composables/rudbeckia-page-dialog-host.test.ts` | ポートの画面ウィンドウの一覧を持つホスト。同じ種類が上限に達したら、その種類で最後に開いた1枚を（ref 配列の添字ではなく）ダイアログの id で引いて前へ出すこと |
| `src/client/__tests__/unit/composables/discard-changes-guard.test.ts` | 追加・編集のダイアログを閉じる前の確認（`useDiscardChangesGuard`）。触らずに閉じるときは確認しない、値を変えたら確認を出して閉じない、元に戻せば確認しない、ヘッダーの「透明」は見ない、23画面の配線（ADR-0429） |
| `src/client/__tests__/unit/composables/time-text-field.test.ts` | 時刻欄の共通部品（`time-text-field.vue`）と打った文字の読み方（`parse_typed_time`）。9・930・9:30・全角を受け付け、読めない文字は値を変えずに理由を出し、× は `""` を渡すこと。Enter でも確定し、読めない文字の後にピッカーで今と同じ時刻を選ぶと、欄の文字と理由が元に戻ること |
| `src/client/__tests__/unit/composables/date-text-field.test.ts` | 日付欄の共通部品（`date-text-field.vue`）と打った文字の読み方（`parse_typed_date`）。同じ日なら知らせない、必須の欄は消しても値を変えない、× の欄は `null` を渡すこと。Enter でも確定し、読めない文字の後にピッカーで今と同じ日を選ぶと、欄の文字と理由が元に戻ること。日付欄と時刻欄の両方で、スマートフォンでは `inputmode="none"` になり「キーボードで入力」を押したときだけ打てること |
| `src/client/__tests__/unit/composables/context-menu-target.test.ts` | 右クリック（長押し）のメニューが開いている記録の印（`useContextMenuTarget`）。次にどこかを押すか Escape で外れること。記録全体を包む要素が、伝わる前の段階（capture）で右クリックを受けること（本文の部品が自分でメニューを開くため）。枠を本文より手前に描き、本文まで囲むこと（CSS を読んで確かめる） |
| `src/client/__tests__/unit/composables/kftl-tab-store.test.ts` | メモ帳のタブを持つ共有ストア（モジュールシングルトン。独立した `effectScope` の中で作らないと最初のコンポーネントの unmount で保存まで止まる） |
| `src/client/__tests__/unit/composables/kyou-change-propagation.test.ts` | ポートで並べた画面のあいだの変更の通知（自分が出した通知は受けない・`reload_list` は、たまった通知の1回の処理につき1回にまとめる） |
| `src/client/__tests__/unit/composables/kyou-histories-view.test.ts` | 履歴一覧（日時をそのバージョンのまま出すこと、先頭以外の行だけを過去のバージョンとして扱うこと。ADR-0435） |
| `src/client/__tests__/unit/composables/kyou-list-view-scroll-to.test.ts` | `scroll_to` の永久リトライ打ち切り（世代カウンタと2秒上限。0件の列で50ms周期の強制レイアウトが増殖していた）。`scroll_to_kyou` に該当なし（null）を渡しても例外にならないこと |
| `src/client/__tests__/unit/composables/mi-kyou-count-calendar.test.ts` | mi用の件数カレンダー（`is_active` による切り替え・「件数 / カレンダー」の切替・日付キー。rykv用と対称） |
| `src/client/__tests__/unit/composables/mi-sidebar-inited.test.ts` | mi サイドバーの節ごとの `inited` フラグ（子が「初回同期か再同期か」を判定する。消すと props 同期のたびにチェックが列をまたいで累積する） |
| `src/client/__tests__/unit/composables/mi-view-initial-load.test.ts` | useMiColumns の初期化（画面を見せるまで）。`rykv-view-initial-load` と対で、修正が片側にしか入っていないと失敗する |
| `src/client/__tests__/unit/composables/rykv-view-initial-load.test.ts` | useRykvColumns の初期化（空の列を確定 → 可視化 → 検索の順。`inited` は初期検索の完了に依存しない。初期検索の途中で検索し直しても、先に始まっていた初期検索が新しい検索のスピナーを消さない）。モデルの無い環境では、保存済みの「意味」の列を同じ文のワード検索に読み替えること（ADR-0118） |
| `src/client/__tests__/unit/composables/password-reset-link-view.test.ts` | パスワードリセットリンク表示（72時間の期限表示と期限切れ判定・リンク再発行） |
| `src/client/__tests__/unit/composables/registered-kyou-local-insert.test.ts` | 追加された記録を再検索せず列へ挿入する経路（rykv / mi の両方で同じ表のテストを実行する。挿入できない列があっても再検索せず、再読込を促す通知を1回の追加につき1件出す） |
| `src/client/__tests__/unit/composables/rep-query-summary-detail.test.ts` | 「プロファイル×記録分類→記録先詳細」の算出（例外のあとも loading が復帰して算出が続けて動くこと） |
| `src/client/__tests__/unit/composables/rykv-column-sort.test.ts` | rykv の並び順アイコン（ADR-0121）。検索し直さずに同じ配列を並べ替えて先頭へ戻すこと、検索中に押したときは届いた結果を並べ直すこと、近さは意味検索の列だけなこと、集計へは関連日時順で渡すこと、日付への移動、件数カレンダーが並びに頼らないこと |
| `src/client/__tests__/unit/composables/rykv-sidebar-mechanical-emission.test.ts` | サイドバーから自動で起きる `updated_query` を無視すること（値を比べて判定する。判定が働かないと検索中の列をクリックしただけで実行中の検索が中断される）。HTML 出力では、モデルが無くても「意味」の列の条件を読み替えないこと |
| `src/client/__tests__/unit/composables/query-sidebar-use-toggle.test.ts` | rykv / mi のサイドバーで見出しの「記録保管場所」「タグ」を外すと絞らない（`reps` / `tags` が null）。付け直して何も選んでいなければデフォルトへ戻す（0件にしない） |
| `src/client/__tests__/unit/composables/ryuu-item-view.test.ts` | 流の1項目（中継ハンドラの override。手書きで3件だけ並べていた頃は残り15件を渡し忘れていた）。項目に設定したワードと状況を語へ分けて送り、「Titleが同じ」の条件を上書きしないこと（ADR-0119） |
| `src/client/__tests__/unit/composables/ryuu-view-apply.test.ts` | 流の定義編集（`apply()` は編集結果を親へ渡すだけにする） |
| `src/client/__tests__/unit/composables/server-config-view.test.ts` | サーバ設定画面（props の ServerConfig を複製してから編集する） |
| `src/client/__tests__/unit/composables/semantic-status-view.test.ts` | 「意味検索の状態」。ボタンを押したときだけ取得すること、表示する値（全部の数と残り、数えている途中）、仕事の種類ごとに違う名前で出すこと、動いているかどうかで出すアイコンと説明、開始・停止の後に1回だけ取り直すこと、断られたときの表示、通信中に二重に送らないこと（ADR-0137） |
| `src/client/__tests__/unit/composables/sidebar-child-query-sync-emission.test.ts` | サイドバー子クエリビューの「props同期では emit しない」原則（TimeIs / Map / Calendar） |
| `src/client/__tests__/unit/composables/similar-kyous-dialog.test.ts` | 「類似検索」のダイアログ（ADR-0126）。たどる・戻る・見ていた位置、途中で替えたときの中断、変わった記録を含む一覧の探し直し、持っておく一覧の数、「似た記録が無い」と「探せなかった」の区別、件数で絞らず近い順に探すこと、一覧のダイアログへの渡し方 |
| `src/client/__tests__/unit/composables/similar-kyous-open-route.test.ts` | 「類似検索」を、ライフログビューの中の一覧・記録のダイアログ・打刻メモ帳では上へ渡して列で開き、ほかの画面ではその場のダイアログで開くこと（ADR-0126） |
| `src/client/__tests__/unit/composables/tutorial-on-startup.test.ts` | 起動時チュートリアルは起動時に1回だけ（`application_config` の ref 差し替えで再発火しないこと） |
| `src/client/__tests__/unit/composables/tutorial-dialog.test.ts` | 「次回起動時から表示しない」を保存できたら画面の設定も変えること（変えないと、次に設定を適用したときに元へ戻る）。保存に失敗したら変えないこと |
| `src/client/__tests__/unit/composables/manage-skill-list-dialog.test.ts` | スキル管理ダイアログ（`use-manage-skill-list-dialog` / `use-browse-skill-files-dialog`。ADR-0634）。アップロードは1回目の要求が `dry_run` だけを送って計画を確認ダイアログへ出し、2回目の「適用」は**同じ zip** を `dry_run=false` で送って一覧を読み直す（二度目は何もしない）。サーバが拒否した zip は確認に進まない、削除はスキル丸ごと（path を空）、ダウンロードは base64 の zip を Blob にして保存、ファイル閲覧は SKILL.md から始めバイナリは読みに行かず、応答の順序が入れ替わっても最後に選んだファイルを出す |
| `src/client/__tests__/unit/composables/dashboard-view-date-navigation.test.ts` | useDashboardView の表示日の移動。地図の日付ピッカー（`requested_change_map_date`）で選んだ日を `go_date` が表示日ごとその日の 0 時へ移し、Dnote・Mi リスト・地図が従う両端と日付表示がそろうこと、`go_today` で今日へ戻れること、`dashboard-view.vue` のイベントの接続（ソーススキャン）。`go_date` の中身を消しても型検査は通り「ピッカーで日を選んでも何も起きない」不具合にエラーが出ない |
| `src/client/__tests__/unit/composables/rykv-view-map-date-picker.test.ts` | useRykvColumns の地図の日付ピッカーのイベント処理（`onGpsLogMapRequestedChangeDate`）。地図に映す日（開始・終了・マーカー）だけを切り替え、`focused_time` も検索条件も一覧も動かさないこと。比較として `requested_focus_time` のイベント処理はフォーカス列をスクロールし地図の日を動かさないこと、`rykv-columns-view.vue` で2つのイベント処理を取り違えていないこと（ソーススキャン） |
| `src/client/__tests__/unit/composables/decide-related-time-uploaded-file-view.test.ts` | アップロードした直後の画面。一覧の右クリックから付けたタグが、右の編集欄にもすぐ出ること（一覧と編集欄は記録を別に持つ）、選んでいない記録の変更では取得し直さないこと、消した記録が両方から消えること |
| `src/client/__tests__/unit/composables/edit-attached-views.test.ts` | 付けたタグ・テキスト・通知の編集。変えていないままなら送らずに理由を出す、同じ ID の新しいバージョンを送る、変更は `requested_reload_kyou` でだけ知らせる（`updated_kyou` は出さない）、断られたら閉じずにもう一度押せる |
| `src/client/__tests__/unit/composables/kyou-page.test.ts` | 記録1件のページ（`/kyou?kyou_id=…`）。最新の記録を中身とタグまで読むこと、見つからないときの表示、出している記録が変わったときだけ取り直すこと、「類似検索」の開閉 |
| `src/client/__tests__/unit/composables/page-switch-title.test.ts` | 上のバーの題名から画面を切り替えるメニューとその一覧。どの行き先にも画面があること、ポートの中で開ける4画面、言語を変えるとメニューの文字も変わること、メニューを開いている間は題名の説明を出さないこと |
| `src/client/__tests__/unit/composables/playing-time-is-view.test.ts` | 打刻メモ帳（実行中の打刻の一覧）の取り直し。1件だけの取り直しでは並びを変えず「終了」の行が「開始」に変わらないこと、失敗しても行を残すこと、ほかのウィンドウの変更を知らせ返さないこと。終了と同じ秒に取り直しても、終了した打刻が一覧に残らない時刻で探すこと |
| `src/client/__tests__/unit/composables/saihate-shared-data.test.ts` | 最果てが端末の共有を受け取る処理（ADR-0724）。「保存」を押すまで何も保存しないこと、失敗しても確認待ちに残ること、同じ内容は保存し直すかを尋ねること、保存の結果の知らせ方 |
| `src/client/__tests__/unit/composables/set-new-password-view.test.ts` | パスワード設定画面。短すぎる・一致しないなどは送らずに理由を出す（短すぎることはサーバでは分からない）、成功したらログイン画面へ移る、断られたら理由を出して残る |
| `src/client/__tests__/unit/composables/share-kyou-views.test.ts` | 共有リンクの作成と、作った後の変更。送る検索条件と含める内容、開いている一覧の条件を書き換えないこと、断られたら閉じないこと、リンクのコピー |
| `src/client/__tests__/unit/composables/shared-page.test.ts` | 共有ページが取った記録と付随データを、全部、通信しない API へ渡すこと（渡し忘れた種類だけエラーも出ずに空で見える）、取り消した共有と通信の失敗で読み込み中のまま止まらないこと |

### ルーターテスト

| ファイル | テスト内容 |
|---------|-----------|
| `src/client/__tests__/unit/router.test.ts` | コンポーネントを持つ14ルートの定義と遷移、および旧パスを吸収する redirect 専用2ルート（`/regist_first_account` → `/register_first_account`、`/shared_mi` → `/shared_page`。どちらもクエリを引き継ぐ） |

## E2E テストヘルパー

- `src/client/__tests__/e2e/helpers.ts` — 初回登録（reset_token取得→register_first_account）+ テストユーザログイン
- `src/client/__tests__/e2e/crud-helpers.ts` — KFTL送信、ページナビゲーション、コンテキストメニュー、FABクリック、フローティングダイアログ自動閉じ。固定sleepは持たず、`waitForKyouByText`（対象が見つかるまで待つ）/ `clickContextMenuItem`（項目が表示されるまで待つ）/ `clickDialogButton`（書き込みAPIの応答を待ち、errors が空かも見る）のようにweb-firstな待機で組んである
- `src/client/__tests__/e2e/check-server.ts` — サーバヘルスチェック
- `src/client/__tests__/e2e/run-e2e.mjs` — テストランナー（gkill_server自動起動・停止）
- `src/client/__tests__/e2e/free-port.mjs` — OS から空きポートの番号を取得（本番 gkill_server の :9999 と衝突させないため）
- `src/client/__tests__/e2e/auth.setup.ts` — Playwright の setup プロジェクト。ログイン状態を作って保存する
- `src/client/__tests__/e2e/e2e-credentials.ts` — テストユーザのIDとパスワードハッシュ（各 spec へ手書きで散らさない）
- `src/client/__tests__/e2e/global-setup.ts` / `global-teardown.ts` — テスト全体の前後処理

## 実行方法

```bash
# E2E テスト
npm run test_client_e2e

# ユニットテスト（Composable + Router）
npm run test_client_unit
```
