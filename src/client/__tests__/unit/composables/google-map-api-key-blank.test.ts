/**
 * Google Maps の API キーが無いときの案内（gps-log-map.vue・map-query.vue）。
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

const slot_stub = { template: '<div><slot /></div>' }
const stubs = { 'v-sheet': slot_stub, 'v-row': slot_stub, 'v-col': slot_stub }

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

    test('キーが無いときは、設定する場所を案内する', () => {
        expect(mount_view('').find(notice).exists()).toBe(true)
    })

    test('キーがあれば出さない', () => {
        expect(mount_view('dummy-key').find(notice).exists()).toBe(false)
    })

    test('共有ページと出力 HTML では出さない', () => {
        expect(mount_view('', { for_share_kyou: true }).find(notice).exists()).toBe(false)
        expect(mount_view('', { for_export_kyou: true }).find(notice).exists()).toBe(false)
    })
})
