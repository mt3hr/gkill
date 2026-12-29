import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  navigateToMi, makeUniqueLabel, searchByKeyword,
  clickSidebarSearchButton, clickFabButton, clickContextMenuItem,
  createAndSelectMiBoard, dismissFloatingDialogs,
  MENU, SAVE_BUTTON,
} from './crud-helpers'

/**
 * mi のボード列×検索。
 *
 * 「検索時の列(ボード)に検索時の結果が表示される」「列のボード名表示が変わらない」を固定する。
 * 以前はサイドバーのボード選択が全列共有の値が残り続ける変数で、ボードツリーを
 * クリックした後に別の列で検索すると、最後にクリックしたボード名が検索条件に
 * 混入して列のボード名表示ごと変わってしまうことがあった。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

const DIALOG = '.gkill-floating-dialog, .v-dialog'

/**
 * mi画面の追加ダイアログから、新しいボードのタスクを作る。
 *
 * KFTL等で作った直後のボードは、サーバのボード一覧(get_mi_board_list)に反映されるまで
 * ボードツリーに出ない。このテストは「＋」で作ったボードがクライアント側の
 * ボードツリーへ即時追加される経路(note_created_mi_board →
 * append_mi_board_to_struct)を使う。ページをリロードすると即時追加分は
 * サーバ一覧からの再構築で消えるので、テストはリロードせず1セッションで完結させる。
 */
async function addMiTaskWithNewBoard(page: Page, title: string, boardName: string): Promise<void> {
  await clickFabButton(page)
  await clickContextMenuItem(page, MENU.addMi)
  const dialog = page.locator(DIALOG).first()
  await expect(dialog, 'タスク追加ダイアログが開かない').toBeVisible({ timeout: 15000 })

  const titleField = dialog.locator('input[type="text"], .v-text-field input').first()
  await expect(titleField, 'タイトル入力欄が無い').toBeVisible({ timeout: 15000 })
  await titleField.fill(title)
  await expect(titleField).toHaveValue(title)

  await createAndSelectMiBoard(page, dialog, boardName)

  // 「＋」で作った名前なので、保存で「新しいボードです」とは聞かれない。聞かれると、ここでは答えないので保存されずに失敗する
  // （clickDialogButton は確認に自動で答えてしまうので使わない）
  const commit = page.waitForResponse((res) => res.url().includes('/api/commit_tx'), { timeout: 30000 })
  await dialog.locator('button').filter({ hasText: SAVE_BUTTON }).first().click()
  expect((await commit).ok(), 'タスクが保存されない').toBe(true)

  // 開いたままの追加ダイアログが後続のクリックを奪わないよう閉じておく
  await dismissFloatingDialogs(page)
}

/** サイドバーのボードツリーからボードをクリックして列を開く/フォーカスする */
async function openBoardFromSidebar(page: Page, boardName: string): Promise<void> {
  const drawer = page.locator('.v-navigation-drawer').first()
  await expect(drawer, 'サイドバーが表示されていない').toBeVisible({ timeout: 15000 })
  const boardItem = drawer.getByText(boardName, { exact: true }).first()
  await expect(boardItem, `ボードツリーに ${boardName} が見つからない`).toBeVisible({ timeout: 30000 })
  await boardItem.click()
}

/**
 * mi画面の列(td)を左からの位置で取得する。
 * タスク行にもボード名テキスト(.v-card-title)が出るため、ボード名での絞り込みは
 * 全タスクを表示する「すべて」列に誤マッチする。列は開いた順に末尾へ
 * 追加される(すべて=0、以降はボードを開いた順)ので位置で特定し、
 * 列タイトル(tdの先頭の.v-card-title)は別途検証する
 */
function columnAt(page: Page, index: number) {
  // 行の描画にも入れ子のtableがあるため、列のtd(直下)だけに限定する
  return page.locator('.mi_view_table > tbody > tr > td').nth(index)
}

function columnTitle(page: Page, index: number) {
  return columnAt(page, index).locator('.v-card-title').first()
}

