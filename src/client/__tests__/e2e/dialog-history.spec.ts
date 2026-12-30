import { test, expect, type Locator, type Page } from '@playwright/test'
import { checkGkillServer } from './check-server'
import { loginAsAdmin } from './helpers'
import {
  submitKftlText, navigateToRykv,
  makeUniqueLabel, waitForKyouByText, searchByKeyword,
  clickFabButton, clickContextMenuItem, MENU,
} from './crud-helpers'

/**
 * ダイアログ履歴が必ず守る条件のテスト (案C: history 駆動クローズ)
 *
 * 検証する条件:
 * - ×ボタン/Escape で閉じても、ブラウザバックのスタックに使用済み
 *   エントリが残らない (全ダイアログを閉じた後、戻る1回でページを離れる)
 * - ブラウザバック(①)と×ボタン(②)を混ぜて閉じても同様
 */

let apiReachable = false
test.beforeAll(async () => {
  apiReachable = await checkGkillServer()
  test.skip(!apiReachable, 'gkill server is not running')
})

/**
 * Helper: open history dialog for a record found by text.
 * (view-history.spec.ts と同じ操作。RykvDialogHost 管理のダイアログが開く)
 */
async function openHistoryFor(page: Page, text: string): Promise<boolean> {
  const dialogs = page.locator('.gkill-floating-dialog')
  const before = await dialogs.count()

  // 並列実行だとリスト描画が間に合わないことがあるので、対象が出るまで待つ
  const record = await waitForKyouByText(page, text)
  await record.click({ button: 'right', force: true })

  const historyMenuItem = page.locator('.v-list-item, [role="menuitem"]').filter({ hasText: /履歴|histor/i }).first()
  await expect(historyMenuItem).toBeVisible({ timeout: 15000 })
  await historyMenuItem.click()

  // ダイアログが1枚増えるまで待つ
  await expect(dialogs).toHaveCount(before + 1, { timeout: 15000 })
  return true
}

/**
 * Helper: 最上位のフローティングダイアログを×ボタンで閉じる。
 */
async function close_top_dialogWithX(page: Page): Promise<boolean> {
  const dialogs = page.locator('.gkill-floating-dialog')
  const n = await dialogs.count()
  if (n === 0) return false
  const closeBtn = dialogs.nth(n - 1).locator('.gkill-floating-dialog__header button:has(.mdi-close)').first()
  if (await closeBtn.count() === 0) return false
  await closeBtn.click()
  // popstate 経由の非同期クローズを待つ
  await expect(dialogs).toHaveCount(n - 1, { timeout: 15000 })
  return true
}

