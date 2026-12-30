import { computed, ref, type Ref } from 'vue'
import { i18n } from '@/i18n'
import { GetSemanticStatusRequest } from '@/classes/api/req_res/get-semantic-status-request'
import type { GetSemanticStatusResponse, SemanticWorkKind } from '@/classes/api/req_res/get-semantic-status-response'
import type { SemanticStatusViewEmits } from '@/pages/views/semantic-status-view-emits'
import type { SemanticStatusViewProps } from '@/pages/views/semantic-status-view-props'

const WORK_TITLE_KEYS: Record<SemanticWorkKind, string> = {
    text: 'SEMANTIC_STATUS_WORK_TEXT_TITLE',
    plugin: 'SEMANTIC_STATUS_WORK_PLUGIN_TITLE',
    document: 'SEMANTIC_STATUS_WORK_DOCUMENT_TITLE',
    image: 'SEMANTIC_STATUS_WORK_IMAGE_TITLE',
    audio: 'SEMANTIC_STATUS_WORK_AUDIO_TITLE',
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

    // ── Template event handlers ──
    /** 開いたときに引く。開き直すと引き直すので、作成中の進み具合も見られる */
    async function onClickedToggle(): Promise<void> {
        is_open.value = !is_open.value
        if (!is_open.value) {
            return
        }
        is_loading.value = true
        try {
            const res = await props.gkill_api.get_semantic_status(new GetSemanticStatusRequest())
            if (res.errors.length !== 0) {
                emits('received_errors', res.errors)
                return
            }
            status.value = res
        } finally {
            is_loading.value = false
        }
    }

    // ── Return ──
    return {
        is_open,
        is_loading,
        rows,
        onClickedToggle,
    }
}
