import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToMi, navigateToRykv, searchFromSidebar } from './crud-helpers'

/**
 * And / Or の切り替え（キーワード・タグ・状況・状況タグ）。
 *
 * 4か所とも search-logic-toggle.vue を使う。部品の動きと値の渡し方は query-composables.test.ts が見ていて、
 * ここで見るのは「選んだほうが、送る条件に入ること」。
 */

test.beforeAll(async () => {
  test.skip(!await checkGkillServer(), 'gkill server is not running')
})

/** 見出しのチェックを入れて、その欄を出す。 */
async function enable(sidebar: Locator, title: string): Promise<void> {
  const checkbox = sidebar.locator('.v-checkbox').filter({ hasText: new RegExp(`^\\s*${title}\\s*$`) }).first()
    .locator('input[type="checkbox"]')
  await checkbox.scrollIntoViewIfNeeded()
  await checkbox.check()
}

/** And → Or の順に選び、選んだほうだけが押された形になることと、送る条件に入ることを見る。 */
async function expectToggleIsSent(page: Page, sidebar: Locator, toggle_class: string, query_key: string): Promise<void> {
  const buttons = sidebar.locator(`.${toggle_class} button`)
  await expect(buttons, `${toggle_class}: And / Or の2択になっていない`).toHaveText([/And/, /Or/])
  for (const { label, want } of [{ label: 'And', want: true }, { label: 'Or', want: false }]) {
    const button = buttons.filter({ hasText: label })
    await button.scrollIntoViewIfNeeded()
    await button.click()
    // 選んでいるほうをもう一度押しても、外れも反転もしない
    await button.click()
    await expect(button, `${toggle_class}: ${label} が選ばれた形にならない`).toHaveAttribute('aria-pressed', 'true')
    expect((await searchFromSidebar(page)).query[query_key], `${toggle_class}: ${label} が条件に入っていない`).toBe(want)
  }
}

test.describe('And / Or の切り替え', () => {
  test.beforeEach(async ({ page }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
  })

  test('rykv: キーワード・タグ・状況・状況タグで、選んだほうが送られる', async ({ page }) => {
    await navigateToRykv(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')

    await enable(sidebar, 'キーワード')
    await expectToggleIsSent(page, sidebar, 'keyword_query_search_logic', 'words_and')
    await enable(sidebar, 'タグ')
    await expectToggleIsSent(page, sidebar, 'tag_query_search_logic', 'tags_and')

    await expect(sidebar.locator('.timeis_query_words_search_logic'), '状況を使っていないのに切り替えが出ている').toBeHidden()
    await enable(sidebar, '状況')
    await expectToggleIsSent(page, sidebar, 'timeis_query_words_search_logic', 'timeis_words_and')
    await enable(sidebar, '状況タグ')
    await expectToggleIsSent(page, sidebar, 'timeis_query_tags_search_logic', 'timeis_tags_and')
  })

  test('mi: キーワードとタグで、選んだほうが送られる', async ({ page }) => {
    await navigateToMi(page)
    const sidebar = page.locator('.mi_query_editor_sidebar')
    await enable(sidebar, 'キーワード')
    await expectToggleIsSent(page, sidebar, 'keyword_query_search_logic', 'words_and')
    await enable(sidebar, 'タグ')
    await expectToggleIsSent(page, sidebar, 'tag_query_search_logic', 'tags_and')
  })
})
