/**
 * 「類似検索」のダイアログで、記録から記録へたどる動きの検証。
 */
import { describe, expect, test, vi } from 'vitest'
import '@/classes/api/gkill-api'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { mount } from '@vue/test-utils'
vi.mock('@/pages/dialogs/kyou-list-view-dialog.vue', () => ({
    default: { name: 'KyouListViewDialog', template: '<div />', props: ['modelValue', 'host_rykv_dialogs'], methods: { show() { }, hide() { } } },
}))

import { effectScope, nextTick } from 'vue'
import SimilarKyousDialog from '@/pages/dialogs/similar-kyous-dialog.vue'
import KyouListViewDialog from '@/pages/dialogs/kyou-list-view-dialog.vue'
import { useSimilarKyousDialog } from '@/classes/use-similar-kyous-dialog'
import { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import type { Kyou } from '@/classes/datas/kyou'

function make_kyou(id: string): Kyou {
    return { id: id, data_type: 'kmemo' } as unknown as Kyou
}

/** 通信やタイマーを待たずに、溜まっている Promise を全部進める */
async function flush(): Promise<void> {
    await nextTick()
    await new Promise(resolve => setTimeout(resolve, 0))
    await nextTick()
}

function create_dialog(get_kyous?: (req: GetKyousRequest) => Promise<unknown>) {
    const requests = new Array<GetKyousRequest>()
    const emits = vi.fn()
    let uuid = 0
    const list_view = { set_loading: vi.fn(), scroll_to: vi.fn().mockResolvedValue(undefined) }
    const props = {
        application_config: new ApplicationConfig(),
        gkill_api: {
            generate_uuid: () => `uuid-${++uuid}`,
            delete_updated_gkill_caches: vi.fn().mockResolvedValue(undefined),
            get_kyous: (req: GetKyousRequest) => {
                requests.push(req)
                return get_kyous ? get_kyous(req) : Promise.resolve({
                    kyous: [make_kyou(`near-${req.query.similar_kyou_id}`), make_kyou('shared')], messages: [], errors: [],
                })
            },
        },
        kyou: make_kyou('a'),
    }
    const scope = effectScope()
    const dialog = scope.run(() => useSimilarKyousDialog({ props: props as never, emits: emits as never }))!
    dialog.list_dialog.value = { show: vi.fn(), hide: vi.fn(), kyou_list_view: list_view } as never
    const shown_ids = () => dialog.current_page.value?.kyous?.map(kyou => kyou.id)
    return { dialog, requests, emits, list_view, shown_ids }
}

describe('SimilarKyousDialog', () => {
    // 名前を間違えて渡しても型検査では見つからず、件数ぶんの行が出ないだけになる
    test('見つかった記録を一覧のダイアログの v-model で渡し、中で開くダイアログも一覧のダイアログに任せる', async () => {
        const kyou = make_kyou('near-a')
        const wrapper = mount(SimilarKyousDialog, {
            props: {
                application_config: new ApplicationConfig(), enable_context_menu: true, enable_dialog: true, kyou: make_kyou('a'),
                gkill_api: {
                    generate_uuid: () => 'uuid',
                    delete_updated_gkill_caches: () => Promise.resolve(),
                    get_kyous: () => Promise.resolve({ kyous: [kyou], messages: [], errors: [] }),
                } as never,
            },
        })
        await (wrapper.vm as unknown as { show: () => Promise<void> }).show()
        await flush()
        expect((wrapper.findComponent(KyouListViewDialog).props('modelValue') as Array<Kyou> | undefined)?.map(shown => shown.id)).toEqual(['near-a'])
        // 省略すると Vue が false にする。ページが開くことになり、そこから探すと一覧が2枚になる
        expect(wrapper.findComponent(KyouListViewDialog).props('host_rykv_dialogs')).toBe(true)
        wrapper.unmount()
    })
})

describe('useSimilarKyousDialog', () => {
    test('開くと、選んだ記録を起点に1回だけ探す', async () => {
        const { dialog, requests, shown_ids } = create_dialog()
        await dialog.show()
        await flush()
        expect(requests.map(req => req.query.similar_kyou_id)).toEqual(['a'])
        expect(requests[0].query, '件数で絞っている').toMatchObject({ semantic_top_k: null, semantic_max_per_text: null, sort_type: 'semantic_score' })
        expect(shown_ids()).toEqual(['near-a', 'shared'])
        expect(dialog.can_go_back.value).toBe(false)
        expect(dialog.go_back(), '戻る先が無ければ、ダイアログを閉じる').toBe(false)
    })

    test('たどってから戻ると、探し直さずに前の一覧と位置へ戻る', async () => {
        const { dialog, requests, shown_ids, list_view } = create_dialog()
        await dialog.show()
        await flush()
        dialog.onScrollList(720)
        dialog.navigate(make_kyou('b'))
        await flush()
        expect(shown_ids()).toEqual(['near-b', 'shared'])
        expect(list_view.scroll_to).toHaveBeenLastCalledWith(0)
        const ids = dialog.current_page.value.query.query_id
        expect(dialog.go_back()).toBe(true)
        await flush()
        expect(shown_ids()).toEqual(['near-a', 'shared'])
        expect(dialog.current_page.value.query.query_id).not.toBe(ids)
        expect(list_view.scroll_to).toHaveBeenLastCalledWith(720)
        expect(requests).toHaveLength(2)
    })

    test('同じ記録を選んでも探し直さない。2つの記録を行き来しても、選んだ回数だけ探す', async () => {
        const { dialog, requests } = create_dialog()
        await dialog.show()
        await flush()
        dialog.navigate(make_kyou('a'))
        await flush()
        expect(requests).toHaveLength(1)
        dialog.navigate(make_kyou('b'))
        await flush()
        dialog.navigate(make_kyou('a'))
        await flush()
        expect(requests.map(req => req.query.similar_kyou_id)).toEqual(['a', 'b', 'a'])
    })

    test('探している途中で別の記録へ進んだら、前の応答は使わない', async () => {
        const resolvers = new Map<string, (value: unknown) => void>()
        const { dialog, requests, shown_ids } = create_dialog(req => new Promise(resolve => resolvers.set(req.query.similar_kyou_id!, resolve)))
        await dialog.show()
        await flush()
        dialog.navigate(make_kyou('b'))
        await flush()
        expect(requests[0].abort_controller?.signal.aborted).toBe(true)
        resolvers.get('b')!({ kyous: [make_kyou('near-b')], messages: [], errors: [] })
        await flush()
        resolvers.get('a')!({ kyous: [make_kyou('near-a')], messages: [], errors: [] })
        await flush()
        expect(shown_ids()).toEqual(['near-b'])
        // 途中で進んだ一覧へ戻ったときは、探し直す
        dialog.go_back()
        await flush()
        expect(requests).toHaveLength(3)
    })

    test('通信が例外で失敗したら、読み込み中の表示を消して例外を外へ出す（main.ts がエラーを表示する）', async () => {
        // 外へ出た例外は Vitest が失敗として数えるので、このテストの間だけ受け取る側を差し替える
        const original_listeners = process.listeners('unhandledRejection')
        const rejected = vi.fn()
        process.removeAllListeners('unhandledRejection')
        process.on('unhandledRejection', rejected)
        try {
            const error = new Error('通信の失敗（テスト用）')
            const { dialog, list_view } = create_dialog(() => Promise.reject(error))
            await dialog.show()
            await flush()
            expect(list_view.set_loading.mock.calls).toEqual([[true], [false]])
            expect(rejected.mock.calls.map(call => call[0])).toEqual([error])
            expect(dialog.current_page.value.kyous, '見つからなかった扱いにしない').toBeNull()
            expect(dialog.current_page.value.message).toBe('')
        } finally {
            process.removeAllListeners('unhandledRejection')
            original_listeners.forEach(listener => process.on('unhandledRejection', listener))
        }
    })

    test('次の記録へ進んで中断した検索は、エラーにせず、次の検索の読み込み中の表示を消さない', async () => {
        const { dialog, list_view } = create_dialog(req => new Promise((_resolve, reject) => {
            req.abort_controller!.signal.addEventListener('abort', () => reject(new DOMException('aborted', 'AbortError')))
        }))
        await dialog.show()
        await flush()
        dialog.navigate(make_kyou('b'))
        await flush()
        expect(list_view.set_loading.mock.calls).toEqual([[true], [true]])
    })

    test('記録が消えたら、それが載っていた前の一覧は、戻ったときに探し直す', async () => {
        const { dialog, requests, emits } = create_dialog()
        await dialog.show()
        await flush()
        dialog.navigate(make_kyou('b'))
        await flush()
        dialog.crudRelayHandlers.deleted_kyou(make_kyou('shared'))
        expect(emits).toHaveBeenCalledWith('deleted_kyou', expect.objectContaining({ id: 'shared' }))
        dialog.go_back()
        await flush()
        expect(requests).toHaveLength(3)
    })

    test('何回たどっても、結果を持っておく一覧の数は増え続けない', async () => {
        const { dialog, requests, shown_ids } = create_dialog()
        await dialog.show()
        await flush()
        for (let i = 0; i < 15; i++) {
            dialog.navigate(make_kyou(`k${i}`))
            await flush()
        }
        const searched = requests.length
        for (let i = 0; i < 15; i++) {
            dialog.go_back()
            await flush()
        }
        expect(shown_ids()).toEqual(['near-a', 'shared'])
        expect(requests.length - searched, '古い一覧だけ探し直す').toBe(6)
    })

    test('似た記録が無いのと、探せなかったのとを分けて見せる', async () => {
        const empty = create_dialog(() => Promise.resolve({ kyous: [], messages: [{ message: '取得した', level: 'info' }], errors: [] }))
        await empty.dialog.show()
        await flush()
        expect(empty.dialog.current_page.value.message).toBe('SIMILAR_KYOUS_NOT_FOUND_MESSAGE')

        const not_indexed = create_dialog(() => Promise.resolve({ kyous: [], messages: [{ message: 'データがまだ無い', level: 'warning' }], errors: [] }))
        await not_indexed.dialog.show()
        await flush()
        expect(not_indexed.dialog.current_page.value.message).toBe('データがまだ無い')

        const errors = [{ error_message: '失敗した' }]
        const failed = create_dialog(() => Promise.resolve({ kyous: [], messages: [], errors: errors }))
        await failed.dialog.show()
        await flush()
        expect(failed.emits).toHaveBeenCalledWith('received_errors', errors)
        expect(failed.dialog.current_page.value.message).toBe('失敗した')
    })
})
