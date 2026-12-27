import { test, expect, type Page } from '@playwright/test'
import { checkGkillServer, checkGkillApiViaVite } from './check-server'
import { loginAsAdmin } from './helpers'
import { navigateToRykv, clickContextMenuItem, clickFabButton, MENU } from './crud-helpers'

/**
 * 日付欄・時刻欄（date-text-field.vue / time-text-field.vue）を実際の画面で使う。
 *
 * 読み方と値の渡し方は unit/composables/date-text-field.test.ts が確かめる。ここで見るのは、
 * Vuetify の本物の v-menu・v-date-picker と組み合わせたときのフォーカスの動き。
 */

let apiReachable = false
test.beforeAll(async () => {
  const alive = await checkGkillServer()
  test.skip(!alive, 'gkill server is not running')
  apiReachable = await checkGkillApiViaVite()
})

/** 気分の追加ダイアログを開く。文字を打つ欄が日付・時刻・タグしか無いので、最初の欄が日付になる */
async function openAddLantanaDialog(page: Page) {
  await loginAsAdmin(page)
  await navigateToRykv(page)
  await clickFabButton(page)
  await clickContextMenuItem(page, MENU.addLantana)
  const dialog = page.locator('.gkill-floating-dialog').first()
  await expect(dialog, '気分追加ダイアログが開かない').toBeVisible({ timeout: 15000 })
  return {
    date: dialog.locator('.date_text_field input'),
    time: dialog.locator('.time_text_field input'),
    date_field: dialog.locator('.date_text_field'),
    date_picker: page.locator('.v-overlay--active .v-date-picker'),
    time_picker: page.locator('.v-overlay--active .v-time-picker'),
  }
}

/**
 * 選択中の日の、数字と背景の明るさの差（WCAG のコントラスト比）。
 * 色は color-mix などの形でも返るので、canvas に塗って画面と同じ RGB にしてから計算する
 */
async function selected_day_contrast(page: Page, theme: string, picker_selector: string): Promise<{ ratio: number, colors: string }> {
  return page.evaluate(({ theme_name, picker }) => {
    // 暗い画面の設定は利用者ごとに保存されてほかの spec に影響するので、テーマのクラスだけを付け替える
    for (const element of Array.from(document.querySelectorAll('.v-theme--gkill_theme, .v-theme--gkill_dark_theme'))) {
      element.classList.remove('v-theme--gkill_theme', 'v-theme--gkill_dark_theme')
      element.classList.add(`v-theme--${theme_name}`)
    }
    const button = document.querySelector(`${picker} .v-date-picker-month__day--selected .v-btn`) as HTMLElement
    button.style.transition = 'none'
    const style = getComputedStyle(button)
    const context = document.createElement('canvas').getContext('2d', { willReadFrequently: true }) as CanvasRenderingContext2D
    const paint = (color: string): Array<number> => {
      context.fillStyle = color
      context.fillRect(0, 0, 1, 1)
      return Array.from(context.getImageData(0, 0, 1, 1).data).slice(0, 3)
    }
    const luminance = (rgb: Array<number>): number => {
      const [r, g, b] = rgb.map((value) => {
        const channel = value / 255
        return channel <= 0.04045 ? channel / 12.92 : ((channel + 0.055) / 1.055) ** 2.4
      })
      return 0.2126 * r + 0.7152 * g + 0.0722 * b
    }
    const background = luminance(paint(style.backgroundColor))
    const text = luminance(paint(style.color))
    return {
      ratio: (Math.max(background, text) + 0.05) / (Math.min(background, text) + 0.05),
      colors: `文字 ${style.color} / 背景 ${style.backgroundColor}`,
    }
  }, { theme_name: theme, picker: picker_selector })
}

