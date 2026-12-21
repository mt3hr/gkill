/**
 * 数値記録の数値欄の読み取り（parse_kc_num_value）。
 * 欄は文字列を返すので、文字列のまま送ると `064.2` のような JSON として正しくない数値になり保存できない。
 */
import { describe, expect, test } from 'vitest'
import { parse_kc_num_value } from '@/classes/kc-num-value'

describe('parse_kc_num_value', () => {
  test.each([
    [64.2, 64.2],
    ['64.2', 64.2],
    ['064.2', 64.2],
    ['-3', -3],
    ['0', 0],
    [' 5 ', 5],
  ])('%j は %d として送る', (input, expected) => {
    expect(parse_kc_num_value(input)).toBe(expected)
  })

  test.each([[''], ['  '], [null], [undefined], ['abc'], ['1e999'], [Number.NaN]])('%j は入力エラーにする', (input) => {
    expect(parse_kc_num_value(input)).toBeNull()
  })
})
