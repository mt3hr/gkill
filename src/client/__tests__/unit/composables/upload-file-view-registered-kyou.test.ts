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
        upload_gpslog_files: vi.fn(async (_req: { gps_log_files: Array<{ file_name: string }> }) => ({ messages: [], errors: [] })),
    }
    const emits = vi.fn()
    const view = useUploadFileView({
        props: { gkill_api: gkill_api } as unknown as UploadFileViewProps,
        emits: emits as unknown as UploadFileViewEmits,
    })
    return { view, emits, gkill_api }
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

describe('GPSLog の欄に入れたファイル', () => {
    const files_of = (names: Array<string>) => names.map(name => new File(['x'], name))
    const drop = (view: ReturnType<typeof useUploadFileView>, names: Array<string>) => view.onDropGpsFile({
        preventDefault: () => undefined, stopPropagation: () => undefined, dataTransfer: { files: files_of(names) },
    } as unknown as DragEvent)
    const select = (view: ReturnType<typeof useUploadFileView>, names: Array<string>) => {
        const input = document.createElement('input')
        Object.defineProperty(input, 'files', { value: files_of(names) })
        return view.onGpsFileInputChange({ target: input } as unknown as Event)
    }

    // 何も出さずに捨てていたので、入れた人には取り込めなかった理由が分からなかった
    test.each([
        ['ドロップで GPX 以外だけ', drop, ['a.kml'], [], 1],
        ['ドロップで混ざっている', drop, ['a.GPX', 'b.kml', 'c.txt'], ['a.GPX'], 1],
        ['ファイル選択で混ざっている', select, ['a.gpx', 'b.kml'], ['a.gpx'], 1],
        ['GPX だけ', drop, ['a.gpx'], ['a.gpx'], 0],
    ])('%s', async (_label, put, names, uploaded, warning_count) => {
        const { view, emits, gkill_api } = make_view({ uploaded_kyous: [], errors: [] })

        await put(view, names)

        const sent = gkill_api.upload_gpslog_files.mock.calls.flatMap(call => call[0].gps_log_files.map(file => file.file_name))
        expect(sent).toEqual(uploaded)
        const warnings = emits.mock.calls.filter(call => call[0] === 'received_messages')
            .flatMap(call => call[1] as Array<{ level: string, message: string }>).filter(message => message.level === 'warning')
        expect(warnings.map(warning => warning.message)).toEqual(Array(warning_count).fill('GPS_LOG_FILE_NOT_GPX_SKIPPED_MESSAGE'))
    })
})
