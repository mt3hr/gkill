'use strict'

const MARKDOWN_EXTENSIONS = new Set(['md', 'markdown'])

// スキーム付きURL (http:, data:, mailto: など)
const HAS_SCHEME_PATTERN = /^[a-z][a-z0-9+.-]*:/i

function get_extension(file_name: string): string {
    const dot = file_name.lastIndexOf('.')
    return dot >= 0 ? file_name.slice(dot + 1).toLowerCase() : ''
}

export function is_markdown_file_name(file_name: string): boolean {
    return MARKDOWN_EXTENSIONS.has(get_extension(file_name))
}

// Markdownを行境界で切り詰める。
// 文字数で単純に切ると コードフェンス (```) の途中で切れて
// 以降がまるごとコードブロック扱いになるため、
// 行境界で切ったうえで閉じられていないフェンスを閉じる。
export function truncate_markdown(markdown: string, max_length: number): string {
    if (markdown.length <= max_length) {
        return markdown
    }

    const cut = markdown.slice(0, max_length)
    const last_newline = cut.lastIndexOf('\n')
    let truncated = last_newline > 0 ? cut.slice(0, last_newline) : cut

    // 閉じられていないコードフェンスを閉じる
    let fence_count = 0
    for (const line of truncated.split('\n')) {
        if (line.trimStart().startsWith('```')) {
            fence_count++
        }
    }
    if (fence_count % 2 !== 0) {
        truncated += '\n```'
    }

    return truncated + '\n\n…'
}

// Kyouとして開ける可能性のあるMarkdownリンクをマークするdata属性。
// 値は元の相対href (idf-kyou-view がダブルクリック時にサーバへ渡して解決する)。
export const MD_LINK_DATA_ATTRIBUTE = 'data-gkill-md-link'

// Mermaidのコードブロックであることを示すdata属性。
// 値が 'rendered' ならSVG描画済み (mermaid-render.ts が付ける)。
export const MERMAID_DATA_ATTRIBUTE = 'data-gkill-mermaid'

const FILES_URL_PREFIX = '/files/'

// 相対URLであるか (スキーム付きURL・プロトコル相対URL・ページ内アンカーでないか)
function is_relative_url(url: string): boolean {
    return !(url === '' || url.startsWith('#') || url.startsWith('//') || HAS_SCHEME_PATTERN.test(url))
}

// 相対URLを base_url 基準の絶対URLに解決する。
// スキーム付きURL・プロトコル相対URL・ページ内アンカーはそのまま返す。
function resolve_url(url: string, base: URL): string {
    if (!is_relative_url(url)) {
        return url
    }
    try {
        return new URL(url, base).href
    } catch {
        // 解決できないものはそのまま
        return url
    }
}

// 相対リンクで、解決先が /files/ 配下のMarkdownファイルであるか。
// この場合、対象ファイルがIDFKyouとして存在すればKyouDialogで開ける。
function is_relative_markdown_file_link(href: string, base: URL): boolean {
    if (!is_relative_url(href)) {
        return false
    }
    try {
        const resolved = new URL(href, base)
        return resolved.origin === base.origin
            && resolved.pathname.startsWith(FILES_URL_PREFIX)
            && is_markdown_file_name(decodeURIComponent(resolved.pathname))
    } catch {
        return false
    }
}

// MarkdownをHTMLに変換し、サニタイズしたうえで相対URLを解決して返す。
// marked と dompurify は動的importする (初期バンドルに含めないため)。
//
// resolve_asset は解決後のURLをさらに差し替える関数。省略時は何も変えず、本体の動作は変わらない。
// 「HTML で出力」したファイルだけが、埋め込んだ data: URI やサイドカーの相対パスへ差し替える
// （出力 HTML は通信をしないので、/files/ のまま残すと画像が1枚も出ない）。
export async function markdown_to_safe_html(
    markdown: string,
    base_url: string,
    resolve_asset?: (resolved_url: string) => string,
): Promise<string> {
    const [{ Marked }, { default: dom_purify }] = await Promise.all([
        import('marked'),
        import('dompurify'),
    ])

    // グローバルなmarkedシングルトンはuse()で状態が汚れるためインスタンスを使う
    const marked = new Marked({ gfm: true, breaks: false })
    const dirty_html = await marked.parse(markdown)
    const clean_html = dom_purify.sanitize(dirty_html)

    // サニタイズ済みHTMLをinertなtemplateに載せてURLを解決する。
    // detachedなdivだと innerHTML 代入時点で画像の読み込みが走り、
    // 書き換え前の相対URLに対して404リクエストが送られてしまう。
    // template の中身はブラウジングコンテキストを持たないため読み込みが走らない。
    const template = document.createElement('template')
    template.innerHTML = clean_html

    const base = new URL(base_url, document.baseURI)

    // Mermaidのコードブロックはプレースホルダにする。
    // SVGの描画はmermaidがDOMを要求するため、DOM挿入後に render_mermaid_diagrams が行う。
    // textContentに元ソースを残すので、描画に失敗してもコードブロックとしてソースが読める。
    for (const code of template.content.querySelectorAll('code.language-mermaid')) {
        const pre = code.parentElement
        if (!pre || pre.tagName !== 'PRE') {
            continue
        }
        const placeholder = document.createElement('pre')
        placeholder.setAttribute(MERMAID_DATA_ATTRIBUTE, '')
        placeholder.textContent = code.textContent ?? ''
        pre.replaceWith(placeholder)
    }

    const resolve = (url: string): string => resolve_asset ? resolve_asset(resolve_url(url, base)) : resolve_url(url, base)

    for (const img of template.content.querySelectorAll('img')) {
        const src = img.getAttribute('src')
        if (src !== null) {
            img.setAttribute('src', resolve(src))
        }
    }

    for (const anchor of template.content.querySelectorAll('a')) {
        const href = anchor.getAttribute('href')
        if (href !== null) {
            anchor.setAttribute('href', resolve(href))
            if (is_relative_markdown_file_link(href, base)) {
                anchor.setAttribute(MD_LINK_DATA_ATTRIBUTE, href)
            }
        }
        anchor.setAttribute('target', '_blank')
        anchor.setAttribute('rel', 'noopener noreferrer')
    }

    return template.innerHTML
}
