/**
 * カレンダー表示（use-kyou-calendar-view.ts）の型付きデータの取得回数と、表示中だけ動く制御のテスト。
 *
 * 一覧の行のように1件ずつ `load_typed_datas()` を呼び出すと、月表示で数百〜数千回の通信になる。
 * ここでは「表示範囲ぶんをまとめて1回」「取得済みのものは取得し直さない」「隠れている間は取得しない」を固定する。
 * 回数は画面に出ないので、数えないと気づけない。時刻は切りのよい合成値。
 */
import { describe, it, expect, beforeEach, afterEach, vi } from 'vitest'
import { createApp, defineComponent, h, nextTick, reactive } from 'vue'
import '@/classes/api/gkill-api'
import { useKyouCalendarView } from '@/classes/use-kyou-calendar-view'
import type { KyouCalendarViewProps } from '@/pages/views/kyou-calendar-view-props'
import type { KyouCalendarViewEmits } from '@/pages/views/kyou-calendar-view-emits'
import type { KyouMCPDTO } from '@/classes/api/req_res/kyou-mcp-dto'
import type { Kyou } from '@/classes/datas/kyou'
import type { GkillError } from '@/classes/api/gkill-error'

const NOW = new Date(2026, 10, 15, 12, 0, 0)

function make_kyou(id: string, data_type: string, related_time: Date): Kyou {
    return { id, data_type, rep_name: 'rep_a', related_time, update_time: new Date(2026, 0, 1, 0, 0, 0) } as unknown as Kyou
}

function dto_of(kyou: Kyou): KyouMCPDTO {
    const base = { id: kyou.id, data_type: kyou.data_type, rep_name: kyou.rep_name, related_time: '', update_time: '' }
    if (kyou.data_type.startsWith('timeis')) {
        return { ...base, payload: { kind: 'timeis', title: `${kyou.id}_title`, start_time: new Date(2026, 10, 15, 9, 0, 0).toISOString(), end_time: new Date(2026, 10, 15, 10, 0, 0).toISOString() } }
    }
    return { ...base, payload: { kind: 'kmemo', content: `${kyou.id}_content` } }
}

type FetchFn = (kyous: Array<Kyou>, abort_controller: AbortController) => Promise<{ dtos: Array<KyouMCPDTO>, errors: Array<GkillError> }>

function mount(options: { kyous: Array<Kyou>, is_active: boolean, width?: number }) {
    const fetch = vi.fn<FetchFn>(async (kyous: Array<Kyou>) => ({ dtos: kyous.map(dto_of), errors: [] }))
    const props = reactive({
        kyous: options.kyous,
        is_active: options.is_active,
        height: 800,
        width: options.width ?? 720,
        application_config: {},
        gkill_api: { get_typed_kyou_dtos: fetch },
    }) as unknown as KyouCalendarViewProps
    const emitted: Array<{ event: string, args: Array<unknown> }> = []
    const emits = ((event: string, ...args: Array<unknown>) => { emitted.push({ event, args }) }) as unknown as KyouCalendarViewEmits
    let api: ReturnType<typeof useKyouCalendarView> | null = null
    const Host = defineComponent({
        setup() {
            api = useKyouCalendarView({ props, emits })
            return () => h('div')
        },
    })
    const container = document.createElement('div')
    document.body.appendChild(container)
    const app = createApp(Host)
    app.mount(container)
    return { app, api: api!, props, fetch, emitted }
}

async function flush(): Promise<void> {
    for (let i = 0; i < 5; i++) {
        await nextTick()
        await Promise.resolve()
    }
}

