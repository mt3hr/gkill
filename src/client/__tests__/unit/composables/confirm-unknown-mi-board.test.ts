/**
 * 「新しいボードです」確認処理の検証。
 *
 * ボードはサーバ側に実体が無く、ボード名の打ち間違いは警告を出さずに新しいボードを作ってしまう
 * （`usecase/mi.go` の GetMiBoardList が Mi と MiReKyou の board_name を集めるだけ）。
 * 唯一の防波堤がこのクライアント側の確認なので、
 * 「既存ボードなのに聞かれる」「未知のボードなのに聞かれない」のどちらも致命的になる。
 *
 * 確認を通したボードをその場でボードツリーへ足す remember_confirmed_mi_boards() も、
 * 働かないと同じボードへ2件目を入れるたびに確認が出続ける（体感では不具合そのもの）。
 */
import { describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

// append_mi_board_to_struct が追加ノードのidに generate_uuid() を使う
vi.mock('@/classes/api/gkill-api', () => {
    let uuid_serial = 0
    return {
        GkillAPI: {
            get_gkill_api: vi.fn(() => ({
                generate_uuid: vi.fn(() => `generated-uuid-${++uuid_serial}`),
            })),
            get_instance: vi.fn(() => ({
                get_session_id: vi.fn(() => 'mock-session'),
                generate_uuid: vi.fn(() => `generated-uuid-${++uuid_serial}`),
            })),
        },
    }
})

import { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import { useConfirmUnknownMiBoard } from '@/classes/use-confirm-unknown-mi-board'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { ComponentRef } from '@/classes/component-ref'

function make_node(board_name: string, children: Array<MiBoardStructElementData> | null = null): MiBoardStructElementData {
    const node = new MiBoardStructElementData()
    node.key = board_name
    node.name = board_name
    node.board_name = board_name
    node.children = children
    node.is_dir = children !== null
    return node
}

// ApplicationConfig の実物は req_res との循環importを引き込むため、
// コンポーザブルが触るフィールド（ボードツリー）だけ持つ fake を使う
function create_view(mi_default_board = 'Inbox') {
    const mi_board_struct = make_node('__root__', [
        make_node('すべて'),
        make_node('フォルダ', [
            make_node('仕事'),
        ]),
    ])
    const application_config = { mi_board_struct: mi_board_struct, mi_default_board: mi_default_board }
    const view = useConfirmUnknownMiBoard({
        application_config: () => application_config as unknown as ApplicationConfig,
    })
    const show = vi.fn()
    view.confirm_unknown_mi_board_dialog.value = { show: show } as unknown as ComponentRef
    return { view, mi_board_struct, show }
}

describe('collect_unknown_mi_boards', () => {
    test('未知のボードだけを入力順のまま返す', () => {
        const { view } = create_view()
        expect(view.collect_unknown_mi_boards(['ボードZ', 'ボードA'])).toEqual(['ボードZ', 'ボードA'])
    })

    test('同じボード名が何度出てきても1回だけ返す（確認を2回出さない）', () => {
        const { view } = create_view()
        expect(view.collect_unknown_mi_boards(['ボードA', 'ボードA', 'ボードB', 'ボードA'])).toEqual(['ボードA', 'ボードB'])
    })

    test('空文字は未知のボードとして数えない（デフォルトのボードへのフォールバックなので）', () => {
        const { view } = create_view()
        expect(view.collect_unknown_mi_boards(['', 'ボードA', ''])).toEqual(['ボードA'])
    })

    test('ボードツリーにあるボードは深い階層にあってもスキップする', () => {
        const { view } = create_view()
        expect(view.collect_unknown_mi_boards(['すべて', '仕事', 'ボードA']), '既存ボードを未知扱いすると毎回確認が出る').toEqual(['ボードA'])
    })

    test('デフォルトのボードはボードツリーに無くても聞かない（タスクが0件の初回はツリーに無い）', () => {
        const { view } = create_view('ボードD')
        expect(view.collect_unknown_mi_boards(['ボードD', 'ボードA'])).toEqual(['ボードA'])
    })

    test('デフォルトのボードの設定が空なら、追加画面の初期値と同じ Inbox をデフォルトのボードとみなす', () => {
        const { view } = create_view('')
        expect(view.collect_unknown_mi_boards(['Inbox', 'ボードA'])).toEqual(['ボードA'])
    })

    test('デフォルトのボードを設定しているときの Inbox は、ツリーに無ければ新しいボードとして聞く', () => {
        const { view } = create_view('ボードD')
        expect(view.collect_unknown_mi_boards(['Inbox'])).toEqual(['Inbox'])
    })

    test('すべて既存なら空配列（確認を出さない）', () => {
        const { view } = create_view()
        expect(view.collect_unknown_mi_boards(['すべて', '仕事', ''])).toEqual([])
    })
})

describe('確認ダイアログの開閉', () => {
    test('open_confirm で対象が入り、ダイアログの show() が呼ばれる', () => {
        const { view, show } = create_view()
        expect(view.unknown_mi_boards.value).toEqual([])

        view.open_confirm(['ボードA', 'ボードB'])

        expect(view.unknown_mi_boards.value).toEqual(['ボードA', 'ボードB'])
        expect(show, 'show() を呼んでいないと確認が画面に出ない').toHaveBeenCalledTimes(1)
    })

    test('close_confirm で対象が空に戻る', () => {
        const { view } = create_view()
        view.open_confirm(['ボードA'])
        view.close_confirm()
        expect(view.unknown_mi_boards.value).toEqual([])
    })

    test('ダイアログrefが未設定でも open_confirm は例外を投げない', () => {
        const { view } = create_view()
        view.confirm_unknown_mi_board_dialog.value = null
        expect(() => view.open_confirm(['ボードA'])).not.toThrow()
        expect(view.unknown_mi_boards.value).toEqual(['ボードA'])
    })
})

describe('remember_confirmed_mi_boards', () => {
    test('確認を通したボードはボードツリーへ入り、2件目では確認が出ない', () => {
        const { view, mi_board_struct } = create_view()
        const unknown = view.collect_unknown_mi_boards(['ボードA', 'ボードB'])
        view.open_confirm(unknown)

        view.remember_confirmed_mi_boards()
        view.close_confirm()

        expect(mi_board_struct.children).toHaveLength(4)
        expect(view.collect_unknown_mi_boards(['ボードA', 'ボードB']), '確認済みのボードでまた確認が出る').toEqual([])
    })

    test('close_confirm より後に呼ぶと何も覚えない（呼ぶ順序が仕様）', () => {
        const { view, mi_board_struct } = create_view()
        view.open_confirm(view.collect_unknown_mi_boards(['ボードA']))

        view.close_confirm()
        view.remember_confirmed_mi_boards()

        expect(mi_board_struct.children).toHaveLength(2)
        expect(view.collect_unknown_mi_boards(['ボードA'])).toEqual(['ボードA'])
    })

    test('既存ボードが混じっていてもツリーは増えない（何度実行しても同じ結果になる）', () => {
        const { view, mi_board_struct } = create_view()
        view.unknown_mi_boards.value = ['すべて', '仕事', 'ボードA', 'ボードA']

        view.remember_confirmed_mi_boards()

        expect(mi_board_struct.children).toHaveLength(3)
        expect(mi_board_struct.children?.[2].board_name).toBe('ボードA')
    })
})

describe('note_created_mi_board', () => {
    test('「＋」の画面で作った名前は、保存のときに聞かない。ほかの未知の名前は聞く', () => {
        const { view, mi_board_struct } = create_view()
        view.note_created_mi_board('ボードA')

        expect(view.collect_unknown_mi_boards(['ボードA', 'ボードB'])).toEqual(['ボードB'])
        expect(mi_board_struct.children?.some((node) => node.board_name === 'ボードA'), '次に使うときにまた聞かれる').toBe(true)
    })
})
