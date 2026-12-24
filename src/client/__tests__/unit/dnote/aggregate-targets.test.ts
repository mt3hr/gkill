/**
 * D-note Aggregate Target tests.
 */
import {
  makeKyouWithNlog,
  makeKyouWithLantana,
  makeKyouWithKc,
  makeKyouWithKmemo,
  makeKyouWithGitCommitLog,
  makeKyouWithTimeis,
} from '../../helpers/factory'

import AggregateCountKyou from '@/classes/dnote/dnote-aggregate-target/aggregate-count-kyou'
import AggregateSumNlogAmount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-nlog-amount'
import AggregateSumLantanaMood from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-lantana-mood'
import AggregateSumKCNumValue from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-kc-num-value'
import AggregateAverageLantanaMood from '@/classes/dnote/dnote-aggregate-target/aggregate-average-lantana-mood'
import AggregateAverageNlogAmount from '@/classes/dnote/dnote-aggregate-target/aggregate-average-nlog-amount'
import AggregateSumGitCommitLogCodeCount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-git-commit-log-code-count'
import AggregateSumGitCommitLogCodeAdditionCount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-git-commit-log-code-addition-count'
import AggregateSumGitCommitLogCodeDeletionCount from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-git-commit-log-code-deletion-count'
import AggregateAverageGitCommitLogCodeCount from '@/classes/dnote/dnote-aggregate-target/aggregate-average-git-commit-log-code-count'
import AggregateAverageGitCommitLogCodeAdditionCount from '@/classes/dnote/dnote-aggregate-target/aggregate-average-git-commit-log-code-addition-count'
import AggregateAverageGitCommitLogCodeDeletionCount from '@/classes/dnote/dnote-aggregate-target/aggregate-average-git-commit-log-code-deletion-count'
import AggregateAverageTimeIsStartTime from '@/classes/dnote/dnote-aggregate-target/aggregate-average-timeis-start-time'
import AggregateAverageTimeIsEndTime from '@/classes/dnote/dnote-aggregate-target/aggregate-average-timeis-end-time'
import AggregateAverageKCNumValue from '@/classes/dnote/dnote-aggregate-target/aggregate-average-kc-num-value'
import AggregateMaxKCNumValue from '@/classes/dnote/dnote-aggregate-target/aggregate-max-kc-num-value'
import AggregateMinKCNumValue from '@/classes/dnote/dnote-aggregate-target/aggregate-min-kc-num-value'
import AggregateSumTimeIsTime from '@/classes/dnote/dnote-aggregate-target/aggregate-sum-timeis-time'
import AggregateAverageTimeIsTime from '@/classes/dnote/dnote-aggregate-target/aggregate-average-timeis-time'
import format_aggregated_number from '@/classes/dnote/dnote-aggregate-target/format-aggregated-number'
import { DURATION_LINE_SEPARATOR } from '@/classes/format-date-time'

const asKyou = (obj: unknown) => obj
const emptyQuery = {} as never

// ========== Count ==========

describe('AggregateCountKyou', () => {
  const target = new AggregateCountKyou()

  test('counts from null to 1', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test'))
    const result = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    expect(result).toBe(1)
  })

  test('accumulates count across multiple kyous', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test'))
    let val = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    val = await target.append_aggregate_element_value(val, kyou, emptyQuery)
    val = await target.append_aggregate_element_value(val, kyou, emptyQuery)
    expect(val).toBe(3)
  })

  test('result_to_string returns count as string', async () => {
    expect(await target.result_to_string(5)).toBe('5')
    expect(await target.result_to_string(null)).toBe('0')
  })

  test('to_json returns correct type', () => {
    expect(target.to_json().type).toBe('AggregateCountKyou')
  })
})

// ========== Sum Nlog Amount ==========

describe('AggregateSumNlogAmount', () => {
  const target = new AggregateSumNlogAmount()

  test('sums nlog amounts from null', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品', 500))
    const result = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    expect(result).toBe(500)
  })

  test('accumulates across multiple kyous', async () => {
    const k1 = asKyou(makeKyouWithNlog('店A', '品A', 300))
    const k2 = asKyou(makeKyouWithNlog('店B', '品B', 700))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    expect(val).toBe(1000)
  })

  test('result_to_string formats correctly', async () => {
    expect(await target.result_to_string(1234)).toBe('1234')
    expect(await target.result_to_string(null)).toBe('0')
  })
})

// ========== Sum Lantana Mood ==========

describe('AggregateSumLantanaMood', () => {
  const target = new AggregateSumLantanaMood()

  test('sums mood values from null', async () => {
    const kyou = asKyou(makeKyouWithLantana(7))
    const result = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    expect(result).toBe(7)
  })

  test('accumulates across kyous', async () => {
    const k1 = asKyou(makeKyouWithLantana(3))
    const k2 = asKyou(makeKyouWithLantana(8))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    expect(val).toBe(11)
  })
})

