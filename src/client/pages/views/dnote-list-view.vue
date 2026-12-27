<template>
  <div class="dnote_list_view_root" @dragover="dragover" @drop="drop">
    <!-- ドラッグはタイトルをハンドルにする（スクロール操作と干渉しにくい） -->
    <h2 class="dnote_list_title" :draggable="effective_draggable" :class="{ draggable: effective_draggable }" @dragstart="drag_start"
      @contextmenu="onContextmenu">
      {{ model_value?.title ? model_value.title : "" }}
    </h2>

    <v-virtual-scroll class="dnote_list_view" :items="aggregated_items" :height="'50vh'" :width="200 + 8"
      @contextmenu.prevent.stop="onContextmenu" ref="list_view">
      <template v-slot:default="{ item }">
        <AggregatedListItem :application_config="application_config" :gkill_api="gkill_api"
          :dnote_list_query="model_value!" :aggregated_item="item" :editable="editable"
          @requested_open_kyou_list="open_kyou_list" />
      </template>
    </v-virtual-scroll>
    <v-col v-if="aggregated_items && aggregated_items.length === 0" cols="12" class="text-center text-grey py-3"
      style="max-height: fit-content">
      {{ i18n.global.t('NO_RESULTS_MESSAGE') }}
    </v-col>

    <v-card variant="text" :ripple="false" :link="false">
      <v-row no-gutters>
        <v-col v-if="aggregated_items && aggregated_items.length" cols="auto" class="py-3">
          {{ aggregated_items.length }}{{ i18n.global.t("N_COUNT_ITEMS_TITLE") }}
        </v-col>
        <v-spacer />
      </v-row>
    </v-card>

    <!-- 行（AggregatedListItem）の中に置くと、記録を保存して集計し直したときに行と一緒に作り直されて閉じてしまう -->
    <KyouListViewDialog v-model="opened_kyous" :kyou_height="180" :width="400"
      :application_config="application_config" :gkill_api="gkill_api" :is_focused_list="true"
      :closable="false" :highlight_targets="[]" :list_height="kyou_list_height" :enable_context_menu="true"
      :enable_dialog="true" :is_readonly_mi_check="true" :show_checkbox="true" :show_footer="false"
      :is_show_doc_image_toggle_button="true" :is_show_arrow_button="true" :show_content_only="false"
      :show_rep_name="true" :force_show_latest_kyou_info="true" :show_timeis_playing_end_button="false"
      v-on="kyouListViewDialogHandlers" ref="kyou_list_view_dialog" />

    <DnoteListQueryContextMenu :application_config="application_config" :gkill_api="gkill_api"
      v-on="contextMenuHandlers" ref="contextmenu" />

    <ConfirmDeleteDnoteListQueryDialog :application_config="application_config" :gkill_api="gkill_api"
      v-on="confirmDeleteHandlers" ref="confirm_delete_dnote_list_query_dialog" />

    <EditDnoteListDialog :application_config="application_config" :gkill_api="gkill_api"
      :dnote_list_query="model_value!" v-on="editDnoteListHandlers" ref="edit_dnote_list_query" />
  </div>
</template>

<script lang="ts" setup>
import { i18n } from '@/i18n'
import AggregatedListItem from './aggregated-list-item.vue'
import KyouListViewDialog from '../dialogs/kyou-list-view-dialog.vue'
import EditDnoteListDialog from '../dialogs/edit-dnote-list-dialog.vue'
import DnoteListQueryContextMenu from './dnote-list-query-context-menu.vue'
import ConfirmDeleteDnoteListQueryDialog from '../dialogs/confirm-delete-dnote-list-query-dialog.vue'
import type DnoteListViewProps from './dnote-list-view-props'
import type DnoteListQuery from './dnote-list-query'
import type DnoteListViewEmits from './dnote-list-view-emits'
import { useDnoteListView } from '@/classes/use-dnote-list-view'

const props = defineProps<DnoteListViewProps>()
const emits = defineEmits<DnoteListViewEmits>()
const model_value = defineModel<DnoteListQuery>()

const {
  // Template refs
  list_view,
  contextmenu,
  confirm_delete_dnote_list_query_dialog,
  edit_dnote_list_query,
  kyou_list_view_dialog,

  // State
  aggregated_items,
  opened_kyous,
  kyou_list_height,

  // Business logic
  load_aggregate_grouping_list,
  reset,
  open_kyou_list,

  // DnD
  drag_start,
  dragover,
  drop,

  // Template event handlers
  onContextmenu,

  // Event relay objects
  kyouListViewDialogHandlers,
  contextMenuHandlers,
  confirmDeleteHandlers,
  editDnoteListHandlers,
    // DnD
    effective_draggable,
} = useDnoteListView({ props, emits, model_value })

defineExpose({ load_aggregate_grouping_list, reset })
</script>

<style scoped>
.dnote_list_title {
  white-space: nowrap;
}

.dnote_list_title.draggable {
  cursor: grab;
  user-select: none;
}

.dnote_list_title.draggable:active {
  cursor: grabbing;
}
</style>
