import { test, expect, type Locator, type Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { clickContextMenuItem, makeUniqueLabel, MENU, navigateToRudbeckia, openRudbeckiaFabMenu } from './crud-helpers'
import { RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND } from '@/pages/views/rudbeckia-page-kind'

/**
 * ポート（開発コード rudbeckia）。
 *
 * 背景とFABだけの1画面で、ライフログビュー / タスク / 実行中 / ダッシュボードを
 * フローティングウィンドウとして開ける。
 *
 * ここで一番重要な検証は「ホストしたビューのアプリバーとサイドバーが
 * ウィンドウの中に収まっているか」。Vuetify の入れ子レイアウト
 * (vuetify/lib/composables/layout.js:211) が働いていないと position: fixed のまま
 * 画面最上部へ飛ぶので、ダイアログの矩形からはみ出す。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

const PAGE_DIALOG = '.gkill-floating-dialog.rudbeckia-page-dialog'

const SCREEN_MENU = {
  rykv: /^\s*ライフログビュー\s*$/,
  mi: /^\s*タスク\s*$/,
  playing: /^\s*実行中\s*$/,
  dashboard: /^\s*ダッシュボード\s*$/,
}

/** ＋メニューの「画面」グループから1枚開く */
async function openScreenWindow(page: Page, label: RegExp): Promise<void> {
  const before = await page.locator(PAGE_DIALOG).count()
  await openRudbeckiaFabMenu(page)
  await clickContextMenuItem(page, label)
  await expect(page.locator(PAGE_DIALOG)).toHaveCount(before + 1)
}

/** ＋メニューの「記録」グループのメモ帳から1件足す */
async function addRecordFromFab(page: Page, label: string): Promise<void> {
  await openRudbeckiaFabMenu(page)
  await clickContextMenuItem(page, MENU.kftl)

  const textarea = page.locator('textarea.kftl_text_area').first()
  await expect(textarea, 'メモ帳が開かない').toBeVisible({ timeout: 30000 })
  await textarea.fill(label)
  await expect(textarea).toHaveValue(label, { timeout: 15000 })
  const save_button = page.locator('button').filter({ hasText: /保存/ }).first()
  await expect(save_button).toBeEnabled({ timeout: 30000 })
  await save_button.click()
  await expect(textarea, '保存が完了しない').toHaveValue('', { timeout: 60000 })
}

/** 列の初期検索が終わるまで待つ。実行中に足すと結果の書き戻しで消える */
async function waitForWindowReady(dialog: Locator): Promise<void> {
  await expect(
    dialog.locator('[data-gkill-view-ready="true"]'),
    '列の準備が終わらない',
  ).toBeAttached({ timeout: 60000 })
}

test.describe('ポート', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(180000)
    await loginAsAdmin(page)
    await navigateToRudbeckia(page)
  })

  test('4つの画面をウィンドウとして開ける', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)
    await openScreenWindow(page, SCREEN_MENU.mi)
    await openScreenWindow(page, SCREEN_MENU.playing)
    await openScreenWindow(page, SCREEN_MENU.dashboard)

    await expect(page.locator(PAGE_DIALOG), '4枚そろっていない').toHaveCount(4)
  })

  // 種類ごとの slot_index は保存キーを分けるためのもので、4種類とも 0 になる。
  // ずらす量をそれで決めると4枚が完全に重なって1枚に見える
  test('複数のウィンドウは重ならないようにずれて開く', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)
    await openScreenWindow(page, SCREEN_MENU.mi)

    const first = await page.locator(PAGE_DIALOG).nth(0).boundingBox()
    const second = await page.locator(PAGE_DIALOG).nth(1).boundingBox()
    expect(first, '1枚目の矩形が取れない').not.toBeNull()
    expect(second, '2枚目の矩形が取れない').not.toBeNull()

    const moved = Math.abs(second!.x - first!.x) + Math.abs(second!.y - first!.y)
    expect(moved, '2枚目が1枚目とぴったり重なっている').toBeGreaterThan(0)
  })

  /**
   * 同じ画面を並べられる。列の検索条件とスクロール位置の保存キーは
   * `slot_index` 由来の枝番で分けてあるので、2枚目が1枚目を上書きしない
   * （slot 0 は従来キーそのまま＝単独ページと同じ列を引き継ぐ）。
   */
  test('同じ画面を2枚並べられる', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)
    await openScreenWindow(page, SCREEN_MENU.rykv)

    await expect(page.locator(PAGE_DIALOG), '同じ画面が2枚開けない').toHaveCount(2)
  })

  // ライフログビュー1枚で数十万件の配列を持ちうるので、無制限にはしない。
  // 上限では新しく開かず、その種類の最前面へフォーカスを移す
  test('同じ画面は上限を超えて増えない', async ({ page }) => {
    for (let i = 0; i < RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND; i++) {
      await openScreenWindow(page, SCREEN_MENU.rykv)
    }

    await openRudbeckiaFabMenu(page)
    await clickContextMenuItem(page, SCREEN_MENU.rykv)

    await expect(
      page.locator(PAGE_DIALOG),
      '上限を超えてウィンドウが増えている',
    ).toHaveCount(RUDBECKIA_PAGE_DIALOG_MAX_COUNT_PER_KIND)
  })

  test('ホストしたビューのアプリバーがウィンドウの中に収まる', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)

    const dialog = page.locator(PAGE_DIALOG).first()
    const app_bar = dialog.locator('.v-app-bar').first()
    await expect(app_bar, 'ホストしたビューのアプリバーが見つからない').toBeVisible({ timeout: 30000 })

    const dialog_box = await dialog.boundingBox()
    const app_bar_box = await app_bar.boundingBox()
    expect(dialog_box, 'ウィンドウの矩形が取れない').not.toBeNull()
    expect(app_bar_box, 'アプリバーの矩形が取れない').not.toBeNull()

    // 入れ子レイアウトが働いていないと position: fixed のまま画面最上部(y≈0)へ飛ぶ。
    // 収まっていれば必ずウィンドウの上端より下に居る
    expect(
      app_bar_box!.y,
      'アプリバーがウィンドウの外（画面最上部）に描かれている＝入れ子レイアウトが働いていない',
    ).toBeGreaterThanOrEqual(dialog_box!.y - 1)
    expect(
      app_bar_box!.x,
      'アプリバーがウィンドウの左外にはみ出している',
    ).toBeGreaterThanOrEqual(dialog_box!.x - 1)
    expect(
      app_bar_box!.width,
      'アプリバーがウィンドウより広い（画面幅で描かれている）',
    ).toBeLessThanOrEqual(dialog_box!.width + 1)
  })

  test('ホストしたビューは自前のFABを出さない', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)

    const dialog = page.locator(PAGE_DIALOG).first()
    await expect(
      dialog.locator('.position-fixed'),
      'ウィンドウの中にFABが残っている（ポートのFABと重なる）',
    ).toHaveCount(0)
  })

  // FABはポートで唯一の操作導線。ウィンドウ(z-index 1100+)に覆われると
  // 記録の追加も画面の追加もできなくなる
  test('ウィンドウを開いてもFABは押せる', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)
    await openScreenWindow(page, SCREEN_MENU.dashboard)

    const fab = page.locator('.position-fixed-rudbeckia button, .position-fixed-rudbeckia .v-btn').first()
    // force を付けない = 実際にクリックが届くことの確認
    await fab.click()
    await expect(
      page.locator('.v-menu .v-list-item').first(),
      'ウィンドウに覆われてFABが押せない',
    ).toBeVisible({ timeout: 15000 })
  })

  /**
   * リサイズハンドルはダイアログの右下隅に後付けされる `<div>`。
   * ホストしたビューは Vuetify の入れ子レイアウトで z-index 900 台を占めるので、
   * ハンドルの z-index が小さいと**隅がビューに覆われてつまめない**。
   */
  for (const [kind, label] of Object.entries(SCREEN_MENU)) {
    test(`ウィンドウの右下をつまんで大きさを変えられる（${kind}）`, async ({ page }) => {
      await openScreenWindow(page, label)

      const dialog = page.locator(PAGE_DIALOG).first()
      const before = await dialog.boundingBox()
      expect(before, 'ウィンドウの矩形が取れない').not.toBeNull()

      const handle = dialog.locator('.gkill-floating-dialog__resize-handle')
      await expect(handle, 'リサイズハンドルが無い').toHaveCount(1)
      const handle_box = await handle.boundingBox()
      expect(handle_box, 'リサイズハンドルの矩形が取れない').not.toBeNull()

      const center = { x: handle_box!.x + handle_box!.width / 2, y: handle_box!.y + handle_box!.height / 2 }
      const topmost = await page.evaluate((point) => {
        const el = document.elementFromPoint(point.x, point.y)
        return el ? String(el.className) : ''
      }, center)
      expect(topmost, 'リサイズハンドルがホストした画面に覆われている').toContain('resize-handle')

      await page.mouse.move(center.x, center.y)
      await page.mouse.down()
      await page.mouse.move(center.x - 200, center.y - 150, { steps: 10 })
      await page.mouse.up()

      const after = await dialog.boundingBox()
      expect(after!.width, '幅が縮んでいない').toBeLessThan(before!.width - 50)
      expect(after!.height, '高さが縮んでいない').toBeLessThan(before!.height - 50)
    })
  }

  test('×で閉じられる', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.mi)

    const dialog = page.locator(PAGE_DIALOG).first()
    await dialog.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()

    await expect(page.locator(PAGE_DIALOG), '×で閉じられない').toHaveCount(0)
  })

  /**
   * ポートの本題。並べた画面のあいだで変更が伝わること。
   *
   * ポートのFABから追加した記録は `rudbeckia-page` を発生元として配られるので、
   * どのウィンドウも「自分が出したもの」とは見なさず受け取る。
   */
  test('FABから追加した記録が開いている画面へ出る', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)

    const dialog = page.locator(PAGE_DIALOG).first()
    await waitForWindowReady(dialog)

    const label = makeUniqueLabel('ポート伝播')
    await addRecordFromFab(page, label)

    await expect(
      dialog.getByText(label, { exact: false }).first(),
      'ポートで追加した記録が開いている画面へ届いていない',
    ).toBeVisible({ timeout: 60000 })
  })

  /**
   * ダイアログの中身は「カード1枚」を前提にした App.vue の子孫セレクタ
   * `.gkill-floating-dialog__body .v-card { display:flex; overflow:auto }` が、
   * 一覧の各行が描く v-card（kmemo-view.vue など）にまで適用されると、
   * 行が1つずつ独立したスクロール領域になって単独ページと形が変わる。
   * ここに載っているのは画面まるごとなので、中の v-card は Vuetify のデフォルトへ戻す。
   */
  test('一覧の記録は行ごとにスクロールしない（単独ページと同じ）', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)

    const dialog = page.locator(PAGE_DIALOG).first()
    await waitForWindowReady(dialog)

    const label = makeUniqueLabel('ポート行スクロール')
    await addRecordFromFab(page, label)

    // 行の中身は型ごとのビュー（kmemo-view.vue など）が描く v-card。
    // 調べるのは、いま足した記録の行。最初に見えた行だと、足した記録が一覧に入るときに作り直されて、
    // 画面から外れた要素の（空の）値を読むことがある。toHaveCSS は、作り直されても探し直す
    const row_card = dialog.locator('.kyou_view_root').filter({ hasText: label }).locator('.v-card').first()
    await expect(row_card, '一覧に行が出ない').toBeVisible({ timeout: 60000 })

    await expect(row_card, '行が縦スクロールできてしまっている').toHaveCSS('overflow-y', 'hidden')
    await expect(row_card, '行が横スクロールできてしまっている').toHaveCSS('overflow-x', 'hidden')
  })

  /**
   * 上の一括リセットは集計ビュー(Dnote)のルートにも適用される（あれも v-card）。
   * Dnote は fill_height のとき「自分が flex column の入れ物になって残り高さを
   * 集計リストへ配る」作りなので、display:block へ戻されると
   * `.dnote-scroll-wrap` までの height:100% の連なりが途中で auto になり、
   * flex-basis:0 の集計リスト区画が高さ0になる。
   * 集計項目とグラフは自然高さのまま残るので気付きにくい。
   */
  test('集計ビューの集計リスト区画が高さ0にならない', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)

    const dialog = page.locator(PAGE_DIALOG).first()
    await waitForWindowReady(dialog)

    await dialog.locator('button:has(.mdi-file-chart-outline)').first().click()

    const dnote = dialog.locator('.dnote_view').first()
    await expect(dnote, '集計ビューが出ない').toBeAttached({ timeout: 60000 })
    expect(
      await dnote.evaluate((el) => getComputedStyle(el).display),
      '集計ビューが display:block に戻されている＝中で高さを配れない',
    ).toBe('flex')

    // 高さ0の要素は boundingBox() が null になるので矩形を直接測る
    expect(
      await dialog.locator('.dnote_list_table_root').first()
        .evaluate((el) => el.getBoundingClientRect().height),
      '集計リストの区画が高さ0になっている',
    ).toBeGreaterThan(0)
  })

  test('Escapeで最前面のウィンドウが閉じる', async ({ page }) => {
    await openScreenWindow(page, SCREEN_MENU.rykv)
    await openScreenWindow(page, SCREEN_MENU.mi)

    await page.keyboard.press('Escape')

    await expect(page.locator(PAGE_DIALOG), 'Escapeで1枚だけ閉じない').toHaveCount(1)
  })
})

