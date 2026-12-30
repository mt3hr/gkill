// GitHub Pages のサイトを組み立てる道具（build_pages.mjs）の、ブラウザも exe も使わない部品。
// テストは src/tools/__tests__/pages.test.mjs。

import path from 'node:path'

// 公開する場所。検索エンジンと SNS には、相対パスではなくこの URL から始まる正式なアドレスを伝える
export const SITE_URL = 'https://mt3hr.github.io/gkill/'

// resources/pages/ に置いてある、手で書いたページ
export const PAGES = ['index.html', 'story.html', 'why.html']

// サイトの言語。日本語はサイトの直下、ほかは言語の名前のフォルダに置く。
// help は、サイトに載せるマニュアルの題名の後ろに付ける言葉（元の題名は「はじめに - ヘルプ」で、何のアプリか分からない）
export const LANGUAGES = {
  ja: { name: '日本語', locale: 'ja_JP', help: 'gkill ヘルプ' },
  en: { name: 'English', locale: 'en_US', help: 'gkill Help' },
  zh: { name: '中文', locale: 'zh_CN', help: 'gkill 帮助' },
  ko: { name: '한국어', locale: 'ko_KR', help: 'gkill 도움말' },
  es: { name: 'Español', locale: 'es_ES', help: 'Ayuda de gkill' },
  fr: { name: 'Français', locale: 'fr_FR', help: 'Aide de gkill' },
  de: { name: 'Deutsch', locale: 'de_DE', help: 'gkill-Hilfe' },
}
export const LANGS = Object.keys(LANGUAGES)

// 出力するサンプル。file は入口ページ（resources/pages/index.html）のリンク先と同じ名前にする
export const SAMPLES = [
  { screen: 'rykv', file: 'rykv.html', title: 'gkill サンプル（ライフログビュー）' },
  { screen: 'mi', file: 'mi.html', title: 'gkill サンプル（タスク）' },
]

// 引数を読む。
//   --source <フォルダ>  マニュアル・サンプルデータ・画面の文字を取るリポジトリ（省略時はこのリポジトリ）。公開のときはリリースのタグを checkout した場所
//   --server <exe>       サンプルを出力する gkill_server（省略時は build/test_bin/ のテスト用の exe）
//   --out <フォルダ>     組み立てる場所（省略時は build/pages）
export function parsePagesArgs(argv, root) {
  const options = { source: root, server: null, out: path.join(root, 'build', 'pages') }
  for (let i = 0; i < argv.length; i += 2) {
    const name = argv[i]
    const value = argv[i + 1]
    if (!['--source', '--server', '--out'].includes(name)) throw new Error(`未対応の引数: ${name}（使えるのは --source / --server / --out）`)
    if (value === undefined || value.startsWith('--')) throw new Error(`${name} に値が無い`)
    options[name.slice(2)] = path.resolve(root, value)
  }
  // 組み立てる前に中を空にするので、生成物の保存先（build/）の外は受け付けない
  const rel = path.relative(path.join(root, 'build'), options.out)
  if (rel === '' || rel.startsWith('..') || path.isAbsolute(rel)) throw new Error(`--out は build/ の下のフォルダにする: ${options.out}`)
  return options
}

