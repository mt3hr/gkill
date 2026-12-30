/**
 * 記録の行に合うバージョンの選び方。画面の遅延ロード（kyou.ts）と、出力した HTML の読み込みが同じ関数を使う。
 */
import { describe, it, expect } from 'vitest'
import { pick_typed_data_version } from '@/classes/typed-data-version'

function version(name: string, time: string): { name: string, update_time: Date } {
    return { name, update_time: new Date(time) }
}

describe('pick_typed_data_version', () => {
    const versions = [
        version('最新', '2024-01-03T00:00:00.000Z'),
        version('途中', '2024-01-02T00:00:00.000Z'),
        version('最初', '2024-01-01T00:00:00.000Z'),
    ]

    it('更新日時が同じバージョンを選ぶ（ミリ秒の違いは見ない）', () => {
        expect(pick_typed_data_version(versions, new Date('2024-01-02T00:00:00.500Z'))?.name).toBe('途中')
    })

    it('同じ更新日時が無ければ、並び順に関わらず最新を選ぶ', () => {
        const other_time = new Date('2024-02-01T00:00:00.000Z')
        expect(pick_typed_data_version(versions, other_time)?.name).toBe('最新')
        expect(pick_typed_data_version([...versions].reverse(), other_time)?.name).toBe('最新')
    })

    it('1つも無ければ null', () => {
        expect(pick_typed_data_version([], new Date('2024-01-01T00:00:00.000Z'))).toBeNull()
    })
})
