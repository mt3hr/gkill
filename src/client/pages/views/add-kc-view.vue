<template>
    <v-card class="pa-2" variant="flat">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("ADD_KC_TITLE") }}</span>
                </v-col>
                <v-spacer />
            </v-row>
        </v-card-title>
        <v-text-field v-model="title" :label="i18n.global.t('KC_TITLE_TITLE')"
            :readonly="is_requested_submit" :rules="[(v: string) => !!v || i18n.global.t('REQUIRED_FIELD_MESSAGE')]" />
        <v-text-field type="number" v-model="num_value" :label="i18n.global.t('KC_NUM_VALUE_TITLE')"
            :readonly="is_requested_submit" />
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <table>
                    <tbody>
                        <tr>
                            <td>
                                <v-menu :disabled="is_requested_submit" v-model="show_related_date_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="related_date_string" :label="i18n.global.t('KC_DATE_TITLE')"
                                            readonly v-bind="props" min-width="160" />
                                    </template>
                                    <v-date-picker v-model="related_date_typed"
                                        @update:model-value="show_related_date_menu = false" />
                                </v-menu>
                            </td>
                            <td>
                                <v-menu :disabled="is_requested_submit" v-model="show_related_time_menu" :close-on-content-click="false"
                                    transition="scale-transition" offset-y min-width="auto">
                                    <template #activator="{ props }">
                                        <v-text-field v-model="related_time_string" :label="i18n.global.t('KC_TIME_TITLE')"
                                            readonly min-width="140" v-bind="props" />
                                    </template>
                                    <v-time-picker v-model="related_time_string" format="24hr"
                                        @update:minute="show_related_time_menu = false" />
                                </v-menu>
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
import { i18n } from '@/i18n'
import type { EditKCViewProps } from './edit-kc-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import { VDatePicker } from 'vuetify/components'
import { VTimePicker } from 'vuetify/components'
import { useAddKCView } from '@/classes/use-add-kc-view'

const props = defineProps<EditKCViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // Template refs
    kyou_tags_view,
    confirm_unknown_tag_dialog,

    // Confirm unknown tag
    unknown_tags,
    cancel_save,
    confirm_save,

    // State
    is_requested_submit,
    kc: _kc,
    title,
    num_value,
    related_date_typed,
    related_date_string,
    related_time_string,
    show_related_date_menu,
    show_related_time_menu,

    // Business logic
    reset,
    reset_related_date_time,
    now_to_related_date_time,
    save,

    // Template event handlers
    onUpdateRelatedDateMenu: _on_update_related_date_menu,
    onUpdateRelatedTimeMenu: _on_update_related_time_menu,

    // Event relay objects
    crudRelayHandlers,
} = useAddKCView({ props, emits })
</script>
