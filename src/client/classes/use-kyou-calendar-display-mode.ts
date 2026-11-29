import { i18n } from '@/i18n'
import { computed, ref, watch, type Ref } from 'vue'
import type { KyouCalendarDisplayMode } from '@/classes/kyou-calendar-model'

/** 件数表示の上に出す「件数 / カレンダー」切替の行の高さ（px）。カレンダー表示の高さから引く */
export const KYOU_COUNT_CALENDAR_MODE_ROW_HEIGHT = 44
/** PC 幅でカレンダー表示に使う幅の上限（px） */
export const KYOU_CALENDAR_VIEW_MAX_WIDTH = 720

/**
 * 件数カレンダー（rykv の kyou-count-calendar / mi の mi-kyou-count-calendar）の
 * 「件数表示 / カレンダー表示」の切替。2本で同じ状態と大きさの決め方を使うのでここに置く。
 *
 * - 既定は件数表示（今までの見た目）
 * - カレンダー表示は一度開くまでマウントしない（開かない人に取得も描画もさせない）
 * - 件数を集計するのは件数表示が見えているときだけ（`is_count_active`）。カレンダー表示中は
 *   件数の格子が隠れているので、数十万件の集計を見えない格子へ走らせない
 */
export function useKyouCalendarDisplayMode(options: {
    is_active: () => boolean,
    is_calendar_view_enabled: () => boolean,
    app_content_height: () => number,
    app_content_width: () => number,
    on_show_count?: () => void,
}) {
    const display_mode: Ref<KyouCalendarDisplayMode> = ref('count')
    const has_opened_calendar_view = ref(false)

    const is_count_active = computed(() => options.is_active() && display_mode.value === 'count')
    const is_calendar_view_active = computed(() =>
        options.is_active() && options.is_calendar_view_enabled() && display_mode.value === 'calendar')
    const calendar_view_height = computed(() => Math.max(240, options.app_content_height() - KYOU_COUNT_CALENDAR_MODE_ROW_HEIGHT))
    const calendar_view_width = computed(() => Math.max(280, Math.min(options.app_content_width(), KYOU_CALENDAR_VIEW_MAX_WIDTH)))
    const display_mode_items = computed(() => [
        { title: i18n.global.t('KYOU_CALENDAR_DISPLAY_COUNT_TITLE'), value: 'count' },
        { title: i18n.global.t('KYOU_CALENDAR_DISPLAY_CALENDAR_TITLE'), value: 'calendar' },
    ])

    watch(display_mode, (mode) => {
        if (mode === 'calendar') {
            has_opened_calendar_view.value = true
        } else {
            options.on_show_count?.()
        }
    })

    return {
        display_mode,
        display_mode_items,
        has_opened_calendar_view,
        is_count_active,
        is_calendar_view_active,
        calendar_view_height,
        calendar_view_width,
    }
}
