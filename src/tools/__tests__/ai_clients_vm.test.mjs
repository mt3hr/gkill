// リリース前の AI 連携の検証（src/tools/ai_clients_vm/）の純粋な部品。
// VM を動かす本体（verify_ai_clients_vm.mjs）は VirtualBox と利用者の操作が要るのでここでは回さない
import fs from 'node:fs'
import path from 'node:path'
import { fileURLToPath } from 'node:url'
import { describe, expect, test } from 'vitest'
import {
    AI_CLIENT_IDS, MAINTENANCE_KEEP, SAMPLE_DATA_BATS, SAMPLE_DATA_ENTRY_NAME, SAMPLE_DATA_URL, SURFACES,
    answerHasSecret, batchRunnerCmd, compareRegistrations, launcherCmd, makeChallenge, mcpCallLines, mcpCallResult, mcpCallScript,
    mcpCallText, parseDetect, parseSkipAnswer, psQuote, repNameCount, resultRecord, surfacesFor,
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

    test('合言葉: 質問にはメモを探すための語だけを書き、答えはメモにだけ書く', () => {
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

    test('試せないアプリは「skip 理由」で OK 扱いにでき、理由の無い skip は認めない', () => {
        expect(parseSkipAnswer('skip プランの都合で使えない')).toBe('プランの都合で使えない')
        expect(parseSkipAnswer('  SKIP  理由あり ')).toBe('理由あり')
        expect(parseSkipAnswer('skip')).toBe(null)
        expect(parseSkipAnswer('skip   ')).toBe(null)
        expect(parseSkipAnswer('kiwi89abcdef')).toBe(null)
        expect(parseSkipAnswer('')).toBe(null)
        const record = resultRecord({ tree: 't', version: 'v', finishedAt: 'f', steps: [],
            surfaces: [{ id: 'claude_code', label: 'Claude Code', ok: true, skipped: true, screenshot: '', note: '試せないので OK 扱い（理由）' }] })
        expect(record.ok).toBe(true)
        expect(record.surfaces[0].skipped).toBe(true)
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
        // 終了コードを書く行はリダイレクトを先に書く（`echo 0> f` はハンドル 0 のリダイレクトになり、空のファイルしかできない）
        const cmd = launcherCmd({ exe: 'C:\\w\\setup.exe', args: ['/VERYSILENT', '/LOG=C:\\w\\a b.log'], doneFile: 'C:\\w\\install.done' })
        expect(cmd).toBe('@echo off\r\ndel /q "C:\\w\\install.done" 2>nul\r\n"C:\\w\\setup.exe" /VERYSILENT "/LOG=C:\\w\\a b.log"\r\n>"C:\\w\\install.done" echo %ERRORLEVEL%\r\n')
    })

    test('サンプルデータ: 検証が使う名前・URL・バッチがサンプルデータのバッチの中身と同じ', () => {
        const dir = path.join(ROOT, 'resources', 'gkill_sample_data')
        const read = (name) => fs.readFileSync(path.join(dir, name), 'utf8')
        expect(read(SAMPLE_DATA_BATS.launch)).toContain(`start "" "${SAMPLE_DATA_URL}"`)
        expect(read(SAMPLE_DATA_BATS.connect)).toContain(`ai_clients add --clients detected --kind read --name ${SAMPLE_DATA_ENTRY_NAME}`)
        expect(read(SAMPLE_DATA_BATS.disconnect)).toContain(`ai_clients remove --managed --name ${SAMPLE_DATA_ENTRY_NAME}`)
        // サーバの待受もこの URL と同じ（違うと LAUNCH が開くページが応えない）
        expect(SAMPLE_DATA_URL).toBe('http://127.0.0.1:8888/')
    })

    test('サンプルデータのバッチを実行する .cmd は call で呼び、標準入力を nul にして終了コードを書く', () => {
        expect(batchRunnerCmd({ bat: 'C:\\w\\s d\\CONNECT.bat', doneFile: 'C:\\w\\c.done' }))
            .toBe('@echo off\r\ndel /q "C:\\w\\c.done" 2>nul\r\ncall "C:\\w\\s d\\CONNECT.bat" < nul\r\n>"C:\\w\\c.done" echo %ERRORLEVEL%\r\n')
    })

    test('MCP の本文を取り出し、gkill_get_all_rep_names の要約行から rep の数を読む', () => {
        const stdout = '{"jsonrpc":"2.0","id":1,"result":{}}\n' +
            '{"jsonrpc":"2.0","id":2,"result":{"content":[{"type":"text","text":"Fetched 3 repository names."},{"type":"text","text":"{}"}]}}\n'
        expect(mcpCallText(stdout)).toBe('Fetched 3 repository names.\n{}')
        expect(repNameCount(mcpCallText(stdout))).toBe(3)
        expect(repNameCount('Fetched 2 of 9 matching repository names (truncated — narrow with contains or raise limit).')).toBe(2)
        expect(repNameCount('Fetched 3 tag names.')).toBeNull()
        expect(mcpCallText('ログの行')).toBe('')
    })

    test('MCP を起動する PowerShell に、AI アプリの設定にある環境変数を渡す', () => {
        const script = mcpCallScript({ exe: 'C:\\s\\gkill_server.exe', args: ['mcp'], lines: [], env: { GKILL_BASE_URL: 'http://127.0.0.1:8888' } })
        expect(script).toContain("$psi.EnvironmentVariables['GKILL_BASE_URL'] = 'http://127.0.0.1:8888'")
        // 環境変数を入れるのは起動の前
        expect(script.indexOf('EnvironmentVariables')).toBeLessThan(script.indexOf('Process]::Start'))
        expect(mcpCallScript({ exe: 'a', args: [], lines: [] })).not.toContain('EnvironmentVariables')
    })

    test('記録は、ステップと画面の1つでも NG なら ok=false で、合言葉を含まない', () => {
        const base = { tree: 'a'.repeat(40), version: '0.0.0', finishedAt: '2024-01-01T00:00:00.000Z' }
        const ok = resultRecord({ ...base, steps: [{ name: 'x', ok: true, detail: '' }], surfaces: [{ id: 'claude_code', label: 'Claude Code', ok: true, screenshot: 'a.png', note: '', secret: 'kiwi' }] })
        expect(ok.ok).toBe(true)
        expect(JSON.stringify(ok)).not.toContain('kiwi')
        expect(resultRecord({ ...base, steps: [{ name: 'x', ok: false, detail: 'y' }], surfaces: [] }).ok).toBe(false)
        expect(resultRecord({ ...base, steps: [], surfaces: [{ id: 'a', label: 'A', ok: false, screenshot: '', note: '' }] }).ok).toBe(false)
    })
})