const escapeText = (text) => text.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;')
const escapeAttr = (text) => escapeText(text).replace(/"/g, '&quot;')

// サイトの中での、ページの場所。入口ページは index.html を付けない（同じページのアドレスを2つにしない）
export function pagePath(name, lang) {
  return `${lang === 'ja' ? '' : `${lang}/`}${name === 'index.html' ? '' : name}`
}

// 今のページから見た相対パス。from と to はサイトの直下からのパス
function relative(from, to) {
  const up = '../'.repeat(from.split('/').length - 1)
  return `${up}${to}` || './'
}

// 正式なアドレスと、同じ内容の別の言語のページ。7言語のどれでもない人には英語を勧める
function alternateTags(pathOf, lang, langs) {
  const url = (l) => `${SITE_URL}${pathOf(l)}`
  return [
    `<link rel="canonical" href="${url(lang)}">`,
    ...langs.map((l) => `<link rel="alternate" hreflang="${l}" href="${url(l)}">`),
    `<link rel="alternate" hreflang="x-default" href="${url('en')}">`,
  ]
}

function languageLinks(from, pathOf, lang, langs) {
  return langs.map((l) => `<a href="${relative(from, pathOf(l))}" lang="${l}" hreflang="${l}"${l === lang ? ' aria-current="true"' : ''}>${LANGUAGES[l].name}</a>`)
}

// 必ず1か所だけ置き換える。原稿の形が変わったときに、気づかないうちに付け忘れない
function replaceOnce(html, pattern, replacer, what) {
  const count = html.match(new RegExp(pattern.source, `${pattern.flags}g`))?.length ?? 0
  if (count !== 1) throw new Error(`${what} が ${count} か所ある（1か所のはず）`)
  return html.replace(pattern, replacer)
}

// 手で書いたページ（日本語）を、1つの言語のページにする。
// texts は resources/pages/texts/〈言語〉.json の中身。日本語は null
export function localizePage(html, { name, lang, texts }) {
  const page = name.replace('.html', '')
  const from = pagePath(name, lang)
  const t = texts && { ...texts.common, ...texts[page] }
  const text = (key) => {
    if (!t[key]) throw new Error(`${lang} の文が無い: ${page} の ${key}`)
    return t[key]
  }
  let out = html.replace(/\r\n/g, '\n').replace(/<!--[\s\S]*?-->\s*/g, '')

  if (t) {
    out = replaceOnce(out, /<html lang="ja"/, () => `<html lang="${lang}"`, `${name} の lang`)
    out = replaceOnce(out, /<title>[^<]*<\/title>/, () => `<title>${escapeText(text('title'))}</title>`, `${name} の題名`)
    out = replaceOnce(out, /(<meta name="description" content=")[^"]*"/, (_, head) => `${head}${escapeAttr(text('description'))}"`, `${name} の説明文`)
    // 文は自分たちで書いた JSON だけで、<kbd> や <br> を含むのでそのまま入れる
    out = out.replace(/<(\w+)([^>]*?) data-t="([\w-]+)"([^>]*)>[\s\S]*?<\/\1>/g, (_, tag, before, key, after) => `<${tag}${before}${after}>${text(key)}</${tag}>`)
    out = out.replace(/ data-alt="([\w-]+)" alt="[^"]*"/g, (_, key) => ` alt="${escapeAttr(text(key))}"`)
  }
  out = out.replace(/ data-(?:t|alt)="[\w-]+"/g, '')
  // 動画は日本語版と英語版だけ。日本語のほかは英語版を載せる
  const unused = lang === 'ja' ? 'en' : 'ja'
  out = out.replace(new RegExp(`^( *)<div data-videos="${unused}"[^>]*>[\\s\\S]*?^\\1</div>\\n`, 'm'), '')
    .replace(/<div data-videos="\w+"[^>]*>/, '<div>')

  // リンク先。入口ページは「./」、マニュアルはこの言語のもの、画像などはサイトの直下のもの
  out = out.replace(/(\s(?:href|src)=")([^"]*)"/g, (whole, head, url) => {
    if (/^(?:#|[a-z][a-z0-9+.-]*:)/i.test(url)) return whole
    if (/^index\.html(?:#|$)/.test(url)) return `${head}./${url.slice('index.html'.length)}"`
    if (PAGES.includes(url.replace(/#.*$/, ''))) return whole
    return `${head}${relative(from, url.replace(/^manual\/ja\//, `manual/${lang}/`))}"`
  })

  const pathOf = (l) => pagePath(name, l)
  out = replaceOnce(out, /( *)(<nav class="langs"[^>]*>)<\/nav>/, (_, indent, nav) => [
    `${indent}${nav}`,
    ...languageLinks(from, pathOf, lang, LANGS).map((a) => `${indent}  ${a}`),
    `${indent}</nav>`,
  ].join('\n'), `${name} の言語の切り替え`)

  const title = out.match(/<title>([^<]*)<\/title>/)[1].replace(/"/g, '&quot;')
  const description = out.match(/<meta name="description" content="([^"]*)"/)[1]
  const head = [
    ...alternateTags(pathOf, lang, LANGS),
    '<meta property="og:type" content="website">',
    '<meta property="og:site_name" content="gkill">',
    `<meta property="og:locale" content="${LANGUAGES[lang].locale}">`,
    `<meta property="og:title" content="${title}">`,
    `<meta property="og:description" content="${description}">`,
    `<meta property="og:url" content="${SITE_URL}${from}">`,
    `<meta property="og:image" content="${SITE_URL}images/share.${lang === 'ja' ? 'ja' : 'en'}.png">`,
    '<meta property="og:image:width" content="1200">',
    '<meta property="og:image:height" content="630">',
    '<meta name="twitter:card" content="summary_large_image">',
  ]
  return replaceOnce(out, /<\/head>/, () => `${head.map((tag) => `  ${tag}\n`).join('')}</head>`, `${name} の </head>`)
}

// サイトに載せるマニュアル1ページに、題名のアプリ名・説明文・別の言語へのリンク・入口ページへのリンクを付ける。
// アプリの中のヘルプには要らないので、原稿（resources/manual_src/）ではなく、コピーしたあとの HTML に付ける。
// langs は同じページがある言語、home は入口ページへのリンクの文
export function decorateManual(html, { file, lang, langs, home }) {
  const what = `manual/${lang}/${file}`
  const pathOf = (l) => `manual/${l}/${file}`
  const from = pathOf(lang)
  const first = html.match(/<p(?: [^>]*)?>([\s\S]*?)<\/p>/)?.[1].replace(/<[^>]+>/g, '').replace(/\s+/g, ' ').trim()
  if (!first) throw new Error(`${what} の最初の段落が無い`)
  // 長い段落は、文字参照（&gt; など）の途中で切らないようにして短くする
  const description = first.length <= 200 ? first : `${first.slice(0, 199).replace(/&\w*$/, '')}…`
  const head = [
    `<meta name="description" content="${description.replace(/"/g, '&quot;')}">`,
    ...alternateTags(pathOf, lang, langs),
    '<style>.site-nav { display: flex; flex-wrap: wrap; gap: 4px 14px; margin-bottom: 16px; font-size: 0.85em; } .site-nav a { color: #1976D2; } .site-nav a:first-child { margin-right: auto; } .site-nav a[aria-current] { color: inherit; font-weight: bold; text-decoration: none; } body.dark .site-nav a { color: #64B5F6; }</style>',
  ]
  const nav = [`<a href="${relative(from, pagePath('index.html', lang))}">${escapeText(home)}</a>`, ...languageLinks(from, pathOf, lang, langs)]
  let out = replaceOnce(html, /<title>([^<]*) - [^<]*<\/title>/, (_, title) => `<title>${title} - ${LANGUAGES[lang].help}</title>`, `${what} の題名`)
  out = replaceOnce(out, /<\/head>/, () => `${head.map((tag) => `  ${tag}\n`).join('')}</head>`, `${what} の </head>`)
  return replaceOnce(out, /<body>\r?\n/, (body) => `${body}<nav class="site-nav" aria-label="gkill">\n${nav.map((a) => `  ${a}\n`).join('')}</nav>\n`, `${what} の <body>`)
}

// サンプルは 13 MB ほどあり（サンプルデータの出力で測った値）、説明も無いので、検索結果には出さない
export function hideFromSearch(html) {
  if (!html.includes('<head>')) throw new Error('<head> が無い')
  return html.replace('<head>', () => '<head>\n  <meta name="robots" content="noindex">')
}

// 検索エンジンに渡すページの一覧。paths はサイトの直下からのパス
export function sitemapXml(paths) {
  return `<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${paths.map((p) => `  <url><loc>${SITE_URL}${p}</loc></url>\n`).join('')}</urlset>\n`
}

// ページが開くファイルの一覧（サイトの直下からのパス）。1つでも無ければ公開しない。
// from はこのページの場所。SITE_URL から始まるアドレス（別の言語のページや共有用の画像）も調べる
export function linkedFiles(html, from) {
  const files = new Set()
  const body = html.replace(/<!--[\s\S]*?-->/g, '').replace(/<script>[\s\S]*?<\/script>/g, '')
  for (const [, attr, url] of body.matchAll(/\s(href|src|content)="([^"]*)"/g)) {
    if (attr === 'content' && !url.startsWith(SITE_URL)) continue
    if (url.startsWith('#') || (/^[a-z][a-z0-9+.-]*:/i.test(url) && !url.startsWith(SITE_URL))) continue
    const { href } = new URL(url.replace(/[?#].*$/, ''), `${SITE_URL}${from}`)
    if (!href.startsWith(SITE_URL)) throw new Error(`サイトの外を指している: ${from || 'index.html'} の ${url}`)
    const file = href.slice(SITE_URL.length)
    files.add(file === '' || file.endsWith('/') ? `${file}index.html` : file)
  }
  return [...files]
}

// 入口ページが再生する動画の名前（documents/video/ と同じ名前）
export function videoFiles(html) {
  return linkedFiles(html, '').filter((f) => f.startsWith('video/')).map((f) => f.slice('video/'.length))
}
