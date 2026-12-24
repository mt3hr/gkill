// マニュアルのキャプチャ撮影（manual_capture/）の純粋な部品のテスト。
//
// 撮影そのもの（ブラウザと exe・エミュレータ）は npm test では回さない。ここでは、場面の定義の誤りが撮影の前に止まること、
// 場面が全言語で組み立てられ、使う表示文字列が全言語の言語ファイルにあること、
// 出力先が resources/manual_images/{lang}/ か --out の下に限られること、番号マークと切り抜きが画面の内側に収まること、
// サーバへ本物のホーム（GKILL_HOME）が渡らないこと、腕時計の道具が実機を使わず押す場所を部品の並びから出すことを固定する。
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import {
  MARKER_SIZE, clipRect, markerPosition, migrateArgs, outputPath, parseCaptureArgs, selectScenes, serverArgs, serverEnv,
  translator, validateScene,
} from '../manual_capture/capture_lib.mjs'
import { EXAMPLES } from '../manual_capture/scenes/examples.mjs'
import { scenesFor } from '../manual_capture/scenes/index.mjs'
import { listedCount } from '../manual_capture/scenes/playing.mjs'
import {
  WEAR_LOCALES, companionClip, isLockScreenShown, isWatch, moodTapTarget, parseAdbDevices, parseUiNodes, watchEntries,
} from '../manual_capture/wear_lib.mjs'

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..', '..', '..')
const MANUAL_LANGS = fs.readdirSync(path.join(ROOT, 'resources', 'manual_src'))
  .filter((d) => fs.statSync(path.join(ROOT, 'resources', 'manual_src', d)).isDirectory())
const messagesOf = (lang) => JSON.parse(fs.readFileSync(path.join(ROOT, 'src', 'locales', `${lang}.json`), 'utf8'))
const scenesOf = (lang) => scenesFor({ t: translator(messagesOf(lang), lang), lang })

const LANGS = ['de', 'en', 'ja']
const VIEWPORT = { width: 1000, height: 600 }
const scene = (over = {}) => ({ name: 'page-a-overview', page: 'page-a', path: '/x', viewport: { width: 800, height: 600 }, ...over })

describe('parseCaptureArgs', () => {
  test('空白区切りと = 区切りを同じに読み、--check は値を取らない', () => {
    expect(parseCaptureArgs(['--lang', 'ja', '--page', 'page-a', '--out', 'build/x'], LANGS))
      .toEqual({ langs: ['ja'], page: 'page-a', out: 'build/x', check: false })
    expect(parseCaptureArgs(['--lang=en', '--check'], LANGS)).toEqual({ langs: ['en'], page: null, out: null, check: true })
  })

  test('--lang を付けなければマニュアルにある全言語、カンマ区切りなら選んだ言語だけ（重ねて書いても1回）', () => {
    expect(parseCaptureArgs([], LANGS).langs).toEqual(LANGS)
    expect(parseCaptureArgs(['--page', 'page-a'], LANGS).langs).toEqual(LANGS)
    expect(parseCaptureArgs(['--lang', 'ja,en,ja'], LANGS).langs).toEqual(['ja', 'en'])
  })

  test('受け付ける引数を絞れる（腕時計の道具は --page / --check を取らない）', () => {
    expect(parseCaptureArgs(['--out', 'build/x'], LANGS, ['--lang', '--out'])).toEqual({ langs: LANGS, page: null, out: 'build/x', check: false })
    expect(() => parseCaptureArgs(['--page', 'page-a'], LANGS, ['--lang', '--out'])).toThrow('不明な引数')
    expect(() => parseCaptureArgs(['--check'], LANGS, ['--lang', '--out'])).toThrow('不明な引数')
  })

  test('マニュアルに無い言語・値の欠け・不明な引数・形の違うページ名で投げる', () => {
    expect(() => parseCaptureArgs(['--lang', 'xx'], LANGS)).toThrow('de / en / ja')
    expect(() => parseCaptureArgs(['--lang', 'ja,xx'], LANGS)).toThrow('xx は無い')
    expect(() => parseCaptureArgs(['--lang'], LANGS)).toThrow('--lang に値が無い')
    expect(() => parseCaptureArgs(['--lang', '--check'], LANGS)).toThrow('--lang に値が無い')
    expect(() => parseCaptureArgs(['--lang=', 'ja'], LANGS)).toThrow('--lang に値が無い')
    expect(() => parseCaptureArgs(['--lang', 'ja', '--check=1'], LANGS)).toThrow('値を取らない')
    expect(() => parseCaptureArgs(['--lang', 'ja', '--force'], LANGS)).toThrow('不明な引数')
    expect(() => parseCaptureArgs(['--lang', 'ja', '--page', '../x'], LANGS)).toThrow('--page の形が違う')
  })
})

