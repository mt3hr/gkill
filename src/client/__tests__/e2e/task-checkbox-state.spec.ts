import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv, navigateToMi, makeUniqueLabel,
  clickContextMenuItemOn, clickDialogButton, createAndSelectMiBoard,
  searchByKeyword, clickSidebarSearchButton, waitForKyouRowByKindName, openKyouDetailPane,
  MENU, SAVE_BUTTON,
} from './crud-helpers'

/**
 * タスクのチェックボックスで、見た目と `input` の `checked` が食い違わないこと。
 *
 * 記録の親（kyou-view.vue・kyou-list-view.vue）がクリックに preventDefault() を呼ぶと、ブラウザは
 * `input` の `checked` を押す前の値へ戻す。以前は、アイコン・打ち消し線・保存した値だけが新しくなり、
 * 読み上げソフトには逆の状態が伝わっていた（ADR-0431）。
 *
 * **要素の click() を呼ぶだけでは再現しない**（リスナーの間で画面が描き直されないため）。
 * 単体テストでは検出できないので、本物のマウスとキーボードの操作で確かめる。
 */

interface TaskKind {
  name: string
  /** 記録の種類名（一覧の行の右上に出る） */
  kind_name: string
  /** v-checkbox に付いているクラス */
  checkbox: string
  update_api: RegExp
  update_api_glob: string
  create: (page: Page, label: string) => Promise<void>
}

const TASK_KINDS: Array<TaskKind> = [
  {
    name: 'タスク',
    kind_name: 'タスク',
    checkbox: '.mi_check',
    update_api: /\/api\/update_mi(\?|$)/,
    update_api_glob: '**/api/update_mi',
    create: (page, label) => submitKftlText(page, `ーみ\n${label}`),
  },
  {
    name: 'リポストタスク',
    kind_name: 'リポストタスク',
    checkbox: '.mirekyou_check',
    update_api: /\/api\/update_mirekyou(\?|$)/,
    update_api_glob: '**/api/update_mirekyou',
    create: async (page, label) => {
      await submitKftlText(page, label)
      await openInRykv(page, label)
      await clickContextMenuItemOn(page, await waitForKyouRowByKindName(page, 'メモ'), MENU.addMiReKyou)
      const dialog = page.locator('.gkill-floating-dialog').first()
      await expect(dialog, 'タスク化ダイアログが開かない').toBeVisible({ timeout: 15000 })
      await createAndSelectMiBoard(page, dialog, makeUniqueLabel('check_board'))
      await clickDialogButton(page, SAVE_BUTTON)
    },
  },
]

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

test.beforeEach(async ({ page }) => {
  test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
  test.setTimeout(180000)
  await loginAsAdmin(page)
})

/** 並んで走るほかのテストの記録に押し出されないよう、キーワードで絞った一覧を開く */
async function openInRykv(page: Page, label: string): Promise<void> {
  await navigateToRykv(page)
  await searchByKeyword(page, label)
  await clickSidebarSearchButton(page)
}

async function openInMi(page: Page, label: string): Promise<void> {
  await navigateToMi(page)
  await searchByKeyword(page, label)
  await clickSidebarSearchButton(page)
}

/** そのタスクの行。完了にすると同じタスクの行が増えることがあるので、先頭の行を見る */
function taskRow(scope: Page | Locator, page: Page, kind: TaskKind, label: string): Locator {
  return scope.locator('.kyou_in_list').filter({ hasText: label }).filter({ has: page.locator(kind.checkbox) }).first()
}

function checkboxInput(container: Locator, kind: TaskKind): Locator {
  return container.locator(`${kind.checkbox} input[type="checkbox"]`)
}

/** アイコン・打ち消し線・`input` の `checked` の3つが、どれも checked になっていること */
async function expectCheckState(container: Locator, kind: TaskKind, checked: boolean, when: string): Promise<void> {
  await expect(container.locator(`${kind.checkbox} .v-selection-control--dirty`), `${when}: アイコンが違う`)
    .toHaveCount(checked ? 1 : 0, { timeout: 15000 })
  await expect(container.locator('.mi_title_checked'), `${when}: 打ち消し線が違う`)
    .toHaveCount(checked ? 1 : 0, { timeout: 15000 })
  await expect(checkboxInput(container, kind), `${when}: input の checked が見た目と食い違う`)
    .toBeChecked({ checked, timeout: 5000 })
}

