import moment from 'moment'
import { computed, nextTick, ref, watch, type Ref } from 'vue'
import type { GoogleMap } from 'vue3-google-map'
import type { GPSLogMapEmits } from '@/pages/views/gps-log-map-emits'
import type { GPSLogMapProps } from '@/pages/views/gps-log-map-props'
import { GetGPSLogRequest } from '@/classes/api/req_res/get-gps-log-request'
import type { GPSLog } from '@/classes/datas/gps-log'
import { get_google_map_language, get_google_map_region } from '@/classes/google-map-locale'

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

    // ── Computed ──
    // 日付文字列は「表示」専用（日付ボタンと日付ピッカー）。
    // GPS の取得・スライダーの刻み・マーカーの位置は props の時刻をそのまま使う。
    // ここへ依存させると、同じ日の中で時刻だけ動かしたときに何も起きない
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
        if (gmap.value && gmap.value.ready) {
            update_time_slider_max_value()
            await update_gps_log_lines()
            update_marker_by_time()
        }
    })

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
        await update_gps_log_lines()
        update_marker_by_time()
    })

    watch(() => slider_model.value, () => update_marker_by_time())

    // pathが更新されたとき中央寄せする
    watch(() => gps_logs.value, () => centering())

    // ── Initialization ──
    update_time_slider_max_value()

    // ── Internal helpers ──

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
        if (gps_logs.value.length === 0) {
            return
        }
        let min_lat = 90
        let max_lat = -90
        let min_lng = 180
        let max_lng = -180
        gps_logs.value.forEach(gps_log => {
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
        google_map_api_key,
        is_show_date_picker,
        is_show_api_key_menu,
        api_key_input,

        // Computed
        start_date_str,
        end_date_str,
        date_time_str,
        date_picker_model,

        // Methods
        apply_google_map_api_key,
        centering,
    }
}
