/**
 * D-note Predicate tests.
 *
 * Predicates only access plain properties on Kyou objects (typed_kmemo?.content, etc.)
 * so we can use plain factory objects without needing real class instances.
 */
import {
  makeKyouWithKmemo,
  makeKyouWithNlog,
  makeKyouWithLantana,
  makeKyouWithKc,
  makeKyouWithMi,
  makeKyouWithTimeis,
  makeKyouWithTags,
  makeKyouWithGitCommitLog,
  makeKyou,
} from '../../helpers/factory'

import KmemoContentContainsPredicate from '@/classes/dnote/dnote-predicate/kmemo-content-contains-predicate'
import KmemoContentEqualPredicate from '@/classes/dnote/dnote-predicate/kmemo-content-equal-predicate'
import NlogAmountGreaterThanPredicate from '@/classes/dnote/dnote-predicate/nlog-amount-greater-than-predicate'
import NlogAmountLessThanPredicate from '@/classes/dnote/dnote-predicate/nlog-amount-less-than-predicate'
import NlogShopContainsPredicate from '@/classes/dnote/dnote-predicate/nlog-shop-contains-predicate'
import NlogShopEqualPredicate from '@/classes/dnote/dnote-predicate/nlog-shop-equal-predicate'
import NlogTitleContainsPredicate from '@/classes/dnote/dnote-predicate/nlog-title-contains-predicate'
import NlogTitleEqualPredicate from '@/classes/dnote/dnote-predicate/nlog-title-equal-predicate'
import LantanaMoodEqualPredicate from '@/classes/dnote/dnote-predicate/lantana-mood-equal-predicate'
import LantanaMoodGreaterThanPredicate from '@/classes/dnote/dnote-predicate/lantana-mood-greater-than-predicate'
import LantanaMoodLessThanPredicate from '@/classes/dnote/dnote-predicate/lantana-mood-less-than-predicate'
import MiTitleContainsPredicate from '@/classes/dnote/dnote-predicate/mi-title-contains-predicate'
import MiTitleEqualPredicate from '@/classes/dnote/dnote-predicate/mi-title-equal-predicate'
import TimeIsTitleContainsPredicate from '@/classes/dnote/dnote-predicate/timeis-title-contains-predicate'
import TimeIsTitleEqualPredicate from '@/classes/dnote/dnote-predicate/timeis-title-equal-predicate'
import KCTitleContainsPredicate from '@/classes/dnote/dnote-predicate/kc-title-contains-predicate'
import KCTitleEqualPredicate from '@/classes/dnote/dnote-predicate/kc-title-equal-predicate'
import TagEqualPredicate from '@/classes/dnote/dnote-predicate/tag-equal-predicate'
import DataTypePrefixPredicate from '@/classes/dnote/dnote-predicate/data-type-prefix-predicate'
import RelatedTimeBeforePredicate from '@/classes/dnote/dnote-predicate/related-time-before-predicate'
import RelatedTimeAfterPredicate from '@/classes/dnote/dnote-predicate/related-time-after-predicate'
import EqualIdTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-id-target-kyou-predicate'
import EqualTagsAndTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-tags-and-target-kyou-predicate'
import EqualTagsOrTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-tags-or-target-kyou-predicate'
import EqualDataTypeTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-rep-data-type-target-kyou-predicate'
import EqualTitleTargetKyouPredicate from '@/classes/dnote/dnote-predicate/target-kyou-predicate/equal-title-target-kyou-predicate'
import RelatedTimeWeekPredicate from '@/classes/dnote/dnote-predicate/related-time-week-predicate'
import GitCommitLogCodeGreaterThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-greater-than-predicate'
import GitCommitLogCodeLessThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-less-than-predicate'
import GitCommitLogCodeAdditionGreaterThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-addition-greater-than-predicate'
import GitCommitLogCodeAdditionLessThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-addition-less-than-predicate'
import GitCommitLogCodeDeletionGreaterThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-deletion-greater-than-predicate'
import GitCommitLogCodeDeletionLessThanPredicate from '@/classes/dnote/dnote-predicate/git-commit-log-code-deletion-less-than-predicate'
import AndPredicate from '@/classes/dnote/dnote-predicate/and-predicate'
import OrPredicate from '@/classes/dnote/dnote-predicate/or-predicate'
import NotPredicate from '@/classes/dnote/dnote-predicate/not-predicate'

