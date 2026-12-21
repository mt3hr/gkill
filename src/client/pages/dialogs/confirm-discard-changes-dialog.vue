<template>
    <!-- 追加・編集のダイアログを、入力した内容があるまま閉じようとしたときの確認（use-discard-changes-guard.ts） -->
    <Teleport to="body" v-if="is_show_dialog">
        <div class="gkill-float-scrim" :class="ui.isTransparent.value ? 'is-transparent' : ''" />
        <div :ref="ui.containerRef" :style="ui.fixedStyle.value" class="gkill-floating-dialog confirm-discard-changes-dialog"
            :class="ui.isTransparent.value ? 'is-transparent' : ''">
            <div class="gkill-floating-dialog__header pa-0 ma-0" @mousedown="ui.onHeaderPointerDown"
                @touchstart="ui.onHeaderPointerDown">
                <div class="gkill-floating-dialog__title"></div>
                <div class="gkill-floating-dialog__spacer"></div>
                <v-checkbox v-model="ui.isTransparent.value" color="white" size="small" variant="flat"
                    :label="i18n.global.t('TRANSPARENT_TITLE')" hide-details />
                <v-btn size="small" class="rounded-sm mx-auto" icon @click.prevent="cancel()" hide-details
                    :color="'primary'" variant="flat">
                    <v-icon>mdi-close</v-icon>
                </v-btn>
            </div>
            <div class="gkill-floating-dialog__body">
                <v-card variant="flat" class="pa-2">
                    <v-card-title>
                        <span>{{ i18n.global.t("CONFIRM_DISCARD_CHANGES_TITLE") }}</span>
                    </v-card-title>
                    <v-card-text>
                        {{ i18n.global.t("CONFIRM_DISCARD_CHANGES_MESSAGE") }}
                    </v-card-text>
                    <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
                        <v-col cols="auto" class="pa-0 ma-0">
                            <v-btn color="error" class="confirm-discard-changes-dialog__discard" @click="discard()">{{
                                i18n.global.t("DISCARD_CHANGES_AND_CLOSE_TITLE") }}</v-btn>
                        </v-col>
                        <v-col cols="auto" class="pa-0 ma-0">
                            <v-btn color="primary" @click="cancel()">{{ i18n.global.t("CONTINUE_EDITING_TITLE") }}</v-btn>
                        </v-col>
                        <v-spacer />
                    </v-row>
                </v-card>
            </div>
        </div>
    </Teleport>
</template>
<script setup lang="ts">
import { i18n } from '@/i18n'
import type { ConfirmDiscardChangesDialogEmits } from './confirm-discard-changes-dialog-emits'
import { useConfirmDiscardChangesDialog } from '@/classes/use-confirm-discard-changes-dialog'

const emits = defineEmits<ConfirmDiscardChangesDialogEmits>()
const { is_show_dialog, ui, show, hide, discard, cancel } = useConfirmDiscardChangesDialog({ emits })
defineExpose({ show, hide })
</script>