describe('useKyouCalendarView', () => {
    beforeEach(() => {
        vi.useFakeTimers({ toFake: ['Date', 'setInterval', 'clearInterval'] })
        vi.setSystemTime(NOW)
        document.body.innerHTML = ''
    })
    afterEach(() => {
        vi.useRealTimers()
        document.body.innerHTML = ''
    })

    it('開始か終了の片方だけのタスクの吹き出しには、補った時刻を出さない', () => {
        const { app, api } = mount({ kyous: [], is_active: false })
        const event = { key: 'k', name: 'タスク', kyou: {}, timed: true, start: new Date(2026, 10, 15, 20, 0, 0), end: new Date(2026, 10, 15, 20, 30, 0) }
        const start_only = api.event_tooltip({ ...event, single_edge: 'start' })
        expect(start_only).toContain('20:00')
        expect(start_only).not.toContain('20:30')
        const end_only = api.event_tooltip({ ...event, single_edge: 'end' })
        expect(end_only).toContain('20:30')
        expect(end_only).not.toContain('20:00')
        expect(api.event_tooltip({ ...event, single_edge: null })).toContain('20:00 - 20:30')
        app.unmount()
    })

    it('表示範囲ぶんを1回でまとめて取得し、行の種類ごとの重複は ID でまとめてから渡す', async () => {
        const kyous = [
            make_kyou('t1', 'timeis_start', new Date(2026, 10, 15, 9, 0, 0)),
            make_kyou('t1', 'timeis_end', new Date(2026, 10, 15, 10, 0, 0)),
            make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 30, 0)),
        ]
        const { app, api, fetch } = mount({ kyous, is_active: true })
        await flush()
        expect(fetch).toHaveBeenCalledTimes(1)
        expect(fetch.mock.calls[0][0].map(k => k.id).sort()).toEqual(['k1', 't1'])
        // 開いた直後は PC 幅なので週表示
        expect(api.view_type.value).toBe('week')
        expect(api.events.value).toHaveLength(1)
        expect(api.events.value[0].name).toBe('t1_title')
        expect(api.point_slots_of('2026-11-15').map(s => s.label)).toEqual(['k1_content'])
        app.unmount()
    })

    it('取得済みのものは取得し直さず、増えた分だけを取得する', async () => {
        const kyous = [make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, props, fetch } = mount({ kyous, is_active: true })
        await flush()
        expect(fetch).toHaveBeenCalledTimes(1)
        props.kyous.push(make_kyou('k2', 'kmemo', new Date(2026, 10, 15, 11, 0, 0)))
        await flush()
        expect(fetch).toHaveBeenCalledTimes(2)
        expect(fetch.mock.calls[1][0].map(k => k.id)).toEqual(['k2'])
        app.unmount()
    })

    it('範囲を行き来しても、取得済みのものは取得し直さない', async () => {
        const kyous = [make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, api, fetch } = mount({ kyous, is_active: true })
        await flush()
        api.next()
        await flush()
        api.prev()
        await flush()
        expect(fetch).toHaveBeenCalledTimes(1)
        app.unmount()
    })

    it('隠れている間は引かず、表示されたときに追いつく', async () => {
        const kyous = [make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, props, fetch } = mount({ kyous, is_active: false })
        await flush()
        props.kyous.push(make_kyou('k2', 'kmemo', new Date(2026, 10, 15, 10, 0, 0)))
        await flush()
        expect(fetch).not.toHaveBeenCalled()
        props.is_active = true
        await flush()
        expect(fetch).toHaveBeenCalledTimes(1)
        expect(fetch.mock.calls[0][0].map(k => k.id).sort()).toEqual(['k1', 'k2'])
        app.unmount()
    })

    it('月表示では期間を持たない記録の本文を取得しない（件数バッジしか出さない）', async () => {
        const kyous = [
            make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0)),
            make_kyou('t1', 'timeis_start', new Date(2026, 10, 15, 9, 0, 0)),
        ]
        const { app, api, props, fetch } = mount({ kyous, is_active: false })
        api.view_type.value = 'month'
        props.is_active = true
        await flush()
        expect(fetch).toHaveBeenCalledTimes(1)
        expect(fetch.mock.calls[0][0].map(k => k.id)).toEqual(['t1'])
        expect(api.badges_of('2026-11-15')).toMatchObject([{ kind_key: 'kmemo', count: 1 }])
        app.unmount()
    })

    it('スマホ幅では日表示から始める', () => {
        const { app, api } = mount({ kyous: [], is_active: false, width: 375 })
        expect(api.view_type.value).toBe('day')
        app.unmount()
    })

    it('予定をクリックすると列をその記録まで送るだけで、詳細ダイアログは開かない', async () => {
        const kyous = [make_kyou('t1', 'timeis_start', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, api, emitted } = mount({ kyous, is_active: true })
        await flush()
        api.onClickEvent(api.events.value[0])
        expect(emitted).toEqual([{ event: 'requested_scroll_to_kyou', args: [kyous[0]] }])
        app.unmount()
    })

    it('予定をダブルクリックすると既存の Kyou 詳細ダイアログを開く', async () => {
        const kyous = [make_kyou('t1', 'timeis_start', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, api, emitted } = mount({ kyous, is_active: true })
        await flush()
        api.onDblClickEvent(api.events.value[0])
        expect(emitted).toEqual([{ event: 'requested_open_rykv_dialog', args: ['kyou', kyous[0]] }])
        app.unmount()
    })

    it('点の記録のチップも、クリックは送るだけ・ダブルクリックで詳細を開く', async () => {
        const kyous = [make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, api, emitted } = mount({ kyous, is_active: true })
        await flush()
        const item = api.point_slots_of('2026-11-15')[0].items[0]
        api.onClickPointItem(item)
        expect(emitted).toEqual([{ event: 'requested_scroll_to_kyou', args: [kyous[0]] }])
        emitted.length = 0
        api.onDblClickPointItem(item)
        expect(emitted).toEqual([{ event: 'requested_open_rykv_dialog', args: ['kyou', kyous[0]] }])
        app.unmount()
    })

    it('まとめたチップのメニューはダブルクリックで詳細を開くときに閉じる（クリックでは閉じない）', async () => {
        const kyous = [
            make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0)),
            make_kyou('k2', 'kmemo', new Date(2026, 10, 15, 9, 10, 0)),
        ]
        const { app, api } = mount({ kyous, is_active: true })
        await flush()
        const slot = api.point_slots_of('2026-11-15')[0]
        expect(slot.items).toHaveLength(2)
        api.onUpdatePointMenu(slot.key, true)
        api.onClickPointItem(slot.items[1])
        expect(api.opened_point_menu_key.value, 'クリックでは閉じない').toBe(slot.key)
        api.onDblClickPointItem(slot.items[1])
        expect(api.opened_point_menu_key.value, 'ダブルクリックで詳細を開くときは閉じる').toBeNull()
        app.unmount()
    })

    it('取得のエラーは received_errors で上げ、エラーの分はキャッシュしない（次の機会に取得し直す）', async () => {
        const kyous = [make_kyou('k1', 'kmemo', new Date(2026, 10, 15, 9, 0, 0))]
        const { app, api, props, fetch, emitted } = mount({ kyous, is_active: false })
        const error = { error_code: 'ERR_TEST' } as unknown as GkillError
        fetch.mockImplementationOnce(async () => ({ dtos: [], errors: [error] }))
        props.is_active = true
        await flush()
        expect(emitted).toEqual([{ event: 'received_errors', args: [[error]] }])
        api.next()
        await flush()
        api.prev()
        await flush()
        expect(fetch).toHaveBeenCalledTimes(2)
        app.unmount()
    })
})
