import moment from 'moment'
import { computed, nextTick, onScopeDispose, ref, watch, type Ref } from 'vue'
import type { GoogleMap } from 'vue3-google-map'
import type { GPSLogMapEmits } from '@/pages/views/gps-log-map-emits'
import type { GPSLogMapProps } from '@/pages/views/gps-log-map-props'
import { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import type { GPSLog } from '@/classes/datas/gps-log'
import { get_google_map_language, get_google_map_region } from '@/classes/google-map-locale'
import { create_heatmap_overlay, heatmap_legend_gradient, type HeatmapOverlay } from '@/classes/google-map-heatmap-overlay'
import type { GPSLogMapMode } from '@/classes/gps-heatmap'
import { useGPSHeatmap } from '@/classes/use-gps-heatmap'
import { is_google_map_load_failed } from '@/classes/google-map-load-failure'
import { i18n } from '@/i18n'

export function useGpsLogMap(options: {
    props: GPSLogMapProps,
    emits: GPSLogMapEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const gmap = ref<InstanceType<typeof GoogleMap> | null>(null)

    // ── State refs ──
    const center = ref({ lat: 35.6586295, lng: 139.7449018, timestamp: moment().unix() }) // mapの中心点（東京タワー。shape-ok（公開の地点））
    const zoom = ref(11) // mapのズーム
    const time_slider_max = ref(86399)
    const gps_logs: Ref<Array<GPSLog>> = ref([])
    const polyline_options = ref({
        path: new Array<{ lat: number, lng: number }>(),
        geodesic: true,
        strokeColor: "#ff4d4d",
        strokeOpacity: 1.0,
        strokeWeight: 4,
        timestamp: moment().unix(),
    }) // mapに表示するmarkerのposition
    const slider_model = ref(0) // スライダーの値のモデル
    const marker_options: Ref<{ position: { lat: number, lng: number }, timestamp: number } | null> = ref(null)
    const google_map_api_key: Ref<string> = ref(props.gkill_api.get_google_map_api_key())
    const is_show_date_picker = ref(false)
    // 出力 HTML で閲覧者がキーを入れるときだけ使う（地図の下の ⚠ から開く）
    const is_show_api_key_menu = ref(false)
    const api_key_input: Ref<string> = ref('')

    // 訪問・記録のヒートマップ。経路のときは取得も集計もしない
    const heatmap = useGPSHeatmap({
        get_gkill_api: () => props.gkill_api,
        get_mode: () => props.map_mode,
        is_map_ready: () => gmap.value?.ready === true,
        get_kyous: () => props.kyous,
        get_start_time: () => props.heatmap_start_time,
        get_end_time: () => props.heatmap_end_time,
        on_received_errors: (errors) => emits('received_errors', errors),
    })
    let heatmap_overlay: HeatmapOverlay | null = null

    // ── Computed ──
    const is_route_mode = computed(() => props.map_mode === 'route')
    const map_mode_model = computed<GPSLogMapMode>({
        get: () => props.map_mode,
        set: (mode: GPSLogMapMode) => emits('requested_change_map_mode', mode),
    })
    const map_mode_items = computed<Array<{ title: string, value: GPSLogMapMode }>>(() => [
        { title: i18n.global.t('GPS_LOG_MAP_MODE_ROUTE_TITLE'), value: 'route' },
        { title: i18n.global.t('GPS_LOG_MAP_MODE_VISIT_TITLE'), value: 'visit' },
        { title: i18n.global.t('GPS_LOG_MAP_MODE_RECORD_TITLE'), value: 'record' },
    ])
    const heatmap_period_str = computed(() => {
        const period = heatmap.period.value
        if (!period) {
            return ''
        }
        const start = moment(period.start).format("YYYY-MM-DD")
        const end = moment(period.end).format("YYYY-MM-DD")
        return start === end ? start : `${start} ～ ${end}`
    })
    const heatmap_legend_style = computed(() => ({
        background: heatmap_legend_gradient(props.application_config.use_dark_theme),
    }))
    // 凡例の下に出す1行。集計中・失敗・0件・位置の分からない記録の件数
    const heatmap_status_message = computed(() => {
        if (heatmap.is_failed.value) {
            return i18n.global.t('FAILED_GET_GPS_LOG_MESSAGE')
        }
        if (heatmap.is_calculating.value) {
            return i18n.global.t('GPS_HEATMAP_CALCULATING_MESSAGE', {
                done: heatmap.progress_done.value, total: heatmap.progress_total.value,
            })
        }
        const result = heatmap.result.value
        if (!result) {
            return ''
        }
        const messages = new Array<string>()
        if (result.cells.length === 0) {
            messages.push(i18n.global.t('GPS_HEATMAP_NO_DATA_MESSAGE'))
        }
        if (result.missing_count !== 0) {
            messages.push(i18n.global.t('GPS_HEATMAP_MISSING_POSITION_MESSAGE', { count: result.missing_count }))
        }
        return messages.join(' ')
    })
    // 日付文字列は「表示」専用（日付ボタンと日付ピッカー）。
    // GPS の取得・スライダーの刻み・マーカーの位置は props の時刻をそのまま使う。
    // ここへ依存させると、同じ日の中で時刻だけ動かしたときに何も起きない
    // キーが無いときの案内。設定を開けない共有ページと出力 HTML の閲覧者には出さない。
    // 地図を読み込めなかったときは、その案内だけにする
    const is_show_api_key_blank_icon = computed(() => google_map_api_key.value === ''
        && !props.application_config.for_share_kyou && !props.application_config.for_export_kyou
        && (!is_google_map_load_failed.value || gmap.value?.ready === true))
    const start_date_str = computed(() => moment(props.start_time).format("YYYY-MM-DD"))
    const end_date_str = computed(() => moment(props.end_time).format("YYYY-MM-DD"))
    const date_time_str = computed(() => {
        return moment(props.start_time).add(slider_model.value, 'seconds').format("MM-DD HH:mm:ss")
    })
    // 日付表示をクリックして開く日付ピッカー。映す日は親の props なので、選んだ日を親へ返すだけ
    // （rykv は地図だけを切り替えて検索条件・一覧は動かさない。ダッシュボードは表示日ごと移る）
    const date_picker_model = computed<Date>({
        get: () => props.start_time,
        set: (picked: Date) => {
            is_show_date_picker.value = false
            emits('requested_change_map_date', moment(picked).startOf('day').toDate())
        },
    })

    // ── Watchers ──
    watch(() => gmap.value?.ready, async () => {
        if (gmap.value && gmap.value.ready && is_route_mode.value) {
            await update_route()
        }
    })

    // ヒートマップの間は経路を取らずに待っているので、経路へ戻ったときに今の日付で取り直す
    watch(is_route_mode, async (is_route) => {
        if (is_route && gmap.value?.ready) {
            await update_route()
        }
    })

    // 地図の作り直し（テーマ・API キーの切り替え）でも描き直す
    watch([heatmap.result, () => gmap.value?.ready, () => gmap.value?.map], () => redraw_heatmap())
    onScopeDispose(() => remove_heatmap_overlay())

    watch(() => props.marker_time, () => {
        // start_time更新待ち
        nextTick(() => {
            slider_model.value = Math.max(0, Math.round(moment(props.marker_time).diff(moment(props.start_time), 'seconds', true)))
        })
    })

    // 期間そのもの（時刻込み）で取り直す。日付文字列を監視していたころは、
    // 同じ日の中で開始・終了の時刻だけ動かしても再取得が走らなかった
    watch(() => [props.start_time?.getTime(), props.end_time?.getTime()], async () => {
        update_time_slider_max_value()
        if (!is_route_mode.value) {
            return
        }
        await update_gps_log_lines()
        update_marker_by_time()
    })

    watch(() => slider_model.value, () => update_marker_by_time())

    // pathが更新されたとき中央寄せする
    watch(() => gps_logs.value, () => centering())

    // ── Initialization ──
    update_time_slider_max_value()

    // ── Internal helpers ──
    async function update_route(): Promise<void> {
        update_time_slider_max_value()
        await update_gps_log_lines()
        update_marker_by_time()
    }

    function remove_heatmap_overlay(): void {
        heatmap_overlay?.remove()
        heatmap_overlay = null
    }

    function redraw_heatmap(): void {
        remove_heatmap_overlay()
        const result = heatmap.result.value
        const map = gmap.value?.map
        const api = gmap.value?.api
        if (!result || result.cells.length === 0 || !gmap.value?.ready || !map || !api) {
            return
        }
        heatmap_overlay = create_heatmap_overlay(api, map, result.cells, props.application_config.use_dark_theme)
        void fit_map_to(result.cells.map(cell => ({ latitude: cell.lat, longitude: cell.lng })))
    }

    // datetimeが更新されたとき、sliderの値を更新し、マーカーの位置を更新する。
    function update_time_slider_max_value(): void {
        // 以前はここで開始日から1日ずつ進めて終了日と文字列一致するまで回していたが、
        // 「行き過ぎたら止まる」ガードが無いため次の3つで無限ループになりタブが固まった。
        //   - 終了日が開始日より前 … 終了日に到達しない
        //   - 日付がパース不能 … format() が "Invalid date" を返し永久に一致しない
        //   - 継続条件の !end_date_str.value … 成立したら永久に回る（意図と真逆）
        // 期間の秒数から直接求める。日数差から (日数差 + 1) * 86400 - 1 としていたころは、
        // 09:00〜18:00 のような指定でもスライダーが1日ぶんを刻み、右半分が無効域になって
        // 「動かしても最後の点から動かない」という、エラーの出ない不具合になっていた。
        const start = moment(props.start_time)
        const end = moment(props.end_time)
        if (!start.isValid() || !end.isValid() || end.isBefore(start)) {
            // 期間が取れないときは1日ぶんにしておく
            time_slider_max.value = 86400 - 1
            return
        }
        time_slider_max.value = Math.max(0, Math.floor(end.diff(start, 'seconds', true)))
    }

    async function update_gps_log_lines(): Promise<void> {
        const req = new GetGPSLogRequest()
        // props の時刻をそのまま渡す。/api/get_gps_log は秒単位の時刻範囲で絞り込む
        // （リクエストの欄名は StartDate / EndDate だが、日単位ではない）。
        // かつてここで日付文字列へ丸めていたため、同じ日の中で時刻だけ動かしても
        // 1日ぶんの GPS が返り、記録一覧は時刻で絞られているのに地図だけ丸一日になっていた。
        req.start_date = props.start_time
        req.end_date = props.end_time
        const res = await props.gkill_api.get_gps_log(req)
        // 待っている間にヒートマップへ切り替わっていたら、線も地図の範囲も触らない
        if (!is_route_mode.value) {
            return
        }
        // エラーチェック
        if (res.errors && res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        res.gps_logs.sort((gps_log1, gps_log2): number => moment(gps_log1.related_time).unix() - moment(gps_log2.related_time).unix())

        const lines: Array<{ lat: number, lng: number }> = []
        for (let i = 0; i < res.gps_logs.length; i++) {
            const gps_log = res.gps_logs[i]

            const line = {
                lat: gps_log.latitude.valueOf(),
                lng: gps_log.longitude.valueOf(),
            }
            lines.push(line)
        }

        gps_logs.value = res.gps_logs
        polyline_options.value = {
            path: lines,
            geodesic: true,
            strokeColor: "#ff4d4d",
            strokeOpacity: 1.0,
            strokeWeight: 4,
            timestamp: moment().unix(),
        }
    }

    // timeに最も関連している地点にマーカーを立てる
    function update_marker_by_time() {
        marker_options.value = null
        const datetime = moment(props.start_time).add(slider_model.value, 'seconds').toDate().getTime()

        let target_gps_log: GPSLog | null = null
        for (let i = 0; i < gps_logs.value.length; i++) {
            const gps_log = gps_logs.value[i]
            if (datetime < gps_log.related_time.getTime()) {
                target_gps_log = gps_log
                break
            }
        }
        if (!target_gps_log && gps_logs.value.length !== 0) {
            target_gps_log = gps_logs.value[gps_logs.value.length - 1]
        }
        if (!target_gps_log) {
            return
        }
        marker_options.value = { position: { lat: target_gps_log.latitude.valueOf(), lng: target_gps_log.longitude.valueOf() }, timestamp: moment().unix() }
    }

    /**
     * 閲覧者が入れた Google Maps の API キーを当てる。
     *
     * 出力 HTML だけの経路。持ち先は GkillAPIForExportedKyou のメモリ（保存しない）で、
     * ここを変えると GoogleMap の :key が変わって地図が作り直される
     * （apiKey は作り直さないと反映されない）。
     */
    function apply_google_map_api_key(): void {
        const key = api_key_input.value.trim()
        if (key === '') {
            return
        }
        props.gkill_api.set_google_map_api_key(key)
        google_map_api_key.value = key
        is_show_api_key_menu.value = false
    }

    async function centering(): Promise<void> {
        if (!is_route_mode.value) {
            return
        }
        await fit_map_to(gps_logs.value)
    }

    async function fit_map_to(points: ReadonlyArray<{ latitude: number, longitude: number }>): Promise<void> {
        if (points.length === 0) {
            return
        }
        let min_lat = 90
        let max_lat = -90
        let min_lng = 180
        let max_lng = -180
        points.forEach(gps_log => {
            if (max_lat < gps_log.latitude.valueOf()) max_lat = gps_log.latitude.valueOf()
            if (min_lat > gps_log.latitude.valueOf()) min_lat = gps_log.latitude.valueOf()
            if (max_lng < gps_log.longitude.valueOf()) max_lng = gps_log.longitude.valueOf()
            if (min_lng > gps_log.longitude.valueOf()) min_lng = gps_log.longitude.valueOf()
        })

        const bounds = {
            north: max_lat,
            south: min_lat,
            east: max_lng,
            west: min_lng,
        }

        gmap.value?.map?.fitBounds(bounds)
        const msec = 100
        center.value = { lat: (min_lat + max_lat) / 2, lng: (min_lng + max_lng) / 2, timestamp: moment().unix() }
        await new Promise(resolve => setTimeout(resolve, msec))
        gmap.value?.map?.fitBounds(bounds)
    }

    // ── Return ──
    // 地図のローダへ渡す表示言語と地域。**2つの地図（map-query / gps-log-map）で同じ値を渡すこと**
    // （ローダは最初の1回だけを採る）。渡さないと URL へ undefined が乗る（google-map-locale.ts）
    const google_map_language = get_google_map_language()
    const google_map_region = get_google_map_region()

    return {
        // Template refs
        gmap,

        // State
        center,
        google_map_language,
        google_map_region,
        zoom,
        time_slider_max,
        polyline_options,
        slider_model,
        marker_options,
        is_calculating_heatmap: heatmap.is_calculating,
        heatmap_result: heatmap.result,
        google_map_api_key,
        is_show_date_picker,
        is_show_api_key_menu,
        api_key_input,

        // Computed
        start_date_str,
        end_date_str,
        date_time_str,
        date_picker_model,
        is_show_api_key_blank_icon,
        is_route_mode,
        map_mode_model,
        map_mode_items,
        heatmap_period_str,
        heatmap_legend_style,
        heatmap_status_message,

        // Methods
        apply_google_map_api_key,
        centering,
    }
}
