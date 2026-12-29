import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv, makeUniqueLabel, openKyouDetailPane, searchByKeyword, clickSidebarSearchButton,
  uploadFileRecord,
} from './crud-helpers'

/**
 * 記録の中のリンクを押したときに、新しいタブがちょうど1つ開くこと。
 *
 * 記録の親はクリックに preventDefault() を呼ぶ。ファイル名とブックマークの URL は自分で window.open も呼ぶので、
 * 親が呼ばなくなると同じリンクが2つ開く。逆に、ブラウザに任せるリンクで親が呼ぶと1つも開かない（ADR-0431）。
 */

const EXTERNAL_ORIGIN = 'https://example.com'

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

test.beforeEach(async ({ page }) => {
  test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
  test.setTimeout(180000)
  // 外へは通信しない
  await page.context().route(`${EXTERNAL_ORIGIN}/**`, (route) => route.fulfill({ contentType: 'text/html', body: '<title>external</title>' }))
  await loginAsAdmin(page)
})

async function openInRykv(page: Page, label: string): Promise<Locator> {
  await navigateToRykv(page)
  await searchByKeyword(page, label)
  await clickSidebarSearchButton(page)
  const row = page.locator('.kyou_in_list').filter({ hasText: label }).first()
  await expect(row, '記録の行が出ない').toBeVisible({ timeout: 30000 })
  return row
}

/** これから開くタブを数える */
function collectOpenedPages(page: Page): Array<Page> {
  const opened: Array<Page> = []
  page.context().on('page', (new_page) => opened.push(new_page))
  return opened
}

/** タブが count 個だけ開いていること。余分なタブは同じクリックの中で開くので、開いたタブが読み終わってから数え直す */
async function expectOpenedCount(opened: Array<Page>, count: number, message: string): Promise<void> {
  await expect.poll(() => opened.length, { message, timeout: 15000 }).toBe(count)
  await opened[count - 1].waitForLoadState('load')
  expect(opened.length, `${message}（余分なタブが開いた）`).toBe(count)
}

test.describe('記録の中のリンク', () => {
  test('Markdown の外部リンクは、詳細では1回のクリックで、一覧の行では Enter で開く', async ({ page }) => {
    const label = makeUniqueLabel('md_link')
    await uploadFileRecord(page, `${label}.md`, `[external](${EXTERNAL_ORIGIN}/page)\n\n[other](other.md)\n`)
    const row = await openInRykv(page, label)
    const pane = await openKyouDetailPane(page, row.locator('.kyou_rep_name').first())
    const link = pane.locator('.idf_markdown_content a', { hasText: 'external' })
    await expect(link, '詳細に Markdown のリンクが出ない').toBeVisible({ timeout: 30000 })
    const opened = collectOpenedPages(page)

    // 行の本文はマウスの操作を受けない（idf-kyou-view.vue の pointer-events: none）ので、リンクの上を押しても行を選ぶだけ。
    // 開かないことは、このあと開いた数の合計で確かめる
    const row_link = row.locator('.idf_markdown_content a', { hasText: 'external' })
    await row_link.click({ force: true })

    await link.click()
    await expectOpenedCount(opened, 1, '詳細の外部リンク')
    expect(opened[0].url()).toBe(`${EXTERNAL_ORIGIN}/page`)

    await link.dblclick()
    await expectOpenedCount(opened, 2, '詳細の外部リンクのダブルクリック')
    await expect(page.locator('.kyou_dialog'), 'リンクのダブルクリックで記録のダイアログが開いた').toHaveCount(0)

    await link.click({ modifiers: ['Control'] })
    await expectOpenedCount(opened, 3, '詳細の外部リンクの Ctrl＋クリック')

    await row_link.press('Enter')
    await expectOpenedCount(opened, 4, '行の外部リンクの Enter')

    // 同じ場所の Markdown ファイルへのリンクも、Ctrl＋クリックはブラウザに任せる（ADR-0432）
    await pane.locator('.idf_markdown_content a', { hasText: 'other' }).click({ modifiers: ['Control'] })
    await expectOpenedCount(opened, 5, 'Markdown ファイルへのリンクの Ctrl＋クリック')
  })

  test('一覧の行の Markdown ファイルへのリンクは、ダブルクリックでは行の記録を開き、Enter でリンク先の記録を開く', async ({ page }) => {
    const source_label = makeUniqueLabel('md_source')
    const target_label = makeUniqueLabel('md_target')
    await uploadFileRecord(page, `${target_label}.md`, 'リンク先の本文')
    await uploadFileRecord(page, `${source_label}.md`, `行の本文\n\n[other](${target_label}.md)\n`)
    const row = await openInRykv(page, source_label)
    const row_link = row.locator('.idf_markdown_content a', { hasText: 'other' })
    await expect(row_link, '行に Markdown のリンクが出ない').toBeVisible({ timeout: 30000 })
    const dialog = page.locator('.kyou_dialog')

    // force は、行の本文がマウスの操作を受けない（クリックは後ろの行に届く）ため
    await row_link.dblclick({ force: true })
    await expect(dialog, '行の記録が開かない').toContainText('行の本文', { timeout: 30000 })
    await expect(dialog).toHaveCount(1)
    await page.keyboard.press('Escape')
    await expect(dialog).toHaveCount(0)

    await row_link.press('Enter')
    await expect(dialog, 'リンク先の記録が開かない').toContainText('リンク先の本文', { timeout: 30000 })
    await expect(dialog).toHaveCount(1)
  })

  test('ファイル名とブックマークの URL は、押すと1つだけ開く', async ({ page }) => {
    const file_label = makeUniqueLabel('file_link')
    const bookmark_label = makeUniqueLabel('url_link')
    await uploadFileRecord(page, `${file_label}.md`, '本文')
    await submitKftlText(page, `ーう\n${EXTERNAL_ORIGIN}/${bookmark_label}\n${bookmark_label}`)
    const opened = collectOpenedPages(page)

    const file_row = await openInRykv(page, file_label)
    await file_row.locator('a.idf_text_filename').click()
    await expectOpenedCount(opened, 1, 'ファイル名')

    const bookmark_row = await openInRykv(page, bookmark_label)
    await bookmark_row.locator('a.urlog_url').click()
    await expectOpenedCount(opened, 2, 'ブックマークの URL')
  })
})
