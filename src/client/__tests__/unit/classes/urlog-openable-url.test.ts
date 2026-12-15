import { describe, expect, it } from 'vitest'
import { openable_urlog_url } from '@/classes/urlog-openable-url'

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
