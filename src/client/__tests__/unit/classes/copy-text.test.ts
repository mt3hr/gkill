import { afterEach, describe, expect, test, vi } from 'vitest'

import { copy_text } from '@/classes/copy-text'

// コピーできていないのに「コピーしました」と出ていた（結果を待たずに通知を出していた）のを防ぐ
describe('copy_text', () => {
    afterEach(() => {
        vi.unstubAllGlobals()
        vi.restoreAllMocks()
        Reflect.deleteProperty(document, 'execCommand')
    })

    function stub_exec_command(result: boolean) {
        const exec_command = vi.fn().mockReturnValue(result)
        Object.defineProperty(document, 'execCommand', { value: exec_command, configurable: true })
        return exec_command
    }

    test('コピーできたら通知を1つ返す', async () => {
        const write_text = vi.fn().mockResolvedValue(undefined)
        vi.stubGlobal('navigator', { clipboard: { writeText: write_text } })

        const messages = await copy_text('本文', 'MSG900001', 'COPIED_MESSAGE')

        expect(write_text).toHaveBeenCalledWith('本文')
        expect(messages.map((message) => message.message_code)).toEqual(['MSG900001'])
    })

    test('navigator.clipboard が無くても、昔からあるコピーの命令で入れられれば通知を返す', async () => {
        vi.stubGlobal('navigator', {})
        const exec_command = stub_exec_command(true)

        const messages = await copy_text('本文', 'MSG900001', 'COPIED_MESSAGE')

        expect(exec_command).toHaveBeenCalledWith('copy')
        expect(messages).toHaveLength(1)
        expect(document.querySelectorAll('textarea'), '一時的に作った入力欄が残っている').toHaveLength(0)
    })

    test('どちらの方法でもコピーできなければ、手動でコピーできる入力欄を出し、通知は返さない', async () => {
        vi.stubGlobal('navigator', { clipboard: { writeText: vi.fn().mockRejectedValue(new Error('NotAllowedError')) } })
        stub_exec_command(false)
        const prompt = vi.fn()
        window.prompt = prompt

        const messages = await copy_text('本文', 'MSG900001', 'COPIED_MESSAGE')

        expect(prompt).toHaveBeenCalledTimes(1)
        expect(prompt.mock.calls[0][1]).toBe('本文')
        expect(messages).toEqual([])
    })

    test('空の文字ではクリップボードを書き換えず、通知も出さない', async () => {
        const write_text = vi.fn()
        vi.stubGlobal('navigator', { clipboard: { writeText: write_text } })

        expect(await copy_text('', 'MSG900001', 'COPIED_MESSAGE')).toEqual([])
        expect(write_text).not.toHaveBeenCalled()
    })
})
