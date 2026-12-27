import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickContextMenuItemOn, clickDialogButton, makeUniqueLabel, MENU, SAVE_BUTTON, submitKftlText } from './crud-helpers'

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

/**
 * ダッシュボードを開いて、アプリバーが描けるまで待つ。
 *
 * 固定sleepの代わりに「日付ボタンが出た」を合図にする。
 * dashboard-view.vue のアプリバーは 前日(chevron-left) / 日付 / 翌日(chevron-right) の並び。
 */
async function openDashboard(page: Page) {
  await page.goto('/dashboard', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  const dateButton = page.locator('.v-app-bar button.text-none').first()
  await expect(dateButton, 'ダッシュボードの日付ボタンが出ない').toBeVisible({ timeout: 30000 })
  return dateButton
}

test.describe('Dashboard Page', () => {
  test.beforeEach(async ({ page }) => {
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  test('can navigate to dashboard page', async ({ page }) => {
    await page.goto('/dashboard', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
    await expect(page).toHaveURL(/dashboard/)
  })

  test('dashboard page renders content', async ({ page }) => {
    await openDashboard(page)
    const appContent = await page.locator('#app').innerHTML()
    expect(appContent.length).toBeGreaterThan(100)
  })

  test('dashboard page renders without JavaScript errors', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    await openDashboard(page)
    const criticalErrors = errors.filter(e =>
      !e.includes('ResizeObserver') &&
      !e.includes('devtools') &&
      !e.includes('[hmr]') &&
      !e.includes('Failed to fetch') &&
      !e.includes('Unexpected end of JSON input')
    )
    expect(criticalErrors.length).toBe(0)
  })

  test('dashboard page has date navigation buttons', async ({ page }) => {
    await openDashboard(page)
    // 前日・翌日ボタン（chevron left/right）が存在する
    await expect(page.locator('button .mdi-chevron-left').first(), '前日ボタンが無い').toBeVisible()
    await expect(page.locator('button .mdi-chevron-right').first(), '翌日ボタンが無い').toBeVisible()
  })

  test('dashboard page has floating action button', async ({ page }) => {
    await openDashboard(page)
    // FABボタン（+アイコン）が存在する
    await expect(page.locator('.v-avatar button, .position-fixed button').first(), 'FABが無い')
      .toBeVisible({ timeout: 30000 })
  })

  test('dashboard title is shown in toolbar', async ({ page }) => {
    await openDashboard(page)
    // ダッシュボードタイトルが表示されていること（日本語または英語）
    await expect(page.locator('.v-toolbar-title'), 'アプリバーにタイトルが出ない')
      .toHaveText(/ダッシュボード|Dashboard/i, { timeout: 30000 })
  })

  test('prev day button changes date', async ({ page }) => {
    const dateButton = await openDashboard(page)
    const before = await dateButton.textContent()

    await page.locator('button .mdi-chevron-left').first().click()

    // 「押しただけ」で終わらせず、表示が実際に前日へ動くことを見る
    await expect(dateButton, '前日ボタンを押しても日付が変わらない')
      .not.toHaveText(before ?? '', { timeout: 15000 })
  })

  test('next day button changes date', async ({ page }) => {
    const dateButton = await openDashboard(page)
    const before = await dateButton.textContent()

    await page.locator('button .mdi-chevron-right').first().click()

    await expect(dateButton, '翌日ボタンを押しても日付が変わらない')
      .not.toHaveText(before ?? '', { timeout: 15000 })
  })

  // 新しいアカウントの集計ビューには、店ごとの支出のリストが入っている（new_account_dnote.go）。
  // 以前は、開いた一覧の記録を編集して保存すると、集計し直しで行が作り直されて一覧も閉じていた
  test('集計リストの行から開いた一覧は、記録を編集して保存しても閉じず、編集した内容に変わる', async ({ page }) => {
    const shop = makeUniqueLabel('dashboard_shop')
    const item = makeUniqueLabel('dashboard_item')
    // 同じ日にほかの記録もある状態にする。この支出だけだと、集計し直しが通信なしで終わり、行が消える時間ができない
    await submitKftlText(page, `${makeUniqueLabel('dashboard_memo')}_1\n、\n${makeUniqueLabel('dashboard_memo')}_2`)
    // 使った額の多い店が上に来る。画面に描かれる位置に置くため、ほかの記録より大きい額にする
    await submitKftlText(page, `ーん\n${shop}\n${item}\n-9999999`)

    await openDashboard(page)
    const shop_row = page.locator('.aggregated_list_item').filter({ hasText: shop })
    await expect(shop_row, '集計リストに店の行が出ない').toBeVisible({ timeout: 60000 })
    await shop_row.dblclick()

    const list_dialog = page.locator('.kyou-list-view-dialog')
    const record = list_dialog.locator('.kyou_in_list').filter({ hasText: item }).first()
    await expect(record, '一覧に記録が出ない').toBeVisible({ timeout: 30000 })
    await clickContextMenuItemOn(page, record, MENU.edit)

    const edit_fields = page.locator('.gkill-floating-dialog').last().locator('input')
    await expect(async () => {
      const values = await edit_fields.evaluateAll((inputs) => inputs.map((input) => (input as HTMLInputElement).value))
      const index = values.findIndex((value) => /^-?9999999$/.test(value))
      expect(index, `金額の欄が無い: ${JSON.stringify(values)}`).toBeGreaterThanOrEqual(0)
      await edit_fields.nth(index).fill(values[index].replaceAll('9', '8'))
    }).toPass({ timeout: 30000 })
    await clickDialogButton(page, SAVE_BUTTON)

    // 集計し直しは少し待ってから始まる。行の合計が変わる（＝行が作り直された）のを待ってから、一覧が開いたままかを見る
    const edited_amount = /8,?888,?888/
    await expect(shop_row, '集計し直した行に、編集した金額が出ない').toContainText(edited_amount, { timeout: 30000 })
    await expect(list_dialog.locator('.kyou_in_list').filter({ hasText: item }).first(), '記録を保存すると、開いていた一覧が閉じた')
      .toContainText(edited_amount, { timeout: 10000 })
  })

  test('題名のメニューを開いている間は、題名の説明が出ない', async ({ page }) => {
    await openDashboard(page)
    const title_button = page.locator('.page_switch_title')
    const tooltip = page.locator('.v-tooltip > .v-overlay__content').filter({ hasText: '画面を切り替える' })
    await title_button.hover()
    await expect(tooltip, 'マウスを載せても題名の説明が出ない').toBeVisible({ timeout: 10000 })
    await title_button.click()
    await expect(page.locator('.v-menu .v-list-item').first(), '画面切替のメニューが開かない').toBeVisible({ timeout: 10000 })
    await expect(tooltip, 'メニューの上に題名の説明が重なっている').toBeHidden({ timeout: 10000 })
  })

  test('settings button opens application config dialog', async ({ page }) => {
    await openDashboard(page)

    // 設定ボタン（mdi-cog）をクリック。条件で包むと、ボタンが無いときに
    // 何も検証せずに成功してしまう
    const settingsBtn = page.locator('button:has(.mdi-cog)').first()
    await expect(settingsBtn, '設定ボタンが無い').toBeVisible({ timeout: 15000 })
    await settingsBtn.click()

    await expect(page.locator('.gkill-floating-dialog').last(), '設定ダイアログが開かない')
      .toBeVisible({ timeout: 30000 })
  })
})
