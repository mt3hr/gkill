<template>
  <Teleport to="body" v-if="is_show_dialog">
    <div class="gkill-float-scrim" />

    <div :ref="ui.containerRef" :style="ui.fixedStyle.value" class="gkill-floating-dialog help-dialog">
      <div class="gkill-floating-dialog__header pa-0 ma-0" @mousedown="ui.onHeaderPointerDown"
        @touchstart="ui.onHeaderPointerDown">
        <div class="gkill-floating-dialog__title"></div>
        <div class="gkill-floating-dialog__spacer"></div>
        <v-btn size="small" class="rounded-sm mx-auto" icon @click.prevent="hide" hide-details :color="'primary'"
          variant="flat">
          <v-icon>mdi-close</v-icon>
        </v-btn>
      </div>

      <div class="gkill-floating-dialog__body help-dialog__body">
        <!-- テーマか言語で URL が変わったら iframe ごと作り直す。開いたままの iframe の URL を差し替えると
             ブラウザの履歴が1つ増え、設定ダイアログを閉じるための「戻る」がそちらに使われて閉じなくなる -->
        <iframe :key="help_url" :src="help_url" class="help-dialog-iframe" />
      </div>
    </div>
  </Teleport>
</template>
<script lang="ts" setup>
import type { HelpDialogProps } from './help-dialog-props'
import { useHelpDialog } from '@/classes/use-help-dialog'

const props = defineProps<HelpDialogProps>()
const { is_show_dialog, ui, help_url, show, hide } = useHelpDialog({ props })
defineExpose({ show, hide })
</script>
<style>
/* Teleport 先では data-v-xxx が付かないため非スコープで定義 */
@media (max-width: 768px) {
  .help-dialog:not(.is-user-resized) {
    width: 80vw !important;
    max-width: 80vw !important;
    height: 70vh !important;
  }
  .help-dialog:not(.is-user-resized) .help-dialog__body {
    width: 80vw !important;
    max-width: 80vw !important;
  }
}
@media (min-width: 769px) {
  .help-dialog:not(.is-user-resized) {
    width: 50vw !important;
    max-width: 50vw !important;
    height: 80vh !important;
  }
  .help-dialog:not(.is-user-resized) .help-dialog__body {
    width: 50vw !important;
    max-width: 50vw !important;
  }
}
.help-dialog:not(.is-user-resized) .help-dialog__body {
  max-height: none !important;
  flex: 1 1 auto;
  min-height: 0;
}
.help-dialog-iframe {
  width: 100%;
  flex: 1 1 auto;
  border: none;
  min-height: 0;
}
</style>
