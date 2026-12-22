/**
 * 共有の入口（/share-target）は、ほかのサイトのフォームからも送れる。
 *
 * Service Worker は自分のサイトへのページ遷移を受けるので、ほかのサイトのページがフォームで
 * /share-target へ POST すると、ログイン中の利用者のセッションで記録を足せてしまっていた。
 * OS の共有シートからの遷移と見分ける方法は無い（どちらも送り元の無いページ遷移になりうる）ので、
 * ページ遷移で届いた共有は保存せず、画面で確認してから保存する。
 */

import { test, expect, type Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { makeUniqueLabel } from './crud-helpers'

let serverAlive = false
test.beforeAll(async () => {
  serverAlive = await checkGkillServer()
  test.skip(!serverAlive, 'gkill server is not running')
})

/** 本文に label を含む記録の件数を、ログイン中のセッションで API から数える。 */
async function countKyousContaining(page: Page, label: string): Promise<number> {
  const cookies = await page.context().cookies()
  const sessionID = cookies.find((cookie) => cookie.name === 'gkill_session_id')?.value ?? ''
  const response = await page.request.post('/api/get_kyous', {
    data: { session_id: sessionID, locale_name: 'ja', query: { words: [label] } },
  })
  const json = await response.json() as { kyous: unknown[] | null, errors: unknown[] | null }
  expect(json.errors ?? [], 'get_kyous がエラーを返した').toEqual([])
  return (json.kyous ?? []).length
}

test('ほかのサイトのフォームから共有の入口へ送っても、確認するまで保存しない', async ({ page }) => {
  test.skip(!serverAlive, 'gkill server is not running')
  test.setTimeout(120000)

  // Service Worker が動いている状態にする（共有の入口は Service Worker が受ける）
  await page.goto('/saihate', { waitUntil: 'domcontentloaded' })
  await page.evaluate(async () => { await navigator.serviceWorker.ready })
  await page.reload({ waitUntil: 'domcontentloaded' })
  expect(await page.evaluate(() => navigator.serviceWorker.controller !== null), 'Service Worker がページを制御していない').toBe(true)

  const label = makeUniqueLabel('cross-site-share')
  const origin = new URL(page.url()).origin
  // 同じサーバでも localhost と 127.0.0.1 は別のサイト。ほかのサイトのページを用意する
  const otherSite = origin.replace('127.0.0.1', 'localhost') + '/__other_site__'
  expect(otherSite, 'ほかのサイトの URL が作れない').not.toBe(origin + '/__other_site__')
  await page.route(otherSite, (route) => route.fulfill({
    contentType: 'text/html',
    body: `<!doctype html><form id="f" method="post" enctype="multipart/form-data" action="${origin}/share-target">`
      + `<input name="title" value=""><input name="text" value="${label}"><input name="url" value="">`
      + `<input name="gkill_force" value="1"></form>`,
  }))
  await page.goto(otherSite)
  await Promise.all([
    page.waitForURL(/\/saihate/, { timeout: 30000 }),
    page.evaluate(() => (document.getElementById('f') as HTMLFormElement).submit()),
  ])

  // 保存する前に確認を出す
  const dialog = page.locator('.confirm_save_shared_data_dialog')
  await expect(dialog, '共有の保存の確認が出ない').toBeVisible({ timeout: 30000 })
  await expect(dialog).toContainText(label)
  expect(await countKyousContaining(page, label), '確認する前に保存された').toBe(0)

  // 確認して保存すれば保存される
  await dialog.locator('.confirm_save_shared_data_dialog__save').click()
  await expect.poll(() => countKyousContaining(page, label), { timeout: 30000 }).toBe(1)
})
