/**
 * 打刻メモ帳（実行中の打刻の一覧。usePlayingTimeIsView）の再読み込みのテスト。
 *
 * rykv / mi と違って列を持たず、一覧は1つだけ。記録を追加・更新したときは一覧を取り直し、
 * タグなどを足したとき（requested_reload_kyou）は、その1件だけを取り直す。
 * 取り直しの手順（kyou-reload.ts）と行の組み立て（kyou-local-insert.ts）は本物を動かし、API だけを差し替える。
 */
import { afterEach, beforeEach, describe, expect, test, vi } from 'vitest'

const reload_api: Record<string, ReturnType<typeof vi.fn>> = {}

// GkillAPI はシングルトンで import しただけで副作用が走るためモジュールごと差し替える
vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: {
        get_gkill_api: () => reload_api,
        get_instance: () => reload_api,
    },
}))
vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('@/classes/delete-gkill-cache', () => ({ default: vi.fn().mockResolvedValue(undefined) }))
vi.mock('@/classes/use-scoped-enter-for-kftl', () => ({ useScopedEnterForKFTL: vi.fn() }))
vi.mock('@/classes/use-scoped-ctrl-v-for-clipboard', () => ({ useScopedCtrlVForClipboard: vi.fn() }))

import { createApp, defineComponent, h, reactive, type App } from 'vue'
import { usePlayingTimeIsView } from '@/classes/use-playing-time-is-view'
import { Kyou } from '@/classes/datas/kyou'
import { TimeIs } from '@/classes/datas/time-is'
import { create_kyou_change_bus, type KyouChangeBus } from '@/classes/kyou-change-bus'
import type { PlayingTimeIsViewProps } from '@/pages/views/playing-time-is-view-props'
import type { PlayingTimeIsViewEmits } from '@/pages/views/playing-time-is-view-emits'
import { flushAsync } from '../../helpers/rykv-mi-harness'

const START_TIME = new Date(2024, 0, 1, 9, 0, 0)
const OLD_END_TIME = new Date(2024, 0, 1, 10, 0, 0)
const NEW_END_TIME = new Date(2024, 0, 1, 11, 0, 0)

function make_row(id: string, data_type = 'timeis_start', related_time = START_TIME): Kyou {
    const kyou = new Kyou()
    kyou.id = id
    kyou.data_type = data_type
    kyou.related_time = related_time
    return kyou
}

/** サーバの最新の内容。打刻は必ず開始の行で返る（終了の行では返らない） */
function set_latest(id: string, end_time: Date | null): void {
    reload_api.get_kyou = vi.fn().mockResolvedValue({ errors: [], kyou_histories: [make_row(id)] })
    vi.spyOn(Kyou.prototype, 'load_all').mockImplementation(async function (this: Kyou) {
        const timeis = new TimeIs()
        timeis.start_time = START_TIME
        timeis.end_time = end_time
        this.typed_timeis = timeis
        return []
    })
}

let mounted_app: App | null = null

async function mount_view(kyous: Array<Kyou>, bus: KyouChangeBus | null = null) {
    let view: ReturnType<typeof usePlayingTimeIsView> | null = null
    let uuid_count = 0
    const emitted = new Array<{ event: string, args: Array<unknown> }>()
    const get_kyous = vi.fn(async () => ({ kyous: kyous, messages: [], errors: [] }))
    const props = reactive({
        gkill_api: {
            generate_uuid: () => `dialog-${++uuid_count}`,
            delete_updated_gkill_caches: vi.fn().mockResolvedValue(undefined),
            get_kyous: get_kyous,
        },
        application_config: { is_loaded: true },
        app_content_height: 600,
        app_content_width: 800,
        is_hosted_in_dialog: false,
        kyou_change_channel: bus ? { bus: bus, origin_id: 'playing-window' } : null,
    }) as unknown as PlayingTimeIsViewProps
    const emits = ((event: string, ...args: Array<unknown>) => {
        emitted.push({ event: event, args: args })
    }) as unknown as PlayingTimeIsViewEmits
    mounted_app = createApp(defineComponent({
        setup() {
            view = usePlayingTimeIsView({ props, emits })
            return () => h('div')
        },
    }))
    mounted_app.mount(document.createElement('div'))
    await flushAsync()
    expect(get_kyous, '開いたときの検索は1回').toHaveBeenCalledTimes(1)
    return { view: view!, emitted: emitted, get_kyous: get_kyous }
}

