// マニュアルのキャプチャ撮影（capture.mjs）の純粋な部品。テストは src/tools/__tests__/manual_capture.test.mjs。
//
// 場面（scene）の形:
//   {
//     name: 'simple-record-view-overview',   // 出力名（拡張子なし。英小文字・数字・ハイフン）。マニュアル本文からは images/<name>.png で指す
//     page: 'simple-record-view',            // どのマニュアルページの画像か（--page の絞り込みに使う）
//     check: false,                          // true は確かめる用（--check のときだけ撮る。resources へは置かない）
//     path: '/simple_record_view',           // 開く画面（ログインの後に移る先）
//     viewport: { width: 1100, height: 680 },
//     showTutorial: false,                   // true なら起動時のチュートリアルを出したまま撮る（チュートリアルそのものを撮るとき）
//     prepare: async ({ page, lang, baseUrl, t }) => {}, // 撮る前の操作（任意。t は言語ファイルの表示文字列を取得する）
//     markers: [{ n: 1, selector: '...', anchor: 'center' }], // 番号マーク（任意）。n はマニュアルの表の番号と揃える
//     clip: { selectors: ['...'], padding: 8 }, // 切り抜き（任意。無ければ画面全体）
//     fullPage: false,                       // true ならページ全体を縦に長く撮る（clip とは併用しない）
//   }

import path from 'node:path'

export const SCENE_NAME_RE = /^[a-z0-9][a-z0-9-]*$/
export const MARKER_ANCHORS = ['center', 'top-left', 'top-right', 'bottom-left', 'bottom-right', 'left', 'right']
// 番号マークの直径（CSS px）。マニュアル本文の .mark（_layout.html）と同じ赤い丸に白い数字
export const MARKER_SIZE = 26

// 引数を読む。langs はマニュアルにある言語（resources/manual_src の言語フォルダ）。
// --lang を付けなければ、マニュアルにあるすべての言語を撮る（langs の順）。--lang ja,en のようにカンマで複数も選べる。
// allowed は受け付ける引数（腕時計の道具 wear_capture.mjs は --page / --check を取らない）
export function parseCaptureArgs(argv, langs, allowed = ['--lang', '--page', '--out', '--check']) {
  const options = { langs: [...langs], page: null, out: null, check: false }
  for (let i = 0; i < argv.length; i++) {
    const arg = argv[i]
    const [key, inline] = arg.includes('=') ? [arg.slice(0, arg.indexOf('=')), arg.slice(arg.indexOf('=') + 1)] : [arg, null]
    if (!allowed.includes(key)) throw new Error(`不明な引数: ${arg}`)
    const value = () => {
      const v = inline ?? argv[++i]
      if (v === undefined || v === '' || (inline === null && v.startsWith('--'))) throw new Error(`${key} に値が無い`)
      return v
    }
    switch (key) {
      case '--lang': {
        const picked = value().split(',').map((l) => l.trim())
        for (const l of picked) {
          if (!langs.includes(l)) throw new Error(`--lang はマニュアルにある言語から選ぶ: ${langs.join(' / ')}（${l} は無い）`)
        }
        options.langs = [...new Set(picked)]
        break
      }
      case '--page': options.page = value(); break
      case '--out': options.out = value(); break
      case '--check':
        if (inline !== null) throw new Error('--check は値を取らない')
        options.check = true
        break
      default: throw new Error(`不明な引数: ${arg}`)
    }
  }
  if (options.page !== null && !SCENE_NAME_RE.test(options.page)) throw new Error(`--page の形が違う: ${options.page}`)
  return options
}

// 言語ファイル（src/locales/<lang>.json の中身）から表示文字列を取得する関数を作る。
// 無いキーは投げる（キーの名前を間違えたまま、別の要素を探して撮ることがないように）
export function translator(messages, lang) {
  return (key) => {
    const v = messages[key]
    if (typeof v !== 'string' || v === '') throw new Error(`撮影: ${lang} の言語ファイルに ${key} が無い`)
    return v
  }
}

// 場面の定義を確かめる。おかしければ場面の名前を添えて投げる
export function validateScene(scene) {
  const where = `場面 ${scene?.name ?? '(名前なし)'}`
  if (!scene || typeof scene !== 'object') throw new Error('場面がオブジェクトでない')
  if (typeof scene.name !== 'string' || !SCENE_NAME_RE.test(scene.name)) throw new Error(`${where}: name は英小文字・数字・ハイフン`)
  if (typeof scene.page !== 'string' || !SCENE_NAME_RE.test(scene.page)) throw new Error(`${where}: page はマニュアルのページ名`)
  if (typeof scene.path !== 'string' || !scene.path.startsWith('/')) throw new Error(`${where}: path は / で始める`)
  const vp = scene.viewport
  if (!vp || !Number.isInteger(vp.width) || !Number.isInteger(vp.height) || vp.width < 200 || vp.height < 200) {
    throw new Error(`${where}: viewport は 200 以上の整数の width / height`)
  }
  if (scene.prepare !== undefined && typeof scene.prepare !== 'function') throw new Error(`${where}: prepare は関数`)
  if (scene.check !== undefined && typeof scene.check !== 'boolean') throw new Error(`${where}: check は真偽値`)
  if (scene.showTutorial !== undefined && typeof scene.showTutorial !== 'boolean') throw new Error(`${where}: showTutorial は真偽値`)
  if (scene.fullPage !== undefined && typeof scene.fullPage !== 'boolean') throw new Error(`${where}: fullPage は真偽値`)
  if (scene.fullPage && scene.clip !== undefined) throw new Error(`${where}: fullPage と clip は併用しない`)
  const seen = new Set()
  for (const m of scene.markers ?? []) {
    if (!Number.isInteger(m.n) || m.n < 1) throw new Error(`${where}: マークの n は 1 以上の整数`)
    if (seen.has(m.n)) throw new Error(`${where}: マークの n=${m.n} が重複`)
    seen.add(m.n)
    if (typeof m.selector !== 'string' || !m.selector) throw new Error(`${where}: マーク ${m.n} に selector が無い`)
    if (m.anchor !== undefined && !MARKER_ANCHORS.includes(m.anchor)) throw new Error(`${where}: マーク ${m.n} の anchor が違う: ${m.anchor}`)
  }
  if (scene.clip !== undefined) {
    const c = scene.clip
    if (!Array.isArray(c.selectors) || c.selectors.length === 0) throw new Error(`${where}: clip.selectors は1つ以上`)
    if (c.padding !== undefined && (!Number.isInteger(c.padding) || c.padding < 0)) throw new Error(`${where}: clip.padding は 0 以上の整数`)
  }
  return scene
}