/**
 * 列の読み込み中に1枚閉じても、残りのウィンドウまで閉じないこと。
 *
 * 読み込み中の表示（Vuetify のオーバーレイ）は、画面が戻ろうとすると、それを取り消させる。
 * ウィンドウを閉じるための history.go(-1) を vue-router が受け取ると、取り消すためにもう1回 go(-1) を呼び、
 * 残りのウィンドウまで閉じる。router/index.ts が、vue-router より先にダイアログの履歴の処理を登録して防いでいる。
 */
test.describe('ポート（読み込み中に閉じる）', () => {
  // Service Worker を通る要求は page.route で止められない
  test.use({ serviceWorkers: 'block' })

  // go_count は、閉じるために画面が呼ぶ history.go の回数
  const close_operations: Array<{ name: string, go_count: number, close: (page: Page) => Promise<unknown> }> = [
    { name: 'Escape', go_count: 1, close: (page) => page.keyboard.press('Escape') },
    { name: '×', go_count: 1, close: (page) => page.locator(PAGE_DIALOG).last().locator('.gkill-floating-dialog__header .mdi-close').click() },
    { name: 'ブラウザの戻る', go_count: 0, close: (page) => page.goBack({ waitUntil: 'commit' }) },
  ]

  for (const operation of close_operations) {
    test(`読み込み中に${operation.name}で閉じると、1枚だけ閉じる`, async ({ page }) => {
      test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
      test.setTimeout(180000)
      // 画面が呼んだ go の回数を数える。1枚閉じるのに2回以上戻っていたら、残りも閉じる
      await page.addInitScript(() => {
        const counter = window as unknown as { __go_count: number }
        counter.__go_count = 0
        const original_go = history.go.bind(history)
        history.go = (delta?: number) => {
          counter.__go_count++
          original_go(delta)
        }
      })
      await loginAsAdmin(page)
      await navigateToRudbeckia(page)

      // 検索の応答を返さず、読み込み中のままにする
      let release: () => void = () => undefined
      const released = new Promise<void>((resolve) => { release = resolve })
      await page.route('**/api/get_kyous', async (route) => {
        await released
        await route.continue()
      })

      await openScreenWindow(page, SCREEN_MENU.rykv)
      await openScreenWindow(page, SCREEN_MENU.mi)
      await expect(
        page.locator(PAGE_DIALOG).last().locator('.v-overlay--active.v-overlay--contained').first(),
        '読み込み中の表示が出ていない',
      ).toBeAttached({ timeout: 30000 })
      // 2枚とも履歴に積まれてから閉じる
      await expect.poll(() => page.evaluate(() => (history.state as Record<string, unknown>).__gkillDlgDepth)).toBe(2)
      await page.evaluate(() => { (window as unknown as { __go_count: number }).__go_count = 0 })

      await operation.close(page)

      await expect(page.locator(PAGE_DIALOG), '1枚だけ閉じていない').toHaveCount(1)
      const go_count = await page.evaluate(() => (window as unknown as { __go_count: number }).__go_count)
      expect(go_count, '余分に戻っている').toBe(operation.go_count)
      // 読み込みが終わってからも残っている
      release()
      await waitForWindowReady(page.locator(PAGE_DIALOG).first())
      await expect(page.locator(PAGE_DIALOG), '残りのウィンドウまで閉じた').toHaveCount(1)
    })
  }
})
