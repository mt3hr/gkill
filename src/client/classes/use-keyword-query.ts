import { computed, ref, watch, type Ref } from 'vue'
import { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { KeywordQueryEmits } from '@/pages/views/keyword-query-emits'
import type { KeywordQueryProps } from '@/pages/views/keyword-query-props'
import type { SearchLogic } from '@/pages/views/search-logic-toggle-props'
import { parse_kyou_id_input } from '@/classes/parse-kyou-id-input'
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
    // 「意味」か「類似」を選んでいるか。And / Or は words_and が持つ
    const selected_semantic_logic: Ref<'semantic' | 'similar' | null> = ref(props.find_kyou_query ? semantic_logic_of(props.find_kyou_query) : null)
    // 「類似」の欄。keywords とは別に持ち、切り替えたときに ID を文として探さない
    const similar_kyou_id: Ref<string> = ref(props.find_kyou_query?.similar_kyou_id ?? '')

    // ── Computed ──
    // モデルが無い環境では「意味」を使わない。「意味」の条件が来ても、同じ文のワード検索として扱う
    // （semantic-text-fallback.ts。列と保存した検索条件の側も、読むときに同じ読み替えをする）
    const is_semantic = computed(() => selected_semantic_logic.value === 'semantic' && is_semantic_text_usable(props.application_config))
    // 「類似」は、使えない環境でも選んであれば出す。隠すと、外しようのない0件の条件になる
    const is_similar = computed(() => selected_semantic_logic.value === 'similar')
    const is_show_similar = computed(() =>
        is_similar.value
        || (props.is_semantic_selectable === true && props.application_config.is_similar_search_available))
    // 「意味」も選べるようにするか。モデルが無い環境では And / Or の2択だけにする
    const is_show_semantic = computed(() =>
        is_semantic.value
        || (props.is_semantic_selectable === true && props.application_config.is_semantic_search_available))
    const search_logic = computed<SearchLogic>(() => {
        if (is_semantic.value) {
            return 'semantic'
        }
        if (is_similar.value) {
            return 'similar'
        }
        return cloned_find_query.value.words_and ? 'and' : 'or'
    })
    const is_show_semantic_pending_count = computed(() =>
        (is_semantic.value || is_similar.value) && (props.semantic_pending_count ?? 0) > 0)

    // ── Watchers ──
    watch(() => props.find_kyou_query, () => {
        if (!props.find_kyou_query) {
            return
        }
        const old_query = cloned_find_query.value
        const new_query = props.find_kyou_query.clone()
        cloned_find_query.value = new_query
        const was_checked = use_words.value
        use_words.value = is_keyword_group_used(new_query)
        // 見出しのチェックを外しただけのとき（同じ列・同じ文で、ワードも意味も使っていない）は「意味」「類似」を残す。
        // 戻すと、付け直したときに同じ文がワード検索になる。
        // 「類似」の ID は keywords に入らないので、文の比較ではクリアと見分けられない。チェックを外したときは、
        // ここへ来る前に欄のチェックが外れている。付いたままならクリアなので、ID も残さない
        const is_similar_cleared = is_similar.value && was_checked
        const is_only_unchecked = !is_similar_cleared && !use_words.value
            && old_query.query_id === new_query.query_id
            && old_query.keywords === new_query.keywords
        if (!is_only_unchecked) {
            selected_semantic_logic.value = semantic_logic_of(new_query)
            similar_kyou_id.value = new_query.similar_kyou_id ?? ''
        }
        emits('inited')
    })

    // ── Business logic ──
    function is_keyword_group_used(query: FindKyouQuery): boolean {
        return query.words !== null || semantic_logic_of(query) !== null
    }
    function semantic_logic_of(query: FindKyouQuery): 'semantic' | 'similar' | null {
        if (query.similar_kyou_id !== null) {
            return 'similar'
        }
        return query.semantic_text !== null ? 'semantic' : null
    }
    function get_keywords(): string {
        return cloned_find_query.value.keywords
    }
    // ワード検索（And / Or）を使っているか。「意味」「類似」のときは false
    function get_use_words(): boolean {
        return use_words.value && !is_semantic.value && !is_similar.value
    }
    function get_use_word_and_search(): boolean {
        return cloned_find_query.value.words_and
    }
    // 意味検索の文。使っていなければ null
    function get_semantic_text(): string | null {
        return use_words.value && is_semantic.value ? cloned_find_query.value.keywords : null
    }
    // 似た記録を探す、元の記録の ID。使っていなければ null（まだ書いていなければ "" で、0件になる）
    function get_similar_kyou_id(): string | null {
        return use_words.value && is_similar.value ? similar_kyou_id.value : null
    }

    // ── Template event handlers ──
    function onChangedSearchLogic(logic: SearchLogic): void {
        if (logic === 'semantic' || logic === 'similar') {
            selected_semantic_logic.value = logic
        } else {
            selected_semantic_logic.value = null
            cloned_find_query.value.words_and = logic === 'and'
        }
        // 親はどのイベントでも欄の状態を読み直すだけなので、「意味」「類似」への切り替えも同じイベントで知らせる
        emits('request_update_and_search', cloned_find_query.value.words_and)
    }

    // 「類似」の ID は keywords に入らず、親が条件を消しただけでは変わらないので、ここで消す
    function onClickedClear(): void {
        selected_semantic_logic.value = null
        similar_kyou_id.value = ''
        emits('request_clear_keyword_query')
    }

    function onChangedSimilarKyouId(): void {
        similar_kyou_id.value = parse_kyou_id_input(similar_kyou_id.value)
        emits('request_update_keywords', cloned_find_query.value.keywords)
    }

    // ── Return ──
    return {
        // State
        cloned_find_query,
        use_words,
        similar_kyou_id,

        // Computed
        is_show_semantic,
        is_show_similar,
        search_logic,
        is_show_semantic_pending_count,

        // Business logic
        get_keywords,
        get_use_words,
        get_use_word_and_search,
        get_semantic_text,
        get_similar_kyou_id,

        // Template event handlers
        onClickedClear,
        onChangedSearchLogic,
        onChangedSimilarKyouId,
    }
}
