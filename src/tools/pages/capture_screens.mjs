// 読みもの2ページ（resources/pages/story.html・why.html）に載せる gkill の画面を、サンプルデータから撮る。
//
//   node src/tools/pages/capture_screens.mjs [場面の名前 …]      （先に npm run build_test_server）
//
// 出力は build/pages_screens/。見てから resources/pages/images/ へコピーする。画面の見た目が変わったときに使い、公開のたびには使わない。
// sour.jpg・train.jpg はサンプルデータの写真を小さくしたもので、ここでは撮らない。
import { execFileSync, spawn } from 'node:child_process'
import fs from 'node:fs'
import os from 'node:os'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { DatabaseSync } from 'node:sqlite'
import { chromium } from '@playwright/test'
import { getFreePort } from '../../client/__tests__/e2e/free-port.mjs'
import { requireTestServerBin } from '../test_server_bin.mjs'
import { clipRect, migrateArgs, serverArgs, serverEnv } from '../manual_capture/capture_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const OUT = path.join(ROOT, 'build', 'pages_screens')
const CSS = '.alert_container, .v-tooltip > .v-overlay__content, .v-ripple__container, .snowflake { display: none !important; }'

const SB = '.v-navigation-drawer', D = '.gkill-floating-dialog >> nth=-1', FAB = '.v-avatar.position-fixed'
const loaded = async (p) => { await p.waitForTimeout(400); await p.locator('.v-main .v-overlay--active .v-progress-circular').first().waitFor({ state: 'detached', timeout: 90000 }); await p.waitForTimeout(400) }
const sidebar = async (p) => { if (!await p.locator(SB).first().isVisible()) await p.locator('.app_bar .v-app-bar-nav-icon').click(); await loaded(p) }
const word = async (p, w) => {
  await p.locator(SB).getByText('キーワード', { exact: true }).first().click()
  const k = p.locator(`${SB} input[type="text"]`).first(); await k.waitFor({ state: 'visible' }); await k.fill(w); await k.press('Enter'); await loaded(p)
}
const situation = async (p, w) => {
  await p.locator(SB).getByText('状況', { exact: true }).first().click()
  const k = p.locator(SB).getByLabel('状況キーワード', { exact: true }).first(); await k.waitFor({ state: 'visible' }); await k.fill(w); await k.press('Enter'); await loaded(p)
}
const period = async (p, from, to, st, et) => {
  await p.locator(SB).getByText('期間', { exact: true }).first().click()
  for (const [l, v] of [['開始日付', from], ['終了日付', to], ['開始時刻', st], ['終了時刻', et]]) { if (!v) continue; const k = p.locator(SB).getByLabel(l, { exact: true }).first(); await k.waitFor({ state: 'visible' }); await k.fill(v); await k.press('Tab') }
  await loaded(p)
}
const VP = { width: 1280, height: 900 }
const detail = async (p, text) => { await p.locator('.kyou_in_list', { hasText: text }).first().click(); await p.waitForTimeout(500); if (!await p.locator('.rykv_kyou_detail_view_wrap').isVisible().catch(() => false)) await p.locator('.app_bar button:has(.mdi-file-document)').click(); await loaded(p) }
const off = async (p, name) => { await p.locator(SB).getByText(name, { exact: true }).first().click(); await loaded(p) }
// 一覧の先頭から rows 行ぶんだけを切り抜く（1行は 180px）
const list = (rows, from = 0) => async (p) => { const b = await p.locator('.kyou_in_list').nth(from).boundingBox(); return { x: Math.floor(b.x), y: Math.floor(b.y), width: Math.min(Math.ceil(b.width), 408), height: rows * 180 } }
const top = (sel, h) => async (p) => { const b = await p.locator(sel).first().boundingBox(); return { x: Math.floor(b.x), y: Math.floor(b.y), width: Math.ceil(b.width), height: h } }
// 一覧を、text の行が見えるところまで送る
const scrollTo = async (p, text) => {
  await p.mouse.move(500, 400)
  for (let i = 0; i < 60; i++) {
    const row = p.locator('.kyou_in_list', { hasText: text })
    const b = await row.count() ? await row.first().boundingBox({ timeout: 300 }).catch(() => null) : null
    if (b && b.y >= 50 && b.y < 420) return
    await p.mouse.wheel(0, b && b.y < 700 ? 180 : 360); await p.waitForTimeout(150)
  }
  throw new Error(`一覧に見つからない: ${text}`)
}
const add = async (p, name) => { await p.locator(`${FAB} button`).click(); await p.locator('.v-overlay--active .v-list .v-list-item').getByText(name, { exact: true }).click(); await p.locator(D).waitFor({ state: 'visible' }); await p.waitForTimeout(700); await p.addStyleTag({ content: '.simple_record_view_scroll, .v-navigation-drawer { visibility: hidden !important; }' }) }
const TALL = { width: 1000, height: 1700 }, R = { width: 1100, height: 760 }
const day = async (page, a, b) => { await sidebar(page); await period(page, '2025-08-12', '2025-08-12', a, b); await page.mouse.move(700, 5) }
const W = { width: 900, height: 640 }
// 画面を開いた直後に Enter。欄は一度も押さない
const typed = async (page, lines) => { await page.waitForTimeout(1500); await page.keyboard.press('Enter'); await page.locator(D).locator('.kftl_text_area').waitFor({ state: 'visible' }); await page.waitForTimeout(700); for (const [i, l] of lines.entries()) { if (i) await page.keyboard.press('Enter'); if (l) await page.keyboard.type(l, { delay: 20 }) } await page.waitForTimeout(500) }
const FAST = '雨があがって、空がきれい'
// 貼り付ける中身は、この PC のクリップボードを使わずにページの中で渡す
const photo = async (page) => {
  const b64 = fs.readFileSync(new URL('./paste.jpg', import.meta.url)).toString('base64')
  await page.addInitScript((b) => {
    const blob = new Blob([Uint8Array.from(atob(b), (c) => c.charCodeAt(0))], { type: 'image/jpeg' })
    Object.defineProperty(navigator, 'clipboard', { value: { read: async () => [{ types: ['image/jpeg'], getType: async () => blob }], writeText: async () => {} } })
  }, b64)
}
const paste = async (page) => { await page.waitForTimeout(1500); await page.keyboard.press('Control+v'); await page.locator(D).waitFor({ state: 'visible' }); await page.waitForTimeout(2000) }
const headOf = (h) => async (p) => { const b = await p.locator(D).boundingBox(); return { x: Math.floor(b.x), y: Math.floor(b.y), width: Math.floor(b.width), height: h } }
const scenes = [
  { name: 'fast1', path: '/simple_record_view', viewport: W, crop: headOf(200), prepare: async ({ page }) => typed(page, ['']) },
  { name: 'fast2', path: '/simple_record_view', viewport: W, crop: headOf(200), prepare: async ({ page }) => typed(page, [FAST, '！']) },
  // Enter から始めて、マウスを使わずにメモを3件と写真を1枚残す
  { name: 'fast-list', path: '/rykv', viewport: TALL, init: photo, crop: list(3), prepare: async ({ page }) => {
    await loaded(page); await typed(page, ['コピー用紙がもうない', '！', '']); await page.waitForTimeout(2500)
    for (const l of ['このパン屋、また来たい', FAST]) { await page.keyboard.type(l, { delay: 60 }); await page.keyboard.press('Enter'); await page.keyboard.type('！'); await page.keyboard.press('Enter'); await page.waitForTimeout(2500) }
    await page.keyboard.press('Escape'); await page.locator('.gkill-floating-dialog').waitFor({ state: 'detached' })
    await paste(page); await page.keyboard.press('Enter'); await page.waitForTimeout(3500); await page.keyboard.press('Escape'); await page.waitForTimeout(1500) } },
  { name: 'paste', path: '/simple_record_view', viewport: R, init: photo, clip: { selectors: [D] }, prepare: async ({ page }) => paste(page) },
  { name: 'upload', path: '/simple_record_view', viewport: R, crop: async (p) => { const b = await p.locator(D).boundingBox(); return { x: b.x, y: b.y + 368, width: b.width, height: 160 } }, prepare: async ({ page }) => add(page, 'アップロード') },
  { name: 'keyword', path: '/rykv', viewport: { width: 1000, height: 815 }, crop: async () => ({ x: 0, y: 50, width: 726, height: 765 }), prepare: async ({ page }) => { await sidebar(page); await off(page, '記録保管場所'); await off(page, 'タグ'); await word(page, 'うなぎ'); await page.mouse.move(500, 400); await page.mouse.wheel(0, 360); await page.waitForTimeout(500); await page.mouse.move(700, 5) } },
  { name: 'calendar', path: '/rykv', viewport: { width: 1500, height: 760 }, crop: async () => ({ x: 755, y: 45, width: 725, height: 520 }), prepare: async ({ page }) => { await sidebar(page); await page.locator('.app_bar button:has(.mdi-calendar)').click(); await page.waitForTimeout(2500); await page.mouse.move(700, 5) } },
  { name: 'memo', path: '/simple_record_view', viewport: R, clip: { selectors: [D] }, prepare: async ({ page }) => {
    await add(page, 'メモ帳'); await page.locator(D).locator('.kftl_text_area').click()
    const ex = ['駅前のパン屋に寄った', '。散歩', '、', 'ーん', 'パン屋', 'クロワッサン', '-200', '、', 'ーら', '8']
    for (const [i, l] of ex.entries()) { await page.keyboard.type(l); if (i < ex.length - 1) await page.keyboard.press('Enter') }
    await page.waitForTimeout(800) } },
  { name: 'expense', path: '/simple_record_view', viewport: R, clip: { selectors: [D] }, prepare: async ({ page }) => add(page, '支出') },
  { name: 'mood', path: '/simple_record_view', viewport: R, clip: { selectors: [D] }, prepare: async ({ page }) => { await add(page, '気分'); await page.locator(D).locator('.lantana_icon_td').nth(4).locator('.lantana_icon_harf_left').click() } },
  { name: 'saihate', path: '/saihate', noReady: true, viewport: { width: 360, height: 640 }, prepare: async ({ page }) => { await page.waitForTimeout(2500); await page.locator(`${FAB} button`).click(); await page.waitForTimeout(800) } },
  { name: 'mood-list', path: '/rykv', viewport: TALL, crop: list(4), prepare: async ({ page }) => day(page, '11:06', '11:10') },
  { name: 'dekka-list', path: '/rykv', viewport: TALL, crop: list(7), prepare: async ({ page }) => day(page, '21:55', '22:15') },
  { name: 'dekka-row', path: '/rykv', viewport: TALL, crop: top('.kyou_in_list', 60), prepare: async ({ page }) => day(page, '22:01', '22:02') },
  { name: 'pay-list', path: '/rykv', viewport: TALL, crop: list(3), prepare: async ({ page }) => day(page, '22:47', '22:48') },
  { name: 'train-row', path: '/rykv', viewport: TALL, crop: top('.kyou_in_list', 60), prepare: async ({ page }) => day(page, '14:00', '14:01') },
  { name: 'karaoke-row', path: '/rykv', viewport: TALL, crop: list(1), prepare: async ({ page }) => day(page, '15:27', '15:28') },
  { name: 'detail', path: '/rykv', viewport: VP, crop: top('.rykv_kyou_detail_view_wrap', 90), prepare: async ({ page }) => { await sidebar(page); await word(page, '手厳しい'); await detail(page, '手厳しい'); await page.mouse.move(700, 5) } },
  { name: 'situation', path: '/rykv', viewport: { width: 1000, height: 710 }, crop: async () => ({ x: 0, y: 50, width: 726, height: 660 }), prepare: async ({ page }) => { await sidebar(page); await off(page, '記録保管場所'); await off(page, 'タグ'); await situation(page, '天竜浜名湖線'); await scrollTo(page, '列車のガタンゴトン'); await page.mouse.move(700, 5) } },
  { name: 'dnote', path: '/rykv', viewport: { width: 1500, height: 1000 }, crop: async () => ({ x: 750, y: 290, width: 418, height: 402 }), prepare: async ({ page }) => { await sidebar(page); await page.locator('.app_bar button:has(.mdi-file-chart-outline)').click(); await page.waitForTimeout(4000); await loaded(page) } },
]

