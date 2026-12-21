<template>
    <span v-if="timeis_kyou.typed_timeis" :class="playing_class"
        @contextmenu.prevent="async (e: PointerEvent) => show_context_menu(e)"
        @dblclick.stop.prevent="show_kyou_dialog">
        <span class="playing_label">{{ timeis_kyou.typed_timeis.title }}</span>
    </span>
    <AttachedTimeIsPlayingContextMenu :application_config="application_config" :gkill_api="gkill_api" :target_kyou="kyou"
        v-if="timeis_kyou.typed_timeis" :timeis_kyou="timeis_kyou"
        :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog" :highlight_targets="highlight_targets"
        v-on="crudRelayHandlers"
        ref="context_menu" />
</template>
<script setup lang="ts">
import type { AttachedTimeIsPlayingProps } from './attached-time-is-playing-props'
import type { KyouViewEmits } from './kyou-view-emits'
import AttachedTimeIsPlayingContextMenu from './attached-time-is-playing-context-menu.vue'
import { useAttachedTimeIsPlaying } from '@/classes/use-attached-time-is-playing'

const props = defineProps<AttachedTimeIsPlayingProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // Template refs
    context_menu,

    // State
    playing_class,

    // Methods used in template
    show_context_menu,
    show_kyou_dialog,
    // Event relay objects
    crudRelayHandlers,
} = useAttachedTimeIsPlaying({ props, emits })
</script>
<style scoped>
/* 形は ◀[本文]▶ (本文が空ならひし形)。左右の三角は擬似要素のborderで作る。
   従来は「親全体をタグの色で塗り、三角の切り欠きをテーマ背景色で上塗りする」
   作りだったため、切り欠きがダークテーマでは黒く、ハイライト(緑)の上でも
   そこだけ黒く見えていた。親は透過にして本文(.playing_label)だけを塗ることで、
   切り欠きを本当に透明にする。三角の寸法は従来のまま。 */
.playing,
.highlighted_playing {
    /* タグとの合わせ */
    position: relative;
    display: inline-flex;
    border: solid transparent 2px;
    border-left: 0px;
    color: rgb(var(--v-theme-tag-text));
    cursor: pointer;
    font-size: small;
    background: transparent;
}

.playing::after,
.highlighted_playing::after,
.playing::before,
.highlighted_playing::before {
    content: "";
    background: transparent;
    border-top: 9.5px solid transparent;
    border-bottom: 9.5px solid transparent;
}

.playing .playing_label {
    background: rgb(var(--v-theme-tag-background));
}

.playing::after {
    border-left: 10px solid rgb(var(--v-theme-tag-background));
}

.playing::before {
    border-right: 10px solid rgb(var(--v-theme-tag-background));
}

/* 選択時は塗りがハイライト色になり親(緑)と同じ色になって形が見えなくなるので、
   通常時の塗り色で輪郭を描く。ひし形は矩形のborderではなぞれないため、
   レイアウトに影響しないfilterで形に沿って縁取る(サイズ不変) */
.highlighted_playing {
    color: #0000ff;
    filter: drop-shadow(1px 0 0 rgb(var(--v-theme-tag-background))) drop-shadow(-1px 0 0 rgb(var(--v-theme-tag-background))) drop-shadow(0 1px 0 rgb(var(--v-theme-tag-background))) drop-shadow(0 -1px 0 rgb(var(--v-theme-tag-background)));
}

.highlighted_playing .playing_label {
    background: rgb(var(--v-theme-highlight));
}

.highlighted_playing::after {
    border-left: 10px solid rgb(var(--v-theme-highlight));
}

.highlighted_playing::before {
    border-right: 10px solid rgb(var(--v-theme-highlight));
}
</style>
