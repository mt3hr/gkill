// リリース前の AI 連携の検証（src/tools/ai_clients_vm/）の純粋な部品。
// VM を動かす本体（verify_ai_clients_vm.mjs）は VirtualBox と利用者の操作が要るのでここでは回さない
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import {
    AI_CLIENT_IDS, MAINTENANCE_KEEP, SURFACES,
    answerHasSecret, compareRegistrations, launcherCmd, makeChallenge, mcpCallLines, mcpCallResult, mcpCallScript,
    parseDetect, psQuote, resultRecord, surfacesFor,
} from '../ai_clients_vm/checks.mjs'

const __dirname = path.dirname(fileURLToPath(import.meta.url))
const ROOT = path.resolve(__dirname, '..', '..', '..')

const DETECT = [
    'client=claude_desktop installed=1 running=0 registered=managed kind=read',
    'client=claude_code installed=1 running=0 registered=managed kind=read',
    'client=codex installed=1 running=1 registered=none',
    'client=antigravity installed=0 running=0 registered=modified',
].join('\r\n')

describe('ai_clients_vm', () => {
    test('AI アプリの ID が gkill の ai_clients（Go）の表と同じ', () => {
        const goSource = fs.readFileSync(path.join(ROOT, 'src', 'server', 'gkill', 'main', 'common', 'ai_clients.go'), 'utf8')
        for (const id of AI_CLIENT_IDS) expect(goSource).toContain(`"${id}"`)
        // 画面で聞く先は全部どれかの ID に属し、どの ID にも1つ以上ある
        for (const surface of SURFACES) expect(AI_CLIENT_IDS).toContain(surface.client)
        for (const id of AI_CLIENT_IDS) expect(SURFACES.some((s) => s.client === id)).toBe(true)
        for (const id of MAINTENANCE_KEEP) expect(AI_CLIENT_IDS).toContain(id)
    })

    test('detect の行を読む（kind は無ければ空）', () => {
        expect(parseDetect(DETECT)).toEqual([
            { client: 'claude_desktop', installed: true, running: false, registered: 'managed', kind: 'read' },
            { client: 'claude_code', installed: true, running: false, registered: 'managed', kind: 'read' },
            { client: 'codex', installed: true, running: true, registered: 'none', kind: '' },
            { client: 'antigravity', installed: false, running: false, registered: 'modified', kind: '' },
        ])
        expect(parseDetect('')).toEqual([])
        expect(parseDetect('なにかの警告\n')).toEqual([])
    })

    test('登録の期待との食い違いを全部挙げる（managed のときは kind も見る）', () => {
        const statuses = parseDetect(DETECT)
        expect(compareRegistrations(statuses, { claude_desktop: 'managed', codex: 'none' }, { kind: 'read' })).toEqual([])
        expect(compareRegistrations(statuses, { claude_desktop: 'managed' }, { kind: 'readwrite' })).toEqual(['claude_desktop: kind=read（期待は readwrite）'])
        expect(compareRegistrations(statuses, { codex: 'managed', antigravity: 'none', unknown: 'none' })).toEqual([
            'codex: registered=none（期待は managed）',
            'antigravity: registered=modified（期待は none）',
            'unknown: detect の出力に無い',
        ])
    })

    test('画面で聞く先は入っているアプリの分だけで、入っていない ID を挙げる', () => {
        const { surfaces, missing } = surfacesFor(parseDetect(DETECT))
        expect(missing).toEqual(['antigravity'])
        expect(surfaces.map((s) => s.id)).toEqual(['claude_desktop', 'chatgpt', 'codex_cli', 'claude_code'])
    })

    test('合言葉: 質問には目印だけを書き、答えはメモにだけ書く', () => {
        const c = makeChallenge('0123456789abcdef')
        expect(c.marker).toBe('vmcheck01234567')
        expect(c.secret).toBe('kiwi89abcdef')
        expect(c.memo).toContain(c.marker)
        expect(c.memo).toContain(c.secret)
        expect(c.question).toContain(c.marker)
        expect(c.question).not.toContain(c.secret)
        expect(() => makeChallenge('xyz')).toThrow()
        expect(answerHasSecret('合言葉は KIWI89ABCDEF です。', c.secret)).toBe(true)
        expect(answerHasSecret('', c.secret)).toBe(false)
        expect(answerHasSecret('kiwi89abcde', c.secret)).toBe(false)
    })

    test('stdio の MCP: 初期化 → 通知 → tools/call の3行で、応答は id=2 を見る', () => {
        const lines = mcpCallLines('gkill_add_kmemo', { content: 'メモ' }).map((line) => JSON.parse(line))
        expect(lines.map((m) => m.method)).toEqual(['initialize', 'notifications/initialized', 'tools/call'])
        expect(lines[2]).toMatchObject({ id: 2, params: { name: 'gkill_add_kmemo', arguments: { content: 'メモ' } } })
        expect(mcpCallResult('{"jsonrpc":"2.0","id":1,"result":{}}\n{"jsonrpc":"2.0","id":2,"result":{"content":[]}}\n')).toEqual({ ok: true, reason: '' })
        expect(mcpCallResult('{"jsonrpc":"2.0","id":2,"result":{"isError":true,"content":[{"type":"text","text":"x"}]}}').ok).toBe(false)
        expect(mcpCallResult('{"jsonrpc":"2.0","id":2,"error":{"code":-32601,"message":"no"}}').reason).toContain('no')
        expect(mcpCallResult('ログの行\n{"jsonrpc":"2.0","id":1,"result":{}}').reason).toBe('tools/call の応答が無い')
    })

    test('PowerShell に渡す文字列は単一引用符で囲み、中の単一引用符を重ねる', () => {
        expect(psQuote("it's")).toBe("'it''s'")
        const script = mcpCallScript({ exe: 'C:\\Program Files\\gkill\\gkill_server.exe', args: ['--gkill_home_dir', 'C:\\Users\\testuser\\gkill', 'mcp'], lines: ['{"a":"b\'c"}'] })
        expect(script).toContain("$psi.FileName = 'C:\\Program Files\\gkill\\gkill_server.exe'")
        expect(script).toContain('$writer.WriteLine(\'{"a":"b\'\'c"}\')')
    })

    test('エクスプローラーから開く .cmd は、空白を含む引数を引用符で囲み、終了コードを書く', () => {
        const cmd = launcherCmd({ exe: 'C:\\w\\setup.exe', args: ['/VERYSILENT', '/LOG=C:\\w\\a b.log'], doneFile: 'C:\\w\\install.done' })
        expect(cmd).toBe('@echo off\r\ndel /q "C:\\w\\install.done" 2>nul\r\n"C:\\w\\setup.exe" /VERYSILENT "/LOG=C:\\w\\a b.log"\r\necho %ERRORLEVEL%> "C:\\w\\install.done"\r\n')
    })

    test('記録は、段と画面の1つでも NG なら ok=false で、合言葉を含まない', () => {
        const base = { tree: 'a'.repeat(40), version: '0.0.0', finishedAt: '2024-01-01T00:00:00.000Z' }
        const ok = resultRecord({ ...base, steps: [{ name: 'x', ok: true, detail: '' }], surfaces: [{ id: 'claude_code', label: 'Claude Code', ok: true, screenshot: 'a.png', note: '', secret: 'kiwi' }] })
        expect(ok.ok).toBe(true)
        expect(JSON.stringify(ok)).not.toContain('kiwi')
        expect(resultRecord({ ...base, steps: [{ name: 'x', ok: false, detail: 'y' }], surfaces: [] }).ok).toBe(false)
        expect(resultRecord({ ...base, steps: [], surfaces: [{ id: 'a', label: 'A', ok: false, screenshot: '', note: '' }] }).ok).toBe(false)
    })
})
