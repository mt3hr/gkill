<template>
    <v-card elevation="0" @contextmenu.prevent="show_context_menu" :width="width" :height="height">
        <div>
            <!-- 終了した打刻は一覧で開始と終了の2か所に出る（区間の両端）。どちらの端の行かを見せる -->
            <v-chip v-if="timeis_row_edge_label_key" class="timeis_row_edge mr-1" size="x-small" label>{{
                i18n.global.t(timeis_row_edge_label_key) }}</v-chip>
            {{ kyou.typed_timeis?.title }}
        </div>
        <div class="duration" v-if="kyou.typed_timeis && kyou.typed_timeis.start_time && show_timeis_elapsed_time">{{
            duration }}</div>
        <br />
        <!-- 一覧の行は高さが固定なので、日時を1行にまとめる（Mi の行と同じ形）。長くて切れたぶんは title で読める -->
        <div v-if="is_fixed_height(height)" class="timeis_times_in_list" :title="time_line">{{ time_line }}</div>
        <template v-else>
            <div v-if="kyou.typed_timeis">{{ i18n.global.t("START_DATE_TIME_TITLE") }}：<span>{{
                format_time(kyou.typed_timeis.start_time) }}</span></div>
            <div v-if="kyou.typed_timeis && kyou.typed_timeis.end_time">{{ i18n.global.t("END_DATE_TIME_TITLE") }}：<span>{{
                format_time(kyou.typed_timeis?.end_time) }}</span></div>
        </template>
        <div v-if="kyou.typed_timeis && !kyou.typed_timeis.end_time && show_timeis_elapsed_time">{{
            i18n.global.t("PLAYING_TITLE")
            }}</div>
        <v-row v-if="show_timeis_playing_end_button && kyou.typed_timeis && !kyou.typed_timeis.end_time"
            class="pa-0 ma-0">
            <v-spacer cols="auto" />
            <v-col cols="auto" class="pa-0 ma-0 pa-0">
                <v-btn dark color="primary" @click="show_end_timeis_dialog()">{{ i18n.global.t("END_TITLE") }}</v-btn>
            </v-col>
        </v-row>
        <TimeIsContextMenu :application_config="application_config" :gkill_api="gkill_api"
            :highlight_targets="highlight_targets" :kyou="kyou" ref="context_menu"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers" />
        <EndTimeIsPlayingDialog :application_config="application_config" :gkill_api="gkill_api"
            :highlight_targets="highlight_targets" :kyou="kyou"
            ref="end_timeis_playing_dialog" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers" />
    </v-card>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import { ref } from 'vue'
import type { TimeIsViewProps } from './time-is-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import TimeIsContextMenu from './time-is-context-menu.vue'
import EndTimeIsPlayingDialog from '../dialogs/end-time-is-playing-dialog.vue'
import { format_time } from '@/classes/format-date-time'
import { useTimeIsView } from '@/classes/use-time-is-view'
import { is_fixed_height } from '@/classes/kyou-row-height'

const context_menu = ref<InstanceType<typeof TimeIsContextMenu> | null>(null)
const end_timeis_playing_dialog = ref<InstanceType<typeof EndTimeIsPlayingDialog> | null>(null)

const props = defineProps<TimeIsViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    duration,
    time_line,
    show_context_menu,
    show_end_timeis_dialog,
    timeis_row_edge_label_key,
    crudRelayHandlers,
} = useTimeIsView({ props, emits, context_menu, end_timeis_playing_dialog })

defineExpose({ show_context_menu })
</script>
<style lang="css" scoped>
.timeis_times_in_list {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}
</style>
