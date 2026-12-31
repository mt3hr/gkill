import { test, expect } from '@playwright/test'
import type { FrameLocator, Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickSidebarSearchButton, makeUniqueLabel, navigateToRykv, searchByKeyword, submitKftlText } from './crud-helpers'

/**
 * プラグインの本文に付いた写真・動画（ADR-0328）。
 *
 * 本文は sandbox の iframe の中なので、写真の要求にログインの Cookie が付かない。外側の画面が取って中へ渡す。
 * iframe の実際の動き（postMessage・IntersectionObserver・Blob の表示）は jsdom では確かめられないので、ここで見る。
 *
 * E2E のホームにプラグインは置かないので、メモの検索結果をプラグインの記録に見せかけ、本文と添付の応答を差し替える。
 * サーバとプラグインの側は plugin_attachments_test.go が、実際に起動したプラグインで確かめている。
 */

const PLUGIN_REP = 'E2E Plugin & 1'

// 2x2 の PNG。naturalWidth で、中身が届いて描けたことを確かめる
const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAIAAAACCAYAAABytg0kAAAAEklEQVR4nGMwLv//H4QZYAwAWAoKadvvnyUAAAAASUVORK5CYII=', 'base64')

const CONTENT_HTML = `<!DOCTYPE html><html><head><meta charset="utf-8"></head><body>
<img data-gkill-attachment="a b.png" alt="写真A">
<img data-gkill-attachment="missing.png" alt="写真B">
<details><summary>開く</summary><img data-gkill-attachment="hidden.png" alt="写真C"></details>
<video data-gkill-attachment="clip.mp4" title="動画D" controls></video>
</body></html>`

// Service Worker が応答を持っていると、下の差し替えを通らない
test.use({ serviceWorkers: 'block' })

test.beforeAll(async () => {
  test.skip(!await checkGkillServer(), 'gkill server is not running')
  test.skip(!await checkGkillApiViaVite(), 'gkill API not reachable via Vite dev server')
})

/** 検索に出たメモをプラグインの記録に見せかける。頼まれた添付のキーを順に入れる配列を返す */
async function pretendPluginRecords(page: Page): Promise<string[]> {
  const requested_keys: string[] = []
  await page.route('**/api/get_kyous', async (route) => {
    const response = await route.fetch()
    const body = await response.json() as { kyous: Record<string, unknown>[] | null }
    for (const kyou of body.kyous ?? []) {
      Object.assign(kyou, { rep_name: PLUGIN_REP, data_type: 'e2e_plugin' })
    }
    await route.fulfill({ response, json: body })
  })
  await page.route('**/api/get_plugin_content_html', async (route) => {
    await route.fulfill({ json: { messages: [], errors: [], html: CONTENT_HTML } })
  })
  await page.route('**/plugin_attachments/**', async (route) => {
    const query = new URL(route.request().url()).searchParams
    const key = query.get('key') ?? ''
    requested_keys.push(key)
    const is_found = query.get('rep_name') === PLUGIN_REP && key !== 'missing.png'
    await route.fulfill(is_found ? { contentType: 'image/png', body: PNG } : { status: 404 })
  })
  return requested_keys
}

async function expectPhotoShown(frame: FrameLocator, alt: string, message: string): Promise<void> {
  await expect.poll(() => frame.locator(`img[alt="${alt}"]`).evaluate((image: HTMLImageElement) => image.naturalWidth), {
    message, timeout: 30000,
  }).toBe(2)
}

test('写真が一覧とダイアログの両方に出て、折りたたみの中と動画は開くまで読まない', async ({ page }) => {
  test.setTimeout(180000)
  await loginAsAdmin(page)
  const label = makeUniqueLabel('plugin_attachment')
  await submitKftlText(page, label)
  const requested_keys = await pretendPluginRecords(page)
  await navigateToRykv(page)
  await searchByKeyword(page, label)
  await clickSidebarSearchButton(page)

  const list_iframe = page.locator('.kyou_in_list iframe.plugin-content-iframe').first()
  await expect(list_iframe, '一覧にプラグインの本文が出ない').toBeVisible({ timeout: 30000 })
  expect(await list_iframe.getAttribute('sandbox'), '本文からログイン情報を読めるようになっている').not.toContain('allow-same-origin')
  await expectPhotoShown(list_iframe.contentFrame(), '写真A', '一覧に写真が出ない')

  await list_iframe.dispatchEvent('dblclick')
  const dialog_iframe = page.locator('.gkill-floating-dialog iframe.plugin-content-iframe').first()
  await expect(dialog_iframe, '詳細のダイアログに本文が出ない').toBeVisible({ timeout: 30000 })
  const frame = dialog_iframe.contentFrame()
  await expectPhotoShown(frame, '写真A', 'ダイアログに写真が出ない')
  await expect(frame.locator('.notice'), '取れなかった写真の代わりの文が出ない').toHaveText([/^写真B: .+/])

  expect(requested_keys, '開いていない折りたたみの中か、再生していない動画を読んでいる').not.toEqual(
    expect.arrayContaining([expect.stringMatching(/hidden|clip/)]))
  await frame.locator('summary').click()
  await expectPhotoShown(frame, '写真C', '折りたたみを開いても写真が出ない')

  // 中身は動画ではないので、読んだ後に代わりの文になる。ボタンを押すまで頼まないことと、描けなかったときの表示を見る
  await frame.getByRole('button', { name: '動画D' }).click()
  await expect(frame.locator('.notice').last(), '再生できない動画の代わりの文が出ない').toHaveText('動画D')
  expect(requested_keys).toContain('clip.mp4')
})
