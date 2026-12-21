import { test, expect } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { makeUniqueLabel, navigateToMi, searchByKeyword, searchFromSidebar, submitKftlText } from './crud-helpers'

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

test.describe('Shared Mi Page', () => {
  test('shared mi page loads without crashing', async ({ page }) => {
    // Navigate without a share ID parameter; page should still load without crashing
    await page.goto('/shared_mi', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
  })

  test('shared mi page renders app container', async ({ page }) => {
    await page.goto('/shared_mi', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
    const app = page.locator('#app')
    await expect(app).toBeVisible()
  })

  test('shared mi page does not show fatal error', async ({ page }) => {
    await page.goto('/shared_mi', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
    // share_id を付けずに開いたので「共有情報が見つからない」が出る。
    // 以前は old-shared-mi-page.vue が `query.share_id!.toString()` で setup ごと失敗し、
    // **エラーも出ない真っ白な画面**になっていた（今回サーバ/クライアント側を修正済み）。
    // エラーは右上のフィード（gkill-message-feed-view.vue）が `.v-alert[role="alert"]` で出す。
    // `[role="alert"]` だけだと Vuetify が入力欄ごとに置く `v-input__details`（常に存在・不可視）を
    // 選ぶので、必ず `.v-alert` まで絞ること
    await expect(page, '共有ページへ移動しない').toHaveURL(/shared_page/, { timeout: 30000 })
    await expect(page.locator('.v-alert[role="alert"]').first(), '共有情報が無いのにエラーが出ない')
      .toBeVisible({ timeout: 30000 })
  })
})

test.describe('共有したタスク画面のカレンダー', () => {
  // Service Worker が設定の応答を持っていると、下の差し替えを通らない
  test.use({ serviceWorkers: 'block' })

  test('予定が1件も無い、ずっと先の日を押してもエラーを出さない', async ({ page, browser }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
    const label = makeUniqueLabel('E2EsharedMi')
    await submitKftlText(page, `ーみ\n${label}`)

    // 共有ボタンを出す設定。保存すると並んで走るほかの spec の画面まで変わるので、応答だけを差し替える
    await page.route('**/api/get_application_config', async (route) => {
      const response = await route.fetch()
      const body = await response.json() as { application_config: Record<string, unknown> }
      body.application_config.is_show_share_footer = true
      await route.fulfill({ response, json: body })
    })
    await navigateToMi(page)
    // 一覧は見えている行だけを描く。ほかの spec が作ったタスクが先に並んで描画範囲から外れないよう、1件に絞ってから共有する
    await searchByKeyword(page, label)
    await searchFromSidebar(page)
    const added = page.waitForRequest((request) => request.url().includes('/api/add_share_kyou_list_info'))
    await page.locator('.v-navigation-drawer button').filter({ hasText: /^\s*共有\s*$/ }).first().click()
    const dialog = page.locator('.gkill-floating-dialog').last()
    await dialog.locator('.share_screen_button').click()
    // 選ばないとライフログビューの共有になる
    await dialog.locator('.v-select').click()
    await page.locator('.v-select__content .v-list-item').filter({ hasText: /^\s*タスク\s*$/ }).click()
    await dialog.locator('button').filter({ hasText: /^\s*OK\s*$/ }).click()
    const share_id = (JSON.parse((await added).postData() ?? '{}') as {
      share_kyou_list_info: { share_id: string }
    }).share_kyou_list_info.share_id

    const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } })
    try {
      const visitor_page = await visitor.newPage()
      const page_errors: string[] = []
      visitor_page.on('pageerror', (error) => page_errors.push(error.message))
      await visitor_page.goto(`/shared_page?share_id=${share_id}`, { waitUntil: 'domcontentloaded' })
      await expect(visitor_page.getByText(label).first(), '共有したタスクが画面に出ない').toBeVisible({ timeout: 60000 })

      const calendar = visitor_page.locator('.kyou_count_calendar_counts').first()
      const date_label = calendar.locator('.calendar_date_button')
      const next_month = calendar.locator('button:has(.mdi-chevron-right)').first()
      const first_label = await date_label.textContent()
      for (let i = 0; i < 24; i++) {
        await next_month.click()
      }
      await expect(date_label, 'カレンダーの月が進んでいない').not.toHaveText(first_label ?? '')
      await calendar.locator('.v-calendar-weekly__day-label button').nth(10).click()

      // エラーは通知として後から出るので、出る時間を与えてから「出ていない」ことを見る
      const alert = visitor_page.locator('.v-alert[role="alert"]').first()
      await alert.waitFor({ state: 'visible', timeout: 3000 }).catch(() => { })
      await expect(alert, '未来の日を押しただけでエラーが出る').toBeHidden()
      expect(page_errors).toEqual([])
    } finally {
      await visitor.close()
    }
  })
})