function rows_of(rows: Array<Kyou>): Array<[string, string, Date]> {
    return rows.map(row => [row.id, row.data_type, row.related_time])
}

beforeEach(() => {
    for (const key of Object.keys(reload_api)) {
        delete reload_api[key]
    }
    // 検索条件の組み立て（generate_get_playing_timeis_kyous_query）が読む。未保存なら null
    reload_api.get_saved_application_config = vi.fn(() => null)
})

afterEach(() => {
    mounted_app?.unmount()
    mounted_app = null
    vi.restoreAllMocks()
})

describe('usePlayingTimeIsView 1件の取り直し（requested_reload_kyou）', () => {
    test('検索し直さずに、その記録の行だけを最新にする。並びとほかの行は変えない', async () => {
        const { view, get_kyous } = await mount_view([make_row('timeis-1'), make_row('timeis-2')])
        set_latest('timeis-1', null)
        const other_row = view.match_kyous_list.value[1]

        view.dialogReloadRequestHandlers.requested_reload_kyou(make_row('timeis-1'))
        await flushAsync()

        expect(get_kyous).toHaveBeenCalledTimes(1)
        expect(rows_of(view.match_kyous_list.value)).toEqual([
            ['timeis-1', 'timeis_start', START_TIME],
            ['timeis-2', 'timeis_start', START_TIME],
        ])
        expect(view.match_kyous_list.value[0].typed_timeis?.start_time).toEqual(START_TIME)
        expect(view.match_kyous_list.value[1]).toBe(other_row)
    })

    test('詳細とダイアログに出している「終了」の行を「開始」に変えず、終了日時だけを新しくする', async () => {
        const { view } = await mount_view([])
        set_latest('timeis-1', NEW_END_TIME)
        view.focused_kyou.value = make_row('timeis-1', 'timeis_end', OLD_END_TIME)
        view.open_rykv_dialog('kyou', make_row('timeis-1', 'timeis_end', OLD_END_TIME))
        view.open_rykv_dialog('kyou', make_row('timeis-2'))

        view.dialogReloadRequestHandlers.requested_reload_kyou(make_row('timeis-1', 'timeis_end', OLD_END_TIME))
        await flushAsync()

        expect(rows_of([view.focused_kyou.value as Kyou])).toEqual([['timeis-1', 'timeis_end', NEW_END_TIME]])
        expect(rows_of(view.opened_dialogs.value.map(opened => opened.kyou))).toEqual([
            ['timeis-1', 'timeis_end', NEW_END_TIME],
            ['timeis-2', 'timeis_start', START_TIME],
        ])
    })

    test('取り直しに失敗したら、出ている行を消さずに残す', async () => {
        const { view } = await mount_view([make_row('timeis-1')])
        const console_error = vi.spyOn(console, 'error').mockImplementation(() => { })
        reload_api.get_kyou = vi.fn().mockRejectedValue(new Error('通信の失敗（テスト用）'))

        view.dialogReloadRequestHandlers.requested_reload_kyou(make_row('timeis-1'))
        await flushAsync()

        expect(rows_of(view.match_kyous_list.value)).toEqual([['timeis-1', 'timeis_start', START_TIME]])
        expect(console_error).toHaveBeenCalled()
    })
})

