/**
 * 追加した記録をその場で差し込めなかったときの「再読込してください」の通知（ADR-0424）。
 *
 * info の通知はフィードでまとめない（use-gkill-message-feed.ts）ので、列が複数ある・ポートで画面を
 * 並べている・KFTL で複数行を保存したときに、同じ通知が何枚も並ばないよう、表示中は1枚に間引く。
 */
import { describe, expect, it, vi, beforeEach } from 'vitest'

vi.mock('@/i18n', () => ({
    i18n: { global: { t: (key: string) => key, locale: 'ja' } },
}))

import { reset_reload_needed_notice_for_test, take_reload_needed_messages } from '@/classes/reload-needed-notice'
import { GkillMessageCodes } from '@/classes/api/message/gkill_message'
import { info_auto_close_milli_seconds } from '@/classes/use-gkill-message-feed'

beforeEach(() => {
    reset_reload_needed_notice_for_test()
})

describe('take_reload_needed_messages', () => {
    it('info の通知を1件返す', () => {
        const messages = take_reload_needed_messages(1000)
        expect(messages).toHaveLength(1)
        expect(messages[0].message_code).toBe(GkillMessageCodes.reload_needed_for_added_kyou)
        expect(messages[0].message).toBe('RELOAD_NEEDED_FOR_ADDED_KYOU_MESSAGE')
        expect(messages[0].level).toBe('info')
    })

    it('直前の通知が表示中のあいだは空配列を返す（同じ通知を重ねて出さない）', () => {
        expect(take_reload_needed_messages(1000)).toHaveLength(1)
        expect(take_reload_needed_messages(1000)).toHaveLength(0)
        expect(take_reload_needed_messages(1000 + info_auto_close_milli_seconds - 1)).toHaveLength(0)
    })

    it('直前の通知が消えたあとは、また1件返す', () => {
        expect(take_reload_needed_messages(1000)).toHaveLength(1)
        expect(take_reload_needed_messages(1000 + info_auto_close_milli_seconds)).toHaveLength(1)
    })
})
