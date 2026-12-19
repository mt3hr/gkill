import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { findKyouByText, makeUniqueLabel, openApplicationConfigDialog, submitKftlText, waitForColumnViewReady, waitForKyouByText } from './crud-helpers'

/**
 * 記録ビュー（/simple_record_view。ADR-0423）。
 *
 * rykv の列の機構を使わない別実装なので、rykv 側の spec では何も守られない。
 * 開くと全期間の記録が並ぶこと、サイドバーのワードとタグで絞れること、アプリバーのカレンダーが
 * カレンダー表示で開くこと、設定画面で詳細表示（rykv）とシンプル表示を行き来できることを見る。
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

/**
 * サイドバーの節の見出し（キーワード・記録分類・タグ）のチェックを付ける。見出しはデフォルトで3つとも外れていて、
 * 外れている節は入力欄・ツリーが隠れ、絞り込みにも使われない。check() は付いていれば何もしない
 */
async function enableSection(page: Page, section: 'keywords' | 'rep_types' | 'tags'): Promise<void> {
  const checkbox = page.locator(`.simple_record_view_use_${section} input`)
  await checkbox.check()
  await expect(checkbox).toBeChecked()
  await waitForColumnViewReady(page)
}

async function searchByKeywords(page: Page, keywords: string): Promise<void> {
  await enableSection(page, 'keywords')
  const input = page.locator('.simple_record_view_keywords input')
  await expect(input, 'ワード欄が出ない（PC の幅ではサイドバーが開いた状態で始まる）').toBeVisible({ timeout: 30000 })
  await input.fill(keywords)
  await expect(input).toHaveValue(keywords)
  // ワード欄は rykv と同じく change で確定する（Enter で change が出る）
  await input.press('Enter')
  await waitForColumnViewReady(page)
}

/** 詳細の設定画面の「表示」を選んで適用し、適用後の読み込み（再読み込みかデフォルトの画面への移動）が終わるまで待つ */
async function applyDisplayMode(page: Page, dialog: Locator, label: 'シンプル表示' | '詳細表示'): Promise<void> {
  await dialog.locator('.application_config_display_mode').click()
  await page.locator('.v-overlay--active .v-list-item').filter({ hasText: label }).first().click()
  const saved = page.waitForResponse((res) => res.url().includes('/api/update_application_config'), { timeout: 30000 })
  const reloaded = page.waitForEvent('load', { timeout: 30000 })
  await dialog.locator('button').filter({ hasText: /^\s*適用\s*$/ }).first().click()
  await saved
  await reloaded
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

    // 一覧の下の矢印（クリックされた時期までスクロール）は出さない。一覧が1本だけの記録ビューではスクロールさせる相手が無い
    await expect(page.locator('.v-main .mdi-reload').first(), '一覧の下のバーが出ていない').toBeVisible()
    await expect(page.locator('.v-main').locator('.mdi-arrow-down, .mdi-arrow-right'), '一覧の下に矢印が出ている').toHaveCount(0)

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
    // 見出しの「タグ」が外れているうちは絞らない
    await waitForKyouByText(page, taggedLabel)
    await waitForKyouByText(page, plainLabel)

    await enableSection(page, 'tags')

    const tagInTree = page.locator('.simple_record_view_taglist').getByText(tagName, { exact: true }).first()
    await expect(tagInTree, 'サイドバーのタグツリーに作ったタグが出ない').toBeVisible({ timeout: 30000 })
    await tagInTree.click()
    await waitForColumnViewReady(page)

    await waitForKyouByText(page, taggedLabel)
    await expect(findKyouByText(page, plainLabel), 'タグで絞っても、タグの無い記録が残っている').toHaveCount(0)
  })

  test('アプリバーのカレンダーは、カレンダー表示で開く', async ({ page }) => {
    await openSimpleRecordView(page)
    const calendarButton = page.locator('.simple_record_view_calendar_button')
    await expect(calendarButton).toBeEnabled({ timeout: 30000 })
    await calendarButton.click()
    const calendarArea = page.locator('.simple_record_view_calendar_area')
    await expect(calendarArea, 'カレンダーの欄が開かない').toBeVisible({ timeout: 30000 })
    // 「件数 / カレンダー」の切替はカレンダーが選ばれた状態で始まる（kyou-count-calendar.vue）
    const selected = calendarArea.locator('.kyou_count_calendar_mode_row .v-btn--active')
    await expect(selected, 'デフォルトがカレンダー表示になっていない').toHaveText(/カレンダー/, { timeout: 15000 })
    await expect(calendarArea.locator('.kyou_count_calendar_counts'), 'カレンダー表示なのに件数の格子が見えている').toBeHidden()
  })

  // デフォルトの画面は利用者ごとの設定で、ほかの spec と共有している。最後に rykv（詳細表示）へ戻して終える
  test('設定画面で、シンプル表示と詳細表示を行き来できる', async ({ page }) => {
    // 新しいアカウント（E2E の利用者も）はシンプル表示で始まり、表示を変えずに「適用」すると今の画面を読み直すだけ。
    // 始まりの表示を揃えるため、先に詳細表示にしておく（ここでは移り先を見ない。前の試行で詳細表示のこともある）
    const detailDialog = await openApplicationConfigDialog(page)
    await applyDisplayMode(page, detailDialog, '詳細表示')

    // 詳細の設定画面の「表示」でシンプル表示にして適用すると、記録ビューへ移る
    const dialog = await openApplicationConfigDialog(page)
    await applyDisplayMode(page, dialog, 'シンプル表示')
    await expect(page, 'シンプル表示にしても記録ビューへ移らない').toHaveURL(/\/simple_record_view/, { timeout: 30000 })
    await waitForColumnViewReady(page)

    // シンプルの設定画面にはログアウトが無く、「詳細表示に切り替える」で rykv へ移る
    const settingsButton = page.locator('button:has(.mdi-cog)').first()
    await expect(settingsButton).toBeEnabled({ timeout: 30000 })
    await settingsButton.click()
    const simpleDialog = page.locator('.gkill-floating-dialog').last()
    await expect(simpleDialog.locator('.simple_application_config_view'), 'シンプルの設定画面が開かない').toBeVisible({ timeout: 30000 })
    await expect(simpleDialog.locator('button').filter({ hasText: 'ログアウト' }), 'シンプルの設定画面にログアウトがある').toHaveCount(0)
    const switched = page.waitForResponse((res) => res.url().includes('/api/update_application_config'), { timeout: 30000 })
    await simpleDialog.locator('.simple_application_config_switch_to_detail_view').click()
    await switched
    await expect(page, '詳細表示に切り替えても rykv へ移らない').toHaveURL(/\/rykv/, { timeout: 30000 })
  })
})
