// 確かめる用の場面（--check のときだけ撮る。resources へは置かない。--out build/manual_capture/check などへ）。
// 書いたマニュアルが、実際のヘルプ・チュートリアルのダイアログでどう見えるか（PC 幅・スマホ幅・暗い表示）を撮る。
// 撮る前に npm run build_test_server でマニュアルを exe に埋め込み直すこと（exe の中のマニュアルを見るため）。

const PC = { width: 1280, height: 800 }
const MOBILE = { width: 390, height: 844 }
const HELP_BUTTON = '.app_bar button:has(.mdi-help-circle-outline)'

// ダイアログの中の iframe にマニュアルが出て、画像まで読み終わるのを待つ
async function waitManualFrame(page, iframeSelector) {
  await page.frameLocator(iframeSelector).locator('h1').waitFor({ state: 'visible' })
  const frame = page.frames().find((f) => f.url().includes('/resources/manual/'))
  if (!frame) throw new Error('マニュアルの iframe が見つからない')
  await frame.waitForFunction(() => [...document.images].every((img) => img.complete && img.naturalWidth > 0))
}

async function openHelp(page) {
  await page.locator(HELP_BUTTON).click()
  await waitManualFrame(page, '.help-dialog-iframe')
}

async function openTutorial(page) {
  await page.locator('.tutorial-dialog').waitFor({ state: 'visible' })
  await waitManualFrame(page, '.tutorial-dialog-iframe')
}

// 開いたダイアログの中のマニュアルを、selector の要素が上端に来るまで送る（ページの途中の見え方を確かめる）
async function scrollManualTo(page, selector) {
  const frame = page.frames().find((f) => f.url().includes('/resources/manual/'))
  if (!frame) throw new Error('マニュアルの iframe が見つからない')
  const found = await frame.evaluate((sel) => {
    const el = document.querySelectorAll(sel)
    if (el.length === 0) return false
    el[el.length - 1].scrollIntoView({ block: 'start' })
    return true
  }, selector)
  if (!found) throw new Error(`マニュアルに ${selector} が無い`)
}

// マニュアルのページそのものを開く（縦に長く撮って本文を通しで確かめる）
function openManualPage(name, dark = false) {
  return async ({ page, lang, baseUrl }) => {
    await page.goto(`${baseUrl}/resources/manual/${lang}/${name}.html${dark ? '?theme=dark' : ''}`)
    await page.locator('h1').waitFor({ state: 'visible' })
    await page.waitForFunction(() => [...document.images].every((img) => img.complete && img.naturalWidth > 0))
  }
}

const base = { check: true, path: '/simple_record_view' }

export default [
  { ...base, name: 'check-simple-record-view-help-pc', page: 'simple-record-view', viewport: PC, prepare: async ({ page }) => openHelp(page) },
  { ...base, name: 'check-simple-record-view-help-mobile', page: 'simple-record-view', viewport: MOBILE, prepare: async ({ page }) => openHelp(page) },
  { ...base, name: 'check-tutorial-pc', page: 'tutorial', viewport: PC, showTutorial: true, prepare: async ({ page }) => openTutorial(page) },
  { ...base, name: 'check-tutorial-mobile', page: 'tutorial', viewport: MOBILE, showTutorial: true, prepare: async ({ page }) => openTutorial(page) },
  // 縦に長い画像の横に文章を回り込ませた所（.figure-side）が、スマホ幅のダイアログでも横に並ぶか
  { ...base, name: 'check-simple-record-view-help-mobile-figure', page: 'simple-record-view', viewport: MOBILE, prepare: async ({ page }) => { await openHelp(page); await scrollManualTo(page, '.figure-side') } },
  { ...base, name: 'check-tutorial-mobile-figure', page: 'tutorial', viewport: MOBILE, showTutorial: true, prepare: async ({ page }) => { await openTutorial(page); await scrollManualTo(page, '.figure-side') } },
  { ...base, name: 'check-tutorial-page-mobile', page: 'tutorial', viewport: MOBILE, fullPage: true, prepare: openManualPage('tutorial') },
  { ...base, name: 'check-simple-record-view-page-mobile', page: 'simple-record-view', viewport: MOBILE, fullPage: true, prepare: openManualPage('simple-record-view') },
  { ...base, name: 'check-simple-record-view-page', page: 'simple-record-view', viewport: { width: 900, height: 800 }, fullPage: true, prepare: openManualPage('simple-record-view') },
  { ...base, name: 'check-simple-record-view-page-dark', page: 'simple-record-view', viewport: { width: 900, height: 800 }, fullPage: true, prepare: openManualPage('simple-record-view', true) },
  { ...base, name: 'check-tutorial-page', page: 'tutorial', viewport: { width: 900, height: 800 }, fullPage: true, prepare: openManualPage('tutorial') },
  { ...base, name: 'check-tutorial-advanced-page', page: 'tutorial-advanced', viewport: { width: 900, height: 800 }, fullPage: true, prepare: openManualPage('tutorial-advanced') },
]
