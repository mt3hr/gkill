<template>
    <v-card elevation="0" @contextmenu.prevent="show_context_menu" :width="width" :height="height">
        <table>
            <tbody>
                <tr>
                    <td>
                        <div class="urlog_title">{{ kyou.typed_urlog?.title }}</div>
                    </td>
                </tr>
            </tbody>
        </table>
        <table>
            <tbody>
                <tr>
                    <td class="urlog_favicon_cell">
                        <img v-if="kyou.typed_urlog" class="urlog_favicon" :src="favicon_src" />
                    </td>
                    <td>
                        <a v-if="kyou.typed_urlog && openable_url" :href="openable_url" target="_blank" rel="noopener noreferrer"
                            @click="open_urlog_link" class="urlog_url" :title="kyou.typed_urlog.url">{{
                                display_url }}</a>
                        <span v-else-if="kyou.typed_urlog" class="urlog_url" :title="kyou.typed_urlog.url">{{ display_url }}</span>
                    </td>
                </tr>
            </tbody>
        </table>
        <table>
            <tbody>
                <tr>
                    <td v-if="has_thumbnail" class="urlog_thumbnail_cell">
                        <img class="urlog_thumbnail" :src="thumbnail_src" />
                    </td>
                    <td>
                        <div v-if="kyou.typed_urlog" class="urlog_description"
                            :class="{ urlog_description_in_list: is_fixed_height(height) }"><LinkifiedText :text="kyou.typed_urlog.description" /></div>
                    </td>
                </tr>
            </tbody>
        </table>
        <URLogContextMenu :application_config="application_config" :gkill_api="gkill_api"
            :highlight_targets="highlight_targets" :kyou="kyou" ref="context_menu"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers"
            />
    </v-card>
</template>
<script setup lang="ts">
import type { URLogViewProps } from './ur-log-view-props'
import type { KyouViewEmits } from './kyou-view-emits'
import URLogContextMenu from './ur-log-context-menu.vue'
import LinkifiedText from './linkified-text.vue'
import { useURLogView } from '@/classes/use-ur-log-view'
import { is_fixed_height } from '@/classes/kyou-row-height'

const props = defineProps<URLogViewProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    context_menu,
    favicon_src,
    thumbnail_src,
    has_thumbnail,
    openable_url,
    display_url,
    show_context_menu,
    open_urlog_link,
    crudRelayHandlers,
} = useURLogView({ props, emits })

defineExpose({ show_context_menu })
</script>

<style lang="css" scoped>
table {
    width: 100%;
    table-layout: fixed;
}

.urlog_title {
    overflow-wrap: anywhere;
}

.urlog_favicon {
    height: 20px;
    min-height: 20px;
    max-height: 20px;
    width: 20px;
    min-width: 20px;
    max-width: 20px;
    object-fit: cover;
}

.urlog_thumbnail {
    height: 75px;
    min-height: 75px;
    max-height: 75px;
    width: 75px;
    min-width: 75px;
    max-width: 75px;
    object-fit: cover;
}

.urlog_url {
    overflow-wrap: anywhere;
    display: block;
}

.urlog_favicon_cell {
    width: 28px;
}

.urlog_thumbnail_cell {
    width: 83px;
    vertical-align: top;
}

/* 詳細・ダイアログでは説明を全部出す */
.urlog_description {
    overflow-wrap: anywhere;
}

/* 一覧の行は高さが固定なので、サムネイルと同じ高さに収める */
.urlog_description_in_list {
    height: 75px;
    min-height: 75px;
    max-height: 75px;
    overflow: hidden;
    display: -webkit-box;
    -webkit-box-orient: vertical;
    -webkit-line-clamp: 3;
}
</style>