'use strict'

import { computed, ref, watch, type Ref } from 'vue'
import type { ApplicationConfig } from '@/classes/datas/config/application-config'
import type { SimpleRecordViewQuerySidebarProps } from '@/pages/views/simple-record-view-query-sidebar-props'
import type { SimpleRecordViewQuerySidebarEmits } from '@/pages/views/simple-record-view-query-sidebar-emits'
import { default_simple_record_view_rep_types, default_simple_record_view_tags, type SimpleRecordViewCondition } from '@/classes/simple-record-view-query'
import type { ComponentRef } from '@/classes/component-ref'
import { CheckState } from '@/pages/views/check-state'
import { apply_check_state_to_struct } from '@/classes/foldable-struct-check'

/** 下端の「検索 / クリア」のバーの高さ（px）。rykv のサイドバー（use-rykv-query-editor-side-bar.ts）と同じ値 */
const SIDEBAR_FOOTER_MARGIN = 6
const SIDEBAR_FOOTER_HEIGHT = 36 + SIDEBAR_FOOTER_MARGIN

/**
 * 記録ビューの検索条件サイドバー（ワード・記録分類・タグだけ）。見た目は rykv のサイドバーの同じ節に揃える。
 *
 * rykv のサイドバー（`use-rykv-query-editor-side-bar.ts`）とは別物で、列の処理とのやり取り
 * （query_id の引き継ぎ・props 同期の直後に発生する余分なイベントの抑止）を一切持たない。条件は自分で持ち、
 * 変わるたびに `requested_search` で丸ごと上げる。親はそれを条件に検索し直すだけ。
 *
 * ツリーは設定のツリー（`tag_struct` / `rep_type_struct`）を複製して描く。
 * - **見出しの「キーワード」「記録分類」「タグ」は、デフォルトでは3つとも外れている**（開いたときも「クリア」したときも）。
 *   外れている節では絞らず、入力欄・ツリーを隠す（rykv の見出しと同じ）。中身は残り、付けるとそれで絞る
 * - **記録分類とタグのツリーは、設定の「初期チェック」から始める**（記録分類構造・タグ構造。rykv / mi のデフォルトと同じ）。「クリア」もそこへ戻す
 */
