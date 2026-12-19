import { test, expect } from '@playwright/test'
import http from 'node:http'

/**
 * 配布サンプルデータ (resources/gkill_sample_data) の起動スモーク。
 *
 * run-e2e.mjs がサンプルデータのコピーを home にした gkill_server を別ポートで起動し、
 * URL を GKILL_E2E_SAMPLE_URL で渡してくる。このspecは Vite を経由せず、
 * サンプルサーバの embed 配信フロントエンドを直接開く
 * （= 利用者が LAUNCH_GKILL_SAMPLE_DATA.bat で体験するのと同じ経路）。
 *
 * 開いただけで（入力なしで）ログインされ、rykv に記録が出ることまでを1本で確認する。
 * サンプルの gkill_sample_data にはパスワードなしのフラグが付いていて、同じ PC（127.0.0.1）から
 * 開いたログイン画面は自動でログインする（ADR-0715）。フラグが外れると、bat で開いたブラウザが
 * ログイン画面で止まり、ID とパスワードを口で伝えることになる。フラグそのものは
 * gkill_sample_data_test.go（Go）も見ている。ここは配布物と同じ経路で本当に入れるかを見る。
 */

const sampleUrl = process.env.GKILL_E2E_SAMPLE_URL ?? ''

// 自前のログインを検証するので setup の storageState は使わない
test.use({ storageState: { cookies: [], origins: [] } })

/** サンプルサーバに到達できるか (check-server.ts の checkGkillServer と同じ手順) */
function checkSampleServer(): Promise<boolean> {
  return new Promise((resolve) => {
    const url = new URL(sampleUrl)
    const req = http.request(
      { hostname: url.hostname, port: Number(url.port), path: '/', method: 'GET', timeout: 10000 },
      () => resolve(true),
    )
    req.on('error', () => resolve(false))
    req.on('timeout', () => { req.destroy(); resolve(false) })
    req.end()
  })
}

test.beforeAll(async () => {
  const alive = sampleUrl !== '' && await checkSampleServer()
  test.skip(!alive, 'sample-data gkill server is not running (npm run test_client_e2e 経由で実行すること)')
})

test('サンプルデータは開いただけでログインされ、rykv に記録が表示される', async ({ page }) => {
  test.setTimeout(120000)

  // 何も入力しない。自動ログインが通ると router.replace("/" + default_page) でログイン画面（/）を離れる
  const autoLoginResponse = page.waitForResponse((res) => res.url().endsWith('/api/local_auto_login'), { timeout: 30000 })
  await page.goto(`${sampleUrl}/`, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  const autoLoginBody = await (await autoLoginResponse).json() as { session_id?: string, user_id?: string }
  expect(autoLoginBody.user_id, '自動ログインの対象が gkill_sample_data でない（フラグが外れているか、対象が1人でない）')
    .toBe('gkill_sample_data')
  await page.waitForURL((url) => url.pathname !== '/', { timeout: 60000 })
  // サンプルは記録ビューから始まる（ADR-0423。紹介した相手が最初に見る画面）
  await expect(page).toHaveURL(/\/simple_record_view/)

  // rykv でサンプルデータの記録が実際に一覧へ出ること
  await page.goto(`${sampleUrl}/rykv`, { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  await expect(page.locator('[data-gkill-view-ready="true"]').first(), '初期検索が完了しない')
    .toBeVisible({ timeout: 90000 })
  await expect(page.locator('.kyou_in_list').first(), 'サンプルデータの記録が一覧に出ない')
    .toBeVisible({ timeout: 30000 })
})
