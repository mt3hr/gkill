<template>
    <v-card>
        <v-card-title>
            {{ i18n.global.t("SHARE_KYOU_TITLE") }}
        </v-card-title>
        <div>{{ i18n.global.t("SHARE_KYOU_MESSAGE") }}</div>
        <div class="share_scope pa-2 mb-2">
            <div class="font-weight-bold">{{ i18n.global.t('SHARE_SCOPE_TITLE') }}</div>
            <ul class="share_scope_lines">
                <li v-for="line in share_scope_lines" :key="line">{{ line }}</li>
            </ul>
        </div>
        <v-text-field v-model="share_title" :label="i18n.global.t('SHARE_KYOU_TITLE_TITLE')" item-title="title"
            item-value="value" />
        <v-select v-model="view_type" :items="view_types" :label="i18n.global.t('SHARE_KYOU_VIEW_TYPE')" />
        <v-checkbox density="compact" hide-details v-model="is_share_time_only" :label="i18n.global.t('SHARE_KYOU_SHARE_TIME_ONLY')" />
        <v-checkbox density="compact" hide-details v-model="is_share_with_tags" :disabled="is_share_time_only" :label="i18n.global.t('SHARE_KYOU_SHARE_WITH_TAGS')" />
        <v-checkbox density="compact" hide-details v-model="is_share_with_texts" :disabled="is_share_time_only" :label="i18n.global.t('SHARE_KYOU_SHARE_WITH_TEXTS')" />
        <v-checkbox density="compact" hide-details v-model="is_share_with_timeiss" :disabled="is_share_time_only" :label="i18n.global.t('SHARE_KYOU_SHARE_WITH_TIMEISS')" />
        <v-checkbox density="compact" hide-details v-model="is_share_with_locations" :disabled="is_share_time_only" :label="i18n.global.t('SHARE_KYOU_SHARE_WITH_LOCATIONS')" />
        <v-row class="pa-0 ma-0 gkill-dialog-actions">
            <v-spacer />
            <v-col class="pa-0 ma-0 pr-2" cols="auto">
                <v-btn color="secondary" variant="flat" class="share_kyou_cancel_button"
                    @click="emits('requested_close_dialog')">{{ i18n.global.t("CANCEL_TITLE") }}</v-btn>
            </v-col>
            <v-col class="pa-0 ma-0" cols="auto">
                <v-btn dark color="primary" @click="share()">{{ i18n.global.t("OK_TITLE") }}</v-btn>
            </v-col>
        </v-row>
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { ShareKyousListViewEmits } from './share-kyou-view-emits'
import type { ShareKyousListViewProps } from './share-kyou-view-props'
import { useShareKyouView } from '@/classes/use-share-kyou-view'

const props = defineProps<ShareKyousListViewProps>()
const emits = defineEmits<ShareKyousListViewEmits>()

const {
    view_types,
    share_title,
    view_type,
    is_share_time_only,
    is_share_with_tags,
    is_share_with_texts,
    is_share_with_timeiss,
    is_share_with_locations,
    share_scope_lines,
    share,
} = useShareKyouView({ props, emits })
</script>
<style lang="css" scoped>
.share_scope {
    border: 1px solid rgb(var(--v-theme-primary));
    border-radius: 4px;
    font-size: small;
}

.share_scope_lines {
    padding-left: 1.5em;
    overflow-wrap: anywhere;
}
</style>
