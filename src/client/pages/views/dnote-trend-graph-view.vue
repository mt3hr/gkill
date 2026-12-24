<template>
  <div class="dnote_trend_graph_view_root" ref="graph_root" @dragover="dragover" @drop="drop" @click="onGraphClick"
    @touchstart="onGraphTouchstart" @touchend="onGraphTouchend" @contextmenu.prevent.stop="onContextmenu">
    <!-- ドラッグはタイトルをハンドルにする（スクロール操作と干渉しにくい） -->
    <h2 class="dnote_trend_graph_title" :draggable="effective_draggable" :class="{ draggable: effective_draggable }"
      @dragstart="drag_start">
      {{ model_value?.title ? model_value.title : "" }}
    </h2>

    <v-progress-linear v-if="is_loading" indeterminate color="primary" />
    <!-- width/heightはviewBox値。CSSで幅100%表示され、アスペクト比8:1が保たれる。
         点が1個のときは文字で出す（single_point_text）。
         点が0個のときは描かない: Vuetify の VTrendline / VBarline はマウスを乗せると最寄りの点が無くても
         currentIndex=0 を設定し、描画で points[0].value を読んで TypeError になる（集計前・読み込み中・編集画面）。
         key に点の数を入れるのは、点が減ったときに内部の currentIndex（ホバー中の位置）を捨てるため -->
    <v-sparkline v-else-if="sparkline_values.length > 1" :key="sparkline_values.length" :type="sparkline_type"
      :model-value="sparkline_values" :labels="sparkline_labels"
      :min="sparkline_min" :max="sparkline_max" width="800" height="100" line-width="2" padding="16" smooth
      smooth-mode="monotone" auto-draw="once" color="primary" label-size="10" show-labels interactive
      :tooltip="sparkline_tooltip" />
    <div v-else-if="single_point_text !== ''" class="dnote_trend_graph_single_point text-center">
      <v-icon icon="mdi-circle" size="x-small" color="primary" class="mr-1" />{{ single_point_text }}
    </div>

    <div v-if="!is_loading && is_all_empty" class="text-center text-grey">
      {{ i18n.global.t('NO_RESULTS_MESSAGE') }}
    </div>

    <DnoteTrendGraphContextMenu :application_config="application_config" :gkill_api="gkill_api"
      v-on="contextMenuHandlers" ref="contextmenu" />

    <ConfirmDeleteDnoteTrendGraphDialog :application_config="application_config" :gkill_api="gkill_api"
      v-on="confirmDeleteHandlers" ref="confirm_delete_dnote_trend_graph_dialog" />

    <EditDnoteTrendGraphDialog :application_config="application_config" :gkill_api="gkill_api"
      :dnote_trend_graph_query="model_value!" v-on="editDnoteTrendGraphHandlers"
      ref="edit_dnote_trend_graph_dialog" />
  </div>
</template>

<script lang="ts" setup>
import { i18n } from '@/i18n'
import DnoteTrendGraphContextMenu from './dnote-trend-graph-context-menu.vue'
import EditDnoteTrendGraphDialog from '../dialogs/edit-dnote-trend-graph-dialog.vue'
import ConfirmDeleteDnoteTrendGraphDialog from '../dialogs/confirm-delete-dnote-trend-graph-dialog.vue'
import type DnoteTrendGraphViewProps from './dnote-trend-graph-view-props'
import type DnoteTrendGraphQuery from './dnote-trend-graph-query'
import type DnoteTrendGraphViewEmits from './dnote-trend-graph-view-emits'
import { useDnoteTrendGraphView } from '@/classes/use-dnote-trend-graph-view'

const props = defineProps<DnoteTrendGraphViewProps>()
const emits = defineEmits<DnoteTrendGraphViewEmits>()
const model_value = defineModel<DnoteTrendGraphQuery>()

const {
  // Template refs
  graph_root,
  contextmenu,
  confirm_delete_dnote_trend_graph_dialog,
  edit_dnote_trend_graph_dialog,

  // State
  is_loading,

  // Computed
  sparkline_type,
  sparkline_values,
  sparkline_labels,
  sparkline_min,
  sparkline_max,
  sparkline_tooltip,
  is_all_empty,
  single_point_text,

  // Business logic
  load_trend_graph,
  reset,

  // DnD
  drag_start,
  dragover,
  drop,

  // Template event handlers
  onGraphTouchstart,
  onGraphTouchend,
  onGraphClick,
  onContextmenu,

  // Event relay objects
  contextMenuHandlers,
  confirmDeleteHandlers,
  editDnoteTrendGraphHandlers,
    // DnD
    effective_draggable,
} = useDnoteTrendGraphView({ props, emits, model_value })

defineExpose({ load_trend_graph, reset })
</script>

<style scoped>
.dnote_trend_graph_view_root {
  width: 100%;
  padding: 0 4px;
  /* ダブルタップズーム由来のclick遅延を除去する（パンスクロールは維持される） */
  touch-action: manipulation;
}

/* 端のラベルがSVG境界で切れないようにする。
   ただし縦方向は自分の領域内に収め、上下のグラフに被らないようにする */
.dnote_trend_graph_view_root :deep(svg) {
  overflow: visible;
  clip-path: inset(0 -100% 0 -100%);
}

.dnote_trend_graph_title {
  white-space: nowrap;
}

.dnote_trend_graph_title.draggable {
  cursor: grab;
  user-select: none;
}

.dnote_trend_graph_title.draggable:active {
  cursor: grabbing;
}
</style>
