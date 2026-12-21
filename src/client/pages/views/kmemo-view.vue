<template>
    <v-card elevation="0" @contextmenu.prevent="show_context_menu" :width="width" :height="height">
        <div v-if="kyou.typed_kmemo" ref="text_content" class="kmemo_text_content"
            :class="{ kmemo_text_content_clamped: max_lines !== null }" :style="{ '-webkit-line-clamp': max_lines ?? 'unset' }"><LinkifiedText :text="kyou.typed_kmemo.content" /></div>
        <KmemoContextMenu :application_config="application_config" :gkill_api="gkill_api"
            :highlight_targets="highlight_targets" :kyou="kyou"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers"
            ref="context_menu" />
    </v-card>
</template>
<script setup lang="ts">
import KmemoContextMenu from './kmemo-context-menu.vue'
import LinkifiedText from './linkified-text.vue'
import type { KmemoViewProps } from './kmemo-view-props.ts'
import type { KyouViewEmits } from './kyou-view-emits'
import { useKmemoView } from '@/classes/use-kmemo-view'

const props = defineProps<KmemoViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    context_menu,
    text_content,
    max_lines,
    show_context_menu,
    crudRelayHandlers,
} = useKmemoView({ props, emits })

defineExpose({ show_context_menu })
</script>

<style lang="css" scoped>
.kmemo_text_content {
    white-space: pre-line;
    overflow-wrap: anywhere;
}

/* 一覧の行に収まらない本文は、収まる最後の行の終わりに続きの記号を出す（use-clamp-text-to-row.ts） */
.kmemo_text_content_clamped {
    display: -webkit-box;
    -webkit-box-orient: vertical;
    overflow: hidden;
}
</style>
