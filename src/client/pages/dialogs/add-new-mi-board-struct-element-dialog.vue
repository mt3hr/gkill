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
                <v-btn size="small" class="rounded-sm mx-auto" icon @click.prevent="hide" hide-details :color="'primary'" variant="flat"> 
          <v-icon>mdi-close</v-icon>
        </v-btn>
      </div>

      <div class="gkill-floating-dialog__body">
        <v-card variant="flat" class="pa-2">

        <AddNewMiBoardStructElementView :application_config="application_config" :gkill_api="gkill_api"
          @received_errors="(errors: Array<GkillError>) => emits('received_errors', errors)"
          @received_messages="(messages: Array<GkillMessage>) => emits('received_messages', messages)"
          @requested_close_dialog="hide"
          @requested_add_mi_board_struct_element="(mi_board_struct_element: MiBoardStructElementData) => emits('requested_add_mi_board_struct_element', mi_board_struct_element)" />
        </v-card>
</div>
    </div>
  </Teleport>
</template>
<script lang="ts" setup>
import type { AddNewMiBoardStructElementDialogEmits } from './add-new-mi-board-struct-element-dialog-emits'
import type { AddNewMiBoardStructElementDialogProps } from './add-new-mi-board-struct-element-dialog-props'
import AddNewMiBoardStructElementView from '../views/add-new-mi-board-struct-element-view.vue'
import type { GkillError } from '@/classes/api/gkill-error'
import type { GkillMessage } from '@/classes/api/gkill-message'
import type { MiBoardStructElementData } from '@/classes/datas/config/mi-board-struct-element-data'
import { i18n } from '@/i18n'
import { useAddNewMiBoardStructElementDialog } from '@/classes/use-add-new-mi-board-struct-element-dialog'

const props = defineProps<AddNewMiBoardStructElementDialogProps>()
const emits = defineEmits<AddNewMiBoardStructElementDialogEmits>()
const { is_show_dialog, ui, show, hide } = useAddNewMiBoardStructElementDialog({ props, emits })
defineExpose({ show, hide })
</script>