/** action で完了を切り替え、保存の応答が返るまで待つ */
async function toggleAndWaitForSave(page: Page, kind: TaskKind, action: () => Promise<void>): Promise<void> {
  const saved = page.waitForResponse((res) => kind.update_api.test(res.url()), { timeout: 30000 })
  await action()
  const body = await (await saved).json() as { errors: Array<unknown> | null }
  expect(body.errors ?? [], '完了の切り替えの保存がエラーを返した').toEqual([])
}

function clickCheckbox(container: Locator, kind: TaskKind): Promise<void> {
  return container.locator(`${kind.checkbox} .v-selection-control__input`).click()
}

for (const kind of TASK_KINDS) {
  test.describe(`${kind.name}のチェックボックスの状態`, () => {
    test('rykv の一覧で続けて3回押しても、開き直しても、見た目と checked が一致する', async ({ page }) => {
      const label = makeUniqueLabel('check_rykv')
      await kind.create(page, label)
      await openInRykv(page, label)

      const row = taskRow(page, page, kind, label)
      await expectCheckState(row, kind, false, '押す前')
      for (const [index, checked] of [true, false, true].entries()) {
        await toggleAndWaitForSave(page, kind, () => clickCheckbox(row, kind))
        await expectCheckState(row, kind, checked, `${index + 1}回目`)
      }

      await page.reload({ waitUntil: 'domcontentloaded' })
      await openInRykv(page, label)
      await expectCheckState(row, kind, true, '再読み込みの後')

      await toggleAndWaitForSave(page, kind, () => clickCheckbox(row, kind))
      await navigateToMi(page)
      await openInRykv(page, label)
      await expectCheckState(row, kind, false, '別の画面から戻った後')
    })

    test('Tab で移動して Space で切り替えても一致する', async ({ page }) => {
      const label = makeUniqueLabel('check_key')
      await kind.create(page, label)
      await openInRykv(page, label)

      const row = taskRow(page, page, kind, label)
      const input = checkboxInput(row, kind)
      await input.focus()
      await page.keyboard.press('Shift+Tab')
      await expect(input).not.toBeFocused()
      await page.keyboard.press('Tab')
      await expect(input, 'Tab でチェックボックスへ移動できない').toBeFocused()

      await toggleAndWaitForSave(page, kind, () => page.keyboard.press('Space'))
      await expectCheckState(row, kind, true, 'Space で付けた後')

      await input.focus()
      await toggleAndWaitForSave(page, kind, () => page.keyboard.press('Space'))
      await expectCheckState(row, kind, false, 'Space で外した後')
    })

    test('ダイアログで切り替えると、ダイアログと後ろの一覧の両方で一致する', async ({ page }) => {
      const label = makeUniqueLabel('check_dialog')
      await kind.create(page, label)
      await openInRykv(page, label)

      const row = taskRow(page, page, kind, label)
      await (await waitForKyouRowByKindName(page, kind.kind_name)).dblclick()
      const dialog = page.locator('.kyou_dialog')
      await expect(dialog.locator(kind.checkbox), 'ダイアログにチェックボックスが出ない').toBeVisible({ timeout: 15000 })

      for (const checked of [true, false]) {
        await toggleAndWaitForSave(page, kind, () => clickCheckbox(dialog, kind))
        await expectCheckState(dialog, kind, checked, `ダイアログ（${checked}）`)
        await expectCheckState(row, kind, checked, `後ろの一覧（${checked}）`)
      }
    })

    test('Mi 画面の行で切り替えても一致する', async ({ page }) => {
      const label = makeUniqueLabel('check_mi')
      await kind.create(page, label)
      await openInMi(page, label)

      const row = taskRow(page, page, kind, label)
      for (const checked of [true, false]) {
        await toggleAndWaitForSave(page, kind, () => clickCheckbox(row, kind))
        await expectCheckState(row, kind, checked, `Mi 画面（${checked}）`)
      }
    })

    test('チェックボックスを、題名の付いた名前で探せる', async ({ page }) => {
      const label = makeUniqueLabel('check_name')
      await kind.create(page, label)
      await openInRykv(page, label)
      await expect(taskRow(page, page, kind, label).getByRole('checkbox', { name: label }), 'どのタスクのチェックボックスか分かる名前が無い')
        .toHaveCount(1, { timeout: 15000 })
    })

    test('列を並べているとき、チェックするとその列と記録が選ばれる', async ({ page }) => {
      const label = makeUniqueLabel('check_column')
      const other = makeUniqueLabel('check_other')
      await kind.create(page, label)
      await submitKftlText(page, other)
      await openInRykv(page, label)

      await page.locator('.rykv_add_column_button').first().click()
      const columns = page.locator('.kyou_list_view_card_wrap')
      await expect(columns, '2列目が追加されない').toHaveCount(2, { timeout: 15000 })
      await searchByKeyword(page, other)
      await clickSidebarSearchButton(page)
      await expect(columns.nth(1), '2列目に検索結果が出ない').toContainText(other, { timeout: 30000 })

      // 2列目の記録を選んで詳細を出しておき、チェックで1列目のタスクへ移ることを見る
      await openKyouDetailPane(page, columns.nth(1).locator('.kyou_in_list').filter({ hasText: other }).first())
      const detail = page.locator('.rykv_kyou_detail_view_wrap')
      await expect(detail).toContainText(other, { timeout: 15000 })

      const row = taskRow(columns.nth(0), page, kind, label)
      await toggleAndWaitForSave(page, kind, () => clickCheckbox(row, kind))

      // サイドバーは選んでいる列の条件を出す
      await expect(page.locator('.v-navigation-drawer').first().locator('input[type="text"]').first(), 'チェックした列が選ばれない')
        .toHaveValue(label, { timeout: 15000 })
      await expect(detail, '詳細がチェックした記録に変わらない').toContainText(label, { timeout: 15000 })
      await expectCheckState(row, kind, true, '列を並べた一覧')
      await expectCheckState(detail, kind, true, '詳細')
      await expect(columns.nth(1), 'ほかの列の結果が変わった').toContainText(other)
    })
  })

  test.describe(`${kind.name}のチェックボックスと保存`, () => {
    // Service Worker が通信を受けると、下の差し替えを通らない
    test.use({ serviceWorkers: 'block' })

    test('保存の応答を待っている間も一致し、待っている間に押しても保存は1回だけ', async ({ page }) => {
      const label = makeUniqueLabel('check_wait')
      await kind.create(page, label)
      await openInRykv(page, label)

      let release = () => { }
      const released = new Promise<void>((resolve) => { release = resolve })
      let request_count = 0
      await page.route(kind.update_api_glob, async (route) => {
        request_count++
        await released
        await route.continue()
      })

      const row = taskRow(page, page, kind, label)
      const saved = page.waitForResponse((res) => kind.update_api.test(res.url()), { timeout: 30000 })
      await clickCheckbox(row, kind)
      await expectCheckState(row, kind, true, '保存の応答の前')
      await clickCheckbox(row, kind)
      await expectCheckState(row, kind, true, '保存中にもう一度押した後')

      release()
      await saved
      await expectCheckState(row, kind, true, '保存の応答の後')
      expect(request_count, '保存が重なった').toBe(1)
    })

    test('保存に失敗したら元の状態へ戻り、もう一度押すと保存できる', async ({ page }) => {
      const label = makeUniqueLabel('check_fail')
      await kind.create(page, label)
      await openInRykv(page, label)

      await page.route(kind.update_api_glob, (route) => route.fulfill({
        status: 500,
        json: {
          messages: [],
          errors: [{ error_code: 'ERR999999', error_message: 'E2E が返した保存エラー', error_kind: 'server' }],
        },
      }))
      const row = taskRow(page, page, kind, label)
      const failed = page.waitForResponse((res) => kind.update_api.test(res.url()), { timeout: 30000 })
      await clickCheckbox(row, kind)
      expect((await failed).ok(), '保存を失敗させられていない').toBe(false)
      await expectCheckState(row, kind, false, '保存に失敗した後')

      await page.unroute(kind.update_api_glob)
      await toggleAndWaitForSave(page, kind, () => clickCheckbox(row, kind))
      await expectCheckState(row, kind, true, '押し直した後')
      await openInRykv(page, label)
      await expectCheckState(row, kind, true, '押し直して開き直した後')
    })
  })
}
