/**
 * 集計ビュー（Dnote）は、記録に付いているテキストを JSON の書き出しのときだけ読む。
 *
 * 集計のたびに読むと、記録1件につき API が1本増える。一方、書き出しで読み忘れたり、
 * 中断済みの abort_controller のまま読んだりすると、テキストの無い JSON がエラーも出ずにできる。
 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

const api = vi.hoisted(() => ({
    get_texts_by_target_id: vi.fn(),
    get_session_id: () => 'mock-session',
    generate_uuid: () => 'mock-uuid',
}))
// gkill-api と req_res・データクラスは互いに import しあうので、本物を読み込まずに差し替える
vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: { get_instance: () => api, get_gkill_api: () => api },
}))
const save_as = vi.hoisted(() => vi.fn())
vi.mock('@/classes/save-as', () => ({ save_as }))

import { nextTick } from 'vue'
import { i18n } from '@/i18n'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { GetTextsByTargetIDRequest } from '@/classes/api/req_res/get-texts-by-target-id-request'
import type { ComponentRef } from '@/classes/component-ref'
import { Kyou } from '@/classes/datas/kyou'
import { Text } from '@/classes/datas/text'
import { useDnoteView } from '@/classes/use-dnote-view'
import { reset_feed_items, useGkillMessageFeed } from '@/classes/use-gkill-message-feed'
import type { DnoteEmits } from '@/pages/views/dnote-emits'
import type { DnoteViewProps } from '@/pages/views/dnote-view-props'

const KYOU_COUNT = 20

function make_kyous(): Array<Kyou> {
    return Array.from({ length: KYOU_COUNT }, (_, i) => {
        const kyou = new Kyou()
        kyou.id = `kyou-${i}`
        kyou.data_type = 'kmemo'
        kyou.related_time = new Date(2026, 0, 1, 0, 0, 0)
        kyou.update_time = new Date(2026, 0, 1, 0, 0, 0)
        // 種別データとタグは、この検査では読み込み済みにしておく
        kyou.is_typed_data_loaded = true
        kyou.is_attached_tags_loaded = true
        return kyou
    })
}

async function setup_reloaded_view() {
    const emits = vi.fn()
    const view = useDnoteView({
        props: {
            gkill_api: {},
            application_config: { dnote_json_data: [{ name: '定義1' }, { name: '定義2' }] },
            query: new FindKyouQuery(),
            checked_kyous: [],
            app_content_height: 0,
            app_content_width: 0,
            editable: false,
        } as unknown as DnoteViewProps,
        emits: emits as unknown as DnoteEmits,
    })
    for (const index of [0, 1]) {
        const table = {
            reset: async () => { },
            load_aggregated_value: async () => { },
            load_aggregate_grouping_list: async () => { },
            load_trend_graph: async () => { },
            load_correlation: async () => { },
        } as unknown as ComponentRef
        view.set_item_table_ref(index, table)
        view.set_list_table_ref(index, table)
        view.set_trend_table_ref(index, table)
        view.set_correlation_table_ref(index, table)
    }
    await nextTick()
    await view.reload(make_kyous(), new FindKyouQuery())
    return { view, emits }
}

/**
 * 保存先を選べるブラウザのふりをする。書き込まれた文字列を返す（起きた順番は events に入る）。
 * remove は標準に入っていないので、無いブラウザのふりもできるようにしてある。
 */
function stub_save_file_picker(options: { can_remove: boolean, write_error?: Error } = { can_remove: true }): { written: () => string } {
    let written = ''
    vi.stubGlobal('showSaveFilePicker', vi.fn(async () => {
        events.push('保存先を選ぶ')
        return {
            createWritable: async () => ({
                write: async (data: string) => {
                    if (options.write_error) throw options.write_error
                    written += data
                },
                close: async () => { events.push('閉じる') },
            }),
            ...(options.can_remove ? { remove: async () => { events.push('消す') } } : {}),
        }
    }))
    return { written: () => written }
}

/** 画面に出したメッセージ（開始と完了）を、出した順に返す */
function shown_messages(emits: ReturnType<typeof vi.fn>): Array<string> {
    return emits.mock.calls
        .filter(([name]) => name === 'received_messages')
        .flatMap(([, messages]) => (messages as Array<GkillMessage>).map(message => message.message))
}
const start_and_finish = () => [i18n.global.t('START_EXPORT_KYOUS_MESSAGE'), i18n.global.t('FINISH_EXPORT_KYOUS_MESSAGE')]

const events: Array<string> = []

beforeEach(() => {
    events.length = 0
    reset_feed_items()
    save_as.mockReset()
    api.get_texts_by_target_id.mockReset().mockImplementation(async (req: GetTextsByTargetIDRequest) => {
        events.push('テキストを読む')
        // 本物の fetch と同じく、中断済みなら例外になる
        req.abort_controller?.signal.throwIfAborted()
        const text = new Text()
        text.target_id = req.target_id
        text.text = `text of ${req.target_id}`
        return { texts: [text], errors: [], messages: [] }
    })
})

afterEach(() => {
    vi.unstubAllGlobals()
})

