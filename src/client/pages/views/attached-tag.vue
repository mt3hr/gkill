<template>
    <span class="tag_wrap">
        <span :class="tag_class" @contextmenu.prevent="async (e: PointerEvent) => show_context_menu(e)">
            {{ tag.tag }}
        </span>
        <AttachedTagContextMenu :application_config="application_config" :gkill_api="gkill_api" :tag="tag" :kyou="kyou"
            :highlight_targets="highlight_targets"
            :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
            v-on="crudRelayHandlers"
            ref="context_menu" />
    </span>
</template>
<script setup lang="ts">
import type { AttachedTagProps } from './attached-tag-props'
import type { KyouViewEmits } from './kyou-view-emits'
import AttachedTagContextMenu from './attached-tag-context-menu.vue'
import { useAttachedTag } from '@/classes/use-attached-tag'

const props = defineProps<AttachedTagProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    context_menu,
    tag_class,
    show_context_menu,
    crudRelayHandlers,
} = useAttachedTag({ props, emits })
</script>
<style lang="css" scoped>
/* 枠はタグ同士の間隔を空けるためだけのもの。
   テーマ背景色で塗るとハイライト(緑)やカード面の上でそこだけ黒く見えるので透明にする */
.tag,
.highlighted_tag {
    border: solid transparent 2px;
    border-left: 0px;
    color: rgb(var(--v-theme-tag-text));
    padding: 0 6px 0 2px;
    font-size: small;
    border-radius: 0 1em 1em 0;
    display: inline-flex;
}

.tag {
    background: rgb(var(--v-theme-tag-background));
}

/* 選択時は塗りがハイライト色になり親(緑)と同じ色になって形が見えなくなるので、
   通常時の塗り色で輪郭を描く。左端はborder-left:0で枠が無いため、
   レイアウトに影響しないfilterで形に沿って縁取る(サイズ不変) */
.highlighted_tag {
    color: #0000ff;
    background: rgb(var(--v-theme-highlight));
    filter: drop-shadow(1px 0 0 rgb(var(--v-theme-tag-background))) drop-shadow(-1px 0 0 rgb(var(--v-theme-tag-background))) drop-shadow(0 1px 0 rgb(var(--v-theme-tag-background))) drop-shadow(0 -1px 0 rgb(var(--v-theme-tag-background)));
}

/* タグ左端のパンチホール。穴に見せるため、常に背後の色と同じにする。
   通常時の背後はテーマ背景色、選択時の背後はハイライト色(親が緑になる)。 */
.tag::before,
.highlighted_tag::before {
    content: "・";
}

.tag::before {
    color: rgb(var(--v-theme-background));
}

.highlighted_tag::before {
    color: rgb(var(--v-theme-highlight));
}
</style>