describe('validateScene / selectScenes', () => {
  test('正しい場面はそのまま返す', () => {
    const s = scene({ markers: [{ n: 1, selector: '.a' }, { n: 2, selector: '.b', anchor: 'top-left' }], clip: { selectors: ['.a'], padding: 0 } })
    expect(validateScene(s)).toBe(s)
    expect(validateScene(scene({ fullPage: true, showTutorial: true, check: true, prepare: async () => {} }))).toBeTruthy()
  })

  test.each([
    [{ name: 'Page_A' }, 'name は英小文字'],
    [{ page: '' }, 'page はマニュアルのページ名'],
    [{ path: 'x' }, 'path は / で始める'],
    [{ viewport: { width: 199, height: 600 } }, 'viewport は 200 以上'],
    [{ viewport: { width: 800.5, height: 600 } }, 'viewport は 200 以上'],
    [{ prepare: 'click' }, 'prepare は関数'],
    [{ check: 'yes' }, 'check は真偽値'],
    [{ showTutorial: 1 }, 'showTutorial は真偽値'],
    [{ fullPage: 'yes' }, 'fullPage は真偽値'],
    [{ fullPage: true, clip: { selectors: ['.a'] } }, 'fullPage と clip は併用しない'],
    [{ markers: [{ n: 0, selector: '.a' }] }, 'n は 1 以上の整数'],
    [{ markers: [{ n: 1, selector: '.a' }, { n: 1, selector: '.b' }] }, 'n=1 が重複'],
    [{ markers: [{ n: 1, selector: '' }] }, 'selector が無い'],
    [{ markers: [{ n: 1, selector: '.a', anchor: 'middle' }] }, 'anchor が違う'],
    [{ clip: { selectors: [] } }, 'clip.selectors は1つ以上'],
    [{ clip: { selectors: ['.a'], padding: -1 } }, 'clip.padding は 0 以上の整数'],
  ])('場面の名前を添えて投げる: %o', (over, message) => {
    expect(() => validateScene(scene(over))).toThrow(message)
    expect(() => validateScene(scene(over))).toThrow(/^場面 /)
  })

  test('名前の重複で投げ、--check と --page で絞り、何も残らなければ投げる', () => {
    const a = scene()
    const b = scene({ name: 'page-b-overview', page: 'page-b' })
    const c = scene({ name: 'check-page-a', check: true })
    expect(() => selectScenes([a, scene()])).toThrow('場面の名前が重複: page-a-overview')
    expect(selectScenes([a, b, c])).toEqual([a, b])
    expect(selectScenes([a, b, c], { page: 'page-b' })).toEqual([b])
    expect(selectScenes([a, b, c], { check: true })).toEqual([c])
    expect(() => selectScenes([a, b, c], { page: 'page-c' })).toThrow('撮る場面が無い（--page page-c）')
  })

  test.each(MANUAL_LANGS)('リポジトリの場面の定義は %s でもすべて通り、マニュアル用と確かめる用の両方がある', (lang) => {
    const scenes = scenesOf(lang)
    expect(selectScenes(scenes).length).toBeGreaterThan(0)
    expect(selectScenes(scenes, { check: true }).length).toBeGreaterThan(0)
    // 確かめる用の場面は resources を汚さないよう、名前で見分けられるようにしておく
    for (const s of scenes) expect(s.name.startsWith('check-')).toBe(s.check === true)
  })

  test('どの言語でも同じ名前の場面が同じ順に並ぶ（言語ごとに撮る画像の集合が揃う）', () => {
    const names = (lang) => scenesOf(lang).map((s) => s.name)
    for (const lang of MANUAL_LANGS) expect(names(lang)).toEqual(names('ja'))
  })

  test('場面が撮る前の操作で使う表示文字列のキーは、全言語の言語ファイルにある', () => {
    // prepare の中で取得するキーは場面を組み立てるだけでは取得されないので、場面のファイルの t('…') を読んで確かめる
    const dir = path.join(ROOT, 'src', 'tools', 'manual_capture', 'scenes')
    const keys = new Set()
    for (const f of fs.readdirSync(dir).filter((f) => f.endsWith('.mjs'))) {
      for (const m of fs.readFileSync(path.join(dir, f), 'utf8').matchAll(/\bt\('([A-Z0-9_]+)'\)/g)) keys.add(m[1])
    }
    expect(keys.size).toBeGreaterThan(0)
    for (const lang of MANUAL_LANGS) {
      const t = translator(messagesOf(lang), lang)
      for (const key of keys) expect(() => t(key)).not.toThrow()
    }
  })

  test('撮るときに入力する例は、マニュアルの全言語にあり、メモ帳の例の行数が揃う', () => {
    expect(Object.keys(EXAMPLES).sort()).toEqual([...MANUAL_LANGS].sort())
    for (const lang of MANUAL_LANGS) {
      const e = EXAMPLES[lang]
      expect(e.KFTL_EXAMPLE).toHaveLength(EXAMPLES.ja.KFTL_EXAMPLE.length)
      expect(e.TIMEIS_TITLES).toHaveLength(EXAMPLES.ja.TIMEIS_TITLES.length)
      expect(typeof e.DNOTE_ITEM_TITLE).toBe('string')
    }
  })
})

