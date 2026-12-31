import { computed, ref, watch, type Ref } from 'vue'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { MapQueryProps } from '@/pages/views/map-query-props'
import type { MapQueryEmits } from '@/pages/views/map-query-emits'
import { get_google_map_language, get_google_map_region } from '@/classes/google-map-locale'

export function useMapQuery(options: {
    props: MapQueryProps,
    emits: MapQueryEmits,
}) {
    const { props, emits } = options

    // ── State refs ──
    const query: Ref<FindKyouQuery> = ref(props.find_kyou_query?.clone() ?? new FindKyouQuery())

    const google_map_api_key: Ref<string> = ref(props.gkill_api.get_google_map_api_key())

    // チェックボックスのUI状態。クエリ上は map_latitude/longitude/radius の null 判定
    // （3値そろって有効）が担うため、ローカルrefに分離してprops片方向同期する。
    // サーバ側のゲート(HasMapFilter)も3値そろって初めて有効なので、緯度だけ非nullのような
    // 半端なクエリでチェックが入ると「入っているのに絞られない」表示になる
    function is_map_filter_enabled(query: FindKyouQuery | null | undefined): boolean {
        if (!query) {
            return false
        }
        return query.map_latitude !== null && query.map_longitude !== null && query.map_radius !== null
    }

    const use_map: Ref<boolean> = ref(is_map_filter_enabled(props.find_kyou_query))
    // 絞り込む場所を選んだか。チェックしただけで絞り込むと、最初に映る場所の周辺だけになり、
    // 理由が分からないまま0件になる。地図を押すか、場所の入った条件が届くまでは絞り込まない
    const is_area_selected: Ref<boolean> = ref(use_map.value)
    const latitude: Ref<number> = ref(query.value.map_latitude ?? 35.6586295)
    const longitude: Ref<number> = ref(query.value.map_longitude ?? 139.7449018)
    const radius: Ref<number> = ref(query.value.map_radius ?? 500)

    const zoom = ref(11) // mapのズーム
    const is_enable_circle = ref(query.value.is_enable_map_circle_in_sidebar)

    const center = ref({ lat: 35.6586295, lng: 139.7449018 }) // 東京タワー。shape-ok（公開の地点）
    const circle = computed(() => {
        return {
            // 絞り込む場所があるときは必ず出す。無いと、どこで絞り込んでいるか分からない
            visible: is_area_selected.value,
            center: { lat: latitude.value, lng: longitude.value },
            radius: radius.value,
            strokeColor: 'black',
            strokeOpacity: 1,
            strokeWeight: 2,
        }
    })

    // ── Watchers ──
    watch(() => props.find_kyou_query, () => {
        if (!props.find_kyou_query || JSON.stringify(query.value) === JSON.stringify(props.find_kyou_query)) {
            return
        }
        // props同期はユーザー操作ではないのでemitしない。
        // ここでemitすると、フォーカス切替のたびにサイドバーが実検索を発火してループする
        const is_other_query = query.value.query_id !== props.find_kyou_query.query_id
        query.value = props.find_kyou_query.clone()
        if (is_map_filter_enabled(props.find_kyou_query)) {
            is_area_selected.value = true
            use_map.value = true
        } else if (is_other_query) {
            // 前の列で選んだ場所を、別の列へ引き継がない
            is_area_selected.value = false
            use_map.value = false
        } else if (is_area_selected.value) {
            use_map.value = false
        }
        // 残り（同じ列で、場所をまだ選んでいない）は、ほかの条件が変わっただけなので、チェックをそのままにする
        // null着信（フィルタ未使用）ではローカルの座標・半径をデフォルト値のまま保持し、
        // 非null着信のときだけ上書きする
        if (props.find_kyou_query.map_latitude !== null) {
            latitude.value = props.find_kyou_query.map_latitude
        }
        if (props.find_kyou_query.map_longitude !== null) {
            longitude.value = props.find_kyou_query.map_longitude
        }
        is_enable_circle.value = props.find_kyou_query.is_enable_map_circle_in_sidebar
        if (props.find_kyou_query.map_radius !== null) {
            radius.value = props.find_kyou_query.map_radius
        }
    })

    watch(() => props.application_config, async () => {
        emits('inited')
    })

    watch(() => radius.value, () => {
        // v-sliderのv-modelはユーザー操作でも上のprops同期でも書き込まれる。
        // 同期済みクエリと同値なら同期由来なのでemitしない(値比較で判定。タイミングフラグは使わない)
        if (radius.value === query.value.map_radius) {
            return
        }
        emits('request_update_area', latitude.value, longitude.value, radius.value)
    })

    watch(() => props.application_config, () => {
        google_map_api_key.value = props.application_config.google_map_api_key
    })

    // ── Map click handler ──
    function handle_map_click(event: google.maps.MapMouseEvent): void {
        if (!event.latLng) {
            return
        }
        is_enable_circle.value = true
        is_area_selected.value = true
        latitude.value = event.latLng.lat()
        longitude.value = event.latLng.lng()
        emits('request_update_area', event.latLng.lat(), event.latLng.lng(), radius.value)
    }

    // ── Template event handlers ──
    function onClickedClear(): void {
        // 場所を選ぶ前は条件が変わらず、props が届かないことがあるので、ここで戻す
        use_map.value = false
        is_area_selected.value = false
        emits('request_clear_map_query')
    }

    // ── Exposed methods ──
    /** 場所を選ぶ前のチェックを外す。条件を全部戻すときに親が呼ぶ（条件の値には現れないので、props では届かない） */
    function uncheck_if_area_not_selected(): void {
        if (!is_area_selected.value) {
            use_map.value = false
        }
    }

    /** 地図の条件で絞り込むか。チェックしただけで、場所を選んでいなければ false */
    function get_use_map(): boolean {
        return use_map.value && is_area_selected.value
    }
    function get_latitude(): number {
        return latitude.value
    }
    function get_longitude(): number {
        return longitude.value
    }
    function get_radius(): number {
        return radius.value
    }
    function get_is_enable_circle(): boolean {
        return is_enable_circle.value
    }

    // ── Return ──
    // 地図のローダへ渡す表示言語と地域。**2つの地図（map-query / gps-log-map）で同じ値を渡すこと**
    // （ローダは最初の1回だけを採る）。渡さないと URL へ undefined が乗る（google-map-locale.ts）
    const google_map_language = get_google_map_language()
    const google_map_region = get_google_map_region()

    return {
        // State
        query,
        google_map_api_key,
        google_map_language,
        google_map_region,
        use_map,
        is_area_selected,
        latitude,
        longitude,
        radius,
        zoom,
        is_enable_circle,
        center,
        circle,

        // Methods
        handle_map_click,
        onClickedClear,
        uncheck_if_area_not_selected,
        get_use_map,
        get_latitude,
        get_longitude,
        get_radius,
        get_is_enable_circle,
    }
}
