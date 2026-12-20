<template>
    <KyouListViewDialog :model-value="current_page?.kyous ?? []" :application_config="application_config"
        :gkill_api="gkill_api" :highlight_targets="[]" :list_height="400" :enable_context_menu="enable_context_menu"
        :enable_dialog="enable_dialog" :force_show_latest_kyou_info="true" :show_rep_name="true"
        :query="current_page?.query" :semantic_locations="current_page?.semantic_locations"
        :empty_message="current_page?.message" :host_rykv_dialogs="true" :navigate_similar="navigate" :can_go_back="can_go_back" :go_back="go_back"
        ref="list_dialog" @scroll_list="onScrollList" @closed="emits('closed')" v-on="crudRelayHandlers" />
</template>
<script setup lang="ts">
import type { SimilarKyousDialogProps } from './similar-kyous-dialog-props'
import type { KyouDialogEmits } from '../views/kyou-dialog-emits'
import KyouListViewDialog from './kyou-list-view-dialog.vue'
import { useSimilarKyousDialog } from '@/classes/use-similar-kyous-dialog'

const props = defineProps<SimilarKyousDialogProps>()
const emits = defineEmits<KyouDialogEmits>()

const {
    list_dialog,
    current_page,
    can_go_back,
    show,
    hide,
    navigate,
    go_back,
    onScrollList,
    crudRelayHandlers,
} = useSimilarKyousDialog({ props, emits })

defineExpose({ show, hide })
</script>
