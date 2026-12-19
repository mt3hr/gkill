// マニュアル生成の共有ロジック。
// build_manuals.mjs（書き出し）と verify_docs.mjs（生成物が最新かどうかの検証）が共用する。

import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { applyA11y } from './manual_a11y.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
export const ROOT = path.resolve(__dirname, '..', '..')
export const SRC_DIR = path.join(ROOT, 'resources', 'manual_src')
// 本文に載せるキャプチャの保存先（1次格納先。追跡する）。言語ごとのフォルダに置き、
// 生成で build/manual/{lang}/images/ へコピーする。本文からは `images/<ファイル名>` で指す。
// 撮り直しは src/tools/manual_capture/（npm run manual_capture）。
export const IMAGES_DIR = path.join(ROOT, 'resources', 'manual_images')
// 生成物は build/ の下へ出す（追跡しない。prepare_install が embed/manual へコピーする）
export const OUT_DIR = path.join(ROOT, 'build', 'manual')
// 本文に載せてよい画像の形式。バイナリに埋め込まれるので、写真向けの重い形式は足さない。
export const IMAGE_FILE_RE = /^[a-z0-9][a-z0-9-]*\.(png|webp)$/

function fillTemplate(layout, { lang, title, content }) {
  return layout
    .split('{{lang}}').join(lang)
    .split('{{title}}').join(title)
    .split('{{content}}').join(content)
}

function parseFragment(frag, file) {
  const nl = frag.indexOf('\n')
  if (nl < 0) throw new Error(`不正なフラグメント（改行なし）: ${file}`)
  const titleLine = frag.slice(0, nl)
  const m = titleLine.match(/^<!-- title: ([\s\S]*?) -->$/)
  if (!m) throw new Error(`title コメントが見つからない: ${file}`)
  return { title: m[1], content: frag.slice(nl + 1) }
}

// 全ページをメモリ上で生成し、[{ relPath, outPath, content }] を返す（書き出しはしない）。
const readLF = (p) => fs.readFileSync(p, 'utf8').replace(/\r\n/g, '\n')

export function renderAll() {
  const layout = readLF(path.join(SRC_DIR, '_layout.html'))
  const langs = fs.readdirSync(SRC_DIR).filter((d) =>
    fs.statSync(path.join(SRC_DIR, d)).isDirectory())

  const results = []
  for (const lang of langs) {
    const langDir = path.join(SRC_DIR, lang)
    const pages = fs.readdirSync(langDir).filter((f) => f.endsWith('.html'))
    for (const page of pages) {
      const frag = readLF(path.join(langDir, page))
      const { title, content } = parseFragment(frag, `${lang}/${page}`)
      const html = fillTemplate(layout, { lang, title, content: applyA11y(content) })
      results.push({
        relPath: `build/manual/${lang}/${page}`,
        outPath: path.join(OUT_DIR, lang, page),
        content: html,
      })
    }
  }
  return results
}

const isDir = (p) => fs.existsSync(p) && fs.statSync(p).isDirectory()

// 画像のコピーの一覧 [{ lang, file, srcPath, outPath, relPath }]（書き出しはしない）。
// resources/manual_images/{lang}/ の直下のファイルだけを見る。形式・名前の決まり（IMAGE_FILE_RE）に
// 合わないファイルはコピーしない（verify_docs がエラーにする）。
export function listImageCopies(imagesDir = IMAGES_DIR, outDir = OUT_DIR) {
  if (!isDir(imagesDir)) return []
  const copies = []
  for (const lang of fs.readdirSync(imagesDir).filter((d) => isDir(path.join(imagesDir, d))).sort()) {
    const langDir = path.join(imagesDir, lang)
    for (const file of fs.readdirSync(langDir).filter((f) => IMAGE_FILE_RE.test(f)).sort()) {
      copies.push({
        lang,
        file,
        srcPath: path.join(langDir, file),
        outPath: path.join(outDir, lang, 'images', file),
        relPath: `build/manual/${lang}/images/${file}`,
      })
    }
  }
  return copies
}

// 本文の <img> を取り出す。属性の順は問わず、src と alt の値（無ければ null）を返す。
export function extractImageRefs(html) {
  const refs = []
  for (const m of html.matchAll(/<img\b([^>]*)>/gi)) {
    const attr = (name) => {
      const a = m[1].match(new RegExp(`\\s${name}\\s*=\\s*(?:"([^"]*)"|'([^']*)')`, 'i'))
      return a ? (a[1] ?? a[2]) : null
    }
    refs.push({ src: attr('src'), alt: attr('alt') })
  }
  return refs
}

// 本文の <img> 1つの決まりを確かめ、問題の説明の配列を返す（無ければ空）。
//   - src は `images/<ファイル名>` だけ（外部 URL・絶対パス・サブフォルダ・別の言語のフォルダを指さない）
//   - そのファイルがその言語の resources/manual_images/{lang}/ にある（available はファイル名の集合）
//   - alt が空でない（読み上げと、画像が出ないときの代わりの文。用語検査も alt を読む）
export function imageRefProblems(ref, available) {
  const problems = []
  const src = ref.src ?? ''
  const m = src.match(/^images\/([^/?#]+)$/)
  if (!m) {
    problems.push(`src は images/<ファイル名> で書く: 「${src}」`)
  } else if (!IMAGE_FILE_RE.test(m[1])) {
    problems.push(`画像のファイル名は英小文字・数字・ハイフンの .png / .webp: 「${m[1]}」`)
  } else if (!available.has(m[1])) {
    problems.push(`画像が resources/manual_images/ に無い: 「${m[1]}」`)
  }
  if (!ref.alt || !ref.alt.trim()) problems.push(`alt が空: 「${src}」`)
  return problems
}
