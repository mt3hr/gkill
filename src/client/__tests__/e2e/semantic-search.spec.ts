import { execFileSync } from 'node:child_process'
import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToMi, navigateToRykv, openApplicationConfigDialog, searchFromSidebar } from './crud-helpers'

/**
 * 意味検索（キーワード欄の And / Or / 意味）。
 *
 * モデルは run-e2e.mjs がサンプル用のホームにだけ置く（試験用の小さなもので、近さに意味は無い）。
 * ここで見るのは「近い記録が出るか」ではなく、画面 → サーバ → 作成コマンドのつながり:
 * - モデルが無い環境では「意味」を出さず、And / Or の2択だけ（切り替えそのものは search-logic-toggle.spec.ts）。
 *   モデルを外した後に「意味」の列が残っていても同じで、同じ文のワード検索になる
 * - データを作る前は「未作成」の件数が出て、generate_semantic_cache の後は消えて記録が出る
 * - 期間の絞り込みは「意味」でも効く
 * - 「概念」の木から1つ選ぶと、検索文なしでその記録だけに絞れ、件数が木の数と合う。2つ選んで And / Or を切り替えられる。期間を変えても木は同じで件数だけ変わる
 * - 設定画面の「近さの下限」が検索に効き、並び順のアイコンで近い順に並べ替わる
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

/** 設定画面の「意味検索で表示する近さの下限」を変えて適用する。空文字は「標準の値」 */
async function applySemanticMinScore(page: Page, value: string): Promise<void> {
  const dialog = await openApplicationConfigDialog(page)
  await dialog.locator('.application_config_semantic_min_score input').fill(value)
  const saved = page.waitForResponse((res) => res.url().includes('/api/update_application_config'), { timeout: 30000 })
  const reloaded = page.waitForEvent('load', { timeout: 30000 })
  await dialog.locator('button').filter({ hasText: /^\s*適用\s*$/ }).first().click()
  expect((await (await saved).json() as { errors: unknown[] }).errors).toEqual([])
  await reloaded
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
  // 同じ利用者のデータを消したり作ったりするので、同時には動かさない
  test.describe.configure({ mode: 'default' })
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
    // 試験用のモデルの近さに意味は無いので、下限を外して全部出す
    await applySemanticMinScore(page, '-1')

    await navigateToRykv(page)
    await enableKeyword(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const modes = sidebar.locator(SEARCH_LOGIC)
    await expect(modes.locator('button'), 'And / Or / 意味 の3択になっていない').toHaveText([/And/, /Or/, /意味/])
    await expect(sidebar.locator('.semantic_cluster_query'), '分類を作る前なのに「概念」の項目がある').toHaveCount(0)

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
    // 最初の並びは、意味検索でも関連日時の新しい順
    const times = after.kyous.map((kyou) => Date.parse(kyou.related_time))
    expect(times, '一覧が日時順でない').toEqual([...times].sort((a, b) => b - a))
    await expect(page.locator('.kyou_in_list').first(), '記録が一覧に出ない').toBeVisible({ timeout: 30000 })

    // 並び順のアイコンを3回押すと、検索し直さずに近い順になる
    const sort_button = page.locator('.kyou_list_view_sort_button').first()
    for (const title of [/作成日時/, /更新日時/, /近い順/]) {
      await sort_button.click()
      await expect(sort_button).toHaveAttribute('aria-label', title)
    }
    // サーバが並べても同じ条件で、近さの大きい順になる
    const by_score = await searchFromSidebar(page)
    expect(by_score.query.sort_type, '並び順が検索条件に入っていない').toBe('semantic_score')
    const scores = by_score.kyous.map((kyou) => by_score.semantic_scores[kyou.id])
    expect(scores, '近い順でない').toEqual([...scores].sort((a, b) => b - a))

    // 今月の期間を掛ける。サンプルの記録は過去のものなので、期間が先に効いていれば1件も残らない
    const period = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await period.scrollIntoViewIfNeeded()
    await period.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    const in_period = await searchFromSidebar(page)
    expect(in_period.query.semantic_text, '期間を掛けたら「意味」の条件が落ちた').toBe('旅行の -計画')
    expect(in_period.query.calendar_start_time, '期間の条件が送られていない').not.toBeNull()
    expect(in_period.kyous, '期間の外の記録が出た').toHaveLength(0)

    // 下限を上げると、届かない記録は出ない
    await applySemanticMinScore(page, '1')
    await navigateToRykv(page)
    await period.uncheck()
    const above = await searchFromSidebar(page)
    expect(above.query.sort_type, '開き直すと並び順が戻った').toBe('semantic_score')
    expect(above.kyous.length, '設定した下限が検索に効いていない').toBeLessThan(after.kyous.length)
    await applySemanticMinScore(page, '')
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

  test('rykv: 概念の木を開いて選ぶと、検索文なしでその記録だけに絞れる。期間を掛けても木は同じで、件数だけが変わる', async ({ page }) => {
    runSampleServerCommand('generate_semantic_cache', SAMPLE_USER_ID)
    await navigateToRykv(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const section = sidebar.locator('.semantic_cluster_query')
    const heading = section.locator('.v-checkbox').first().locator('input')
    // 木そのものを引く要求（絞り込みなし）と、件数を引く要求（列の条件つき）が出る。並びは木のほうで決まる
    const listed = page.waitForResponse((res) => res.url().includes('/api/get_semantic_clusters')
      && (res.request().postDataJSON() as { query: { tags: unknown } }).query.tags === null, { timeout: 60000 })
    await heading.check()
    const list = await (await listed).json() as { errors: unknown[]; clusters: { id: string }[] }
    expect(list.errors).toEqual([])
    expect(list.clusters.length, '概念が1つも無い').toBeGreaterThan(0)

    // 出るのは名前と件数の木だけ。1段目は閉じたままで、名前のところに ID は出ない
    const top = section.locator('.semantic_cluster_tree > tr > td > table').last().locator(':scope > tr')
    await expect(top.first()).toBeVisible({ timeout: 30000 })
    expect(await top.count()).toBeGreaterThanOrEqual(list.clusters.length)
    const names = await section.locator('.tree_item').allInnerTexts()
    expect(names.join(' '), '名前の代わりに ID が出ている').not.toMatch(/c[0-9a-f]{12}|unassigned/)
    const overflow = await sidebar.evaluate((element) => element.scrollWidth - element.clientWidth)
    expect(overflow, 'サイドバーの横にはみ出している').toBeLessThanOrEqual(0)

    // チェックを付けると、親なら中の概念も全部入る
    const shown_count = top.first().locator('.foldable_struct_record_count').first()
    await expect(shown_count, '件数が出ない').toHaveText(/^\d+$/, { timeout: 30000 })
    await top.first().locator('input[type="checkbox"]').first().check()
    const result = await searchFromSidebar(page)
    expect(result.query.semantic_cluster_ids).toEqual([list.clusters[0].id])
    expect(result.query.semantic_text).toBeNull()
    expect(new Set(result.kyous.map((kyou) => kyou.id)).size, '木に出した件数と、絞り込んだ件数が違う').toBe(Number(await shown_count.innerText()))

    // もう1つ選ぶと、Or ではどちらかに入る記録、And ではそのうち両方に当てはまる記録だけになる
    await top.nth(1).locator('input[type="checkbox"]').first().check()
    const ids_of = (kyous: { id: string }[]) => new Set(kyous.map((kyou) => kyou.id))
    const either = ids_of((await searchFromSidebar(page)).kyous)
    const logic = section.locator('.semantic_cluster_query_search_logic button')
    await expect(logic).toHaveText([/And/, /Or/])
    await logic.filter({ hasText: 'And' }).click()
    const both = await searchFromSidebar(page)
    expect(both.query.semantic_clusters_and).toBe(true)
    expect([...ids_of(both.kyous)].filter((id) => !either.has(id)), 'And なのに、どちらにも入らない記録がある').toEqual([])
    const second_count = Number(await top.nth(1).locator('.foldable_struct_record_count').first().innerText())
    expect(either.size, 'Or の件数が、2つの概念の件数の合計より多い').toBeLessThanOrEqual(ids_of(result.kyous).size + second_count)
    expect(either.size, '2つ目を選んでも記録が増えない').toBeGreaterThan(ids_of(result.kyous).size)
    await logic.filter({ hasText: 'Or' }).click()

    // サンプルの記録が無い今月にすると、全部0件になる
    const period = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await period.scrollIntoViewIfNeeded()
    await period.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    await expect(shown_count, '件数が変わらない').toHaveText('0', { timeout: 30000 })
    const after = await section.locator('.tree_item').allInnerTexts()
    const without_count = (texts: string[]) => texts.map((text) => text.replace(/\d+$/, ''))
    expect(without_count(after), '期間を変えたら木の形が変わった').toEqual(without_count(names))
    await period.uncheck()

    // クリアでチェックが全部外れ、見出しを外すと概念の条件も外れる
    await section.locator('button').filter({ hasText: /クリア/ }).click()
    expect((await searchFromSidebar(page)).query.semantic_cluster_ids).toBeNull()
    await expect(top.first().locator('input[type="checkbox"]').first()).not.toBeChecked()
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
    await expect(sidebar.locator('.semantic_cluster_query'), '「概念」の節が無い').toBeVisible()
  })
})