describe('集計ビューが、付いているテキストを読む時期', () => {
    it('集計では読まない', async () => {
        const { view } = await setup_reloaded_view()
        expect(view.loaded_kyous.value).toHaveLength(KYOU_COUNT)
        expect(api.get_texts_by_target_id).not.toHaveBeenCalled()
    })

    it('保存先を選べるブラウザでは、選んだあとに全件ぶん読んで書き出す', async () => {
        const file = stub_save_file_picker()
        const { view, emits } = await setup_reloaded_view()

        await view.download_kyous_json()

        expect(shown_messages(emits)).toEqual(start_and_finish())
        expect(events, '書き出せたファイルを消している').not.toContain('消す')
        expect(events[0], '読み込みを先にすると、時間がかかったとき保存先の選択をブラウザに拒まれる').toBe('保存先を選ぶ')
        const exported = JSON.parse(file.written()) as Array<unknown>
        expect(exported).toHaveLength(KYOU_COUNT)
        exported.forEach((kyou, i) => expect(JSON.stringify(kyou)).toContain(`text of kyou-${i}"`))
    })

    it('保存先を選べないブラウザでも、読んでから書き出す', async () => {
        const { view, emits } = await setup_reloaded_view()

        await view.download_kyous_json()

        expect(shown_messages(emits)).toEqual(start_and_finish())
        expect(save_as).toHaveBeenCalledTimes(1)
        const exported = JSON.parse(await (save_as.mock.calls[0][0] as Blob).text()) as Array<unknown>
        expect(exported).toHaveLength(KYOU_COUNT)
        exported.forEach((kyou, i) => expect(JSON.stringify(kyou)).toContain(`text of kyou-${i}"`))
    })

    it('集計の定義を切り替えたあとでも、テキストが入る', async () => {
        const file = stub_save_file_picker()
        const { view } = await setup_reloaded_view()
        const used_for_loading = view.loaded_kyous.value![0].abort_controller
        view.current_definition_index.value = 1
        await vi.waitFor(() => expect(used_for_loading.signal.aborted, '切り替えで中断されず、検査になっていない').toBe(true))

        await view.download_kyous_json()

        expect(file.written()).toContain(`text of kyou-${KYOU_COUNT - 1}"`)
    })

    // 保存先を選んだ時点でファイルは空になっているので、書き出せなかったら消す
    it.each([
        { name: '保存先を選べる', picker: { can_remove: true }, removed: true },
        { name: '保存先を選べて、選んだファイルを消せない', picker: { can_remove: false }, removed: false },
        { name: '保存先を選べない', picker: null, removed: false },
    ])('読めなかったら、エラーを出して書き出さず、空のファイルも残さない（$name ブラウザ）', async ({ picker, removed }) => {
        const file = picker ? stub_save_file_picker(picker) : null
        const { view, emits } = await setup_reloaded_view()
        const error = new GkillError()
        error.error_code = 'ERR000001'
        error.error_message = 'テキストを読めない'
        api.get_texts_by_target_id.mockResolvedValueOnce({ texts: [], errors: [error], messages: [] })

        await view.download_kyous_json()

        // emit は、読んでいる間に集計ビューを閉じると届かないので、一覧へ直接出す
        expect(useGkillMessageFeed().feed_items.value.map(item => item.code)).toEqual(['ERR000001'])
        expect(shown_messages(emits), '書き出していないのに完了と出している').toEqual(start_and_finish().slice(0, 1))
        expect(save_as).not.toHaveBeenCalled()
        expect(file?.written() ?? '').toBe('')
        expect(events.includes('消す')).toBe(removed)

        // 失敗したあとも、もう一度書き出せる
        await view.download_kyous_json()
        expect(shown_messages(emits).slice(1)).toEqual(start_and_finish())
    })

    it('書き込みの途中で失敗したら、途中までのファイルを消し、完了と出さない', async () => {
        const write_error = new Error('書き込めない')
        stub_save_file_picker({ can_remove: true, write_error })
        const { view, emits } = await setup_reloaded_view()

        await expect(view.download_kyous_json()).rejects.toBe(write_error)

        expect(events.slice(-2), '閉じる前に消すと、閉じたときに途中までのファイルができる').toEqual(['閉じる', '消す'])
        expect(shown_messages(emits)).toEqual(start_and_finish().slice(0, 1))
        expect(view.is_exporting.value).toBe(false)
    })

    it('書き出している間にもう一度押しても、2つ目は始めない', async () => {
        const { view } = await setup_reloaded_view()

        const first = view.download_kyous_json()
        expect(view.is_exporting.value).toBe(true)
        await Promise.all([first, view.download_kyous_json()])

        expect(api.get_texts_by_target_id).toHaveBeenCalledTimes(KYOU_COUNT)
        expect(save_as).toHaveBeenCalledTimes(1)
        expect(view.is_exporting.value).toBe(false)
    })

    it('保存先の選択を取り消したら、読まずに終わり、もう一度押せる', async () => {
        const canceled = new DOMException('The user aborted a request.', 'AbortError')
        vi.stubGlobal('showSaveFilePicker', vi.fn().mockRejectedValue(canceled))
        const { view, emits } = await setup_reloaded_view()

        await expect(view.download_kyous_json()).rejects.toBe(canceled)

        expect(api.get_texts_by_target_id).not.toHaveBeenCalled()
        expect(shown_messages(emits)).toEqual([])
        expect(view.is_exporting.value).toBe(false)
    })
})
