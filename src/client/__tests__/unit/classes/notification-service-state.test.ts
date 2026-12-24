/**
 * サーバ設定で通知サービスがオフのときの画面側の扱い。
 *
 * サーバはオフのとき公開鍵を空で返す。空のまま subscribe すると、届かない通知の許可をブラウザに求めてしまう。
 * 登録の処理は6ページがそれぞれ持っているので、どのページにも空の判定があることをソーススキャンで確かめる。
 */
import { readFileSync, readdirSync } from 'node:fs'
import { resolve } from 'node:path'
import { afterEach, describe, expect, test, vi } from 'vitest'
// リクエストの型と gkill-api は互いに読み込み合っている。設定の型から先に読まないと、継承元が未定義のまま読み込みに失敗する
import '@/classes/datas/config/application-config'
import { useNotificationServiceState } from '@/classes/use-notification-service-state'
import type { GkillAPI } from '@/classes/api/gkill-api'

const classes_dir = resolve(__dirname, '../../../classes')

describe('useNotificationServiceState', () => {
    test.each([
        ['公開鍵が空ならオフ', { gkill_notification_public_key: '', errors: [], messages: [] }, true],
        ['公開鍵があればオン', { gkill_notification_public_key: 'key', errors: [], messages: [] }, false],
        ['エラーのときは何も知らせない', { gkill_notification_public_key: '', errors: [{ error_code: 'ERR' }], messages: [] }, false],
    ])('%s', async (_label, response, expected) => {
        const get_gkill_notification_public_key = vi.fn().mockResolvedValue(response)
        const { is_notification_service_disabled } = useNotificationServiceState({ get_gkill_notification_public_key } as unknown as GkillAPI)
        await new Promise(done => setTimeout(done))
        expect(is_notification_service_disabled.value).toBe(expected)
    })
})

describe('このブラウザが通知を拒否しているか', () => {
    afterEach(() => vi.unstubAllGlobals())

    const gkill_api = { get_gkill_notification_public_key: vi.fn().mockResolvedValue({ gkill_notification_public_key: 'key', errors: [], messages: [] }) } as unknown as GkillAPI

    test.each([
        ['拒否されている', { permission: 'denied' }, true],
        ['許可されている', { permission: 'granted' }, false],
        ['まだ聞かれていない', { permission: 'default' }, false],
        ['通知の仕組みが無い', undefined, false],
    ])('%s', (_label, notification, expected) => {
        vi.stubGlobal('Notification', notification)
        expect(useNotificationServiceState(gkill_api).is_notification_permission_denied.value).toBe(expected)
    })

    test.each(['add-notification-view.vue', 'add-notification-for-add-mi-view.vue'])('%s は、サーバ側がオフでないときに知らせる', (name) => {
        const source = readFileSync(resolve(classes_dir, '../pages/views', name), 'utf8')
        const alerts = [...source.matchAll(/<v-alert (v-(?:else-)?if="\w+")[^>]*>\s*\{\{ i18n\.global\.t\("(\w+)"\) \}\}/g)].map(m => [m[1], m[2]])
        expect(alerts).toEqual([
            ['v-if="is_notification_service_disabled"', 'NOTIFICATION_SERVICE_IS_DISABLED_MESSAGE'],
            ['v-else-if="is_notification_permission_denied"', 'NOTIFICATION_PERMISSION_IS_DENIED_MESSAGE'],
        ])
    })
})

describe('ページでの通知の登録', () => {
    const sources = readdirSync(classes_dir)
        .filter(name => name.endsWith('.ts'))
        .map(name => ({ name, source: readFileSync(resolve(classes_dir, name), 'utf8') }))
        .filter(({ source }) => source.includes('subscribe(res.gkill_notification_public_key)'))

    test('対象のページが見つかる', () => {
        expect(sources.length).toBe(6)
    })

    test.each(sources)('$name は公開鍵が空なら登録しない', ({ source }) => {
        const before_subscribe = source.slice(0, source.indexOf('subscribe(res.gkill_notification_public_key)'))
        expect(before_subscribe.trimEnd()).toMatch(/if \(!res\.gkill_notification_public_key\) \{\s*return\s*\}$/)
    })
})
