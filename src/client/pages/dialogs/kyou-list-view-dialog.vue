<template>
    <Teleport to="body" v-if="is_show_dialog" >
        <div class="gkill-float-scrim" :class="ui.isTransparent.value ? 'is-transparent' : ''" />

        <div :ref="ui.containerRef" :style="ui.fixedStyle.value" class="gkill-floating-dialog kyou-list-view-dialog"
            :class="ui.isTransparent.value ? 'is-transparent' : ''">
            <div class="gkill-floating-dialog__header pa-0 ma-0" @mousedown="ui.onHeaderPointerDown"
                @touchstart="ui.onHeaderPointerDown">
                <v-btn v-if="can_go_back" size="small" class="rounded-sm mx-auto kyou_list_view_dialog_back" icon
                    :aria-label="i18n.global.t('BACK_TITLE')" @click.prevent="go_back?.()" hide-details :color="'primary'"
                    variant="flat">
                    <v-icon>mdi-arrow-left</v-icon>
                </v-btn>
                <div class="gkill-floating-dialog__title"></div>
                <div class="gkill-floating-dialog__spacer"></div>
                <v-checkbox v-model="ui.isTransparent.value" color="white" size="small" variant="flat"
                    :label="i18n.global.t('TRANSPARENT_TITLE')" hide-details />
                <v-btn size="small" class="rounded-sm mx-auto" icon @click.prevent="hide" hide-details :color="'primary'" variant="flat">
          <v-icon>mdi-close</v-icon>
        </v-btn>
            </div>

            <div class="gkill-floating-dialog__body">

                <!-- 件数表示以外の残り全部を占める。basis 0 + grow 1 で body の高さからそのまま決まる -->
                <v-card v-if="is_show_dialog" class="kyou_list_view_dialog_view pa-2" style="flex: 1 1 0; min-height: 0; width: 100%;"
                    ref="list_card_ref">
                    <KyouListView :kyou_height="180" :width="view_width" :list_height="view_height"
                        :application_config="application_config" :gkill_api="gkill_api" :matched_kyous="model_value!"
                        :query="list_query" :semantic_locations="semantic_locations" :is_focused_list="true"
                        :closable="false" :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog"
                        :is_readonly_mi_check="true" :show_checkbox="true" :show_footer="false"
                        :is_show_doc_image_toggle_button="true" :is_show_arrow_button="true" :show_content_only="false"
                        :show_timeis_playing_end_button="false" :show_rep_name="show_rep_name"
                        :force_show_latest_kyou_info="force_show_latest_kyou_info"
                        ref="kyou_list_view" @scroll_list="(top: number) => emits('scroll_list', top)" v-on="crudRelayHandlers" />
                </v-card>
                <!-- App.vue の .gkill-floating-dialog__body .v-card が flex: 1 1 auto を与えるので、
                     flex-shrink だけ 0 にすると grow が残り、件数表示がKyouListViewと領域を半分ずつ分け合ってしまう。
                     件数表示は必要な高さだけ取り、残りは全部KyouListViewに渡す -->
                <v-card variant="text" :ripple="false" :link="false" class="px-2" style="flex: 0 0 auto;">
                    <v-row no-gutters>
                        <v-col v-if="model_value && model_value.length" cols="auto" class="py-3">
                            {{ model_value.length }}{{ i18n.global.t("N_COUNT_ITEMS_TITLE") }}
                        </v-col>
                        <v-col v-else-if="empty_message" cols="auto" class="py-3 text-grey">
                            {{ empty_message }}
                        </v-col>
                        <v-spacer />
                    </v-row>
                </v-card>
            </div>
        </div>
    </Teleport>

    <!-- このダイアログの中から開くrykvダイアログは、ページ最上位ではなくここでホストする。
         上へ持ち上げるとタグ追加等の requested_reload_kyou がページにしか届かず、
         このリストに戻ってこない（Vueのイベントは上方向にしか流れない）。
         Teleportの外に置くのは、中に入れるとリストダイアログを閉じた瞬間に
         子ダイアログが強制unmountされ、ダイアログ履歴の巻き戻しと競合するため。
         dialogs が空なら v-for は0回なのでDOMは一切生まない -->
    <RykvDialogHost :application_config="application_config" :gkill_api="gkill_api" :dialogs="opened_dialogs"
        :enable_context_menu="enable_context_menu" :enable_dialog="enable_dialog" v-on="dialogHostHandlers" />
