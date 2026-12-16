import { execFileSync } from 'node:child_process'
import { test, expect } from '@playwright/test'
import type { Page, Response } from '@playwright/test'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToMi, navigateToRykv, waitForColumnViewReady } from './crud-helpers'

/**
 * 意味検索（キーワード欄の And / Or / 意味）。
 *
 * モデルは run-e2e.mjs がサンプル用のホームにだけ置く（試験用の小さなもので、近さに意味は無い）。
 * ここで見るのは「近い記録が出るか」ではなく、画面 → サーバ → 作成コマンドのつながり:
 * - モデルが無い環境では「意味」を出さず、今までどおり And / Or の切り替えだけ
 * - データを作る前は「未作成」の件数が出て、generate_semantic_cache の後は消えて記録が出る
 * - 期間の絞り込みは「意味」でも効く
 *
 * ADR: documents/adr/0118-semantic-search-runs-in-process.md
 */

const sampleUrl = process.env.GKILL_E2E_SAMPLE_URL ?? ''
const sampleHome = process.env.GKILL_E2E_SAMPLE_HOME ?? ''
const SAMPLE_USER_ID = 'gkill_sample_data'

const SEARCH_MODES = '.keyword_query_search_modes'
const PENDING_COUNT = '.keyword_query_semantic_pending_count'

interface GetKyousBody {
  query: Record<string, unknown>
  kyous: { related_time: string }[]
  errors: unknown[]
  semantic_pending_count: number
}

async function readGetKyous(response: Response): Promise<GetKyousBody> {
  const request = JSON.parse(response.request().postData() ?? '{}') as { query: Record<string, unknown> }
  const body = await response.json() as { kyous: GetKyousBody['kyous'] | null, errors: unknown[] | null, semantic_pending_count: number }
  return { query: request.query, kyous: body.kyous ?? [], errors: body.errors ?? [], semantic_pending_count: body.semantic_pending_count }
}

/** サイドバーの「検索」を押し、その検索の条件と応答を返す。 */
async function search(page: Page): Promise<GetKyousBody> {
  const sidebar = page.locator('.v-navigation-drawer').first()
  const bodies: GetKyousBody[] = []
  const searched = page.waitForResponse(async (response) => {
    if (!response.url().includes('/api/get_kyous')) {
      return false
    }
    // Enter や切り替えで始まった検索は、ボタンの検索に中断されて本文を読めないことがある。そのときは次を待つ
    const body = await readGetKyous(response).catch(() => null)
    if (body === null) {
      return false
    }
    bodies.push(body)
    return true
  }, { timeout: 60000 })
  await sidebar.locator('button').filter({ hasText: /^\s*検索\s*$/ }).first().click()
  await searched
  expect(bodies[0].errors, '検索がエラーを返した').toEqual([])
  await waitForColumnViewReady(page)
  return bodies[0]
}

async function enableKeyword(page: Page): Promise<void> {
  const checkbox = page.locator('.v-navigation-drawer').first()
    .locator('.v-checkbox').filter({ hasText: /^\s*キーワード\s*$/ }).first().locator('input[type="checkbox"]')
  await expect(checkbox, 'キーワードのチェックボックスが無い').toBeVisible({ timeout: 30000 })
  await checkbox.check()
}

