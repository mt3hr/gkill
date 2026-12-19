import { test, expect } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv, navigateToMi, navigateToPlaying,
  makeUniqueLabel, expectPageToContainText, findKyouByText, clickContextMenuItem, searchByKeyword,
} from './crud-helpers'

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

test.describe('View/Browse Flows', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  test('view kyou history via context menu', async ({ page }) => {
    // Create a record, then edit it to create history
    const label = makeUniqueLabel('history_test')
    await submitKftlText(page, label)
    await navigateToRykv(page)

    // 行やメニューが見つからなければ失敗させる。
    // 条件で包んでいたころは、見つからないと何も検証せずに成功していた
    const record = findKyouByText(page, label).first()
    await expect(record, '作った記録の行が一覧に出ない').toBeVisible({ timeout: 30000 })
    await record.click({ button: 'right', force: true })

    // Look for history menu item
    await clickContextMenuItem(page, /履歴|histor/i)
    await expect(page.locator('.gkill-floating-dialog').last(), '履歴ダイアログが開かない')
      .toBeVisible({ timeout: 30000 })
  })

  test('rykv page shows mixed data types after creation', async ({ page }) => {
    // 2件に共通の一意な語で絞ってから見る。一覧は仮想スクロールなので、並列に走る他のテストの記録に
    // 押し出されると、先に作った記録が描画範囲から外れる（フルランでときどき失敗していた原因）
    const token = makeUniqueLabel('mixed')
    const kmemoLabel = `${token}_kmemo`
    const miLabel = `${token}_mi`

    // Create kmemo and mi
    await submitKftlText(page, kmemoLabel)
    await submitKftlText(page, `ーみ\n${miLabel}`)

    // Navigate to rykv and verify both appear
    await navigateToRykv(page)
    await searchByKeyword(page, token)
    await expectPageToContainText(page, kmemoLabel)
    await expectPageToContainText(page, miLabel)
  })

  test('mi board shows task records', async ({ page }) => {
    await navigateToMi(page)
    // Mi page should show task records created by other tests
    const app = page.locator('#app')
    const content = await app.textContent()
    // Check that the Mi page has rendered and contains task-related content
    expect(content!.length).toBeGreaterThan(0)
    const hasTaskContent = content!.includes('Inbox') || content!.includes('アイテム') || content!.includes('タスク')
    expect(hasTaskContent).toBe(true)
  })

  test('playing page shows timeis records', async ({ page }) => {
    const label = makeUniqueLabel('playing_view')
    await submitKftlText(page, `ーた\n${label}`)
    // expectPageToContainText がリトライしながら待つので、固定sleepは要らない

    await navigateToPlaying(page)
    await expectPageToContainText(page, label)
  })
})
