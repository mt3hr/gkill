<template>
    <!-- 件数カレンダーの「カレンダー表示」。列の検索結果を Google カレンダー風に月・週・日で並べる。
         描き分けの規則は classes/kyou-calendar-model.ts、取得と状態は use-kyou-calendar-view.ts -->
    <div class="kyou_calendar_view" :style="{ width: `${width}px` }">
        <div class="kyou_calendar_toolbar d-flex align-center px-1">
            <v-btn icon size="small" variant="text" @click="prev">
                <v-icon icon="mdi-chevron-left" />
            </v-btn>
            <v-menu v-model="is_show_date_picker" :close-on-content-click="false" location="bottom"
                :z-index="3000">
                <template v-slot:activator="{ props: dateMenuProps }">
                    <v-btn variant="text" class="kyou_calendar_title text-none px-1" v-bind="dateMenuProps">
                        {{ title }}
                    </v-btn>
                </template>
                <v-date-picker v-model="date_picker_model" />
            </v-menu>
            <v-btn icon size="small" variant="text" @click="next">
                <v-icon icon="mdi-chevron-right" />
            </v-btn>
            <v-btn size="small" variant="outlined" class="text-none ml-1" @click="today">
                {{ i18n.global.t('KYOU_CALENDAR_TODAY_TITLE') }}
            </v-btn>
            <v-spacer />
            <!-- メニューの z-index は日付ピッカーと同じく上げる。デフォルトの 2000 のままだと
                 rykv の列の中では開いても表の下に隠れて見えない -->
            <v-select v-model="view_type" :items="view_type_items" density="compact" variant="outlined"
                hide-details class="kyou_calendar_view_type_select" :menu-props="{ zIndex: 3000 }" />
        </div>
        <v-progress-linear :active="is_loading" indeterminate color="primary" height="2" />
        <div class="kyou_calendar_body" :style="{ height: `${body_height}px` }" @wheel="onWheel">
            <v-calendar :day-format="calendar_day_format" ref="kyou_calendar" :type="view_type" :model-value="focus_date" :events="events"
                :locale="i18n.global.locale" event-overlap-mode="column" :event-height="18"
                :interval-height="interval_height" :show-month-on-first="true"
                :event-more-text="i18n.global.t('KYOU_CALENDAR_MORE_EVENTS_TITLE', ['{0}'])"
                @click:event="(_e: unknown, scope: { event?: unknown }) => onClickEvent(scope?.event)"
                @dblclick:event="(_e: unknown, scope: { event?: unknown }) => onDblClickEvent(scope?.event)"
                @click:more="onClickDate" @click:date="onClickDate">
                <template v-slot:event="{ event }">
                    <div class="kyou_calendar_event" :title="event_tooltip(event)">
                        {{ event_label(event) }}
                    </div>
                </template>

                <!-- 月表示: 日付の下に、期間を持たない記録の種類ごとの件数を出す -->
                <template v-slot:day-label="{ date, day, present }">
                    <div class="kyou_calendar_day_label">
                        <v-btn size="x-small" icon :variant="present ? 'flat' : 'text'"
                            :color="present ? 'primary' : undefined" class="kyou_calendar_day_number"
                            @click.stop="show_day(date)">
                            {{ day }}
                        </v-btn>
                        <div class="kyou_calendar_badges">
                            <span v-for="badge in badges_of(date)" :key="badge.key"
                                :class="['kyou_calendar_badge', `bg-${badge.color}`]"
                                :title="`${badge.kind_label} ${badge.count}`">
                                {{ badge.kind_label }} {{ badge.count }}
                            </span>
                            <span v-if="hidden_badge_count_of(date) > 0" class="kyou_calendar_badge bg-grey">
                                +{{ hidden_badge_count_of(date) }}
                            </span>
                        </div>
                    </div>
                </template>

                <!-- 週・日表示: 期間を持たない記録はその時刻にチップで置く。ブロックとは別の右側の列に縦に並べる -->
                <template v-slot:day-body="{ date }">
                    <div class="kyou_calendar_points">
                        <template v-for="point_slot in point_slots_of(date)" :key="point_slot.key">
                            <div v-if="point_slot.items.length === 1"
                                :class="['kyou_calendar_point', `bg-${point_slot.color}`]"
                                :style="{ top: `${point_slot_top(point_slot)}px`, height: `${point_slot_height - 1}px` }"
                                :title="`${point_item_time(point_slot.items[0])} ${point_slot.label}`"
                                @click.stop="onClickPointItem(point_slot.items[0])"
                                @dblclick.stop="onDblClickPointItem(point_slot.items[0])">
                                {{ point_slot.label }}
                            </div>
                            <!-- 項目のクリックで閉じない（閉じるとダブルクリックが届かない）。
                                 ダブルクリックで詳細を開くときだけ閉じる -->
                            <v-menu v-else location="bottom start" :z-index="3000" :close-on-content-click="false"
                                :model-value="opened_point_menu_key === point_slot.key"
                                @update:model-value="(is_open: boolean) => onUpdatePointMenu(point_slot.key, is_open)">
                                <template v-slot:activator="{ props: pointMenuProps }">
                                    <div v-bind="pointMenuProps" :class="['kyou_calendar_point', `bg-${point_slot.color}`]"
                                        :style="{ top: `${point_slot_top(point_slot)}px`, height: `${point_slot_height - 1}px` }"
                                        :title="point_slot.label" @click.stop>
                                        {{ point_slot.label }}
                                    </div>
                                </template>
                                <v-list density="compact" class="kyou_calendar_point_menu">
                                    <v-list-item v-for="item in point_slot.items" :key="item.kyou.id"
                                        @click="onClickPointItem(item)" @dblclick="onDblClickPointItem(item)">
                                        <v-list-item-title>
                                            {{ point_item_time(item) }} {{ item.label }}
                                        </v-list-item-title>
                                    </v-list-item>
                                </v-list>
                            </v-menu>
                        </template>
                    </div>
                </template>
            </v-calendar>
        </div>
    </div>
