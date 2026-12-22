import { test, expect } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToRykv } from './crud-helpers'

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

test.describe('RYKV Page', () => {
  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
  })

  test('can navigate to RYKV page', async ({ page }) => {
    await navigateToRykv(page)
    await expect(page).toHaveURL(/rykv/)
  })

  test('RYKV page renders app container', async ({ page }) => {
    await navigateToRykv(page)
    const app = page.locator('#app')
    await expect(app).toBeVisible()
  })

  test('RYKV page has interactive elements', async ({ page }) => {
    await navigateToRykv(page)
    // RYKV is a record viewer; check for buttons or navigation elements
    const buttons = page.locator('button')
    const buttonsCount = await buttons.count()
    expect(buttonsCount).toBeGreaterThan(0)
  })

  test('RYKV page renders without JavaScript errors', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    await navigateToRykv(page)
    // Filter out known benign errors
    const criticalErrors = errors.filter(e =>
      !e.includes('ResizeObserver') &&
      !e.includes('devtools') &&
      !e.includes('[hmr]') &&
      !e.includes('Failed to fetch') &&
      !e.includes('Unexpected end of JSON input')
    )
    expect(criticalErrors.length).toBe(0)
  })

  test('RYKV page app content is substantial', async ({ page }) => {
    await navigateToRykv(page)
    const textContent = await page.locator('#app').textContent()
    expect(textContent!.length).toBeGreaterThan(0)
  })

  test('RYKV page responds to mobile viewport', async ({ page }) => {
    await navigateToRykv(page)
    const app = page.locator('#app')
    const list = page.locator('.kyou_list_view').first()
    const list_width = async () => Math.round((await list.boundingBox())?.width ?? 0)
    // 画面に収まるなら、画像だけの一覧（2列）と同じ 408px。余白を引くと、ここで細くなる
    await page.setViewportSize({ width: 412, height: 812 })
    await expect.poll(list_width, '412px の画面で一覧が画像の一覧と揃わない').toBe(408)
    // 収まらない画面では、画面の幅ちょうど（はみ出すと本文の右端が切れる）
    await page.setViewportSize({ width: 375, height: 812 })
    await expect.poll(list_width, '375px の画面で一覧が画面の幅に合わない').toBe(375)
    // 上のバーの題名。隣の空白と幅を半分ずつ分け合うと、右に空きがあっても「ライフログビ」で切れる
    const title = page.locator('.app_bar .v-toolbar-title__placeholder')
    await expect(title).toHaveText('ライフログビュー')
    const title_cut_width = () => title.evaluate((el) => el.scrollWidth - el.clientWidth)
    for (const width of [360, 412, 600]) {
      await page.setViewportSize({ width, height: 812 })
      await expect.poll(title_cut_width, `${width}px の画面で題名が切れる`).toBe(0)
    }
    await expect(app).toBeVisible()
    await page.setViewportSize({ width: 1280, height: 720 })
  })

  test('RYKV page navigation does not lose URL', async ({ page }) => {
    await navigateToRykv(page)
    await expect(page).toHaveURL(/rykv/)
    // Reload and verify URL is maintained
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
    await expect(page).toHaveURL(/rykv/)
  })
})
