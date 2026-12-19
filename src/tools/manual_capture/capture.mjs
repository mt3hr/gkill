#!/usr/bin/env node
// マニュアルのキャプチャを撮る。npm run manual_capture -- [--lang ja[,en…]] [--page <ページ>] [--out <フォルダ>] [--check]
//   （npm が引数を受け取ってしまうときは node src/tools/manual_capture/capture.mjs --lang ja ...）
//   --lang を付けなければ、マニュアルにあるすべての言語で撮る（画面の文字は各言語の src/locales/<lang>.json から引く）
//
//   1. resources/gkill_sample_data を build/manual_capture/home/ へコピーする（毎回作り直す。サンプルデータ本体は書き換えない）
//   2. テスト用の gkill_server（build/test_bin/。PATH の exe は使わない）で migrate を実行し、空きポートで起動する
//   3. Playwright の Chromium を言語を指定して開く。サンプルのアカウントは同じ PC からならパスワードなしで入れる
//   4. 場面（scenes/*.mjs）ごとに、撮る前の操作 → 番号マークを重ねる → 撮る
//      デフォルトの保存先は resources/manual_images/{lang}/（マニュアルの画像の1次格納先）。--out で別のフォルダへ
//   5. 必ずブラウザとサーバを止める
//
// 撮り直しても同じ画像になるよう、ブラウザの時計とタイムゾーンを固定し、通知の表示とアニメーションを止める。
// `npm test` には入れない（ブラウザと exe が要る）。純粋な部品は capture_lib.mjs（テストは manual_capture.test.mjs）。

import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import { getFreePort } from '../../client/__tests__/e2e/free-port.mjs'
import { requireTestServerBin } from '../test_server_bin.mjs'
import { SRC_DIR } from '../manual_build.mjs'
import {
  MARKER_SIZE, clipRect, markerPosition, migrateArgs, outputPath, parseCaptureArgs, selectScenes, serverArgs, serverEnv, translator,
} from './capture_lib.mjs'
import { scenesFor } from './scenes/index.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..', '..')
const SAMPLE_DATA_DIR = path.join(ROOT, 'resources', 'gkill_sample_data')
const LOCALES_DIR = path.join(ROOT, 'src', 'locales')
const CAPTURE_HOME = path.join(ROOT, 'build', 'manual_capture', 'home')

// ブラウザの時計。サンプルデータの記録は 2025-08 で終わるので、カレンダーにその月が出る日にする（サンプルデータ由来）
const CAPTURE_CLOCK = '2025-08-15T12:00:00+09:00'
const CAPTURE_TIMEZONE = 'Asia/Tokyo'
// 撮る画像に関係しない画面の部品は隠す。出る・消えるの時刻やマウスの位置、乱数で画像が変わるため:
// 右上の通知・ボタンの吹き出し・押したボタンの波紋・ライトテーマの背景に降る雪（snow-fall-overlay.vue。位置が乱数）
const HIDE_CSS = '.alert_container, .v-tooltip > .v-overlay__content, .v-ripple__container, .snowflake { display: none !important; }'

async function waitForServer(url, timeoutMs = 60000) {
  const deadline = Date.now() + timeoutMs
  while (Date.now() < deadline) {
    try {
      const res = await fetch(url)
      if (res.status < 500) return
    } catch {
      // まだ待ち受けていない
    }
    await new Promise((r) => setTimeout(r, 500))
  }
  throw new Error(`gkill_server が ${timeoutMs / 1000} 秒で起動しなかった: ${url}`)
}

// 起動時のチュートリアルを出すかを、コピーしたホームの設定に書いて決める（サンプルデータの設定に左右されないように）。
// 画面には一度止めたチュートリアルを出し直す設定が無いので、ここで書く
async function setStartupTutorial(home, show) {
  let DatabaseSync
  try {
    ({ DatabaseSync } = await import('node:sqlite'))
  } catch {
    throw new Error('起動時のチュートリアルの設定を書くのに node:sqlite が要る（Node.js 22.13 以降）')
  }
  const db = new DatabaseSync(path.join(home, 'configs', 'user_config.db'))
  try {
    const { changes } = db.prepare("UPDATE APPLICATION_CONFIG SET VALUE = ? WHERE KEY = 'SHOW_TUTORIAL_ON_STARTUP'").run(show ? 1n : 0n)
    // 値は BigInt で INTEGER として書く（JS の数値は REAL になり、サーバが真偽値として読めず起動しない）。
    // 行が無いとサーバはデフォルト値（出す）を使うので、止めたつもりでも出てしまう
    if (Number(changes) === 0) throw new Error('サンプルデータの設定に SHOW_TUTORIAL_ON_STARTUP の行が無い')
  } finally {
    db.close()
  }
}

