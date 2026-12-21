import { describe, expect, test } from 'vitest'

import { build_server_link_urls, type ServerLinkSetting } from '@/classes/server-link-urls'

function setting(overrides: Partial<ServerLinkSetting> = {}): ServerLinkSetting {
    return { address: ':9999', enable_tls: false, lan_hostname: '', private_ip: '192.168.0.1', global_hostname: '', ...overrides }
}

const other_page = { origin: 'http://localhost:9999', hostname: 'localhost' }

describe('build_server_link_urls', () => {
    test('LAN内とグローバルのリンクにもサーバのポートが付く', () => {
        const urls = build_server_link_urls(setting({ global_hostname: 'gkill.example' }), '/shared_page?share_id=a', other_page)
        expect(urls).toEqual({
            local: 'http://localhost:9999/shared_page?share_id=a',
            lan: 'http://192.168.0.1:9999/shared_page?share_id=a',
            over_lan: 'http://gkill.example:9999/shared_page?share_id=a',
        })
    })

    test('待ち受けアドレスにホストが入っていても、ポートだけを使う', () => {
        const urls = build_server_link_urls(setting({ address: '127.0.0.1:9999' }), '/p', other_page)
        expect(urls.local).toBe('http://localhost:9999/p')
        expect(urls.lan).toBe('http://192.168.0.1:9999/p')
    })

    test('TLS がオンなら https にする', () => {
        expect(build_server_link_urls(setting({ enable_tls: true }), '/p', other_page).local).toBe('https://localhost:9999/p')
    })

    test('LAN内ホスト名があれば、このパソコンのアドレスより優先する', () => {
        expect(build_server_link_urls(setting({ lan_hostname: 'gkill-pc' }), '/p', other_page).lan).toBe('http://gkill-pc:9999/p')
    })

    test('ホスト名にポートまで書いてあれば、足さない', () => {
        expect(build_server_link_urls(setting({ global_hostname: 'gkill.example:8443' }), '/p', other_page).over_lan).toBe('http://gkill.example:8443/p')
    })

    test('https:// から書いてあれば、そのまま使う', () => {
        expect(build_server_link_urls(setting({ global_hostname: 'https://gkill.example/' }), '/p', other_page).over_lan).toBe('https://gkill.example/p')
    })

    test('いま開いているホストと同じなら、いまのアドレスを使う', () => {
        const tunnel_page = { origin: 'https://gkill.example', hostname: 'gkill.example' }
        expect(build_server_link_urls(setting({ global_hostname: 'gkill.example' }), '/p', tunnel_page).over_lan).toBe('https://gkill.example/p')
    })

    test('決まっていないものは空にする', () => {
        const urls = build_server_link_urls(setting({ private_ip: '' }), '/p', other_page)
        expect(urls.lan).toBe('')
        expect(urls.over_lan).toBe('')
    })
})