describe('実行中の画面の場面（scenes/playing.mjs）', () => {
  test('一覧の下端の表示から読み終えた件数を返し、読み込み中なら null（マニュアルの全言語）', () => {
    // 打刻を始めてあるかを、行のタイトルが出る前に件数で確かめるため（タイトルだけで数えると二重に始める）
    for (const lang of MANUAL_LANGS) {
      const m = messagesOf(lang)
      const t = translator(m, lang)
      expect(listedCount(`2${m.N_COUNT_ITEMS_TITLE}`, t)).toBe(2)
      expect(listedCount(`  12${m.N_COUNT_ITEMS_TITLE}\n`, t)).toBe(12)
      expect(listedCount(m.NO_RESULTS_MESSAGE, t)).toBe(0)
      expect(listedCount(m.LOADING_MESSAGE, t)).toBeNull()
      expect(listedCount('', t)).toBeNull()
    }
  })
})

describe('translator', () => {
  test('言語ファイルの文字列を返し、無いキー・空の値は言語とキーを添えて投げる', () => {
    const t = translator({ A: 'あ', B: '' }, 'ja')
    expect(t('A')).toBe('あ')
    expect(() => t('B')).toThrow('ja の言語ファイルに B が無い')
    expect(() => t('C')).toThrow('ja の言語ファイルに C が無い')
  })
})

describe('outputPath', () => {
  const root = path.resolve('/repo')
  test('デフォルトは resources/manual_images/{lang}/、--out はリポジトリからの相対で {lang} を足す', () => {
    expect(outputPath({ root, out: null, lang: 'ja', name: 'a-b' })).toBe(path.join(root, 'resources', 'manual_images', 'ja', 'a-b.png'))
    expect(outputPath({ root, out: 'build/manual_capture/check', lang: 'en', name: 'c' }))
      .toBe(path.join(root, 'build', 'manual_capture', 'check', 'en', 'c.png'))
  })
})