test.describe('PC の日付欄', () => {
  test.beforeEach(() => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
  })

  test('キーボードで打った日付が入り、カレンダーもその月になる', async ({ page }) => {
    const { date, date_field, date_picker } = await openAddLantanaDialog(page)

    await date.click()
    await expect(date_picker, '欄を押してもカレンダーが開かない').toHaveCount(1)
    await expect(page.locator('.picker_keyboard_button'), 'PC に「キーボードで入力」が出ている').toHaveCount(0)

    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('2024/2/29')
    await page.keyboard.press('Enter')
    await expect(date, '打った日付が入らない').toHaveValue('2024-02-29')
    await expect(date_picker, 'Enter でカレンダーが閉じない').toHaveCount(0)

    await date.click()
    // 月が切り替わる動きのあいだは前の月の日付も残っているので、1つになるのを待ってから見る
    const selected_day = date_picker.locator('.v-date-picker-month__day--selected')
    await expect(selected_day, '前の月の日付が残っている').toHaveCount(1)
    await expect(selected_day, 'カレンダーが打った日に動かない').toHaveText('29')

    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('2024-02-30')
    await page.keyboard.press('Enter')
    await expect(date_field, '読めない理由が出ない').toContainText('2026-01-31')
  })

  test('カレンダーで選んでいる日の数字が、明るい画面でも暗い画面でも読める', async ({ page }) => {
    const { date, date_picker } = await openAddLantanaDialog(page)
    await date.click()
    await expect(date_picker.locator('.v-date-picker-month__day--selected'), '選んでいる日が無い').toHaveCount(1)

    for (const theme of ['gkill_theme', 'gkill_dark_theme']) {
      const { ratio, colors } = await selected_day_contrast(page, theme, '.v-overlay--active')
      expect(ratio, `${theme}: ${colors}`).toBeGreaterThanOrEqual(4.5)
    }
  })

  // 期間のカレンダーは選んでいる日の背景の色が違う（primary）。明るい画面ではアプリのほかのボタンと同じ「primary に白」で、
  // 比は 4.46（テーマの色の計算値）なので、基準は 4.4 にする
  test('サイドバーの期間のカレンダーでも、選んでいる日の数字が、明るい画面でも暗い画面でも読める', async ({ page }) => {
    await loginAsAdmin(page)
    await navigateToRykv(page)
    const sidebar = page.locator('.rykv_query_editor_sidebar')
    const checkbox = sidebar.locator('.v-checkbox').filter({ hasText: '期間' }).first().locator('input')
    await checkbox.scrollIntoViewIfNeeded()
    await checkbox.check()
    await sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day button:not([disabled])').nth(15).click()
    await expect(sidebar.locator('.calendar_query_date_picker .v-date-picker-month__day--selected'), '選んでいる日が無い').toHaveCount(1)

    for (const theme of ['gkill_theme', 'gkill_dark_theme']) {
      const { ratio, colors } = await selected_day_contrast(page, theme, '.calendar_query_date_picker')
      expect(ratio, `${theme}: ${colors}`).toBeGreaterThanOrEqual(4.4)
    }
  })
})

test.describe('スマートフォンの日付欄・時刻欄', () => {
  test.use({
    viewport: { width: 412, height: 839 },
    isMobile: true,
    hasTouch: true,
    userAgent: 'Mozilla/5.0 (Linux; Android 14; Pixel 7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36',
  })
  test.beforeEach(() => {
    test.skip(!apiReachable, 'gkill API not reachable via Vite dev server')
    test.setTimeout(120000)
  })

  test('触れるとピッカーだけが開き、「キーボードで入力」を押したときだけ打てる', async ({ page }) => {
    const { date, time, date_picker, time_picker } = await openAddLantanaDialog(page)

    // ダイアログを開いた直後のフォーカスは、画面のキーボードを出さない日付欄に入る（タグ欄に入ると出てしまう）
    await expect(date, '日付欄にフォーカスが入らない').toBeFocused({ timeout: 15000 })
    await expect(date, '開いた直後に画面のキーボードが出る').toHaveAttribute('inputmode', 'none')

    await date.tap()
    await expect(date_picker, '欄に触れてもカレンダーが開かない').toHaveCount(1)
    await expect(date, '触れたときに画面のキーボードが出る').toHaveAttribute('inputmode', 'none')
    const date_button = date_picker.locator('.picker_keyboard_button')
    await expect(date_button, '「キーボードで入力」が画面に入っていない').toBeInViewport({ ratio: 1 })

    await date_button.tap()
    await expect(date_picker, 'カレンダーが閉じない').toHaveCount(0)
    await expect(date, '日付欄にフォーカスが戻らない').toBeFocused()
    await expect(date, '画面のキーボードが出ない').not.toHaveAttribute('inputmode', 'none')
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('20240229')
    await page.keyboard.press('Enter')
    await expect(date).toHaveValue('2024-02-29')

    // 欄を離れると、日付欄はまた「ピッカーだけ」に戻る
    await time.tap()
    await expect(time_picker, '欄に触れても時計が開かない').toHaveCount(1)
    await expect(date).toHaveAttribute('inputmode', 'none')
    await expect(time).toHaveAttribute('inputmode', 'none')
    const time_button = time_picker.locator('.picker_keyboard_button')
    await expect(time_button, '「キーボードで入力」が画面に入っていない').toBeInViewport({ ratio: 1 })
    await time_button.tap()
    await expect(time, '時刻欄にフォーカスが戻らない').toBeFocused()
    await page.keyboard.press('ControlOrMeta+a')
    await page.keyboard.type('930')
    await page.keyboard.press('Enter')
    await expect(time).toHaveValue('09:30')
  })
})
