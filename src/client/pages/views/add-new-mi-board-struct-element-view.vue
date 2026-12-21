<template>
    <v-card class="pa-2" variant="flat">
        <v-card-title>
            {{ i18n.global.t("ADD_MI_BOARD_TITLE") }}
        </v-card-title>
        <v-text-field class="input" type="text" v-model="board_name" :label="i18n.global.t('MI_BOARD_NAME_TITLE')" />
        <v-textarea v-model="description" :label="i18n.global.t('DESCRIPTION_TITLE')" auto-grow rows="2" />
        <v-card-action>
            <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="primary" @click="emits_board_name">{{ i18n.global.t('ADD_TITLE') }}</v-btn>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-btn dark color="secondary" @click="emits('requested_close_dialog')">{{
                        i18n.global.t('CANCEL_TITLE') }}</v-btn>
                </v-col>
            </v-row>
        </v-card-action>
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { AddNewMiBoardStructElementViewEmits } from './add-new-mi-board-struct-element-view-emits'
import type { AddNewMiBoardStructElementViewProps } from './add-new-mi-board-struct-element-view-props'
import { useAddNewMiBoardStructElementView } from '@/classes/use-add-new-mi-board-struct-element-view'

const props = defineProps<AddNewMiBoardStructElementViewProps>()
const emits = defineEmits<AddNewMiBoardStructElementViewEmits>()

const {
    board_name,
    description,
    emits_board_name,
    reset_board_name,
} = useAddNewMiBoardStructElementView({ props, emits })

defineExpose({ reset_board_name })
</script>
