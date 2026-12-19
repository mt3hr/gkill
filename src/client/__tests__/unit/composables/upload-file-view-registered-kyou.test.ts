/**
 * ファイルをアップロードしたら、開いている一覧へ差し込ませる（registered_kyou を出す）。
 *
 * 出していなかったころは、アップロードした画像の記録も一覧の件数も、再読込するまで変わらなかった。
 * メモやブックマークは保存した直後に一覧へ出る（その場で差し込む。ADR-0402）ので、画像だけ食い違っていた。
 */
import { describe, expect, test, vi } from 'vitest'

vi.mock('@/i18n', () => ({
    default: { global: { t: (key: string) => key, locale: 'ja' } },
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

vi.mock('@/classes/api/gkill-api', () => ({
    GkillAPI: {
        get_instance: vi.fn(() => ({ get_session_id: vi.fn(() => 'mock-session') })),
        get_gkill_api: vi.fn(() => ({ get_session_id: vi.fn(() => 'mock-session') })),
    },
}))

// 再取得は通信を伴うので、受け取ったものをそのまま返す
vi.mock('@/classes/kyou-reload', () => ({
    new_reload_batch: vi.fn(() => 1),
    refresh_kyou: vi.fn(async (kyou: unknown) => kyou),
    refresh_kyou_in_list: vi.fn(async () => undefined),
}))

vi.mock('@/classes/file-base64', () => ({
    read_file_as_data_url: vi.fn(async () => 'data:image/png;base64,AAAA'),
}))

import { useUploadFileView } from '@/classes/use-upload-file-view'
import type { UploadFileViewProps } from '@/pages/views/upload-file-view-props'
import type { UploadFileViewEmits } from '@/pages/views/upload-file-view-emits'

function make_view(upload_response: { uploaded_kyous: Array<{ id: string }>, errors: Array<unknown> }) {
    const gkill_api = {
        get_repositories: vi.fn(async () => ({ repositories: [], messages: [], errors: [] })),
        upload_files: vi.fn(async () => ({ ...upload_response, messages: [] })),
    }
    const emits = vi.fn()
    const view = useUploadFileView({
        props: { gkill_api: gkill_api } as unknown as UploadFileViewProps,
        emits: emits as unknown as UploadFileViewEmits,
    })
    return { view, emits }
}

function select_files(view: ReturnType<typeof useUploadFileView>, names: Array<string>): Promise<void> {
    const input = document.createElement('input')
    Object.defineProperty(input, 'files', { value: names.map(name => new File(['x'], name)) })
    return view.onFileInputChange({ target: input } as unknown as Event)
}

describe('アップロード後の registered_kyou', () => {
    test('アップロードした記録ごとに registered_kyou を出す', async () => {
        const { view, emits } = make_view({ uploaded_kyous: [{ id: 'kyou-a' }, { id: 'kyou-b' }], errors: [] })

        await select_files(view, ['a.png', 'b.png'])

        const registered = emits.mock.calls.filter(call => call[0] === 'registered_kyou').map(call => (call[1] as { id: string }).id)
        expect(registered).toEqual(['kyou-a', 'kyou-b'])
    })

    test('アップロードが失敗したら出さない', async () => {
        const { view, emits } = make_view({ uploaded_kyous: [], errors: [{ error_code: 'ERR000001' }] })

        await select_files(view, ['a.png'])

        expect(emits.mock.calls.some(call => call[0] === 'registered_kyou')).toBe(false)
        expect(emits.mock.calls.some(call => call[0] === 'received_errors')).toBe(true)
    })
})
