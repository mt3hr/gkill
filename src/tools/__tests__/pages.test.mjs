// GitHub Pages のサイトを組み立てる道具（pages/）と、公開するワークフロー（.github/workflows/pages.yml）のテスト。
//
// サイトの組み立て（ブラウザと exe）は npm test では回さない。ここでは、言語ごとのページの作り方とリンク先、
// 検索と共有のための情報、引数で build/ の外を消さないこと、公開のきっかけと権限が広がらないことを固定する。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import { binaryZipPlan } from '../package_release.mjs'
import { LANGS, LANGUAGES, PAGES, SAMPLES, SITE_URL, decorateManual, hideFromSearch, linkedFiles, localizePage, pagePath, parsePagesArgs, sitemapXml, videoFiles } from '../pages/pages_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const read = (rel) => fs.readFileSync(path.join(ROOT, rel), 'utf8').replace(/\r\n/g, '\n')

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
  const TEXT_LANGS = LANGS.filter((lang) => lang !== 'ja')
  const textsOf = (lang) => (lang === 'ja' ? null : JSON.parse(read(`resources/pages/texts/${lang}.json`)))
  // 公開する 3ページ×7言語。path はサイトの直下からの場所
  const built = LANGS.flatMap((lang) => PAGES.map((name) => ({
    lang, name, path: pagePath(name, lang), html: localizePage(htmls[name.replace('.html', '')], { name, lang, texts: textsOf(lang) }),
  })))
  const files = [...new Set(built.flatMap((p) => linkedFiles(p.html, p.path)))]
  // 画像の一部とサンプルとマニュアルは、組み立てるときにほかの場所からコピーする（build_pages.mjs）
  const COPIED = ['images/gkill_sample_view.png', 'images/favicon.png']

  test('日本語はサイトの直下、ほかは言語ごとのフォルダに置き、入口ページは index.html を付けない', () => {
    expect(built.slice(0, 6).map((p) => p.path)).toEqual(['', 'story.html', 'why.html', 'en/', 'en/story.html', 'en/why.html'])
  })

  test('リンク先は、ページの場所から見たサイトの中のファイルにして調べる', () => {
    const html = '<!-- <a href="old.html"> --><a href="#x"></a><a href="./#top"></a><a href="https://example.com/"></a>'
      + `<img src="../images/a.png"><meta content="${SITE_URL}images/b.png"><meta content="説明"><script>const a = ' href="no.html"'</script>`
    expect(linkedFiles(html, 'en/story.html')).toEqual(['en/index.html', 'images/a.png', 'images/b.png'])
    expect(() => linkedFiles('<a href="../../x.html"></a>', 'en/')).toThrow('サイトの外')
  })

  test('サンプルのリンク先が、出力するファイルと同じ', () => {
    expect(files.filter((f) => f.startsWith('sample/'))).toEqual(SAMPLES.map((s) => `sample/${s.file}`))
  })

  test('リンクしているマニュアルの原稿が全言語にある', () => {
    const manuals = files.filter((f) => f.startsWith('manual/'))
    expect(new Set(manuals.map((f) => f.split('/')[1]))).toEqual(new Set(LANGS))
    for (const f of manuals) expect(fs.existsSync(path.join(ROOT, 'resources', 'manual_src', f.slice('manual/'.length))), f).toBe(true)
  })

  // リリースごとに動画を置き換えるので、名前が変わったときに気づけるようにする
  test('入口ページで再生する英語版の動画が documents/video/ に全部ある', () => {
    const english = fs.readdirSync(path.join(ROOT, 'documents', 'video')).filter((f) => f.endsWith('.en.mp4'))
    expect(videoFiles(htmls.index).sort()).toEqual(english.sort())
  })

  test('そのほかのリンク先と画像があり、使っていない画像が無い', () => {
    const pages = built.map((p) => (p.path === '' || p.path.endsWith('/') ? `${p.path}index.html` : p.path))
    const own = files.filter((f) => !/^(?:manual|sample|video)\//.test(f) && !COPIED.includes(f) && !pages.includes(f))
    for (const f of own) expect(fs.existsSync(path.join(ROOT, 'resources', 'pages', f)), f).toBe(true)
    const images = fs.readdirSync(path.join(ROOT, 'resources', 'pages', 'images')).map((f) => `images/${f}`)
    expect(images.filter((f) => !files.includes(f))).toEqual([])
  })

  test('言語はマニュアルとそろっていて、日本語のほかの全部に案内の文がある', () => {
    expect([...LANGS].sort()).toEqual(fs.readdirSync(path.join(ROOT, 'resources', 'manual_src')).filter((d) => !d.includes('.')).sort())
    const guides = read('resources/pages/pages.js').match(/const GUIDES = \{([\s\S]*?)\}/)[1]
    expect([...guides.matchAll(/^ +(\w+): '.+'/gm)].map((m) => m[1])).toEqual(TEXT_LANGS)
  })

  test('どのページも、7言語へのリンクと正式なアドレスが互いに合っている', () => {
    for (const { lang, name, path: page, html } of built) {
      expect(html, page).toContain(`<html lang="${lang}" data-page="${name.replace('.html', '')}">`)
      expect([...html.matchAll(/<link rel="canonical" href="([^"]*)">/g)].map((m) => m[1]), page).toEqual([`${SITE_URL}${page}`])
      const alternates = Object.fromEntries([...html.matchAll(/<link rel="alternate" hreflang="([\w-]+)" href="([^"]*)">/g)].map((m) => [m[1], m[2]]))
      expect(alternates, page).toEqual({ ...Object.fromEntries(LANGS.map((l) => [l, `${SITE_URL}${pagePath(name, l)}`])), 'x-default': `${SITE_URL}${pagePath(name, 'en')}` })
      const nav = html.match(/<nav class="langs"[\s\S]*?<\/nav>/)[0]
      const links = [...nav.matchAll(/href="([^"]*)" lang="(\w+)" hreflang="\w+"( aria-current="true")?>([^<]*)</g)]
      expect(links.map(([, href, l, current, label]) => [new URL(href, SITE_URL + page).href, l, current !== undefined, label]), page)
        .toEqual(LANGS.map((l) => [alternates[l], l, l === lang, LANGUAGES[l].name]))
    }
  })

  test('題名・説明文・共有用の画像がその言語のもので、差し替えの目印が残っていない', () => {
    // Google Search Console が見に来るので、入口ページから消さない
    expect(built[0].html).toMatch(/<meta name="google-site-verification" content="[\w-]+">/)
    for (const { lang, name, path: page, html } of built) {
      const t = textsOf(lang)?.[name.replace('.html', '')]
      const og = (key) => html.match(new RegExp(`<meta property="og:${key}" content="([^"]*)">`))[1]
      if (t) expect(html, page).toContain(`<title>${t.title}</title>`)
      expect(html, page).toContain(`<title>${og('title')}</title>`)
      expect(html, page).toContain(`<meta name="description" content="${og('description')}">`)
      expect(og('image'), page).toBe(`${SITE_URL}images/share.${lang === 'ja' ? 'ja' : 'en'}.png`)
      expect(html, page).not.toMatch(/data-(?:t|alt|videos)=/)
    }
  })

  // 引用したメモのように、訳文の JSON にも書いてある日本語だけが残ってよい
  test('日本語の動画と本文が、ほかの言語のページに残っていない', () => {
    for (const { lang, path: page, html } of built.filter((p) => p.lang !== 'ja')) {
      expect(html, page).not.toContain('youtube.com')
      const texts = JSON.stringify(textsOf(lang)).replace(/\\"/g, '"')
      const body = html.replace(/<nav class="langs"[\s\S]*?<\/nav>/, '')
      const kana = [...body.matchAll(/[ぁ-んァ-ヶ][ぁ-んァ-ヶ一-龠ー！。、]*/g)].map((m) => m[0])
      expect(kana.filter((k) => !texts.includes(k)), page).toEqual([])
    }
  })

  test('文が足りないと止まる', () => {
    const texts = textsOf('en')
    delete texts.index.headline
    expect(() => localizePage(htmls.index, { name: 'index.html', lang: 'en', texts })).toThrow('en の文が無い: index の headline')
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

describe('マニュアルとサンプルと一覧', () => {
  const manual = '<html lang="en">\n<head>\n  <title>Tasks - More - Help</title>\n</head>\n<body>\n<main>\n  <nav><a href="x.html">x</a> &gt; y</nav>\n  <p>See <a href="kftl.html">the "Notes"\n  page</a>.</p>\n  <p>2</p>\n</main>\n</body>\n</html>'

  test('題名にアプリの名前が入り、最初の段落が説明文になる', () => {
    const html = decorateManual(manual, { file: 'mi.html', lang: 'en', langs: ['ja', 'en'], home: 'Top' })
    expect(html).toContain('<title>Tasks - More - gkill Help</title>')
    expect(html).toContain('<meta name="description" content="See the &quot;Notes&quot; page.">')
    expect(html).toContain(`<link rel="canonical" href="${SITE_URL}manual/en/mi.html">`)
    expect(html).toContain('<a href="../../en/">Top</a>')
    expect(html).toContain('<a href="../../manual/ja/mi.html" lang="ja" hreflang="ja">日本語</a>')
    expect(html).not.toContain('hreflang="ko"')
  })

  test('長い段落は、文字参照の途中で切らずに短くする', () => {
    const html = decorateManual(manual.replace(/<p>See[\s\S]*?<\/p>/, `<p>${'a'.repeat(196)}&gt;${'b'.repeat(50)}</p>`), { file: 'mi.html', lang: 'en', langs: ['en'], home: 'Top' })
    expect(html).toContain(`content="${'a'.repeat(196)}…"`)
  })

  test('題名の形が変わったら止まる', () => {
    expect(() => decorateManual(manual.replace(/<title>.*<\/title>/, '<title>Tasks</title>'), { file: 'mi.html', lang: 'en', langs: ['en'], home: 'Top' })).toThrow('manual/en/mi.html の題名')
  })

  test('サンプルは検索結果に出さず、一覧にも載せない', () => {
    expect(hideFromSearch('<html><head><title>x</title></head>')).toContain('<head>\n  <meta name="robots" content="noindex">')
    expect(() => hideFromSearch('<html></html>')).toThrow('<head>')
    const build = read('src/tools/pages/build_pages.mjs')
    expect(build).toContain('hideFromSearch(fs.readFileSync(file')
    expect(build.indexOf('sitemapXml(written)')).toBeLessThan(build.indexOf("path.join(out, 'sample')"))
  })

  test('一覧は、サイトの正式なアドレスで書く', () => {
    const locs = [...sitemapXml(['', 'en/', 'manual/ja/mi.html']).matchAll(/<loc>([^<]*)<\/loc>/g)].map((m) => m[1])
    expect(locs).toEqual([SITE_URL, `${SITE_URL}en/`, `${SITE_URL}manual/ja/mi.html`])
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
