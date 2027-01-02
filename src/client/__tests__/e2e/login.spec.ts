import { test, expect, type Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { E2E_USER, E2E_PASSWORD } from './e2e-credentials'
import { openLoginPage, submitLogin } from './helpers'

// This spec tests unauthenticated flows — clear storageState from setup project
test.use({ storageState: { cookies: [], origins: [] } })

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

test.describe('Login page', () => {
  // In the Vue router, '/' is the login page (not '/login')

  test('can load login page', async ({ page }) => {
    await page.goto('/', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })
    await expect(page).toHaveURL(/\/($|\?|register_first_account)/, { timeout: 15000 })
  })

  test('login page has input fields', async ({ page }) => {
    const inputs = await openLoginPage(page)
    await expect(inputs.first()).toBeVisible()
  })

  test('login with invalid credentials shows error', async ({ page }) => {
    await submitLogin(page, 'nonexistent_user', 'wrong_password')

    // ログイン失敗のエラーは画面右上のフィード（gkill-message-feed-view.vue）が role="alert" の v-alert で出す。
    // 「#app が見えている」だけの確認だと、何が起きても成功してしまう
    await expect(page.locator('.v-alert[role="alert"]').first(), 'ログイン失敗のエラーが出ない')
      .toBeVisible({ timeout: 30000 })
    // 失敗したのだからログイン画面から動いていないこと
    await expect(page).toHaveURL(/\/(\?.*)?$/)
  })

  test('successful login redirects away from login', async ({ page }) => {
    await submitLogin(page, E2E_USER, E2E_PASSWORD)

    // 成功するとデフォルトページ（/kftl など）へ置き換わる
    await expect(page, 'ログインしても画面が変わらない')
      .not.toHaveURL(/\/(\?.*)?$/, { timeout: 30000 })
  })

  test('session persists across page reload after login', async ({ page }) => {
    await submitLogin(page, E2E_USER, E2E_PASSWORD)
    await expect(page).not.toHaveURL(/\/(\?.*)?$/, { timeout: 30000 })

    const after_login_url = new URL(page.url()).pathname
    await page.reload({ waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })

    // 再読込でログイン画面へ戻されないこと（= セッションが残っている）
    await expect(page, '再読込でログイン画面へ戻された')
      .toHaveURL(new RegExp(`${after_login_url.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')}`), { timeout: 30000 })
  })

  test('ログイン済みで / を開き直すと、ログイン画面は一度も見えず、アプリバーには gkill と出る', async ({ page }) => {
    await submitLogin(page, E2E_USER, E2E_PASSWORD)
    await expect(page).not.toHaveURL(/\/(\?.*)?$/, { timeout: 30000 })

    // 描画のたびに、ログイン画面の入力欄が見えているか・プログレスが出ているか・アプリバーの文字を記録する
    await page.addInitScript(() => {
      const seen = { login: false, progress: false, app_bar_texts: [] as Array<string> }
      Object.assign(window, { __seen_on_startup: seen })
      const watch = () => {
        const is_visible = (selector: string) => document.querySelector(selector)?.checkVisibility() ?? false
        seen.login ||= is_visible('#username')
        seen.progress ||= location.pathname === '/' && is_visible('.v-overlay .v-progress-circular')
        const app_bar = document.querySelector('.app_bar')
        const app_bar_text = app_bar?.textContent?.trim() ?? ''
        if (location.pathname === '/' && app_bar && !seen.app_bar_texts.includes(app_bar_text)) {
          seen.app_bar_texts.push(app_bar_text)
        }
        requestAnimationFrame(watch)
      }
      requestAnimationFrame(watch)
    })
    await page.goto('/', { waitUntil: 'domcontentloaded' })
    await expect(page, '起動時の画面へ移らない').not.toHaveURL(/\/(\?.*)?$/, { timeout: 30000 })

    const seen = await page.evaluate(() => (window as unknown as { __seen_on_startup: { login: boolean, progress: boolean, app_bar_texts: Array<string> } }).__seen_on_startup)
    expect(seen.login, 'ログイン済みなのにログイン画面が見えた').toBe(false)
    expect(seen.progress, '移るまでの間にプログレスが出ていない').toBe(true)
    expect(seen.app_bar_texts, 'ログイン済みか確かめる間のアプリバーが gkill ではない').toEqual(['gkill'])
  })

  test('navigating to authenticated route without session redirects to login', async ({ page }) => {
    // Clear cookies/storage to ensure no session
    await page.context().clearCookies()
    await page.goto('/kftl', { waitUntil: 'domcontentloaded' })
    await page.waitForSelector('#app', { timeout: 15000 })

    // セッションが無ければログイン画面へ送られる
    await expect(page, 'セッション無しでも認証必要ページに留まっている')
      .toHaveURL(/\/(\?.*)?$/, { timeout: 30000 })
  })

  test('ログイン・初回登録・パスワード設定の題名は、さいはてと同じ位置から始まる', async ({ page, browser }) => {
    const title_left = async (target: Page) => {
      const title = target.locator('.app_bar .v-toolbar-title')
      await expect(title, 'アプリバーの題名が出ない').toBeVisible({ timeout: 30000 })
      return title.evaluate((element) => element.getBoundingClientRect().left)
    }

    // さいはてはログインが要る。ログインの回数には制限があるので、auth.setup.ts が保存したセッションで開く
    const logged_in_context = await browser.newContext({ storageState: test.info().project.use.storageState })
    const saihate_page = await logged_in_context.newPage()
    await saihate_page.goto('/saihate', { waitUntil: 'domcontentloaded' })
    const saihate_left = await title_left(saihate_page)
    await expect(saihate_page, 'さいはてを開けていない').toHaveURL(/\/saihate/)
    await logged_in_context.close()

    await openLoginPage(page)
    expect(await title_left(page), 'ログイン画面の題名の位置が違う').toBe(saihate_left)
    await page.goto('/register_first_account', { waitUntil: 'domcontentloaded' })
    expect(await title_left(page), '初回登録の題名の位置が違う').toBe(saihate_left)
    await page.goto('/set_new_password', { waitUntil: 'domcontentloaded' })
    expect(await title_left(page), 'パスワード設定の題名の位置が違う').toBe(saihate_left)
  })

  test('login page user input field accepts Japanese characters', async ({ page }) => {
    const inputs = await openLoginPage(page)
    await inputs.nth(0).fill('テストユーザー')
    await expect(inputs.nth(0)).toHaveValue('テストユーザー')
  })

  test('password field masks input', async ({ page }) => {
    const inputs = await openLoginPage(page)
    await expect(inputs.nth(1)).toHaveAttribute('type', 'password')
  })
})