// ログインした状態で scene.path を開き、画面の準備ができるまで待つ。
// tutorialOn はこの回の撮影で起動時のチュートリアルを出しているか（setStartupTutorial）
async function openScene(context, baseUrl, scene, tutorialOn) {
  const page = await context.newPage()
  await page.clock.setFixedTime(new Date(CAPTURE_CLOCK))
  await page.addInitScript((css) => {
    const put = () => {
      const style = document.createElement('style')
      style.textContent = css
      document.head.appendChild(style)
    }
    if (document.head) put()
    else document.addEventListener('DOMContentLoaded', put)
  }, HIDE_CSS)
  // 最初はログイン画面を経る。同じ PC からのパスワードなしのアカウントなので、そのままデフォルトの画面へ移る
  await page.goto(`${baseUrl}/`)
  await page.waitForURL((u) => !['/', '/login'].includes(u.pathname), { timeout: 60000 })
  if (new URL(page.url()).pathname !== scene.path) {
    await page.goto(`${baseUrl}${scene.path}`)
  }
  await page.locator('[data-gkill-view-ready="true"]').first().waitFor({ timeout: 60000 })
  // 起動時のチュートリアルは、撮る場面でなければ閉じる。設定を読み終えてから開くので、出るまで待つ
  const tutorial = page.locator('.tutorial-dialog')
  if (tutorialOn && !scene.showTutorial) {
    await tutorial.waitFor({ state: 'visible', timeout: 30000 })
    await tutorial.locator('.gkill-floating-dialog__header button').click()
    await tutorial.waitFor({ state: 'detached' })
  }
  return page
}

async function boxOf(page, selector, sceneName) {
  const box = await page.locator(selector).first().boundingBox()
  if (!box) throw new Error(`場面 ${sceneName}: 要素が見えない: ${selector}`)
  return box
}

// 番号マークをページに重ねる（撮ったあとはページごと捨てるので外さない）
async function putMarkers(page, scene) {
  const marks = []
  for (const m of scene.markers ?? []) {
    const box = await boxOf(page, m.selector, scene.name)
    marks.push({ n: m.n, ...markerPosition(box, m.anchor ?? 'center', scene.viewport) })
  }
  await page.evaluate(({ marks, size }) => {
    for (const { n, left, top } of marks) {
      const el = document.createElement('div')
      el.textContent = String(n)
      Object.assign(el.style, {
        position: 'fixed', left: `${left}px`, top: `${top}px`, width: `${size}px`, height: `${size}px`,
        lineHeight: `${size}px`, borderRadius: '50%', background: '#E53935', color: '#fff',
        border: '2px solid #fff', boxSizing: 'border-box', boxShadow: '0 1px 3px rgba(0,0,0,0.5)',
        font: `bold ${Math.round(size * 0.55)}px sans-serif`, textAlign: 'center', zIndex: '2147483647', pointerEvents: 'none',
      })
      document.body.appendChild(el)
    }
  }, { marks, size: MARKER_SIZE })
}

// ブラウザの通信（iframe の中も含む）を数え、進行中が 0 になってから 0.5 秒たつまで待てるようにする。
// page.waitForLoadState('networkidle') は、ヘルプの iframe を開いた後に通信が無くても立たないことがあるので使わない
function trackNetwork(context) {
  const pending = new Set()
  let lastActivity = Date.now()
  const start = (r) => { pending.add(r); lastActivity = Date.now() }
  const end = (r) => { pending.delete(r); lastActivity = Date.now() }
  context.on('request', start)
  context.on('requestfinished', end)
  context.on('requestfailed', end)
  return {
    async quiet(timeoutMs = 30000, idleMs = 500) {
      const deadline = Date.now() + timeoutMs
      while (pending.size > 0 || Date.now() - lastActivity < idleMs) {
        if (Date.now() > deadline) {
          throw new Error(`通信が ${timeoutMs / 1000} 秒たっても終わらない: ${[...pending].map((r) => r.url()).join(' ')}`)
        }
        await new Promise((r) => setTimeout(r, 100))
      }
    },
  }
}

// 記録に付いたタグのラベルを名前順に並べ直す。サーバはタグを並べ替えずに返すので、
// 同じ記録でも読み込むたびにラベルの順が入れ替わり、撮り直すと画像が変わってしまう
async function sortTagChips(page) {
  await page.evaluate(() => {
    for (const box of document.querySelectorAll('.kyou_attached_tags')) {
      const chips = [...box.children]
      chips.sort((a, b) => (a.textContent ?? '').trim().localeCompare((b.textContent ?? '').trim(), 'ja'))
      for (const chip of chips) box.appendChild(chip)
    }
  })
}

// 一覧の後ろの記録やタグは遅れて読み込まれるので、通信が終わってから、続けて撮った2枚が同じになるまで撮り直す
// （撮り直しても同じ画像になるように。同じにならなければ場面の待ち方が足りないので止める）
async function stableScreenshot(page, scene, clip, network) {
  const shot = () => page.screenshot({ clip, fullPage: scene.fullPage ?? false, animations: 'disabled', caret: 'hide' })
  let previous = null
  for (let i = 0; i < 10; i++) {
    await network.quiet()
    await page.evaluate(() => document.fonts.ready)
    await sortTagChips(page)
    const current = await shot()
    if (previous && previous.equals(current)) return current
    previous = current
    await page.waitForTimeout(300)
  }
  throw new Error(`場面 ${scene.name}: 画面の変化が止まらない（続けて撮った2枚が10回とも違った）`)
}

