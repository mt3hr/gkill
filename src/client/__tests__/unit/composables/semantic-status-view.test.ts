/**
 * 設定画面の「意味検索の状態」。開いたときだけサーバに聞き、返った値を行にして見せる。
 * 右のアイコンで、最新の状態の取得と、自分の分のデータの作成の開始・停止ができる。
 */
import { describe, expect, it, vi } from 'vitest'

import '@/classes/api/gkill-api'
import { i18n } from '@/i18n'
import { GetSemanticStatusResponse } from '@/classes/api/req_res/get-semantic-status-response'
import { useSemanticStatusView } from '@/classes/use-semantic-status-view'

function make_status(overrides: Partial<GetSemanticStatusResponse> = {}): GetSemanticStatusResponse {
    return Object.assign(new GetSemanticStatusResponse(), { is_enabled: true, model_version: 'model-a', cache_bytes: 1024 * 1024, ...overrides })
}

const refused = { errors: [{ error_code: 'ERR000483', error_message: 'x' }] }

/** statuses は、聞かれるたびに順に返す状態（最後のものは、その後も返し続ける） */
function create_view(...statuses: Array<GetSemanticStatusResponse>) {
    let index = 0
    const get_semantic_status = vi.fn(async () => statuses[Math.min(index++, statuses.length - 1)])
    const start_semantic_cache = vi.fn(async () => ({ errors: [] as Array<unknown> }))
    const stop_semantic_cache = vi.fn(async () => ({ errors: [] as Array<unknown> }))
    const emits = vi.fn()
    const gkill_api = { get_semantic_status, start_semantic_cache, stop_semantic_cache }
    const view = useSemanticStatusView({ props: { gkill_api } as never, emits: emits as never })
    const texts = () => view.rows.value.map(row => row.text)
    const icons = () => view.actions.value.map(action => action.icon)
    const action = (icon: string) => view.actions.value.find(candidate => candidate.icon === icon)!
    return { view, emits, get_semantic_status, start_semantic_cache, stop_semantic_cache, texts, icons, action }
}