// ========== Sum KC Num Value ==========

describe('AggregateSumKCNumValue', () => {
  const target = new AggregateSumKCNumValue()

  test('sums kc num_value from null', async () => {
    const kyou = asKyou(makeKyouWithKc('歩数', 5000))
    const result = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    expect(result).toBe(5000)
  })

  test('accumulates across kyous', async () => {
    const k1 = asKyou(makeKyouWithKc('歩数', 3000))
    const k2 = asKyou(makeKyouWithKc('歩数', 7000))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    expect(val).toBe(10000)
  })
})

// ========== Average Lantana Mood ==========

describe('AggregateAverageLantanaMood', () => {
  const target = new AggregateAverageLantanaMood()

  test('averages mood values across kyous', async () => {
    const k1 = asKyou(makeKyouWithLantana(4))
    const k2 = asKyou(makeKyouWithLantana(8))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    const str = await target.result_to_string(val)
    expect(str).toBe('6') // (4+8)/2 = 6
  })

  test('handles single element', async () => {
    const kyou = asKyou(makeKyouWithLantana(7))
    const val = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    const str = await target.result_to_string(val)
    expect(str).toBe('7')
  })

  test('result_to_string with null returns 0', async () => {
    const str = await target.result_to_string(null)
    expect(str).toBe('0')
  })
})

// ========== Average Nlog Amount ==========

describe('AggregateAverageNlogAmount', () => {
  const target = new AggregateAverageNlogAmount()

  test('averages nlog amounts', async () => {
    const k1 = asKyou(makeKyouWithNlog('店', '品', 200))
    const k2 = asKyou(makeKyouWithNlog('店', '品', 800))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    const str = await target.result_to_string(val)
    expect(str).toBe('500') // (200+800)/2
  })

  test('handles single element', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品', 300))
    const val = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    const str = await target.result_to_string(val)
    expect(str).toBe('300')
  })
})

// ========== Sum Git Commit Log Code Count ==========

describe('AggregateSumGitCommitLogCodeCount', () => {
  const target = new AggregateSumGitCommitLogCodeCount()

  test('sums code counts (addition - deletion)', async () => {
    const k1 = asKyou(makeKyouWithGitCommitLog('commit1', 10, 5))
    const k2 = asKyou(makeKyouWithGitCommitLog('commit2', 20, 3))
    let val = await target.append_aggregate_element_value(null, k1, emptyQuery)
    val = await target.append_aggregate_element_value(val, k2, emptyQuery)
    // (10-5) + (20-3) = 5 + 17 = 22
    expect(val).toBe(22)
  })
})

describe('Git の追加・削除の行数の合計と平均', () => {
  // Git 以外の記録は、足さず、平均の件数にも数えない
  const kyous = [
    asKyou(makeKyouWithGitCommitLog('commit1', 30, 10)),
    asKyou(makeKyouWithKmemo('Git ではない記録')),
    asKyou(makeKyouWithGitCommitLog('commit2', 50, 20)),
  ]

  async function aggregate(target: { append_aggregate_element_value: (value: unknown, kyou: never, query: never) => Promise<unknown>, result_to_string: (value: unknown) => Promise<string> }) {
    let value: unknown = null
    for (const kyou of kyous) {
      value = await target.append_aggregate_element_value(value, kyou as never, emptyQuery)
    }
    return target.result_to_string(value)
  }

  test('追加の合計', async () => {
    expect(await aggregate(new AggregateSumGitCommitLogCodeAdditionCount())).toBe('80')
  })

  test('削除の合計', async () => {
    // 削除は減った行なので、合計も平均も負の数で返す
    expect(await aggregate(new AggregateSumGitCommitLogCodeDeletionCount())).toBe('-30')
  })

  test.each([
    ['増えた行数（追加 - 削除）の平均', new AggregateAverageGitCommitLogCodeCount(), 25],
    ['追加の平均', new AggregateAverageGitCommitLogCodeAdditionCount(), 40],
    ['削除の平均', new AggregateAverageGitCommitLogCodeDeletionCount(), -15],
  ])('%s', async (_name, target, expected) => {
    expect(Number(await aggregate(target))).toBe(expected)
    expect(Number(await target.result_to_string(null)), '1件も無いとき').toBe(0)
  })
})

// ========== TimeIs の平均開始/終了時刻 ==========

