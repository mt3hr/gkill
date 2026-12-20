/**
 * ファイルの中の場所を、画面に出す文にする。文言の中身は言語ごとなので、番号と中のファイル名が残ることを見る。
 */
import { describe, expect, it } from 'vitest'

import { format_semantic_locator } from '@/classes/semantic-location'

describe('format_semantic_locator', () => {
    it('ページや行は番号を、動画と録音は分と秒を出す', () => {
        for (const kind of ['page', 'line', 'paragraph', 'slide', 'notes']) {
            const text = format_semantic_locator(`${kind}:3`)
            expect(text).not.toBe(`${kind}:3`)
            expect(text).toContain('3')
        }
        expect(format_semantic_locator('time:72.5')).toBe('1:12')
        expect(format_semantic_locator('time:60-90')).toBe('1:00–1:30')
        expect(format_semantic_locator('sheet:表1!A1:F40')).toBe('表1!A1:F40')
    })

    it('圧縮ファイルの中は、中のファイル名を先に出す', () => {
        const text = format_semantic_locator('entry:docs/a.txt/line:12')
        expect(text.startsWith('docs/a.txt ')).toBe(true)
        expect(text).toContain('12')
        expect(format_semantic_locator('entry:b.zip/entry:img/c.png')).toBe('b.zip/img/c.png')
    })
})
