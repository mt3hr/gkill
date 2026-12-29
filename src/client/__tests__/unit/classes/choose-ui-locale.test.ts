/**
 * 画面の表示言語の決め方（7言語のどれでも Windows の言語に合わせ、無い言語は英語）。
 *
 * 以前は Cookie が無いと `ja` を書き込んでから返し、ブラウザの言語も `'en'` との完全一致でしか見ていなかったので、
 * 英語の PC（`navigator.language` は `en-US`）でも初めて開いた画面は必ず日本語だった。
 */
import { describe, expect, test } from 'vitest'
import { choose_ui_locale } from '@/classes/choose-ui-locale'
import { i18n, set_locale } from '@/i18n'

describe('choose_ui_locale', () => {
    test('設定画面で選んだ言語（Cookie）がブラウザの言語より優先される', () => {
        expect(choose_ui_locale('ja', ['en-US', 'en'])).toBe('ja')
        expect(choose_ui_locale('de', ['ja-JP'])).toBe('de')
    })

    test('Cookie が無ければ、地域付きのブラウザの言語から主言語を取る', () => {
        expect(choose_ui_locale('', ['en-US'])).toBe('en')
        expect(choose_ui_locale(undefined, ['fr-CA', 'en'])).toBe('fr')
        expect(choose_ui_locale(null, ['KO-kr'])).toBe('ko')
    })

    test('7言語に無い言語は飛ばして、好みの順で次の言語を見る', () => {
        expect(choose_ui_locale('', ['pt-BR', 'es-419', 'en'])).toBe('es')
    })

    test('7言語のどれでも、Windows の表示言語（ブラウザの言語）に合う言語で開く', () => {
        expect(choose_ui_locale('', ['ja-JP'])).toBe('ja')
        expect(choose_ui_locale('', ['en-GB'])).toBe('en')
        expect(choose_ui_locale('', ['zh-CN'])).toBe('zh')
        expect(choose_ui_locale('', ['ko-KR'])).toBe('ko')
        expect(choose_ui_locale('', ['es-ES'])).toBe('es')
        expect(choose_ui_locale('', ['fr-FR'])).toBe('fr')
        expect(choose_ui_locale('', ['de-DE'])).toBe('de')
    })

    test('繁体字の中国語も簡体字の zh で開く', () => {
        expect(choose_ui_locale('', ['zh-TW'])).toBe('zh')
        expect(choose_ui_locale('', ['zh-Hant-HK'])).toBe('zh')
    })

    test('Cookie が7言語のどれでもなく、ブラウザの言語も当たらなければ英語', () => {
        expect(choose_ui_locale('xx', ['pt-BR'])).toBe('en')
        expect(choose_ui_locale('', [])).toBe('en')
        expect(choose_ui_locale('', [''])).toBe('en')
    })
})

describe('set_locale', () => {
    // 設定画面で言語を選んですぐ閉じると、文言の読み込みを待っている間に元の言語へ戻す
    test('文言の読み込み中に別の言語へ変えたら、最後に選んだ言語になる', async () => {
        const loading = set_locale('en')
        await set_locale('ja')
        await loading
        expect(i18n.global.locale).toBe('ja')
    })
})
