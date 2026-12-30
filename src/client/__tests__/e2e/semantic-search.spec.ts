import { execFileSync } from 'node:child_process'
import { test, expect } from '@playwright/test'
import type { Locator, Page } from '@playwright/test'
import { requireTestServerBin } from '../../../tools/test_server_bin.mjs'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickContextMenuItemOn, navigateToMi, navigateToRykv, openApplicationConfigDialog, searchFromSidebar } from './crud-helpers'

/**
 * 意味検索（キーワード欄の And / Or / 意味）。
 *
 * モデルは run-e2e.mjs がサンプル用のホームにだけ置く（試験用の小さなもので、近さに意味は無い）。
 * ここで見るのは「近い記録が出るか」ではなく、画面 → サーバ → 作成コマンドのつながり:
 * - モデルが無い環境では「意味」を出さず、And / Or の2択だけ（切り替えそのものは search-logic-toggle.spec.ts）。
 *   モデルを外した後に「意味」の列が残っていても同じで、同じ文のワード検索になる
 * - データを作る前は「未作成」の件数が出て、generate_semantic_cache の後は消えて記録が出る
 * - 期間の絞り込みは「意味」でも使える
 * - 「類似」（起点の記録の ID）で探せ、探せない ID では全部の記録を返さない。右クリックの「類似検索」は、
 *   ライフログビューでは右端に列を足して開き、ほかの画面ではダイアログで開く。どちらも、見つかった記録からもう一度探せる。関連情報の「内容が似ている」は、選んでいる記録を起点に探す
 * - 設定画面の「意味検索の状態」のアイコンから作り始められ、再取得すると作った数が増えている（ADR-0137）
 * - 設定画面の「近さの下限」が検索に反映され、並び順は自動で近い順になる。アイコンで選ぶと、条件を変えてもその順のまま
 *
 * ADR: documents/adr/0118-semantic-search-runs-in-process.md / documents/adr/0126-similar-records-are-a-search-condition.md / documents/adr/0128-choose-sort-type-automatically.md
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

interface SimilarSearch {
  query: Record<string, unknown>
  ids: string[]
}

/** 似た記録を探した検索を、送った条件と出た記録の ID で記録する。試験用のモデルの近さに意味は無いので、下限は外して送る */
async function recordSimilarSearches(page: Page): Promise<SimilarSearch[]> {
  const searches: SimilarSearch[] = []
  await page.route('**/api/get_kyous', async (route) => {
    const body = route.request().postDataJSON() as { query: Record<string, unknown> }
    if (body.query.similar_kyou_id === null || body.query.similar_kyou_id === undefined) {
      await route.continue()
      return
    }
    const response = await route.fetch({ postData: { ...body, query: { ...body.query, semantic_min_score: -1, semantic_image_min_score: -1 } } })
    const json = await response.json() as { kyous: { id: string }[] | null }
    searches.push({ query: body.query, ids: (json.kyous ?? []).map((kyou) => kyou.id) })
    await route.fulfill({ response, json })
  })
  return searches
}

/**
 * 行の日時の所を右クリックする（種類によらず、記録のメニューが出る）。中身を読み込み中の行ではメニューが開かないので、
 * 「類似検索」が出るまでやり直す（crud-helpers.ts の clickContextMenuItemOn と同じ理由）。
 * force は付けない。横に送った列は左の欄の下に隠れることがあり、付けると左の欄を押してしまう
 */
async function openSimilarMenu(page: Page, row: Locator): Promise<Locator> {
  const item = page.locator('.v-overlay--active .v-list-item').filter({ hasText: '類似検索' }).first()
  await expect(async () => {
    await row.locator('.kyou_related_time').first().click({ button: 'right', timeout: 5000 })
    await expect(item).toBeVisible({ timeout: 3000 })
  }, '「類似検索」のあるメニューが開かない').toPass({ timeout: 30000 })
  return item
}

