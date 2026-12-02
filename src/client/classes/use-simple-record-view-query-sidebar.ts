'use strict'

import { ref, watch, type Ref } from 'vue'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { SimpleRecordViewQuerySidebarProps } from '@/pages/views/simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from '@/pages/views/simple-record-view-query-sidebar-emits'
import type { SimpleRecordViewCondition } from '@/classes/simple-record-view-query'
import type { ComponentRef } from '@/classes/component-ref'
import { CheckState } from '@/pages/views/check-state'
import { apply_check_state_to_struct } from '@/classes/foldable-struct-check'

/**
 * 記録ビューの検索条件サイドバー（タグとワードだけ）。
 *
 * rykv のサイドバー（`use-rykv-query-editor-side-bar.ts`）とは別物で、列の機構とのやり取り
 * （query_id の引き継ぎ・props 同期の残響の抑止）を一切持たない。条件は自分で持ち、
 * 変わるたびに `requested_search` で丸ごと上げる。親はそれを条件に検索し直すだけ。
 *
 * タグツリーは設定のツリー（`tag_struct`）を複製して描く。**初期はどれもチェックしない** ――
 * 何もチェックしていなければ絞らない（`build_simple_record_view_query` が `tags = null` にする）。
 * 設定の「初期チェック」（`check_when_inited`）は rykv の既定の条件のためのもので、ここでは見ない。
 */
export function useSimpleRecordViewQuerySidebar(options: {
    props: SimpleRecordViewQuerySidebarProps,
    emits: SimpleRecordViewQuerySidebarEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const foldable_struct = ref<ComponentRef | null>(null)

    // ── State refs ──
    const cloned_application_config: Ref<ApplicationConfig> = ref(props.application_config.clone())
    const checked_tags: Ref<Array<string>> = ref([])
    const keywords: Ref<string> = ref('')

    // ── Internal helpers ──
    // 複製したツリーへ、いま選んでいるタグだけを書き戻す（ほかは全部外す）
    function rebuild_tag_struct(): void {
        cloned_application_config.value = props.application_config.clone()
        apply_check_state_to_struct(cloned_application_config.value.tag_struct, checked_tags.value, CheckState.checked, true)
        foldable_struct.value?.update_check()
    }

    function collect_checked_tags(): Array<string> {
        // 入れ物（ルート・フォルダ）は get_selected_items が除く。key をそのまま条件に流してよい
        const items = foldable_struct.value?.get_selected_items() as Array<string> | undefined
        return items ? items.concat() : []
    }

    function current_condition(): SimpleRecordViewCondition {
        return { tags: checked_tags.value.concat(), keywords: keywords.value ?? '' }
    }

    function emit_search(): void {
        emits('requested_search', current_condition())
    }

    function apply_tag_check(items: Array<string>, is_checked: CheckState, pre_uncheck_all: boolean): void {
        apply_check_state_to_struct(cloned_application_config.value.tag_struct, items, is_checked, pre_uncheck_all)
        foldable_struct.value?.update_check()
        const next_tags = collect_checked_tags()
        if (next_tags.length === checked_tags.value.length && next_tags.every((tag, index) => tag === checked_tags.value[index])) {
            return
        }
        checked_tags.value = next_tags
        emit_search()
    }

    // ── Watchers ──
    // タグを足すとページがタグツリーを差し替える。選んでいるタグは保ったまま描き直す（検索はしない）
    watch(() => props.application_config.tag_struct, () => rebuild_tag_struct())

    // ── Initialization ──
    rebuild_tag_struct()

    // ── Template event handlers ──
    // 名前を押した: そのタグ（フォルダならその中身）だけを選ぶ
    function onClickedItems(_e: MouseEvent, items: Array<string>, is_checked: CheckState): void {
        apply_tag_check(items, is_checked, true)
    }

    // チェックボックスを押した: そのタグだけを付け外しする
    function onRequestedUpdateCheckState(items: Array<string>, is_checked: CheckState): void {
        apply_tag_check(items, is_checked, false)
    }

    function onSubmitKeywords(): void {
        emit_search()
    }

    function onClearKeywords(): void {
        keywords.value = ''
        emit_search()
    }

    function clear_condition(): void {
        checked_tags.value = []
        keywords.value = ''
        rebuild_tag_struct()
        emit_search()
    }

    // ── Return ──
    return {
        // Template refs
        foldable_struct,

        // State
        cloned_application_config,
        checked_tags,
        keywords,

        // Template event handlers
        onClickedItems,
        onRequestedUpdateCheckState,
        onSubmitKeywords,
        onClearKeywords,
        clear_condition,

        // Exposed methods
        current_condition,
    }
}
