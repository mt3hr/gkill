import { test, expect, type Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  clickContextMenuItemOn, clickFabButton, makeUniqueLabel, navigateToRykv, openApplicationConfigDialog, searchByKeyword,
  searchFromSidebar, submitKftlText, waitForKyouByText,
} from './crud-helpers'

/**
 * 高さの低い画面（ノートPCの拡大表示・スマホの横向き・キーボードを出したスマホ）でも、
 * ダイアログの一番下のボタンまで届くこと。
 *
 * html は overflow-y: hidden なので、画面からはみ出した部分はスクロールしても出てこない。
 * ダイアログは画面の高さに収め、入り切らない分は中でスクロールさせる（gkill-global.css の .gkill-floating-dialog）。
 */
const LOW_VIEWPORT = { width: 1280, height: 420 }

test.beforeEach(async ({ page }) => {
  test.skip(!(await checkGkillServer()), 'gkill server is not running')
  test.skip(!(await checkGkillApiViaVite()), 'gkill API not reachable via Vite dev server')
  test.setTimeout(120000)
  await page.setViewportSize(LOW_VIEWPORT)
})

/** いちばん手前のダイアログの上下が画面の中にある */
async function expectDialogInsideViewport(page: Page): Promise<void> {
  const dialog = page.locator('.gkill-floating-dialog').last()
  await expect(dialog).toBeVisible({ timeout: 30000 })
  await expect(async () => {
    const box = await dialog.boundingBox()
    expect(box, 'ダイアログの位置が取れない').not.toBeNull()
    expect(box!.y, '上にはみ出している').toBeGreaterThanOrEqual(0)
    expect(box!.y + box!.height, '下にはみ出している').toBeLessThanOrEqual(LOW_VIEWPORT.height)
    expect(box!.height, 'ダイアログの高さが0').toBeGreaterThan(0)
  }).toPass({ timeout: 15000 })
}

test('設定画面の「適用」が画面の中にある', async ({ page }) => {
  await loginAsAdmin(page)
  const dialog = await openApplicationConfigDialog(page)
  await expectDialogInsideViewport(page)
  await expect(dialog.locator('button').filter({ hasText: /^\s*適用\s*$/ }).first()).toBeInViewport({ ratio: 1 })
})

test('タスクの追加画面が画面に収まり、「保存」が見える', async ({ page }) => {
  await loginAsAdmin(page)
  await navigateToRykv(page)
  await clickFabButton(page)
  await page.locator('.v-menu.v-overlay--active .v-list-item').filter({ hasText: /^\s*タスク\s*$/ }).first().click()
  await expectDialogInsideViewport(page)
  await expect(page.locator('.gkill-floating-dialog').last().locator('button').filter({ hasText: /^\s*保存\s*$/ }).first())
    .toBeInViewport({ ratio: 1 })
})

test('「タスクにする」の下に出る元の記録が、高さ0にならない', async ({ page }) => {
  await loginAsAdmin(page)
  const label = makeUniqueLabel('low_height')
  await submitKftlText(page, label)
  await navigateToRykv(page)
  // 低い画面では数行しか描かれないので、キーワードで絞ってから探す
  await searchByKeyword(page, label)
  await searchFromSidebar(page)
  await waitForKyouByText(page, label)
  await clickContextMenuItemOn(page, page.locator('.kyou_view_root').filter({ hasText: label }).first(), 'タスクにする')
  const target = page.locator('.gkill-floating-dialog').last().locator('.kyou_view_root').filter({ hasText: label })
  await expect(target).toHaveCount(1, { timeout: 30000 })
  // 記録の欄は、開いた後にも高さが変わる（その時刻に実行中だった打刻が、読み込みの後から並ぶ。並行して動くほかのテストの打刻も出る）。
  // 欄全体のうち見えている割合では判定できないので、本文が全部見えるところまで送れることを、ずれたら送り直しながら確かめる
  const body = target.getByText(label).first()
  await expect(async () => {
    await body.scrollIntoViewIfNeeded({ timeout: 1000 })
    await expect(body).toBeInViewport({ ratio: 1, timeout: 1000 })
  }, '元の記録の本文が見えるところまで送れない').toPass({ timeout: 15000 })
})

test('最初のアカウントの登録画面を、一番下の「登録」までスクロールできる', async ({ page }) => {
  await page.goto('/regist_first_account', { waitUntil: 'domcontentloaded' })
  const submit = page.locator('button').filter({ hasText: /^\s*登録\s*$/ }).first()
  await expect(submit).toBeAttached({ timeout: 30000 })
  // scrollIntoView は overflow: hidden の要素も動かしてしまうので、利用者と同じくホイールで動かす
  await page.mouse.move(LOW_VIEWPORT.width / 2, LOW_VIEWPORT.height / 2)
  await expect(async () => {
    await page.mouse.wheel(0, 400)
    await expect(submit).toBeInViewport({ ratio: 1, timeout: 1000 })
  }).toPass({ timeout: 20000 })
})