</template>
<script setup lang="ts">
import KyouListView from '../views/kyou-list-view.vue';
import RykvDialogHost from '../views/rykv-dialog-host.vue';
import type { Kyou } from '@/classes/datas/kyou';
import type { KyouListViewDialogProps } from './kyou-list-view-dialog-props';
import type { KyouListViewDialogEmits } from './kyou-list-view-dialog-emits';
import { useKyouListViewDialog } from '@/classes/use-kyou-list-view-dialog';
import { i18n } from '@/i18n'

// ルートが Teleport と RykvDialogHost の2つになるので、props に無い属性
// (kyou_height / width 等。中の KyouListView 用に呼び出し元が付けている) の
// 自動継承ができず警告になる。元々どこにも当てていない属性なので継承を切る
defineOptions({ inheritAttrs: false })
const props = defineProps<KyouListViewDialogProps>()
const model_value = defineModel<Array<Kyou>>()
const emits = defineEmits<KyouListViewDialogEmits>()
const { is_show_dialog, list_query, opened_dialogs, show, hide, crudRelayHandlers, dialogHostHandlers, ui, list_card_ref, kyou_list_view, view_width, view_height } = useKyouListViewDialog({ props, emits, model_value })

defineExpose({ show, hide, kyou_list_view })
</script>

<style scoped lang="css">
.kyou_list_view_dialog_view,
.kyou_list_view_dialog {
    overflow-y: hidden !important;
}

.kyou_detail_view,
.kyou_list_view,
.v-dialog .v-card {
    overflow-y: hidden !important;
}

.kyou_list_view_dialog_view :deep(.kyou_list_view) {
    width: 100% !important;
}

/* App.vue の .gkill-floating-dialog__body .v-card { overflow: auto } が
   リスト内の各Kyouのカードにも当たり、1件ずつが縦スクロールしてしまうのを打ち消す。
   display:flex/column はそのまま残す (mi-re-kyou-view の .mirekyou_card が前提にしている) */
.kyou_list_view_dialog_view :deep(.kyou_in_list .v-card) {
    overflow: hidden !important;
    flex: 0 0 auto;
}

/* 各Kyouは v-card の width 属性で px 指定されるが、スクロールバーの有無で
   スクロールコンテナの内寸は変わる。CSSで100%にして常に幅いっぱいにする */
.kyou_list_view_dialog_view :deep(.kyou_in_list),
.kyou_list_view_dialog_view :deep(.kyou_in_list > *),
.kyou_list_view_dialog_view :deep(.kyou_in_list .v-card) {
    width: 100% !important;
    max-width: 100% !important;
}
</style>

<style lang="css">
/* Teleport 先では data-v-xxx が付かないため非スコープで定義 */
/* 未リサイズ時も高さを確定させる。高さがコンテンツ依存だとリストの実寸が測れない */
.kyou-list-view-dialog:not(.is-user-resized) {
    width: min(900px, 92vw);
    max-width: 92vw;
    height: 85vh;
}

.kyou-list-view-dialog:not(.is-user-resized) .gkill-floating-dialog__body {
    width: 100%;
    max-width: none;
    max-height: none;
    flex: 1 1 auto;
    min-height: 0;
}

/* App.vue の is-user-resized 用ルールには min-height: 0 が無く、body が縮まない */
.kyou-list-view-dialog.is-user-resized .gkill-floating-dialog__body {
    max-height: none;
    min-height: 0;
}
</style>