test.describe('Dialog History Invariants', () => {
  test.beforeEach(async ({ page }) => {
    test.skip(!apiReachable, 'gkill API not reachable')
    test.setTimeout(120000)
    await loginAsAdmin(page)
  })

  // ×クローズ後、戻る1回でページを離れられる (スタック残無し)
  test('close by X button leaves no back-stack entry', async ({ page }) => {
    const label = makeUniqueLabel('dlg_hist_x')
    await submitKftlText(page, label) // history: [..., /kftl]
    await navigateToRykv(page) //        history: [..., /kftl, /rykv]

    const opened = await openHistoryFor(page, label)
    expect(opened).toBe(true)
    await expect(page.locator('.gkill-floating-dialog').last()).toBeVisible()

    const closed = await close_top_dialogWithX(page)
    expect(closed).toBe(true)
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0, { timeout: 5000 })
    // ダイアログクローズでページ遷移していないこと
    expect(page.url()).toContain('/rykv')

    // 戻る1回で /rykv を離れて /kftl に戻れること (エントリが残っていると /rykv のまま)
    await page.goBack({ waitUntil: 'domcontentloaded' })
    await page.waitForURL(/\/kftl/, { timeout: 15000 })
  })

  // ブラウザバックでダイアログが閉じ、ページには留まる
  test('browser back closes dialog and stays on page', async ({ page }) => {
    const label = makeUniqueLabel('dlg_hist_back')
    await submitKftlText(page, label)
    await navigateToRykv(page)

    const opened = await openHistoryFor(page, label)
    expect(opened).toBe(true)
    await expect(page.locator('.gkill-floating-dialog').last()).toBeVisible()

    await page.goBack({ waitUntil: 'commit' })
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0, { timeout: 15000 })
    expect(page.url()).toContain('/rykv')

    // もう1回戻ると /kftl へ
    await page.goBack({ waitUntil: 'domcontentloaded' })
    await page.waitForURL(/\/kftl/, { timeout: 15000 })
  })

  // ダイアログを閉じる戻るは vue-router に見せないが、別の画面まで戻ったときは見せないと、URL だけ変わって画面が残る
  test('ダイアログを開いたまま別の画面まで一度に戻ると、画面も切り替わる', async ({ page }) => {
    const label = makeUniqueLabel('dlg_hist_jump')
    await submitKftlText(page, label)
    await navigateToRykv(page)
    expect(await openHistoryFor(page, label)).toBe(true)
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(1, { timeout: 15000 })

    // 履歴の長押しで2つ前を選んだのと同じ
    await page.evaluate(() => history.go(-2))

    await page.waitForURL(/\/kftl/, { timeout: 15000 })
    await expect(page.locator('textarea.kftl_text_area').first(), 'URL だけ変わって画面が切り替わっていない').toBeVisible({ timeout: 30000 })
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0)
  })

  // ①バック ②× ③Escape を混ぜて開閉してもスタックが残らない (報告された再現手順)
  test('mixing back / X / Escape closes leaves clean back-stack', async ({ page }) => {
    const label = makeUniqueLabel('dlg_hist_mix')
    await submitKftlText(page, label)
    await navigateToRykv(page)

    // 1回目: ブラウザバックで閉じる (①)
    let opened = await openHistoryFor(page, label)
    expect(opened).toBe(true)
    await page.goBack({ waitUntil: 'commit' })
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0, { timeout: 15000 })
    expect(page.url()).toContain('/rykv')

    // 2回目: ×ボタンで閉じる (②)
    opened = await openHistoryFor(page, label)
    expect(opened).toBe(true)
    const closed = await close_top_dialogWithX(page)
    expect(closed).toBe(true)
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0, { timeout: 5000 })
    expect(page.url()).toContain('/rykv')

    // 3回目: Escape で閉じる
    opened = await openHistoryFor(page, label)
    expect(opened).toBe(true)
    await page.keyboard.press('Escape')
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(0, { timeout: 15000 })
    expect(page.url()).toContain('/rykv')

    // 混在開閉の後でも、戻る1回で /kftl に戻れること
    await page.goBack({ waitUntil: 'domcontentloaded' })
    await page.waitForURL(/\/kftl/, { timeout: 15000 })
  })

  // 複数ダイアログを開いたまま APP_BAR プルダウンで別ページへ遷移できること
  // (reset_dialog_history の popstate 会計バグ回帰テスト: go(-N) は popstate 1回)
  test('app bar pulldown navigates away while multiple dialogs are open', async ({ page }) => {
    // 2件に共通の一意な語で絞ってから開く。一覧は仮想スクロールなので、並列に走る他のテストの記録に
    // 押し出されると、先に作った記録が描画範囲から外れる（2026-09-28 のフルランで1回失敗した）
    const token = makeUniqueLabel('dlg_nav')
    const label1 = `${token}_1`
    const label2 = `${token}_2`
    await submitKftlText(page, label1)
    await submitKftlText(page, label2)
    await navigateToRykv(page)
    await searchByKeyword(page, token)

    // ダイアログを1枚ずつ確実に開く (2枚目を1枚目の上に開く競合を避けるため、
    // 各段階で枚数の確定を待ってから次へ進める)
    expect(await openHistoryFor(page, label1)).toBe(true)
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(1, { timeout: 15000 })
    expect(await openHistoryFor(page, label2)).toBe(true)
    await expect(page.locator('.gkill-floating-dialog')).toHaveCount(2, { timeout: 15000 })

    // APP_BAR タイトルのプルダウンから タスク(mi) を選ぶ
    await page.locator('.v-toolbar-title').first().click()
    // 固定sleepではなくメニューの項目が出るのを待つ（下の toBeVisible が自動でリトライする）
    const item = page.locator('.v-overlay .v-list-item-title').filter({ hasText: /タスク|task/i }).first()
    await expect(item, '画面切替のメニューが出ない').toBeVisible({ timeout: 15000 })
    await item.click()

    // 遷移が実行されること (会計バグがあると /rykv のまま止まる)
    await page.waitForURL(/\/mi/, { timeout: 15000 })
  })

  // 閉じ方（×・Escape・戻る）はそれぞれ別の道を通るので、1つでもつなぎ忘れると、そこだけ入力が消える
  test('入力した内容があるまま閉じようとすると、× でも Escape でも戻るでも、閉じる前に確認する', async ({ page }) => {
    await navigateToRykv(page)
    const dialogs = page.locator('.gkill-floating-dialog')
    const confirm = page.locator('.confirm-discard-changes-dialog')
    const add_dialog = page.locator('.gkill-floating-dialog:not(.confirm-discard-changes-dialog)')
    const open_add_dialog = async (): Promise<void> => {
      await clickFabButton(page)
      await clickContextMenuItem(page, MENU.addURLog)
      await expect(add_dialog, 'ブックマークの追加ダイアログが開かない').toHaveCount(1, { timeout: 15000 })
    }
    const url_field = add_dialog.locator('.v-text-field input').first()

    // 何も入力していなければ、確認せずに閉じる
    await open_add_dialog()
    await page.keyboard.press('Escape')
    await expect(dialogs, '何も入力していないのに閉じない').toHaveCount(0, { timeout: 15000 })

    await open_add_dialog()
    await url_field.click()
    await url_field.fill('https://example.com/unsaved')

    const close_ways: Array<[string, () => Promise<unknown>]> = [
      ['×', () => add_dialog.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()],
      ['Escape', () => page.keyboard.press('Escape')],
      ['戻る', () => page.goBack({ waitUntil: 'commit' })],
    ]
    for (const [name, close] of close_ways) {
      await close()
      await expect(confirm, `${name} で閉じようとしたのに確認が出ない`).toBeVisible({ timeout: 15000 })
      await confirm.getByRole('button', { name: '編集を続ける', exact: true }).click()
      await expect(confirm, `${name} のあと、確認が閉じない`).toHaveCount(0, { timeout: 15000 })
      await expect(url_field, `${name} のあと、入力した内容が消えた`).toHaveValue('https://example.com/unsaved')
    }

    await add_dialog.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()
    await confirm.locator('.confirm-discard-changes-dialog__discard').click()
    await expect(dialogs, '「保存せずに閉じる」を押しても閉じない').toHaveCount(0, { timeout: 15000 })
    expect(page.url(), 'ダイアログと一緒にページまで戻った').toContain('/rykv')
  })

  /**
   * マニュアル（ヘルプ）は本文が丸ごと iframe なので、
   * 本文で起きた pointerdown / focusin は**親のDOMへ一切伝わらない**。
   * ヘッダをつかんだときしか前面化しないと、他のウィンドウの下に潜ったまま
   * マニュアルを読み進められなくなる。
   */
  test('マニュアルは本文をクリックしても前面に来る', async ({ page }) => {
    await navigateToRykv(page)

    // マニュアル → メモ帳 の順に開く。あとから開いたほうが前
    await page.locator('.v-app-bar button:has(.mdi-help-circle-outline)').first().click()
    const manual = page.locator('.gkill-floating-dialog.help-dialog')
    await expect(manual, 'マニュアルが開かない').toBeVisible({ timeout: 15000 })

    const fab = page.locator('.position-fixed button, .position-fixed .v-btn').first()
    await fab.click({ force: true })
    const kftl_item = page.locator('.v-list-item').filter({ hasText: /^\s*メモ帳\s*$/ }).first()
    await expect(kftl_item).toBeVisible({ timeout: 15000 })
    await kftl_item.click()
    const kftl = page.locator('.gkill-floating-dialog.kftl_dialog')
    await expect(kftl, 'メモ帳が開かない').toBeVisible({ timeout: 30000 })

    const z_of = async (locator: typeof manual): Promise<number> =>
      Number(await locator.evaluate((el) => (el as HTMLElement).style.zIndex))

    expect(await z_of(manual), 'あとから開いたメモ帳が前に来ていない')
      .toBeLessThan(await z_of(kftl))

    // マニュアル本文（iframe の中）をクリックする
    const manual_frame = manual.frameLocator('iframe')
    await manual_frame.locator('body').click({ position: { x: 40, y: 40 } })

    await expect
      .poll(async () => (await z_of(manual)) > (await z_of(kftl)), {
        message: 'マニュアルの本文をクリックしても前面に来ない',
        timeout: 15000,
      })
      .toBe(true)
  })

  /**
   * ヘルプの本文（iframe）の URL は、テーマと言語で変わる。開いたままの iframe の URL を差し替えると
   * ブラウザの履歴が1つ増え、設定を閉じるための「戻る」がそちらに使われて、設定が閉じなくなる。
   */
  const settings_changes: Record<string, (page: Page, settings: Locator) => Promise<void>> = {
    'テーマ': async (page, settings) => {
      await settings.getByRole('checkbox', { name: 'ダークテーマ' }).check()
      await expect(page.locator('.help-dialog iframe'), 'ヘルプがダークテーマにならない').toHaveAttribute('src', /theme=dark/)
    },
    '言語': async (page, settings) => {
      await settings.locator('.v-select.select').first().click()
      await page.locator('.v-overlay--active .v-list-item').filter({ hasText: 'English' }).first().click()
      await expect(page.locator('.help-dialog iframe'), 'ヘルプが英語にならない').toHaveAttribute('src', /\/en\//)
    },
  }
  const ways_to_close_settings: Array<[string, (page: Page, settings: Locator) => Promise<unknown>]> = [
    ['×', (_page, settings) => settings.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()],
    ['キャンセル', (_page, settings) => settings.locator('.gkill-dialog-actions button').last().click()],
    ['Escape', (page) => page.keyboard.press('Escape')],
    ['戻る', (page) => page.goBack({ waitUntil: 'commit' })],
  ]

  async function open_help(page: Page): Promise<Locator> {
    await page.locator('.v-app-bar button:has(.mdi-help-circle-outline)').first().click()
    const help = page.locator('.gkill-floating-dialog.help-dialog')
    await expect(help.frameLocator('iframe').locator('h1, h2').first(), 'ヘルプの本文が出ない').toBeVisible({ timeout: 15000 })
    return help
  }
  async function open_settings(page: Page): Promise<Locator> {
    await page.locator('.v-app-bar button:has(.mdi-cog)').first().click()
    const settings = page.locator('.gkill-floating-dialog').filter({ has: page.locator('.gkill_version_info') })
    await expect(settings, '設定が開かない').toBeVisible({ timeout: 15000 })
    return settings
  }

  for (const [change_name, change] of Object.entries(settings_changes)) {
    test(`ヘルプを開いたまま${change_name}を変えても、設定はどの閉じ方でも1回で閉じる`, async ({ page }) => {
      await page.goto('/kftl', { waitUntil: 'domcontentloaded' })
      await navigateToRykv(page) // history: [..., /kftl, /rykv]
      const help = await open_help(page)
      const original_url = await help.locator('iframe').getAttribute('src') ?? ''

      for (const [way, close] of ways_to_close_settings) {
        const settings = await open_settings(page)
        await change(page, settings)
        await expect(help.frameLocator('iframe').locator('h1, h2').first()).toBeVisible({ timeout: 15000 })

        await close(page, settings)
        await expect(settings, `${way} で設定が閉じない`).toHaveCount(0, { timeout: 5000 })
        await expect(help, `${way} でヘルプまで閉じた`).toBeVisible()
        await expect(help.locator('iframe'), `${way} のあと、${change_name}が戻らない`).toHaveAttribute('src', original_url)
      }

      // ヘルプも閉じたら、戻る1回で前の画面へ戻れる（履歴が余っていない）
      await help.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first().click()
      await expect(help).toHaveCount(0, { timeout: 5000 })
      expect(page.url()).toContain('/rykv')
      await page.goBack({ waitUntil: 'domcontentloaded' })
      await page.waitForURL(/\/kftl/, { timeout: 15000 })
    })
  }

  // リンクで進んだ分の履歴は消せないので、1回目の × はヘルプの中を戻す。もう一度押せば閉じる
  test('設定を開いたあとにヘルプの中のリンクを押しても、× を押し直せば設定が閉じる', async ({ page }) => {
    await navigateToRykv(page)
    const help = await open_help(page)
    const settings = await open_settings(page)
    // 設定がヘルプに重なっているので、位置に頼らずリンクそのものを押す
    await help.frameLocator('iframe').locator('a[href^="getting-started.html"]').first().evaluate((link) => (link as HTMLElement).click())
    await expect
      .poll(() => help.locator('iframe').evaluate((el) => (el as HTMLIFrameElement).contentWindow?.location.pathname), { message: 'ヘルプの中で移動しない' })
      .toContain('getting-started')

    const close_button = settings.locator('.gkill-floating-dialog__header button:has(.mdi-close)').first()
    await expect(async () => {
      await close_button.click({ timeout: 1000 })
      await expect(settings).toHaveCount(0, { timeout: 1500 })
    }, '× を押し直しても設定が閉じない').toPass({ timeout: 10000 })
    await expect(help, 'ヘルプまで閉じた').toBeVisible()
  })
})
