import { test, expect } from '@playwright/test'
import { checkGkillServer } from './check-server'

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

test.describe('Set New Password Page', () => {
  // 送ったあとの動きは set-new-password-view.test.ts が見る。サーバはこの API をログインと同じ回数制限に
  // 数えるので、ここから送ると、並んで走るログインのテストまで断られる
  test('リンクの利用者が入っていて、確認用が違うと、送らずに理由を出す', async ({ page }) => {
    const sent: string[] = []
    page.on('request', (request) => sent.push(request.url()))
    await page.goto('/set_new_password?user_id=testuser&reset_token=dummy_token', { waitUntil: 'domcontentloaded' })

    const user_id = page.getByRole('textbox', { name: 'ユーザID' })
    await expect(user_id, 'リンクの利用者が入っていない').toHaveValue('testuser', { timeout: 30000 })
    await expect(user_id, 'ほかの利用者に書き換えられる').not.toBeEditable()

    await page.locator('input[name="new-password"]').fill('testuser-password')
    await page.locator('input[name="retype-password"]').fill('testuser-passwarf')
    await page.locator('button.login_button').click()

    await expect(page.locator('.v-alert[role="alert"]').first(), '違っていることを知らせていない')
      .toContainText('一致しません', { timeout: 15000 })
    await expect(page).toHaveURL(/set_new_password/)
    expect(sent.filter((url) => url.includes('/api/set_new_password')), '違うのに送っている').toEqual([])
  })
})
