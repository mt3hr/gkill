<template>
    <v-card variant="flat" class="pa-2">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("DELETE_KYOU_TITLE") }}</span>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="show_kyou" hide-details
                        color="primary">
                        <template v-slot:label>{{ i18n.global.t('SHOW_TARGET_KYOU_TITLE') }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_SHOW_TARGET_KYOU')" /></template>
                    </v-checkbox>
                </v-col>
            </v-row>
        </v-card-title>
        <div class="confirm_delete_kyou_targets px-4 pb-2">
            <div v-if="is_checking_targets">{{ i18n.global.t("DELETE_KYOU_CHECKING_TARGETS_MESSAGE") }}</div>
            <div v-else-if="delete_targets === null">{{ i18n.global.t("FAILED_GET_DELETE_KYOU_TARGETS_MESSAGE") }}</div>
            <template v-else-if="delete_target_lines.length !== 0">
                <div>{{ i18n.global.t("DELETE_KYOU_TARGETS_TITLE") }}</div>
                <ul class="pl-6">
                    <li v-for="line in delete_target_lines" :key="line">{{ line }}</li>
                </ul>
            </template>
            <div>{{ i18n.global.t("DELETE_KYOU_NOT_RESTORABLE_MESSAGE") }}</div>
        </div>
        <v-row class="pa-0 ma-0 gkill-dialog-actions">
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="delete_kyou()" :disabled="is_requested_submit || is_checking_targets">{{
                    i18n.global.t("DELETE_TITLE") }}</v-btn>
            </v-col>
        </v-row>
        <v-card v-if="show_kyou">
            <KyouView :application_config="application_config" :gkill_api="gkill_api" :is_image_request_to_thumb_size="false"
                :highlight_targets="highlight_targets" :is_image_view="false" :kyou="kyou"
                :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="true"
                :height="'unset'" :width="'100%'" :enable_context_menu="enable_context_menu"
                :enable_dialog="enable_dialog" :is_readonly_mi_check="false" :show_attached_timeis="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_update_time="false"
                :show_related_time="true" :show_attached_tags="true" :show_attached_texts="true"
                :show_attached_notifications="true"
                v-on="crudRelayHandlers" />
        </v-card>
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import type { ConfirmDeleteKyouViewProps } from './confirm-delete-kyou-view-props'
import { useConfirmDeleteKyouView } from '@/classes/use-confirm-delete-kyou-view'

const props = defineProps<ConfirmDeleteKyouViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    cloned_kyou: _cloned_kyou,
    is_requested_submit,
    show_kyou,
    is_checking_targets,
    delete_targets,
    delete_target_lines,
    delete_kyou,
    crudRelayHandlers,
} = useConfirmDeleteKyouView({ props, emits })
</script>
