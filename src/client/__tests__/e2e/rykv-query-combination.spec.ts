import { test, expect } from '@playwright/test'
import type { Locator, Page, Request } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickContextMenuItem, expectPageNotToContainText, expectPageToContainText, makeUniqueLabel, navigateToRykv, submitKftlText } from './crud-helpers'

/**
 * rykv のサイドバーで、条件を And / Or で組み合わせる。
 *
 * 画面が作った条件をサーバがどう合わせるか（find_filter_combination.go）は Go のテスト、
 * 条件の作り変え方は find-query-tree.test.ts が見る。ここは、画面の操作から一覧の結果までがつながることを見る。
 */

interface SentQuery { keywords: string, words: Array<string> | null, tags: Array<string> | null, reps: Array<string> | null, and: Array<SentQuery> | null, or: Array<SentQuery> | null, not: boolean }

test.beforeAll(async () => {
  test.skip(!await checkGkillServer(), 'gkill server is not running')
})

function sidebarOf(page: Page): Locator {
  return page.locator('.rykv_query_editor_sidebar')
}

function queryOf(request: Request): SentQuery {
  return (JSON.parse(request.postData() ?? '{}') as { query: SentQuery }).query
}

/**
 * 操作のあとに送られる検索の条件。応答まで待つ。
 * 操作の前に送った検索の応答が後から届くことがあるので、応答ではなく要求を待つ
 */
async function nextSearchQuery(page: Page, action: () => Promise<void>, is_expected: (query: SentQuery) => boolean = () => true): Promise<SentQuery> {
  const sent = page.waitForRequest((request) => request.url().includes('/api/get_kyous') && is_expected(queryOf(request)), { timeout: 30000 })
  await action()
  const request = await sent
  await request.response()
  return queryOf(request)
}

/** query か、組み合わせた条件のどれかが、ちょうど keyword の語で絞っているか */
function hasKeyword(query: SentQuery, keyword: string): boolean {
  return query.words?.join(' ') === keyword || (query.and ?? []).concat(query.or ?? []).some((condition) => hasKeyword(condition, keyword))
}

/** 選んでいる条件のキーワードを入れ替える */
async function typeKeyword(page: Page, keyword: string): Promise<SentQuery> {
  const sidebar = sidebarOf(page)
  await sidebar.locator('.v-checkbox').filter({ hasText: 'キーワード' }).first().locator('input').check()
  const field = sidebar.locator('.v-text-field').filter({ hasText: 'キーワード' }).first().locator('input')
  return nextSearchQuery(page, async () => {
    await field.fill(keyword)
    await field.press('Tab')
  }, (query) => hasKeyword(query, keyword))
}

function conditionButton(page: Page, number: number): Locator {
  return page.locator('.query_combination_condition').filter({ hasText: `条件${number}:` })
}

/** 「複数検索条件」のチェックボックス */
function useCombination(page: Page): Locator {
  return sidebarOf(page).locator('.query_combination_use input')
}

async function openRowMenu(page: Page, row: Locator, item: string): Promise<SentQuery> {
  await row.locator('.query_combination_more').click()
  return nextSearchQuery(page, () => clickContextMenuItem(page, item))
}