describe('AggregateAverageTimeIsStartTime', () => {
  const target = new AggregateAverageTimeIsStartTime()

  const kyouStartingAt = (hour: number, minute = 0) =>
    asKyou(makeKyouWithTimeis('テスト', {
      typed_timeis: { start_time: new Date(2025, 2, 15, hour, minute, 0), end_time: null },
    }))

  test('averages start times of day', async () => {
    let val = await target.append_aggregate_element_value(null, kyouStartingAt(9), emptyQuery)
    val = await target.append_aggregate_element_value(val, kyouStartingAt(11), emptyQuery)
    expect(await target.result_to_string(val)).toBe('10:00')
  })

  test('averages across midnight instead of landing at noon', async () => {
    // 単純平均だと 12:00 になってしまうケース
    let val = await target.append_aggregate_element_value(null, kyouStartingAt(23), emptyQuery)
    val = await target.append_aggregate_element_value(val, kyouStartingAt(1), emptyQuery)
    expect(await target.result_to_string(val)).toBe('00:00')
  })

  test('a single record averages to itself', async () => {
    const val = await target.append_aggregate_element_value(null, kyouStartingAt(7, 30), emptyQuery)
    expect(await target.result_to_string(val)).toBe('07:30')
  })

  test('returns empty string when nothing matched', async () => {
    const kyou = asKyou(makeKyouWithKmemo('timeisではない'))
    const val = await target.append_aggregate_element_value(null, kyou, emptyQuery)
    expect(await target.result_to_string(val)).toBe('')
    expect(await target.result_to_string(null)).toBe('')
  })

  test('returns empty string when times cancel each other out', async () => {
    // 09:00 と 21:00 はちょうど真逆なので平均時刻が定まらない
    let val = await target.append_aggregate_element_value(null, kyouStartingAt(9), emptyQuery)
    val = await target.append_aggregate_element_value(val, kyouStartingAt(21), emptyQuery)
    expect(await target.result_to_string(val)).toBe('')
  })
})

describe('AggregateAverageTimeIsEndTime', () => {
  const target = new AggregateAverageTimeIsEndTime()

  const kyouEndingAt = (hour: number | null) =>
    asKyou(makeKyouWithTimeis('テスト', {
      typed_timeis: {
        start_time: new Date(2025, 2, 15, 8, 0, 0),
        end_time: hour === null ? null : new Date(2025, 2, 15, hour, 0, 0),
      },
    }))

  test('averages end times of day', async () => {
    let val = await target.append_aggregate_element_value(null, kyouEndingAt(18), emptyQuery)
    val = await target.append_aggregate_element_value(val, kyouEndingAt(20), emptyQuery)
    expect(await target.result_to_string(val)).toBe('19:00')
  })

  test('skips records that have not ended yet', async () => {
    let val = await target.append_aggregate_element_value(null, kyouEndingAt(null), emptyQuery)
    expect(await target.result_to_string(val)).toBe('')
    val = await target.append_aggregate_element_value(val, kyouEndingAt(18), emptyQuery)
    expect(await target.result_to_string(val)).toBe('18:00')
  })
})

// ========== TimeIs の経過時間 ==========
//
// この2つの result_to_string は format_duration をそのまま返す。
// 以前は format_duration が文字列に HTML の <br> を埋めていて、
// 取り除いていない画面（Dnoteの集計リスト・相関グラフ）でタグが文字として見えていた。
// 区切りは本物の改行でなければならない ―― タグに戻すとここが失敗する。

/** 2025-03-15 00:00 から 23時間6分。format_duration の出力は "23時間 6分\n（23.1時間）" */
const timeisOf23h6m = () =>
  asKyou(makeKyouWithTimeis('テスト', {
    typed_timeis: {
      start_time: new Date(2025, 2, 15, 0, 0, 0),
      end_time: new Date(2025, 2, 15, 23, 6, 0),
    },
  }))

describe('AggregateSumTimeIsTime', () => {
  const target = new AggregateSumTimeIsTime()

  test('sums elapsed time and formats it with a real newline', async () => {
    const val = await target.append_aggregate_element_value(null, timeisOf23h6m(), emptyQuery)
    const result = await target.result_to_string(val)
    expect(result).toBe(`23時間 6分${DURATION_LINE_SEPARATOR}（23.1時間）`)
    expect(result).not.toContain('<')
  })

  test('returns an empty string for zero', async () => {
    expect(await target.result_to_string(0)).toBe('')
  })
})

describe('AggregateAverageTimeIsTime', () => {
  const target = new AggregateAverageTimeIsTime()

  test('averages elapsed time and formats it with a real newline', async () => {
    let val = await target.append_aggregate_element_value(null, timeisOf23h6m(), emptyQuery)
    val = await target.append_aggregate_element_value(val, timeisOf23h6m(), emptyQuery)
    const result = await target.result_to_string(val)
    expect(result).toBe(`23時間 6分${DURATION_LINE_SEPARATOR}（23.1時間）`)
    expect(result).not.toContain('<')
  })

  test('returns an empty string when nothing was aggregated', async () => {
    expect(await target.result_to_string(null)).toBe('')
  })
})