describe('markerPosition', () => {
  const box = { x: 100, y: 50, width: 40, height: 20 }
  test('マークの中心を anchor の位置に置く', () => {
    const half = MARKER_SIZE / 2
    expect(markerPosition(box, 'center', VIEWPORT)).toEqual({ left: 120 - half, top: 60 - half })
    expect(markerPosition(box, 'top-left', VIEWPORT)).toEqual({ left: 100 - half, top: 50 - half })
    expect(markerPosition(box, 'bottom-right', VIEWPORT)).toEqual({ left: 140 - half, top: 70 - half })
    expect(markerPosition(box, 'right', VIEWPORT)).toEqual({ left: 140 - half, top: 60 - half })
  })

  test('画面の端からはみ出さないよう内側へずらし、整数にする', () => {
    expect(markerPosition({ x: 0, y: 0, width: 10, height: 10 }, 'top-left', VIEWPORT)).toEqual({ left: 0, top: 0 })
    expect(markerPosition({ x: 990, y: 590, width: 10, height: 10 }, 'bottom-right', VIEWPORT))
      .toEqual({ left: VIEWPORT.width - MARKER_SIZE, top: VIEWPORT.height - MARKER_SIZE })
    const p = markerPosition({ x: 10.3, y: 20.7, width: 5.1, height: 5.1 }, 'center', VIEWPORT)
    expect(Number.isInteger(p.left) && Number.isInteger(p.top)).toBe(true)
    expect(() => markerPosition(box, 'middle', VIEWPORT)).toThrow('未対応の anchor')
  })
})

describe('clipRect', () => {
  test('すべての矩形を囲む範囲に余白を足し、画面の内側に収めて整数にする', () => {
    expect(clipRect([{ x: 100, y: 100, width: 50, height: 50 }, { x: 200.5, y: 120, width: 10, height: 10 }], 8, VIEWPORT))
      .toEqual({ x: 92, y: 92, width: 127, height: 66 })
    expect(clipRect([{ x: 2, y: 3, width: 996, height: 595 }], 10, VIEWPORT)).toEqual({ x: 0, y: 0, width: 1000, height: 600 })
  })

  test('矩形が無い・画面の外なら投げる', () => {
    expect(() => clipRect([], 8, VIEWPORT)).toThrow('切り抜く要素が見つからない')
    expect(() => clipRect([{ x: 2000, y: 0, width: 10, height: 10 }], 0, VIEWPORT)).toThrow('画面の外')
  })
})

describe('サーバの起動', () => {
  test('GKILL_HOME を綴りの大小を問わず外し、渡した環境は書き換えない', () => {
    const env = { PATH: '/bin', GKILL_HOME: 'C:/tmp/gkill_home', gkill_home: 'x' }
    expect(serverEnv(env)).toEqual({ PATH: '/bin' })
    expect(env.GKILL_HOME).toBe('C:/tmp/gkill_home')
  })

  test('待受は 127.0.0.1 と指定のポートだけ、移行には TLS を切る指定を付けない', () => {
    expect(serverArgs('/h', 4567)).toEqual(['--gkill_home_dir', '/h', '--address', '127.0.0.1:4567', '--disable_tls', '--log', 'none'])
    expect(migrateArgs('/h', 4567)).toEqual(['--gkill_home_dir', '/h', '--address', '127.0.0.1:4567', '--log', 'none', 'migrate'])
  })
})

