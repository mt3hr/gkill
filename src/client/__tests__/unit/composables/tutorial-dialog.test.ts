/**
 * 案内の「次回起動時から表示しない」は、画面が持っている設定にも反映する。
 *
 * サーバへ送るコピーだけを変えていたころは、画面の設定が「表示する」のまま残り、
 * 続けて設定を保存すると、その値がサーバへ送られて、次の起動でまた案内が出た。
 */
import { describe, expect, test, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))
vi.mock('vuetify', () => ({
    useTheme: () => ({ global: { name: { value: 'gkill_theme' } } }),
}))
vi.mock('@/classes/use-dialog-history-stack', () => ({ useDialogHistoryStack: vi.fn() }))
vi.mock('@/classes/use-floating-dialog', () => ({ useFloatingDialog: vi.fn(() => ({})) }))

import { ApplicationConfig } from '@/classes/datas/config/application-config'
import { useTutorialDialog } from '@/classes/use-tutorial-dialog'

function open_dialog(errors: Array<{ error_code: string }> | null) {
    const application_config = new ApplicationConfig()
    application_config.show_tutorial_on_startup = true
    const gkill_api = {
        get_session_id: () => 'mock-session',
        update_application_config: vi.fn(async (_req: { application_config: ApplicationConfig }) => ({ messages: null, errors })),
        set_saved_application_config: vi.fn(),
    }
    const view = useTutorialDialog({ props: { application_config, gkill_api } as never })
    return { view, application_config, gkill_api }
}

describe('案内の「次回起動時から表示しない」', () => {
    test('保存できたら、画面の設定とブラウザに残す設定も「表示しない」になる', async () => {
        const { view, application_config, gkill_api } = open_dialog(null)
        view.dont_show_again.value = true
        await flushPromises()

        expect(gkill_api.update_application_config.mock.calls[0][0].application_config.show_tutorial_on_startup).toBe(false)
        expect(application_config.show_tutorial_on_startup, '次に設定を保存すると「表示する」へ戻ってしまう').toBe(false)
        expect(gkill_api.set_saved_application_config).toHaveBeenCalledWith(application_config)
    })

    test('保存できなかったら、画面の設定もブラウザに残す設定も変えない', async () => {
        const { view, application_config, gkill_api } = open_dialog([{ error_code: 'ERR000001' }])
        view.dont_show_again.value = true
        await flushPromises()

        expect(gkill_api.update_application_config).toHaveBeenCalledTimes(1)
        expect(application_config.show_tutorial_on_startup).toBe(true)
        expect(gkill_api.set_saved_application_config).not.toHaveBeenCalled()
    })
})
