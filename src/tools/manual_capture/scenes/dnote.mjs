// 集計ビューの場面（設定画面の「集計ビュー」から開く編集の画面）。
// マニュアル: resources/manual_src/{lang}/dnote.html
// マークの番号はマニュアルの「編集の画面」の表の番号と揃える（変えたら本文も直す）。
// サンプルデータには集計の組が3つ（ふりかえり・内訳とグラフ・相関）入っている。編集の画面は先頭の組を開いた状態で撮る。

import { examplesFor } from './examples.mjs'

const VIEWPORT = { width: 1280, height: 800 }
const LAST_DIALOG = '.gkill-floating-dialog >> nth=-1'
const SETTINGS_BUTTON = '.app_bar button:has(.mdi-cog)'
// 設定画面の構造の設定のボタン（application-config-view.vue の並び）
const CONFIG_STRUCT_BUTTON_KEYS = [
  'EDIT_TAG_STRUCT_TITLE', 'EDIT_REP_STRUCT_TITLE', 'EDIT_DEVICE_STRUCT_TITLE', 'EDIT_REP_TYPE_STRUCT_TITLE', 'EDIT_MI_BOARD_STRUCT_TITLE',
  'EDIT_KFTL_TEMPLATE_STRUCT_TITLE', 'EDIT_DNOTE_TITLE', 'EDIT_RYUU_TITLE', 'EDIT_SAVED_FIND_QUERY_TITLE', 'SKILL_LIST_TITLE',
]

// 設定画面を開き、「集計ビュー」のボタンが見えるところまで送る
async function openConfig(page, t) {
  await page.locator(SETTINGS_BUTTON).click()
  const dialog = page.locator(LAST_DIALOG)
  await dialog.waitFor({ state: 'visible' })
  const button = dialog.locator('button', { hasText: t('EDIT_DNOTE_TITLE') }).first()
  await button.scrollIntoViewIfNeeded()
  return button
}

// 編集の画面を開き、ウィンドウを右へ広げて列がすべて見えるようにする（右下の角をつまんで広げる。利用者と同じ操作）
async function openEditor(page, t) {
  await (await openConfig(page, t)).click()
  const editor = page.locator(LAST_DIALOG)
  await editor.locator('.edit_dnote_dialog_view').waitFor({ state: 'visible' })
  const handle = await editor.locator('.gkill-floating-dialog__resize-handle').boundingBox()
  const hx = handle.x + handle.width / 2
  const hy = handle.y + handle.height / 2
  await page.mouse.move(hx, hy)
  await page.mouse.down()
  await page.mouse.move(hx + 340, hy, { steps: 8 })
  await page.mouse.up()
  await page.mouse.move(640, 5)
  await page.waitForTimeout(500)
  return editor
}

// ダイアログの中の、ラベルが label の選択欄で、文字が value と一致する選択肢を選ぶ
// （「合計支出」と「平均支出」のように一部が重なる選択肢があるので、完全一致で探す）
async function selectInDialog(page, dialog, label, value) {
  await dialog.locator('.v-select', { has: page.locator('label', { hasText: label }) }).last().locator('.v-field').click()
  await page.locator('.v-overlay--active .v-list-item').getByText(value, { exact: true }).click()
  await page.waitForTimeout(300)
}

// 後ろの画面の文字が切り抜きの端に写り込まないよう、ウィンドウの外を見えなくする
// （編集の画面の後ろにある設定画面のウィンドウも隠す）
async function hideBackground(page) {
  await page.addStyleTag({ content: '.v-main, .v-navigation-drawer, .app_bar { visibility: hidden !important; }' })
  await page.evaluate(() => {
    const dialogs = [...document.querySelectorAll('.gkill-floating-dialog')]
    for (const d of dialogs.slice(0, -1)) d.style.visibility = 'hidden'
  })
}