test.describe('条件の組み合わせ', () => {
  test.beforeEach(async ({ page }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
  })

  test('チェックを入れて Or と And を切り替え、グループにまとめ、読み直しても残り、1つに戻せる', async ({ page }) => {
    const first = makeUniqueLabel('E2Efirst')
    const second = makeUniqueLabel('E2Esecond')
    const other = makeUniqueLabel('E2Eother')
    await submitKftlText(page, first)
    await submitKftlText(page, second)
    await submitKftlText(page, other)

    await navigateToRykv(page)
    const sidebar = sidebarOf(page)
    await typeKeyword(page, first)
    await expect(sidebar.locator('.query_combination button'), 'チェックを入れるまでは、見出しと「クリア」だけを出す').toHaveCount(1)
    await nextSearchQuery(page, () => useCombination(page).check())
    await expect(conditionButton(page, 2), '2つ目の条件が選ばれていない').toHaveAttribute('aria-pressed', 'true')

    // どれか（Or）
    const or_query = await typeKeyword(page, second)
    expect(or_query.or?.map((condition) => condition.words)).toEqual([[first], [second]])
    expect(or_query, '外側が絞っていると0件になる').toMatchObject({ words: null, tags: null, reps: null, and: null })
    await expectPageToContainText(page, first)
    await expectPageToContainText(page, second)
    await expectPageNotToContainText(page, other)

    // 条件を切り替えると、その条件の中身が出る。検索はしない
    let searches = 0
    page.on('request', (request) => { searches += Number(request.url().includes('/api/get_kyous')) })
    await conditionButton(page, 1).click()
    await expect(sidebar.locator('.v-text-field').filter({ hasText: 'キーワード' }).first().locator('input')).toHaveValue(first)
    await expect(sidebar.locator('.query_combination_editing')).toHaveText('条件1の内容')
    expect(searches, '条件を切り替えただけで検索している').toBe(0)

    // すべて（And）。両方の語を含む記録は無い
    const and_query = await nextSearchQuery(page, () => sidebar.locator('.query_combination .search_logic_toggle button').filter({ hasText: 'And' }).click())
    expect(and_query.and).toHaveLength(2)
    const list = page.locator('.kyou_list_view').first()
    await expect(list.getByText(first)).toHaveCount(0)

    // チェックを外すと選んでいる条件だけになり、入れ直すと戻る
    const single_query = await nextSearchQuery(page, () => useCombination(page).uncheck())
    expect(single_query).toMatchObject({ words: [first], and: null, or: null })
    await expect(sidebar.locator('.query_combination_condition')).toHaveCount(0)
    const again_query = await nextSearchQuery(page, () => useCombination(page).check())
    expect(again_query).toEqual(and_query)

    // 条件1をグループにまとめて、中の2つ目を2つ目の語にする: (first または second) かつ second
    const rows = sidebar.locator('.query_combination_row')
    await openRowMenu(page, rows.filter({ has: conditionButton(page, 1) }), 'グループにまとめる')
    const nested_query = await typeKeyword(page, second)
    expect(nested_query.and?.[0].or?.map((condition) => condition.words)).toEqual([[first], [second]])
    await expect(list.getByText(second).first()).toBeVisible({ timeout: 30000 })
    await expect(list.getByText(first)).toHaveCount(0)

    // 読み直しても、同じ組み合わせで検索する
    const restored = page.waitForRequest((request) => request.url().includes('/api/get_kyous'))
    await navigateToRykv(page)
    expect((JSON.parse((await restored).postData() ?? '{}') as { query: SentQuery }).query).toEqual(nested_query)
    await expect(rows).toHaveCount(5)

    // 消していくと、組み合わせの無い形に戻る
    await openRowMenu(page, rows.filter({ hasText: 'グループ1' }), '削除')
    await expect(sidebar.locator('.query_combination_condition')).toHaveCount(0)
    await expect(useCombination(page)).not.toBeChecked()
    await expect(sidebar.locator('.v-text-field').filter({ hasText: 'キーワード' }).first().locator('input')).toHaveValue(second)
  })

  test('Not を付けると、その条件やグループに合わない記録になる', async ({ page }) => {
    const common = makeUniqueLabel('E2Ecommon')
    const excluded = makeUniqueLabel('E2Eexcluded')
    await submitKftlText(page, `${common} keep`)
    await submitKftlText(page, `${common} ${excluded}`)

    await navigateToRykv(page)
    const sidebar = sidebarOf(page)
    const list = page.locator('.kyou_list_view').first()
    const rows = sidebar.locator('.query_combination_row')
    const notOf = (row: Locator) => row.locator('.query_combination_not')
    await typeKeyword(page, common)
    await nextSearchQuery(page, () => useCombination(page).check())
    await nextSearchQuery(page, () => sidebar.locator('.query_combination .search_logic_toggle button').filter({ hasText: 'And' }).click())
    await typeKeyword(page, excluded)
    await expect(list.getByText(`${common} ${excluded}`).first()).toBeVisible({ timeout: 30000 })
    await expect(list.getByText(`${common} keep`)).toHaveCount(0)

    // 条件2 に合わない記録
    const second = rows.filter({ has: conditionButton(page, 2) })
    const not_query = await nextSearchQuery(page, () => notOf(second).click())
    expect(not_query.and?.map((condition) => condition.not)).toEqual([false, true])
    await expect(notOf(second)).toHaveAttribute('aria-pressed', 'true')
    await expect(list.getByText(`${common} keep`).first()).toBeVisible({ timeout: 30000 })
    await expect(list.getByText(excluded)).toHaveCount(0)

    // 中身を直しても、読み直しても、Not は残る
    const edited_query = await typeKeyword(page, `${excluded} ${common}`)
    expect(edited_query.and?.[1]).toMatchObject({ not: true, words: [excluded, common] })
    const restored = page.waitForRequest((request) => request.url().includes('/api/get_kyous'))
    await navigateToRykv(page)
    expect((JSON.parse((await restored).postData() ?? '{}') as { query: SentQuery }).query).toEqual(edited_query)

    // グループ全体にも付けられる
    await nextSearchQuery(page, () => notOf(second).click())
    await openRowMenu(page, second, 'グループにまとめる')
    const group_query = await nextSearchQuery(page, () => notOf(rows.filter({ hasText: 'グループ1' })).click())
    expect(group_query.and?.[1]).toMatchObject({ not: true, or: [{ not: false }, { not: false }] })

    // 条件1を消すと Not のグループだけが残る。組み合わせのままで、最後の1つは消せない
    await openRowMenu(page, rows.filter({ has: conditionButton(page, 1) }), '削除')
    await expect(useCombination(page)).toBeChecked()
    await rows.filter({ hasText: 'グループ1' }).locator('.query_combination_more').click()
    await expect(page.locator('.v-overlay--active .v-list-item').filter({ hasText: '削除' })).toHaveClass(/v-list-item--disabled/)
  })

  test('スマートフォンの幅でも、サイドバーからはみ出さない', async ({ page }) => {
    await page.setViewportSize({ width: 375, height: 812 })
    await navigateToRykv(page)
    await page.locator('.v-app-bar-nav-icon').first().click()
    const sidebar = sidebarOf(page)
    await nextSearchQuery(page, () => useCombination(page).check())
    await typeKeyword(page, 'E2E とても長いキーワードを入れたときの、条件の要約の行の見え方')
    await openRowMenu(page, sidebar.locator('.query_combination_row').filter({ has: conditionButton(page, 2) }), 'グループにまとめる')
    const title = sidebar.locator('.query_combination_group_title')
    expect(await title.evaluate((element) => element.scrollWidth <= element.clientWidth), 'グループの番号が切れて読めない').toBe(true)
    const drawer = await page.locator('.v-navigation-drawer').first().boundingBox()
    for (const button of await sidebar.locator('.query_combination .v-btn').all()) {
      const box = await button.boundingBox()
      expect(box!.x + box!.width).toBeLessThanOrEqual(drawer!.x + drawer!.width)
    }
  })
})

