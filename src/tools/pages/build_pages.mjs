#!/usr/bin/env node
// GitHub Pages で公開するサイトを build/pages/ に組み立てる。
//
//   npm run build_manuals && npm run build_pages
//
// 中身: 入口ページと読みもの2ページ（resources/pages/。7言語の HTML をここで作る）・英語版の導入動画（documents/video/）・7言語のマニュアル・サンプルデータを「HTML エクスポート」した2ページ。
// 検索と共有のための情報（別の言語のページ・説明文・共有用の画像・sitemap.xml）もここで付ける。
// 公開は .github/workflows/pages.yml が行う。手元では、公開する前の見た目を確かめるのに使う。
//
// **サンプルのページはコミットせず、毎回ここで出力する。** コミットすると、差し替えるたびに 20 MB 近く（サンプルデータの出力で測った値）
// 履歴が増え、まとめた JS の中の座標や旧綴り、サンプルデータの呼び名が、個人情報と実データの検査に引っかかる。
//
// 出力は画面の操作（共有 →「HTML エクスポート」）で行う。API を直接呼ぶと、画面が組み立てる検索条件をここにも書くことになる。

import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { DatabaseSync } from 'node:sqlite'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { chromium } from '@playwright/test'
import { getFreePort } from '../../client/__tests__/e2e/free-port.mjs'
import { migrateArgs, serverArgs, serverEnv, translator } from '../manual_capture/capture_lib.mjs'
import { requireTestServerBin } from '../test_server_bin.mjs'
import { LANGS, PAGES, SAMPLES, decorateManual, hideFromSearch, linkedFiles, localizePage, pagePath, parsePagesArgs, sitemapXml, videoFiles } from './pages_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
// サンプルデータは日本での旅行の記録なので、ランナーの時間帯（UTC）ではなく日本時間で出力する
const TIMEZONE = 'Asia/Tokyo'

async function waitForServer(url, server) {
  for (let i = 0; i < 200; i++) {
    if (server.exitCode !== null) throw new Error(`gkill_server が起動せずに終了した（終了コード ${server.exitCode}）`)
    try {
      if ((await fetch(url)).status < 500) return
    } catch {
      // まだ待ち受けていない
    }
    await new Promise((r) => setTimeout(r, 300))
  }
  throw new Error('gkill_server が 60 秒で起動しなかった')
}

// コピーしたホームの設定を書く。値は BigInt で INTEGER として書く（JS の数値は REAL になり、サーバが真偽値として読めない）
function setConfig(home, values) {
  const db = new DatabaseSync(path.join(home, 'configs', 'user_config.db'))
  try {
    for (const [key, value] of Object.entries(values)) {
      const { changes } = db.prepare('UPDATE APPLICATION_CONFIG SET VALUE = ? WHERE KEY = ?').run(value, key)
      if (Number(changes) === 0) throw new Error(`サンプルデータの設定に ${key} の行が無い`)
    }
  } finally {
    db.close()
  }
}

// 列の読み込み中を示す表示が消えるまで待つ
async function waitColumnsLoaded(page) {
  await page.waitForTimeout(500)
  await page.locator('.v-main .v-overlay--active .v-progress-circular').first().waitFor({ state: 'detached', timeout: 60000 })
}

