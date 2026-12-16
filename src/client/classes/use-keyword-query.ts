import { computed, ref, watch, type Ref } from 'vue'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { KeywordQueryEmits } from '@/pages/views/keyword-query-emits'
import type { KeywordQueryProps } from '@/pages/views/keyword-query-props'
import type { SearchLogic } from '@/pages/views/search-logic-toggle-props'
import { is_semantic_text_usable } from '@/classes/semantic-text-fallback'

export function useKeywordQuery(options: {
    props: KeywordQueryProps,
    emits: KeywordQueryEmits,
}) {
    const { props, emits } = options

    // ── State refs ──
    const cloned_find_query: Ref<FindKyouQuery> = ref(new FindKyouQuery())
    // チェックボックスのUI状態。クエリ上は words / semantic_text の null 判定が担うため、
    // ローカルrefに分離してprops片方向同期する（use-period-of-time-queryと同じパターン）
    const use_words: Ref<boolean> = ref(props.find_kyou_query ? is_keyword_group_used(props.find_kyou_query) : false)
    // 「意味」を選んでいるか。And / Or は words_and が持つ
    const is_semantic_selected: Ref<boolean> = ref(props.find_kyou_query ? props.find_kyou_query.semantic_text !== null : false)

    // ── Computed ──
    // モデルが無い環境では「意味」を使わない。「意味」の条件が来ても、同じ文のワード検索として扱う
    // （semantic-text-fallback.ts。列と保存した検索条件の側も、読むときに同じ読み替えをする）
    const is_semantic = computed(() => is_semantic_selected.value && is_semantic_text_usable(props.application_config))
    // 「意味」も選べるようにするか。モデルが無い環境では And / Or の2択だけにする
    const is_show_semantic = computed(() =>
        is_semantic.value
        || (props.is_semantic_selectable === true && props.application_config.is_semantic_search_available))
    const search_logic = computed<SearchLogic>(() => {
        if (is_semantic.value) {
            return 'semantic'
        }
        return cloned_find_query.value.words_and ? 'and' : 'or'
    })
    const is_show_semantic_pending_count = computed(() =>
        is_semantic.value && (props.semantic_pending_count ?? 0) > 0)

    // ── Watchers ──
    watch(() => props.find_kyou_query, () => {
        if (!props.find_kyou_query) {
            return
        }
        const old_query = cloned_find_query.value
        const new_query = props.find_kyou_query.clone()
        cloned_find_query.value = new_query
        use_words.value = is_keyword_group_used(new_query)
        // 見出しのチェックを外しただけのとき（同じ列・同じ文で、ワードも意味も使っていない）は「意味」を残す。
        // 戻すと、付け直したときに同じ文がワード検索になる
        const is_only_unchecked = !use_words.value
            && old_query.query_id === new_query.query_id
            && old_query.keywords === new_query.keywords
        if (!is_only_unchecked) {
            is_semantic_selected.value = new_query.semantic_text !== null
        }
        emits('inited')
    })

    // ── Business logic ──
    function is_keyword_group_used(query: FindKyouQuery): boolean {
        return query.words !== null || query.semantic_text !== null
    }
    function get_keywords(): string {
        return cloned_find_query.value.keywords
    }
    // ワード検索（And / Or）を使っているか。「意味」のときは false
    function get_use_words(): boolean {
        return use_words.value && !is_semantic.value
    }
    function get_use_word_and_search(): boolean {
        return cloned_find_query.value.words_and
    }
    // 意味検索の文。使っていなければ null
    function get_semantic_text(): string | null {
        return use_words.value && is_semantic.value ? cloned_find_query.value.keywords : null
    }

    // ── Template event handlers ──
    function onChangedSearchLogic(logic: SearchLogic): void {
        is_semantic_selected.value = logic === 'semantic'
        if (logic !== 'semantic') {
            cloned_find_query.value.words_and = logic === 'and'
        }
        // 親はどのイベントでも欄の状態を読み直すだけなので、「意味」への切り替えも同じイベントで知らせる
        emits('request_update_and_search', cloned_find_query.value.words_and)
    }

    // ── Return ──
    return {
        // State
        cloned_find_query,
        use_words,

        // Computed
        is_show_semantic,
        search_logic,
        is_show_semantic_pending_count,

        // Business logic
        get_keywords,
        get_use_words,
        get_use_word_and_search,
        get_semantic_text,

        // Template event handlers
        onChangedSearchLogic,
    }
}