test.describe('保存した検索条件の組み合わせ', () => {
  // Service Worker が設定の応答を持っていると、下の差し替えを通らない
  test.use({ serviceWorkers: 'block' })

  test('保存した組み合わせを呼び出すと、そのまま検索して一覧に出す', async ({ page }) => {
    test.setTimeout(180000)
    await loginAsAdmin(page)
    const first = makeUniqueLabel('E2Efirst')
    const second = makeUniqueLabel('E2Esecond')
    await submitKftlText(page, first)
    await submitKftlText(page, second)

    const condition = (id: string, keywords: string) => ({ query_id: id, keywords, words: [], not_words: [], tags: null, reps: null })
    const query = { query_id: 'saved', tags: null, reps: null, or: [condition('saved-1', first), condition('saved-2', second)] }
    // 設定を保存すると、並んで走るほかの spec の画面まで変わるので、この画面が読む設定だけを差し替える
    await page.route('**/api/get_application_config', async (route) => {
      const response = await route.fetch()
      const body = await response.json() as { application_config: Record<string, unknown> }
      body.application_config.saved_find_query_json_data = {
        saved_rykv_find_kyou_querys: [{ id: 'saved', title: 'E2E組み合わせ', find_kyou_query: query }], saved_mi_find_kyou_querys: [],
      }
      await route.fulfill({ response, json: body })
    })

    await navigateToRykv(page)
    await page.locator('.saved_find_query_button').click()
    const sent = await nextSearchQuery(page, () => page.getByText('E2E組み合わせ', { exact: true }).click())
    expect(sent.or?.map((child) => child.words)).toEqual([[first], [second]])
    await expect(conditionButton(page, 1)).toContainText(first)
    await expectPageToContainText(page, first)
    await expectPageToContainText(page, second)
  })
})