/** サンプル用のサーバへ、同じ exe のサブコマンドを流す。 */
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

  test('「意味」を出さず、And / Or の切り替えだけが出る', async ({ page }) => {
    test.setTimeout(120000)
    await loginAsAdmin(page)
    await navigateToRykv(page)
    await enableKeyword(page)

    const sidebar = page.locator('.rykv_query_editor_sidebar')
    await expect(sidebar.locator('button:has(.mdi-set-all), button:has(.mdi-set-center)').first(),
      'And / Or の切り替えが無い').toBeVisible()
    await expect(sidebar.locator(SEARCH_MODES), 'モデルが無いのに「意味」を選べる').toHaveCount(0)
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

  test('rykv: 作る前は未作成の件数が出て、作った後は記録が出る。期間の絞り込みも効く', async ({ page }) => {
    // 前の試行で作ったデータが残っていると「作る前」を確かめられない。サーバは動いたままで消せる
    runSampleServerCommand('clear_cache', 'semantic', SAMPLE_USER_ID)

    await navigateToRykv(page)
    await enableKeyword(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const modes = sidebar.locator(SEARCH_MODES)
    await expect(modes.locator('button'), 'And / Or / 意味 の3択になっていない').toHaveText([/And/, /Or/, /意味/])

    await modes.locator('button').filter({ hasText: '意味' }).click()
    await expect(modes.locator('button').filter({ hasText: '意味' })).toHaveAttribute('aria-pressed', 'true')
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('旅行の -計画')
    await keyword.press('Enter')

    const before = await search(page)
    // 「-」を除外語として分けず、書いたとおりの文で送る。ワード検索とは同時に使わない
    expect(before.query.semantic_text).toBe('旅行の -計画')
    expect(before.query.words, '「意味」なのにワード検索の条件も送っている').toBeNull()
    expect(before.semantic_pending_count, '作る前なのに未作成が0件').toBeGreaterThan(0)
    expect(before.kyous, '作る前なのに記録が出た').toHaveLength(0)
    await expect(sidebar.locator(PENDING_COUNT), '未作成の件数が出ない').toContainText(String(before.semantic_pending_count))

    runSampleServerCommand('generate_semantic_cache', SAMPLE_USER_ID)

    const after = await search(page)
    expect(after.semantic_pending_count, '作ったのに未作成が残っている').toBe(0)
    await expect(sidebar.locator(PENDING_COUNT), '未作成の件数が消えない').toHaveCount(0)
    expect(after.kyous.length, '作ったのに記録が出ない').toBeGreaterThan(0)
    // 選ぶのは近い順、並べるのは日時順。列の差し込みとスクロールが日時順を前提にしている
    const times = after.kyous.map((kyou) => Date.parse(kyou.related_time))
    expect(times, '一覧が日時順でない').toEqual([...times].sort((a, b) => b - a))
    await expect(page.locator('.kyou_in_list').first(), '記録が一覧に出ない').toBeVisible({ timeout: 30000 })

    // 今月の期間を掛ける。サンプルの記録は過去のものなので、期間が先に効いていれば1件も残らない
    const period = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await period.scrollIntoViewIfNeeded()
    await period.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    const in_period = await search(page)
    expect(in_period.query.semantic_text, '期間を掛けたら「意味」の条件が落ちた').toBe('旅行の -計画')
    expect(in_period.query.calendar_start_time, '期間の条件が送られていない').not.toBeNull()
    expect(in_period.kyous, '期間の外の記録が出た').toHaveLength(0)
  })

  test('rykv: And へ戻すとワード検索に戻る', async ({ page }) => {
    await navigateToRykv(page)
    await enableKeyword(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const modes = sidebar.locator(SEARCH_MODES)
    await modes.locator('button').filter({ hasText: '意味' }).click()
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('サンプル')
    await keyword.press('Enter')
    expect((await search(page)).query.semantic_text).toBe('サンプル')

    await modes.locator('button').filter({ hasText: 'And' }).click()
    const words = await search(page)
    expect(words.query.semantic_text, 'And へ戻したのに「意味」のまま').toBeNull()
    expect(words.query.words).toEqual(['サンプル'])
    expect(words.query.words_and).toBe(true)
  })

  test('mi: 同じ3択が出て、「意味」で検索できる', async ({ page }) => {
    await navigateToMi(page)
    await enableKeyword(page)
    const sidebar = page.locator('.mi_query_editor_sidebar')
    await sidebar.locator(SEARCH_MODES).locator('button').filter({ hasText: '意味' }).click()
    const keyword = sidebar.locator('input[type="text"]').first()
    await keyword.fill('予算')
    await keyword.press('Enter')
    const result = await search(page)
    expect(result.query.semantic_text).toBe('予算')
    expect(result.query.for_mi).toBe(true)
  })
})