async function exportSample(page, baseUrl, sample, t, file) {
  await page.goto(`${baseUrl}/${sample.screen}`)
  await page.locator('[data-gkill-view-ready="true"]').first().waitFor()
  await waitColumnsLoaded(page)
  const sidebar = page.locator('.v-navigation-drawer').first()
  if (!await sidebar.isVisible()) await page.locator('.app_bar .v-app-bar-nav-icon').click()
  if (sample.screen === 'mi') {
    // サンプルデータは済んだタスクがほとんどなので、「チェック状態」を「すべて」にする
    await sidebar.locator('.v-select').first().click()
    await page.locator('.v-overlay--active .v-list-item', { hasText: t('MI_CHECK_STATE_ALL_TITLE') }).first().click()
    await waitColumnsLoaded(page)
  }

  await page.getByRole('button', { name: t('SHARE_TITLE'), exact: true }).first().click()
  await page.locator('.export_kyou_html_button').click()
  const dialog = page.locator('.export_kyou_html_view')
  await dialog.locator('.export_kyou_html_title_field input').fill(sample.title)
  await dialog.getByLabel(t('EXPORT_SCREEN_SIDEBAR')).check()
  // 地図は見る人の API キーが無いと出ず、位置情報も載せないので外す
  if (sample.screen === 'rykv') await dialog.getByLabel(t('EXPORT_SCREEN_MAP')).uncheck()

  // 応答は途中で受け取って調べてから画面へ渡す。10 MB を超える応答は、waitForResponse だと中身を読む前にブラウザの記録から消える
  const exchanged = new Promise((resolve, reject) => {
    page.route('**/api/export_kyou_html', async (route) => {
      try {
        const response = await route.fetch({ timeout: 120000 })
        const body = await response.text()
        resolve({ request: route.request().postDataJSON(), result: JSON.parse(body) })
        await route.fulfill({ response, body })
      } catch (e) {
        reject(e)
      }
    }, { times: 1 }).catch(reject)
  })
  const downloading = page.waitForEvent('download', { timeout: 150000 })
  downloading.catch(() => {}) // 出力に失敗したときは、下の errors の理由で止める
  await dialog.locator('.export_kyou_html_execute_button').click()
  const { request, result: { errors, messages } } = await exchanged
  // 位置情報は最初は外れている。初期値が変わったときに、気づかないうちに公開しない
  if (request.include_gps_log !== false) throw new Error(`${sample.file}: 位置情報を含める指定になっている`)
  const problems = [...(errors ?? []).map((e) => e.error_message), ...(messages ?? []).filter((m) => m.level === 'warning').map((m) => m.message)]
  if (problems.length !== 0) throw new Error(`${sample.file}: 出力しきれなかった: ${problems.join(' / ')}`)
  await (await downloading).saveAs(file)
  if (fs.readFileSync(file, 'utf8').includes(request.session_id)) throw new Error(`${sample.file}: ログイン情報が入っている`)
}

// 出力したページを開き、記録が出ること・通信をしないこと・画像が読めることを確かめる
async function checkSample(browser, sample, file) {
  const page = await browser.newPage()
  const problems = []
  page.on('pageerror', (e) => problems.push(`例外: ${e.message}`))
  await page.route(/^https?:/, (route) => {
    problems.push(`通信: ${route.request().url()}`)
    return route.abort()
  })
  await page.goto(pathToFileURL(file).href)
  await page.locator('.kyou_in_list').first().waitFor({ timeout: 30000 })
  await page.waitForTimeout(1000)
  const broken = await page.evaluate(() => [...document.images].filter((i) => i.currentSrc !== '' && i.naturalWidth === 0).length)
  if (broken !== 0) problems.push(`読めない画像: ${broken} 件`)
  await page.close()
  if (problems.length !== 0) throw new Error(`${sample.file}: ${problems.join(' / ')}`)
}

async function buildSamples(bin, source, outDir) {
  // サンプルデータ本体を書き換えないよう、一時フォルダへコピーして開く
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'gkill-pages-'))
  const env = { ...serverEnv(process.env), TZ: TIMEZONE }
  let server
  let exited
  let browser
  try {
    fs.cpSync(path.join(source, 'resources', 'gkill_sample_data'), home, { recursive: true })
    const port = await getFreePort()
    const baseUrl = `http://127.0.0.1:${port}`
    execFileSync(bin, migrateArgs(home, port), { stdio: 'inherit', env })
    // 「共有」のボタンは共有フッターにあり、サンプルデータの設定では出ていない
    setConfig(home, { IS_SHOW_SHARE_FOOTER: 1n, SHOW_TUTORIAL_ON_STARTUP: 0n })
    server = spawn(bin, serverArgs(home, port), { stdio: ['ignore', 'ignore', 'inherit'], env })
    exited = new Promise((resolve) => server.once('exit', resolve))
    await waitForServer(baseUrl, server)

    browser = await chromium.launch()
    const context = await browser.newContext({ viewport: { width: 1400, height: 900 }, locale: 'ja', timezoneId: TIMEZONE, colorScheme: 'light', serviceWorkers: 'block' })
    await context.addCookies([{ name: 'gkill_locale_name', value: 'ja', url: baseUrl }])
    const page = await context.newPage()
    // 最初はログイン画面を経る。同じ PC からのパスワードなしのアカウントなので、そのままデフォルトの画面へ移る
    await page.goto(baseUrl)
    await page.waitForURL((u) => !['/', '/login'].includes(u.pathname))
    const t = translator(JSON.parse(fs.readFileSync(path.join(source, 'src', 'locales', 'ja.json'), 'utf8')), 'ja')
    fs.mkdirSync(outDir, { recursive: true })
    for (const sample of SAMPLES) {
      const file = path.join(outDir, sample.file)
      try {
        await exportSample(page, baseUrl, sample, t, file)
      } catch (e) {
        // 止まったときの画面を残す（サイトには入れない）
        await page.screenshot({ path: path.join(ROOT, 'build', 'pages_failed.png') }).catch(() => {})
        throw e
      }
      fs.writeFileSync(file, hideFromSearch(fs.readFileSync(file, 'utf8')))
      await checkSample(browser, sample, file)
      console.log(`出力: sample/${sample.file}（${(fs.statSync(file).size / 1024 / 1024).toFixed(1)} MB）`)
    }
  } finally {
    await browser?.close()
    if (server) {
      if (server.exitCode === null && server.signalCode === null) server.kill()
      await exited
    }
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 })
  }
}

