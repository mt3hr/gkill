// GitHub Pages のサイトを組み立てる道具（pages/）と、公開するワークフロー（.github/workflows/pages.yml）のテスト。
//
// サイトの組み立て（ブラウザと exe）は npm test では回さない。ここでは、入口ページのリンク先の調べ方、
// 引数で build/ の外を消さないこと、公開のきっかけと権限が広がらないことを固定する。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import { binaryZipPlan } from '../package_release.mjs'
import { PAGES, SAMPLES, parsePagesArgs, requiredFiles, videoFiles } from '../pages/pages_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const read = (rel) => fs.readFileSync(path.join(ROOT, rel), 'utf8').replace(/\r\n/g, '\n')
const LANGS = fs.readdirSync(path.join(ROOT, 'resources', 'manual_src')).filter((d) => !d.includes('.'))

describe('引数', () => {
  test('省略すると、このリポジトリから build/pages に組み立てる', () => {
    expect(parsePagesArgs([], ROOT)).toEqual({ source: ROOT, server: null, out: path.join(ROOT, 'build', 'pages') })
  })

  test('相対パスはリポジトリの直下から読む', () => {
    const options = parsePagesArgs(['--source', 'release_src', '--server', 'server/gkill_server'], ROOT)
    expect(options.source).toBe(path.join(ROOT, 'release_src'))
    expect(options.server).toBe(path.join(ROOT, 'server', 'gkill_server'))
  })

  // 組み立てる前に中を空にするので、build/ そのものや外を渡されたら止める
  test.each(['.', 'build', 'resources/pages', '../outside', 'build/../src'])('--out に %s は使えない', (out) => {
    expect(() => parsePagesArgs(['--out', out], ROOT)).toThrow('build/ の下')
  })

  test('未対応の引数と、値の無い引数は止める', () => {
    expect(() => parsePagesArgs(['--lang', 'ja'], ROOT)).toThrow('未対応の引数')
    expect(() => parsePagesArgs(['--source'], ROOT)).toThrow('値が無い')
    expect(() => parsePagesArgs(['--source', '--out'], ROOT)).toThrow('値が無い')
  })
})

