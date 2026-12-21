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

        <AddMiView :application_config="application_config" :gkill_api="gkill_api"
          :initial_board_name="initial_board_name"
          @requested_close_dialog="hide()" v-on="crudRelayHandlers" />
        </v-card>
</div>
    </div>
    <ConfirmDiscardChangesDialog :ref="discard_guard.confirm_dialog" @requested_discard="discard_guard.discard_and_close()" />
  </Teleport>
</template>
<script setup lang="ts">
import ConfirmDiscardChangesDialog from './confirm-discard-changes-dialog.vue'
import AddMiView from '../views/add-mi-view.vue'
import type { AddMiDialogProps } from './add-mi-dialog-props'
import type { KyouViewEmits } from '../views/kyou-view-emits'
import { i18n } from '@/i18n'
import { useAddMiDialog } from '@/classes/use-add-mi-dialog'

const props = defineProps<AddMiDialogProps>()
const emits = defineEmits<KyouViewEmits>()
const { crudRelayHandlers, initial_board_name, is_show_dialog, ui, show, hide, discard_guard } = useAddMiDialog({ props, emits })
defineExpose({ show, hide })
</script>

