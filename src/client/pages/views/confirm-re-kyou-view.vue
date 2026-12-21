<template>
    <v-card variant="flat" class="pa-2">
        <v-card-title>
            <v-row class="pa-0 ma-0">
                <v-col cols="auto" class="pa-0 ma-0">
                    <span>{{ i18n.global.t("REKYOU_TITLE") }}</span>
                </v-col>
                <v-spacer />
                <v-col cols="auto" class="pa-0 ma-0">
                    <v-checkbox v-model="show_kyou" :readonly="is_requested_submit" hide-details
                        color="primary">
                        <template v-slot:label>{{ i18n.global.t('SHOW_TARGET_KYOU_TITLE') }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_SHOW_TARGET_KYOU')" /></template>
                    </v-checkbox>
                </v-col>
            </v-row>
        </v-card-title>
        <EditKyouTagsView :application_config="application_config" :gkill_api="gkill_api" :kyou="null"
            :is_readonly="is_requested_submit" ref="kyou_tags_view" v-on="crudRelayHandlers" />
        <!-- 任意の一言。リポストに付くテキストとして保存する -->
        <v-textarea v-model="rekyou_comment" class="rekyou_comment" :label="i18n.global.t('REKYOU_COMMENT_TITLE')"
            :readonly="is_requested_submit" rows="2" auto-grow hide-details density="compact" />
        <v-row class="pa-0 ma-0 gkill-dialog-actions">
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="rekyou()" :disabled="is_requested_submit">{{
                    i18n.global.t('REKYOU_TITLE') }}</v-btn>
            </v-col>
        </v-row>
        <ConfirmUnknownTagDialog :unknown_tags="unknown_tags" :is_requested_submit="is_requested_submit"
            @requested_confirm="confirm_rekyou()" @requested_cancel="cancel_rekyou()"
            ref="confirm_unknown_tag_dialog" />
        <v-card v-if="show_kyou">
            <KyouView :application_config="application_config" :gkill_api="gkill_api" :is_image_request_to_thumb_size="false"
                :highlight_targets="[kyou.generate_info_identifier()]" :is_image_view="false" :kyou="kyou"
                :show_checkbox="false" :show_content_only="false"
                :show_mi_create_time="true" :show_mi_estimate_end_time="true" :show_mi_estimate_start_time="true"
                :show_mi_limit_time="true" :show_timeis_elapsed_time="true" :show_timeis_playing_end_button="false"
                :height="'unset'" :width="'100%'" :enable_context_menu="enable_context_menu"
                :enable_dialog="enable_dialog" :is_readonly_mi_check="true" :show_attached_timeis="true"
                :show_rep_name="true" :force_show_latest_kyou_info="true" :show_update_time="false"
                :show_related_time="true" :show_attached_tags="true" :show_attached_texts="true"
                :show_attached_notifications="true"
                v-on="crudRelayHandlers" />
        </v-card>
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { ConfirmReKyouViewProps } from './confirm-re-kyou-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import KyouView from './kyou-view.vue'
import EditKyouTagsView from './edit-kyou-tags-view.vue'
import ConfirmUnknownTagDialog from '../dialogs/confirm-unknown-tag-dialog.vue'
import { useConfirmReKyouView } from '@/classes/use-confirm-re-kyou-view'

const props = defineProps<ConfirmReKyouViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    kyou_tags_view,
    confirm_unknown_tag_dialog,
    unknown_tags,
    cancel_rekyou,
    confirm_rekyou,
    is_requested_submit,
    show_kyou,
    rekyou_comment,
    rekyou,
    crudRelayHandlers,
} = useConfirmReKyouView({ props, emits })
</script>
