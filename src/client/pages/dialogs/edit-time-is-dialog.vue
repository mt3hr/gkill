<template>
  <Teleport to="body" v-if="is_show_dialog" >
    <div class="gkill-float-scrim" :class="ui.isTransparent.value ? 'is-transparent' : ''" />

    <div :ref="ui.containerRef" :style="ui.fixedStyle.value" class="gkill-floating-dialog"
      :class="ui.isTransparent.value ? 'is-transparent' : ''">
      <div class="gkill-floating-dialog__header pa-0 ma-0" @mousedown="ui.onHeaderPointerDown"
        @touchstart="ui.onHeaderPointerDown">
        <div class="gkill-floating-dialog__title"></div>
        <div class="gkill-floating-dialog__spacer"></div>
  <v-checkbox v-model="ui.isTransparent.value" color="white"    size="small" variant="flat" 
          :label="i18n.global.t('TRANSPARENT_TITLE')" hide-details />
                <v-btn size="small" class="rounded-sm mx-auto" icon @click.prevent="discard_guard.request_close()" hide-details :color="'primary'" variant="flat"> 
          <v-icon>mdi-close</v-icon>
        </v-btn>
      </div>

      <div class="gkill-floating-dialog__body">
        <v-card variant="flat" class="pa-2">

        <EditTimeIsView :application_config="application_config" :gkill_api="gkill_api"
          :highlight_targets="[kyou.generate_info_identifier()]" :kyou="kyou"
          :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
           @requested_close_dialog="hide()" v-on="crudRelayHandlers" />
        </v-card>
</div>
    </div>
    <ConfirmDiscardChangesDialog :ref="discard_guard.confirm_dialog" @requested_discard="discard_guard.discard_and_close()" />
  </Teleport>
</template>
<script setup lang="ts">
import ConfirmDiscardChangesDialog from './confirm-discard-changes-dialog.vue'
import type { EditTimeIsDialogProps } from './edit-time-is-dialog-props'
import type { KyouDialogEmits } from '../views/kyou-dialog-emits'
import EditTimeIsView from '../views/edit-time-is-view.vue'
import { i18n } from '@/i18n'
import { useEditTimeIsDialog } from '@/classes/use-edit-time-is-dialog'

const props = defineProps<EditTimeIsDialogProps>()
const emits = defineEmits<KyouDialogEmits>()
const { crudRelayHandlers, is_show_dialog, ui, show, hide, discard_guard } = useEditTimeIsDialog({ props, emits })
defineExpose({ show, hide })
</script>


