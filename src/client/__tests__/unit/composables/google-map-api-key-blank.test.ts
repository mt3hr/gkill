/**
 * Google Maps の API キーが無いときの案内（gps-log-map.vue・map-query.vue）。
 * 地図の上に文章を出すと地図が狭くなるので、警告のアイコンだけを出し、文章はツールチップで見せる。
 * 設定を開けない共有ページと出力 HTML の閲覧者には出さない。
 */
import { describe, expect, test, vi } from 'vitest'
import { shallowMount } from '@vue/test-utils'

vi.mock('vue3-google-map', () => {
    const stub = { template: '<div />' }
    return { GoogleMap: stub, Marker: stub, Polyline: stub, Circle: stub }
})

import '@/classes/api/gkill-api'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import GPSLogMap from '@/pages/views/gps-log-map.vue'
import MapQuery from '@/pages/views/map-query.vue'
import GoogleMapApiKeyBlankIcon from '@/pages/views/google-map-api-key-blank-icon.vue'
import { i18n } from '@/i18n'

const slot_stub = { template: '<div><slot /></div>' }
const stubs = { 'v-sheet': slot_stub, 'v-row': slot_stub, 'v-col': slot_stub, GoogleMapApiKeyBlankIcon: false }
const message = i18n.global.t('GOOGLE_MAP_API_KEY_IS_BLANK_MESSAGE')

function make_common_props(api_key: string, view_kind: Record<string, boolean>) {
    return {
        gkill_api: {
            get_google_map_api_key: () => api_key,
            get_gps_log: vi.fn().mockResolvedValue({ errors: [], gps_logs: [] }),
        },
        application_config: { google_map_api_key: api_key, for_share_kyou: false, for_export_kyou: false, ...view_kind },
    }
}

function mount_gps_log_map(api_key: string, view_kind: Record<string, boolean> = {}) {
    const time = new Date(2026, 7, 3, 0, 0, 0)
    return shallowMount(GPSLogMap, {
        props: {
            ...make_common_props(api_key, view_kind), start_time: time, end_time: time, marker_time: time,
            app_content_height: 600, app_content_width: 400, map_mode: 'route', heatmap_start_time: null, heatmap_end_time: null, kyous: [],
        } as never,
        global: { stubs },
    })
}

function mount_map_query(api_key: string, view_kind: Record<string, boolean> = {}) {
    const query = new FindKyouQuery()
    query.map_latitude = 35
    query.map_longitude = 139
    query.map_radius = 500
    return shallowMount(MapQuery, {
        props: { ...make_common_props(api_key, view_kind), find_kyou_query: query, inited: true } as never,
        global: { stubs },
    })
}

describe.each([
    { name: '地図の表示', mount_view: mount_gps_log_map },
    { name: '場所の検索条件', mount_view: mount_map_query },
])('$name', ({ mount_view }) => {
    const notice = '.google_map_api_key_is_blank'

    test('キーが無いときは、案内のアイコンを1つだけ出す。文章は画面にそのまま出さない', () => {
        const view = mount_view('')
        expect(view.findAll(notice)).toHaveLength(1)
        expect(view.text()).not.toContain(message)
    })

    test('キーがあれば出さない', () => {
        expect(mount_view('dummy-key').find(notice).exists()).toBe(false)
    })

    test('共有ページと出力 HTML では出さない', () => {
        expect(mount_view('', { for_share_kyou: true }).find(notice).exists()).toBe(false)
        expect(mount_view('', { for_export_kyou: true }).find(notice).exists()).toBe(false)
    })
})

describe('案内のアイコン', () => {
    const tooltip_stub = { name: 'TooltipStub', props: ['modelValue', 'text'], template: '<span />' }
    const mount_icon = () => shallowMount(GoogleMapApiKeyBlankIcon, {
        global: { stubs: { 'v-btn': slot_stub, 'v-icon': true, 'v-tooltip': tooltip_stub } },
    })

    test('ツールチップと読み上げの名前に、設定する場所の案内が入っている', () => {
        const icon = mount_icon()
        expect(message).not.toBe('')
        expect(icon.find('.google_map_api_key_is_blank').attributes('aria-label')).toBe(message)
        expect(icon.findComponent(tooltip_stub).props('text')).toBe(message)
    })

    test('押すと開き、もう一度押しても閉じない（マウスを乗せて開いた後に押しても読める）', async () => {
        const icon = mount_icon()
        const button = icon.find('.google_map_api_key_is_blank')
        expect(icon.findComponent(tooltip_stub).props('modelValue')).toBe(false)
        await button.trigger('click')
        expect(icon.findComponent(tooltip_stub).props('modelValue')).toBe(true)
        await button.trigger('click')
        expect(icon.findComponent(tooltip_stub).props('modelValue')).toBe(true)
    })
})
