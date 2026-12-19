// メモ帳の場面。
// マニュアル: resources/manual_src/{lang}/kftl.html・kftl-syntax.html
// メモ帳の画面（/kftl）は準備ができたことを示す属性を付けないので、記録ビューの「＋」→「メモ帳」で開くダイアログを撮る（同じメモ帳）。

import { examplesFor } from './examples.mjs'

const VIEWPORT = { width: 1100, height: 700 }

const FAB = '.v-avatar.position-fixed'
const LAST_DIALOG = '.gkill-floating-dialog >> nth=-1'

export default [
  {
    name: 'kftl-line-label',
    page: 'kftl',
    path: '/simple_record_view',
    viewport: VIEWPORT,
    prepare: async ({ page, lang }) => {
      // kftl-syntax.html の「まずはこの例から」と同じ文（scenes/examples.mjs）
      const example = examplesFor(lang).KFTL_EXAMPLE
      await page.locator(`${FAB} button`).click()
      await page.locator('.v-overlay--active .v-list').waitFor({ state: 'visible' })
      // 「＋」メニューの1番目が「メモ帳」（simple-record-view.vue の並び）
      await page.locator('.v-overlay--active .v-list .v-list-item').nth(0).click()
      const area = page.locator(LAST_DIALOG).locator('.kftl_text_area')
      await area.waitFor({ state: 'visible' })
      await area.click()
      // 行ラベルは入力のたびに読み直すので、1字ずつ打つ（fill は input の流れを再現しない）
      for (const [i, line] of example.entries()) {
        await page.keyboard.type(line)
        if (i < example.length - 1) await page.keyboard.press('Enter')
      }
      await page.waitForTimeout(800)
      // 後ろの一覧やサイドバーの文字が縁に写り込まないようにする
      await page.addStyleTag({ content: '.simple_record_view_scroll, .v-navigation-drawer { visibility: hidden !important; }' })
    },
    clip: { selectors: [LAST_DIALOG], padding: 4 },
  },
]
