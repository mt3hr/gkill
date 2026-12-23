<template>
    <v-card class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t('ADD_LANTANA_TITLE') }}</span>
                </v-col>
                <v-spacer />
            </v-row>
        </v-card-title>
        <LantanaFlowersView :application_config="application_config" :gkill_api="gkill_api" :mood="mood"
            :editable="!is_requested_submit" ref="edit_lantana_flowers" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <DateTextField v-model="related_date_typed" :disabled="is_requested_submit" :label="i18n.global.t('LANTANA_DATE_TITLE')" min-width="160" />
                            </td>
                            <td>
                                <TimeTextField v-model="related_time_string" :disabled="is_requested_submit" :label="i18n.global.t('LANTANA_TIME_TITLE')" min-width="140" />
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
            <v-col cols="auto" class="pa-0 ma-0">
                <table class="gkill-field-side-buttons">
                    <tbody>
                        <tr>
                            <td>
                                <v-btn dark color="secondary" @click="reset_related_date_time()"
                                    :disabled="is_requested_submit">{{
                                        i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_DATE_TIME')" /></v-btn>
                            </td>
                            <td>
                                <v-btn dark color="primary" @click="now_to_related_date_time()"
                                    :disabled="is_requested_submit">{{
                                        i18n.global.t("CURRENT_DATE_TIME_TITLE") }}</v-btn>
                            </td>
                        </tr>
                    </tbody>
                </table>
            </v-col>
        </v-row>

        <EditKyouTagsView :application_config="application_config" :gkill_api="gkill_api" :kyou="null"
            :is_readonly="is_requested_submit" ref="kyou_tags_view" v-on="crudRelayHandlers" />
        <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="() => save()" :disabled="is_requested_submit">{{
                    i18n.global.t("SAVE_TITLE")
                }}</v-btn>
            </v-col>
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="secondary" @click="reset()" :disabled="is_requested_submit">{{
                    i18n.global.t("RESET_TITLE")
                }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_ALL')" /></v-btn>
            </v-col>
        </v-row>
        <ConfirmUnknownTagDialog :unknown_tags="unknown_tags" :is_requested_submit="is_requested_submit"
            @requested_confirm="confirm_save()" @requested_cancel="cancel_save()"
            ref="confirm_unknown_tag_dialog" />
    </v-card>
</template>
<script lang="ts" setup>
import DateTextField from './date-text-field.vue'
import TimeTextField from './time-text-field.vue'
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import LantanaFlowersView from './lantana-flowers-view.vue'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import type { AddLantanaViewProps } from './add-lantana-view-props'
import { useAddLantanaView } from '@/classes/use-add-lantana-view'

const props = defineProps<AddLantanaViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    edit_lantana_flowers,
    kyou_tags_view,
    confirm_unknown_tag_dialog,
    unknown_tags,
    cancel_save,
    confirm_save,
    is_requested_submit,
    mood,
    related_date_typed,
    related_time_string,
    save,
    reset_related_date_time,
    now_to_related_date_time,
    reset,
    crudRelayHandlers,
} = useAddLantanaView({ props, emits })
</script>
