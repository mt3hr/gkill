// 記録ビュー（新しいアカウントが最初に開く画面）の場面。
// マニュアル: resources/manual_src/{lang}/simple-record-view.html・tutorial.html
// マークの番号はマニュアルの「画面の見かた」の表の番号と揃える（変えたら本文も直す）。

// サイドバー（318px）と一覧（最大 720px）が横に並んで収まる幅（use-simple-record-view.ts）。
// カレンダーまで並べると PC でも横にはみ出すので、全体図ではカレンダーを閉じておく
const VIEWPORT = { width: 1100, height: 700 }

const SIDEBAR_BUTTON = '.app_bar .v-app-bar-nav-icon'
const CALENDAR_BUTTON = '.simple_record_view_calendar_button'
const HELP_BUTTON = '.app_bar button:has(.mdi-help-circle-outline)'
const SETTINGS_BUTTON = '.app_bar button:has(.mdi-cog)'
const SIDEBAR = '.v-navigation-drawer'
const FIRST_RECORD = '.kyou_in_list'
const RELOAD_BUTTON = '.v-main button:has(.mdi-reload)'
const CALENDAR_AREA = '.simple_record_view_calendar_area'
const FAB = '.v-avatar.position-fixed'
const LAST_DIALOG = '.gkill-floating-dialog >> nth=-1'

// サイドバーを開き、カレンダーを閉じた状態にする
async function openSidebarOnly(page) {
  if (!await page.locator(SIDEBAR).first().isVisible()) await page.locator(SIDEBAR_BUTTON).click()
  await page.locator(SIDEBAR).first().waitFor({ state: 'visible' })
  if (await page.locator(CALENDAR_AREA).isVisible()) await page.locator(CALENDAR_BUTTON).click()
  await page.locator(CALENDAR_AREA).waitFor({ state: 'hidden' })
}

// 切り抜く場面で、メニューやダイアログの縁に後ろの一覧やサイドバーの文字が写り込まないよう、それらを見えなくする
// （＋ボタンは一覧の外にあるので残る）。メニューやダイアログを開いた後に呼ぶ（一覧を押して開くメニューがあるため）
async function hideBackground(page) {
  await page.addStyleTag({ content: '.simple_record_view_scroll, .v-navigation-drawer { visibility: hidden !important; }' })
}

// ＋ボタンのメニューを開く
async function openAddMenu(page) {
  await page.locator(`${FAB} button`).click()
  await page.locator('.v-overlay--active .v-list').waitFor({ state: 'visible' })
}

export default [
  {
    name: 'simple-record-view-overview',
    page: 'simple-record-view',
    path: '/simple_record_view',
    viewport: VIEWPORT,
    prepare: async ({ page }) => openSidebarOnly(page),
    markers: [
      { n: 1, selector: SIDEBAR_BUTTON, anchor: 'bottom-right' },
      { n: 2, selector: CALENDAR_BUTTON, anchor: 'bottom-left' },
      { n: 3, selector: HELP_BUTTON, anchor: 'bottom-left' },
      { n: 4, selector: SETTINGS_BUTTON, anchor: 'bottom-left' },
      { n: 5, selector: SIDEBAR, anchor: 'center' },
      { n: 6, selector: FIRST_RECORD, anchor: 'right' },
      { n: 7, selector: RELOAD_BUTTON, anchor: 'top-left' },
      { n: 8, selector: FAB, anchor: 'top-left' },
    ],
  },
  {
    name: 'simple-record-view-add-menu',
    page: 'simple-record-view',
    path: '/simple_record_view',
    viewport: VIEWPORT,
    prepare: async ({ page }) => {
      await openAddMenu(page)
      await hideBackground(page)
    },
    clip: { selectors: ['.v-overlay--active .v-list', FAB], padding: 12 },
  },
  {
    name: 'simple-record-view-mood',
    page: 'simple-record-view',
    path: '/simple_record_view',
    viewport: VIEWPORT,
    prepare: async ({ page }) => {
      await openAddMenu(page)
      // 「＋」メニューの8番目が「気分」（simple-record-view.vue の並び）
      await page.locator('.v-overlay--active .v-list .v-list-item').nth(7).click()
      const stars = page.locator(LAST_DIALOG).locator('.lantana_icon_tr')
      await stars.waitFor({ state: 'visible' })
      // 4つ目の星の左半分を押して「3つ半」にする（半分ずつ付けられることを見せる）
      await stars.locator('.lantana_icon_td').nth(3).locator('.lantana_icon_harf_left').click()
      await hideBackground(page)
    },
    clip: { selectors: [LAST_DIALOG], padding: 4 },
  },
  {
    name: 'simple-record-view-context-menu',
    page: 'simple-record-view',
    path: '/simple_record_view',
    viewport: { width: 1100, height: 900 },
    prepare: async ({ page }) => {
      // メニューは押した位置から下へ開く。項目が多い（削除まで12項目）ので、記録の上のほう（タグのラベルを避けた日時の行）を押して画面に収める
      // メニューを出すのは記録の本文の部品なので、本文が読み込まれる前に押すと何も出ない。本文が出るまで待つ。
      // さらに時計を1秒進める。Vue は「部品が付いた時刻より後の操作か」を時計で見るので、止めた時計のままだと、
      // 行の枠を付ける処理（kyou-view.vue）の次にあるメニューの処理が飛ばされる
      await page.locator(FIRST_RECORD).first().locator('.v-card').first().waitFor({ state: 'visible' })
      await page.clock.setFixedTime(await page.evaluate(() => Date.now()) + 1000)
      await page.locator(FIRST_RECORD).first().click({ button: 'right', position: { x: 400, y: 40 } })
      await page.locator('.v-overlay--active .v-list').waitFor({ state: 'visible' })
      // 押した位置の項目が強調されて写らないよう、マウスをサイドバーの空いた所へ動かす
      await page.mouse.move(150, 450)
      await hideBackground(page)
    },
    clip: { selectors: ['.v-overlay--active .v-list'], padding: 12 },
  },
  {
    name: 'simple-record-view-settings',
    page: 'simple-record-view',
    path: '/simple_record_view',
    viewport: VIEWPORT,
    prepare: async ({ page }) => {
      await page.locator(SETTINGS_BUTTON).click()
      await page.locator(LAST_DIALOG).waitFor({ state: 'visible' })
      await hideBackground(page)
    },
    clip: { selectors: [LAST_DIALOG], padding: 4 },
  },
]