async function chooseSimilar(page: Page, row: Locator): Promise<void> {
  await (await openSimilarMenu(page, row)).click()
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

  test('設定画面: アイコンから自分の分を作り始め、再取得で作り終えたことが分かる', async ({ page }) => {
    runSampleServerCommand('clear_cache', 'semantic', SAMPLE_USER_ID)
    const dialog = await openApplicationConfigDialog(page)
    await dialog.getByRole('button', { name: '意味検索の状態' }).click()
    const view = dialog.locator('.semantic_status_view')
    const row = (title: string) => view.locator('.semantic_status_table tr').filter({ hasText: title }).locator('td').last()
    const icon = (name: string) => view.locator('.semantic_status_action').filter({ has: page.locator(`.mdi-${name}`) }).locator('button')
    await expect(row('データの作成')).toHaveText('止まっています')
    await expect(row('作ったデータ')).toContainText('文 0件')

    await icon('play').hover()
    await expect(page.locator('.v-tooltip .v-overlay__content').filter({ hasText: '自分の記録の意味検索用データ' }), '開始の説明が出ない').toBeVisible()
    const started = page.waitForResponse((res) => res.url().includes('/api/start_semantic_cache'), { timeout: 30000 })
    await icon('play').click()
    expect((await (await started).json() as { errors: unknown[] }).errors).toEqual([])
    await expect(row('データの作成')).toHaveText('作成中')
    await expect(icon('stop'), '作成中なのに停止が押せない').toBeEnabled()

    // 自動では変わらないので、再取得を押して確かめる
    await expect(async () => {
      await icon('reload').click({ timeout: 5000 })
      await expect(row('データの作成')).toHaveText('止まっています', { timeout: 2000 })
    }, '作り終わらない').toPass({ timeout: 120000, intervals: [1000] })
    await expect(row('作ったデータ'), '作ったのに数が増えていない').not.toContainText('文 0件')
    await expect(icon('play')).toBeEnabled()
  })

  test('rykv: 作る前は未作成の件数が出て、作った後は記録が出る。期間の絞り込みも使える', async ({ page }) => {
    // 前の試行で作ったデータが残っていると「作る前」を確かめられない。サーバは動いたままで消せる
    runSampleServerCommand('clear_cache', 'semantic', SAMPLE_USER_ID)
    // 試験用のモデルの近さに意味は無いので、下限を外して全部出す
    await applySemanticMinScore(page, '-1')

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
    await expect(page.locator('.kyou_in_list').first(), '記録が一覧に出ない').toBeVisible({ timeout: 30000 })

    // 並び順を選んでいない列は、「意味」にしただけで近い順になる
    expect(after.query.sort_type, '「意味」なのに近い順でない').toBe('semantic_score')
    const scores = after.kyous.map((kyou) => after.semantic_scores[kyou.id])
    expect(scores, '近さの大きい順でない').toEqual([...scores].sort((a, b) => b - a))

    // 並び順のアイコンで選ぶと、検索し直しても、その順のままになる
    const sort_button = page.locator('.kyou_list_view_sort_button').first()
    await expect(sort_button).toHaveAttribute('aria-label', /近い順/)
    await sort_button.click()
    await expect(sort_button).toHaveAttribute('aria-label', /関連日時/)
    const by_time = await searchFromSidebar(page)
    expect(by_time.query.sort_type, '選んだ並び順が検索条件に入っていない').toBe('related_time_desc')
    const times = by_time.kyous.map((kyou) => Date.parse(kyou.related_time))
    expect(times, '一覧が日時順でない').toEqual([...times].sort((a, b) => b - a))

    // 今月の期間を指定する。サンプルの記録は過去のものなので、期間で先に絞られていれば1件も残らない
    const period = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await period.scrollIntoViewIfNeeded()
    await period.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    const in_period = await searchFromSidebar(page)
    expect(in_period.query.semantic_text, '期間を指定したら「意味」の条件が消えた').toBe('旅行の -計画')
    expect(in_period.query.calendar_start_time, '期間の条件が送られていない').not.toBeNull()
    expect(in_period.kyous, '期間の外の記録が出た').toHaveLength(0)

    // 下限を上げると、届かない記録は出ない
    await applySemanticMinScore(page, '1')
    await navigateToRykv(page)
    await period.uncheck()
    const above = await searchFromSidebar(page)
    expect(above.query.sort_type, '開き直すと、選んだ並び順が戻った').toBe('related_time_desc')
    expect(above.kyous.length, '設定した下限が検索に反映されていない').toBeLessThan(after.kyous.length)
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
    expect((await searchFromSidebar(page)).query).toMatchObject({ semantic_text: 'サンプル', sort_type: 'semantic_score' })

    await modes.locator('button').filter({ hasText: 'And' }).click()
    const words = await searchFromSidebar(page)
    expect(words.query.semantic_text, 'And へ戻したのに「意味」のまま').toBeNull()
    expect(words.query.words).toEqual(['サンプル'])
    expect(words.query.words_and).toBe(true)
    expect(words.query.sort_type, '「意味」をやめたのに近い順のまま').toBe('related_time_desc')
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
    expect(result.query.sort_type, '「意味」なのに近い順でない').toBe('semantic_score')
  })

  test.describe('似た記録', () => {
    // 応答を差し替えるので、サービスワーカーを通さない
    test.use({ serviceWorkers: 'block' })
    test.beforeAll(() => {
      if (sampleUrl !== '' && sampleHome !== '') {
        runSampleServerCommand('generate_semantic_cache', SAMPLE_USER_ID)
      }
    })

    test('rykv: 「類似」に URL を貼ると、その記録を起点に探す。無い ID では、全部の記録を返さない', async ({ page }) => {
      const searches = await recordSimilarSearches(page)
      await navigateToRykv(page)
      await enableKeyword(page)
      const sidebar = page.locator('.rykv_query_editor_sidebar')
      const modes = sidebar.locator(SEARCH_LOGIC)
      await expect(modes.locator('button')).toHaveText([/And/, /Or/, /意味/, /類似/])
      const origin = (await searchFromSidebar(page)).kyous[0].id

      await modes.locator('button').filter({ hasText: '類似' }).click()
      const field = sidebar.locator('.keyword_query_similar_kyou_id input')
      await field.fill(`${sampleUrl}/kyou?kyou_id=${origin}`)
      await field.press('Enter')
      await expect(field, 'URL から ID だけが残らない').toHaveValue(origin)
      const found = await searchFromSidebar(page)
      expect(found.query).toMatchObject({ similar_kyou_id: origin, semantic_text: null, words: null })
      expect(found.kyous.length, '似た記録が1件も出ない').toBeGreaterThan(0)
      expect(found.kyous.map((kyou) => kyou.id), '起点の記録が結果に入っている').not.toContain(origin)

      await field.fill('no-such-kyou')
      await field.press('Enter')
      const missing = await searchFromSidebar(page)
      expect(missing.query.similar_kyou_id).toBe('no-such-kyou')
      expect(missing.kyous, '起点が見つからないのに記録が出た').toHaveLength(0)

      // 「意味」へ替えたとき、ID を文として探さない
      await modes.locator('button').filter({ hasText: '意味' }).click()
      const semantic = await searchFromSidebar(page)
      expect(semantic.query.similar_kyou_id).toBeNull()
      expect(semantic.query.semantic_text).not.toContain('no-such-kyou')
      expect(searches.length).toBeGreaterThan(0)
    })

    for (const [name, viewport] of [['PC', { width: 1280, height: 800 }], ['スマートフォン', { width: 390, height: 800 }]] as const) {
      test(`rykv: 右クリックの「類似検索」で右端に列が開き、その列からもう一度探せる（${name} の幅）`, async ({ page }) => {
        await navigateToRykv(page)
        const searches = await recordSimilarSearches(page)
        await page.setViewportSize(viewport)
        const columns = page.locator('.kyou_list_view_card_wrap')
        const saved_querys = async () => JSON.parse(await page.evaluate(() => window.localStorage.getItem('rykv_find_kyou_querys') ?? '[]')) as Record<string, unknown>[]
        await expect(columns).toHaveCount(1)
        const first_query = (await saved_querys())[0]

        await chooseSimilar(page, columns.first().locator('.kyou_in_list').first())
        await expect(columns, '列が増えない').toHaveCount(2)
        const opened_rows = columns.nth(1).locator('.kyou_in_list')
        await expect(opened_rows.first(), '見つかった記録が列に出ない').toBeVisible({ timeout: 30000 })
        await expect(columns.nth(1), '開いた列が画面の外にある').toBeInViewport({ ratio: 0.5 })
        expect(searches, '1回より多く検索した').toHaveLength(1)
        expect(searches[0].query, '期間・タグ・件数で絞っている').toMatchObject({
          calendar_start_time: null, calendar_end_time: null, tags: null, reps: null,
          semantic_top_k: null, semantic_max_per_text: null, sort_type: 'semantic_score',
        })

        // 開いた列の記録で、もう一度探す。前の2つの列は残る
        await chooseSimilar(page, opened_rows.nth(1))
        await expect(columns).toHaveCount(3)
        await expect(columns.nth(2).locator('.kyou_in_list').first()).toBeVisible({ timeout: 30000 })
        expect(searches).toHaveLength(2)
        expect(searches[1].query.similar_kyou_id).not.toBe(searches[0].query.similar_kyou_id)
        expect(searches[1].ids, '起点の記録が結果に入っている').not.toContain(searches[1].query.similar_kyou_id)

        // 同じ記録でもう一度選んでも、列は増えず検索もしない
        await chooseSimilar(page, columns.first().locator('.kyou_in_list').first())
        await expect(columns.nth(1), '開いてある列へ移らない').toBeInViewport({ ratio: 0.5 })
        await expect(columns).toHaveCount(3)
        expect(searches).toHaveLength(2)

        const querys = await saved_querys()
        expect(querys.map((query) => query.similar_kyou_id ?? null), '列の条件が保存されていない')
          .toEqual([null, searches[0].query.similar_kyou_id, searches[1].query.similar_kyou_id])
        expect(querys[0], '元の列の検索条件が変わった').toEqual(first_query)
      })
    }

    for (const [name, viewport] of [['PC', { width: 1280, height: 800 }], ['スマートフォン', { width: 390, height: 800 }]] as const) {
      test(`mi: 「類似検索」はダイアログで開く。一覧からたどれて、戻る操作で前の一覧へ戻れる（${name} の幅）`, async ({ page }) => {
        await navigateToMi(page)
        const searches = await recordSimilarSearches(page)
        const columns = page.locator('.kyou_list_view_card_wrap')
        const task_rows = columns.first().locator('.kyou_in_list')
        // サンプルのタスクは終わったものだけなので、終わったタスクも出す
        await page.locator('.mi_query_editor_sidebar .v-select').filter({ hasText: 'チェック状態' }).click()
        await page.locator('.v-overlay--active .v-list-item').filter({ hasText: 'すべて' }).click()
        await searchFromSidebar(page)
        await expect(task_rows.first()).toBeVisible({ timeout: 30000 })
        const querys = () => page.evaluate(() => window.localStorage.getItem('mi_find_kyou_querys'))
        const querys_before = await querys()
        expect(querys_before, 'タスクの列の条件が保存されていない').not.toBeNull()
        await page.setViewportSize(viewport)

        await clickContextMenuItemOn(page, task_rows.first(), '類似検索')
        const dialog = page.locator('.kyou-list-view-dialog')
        const rows = dialog.locator('.kyou_in_list')
        await expect(rows.first(), '見つかった記録が一覧に出ない').toBeVisible({ timeout: 30000 })
        expect(searches).toHaveLength(1)
        expect(searches[0].query, 'タスクだけ、または期間・タグ・件数で絞っている').toMatchObject({
          for_mi: false, calendar_start_time: null, calendar_end_time: null, tags: null, reps: null,
          semantic_top_k: null, semantic_max_per_text: null, sort_type: 'semantic_score',
        })
        const box = (await dialog.boundingBox())!
        expect(box.x, '画面の左にはみ出している').toBeGreaterThanOrEqual(0)
        expect(box.x + box.width, '画面の右にはみ出している').toBeLessThanOrEqual(viewport.width)

        // 途中まで送ってから、一覧の記録でもう一度探す。ダイアログは増えない
        const list = dialog.locator('.kyou_list_view')
        await list.evaluate((element) => { element.scrollTop = 400 })
        const scrollTop = () => list.evaluate((element) => Math.round(element.scrollTop))
        await expect.poll(scrollTop).toBeGreaterThan(300)
        // 見えていない行を選ぶと、Playwright が一覧を動かす。比べるのは、選んだときの位置
        const menu_item = await openSimilarMenu(page, rows.nth(3))
        const chosen_scroll_top = await scrollTop()
        expect(chosen_scroll_top, '一覧が先頭に戻っていて、位置を確かめられない').toBeGreaterThan(0)
        await menu_item.click()
        await expect.poll(() => searches.length, { timeout: 30000 }).toBe(2)
        const back = dialog.locator('.kyou_list_view_dialog_back')
        await expect(back, '戻るボタンが出ない').toBeVisible()
        await expect(dialog, '一覧のダイアログが増えた').toHaveCount(1)
        expect(searches[1].query.similar_kyou_id).not.toBe(searches[0].query.similar_kyou_id)

        // 戻ると、探し直さずに前の一覧の同じ所が出る。もう一度戻ると閉じる
        await page.evaluate(() => window.history.back())
        await expect(back).toHaveCount(0)
        await expect.poll(scrollTop, { message: '前に見ていた位置へ戻らない' }).toBe(chosen_scroll_top)
        expect(searches, '戻っただけで探し直した').toHaveLength(2)
        await page.evaluate(() => window.history.back())
        await expect(dialog).toHaveCount(0)
        expect(new URL(page.url()).pathname, 'ダイアログを閉じるだけのはずが、画面を移った').toBe('/mi')
        expect(await querys(), '列が増えた、または条件が変わった').toBe(querys_before)
      })
    }

    test('単独の記録の画面でも、「類似検索」はその場のダイアログで開く', async ({ page }) => {
      await navigateToRykv(page)
      const origin = (await searchFromSidebar(page)).kyous[0].id
      const searches = await recordSimilarSearches(page)
      await page.goto(`/kyou?kyou_id=${origin}`, { waitUntil: 'domcontentloaded' })
      await expect(page.locator('.kyou_related_time').first()).toBeVisible({ timeout: 60000 })
      await clickContextMenuItemOn(page, page.locator('.kyou_related_time').first(), '類似検索')
      const dialog = page.locator('.kyou-list-view-dialog')
      await expect(dialog.locator('.kyou_in_list').first(), '見つかった記録が一覧に出ない').toBeVisible({ timeout: 30000 })
      expect(searches.map((search) => search.query.similar_kyou_id)).toEqual([origin])
      expect(new URL(page.url()).pathname, '画面を移った').toBe('/kyou')
      await page.evaluate(() => window.history.back())
      await expect(dialog).toHaveCount(0)
    })

    test('rykv: 関連情報の「内容が似ている」は、選んだ記録を起点に探す', async ({ page }) => {
      const searches = await recordSimilarSearches(page)
      await page.route('**/api/get_application_config', async (route) => {
        const response = await route.fetch()
        const json = await response.json() as { application_config: Record<string, unknown> }
        json.application_config.ryuu_json_data = [{
          name: '', queries: [{
            id: 'similar', title: '似た記録', prefix: '', suffix: '', predicate: { logic: 'AND', predicates: [] },
            related_time_match_type: 'similar_to_target', find_kyou_query: null, find_duration_hour: 1,
          }],
        }]
        await route.fulfill({ response, json })
      })
      await navigateToRykv(page)
      const rows = page.locator('.kyou_in_list')
      await page.locator('header .mdi-file-document').first().click()
      for (const nth of [0, 1]) {
        const before = searches.length
        await rows.nth(nth).click({ position: { x: 5, y: 5 } })
        await expect.poll(() => searches.length, { timeout: 30000, message: '似た記録を探していない' }).toBe(before + 1)
      }
      expect(searches[1].query).toMatchObject({ calendar_start_time: null, calendar_end_time: null, semantic_top_k: 1 })
      expect(searches[1].query.similar_kyou_id, '前に選んだ記録のまま探している').not.toBe(searches[0].query.similar_kyou_id)
      await expect(page.locator('.ryuu_views'), '似た記録の行が出ない').toContainText('似た記録')
    })
  })
})
