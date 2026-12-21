<template>
    <div v-for="(text, index) in cloned_text.attached_histories" :key="text.update_time.getTime()">
        <TextView class="text_history"
            :application_config="application_config" :gkill_api="gkill_api" :text="text" :kyou="kyou"
            :highlight_targets="highlight_targets"
             :enable_context_menu="enable_context_menu"
            :enable_dialog="enable_dialog" v-on="crudRelayHandlers" />
        <v-tooltip v-if="index === 0" activator="parent" :text="i18n.global.t('TOOLTIP_LATEST_HISTORY')" />
    </div>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import type { KyouViewEmits } from './kyou-view-emits'
import type { TextHistoriesViewProps } from './text-histories-view-props'
import TextView from './text-view.vue'
import { useTextHistoriesView } from '@/classes/use-text-histories-view'
import { build_kyou_view_relay } from '@/classes/kyou-view-relay'

const props = defineProps<TextHistoriesViewProps>()
const emits = defineEmits<KyouViewEmits>()

const crudRelayHandlers = build_kyou_view_relay(emits)

const {
    cloned_text,
} = useTextHistoriesView({ props, emits })
</script>
<style lang="css">
.text_history .highlighted_text,
.text_history .text {
    width: 400px;
}
</style>
