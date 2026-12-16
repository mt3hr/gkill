import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { makeUniqueLabel, navigateToRykv, searchByKeyword, searchFromSidebar, submitKftlText } from './crud-helpers'

/**
 * 保存した検索条件のワードが効くこと。
 *
 * 入力した語は、保存した条件では keywords（入力した文字のまま）にだけ入っている。語へ分けるのを忘れると、
 * エラーも出ずに「ワードの条件なし」で検索される（共有では、見えていなかった記録まで公開される）。
 * 分け方そのものは find-kyou-query.test.ts と Go の client_find_query_json_test.go が同じ表で見ている。
 */

test.beforeAll(async () => {
  test.skip(!await checkGkillServer(), 'gkill server is not running')
})

// Service Worker が設定の応答を持っていると、下の差し替えを通らない
test.use({ serviceWorkers: 'block' })

/** この画面が読む設定だけを差し替える。保存すると、並んで走るほかの spec の画面まで変わる。 */
async function overrideApplicationConfig(page: Page, overrides: Record<string, unknown>): Promise<void> {
  await page.route('**/api/get_application_config', async (route) => {
    const response = await route.fetch()
    const body = await response.json() as { application_config: Record<string, unknown> }
    Object.assign(body.application_config, overrides)
    await route.fulfill({ response, json: body })
  })
}

test.describe('保存した検索条件のワード', () => {
  test.beforeEach(async ({ page }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
  })

  test('ダッシュボード: 設定したワードで、タスクと集計の両方を絞る', async ({ page }) => {
    const saved_query = { keywords: '散歩 -雨', words: [], not_words: [], words_and: true }
    await overrideApplicationConfig(page, {
      dashboard_json_data: {
        dashboard_mi_find_kyou_query: saved_query,
        dashboard_dnote_find_kyou_query: saved_query,
      },
    })
    const sent: { for_mi: boolean, words: unknown, not_words: unknown, words_and: unknown }[] = []
    page.on('request', (request) => {
      if (request.url().includes('/api/get_kyous')) {
        sent.push((JSON.parse(request.postData() ?? '{}') as { query: typeof sent[number] }).query)
      }
    })

    await page.goto('/dashboard', { waitUntil: 'domcontentloaded' })
    for (const { name, for_mi } of [{ name: 'タスク', for_mi: true }, { name: '集計', for_mi: false }]) {
      await expect.poll(() => sent.find((query) => query.for_mi === for_mi), {
        message: `${name}の検索が送られない、または条件のワードが入っていない`, timeout: 60000,
      }).toMatchObject({ words: ['散歩'], not_words: ['雨'], words_and: true })
    }
  })

  test('共有: ワードで絞った一覧を共有すると、共有ページも同じ範囲だけになる', async ({ page, browser }) => {
    const shared = makeUniqueLabel('E2Eshared')
    const secret = makeUniqueLabel('E2Esecret')
    await submitKftlText(page, shared)
    await submitKftlText(page, secret)

    await overrideApplicationConfig(page, { is_show_share_footer: true })
    await navigateToRykv(page)
    await searchByKeyword(page, shared)
    expect((await searchFromSidebar(page)).kyous, 'ワードで絞った一覧が1件でない').toHaveLength(1)

    const added = page.waitForRequest((request) => request.url().includes('/api/add_share_kyou_list_info'))
    await page.locator('.rykv_query_editor_sidebar button').filter({ hasText: /^\s*共有\s*$/ }).click()
    const dialog = page.locator('.gkill-floating-dialog').last()
    await dialog.locator('.share_screen_button').click()
    await dialog.getByLabel('タイトル').fill('E2E の共有')
    await dialog.locator('button').filter({ hasText: /^\s*OK\s*$/ }).click()
    const share_id = (JSON.parse((await added).postData() ?? '{}') as {
      share_kyou_list_info: { share_id: string }
    }).share_kyou_list_info.share_id

    // 共有された側。ログインしていない別のブラウザとして開く
    const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } })
    try {
      const visitor_page = await visitor.newPage()
      const got = visitor_page.waitForResponse((response) => response.url().includes('/api/get_shared_kyous'))
      await visitor_page.goto(`/shared_page?share_id=${share_id}`, { waitUntil: 'domcontentloaded' })
      const body = await (await got).text()
      expect(body, '共有した記録が共有ページに無い').toContain(shared)
      expect(body, 'ワードで絞って共有したのに、ほかの記録まで公開されている').not.toContain(secret)
      await expect(visitor_page.getByText(shared).first(), '共有した記録が画面に出ない').toBeVisible({ timeout: 60000 })
    } finally {
      await visitor.close()
    }
  })
})