describe('腕時計の撮影（wear_lib）', () => {
  test('使うのはつながっているエミュレータだけ（実機・offline は除く）', () => {
    const text = 'List of devices attached\nemulator-5554\tdevice\nemulator-5556\toffline\nR58N123ABC\tdevice\n\n'
    expect(parseAdbDevices(text)).toEqual(['emulator-5554'])
    expect(isWatch('nosdcard,watch')).toBe(true)
    expect(isWatch('emulator')).toBe(false)
  })

  test('マニュアルの全言語に、アプリの言語の対応がある', () => {
    for (const lang of MANUAL_LANGS) expect(WEAR_LOCALES[lang]).toMatch(/^[a-z]{2}-[A-Z]{2}$/)
  })

  const node = (cls, clickable, [x1, y1, x2, y2]) =>
    `<node index="0" text="" class="${cls}" clickable="${clickable}" bounds="[${x1},${y1}][${x2},${y2}]" />`

  test('時計の最初の画面の入口を上から3つ返し、数が違えば投げる', () => {
    const xml = [node('android.view.View', 'true', [52, 244, 332, 348]), node('android.view.View', 'true', [52, 36, 332, 140]),
      node('android.view.View', 'false', [0, 0, 384, 384]), node('android.view.View', 'true', [52, 140, 332, 244])].join('')
    expect(watchEntries(parseUiNodes(xml)).map((n) => n.y1)).toEqual([36, 140, 244])
    expect(() => watchEntries(parseUiNodes(xml).slice(0, 2))).toThrow('入口が3つでない')
  })

  test('気分の星は、行を画面の中央に寄せた位置で押す（uiautomator の横の位置は使わない）', () => {
    // 実測の形: 半分の幅 32px の押し場所が10個、uiautomator は左端 0 から並べて返す（実際の行は 32〜352）
    const halves = Array.from({ length: 10 }, (_, i) => node('android.view.View', 'true', [i * 32, 163, i * 32 + 32, 275]))
    const nodes = parseUiNodes(halves.join(''))
    expect(moodTapTarget(nodes, 7, 384)).toEqual({ x: 240, y: 219 }) // 4つ目の星の左半分 = 星3つ半
    expect(moodTapTarget(nodes, 6, 384)).toEqual({ x: 208, y: 219 })
    expect(moodTapTarget(nodes, 1, 384).x).toBe(48)
    expect(moodTapTarget(nodes, 10, 384).x).toBe(336)
    expect(() => moodTapTarget(nodes, 0, 384)).toThrow('1〜10')
    expect(() => moodTapTarget(nodes.slice(0, 9), 7, 384)).toThrow('10個でない')
  })

  test('スマートフォンの設定画面は見出しの上から一番下のボタンの下までを切り抜く', () => {
    const fields = [node('android.widget.EditText', 'false', [52, 180, 1028, 262]),
      node('android.widget.EditText', 'false', [52, 300, 1028, 386]), node('android.widget.Button', 'true', [52, 710, 1028, 804]),
      node('android.widget.TextView', 'false', [52, 820, 1028, 860])]
    const xml = [node('android.widget.TextView', 'false', [40, 100, 400, 150]), ...fields].join('')
    expect(companionClip(parseUiNodes(xml), 1080)).toEqual({ x: 0, y: 76, width: 1080, height: 752 })
    // 見出しが無ければ入力欄の上から（入力欄より下の文字の部品は見出しにしない）
    expect(companionClip(parseUiNodes(fields.join('')), 1080)).toEqual({ x: 0, y: 156, width: 1080, height: 672 })
    expect(() => companionClip(parseUiNodes(node('android.widget.TextView', 'false', [0, 0, 10, 10])), 1080)).toThrow('見つからない')
  })

  test('ロック画面が出ているかを読む。値が無ければ「出ていない」とせず失敗にする', () => {
    const dump = (shown) => `    mShowingDream=false mDreamingLockscreen=true\n    isKeyguardShowing=${shown}\n`
    expect(isLockScreenShown(dump('true'))).toBe(true)
    expect(isLockScreenShown(dump('false'))).toBe(false)
    expect(() => isLockScreenShown('mShowingDream=false')).toThrow('isKeyguardShowing')
  })
})