test.describe('タスク時間のみの共有', () => {
  // Service Worker が設定の応答を持っていると、下の差し替えを通らない
  test.use({ serviceWorkers: 'block' })

  test('相手には「予定あり」と日時だけが見え、題名は応答にも入らない', async ({ page, browser }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
    const label = makeUniqueLabel('E2EtimeOnly')
    await submitKftlText(page, `ーみ\n${label}`)

    await page.route('**/api/get_application_config', async (route) => {
      const response = await route.fetch()
      const body = await response.json() as { application_config: Record<string, unknown> }
      body.application_config.is_show_share_footer = true
      await route.fulfill({ response, json: body })
    })
    await navigateToMi(page)
    await page.locator('.v-navigation-drawer button').filter({ hasText: /^\s*共有\s*$/ }).first().click()
    const dialog = page.locator('.gkill-floating-dialog').last()
    await dialog.locator('.share_screen_button').click()
    await dialog.locator('.v-select').click()
    await page.locator('.v-select__content .v-list-item').filter({ hasText: /^\s*タスク\s*$/ }).click()
    await expect(dialog.locator('.share_scope'), '期間の指定が無いことを知らせていない').toContainText('過去の記録もすべて')

    await dialog.getByLabel('タグを共有に含める').check()
    await dialog.getByLabel('タスク時間のみ共有に含める').check()
    await expect(dialog.getByLabel('タグを共有に含める'), 'ほかの項目を選べるまま').toBeDisabled()
    await expect(dialog.getByLabel('タグを共有に含める')).not.toBeChecked()
    await expect(dialog.locator('.share_scope')).toContainText('予定あり')

    const added = page.waitForResponse((response) => response.url().includes('/api/add_share_kyou_list_info'))
    await dialog.locator('button').filter({ hasText: /^\s*OK\s*$/ }).click()
    const added_body = await (await added).json() as {
      share_kyou_list_info: { share_id: string }
      messages: Array<{ message: string }>
    }
    expect(added_body.messages.map((message) => message.message).join(), '成功したのに失敗の文が出る').not.toContain('失敗')
    // できたリンクは、いま開いているサーバのポートが付いた形になる
    await expect(page.getByLabel('LAN内').last()).toHaveValue(/^https?:\/\/[^/]+:\d+\/shared_page\?share_id=/)

    const visitor = await browser.newContext({ storageState: { cookies: [], origins: [] } })
    try {
      const visitor_page = await visitor.newPage()
      const shared = visitor_page.waitForResponse((response) => response.url().includes('/api/get_shared_kyous'))
      await visitor_page.goto(`/shared_page?share_id=${added_body.share_kyou_list_info.share_id}`, { waitUntil: 'domcontentloaded' })
      expect(await (await shared).text(), '題名が応答に入っている').not.toContain(label)
      await expect(visitor_page.getByText('予定あり').first()).toBeVisible({ timeout: 60000 })
    } finally {
      await visitor.close()
    }
  })
})
