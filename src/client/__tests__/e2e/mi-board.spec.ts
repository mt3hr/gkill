import { test, expect } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToMi } from './crud-helpers'

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

test.describe('Mi Board', () => {
  test.beforeEach(async ({ page }) => {
    await loginAsAdmin(page)
  })

  test('Mi page renders without JavaScript errors', async ({ page }) => {
    const errors: string[] = []
    page.on('pageerror', (err) => errors.push(err.message))
    await navigateToMi(page)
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

  test('Mi page responds to window resize', async ({ page }) => {
    await navigateToMi(page)
    const app = page.locator('#app')
    const list = page.locator('.kyou_list_view').first()
    const list_width = async () => Math.round((await list.boundingBox())?.width ?? 0)
    // 画面に収まるなら、画像だけの一覧（2列）と同じ 408px。余白を引くと、ここで細くなる
    await page.setViewportSize({ width: 412, height: 812 })
    await expect.poll(list_width, '412px の画面で一覧が画像の一覧と揃わない').toBe(408)
    // 収まらない画面では、画面の幅ちょうど（はみ出すと本文の右端が切れる）
    await page.setViewportSize({ width: 375, height: 812 })
    await expect.poll(list_width, '375px の画面で一覧が画面の幅に合わない').toBe(375)
    await expect(app).toBeVisible()
    // Restore
    await page.setViewportSize({ width: 1280, height: 720 })
  })

  /**
   * 列は「ボード名の見出し + KyouListView」でコンテンツ領域を分け合う。
   * KyouListView に渡す list_height は app_content_height から見出しのぶんを
   * 引いた値なので、見出しの実高さが定数（MI_BOARD_TITLE_HEIGHT = 44）と
   * ずれるとその差がそのまま列の下の空白になる。
   * 以前は 44px の見出しに対して 48 を差し引いており 4px の空白が出ていた。
   */
  test('ボードの列がコンテンツ領域をぴったり埋める', async ({ page }) => {
    await navigateToMi(page)

    const column = page.locator('.mi_view_table td > .v-card').first()
    await expect(column, 'ボードの列が出ない').toBeVisible({ timeout: 30000 })

    const title = column.locator('.mi_board_column_title').first()
    await expect(title, 'ボード名の見出しが出ない').toBeVisible({ timeout: 15000 })

    const measured = await column.evaluate((el) => {
      const app_bar = document.querySelector('.app_bar') as HTMLElement | null
      const heading = el.querySelector('.mi_board_column_title') as HTMLElement | null
      return {
        column_height: (el as HTMLElement).offsetHeight,
        title_height: heading ? heading.offsetHeight : -1,
        app_bar_height: app_bar ? app_bar.offsetHeight : -1,
        inner_height: window.innerHeight,
      }
    })

    expect(measured.title_height, '見出しの高さが MI_BOARD_TITLE_HEIGHT と違う').toBe(44)

    // app_content_height = window.innerHeight - アプリバー(50px)
    const content_height = measured.inner_height - measured.app_bar_height
    expect(
      Math.abs(measured.column_height - content_height),
      `列がコンテンツ領域を埋めていない (列=${measured.column_height}px, 領域=${content_height}px)`,
    ).toBeLessThanOrEqual(1)
  })
})
