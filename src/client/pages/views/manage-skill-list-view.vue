<template>
    <v-card variant="flat">
        <v-card-title>
            {{ i18n.global.t("SKILL_LIST_TITLE") }}
        </v-card-title>
        <v-row class="pa-0 ma-0">
            <v-col cols="auto" class="pa-0 ma-0">
                <!-- label で包んだ隠し input。ボタンを押すとファイル選択が開く（script 無しで済ませるため） -->
                <v-btn tag="label" dark color="primary" :loading="is_uploading" :disabled="is_uploading"
                    class="manage-skill-upload-button">
                    {{ i18n.global.t("SKILL_UPLOAD_TITLE") }}
                    <input type="file" accept=".zip,.skill,.md,application/zip,text/markdown" hidden
                        @change="(e: Event) => emits('selected_upload_file', e)" />
                </v-btn>
            </v-col>
        </v-row>
        <!-- 書き方が分からないままアップロードすると「先頭が正しくありません」としか返らないので、先に形を見せる。
             見本の中身は SKILL.md の書式そのものなので訳さない -->
        <div class="manage-skill-format pa-2">
            {{ i18n.global.t("SKILL_MANIFEST_FORMAT_MESSAGE") }}
            <pre class="manage-skill-format-example">---
name: my-skill
description: What this skill does and when to use it
---</pre>
        </div>
        <v-progress-linear v-if="is_loading" indeterminate color="primary" />
        <div v-if="!is_loading && skills.length === 0" class="pa-2">
            {{ i18n.global.t("SKILL_EMPTY_MESSAGE") }}
        </div>
        <!-- 列の多い表にすると、スマートフォンの幅で右端のボタンが切れて押せないので、1件ずつ縦に積む -->
        <div v-for="skill in skills" :key="skill.name" class="manage-skill-row pa-2">
            <div class="manage-skill-name">{{ skill.name }}</div>
            <div v-if="skill.invalid_reason !== ''" class="manage-skill-invalid">
                {{ i18n.global.t("SKILL_INVALID_TITLE") }}: {{ skill.invalid_reason }}
            </div>
            <div v-else class="manage-skill-description">{{ skill.description }}</div>
            <div class="manage-skill-meta">
                <span>{{ i18n.global.t("SKILL_UPDATED_TIME_TITLE") }}: {{ skill.updated_time ?
                    format_time(new Date(skill.updated_time)) : "" }}</span>
                <span>{{ i18n.global.t("SKILL_FILE_COUNT_TITLE") }}: {{ skill.file_count }}</span>
            </div>
            <div class="manage-skill-actions">
                <v-btn color="primary" size="small" @click="emits('requested_browse_skill', skill)">
                    {{ i18n.global.t("SKILL_VIEW_TITLE") }}
                </v-btn>
                <v-btn color="primary" size="small" @click="emits('requested_download_skill', skill)">
                    {{ i18n.global.t("ZIP_DOWNLOAD_LINK_TITLE") }}
                </v-btn>
                <v-btn dark color="secondary" size="small"
                    @click="emits('requested_show_confirm_delete_skill_dialog', skill)">
                    {{ i18n.global.t("DELETE_TITLE") }}
                </v-btn>
            </div>
        </div>
    </v-card>
</template>
<script lang="ts" setup>
import { i18n } from '@/i18n'
import { format_time } from '@/classes/format-date-time'
import type { ManageSkillListViewEmits } from './manage-skill-list-view-emits'
import type { ManageSkillListViewProps } from './manage-skill-list-view-props'

defineProps<ManageSkillListViewProps>()
const emits = defineEmits<ManageSkillListViewEmits>()
</script>
<style lang="css" scoped>
.manage-skill-row {
    border-top: 1px solid rgba(var(--v-border-color), var(--v-border-opacity));
}

.manage-skill-name {
    font-family: 'Consolas', 'Courier New', monospace;
    font-weight: bold;
    overflow-wrap: anywhere;
}

.manage-skill-description {
    overflow-wrap: anywhere;
}

.manage-skill-meta {
    display: flex;
    flex-wrap: wrap;
    gap: 0 1em;
    font-size: small;
    opacity: .8;
}

.manage-skill-actions {
    display: flex;
    flex-wrap: wrap;
    gap: 4px;
    padding-top: 4px;
}

.manage-skill-format-example {
    font-family: 'Consolas', 'Courier New', monospace;
    font-size: small;
    white-space: pre-wrap;
    padding: 8px;
    margin-top: 4px;
    background-color: rgba(var(--v-border-color), .08);
}

.manage-skill-invalid {
    color: rgb(var(--v-theme-error));
}
</style>
