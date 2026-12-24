/**
 * アップロードした直後の画面（左に一覧、右に選んだ記録の編集欄）の再読み込み。
 *
 * 一覧の右クリックから付けたタグは requested_reload_kyou でだけ届く。右の編集欄は選んだ時点の記録を
 * 別に持っているので、一覧だけを新しくすると、右のタグ欄に付けたタグが出ないままになる。
 */
import { beforeEach, describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    default: { global: { t: (key: string) => key, locale: 'ja' } },
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(() => 1),
    refresh_kyou: vi.fn(),
    refresh_kyou_in_list: vi.fn(async () => false),
}))

import '@/classes/api/gkill-api'
import { useDecideRelatedTimeUploadedFileView } from '@/classes/use-decide-related-time-uploaded-file-view'
import { refresh_kyou, refresh_kyou_in_list } from '@/classes/kyou-reload'
import type { Kyou } from '@/classes/datas/kyou'
import type { DecideRelatedTimeUploadedFileViewProps } from '@/pages/views/decide-related-time-uploaded-file-view-props'
import type { KyouViewEmits } from '@/pages/views/kyou-view-emits'

function make_kyou(id: string, tags: Array<string> = []): Kyou {
    return { id: id, data_type: 'idf', attached_tags: tags } as unknown as Kyou
}

function make_view() {
    const uploaded_kyous = [make_kyou('file-a'), make_kyou('file-b')]
    const emits = vi.fn()
    const view = useDecideRelatedTimeUploadedFileView({
        props: { uploaded_kyous: uploaded_kyous } as unknown as DecideRelatedTimeUploadedFileViewProps,
        emits: emits as unknown as KyouViewEmits,
    })
    return { view, emits, uploaded_kyous }
}

beforeEach(() => {
    vi.mocked(refresh_kyou).mockReset().mockResolvedValue(make_kyou('file-a', ['TagA']))
    vi.mocked(refresh_kyou_in_list).mockClear()
})

describe('アップロードした直後の画面', () => {
    // 一覧から来ても編集欄から来ても、同じように両方を新しくする
    test.each(['kyouListViewHandlers', 'editIdfKyouViewHandlers'] as const)(
        '%s の requested_reload_kyou で、一覧と右の編集欄の両方を取得し直す', async (handlers) => {
            const { view, emits, uploaded_kyous } = make_view()
            view.focused_kyou.value = uploaded_kyous[0]

            view[handlers].requested_reload_kyou(uploaded_kyous[0])
            await vi.waitFor(() => expect(view.focused_kyou.value?.attached_tags).toEqual(['TagA']))

            expect(vi.mocked(refresh_kyou_in_list).mock.calls[0][0]).toBe(uploaded_kyous)
            expect(emits).toHaveBeenCalledWith('requested_reload_kyou', uploaded_kyous[0])
        })

    test('選んでいない記録の変更では、右の編集欄を取得し直さない', async () => {
        const { view, uploaded_kyous } = make_view()
        view.focused_kyou.value = uploaded_kyous[1]

        view.kyouListViewHandlers.requested_reload_kyou(uploaded_kyous[0])
        await Promise.resolve()

        expect(refresh_kyou).not.toHaveBeenCalled()
        expect(refresh_kyou_in_list).toHaveBeenCalledTimes(1)
    })

    test('消した記録は一覧と右の編集欄から消える', () => {
        const { view, emits, uploaded_kyous } = make_view()
        view.focused_kyou.value = uploaded_kyous[0]

        view.kyouListViewHandlers.deleted_kyou(uploaded_kyous[0])

        expect(uploaded_kyous.map(kyou => kyou.id)).toEqual(['file-b'])
        expect(view.focused_kyou.value).toBeNull()
        expect(emits.mock.calls.map(call => call[0])).toEqual(['deleted_kyou'])
    })
})
