import { computed, ref, type Ref } from 'vue'
import { i18n } from '@/i18n'
import { GetSemanticStatusRequest } from '@/classes/api/req_res/get-semantic-status-request'
import type { GetSemanticStatusResponse, SemanticWorkKind } from '@/classes/api/req_res/get-semantic-status-response'
import { StartSemanticCacheRequest } from '@/classes/api/req_res/start-semantic-cache-request'
import { StopSemanticCacheRequest } from '@/classes/api/req_res/stop-semantic-cache-request'
import type { GkillAPIResponse } from '@/classes/api/gkill-api-response'
import type { SemanticStatusViewEmits } from '@/pages/views/semantic-status-view-emits'
import type { SemanticStatusViewProps } from '@/pages/views/semantic-status-view-props'

const WORK_TITLE_KEYS: Record<SemanticWorkKind, string> = {
    text: 'SEMANTIC_STATUS_WORK_TEXT_TITLE',
    plugin: 'SEMANTIC_STATUS_WORK_PLUGIN_TITLE',
    document: 'SEMANTIC_STATUS_WORK_DOCUMENT_TITLE',
    image: 'SEMANTIC_STATUS_WORK_IMAGE_TITLE',
    audio: 'SEMANTIC_STATUS_WORK_AUDIO_TITLE',
}

/** 開いているときに、ボタンの右に並べるアイコン */
interface SemanticStatusAction {
    icon: string
    /** ツールチップの文。押せないときは、その理由 */
    tooltip: string
    is_disabled: boolean
    on_clicked: () => Promise<void>
}

