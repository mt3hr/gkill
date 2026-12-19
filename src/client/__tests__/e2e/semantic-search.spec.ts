import { execFileSync } from 'node:child_process'
import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToMi, navigateToRykv, searchFromSidebar } from './crud-helpers'

/**
 * 意味検索（キーワード欄の And / Or / 意味）。
 *
 * モデルは run-e2e.mjs がサンプル用のホームにだけ置く（試験用の小さなもので、近さに意味は無い）。
 * ここで見るのは「近い記録が出るか」ではなく、画面 → サーバ → 作成コマンドのつながり:
 * - モデルが無い環境では「意味」を出さず、And / Or の2択だけ（切り替えそのものは search-logic-toggle.spec.ts）。
 *   モデルを外した後に「意味」の列が残っていても同じで、同じ文のワード検索になる
 * - データを作る前は「未作成」の件数が出て、generate_semantic_cache の後は消えて記録が出る
 * - 期間の絞り込みは「意味」でも使える
 *
 * ADR: documents/adr/0118-semantic-search-runs-in-process.md
 */

const sampleUrl = process.env.GKILL_E2E_SAMPLE_URL ?? ''
const sampleHome = process.env.GKILL_E2E_SAMPLE_HOME ?? ''
const SAMPLE_USER_ID = 'gkill_sample_data'

const SEARCH_LOGIC = '.keyword_query_search_logic'
const PENDING_COUNT = '.keyword_query_semantic_pending_count'

async function enableKeyword(page: Page): Promise<void> {
  const checkbox = page.locator('.v-navigation-drawer').first()
    .locator('.v-checkbox').filter({ hasText: /^\s*キーワード\s*$/ }).first().locator('input[type="checkbox"]')
  await expect(checkbox, 'キーワードのチェックボックスが無い').toBeVisible({ timeout: 30000 })
  await checkbox.check()
}

/** サンプル用のサーバへ、同じ exe のサブコマンドを実行する。 */
function runSampleServerCommand(...args: string[]): void {
  const url = new URL(sampleUrl)
  execFileSync(requireTestServerBin(), [
    '--gkill_home_dir', sampleHome,
    '--address', `127.0.0.1:${url.port}`,
    '--disable_tls',
    '--log', 'none',
    ...args,
  ], { stdio: 'inherit', timeout: 120000 })
}

test.describe('モデルが無い環境', () => {
  test.beforeAll(async () => {
    test.skip(!await checkGkillServer(), 'gkill server is not running')
    test.skip(!await checkGkillApiViaVite(), 'gkill API not reachable via Vite dev server')
  })

  test('「意味」を出さず、And / Or の2択だけが出る', async ({ page }) => {
    test.setTimeout(120000)
    await loginAsAdmin(page)
    await navigateToRykv(page)
    await enableKeyword(page)

    const logic = page.locator('.rykv_query_editor_sidebar').locator(SEARCH_LOGIC)
    await expect(logic, 'And / Or の切り替えが無い').toBeVisible()
    await expect(logic.locator('button'), 'モデルが無いのに「意味」を選べる').toHaveText([/And/, /Or/])
  })

  test('「意味」の列が残っていても「意味」を出さず、同じ文のワード検索にする', async ({ page }) => {
    test.setTimeout(120000)
    await loginAsAdmin(page)
    await navigateToRykv(page)
    // モデルを外した後の状態にする（「意味」を選んだまま保存された列）
    await page.evaluate(() => {
      const querys = JSON.parse(window.localStorage.getItem('rykv_find_kyou_querys') ?? '[]') as Record<string, unknown>[]
      if (querys.length === 0) {
        throw new Error('列の条件が保存されていない')
      }
      Object.assign(querys[0], { semantic_text: '旅行の計画', keywords: '旅行の計画', words: null, not_words: null })
      window.localStorage.setItem('rykv_find_kyou_querys', JSON.stringify(querys))
    })
    await page.reload({ waitUntil: 'domcontentloaded' })

    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const logic = sidebar.locator(SEARCH_LOGIC)
    await expect(logic, 'キーワードの見出しが外れている').toBeVisible({ timeout: 60000 })
    await expect(logic.locator('button'), 'モデルが無いのに「意味」が残っている').toHaveText([/And/, /Or/])
    await expect(sidebar.locator('input[type="text"]').first()).toHaveValue('旅行の計画')

    const result = await searchFromSidebar(page)
    expect(result.query.semantic_text, 'モデルが無いのに「意味」で検索している').toBeNull()
    expect(result.query.words).toEqual(['旅行の計画'])
  })
})

