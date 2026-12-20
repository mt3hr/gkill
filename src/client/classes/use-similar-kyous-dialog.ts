'use strict'

import { computed, nextTick, onBeforeUnmount, ref, type Ref } from 'vue'
import type { Kyou } from '@/classes/datas/kyou'
import type { FindKyouQuery } from '@/classes/api/find_query/find-kyou-query'
import type { SemanticLocation } from '@/classes/semantic-location'
import type { KyouDialogEmits } from '@/pages/views/kyou-dialog-emits'
import type { SimilarKyousDialogProps } from '@/pages/dialogs/similar-kyous-dialog-props'
import type KyouListViewDialog from '@/pages/dialogs/kyou-list-view-dialog.vue'
import { GetKyousRequest } from '@/classes/api/req_res/get-kyous-request'
import { is_abort_error } from '@/classes/abort-error'
import { build_kyou_dialog_relay } from '@/classes/kyou-view-relay'
import { build_similar_kyous_query } from '@/classes/similar-kyous-query'
import { i18n } from '@/i18n'

/** たどった一覧の1つぶん */
interface SimilarKyousPage {
    kyou_id: string
    query: FindKyouQuery
    // null なら、まだ探していないか、探し直しが要る
    kyous: Array<Kyou> | null
    semantic_locations: Record<string, SemanticLocation> | undefined
    // 0件のときに出す文
    message: string
    scroll_top: number
}

/** 結果を持っておく一覧の数。これより前の一覧は、戻ったときに探し直す */
const max_kept_pages = 10

/**
 * 「類似検索」の一覧。ライフログビュー以外の画面で使う（ライフログビューは右端の列で開く）。一覧の記録からさらに「類似検索」を選ぶと、同じダイアログの中で次の一覧へ進み、
 * 戻る操作で1つ前の一覧へ戻る。ダイアログは何回たどっても1枚のまま。
 */
export function useSimilarKyousDialog(options: {
    props: SimilarKyousDialogProps,
    emits: KyouDialogEmits,
}) {
    const { props, emits } = options

    // ── Template refs ──
    const list_dialog = ref<InstanceType<typeof KyouListViewDialog> | null>(null)

    // ── State refs ──
    // 末尾がいま出している一覧
    const pages: Ref<Array<SimilarKyousPage>> = ref([])
    let abort_controller: AbortController | null = null

    // ── Computed ──
    const current_page = computed(() => pages.value[pages.value.length - 1])
    const can_go_back = computed(() => pages.value.length > 1)

    // ── Business logic ──
    async function show(): Promise<void> {
        await list_dialog.value?.show()
        navigate(props.kyou)
    }

    async function hide(): Promise<void> {
        await list_dialog.value?.hide()
    }

    function navigate(kyou: Kyou): void {
        if (current_page.value?.kyou_id === kyou.id) {
            return
        }
        const query = build_similar_kyous_query(kyou.id, props.application_config)
        // 一覧は query_id を要素の ID に使うので、一覧ごとに変える
        query.query_id = props.gkill_api.generate_uuid()
        pages.value = pages.value.concat([{
            kyou_id: kyou.id,
            query: query,
            kyous: null,
            semantic_locations: undefined,
            message: '',
            scroll_top: 0,
        }])
        for (const old_page of pages.value.slice(0, -max_kept_pages)) {
            old_page.kyous = null
        }
        void show_current_page()
    }

    /** 1つ前の一覧へ戻す。戻る先が無ければ false */
    function go_back(): boolean {
        if (!can_go_back.value) {
            return false
        }
        pages.value = pages.value.slice(0, -1)
        void show_current_page()
        return true
    }

    async function show_current_page(): Promise<void> {
        abort_controller?.abort()
        abort_controller = null
        const page = current_page.value
        const scroll_top = page.scroll_top
        // 一覧はダイアログを開いた次の描画で現れる
        await nextTick()
        if (page.kyous === null) {
            list_dialog.value?.kyou_list_view?.set_loading(true)
            const is_searched = await search(page)
            if (!is_searched) {
                return
            }
        }
        list_dialog.value?.kyou_list_view?.set_loading(false)
        await list_dialog.value?.kyou_list_view?.scroll_to(scroll_top)
    }

    /** 探して page に入れる。途中で別の一覧へ移ったか、ダイアログを閉じたら false */
    async function search(page: SimilarKyousPage): Promise<boolean> {
        const req = new GetKyousRequest()
        const controller = new AbortController()
        abort_controller = controller
        req.abort_controller = controller
        req.query = page.query
        try {
            await props.gkill_api.delete_updated_gkill_caches()
            const res = await props.gkill_api.get_kyous(req)
            if (controller.signal.aborted) {
                return false
            }
            page.kyous = res.kyous
            page.semantic_locations = res.semantic_locations
            // 検索できたことの通知（info）も入っているので、警告だけを見る
            const warnings = (res.messages ?? []).filter(message => message.level === 'warning')
            if (res.errors && res.errors.length !== 0) {
                emits('received_errors', res.errors)
                page.message = res.errors.map(error => error.error_message).join(' ')
            } else if (warnings.length !== 0) {
                // 探せなかった理由（検索用のデータがまだ無い、など）。似た記録が無かったのとは分けて見せる
                page.message = warnings.map(message => message.message).join(' ')
            } else {
                page.message = i18n.global.t('SIMILAR_KYOUS_NOT_FOUND_MESSAGE')
            }
            return true
        } catch (error) {
            if (is_abort_error(error)) {
                return false
            }
            list_dialog.value?.kyou_list_view?.set_loading(false)
            throw error
        }
    }

    /** 記録が変わった・消えたとき、後ろに残っている一覧は、戻ったときに探し直す（いま出している一覧は一覧ダイアログが直す） */
    function discard_hidden_pages(changed_kyou: Kyou): void {
        for (const page of pages.value.slice(0, -1)) {
            if (page.kyous?.some(kyou => kyou.id === changed_kyou.id)) {
                page.kyous = null
            }
        }
    }

    // ── Template event handlers ──
    function onScrollList(scroll_top: number): void {
        if (current_page.value && current_page.value.kyous !== null) {
            current_page.value.scroll_top = scroll_top
        }
    }

    // ── Event relay objects ──
    const crudRelayHandlers = build_kyou_dialog_relay(emits, {
        'updated_kyou': (kyou: Kyou) => { discard_hidden_pages(kyou); emits('updated_kyou', kyou) },
        'deleted_kyou': (kyou: Kyou) => { discard_hidden_pages(kyou); emits('deleted_kyou', kyou) },
        'requested_reload_kyou': (kyou: Kyou) => { discard_hidden_pages(kyou); emits('requested_reload_kyou', kyou) },
    })

    // ── Lifecycle ──
    onBeforeUnmount(() => abort_controller?.abort())

    // ── Return ──
    return {
        // Template refs
        list_dialog,

        // Computed
        current_page,
        can_go_back,

        // Business logic
        show,
        hide,
        navigate,
        go_back,

        // Template event handlers
        onScrollList,

        // Event relay objects
        crudRelayHandlers,
    }
}
