import { describe, it, expect } from 'vitest'
import DOMPurify from 'dompurify'
import { is_markdown_file_name, markdown_to_safe_html, truncate_markdown } from '@/classes/markdown-to-html'

const BASE_URL = '/files/rep1/docs/note.md'

describe('is_markdown_file_name', () => {
    it('md / markdown をMarkdownと判定する', () => {
        expect(is_markdown_file_name('note.md')).toBe(true)
        expect(is_markdown_file_name('note.markdown')).toBe(true)
        expect(is_markdown_file_name('NOTE.MD')).toBe(true)
    })

    it('それ以外はMarkdownと判定しない', () => {
        expect(is_markdown_file_name('note.txt')).toBe(false)
        expect(is_markdown_file_name('photo.jpg')).toBe(false)
        expect(is_markdown_file_name('md')).toBe(false)
    })
})

describe('markdown_to_safe_html', () => {
    // DOMPurifyはwindowが無いとisSupported=falseになり、
    // sanitizeが入力をそのまま返す (=サニタイズされない) ため明示的に確認する
    it('DOMPurifyが有効な環境である', () => {
        expect(DOMPurify.isSupported).toBe(true)
    })

    it('見出し・リスト・コードブロック・テーブルをHTML化する', async () => {
        const md = [
            '# 見出し',
            '',
            '- item1',
            '- item2',
            '',
            '```go',
            'func main() {}',
            '```',
            '',
            '| a | b |',
            '| --- | --- |',
            '| 1 | 2 |',
        ].join('\n')

        const html = await markdown_to_safe_html(md, BASE_URL)

        expect(html).toContain('<h1>見出し</h1>')
        expect(html).toContain('<li>item1</li>')
        expect(html).toContain('<pre>')
        expect(html).toContain('func main()')
        expect(html).toContain('<table>')
        expect(html).toContain('<td>1</td>')
    })

    it('scriptタグとonerror属性を除去する', async () => {
        const md = [
            '<script>alert(1)</script>',
            '',
            '<img src=x onerror="alert(1)">',
        ].join('\n')

        const html = await markdown_to_safe_html(md, BASE_URL)

        expect(html).not.toContain('<script')
        expect(html).not.toContain('onerror')
        expect(html).not.toContain('alert(1)')
    })

    it('javascript: のリンクを除去する', async () => {
        const html = await markdown_to_safe_html('[click](javascript:alert(1))', BASE_URL)
        expect(html).not.toContain('javascript:')
    })

    it('相対パスの画像をfile_url基準で解決する', async () => {
        const html = await markdown_to_safe_html('![alt](img/a.png)', BASE_URL)
        expect(html).toContain('/files/rep1/docs/img/a.png')
    })

    it('相対パスのリンクをfile_url基準で解決する', async () => {
        const html = await markdown_to_safe_html('[other](./other.md)', BASE_URL)
        expect(html).toContain('/files/rep1/docs/other.md')
    })

    it('絶対URLとページ内アンカーは書き換えない', async () => {
        const html = await markdown_to_safe_html('[ext](https://example.com/x) [anc](#sec)', BASE_URL)
        expect(html).toContain('href="https://example.com/x"')
        expect(html).toContain('href="#sec"')
    })

    it('リンクに target=_blank と rel を付与する', async () => {
        const html = await markdown_to_safe_html('[ext](https://example.com/)', BASE_URL)
        expect(html).toContain('target="_blank"')
        expect(html).toContain('rel="noopener noreferrer"')
    })

    it('相対MDリンクに data-gkill-md-link を付与する (値は元の相対パス)', async () => {
        const html = await markdown_to_safe_html('[index](index.md)', BASE_URL)
        expect(html).toContain('data-gkill-md-link="index.md"')
    })

    it('親ディレクトリへの相対MDリンクもマークする', async () => {
        const html = await markdown_to_safe_html('[up](../index.md)', BASE_URL)
        expect(html).toContain('data-gkill-md-link="../index.md"')
    })

    it('日本語ファイル名の相対MDリンクもマークする (markedがパーセントエンコードした値)', async () => {
        const html = await markdown_to_safe_html('[哲学](記録哲学.md)', BASE_URL)
        expect(html).toContain(`data-gkill-md-link="${encodeURIComponent('記録哲学')}.md"`)
    })

    it('絶対URL・ページ内アンカー・非MDの相対リンクはマークしない', async () => {
        const html = await markdown_to_safe_html(
            '[ext](https://example.com/x.md) [anc](#sec) [img](photo.jpg) [txt](note.txt)',
            BASE_URL,
        )
        expect(html).not.toContain('data-gkill-md-link')
    })

    it('/files/ 配下でないbase_urlの相対MDリンクはマークしない', async () => {
        const html = await markdown_to_safe_html('[other](other.md)', '/zip_cache/rep1/hash/note.md')
        expect(html).not.toContain('data-gkill-md-link')
    })
})

