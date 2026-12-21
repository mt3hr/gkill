<template>
    <v-card class="pa-2" variant="flat">
        <v-text-field v-model="title" :label="i18n.global.t('DNOTE_TITLE_TITLE')" />
        <v-text-field v-model="prefix" :label="i18n.global.t('DNOTE_PREFIX_TITLE')" />
        <v-text-field v-model="suffix" :label="i18n.global.t('DNOTE_SUFFIX_TITLE')" />
        <v-select v-model="aggregate_target" :items="aggregate_targets" item-title="label" item-value="value"
            :label="i18n.global.t('DNOTE_AGGREGATE_TARGET')"></v-select>
        <v-select v-model="key_getter" :items="key_getters" item-title="label" item-value="value"
            :label="i18n.global.t('DNOTE_LIST_KEY')"></v-select>
        <v-select v-model="sort_target" :items="sort_targets" item-title="label" item-value="value"
            :label="i18n.global.t('DNOTE_LIST_SORT_TARGET')"></v-select>
        <v-select v-model="sort_order" :items="sort_orders" item-title="label" item-value="value"
            :label="i18n.global.t('DNOTE_LIST_SORT_ORDER')"></v-select>
        <PredicateGroup v-model="root_predicate" :is_root="true" />
        <v-row class="pa-0 ma-0 flex-row-reverse gkill-dialog-actions">
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="primary" @click="() => save()">{{ i18n.global.t("SAVE_TITLE") }}</v-btn>
            </v-col>
            <v-spacer />
            <v-col cols="auto" class="pa-0 ma-0">
                <v-btn dark color="secondary" @click="reset()">{{ i18n.global.t("RESET_TITLE") }}<v-tooltip activator="parent" :text="i18n.global.t('TOOLTIP_RESET_ALL')" /></v-btn>
            </v-col>
        </v-row>
    </v-card>
</template>

<script setup lang="ts">
import { i18n } from '@/i18n'
import PredicateGroup from './edit-dnote-predicate-group.vue'
import type EditDnoteListViewEmits from './edit-dnote-list-view-emits'
import type EditDnoteListViewProps from './edit-dnote-list-view-props'
import { useEditDnoteListView } from '@/classes/use-edit-dnote-list-view'

const props = defineProps<EditDnoteListViewProps>()
const emits = defineEmits<EditDnoteListViewEmits>()

const {
    title,
    prefix,
    suffix,
    root_predicate,
    aggregate_targets,
    aggregate_target,
    key_getters,
    key_getter,
    sort_targets,
    sort_target,
    sort_orders,
    sort_order,
    reset,
    save,
} = useEditDnoteListView({ props, emits })
</script>