describe('入口ページと読みもの', () => {
  const htmls = Object.fromEntries(PAGES.map((name) => [name.replace('.html', ''), read(`resources/pages/${name}`)]))
  const files = [...new Set(Object.values(htmls).flatMap((html) => requiredFiles(html, LANGS)))]
  const TEXT_LANGS = LANGS.filter((lang) => lang !== 'ja')
  // 画像の一部とサンプルとマニュアルは、組み立てるときにほかの場所からコピーする（build_pages.mjs）
  const COPIED = ['images/gkill_sample_view.png', 'images/favicon.png']

  test('外部・ページ内・言語切り替えのリンクは調べず、マニュアルは全言語に広げる', () => {
    const html = '<!-- <a href="old.html"> --><a href="#x"></a><a href="?lang=en"></a><a href="https://example.com/"></a>'
      + '<img src="images/a.png"><a href="manual/ja/mi.html#top"></a><script>const a = \' href="no.html"\'</script>'
    expect(requiredFiles(html, ['ja', 'en'])).toEqual(['images/a.png', 'manual/ja/mi.html', 'manual/en/mi.html'])
  })

  test('サンプルのリンク先が、出力するファイルと同じ', () => {
    expect(files.filter((f) => f.startsWith('sample/'))).toEqual(SAMPLES.map((s) => `sample/${s.file}`))
  })

  test('リンクしているマニュアルの原稿が全言語にある', () => {
    const manuals = files.filter((f) => f.startsWith('manual/'))
    expect(manuals.length).toBeGreaterThan(LANGS.length)
    for (const f of manuals) expect(fs.existsSync(path.join(ROOT, 'resources', 'manual_src', f.slice('manual/'.length))), f).toBe(true)
  })

  // リリースごとに動画を置き換えるので、名前が変わったときに気づけるようにする
  test('入口ページで再生する英語版の動画が documents/video/ に全部ある', () => {
    const english = fs.readdirSync(path.join(ROOT, 'documents', 'video')).filter((f) => f.endsWith('.en.mp4'))
    expect(videoFiles(htmls.index).sort()).toEqual(english.sort())
  })

  test('そのほかのリンク先と画像が resources/pages/ にあり、使っていない画像が無い', () => {
    const own = files.filter((f) => !/^(?:manual|sample|video)\//.test(f) && !COPIED.includes(f))
    for (const f of own) expect(fs.existsSync(path.join(ROOT, 'resources', 'pages', f)), f).toBe(true)
    const images = fs.readdirSync(path.join(ROOT, 'resources', 'pages', 'images')).map((f) => `images/${f}`)
    expect(images.filter((f) => !files.includes(f))).toEqual([])
  })

  test('言語の切り替えが、どのページもマニュアルの言語とそろっている', () => {
    for (const [name, html] of Object.entries(htmls)) {
      const switches = [...html.matchAll(/href="\?lang=([a-z]+)"/g)].map((m) => m[1])
      expect([...switches].sort(), name).toEqual([...LANGS].sort())
      expect(html, name).toContain(`data-page="${name}"`)
    }
    expect(read('resources/pages/pages.js')).toContain(`const LANGS = ['${['ja', 'en', 'zh', 'ko', 'es', 'fr', 'de'].join("', '")}']`)
  })

  // 足りないと、その文だけ日本語のまま出る
  test.each(TEXT_LANGS)('%s の文に過不足が無く、キーの名前やリンクも日本語と同じだけある', (lang) => {
    const texts = JSON.parse(read(`resources/pages/texts/${lang}.json`))
    const used = new Set()
    for (const [name, html] of Object.entries(htmls)) {
      const t = { ...texts.common, ...texts[name] }
      for (const key of ['title', 'description']) expect(texts[name][key], `${name} の ${key}`).toBeTruthy()
      for (const [, key] of html.matchAll(/data-(?:t|alt)="([\w-]+)"/g)) {
        expect(t[key], `${name} の ${key}`).toBeTruthy()
        used.add(Object.hasOwn(texts[name], key) ? `${name}.${key}` : `common.${key}`)
      }
      for (const [, tag, key, ja] of html.matchAll(/<(\w+) data-t="([\w-]+)"[^>]*>([\s\S]*?)<\/\1>/g)) {
        for (const inner of ['<kbd>', '<br>', '<a ']) expect(t[key].split(inner).length, `${tag} ${name} の ${key} の ${inner}`).toBe(ja.split(inner).length)
      }
    }
    const written = Object.entries(texts).flatMap(([page, t]) => Object.keys(t).filter((k) => !['title', 'description'].includes(k)).map((k) => `${page}.${k}`))
    expect(written.filter((k) => !used.has(k))).toEqual([])
  })
})

describe('公開するワークフロー', () => {
  const workflow = read('.github/workflows/pages.yml')

  // main への push で公開すると、配布していないバージョンの説明が先に出る
  test('きっかけはリリースの公開と手動だけ', () => {
    const on = workflow.match(/\non:\n([\s\S]*?)\n(?=\S)/)[1]
    expect([...on.matchAll(/^ {2}(\w+):/gm)].map((m) => m[1])).toEqual(['release', 'workflow_dispatch'])
    expect(on).toContain('types: [published]')
  })

  test('書き込みの権限は公開するジョブだけが持つ', () => {
    const [before, deploy] = workflow.split('\n  deploy:\n')
    expect(before).not.toMatch(/: write/)
    expect([...deploy.matchAll(/([\w-]+): write/g)].map((m) => m[1]).sort()).toEqual(['id-token', 'pages'])
  })

  test('使うアクションはコミットで固定する', () => {
    const uses = [...workflow.matchAll(/uses: (\S+)/g)].map((m) => m[1])
    expect(uses.length).toBeGreaterThan(0)
    for (const u of uses) expect(u).toMatch(/@[0-9a-f]{40}$/)
  })

  test('取りに行く配布物の名前が、リリースで作る名前と同じ', () => {
    const { zip } = binaryZipPlan('${version}').find((p) => p.dir === 'linux_amd64')
    expect(workflow).toContain(`--pattern "${zip}"`)
    expect(workflow).toContain('SHA256SUMS_${version}.txt')
  })
})
