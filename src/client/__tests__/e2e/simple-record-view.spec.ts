import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { findKyouByText, makeUniqueLabel, submitKftlText, waitForColumnViewReady, waitForKyouByText } from './crud-helpers'

/**
 * 記録ビュー（/simple_record_view。ADR-0423）。
 *
 * rykv の列の機構を使わない別実装なので、rykv 側の spec では何も守られない。
 * 開くと全期間の記録が並ぶこと、サイドバーのワードとタグで絞れること、
 * 「詳細表示」で rykv へ移れることを見る。
 * 追加した記録の差し込みと古い検索の破棄は単体テスト（simple-record-view.test.ts）が見る。
 */

test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
})

async function openSimpleRecordView(page: Page): Promise<void> {
  await page.goto('/simple_record_view', { waitUntil: 'domcontentloaded' })
  await page.waitForSelector('#app', { timeout: 15000 })
  await waitForColumnViewReady(page)
}

async function searchByKeywords(page: Page, keywords: string): Promise<void> {
  const input = page.locator('.simple_record_view_keywords input')
  await expect(input, 'ワード欄が出ない（PC の幅ではサイドバーが開いた状態で始まる）').toBeVisible({ timeout: 30000 })
  await input.fill(keywords)
  await expect(input).toHaveValue(keywords)
  await input.press('Enter')
  await waitForColumnViewReady(page)
}

test.describe('記録ビュー', () => {
  test.beforeEach(async ({ page }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
  })

  test('開くと記録が並び、ワードで絞り込める', async ({ page }) => {
    const label = makeUniqueLabel('simple_record')
    await submitKftlText(page, label)

    await openSimpleRecordView(page)
    await waitForKyouByText(page, label)

    // 当たらない語で絞ると消え、空に戻すとまた出る
    await searchByKeywords(page, makeUniqueLabel('no_such_word'))
    await expect(findKyouByText(page, label), '当たらない語で絞っても記録が残っている').toHaveCount(0)

    await searchByKeywords(page, label)
    await waitForKyouByText(page, label)
  })

  test('タグを選ぶと、そのタグが付いた記録だけになる', async ({ page }) => {
    const tagName = makeUniqueLabel('simple_tag')
    const taggedLabel = makeUniqueLabel('simple_tagged')
    const plainLabel = makeUniqueLabel('simple_plain')
    await submitKftlText(page, `。${tagName}\n${taggedLabel}`)
    await submitKftlText(page, plainLabel)

    await openSimpleRecordView(page)
    // 何も選んでいなければ絞らない
    await waitForKyouByText(page, taggedLabel)
    await waitForKyouByText(page, plainLabel)

    const tagInTree = page.locator('.simple_record_view_taglist').getByText(tagName, { exact: true }).first()
    await expect(tagInTree, 'サイドバーのタグツリーに作ったタグが出ない').toBeVisible({ timeout: 30000 })
    await tagInTree.click()
    await waitForColumnViewReady(page)

    await waitForKyouByText(page, taggedLabel)
    await expect(findKyouByText(page, plainLabel), 'タグで絞っても、タグの無い記録が残っている').toHaveCount(0)
  })

  test('「詳細表示」でライフログビューへ移る', async ({ page }) => {
    await openSimpleRecordView(page)
    await page.locator('.simple_record_view_detail_button').click()
    await expect(page).toHaveURL(/\/rykv/, { timeout: 30000 })
  })
})
