import moment from 'moment'
import { computed, nextTick, onScopeDispose, ref, shallowRef, watch, type Ref } from 'vue'
import type { GoogleMap } from 'vue3-google-map'
import type { GPSLogMapEmits } from '@/pages/views/gps-log-map-emits'
import type { GPSLogMapProps } from '@/pages/views/gps-log-map-props'
import { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import type { GPSLog } from '@/classes/datas/gps-log'
import type { GPSLogRange } from '@/classes/datas/gps-log-range'
import { build_gps_log_condition, nearest_gps_log, split_by_ranges } from '@/classes/gps-log-condition'
import { create_route_overlay, ROUTE_COLOR, ROUTE_WEIGHT } from '@/classes/google-map-route-overlay'
import { get_google_map_language, get_google_map_region } from '@/classes/google-map-locale'
import { create_heatmap_overlay, heatmap_legend_gradient, type HeatmapOverlay } from '@/classes/google-map-heatmap-overlay'
import type { GPSLogMapMode } from '@/classes/gps-heatmap'
import { useGPSHeatmap } from '@/classes/use-gps-heatmap'
import { is_abort_error } from '@/classes/abort-error'
import { is_google_map_load_failed } from '@/classes/google-map-load-failure'
import { i18n } from '@/i18n'

// 経路の線に使う点の上限。何年分もの点をそのまま受け取ると、応答も線の描画も重すぎて画面が止まる。
// ふつうの1日分は届かない数なので、日を選んだときの線は減らない（ADR-0433）
export const GPS_ROUTE_MAX_POINTS = 50000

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
    // 数万点になりうるので、要素までは reactive にしない（配列ごと差し替える）
    const gps_logs: Ref<Array<GPSLog>> = shallowRef([])
    // 続けて条件に合った時刻の範囲。null なら、条件で絞っていない
    const matched_ranges: Ref<Array<GPSLogRange> | null> = shallowRef(null)
    const slider_model = ref(0) // スライダーの値のモデル
    const marker_options: Ref<{ position: { lat: number, lng: number }, timestamp: number } | null> = ref(null)
    const google_map_api_key: Ref<string> = ref(props.gkill_api.get_google_map_api_key())
    const is_show_date_picker = ref(false)
    // 出力 HTML で閲覧者がキーを入れるときだけ使う（地図の下の ⚠ から開く）
    const is_show_api_key_menu = ref(false)
    const api_key_input: Ref<string> = ref('')
    const is_loading_route = ref(false)
    // 新しい取得を始めたら前の通信を中断する。遅れて届いた古い結果は、これが違うので捨てられる
    let route_abort_controller: AbortController | null = null

    // 「経路」「訪問」で位置情報を絞る条件
    const gps_log_condition = computed(() => build_gps_log_condition(
        props.find_query,
        props.is_day_picked && props.start_time && props.end_time ? { start: props.start_time, end: props.end_time } : null,
        props.application_config?.for_export_kyou === true,
        props.searched_count,
    ))

    // 訪問・記録のヒートマップ。経路のときは取得も集計もしない
    const heatmap = useGPSHeatmap({
        get_gkill_api: () => props.gkill_api,
        get_mode: () => props.map_mode,
        is_map_ready: () => gmap.value?.ready === true,
        get_kyous: () => props.kyous,
        get_start_time: () => props.start_time,
        get_end_time: () => props.end_time,
        is_day_picked: () => props.is_day_picked,
        get_condition: () => gps_log_condition.value,
        on_received_errors: (errors) => emits('received_errors', errors),
    })
    let heatmap_overlay: HeatmapOverlay | null = null
    let route_overlay: { remove(): void } | null = null

    // ── Computed ──
    const is_route_mode = computed(() => props.map_mode === 'route')
    // 経路の線。条件で除いた所では線を切るので、範囲ごとに分かれる（別の日の昼どうしを直線で結ばない）
    const route_lines = computed(() => split_by_ranges(gps_logs.value, matched_ranges.value)
        .map(group => group.map(gps_log => ({ lat: gps_log.latitude.valueOf(), lng: gps_log.longitude.valueOf() }))))
    // 1本で済むときの線。何本にも分かれるときと、1点だけのときは route_overlay で描く
    const polyline_options = computed(() => ({
        path: route_lines.value.length === 1 ? route_lines.value[0] : [],
        geodesic: true,
        strokeColor: ROUTE_COLOR,
        strokeOpacity: 1.0,
        strokeWeight: ROUTE_WEIGHT,
        timestamp: moment().unix(),
    }))
    // キーが無いときの案内。設定を開けない共有ページと出力 HTML の閲覧者には出さない。
    // 地図を読み込めなかったときは、その案内だけにする
    const is_show_api_key_blank_icon = computed(() => google_map_api_key.value === ''
        && !props.application_config.for_share_kyou && !props.application_config.for_export_kyou
        && (!is_google_map_load_failed.value || gmap.value?.ready === true))
    // 日付とつまみに使う期間。指定の無い側は、取得した位置情報の端で決める
    const route_period = computed<{ start: Date, end: Date } | null>(() => {
        const first = gps_logs.value[0]?.related_time ?? null
        const last = gps_logs.value[gps_logs.value.length - 1]?.related_time ?? null
        if (!props.start_time && !props.end_time) {
            return first && last ? { start: first, end: last } : null
        }
        const end = props.end_time ?? moment().endOf('day').toDate()
        return { start: props.start_time ?? first ?? end, end: end }
    })
    // つまみの範囲（秒）。期間の秒数から直接求める。
    // 以前は開始日から1日ずつ進めて終了日と文字列一致するまで回していたが、
    // 「行き過ぎたら止まる」ガードが無いため次の3つで無限ループになりタブが固まった。
    //   - 終了日が開始日より前 … 終了日に到達しない
    //   - 日付がパース不能 … format() が "Invalid date" を返し永久に一致しない
    //   - 継続条件の !end_date_str.value … 成立したら永久に回る（意図と真逆）
    // 日数差から (日数差 + 1) * 86400 - 1 としていたころは、
    // 09:00〜18:00 のような指定でもスライダーが1日ぶんを刻み、右半分が無効域になって
    // 「動かしても最後の点から動かない」という、エラーの出ない不具合になっていた。
    const time_slider_max = computed(() => {
        const start = moment(route_period.value?.start ?? NaN)
        const end = moment(route_period.value?.end ?? NaN)
        if (!start.isValid() || !end.isValid() || end.isBefore(start)) {
            // 期間が取れないときは1日ぶんにしておく
            return 86400 - 1
        }
        return Math.max(0, Math.floor(end.diff(start, 'seconds', true)))
    })
    const map_mode_model = computed<GPSLogMapMode>({
        get: () => props.map_mode,
        set: (mode: GPSLogMapMode) => emits('requested_change_map_mode', mode),
    })
    const map_mode_items = computed<Array<{ title: string, value: GPSLogMapMode }>>(() => [
        { title: i18n.global.t('GPS_LOG_MAP_MODE_ROUTE_TITLE'), value: 'route' },
        { title: i18n.global.t('GPS_LOG_MAP_MODE_VISIT_TITLE'), value: 'visit' },
        { title: i18n.global.t('GPS_LOG_MAP_MODE_RECORD_TITLE'), value: 'record' },
    ])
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
    // 日を選んでいる間は、選んだ日を出す（集計の期間は今日までなので、未来の日では空になる）
    const shown_period = computed(() => is_route_mode.value || props.is_day_picked ? route_period.value : heatmap.period.value)
    const period_heading = computed(() => {
        if (!shown_period.value) {
            return ''
        }
        const start = moment(shown_period.value.start).format("YYYY-MM-DD")
        const end = moment(shown_period.value.end).format("YYYY-MM-DD")
        return start === end ? start : `${start} ～ ${end}`
    })
    const date_time_str = computed(() => {
        const period = route_period.value
        if (!period) {
            return ''
        }
        // 年をまたぐ期間では、月日だけだといつの位置か分からない
        const is_same_year = period.start.getFullYear() === period.end.getFullYear()
        return moment(period.start).add(slider_model.value, 'seconds').format(is_same_year ? "MM-DD HH:mm:ss" : "YYYY-MM-DD HH:mm:ss")
    })
    // 日付表示をクリックして開く日付ピッカー。映す日は親の props なので、選んだ日を親へ返すだけ
    // （rykv は地図だけを切り替えて検索条件・一覧は動かさない。ダッシュボードは表示日ごと移る）
    const date_picker_model = computed<Date>({
        get: () => props.start_time ?? (shown_period.value ? new Date(shown_period.value.end) : new Date()),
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
        if (!is_route) {
            cancel_route()
        } else if (gmap.value?.ready) {
            await update_route()
        }
    })

    // 地図の作り直し（テーマ・API キーの切り替え）でも描き直す
    watch([heatmap.result, () => gmap.value?.ready, () => gmap.value?.map], () => redraw_heatmap())
    watch([route_lines, is_route_mode, () => gmap.value?.ready, () => gmap.value?.map], () => redraw_route_overlay())
    onScopeDispose(() => {
        cancel_route()
        remove_heatmap_overlay()
        remove_route_overlay()
    })

    watch(() => props.marker_time, () => {
        // start_time更新待ち
        nextTick(() => sync_slider_to_marker_time())
    })

    // 期間そのもの（時刻込み）で取り直す。日付文字列を監視していたころは、
    // 同じ日の中で開始・終了の時刻だけ動かしても再取得が走らなかった。
    // 期間が同じまま、時間帯や状況だけを変えて検索したときも取り直す
    watch([
        () => props.start_time?.getTime(), () => props.end_time?.getTime(), () => props.is_day_picked,
        () => gps_log_condition.value.key,
    ], async (_period, [previous_start, previous_end, was_day_picked]) => {
        if (!props.start_time && !props.end_time) {
            // 全期間に戻った。1日の中の秒数のままだと、つまみが期間の先頭近くの半端な位置に残る
            slider_model.value = 0
        } else if ((previous_start === undefined && previous_end === undefined) || was_day_picked !== props.is_day_picked) {
            // 全期間や検索の期間から日を選んだか、選んだ日から検索の期間へ戻した。
            // 前と同じ記録を押したときは marker_time が変わらないので、ここで合わせる。
            // 検索で期間が決まっただけのときは marker_time が期間の外なので、先頭にする
            sync_slider_to_marker_time()
            if (slider_model.value > time_slider_max.value) {
                slider_model.value = 0
            }
        }
        if (!is_route_mode.value) {
            return
        }
        await update_route()
    })

    watch(() => slider_model.value, () => update_marker_by_time())

    // pathが更新されたとき中央寄せする
    watch(() => gps_logs.value, () => centering())

    // ── Internal helpers ──
    function sync_slider_to_marker_time(): void {
        // 全期間のときは、マーカーの時刻（最後に押した記録や「今」）に合わせない
        if (!props.start_time) {
            return
        }
        slider_model.value = Math.max(0, Math.round(moment(props.marker_time).diff(moment(props.start_time), 'seconds', true)))
    }

    function cancel_route(): void {
        route_abort_controller?.abort()
        route_abort_controller = null
        is_loading_route.value = false
    }

    async function update_route(): Promise<void> {
        cancel_route()
        const controller = new AbortController()
        route_abort_controller = controller
        is_loading_route.value = true
        try {
            await update_gps_log_lines(controller)
        } catch (err: unknown) {
            if (!is_abort_error(err)) {
                clear_route()
                throw err
            }
        } finally {
            if (route_abort_controller === controller) {
                route_abort_controller = null
                is_loading_route.value = false
            }
        }
        update_marker_by_time()
    }

    /** 取れなかったときに、前の条件の線を今の条件のものとして残さない */
    function clear_route(): void {
        gps_logs.value = []
        matched_ranges.value = null
    }

    function remove_route_overlay(): void {
        route_overlay?.remove()
        route_overlay = null
    }

    function redraw_route_overlay(): void {
        remove_route_overlay()
        const map = gmap.value?.map
        const api = gmap.value?.api
        const lines = route_lines.value
        if (!is_route_mode.value || !gmap.value?.ready || !map || !api
            || lines.length === 0 || lines.length === 1 && lines[0].length > 1) {
            return
        }
        route_overlay = create_route_overlay(api, map, lines)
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

    async function update_gps_log_lines(controller: AbortController): Promise<void> {
        const req = new GetGPSLogRequest()
        req.abort_controller = controller
        req.max_points = GPS_ROUTE_MAX_POINTS
        req.is_all_period = !props.start_time && !props.end_time
        // props の時刻をそのまま渡す。/api/get_gps_log は秒単位の時刻範囲で絞り込む
        // （リクエストの欄名は StartDate / EndDate だが、日単位ではない）。
        // かつてここで日付文字列へ丸めていたため、同じ日の中で時刻だけ動かしても
        // 1日ぶんの GPS が返り、記録一覧は時刻で絞られているのに地図だけ丸一日になっていた。
        req.start_date = props.start_time ?? new Date(0)
        req.end_date = props.end_time ?? moment().endOf('day').toDate()
        req.find_query = gps_log_condition.value.find_query
        req.ignores_calendar = gps_log_condition.value.ignores_calendar
        const res = await props.gkill_api.get_gps_log(req)
        // 待っている間にヒートマップや別の期間へ切り替わっていたら、線も地図の範囲も触らない
        if (route_abort_controller !== controller) {
            return
        }
        // エラーチェック
        if (res.errors && res.errors.length !== 0) {
            clear_route()
            emits('received_errors', res.errors)
            return
        }
        res.gps_logs.sort((gps_log1, gps_log2): number => gps_log1.related_time.getTime() - gps_log2.related_time.getTime())
        matched_ranges.value = res.matched_ranges ?? null
        gps_logs.value = res.gps_logs
    }

    // timeに最も関連している地点にマーカーを立てる
    function update_marker_by_time() {
        marker_options.value = null
        const datetime = (route_period.value?.start.getTime() ?? 0) + slider_model.value * 1000
        const target_gps_log = nearest_gps_log(gps_logs.value, matched_ranges.value, datetime)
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
        is_loading_route,
        route_lines,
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
        period_heading,
        date_time_str,
        date_picker_model,
        is_show_api_key_blank_icon,
        is_route_mode,
        map_mode_model,
        map_mode_items,
        heatmap_legend_style,
        heatmap_status_message,

        // Methods
        apply_google_map_api_key,
        centering,
    }
}
