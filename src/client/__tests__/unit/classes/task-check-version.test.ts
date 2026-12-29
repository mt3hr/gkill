/**
 * タスクのチェックボックスを続けて押したときの、更新日時と最新の内容の決め方（task-check-version.ts）。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'
import { newer_task_version, next_update_time } from '@/classes/task-check-version'

describe('next_update_time', () => {
    beforeEach(() => {
        vi.useFakeTimers()
        vi.setSystemTime(new Date('2024-01-01T00:00:10.500Z'))
    })
    afterEach(() => {
        vi.useRealTimers()
    })

    test.each([
        { name: '前の秒なら、今の時刻のまま', current: '2024-01-01T00:00:09.900Z', expected: '2024-01-01T00:00:10.500Z' },
        { name: '同じ秒なら、次の秒', current: '2024-01-01T00:00:10.000Z', expected: '2024-01-01T00:00:11.000Z' },
        { name: 'すでに1秒進めてあれば、さらに次の秒', current: '2024-01-01T00:00:11.000Z', expected: '2024-01-01T00:00:12.000Z' },
    ])('$name', ({ current, expected }) => {
        expect(next_update_time(new Date(current)).toISOString()).toBe(expected)
    })
})

describe('newer_task_version', () => {
    const version = (id: string, is_checked: boolean, time: string) => ({ id, is_checked, update_time: new Date(time) })
    const current = version('task-a', false, '2024-01-01T00:00:10Z')

    test('まだ保存していなければ、一覧から届いた記録', () => {
        expect(newer_task_version(current, null)).toBe(current)
    })

    test('取り直しが届くまでは、保存した記録', () => {
        const saved = version('task-a', true, '2024-01-01T00:00:11Z')
        expect(newer_task_version(current, saved)).toBe(saved)
    })

    test('ほかで更新された記録が届いたら、届いたほう', () => {
        const saved = version('task-a', true, '2024-01-01T00:00:09Z')
        expect(newer_task_version(current, saved)).toBe(current)
    })

    test('行が別の記録に使い回されたら、保存した記録は使わない', () => {
        const saved = version('task-b', true, '2024-01-01T00:00:11Z')
        expect(newer_task_version(current, saved)).toBe(current)
    })
})
