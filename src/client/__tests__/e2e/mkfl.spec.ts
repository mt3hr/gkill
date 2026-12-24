import { test, expect } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickFabButton, makeUniqueLabel, navigateToRykv, submitKftlText } from './crud-helpers'

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

test.describe('MKFL Page', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    await loginAsAdmin(page)
  })

  test('このページで打刻を始めると、下の実行中の一覧に出る', async ({ page }) => {
    test.setTimeout(120000)
    const label = makeUniqueLabel('mkfl_start')
    await page.goto('/mkfl', { waitUntil: 'domcontentloaded' })
    const textarea = page.locator('textarea.kftl_text_area')
    await expect(textarea, '本文の欄が出ない').toBeVisible({ timeout: 30000 })
    const save_button = page.locator('button').filter({ hasText: /^\s*保存\s*$/ }).first()
    await expect(save_button).toBeEnabled({ timeout: 30000 })

    await textarea.fill(`ーた\n${label}`)
    await save_button.click()

    await expect(textarea, '保存しても本文が残っている').toHaveValue('', { timeout: 30000 })
    await expect(page.locator('.kyou_list_view').getByText(label).first(), '始めた打刻が実行中の一覧に出ない')
      .toBeVisible({ timeout: 30000 })
  })
})

// 打刻メモ帳ダイアログの中で打刻を終了しても、打刻メモ帳ダイアログは閉じない。
// 以前は終了ダイアログが閉じる途中に実行中の一覧の再取得で unmount され、その巻き戻しの
// popstate が vue-router に漏れていた。一覧の読み込み中オーバーレイ（Vuetify の closeOnBack）が
// その遷移を中止し、vue-router が取り消しの go(-1) を出して打刻メモ帳ごと閉じていた
// （use-dialog-history-stack.ts の A 節。単体は dialog-history-own-traversal-hidden.test.ts）
test.describe('MKFL Dialog', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  test('ending a running timeis from the MKFL dialog keeps the dialog open', async ({ page }) => {
    const label = makeUniqueLabel('mkfl_dialog_end')
    await submitKftlText(page, `ーた\n${label}`)
    await navigateToRykv(page)
    await clickFabButton(page)
    await page.locator('.v-menu.v-overlay--active .v-list-item').filter({ hasText: '打刻メモ帳' }).first().click()

    const mkfl = page.locator('.gkill-floating-dialog').filter({ has: page.locator('textarea.kftl_text_area') })
    await expect(mkfl, '打刻メモ帳ダイアログが開かない').toHaveCount(1, { timeout: 30000 })
    await expect(mkfl.getByText(label), '実行中の一覧に打刻が出ない').toBeVisible({ timeout: 30000 })

    await mkfl.locator('.v-card').filter({ hasText: label }).last()
      .locator('button').filter({ hasText: '終了' }).first().click()
    const end_dialog = page.locator('.gkill-floating-dialog').filter({ hasNot: page.locator('textarea.kftl_text_area') })
    await expect(end_dialog, '終了ダイアログが開かない').toHaveCount(1, { timeout: 15000 })
    await end_dialog.locator('.gkill-dialog-actions button').filter({ hasText: '終了' }).first().click()

    // 終了ダイアログが閉じ、一覧の再取得が終わって打刻が消えるまで待つ（漏れた go(-1) はこの間に発火していた）
    await expect(end_dialog, '終了ダイアログが閉じない').toHaveCount(0, { timeout: 15000 })
    await expect(mkfl.getByText(label), '終了した打刻が実行中の一覧に残っている').toHaveCount(0, { timeout: 30000 })
    await expect(mkfl, '打刻を終了したら打刻メモ帳ダイアログまで閉じた').toHaveCount(1)
    // 後ろの一覧の行も、再読込しなくても「実行中」でなくなる
    const row = page.locator('.v-main .kyou_view_root').filter({ hasText: label }).first()
    await expect(row, '打刻メモ帳で終了しても、一覧の行が「実行中」のまま').not.toContainText('実行中', { timeout: 30000 })
    // 履歴にも打刻メモ帳の1件だけが残っている（ブラウザバックで打刻メモ帳が閉じられる）
    expect(await page.evaluate(() => (history.state as Record<string, unknown> | null)?.__gkillDlgDepth)).toBe(1)
  })
})
