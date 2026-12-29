import type { Locator, Page } from '@playwright/test'
import { expect } from '@playwright/test'

/** ダイアログのルート要素に共通するセレクタ。 */
const DIALOG_ROOT = '.gkill-floating-dialog, .v-dialog'

/** ダイアログのボタンに共通するセレクタ。 */
const DIALOG_BUTTON = '.gkill-floating-dialog button, .v-dialog button, .v-overlay__content .v-card button'

/**
 * コンテキストメニュー / FABメニューの項目に共通するセレクタ。
 *
 * `.v-list-item` だけで探すと rykv サイドバーの記録分類ツリー
 * （「気分」「支出」「タスク」など）に当たってしまう。FABメニューの項目名と
 * 同じ文字列が並んでいるため、`.first()` が常にサイドバー側を選んでいた。
 * v-menu は `.v-menu > .v-overlay__content` へ teleport されるので、
 * その配下に限定することでメニューだけを対象にする。
 *
 * **`.v-overlay--active` まで絞ること。** VOverlay は閉じるときコンテンツを
 * v-show + transition で持つので、**leave アニメーション中のメニューが DOM に残る**。
 * 絞らないと `.first()` がその「閉じかけの前のメニュー」を選び、
 * `element is not stable` で待たされたあと detach され、
 * 新しいメニューを二度と見に行かない（実際にこれで多重ダイアログのテストが
 * リトライ頼みになっていた）。`.v-overlay--active` は isActive===true の間だけ付く。
 */
const CONTEXT_MENU_ITEM = '.v-menu.v-overlay--active .v-list-item, .v-menu.v-overlay--active .v-btn, [role="menuitem"]'

/**
 * 書き込み系APIのURL判定。
 *
 * ダイアログの保存/削除が「実際にサーバへ届いて応答が返った」ことを待つのに使う。
 * `/api/` を丸ごと対象にすると、画面表示のために飛んでいる get_kyous 等の
 * 応答を対象にしてしまい、保存が完了する前に次の操作へ進んでリクエストが
 * 中断される（画面遷移でabortされる）。
 */
function isWriteApiResponse(url: string): boolean {
  return /\/api\/(add|update|delete|submit)_/.test(url)
}

/** ダイアログの保存ボタン。 */
export const SAVE_BUTTON = /^\s*保存\s*$/

/**
 * Generate a unique label for test data using timestamp.
 */
export function makeUniqueLabel(prefix: string): string {
  return `${prefix}_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`
}

/**
 * TagStructに無いタグを付けようとすると、保存の前に確認ダイアログが出る
 * （CONFIRM_UNKNOWN_TAG_MESSAGE =「新しいタグです。追加しますか？」）。
 * KFTLの送信（use-kftl-view.ts）とタグ追加ダイアログ（use-add-tag-view.ts）の
 * 両方にあり、確定しないと保存リクエストが飛ばない。
 *
 * テストは毎回ユニークなタグ名を使うので必ずここを通る。出たら確定する。
 */
async function confirmUnknownTagIfShown(page: Page): Promise<void> {
  const dialog = page.locator(DIALOG_ROOT).filter({ hasText: '新しいタグです' }).first()
  await dialog.waitFor({ state: 'visible', timeout: 3000 }).catch(() => {
    // 既知のタグだけなら確認ダイアログは出ない
  })
  if (await dialog.count() > 0) {
    await dialog.locator('button').filter({ hasText: SAVE_BUTTON }).first().click()
  }
}

/**
 * ボードツリーに無いボード名を指定して保存しようとすると、保存の前に確認ダイアログが出る
 * （CONFIRM_UNKNOWN_MI_BOARD_MESSAGE =「新しいボードです。追加しますか？」）。
 * タグの場合（confirmUnknownTagIfShown）と同じで、確定しないと保存リクエストが飛ばない。
 *
 * createAndSelectMiBoard は毎回新しいボードを作るので、Mi / MiReKyou の保存は必ずここを通る。
 */
async function confirmUnknownMiBoardIfShown(page: Page): Promise<void> {
  const dialog = page.locator(DIALOG_ROOT).filter({ hasText: '新しいボードです' }).first()
  await dialog.waitFor({ state: 'visible', timeout: 3000 }).catch(() => {
    // 既知のボードだけなら確認ダイアログは出ない
  })
  if (await dialog.count() > 0) {
    await dialog.locator('button').filter({ hasText: SAVE_BUTTON }).first().click()
  }
}

/**
 * Submit KFTL text via the KFTL page.
 * Navigates to /kftl, fills textarea, and clicks save.
 *
 * 保存完了は固定sleepではなく実シグナルで待つ。
 * 成功すると**そのタブが閉じる**。タブが0枚になるので空のタブが1枚作り直され、
 * 結果として textarea は空になる。エラー時はタブが閉じないので内容が残る
 * (use-kftl-view.ts の do_submit() と use-kftl-tabs.ts の close_tab() を参照)。
 * エラーを期待する呼び出しでは expectSuccess: false を渡すこと。
 *
 * **前提: 保存時にタブが1枚しかないこと。** 2枚以上あると保存後のアクティブタブは
 * 隣のタブになり、その中身が残るので `toHaveValue('')` が成立しない。
 * タブを増やすテストはこのヘルパーではなく kftl-tabs.spec.ts を使うこと。
 */
