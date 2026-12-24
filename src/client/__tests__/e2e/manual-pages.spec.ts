import { readdirSync } from 'node:fs'
import { join } from 'node:path'
import { expect, test } from '@playwright/test'

/**
 * マニュアルの全ページ（全言語）を、スマートフォンの幅で開く。
 * 表や長いコードが画面の幅を超えると、ページ全体が横に動いて読みにくくなる。例外も警告も出ない。
 */

const MANUAL_SRC = join(process.cwd(), 'resources', 'manual_src')
const LANGUAGES = readdirSync(MANUAL_SRC, { withFileTypes: true })
  .filter((entry) => entry.isDirectory())
  .map((entry) => entry.name)

test.use({ viewport: { width: 375, height: 800 } })

for (const language of LANGUAGES) {
  test(`マニュアル（${language}）の全ページが、スマートフォンの幅で横にはみ出さず、画像も出る`, async ({ page }) => {
    test.setTimeout(120000)
    const pages = readdirSync(join(MANUAL_SRC, language)).filter((name) => name.endsWith('.html'))
    expect(pages.length, 'マニュアルのページが見つからない').toBeGreaterThan(0)

    const problems: Array<string> = []
    for (const name of pages) {
      const response = await page.goto(`/resources/manual/${language}/${name}`)
      expect(response?.ok(), `${name} を開けない`).toBe(true)
      const { heading, overflow, broken_images } = await page.evaluate(() => ({
        heading: document.querySelector('h1')?.textContent ?? '',
        overflow: document.documentElement.scrollWidth - window.innerWidth,
        broken_images: Array.from(document.images)
          .filter((image) => image.naturalWidth === 0)
          .map((image) => image.getAttribute('src')),
      }))
      // 別の画面（アプリの画面など）が返っていないこと
      expect(heading, `${name} に見出しが無い`).not.toBe('')
      problems.push(...(overflow > 0 ? [`${name}: 横に ${overflow}px はみ出す`] : []))
      problems.push(...broken_images.map((src) => `${name}: 画像が出ない ${src}`))
    }
    expect(problems).toEqual([])
  })
}
