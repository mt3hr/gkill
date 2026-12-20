/**
 * 設定画面の「意味検索の状態」。開いたときだけサーバに聞き、返った値を行にして見せる。
 */
import { describe, expect, it, vi } from 'vitest'

import '@/classes/api/gkill-api'
import { GetSemanticStatusResponse } from '@/classes/api/req_res/get-semantic-status-response'
import { useSemanticStatusView } from '@/classes/use-semantic-status-view'

function make_status(overrides: Partial<GetSemanticStatusResponse> = {}): GetSemanticStatusResponse {
    return Object.assign(new GetSemanticStatusResponse(), { is_enabled: true, model_version: 'model-a', cache_bytes: 1024 * 1024, ...overrides })
}

function create_view(status: GetSemanticStatusResponse) {
    const get_semantic_status = vi.fn(async () => status)
    const emits = vi.fn()
    const view = useSemanticStatusView({ props: { gkill_api: { get_semantic_status } } as never, emits: emits as never })
    const texts = () => view.rows.value.map(row => row.text)
    return { view, emits, get_semantic_status, texts }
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

    it('仕事・ファイル・概念を、あるものだけ1行ずつ出す', async () => {
        const base = create_view(make_status())
        await base.view.onClickedToggle()
        const { view } = create_view(make_status({
            works: [{ kind: 'image', remaining_count: 5, counted_at: '2024-01-01T00:00:00Z', is_running: true, remaining_seconds: 61 }],
            files: { ok: 3, broken: 1 },
            failed_files: [{ id: 'a', status: 'broken' }],
            clusters: { generation: '1a', built_at: '2024-01-01T00:00:00Z', cluster_count: 7 },
        }))
        await view.onClickedToggle()
        expect(view.rows.value).toHaveLength(base.view.rows.value.length + 3)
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
    })
})