export function useSimpleRecordViewQuerySidebar(options: {
    props: SimpleRecordViewQuerySidebarProps,
    emits: SimpleRecordViewQuerySidebarEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const foldable_struct_tags = ref<ComponentRef | null>(null)
    const foldable_struct_rep_types = ref<ComponentRef | null>(null)

    // ── State refs ──
    const cloned_application_config: Ref<ApplicationConfig> = ref(props.application_config.clone())
    const checked_tags: Ref<Array<string>> = ref(default_simple_record_view_tags(props.application_config))
    const checked_rep_types: Ref<Array<string>> = ref(default_simple_record_view_rep_types(props.application_config))
    const keywords: Ref<string> = ref('')
    const use_keywords: Ref<boolean> = ref(false)
    const use_rep_types: Ref<boolean> = ref(false)
    const use_tags: Ref<boolean> = ref(false)

    // ── Computed ──
    const footer_height = SIDEBAR_FOOTER_HEIGHT
    const footer_margin_px = `${SIDEBAR_FOOTER_MARGIN / 2}px`
    const sidebar_height_px = computed(() => `${props.app_content_height.valueOf()}px`)

    // ── Internal helpers ──
    // 複製したツリーへ、いま選んでいるものだけを書き戻す（ほかは全部外す）
    function rebuild_structs(): void {
        cloned_application_config.value = props.application_config.clone()
        apply_check_state_to_struct(cloned_application_config.value.tag_struct, checked_tags.value, CheckState.checked, true)
        apply_check_state_to_struct(cloned_application_config.value.rep_type_struct, checked_rep_types.value, CheckState.checked, true)
        foldable_struct_tags.value?.update_check()
        foldable_struct_rep_types.value?.update_check()
    }

    function collect_selected(foldable_struct: Ref<ComponentRef | null>): Array<string> {
        // まとめ用の項目（ルート・フォルダ）は get_selected_items が除く。key をそのまま条件に使ってよい
        const items = foldable_struct.value?.get_selected_items() as Array<string> | undefined
        return items ? items.concat() : []
    }

    function same_items(a: Array<string>, b: Array<string>): boolean {
        return a.length === b.length && a.every((item, index) => item === b[index])
    }

    function current_condition(): SimpleRecordViewCondition {
        return {
            tags: checked_tags.value.concat(),
            keywords: keywords.value ?? '',
            rep_types: checked_rep_types.value.concat(),
            use_keywords: use_keywords.value,
            use_rep_types: use_rep_types.value,
            use_tags: use_tags.value,
        }
    }

    function emit_search(update_cache: boolean = false): void {
        emits('requested_search', current_condition(), update_cache)
    }

    function apply_tag_check(items: Array<string>, is_checked: CheckState, pre_uncheck_all: boolean): void {
        apply_check_state_to_struct(cloned_application_config.value.tag_struct, items, is_checked, pre_uncheck_all)
        foldable_struct_tags.value?.update_check()
        const next_tags = collect_selected(foldable_struct_tags)
        if (same_items(next_tags, checked_tags.value)) {
            return
        }
        checked_tags.value = next_tags
        emit_search()
    }

    function apply_rep_type_check(items: Array<string>, is_checked: CheckState, pre_uncheck_all: boolean): void {
        apply_check_state_to_struct(cloned_application_config.value.rep_type_struct, items, is_checked, pre_uncheck_all)
        foldable_struct_rep_types.value?.update_check()
        const next_rep_types = collect_selected(foldable_struct_rep_types)
        if (same_items(next_rep_types, checked_rep_types.value)) {
            return
        }
        checked_rep_types.value = next_rep_types
        emit_search()
    }

    /** その場で作られたタグを選んだ状態にする（検索はしない）。ツリーへの反映は、下の tag_struct の watch が行う */
    function add_checked_tags(tag_names: ReadonlyArray<string>): void {
        // 何も選んでいないのは「タグで絞らない」の意味なので、そのままにする
        if (checked_tags.value.length === 0) {
            return
        }
        checked_tags.value = checked_tags.value.concat(tag_names.filter(tag_name => !checked_tags.value.includes(tag_name)))
    }

    // ── Watchers ──
    // タグを足すとページがタグツリーを差し替える。選んでいるものは保ったまま描き直す（検索はしない）
    watch(() => props.application_config.tag_struct, () => rebuild_structs())
    watch(() => props.application_config.rep_type_struct, () => rebuild_structs())

    // ── Initialization ──
    rebuild_structs()

    // ── Template event handlers ──
    // 名前を押した: そのタグ（フォルダならその中身）だけを選ぶ
    function onClickedTags(_e: MouseEvent, items: Array<string>, is_checked: CheckState): void {
        apply_tag_check(items, is_checked, true)
    }

    // チェックボックスを押した: そのタグだけを付け外しする
    function onRequestedUpdateTagCheckState(items: Array<string>, is_checked: CheckState): void {
        apply_tag_check(items, is_checked, false)
    }

    function onClickedRepTypes(_e: MouseEvent, items: Array<string>, is_checked: CheckState): void {
        apply_rep_type_check(items, is_checked, true)
    }

    function onRequestedUpdateRepTypeCheckState(items: Array<string>, is_checked: CheckState): void {
        apply_rep_type_check(items, is_checked, false)
    }

    // ワード欄の確定（Enter・欄を離れた）。rykv のワード欄と同じく change で受け取る
    function onChangedKeywords(): void {
        emit_search()
    }

    // 各節の「クリア」: 中身を最初の状態へ戻し、見出しのチェックも外す
    function onClearKeywords(): void {
        use_keywords.value = false
        keywords.value = ''
        emit_search()
    }

    // 見出しのチェックを外す/付ける
    function onChangedUseKeywords(): void {
        emit_search()
    }

    function onChangedUseRepTypes(): void {
        emit_search()
    }

    function onChangedUseTags(): void {
        emit_search()
    }

    function onClearRepTypes(): void {
        use_rep_types.value = false
        checked_rep_types.value = default_simple_record_view_rep_types(props.application_config)
        rebuild_structs()
        emit_search()
    }

    function onClearTags(): void {
        use_tags.value = false
        checked_tags.value = default_simple_record_view_tags(props.application_config)
        rebuild_structs()
        emit_search()
    }

    // 下端の「検索」。長押しは rykv と同じく「キャッシュを更新して検索」
    function onRequestedSearch(): void {
        emit_search()
    }

    function onRequestedSearchWithUpdateCache(): void {
        emit_search(true)
    }

    // 下端の「クリア」。3つの節を全部、最初の状態へ戻す（見出しのチェックも外す）
    function clear_condition(): void {
        checked_tags.value = default_simple_record_view_tags(props.application_config)
        checked_rep_types.value = default_simple_record_view_rep_types(props.application_config)
        keywords.value = ''
        use_keywords.value = false
        use_rep_types.value = false
        use_tags.value = false
        rebuild_structs()
        emit_search()
    }

    // ── Return ──
    return {
        // Template refs
        foldable_struct_tags,
        foldable_struct_rep_types,

        // State
        cloned_application_config,
        checked_tags,
        checked_rep_types,
        keywords,
        use_keywords,
        use_rep_types,
        use_tags,

        // Computed
        footer_height,
        footer_margin_px,
        sidebar_height_px,

        // Template event handlers
        onClickedTags,
        onRequestedUpdateTagCheckState,
        onClickedRepTypes,
        onRequestedUpdateRepTypeCheckState,
        onChangedKeywords,
        onChangedUseKeywords,
        onChangedUseRepTypes,
        onChangedUseTags,
        onClearKeywords,
        onClearRepTypes,
        onClearTags,
        onRequestedSearch,
        onRequestedSearchWithUpdateCache,
        clear_condition,

        // Exposed methods
        current_condition,
        add_checked_tags,
    }
}