export function useSemanticStatusView(options: {
    props: SemanticStatusViewProps,
    emits: SemanticStatusViewEmits,
}) {
    const { props, emits } = options

    // ── State refs ──
    const is_open: Ref<boolean> = ref(false)
    const is_loading: Ref<boolean> = ref(false)
    const status: Ref<GetSemanticStatusResponse | null> = ref(null)

    // ── Computed ──
    /** 表の行。title と、それに並べる文 */
    const rows = computed(() => {
        const current = status.value
        if (current === null) {
            return []
        }
        const t = i18n.global.t
        if (!current.is_enabled) {
            return [{ title: t('SEMANTIC_STATUS_TITLE'), text: t('SEMANTIC_SEARCH_DISABLED_MESSAGE') }]
        }
        const not_installed = t('SEMANTIC_STATUS_NOT_INSTALLED_MESSAGE')
        const result = [
            { title: t('SEMANTIC_STATUS_RUN_TITLE'), text: run_state_text(current) },
            { title: t('SEMANTIC_STATUS_MODEL_TITLE'), text: current.model_version || not_installed },
            { title: t('SEMANTIC_STATUS_IMAGE_MODEL_TITLE'), text: current.image_model_version || not_installed },
            {
                title: t('SEMANTIC_STATUS_PREPARED_TITLE'),
                text: t('SEMANTIC_STATUS_PREPARED_MESSAGE', { texts: current.prepared_texts, images: current.prepared_images }),
            },
        ]
        for (const work of current.works) {
            const minutes = Math.ceil(work.remaining_seconds / 60)
            const remaining = work.remaining_count !== 0 && minutes !== 0
                ? t('SEMANTIC_STATUS_REMAINING_MINUTES_MESSAGE', { count: work.remaining_count, minutes })
                : t('SEMANTIC_STATUS_REMAINING_MESSAGE', { count: work.remaining_count })
            const parts: Array<string> = []
            if (work.total_count) {
                parts.push(t('SEMANTIC_STATUS_TOTAL_MESSAGE', { count: work.total_count }))
            }
            // 一度も数え終えていないうちは、残り0件と出さない（終わったように見える）
            if (work.total_count || work.remaining_count !== 0 || !work.is_counting) {
                parts.push(remaining)
            }
            if (work.is_counting) {
                parts.push(t('SEMANTIC_STATUS_COUNTING_MESSAGE'))
            } else if (work.is_running && work.remaining_count !== 0) {
                parts.push(t('SEMANTIC_STATUS_RUNNING_MESSAGE'))
            }
            result.push({ title: t(WORK_TITLE_KEYS[work.kind]), text: parts.join(' / ') })
        }
        const file_count = Object.values(current.files).reduce((sum, count) => sum + count, 0)
        if (file_count !== 0) {
            const failed = current.failed_files.length
            result.push({
                title: t('SEMANTIC_STATUS_FILES_TITLE'),
                text: failed === 0
                    ? t('SEMANTIC_STATUS_FILES_MESSAGE', { count: file_count })
                    : t('SEMANTIC_STATUS_FAILED_FILES_MESSAGE', { count: file_count, failed }),
            })
        }
        result.push({ title: t('SEMANTIC_STATUS_CACHE_SIZE_TITLE'), text: `${(current.cache_bytes / 1024 / 1024).toFixed(1)} MB` })
        return result
    })

    /** 再取得はいつも、開始と停止は意味検索を使う設定のときだけ、今できるほうを出す */
    const actions = computed((): Array<SemanticStatusAction> => {
        const t = i18n.global.t
        const result: Array<SemanticStatusAction> = [
            { icon: 'mdi-reload', tooltip: t('SEMANTIC_STATUS_RELOAD_TOOLTIP'), is_disabled: false, on_clicked: onClickedReload },
        ]
        const current = status.value
        if (current === null || !current.is_enabled) {
            return result
        }
        if (current.run_state === 'idle') {
            result.push({
                icon: 'mdi-play',
                tooltip: t(current.model_version === '' ? 'SEMANTIC_STATUS_NO_MODEL_TOOLTIP' : 'SEMANTIC_STATUS_START_TOOLTIP'),
                is_disabled: !current.can_start,
                on_clicked: onClickedStart,
            })
        } else {
            const is_stopping = current.run_state === 'stopping'
            result.push({
                icon: 'mdi-stop',
                tooltip: t(is_stopping ? 'SEMANTIC_STATUS_STOPPING_MESSAGE' : 'SEMANTIC_STATUS_STOP_TOOLTIP'),
                is_disabled: is_stopping,
                on_clicked: onClickedStop,
            })
        }
        return result
    })

    // ── Business logic ──
    function run_state_text(current: GetSemanticStatusResponse): string {
        const t = i18n.global.t
        if (current.run_state === 'running') {
            return t('SEMANTIC_STATUS_RUNNING_MESSAGE')
        }
        if (current.run_state === 'stopping') {
            return t('SEMANTIC_STATUS_STOPPING_MESSAGE')
        }
        return t(current.is_last_run_failed ? 'SEMANTIC_STATUS_LAST_RUN_FAILED_MESSAGE' : 'SEMANTIC_STATUS_IDLE_MESSAGE')
    }

    /** 今の状態を1回引く。作っている間も自動では引き直さない */
    async function load_status(): Promise<void> {
        const res = await props.gkill_api.get_semantic_status(new GetSemanticStatusRequest())
        if (res.errors.length !== 0) {
            emits('received_errors', res.errors)
            return
        }
        status.value = res
    }

    /** 通信している間は、どのアイコンも押せなくする */
    async function while_loading(work: () => Promise<void>): Promise<void> {
        if (is_loading.value) {
            return
        }
        is_loading.value = true
        try {
            await work()
        } finally {
            is_loading.value = false
        }
    }

    /** 開始か停止を頼み、状態を引き直す。断られたときも引き直す（ほかで作り始めていた等、表示が古かったため） */
    async function request_and_reload(request: () => Promise<GkillAPIResponse>): Promise<void> {
        await while_loading(async () => {
            const res = await request()
            if (res.errors.length !== 0) {
                emits('received_errors', res.errors)
            }
            await load_status()
        })
    }

    // ── Template event handlers ──
    /** 開いたときに引く。開き直すと引き直す */
    async function onClickedToggle(): Promise<void> {
        is_open.value = !is_open.value
        if (!is_open.value) {
            return
        }
        await while_loading(load_status)
    }

    async function onClickedReload(): Promise<void> {
        await while_loading(load_status)
    }

    async function onClickedStart(): Promise<void> {
        await request_and_reload(() => props.gkill_api.start_semantic_cache(new StartSemanticCacheRequest()))
    }

    async function onClickedStop(): Promise<void> {
        await request_and_reload(() => props.gkill_api.stop_semantic_cache(new StopSemanticCacheRequest()))
    }

    // ── Return ──
    return {
        is_open,
        is_loading,
        rows,
        actions,
        onClickedToggle,
    }
}
