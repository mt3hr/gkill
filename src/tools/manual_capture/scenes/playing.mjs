// 実行中の画面の場面。
// マニュアル: resources/manual_src/{lang}/playing.html
// サンプルデータには続いている打刻が無いので、撮る前に「＋」→「打刻帳」で2つ始める
// （撮るたびにサンプルデータを写し直すので、サンプルデータそのものは変わらない）。

import { examplesFor } from './examples.mjs'

const VIEWPORT = { width: 900, height: 640 }

const FAB = '.v-avatar.position-fixed'
const LAST_DIALOG = '.gkill-floating-dialog >> nth=-1'
// 打刻の「終了」ボタン（time-is-view.vue の END_TITLE）
const endButton = (t) => `.v-main button:has-text("${t('END_TITLE')}")`

// 打刻を「＋」→「打刻帳」で始める（終了は空のまま保存する）
async function startTimeIs(page, t, title) {
  await page.locator(`${FAB} button`).click()
  await page.locator('.v-overlay--active .v-list .v-list-item', { hasText: t('TIMEIS_APP_NAME') }).first().click()
  const dialog = page.locator(LAST_DIALOG)
  await dialog.locator('.input.text input').first().waitFor({ state: 'visible' })
  await dialog.locator('.input.text input').first().fill(title)
  await dialog.locator('button', { hasText: t('SAVE_TITLE') }).last().click()
  await page.locator('.v-main').getByText(title, { exact: true }).first().waitFor({ state: 'visible', timeout: 30000 })
}

// 同じ回の撮影ではホームを使い回すので、まだ無いものだけ始める（タイトルは言語ごと。scenes/examples.mjs）
// 開始時刻はブラウザの固定の時計の「今」になるので、2つとも同じ時刻だと並び順が撮るたびに変わる。
// 1つずつ時計を10分ずつずらして始め（先に始めた方が古い）、終わったら時計を戻して読み直す
async function preparePlaying(page, t, lang) {
  const titles = examplesFor(lang).TIMEIS_TITLES
  const now = await page.evaluate(() => Date.now())
  for (const [i, title] of titles.entries()) {
    if (await page.locator('.v-main').getByText(title, { exact: true }).count() > 0) continue
    await page.clock.setFixedTime(new Date(now - (titles.length - i) * 10 * 60 * 1000))
    await startTimeIs(page, t, title)
  }
  await page.clock.setFixedTime(new Date(now))
  // 経過時間は描いたときの時計で出るので、時計を戻してから読み直す
  await page.reload()
  await page.locator('[data-gkill-view-ready="true"]').first().waitFor({ timeout: 60000 })
  await page.locator(endButton(t)).nth(titles.length - 1).waitFor({ state: 'visible' })
  await page.mouse.move(450, 5)
}

// 場面は言語ごとに作る（ボタンの文字を言語ファイルから引くため）
export default function scenes({ t }) {
  return [
    {
      name: 'playing-overview',
      page: 'playing',
      path: '/playing',
      viewport: VIEWPORT,
      prepare: async ({ page, lang }) => preparePlaying(page, t, lang),
      markers: [
        { n: 1, selector: endButton(t), anchor: 'left' },
      ],
    },
    {
      name: 'playing-end-dialog',
      page: 'playing',
      path: '/playing',
      viewport: VIEWPORT,
      prepare: async ({ page, lang }) => {
        await preparePlaying(page, t, lang)
        await page.locator(endButton(t)).first().click()
        await page.locator(LAST_DIALOG).waitFor({ state: 'visible' })
        await page.waitForTimeout(500)
        await page.addStyleTag({ content: '.v-main .v-container, .v-main .kyou_list_view, .v-main table { visibility: hidden !important; }' })
      },
      clip: { selectors: [LAST_DIALOG], padding: 4 },
    },
  ]
}