test.describe('mi board columns', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(300000)
    await loginAsAdmin(page)
  })

  test('ボードの列には自分のボードのタスクだけが表示され、検索してもボード名が変わらない', async ({ page }) => {
    const boardA = makeUniqueLabel('boardA')
    const boardB = makeUniqueLabel('boardB')
    const taskA = makeUniqueLabel('task_a')
    const taskB = makeUniqueLabel('task_b')

    await navigateToMi(page)
    await addMiTaskWithNewBoard(page, taskA, boardA)
    await addMiTaskWithNewBoard(page, taskB, boardB)

    // ボードツリーから両方のボードを列として開き、それぞれ検索する
    // (rykv_hot_reload デフォルトOFFでは列を開いただけでは検索されない)
    await openBoardFromSidebar(page, boardA)
    await clickSidebarSearchButton(page)
    await openBoardFromSidebar(page, boardB)
    await clickSidebarSearchButton(page)

    // 列の並び: すべて(0) / ボードA(1) / ボードB(2)
    await expect(columnTitle(page, 1), 'ボードAの列が開かない').toHaveText(new RegExp(boardA), { timeout: 30000 })
    await expect(columnTitle(page, 2), 'ボードBの列が開かない').toHaveText(new RegExp(boardB), { timeout: 30000 })

    // 各列に自分のボードのタスクだけが出る
    await expect(columnAt(page, 1), 'ボードAの列にボードAのタスクが出ない').toContainText(taskA, { timeout: 30000 })
    await expect(columnAt(page, 1), 'ボードAの列に別のボードのタスクが混ざった').not.toContainText(taskB, { timeout: 30000 })
    await expect(columnAt(page, 2), 'ボードBの列にボードBのタスクが出ない').toContainText(taskB, { timeout: 30000 })
    await expect(columnAt(page, 2), 'ボードBの列に別のボードのタスクが混ざった').not.toContainText(taskA, { timeout: 30000 })

    // 「すべて」列にフォーカスを戻してキーワード検索する。
    // 以前はツリーで最後にクリックしたボード(ボードB)がサイドバーに残っていて、
    // 「すべて」列がボードBの条件+ボード名表示に変わっていた
    await columnAt(page, 0).locator('.kyou_list_view').first().click()
    await searchByKeyword(page, taskA)
    await clickSidebarSearchButton(page)

    // 「すべて」列のボード名表示は「すべて」のまま、絞り込みだけが反映される
    await expect(columnTitle(page, 0), '「すべて」列のボード名表示が変わった').toHaveText(/すべて/)
    await expect(columnAt(page, 0), '「すべて」列に検索結果が出ない').toContainText(taskA, { timeout: 30000 })
    await expect(columnAt(page, 0), '「すべて」列に絞り込みが反映されていない').not.toContainText(taskB, { timeout: 30000 })

    // ボードA・ボードBの列のボード名と内容は元のまま
    await expect(columnTitle(page, 1), 'ボードAの列のボード名表示が変わった').toHaveText(new RegExp(boardA))
    await expect(columnTitle(page, 2), 'ボードBの列のボード名表示が変わった').toHaveText(new RegExp(boardB))
    await expect(columnAt(page, 1), 'ボードAの列の内容が変わった').toContainText(taskA, { timeout: 30000 })
    await expect(columnAt(page, 2), 'ボードBの列の内容が変わった').toContainText(taskB, { timeout: 30000 })
  })

  // チェックボックスを押しても行と列は選ばれる（ADR-0431）。追加するタスクのボード名は、選んでいる列から決まる
  test('タスクにチェックを付けるとその列が選ばれ、追加するタスクのボード名もその列になる', async ({ page }) => {
    const boardA = makeUniqueLabel('checkA')
    const boardB = makeUniqueLabel('checkB')
    const taskA = makeUniqueLabel('check_task_a')

    await navigateToMi(page)
    await addMiTaskWithNewBoard(page, taskA, boardA)
    await addMiTaskWithNewBoard(page, makeUniqueLabel('check_task_b'), boardB)
    await openBoardFromSidebar(page, boardA)
    await clickSidebarSearchButton(page)
    // 最後に開いたボードBの列が選ばれている
    await openBoardFromSidebar(page, boardB)
    await clickSidebarSearchButton(page)

    const row = columnAt(page, 1).locator('.kyou_in_list').filter({ hasText: taskA }).first()
    const saved = page.waitForResponse((res) => /\/api\/update_mi(\?|$)/.test(res.url()), { timeout: 30000 })
    await row.locator('.mi_check .v-selection-control__input').click()
    await saved
    await expect(row.locator('.mi_check input'), 'input の checked が見た目と食い違う').toBeChecked({ timeout: 15000 })

    await clickFabButton(page)
    await clickContextMenuItem(page, MENU.addMi)
    const dialog = page.locator(DIALOG).first()
    await expect(dialog.locator('.v-select input').first(), '追加するタスクのボード名が、チェックした列のボードでない')
      .toHaveValue(boardA, { timeout: 15000 })
  })
})