describe('usePlayingTimeIsView 取り直しを待つ間の操作', () => {
    test('待つ間に手前のダイアログを閉じても、残ったダイアログの中身を取り違えない', async () => {
        const { view } = await mount_view([])
        view.open_rykv_dialog('kyou', make_row('timeis-2'))
        view.open_rykv_dialog('kyou', make_row('timeis-1', 'timeis_end', OLD_END_TIME))
        view.open_rykv_dialog('kyou', make_row('timeis-3'))
        set_latest('timeis-1', NEW_END_TIME)
        reload_api.get_kyou = vi.fn(async () => {
            view.opened_dialogs.value.splice(0, 1)
            return { errors: [], kyou_histories: [make_row('timeis-1')] }
        })

        view.dialogReloadRequestHandlers.requested_reload_kyou(make_row('timeis-1', 'timeis_end', OLD_END_TIME))
        await flushAsync()

        expect(rows_of(view.opened_dialogs.value.map(opened => opened.kyou))).toEqual([
            ['timeis-1', 'timeis_end', NEW_END_TIME],
            ['timeis-3', 'timeis_start', START_TIME],
        ])
    })

    test('待つ間に別の記録を選んだら、選んだほうを上書きしない', async () => {
        const { view } = await mount_view([])
        set_latest('timeis-1', NEW_END_TIME)
        view.focused_kyou.value = make_row('timeis-1', 'timeis_end', OLD_END_TIME)
        reload_api.get_kyou = vi.fn(async () => {
            view.focused_kyou.value = make_row('timeis-3')
            return { errors: [], kyou_histories: [make_row('timeis-1')] }
        })

        view.dialogReloadRequestHandlers.requested_reload_kyou(make_row('timeis-1', 'timeis_end', OLD_END_TIME))
        await flushAsync()

        expect(view.focused_kyou.value?.id).toBe('timeis-3')
    })

    test('検索中に記録を追加したら、終わってからもう一度だけ探す（追加した記録が抜けたままにならない）', async () => {
        const { view, get_kyous } = await mount_view([make_row('timeis-1')])
        let finish_search = (_value: { kyous: Array<Kyou>, messages: [], errors: [] }): void => { }
        get_kyous.mockImplementationOnce(() => new Promise(resolve => { finish_search = resolve }))
        get_kyous.mockResolvedValueOnce({ kyous: [make_row('timeis-2'), make_row('timeis-1')], messages: [], errors: [] })

        void view.reload_list(false)
        await flushAsync()
        view.crudRelayHandlers.registered_kyou(make_row('timeis-2'))
        view.crudRelayHandlers.updated_kyou(make_row('timeis-2'))
        expect(get_kyous, '開いたときと、いまの検索').toHaveBeenCalledTimes(2)
        finish_search({ kyous: [make_row('timeis-1')], messages: [], errors: [] })
        await flushAsync()

        expect(get_kyous).toHaveBeenCalledTimes(3)
        expect(view.match_kyous_list.value.map(row => row.id)).toEqual(['timeis-2', 'timeis-1'])
    })
})

describe('usePlayingTimeIsView 実行中を探す時刻', () => {
    // サーバ（time_is_repository_*_sqlite3_impl.go の playing_time の条件）と同じ、秒単位・両端を含む比べ方
    const to_unix = (time: Date) => Math.floor(time.getTime() / 1000)
    const is_playing = (start_time: Date, end_time: Date | null, playing_time: Date) =>
        to_unix(playing_time) >= to_unix(start_time) && (end_time === null || to_unix(playing_time) <= to_unix(end_time))

    async function playing_time_after_update(now: Date, last_added_request_time: Date | null = null): Promise<Date> {
        const { view, get_kyous } = await mount_view([make_row('timeis-1')])
        if (last_added_request_time) {
            view.set_last_added_request_time(last_added_request_time)
        }
        vi.spyOn(Date, 'now').mockReturnValue(now.getTime())
        view.crudRelayHandlers.updated_kyou(make_row('timeis-1'))
        await flushAsync()
        const requests = get_kyous.mock.calls as unknown as Array<[{ query: { playing_time: Date } }]>
        expect(requests).toHaveLength(2)
        return requests[1][0].query.playing_time
    }

    test('終了と同じ秒に取り直しても、終了した打刻は実行中に入らず、終了していない打刻は入る', async () => {
        for (const milliseconds of [0, 500, 999]) {
            const now = new Date(2024, 0, 1, 10, 0, 0, milliseconds)
            const playing_time = await playing_time_after_update(now)
            expect(is_playing(START_TIME, OLD_END_TIME, playing_time), `終了から ${milliseconds} ミリ秒後`).toBe(false)
            expect(is_playing(START_TIME, null, playing_time)).toBe(true)
            expect(is_playing(OLD_END_TIME, null, playing_time), '同じ秒に始めた打刻').toBe(true)
            mounted_app?.unmount()
            vi.restoreAllMocks()
            reload_api.get_saved_application_config = vi.fn(() => null)
        }
    })

    test('メモ帳で少し先の時刻から始めた打刻も、保存した直後の一覧に入る', async () => {
        const playing_time = await playing_time_after_update(OLD_END_TIME, NEW_END_TIME)
        expect(is_playing(NEW_END_TIME, null, playing_time)).toBe(true)
    })
})