</template>
<script lang="ts" setup>
import { calendar_day_format } from '@/classes/calendar-day-format'
import { i18n } from '@/i18n'
import { VCalendar } from 'vuetify/components'
import type { KyouCalendarViewProps } from './kyou-calendar-view-props'
import type { KyouCalendarViewEmits } from './kyou-calendar-view-emits'
import { useKyouCalendarView } from '@/classes/use-kyou-calendar-view'

const props = defineProps<KyouCalendarViewProps>()
const emits = defineEmits<KyouCalendarViewEmits>()

const {
    // Template refs
    kyou_calendar,

    // State
    view_type,
    focus_date,
    is_show_date_picker,
    is_loading,
    date_picker_model,

    // Computed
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
    interval_height,
    point_slot_height,
} = useKyouCalendarView({ props, emits })
</script>

<style scoped>
.kyou_calendar_toolbar {
    height: 50px;
    gap: 2px;
    flex-wrap: nowrap;
    overflow: hidden;
}

.kyou_calendar_title {
    font-size: 18px;
    letter-spacing: normal;
    min-width: 0;
    flex-shrink: 1;
}

.kyou_calendar_view_type_select {
    max-width: 96px;
    flex: 0 0 96px;
}

.kyou_calendar_body {
    overflow: hidden;
}

/* 件数表示（kyou-count-calendar.vue / mi-kyou-count-calendar.vue）は非スコープの CSS で
   .v-calendar-weekly の高さを 430px・見出しを 300px に固定している。どちらも件数表示の外枠
   （.kyou_count_calendar_counts）の中だけに適用してあるが、ほかの画面が同じ形の全体向けの規則を
   足したときに影響を受けないよう、こちらでも詳細度を1つ上げて打ち消しておく */
.kyou_calendar_body :deep(.v-calendar) {
    height: 100%;
}

.kyou_calendar_body :deep(.v-calendar-weekly.v-calendar) {
    height: 100% !important;
}

.kyou_calendar_body :deep(.v-calendar-weekly__head) {
    width: auto;
}

.kyou_calendar_body :deep(.v-calendar.v-calendar-events .v-calendar-weekly__day) {
    width: 0 !important;
}

.kyou_calendar_body :deep(.v-calendar .v-event) {
    text-align: left;
}

/* 週・日表示のブロック（TimeIs・Mi）は左側の列、点の記録のチップは右側の列に分ける */
.kyou_calendar_body :deep(.v-event-timed-container) {
    margin-right: 36%;
}

.kyou_calendar_event {
    padding: 0 2px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: 11px;
    line-height: 16px;
    height: 100%;
}

.kyou_calendar_points {
    position: absolute;
    top: 0;
    bottom: 0;
    right: 2px;
    width: 34%;
    pointer-events: none;
}

.kyou_calendar_point {
    position: absolute;
    left: 0;
    right: 0;
    padding: 0 3px;
    border-radius: 3px;
    font-size: 10px;
    line-height: 14px;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    cursor: pointer;
    pointer-events: all;
}

.kyou_calendar_day_label {
    display: flex;
    flex-direction: column;
    align-items: center;
}

.kyou_calendar_badges {
    display: flex;
    flex-wrap: wrap;
    justify-content: center;
    gap: 1px;
    padding: 0 1px 1px;
}

.kyou_calendar_badge {
    border-radius: 3px;
    padding: 0 3px;
    font-size: 10px;
    line-height: 13px;
    white-space: nowrap;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>
