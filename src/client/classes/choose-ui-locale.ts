'use strict'

/** 画面の表示言語として選べる7言語（`src/locales/` と同じ並び） */
export type UiLocale = 'ja' | 'en' | 'zh' | 'ko' | 'es' | 'fr' | 'de'

const UI_LOCALES: readonly UiLocale[] = ['ja', 'en', 'zh', 'ko', 'es', 'fr', 'de']

function is_ui_locale(value: string): value is UiLocale {
    return (UI_LOCALES as readonly string[]).includes(value)
}

/**
 * 画面の表示言語を決める。
 *
 * 1. 設定画面で選んだ言語（Cookie）があればそれ
 * 2. 無ければブラウザの言語を好みの順に見て、主言語のサブタグ（`en-US` → `en`、`zh-TW` → `zh`）が7言語のどれかならそれ。
 *    Windows のブラウザは Windows の表示言語をそのまま渡すので、Windows の言語に合う言語で開く
 * 3. どれにも当たらなければ英語（7言語に無い言語の利用者には、日本語より英語のほうが読める）
 *
 * 繁体字の中国語（`zh-TW`・`zh-Hant`）も簡体字の zh で開く。日本語や英語より読めるため。
 * Wear OS は端末の言語に無いものはデフォルトの日本語で表示する（ADR-1102）ので、ここだけ扱いが違う
 *
 * **ブラウザの言語は `en-US` のように地域付きで来る。** 以前は `'en'` との完全一致で見ていたうえ、
 * Cookie が無いと `ja` を書き込んでから返していたので、ブラウザの言語は一度も使われず、
 * 英語の PC でも初めて開いた画面は必ず日本語だった。ブラウザ由来で決めた言語は Cookie へ書かない
 * （書くと、ブラウザの言語を変えても表示が変わらなくなる。書くのは設定画面で選んだときだけ）。
 */
export function choose_ui_locale(cookie_locale: string | null | undefined, browser_languages: readonly string[]): UiLocale {
    if (cookie_locale && is_ui_locale(cookie_locale)) {
        return cookie_locale
    }
    for (const language_tag of browser_languages) {
        if (!language_tag) {
            continue
        }
        const primary = language_tag.split('-')[0].toLowerCase()
        if (is_ui_locale(primary)) {
            return primary
        }
    }
    return 'en'
}
