import { i18n } from '@/i18n'
import { computed, nextTick, onUnmounted, ref, shallowRef, toRaw, watch, type Ref } from 'vue'
import type { ComponentRef } from '@/classes/component-ref'
import type { KyouCalendarViewProps } from '@/pages/views/kyou-calendar-view-props'
import type { KyouCalendarViewEmits } from '@/pages/views/kyou-calendar-view-emits'
import type { Kyou } from '@/classes/datas/kyou'
import {
    build_calendar_items,
    calendar_range_of,
    fold_kyous_by_id,
    layout_point_slots,
    move_focus,
    payload_cache_key,
    payloads_from_mcp_dtos,
    select_payload_targets,
    type KyouCalendarBadge,
    type KyouCalendarEvent,
    type KyouCalendarKind,
    type KyouCalendarPayload,
    type KyouCalendarPointSlot,
    type KyouCalendarPointItem,
    type KyouCalendarSource,
    type KyouCalendarViewType,
} from '@/classes/kyou-calendar-model'

/** 前後・今日・月週日の切替を並べる行の高さ（px）。カレンダー本体の高さから引く */
export const KYOU_CALENDAR_TOOLBAR_HEIGHT = 52
/** 週・日表示の1時間の高さ（px）。チップを KYOU_CALENDAR_POINT_SLOTS_PER_HOUR 個積める高さにする */
export const KYOU_CALENDAR_INTERVAL_HEIGHT = 48
/** 週・日表示のチップ1つの高さ（px） */
export const KYOU_CALENDAR_POINT_SLOT_HEIGHT = 15

/** これより狭い幅（スマホ）では日表示から始める */
export const KYOU_CALENDAR_SMALL_WIDTH = 600
/** 月表示の1日に出す件数バッジの数。超えた種類は「+N」にまとめる */
export const KYOU_CALENDAR_MONTH_BADGE_LIMIT = 3

