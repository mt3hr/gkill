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
