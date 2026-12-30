// SNS やチャットにサイトのリンクを貼ったときに出る画像（1200×630）を、日本語用と英語用の2枚作る。
//
//   node src/tools/pages/render_share_images.mjs
//
// 出力は build/pages_screens/。見てから resources/pages/images/ へコピーする。見出しか画面の見た目が変わったときに使い、公開のたびには使わない。
// 見出しは入口ページ（resources/pages/index.html と texts/en.json）と同じ文、画面は README のスクリーンショットを使う。

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { chromium } from '@playwright/test'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const OUT = path.join(ROOT, 'build', 'pages_screens')
const dataUrl = (...rel) => `data:image/png;base64,${fs.readFileSync(path.join(ROOT, ...rel)).toString('base64')}`

const headlines = {
  ja: fs.readFileSync(path.join(ROOT, 'resources', 'pages', 'index.html'), 'utf8').match(/<h1 data-t="headline">([^<]*)<\/h1>/)[1],
  en: JSON.parse(fs.readFileSync(path.join(ROOT, 'resources', 'pages', 'texts', 'en.json'), 'utf8')).index.headline,
}

const html = (lang, headline) => `<!DOCTYPE html>
<html lang="${lang}"><meta charset="UTF-8"><style>
  body { margin: 0; width: 1200px; height: 630px; overflow: hidden; background: #2672ed; color: #fff; font-family: 'Segoe UI', 'Yu Gothic UI', 'Noto Sans CJK JP', sans-serif; }
  .text { position: absolute; left: 64px; top: 0; width: 410px; height: 630px; display: flex; flex-direction: column; justify-content: center; }
  .name { display: flex; align-items: center; gap: 18px; font-size: 44px; font-weight: 700; }
  .name img { width: 76px; border-radius: 14px; }
  h1 { margin: 34px 0 0; font-size: ${lang === 'ja' ? 50 : 46}px; line-height: 1.4; word-break: auto-phrase; }
  h1 span { display: block; text-wrap: balance; }
  /* 画面は左上（記録の一覧と写真）が見えるように置き、右と下は画像の外へはみ出させる。右の地図は開発用の透かしが入っているので、写らない大きさにする */
  .screen { position: absolute; left: 510px; top: 70px; width: 1250px; border-radius: 12px; box-shadow: 0 20px 60px #0007; }
</style>
<div class="text"><div class="name"><img src="${dataUrl('public', 'favicon.png')}" alt="">gkill</div><h1>${headline.split(/(?<=\.) /).map((sentence) => `<span>${sentence}</span>`).join('')}</h1></div>
<img class="screen" src="${dataUrl('documents', 'resources', 'gkill_sample_view.png')}" alt="">
</html>`

fs.mkdirSync(OUT, { recursive: true })
const browser = await chromium.launch()
try {
  const page = await browser.newPage({ viewport: { width: 1200, height: 630 } })
  for (const [lang, headline] of Object.entries(headlines)) {
    await page.setContent(html(lang, headline), { waitUntil: 'load' })
    const file = path.join(OUT, `share.${lang}.png`)
    await page.screenshot({ path: file })
    console.log(`${path.relative(ROOT, file).replaceAll('\\', '/')}（${Math.round(fs.statSync(file).size / 1024)} KB）`)
  }
} finally {
  await browser.close()
}
