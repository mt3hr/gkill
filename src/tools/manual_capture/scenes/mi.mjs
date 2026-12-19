// タスク画面の場面。
// マニュアル: resources/manual_src/{lang}/mi.html
// マークの番号はマニュアルの「画面の見かた」の表の番号と揃える（変えたら本文も直す）。

const VIEWPORT = { width: 1280, height: 760 }

const SIDEBAR_BUTTON = '.app_bar .v-app-bar-nav-icon'
const SIDEBAR = '.v-navigation-drawer'
const TITLE = '.app_bar .v-toolbar-title'
const DETAIL_BUTTON = '.app_bar button:has(.mdi-file-document)'
const CALENDAR_BUTTON = '.app_bar button:has(.mdi-calendar)'
const HELP_BUTTON = '.app_bar button:has(.mdi-help-circle-outline)'
const SETTINGS_BUTTON = '.app_bar button:has(.mdi-cog)'
const COLUMN_TITLE = '.mi_board_column_title'
const FAB = '.v-avatar.position-fixed'

// 列の読み込み中を示す表示（灰色の幕と回転するマーク）が消えるまで待つ。時計を止めているため、列を足したあとの検索は
// 始まるまで数十秒近くかかることがある（scenes/rykv.mjs の同名の関数を参照）。待ちきれなかったら止める
async function waitColumnsLoaded(page) {
  await page.waitForTimeout(300)
  await page.locator('.v-main .v-overlay--active .v-progress-circular').first().waitFor({ state: 'detached', timeout: 90000 })
}

async function openSidebar(page) {
  if (!await page.locator(SIDEBAR).first().isVisible()) await page.locator(SIDEBAR_BUTTON).click()
  await page.locator(SIDEBAR).first().waitFor({ state: 'visible' })
}

// サイドバーの「チェック状態」を選ぶ（いま選んでいる列に適用される）
async function setCheckState(page, label) {
  await page.locator(`${SIDEBAR} .v-select`).first().click()
  await page.locator('.v-overlay--active .v-list-item', { hasText: label }).first().click()
  await waitColumnsLoaded(page)
}

export default [
  {
    name: 'mi-overview',
    page: 'mi',
    path: '/mi',
    viewport: VIEWPORT,
    prepare: async ({ page, t }) => {
      await openSidebar(page)
      await waitColumnsLoaded(page)
      // サンプルデータは済んだタスクがほとんどなので、「チェック状態」を「すべて」にしてチェックの付いたタスクを並べる。
      // 条件はいま選んでいる列に適用され、ボードを開いた列はデフォルトの条件（未チェック）から始まるので、列ごとに選ぶ
      await setCheckState(page, t('MI_CHECK_STATE_ALL_TITLE'))
      await page.locator(SIDEBAR).getByText('Inbox', { exact: true }).first().click()
      await waitColumnsLoaded(page)
      await setCheckState(page, t('MI_CHECK_STATE_ALL_TITLE'))
      await page.mouse.move(640, 5)
    },
    markers: [
      { n: 1, selector: SIDEBAR_BUTTON, anchor: 'bottom-right' },
      { n: 2, selector: `${TITLE} span`, anchor: 'bottom-right' },
      { n: 3, selector: DETAIL_BUTTON, anchor: 'bottom-left' },
      { n: 4, selector: CALENDAR_BUTTON, anchor: 'bottom-left' },
      { n: 5, selector: HELP_BUTTON, anchor: 'bottom-left' },
      { n: 6, selector: SETTINGS_BUTTON, anchor: 'bottom-left' },
      { n: 7, selector: SIDEBAR, anchor: 'center' },
      { n: 8, selector: `${COLUMN_TITLE} >> nth=1`, anchor: 'left' },
      { n: 9, selector: '.kyou_in_list .mdi-checkbox-marked', anchor: 'left' },
      { n: 10, selector: FAB, anchor: 'top-left' },
    ],
  },
]