describe('markdown_to_safe_html Mermaid', () => {
    it('mermaidブロックをdata-gkill-mermaid付きのプレースホルダにする', async () => {
        const md = [
            '```mermaid',
            'graph TD',
            '  A --> B',
            '```',
        ].join('\n')

        const html = await markdown_to_safe_html(md, BASE_URL)

        expect(html).toContain('data-gkill-mermaid')
        expect(html).toContain('graph TD')
        // 描画前・描画失敗時にソースが読めるよう、中身はコードブロックのまま残す
        expect(html).not.toContain('language-mermaid')
    })

    it('mermaid以外のコードブロックは従来どおり', async () => {
        const html = await markdown_to_safe_html('```go\nfunc main() {}\n```', BASE_URL)

        expect(html).toContain('language-go')
        expect(html).not.toContain('data-gkill-mermaid')
    })

    it('mermaidソース内のHTMLはエスケープされる', async () => {
        const md = [
            '```mermaid',
            'graph TD',
            '  A["<img src=x onerror=alert(1)>"] --> B',
            '```',
        ].join('\n')

        const html = await markdown_to_safe_html(md, BASE_URL)

        expect(html).toContain('data-gkill-mermaid')
        // タグとしてではなく、エスケープされたテキストとして残る
        expect(html).not.toContain('<img')
        expect(html).toContain('&lt;img src=x onerror=alert(1)&gt;')
    })
})

describe('truncate_markdown', () => {
    it('上限以下ならそのまま返す', () => {
        expect(truncate_markdown('abc', 10)).toBe('abc')
    })

    it('行境界で切り詰める', () => {
        const result = truncate_markdown('1234567890\nabcdefghij\n', 15)
        expect(result).toBe('1234567890\n\n…')
    })

    it('閉じられていないコードフェンスを閉じる', () => {
        const md = '```go\nfunc main() {}\nvery long line here\n```\n'
        const result = truncate_markdown(md, 20)
        const fence_count = result.split('\n').filter((line) => line.trimStart().startsWith('```')).length
        expect(fence_count % 2).toBe(0)
    })
})

// 「HTML で出力」したファイルは通信をしないので、本文中の相対参照を
// 埋め込んだ data: URI やサイドカーの相対パスへ差し替える関数が要る。
// 省略時は何も変換せず、本体の挙動は変わらない。
describe('markdown_to_safe_html の resolve_asset', () => {
    it('省略時は従来どおり base_url で解決するだけ', async () => {
        const html = await markdown_to_safe_html('![x](img.png)', '/files/rep/dir/doc.md')
        expect(html).toContain(`src="${new URL('/files/rep/dir/img.png', document.baseURI).toString()}"`)
    })

    it('画像の src を差し替える', async () => {
        const html = await markdown_to_safe_html(
            '![x](img.png)', '/files/rep/dir/doc.md',
            (resolved) => resolved === new URL('/files/rep/dir/img.png', document.baseURI).toString()
                ? 'data:image/png;base64,AAAA' : 'about:blank',
        )
        expect(html).toContain('src="data:image/png;base64,AAAA"')
    })

    it('リンクの href も同じ関数を通る', async () => {
        const html = await markdown_to_safe_html(
            '[link](other.md)', '/files/rep/dir/doc.md',
            () => 'about:blank',
        )
        expect(html).toContain('href="about:blank"')
    })

    it('解決関数には base_url で解決したあとの URL が渡る', async () => {
        const seen: Array<string> = []
        await markdown_to_safe_html(
            '![x](sub/img.png)\n\n[l](../up.md)', '/files/rep/dir/doc.md',
            (resolved) => { seen.push(resolved); return resolved },
        )
        // 渡ってくるのは base_url で解決した**絶対 URL**（オリジン付き）。
        // 解決側が「/files/ で始まるか」だけで判定すると、ここで見逃して通信する
        expect(seen).toContain(new URL('/files/rep/dir/sub/img.png', document.baseURI).toString())
        expect(seen).toContain(new URL('/files/rep/up.md', document.baseURI).toString())
    })
})
