<template>
    <v-sheet class="kyou_count_calendar">
        <!-- 「件数表示 / カレンダー表示」の切替は rykv の列と記録ビューだけ（enable_calendar_view）。
             切替を出す画面のデフォルトはカレンダー表示。共有ページは件数表示のまま -->
        <div v-if="enable_calendar_view" class="kyou_count_calendar_mode_row d-flex justify-center">
            <v-btn-toggle v-model="display_mode" mandatory density="compact" variant="outlined" divided
                color="primary">
                <v-btn v-for="item in display_mode_items" :key="item.value" :value="item.value" size="small"
                    class="text-none">
                    {{ item.title }}
                </v-btn>
            </v-btn-toggle>
        </div>

        <KyouCalendarView v-if="enable_calendar_view && has_opened_calendar_view"
            v-show="display_mode === 'calendar'" :application_config="application_config" :gkill_api="gkill_api"
            :kyous="kyous" :is_active="is_calendar_view_active" :height="calendar_view_height"
            :width="calendar_view_width"
            @requested_scroll_to_kyou="(kyou: Kyou) => emits('requested_scroll_to_kyou', kyou)"
            @requested_open_rykv_dialog="(kind: RykvDialogKind, kyou: Kyou, payload?: RykvDialogPayload) => emits('requested_open_rykv_dialog', kind, kyou, payload)"
            @requested_focus_time="(time: Date) => emits('requested_focus_time', time)"
            @received_errors="(errors: Array<GkillError>) => emits('received_errors', errors)" />

        <div v-show="display_mode === 'count'" class="kyou_count_calendar_counts">
            <div class="d-flex align-center justify-space-between px-4 py-2">
                <v-btn icon @click="date = add_months(date, -1)">
                    <VIcon icon="mdi-chevron-left" />
                </v-btn>
                <v-menu v-model="is_show_date_picker" :close-on-content-click="false" location="bottom"
                    :z-index="3000">
                    <template v-slot:activator="{ props: dateMenuProps }">
                        <v-btn variant="text" class="calendar_date calendar_date_button text-none" v-bind="dateMenuProps">
                            {{ date.getFullYear().toString() + "/" + ("0" + (date.getMonth() + 1).toString()).slice(-2) }}
                        </v-btn>
                    </template>
                    <v-date-picker v-model="date_picker_model" />
                </v-menu>
                <v-btn icon @click="date = add_months(date, 1)">
                    <VIcon icon="mdi-chevron-right" />
                </v-btn>
            </div>

            <!-- 日付の丸は幅が狭く、1日に月の名前も付けると切れる。月は上の見出しに出ている -->
            <v-calendar :day-format="calendar_day_format" :show-month-on-first="false" :width="350" :model-value="date"
                @update:model-value="(updated_date: string) => { date = new Date(updated_date) }"
                ref="kyou_counter_calendar" :events="events" @wheel.prevent.stop="onWheel">
                <template v-slot:event="{ event }">
                    <div class="kyou_count">
                        {{ event["title"] }}
                    </div>
                </template>
            </v-calendar>
            <div v-show="!props.for_mi" class="px-2 text-caption">
                {{ i18n.global.t('KYOU_COUNT_CALENDAR_TIME_SLIDER_TITLE') }} {{ time }}
            </div>
            <v-slider v-show="!props.for_mi" min="0" max="86399" v-model="slider_model"
                :aria-label="i18n.global.t('KYOU_COUNT_CALENDAR_TIME_SLIDER_TITLE')" />
        </div>
    </v-sheet>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import { calendar_day_format } from '@/classes/calendar-day-format'
import { VCalendar } from 'vuetify/components';
import KyouCalendarView from './kyou-calendar-view.vue'
import type { GkillError } from '@/classes/api/gkill-error'
import type { Kyou } from '@/classes/datas/kyou'
import type { RykvDialogKind, RykvDialogPayload } from './rykv-dialog-kind'
import type { KyouCountCalendarEmits } from './kyou-count-calendar-emits'
import type { KyouCountCalendarProps } from './kyou-count-calendar-props'
import { useKyouCountCalendar } from '@/classes/use-kyou-count-calendar'

const props = defineProps<KyouCountCalendarProps>()
const emits = defineEmits<KyouCountCalendarEmits>()

const {
    // Template refs
    kyou_counter_calendar,

    // State
    date,
    slider_model,
    events,
    time,
    is_show_date_picker,
    date_picker_model,
    display_mode,
    display_mode_items,
    has_opened_calendar_view,
    is_calendar_view_active,
    calendar_view_height,
    calendar_view_width,

    // Business logic
    add_months,
    onWheel,
} = useKyouCountCalendar({ props, emits })
</script>

<style lang="css">
/* scoped にしないのは Vuetify が描く内側（.v-calendar-weekly など）へ届かせるため。
   代わりに件数表示の外枠（.kyou_count_calendar_counts）の中だけに適用する。
   閉じ込めないと同じページのカレンダー表示（kyou-calendar-view.vue）の月表示まで
   高さ 430px・見出し 300px に固定される */
.kyou_count_calendar_counts .v-calendar .v-event {
    text-align: center;
}

.kyou_count_calendar_counts .v-calendar.v-calendar-events .v-calendar-weekly__day {
    width: unset !important
}

.kyou_count_calendar_counts .v-calendar-weekly.v-calendar {
    height: 430px !important;
}

.kyou_count_calendar_counts .v-calendar-weekly__head {
    width: 300px;
}

.calendar_date {
    font-size: 26px;
}

/* 年月表示は日付ピッカーを開くボタン。v-btn のデフォルトの文字サイズ・高さに負けないよう2クラスで指定する */
.v-btn.calendar_date_button {
    font-size: 26px;
    height: auto;
    letter-spacing: normal;
}

.kyou_count_calendar_mode_row {
    height: 44px;
    align-items: center;
}
</style>
