// マニュアルの腕時計のページ（wear.html）の画像を、Android のエミュレータで撮る。
//
//   npm run manual_capture_wear -- [--lang ja[,en…]] [--out <フォルダ>]
//
// 前もって、スマートフォンのエミュレータと Wear OS のエミュレータを1台ずつ起動しておく（つながっている実機は使わない）。
// アプリは src/wear_os の release の APK（npm run build_wear_os で作る）をこの道具が入れ直す。
// 撮るもの（言語ごと。--lang を付けなければマニュアルにある全言語）:
//   wear-companion-settings.png  スマートフォンの「gkill wear 設定」の画面（入力欄から「保存 & 接続テスト」まで）
//   wear-home.png                時計のアプリの最初の画面（入口3つ）
//   wear-mood-confirm.png        時計の気分記録で星3つ半を押した後の確認画面（✕ で取り消すので記録は送らない）
// 保存先は resources/manual_images/{lang}/（--out を付けたら <out>/{lang}/）。サーバは要らない（どの画面も送信しない）。
import { execFileSync } from 'node:child_process'
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'
import { SRC_DIR } from '../manual_build.mjs'
import { outputPath, parseCaptureArgs } from './capture_lib.mjs'
import {
  COMPANION_ACTIVITY, MOOD_VALUE, WATCH_ACTIVITY, WEAR_LOCALES, WEAR_PACKAGE, center, companionClip, isLockScreenShown, isWatch,
  moodTapTarget, parseAdbDevices, parseUiNodes, watchEntries,
} from './wear_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const APKS = {
  phone: path.join(ROOT, 'src', 'wear_os', 'phone_companion', 'build', 'outputs', 'apk', 'release', 'phone_companion-release.apk'),
  watch: path.join(ROOT, 'src', 'wear_os', 'watch_app', 'build', 'outputs', 'apk', 'release', 'watch_app-release.apk'),
}
const UI_DUMP = '/sdcard/gkill_manual_capture_ui.xml'
const sleep = (ms) => new Promise((r) => setTimeout(r, ms))

// adb の場所。ANDROID_SDK_ROOT / ANDROID_HOME / Windows のデフォルトのインストール先の順に探し、無ければ PATH の adb
function findAdb() {
  const exe = process.platform === 'win32' ? 'adb.exe' : 'adb'
  const roots = [process.env.ANDROID_SDK_ROOT, process.env.ANDROID_HOME,
    process.env.LOCALAPPDATA && path.join(process.env.LOCALAPPDATA, 'Android', 'Sdk')].filter(Boolean)
  for (const root of roots) {
    const p = path.join(root, 'platform-tools', exe)
    if (fs.existsSync(p)) return p
  }
  return 'adb'
}
const ADB = findAdb()
const adb = (serial, args, opts = {}) => execFileSync(ADB, serial ? ['-s', serial, ...args] : args, { maxBuffer: 64 * 1024 * 1024, ...opts })
const shell = (serial, ...args) => adb(serial, ['shell', ...args]).toString().trim()

function findDevices() {
  const serials = parseAdbDevices(adb(null, ['devices']).toString())
  const watches = serials.filter((s) => isWatch(shell(s, 'getprop', 'ro.build.characteristics')))
  const phones = serials.filter((s) => !watches.includes(s))
  if (watches.length !== 1 || phones.length !== 1) {
    throw new Error(`スマートフォンと Wear OS のエミュレータを1台ずつ起動しておくこと（いま: スマートフォン ${phones.length} 台・時計 ${watches.length} 台）`)
  }
  return { phone: phones[0], watch: watches[0] }
}

function install(serial, apk) {
  if (!fs.existsSync(apk)) throw new Error(`APK が無い: ${path.relative(ROOT, apk)}（npm run build_wear_os で作る）`)
  const out = adb(serial, ['install', '-r', apk]).toString()
  if (!out.includes('Success')) throw new Error(`APK を入れられなかった（署名の違うバージョンが入っていたら、エミュレータから消してから実行し直す）: ${out.trim()}`)
}

async function dumpNodes(serial) {
  shell(serial, 'uiautomator', 'dump', UI_DUMP)
  return parseUiNodes(adb(serial, ['exec-out', 'cat', UI_DUMP]).toString())
}

// 画面の部品が揃うまで待つ（ready が投げなくなるまで）。揃ってから少し置いて、動きが止まった所を撮る
async function waitFor(serial, ready, what, timeoutMs = 15000) {
  const until = Date.now() + timeoutMs
  let last
  while (Date.now() < until) {
    try {
      const nodes = await dumpNodes(serial)
      const result = ready(nodes)
      await sleep(800)
      return result
    } catch (e) {
      last = e
      await sleep(500)
    }
  }
  throw new Error(`${what}が出なかった: ${last instanceof Error ? last.message : last}`)
}

const tap = (serial, { x, y }) => shell(serial, 'input', 'tap', String(x), String(y))
const screencap = (serial) => adb(serial, ['exec-out', 'screencap', '-p'])
const screenWidth = (serial) => Number(shell(serial, 'wm', 'size').match(/(\d+)x\d+/)[1])

