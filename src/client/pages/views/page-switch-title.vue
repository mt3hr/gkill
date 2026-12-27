<template>
    <!-- 上のバーの題名。押すと画面切替のメニューが開く。▾ が無いと、題名が押せることに気づけない -->
    <v-menu v-model="is_menu_open" location="bottom start">
        <template v-slot:activator="{ props: menu_props }">
            <!-- 説明はメニューと同じ位置に出るので、開いている間は出さない（先頭の項目に重なる） -->
            <v-tooltip :text="i18n.global.t('SWITCH_PAGE_TITLE')" location="bottom start" :disabled="is_menu_open">
                <template v-slot:activator="{ props: tooltip_props }">
                    <button type="button" class="page_switch_title" v-bind="mergeProps(menu_props, tooltip_props)">
                        <span class="page_switch_title_text">{{ title }}</span>
                        <v-icon class="page_switch_title_arrow" size="small" icon="mdi-menu-down" />
                    </button>
                </template>
            </v-tooltip>
        </template>
        <v-list>
            <!-- @click は行に付ける（gkill-page-list.ts のコメント） -->
            <v-list-item :key="page.page_name" :value="page.page_name" v-for="page in gkill_page_list"
                @click="emits('requested_navigate_page', page.page_name)">
                <v-list-item-title>{{ page.app_name }}</v-list-item-title>
            </v-list-item>
        </v-list>
    </v-menu>
</template>

<script lang="ts" setup>
import { mergeProps, ref } from 'vue'
import { i18n } from '@/i18n'
import { gkill_page_list } from '@/classes/gkill-page-list'

defineProps<{ title: string }>()
const emits = defineEmits<{ (e: 'requested_navigate_page', page_name: string): void }>()

const is_menu_open = ref(false)
</script>

<style lang="css" scoped>
/* 題名の欄の幅いっぱいを押せるようにする。幅が足りないときは文字のほうを省略し、▾ は必ず見せる */
.page_switch_title {
    display: flex;
    align-items: center;
    width: 100%;
    /* ブラウザ標準のボタンの見た目（灰色の地・枠・余白）を消す */
    appearance: none;
    padding: 0;
    border: 0;
    background: none;
    color: inherit;
    font: inherit;
    letter-spacing: inherit;
    text-align: start;
    cursor: pointer;
}

.page_switch_title_text {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
}

.page_switch_title_arrow {
    flex: none;
}
</style>
