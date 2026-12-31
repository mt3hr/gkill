import { fileURLToPath, URL } from 'node:url'

import { defineConfig } from 'vite'
import vue from '@vitejs/plugin-vue'
import vueDevTools from 'vite-plugin-vue-devtools'
import { VitePWA } from 'vite-plugin-pwa'
import vuetify from 'vite-plugin-vuetify'
import type { Plugin } from 'vite'
import package_json from './package.json'

/**
 * Material Design Icons のWebフォントを woff2 のみに絞る。
 *
 * @mdi/font の CSS は @font-face で eot/woff2/woff/ttf の4形式を列挙しているため、
 * 何もしないと Vite が4ファイル全部 (計3.6MB) を出力してしまう。
 * gkill の対象は PWA / WebView (Android minSdk 26) なので woff2 非対応環境は無い。
 * url() の参照を消せば Vite はそのアセットを出力しない。
 */
export function mdiWoff2Only(): Plugin {
  return {
    name: 'gkill-mdi-woff2-only',
    enforce: 'pre',
    transform: {
      // filter を付けないと全モジュール (3900件超) でフック呼び出しが発生してビルドが遅くなる
      filter: { id: '**/@mdi/font/**/*.css' },
      handler(code: string) {
        const replaced = code
          // 単独の eot 指定 (IE互換用の1行目)
          .replace(/src:\s*url\([^)]*\.eot[^)]*\);/g, '')
          // src リスト内の eot / woff / ttf エントリ
          .replace(/url\([^)]*\.eot[^)]*\)\s*format\(["']embedded-opentype["']\),?\s*/g, '')
          .replace(/,?\s*url\([^)]*\.woff\?[^)]*\)\s*format\(["']woff["']\)/g, '')
          .replace(/,?\s*url\([^)]*\.ttf[^)]*\)\s*format\(["']truetype["']\)/g, '')
        return replaced === code ? null : { code: replaced, map: null }
      },
    },
  }
}

/**
 * PWA の manifest に書く theme_color。新しい Android Chrome は、インストールした PWA の画面の一番下
 * (ナビゲーションバーの部分) をこの色で塗り、ページからは変えられない。
 * plugins/vuetify.ts の app-bar と同じ値にする (theme-color.test.ts が比べる)。
 */
const web_manifest_theme_color = { light: '#2672ed', dark: '#1d3b66' }

/**
 * ダークテーマ用の manifest (manifest-dark.webmanifest) を出す。違うのは theme_color だけ。
 *
 * ページが読む URL は常に /manifest.webmanifest で、サーバが Cookie の use_dark_theme を見て
 * どちらの中身を返すかを選ぶ (web_manifest_theme.go)。URL を分けないのは、インストール済みの PWA が
 * 別のアプリの manifest と見なされて更新されなくなるのを避けるため。
 * VitePWA が出した manifest を読むので、plugins の中で VitePWA より後ろに置く。
 */
function darkWebManifest(): Plugin {
  return {
    name: 'gkill-dark-web-manifest',
    apply: 'build',
    enforce: 'post',
    generateBundle(_options, bundle) {
      const light = bundle['manifest.webmanifest']
      if (light?.type !== 'asset') {
        this.error('manifest.webmanifest が無いので、ダークテーマ用の manifest を作れません')
      }
      const manifest = JSON.parse(String(light.source)) as Record<string, unknown>
      this.emitFile({
        type: 'asset',
        fileName: 'manifest-dark.webmanifest',
        source: JSON.stringify({ ...manifest, theme_color: web_manifest_theme_color.dark }),
      })
    },
  }
}

/** collect_mermaid_only_chunks が見るチャンクの欄（Rollup / Rolldown の OutputChunk の一部）。 */
export interface PrecacheChunkLike {
  type: 'chunk' | 'asset'
  fileName: string
  isEntry?: boolean
  facadeModuleId?: string | null
  imports?: string[]
  dynamicImports?: string[]
}

/** mermaid 本体を入口とするチャンクかどうか。`await import('mermaid')` で作られるチャンクがこれに当たる。 */
function is_mermaid_entry_chunk(chunk: PrecacheChunkLike): boolean {
  const facade = (chunk.facadeModuleId ?? '').replaceAll('\\', '/')
  return facade.includes('/node_modules/mermaid/')
}

/**
 * mermaid を読み込んだときにしか使わないチャンクのファイル名を返す。
 *
 * 入口のチャンクから import と動的 import をたどり、mermaid 本体への動的 import の先だけはたどらない。
 * たどり着かなかったチャンクは mermaid 経由でしか読まれない。
 * mermaid は図の種類ごとに小さいチャンク（elk・gitGraph・radar など）を作り、名前がバージョンごとに増えるので、
 * 名前のパターンで除外すると漏れる（elk の 1.5MB が漏れて全員のインストール時に読まれていた）。
 * 画面からも使うチャンク（d3 の一部など）はたどり着くので除外されない。
 */
export function collect_mermaid_only_chunks(bundle: Record<string, PrecacheChunkLike>): Set<string> {
  const chunks = new Map<string, PrecacheChunkLike>()
  for (const item of Object.values(bundle)) {
    if (item.type === 'chunk') {
      chunks.set(item.fileName, item)
    }
  }
  const reached = new Set<string>()
  const stack: string[] = []
  for (const chunk of chunks.values()) {
    if (chunk.isEntry) {
      stack.push(chunk.fileName)
    }
  }
  while (stack.length !== 0) {
    const file_name = stack.pop()!
    if (reached.has(file_name)) {
      continue
    }
    reached.add(file_name)
    const chunk = chunks.get(file_name)
    if (!chunk) {
      continue
    }
    for (const next of chunk.imports ?? []) {
      stack.push(next)
    }
    for (const next of chunk.dynamicImports ?? []) {
      const next_chunk = chunks.get(next)
      if (next_chunk && is_mermaid_entry_chunk(next_chunk)) {
        continue
      }
      stack.push(next)
    }
  }
  const mermaid_only = new Set<string>()
  for (const file_name of chunks.keys()) {
    if (!reached.has(file_name)) {
      mermaid_only.add(file_name)
    }
  }
  return mermaid_only
}

/**
 * mermaid を読み込んだときにしか使わないチャンクを PWA の precache から外すプラグインと、
 * vite-plugin-pwa の manifestTransforms に渡す関数の組。
 *
 * 外したチャンクは serviceWorker.ts の gkill-lazy-chunk-cache が初めて使ったときに保存するので、機能は落ちない。
 * vite-plugin-pwa は precache の一覧を closeBundle で作るので、generateBundle で集めた結果が間に合う。
 * Service Worker 自身のビルド（index.html を出さない）では集め直さない。
 */
export function mermaidOnlyChunksOutOfPrecache(): {
  plugin: Plugin
  manifest_transform: <T extends { url: string }>(entries: T[]) => { manifest: T[], warnings: string[] }
} {
  let mermaid_only = new Set<string>()
  return {
    plugin: {
      name: 'gkill-mermaid-only-chunks-out-of-precache',
      apply: 'build',
      generateBundle(_options, bundle) {
        // index.html の asset は Vite 自身の generateBundle が出すので、ここではまだ無いことがある。
        // 入口のチャンクが index.html から作られたかで、画面本体のビルドかどうかを見分ける
        const is_app_build = Object.values(bundle).some(item => item.type === 'chunk' && item.isEntry
          && (item.facadeModuleId ?? '').replaceAll('\\', '/').endsWith('/index.html'))
        if (!is_app_build) {
          return
        }
        mermaid_only = collect_mermaid_only_chunks(bundle as unknown as Record<string, PrecacheChunkLike>)
      },
    },
    manifest_transform<T extends { url: string }>(entries: T[]) {
      return {
        manifest: entries.filter(entry => !mermaid_only.has(entry.url)),
        warnings: [],
      }
    },
  }
}

/**
 * PWA の precache から除外するチャンク。
 *
 * mermaid は classes/mermaid-render.ts で動的 import しており、mermaid記法を含む記録を
 * 開いたときだけ必要。precache に入れると全ユーザがインストール時に3.3MBダウンロードすることになる。
 * mermaid だけが使うチャンクは名前によらず mermaidOnlyChunksOutOfPrecache が外す。下の名前の一覧は
 * 以前からの除外で、mermaid 以外のもの（ロケールなど）も含むのでそのまま残す。
 */
const precacheGlobIgnores = [
  '**/node_modules/**/*',
  'assets/*Diagram-*.js',
  'assets/*diagram-*.js',
  'assets/diagram-*.js',
  'assets/chunk-*.js',
  'assets/cytoscape.esm-*.js',
  'assets/katex-*.js',
  'assets/dagre-*.js',
  'assets/graphlib-*.js',
  'assets/rough.esm-*.js',
  'assets/mermaid*.js',
  'assets/*-definition-*.js',
  'assets/swimlanes-*.js',
  'assets/cose-bilkent-*.js',
  'assets/purify.es-*.js',
  'assets/marked.esm-*.js',
  // ja以外のロケール (i18n.ts で動的import)。使う1言語だけランタイムキャッシュされればよい
  'assets/en-*.js',
  'assets/zh-*.js',
  'assets/ko-*.js',
  'assets/es-*.js',
  'assets/fr-*.js',
  'assets/de-*.js',
]


// https://vitejs.dev/config/
export default defineConfig(({ command }) => {
  // minifyはデフォルトで有効。デバッグで読めるJSが欲しいときだけ MINIFY=false を指定する。
  // デフォルトoffだと install_server (= prepare_install -> build) が
  // 未minifyの5MB近いJSをそのままGoバイナリに埋め込んでしまう。
  const minify = (process.env.MINIFY ?? 'true') === 'true'
  // GKILL_API_PROXY_TARGET でproxy先を上書きできる
  // (`npm run dev -- --api=<url>` がこれを設定する。E2Eが空きポートで起動したサーバ向けにも使う)
  const api_target = process.env.GKILL_API_PROXY_TARGET ?? 'http://localhost:9999'
  // gkillのTLS証明書は自己署名なので、https宛のproxyはデフォルト (secure: true) だと
  // 「self-signed certificate」で全リクエストが失敗する。devサーバのproxy限定の設定で、
  // ビルド成果物には影響しない (targetがhttpのときは無視される)
  const api_proxy = { target: api_target, secure: false }
  const mermaid_only_chunks = mermaidOnlyChunksOutOfPrecache()
  return {
    build: {
      minify: minify,
      // 生成物は build/ の下へ集める（prepare_install が embed/html へコピーする。追跡しない）
      outDir: 'build/web',
    },
    plugins: [
      mdiWoff2Only(),
      vue({
        script: {
          propsDestructure: true,
        },
      }),
      // テンプレートで実際に使われている Vuetify コンポーネントだけを import する。
      // これが無いと plugins/vuetify.ts の一括登録で全コンポーネント + 全CSSがバンドルされる
      vuetify({ autoImport: true }),
      mermaid_only_chunks.plugin,
      // devサーバのときだけ入れる。判定はViteが渡す command で行う
      // (process.env.NODE_ENV はViteがいつ設定するかに依存するので、
      // 「本番ビルドにdev用プラグインが混ざる」形の不具合に気づけないことがある)
      ...(command === 'serve' ? [vueDevTools()] : []),
      VitePWA({
        registerType: 'autoUpdate',
        injectRegister: 'auto',
        strategies: 'injectManifest',
        srcDir: 'src/client',
        filename: 'serviceWorker.ts',
        // manifest の取得に Cookie を付ける。付けないと、サーバがテーマを見分けられず常にライトの色を返す
        useCredentials: true,
        manifest: {
          version: package_json.version,
          // 以下3つは vite-plugin-pwa のデフォルト値 ('#42b883' / '#ffffff' / 'en') と
          // マージされる。デフォルトのまま放置すると「ビルドは通るが表示だけ違う」形の不具合になるので、
          // デフォルトと同じ値になるものも含めて明示的に固定すること。
          //
          // ライトテーマの色。ダークテーマの利用者には、サーバが manifest-dark.webmanifest の中身を返す (darkWebManifest)。
          // ステータスバーは <meta name="theme-color"> の色になり、テーマの切り替えにも合わせて変わる (classes/theme-color.ts)
          theme_color: web_manifest_theme_color.light,
          // 起動スプラッシュの背景。manifestはテーマ切り替えに追従できないので、
          // デフォルトテーマ (gkill_theme) の background に合わせた固定値にする。
          // ダークテーマ利用時は起動時だけ白くなるが、これは避けられない
          background_color: '#ffffff',
          // i18n.ts の locale / fallbackLocale と index.html の <html lang> に合わせる
          lang: 'ja',
          icons: [{
            src: "favicon.png",
            sizes: "144x144",
            type: "image/png",
            purpose: "any"
          }],
          share_target: {
            action: '/share-target',
            method: 'POST',
            enctype: 'multipart/form-data',
            params: {
              title: 'title',
              text: 'text',
              url: 'url'
            }
          }
        // eslint-disable-next-line @typescript-eslint/no-explicit-any
        } as any,
        injectManifest: {
          maximumFileSizeToCacheInBytes: 10 * 1024 ** 2,
          globIgnores: precacheGlobIgnores,
          manifestTransforms: [mermaid_only_chunks.manifest_transform],
        },
        workbox: {
          maximumFileSizeToCacheInBytes: 10 * 1024 ** 2,
          globIgnores: precacheGlobIgnores,
        },
      }),
      darkWebManifest(),
    ],
    server: {
      // **E2E の成果物を監視対象から外すこと。** Playwright は実行中に build/playwright/ へ
      // トレース・スクリーンショット・HTML レポートを書く。
      // dev サーバの監視はこれらの変更を検出して開いているページを再読み込みさせるので、
      // 別のワーカーが遷移中だと page.goto が net::ERR_ABORTED で失敗する。
      // しかも失敗が成果物を増やす → 再読み込みが増える → さらに失敗、と連鎖する。
      // .gitignore には入っているが、dev サーバの監視は .gitignore を見ない。
      // build/ は生成物の出力先（Playwright の出力・ビルド結果・インストーラーの作業フォルダ）なので丸ごと外す
      watch: {
        ignored: ['**/build/**', '**/release/**'],
      },
      // gkill_serverが配信する非SPAパスをまとめてproxyする。
      // SPAルート (/rykv, /kftl, /mi など) はvue-routerが処理するのでproxyしない
      proxy: {
        '/api': api_proxy,
        '/files': api_proxy, // IDFファイル・サムネイル
        '/zip_cache': api_proxy, // ZIP展開キャッシュ
        '/plugin_attachments': api_proxy, // プラグインの写真・動画
        '/resources/manual': api_proxy, // ヘルプHTML
      },
    },
    // **動的 import するものはここに挙げること。** mermaid と dompurify は
    // 図を含む Markdown を開いたときだけ読む（mermaid-render.ts の await import）。
    // 事前バンドルから漏れると、最初にその画面を開いた瞬間に dev サーバが
    // 依存を検出し直して再バンドルし、開いている全ページを強制再読み込みする。
    // E2E だと遷移中のワーカーが一緒に失敗する。
    optimizeDeps: {
      include: ['mermaid', 'dompurify'],
    },
    resolve: {
      alias: {
        '@': fileURLToPath(new URL('./src/client', import.meta.url))
      }
    },
    define: {
      // 本番ビルドへ Vue DevTools 連携コードを残すかどうか。true にすると
      // vue-router が同梱する @vue/devtools-api (コンポーネントインスペクタの
      // オーバーレイ一式) がそのまま本番バンドルに載る。
      // デバッグで本番ビルドにDevToolsを繋ぎたいときだけ一時的に true に戻すこと
      __VUE_PROD_DEVTOOLS__: false,
    },
  }
})