test.describe('モデルを置いた環境', () => {
  // サンプルのアカウントは、同じ PC から開くと自動でログインされる（ADR-0715）。setup の storageState は別のサーバのもの
  test.use({ baseURL: sampleUrl, storageState: { cookies: [], origins: [] } })

  test.beforeEach(async ({ page }) => {
    test.skip(sampleUrl === '' || sampleHome === '', 'sample-data gkill server is not running (npm run test_client_e2e 経由で実行すること)')
    test.setTimeout(240000)
    await page.goto('/', { waitUntil: 'domcontentloaded' })
    await page.waitForURL((url) => url.pathname !== '/', { timeout: 60000 })
  })

  test('rykv: 作る前は未作成の件数が出て、作った後は記録が出る。期間の絞り込みも使える', async ({ page }) => {
    // 前の試行で作ったデータが残っていると「作る前」を確かめられない。サーバは動いたままで消せる
    runSampleServerCommand('clear_cache', 'semantic', SAMPLE_USER_ID)

    await navigateToRykv(page)
    await enableKeyword(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const modes = sidebar.locator(SEARCH_LOGIC)
    await expect(modes.locator('button'), 'And / Or / 意味 の3択になっていない').toHaveText([/And/, /Or/, /意味/])

    await modes.locator('button').filter({ hasText: '意味' }).click()
    await expect(modes.locator('button').filter({ hasText: '意味' })).toHaveAttribute('aria-pressed', 'true')
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('旅行の -計画')
    await keyword.press('Enter')

    const before = await searchFromSidebar(page)
    // 「-」を除外語として分けず、書いたとおりの文で送る。ワード検索とは同時に使わない
    expect(before.query.semantic_text).toBe('旅行の -計画')
    expect(before.query.words, '「意味」なのにワード検索の条件も送っている').toBeNull()
    expect(before.semantic_pending_count, '作る前なのに未作成が0件').toBeGreaterThan(0)
    expect(before.kyous, '作る前なのに記録が出た').toHaveLength(0)
    await expect(sidebar.locator(PENDING_COUNT), '未作成の件数が出ない').toContainText(String(before.semantic_pending_count))

    runSampleServerCommand('generate_semantic_cache', SAMPLE_USER_ID)

    const after = await searchFromSidebar(page)
    expect(after.semantic_pending_count, '作ったのに未作成が残っている').toBe(0)
    await expect(sidebar.locator(PENDING_COUNT), '未作成の件数が消えない').toHaveCount(0)
    expect(after.kyous.length, '作ったのに記録が出ない').toBeGreaterThan(0)
    // 選ぶのは近い順、並べるのは日時順。列の差し込みとスクロールが日時順を前提にしている
    const times = after.kyous.map((kyou) => Date.parse(kyou.related_time))
    expect(times, '一覧が日時順でない').toEqual([...times].sort((a, b) => b - a))
    await expect(page.locator('.kyou_in_list').first(), '記録が一覧に出ない').toBeVisible({ timeout: 30000 })

    // 今月の期間を指定する。サンプルの記録は過去のものなので、期間で先に絞られていれば1件も残らない
    const period = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await period.scrollIntoViewIfNeeded()
    await period.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    const in_period = await searchFromSidebar(page)
    expect(in_period.query.semantic_text, '期間を指定したら「意味」の条件が消えた').toBe('旅行の -計画')
    expect(in_period.query.calendar_start_time, '期間の条件が送られていない').not.toBeNull()
    expect(in_period.kyous, '期間の外の記録が出た').toHaveLength(0)
  })

  test('rykv: And へ戻すとワード検索に戻る', async ({ page }) => {
    await navigateToRykv(page)
    await enableKeyword(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const modes = sidebar.locator(SEARCH_LOGIC)
    await modes.locator('button').filter({ hasText: '意味' }).click()
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('サンプル')
    await keyword.press('Enter')
    expect((await searchFromSidebar(page)).query.semantic_text).toBe('サンプル')

    await modes.locator('button').filter({ hasText: 'And' }).click()
    const words = await searchFromSidebar(page)
    expect(words.query.semantic_text, 'And へ戻したのに「意味」のまま').toBeNull()
    expect(words.query.words).toEqual(['サンプル'])
    expect(words.query.words_and).toBe(true)
  })

  test('mi: 同じ3択が出て、「意味」で検索できる', async ({ page }) => {
    await navigateToMi(page)
    await enableKeyword(page)
    const sidebar = page.locator('.mi_query_editor_sidebar')
    await sidebar.locator(SEARCH_LOGIC).locator('button').filter({ hasText: '意味' }).click()
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('予算')
    await keyword.press('Enter')
    const result = await searchFromSidebar(page)
    expect(result.query.semantic_text).toBe('予算')
    expect(result.query.for_mi).toBe(true)
  })
})
