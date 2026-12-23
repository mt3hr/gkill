/**
 * 終了した打刻の行に出す「開始」「終了」のラベル（use-time-is-view.ts の timeis_row_edge_label_key）。
 *
 * 終了した打刻は、サーバが開始時刻の行（timeis_start）と終了時刻の行（timeis_end）の2行で返す
 * （time_is_repository_sqlite3_impl.go）。中身が同じなので、ラベルが無いと「同じ記録が2件に増えた」ように見える。
 * 実行中の打刻は開始の1行しか無いので、ラベルを出さない。
 */
import { describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    default: { global: { t: (key: string) => key, locale: 'ja' } },
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { readFileSync } from 'node:fs'
import { resolve } from 'node:path'
import { timeis_row_edge_label_key } from '@/classes/use-time-is-view'

const ended = new Date(Date.UTC(2024, 0, 1, 1, 0, 0))

describe('timeis_row_edge_label_key', () => {
    test('終了した打刻の開始の行は「開始」、終了の行は「終了」', () => {
        expect(timeis_row_edge_label_key('timeis_start', ended)).toBe('TIMEIS_ROW_START_LABEL')
        expect(timeis_row_edge_label_key('timeis_end', ended)).toBe('TIMEIS_ROW_END_LABEL')
    })

    test('実行中の打刻（終了時刻なし）には出さない', () => {
        expect(timeis_row_edge_label_key('timeis_start', null)).toBeNull()
        expect(timeis_row_edge_label_key('timeis_start', undefined)).toBeNull()
    })

    test('端を選ばずに開いた打刻（data_type が timeis）には出さない', () => {
        expect(timeis_row_edge_label_key('timeis', ended)).toBeNull()
    })
})

// 見た目の小さな決まりをソーススキャンで固定する（同じフィードバックで足したもの）
describe('一覧の見た目の決まり', () => {
    const read = (path: string) => readFileSync(resolve(__dirname, '../../../', path), 'utf-8')

    test('完了したタスクの題名に打ち消し線を付ける（Mi と MiReKyou の両方）', () => {
        for (const path of ['pages/views/mi-kyou-view.vue', 'pages/views/mi-re-kyou-view.vue']) {
            const source = read(path)
            expect(source, `${path} がチェック状態で題名にクラスを付けていない`).toMatch(/:class="\{[^"]*\bmi_title_checked: is_checked_mi\b/)
            expect(source, `${path} に打ち消し線のスタイルが無い`).toMatch(/\.mi_title_checked\s*\{[^}]*line-through/)
        }
    })

    test('テンプレートが未登録のときは登録場所の案内を出す', () => {
        const source = read('pages/views/kftl-template-view.vue')
        expect(source).toContain('KFTL_TEMPLATE_EMPTY_MESSAGE')
    })

    test('打刻の部品は行の端のラベルを出す', () => {
        const source = read('pages/views/time-is-view.vue')
        expect(source).toContain('timeis_row_edge_label_key')
    })

    test('タスクと打刻は、高さが固定の一覧の行では日時を1行にまとめ、切れたぶんを title で読める', () => {
        for (const path of ['pages/views/mi-kyou-view.vue', 'pages/views/time-is-view.vue']) {
            expect(read(path), `${path} の一覧の行が日時を1行にまとめていない`)
                .toMatch(/v-if="is_fixed_height\(height\)"[^>]*:title="time_line"/)
        }
    })
})
