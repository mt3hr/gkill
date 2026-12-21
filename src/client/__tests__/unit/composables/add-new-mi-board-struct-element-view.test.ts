/**
 * ボード構造の「ボード名追加」（use-add-new-mi-board-struct-element-view）と、足したあとの一覧。
 */
import { describe, expect, test, vi } from 'vitest'

// req_res と GkillAPI の循環 import があるので、本番と同じく gkill-api を先に評価させる
import '@/classes/api/gkill-api'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import { useAddNewMiBoardStructElementView } from '@/classes/use-add-new-mi-board-struct-element-view'

function make_board(name: string, children: Array<MiBoardStructElementData> | null = null): MiBoardStructElementData {
    const board = new MiBoardStructElementData()
    board.name = name
    board.key = name
    board.board_name = name
    board.children = children
    return board
}

function mount() {
    const emits = vi.fn()
    const view = useAddNewMiBoardStructElementView({
        props: {
            application_config: { mi_board_struct: make_board('', [make_board('Inbox')]) },
            gkill_api: { generate_uuid: () => 'new-board-id' },
        } as unknown as Parameters<typeof useAddNewMiBoardStructElementView>[0]['props'],
        emits: emits as unknown as Parameters<typeof useAddNewMiBoardStructElementView>[0]['emits'],
    })
    return { view, emits }
}

describe('ボード名追加', () => {
    test('入れた名前と説明のボードを渡して閉じる', () => {
        const { view, emits } = mount()
        view.board_name.value = ' 買い物 '
        view.description.value = '週末に買うもの'
        view.emits_board_name()

        const added = emits.mock.calls.find(call => call[0] === 'requested_add_mi_board_struct_element')?.[1] as MiBoardStructElementData
        expect(added).toMatchObject({
            id: 'new-board-id', board_name: '買い物', name: '買い物', key: '買い物',
            description: '週末に買うもの', is_dir: false, children: null,
        })
        expect(emits).toHaveBeenCalledWith('requested_close_dialog')
    })

    test.each([
        ['空の名前', '  ', 'MI_BOARD_NAME_IS_BLANK_MESSAGE'],
        ['もうあるボードと同じ名前', 'Inbox', 'MI_BOARD_ALREADY_EXISTS_MESSAGE'],
    ])('%s は理由を出して足さない', (_name, board_name, want_message) => {
        const { view, emits } = mount()
        view.board_name.value = board_name
        view.emits_board_name()

        expect(emits).toHaveBeenCalledTimes(1)
        expect(emits).toHaveBeenCalledWith('received_errors', [expect.objectContaining({ error_message: want_message })])
    })
})
