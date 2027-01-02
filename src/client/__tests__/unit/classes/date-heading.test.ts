/**
 * カレンダーと地図の日付の見出し（date-heading.ts）。
 * 5か所（件数・カレンダー・経路・訪問・記録）が同じ書式と同じ見た目を使うことを確かめる。
 */
import { describe, expect, it } from 'vitest'
import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import {
    DATE_HEADING_ROW_HEIGHT,
    format_date_heading,
    format_date_range_heading,
    format_month_heading,
} from '@/classes/date-heading'

const client_dir = resolve(__dirname, '../../..')
const read = (path: string): string => readFileSync(resolve(client_dir, path), 'utf-8')

describe('日付の見出しの書式', () => {
    it('月と日は2桁にそろえ、/ で区切る', () => {
        expect(format_month_heading(new Date(2026, 7, 3))).toBe('2026/08')
        expect(format_date_heading(new Date(2026, 7, 3))).toBe('2026/08/03')
        expect(format_date_heading(new Date(2026, 7, 3), true)).toBe('08/03')
    })

    it('範囲は、同じ年なら終わりの年を省き、年をまたぐなら両方に付ける', () => {
        expect(format_date_range_heading(new Date(2026, 7, 3), new Date(2026, 7, 9, 23, 59))).toBe('2026/08/03 - 08/09')
        expect(format_date_range_heading(new Date(2026, 11, 27), new Date(2027, 0, 2))).toBe('2026/12/27 - 2027/01/02')
        expect(format_date_range_heading(new Date(2026, 11, 27), new Date(2027, 0, 2), true), '幅の狭い画面').toBe('12/27 - 01/02')
    })

    it('1日だけの範囲は、その日だけを出す', () => {
        expect(format_date_range_heading(new Date(2026, 7, 3), new Date(2026, 7, 3, 23, 59))).toBe('2026/08/03')
        expect(format_date_range_heading(new Date(2025, 7, 3), new Date(2026, 7, 3)), '月日が同じでも年が違えば範囲').toBe('2025/08/03 - 2026/08/03')
    })
})

describe('日付の見出しの見た目', () => {
    it.each([
        'pages/views/kyou-count-calendar.vue',
        'pages/views/mi-kyou-count-calendar.vue',
        'pages/views/kyou-calendar-view.vue',
        'pages/views/gps-log-map.vue',
    ])('%s は共通のクラスを使い、自分では文字の大きさを決めない', (path) => {
        const source = read(path)
        expect(source).toMatch(/class="[^"]*\bdate_heading_row\b/)
        expect(source).toMatch(/class="[^"]*\bdate_heading_button\b/)
        expect(source, '日付のボタンの見た目を画面ごとに決めている').not.toMatch(/\.(map_date|calendar_date|kyou_calendar_title)[\w.]*\s*\{/)
    })

    it('行の高さは CSS と同じ値', () => {
        const rule = /\.date_heading_row\s*\{([^}]*)\}/.exec(read('styles/gkill-global.css'))
        expect(rule?.[1]).toContain(`height: ${DATE_HEADING_ROW_HEIGHT}px;`)
    })
})