// Helper: cast plain objects as never for predicate calls
const asKyou = (obj: unknown) => obj

// ========== Kmemo Predicates ==========

describe('KmemoContentContainsPredicate', () => {
  const predicate = new KmemoContentContainsPredicate('テスト')

  test('matches when content contains target string', async () => {
    const kyou = asKyou(makeKyouWithKmemo('これはテストです'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when content does not contain target', async () => {
    const kyou = asKyou(makeKyouWithKmemo('関係ないメモ'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })

  test('does not match when typed_kmemo is null', async () => {
    const kyou = asKyou(makeKyou({ related_time: new Date() }))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })

  test('from_json / predicate_struct_to_json round-trip', () => {
    const json = predicate.predicate_struct_to_json()
    expect(json.type).toBe('KmemoContentContainsPredicate')
    expect(json.value).toBe('テスト')
    const restored = KmemoContentContainsPredicate.from_json(json)
    expect(restored).toBeInstanceOf(KmemoContentContainsPredicate)
  })
})

describe('KmemoContentEqualPredicate', () => {
  const predicate = new KmemoContentEqualPredicate('完全一致')

  test('matches on exact content', async () => {
    const kyou = asKyou(makeKyouWithKmemo('完全一致'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial content', async () => {
    const kyou = asKyou(makeKyouWithKmemo('完全一致ではない'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== Nlog Predicates ==========

describe('NlogAmountGreaterThanPredicate', () => {
  const predicate = new NlogAmountGreaterThanPredicate(500)

  test('matches when amount exceeds threshold', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品物', 1000))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when amount below threshold', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品物', 100))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('NlogAmountLessThanPredicate', () => {
  const predicate = new NlogAmountLessThanPredicate(500)

  test('matches when amount below threshold', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品物', 100))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when amount above threshold', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品物', 1000))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('NlogShopContainsPredicate', () => {
  const predicate = new NlogShopContainsPredicate('コンビニ')

  test('matches on partial shop name', async () => {
    const kyou = asKyou(makeKyouWithNlog('近所のコンビニ', '弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when shop name differs', async () => {
    const kyou = asKyou(makeKyouWithNlog('スーパー', '弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('NlogShopEqualPredicate', () => {
  const predicate = new NlogShopEqualPredicate('コンビニ')

  test('matches on exact shop name', async () => {
    const kyou = asKyou(makeKyouWithNlog('コンビニ', '弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial match', async () => {
    const kyou = asKyou(makeKyouWithNlog('近所のコンビニ', '弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('NlogTitleContainsPredicate', () => {
  const predicate = new NlogTitleContainsPredicate('弁当')

  test('matches on partial title', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', 'のり弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when title differs', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', 'おにぎり', 500))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('NlogTitleEqualPredicate', () => {
  const predicate = new NlogTitleEqualPredicate('弁当')

  test('matches on exact title', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial match', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', 'のり弁当', 500))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== Lantana Predicates ==========

describe('LantanaMoodEqualPredicate', () => {
  const predicate = new LantanaMoodEqualPredicate(7)

  test('matches on exact mood value', async () => {
    const kyou = asKyou(makeKyouWithLantana(7))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on different mood', async () => {
    const kyou = asKyou(makeKyouWithLantana(5))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('LantanaMoodGreaterThanPredicate', () => {
  const predicate = new LantanaMoodGreaterThanPredicate(5)

  test('matches when mood is at or above target', async () => {
    const kyou = asKyou(makeKyouWithLantana(8))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when mood below target', async () => {
    const kyou = asKyou(makeKyouWithLantana(3))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('LantanaMoodLessThanPredicate', () => {
  const predicate = new LantanaMoodLessThanPredicate(5)

  test('matches when mood below threshold', async () => {
    const kyou = asKyou(makeKyouWithLantana(3))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when mood above threshold', async () => {
    const kyou = asKyou(makeKyouWithLantana(8))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== Mi Predicates ==========

describe('MiTitleContainsPredicate', () => {
  const predicate = new MiTitleContainsPredicate('タスク')

  test('matches on partial title', async () => {
    const kyou = asKyou(makeKyouWithMi('重要なタスク'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when title differs', async () => {
    const kyou = asKyou(makeKyouWithMi('メモ'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('MiTitleEqualPredicate', () => {
  const predicate = new MiTitleEqualPredicate('タスク')

  test('matches on exact title', async () => {
    const kyou = asKyou(makeKyouWithMi('タスク'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial match', async () => {
    const kyou = asKyou(makeKyouWithMi('重要なタスク'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== TimeIs Predicates ==========

describe('TimeIsTitleContainsPredicate', () => {
  const predicate = new TimeIsTitleContainsPredicate('会議')

  test('matches on partial title', async () => {
    const kyou = asKyou(makeKyouWithTimeis('朝会議'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when title differs', async () => {
    const kyou = asKyou(makeKyouWithTimeis('作業'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('TimeIsTitleEqualPredicate', () => {
  const predicate = new TimeIsTitleEqualPredicate('会議')

  test('matches on exact title', async () => {
    const kyou = asKyou(makeKyouWithTimeis('会議'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial match', async () => {
    const kyou = asKyou(makeKyouWithTimeis('朝会議'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== KC Predicates ==========

describe('KCTitleContainsPredicate', () => {
  const predicate = new KCTitleContainsPredicate('歩数')

  test('matches on partial title', async () => {
    const kyou = asKyou(makeKyouWithKc('今日の歩数'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when title differs', async () => {
    const kyou = asKyou(makeKyouWithKc('体重'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('KCTitleEqualPredicate', () => {
  const predicate = new KCTitleEqualPredicate('歩数')

  test('matches on exact title', async () => {
    const kyou = asKyou(makeKyouWithKc('歩数'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match on partial match', async () => {
    const kyou = asKyou(makeKyouWithKc('今日の歩数'))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== Tag Predicate ==========

describe('TagEqualPredicate', () => {
  const predicate = new TagEqualPredicate('重要')

  test('matches when kyou has matching tag', async () => {
    const kyou = asKyou(makeKyouWithTags(['重要', 'メモ']))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when tag absent', async () => {
    const kyou = asKyou(makeKyouWithTags(['メモ', '日常']))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== DataType Predicate ==========

describe('DataTypePrefixPredicate', () => {
  const predicate = new DataTypePrefixPredicate('km')

  test('matches when data_type starts with prefix', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test'))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when prefix differs', async () => {
    const kyou = asKyou(makeKyouWithNlog('店', '品', 100))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== RelatedTime Predicates ==========

describe('RelatedTimeBeforePredicate', () => {
  const cutoff = new Date('2025-06-01T00:00:00Z')
  const predicate = new RelatedTimeBeforePredicate(cutoff)

  test('matches when related_time before cutoff', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test', { related_time: new Date('2025-03-01T00:00:00Z') }))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when related_time after cutoff', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test', { related_time: new Date('2025-09-01T00:00:00Z') }))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

describe('RelatedTimeAfterPredicate', () => {
  const cutoff = new Date('2025-06-01T00:00:00Z')
  const predicate = new RelatedTimeAfterPredicate(cutoff)

  test('matches when related_time after cutoff', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test', { related_time: new Date('2025-09-01T00:00:00Z') }))
    expect(await predicate.is_match(kyou, null)).toBe(true)
  })

  test('does not match when related_time before cutoff', async () => {
    const kyou = asKyou(makeKyouWithKmemo('test', { related_time: new Date('2025-03-01T00:00:00Z') }))
    expect(await predicate.is_match(kyou, null)).toBe(false)
  })
})

// ========== Target Kyou Predicates ==========

describe('EqualIdTargetKyouPredicate', () => {
  const predicate = new EqualIdTargetKyouPredicate()

  test('matches when IDs are equal', async () => {
    const loaded_kyou = asKyou(makeKyou({ id: 'same-id', related_time: new Date() }))
    const target_kyou = asKyou(makeKyou({ id: 'same-id', related_time: new Date() }))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(true)
  })

  test('does not match when IDs differ', async () => {
    const loaded_kyou = asKyou(makeKyou({ id: 'id-1', related_time: new Date() }))
    const target_kyou = asKyou(makeKyou({ id: 'id-2', related_time: new Date() }))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(false)
  })

  test('does not match when target_kyou is null', async () => {
    const loaded_kyou = asKyou(makeKyou({ id: 'id-1', related_time: new Date() }))
    expect(await predicate.is_match(loaded_kyou, null)).toBe(false)
  })

  test('from_json / predicate_struct_to_json round-trip', () => {
    const json = predicate.predicate_struct_to_json()
    expect(json.type).toBe('EqualIdTargetKyouPredicate')
    const restored = EqualIdTargetKyouPredicate.from_json(json)
    expect(restored).toBeInstanceOf(EqualIdTargetKyouPredicate)
  })
})

describe('EqualDataTypeTargetKyouPredicate', () => {
  const predicate = EqualDataTypeTargetKyouPredicate.from_json({})
  const of_type = (data_type: string) => asKyou(makeKyou({ data_type }))

  test('同じ種類なら一致する。開始・終了などの違いは見ない', async () => {
    expect(await predicate.is_match(of_type('kmemo'), of_type('kmemo'))).toBe(true)
    expect(await predicate.is_match(of_type('timeis_start'), of_type('timeis_end'))).toBe(true)
  })

  test('種類が違う・比べる記録が無いなら一致しない', async () => {
    expect(await predicate.is_match(of_type('kmemo'), of_type('nlog'))).toBe(false)
    expect(await predicate.is_match(of_type('mirekyou_create'), of_type('mi_create'))).toBe(false)
    expect(await predicate.is_match(of_type('kmemo'), null)).toBe(false)
  })
})

describe('EqualTitleTargetKyouPredicate', () => {
  const predicate = EqualTitleTargetKyouPredicate.from_json({ value: '' })
  const of = (data_type: string, typed: Record<string, unknown>) => asKyou(makeKyou({ data_type, ...typed }))

  // 題名にあたるフィールドは種類ごとに違う（URL はアドレス、ファイルは名前、Git はコミットメッセージ）
  const make_with_title: Array<[string, (title: string) => unknown]> = [
    ['メモ', title => of('kmemo', { typed_kmemo: { content: title } })],
    ['数値', title => of('kc', { typed_kc: { title } })],
    ['URL', title => of('urlog', { typed_urlog: { url: title, title: '見ない題名' } })],
    ['支出', title => of('nlog', { typed_nlog: { title } })],
    ['打刻', title => of('timeis_start', { typed_timeis: { title } })],
    ['タスク', title => of('mi_create', { typed_mi: { title } })],
    ['ファイル', title => of('idf_kyou', { typed_idf_kyou: { file_name: title } })],
    ['Git', title => of('git_commit_log', { typed_git_commit_log: { commit_message: title } })],
  ]

  test.each(make_with_title)('%s の題名が同じときだけ一致する', async (_name, make) => {
    expect(await predicate.is_match(make('同じ題名'), make('同じ題名'))).toBe(true)
    expect(await predicate.is_match(make('同じ題名'), make('違う題名'))).toBe(false)
    // 種類が違っても、題名が同じなら一致する
    expect(await predicate.is_match(make('同じ題名'), asKyou(makeKyouWithKmemo('同じ題名')))).toBe(true)
  })

  test('比べる記録が無いなら一致しない', async () => {
    expect(await predicate.is_match(asKyou(makeKyouWithKmemo('題名')), null)).toBe(false)
  })
})

describe('EqualTagsAndTargetKyouPredicate', () => {
  const predicate = new EqualTagsAndTargetKyouPredicate()

  test('matches when tag sets are identical (multiple tags)', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要', 'メモ']))
    const target_kyou = asKyou(makeKyouWithTags(['メモ', '重要']))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(true)
  })

  test('does not match when a tag differs', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要']))
    const target_kyou = asKyou(makeKyouWithTags(['メモ']))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(false)
  })

  test('does not match when one side has an extra tag (subset is not enough)', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要']))
    const target_kyou = asKyou(makeKyouWithTags(['重要', 'メモ']))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(false)
    expect(await predicate.is_match(target_kyou, loaded_kyou)).toBe(false)
  })

  test('does not match when target_kyou is null', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要']))
    expect(await predicate.is_match(loaded_kyou, null)).toBe(false)
  })

  test('from_json / predicate_struct_to_json round-trip', () => {
    const json = predicate.predicate_struct_to_json()
    expect(json.type).toBe('EqualTagsAndTargetKyouPredicate')
    const restored = EqualTagsAndTargetKyouPredicate.from_json(json)
    expect(restored).toBeInstanceOf(EqualTagsAndTargetKyouPredicate)
  })
})

describe('EqualTagsOrTargetKyouPredicate', () => {
  const predicate = new EqualTagsOrTargetKyouPredicate()

  test('matches when at least one tag is shared', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要', 'メモ']))
    const target_kyou = asKyou(makeKyouWithTags(['メモ', '日常']))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(true)
  })

  test('does not match when no tag is shared', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要']))
    const target_kyou = asKyou(makeKyouWithTags(['日常']))
    expect(await predicate.is_match(loaded_kyou, target_kyou)).toBe(false)
  })

  test('does not match when target_kyou is null', async () => {
    const loaded_kyou = asKyou(makeKyouWithTags(['重要']))
    expect(await predicate.is_match(loaded_kyou, null)).toBe(false)
  })

  test('from_json / predicate_struct_to_json round-trip', () => {
    const json = predicate.predicate_struct_to_json()
    expect(json.type).toBe('EqualTagsOrTargetKyouPredicate')
    const restored = EqualTagsOrTargetKyouPredicate.from_json(json)
    expect(restored).toBeInstanceOf(EqualTagsOrTargetKyouPredicate)
  })
})

// ========== Logical Predicates ==========

describe('AndPredicate', () => {
  test('true only when both children match', async () => {
    const p1 = new KmemoContentContainsPredicate('テスト')
    const p2 = new DataTypePrefixPredicate('km')
    const and = new AndPredicate([p1, p2])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await and.is_match(kyou, null)).toBe(true)
  })

  test('false when one child fails', async () => {
    const p1 = new KmemoContentContainsPredicate('テスト')
    const p2 = new DataTypePrefixPredicate('nl') // nlog prefix, won't match kmemo
    const and = new AndPredicate([p1, p2])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await and.is_match(kyou, null)).toBe(false)
  })

  test('true when predicates array is empty', async () => {
    const and = new AndPredicate([])
    const kyou = asKyou(makeKyouWithKmemo('test'))
    expect(await and.is_match(kyou, null)).toBe(true)
  })
})

describe('OrPredicate', () => {
  test('true when either child matches', async () => {
    const p1 = new KmemoContentContainsPredicate('テスト')
    const p2 = new DataTypePrefixPredicate('nl') // won't match
    const or = new OrPredicate([p1, p2])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await or.is_match(kyou, null)).toBe(true)
  })

  test('false when both fail', async () => {
    const p1 = new KmemoContentContainsPredicate('存在しない')
    const p2 = new DataTypePrefixPredicate('nl')
    const or = new OrPredicate([p1, p2])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await or.is_match(kyou, null)).toBe(false)
  })

  test('true when predicates array is empty', async () => {
    const or = new OrPredicate([])
    const kyou = asKyou(makeKyouWithKmemo('test'))
    expect(await or.is_match(kyou, null)).toBe(true)
  })
})

describe('NotPredicate', () => {
  test('returns false when any child matches', async () => {
    const p1 = new KmemoContentContainsPredicate('テスト')
    const not = new NotPredicate([p1])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await not.is_match(kyou, null)).toBe(false)
  })

  test('returns true when no child matches', async () => {
    const p1 = new KmemoContentContainsPredicate('存在しない')
    const not = new NotPredicate([p1])
    const kyou = asKyou(makeKyouWithKmemo('テストメモ'))
    expect(await not.is_match(kyou, null)).toBe(true)
  })
})

// ========== Git Predicates ==========

describe('Git のコード行数の条件', () => {
  // 追加 30 行・削除 10 行。どの行数を見る条件でも値が違うので、見る場所の取り違えが分かる
  const commit = asKyou(makeKyouWithGitCommitLog('commit', 30, 10))

  test.each([
    ['合計が以上', GitCommitLogCodeGreaterThanPredicate, 40, 41],
    ['合計が以下', GitCommitLogCodeLessThanPredicate, 40, 39],
    ['追加が以上', GitCommitLogCodeAdditionGreaterThanPredicate, 30, 31],
    ['追加が以下', GitCommitLogCodeAdditionLessThanPredicate, 30, 29],
    ['削除が以上', GitCommitLogCodeDeletionGreaterThanPredicate, 10, 11],
    ['削除が以下', GitCommitLogCodeDeletionLessThanPredicate, 10, 9],
  ])('%s: ちょうどの行数を含み、1行ずれたら外れる', async (_name, predicate_class, matched, unmatched) => {
    expect(await predicate_class.from_json({ value: matched }).is_match(commit, null)).toBe(true)
    expect(await predicate_class.from_json({ value: unmatched }).is_match(commit, null)).toBe(false)
    expect(await predicate_class.from_json({ value: matched }).is_match(asKyou(makeKyouWithKmemo('メモ')), null), 'Git 以外の記録').toBe(false)
  })
})

// 値が 0 でも、値の無い記録とは区別する（0 円の支出・気分 0・0 行のコミット）
describe('値が 0 の記録の条件', () => {
  const nlog = asKyou(makeKyou({ data_type: 'nlog', typed_nlog: { amount: 0 } }))
  const lantana = asKyou(makeKyou({ data_type: 'lantana', typed_lantana: { mood: 0 } }))
  const commit = asKyou(makeKyouWithGitCommitLog('commit', 0, 0))

  test.each([
    ['支出が以上', NlogAmountGreaterThanPredicate, nlog],
    ['支出が以下', NlogAmountLessThanPredicate, nlog],
    ['気分が等しい', LantanaMoodEqualPredicate, lantana],
    ['気分が以上', LantanaMoodGreaterThanPredicate, lantana],
    ['気分が以下', LantanaMoodLessThanPredicate, lantana],
    ['合計の行数が以上', GitCommitLogCodeGreaterThanPredicate, commit],
    ['合計の行数が以下', GitCommitLogCodeLessThanPredicate, commit],
    ['追加の行数が以上', GitCommitLogCodeAdditionGreaterThanPredicate, commit],
    ['追加の行数が以下', GitCommitLogCodeAdditionLessThanPredicate, commit],
    ['削除の行数が以上', GitCommitLogCodeDeletionGreaterThanPredicate, commit],
    ['削除の行数が以下', GitCommitLogCodeDeletionLessThanPredicate, commit],
  ])('%s: 0 の記録も比べ、値の無い記録には一致しない', async (_name, predicate_class, zero) => {
    const predicate = predicate_class.from_json({ value: 0 })
    expect(await predicate.is_match(zero, null)).toBe(true)
    expect(await predicate.is_match(asKyou(makeKyouWithKmemo('メモ')), null)).toBe(false)
  })
})

// ========== RelatedTimeWeekPredicate ==========

describe('RelatedTimeWeekPredicate', () => {
  // 週は ISO 8601（月曜始まり。その年の最初の木曜を含む週が第1週）。年の境目では、日付の年と週の年が違う
  test.each([
    ['2024-01-01（月）', new Date(2024, 0, 1), 1],
    ['2024-01-07（日）の終わり', new Date(2024, 0, 7, 23, 59, 0), 1],
    ['2024-01-08（月）の始まり', new Date(2024, 0, 8), 2],
    ['2024-12-30（月）は翌年の第1週', new Date(2024, 11, 30), 1],
    ['2026-01-01（木）はその年の第1週', new Date(2026, 0, 1), 1],
    ['2021-01-01（金）は前年の第53週', new Date(2021, 0, 1), 53],
  ])('%s', async (_name, related_time, week) => {
    const kyou = asKyou(makeKyou({ related_time }))
    expect(await RelatedTimeWeekPredicate.from_json({ value: week }).is_match(kyou, null)).toBe(true)
    expect(await RelatedTimeWeekPredicate.from_json({ value: week + 1 }).is_match(kyou, null)).toBe(false)
  })
})