// 撮った画像を切り抜き・縮小・丸く切る（Chromium の canvas を使う。画像の道具を足さないため）
async function processImage(page, png, { clip = null, scale = 1, round = false }) {
  const b64 = await page.evaluate(async ({ dataUrl, clip, scale, round }) => {
    const img = new Image()
    img.src = dataUrl
    await img.decode()
    const c = clip ?? { x: 0, y: 0, width: img.width, height: img.height }
    const canvas = document.createElement('canvas')
    canvas.width = Math.round(c.width * scale)
    canvas.height = Math.round(c.height * scale)
    const ctx = canvas.getContext('2d')
    if (round) {
      ctx.beginPath()
      ctx.arc(canvas.width / 2, canvas.height / 2, Math.min(canvas.width, canvas.height) / 2, 0, 2 * Math.PI)
      ctx.clip()
    }
    ctx.imageSmoothingQuality = 'high'
    ctx.drawImage(img, c.x, c.y, c.width, c.height, 0, 0, canvas.width, canvas.height)
    return canvas.toDataURL('image/png').split(',')[1]
  }, { dataUrl: `data:image/png;base64,${png.toString('base64')}`, clip, scale, round })
  return Buffer.from(b64, 'base64')
}

function save(options, lang, name, png) {
  const file = outputPath({ root: ROOT, out: options.out, lang, name })
  fs.mkdirSync(path.dirname(file), { recursive: true })
  fs.writeFileSync(file, png)
  console.log(`撮影: ${path.relative(ROOT, file).replaceAll('\\', '/')}`)
}

function setLocale(serial, lang) {
  shell(serial, 'cmd', 'locale', 'set-app-locales', WEAR_PACKAGE, '--locales', WEAR_LOCALES[lang])
  shell(serial, 'am', 'force-stop', WEAR_PACKAGE)
}

// ロック画面が出たままでも画面の部品は読めてしまい、撮った画像にはロック画面だけが写る（起動直後の1枚目で起きた）。
// 外れたことを確かめてから撮る
async function dismissLockScreen(serial, timeoutMs = 15000) {
  const until = Date.now() + timeoutMs
  while (Date.now() < until) {
    shell(serial, 'input', 'keyevent', 'KEYCODE_WAKEUP')
    shell(serial, 'wm', 'dismiss-keyguard')
    await sleep(1000)
    if (!isLockScreenShown(shell(serial, 'dumpsys', 'window'))) return
  }
  throw new Error('スマートフォンのロック画面を外せなかった')
}

async function capturePhone(page, serial, lang, options) {
  await dismissLockScreen(serial)
  setLocale(serial, lang)
  shell(serial, 'am', 'start', '-W', '-n', COMPANION_ACTIVITY)
  const clip = await waitFor(serial, (nodes) => companionClip(nodes, screenWidth(serial)), 'スマートフォンの設定画面')
  save(options, lang, 'wear-companion-settings', await processImage(page, screencap(serial), { clip, scale: 0.5 }))
  shell(serial, 'am', 'force-stop', WEAR_PACKAGE)
}

async function captureWatch(page, serial, lang, options) {
  setLocale(serial, lang)
  shell(serial, 'input', 'keyevent', 'KEYCODE_WAKEUP')
  shell(serial, 'am', 'start', '-W', '-n', WATCH_ACTIVITY)
  const entries = await waitFor(serial, watchEntries, '時計の最初の画面')
  save(options, lang, 'wear-home', await processImage(page, screencap(serial), { round: true }))

  // 3つ目の入口「気分記録」→ 星3つ半 → 確認画面
  tap(serial, center(entries[2]))
  const width = screenWidth(serial)
  const target = await waitFor(serial, (nodes) => moodTapTarget(nodes, MOOD_VALUE, width), '時計の気分の画面')
  tap(serial, target)
  const buttons = await waitFor(serial, (nodes) => {
    const b = nodes.filter((n) => n.clickable).sort((x, y) => x.x1 - y.x1)
    if (b.length !== 2) throw new Error(`確認画面のボタンが2つでない（${b.length} 個）`)
    return b
  }, '時計の気分の確認画面')
  save(options, lang, 'wear-mood-confirm', await processImage(page, screencap(serial), { round: true }))
  // 左の ✕ で取り消す（記録は送らない）
  tap(serial, center(buttons[0]))
  shell(serial, 'am', 'force-stop', WEAR_PACKAGE)
}

async function main() {
  const langs = fs.readdirSync(SRC_DIR).filter((d) => fs.statSync(path.join(SRC_DIR, d)).isDirectory())
  const options = parseCaptureArgs(process.argv.slice(2), langs, ['--lang', '--out'])
  for (const lang of options.langs) {
    if (!WEAR_LOCALES[lang]) throw new Error(`腕時計のアプリの言語の対応が無い: ${lang}（wear_lib.mjs の WEAR_LOCALES に足す）`)
  }
  const devices = findDevices()
  install(devices.phone, APKS.phone)
  install(devices.watch, APKS.watch)
  const browser = await chromium.launch()
  try {
    const page = await browser.newPage()
    for (const lang of options.langs) {
      await capturePhone(page, devices.phone, lang, options)
      await captureWatch(page, devices.watch, lang, options)
    }
  } finally {
    await browser.close()
  }
}

main().catch((e) => {
  console.error(e instanceof Error ? e.message : e)
  process.exit(1)
})
