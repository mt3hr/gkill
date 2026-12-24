// npm run dev のラッパー（dev.mjs）が、接続先の指定を Vite へ渡す前に取り除き、短い書き方を補うところのテスト。
//
// 取り除き忘れると Vite が未知のオプションとして起動を止める。指定を読み落とすと、指定したつもりの
// サーバではなくデフォルトの接続先へつながる。
import { normalizeTarget, parseDevArgs } from '../dev.mjs'

describe('parseDevArgs', () => {
  test.each([
    ['--api=値', ['--api=19999', '--port', '5174'], '19999'],
    ['--api 値', ['--port', '5174', '--api', '19999'], '19999'],
    ['--api-target=値', ['--api-target=http://example.com', '--port', '5174'], 'http://example.com'],
    ['--api-target 値', ['--api-target', '19999', '--port', '5174'], '19999'],
    ['2回書いたら後のほう', ['--api=11111', '--port', '5174', '--api', '19999'], '19999'],
    ['値の中の = はそのまま', ['--api=http://example.com/?a=b', '--port', '5174'], 'http://example.com/?a=b'],
  ])('%s: 接続先を取り出し、残りだけを Vite へ渡す', (_name, argv, expected) => {
    expect(parseDevArgs(argv)).toEqual({ apiArg: expected, viteArgs: ['--port', '5174'] })
  })

  test('指定が無ければ null。名前が似ているだけのオプションは Vite へ渡す', () => {
    expect(parseDevArgs(['--apix', '--host'])).toEqual({ apiArg: null, viteArgs: ['--apix', '--host'] })
  })

  test('値を書き忘れたら空文字（接続先として読めず、起動を止める）', () => {
    expect(parseDevArgs(['--api'])).toEqual({ apiArg: '', viteArgs: [] })
    expect(normalizeTarget('')).toBeNull()
  })
})

describe('normalizeTarget', () => {
  test.each([
    ['19999', 'http://127.0.0.1:19999'],
    [':19999', 'http://127.0.0.1:19999'],
    [' 19999 ', 'http://127.0.0.1:19999'],
    ['example.com', 'http://example.com'],
    ['example.com:19999', 'http://example.com:19999'],
    ['https://example.com', 'https://example.com'],
    ['http://example.com:19999/rykv?a=b', 'http://example.com:19999'],
  ])('%s → %s', (input, expected) => {
    expect(normalizeTarget(input)).toBe(expected)
  })

  test.each(['  ', '99999', 'http://', 'exa mple.com', null, undefined])('%s は接続先として読めない', (input) => {
    expect(normalizeTarget(input)).toBeNull()
  })
})
