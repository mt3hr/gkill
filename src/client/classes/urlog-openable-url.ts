// ブックマーク（URLog）の URL を、画面でリンクにして開いてよい形に絞る。
//
// サーバは http / https 以外のスキームの URL を保存させない（reps.IsAllowedURLogURL・ADR-0716）が、
// その前に保存された記録や、古いサーバ・別の経路から入った記録には javascript: や data: が残りうる。
// それをそのまま <a href> や window.open に渡すと、押した利用者のセッションでスクリプトが動くので、
// 画面の側でも http / https の絶対 URL だけをリンクにする。スキームの無いもの（example.com/page）は
// gkill の中の相対パスになってしまうので、これもリンクにしない（文字としては出す）。

/**
 * URLog の URL がリンクにしてよい http / https の絶対 URL なら、ブラウザが実際に開く形で返す。そうでなければ null。
 * 保存された文字列のままだと、途中の改行・タブや別の文字体系のホスト名が、見た目と違う先として開かれうる
 */
export function openable_urlog_url(url: string | null | undefined): string | null {
    if (!url) return null
    const trimmed = url.trim()
    let parsed: URL
    try {
        parsed = new URL(trimmed)
    } catch {
        return null
    }
    if (parsed.protocol !== 'http:' && parsed.protocol !== 'https:') return null
    // URL のコンストラクタはスキームの中のタブ・改行を取り除いて読む（ブラウザの href と同じ）。
    // 取り除く前の文字列が http(s):// で始まっていなければ、見た目と開く先が食い違うので開かない
    if (!/^https?:\/\//i.test(trimmed)) return null
    return parsed.href
}

/**
 * 画面に出す URL。「%E5%A5%...」の並びを元の文字へ戻す（開く先・コピーする値・保存されている値は変えない）。
 * 空白や、表示の向きを変える文字など、目で見て分からない文字は戻さない。見た目と違う先に見せないため
 */
export function display_urlog_url(url: string): string {
    let decoded: string
    try {
        decoded = decodeURI(url)
    } catch {
        return url // 「%」の並びが文字として正しくない（日本語の URL でも UTF-8 でないものなど）
    }
    return decoded.replace(/[\p{C}\p{Z}]/gu, (character) => url.includes(character) ? character : encodeURIComponent(character))
}
