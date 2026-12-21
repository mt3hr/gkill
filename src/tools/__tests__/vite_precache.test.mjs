// vite.config.ts の collect_mermaid_only_chunks（mermaid だけが使うチャンクを PWA の precache から外す）のテスト。
// 名前のパターンでは外しきれない（elk の 1.5MB が漏れていた）ので、チャンクの import のつながりで判定している。
import { describe, expect, it } from 'vitest'
import { collect_mermaid_only_chunks, mermaidOnlyChunksOutOfPrecache } from '../../../vite.config.ts'

/** テスト用のチャンク。名前は Vite の出力の形を真似た架空のもの。 */
function chunk(fileName, { isEntry = false, facade = null, imports = [], dynamicImports = [] } = {}) {
  return { type: 'chunk', fileName, isEntry, facadeModuleId: facade, imports, dynamicImports }
}

function bundle_of(...items) {
  return Object.fromEntries(items.map((item) => [item.fileName, item]))
}

const MERMAID_FACADE = '/repo/node_modules/mermaid/dist/mermaid.core.mjs'

describe('collect_mermaid_only_chunks', () => {
  it('mermaid 本体の動的 import の先にしか無いチャンクだけを返す', () => {
    const bundle = bundle_of(
      chunk('assets/index-A.js', { isEntry: true, imports: ['assets/shared-B.js'], dynamicImports: ['assets/rykv-page-C.js', 'assets/mermaid.core-D.js'] }),
      chunk('assets/rykv-page-C.js', { imports: ['assets/shared-B.js', 'assets/d3-line-E.js'] }),
      chunk('assets/shared-B.js'),
      chunk('assets/d3-line-E.js'),
      chunk('assets/mermaid.core-D.js', { facade: MERMAID_FACADE, imports: ['assets/d3-line-E.js', 'assets/grid-F.js'], dynamicImports: ['assets/elk-G.js'] }),
      chunk('assets/grid-F.js'),
      chunk('assets/elk-G.js', { imports: ['assets/elk-worker-H.js'] }),
      chunk('assets/elk-worker-H.js'),
      { type: 'asset', fileName: 'index.html' },
    )
    expect([...collect_mermaid_only_chunks(bundle)].sort()).toEqual([
      'assets/elk-G.js',
      'assets/elk-worker-H.js',
      'assets/grid-F.js',
      'assets/mermaid.core-D.js',
    ])
  })

  it('画面からも静的に import するチャンクは mermaid と共有していても残す', () => {
    const bundle = bundle_of(
      chunk('assets/index-A.js', { isEntry: true, dynamicImports: ['assets/mermaid.core-D.js'], imports: ['assets/d3-line-E.js'] }),
      chunk('assets/d3-line-E.js'),
      chunk('assets/mermaid.core-D.js', { facade: MERMAID_FACADE, imports: ['assets/d3-line-E.js'] }),
    )
    expect([...collect_mermaid_only_chunks(bundle)]).toEqual(['assets/mermaid.core-D.js'])
  })

  it('Windows の区切り文字のパスでも mermaid 本体と判定する', () => {
    const bundle = bundle_of(
      chunk('assets/index-A.js', { isEntry: true, dynamicImports: ['assets/mermaid.core-D.js'] }),
      chunk('assets/mermaid.core-D.js', { facade: 'C:\\repo\\node_modules\\mermaid\\dist\\mermaid.core.mjs' }),
    )
    expect([...collect_mermaid_only_chunks(bundle)]).toEqual(['assets/mermaid.core-D.js'])
  })
})

describe('mermaidOnlyChunksOutOfPrecache', () => {
  it('generateBundle で集めたチャンクを manifest から外す。index.html が入口でないビルド（Service Worker 自身）では集め直さない', () => {
    const { plugin, manifest_transform } = mermaidOnlyChunksOutOfPrecache()
    const app_bundle = bundle_of(
      chunk('assets/index-A.js', { isEntry: true, facade: '/repo/index.html', dynamicImports: ['assets/mermaid.core-D.js'] }),
      chunk('assets/mermaid.core-D.js', { facade: MERMAID_FACADE }),
    )
    plugin.generateBundle.call({}, {}, app_bundle)
    plugin.generateBundle.call({}, {}, bundle_of(chunk('serviceWorker.js', { isEntry: true, facade: '/repo/src/client/serviceWorker.ts' })))

    const entries = [
      { url: 'assets/index-A.js', revision: null, size: 10 },
      { url: 'assets/mermaid.core-D.js', revision: null, size: 20 },
      { url: 'index.html', revision: 'abc', size: 1 },
    ]
    const { manifest } = manifest_transform(entries)
    expect(manifest.map((entry) => entry.url)).toEqual(['assets/index-A.js', 'index.html'])
  })
})
