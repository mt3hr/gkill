/**
 * 支出の金額欄の読み取り（parse_nlog_amount）。
 *
 * 金額は整数だけが仕様で、サーバの書き込みも金額を整数でしか読まない。
 * 追加画面と編集画面の両方がこの1つの関数で「送るか・止めるか」を決めるので、
 * 判定がずれると両画面で同時に、小数が送られて書き込みで失敗する（または正しい金額まで止める）。
 */
import { describe, expect, test } from 'vitest'
import { parse_nlog_amount, split_nlog_amount } from '@/classes/nlog-amount'
import { GkillErrorCodes } from '@/classes/api/message/gkill_error'

describe('支出と収入の符号', () => {
  // 以前の書き方で -500 と打つ人もいる。「支出」のまま負の数を打っても収入に化けないこと
  test.each([
    ['expense', '500', -500],
    ['expense', '-500', -500],
    ['income', '500', 500],
    ['income', '-500', 500],
  ] as const)('%s で %s と打つと %i で保存する', (kind, input, expected) => {
    expect(parse_nlog_amount(input, kind)).toEqual({ ok: true, amount: expected })
  })

  test('0 円の支出は -0 にしない', () => {
    const result = parse_nlog_amount('0', 'expense')
    expect(result.ok && Object.is(result.amount, 0)).toBe(true)
  })

  test.each([-500, 0, 3000])('保存済みの %i は、分けて読み直しても同じ値になる', (amount) => {
    const { kind, absolute_amount } = split_nlog_amount(amount)
    expect(absolute_amount).toBeGreaterThanOrEqual(0)
    expect(parse_nlog_amount(absolute_amount, kind)).toEqual({ ok: true, amount })
  })
})

describe('parse_nlog_amount', () => {
  // v-text-field（type="number"）は文字列を返すので、文字列の整数も数値にして返す
  test.each([
    ['数値の整数', 500, 500],
    ['文字列の整数', '500', 500],
    ['0', 0, 0],
    ['前後の空白', ' 120 ', 120],
    ['整数値の小数表記', '150.0', 150],
  ])('%s は整数として通す', (_label, input, expected) => {
    expect(parse_nlog_amount(input, 'income')).toEqual({ ok: true, amount: expected })
  })

  test.each([
    ['文字列の小数', '1.5'],
    ['数値の小数', 0.5],
    ['負の小数', '-2.5'],
    // JS の数値が正しく表せない大きさは、送った値が入力と変わるので止める
    ['安全に表せない大きさ', '9007199254740993'],
    ['無限大', Number.POSITIVE_INFINITY],
  ])('%s は nlog_amount_is_not_integer で止める', (_label, input) => {
    expect(parse_nlog_amount(input, 'income')).toEqual({
      ok: false,
      error_code: GkillErrorCodes.nlog_amount_is_not_integer,
      message_key: 'NLOG_AMOUNT_IS_NOT_INTEGER_MESSAGE',
    })
  })

  // Number('') と Number('  ') は 0 になるので、空の判定が無いと金額 0 の支出がエラーも出ずに保存される
  test.each([
    ['空文字', ''],
    ['空白だけ', '  '],
    ['null', null],
    ['undefined', undefined],
    ['数値として読めない', 'abc'],
    ['NaN', Number.NaN],
  ])('%s は nlog_amount_is_blank で止める', (_label, input) => {
    expect(parse_nlog_amount(input, 'income')).toEqual({
      ok: false,
      error_code: GkillErrorCodes.nlog_amount_is_blank,
      message_key: 'NLOG_AMOUNT_IS_BLANK_MESSAGE',
    })
  })
})