// 場面は言語ごとに作る（ボタンや欄の文字を言語ファイルから取得するため）
export default function scenes({ t }) {
  return [
    {
      name: 'dnote-config-button',
      page: 'dnote',
      path: '/rykv',
      viewport: VIEWPORT,
      prepare: async ({ page }) => {
        await openConfig(page, t)
        await page.mouse.move(640, 5)
        // バージョンとコミットの表示は撮るたびに変わるので消す（ボタンの並びのすぐ下にあり、切り抜きの端に入る）
        await page.addStyleTag({ content: '.gkill_version_info { visibility: hidden !important; }' })
      },
      // 構造の設定のボタンの並び（タグ構造〜スキル）だけを切り抜く
      clip: { selectors: CONFIG_STRUCT_BUTTON_KEYS.map((key) => `${LAST_DIALOG} >> button:has-text("${t(key)}")`), padding: 12 },
    },
    {
      name: 'dnote-editor',
      page: 'dnote',
      path: '/rykv',
      viewport: VIEWPORT,
      prepare: async ({ page }) => {
        await openEditor(page, t)
        await hideBackground(page)
      },
      markers: [
        { n: 1, selector: `${LAST_DIALOG} >> .gkill-floating-dialog__header button:has(.mdi-help-circle-outline)`, anchor: 'bottom-left' },
        { n: 2, selector: `${LAST_DIALOG} >> button:has(.mdi-plus) >> nth=0`, anchor: 'right' },
        { n: 3, selector: `${LAST_DIALOG} >> .v-text-field >> nth=0`, anchor: 'right' },
        { n: 4, selector: `${LAST_DIALOG} >> button:has(.mdi-table-column-plus-after)`, anchor: 'left' },
        { n: 5, selector: `${LAST_DIALOG} >> button:has(.mdi-plus) >> nth=-1`, anchor: 'top-left' },
        { n: 6, selector: `${LAST_DIALOG} >> button:has-text("${t('APPLY_TITLE')}")`, anchor: 'top-left' },
      ],
      clip: { selectors: [LAST_DIALOG], padding: 4 },
    },
    {
      name: 'dnote-add-item',
      page: 'dnote',
      path: '/rykv',
      viewport: VIEWPORT,
      prepare: async ({ page, lang }) => {
        const editor = await openEditor(page, t)
        await editor.locator('button:has(.mdi-plus)').last().click()
        await page.locator('.v-overlay--active .v-list .v-list-item', { hasText: t('ADD_DNOTE_ITEM_MENU_TITLE') }).click()
        const dialog = page.locator(LAST_DIALOG)
        await dialog.locator('.v-field input').first().waitFor({ state: 'visible' })
        await dialog.locator('.v-field input').first().fill(examplesFor(lang).DNOTE_ITEM_TITLE)
        await selectInDialog(page, dialog, t('DNOTE_AGGREGATE_TARGET'), t('DNOTE_SUM_NLOG_AMOUNT'))
        await dialog.locator('button', { hasText: t('DNOTE_ADD_PREDICATE_TITLE') }).click()
        // 足した条件は「データタイプ」から始まるので、条件値だけ選ぶ
        await selectInDialog(page, dialog, t('DNOTE_PREDICATE_VALUE_TITLE'), t('REP_TYPE_NLOG'))
        await page.mouse.move(640, 5)
        await hideBackground(page)
      },
      // 番号は dnote.html の「集計を作りたい」の手順と揃える
      markers: [
        { n: 1, selector: `${LAST_DIALOG} >> .v-input:has(label:text-is("${t('DNOTE_TITLE_TITLE')}"))`, anchor: 'right' },
        { n: 2, selector: `${LAST_DIALOG} >> .v-input:has(label:text-is("${t('DNOTE_AGGREGATE_TARGET')}"))`, anchor: 'right' },
        { n: 3, selector: `${LAST_DIALOG} >> button:has-text("${t('DNOTE_ADD_PREDICATE_TITLE')}")`, anchor: 'right' },
        { n: 4, selector: `${LAST_DIALOG} >> .v-input:has(label:text-is("${t('DNOTE_PREDICATE_VALUE_TITLE')}"))`, anchor: 'right' },
        { n: 5, selector: `${LAST_DIALOG} >> button:has-text("${t('SAVE_TITLE')}")`, anchor: 'top-left' },
      ],
      clip: { selectors: [LAST_DIALOG], padding: 4 },
    },
  ]
}