async function capture(scenes, only) {
  const home = fs.mkdtempSync(path.join(os.tmpdir(), 'gkill-pages-'))
  fs.mkdirSync(OUT, { recursive: true })
  fs.cpSync(path.join(ROOT, 'resources', 'gkill_sample_data'), home, { recursive: true })
  const bin = requireTestServerBin()
  const port = await getFreePort()
  const base = `http://127.0.0.1:${port}`
  const env = serverEnv(process.env)
  execFileSync(bin, migrateArgs(home, port), { stdio: 'ignore', env })
  const db = new DatabaseSync(path.join(home, 'configs', 'user_config.db'))
  db.prepare("UPDATE APPLICATION_CONFIG SET VALUE = ? WHERE KEY = 'SHOW_TUTORIAL_ON_STARTUP'").run(0n)
  db.close()
  const server = spawn(bin, serverArgs(home, port), { stdio: 'ignore', env })
  const exited = new Promise((r) => server.once('exit', r))
  const browser = await chromium.launch()
  try {
    for (let i = 0; i < 120; i++) { try { await fetch(base); break } catch { await new Promise((r) => setTimeout(r, 500)) } }
    const queue = scenes.filter((x) => !only.length || only.includes(x.name))
    // 4つずつ同時に撮る
    await Promise.all(Array.from({ length: 4 }, async () => { for (let s = queue.shift(); s; s = queue.shift()) {
      const ctx = await browser.newContext({ viewport: s.viewport, deviceScaleFactor: 2, locale: 'ja', timezoneId: 'Asia/Tokyo', colorScheme: 'light', reducedMotion: 'reduce' })
      await ctx.addCookies([{ name: 'gkill_locale_name', value: 'ja', url: base }])
      const page = await ctx.newPage()
      if (s.init) await s.init(page)
      page.setDefaultTimeout(25000)
      await page.clock.setFixedTime(new Date('2025-08-15T12:00:00+09:00'))
      await page.addInitScript((css) => document.addEventListener('DOMContentLoaded', () => { const e = document.createElement('style'); e.textContent = css; document.head.appendChild(e) }), CSS)
      try {
        await page.goto(`${base}/`)
        await page.waitForURL((u) => !['/', '/login'].includes(u.pathname))
        await page.goto(`${base}${s.path}`)
        if (!s.noReady) await page.locator('[data-gkill-view-ready="true"]').first().waitFor()
        await s.prepare?.({ page })
        await page.waitForLoadState('networkidle').catch(() => {})
        // 一覧の行の読み込みの丸が消えるまで待つ
        await page.waitForFunction(() => ![...document.querySelectorAll('.v-progress-circular')].some((e) => e.checkVisibility()), undefined, { timeout: 45000 })
        await page.waitForTimeout(1500)
        let clip
        if (s.clip) {
          const boxes = []
          for (const sel of s.clip.selectors) boxes.push(await page.locator(sel).first().boundingBox())
          clip = clipRect(boxes, s.clip.padding ?? 0, s.viewport)
        }
        if (s.crop) clip = await s.crop(page)
        await page.screenshot({ path: path.join(OUT, `${s.name}.png`), clip, animations: 'disabled', caret: 'hide' })
        console.log('ok', s.name, JSON.stringify(clip ?? s.viewport))
      } catch (e) {
        await page.screenshot({ path: path.join(OUT, `failed-${s.name}.png`) }).catch(() => {})
        process.exitCode = 1
        console.log('失敗', s.name, String(e).split('\n').slice(0, 3).join(' '))
      }
      await ctx.close()
    } }))
  } finally {
    await browser.close()
    server.kill()
    await exited
    fs.rmSync(home, { recursive: true, force: true, maxRetries: 5, retryDelay: 300 })
  }
}

await capture(scenes, process.argv.slice(2))
