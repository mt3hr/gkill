// 実行中の画面の場面。
// マニュアル: resources/manual_src/{lang}/playing.html
// サンプルデータには続いている打刻が無いので、撮る前に「＋」→「打刻」で2つ始める
// （撮るたびにサンプルデータをコピーし直すので、サンプルデータそのものは変わらない）。

import { examplesFor } from './examples.mjs'

const VIEWPORT = { width: 900, height: 640 }

const FAB = '.v-avatar.position-fixed'
const LAST_DIALOG = '.gkill-floating-dialog >> nth=-1'
// 打刻の「終了」ボタン（time-is-view.vue の END_TITLE）
const endButton = (t) => `.v-main button:has-text("${t('END_TITLE')}")`
// 一覧の下端の左端の表示（kyou-list-view.vue の footer。実行中の画面の一覧は is_focused_list なので focused_list が付く）
const LIST_FOOTER_STATUS = '.v-main .v-card.focused_list .v-row > .v-col:first-child'

/**
 * 一覧の下端の表示から、読み終えた件数を返す。読み込み中（それ以外の表示）なら null。
 * 「N件」は全件そろってから出て、読み込み中は「取得中」のまま（kyou-list-view.vue の footer）。
 * 「該当なし」を先に見る（英語などは「No items」が「N items」と同じ語で終わる）。
 */
export function listedCount(footerText, t) {
  const text = footerText.trim()
  if (text === t('NO_RESULTS_MESSAGE').trim()) return 0
  const suffix = t('N_COUNT_ITEMS_TITLE').trim()
  if (!text.endsWith(suffix)) return null
  const n = text.slice(0, text.length - suffix.length).trim()
  return /^\d+$/.test(n) ? Number(n) : null
}

// 一覧の件数が読めるまで待つ
async function waitListedCount(page, t) {
  const status = page.locator(LIST_FOOTER_STATUS).first()
  const deadline = Date.now() + 60000
  for (;;) {
    const text = await status.innerText().catch(() => '')
    const n = listedCount(text, t)
    if (n !== null) return n
    if (Date.now() > deadline) throw new Error(`実行中の画面: 一覧の件数が読めない（下端の表示: 「${text}」）`)
    await page.waitForTimeout(200)
  }
}

// もう始めてある打刻のタイトルを返す。
// 「準備できた」ことを示す属性（data-gkill-view-ready）は一覧の検索が終わった時点で付くが、打刻のタイトルは各行があとから
// 読み込むので、その時点では画面にまだ出ていないことがある。タイトルが出ているかだけで数えると、始めてある打刻を
// 無いと読み違えて同じものをもう1つ始めてしまう（2つ目の場面で起き、後の場面のライフログビューにも写った）。
// そこで一覧の件数を下端の表示で確かめ、その数だけタイトルが出そろうまで待つ
// （サンプルデータには続いている打刻が無いので、一覧に出ているのはこの撮影で始めたものだけ）
async function startedTitles(page, t, titles) {
  const listed = await waitListedCount(page, t)
  const expected = Math.min(listed, titles.length)
  const deadline = Date.now() + 30000
  for (;;) {
    const found = []
    for (const title of titles) {
      if (await page.locator('.v-main').getByText(title, { exact: true }).count() > 0) found.push(title)
    }
    if (found.length >= expected) return found
    if (Date.now() > deadline) {
      throw new Error(`実行中の画面: 一覧に ${listed} 件あるのに、始めた打刻のタイトルが ${found.length} 件しか出ない`)
    }
    await page.waitForTimeout(200)
  }
}

// 打刻を「＋」→「打刻」で始める（終了は空のまま保存する）
async function startTimeIs(page, t, title) {
  await page.locator(`${FAB} button`).click()
  // 部分一致で探すと、先に並んでいる「打刻メモ帳」にも当たる
  await page.locator('.v-overlay--active .v-list .v-list-item').getByText(t('TIMEIS_APP_NAME'), { exact: true }).click()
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
  const started = await startedTitles(page, t, titles)
  for (const [i, title] of titles.entries()) {
    if (started.includes(title)) continue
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

// 場面は言語ごとに作る（ボタンの文字を言語ファイルから取得するため）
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
