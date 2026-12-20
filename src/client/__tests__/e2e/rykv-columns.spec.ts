import { test, expect } from '@playwright/test'
import type { Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv, makeUniqueLabel, searchByKeyword,
  clickSidebarSearchButton, expectPageToContainText,
} from './crud-helpers'

/**
 * rykv の複数列×検索。
 *
 * 「検索時の列に検索時の結果が表示される」を固定する。
 * 以前は列のidentity(query_id)が操作のたびに振り直され、さらにサイドバーが
 * 別列のクエリに乗っ取られてquery_idが重複し、検索結果が別の列に
 * 表示されることがあった(列リロード・列削除・別列検索との組み合わせ)。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

/** rykv の列(KyouListView のルート)。左からの位置で取得する */
function column(page: Page, index: number) {
  return page.locator('.kyou_list_view_card_wrap').nth(index)
}

test.describe('rykv columns', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(180000)
    await loginAsAdmin(page)
  })

  test('別列で検索した結果は検索した列だけに反映され、列リロードでも混ざらない', async ({ page }) => {
    // 一覧は仮想スクロールで描画範囲の外の記録が見えないため、
    // 列0も共通プレフィックスで絞ってから列間の独立性を確認する
    const base = makeUniqueLabel('rykv_col')
    const labelA = `${base}_a`
    const labelB = `${base}_b`
    await submitKftlText(page, labelA)
    await submitKftlText(page, labelB)

    await navigateToRykv(page)
    await expectPageToContainText(page, labelB)

    // 列0を共通プレフィックスで絞る(A・Bの2件だけになる)
    await searchByKeyword(page, base)
    await clickSidebarSearchButton(page)
    await expect(column(page, 0), '列0に検索結果が出ない').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 0), '列0に検索結果が出ない').toContainText(labelB, { timeout: 30000 })

    // 2列目を追加し(フォーカスは新しい列へ移る)、labelAだけに絞る
    await page.locator('.rykv_add_column_button').first().click()
    await expect(page.locator('.kyou_list_view_card_wrap'), '2列目が追加されない').toHaveCount(2, { timeout: 15000 })
    await searchByKeyword(page, labelA)
    await clickSidebarSearchButton(page)

    // 検索した列にだけ絞り込みが反映される
    await expect(column(page, 1), '検索した列に結果が出ない').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 1), '検索した列に絞り込みが反映されていない').not.toContainText(labelB, { timeout: 30000 })
    // 検索していない列0は影響を受けない
    await expect(column(page, 0), '検索していない列から記録が消えた').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 0), '検索していない列から記録が消えた').toContainText(labelB, { timeout: 30000 })

    // 列0のリロードは列1の絞り込みに影響しない
    const reloaded = page.waitForResponse((res) => res.url().includes('/api/get_kyous'), { timeout: 30000 })
    await column(page, 0).locator('button:has(.mdi-reload)').first().click()
    await reloaded
    await expect(column(page, 0), 'リロードした列に記録が戻らない').toContainText(labelB, { timeout: 30000 })
    await expect(column(page, 1), '列リロードで別列の絞り込みが失われた').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 1), '列リロードで別列に結果が混ざった').not.toContainText(labelB, { timeout: 30000 })
  })

  test('列を閉じても残った列の検索結果は保たれる', async ({ page }) => {
    const base = makeUniqueLabel('rykv_close')
    const labelA = `${base}_a`
    const labelB = `${base}_b`
    await submitKftlText(page, labelA)
    await submitKftlText(page, labelB)

    await navigateToRykv(page)
    await expectPageToContainText(page, labelB)

    // 列0を共通プレフィックスで絞ってから2列目を作る(仮想スクロールの描画範囲への対策)
    await searchByKeyword(page, base)
    await clickSidebarSearchButton(page)
    await expect(column(page, 0), '列0に検索結果が出ない').toContainText(labelA, { timeout: 30000 })

    await page.locator('.rykv_add_column_button').first().click()
    await expect(page.locator('.kyou_list_view_card_wrap'), '2列目が追加されない').toHaveCount(2, { timeout: 15000 })

    await searchByKeyword(page, labelA)
    await clickSidebarSearchButton(page)
    await expect(column(page, 1), '検索した列に結果が出ない').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 1), '検索した列に絞り込みが反映されていない').not.toContainText(labelB, { timeout: 30000 })

    // 列0を閉じると、絞り込み済みの列がそのまま残る
    await column(page, 0).locator('button:has(.mdi-close)').first().click()
    await expect(page.locator('.kyou_list_view_card_wrap'), '列が閉じない').toHaveCount(1, { timeout: 15000 })
    await expect(column(page, 0), '残った列の検索結果が失われた').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 0), '残った列に別の検索結果が混ざった').not.toContainText(labelB, { timeout: 30000 })
  })

  test('検索中に別列をクリックしても、実行中の検索は中断されず追加検索も発生しない', async ({ page }) => {
    // 列クリック→サイドバーのprops同期の直後に発生する余分なイベントが実際の検索になると、hot reloadデフォルトONでは
    // 実行中の検索をabortして最初からやり直すループになり、実環境(数百rep)では
    // サイドバー全再同期の反復でタブが無反応になる(2026-08-10の回帰)。
    // get_kyousを遅延させて「検索中」を作り、その間に別列をクリックして固定する
    const base = makeUniqueLabel('rykv_click')
    const labelA = `${base}_a`
    const labelB = `${base}_b`
    await submitKftlText(page, labelA)
    await submitKftlText(page, labelB)

    await navigateToRykv(page)
    await expectPageToContainText(page, labelB)

    await searchByKeyword(page, base)
    await clickSidebarSearchButton(page)
    await expect(column(page, 0), '列0に検索結果が出ない').toContainText(labelA, { timeout: 30000 })

    await page.locator('.rykv_add_column_button').first().click()
    await expect(page.locator('.kyou_list_view_card_wrap'), '2列目が追加されない').toHaveCount(2, { timeout: 15000 })
    await searchByKeyword(page, labelA)
    await clickSidebarSearchButton(page)
    await expect(column(page, 1), '検索した列に結果が出ない').toContainText(labelA, { timeout: 30000 })

    // ここから本題: get_kyousを遅延させ、列1の再検索の実行中に列0をクリックする
    let get_kyous_count = 0
    await page.route('**/api/get_kyous', async (route) => {
      get_kyous_count++
      await new Promise((resolve) => setTimeout(resolve, 1500))
      await route.continue()
    })

    const in_flight = page.waitForResponse((res) => res.url().includes('/api/get_kyous'), { timeout: 30000 })
    await column(page, 1).locator('button:has(.mdi-reload)').first().click()
    // 検索中に別列(列0)をクリックしてフォーカスを移す(ボタンの無い左上を突く)
    await column(page, 0).click({ position: { x: 10, y: 10 } })
    await in_flight

    // 実行中だった列1の検索がabortされず、結果がそのまま正しい列に届く
    await expect(column(page, 1), '実行中だった検索の結果が失われた').toContainText(labelA, { timeout: 30000 })
    await expect(column(page, 1), '別列クリックで絞り込みが外れた').not.toContainText(labelB, { timeout: 30000 })
    // 列クリックの直後に発生する余分なイベントが追加の検索になっていない
    expect(get_kyous_count, '列クリックが余計な検索を発火した').toBe(1)
  })

  test('並び順のアイコンで、検索し直さずに並べ替わり、開き直しても残る', async ({ page }) => {
    // 先に書いた記録のほうが関連日時は新しい。関連日時順と作成日時順で並びが逆になる
    const base = makeUniqueLabel('rykv_sort')
    const written_first = `${base}_first`
    const written_later = `${base}_later`
    await submitKftlText(page, `${written_first}\n？2024-02-02 00:00:00`)
    await submitKftlText(page, `${written_later}\n？2024-01-01 00:00:00`)

    await navigateToRykv(page)
    await searchByKeyword(page, base)
    await clickSidebarSearchButton(page)
    const rows = column(page, 0).locator('.kyou_in_list')
    await expect(rows, '2件に絞れていない').toHaveCount(2, { timeout: 30000 })
    await expect(rows.first(), '最初は関連日時の新しい順').toContainText(written_first)
    await expect(column(page, 0).locator('.kyou_sort_time')).toHaveCount(0)

    let get_kyous_count = 0
    page.on('request', (request) => {
      if (request.url().includes('/api/get_kyous')) get_kyous_count++
    })
    const sort_button = column(page, 0).locator('.kyou_list_view_sort_button')
    await expect(sort_button).toHaveAttribute('aria-label', /関連日時/)
    await sort_button.click()
    await expect(sort_button).toHaveAttribute('aria-label', /作成日時/)
    await expect(rows.first(), '作成日時順に並べ替わらない').toContainText(written_later)
    await expect(column(page, 0).locator('.kyou_sort_time'), '並べ替えに使った日時が行に出ない').toHaveCount(2)
    expect(get_kyous_count, '並べ替えで検索し直している').toBe(0)

    await page.reload({ waitUntil: 'domcontentloaded' })
    await expect(rows, '開き直すと条件が消えた').toHaveCount(2, { timeout: 60000 })
    await expect(sort_button, '開き直すと並び順が戻った').toHaveAttribute('aria-label', /作成日時/)
    await expect(rows.first(), 'サーバの並びが手元の並びと違う').toContainText(written_later)

    // 意味検索をしていない列では、更新日時の次は関連日時へ戻る
    await sort_button.click()
    await expect(sort_button).toHaveAttribute('aria-label', /更新日時/)
    await sort_button.click()
    await expect(sort_button).toHaveAttribute('aria-label', /関連日時/)
    await expect(rows.first()).toContainText(written_first)
  })
})
