// ライフログビューの場面。
// マニュアル: resources/manual_src/{lang}/rykv.html
// マークの番号はマニュアルの「画面の見かた」の表の番号と揃える（変えたら本文も直す）。

const VIEWPORT = { width: 1280, height: 760 }

const SIDEBAR_BUTTON = '.app_bar .v-app-bar-nav-icon'
const SIDEBAR = '.v-navigation-drawer'
const TITLE = '.app_bar .v-toolbar-title'
// 上のバーのボタン（rykv-view.vue）。順番で数えると、題名のようなボタンが増えたときにずれるので、アイコンで指定する
const DETAIL_BUTTON = '.app_bar button:has(.mdi-file-document)'
const DNOTE_BUTTON = '.app_bar button:has(.mdi-file-chart-outline)'
const MAP_BUTTON = '.app_bar button:has(.mdi-map)'
const CALENDAR_BUTTON = '.app_bar button:has(.mdi-calendar)'
const HELP_BUTTON = '.app_bar button:has(.mdi-help-circle-outline)'
const SETTINGS_BUTTON = '.app_bar button:has(.mdi-cog)'
const ADD_COLUMN_BUTTON = '.rykv_add_column_button'
const FOCUSED_FOOTER = '.focused_list'
const FAB = '.v-avatar.position-fixed'

// 列の読み込み中を示す表示（灰色の幕と回転するマーク）が消えるまで待つ。
// 撮影はブラウザの時計を 2025 年に止めるので、検索の前のキャッシュ掃除（delete_updated_gkill_caches）が
// 「止めた時刻以降に更新された記録」としてサーバの実時刻までの更新を毎回検索し、列の検索が始まるまで数十秒近くかかる（サンプルデータで測った値）。
// 待ちきれなかったら止める（覆いの付いたまま撮らない）
async function waitColumnsLoaded(page) {
  await page.waitForTimeout(300)
  await page.locator('.v-main .v-overlay--active .v-progress-circular').first().waitFor({ state: 'detached', timeout: 90000 })
}

export default [
  {
    name: 'rykv-overview',
    page: 'rykv',
    path: '/rykv',
    viewport: VIEWPORT,
    prepare: async ({ page, t }) => {
      if (!await page.locator(SIDEBAR).first().isVisible()) await page.locator(SIDEBAR_BUTTON).click()
      await waitColumnsLoaded(page)
      // 列を1本足し、キーワード「駅」で絞り込む（違う条件の列を並べたところを見せる）
      await page.locator(ADD_COLUMN_BUTTON).click()
      await waitColumnsLoaded(page)
      await page.locator(SIDEBAR).getByText(t('WORD_QUERY_TITLE'), { exact: true }).first().click()
      const keyword = page.locator(`${SIDEBAR} input[type="text"]`).first()
      await keyword.waitFor({ state: 'visible' })
      await keyword.fill('駅')
      await keyword.press('Enter')
      await waitColumnsLoaded(page)
      await page.mouse.move(640, 5)
    },
    markers: [
      { n: 1, selector: SIDEBAR_BUTTON, anchor: 'bottom-right' },
      { n: 2, selector: TITLE, anchor: 'bottom-right' },
      { n: 3, selector: DETAIL_BUTTON, anchor: 'bottom-left' },
      { n: 4, selector: DNOTE_BUTTON, anchor: 'bottom-left' },
      { n: 5, selector: MAP_BUTTON, anchor: 'bottom-left' },
      { n: 6, selector: CALENDAR_BUTTON, anchor: 'bottom-left' },
      { n: 7, selector: HELP_BUTTON, anchor: 'bottom-left' },
      { n: 8, selector: SETTINGS_BUTTON, anchor: 'bottom-left' },
      { n: 9, selector: SIDEBAR, anchor: 'center' },
      { n: 10, selector: ADD_COLUMN_BUTTON, anchor: 'left' },
      { n: 11, selector: FOCUSED_FOOTER, anchor: 'top-left' },
      { n: 12, selector: FAB, anchor: 'top-left' },
    ],
  },
]