export async function submitKftlText(
  page: Page,
  text: string,
  options: { expectSuccess?: boolean } = {},
): Promise<void> {
  const { expectSuccess = true } = options
  await page.goto('/kftl', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  // メモ帳ダイアログは複数枚開けるので id は1枚ごとに別の値になる。要素の指定には class を使う
  const textarea = page.locator('textarea.kftl_text_area')
  await expect(textarea).toBeVisible({ timeout: 90000 })
  // Wait for the save button to become enabled (application_config loaded)
  const saveButton = page.locator('button').filter({ hasText: /保存|送信|submit|save/i }).first()
  await expect(saveButton).toBeEnabled({ timeout: 30000 })
  await textarea.fill(text)
  // fill が反映されてから保存する（入力途中の値で送るとテスト対象がずれる）
  await expect(textarea).toHaveValue(text, { timeout: 15000 })
  await saveButton.click()

  await confirmUnknownTagIfShown(page)

  if (expectSuccess) {
    // 送信成功でテキストエリアがクリアされる
    await expect(textarea).toHaveValue('', { timeout: 30000 })
  } else {
    // 失敗を期待する場合は入力が残ったままであること。
    // 「クリアされないこと」は待っても確定しないので、
    // 保存ボタンが再度押せる状態に戻ったのを合図にする。
    await expect(saveButton).toBeEnabled({ timeout: 30000 })
    await expect(textarea).not.toHaveValue('')
  }
}

/**
 * ファイルを上げて、そのファイルの記録を作る。
 * 上げる先は、初回登録で作られる directory 型の rep「Files」（use-register-first-account-view.ts の do_initialize）。
 */
export async function uploadFileRecord(page: Page, file_name: string, content: string): Promise<void> {
  // /api は Cookie ではなく本文の session_id で認証する（auth_middleware.go の sessionPeek）
  const [session] = (await page.context().cookies()).filter((cookie) => cookie.name === 'gkill_session_id')
  expect(session, 'gkill_session_id クッキーが無い（ログインできていない）').toBeDefined()
  const upload = await page.request.post('/api/upload_files', {
    data: {
      session_id: session.value,
      target_rep_name: 'Files',
      conflict_behavior: 'override',
      files: [{
        file_name,
        data_base64: Buffer.from(content, 'utf-8').toString('base64'),
        last_modified: '2024-01-01T00:00:00Z',
      }],
      locale_name: 'ja',
    },
  })
  expect(upload.ok(), `upload_files の HTTP ステータスが ${upload.status()}`).toBe(true)
  const body = await upload.json() as { errors: Array<unknown> | null }
  expect(body.errors ?? [], 'upload_files がエラーを返した').toEqual([])
}

/**
 * 読み込み中オーバーレイ（v-overlay 内の v-progress-circular）が消えるまで待つ。
 *
 * 以前は goto のあとに固定で3秒待っていたが、
 *   - 読み込みが3秒で終わらないマシンではフレークする
 *   - 終わっていても必ず3秒待つので全体が遅くなる
 * ため、実際の読み込み状態を見るようにしている。
 * オーバーレイが一度も出ないこともあるので、出現は短く待つだけにして
 * 「消えていること」を本体の条件にしている。
 */
async function waitForLoadingOverlayToFinish(page: Page): Promise<void> {
  const overlay = page.locator('.v-overlay .v-progress-circular').first()
  await overlay.waitFor({ state: 'visible', timeout: 3000 }).catch(() => {
    // オーバーレイが出ないまま読み込みが終わった場合。そのまま次の待機へ進む
  })
  await expect(overlay).toBeHidden({ timeout: 60000 })
}

/**
 * 列ビュー(rykv / mi / dashboard)の準備完了を待つ。
 *
 * ページ全体のオーバーレイは初期検索の完了を待たないので、
 * `.v-overlay .v-progress-circular` の `.first()` は列ごとのスピナーを選ぶ。
 * 列スピナーは1tick遅れて出るため「出る前に toBeHidden が通る」時間があり、
 * オーバーレイだけでは行が出る前に次の操作へ進んでしまう。
 * ビューのルートが出す data-gkill-view-ready なら
 * 「inited かつ 復元中でない かつ 実行中の検索が0本」を確実に待てる。
 */
export async function waitForColumnViewReady(page: Page): Promise<void> {
  await expect(
    page.locator('[data-gkill-view-ready="true"]').first(),
    '列ビューの準備が終わらない',
  ).toBeAttached({ timeout: 60000 })
}

/**
 * 開いているダイアログが閉じ切るまで待つ（遷移の直前に使う）。
 *
 * **ダイアログは履歴で閉じる**（`closeDialogViaHistory` が `history.back()` を呼ぶ）。
 * 保存ボタンの処理は API の応答を見た時点で返るので、そのあと履歴遷移がまだ飛んでいる。
 * そこへ `page.goto` を重ねるとブラウザが先の遷移を打ち切り、
 * `net::ERR_ABORTED` になる（再試行しても同じ順序をたどるので毎回失敗する）。
 *
 * ここは「閉じていること」を要求するアサーションではない。閉じないまま遷移する使い方も
 * あるので、待ちは時間で打ち切って先へ進む。
 */
async function waitForDialogCloseNavigation(page: Page): Promise<void> {
  const dialogs = page.locator('.gkill-floating-dialog, .v-dialog--active')
  await dialogs.first().waitFor({ state: 'detached', timeout: 3000 }).catch(() => {
    // 開いたまま遷移するテストもある。待てなければそのまま進む
  })
}

/** ページ遷移してアプリの読み込み完了を待つ共通処理。 */
async function navigateTo(page: Page, path: string, wait_column_view = false): Promise<void> {
  await waitForDialogCloseNavigation(page)
  await page.goto(path, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  await waitForLoadingOverlayToFinish(page)
  if (wait_column_view) {
    await waitForColumnViewReady(page)
  }
  // 準備完了の「後」に閉じる。復元中に閉じに行くと直後の可視化で状態が動く
  await dismissFloatingDialogs(page)
}

/**
 * Navigate to RYKV page and wait for it to load.
 */
export async function navigateToRykv(page: Page): Promise<void> {
  await navigateTo(page, '/rykv', true)
}

/**
 * Navigate to Mi board page and wait for it to load.
 */
export async function navigateToMi(page: Page): Promise<void> {
  await navigateTo(page, '/mi', true)
}

/**
 * Navigate to Playing (TimeIs) page and wait for it to load.
 */
export async function navigateToPlaying(page: Page): Promise<void> {
  await navigateTo(page, '/playing')
}

/**
 * 最果て(saihate)へ移動する。アプリバーに再読込・ヘルプ・ログアウトがある。
 * 設定の歯車は無いので、設定を開きたいときは openApplicationConfigDialog() を使うこと。
 */
export async function navigateToSaihate(page: Page): Promise<void> {
  await navigateTo(page, '/saihate')
}

/**
 * ApplicationConfig の設定ダイアログを開いて、開いたダイアログを返す。
 *
 * 歯車は `:disabled="!application_config.is_loaded"` なので、設定が届くまで押せない。
 * 一覧を持たない /kftl から開く（rykv/mi は列の初期化を待つぶん遅い）。
 */
export async function openApplicationConfigDialog(page: Page) {
  await navigateTo(page, '/kftl')
  const settingsButton = page.locator('button:has(.mdi-cog)').first()
  await expect(settingsButton, '設定の歯車が無い').toBeVisible({ timeout: 30000 })
  await expect(settingsButton, '設定の歯車が押せるようにならない（ApplicationConfig が届いていない）')
    .toBeEnabled({ timeout: 30000 })
  await settingsButton.click()
  const dialog = page.locator('.gkill-floating-dialog').last()
  await expect(dialog, '設定ダイアログが開かない').toBeVisible({ timeout: 30000 })
  return dialog
}

/**
 * Navigate to ポート (dev codename rudbeckia) and wait for it to load.
 *
 * ポート自身は一覧を持たないので data-gkill-view-ready は出ない。
 * 出すのは中に開いた画面ウィンドウのほうなので、ここでは待たない。
 */
export async function navigateToRudbeckia(page: Page): Promise<void> {
  await navigateTo(page, '/rudbeckia')
}

/**
 * ポートの FAB(＋) を開く。
 *
 * 共通の `clickFabButton` は先に `dismissFloatingDialogs()` を呼ぶので使えない
 * ―― すでに開いている画面ウィンドウを閉じてしまい、いつまでも増えない。
 */
export async function openRudbeckiaFabMenu(page: Page): Promise<void> {
  // ポートのFABは画面ウィンドウより前に出す専用クラス。
  // .position-fixed のままだとウィンドウ(z-index 1100+)に覆われて押せない
  const fab = page.locator('.position-fixed-rudbeckia button, .position-fixed-rudbeckia .v-btn').first()
  await expect(fab, 'ポートのFAB(＋ボタン)が見つからない').toBeVisible({ timeout: 15000 })
  await fab.click()
  await expect(page.locator(CONTEXT_MENU_ITEM).first(), 'FABメニューが開かない').toBeVisible({ timeout: 15000 })
}

/**
 * Check if the page contains the given text anywhere in #app.
 * 一度読むだけでリトライしない。アサーションには使わず、
 * expectPageToContainText / waitForPageText を使うこと。
 */
export async function pageContainsText(page: Page, text: string): Promise<boolean> {
  const app = page.locator('#app')
  const content = await app.textContent()
  return content != null && content.includes(text)
}

/**
 * #app に text が現れるまで待って検証する (自動リトライ)。
 * 描画待ちの固定sleepに依存しないための土台。
 */
export async function expectPageToContainText(page: Page, text: string, timeout = 30000): Promise<void> {
  await expect(page.locator('#app')).toContainText(text, { timeout })
}

/**
 * #app から text が消えるまで待って検証する (削除確認用)。
 */
export async function expectPageNotToContainText(page: Page, text: string, timeout = 30000): Promise<void> {
  await expect(page.locator('#app')).not.toContainText(text, { timeout })
}

/**
 * text が現れれば true、timeoutまで待って現れなければ false。条件分岐用。
 */
export async function waitForPageText(page: Page, text: string, timeout = 15000): Promise<boolean> {
  try {
    await expect(page.locator('#app')).toContainText(text, { timeout })
    return true
  } catch {
    return false
  }
}

/**
 * コンテキストメニュー / FABメニューの項目ラベル。
 *
 * 部分一致にすると別の項目を選んでしまう組み合わせがあるため、
 * 前後の空白だけ許した完全一致にしてある。
 * 例: 「タグ追加」を `/タグ.*追加/` で探すと、先に並んでいる
 * 「タグ履歴から追加」に当たってしまう。
 *
 * 値は `src/locales/ja.json` の対応するキーと揃えること。
 */
export const MENU = {
  // コンテキストメニュー
  addTag: /^\s*タグ追加\s*$/, // ADD_TAG_TITLE
  addText: /^\s*テキスト追加\s*$/, // ADD_TEXT_TITLE
  addNotification: /^\s*通知追加\s*$/, // ADD_NOTIFICATION_TITLE
  addMiReKyou: /^\s*タスクにする\s*$/, // ADD_MI_REKYOU_TITLE
  rekyou: /^\s*リポスト\s*$/, // REKYOU_TITLE（「リポスト編集」と区別する）
  edit: /^\s*編集\s*$/, // EDIT_TITLE
  delete: /^\s*削除\s*$/, // DELETE_TITLE
  histories: /^\s*履歴\s*$/, // KYOU_HISTORIES_TITLE

  // 記録に付いたタグ / テキスト / 通知のコンテキストメニューは
  // Kyou本体とは別のメニューで、項目名も「タグ編集」「テキスト削除」のように
  // 対象名が前に付く（attached-*-context-menu.vue）。
  editTag: /^\s*タグ編集\s*$/, // TAG_CONTEXTMENU_EDIT_TAG
  deleteTag: /^\s*タグ削除\s*$/, // TAG_CONTEXTMENU_DELETE
  editText: /^\s*テキスト編集\s*$/, // TEXT_CONTEXTMENU_EDIT_TEXT
  deleteText: /^\s*テキスト削除\s*$/, // TEXT_CONTEXTMENU_DELETE
  editNotification: /^\s*通知編集\s*$/, // NOTIFICATION_CONTEXTMENU_EDIT_NOTIFICATION
  deleteNotification: /^\s*通知削除\s*$/, // DELETE_NOTIFICATION_TITLE

  // FAB（＋ボタン）の追加メニュー。*_APP_NAME
  addKC: /^\s*数値記録\s*$/,
  addURLog: /^\s*ブックマーク\s*$/,
  addTimeIs: /^\s*打刻\s*$/, // 「打刻メモ帳」と区別する
  addMi: /^\s*タスク\s*$/,
  addNlog: /^\s*支出\s*$/,
  addLantana: /^\s*気分\s*$/,
  kftl: /^\s*メモ帳\s*$/, // KFTL_APP_NAME（「打刻メモ帳」と区別する）
} as const

/**
 * Right-click on an element matching the selector to open context menu.
 *
 * 固定時間のsleepではなく、メニュー項目が実際に表示されるまで待つ。
 * sleepだと遅いマシンで足りずにフレークし、速いマシンでは無駄に待つことになる。
 */
export async function openContextMenu(page: Page, selector: string): Promise<void> {
  await dismissFloatingDialogs(page)
  const element = page.locator(selector).first()
  await element.click({ button: 'right', force: true })
  await expect(page.locator(CONTEXT_MENU_ITEM).first()).toBeVisible({ timeout: 15000 })
}

/**
 * Click a context menu item by its text label.
 * 対象の項目が表示されるまで待ってからクリックする。
 */
export async function clickContextMenuItem(page: Page, label: RegExp | string): Promise<void> {
  const menuItem = page.locator(CONTEXT_MENU_ITEM).filter({ hasText: label }).first()
  await expect(menuItem).toBeVisible({ timeout: 15000 })
  // 待ち時間はデフォルトのまま。CONTEXT_MENU_ITEM が `.v-overlay--active` まで絞っているので、
  // 閉じかけのメニューを選んで「動いているから押せない」状態にはならない
  await menuItem.click()
}

/**
 * 行を右クリックし、指定の項目がメニューに出るまで右クリックをやり直してから押す。
 *
 * 一覧の行は、リポジトリ名などの見出しを種類別のデータ（typed_rekyou など）の読み込み前から描画するが、
 * 右クリックを受けてメニューを開くのは種類別の子ビュー（re-kyou-view.vue など）で、
 * 子ビューは読み込みが終わってから描画される（kyou-view.vue の `v-if="cloned_kyou.typed_*"`）。
 * 読み込み中の右クリックはエラーも出さずに捨てられ、メニューは開かない
 * （2026-09-28 のフルランで、検索で絞った直後のリポストの行でそうなって失敗した）。
 * 読み込み中の表示（.kyou_loading）は遅れて出るので、それが消えるのを待っても確実ではない。
 *
 * 右クリックの直前に実行中の打刻などが上に足されて行が下へずれると、別の記録のメニューが開く。
 * そのメニューが対象に重なると、やり直しの右クリックもメニューに当たるので、先に閉じる。
 */
export async function clickContextMenuItemOn(page: Page, target: Locator, label: RegExp | string): Promise<void> {
  const menuItem = page.locator(CONTEXT_MENU_ITEM).filter({ hasText: label }).first()
  const openedMenuItem = page.locator(CONTEXT_MENU_ITEM).first()
  await expect(async () => {
    if (await openedMenuItem.isVisible()) {
      await page.keyboard.press('Escape')
      await expect(openedMenuItem, '開いているメニューが閉じない').toBeHidden({ timeout: 3000 })
    }
    await target.click({ button: 'right', force: true })
    await expect(menuItem).toBeVisible({ timeout: 3000 })
  }, 'コンテキストメニューが開かない').toPass({ timeout: 30000 })
  await menuItem.click()
}

/**
 * Click a button in a dialog (e.g., save or delete confirm).
 *
 * クリックしただけで次へ進むと、保存リクエストが飛ぶ前に画面遷移して
 * 中断されることがある。かといってダイアログが閉じるのを待つのも正しくない
 * （タグ追加のように、保存しても開いたままのダイアログがある）。
 * そこで「書き込みAPIの応答が返ってきたこと」を完了の合図にする。
 *
 * **追加/編集画面は本体とタグを tx_id でまとめて commit_tx で確定する**（ADR-0410）。
 * 最初の書き込み応答（add_* / update_*）は一時リポジトリに積んだだけで、実 rep へは
 * commit_tx で書かれる。そこで、最初の書き込みリクエストに tx_id が付いていたら
 * commit_tx の応答まで待つ。待たずに画面遷移すると commit が中断され、記録は1件も
 * 書かれない（2026-09-15 に Mi 画面系の E2E がそれで失敗した）。
 * commit_tx の待ち受けはクリックの前に始める —— 応答が先に返ってから始めると永久に待つ。
 */
export async function clickDialogButton(page: Page, label: RegExp | string): Promise<void> {
  // ダイアログは重なって開くことがある。閉じたはずの前のダイアログを選ばないよう、
  // 表示中のもののうち最前面（DOM上で最後）を対象にする。
  const button = page.locator(DIALOG_BUTTON).filter({ hasText: label }).filter({ visible: true }).last()
  await expect(button).toBeVisible({ timeout: 15000 })

  const responsePromise = page.waitForResponse((res) => isWriteApiResponse(res.url()), { timeout: 30000 })
  // tx を使わない保存（テキスト・通知の単独追加など）では commit_tx は飛ばない。
  // その場合この promise は使わずに捨てるので、タイムアウトの reject を無視しておく
  const commitPromise = page.waitForResponse((res) => res.url().includes('/api/commit_tx'), { timeout: 30000 }).catch(() => null)
  await button.click()
  // 新しいタグ・新しいボードを伴う保存では、確定しないとリクエストが飛ばない
  await confirmUnknownTagIfShown(page)
  await confirmUnknownMiBoardIfShown(page)
  const response = await responsePromise

  // gkillは失敗を HTTP 4xx/5xx + errors配列 で返す。ステータスと中身の両方を見る。
  // ここを見ないと「保存できていないのに次のアサーションまで進む」ことになる。
  //
  // **本文だけを見るのでは足りない。** json() が失敗すると errors が [] になり、
  // 「エラー0件＝成功」と読めてしまう。ステータスを先に確かめておけば、
  // 本文が読めない失敗を見逃すことはない。
  expect(response.ok(), `${response.url()} が HTTP ${response.status()} を返した`).toBe(true)
  const body = await response.json().catch(() => null)
  const errors = (body as { errors?: unknown[] } | null)?.errors ?? []
  expect(errors, `${response.url()} がエラーを返した`).toHaveLength(0)

  const request_body = response.request().postDataJSON() as { tx_id?: string | null } | null
  if (!request_body?.tx_id) {
    return
  }
  const commit = await commitPromise
  expect(commit, 'tx_id 付きの保存なのに commit_tx が飛ばなかった').not.toBeNull()
  expect(commit!.ok(), `/api/commit_tx が HTTP ${commit!.status()} を返した`).toBe(true)
  const commit_body = await commit!.json().catch(() => null)
  const commit_errors = (commit_body as { errors?: unknown[] } | null)?.errors ?? []
  expect(commit_errors, '/api/commit_tx がエラーを返した').toHaveLength(0)
}

/**
 * Confirm a delete dialog by clicking the delete/confirm button.
 *
 * 削除を確定したら確認ダイアログは自動で閉じる。押しただけで先へ進むと、
 * 「サーバ側は消えているのに画面が閉じない」不具合を見逃してしまう
 * （このあと再読み込みしてから消えたことを見るテストは、閉じなくても通ってしまう）。
 * 重なって開いている他のダイアログの影響を受けないよう、枚数が1枚減ることで見る。
 */
export async function confirmDelete(page: Page): Promise<void> {
  const dialogs = page.locator('.gkill-floating-dialog')
  const countBeforeDelete = await dialogs.count()
  expect(countBeforeDelete, '削除確認ダイアログが開いていない').toBeGreaterThan(0)

  await clickDialogButton(page, /削除|delete/i)

  await expect(dialogs, '削除後に確認ダイアログが自動で閉じない')
    .toHaveCount(countBeforeDelete - 1, { timeout: 15000 })
}

/**
 * rykv のサイドバーでキーワード検索を掛ける。
 *
 * 一覧は仮想スクロールで数件しか描画しない。E2Eは1つのサーバを共有して
 * 並列に走るため、他のテストが作った記録に押し出されて、
 * 少し前に作った記録が描画範囲から外れることがある。
 * 「作った直後に見えること」以外を確認するテストは、この検索で絞ってから見る。
 *
 * キーワード欄は「キーワード」チェックボックスがONのときだけ表示され
 * (keyword-query.vue の v-show)、@change で検索が走る。
 */
export async function searchByKeyword(page: Page, keyword: string): Promise<void> {
  const drawer = page.locator('.v-navigation-drawer').first()
  if (!(await drawer.isVisible())) {
    // モバイル幅などで閉じている場合はハンバーガーで開く
    await page.locator('.v-app-bar button, .v-toolbar button').first().click()
    await expect(drawer, 'サイドバーが開かない').toBeVisible({ timeout: 15000 })
  }

  // 入力欄は「キーワード」チェックボックスがONのときだけ表示される
  // （keyword-query.vue の v-show="cloned_find_query.use_words"）
  const useKeyword = drawer.locator('.v-checkbox').filter({ hasText: /^\s*キーワード\s*$/ }).first()
  await expect(useKeyword, 'キーワード検索のチェックボックスが見つからない').toBeVisible({ timeout: 30000 })
  const useKeywordInput = useKeyword.locator('input[type="checkbox"]')
  if (!(await useKeywordInput.isChecked())) {
    await useKeyword.locator('.v-selection-control__input').first().click()
    await expect(useKeywordInput, 'キーワード検索が有効にならない').toBeChecked({ timeout: 15000 })
  }

  const keywordField = drawer.locator('input[type="text"]').first()
  await expect(keywordField, 'キーワードの入力欄が見つからない').toBeVisible({ timeout: 15000 })

  await keywordField.fill(keyword)
  // @change は blur / Enter で発火する
  await keywordField.press('Enter')
  await expect(keywordField).toHaveValue(keyword)

  await waitForColumnViewReady(page)
}

/**
 * サイドバーの「検索」ボタンを押して、get_kyous の応答が返るまで待つ。
 *
 * `rykv_hot_reload` はデフォルト false のため、サイドバーで条件を編集しただけでは
 * 検索は走らない（searchByKeyword の Enter は hot reload ON のときだけ有効になる）。
 * フォーカス中の列に条件を確実に適用するテストは、編集後にこれを呼ぶこと。
 */
export async function clickSidebarSearchButton(page: Page): Promise<void> {
  const drawer = page.locator('.v-navigation-drawer').first()
  const searchButton = drawer.locator('button').filter({ hasText: /^\s*検索\s*$/ }).first()
  await expect(searchButton, 'サイドバーの検索ボタンが見つからない').toBeVisible({ timeout: 15000 })
  const responsePromise = page.waitForResponse((res) => res.url().includes('/api/get_kyous'), { timeout: 30000 })
  await searchButton.click()
  await responsePromise
  // 応答が返っただけでは列への書き戻しが終わっていない
  await waitForColumnViewReady(page)
}

export interface SidebarSearchResult {
  /** 送った検索条件 */
  query: Record<string, unknown>
  kyous: { id: string, related_time: string }[]
  semantic_pending_count: number
  /** 記録の ID → 検索文との近さ（意味検索のときだけ中身がある） */
  semantic_scores: Record<string, number>
}

/**
 * サイドバーの「検索」を押し、その検索で送った条件と応答を返す。
 * 条件が正しく送られたかを見るテスト用（結果が一覧に出ればよいだけなら clickSidebarSearchButton）。
 */
export async function searchFromSidebar(page: Page): Promise<SidebarSearchResult> {
  const results: (SidebarSearchResult & { errors: unknown[] })[] = []
  const searched = page.waitForResponse(async (response) => {
    if (!response.url().includes('/api/get_kyous')) {
      return false
    }
    // Enter や切り替えで始まった検索は、ボタンの検索に中断されて本文を読めないことがある。そのときは次を待つ
    const body = await response.json().catch(() => null) as {
      kyous: SidebarSearchResult['kyous'] | null, errors: unknown[] | null, semantic_pending_count: number,
      semantic_scores?: Record<string, number> | null
    } | null
    if (body === null) {
      return false
    }
    const request = JSON.parse(response.request().postData() ?? '{}') as { query: Record<string, unknown> }
    results.push({
      query: request.query,
      kyous: body.kyous ?? [],
      errors: body.errors ?? [],
      semantic_pending_count: body.semantic_pending_count,
      semantic_scores: body.semantic_scores ?? {},
    })
    return true
  }, { timeout: 60000 })
  await page.locator('.v-navigation-drawer').first().locator('button').filter({ hasText: /^\s*検索\s*$/ }).first().click()
  await searched
  expect(results[0].errors, '検索がエラーを返した').toEqual([])
  await waitForColumnViewReady(page)
  return results[0]
}

/**
 * カードの右上に出る種類名（メモ / リポスト / タスク など）で一覧の行を特定し、
 * コンテキストメニューを開くのに使える要素を返す。
 *
 * リポストは元の記録と同じ本文で表示されるので、本文だけでは区別できない。
 * さらにリポストは元の記録を**入れ子で**描画する（re-kyou-view.vue が
 * `<KyouView :show_rep_name="true">` で元Kyouを中に出す）ため、
 * 行そのものを指定して `click()` すると中心が入れ子側に当たり、
 * 元の記録のコンテキストメニューが開いてしまう。
 * （この形でリポストを消したつもりが元記録を消していた。）
 *
 * `@contextmenu` は kyou-view.vue の v-row にあり `.kyou_rep_name` はその子なので、
 * 種類名の要素を直接右クリックすれば、必ずその行自身のメニューが開く。
 *
 * kindName は完全一致で渡すこと（"リポスト" は "リポストタスク" の部分文字列）。
 */
export async function waitForKyouRowByKindName(page: Page, kindName: string, timeout = 30000) {
  const kindNameCell = page.locator('.kyou_rep_name')
    .filter({ hasText: new RegExp(`^\\s*${kindName}\\s*$`) })
    .first()
  await expect(kindNameCell, `${kindName} の行が見つからない`).toBeVisible({ timeout })
  return kindNameCell
}

/**
 * Mi の追加/編集ダイアログで、新しいボード名を作って選択する。
 *
 * ボード名は `<v-select :items="mi_board_names">` で自由入力できない
 * （add-mi-view.vue / edit-mi-view.vue）。新しいボードは隣の mdi-plus ボタンが開く
 * 「ボード名追加」ダイアログ（new-board-name-dialog.vue）で作る。
 */
export async function createAndSelectMiBoard(page: Page, dialog: Locator, boardName: string): Promise<void> {
  const addBoardButton = dialog.locator('button:has(.mdi-plus)').first()
  await expect(addBoardButton, 'ボード名追加ボタン(＋)が見つからない').toBeVisible({ timeout: 15000 })
  await addBoardButton.click()

  const boardDialog = page.locator(DIALOG_ROOT).filter({ hasText: 'ボード名追加' }).first()
  await expect(boardDialog, 'ボード名追加ダイアログが開かない').toBeVisible({ timeout: 15000 })

  const boardField = boardDialog.locator('input[type="text"]').first()
  await expect(boardField, 'ボード名の入力欄が無い').toBeVisible({ timeout: 15000 })
  await boardField.fill(boardName)
  await expect(boardField).toHaveValue(boardName)

  await boardDialog.locator('button').filter({ hasText: /^\s*ボード名追加\s*$/ }).first().click()
  await expect(boardDialog, 'ボード名追加ダイアログが閉じない').toBeHidden({ timeout: 15000 })

  // 作ったボードが v-select に選ばれた状態になること
  const boardSelect = dialog.locator('.v-select input').first()
  await expect(boardSelect, '作ったボード名が選択されていない').toHaveValue(boardName, { timeout: 15000 })
}

/**
 * 対象の記録にフォーカスして rykv の Kyou詳細ペインを開き、そのペインを返す。
 *
 * 記録に付いたテキストと通知は **一覧には出ない**。
 * kyou-list-view.vue が `:show_attached_texts="false"`
 * `:show_attached_notifications="false"` を渡しているため。
 * 出るのは詳細ペイン（`class="kyou_detail_view"` を付けた KyouView。
 * rykv-columns-view.vue / mi-columns-view.vue / shared-mi-view.vue の3箇所が
 * `:show_attached_texts="true"` を渡している）だけなので、
 * テキスト・通知を確認したいテストはここを経由する。
 * （タグは一覧にも出る。`application_config.show_tags_in_list` 次第）
 *
 * 詳細ペインは focused_kyou（＝記録のクリック）と、
 * ツールバーの mdi-file-document ボタン（トグル）の両方が要る。
 */
export async function openKyouDetailPane(page: Page, record: Locator): Promise<Locator> {
  await record.click()

  const pane = page.locator('.kyou_detail_view').first()
  if (!(await pane.isVisible())) {
    const toggle = page.locator('button:has(.mdi-file-document)').first()
    await expect(toggle, '詳細表示切替ボタンが見つからない').toBeVisible({ timeout: 15000 })
    await toggle.click()
  }
  await expect(pane, 'Kyou詳細ペインが開かない').toBeVisible({ timeout: 15000 })
  return pane
}

/**
 * Click the FAB (+) button on rykv page to open add menu.
 * The FAB is a v-btn with mdi-plus icon inside a position-fixed v-avatar.
 */
export async function clickFabButton(page: Page): Promise<void> {
  // Close any floating dialogs (tutorial dialog) that may intercept clicks
  await dismissFloatingDialogs(page)

  // The FAB is: v-avatar.position-fixed > v-menu > v-btn[icon="mdi-plus"]
  const fab = page.locator('.position-fixed button, .position-fixed .v-btn').first()
  await expect(fab, 'FAB(＋ボタン)が見つからない').toBeVisible({ timeout: 15000 })
  await fab.click({ force: true })

  // FABのメニューが開くまで待つ
  await expect(page.locator(CONTEXT_MENU_ITEM).first(), 'FABメニューが開かない').toBeVisible({ timeout: 15000 })
}

/**
 * Dismiss any floating dialogs (e.g., tutorial dialog) that may intercept pointer events.
 */
export async function dismissFloatingDialogs(page: Page): Promise<void> {
  const floatingDialogs = page.locator('.gkill-floating-dialog')
  // チュートリアルダイアログの閉じるボタンはアイコンのみ (mdi-close) でテキストを持たないため、
  // hasText だけでは指定できない。閉じ損ねると iframe やチェックボックスが
  // 後続クリックのポインタイベントを奪ってテストが失敗する。
  // 閉じたことを確認するまでリトライする。
  for (let attempt = 0; attempt < 5; attempt++) {
    if (await floatingDialogs.count() === 0) {
      return
    }
    // 入力した内容があるまま閉じると「保存せずに閉じる」の確認が出る（use-discard-changes-guard.ts）。
    // ここは片付けなので、保存せずに閉じる
    const discardBtn = page.locator('.confirm-discard-changes-dialog__discard')
    if (await discardBtn.count() > 0) {
      await discardBtn.first().click({ force: true }).catch(() => { /* 閉じかけている最中は無視 */ })
      await discardBtn.first().waitFor({ state: 'detached', timeout: 3000 }).catch(() => { /* 次のループで見直す */ })
      continue
    }
    const closeBtn = floatingDialogs.first()
      .locator('button:has(.mdi-close), button:has-text("×"), button:has-text("閉じる"), button:has-text("close")')
      .first()
    if (await closeBtn.count() > 0) {
      await closeBtn.click({ force: true }).catch(() => { /* 閉じかけている最中は無視 */ })
    } else {
      await page.keyboard.press('Escape')
    }
    // 閉じるアニメーションが終わってDOMから消えるのを待つ。
    // 消えなければ次のループでもう一度閉じにいく。
    await floatingDialogs.first().waitFor({ state: 'detached', timeout: 3000 }).catch(() => {
      // まだ残っている場合はループを続ける
    })
  }
}

/**
 * Find and click a kyou item on rykv page that contains the given text.
 * Returns the locator for the found item.
 */
export function findKyouByText(page: Page, text: string) {
  return page.locator('#app').locator(`text=${text}`).first()
}

/**
 * 一覧を先頭から終端まで少しずつ送りながら record を探す。見つかればそこで止まって true、終端まで無ければ false。
 * 一覧は表示範囲の外の行を描かないので、「ある」も「無い」も、送って見ないと確かめられない。
 */
export async function scrollListToRecord(list: Locator, record: Locator): Promise<boolean> {
  // 送った直後は、前の位置の行がまだ描かれている。描き直しは2〜3コマ後なので、待ってから見る
  const scrollTo = (from_top: boolean) => list.evaluate(async (element, from_top) => {
    const before = element.scrollTop
    // 半分ずつ重ねて送る
    element.scrollTop = from_top ? 0 : before + element.clientHeight / 2
    for (let frame = 0; frame < 4; frame++) {
      await new Promise((resolve) => requestAnimationFrame(resolve))
    }
    return element.scrollTop <= before
  }, from_top)

  await scrollTo(true)
  let found = await record.isVisible()
  let reached_end = false
  while (!found && !reached_end) {
    reached_end = await scrollTo(false)
    found = await record.isVisible()
  }
  return found
}

/**
 * container の中の「実行中」の一覧に、その打刻がある（ない）こと。
 *
 * 一覧には並行して動くほかのテストの打刻も並び、表示範囲（2行ほど）の外の行は描かれない。
 * 見えている行だけで判定すると、あるのに「無い」、残っているのに「消えた」となるので、最後まで送って確かめる。
 * 最初の検索の前と読み直しの間は一覧が空なので、検索が終わっているときだけ見る。
 */
export async function expectInPlayingList(container: Locator, label: string, exists: boolean, message: string): Promise<void> {
  const view = container.locator('.playing_timeis_view_wrap[data-gkill-view-ready]')
  const record = view.locator('.kyou_list_view .kyou_view_root').filter({ hasText: label }).first()
  await expect(async () => {
    await expect(view).toHaveAttribute('data-gkill-view-ready', 'true', { timeout: 1000 })
    expect(await scrollListToRecord(view.locator('.kyou_list_view'), record)).toBe(exists)
  }, message).toPass({ timeout: 30000 })
}

/**
 * findKyouByText の待機つきバージョン。
 * リストの描画が終わるまで待ってから locator を返す。
 * 並列実行時は描画が間に合わずに count 0 になることがあるため、
 * 「対象が見つかっていること」を前提にするテストはこちらを使う。
 *
 * **一覧は `v-virtual-scroll` なので、表示範囲の外の行は DOM に無い。**
 * 検索に当たっていても描かれていなければ `visible` にならないので、
 * 待っても出てこないときは、一覧を先頭から終端まで少しずつ送りながら探し直す。
 * 先頭と終端だけを見ると、並列で動くほかの spec が後から記録を足して、対象が途中の行へ下がったときに見つからない。
 * mi は「ソート基準の時刻が未設定のものを末尾へ」並べるので、作ったばかりの
 * タスクは末尾に来る —— 共有ホームに他の spec のタスクが溜まるほど表示範囲から外れる。
 */
export async function waitForKyouByText(page: Page, text: string, timeout = 30000) {
  const record = findKyouByText(page, text)
  try {
    await record.waitFor({ state: 'visible', timeout })
    return record
  } catch (first_error) {
    // 一覧がそもそも無い画面（最果て等）では送る先が無いので、元のエラーを返す
    const list = page.locator('.kyou_list_view').first()
    if (await list.count() === 0) {
      throw first_error
    }
    // 一覧の読み込みがまだ終わっていないこともあるので、見つかるまで先頭からやり直す
    await expect(async () => {
      await scrollListToRecord(list, record)
      await expect(record).toBeVisible({ timeout: 1000 })
    }, `一覧を先頭から終端まで見ても見つからない: ${text}`).toPass({ timeout: 20000 })
    return record
  }
}

/**
 * 記録に付いたタグ / テキスト / 通知を取得する。
 *
 * これらは rykv のサイドバー（タグ絞り込みツリー）にも同じ文字列で現れるため、
 * `findKyouByText` だと先にサイドバー側に当たってしまい、
 * 右クリックしてもコンテキストメニューが開かない。
 * 描画されている要素のクラス（attached-tag.vue / attached-text.vue /
 * attached-notification.vue のルート）で限定する。
 *
 * テキストと通知は一覧に出ないので、`openKyouDetailPane` が返す
 * 詳細ペインを scope として渡すこと。
 */
export async function waitForAttachedTag(page: Page, tagName: string, timeout = 30000) {
  const tag = page.locator('.tag_wrap').filter({ hasText: tagName }).first()
  await expect(tag, `記録に付いたタグ ${tagName} が見つからない`).toBeVisible({ timeout })
  return tag
}

export async function waitForAttachedText(scope: Locator, text: string, timeout = 30000) {
  const element = scope.locator('.text_content').filter({ hasText: text }).first()
  await expect(element, `記録に付いたテキスト ${text} が見つからない`).toBeVisible({ timeout })
  return element
}

export async function waitForAttachedNotification(scope: Locator, content: string, timeout = 30000) {
  const element = scope.locator('.notification_content').filter({ hasText: content }).first()
  await expect(element, `記録に付いた通知 ${content} が見つからない`).toBeVisible({ timeout })
  return element
}

/**
 * 通知ダイアログの通知時刻を設定する。
 *
 * 時刻の入力欄（time-text-field.vue）はクリックすると v-time-picker が開く（キーボードでも打てる）。
 * 未設定のままだと use-add-notification-view.ts の
 * notification_time_is_blank でガードされ、保存リクエストが飛ばない。
 */
export async function pickNotificationTime(page: Page): Promise<void> {
  const dialog = page.locator(DIALOG_ROOT).first()
  const timeField = dialog.locator('.time_text_field input').last()
  await expect(timeField, '通知時刻の入力欄が見つからない').toBeVisible({ timeout: 15000 })
  await timeField.click()

  const picker = page.locator('.v-time-picker').first()
  await expect(picker, '時刻ピッカーが開かない').toBeVisible({ timeout: 15000 })
  // 時 → 分 の順に1つずつ選ぶとピッカーが閉じる
  await picker.locator('.v-time-picker-clock__item, button').first().click()
  await picker.locator('.v-time-picker-clock__item, button').first().click()

  await expect(timeField, '時刻が設定されていない').not.toHaveValue('')
}