async function captureScene(browser, baseUrl, lang, t, scene, options) {
  const context = await browser.newContext({
    viewport: scene.viewport,
    deviceScaleFactor: 1,
    locale: lang,
    timezoneId: CAPTURE_TIMEZONE,
    colorScheme: 'light',
    reducedMotion: 'reduce',
  })
  const network = trackNetwork(context)
  try {
    await context.addCookies([{ name: 'gkill_locale_name', value: lang, url: baseUrl }])
    const page = await openScene(context, baseUrl, scene, options.tutorialOn)
    try {
      if (scene.prepare) await scene.prepare({ page, lang, baseUrl, t })
    } catch (e) {
      // 止まったときの画面を残す（何が出ていて待ちきれなかったのかを、撮り直さずに見られるように）
      const failed = path.join(ROOT, 'build', 'manual_capture', 'failed', lang, `${scene.name}.png`)
      fs.mkdirSync(path.dirname(failed), { recursive: true })
      await page.screenshot({ path: failed }).catch(() => {})
      console.error(`止まったときの画面: ${path.relative(ROOT, failed).replaceAll('\\', '/')}`)
      throw e
    }
    await putMarkers(page, scene)
    let clip
    if (scene.clip) {
      const boxes = []
      for (const selector of scene.clip.selectors) boxes.push(await boxOf(page, selector, scene.name))
      clip = clipRect(boxes, scene.clip.padding ?? 8, scene.viewport)
    }
    const file = outputPath({ root: ROOT, out: options.out, lang, name: scene.name })
    fs.mkdirSync(path.dirname(file), { recursive: true })
    fs.writeFileSync(file, await stableScreenshot(page, scene, clip, network))
    console.log(`撮影: ${path.relative(ROOT, file).replaceAll('\\', '/')}`)
  } finally {
    await context.close()
  }
}

async function main() {
  const langs = fs.readdirSync(SRC_DIR).filter((d) => fs.statSync(path.join(SRC_DIR, d)).isDirectory())
  const options = parseCaptureArgs(process.argv.slice(2), langs)
  // 言語ごとの場面（画面の文字を各言語の言語ファイルから取得する）。撮る前に全言語ぶん確かめて、定義の誤りで途中から止まらないようにする
  const plans = options.langs.map((lang) => {
    const messages = JSON.parse(fs.readFileSync(path.join(LOCALES_DIR, `${lang}.json`), 'utf8'))
    const t = translator(messages, lang)
    return { lang, t, scenes: selectScenes(scenesFor({ t, lang }), options) }
  })
  const bin = requireTestServerBin()
  const browser = await chromium.launch()
  try {
    // 言語ごとにサンプルデータをコピーし直し、サーバも起動し直す。場面は打刻を始めたり記録を足したりするので、
    // 1つのホームで続けて撮ると、前の言語で足した記録が次の言語の画面に写り込む（1言語だけ撮ったときと画像が変わる）
    for (const plan of plans) await captureLanguage(bin, browser, plan, options)
  } finally {
    await browser.close()
  }
}

async function captureLanguage(bin, browser, { lang, t, scenes }, options) {
  fs.rmSync(CAPTURE_HOME, { recursive: true, force: true })
  fs.mkdirSync(path.dirname(CAPTURE_HOME), { recursive: true })
  fs.cpSync(SAMPLE_DATA_DIR, CAPTURE_HOME, { recursive: true })

  const port = await getFreePort()
  const baseUrl = `http://127.0.0.1:${port}`
  const env = serverEnv(process.env)
  execFileSync(bin, migrateArgs(CAPTURE_HOME, port), { stdio: 'inherit', env })
  const sceneOptions = { ...options, tutorialOn: scenes.some((s) => s.showTutorial) }
  await setStartupTutorial(CAPTURE_HOME, sceneOptions.tutorialOn)

  const server = spawn(bin, serverArgs(CAPTURE_HOME, port), { stdio: ['ignore', 'pipe', 'pipe'], env })
  const exited = new Promise((resolve) => server.once('exit', resolve))
  let serverOutput = ''
  const keep = (d) => { serverOutput = (serverOutput + d).slice(-4000) }
  server.stdout.on('data', keep)
  server.stderr.on('data', keep)
  try {
    await waitForServer(`${baseUrl}/`)
    for (const scene of scenes) {
      try {
        await captureScene(browser, baseUrl, lang, t, scene, sceneOptions)
      } catch (e) {
        throw new Error(`場面 ${scene.name}（${lang}）で止まった: ${e instanceof Error ? e.message : e}`, { cause: e })
      }
    }
  } catch (e) {
    if (server.exitCode !== null) console.error(`gkill_server が終了していた（終了コード ${server.exitCode}）:\n${serverOutput}`)
    throw e
  } finally {
    // 次の言語でホームを消してコピーし直すので、ファイルを使用中のままにならないよう終わるまで待つ
    if (server.exitCode === null && server.signalCode === null) server.kill()
    await exited
  }
}

main().catch((e) => {
  console.error(e instanceof Error ? e.message : e)
  process.exit(1)
})
