<template>
    <v-card elevation="0" @contextmenu.prevent="show_context_menu" :width="width" :height="height" :draggable="effective_draggable"
        @dragstart="(e: DragEvent) => onDragStart(e)">
        <div v-if="kyou.typed_mi" class="mi_head">
            <!-- 高さの低い行（ボードの列）では、下の日時の行が収まるように、チェックボックスとボード名の上下を詰める -->
            <v-checkbox class="mi_check" v-model="is_checked_mi" hide-details @click="clicked_mi_check"
                :aria-label="kyou.typed_mi.title"
                :density="is_row_height(height) ? 'compact' : 'default'"
                :readonly="is_requested_submit || is_readonly_mi_check" />
            <div class="py-1 mi_title" :class="{ mi_title_checked: is_checked_mi, mi_title_in_list: is_fixed_height(height) }" :title="kyou.typed_mi.title">{{ kyou.typed_mi.title }}</div>
            <v-card-title class="mi_board" :class="{ mi_board_in_row: is_row_height(height) }">
                <div class="py-1 mi_board_name">{{ kyou.typed_mi.board_name }}</div>
            </v-card-title>
        </div>
        <!-- 一覧の行は高さが固定なので、日時を1行にまとめる。長くて切れたぶんは title で読める -->
        <div v-if="is_fixed_height(height)" class="mi_times_in_list" :title="time_line">{{ time_line }}</div>
        <div v-else>
            <div v-if="kyou.typed_mi && kyou.typed_mi.estimate_start_time">
                <span>{{ i18n.global.t("MI_START_DATE_TIME_TITLE") }}：</span>
                <span>{{ format_time(kyou.typed_mi.estimate_start_time) }}</span>
            </div>
            <div v-if="kyou.typed_mi && kyou.typed_mi.estimate_end_time">
                <span>{{ i18n.global.t("MI_END_DATE_TIME_TITLE") }}：</span>
                <span>{{ format_time(kyou.typed_mi.estimate_end_time) }}</span>
            </div>
            <div v-if="kyou.typed_mi && kyou.typed_mi.limit_time">
                <span>{{ i18n.global.t("MI_LIMIT_DATE_TIME_TITLE") }}：</span>
                <span>{{ format_time(kyou.typed_mi.limit_time) }}</span>
            </div>
        </div>
        <MiContextMenu :application_config="application_config" :gkill_api="gkill_api"
            :highlight_targets="highlight_targets" :kyou="kyou"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers"
            ref="context_menu" />
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import MiContextMenu from './mi-context-menu.vue'
import type { MiKyouViewProps } from './mi-kyou-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import { format_time } from '@/classes/format-date-time'
import { useMiKyouView } from '@/classes/use-mi-kyou-view'
import { is_fixed_height, is_row_height } from '@/classes/kyou-row-height'

const props = defineProps<MiKyouViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    context_menu,
    cloned_kyou: _cloned_kyou,
    is_requested_submit,
    is_checked_mi,
    effective_draggable,
    time_line,
    show_context_menu,
    clicked_mi_check,
    onDragStart,
    crudRelayHandlers,
} = useMiKyouView({ props, emits })

defineExpose({ show_context_menu })
</script>
<style lang="css" scoped>
/*
 * チェックボックス・タイトル・ボード名を横に並べる。
 * v-checkboxのルートは.v-input--horizontalのgridで中身のトラックがminmax(0,1fr)なので、
 * min-content幅が0になりflexの縮小がそのままかかる。タイトルが長いほど幅を
 * 持っていかれ、チェックボックスが幅0まで縮んでタイトルの下に隠れてしまう。
 * 縮んでよいのはタイトルだけにする。はみ出したら、詳細・ダイアログでは折り返して全文を出し、
 * 高さが固定の一覧の行では三点リーダにする(全文はtitle属性で読める)。
 * 並べ方はMiReKyou(.mirekyou_head)と同じ。あちらは下に参照先の全文が出るので、詳細でも1行のまま
 */
.mi_head {
    display: flex;
    align-items: center;
}

.mi_check {
    flex: 0 0 auto;
}

.mi_title {
    flex: 1 1 auto;
    min-width: 0;
    overflow-wrap: anywhere;
}

.mi_title_in_list {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.mi_times_in_list {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
}

.mi_board {
    flex: 0 0 auto;
}

/* v-card-title の上下の余白があると、見出しの行が高くなり、日時の行の下が切れる */
.mi_board_in_row {
    padding-top: 0;
    padding-bottom: 0;
}

/* 完了したタスクは題名に打ち消し線を引く。チェックボックスだけでは一覧で見分けにくい */
.mi_title_checked {
    text-decoration: line-through;
    opacity: 0.6;
}
</style>