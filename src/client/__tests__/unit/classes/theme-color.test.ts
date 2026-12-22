/**
 * 端末の通知バーの色（`<meta name="theme-color">`）が、画面の上のバーの色と同じになること。
 *
 * ダークテーマで上のバーだけを暗くしたとき、通知バーが明るい青のまま残って色が食い違った。
 */
import { afterEach, beforeEach, describe, expect, test } from 'vitest'
import { readFileSync } from 'node:fs'
import { effectScope, nextTick, type EffectScope } from 'vue'
import { createVuetify } from 'vuetify'
import { sync_theme_color_with_app_bar } from '@/classes/theme-color'

const read = (path: string) => readFileSync(path, 'utf-8')

/** vuetify.ts に書いてある、テーマごとの上のバーの色 */
function app_bar_color_of(theme_name: string): string {
    const source = read('src/client/plugins/vuetify.ts')
    const body = source.slice(source.indexOf(`const ${theme_name}: ThemeDefinition`))
    return body.match(/'app-bar': '(#[0-9a-fA-F]{6})'/)![1]
}

const light = app_bar_color_of('gkill_theme')
const dark = app_bar_color_of('gkill_dark_theme')

function current_theme_color(): string | null {
    return document.querySelector('meta[name="theme-color"]')?.getAttribute('content') ?? null
}

function current_background(): string | null {
    return document.querySelector('meta[name="theme-color"]')?.getAttribute('data-background') ?? null
}

describe('通知バーの色', () => {
    let scope: EffectScope

    beforeEach(() => {
        scope = effectScope()
        document.head.innerHTML = '<meta name="theme-color" content="#000000">'
    })

    afterEach(() => {
        scope.stop()
        document.head.innerHTML = ''
    })

    function start(default_theme: string) {
        const { theme } = createVuetify({
            theme: {
                defaultTheme: default_theme,
                themes: {
                    gkill_theme: { dark: false, colors: { background: '#ffffff', 'app-bar': light } },
                    gkill_dark_theme: { dark: true, colors: { background: '#212121', 'app-bar': dark } },
                },
            },
        })
        scope.run(() => sync_theme_color_with_app_bar(theme))
        return theme
    }

    test('ダークテーマで開くと、最初から暗い色になる', () => {
        start('gkill_dark_theme')
        expect(current_theme_color()).toBe(dark)
    })

    test('テーマを切り替えると色が変わり、戻すと元の色に戻る', async () => {
        const theme = start('gkill_theme')
        expect(current_theme_color()).toBe(light)

        theme.global.name.value = 'gkill_dark_theme'
        await nextTick()
        expect(current_theme_color()).toBe(dark)
        expect(current_background(), '画面の下の部分に使う背景色も変わる').toBe('#212121')

        theme.global.name.value = 'gkill_theme'
        await nextTick()
        expect(current_theme_color()).toBe(light)
        expect(current_background()).toBe('#ffffff')
    })

    test('meta が無いページ（出力した HTML など）でもエラーにならない', () => {
        document.head.innerHTML = ''
        expect(() => start('gkill_dark_theme')).not.toThrow()
    })

    test('スクリプトが動く前の色（index.html）は、ライトテーマの上のバーと同じ', () => {
        expect(read('index.html')).toContain(`<meta name="theme-color" content="${light}">`)
        expect(dark).not.toBe(light)
    })

    test('PWA の manifest の色は、ライト・ダークとも上のバーと同じ', () => {
        // Android Chrome は、インストールした PWA の画面の一番下を manifest の theme_color で塗る
        const source = read('vite.config.ts')
        expect(source).toContain(`web_manifest_theme_color = { light: '${light}', dark: '${dark}' }`)
        expect(source).toMatch(/^\s*theme_color: web_manifest_theme_color\.light,\r?$/m)
    })

    test('サーバがテーマに合った manifest を選べる（Cookie が付く・名前がそろっている）', () => {
        // どれがずれてもエラーは出ず、ダークテーマでも明るい青の manifest が返り続ける
        const vite_config = read('vite.config.ts')
        const server = read('src/server/gkill/api/gkill_server_api/web_manifest_theme.go')
        expect(vite_config).toMatch(/^\s*useCredentials: true,\r?$/m)
        expect(vite_config).toContain("fileName: 'manifest-dark.webmanifest'")
        expect(server).toContain('"/manifest-dark.webmanifest"')
        const cookie_name = read('src/client/classes/api/gkill-api.ts').match(/use_dark_theme_cookie_key = "([^"]+)"/)![1]
        expect(server).toContain(`useDarkThemeCookieName = "${cookie_name}"`)
    })

    test('main.ts は、最初の await より前にテーマを決めて色を合わせる', () => {
        // 後ろにすると、ダークテーマの利用者には起動のたびに明るい青の通知バーが一瞬出る
        const source = read('src/client/main.ts')
        const theme_at = source.indexOf('vuetify.theme.global.name.value =')
        const sync_at = source.indexOf('sync_theme_color_with_app_bar(vuetify.theme)')
        const await_at = source.search(/^await /m)
        expect(theme_at).toBeGreaterThan(-1)
        expect(sync_at).toBeGreaterThan(theme_at)
        expect(await_at).toBeGreaterThan(sync_at)
    })
})