// ========== 表示用の丸め ==========

describe('format_aggregated_number', () => {
  test('rounds to 2 decimals', () => {
    // そのままの toString() だと 71.28604651162791 になっていた
    expect(format_aggregated_number(71.28604651162791)).toBe('71.29')
  })

  test('does not add a decimal point to integers', () => {
    expect(format_aggregated_number(8903)).toBe('8903')
  })

  test('drops a trailing zero', () => {
    expect(format_aggregated_number(71.2)).toBe('71.2')
  })

  test('keeps the sign of negative values', () => {
    expect(format_aggregated_number(-1234.5678)).toBe('-1234.57')
  })

  test('falls back to 0 for non finite values', () => {
    expect(format_aggregated_number(Number.NaN)).toBe('0')
    expect(format_aggregated_number(Number.POSITIVE_INFINITY)).toBe('0')
  })
})

describe('KC の集計結果は丸めて返す', () => {
  test('AggregateAverageKCNumValue rounds the average', async () => {
    const target = new AggregateAverageKCNumValue()
    let val = await target.append_aggregate_element_value(null, asKyou(makeKyouWithKc('安静時心拍数', 70)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithKc('安静時心拍数', 71)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithKc('安静時心拍数', 73)), emptyQuery)
    expect(await target.result_to_string(val)).toBe('71.33')
  })

  test('AggregateSumKCNumValue removes float noise', async () => {
    const target = new AggregateSumKCNumValue()
    // 0.1 + 0.2 は単純な合計だと 0.30000000000000004 になる
    let val = await target.append_aggregate_element_value(null, asKyou(makeKyouWithKc('消費カロリー(日計)', 0.1)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithKc('消費カロリー(日計)', 0.2)), emptyQuery)
    expect(await target.result_to_string(val)).toBe('0.3')
  })

  test('AggregateMaxKCNumValue keeps the raw value', async () => {
    const target = new AggregateMaxKCNumValue()
    let val = await target.append_aggregate_element_value(null, asKyou(makeKyouWithKc('心拍数(最大)', 151)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithKc('心拍数(最大)', 199)), emptyQuery)
    expect(await target.result_to_string(val)).toBe('199')
  })
})

describe('数値記録の最小値・最大値は、最初の記録の値から始める', () => {
  const run = async (target: AggregateMaxKCNumValue | AggregateMinKCNumValue, kyous: Array<unknown>) => {
    let val: unknown = null
    for (const kyou of kyous) {
      val = await target.append_aggregate_element_value(val, asKyou(kyou as never), emptyQuery)
    }
    return val
  }

  test('正の値だけの最小値が 0 にならない', async () => {
    expect(await run(new AggregateMinKCNumValue(), [makeKyouWithKc('体重', 62), makeKyouWithKc('体重', 60), makeKyouWithKc('体重', 61)])).toBe(60)
  })

  test('負の値だけの最大値が 0 にならない', async () => {
    expect(await run(new AggregateMaxKCNumValue(), [makeKyouWithKc('気温', -3), makeKyouWithKc('気温', -1), makeKyouWithKc('気温', -2)])).toBe(-1)
  })

  test('数値記録以外が混ざっても、それまでの値を 0 に戻さない', async () => {
    const kyous = [makeKyouWithKc('体重', 60), makeKyouWithLantana(5)]
    expect(await run(new AggregateMinKCNumValue(), kyous)).toBe(60)
    expect(await run(new AggregateMaxKCNumValue(), kyous)).toBe(60)
  })
})

describe('気分と出費の集計結果も丸めて返す', () => {
  test('AggregateAverageLantanaMood rounds the average', async () => {
    const target = new AggregateAverageLantanaMood()
    let val = await target.append_aggregate_element_value(null, asKyou(makeKyouWithLantana(3)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithLantana(4)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithLantana(8)), emptyQuery)
    expect(await target.result_to_string(val)).toBe('5')
  })

  test('AggregateSumNlogAmount removes float noise', async () => {
    const target = new AggregateSumNlogAmount()
    // 金額に小数が入ると単純な合計は 12345.700000000001 になる
    let val = await target.append_aggregate_element_value(null, asKyou(makeKyouWithNlog('店A', '品A', 12345.6)), emptyQuery)
    val = await target.append_aggregate_element_value(val, asKyou(makeKyouWithNlog('店B', '品B', 0.1)), emptyQuery)
    expect(await target.result_to_string(val)).toBe('12345.7')
  })
})
