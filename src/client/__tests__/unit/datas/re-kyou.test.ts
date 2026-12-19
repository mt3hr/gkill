// ReKyou imports Kyou directly, which has circular import chains that cause
// "Class extends value undefined" in jsdom. These tests use the plain-object
// factory to verify the data shape.

import { describe, test, expect } from 'vitest'
// 実クラスを触るテストのために、循環importを本番と同じ順で解いておく
import '@/classes/api/gkill-api'
import { ReKyou } from '@/classes/datas/re-kyou'
import type { Kyou } from '@/classes/datas/kyou'
import { makeKyou, makeReKyou } from '../../helpers/factory'
import { expectCloneCopiesAllFields } from '../../helpers/clone-parity'

describe('ReKyou (factory-based)', () => {
  test('makeReKyou returns object with all required fields', () => {
    const rekyou = makeReKyou()
    expect(rekyou.id).toBe('test-rekyou-id')
    expect(rekyou.is_deleted).toBe(false)
    expect(rekyou.rep_name).toBe('test-rep')
    expect(rekyou.data_type).toBe('re_kyou')
    expect(rekyou.related_time).toBeDefined()
    expect(rekyou.create_time).toBeDefined()
    expect(rekyou.create_app).toBe('gkill')
    expect(rekyou.create_user).toBe('admin')
    expect(rekyou.update_time).toBeDefined()
    expect(rekyou.update_app).toBe('gkill')
    expect(rekyou.update_user).toBe('admin')
  })

  test('makeReKyou includes target_id field', () => {
    const rekyou = makeReKyou()
    expect(rekyou.target_id).toBe('test-target-id')
  })

  test('makeReKyou includes attached_kyou initialized to null', () => {
    const rekyou = makeReKyou()
    expect(rekyou.attached_kyou).toBeNull()
  })

  test('makeReKyou includes attached_histories initialized to empty array', () => {
    const rekyou = makeReKyou()
    expect(rekyou.attached_histories).toEqual([])
  })

  test('makeReKyou overrides work', () => {
    const rekyou = makeReKyou({ id: 'custom-id', target_id: 'custom-target', is_deleted: true })
    expect(rekyou.id).toBe('custom-id')
    expect(rekyou.target_id).toBe('custom-target')
    expect(rekyou.is_deleted).toBe(true)
    // non-overridden fields keep defaults
    expect(rekyou.rep_name).toBe('test-rep')
  })

  test('makeReKyou creates independent objects', () => {
    const a = makeReKyou()
    const b = makeReKyou()
    a.id = 'modified'
    expect(b.id).toBe('test-rekyou-id')
  })
})

describe('ReKyou.clone', () => {
  test('clone が全フィールドをコピーする', () => {
    expectCloneCopiesAllFields(new ReKyou(), { exclude: ['attached_histories'] })
  })

  test('clone は参照先を引き継がない', () => {
    // MiReKyou と同じ扱い。clone した ReKyou は UpdateReKyouRequest にそのまま入り
    // JSON.stringify されるので、参照先一式と全履歴をコピーすると更新リクエストが大きくなる。
    const rekyou = new ReKyou()
    rekyou.attached_kyou = makeKyou() as unknown as Kyou
    rekyou.attached_histories = [new ReKyou()]

    const cloned = rekyou.clone()

    expect(cloned.attached_kyou).toBeNull()
    expect(cloned.attached_histories).toEqual([])
  })
})