async function main() {
  const { source, server, out } = parsePagesArgs(process.argv.slice(2), ROOT)
  const bin = server ?? requireTestServerBin()
  const manual = path.join(source, 'build', 'manual')
  if (!fs.existsSync(manual)) throw new Error(`マニュアルが生成されていない: ${manual}（先に npm run build_manuals）`)

  const pages = path.join(ROOT, 'resources', 'pages')
  const read = (...rel) => fs.readFileSync(path.join(...rel), 'utf8')
  const texts = Object.fromEntries(LANGS.map((lang) => [lang, lang === 'ja' ? null : JSON.parse(read(pages, 'texts', `${lang}.json`))]))

  fs.rmSync(out, { recursive: true, force: true })
  fs.mkdirSync(out, { recursive: true })
  for (const name of ['images', 'pages.css', 'pages.js']) fs.cpSync(path.join(pages, name), path.join(out, name), { recursive: true })
  fs.copyFileSync(path.join(ROOT, 'documents', 'resources', 'gkill_sample_view.png'), path.join(out, 'images', 'gkill_sample_view.png'))
  fs.copyFileSync(path.join(ROOT, 'public', 'favicon.png'), path.join(out, 'images', 'favicon.png'))
  // 英語版の導入動画。リリースの公開のあとに撮り直すので、リリースのタグではなくこのリポジトリのものを使う
  fs.mkdirSync(path.join(out, 'video'))
  for (const name of videoFiles(read(pages, 'index.html'))) {
    fs.copyFileSync(path.join(ROOT, 'documents', 'video', name), path.join(out, 'video', name))
  }

  const written = []
  for (const lang of LANGS) {
    fs.mkdirSync(path.join(out, pagePath('index.html', lang)), { recursive: true })
    for (const name of PAGES) {
      const page = pagePath(name, lang)
      const html = localizePage(read(pages, name), { name, lang, texts: texts[lang] })
      fs.writeFileSync(path.join(out, page, name === 'index.html' ? name : ''), html)
      written.push(page)
    }
  }

  fs.cpSync(manual, path.join(out, 'manual'), { recursive: true })
  const japaneseHome = read(pages, 'story.html').match(/data-alt="home" alt="([^"]*)"/)[1]
  for (const lang of LANGS) {
    for (const file of fs.readdirSync(path.join(manual, lang)).filter((f) => f.endsWith('.html')).sort()) {
      const langs = LANGS.filter((l) => fs.existsSync(path.join(manual, l, file)))
      const html = decorateManual(read(manual, lang, file), { file, lang, langs, home: texts[lang]?.common.home ?? japaneseHome })
      fs.writeFileSync(path.join(out, 'manual', lang, file), html)
      written.push(`manual/${lang}/${file}`)
    }
  }
  fs.writeFileSync(path.join(out, 'sitemap.xml'), sitemapXml(written))
  await buildSamples(bin, source, path.join(out, 'sample'))

  for (const page of written) {
    const html = read(out, page === '' || page.endsWith('/') ? `${page}index.html` : page)
    const missing = linkedFiles(html, page).filter((f) => !fs.existsSync(path.join(out, f)))
    if (missing.length !== 0) throw new Error(`${page || 'index.html'} のリンク先が無い: ${missing.join(', ')}`)
  }
  console.log(`組み立てた: ${path.relative(ROOT, out).replaceAll('\\', '/')}（${LANGS.length} 言語・${written.length} ページとサンプル ${SAMPLES.length} ページ）`)
}

main().catch((e) => {
  console.error(e instanceof Error ? e.message : e)
  process.exit(1)
})