describe('usePlayingTimeIsView 一覧の取り直し', () => {
    test('記録を追加・更新したら一覧を取り直し、親とほかのウィンドウへ知らせる', async () => {
        const bus = create_kyou_change_bus()
        const { view, emitted, get_kyous } = await mount_view([make_row('timeis-1')], bus)

        view.crudRelayHandlers.registered_kyou(make_row('timeis-3'))
        await flushAsync()
        expect(get_kyous).toHaveBeenCalledTimes(2)
        view.crudRelayHandlers.updated_kyou(make_row('timeis-1'))
        await flushAsync()

        // 自分が出した通知は受け取らないので、検索は1回ずつしか増えない
        expect(get_kyous).toHaveBeenCalledTimes(3)
        expect(rows_of(view.match_kyous_list.value)).toEqual([['timeis-1', 'timeis_start', START_TIME]])
        expect(emitted.map(e => e.event)).toEqual(['registered_kyou', 'updated_kyou'])
        expect(bus.log.map(notice => notice.change.kind)).toEqual(['registered', 'reload'])
    })

    test('削除は検索し直さず、一覧から除いて親とほかのウィンドウへ知らせる', async () => {
        const bus = create_kyou_change_bus()
        const { view, emitted, get_kyous } = await mount_view([make_row('timeis-1'), make_row('timeis-2')], bus)

        view.crudRelayHandlers.deleted_kyou(make_row('timeis-1'))
        await flushAsync()

        expect(view.match_kyous_list.value.map(row => row.id)).toEqual(['timeis-2'])
        expect(get_kyous).toHaveBeenCalledTimes(1)
        expect(emitted.map(e => e.event)).toEqual(['deleted_kyou'])
        expect(bus.log.map(notice => notice.change.kind)).toEqual(['deleted'])
    })

    test('ほかのウィンドウの変更は反映するが、もう一度知らせ返さない（通知が繰り返されない）', async () => {
        const bus = create_kyou_change_bus()
        const { view, emitted, get_kyous } = await mount_view([make_row('timeis-1'), make_row('timeis-2')], bus)
        set_latest('timeis-1', null)

        bus.publish('other-window', { kind: 'reload', kyou: make_row('timeis-1') }, 0)
        await flushAsync()
        expect(reload_api.get_kyou).toHaveBeenCalledTimes(1)
        expect(get_kyous).toHaveBeenCalledTimes(1)

        bus.publish('other-window', { kind: 'deleted', kyou: make_row('timeis-2') }, 0)
        await flushAsync()
        expect(view.match_kyous_list.value.map(row => row.id)).toEqual(['timeis-1'])

        bus.publish('other-window', { kind: 'registered', kyou: make_row('timeis-3') }, 0)
        await flushAsync()
        expect(get_kyous).toHaveBeenCalledTimes(2)

        expect(emitted).toEqual([])
        expect(bus.log).toHaveLength(3)
    })
})
