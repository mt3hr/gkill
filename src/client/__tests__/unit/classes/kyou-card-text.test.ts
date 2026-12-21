/**
 * 記録のカードの右上に出す名前（kyou-kind-name.ts）と、一覧の件数の表示（kyou-count.ts）。
 */
import { describe, expect, test, vi } from 'vitest'

// Must import i18n helper before the modules under test, so i18n.global is initialised
import { i18n } from '../../helpers/setup-i18n'
vi.mock('@/i18n', () => ({ i18n }))

import { reactive } from 'vue'
import '@/classes/api/gkill-api'
import { kyou_card_label } from '@/classes/kyou-kind-name'
import { count_unique_kyous, format_kyou_count, useKyouCountText } from '@/classes/kyou-count'
import { makeKyou } from '../../helpers/factory'
import type { Kyou } from '@/classes/datas/kyou'

describe('kyou_card_label', () => {
    test.each([
        ['kmemo', 'Kmemo', 'メモ'],
        ['nlog', 'Nlog', '支出'],
        ['kc', 'KC', '数値記録'],
        ['timeis_start', 'TimeIs', '打刻'],
        ['mi_create', 'Mi', 'タスク'],
        ['mirekyou_create', 'MiReKyou', 'リポストタスク'],
        ['rekyou', 'ReKyou', 'リポスト'],
        ['idf', 'Files', 'ファイル'],
    ])('%s は保管場所の名前ではなく種類の名前を出す', (data_type, rep_name, want) => {
        expect(kyou_card_label(data_type, rep_name)).toBe(want)
    })

    test.each([
        ['git_commit_log', 'repo-alpha'],
        ['idf', 'Photos'],
        ['some_plugin_type', 'PluginRep'],
    ])('%s は、どこの記録かを表す保管場所の名前のまま出す', (data_type, rep_name) => {
        expect(kyou_card_label(data_type, rep_name)).toBe(rep_name)
    })
})

describe('一覧の件数', () => {
    const kyou = (id: string): Kyou => makeKyou({ id }) as unknown as Kyou

    test('終わった打刻は2行で1件と数える', () => {
        expect(count_unique_kyous([kyou('a'), kyou('b'), kyou('a')])).toBe(2)
    })

    test('行の数と件数が違うときだけ、両方を出す', () => {
        expect(format_kyou_count(6, 6)).toBe('6件のアイテム')
        expect(format_kyou_count(7, 6)).toBe('7行（6件）')
    })

    test('配列はそのままで行が増えても数え直す', () => {
        const kyous = reactive([kyou('a')]) as Array<Kyou>
        const text = useKyouCountText(() => kyous)
        expect(text.value).toBe('1件のアイテム')
        kyous.push(kyou('a'))
        expect(text.value).toBe('2行（1件）')
    })

    test('検索前（null）は0件', () => {
        expect(useKyouCountText(() => null).value).toBe('0件のアイテム')
    })
})