// 場面の一覧を確かめ、名前の重複を止めてから、引数で絞った場面を返す
export function selectScenes(scenes, { page = null, check = false } = {}) {
  const names = new Set()
  for (const scene of scenes) {
    validateScene(scene)
    if (names.has(scene.name)) throw new Error(`場面の名前が重複: ${scene.name}`)
    names.add(scene.name)
  }
  const picked = scenes.filter((s) => (s.check ?? false) === check && (page === null || s.page === page))
  if (picked.length === 0) throw new Error(`撮る場面が無い（--page ${page ?? '指定なし'}${check ? ' --check' : ''}）`)
  return picked
}

// 出力先のファイル。デフォルトは resources/manual_images/{lang}/<name>.png（マニュアルの画像の1次格納先）。
// --out を付けたら <out>/<lang>/<name>.png（確かめる用など。resources を汚さない）
export function outputPath({ root, out, lang, name }) {
  const dir = out ? path.resolve(root, out, lang) : path.join(root, 'resources', 'manual_images', lang)
  return path.join(dir, `${name}.png`)
}

// 番号マークの左上の位置（CSS px）。box は要素の矩形 {x, y, width, height}。
// マークは矩形の anchor の位置に中心を置き、画面（viewport）からはみ出さないよう内側へずらす
export function markerPosition(box, anchor = 'center', viewport, size = MARKER_SIZE) {
  const cx = {
    'center': box.x + box.width / 2,
    'top-left': box.x, 'bottom-left': box.x, 'left': box.x,
    'top-right': box.x + box.width, 'bottom-right': box.x + box.width, 'right': box.x + box.width,
  }[anchor]
  const cy = {
    'center': box.y + box.height / 2, 'left': box.y + box.height / 2, 'right': box.y + box.height / 2,
    'top-left': box.y, 'top-right': box.y,
    'bottom-left': box.y + box.height, 'bottom-right': box.y + box.height,
  }[anchor]
  if (cx === undefined || cy === undefined) throw new Error(`未対応の anchor: ${anchor}`)
  const clamp = (v, max) => Math.min(Math.max(v, 0), Math.max(max - size, 0))
  return {
    left: Math.round(clamp(cx - size / 2, viewport.width)),
    top: Math.round(clamp(cy - size / 2, viewport.height)),
  }
}

// 切り抜く範囲。boxes をすべて囲む矩形に padding を足し、画面の内側に収めて整数にする
export function clipRect(boxes, padding, viewport) {
  if (boxes.length === 0) throw new Error('切り抜く要素が見つからない')
  const left = Math.max(Math.floor(Math.min(...boxes.map((b) => b.x)) - padding), 0)
  const top = Math.max(Math.floor(Math.min(...boxes.map((b) => b.y)) - padding), 0)
  const right = Math.min(Math.ceil(Math.max(...boxes.map((b) => b.x + b.width)) + padding), viewport.width)
  const bottom = Math.min(Math.ceil(Math.max(...boxes.map((b) => b.y + b.height)) + padding), viewport.height)
  if (right <= left || bottom <= top) throw new Error('切り抜く範囲が画面の外')
  return { x: left, y: top, width: right - left, height: bottom - top }
}

// サーバへ渡す環境。GKILL_HOME は --gkill_home_dir より先に見られるので外す
// （残すと本物のホームの plugins やキャッシュを読み書きする。run_test_suite.mjs の suiteEnv と同じ理由）
export function serverEnv(env) {
  return Object.fromEntries(Object.entries(env).filter(([k]) => k.toUpperCase() !== 'GKILL_HOME'))
}

// サーバの引数。待受は 127.0.0.1 と空きポートだけ（DB 内のアドレスより --address が優先される）。
// run-e2e.mjs のサンプルデータのサーバと同じ形
export function serverArgs(home, port) {
  return ['--gkill_home_dir', home, '--address', `127.0.0.1:${port}`, '--disable_tls', '--log', 'none']
}

// 起動の前に実行する移行（ADR-0224）。コミット済みのサンプルが古いバージョンのままだと、サーバは起動を拒否する
export function migrateArgs(home, port) {
  return ['--gkill_home_dir', home, '--address', `127.0.0.1:${port}`, '--log', 'none', 'migrate']
}