describe('useSemanticStatusView', () => {
    it('開いたときだけ聞く。開き直すと聞き直す', async () => {
        const { view, get_semantic_status, texts } = create_view(make_status())
        expect(get_semantic_status).not.toHaveBeenCalled()
        await view.onClickedToggle()
        expect(view.is_open.value).toBe(true)
        expect(texts()).toContain('model-a')
        expect(texts()).toContain('1.0 MB')
        await view.onClickedToggle()
        await view.onClickedToggle()
        expect(get_semantic_status).toHaveBeenCalledTimes(2)
    })

    it('仕事とファイルの数を、あるものだけ1行ずつ出す', async () => {
        const base = create_view(make_status())
        await base.view.onClickedToggle()
        const { view } = create_view(make_status({
            works: [{ kind: 'image', remaining_count: 5, total_count: 8, is_counting: false, counted_at: '2024-01-01T00:00:00Z', is_running: true, remaining_seconds: 61 }],
            files: { ok: 3, broken: 1 },
            failed_files: [{ id: 'a', status: 'broken' }],
        }))
        await view.onClickedToggle()
        expect(view.rows.value).toHaveLength(base.view.rows.value.length + 2)
    })

    it('仕事の種類ごとに、違う名前の行を出す', async () => {
        const work = { remaining_count: 1, total_count: 1, is_counting: false, counted_at: '2024-01-01T00:00:00Z', is_running: false, remaining_seconds: 0 }
        const kinds = ['text', 'plugin', 'document', 'image', 'audio'] as const
        const { view } = create_view(make_status({ works: kinds.map(kind => ({ ...work, kind })) }))
        await view.onClickedToggle()
        const titles = view.rows.value.map(row => row.title)
        expect(new Set(titles).size).toBe(titles.length)
        expect(titles).toContain(i18n.global.t('SEMANTIC_STATUS_WORK_PLUGIN_TITLE'))
    })

    it('全部の数と残りを並べ、数えている間はそう出す', async () => {
        const t = i18n.global.t
        const work = { kind: 'image' as const, counted_at: '2024-01-01T00:00:00Z', is_running: true, remaining_seconds: 0 }
        const total = t('SEMANTIC_STATUS_TOTAL_MESSAGE', { count: 8 })
        const remaining = t('SEMANTIC_STATUS_REMAINING_MESSAGE', { count: 5 })
        const counting = t('SEMANTIC_STATUS_COUNTING_MESSAGE')
        for (const [counts, want] of [
            [{ total_count: 8, remaining_count: 5, is_counting: false }, `${total} / ${remaining} / ${t('SEMANTIC_STATUS_RUNNING_MESSAGE')}`],
            [{ total_count: 8, remaining_count: 5, is_counting: true }, `${total} / ${remaining} / ${counting}`],
            [{ total_count: 0, remaining_count: 0, is_counting: true }, counting],
        ] as const) {
            const { view, texts } = create_view(make_status({ works: [{ ...work, ...counts }] }))
            await view.onClickedToggle()
            expect(texts()).toContain(want)
        }
    })

    it('使わない設定なら、そのことだけを出す。エラーは親へ渡す', async () => {
        const disabled = create_view(make_status({ is_enabled: false }))
        await disabled.view.onClickedToggle()
        expect(disabled.view.rows.value).toHaveLength(1)

        const failed = create_view(make_status({ errors: [{ error_code: 'ERR000001', error_message: 'x' }] as never }))
        await failed.view.onClickedToggle()
        expect(failed.emits).toHaveBeenCalledWith('received_errors', expect.any(Array))
        expect(failed.view.rows.value).toEqual([])
        expect(failed.view.is_loading.value).toBe(false)
        // 状態が分からないときは、取り直すアイコンだけを出す
        expect(failed.icons()).toEqual(['mdi-reload'])
        expect(disabled.icons()).toEqual(['mdi-reload'])
    })

    it('動いているかに合わせて、開始か停止のどちらかを出す', async () => {
        const t = i18n.global.t
        for (const [overrides, icon, is_disabled, tooltip_key, state_key] of [
            [{ run_state: 'idle', can_start: true }, 'mdi-play', false, 'SEMANTIC_STATUS_START_TOOLTIP', 'SEMANTIC_STATUS_IDLE_MESSAGE'],
            [{ run_state: 'idle', can_start: true, is_last_run_failed: true }, 'mdi-play', false, 'SEMANTIC_STATUS_START_TOOLTIP', 'SEMANTIC_STATUS_LAST_RUN_FAILED_MESSAGE'],
            [{ run_state: 'idle', can_start: false, model_version: '' }, 'mdi-play', true, 'SEMANTIC_STATUS_NO_MODEL_TOOLTIP', 'SEMANTIC_STATUS_IDLE_MESSAGE'],
            [{ run_state: 'running' }, 'mdi-stop', false, 'SEMANTIC_STATUS_STOP_TOOLTIP', 'SEMANTIC_STATUS_RUNNING_MESSAGE'],
            [{ run_state: 'stopping' }, 'mdi-stop', true, 'SEMANTIC_STATUS_STOPPING_MESSAGE', 'SEMANTIC_STATUS_STOPPING_MESSAGE'],
        ] as const) {
            const { view, icons, action } = create_view(make_status(overrides))
            await view.onClickedToggle()
            expect(icons()).toEqual(['mdi-reload', icon])
            expect(action(icon)).toMatchObject({ is_disabled, tooltip: t(tooltip_key) })
            expect(view.rows.value[0]).toEqual({ title: t('SEMANTIC_STATUS_RUN_TITLE'), text: t(state_key) })
        }
    })

    it('再取得・開始・停止のたびに、状態を1回だけ引き直す', async () => {
        const { view, icons, action, get_semantic_status, start_semantic_cache, stop_semantic_cache } = create_view(
            make_status({ can_start: true }), make_status({ can_start: true }), make_status({ run_state: 'running' }), make_status({ run_state: 'stopping' }))
        await view.onClickedToggle()
        await action('mdi-reload').on_clicked()
        expect(get_semantic_status).toHaveBeenCalledTimes(2)
        await action('mdi-play').on_clicked()
        expect(start_semantic_cache).toHaveBeenCalledTimes(1)
        expect(get_semantic_status).toHaveBeenCalledTimes(3)
        expect(icons()).toEqual(['mdi-reload', 'mdi-stop'])
        await action('mdi-stop').on_clicked()
        expect(stop_semantic_cache).toHaveBeenCalledTimes(1)
        expect(get_semantic_status).toHaveBeenCalledTimes(4)
        expect(action('mdi-stop').is_disabled).toBe(true)
    })

    it('断られたらエラーを親へ渡し、古かった表示を直す', async () => {
        const { view, emits, icons, action, start_semantic_cache } = create_view(make_status({ can_start: true }), make_status({ run_state: 'running' }))
        await view.onClickedToggle()
        start_semantic_cache.mockResolvedValue(refused)
        await action('mdi-play').on_clicked()
        expect(emits).toHaveBeenCalledWith('received_errors', refused.errors)
        expect(icons()).toEqual(['mdi-reload', 'mdi-stop'])
    })

    it('通信している間に押しても、二重に送らない', async () => {
        const { view, action, start_semantic_cache } = create_view(make_status({ can_start: true }))
        await view.onClickedToggle()
        const start = action('mdi-play').on_clicked
        const first = start()
        expect(view.is_loading.value).toBe(true)
        await start()
        await first
        expect(start_semantic_cache).toHaveBeenCalledTimes(1)
        expect(view.is_loading.value).toBe(false)
    })
})
