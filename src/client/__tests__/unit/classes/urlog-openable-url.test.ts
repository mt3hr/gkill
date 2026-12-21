import { describe, expect, it } from 'vitest'
import { display_urlog_url, openable_urlog_url } from '@/classes/urlog-openable-url'

// ブックマークの URL をリンクにしてよいかの判定（ADR-0716）。
// javascript: / data: などがリンクになると、押した利用者のセッションでスクリプトが動く。
describe('openable_urlog_url', () => {
    it.each([
        ['https://example.com/page', 'https://example.com/page'],
        ['http://example.com', 'http://example.com/'],
        ['HTTPS://EXAMPLE.COM/', 'https://example.com/'],
        ['  https://example.com  ', 'https://example.com/'],
        ['https://example.com\n.test/', 'https://example.com.test/'],
        ['https://ｅｘａｍｐｌｅ.com/', 'https://example.com/'],
        ['https://example.com\\@example.org/', 'https://example.com/@example.org/'],
    ])('http / https の絶対 URL はリンクにする: %s', (url, want) => {
        expect(openable_urlog_url(url)).toBe(want)
    })

    it.each([
        'javascript:alert(1)',
        'JavaScript:alert(1)',
        ' javascript:alert(1)',
        'java\tscript:alert(1)',
        'data:text/html,<script>alert(1)</script>',
        'vbscript:msgbox(1)',
        'file:///etc/passwd',
        'ftp://example.com/file',
        'ht\ttps://example.com',
        'example.com/page',
        '',
        null,
        undefined,
    ])('それ以外はリンクにしない: %s', (url) => {
        expect(openable_urlog_url(url)).toBeNull()
    })
})

describe('display_urlog_url', () => {
    it.each([
        ['日本語の「%E3...」は元の文字で出す', 'https://example.com/%E8%A8%98%E9%8C%B2?q=%E3%83%A1%E3%83%A2', 'https://example.com/記録?q=メモ'],
        ['区切りの意味を持つ文字（/ ? #）は戻さない', 'https://example.com/a%2Fb%3Fc%23d', 'https://example.com/a%2Fb%3Fc%23d'],
        ['空白と、表示の向きを変える文字は戻さない', 'https://example.com/a%20b%E2%80%AEcod.exe', 'https://example.com/a%20b%E2%80%AEcod.exe'],
        ['「%」の並びが文字として正しくなければそのまま出す', 'https://example.com/%E8%A8', 'https://example.com/%E8%A8'],
        ['%の無い URL は変えない', 'https://example.com/記録 メモ', 'https://example.com/記録 メモ'],
    ])('%s', (_name, url, want) => {
        expect(display_urlog_url(url)).toBe(want)
    })
})
