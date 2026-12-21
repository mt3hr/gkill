<template>
    <v-menu v-model="is_show" :target="menu_target" location="bottom start">
        <v-list class="gkill_context_menu_list">
            <v-list-group v-if="tag_history.length > 0">
                <template v-slot:activator="{ props: activatorProps }">
                    <v-list-item v-bind="activatorProps" @click.stop>
                        <v-list-item-title>{{ i18n.global.t("ADD_TAG_FROM_HISTORY_TITLE") }}</v-list-item-title>
                    </v-list-item>
                </template>
                <v-list-item v-for="(history_tag, index) in tag_history" :key="index"
                    @click="add_tag_from_history(history_tag)" :disabled="is_requested_submit">
                    <v-list-item-title>{{ history_tag }}</v-list-item-title>
                </v-list-item>
            </v-list-group>
            <v-list-item @click="show_add_tag_dialog()">
                <v-list-item-title>{{ i18n.global.t("ADD_TAG_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="show_add_text_dialog()">
                <v-list-item-title>{{ i18n.global.t("ADD_TEXT_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="show_confirm_rekyou_dialog()">
                <v-list-item-title>{{ i18n.global.t("REKYOU_TITLE") }}</v-list-item-title>
                <v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_REKYOU')" />
            </v-list-item>
            <v-list-item @click="show_add_mi_re_kyou_dialog()">
                <v-list-item-title>{{ i18n.global.t("ADD_MI_REKYOU_TITLE") }}</v-list-item-title>
                <v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_ADD_MI_REKYOU')" />
            </v-list-item>
            <v-list-item @click="show_add_notification_dialog()">
                <v-list-item-title>{{ i18n.global.t("ADD_NOTIFICATION_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="show_edit_idf_kyou_dialog()">
                <v-list-item-title>{{ i18n.global.t("EDIT_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="show_kyou_histories_dialog()">
                <v-list-item-title>{{ i18n.global.t("KYOU_HISTORIES_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item v-if="is_similar_search_usable(application_config)"
                @click="emits('requested_open_rykv_dialog', 'similar_kyous', kyou)">
                <v-list-item-title>{{ i18n.global.t("FIND_SIMILAR_KYOUS_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="copy_content()">
                <v-list-item-title>{{ i18n.global.t("COPY_CONTENT_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="copy_id()">
                <v-list-item-title>{{ i18n.global.t("COPY_ID_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item v-if="kyou.typed_idf_kyou && kyou.typed_idf_kyou.is_zip" @click="show_browse_zip_contents_dialog()">
                <v-list-item-title>{{ i18n.global.t("BROWSE_ZIP_CONTENTS_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item v-if="application_config.session_is_local" @click="open_folder()">
                <v-list-item-title>{{ i18n.global.t("OPEN_FOLDER_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item v-if="application_config.session_is_local" @click="open_file()">
                <v-list-item-title>{{ i18n.global.t("OPEN_FILE_TITLE") }}</v-list-item-title>
            </v-list-item>
            <v-list-item @click="show_confirm_delete_kyou_dialog()">
                <v-list-item-title>{{ i18n.global.t("DELETE_TITLE") }}</v-list-item-title>
            </v-list-item>
        </v-list>
    </v-menu>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import { is_similar_search_usable } from '@/classes/semantic-text-fallback'
import type { IDFKyouContextMenuProps } from './idf-kyou-context-menu-props'
import type { KyouViewEmits } from './kyou-view-emits'
import { useIDFKyouContextMenu } from '@/classes/use-idf-kyou-context-menu'

const props = defineProps<IDFKyouContextMenuProps>()
const emits = defineEmits<KyouViewEmits>()

const {
    // State
    is_show,
    is_requested_submit,
    tag_history,
    menu_target,

    // Business logic
    show,
    copy_content,
    copy_id,
    show_edit_idf_kyou_dialog,
    show_add_tag_dialog,
    show_add_text_dialog,
    show_add_notification_dialog,
    show_confirm_delete_kyou_dialog,
    show_confirm_rekyou_dialog,
    show_add_mi_re_kyou_dialog,
    show_kyou_histories_dialog,
    open_folder,
    open_file,
    add_tag_from_history,
    show_browse_zip_contents_dialog,
} = useIDFKyouContextMenu({ props, emits })

defineExpose({ show })
</script>
