import { describe, expect, test } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { fill_mi_schedule_time } from '@/classes/mi-schedule-date-time'

/**
 * タスクの予定日時で日付だけを入れたときの時刻（mi-schedule-date-time.ts）。
 * メモ帳の予定日時欄（サーバの kftl_schedule_field_time_test.go）と同じ時刻にそろえている。
 */
describe('fill_mi_schedule_time', () => {
    test('日付だけなら、開始は 0:00、終了と期限は 23:59', () => {
        expect(fill_mi_schedule_time('2026-03-20', '', 'start')).toBe('00:00:00')
        expect(fill_mi_schedule_time('2026-03-20', '', 'end')).toBe('23:59:00')
        expect(fill_mi_schedule_time('2026-03-20', '', 'limit')).toBe('23:59:00')
    })

    test('時刻が入っていればそのまま（0:00 を 23:59 に変えない）', () => {
        expect(fill_mi_schedule_time('2026-03-20', '00:00:00', 'limit')).toBe('00:00:00')
        expect(fill_mi_schedule_time('2026-03-20', '09:30:00', 'end')).toBe('09:30:00')
    })

    test('日付が無ければ補わない（両方空は「使わない」、時刻だけは呼び出し側がエラーにする）', () => {
        expect(fill_mi_schedule_time('', '', 'limit')).toBe('')
        expect(fill_mi_schedule_time('', '18:00:00', 'start')).toBe('18:00:00')
    })
})

// 補う処理を、タスクの追加・編集とリポストタスクの日時欄の3か所すべてが、3つの欄それぞれで呼んでいること。
// 1か所でも抜けると、その画面だけ日付だけの期限が「日付と時刻の両方を…」で止まる
describe('タスクの画面が日付だけの日時を補っていること', () => {
    test.each([
        'use-add-mi-view.ts',
        'use-edit-mi-view.ts',
        'use-mi-re-kyou-schedule-fields.ts',
    ])('%s', (file) => {
        const source = readFileSync(resolve(__dirname, '../../../classes', file), 'utf-8')
        for (const field of ['start', 'end', 'limit']) {
            expect(source, `${field} を補っていない`).toContain(`, '${field}')`)
        }
    })
})