export function useKyouCalendarView(options: {
    props: KyouCalendarViewProps,
    emits: KyouCalendarViewEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const kyou_calendar = ref<ComponentRef | null>(null)

    // ── State refs ──
    const view_type: Ref<KyouCalendarViewType> = ref(props.width < KYOU_CALENDAR_SMALL_WIDTH ? 'day' : 'week')
    const focus_date: Ref<Date> = ref(new Date(Date.now()))
    const is_show_date_picker = ref(false)
    const is_loading = ref(false)
    // 開いている「まとめたチップ」のメニュー（point_slot の key）。メニューは項目のクリックで閉じない
    // （閉じるとダブルクリックが届かない）。ダブルクリックで詳細を開くときだけ閉じる
    // （開いたままだと z-index 3000 のメニューが詳細ダイアログの上に被さる）
    const opened_point_menu_key: Ref<string | null> = ref(null)
    // 実行中の TimeIs を今の時刻まで伸ばすための「今」。表示中だけ1分ごとに進める
    const now: Ref<Date> = ref(new Date(Date.now()))
    // 列の検索結果を ID でまとめたもの。数十万件を深い reactive にしないよう shallowRef で持つ
    const sources = shallowRef<Array<KyouCalendarSource>>([])
    // ペイロードのキャッシュ（キーは id + 更新時刻）。null は「問い合わせたが返らなかった」。
    // Map 自体はリアクティブにせず、書き足したら payload_version を進めて描き直す
    const payload_cache = new Map<string, KyouCalendarPayload | null>()
    const payload_version = ref(0)
    let is_sources_stale = true
    let fetch_abort: AbortController | null = null
    let now_timer: ReturnType<typeof setInterval> | null = null

    // ── Computed ──
    const range = computed(() => calendar_range_of(view_type.value, focus_date.value))

    const view_type_items = computed(() => [
        { title: i18n.global.t('KYOU_CALENDAR_VIEW_MONTH_TITLE'), value: 'month' },
        { title: i18n.global.t('KYOU_CALENDAR_VIEW_WEEK_TITLE'), value: 'week' },
        { title: i18n.global.t('KYOU_CALENDAR_VIEW_DAY_TITLE'), value: 'day' },
    ])

    const title = computed(() => {
        const pad2 = (n: number): string => ('0' + n.toString()).slice(-2)
        const d = focus_date.value
        switch (view_type.value) {
            case 'month':
                return `${d.getFullYear()}/${pad2(d.getMonth() + 1)}`
            case 'week': {
                const start = range.value.start
                const last = new Date(range.value.end.getTime() - 1)
                const span = `${pad2(start.getMonth() + 1)}/${pad2(start.getDate())} - ${pad2(last.getMonth() + 1)}/${pad2(last.getDate())}`
                // スマホ幅では年を省く（入れると前後・今日・月週日の切替が1行に収まらない）
                return props.width < KYOU_CALENDAR_SMALL_WIDTH ? span : `${start.getFullYear()}/${span}`
            }
            case 'day':
                return `${d.getFullYear()}/${pad2(d.getMonth() + 1)}/${pad2(d.getDate())}`
        }
        return ''
    })

    const items = computed(() => {
        // payload_version はキャッシュへの書き足しを描き直しへ伝えるためだけに読む
        void payload_version.value
        const payloads = new Map<string, KyouCalendarPayload | null>()
        for (const source of sources.value) {
            const key = payload_cache_key(source.kyou)
            if (payload_cache.has(key)) {
                payloads.set(source.kyou.id, payload_cache.get(key) ?? null)
            }
        }
        return build_calendar_items(sources.value, payloads, {
            range: range.value,
            view_type: view_type.value,
            now: now.value,
            kind_label,
        })
    })

    const events = computed<Array<KyouCalendarEvent>>(() => items.value.events)

    const body_height = computed(() => Math.max(200, props.height - KYOU_CALENDAR_TOOLBAR_HEIGHT))

    const date_picker_model = computed<Date>({
        get: () => focus_date.value,
        set: (picked: Date) => {
            is_show_date_picker.value = false
            focus_date.value = new Date(picked)
        },
    })

    // ── Watchers ──
    // 件数表示と同じく、参照の入れ替えだけでなく件数の増減でもまとめ直す（削除は in-place splice）
    watch([() => props.kyous, () => props.kyous.length], () => {
        if (!props.is_active) {
            is_sources_stale = true
            return
        }
        refresh_sources()
    })

    watch(() => props.is_active, (is_active) => {
        if (is_active) {
            if (is_sources_stale) {
                refresh_sources()
            } else {
                void fetch_missing_payloads()
            }
            start_now_timer()
        } else {
            stop_now_timer()
            fetch_abort?.abort()
        }
    })

    watch([range, view_type], () => {
        if (props.is_active) {
            void fetch_missing_payloads()
        }
    })

    // 週・日表示へ切り替えたら今の時刻の少し前まで送る（0時から始まると朝までの空白しか見えない）
    watch(view_type, () => {
        nextTick(() => scroll_to_now())
    })

    // ── Business logic ──
    function kind_label(kind: KyouCalendarKind, _kind_key: string, source: KyouCalendarSource): string {
        switch (kind) {
            case 'timeis': return i18n.global.t('REP_TYPE_TIMEIS')
            case 'mi': return i18n.global.t('REP_TYPE_MI')
            case 'mirekyou': return i18n.global.t('REP_TYPE_MIREKYOU')
            case 'kmemo': return i18n.global.t('REP_TYPE_KMEMO')
            case 'kc': return i18n.global.t('REP_TYPE_KC')
            case 'urlog': return i18n.global.t('REP_TYPE_URLOG')
            case 'nlog': return i18n.global.t('REP_TYPE_NLOG')
            case 'lantana': return i18n.global.t('REP_TYPE_LANTANA')
            case 'idf': return i18n.global.t('REP_TYPE_FILES')
            case 'git_commit_log': return i18n.global.t('KYOU_CALENDAR_KIND_GIT_COMMIT_LOG_TITLE')
            case 'rekyou': return i18n.global.t('REP_TYPE_REKYOU')
            case 'plugin': return source.kyou.rep_name
        }
    }

    function refresh_sources(): void {
        is_sources_stale = false
        // 元の配列をスキャンする（件数表示の update_events と同じ理由。Proxy 経由の読み取りを数十万回しない）
        sources.value = fold_kyous_by_id(toRaw(props.kyous ?? []))
        void fetch_missing_payloads()
    }

    async function fetch_missing_payloads(): Promise<void> {
        const targets = select_payload_targets(sources.value, range.value, view_type.value)
        const missing = new Array<Kyou>()
        for (const target of targets) {
            if (!payload_cache.has(payload_cache_key(target.kyou))) {
                missing.push(target.kyou)
            }
        }
        if (missing.length === 0) {
            return
        }
        fetch_abort?.abort()
        const abort_controller = new AbortController()
        fetch_abort = abort_controller
        is_loading.value = true
        try {
            const { dtos, errors } = await props.gkill_api.get_typed_kyou_dtos(missing, abort_controller)
            if (abort_controller.signal.aborted) {
                return
            }
            if (errors.length !== 0) {
                emits('received_errors', errors)
            }
            const payloads = payloads_from_mcp_dtos(dtos)
            for (const kyou of missing) {
                const payload = payloads.get(kyou.id)
                if (payload) {
                    payload_cache.set(payload_cache_key(kyou), payload)
                } else if (errors.length === 0) {
                    // エラー無しで返らなかったもの（削除済みなど）は取り直さない
                    payload_cache.set(payload_cache_key(kyou), null)
                }
            }
            payload_version.value++
        } catch (e: unknown) {
            if (abort_controller.signal.aborted || (e instanceof DOMException && e.name === 'AbortError')) {
                return
            }
            throw e
        } finally {
            if (fetch_abort === abort_controller) {
                fetch_abort = null
                is_loading.value = false
            }
        }
    }

    function prev(): void {
        focus_date.value = move_focus(view_type.value, focus_date.value, -1)
    }

    function next(): void {
        focus_date.value = move_focus(view_type.value, focus_date.value, 1)
    }

    function today(): void {
        focus_date.value = new Date(Date.now())
    }

    function onWheel(e: WheelEvent): void {
        // 週・日表示は時間軸を縦に送るので、ホイールで画面を送るのは月表示だけ
        if (view_type.value !== 'month') {
            return
        }
        e.preventDefault()
        if (0 < e.deltaY) {
            next()
        } else {
            prev()
        }
    }

    function as_calendar_event(event: unknown): KyouCalendarEvent | null {
        if (!event || typeof event !== 'object' || !('kyou' in event) || !('key' in event)) {
            return null
        }
        return event as KyouCalendarEvent
    }

    function event_label(event: unknown): string {
        const e = as_calendar_event(event)
        if (!e) {
            return ''
        }
        const prefix = e.is_limit ? '⚑ ' : (e.is_running ? '▶ ' : '')
        return prefix + e.name
    }

    function event_tooltip(event: unknown): string {
        const e = as_calendar_event(event)
        if (!e) {
            return ''
        }
        const pad2 = (n: number): string => ('0' + n.toString()).slice(-2)
        const hm = (d: Date): string => `${pad2(d.getHours())}:${pad2(d.getMinutes())}`
        if (!e.timed) {
            return e.name
        }
        if (e.single_edge === 'start') {
            return i18n.global.t('CALENDAR_MI_START_ONLY_TOOLTIP', { time: hm(e.start), title: e.name })
        }
        if (e.single_edge === 'end') {
            return i18n.global.t('CALENDAR_MI_END_ONLY_TOOLTIP', { time: hm(e.end), title: e.name })
        }
        if (e.start.getTime() === e.end.getTime()) {
            return `${hm(e.start)} ${e.name}`
        }
        return `${hm(e.start)} - ${hm(e.end)} ${e.name}`
    }

    // クリックは列をその記録まで送るだけ（一覧の既存の scroll_to_kyou。送るのは列側）。
    // 詳細ダイアログはダブルクリックで開く（一覧の行と同じ使い分け）。
    // ダブルクリックの前にはクリックが2回届くので、送ってから開く順になる
    function scroll_to_kyou(kyou: Kyou): void {
        emits('requested_scroll_to_kyou', kyou)
    }

    function open_kyou(kyou: Kyou): void {
        emits('requested_open_rykv_dialog', 'kyou', kyou)
    }

    function onClickEvent(event: unknown): void {
        const e = as_calendar_event(event)
        if (e) {
            scroll_to_kyou(e.kyou)
        }
    }

    function onDblClickEvent(event: unknown): void {
        const e = as_calendar_event(event)
        if (e) {
            open_kyou(e.kyou)
        }
    }

    function onClickPointItem(item: KyouCalendarPointItem): void {
        scroll_to_kyou(item.kyou)
    }

    function onDblClickPointItem(item: KyouCalendarPointItem): void {
        opened_point_menu_key.value = null
        open_kyou(item.kyou)
    }

    function onUpdatePointMenu(key: string, is_open: boolean): void {
        if (is_open) {
            opened_point_menu_key.value = key
        } else if (opened_point_menu_key.value === key) {
            opened_point_menu_key.value = null
        }
    }

    function show_day(date_string: string): void {
        const [year, month, day] = date_string.split('-').map(Number)
        const date = new Date(year, month - 1, day)
        focus_date.value = date
        view_type.value = 'day'
        // 件数表示で日付を押したときと同じく、一覧もその日へ送る（その日の終わり = その日の記録の先頭）
        emits('requested_focus_time', new Date(year, month - 1, day, 23, 59, 59))
    }

    function onClickDate(_e: unknown, day: { date?: string } | undefined): void {
        if (day?.date) {
            show_day(day.date)
        }
    }

    // 週・日表示の時間軸に置くチップ。日ごとに1回だけ並べ直す（テンプレートから日の数だけ呼ばれる）
    const point_slots_by_day = computed(() => {
        const by_day = new Map<string, Array<KyouCalendarPointSlot>>()
        for (const [day_key, groups] of items.value.point_groups) {
            by_day.set(day_key, layout_point_slots(groups))
        }
        return by_day
    })

    function point_slots_of(date_string: string): Array<KyouCalendarPointSlot> {
        return point_slots_by_day.value.get(date_string) ?? []
    }

    function badges_of(date_string: string): Array<KyouCalendarBadge> {
        return (items.value.badges.get(date_string) ?? []).slice(0, KYOU_CALENDAR_MONTH_BADGE_LIMIT)
    }

    function hidden_badge_count_of(date_string: string): number {
        return Math.max(0, (items.value.badges.get(date_string) ?? []).length - KYOU_CALENDAR_MONTH_BADGE_LIMIT)
    }

    // チップの縦位置。VCalendar には 0 時始まり・1時間刻み・1時間 KYOU_CALENDAR_INTERVAL_HEIGHT px を渡しているので
    // 時間帯の先頭の位置はその掛け算で決まる（day-body スロットの minutesToPixels は実行時にはあるが型に無い）
    function point_slot_top(slot: KyouCalendarPointSlot): number {
        return slot.hour * KYOU_CALENDAR_INTERVAL_HEIGHT + 1 + slot.slot_index * KYOU_CALENDAR_POINT_SLOT_HEIGHT
    }

    function point_item_time(item: KyouCalendarPointItem): string {
        const pad2 = (n: number): string => ('0' + n.toString()).slice(-2)
        return `${pad2(item.time.getHours())}:${pad2(item.time.getMinutes())}`
    }

    function scroll_to_now(): void {
        if (view_type.value === 'month') {
            return
        }
        const hour = Math.max(0, new Date(Date.now()).getHours() - 1)
        kyou_calendar.value?.scrollToTime?.({ hour, minute: 0 })
    }

    function start_now_timer(): void {
        stop_now_timer()
        now.value = new Date(Date.now())
        now_timer = setInterval(() => { now.value = new Date(Date.now()) }, 60 * 1000)
    }

    function stop_now_timer(): void {
        if (now_timer !== null) {
            clearInterval(now_timer)
            now_timer = null
        }
    }

    // ── Lifecycle ──
    onUnmounted(() => {
        stop_now_timer()
        fetch_abort?.abort()
        fetch_abort = null
    })

    // ── Init calls ──
    if (props.is_active) {
        refresh_sources()
        start_now_timer()
    }
    nextTick(() => scroll_to_now())

    // ── Return ──
    return {
        // Template refs
        kyou_calendar,

        // State
        view_type,
        focus_date,
        is_show_date_picker,
        is_loading,
        date_picker_model,

        // Computed
        range,
        title,
        view_type_items,
        events,

        // Business logic
        prev,
        next,
        today,
        onWheel,
        event_label,
        event_tooltip,
        onClickEvent,
        onDblClickEvent,
        onClickPointItem,
        onDblClickPointItem,
        onUpdatePointMenu,
        opened_point_menu_key,
        onClickDate,
        show_day,
        point_slots_of,
        badges_of,
        hidden_badge_count_of,
        point_item_time,
        point_slot_top,
        body_height,
        interval_height: KYOU_CALENDAR_INTERVAL_HEIGHT,
        point_slot_height: KYOU_CALENDAR_POINT_SLOT_HEIGHT,
    }
}
