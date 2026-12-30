// GitHub Pages のサイトを組み立てる道具（build_pages.mjs）の、ブラウザも exe も使わない部品。
// テストは src/tools/__tests__/pages.test.mjs。

import path from 'node:path'

// resources/pages/ に置いてある、手で書いたページ
export const PAGES = ['index.html', 'story.html', 'why.html']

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

// ページが開くファイルの一覧（サイトの中の相対パス）。1つでも無ければ公開しない。
// マニュアルへのリンクは HTML には日本語の分だけがあり、ほかの言語は pages.js が
// manual/〈言語〉/〈同じページ〉 に書き換えるので、全言語に広げて調べる
export function requiredFiles(html, langs) {
  const files = new Set()
  const body = html.replace(/<!--[\s\S]*?-->/g, '').replace(/<script>[\s\S]*?<\/script>/g, '')
  for (const [, url] of body.matchAll(/\s(?:href|src)="([^"]*)"/g)) {
    if (/^(?:#|\?|[a-z][a-z0-9+.-]*:)/i.test(url)) continue
    const file = url.replace(/[?#].*$/, '')
    const manual = file.match(/^manual\/ja\/(.+)$/)
    if (manual) for (const lang of langs) files.add(`manual/${lang}/${manual[1]}`)
    else files.add(file)
  }
  return [...files]
}

// 入口ページが再生する動画の名前（documents/video/ と同じ名前）
export function videoFiles(html) {
  return requiredFiles(html, []).filter((f) => f.startsWith('video/')).map((f) => f.slice('video/'.length))
}
